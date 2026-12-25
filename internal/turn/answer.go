package turn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackt/pset/internal/agent"
	"github.com/jackt/pset/internal/ask"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/pagenum"
	"github.com/jackt/pset/internal/remember"
	"github.com/jackt/pset/internal/runner"
)

// lastAnswer is how long a question waits to look again while another in its
// course is still being answered: one cleared or stopped a moment ago, or one
// that Undo brought back.
const lastAnswer = time.Second

// claim takes the course for a turn: one answer at a time, whatever Undo
// brings back.
func (s *Service) claim(courseID, turnID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, taken := s.answering[courseID]; taken {
		return false
	}
	s.answering[courseID] = turnID
	return true
}

func (s *Service) release(courseID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.answering, courseID)
}

// answer is one turn being answered.
type answer struct {
	s   *Service
	run *runner.Run
	t   Turn
	w   *document.Writer
	// tool is the one being called now, as the page names it.
	tool string
	// kept is true while an earlier run's answer (stopped, or failed part
	// way) still stands: its blocks, its tools' lines and the book it cites
	// go together, and are replaced together once this run has a block.
	kept bool
	// calls is how many the loop has made, and wrote that some of the
	// answer's text came.
	calls int
	wrote bool
}

// paid says this run bought something a new one would buy again: a round of
// the loop that was finished (it made another call after it), or some of the
// answer. A last try cut off counts too: the provider was given its tries,
// and each cut may have been paid for.
func (a *answer) paid(err error) bool {
	return a.wrote || a.calls > 1 || (errors.Is(err, llm.ErrStreamCut) && a.run.Attempt >= runner.Tries)
}

// answerStep is a turn's one step. It starts from the question every time:
// an answer cut short by PSet closing is written again, not carried on, as
// the old tutor's was. What an earlier run wrote stands until this one has
// something to put in its place, so a try that fails at once loses nothing.
func (s *Service) answerStep(ctx context.Context, run *runner.Run) error {
	t, err := s.Get(ctx, run.SubjectID)
	if err != nil {
		return err
	}
	if !s.claim(t.CourseID, t.ID) {
		return runner.Later(lastAnswer, "Waiting for the last answer to end")
	}
	defer s.release(t.CourseID)
	a := &answer{s: s, run: run, t: t}
	err = a.write(llm.WithSession(ctx, "ask-"+t.CourseID))
	switch {
	case ctx.Err() != nil && !runner.Stopped(ctx):
		// PSet is closing, or the question was cleared: it runs again from
		// the start, so nothing is settled.
		return fmt.Errorf("stopped: %w", ctx.Err())
	case err == nil && !runner.Stopped(ctx):
		return a.w.Done()
	}
	// Failed, or stopped by the student: what was written stays.
	if a.w == nil {
		ctx := context.WithoutCancel(ctx)
		cleanup.Log("ask: end an answer that never started",
			run.Write(ctx, func(tx *sql.Tx) error { return markStopped(ctx, tx, t.ID) }))
	} else {
		cleanup.Log("ask: end an answer part way", a.w.Stop())
	}
	if runner.Stopped(ctx) {
		return fmt.Errorf("stopped: %w", ctx.Err())
	}
	if a.paid(err) {
		return runner.Spent(ask.Unanswered.Wrap(err))
	}
	return ask.Unanswered.Wrap(err)
}

