// Package agent is the tutor's hands: the tools a model uses on a book
// (search it, read a page, look at a page, compute) and the loop that
// runs them. Ask and homework walkthroughs both write through it, so a
// guide checks its arithmetic exactly as an answer does.
package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/mathx"
	"github.com/jackt/pset/internal/pagenum"
)

// Tools are as few as cover what a student needs. Pages are the printed
// numbers the model sees in the book and cites; the library speaks PDF
// pages, so each tool converts once.
var Tools = []llm.Tool{
	llm.NewTool("search_pages", "Search the book for pages about something. Returns the best pages with a snippet of each.",
		json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"What to look for, in a few words."}},"required":["query"]}`)),
	llm.NewTool("read_page", "Read the text of a page, or of up to three pages in a row.",
		json.RawMessage(`{"type":"object","properties":{"page":{"type":"integer","description":"The printed page number."},"to":{"type":"integer","description":"The last page, to read a range."}},"required":["page"]}`)),
	llm.NewTool("view_page", "Look at a page as an image: for figures, diagrams, tables, or text the page's text layer garbles.",
		json.RawMessage(`{"type":"object","properties":{"page":{"type":"integer","description":"The printed page number."}},"required":["page"]}`)),
	llm.NewTool("compute", "Evaluate arithmetic expressions exactly: fractions stay fractions. Use it for every calculation instead of doing it in your head, and send every expression you need in one call: each comes back on its own line, numbered. Syntax: + - * / ^, parentheses, sqrt, exp, ln, log10, sin, cos, tan, pi, e.",
		json.RawMessage(`{"type":"object","properties":{"expressions":{"type":"array","items":{"type":"string"},"description":"The expressions, as many as you need."},"expression":{"type":"string","description":"A single expression; use expressions for several."}}}`)),
	llm.NewTool("solve_linear", "Solve a system of linear equations A x = b exactly. Each entry of A and b is itself an expression (fractions, sqrt, j for the imaginary unit).",
		json.RawMessage(`{"type":"object","properties":{"a":{"type":"array","items":{"type":"array","items":{"type":"string"}},"description":"The coefficient matrix, row by row."},"b":{"type":"array","items":{"type":"string"},"description":"The right-hand side."}},"required":["a","b"]}`)),
}

const maxReadPages = 3

// Tool is a tool a caller adds to the loop: its definition, and what a
// call to it answers. Its steps on the feed are its own to make.
type Tool struct {
	Def llm.Tool
	Run func(ctx context.Context, args string) string
}

// tool runs one call and returns what to tell the model, plus any page
// images it should see. Every call is a step on the feed.
func (l *Loop) tool(ctx context.Context, call llm.ToolCall) (string, []llm.Part) {
	for _, t := range l.Extra {
		if t.Def.Function.Name == call.Function.Name {
			return t.Run(ctx, call.Function.Arguments), nil
		}
	}
	if l.Memory != nil && l.Student {
		switch call.Function.Name {
		case "remember":
			return l.remember(ctx, call.Function.Arguments), nil
		case "forget":
			return l.forget(ctx, call.Function.Arguments), nil
		}
	}
	var args struct {
		Query       string     `json:"query"`
		Page        int        `json:"page"`
		To          int        `json:"to"`
		Expression  string     `json:"expression"`
		Expressions []string   `json:"expressions"`
		A           [][]string `json:"a"`
		B           []string   `json:"b"`
	}
	if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
		return "Error: the arguments weren't valid JSON.", nil
	}
	b := l.Book
	switch call.Function.Name {
	case "search_pages":
		q := strings.TrimSpace(args.Query)
		l.step(fmt.Sprintf("Searching ‘%s’…", q), true)
		hits, err := l.Library.Search(ctx, b.ID, q, 6)
		if err != nil {
			l.step(fmt.Sprintf("Searched ‘%s’ · failed", q), false)
			return "Error: search failed: " + err.Error(), nil
		}
		var out strings.Builder
		fmt.Fprintf(&out, "Pages matching %q, best first:\n", q)
		for _, p := range hits {
			text, _ := l.Library.PageText(ctx, b.ID, p)
			fmt.Fprintf(&out, "\n%s:\n%s\n", pageName(p, b.Pages), snippet(text, q))
		}
		l.step(fmt.Sprintf("Searched ‘%s’ · %s", q, plural(len(hits), "page")), false)
		return out.String(), nil

	case "read_page":
		from, to := args.Page, args.To
		if to < from {
			to = from
		}
		to = min(to, from+maxReadPages-1)
		label := "p. " + fmt.Sprint(from)
		if to > from {
			label = fmt.Sprintf("p. %d–%d", from, to)
		}
		l.step("Reading "+label+"…", true)
		var out strings.Builder
		for p := from; p <= to; p++ {
			pdf, bad := b.pdf(p)
			if bad != "" {
				fmt.Fprintf(&out, "p. %d: %s\n", p, bad)
				continue
			}
			text, _ := l.Library.PageText(ctx, b.ID, pdf)
			fmt.Fprintf(&out, "p. %d:\n%s\n\n", p, clip(text, 5000))
		}
		l.step("Read "+label, false)
		return out.String(), nil

	case "view_page":
		p := args.Page
		l.step(fmt.Sprintf("Looking at p. %d…", p), true)
		pdf, bad := b.pdf(p)
		if bad != "" {
			l.step(fmt.Sprintf("Looked for p. %d · not in the book", p), false)
			return bad, nil
		}
		if l.seen[pdf] {
			// The same image again would add nothing but another look.
			l.step(fmt.Sprintf("Looked at p. %d · already in view", p), false)
			return fmt.Sprintf("You already have p. %d as an image above: look at it there.", p), nil
		}
		img, err := l.Library.PageJPEG(ctx, b.ID, pdf, 1400)
		if err != nil {
			l.step(fmt.Sprintf("Looked at p. %d · couldn't render it", p), false)
			return "Error: the page couldn't be rendered.", nil
		}
		l.step(fmt.Sprintf("Looked at p. %d", p), false)
		if l.seen != nil {
			l.seen[pdf] = true
		}
		return fmt.Sprintf("The image of p. %d follows.", p), []llm.Part{
			llm.TextPart(fmt.Sprintf("p. %d:", p)),
			llm.ImagePart("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(img)),
		}

	case "compute":
		if len(args.Expressions) > 0 {
			exprs := args.Expressions
			if e := strings.TrimSpace(args.Expression); e != "" {
				exprs = append([]string{e}, exprs...)
			}
			l.step(fmt.Sprintf("Computing %s…", plural(len(exprs), "expression")), true)
			var out strings.Builder
			for i, e := range exprs {
				e = strings.TrimSpace(e)
				if v, err := mathx.Eval(e); err != nil {
					fmt.Fprintf(&out, "%d. %s = Error: %v\n", i+1, e, err)
				} else {
					fmt.Fprintf(&out, "%d. %s = %s\n", i+1, e, v.String())
				}
			}
			l.step(fmt.Sprintf("Computed %s", plural(len(exprs), "expression")), false)
			return out.String(), nil
		}
		e := strings.TrimSpace(args.Expression)
		l.step("Computing…", true)
		v, err := mathx.Eval(e)
		if err != nil {
			l.step("Computed · error", false)
			return "Error: " + err.Error(), nil
		}
		l.step("Computed "+clip(e, 40)+" = "+clip(v.String(), 30), false)
		return v.String(), nil

	case "solve_linear":
		l.step(fmt.Sprintf("Solving %s…", plural(len(args.B), "equation")), true)
		xs, err := mathx.SolveLinear(args.A, args.B)
		if err != nil {
			l.step("Solved · error", false)
			return "Error: " + err.Error(), nil
		}
		var out strings.Builder
		for i, x := range xs {
			fmt.Fprintf(&out, "x%d = %s\n", i+1, x.String())
		}
		l.step(fmt.Sprintf("Solved %s", plural(len(xs), "equation")), false)
		return out.String(), nil
	}
	return "Error: there's no tool called " + call.Function.Name + ".", nil
}

func pageName(pdf int, m pagenum.Map) string {
	if p, ok := m.Printed(pdf); ok {
		return fmt.Sprintf("p. %d", p)
	}
	return fmt.Sprintf("front matter (not citable, PDF page %d)", pdf)
}

// snippet is a window of a page around the first word of the query it
// contains, or its opening.
func snippet(text, query string) string {
	lower := strings.ToLower(text)
	at := -1
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if len(w) > 2 {
			if i := strings.Index(lower, w); i >= 0 {
				at = i
				break
			}
		}
	}
	start := max(0, at-150)
	if at < 0 {
		start = 0
	}
	end := min(len(text), start+400)
	return strings.Join(strings.Fields(text[start:end]), " ")
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

// PageName, Snippet and Clip are how the tools name a page, quote where a
// query's words are on it, and cut a long text, for a caller's own tools
// (Loop.Extra) to answer as these do.
func PageName(pdf int, m pagenum.Map) string { return pageName(pdf, m) }

// Snippet is a window of a page around the query's words.
func Snippet(text, query string) string { return snippet(text, query) }

// Clip cuts s to n characters, marked where it was cut.
func Clip(s string, n int) string { return clip(s, n) }
