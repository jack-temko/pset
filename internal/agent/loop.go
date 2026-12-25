package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/pagenum"
)

// Book is what the tools need to know about the book: page numbers the
// model sees are printed ones, the library's are PDF pages, and Pages
// turns one into the other.
type Book struct {
	ID        string
	Title     string
	PageCount int
	Pages     pagenum.Map
}

// pdf is the PDF page of a printed number the model gave, or why there
// isn't one: a page the book doesn't have, or one the scan lost.
func (b Book) pdf(printed int) (int, string) {
	pdf, ok := b.Pages.PDF(printed)
	if ok && pdf >= 1 && pdf <= b.PageCount {
		return pdf, ""
	}
	// A number inside the book's printed range that no page carries was
	// lost from the scan.
	if last, _ := b.Pages.Printed(b.PageCount); printed >= 1 && printed < last {
		return 0, fmt.Sprintf("p. %d is missing from this scan of the book.", printed)
	}
	return 0, fmt.Sprintf("The book has no p. %d.", printed)
}

// Library is the book, as the tools read it. Pages are PDF pages.
type Library interface {
	Search(ctx context.Context, bookID, query string, k int) ([]int, error)
	PageText(ctx context.Context, bookID string, page int) (string, error)
	PageJPEG(ctx context.Context, bookID string, page, width int) ([]byte, error)
}

// Loop runs a model over the book with the tools until it answers.
type Loop struct {
	Client  *llm.Client
	Model   string
	Library Library
	Book    Book
	// System is the system prompt. Run sends it ahead of the messages,
	// with memory's rules and notes after it, fresh every round.
	System string
	// Memory, when set, puts the student's preferences in the prompt.
	Memory Memory
	// Student says the student is in the conversation (Ask): only then
	// does the model have remember and forget.
	Student bool
	// Remembered fires after remember saves (Saved) or replaces
	// (Replaced) a note, once its step is finished.
	Remembered func(n Note, outcome string)
	// Stage, when set, names a round for the usage modal ("Round 2"); the
	// calls of a loop without one keep the stage the caller's context has.
	Stage func(round int) string
	// Rounds bounds the tool rounds; past it the model answers with what
	// it has.
	Rounds int
	// Step puts a line on the feed: running with a present-tense label,
	// then replaced by its past-tense one. A thinking model's reasoning is
	// a step too ("Thinking…", then "Thought for 12s").
	Step func(label string, running bool)
	// Delta is the answer as it streams.
	Delta func(text string)
	// Aside fires when a round that wrote text goes on to call tools: what
	// it wrote was said on the way, not the answer. A guide drops it; Ask,
	// whose blocks may come between tool calls, leaves it nil.
	Aside func()
	// Writing fires when a round's answer text starts: the thinking and
	// the tools are done, and the words are coming.
	Writing func()
	// Shown is the PDF pages the messages already show as images:
	// view_page on one points back at it instead of sending it again.
	Shown []int
	// Round fires after each tool round with the whole conversation so
	// far, for a caller that saves it to carry on after a restart: Run
	// takes those messages back and goes on from the next round.
	Round func(msgs []llm.Message)
	// Wrap, when set, is given every request first: the step runner keys
	// its calls so.
	Wrap func(llm.ChatRequest) llm.ChatRequest
	// LeaveCuts ends the run when a round is cut off, instead of asking it
	// again: the caller (the step runner) tries the whole run again itself,
	// and the two must not multiply.
	LeaveCuts bool
	// Calling is told the name of each tool as its call starts, and "" when
	// it is done: a step between the two is that tool's.
	Calling func(tool string)
	// Extra is tools the caller adds beside the book's: the guide's
	// check_reading.
	Extra []Tool

	// seen is the pages in view this run: Shown, and every view_page.
	seen map[int]bool
}