// write runs the old tutor's loop over the course's materials, its reply
// going to the document as it streams.
func (a *answer) write(ctx context.Context) error {
	s := a.s
	lib := s.c.Materials.Books()
	picked, rest, ok, err := s.pick(ctx, a.t)
	if err != nil {
		return err
	}
	// In a course with nothing to read, a book of no pages.
	var book homework.Book
	if ok {
		if book, err = lib.Book(ctx, picked.versionID); err != nil {
			return err
		}
	} else if err := s.c.Store.DB.QueryRowContext(ctx, `SELECT name FROM courses WHERE id = ?`, a.t.CourseID).Scan(&book.Title); err != nil {
		return errs.Database.Wrap(err)
	}
	if err := a.begin(ctx, book.ID); err != nil {
		return err
	}
	client, err := a.run.Client(ctx)
	if err != nil {
		return err
	}
	name := ""
	if s.c.Name != nil {
		name = s.c.Name(ctx)
	}
	msgs, err := a.messages(ctx, lib)
	if err != nil {
		return err
	}
	loop := &agent.Loop{
		Client: client, Model: s.c.ChatModel, Library: lib, Rounds: ask.MaxRounds,
		Book:    agent.Book{ID: book.ID, Title: book.Title, PageCount: book.PageCount, Pages: book.Pages},
		System:  ask.SystemPrompt(book.Title, name),
		Memory:  s.c.Memories.Notebook(a.t.CourseID).ForTurn(a.t.ID, func(m remember.Memory, action string) { a.remembered(ctx, m, action) }),
		Student: true,
		// A cut is the runner's to try again (see paid).
		LeaveCuts: true,
		Wrap: func(req llm.ChatRequest) llm.ChatRequest {
			a.calls++
			return a.run.Request(req)
		},
		Calling: func(tool string) { a.tool = toolNames[tool] },
		Step:    func(label string, running bool) { a.step(ctx, label, running) },
	}
	switch {
	case !ok:
		loop.System += "\n\n" + nothingToRead
	case len(rest) > 0:
		o := &others{s: s, lib: lib, step: loop.Step}
		for _, m := range rest {
			b, err := lib.Book(ctx, m.versionID)
			if err != nil {
				return err
			}
			o.books = append(o.books, b)
		}
		loop.System += "\n\n" + o.prompt()
		loop.Extra = o.tools()
	}
	a.w = s.c.Documents.Write(ctx, a.t.AnswerID, doc.Options{
		Mode: doc.Ask, Pages: book.Pages, PageCount: book.PageCount,
		Model: client.MechanicalWrapped(s.c.ChatModel, a.run.Request),
	})
	a.w.With(func(tx *sql.Tx) error { return a.writeTools(context.WithoutCancel(ctx), tx) })
	loop.Delta = func(text string) {
		a.wrote = true
		a.w.Feed(text)
		a.kept = a.kept && a.w.Holds()
	}
	err = loop.Run(ctx, msgs)
	a.w.Finish()
	a.kept = a.kept && a.w.Holds()
	if err == nil && a.kept {
		// Nothing that can be read: the earlier answer stands, not answered
		// again.
		return agent.ErrNoAnswer
	}
	return err
}

// begin marks the answer as being written, from this book. An earlier run's
// blocks and tools stay as they are for now (kept).
func (a *answer) begin(ctx context.Context, versionID string) error {
	a.t.VersionID, a.t.Tools = versionID, []ToolUse{}
	err := a.run.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET state = 'writing' WHERE id = ?`, a.t.AnswerID)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		return errs.Database.Of(tx.QueryRowContext(ctx, `SELECT blocks != '[]' FROM documents WHERE id = ?`, a.t.AnswerID).Scan(&a.kept))
	})
	if err != nil {
		return err
	}
	return a.saveTools(ctx)
}

// toolNames is each tool of the loop as the page names it (ToolUse.Tool).
var toolNames = map[string]string{
	"search_pages": "search", "search_materials": "search",
	"read_page": "read_pages", "view_page": "read_pages", "read_material": "read_pages",
	"compute": "compute", "solve_linear": "compute",
	"remember": "remember", "forget": "remember",
}

// step shows what the loop is doing now, and keeps each tool's line once it
// is done, after the blocks written so far. Thinking is only ever shown
// while it goes (K17).
func (a *answer) step(ctx context.Context, label string, running bool) {
	if running {
		a.run.Activity(label)
		return
	}
	if a.tool == "" {
		return
	}
	a.t.Tools = append(a.t.Tools, ToolUse{Tool: a.tool, Label: label, After: a.w.Len()})
	cleanup.Log("ask: save a tool's line", a.saveTools(ctx))
}

func (a *answer) remembered(ctx context.Context, m remember.Memory, action string) {
	r := Remembered{MemoryID: m.ID, Text: m.Text, Forgotten: m.RemovedAt != "", Action: action}
	// Corrected or forgotten again in the same answer, it is one row, which
	// takes back the last of the two.
	if i := slices.IndexFunc(a.t.Remembered, func(old Remembered) bool { return old.MemoryID == m.ID }); i >= 0 {
		a.t.Remembered[i] = r
	} else {
		a.t.Remembered = append(a.t.Remembered, r)
	}
	ctx = context.WithoutCancel(ctx) // it is remembered: a Stop now doesn't lose its Undo
	raw, err := json.Marshal(a.t.Remembered)
	if err == nil {
		err = a.run.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE turns SET remembered = ? WHERE id = ?`, string(raw), a.t.ID)
			return errs.Database.Of(err)
		})
	}
	cleanup.Log("ask: save what was remembered", err)
}

// saveTools writes what this run did and the book it reads, unless an
// earlier run's answer still stands. A tool that ran as Stop landed is still
// said.
func (a *answer) saveTools(ctx context.Context) error {
	if a.kept {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	return a.run.Write(ctx, func(tx *sql.Tx) error { return a.writeTools(ctx, tx) })
}

func (a *answer) writeTools(ctx context.Context, tx *sql.Tx) error {
	raw, err := json.Marshal(a.t.Tools)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE turns SET version_id = ?, tools = ? WHERE id = ?`, a.t.VersionID, string(raw), a.t.ID)
	return errs.Database.Of(err)
}

// messages is the conversation before this question, and the question with
// its pictures.
func (a *answer) messages(ctx context.Context, lib homework.Library) ([]llm.Message, error) {
	msgs, err := a.history(ctx, lib)
	if err != nil {
		return nil, err
	}
	text := a.t.Question
	if ab := a.t.About; ab != nil {
		text = ask.QuestionText(text, ab.Label, ab.Text, 0)
	}
	if len(a.t.Images) == 0 {
		return append(msgs, llm.TextMessage("user", text)), nil
	}
	content := llm.PartsContent()
	if text != "" {
		content.AppendPart(llm.TextPart(text))
	}
	for _, img := range a.t.Images {
		data, typ, err := a.s.Image(ctx, img.ID)
		if err != nil {
			return nil, err
		}
		content.AppendPart(llm.ImagePart(dataURL(data, typ)))
	}
	return append(msgs, llm.Message{Role: "user", Content: content}), nil
}

// history is the last few questions before this one with an answer, whole or
// stopped. Their pictures are not sent again, only said to have been there.
func (a *answer) history(ctx context.Context, lib homework.Library) ([]llm.Message, error) {
	rows, err := a.s.c.Store.DB.QueryContext(ctx, `SELECT t.question, t.about, t.version_id, d.blocks,
			(SELECT count(*) FROM images i WHERE i.turn_id = t.id)
		FROM turns t JOIN documents d ON d.id = t.answer_id
			JOIN steps s ON s.subject_kind = 'turn' AND s.subject_id = t.id
		WHERE t.course_id = ?2 AND t.removed_at = '' AND s.state IN ('done', 'stopped') AND d.blocks != '[]' AND `+earlier+`
		ORDER BY t.created_at DESC, t.rowid DESC LIMIT ?1`, ask.HistoryTurns, a.t.CourseID, a.t.ID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	type past struct {
		question, versionID string
		about               *About
		blocks              []doc.Block
		images              int
	}
	var turns []past
	for rows.Next() {
		var p past
		var about, blocks string
		if err := rows.Scan(&p.question, &about, &p.versionID, &blocks, &p.images); err != nil {
			return nil, errs.Database.Of(errors.Join(err, rows.Close()))
		}
		if err := errors.Join(json.Unmarshal([]byte(about), &p.about), json.Unmarshal([]byte(blocks), &p.blocks)); err != nil {
			return nil, errs.Data.Of(errors.Join(err, rows.Close()))
		}
		turns = append(turns, p)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, errs.Database.Wrap(err)
	}
	slices.Reverse(turns)
	// Each answer's citations go back on its own book's printed pages.
	pages := map[string]pagenum.Map{"": {}}
	var msgs []llm.Message
	for _, p := range turns {
		if _, ok := pages[p.versionID]; !ok {
			b, err := lib.Book(ctx, p.versionID)
			if err != nil {
				return nil, err
			}
			pages[p.versionID] = b.Pages
		}
		text := p.question
		if p.about != nil {
			text = ask.QuestionText(text, p.about.Label, p.about.Text, ask.HistoryAbout)
		}
		if p.images > 0 {
			text += "\n\n(The student sent a picture with this.)"
		}
		msgs = append(msgs, llm.TextMessage("user", text), llm.TextMessage("assistant", doc.ModelLines(p.blocks, pages[p.versionID])))
	}
	return msgs, nil
}