// Run loops until the model answers without calling a tool.
func (l *Loop) Run(ctx context.Context, msgs []llm.Message) error {
	rounds := l.Rounds
	if rounds == 0 {
		rounds = 8
	}
	tools := slices.Clone(Tools)
	if l.Memory != nil && l.Student {
		tools = append(tools, rememberTool, forgetTool)
	}
	for _, t := range l.Extra {
		tools = append(tools, t.Def)
	}
	l.seen = map[int]bool{}
	for _, p := range l.Shown {
		l.seen[p] = true
	}
	// Rounds already in msgs (a run carried on after a restart) count
	// toward the bound, and their pages are in view.
	done := 0
	for _, m := range msgs {
		for _, c := range m.ToolCalls {
			if c.Function.Name == "view_page" {
				var a struct{ Page int }
				if json.Unmarshal([]byte(c.Function.Arguments), &a) == nil {
					if pdf, bad := l.Book.pdf(a.Page); bad == "" {
						l.seen[pdf] = true
					}
				}
			}
		}
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			done++
		}
	}
	flattened := false
	retries := cutRetries
	if l.LeaveCuts {
		retries = 0
	}
	nudges := emptyNudges
	for round := done; ; round++ {
		sent := msgs
		if sys := l.system(ctx); sys != "" {
			sent = append([]llm.Message{llm.TextMessage("system", sys)}, msgs...)
		}
		req := llm.ChatRequest{Model: l.Model, Messages: sent, Tools: tools}
		final := round >= rounds
		callCtx := ctx
		if l.Stage != nil {
			callCtx = llm.WithStage(ctx, l.Stage(round+1))
		}
		if final {
			req.ToolChoice = "none"
			req.Messages = append(sent, llm.TextMessage("user", "Answer now, with what you've found."))
			if flattened {
				req.Tools, req.ToolChoice = nil, ""
			}
		}
		var thinkingSince time.Time
		wrote := false
		endThinking := func() {
			if !thinkingSince.IsZero() {
				s := int(math.Ceil(time.Since(thinkingSince).Seconds()))
				l.step(fmt.Sprintf("Thought for %ds", s), false)
				thinkingSince = time.Time{}
			}
		}
		req.OnReasoning = func(string) {
			if thinkingSince.IsZero() && !wrote {
				thinkingSince = time.Now()
				l.step("Thinking…", true)
			}
		}
		if l.Wrap != nil {
			req = l.Wrap(req)
		}
		reply, err := l.Client.ChatStreamFull(callCtx, req, func(delta string) error {
			if !wrote {
				endThinking()
				wrote = true
				if l.Writing != nil {
					l.Writing()
				}
			}
			if l.Delta != nil {
				l.Delta(delta)
			}
			return nil
		})
		endThinking()
		if err != nil && errors.Is(err, llm.ErrStreamCut) && !wrote && retries > 0 && ctx.Err() == nil {
			// The endpoint dropped a long round before any answer text:
			// nothing reached the student, so ask again.
			retries--
			round--
			l.step("Connection dropped · asking again", false)
			continue
		}
		if err != nil {
			return err
		}
		if len(reply.ToolCalls) == 0 || final {
			if wrote {
				return nil
			}
			// Told to answer, it called a tool anyway (Gemini does, with
			// tool calls in its history even when told none): ask once more
			// with the work so far as plain text, no tool turns left in it.
			if final && len(reply.ToolCalls) > 0 && !flattened && ctx.Err() == nil {
				flattened = true
				msgs = flatten(msgs)
				continue
			}
			// A round that only thought: no answer and no tool to call.
			// It happens now and then; asked, the model writes it.
			if nudges > 0 && ctx.Err() == nil {
				nudges--
				msgs = append(msgs, llm.AssistantToolMessage(reply), llm.TextMessage("user", "You stopped without writing your answer. Write it now."))
				continue
			}
			return ErrNoAnswer
		}
		if wrote && l.Delta != nil {
			// Whatever it said before reaching for a tool ends its line.
			l.Delta("\n")
		}
		if wrote && l.Aside != nil {
			l.Aside()
		}
		msgs = append(msgs, llm.AssistantToolMessage(reply))
		var images []llm.Part
		for _, call := range reply.ToolCalls {
			l.calling(call.Function.Name)
			result, img := l.tool(ctx, call)
			l.calling("")
			if ctx.Err() != nil {
				return fmt.Errorf("stopped: %w", ctx.Err())
			}
			msgs = append(msgs, llm.ToolMessage(call.ID, result))
			images = append(images, img...)
		}
		if len(images) > 0 {
			// Tool results are text; pages to look at come as the next
			// user message.
			content := llm.PartsContent(llm.TextPart("The pages you asked to look at:"))
			for _, p := range images {
				content.AppendPart(p)
			}
			msgs = append(msgs, llm.Message{Role: "user", Content: content})
		}
		if l.Round != nil {
			l.Round(msgs)
		}
	}
}

// flatten is a conversation with its tool rounds written out as text:
// the first message as it was, then one user message with each call and
// its result, and the pages looked at. A model with no tool turns in front
// of it has nothing to call.
func flatten(msgs []llm.Message) []llm.Message {
	if len(msgs) == 0 {
		return msgs
	}
	var b strings.Builder
	b.WriteString("Your work so far, call by call:\n")
	var images []llm.Part
	for _, m := range msgs[1:] {
		switch m.Role {
		case "assistant":
			if t := strings.TrimSpace(m.Content.Text()); t != "" {
				fmt.Fprintf(&b, "\nYou wrote: %s\n", t)
			}
			for _, c := range m.ToolCalls {
				fmt.Fprintf(&b, "\nYou called %s(%s)\n", c.Function.Name, c.Function.Arguments)
			}
		case "tool":
			fmt.Fprintf(&b, "Result:\n%s\n", m.Content.Text())
		default:
			if t := m.Content.Text(); t != "" {
				fmt.Fprintf(&b, "\n%s\n", t)
			}
			for _, p := range m.Content.Parts() {
				if p.Type == "text" {
					fmt.Fprintf(&b, "\n%s\n", p.Text)
				} else {
					images = append(images, p)
				}
			}
		}
	}
	b.WriteString("\nThe tools are gone now. Write your answer from this work.")
	content := llm.PartsContent(llm.TextPart(b.String()))
	for _, p := range images {
		content.AppendPart(p)
	}
	return []llm.Message{msgs[0], {Role: "user", Content: content}}
}

// cutRetries is how many cut-off rounds one run asks again.
const cutRetries = 2

// emptyNudges is how many times one run asks again after a round that
// ended with neither an answer nor a tool call.
const emptyNudges = 1

func (l *Loop) calling(tool string) {
	if l.Calling != nil {
		l.Calling(tool)
	}
}

func (l *Loop) step(label string, running bool) {
	if l.Step != nil {
		l.Step(label, running)
	}
}

// Prompt is how to use the tools, for a system prompt.
const Prompt = `Tools. Use the book: search_pages to find where it covers something, read_page to read it,
view_page when a figure, a table or the layout matters. Do every calculation with compute, and
every system of linear equations with solve_linear, rather than in your head: they are exact, and
a guide with a wrong number in it is worse than none. Pages you give or get are printed page
numbers.`
