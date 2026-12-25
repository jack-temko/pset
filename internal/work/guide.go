package work

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
)

// A problem's guide is its question's guide step, written block by block
// into its document, then its check step (track 5c): the old writer and
// Checker, word for word. Neither runs until asked for: guides are written
// three ahead (D9, writeAhead), and one is asked for by opening its problem
// (D10, question.guide). The guide asks for the check as it starts, so the
// check's own solve runs beside it (A5).

// ahead is how many problems not done have their guides written before the
// student opens them.
const ahead = 3

// checkLimit is the limit checks count against: their own, not their
// model's. A check spends most of its run waiting for the guide, and the
// model is the Reader's too: two checks waiting would hold up every
// reading.
const checkLimit = "check"

// writeAhead asks for the guides of the next three problems not done of
// every set these things are, or are in: after a problem is added, done,
// moved, removed or brought back. A guide out of date or failed is not
// asked for again (D6: nothing is spent unasked), and a set turned in has
// none ahead.
func (s *Service) writeAhead(ctx context.Context, things ...store.Thing) error {
	seen := map[string]bool{}
	var due []string
	for _, t := range things {
		setID := t.ID
		switch t.Kind {
		case change.ResourceSet:
		case change.ResourceQuestion:
			err := s.c.Store.DB.QueryRowContext(ctx, `SELECT set_id FROM questions WHERE id = ?`, t.ID).Scan(&setID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return errs.Database.Wrap(err)
			}
		default:
			continue
		}
		if seen[setID] {
			continue
		}
		seen[setID] = true
		rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT q.id FROM (
				SELECT q.id, q.position FROM questions q JOIN sets t ON t.id = q.set_id
				WHERE q.set_id = ?1 AND q.removed_at = '' AND q.done_at = '' AND t.turned_in_at = '' AND `+store.Visible(change.ResourceSet, "?1")+`
				ORDER BY q.position, q.created_at, q.id LIMIT ?2) q
			JOIN steps s ON s.subject_kind = 'question' AND s.subject_id = q.id AND s.name = 'guide' AND s.state = 'not_asked'
			ORDER BY q.position`, setID, ahead)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		ids, err := scanIDs(rows)
		if err != nil {
			return err
		}
		due = append(due, ids...)
	}
	if len(due) == 0 {
		return nil
	}
	err := s.c.Store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, id := range due {
			if err := s.c.Runner.Ask(ctx, tx, change.ResourceQuestion, id, step.NameGuide, runner.PriorityOwn); err != nil {
				return err
			}
		}
		return nil
	})
	s.c.Runner.Wake()
	return err
}

// guide asks for a problem's guide, ahead of those PSet writes on its own:
// opening the problem asks for one not asked for yet, and only the student's
// Rewrite writes again one out of date or that failed.
func (s *Service) guide(ctx context.Context, do *action.Do, in QuestionGuide) error {
	if s.c.Runner == nil {
		return errs.Unexpected.Wrap(errors.New("work: a guide needs the runner"))
	}
	err := do.Write(ctx, change.ResourceQuestion, in.ID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceQuestion, in.ID, "problem"); err != nil {
			return err
		}
		var state string
		var priority int
		err := tx.QueryRowContext(ctx, `SELECT state, priority FROM steps WHERE subject_kind = 'question' AND subject_id = ? AND name = 'guide'`, in.ID).
			Scan(&state, &priority)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		switch step.State(state) {
		case step.StateNotAsked:
		case step.StateOutOfDate, step.StateFailed:
			if !in.Rewrite {
				return action.ErrUnchanged
			}
		case step.StateWaiting, step.StateRetrying:
			if priority >= runner.PriorityOpened {
				return action.ErrUnchanged
			}
		default:
			return action.ErrUnchanged
		}
		return s.c.Runner.Ask(ctx, tx, change.ResourceQuestion, in.ID, step.NameGuide, runner.PriorityOpened)
	})
	s.c.Runner.Wake()
	return err
}

// guideInput is what a guide is written from: a change to it puts the guide
// out of date. Of the figures' reading only a corrected one counts: one PSet
// made follows from the find, and the guide's own check_reading may change
// it while it writes, which must not put that same guide out of date.
func (s *Service) guideInput(ctx context.Context, d *sql.DB, id string) (string, error) {
	var raw, courseID string
	err := d.QueryRowContext(ctx, `SELECT t.course_id, json_array(q.text, q.label, q.notes, q.find,
			(SELECT json_array(f.version_id, f.page, f.earlier_id, f.label, f.statement, f.figures) FROM finds f WHERE f.question_id = q.id AND f.removed_at = ''),
			(SELECT r.lines FROM readings r WHERE r.question_id = q.id AND r.removed_at = '' AND r.corrected = 1))
		FROM questions q JOIN sets t ON t.id = q.set_id WHERE q.id = ?`, id).Scan(&courseID, &raw)
	if err != nil {
		return "", errs.Database.Wrap(err)
	}
	prefs, err := s.preferences(ctx, courseID)
	if err != nil || len(prefs) == 0 {
		return raw, err
	}
	more, err := json.Marshal(prefs)
	return raw + string(more), errs.Data.Of(err)
}

// preferences is how the student wants guides written in a course.
func (s *Service) preferences(ctx context.Context, courseID string) ([]string, error) {
	if s.c.Preferences == nil {
		return nil, nil
	}
	return s.c.Preferences(ctx, courseID)
}

// brief is what a problem's guide is written and checked from, and the
// version whose pages the writer reads: the one it was found in, else the
// course's textbook; empty with neither.
type brief struct {
	problem             homework.GuideProblem
	versionID, courseID string
}

func (s *Service) brief(ctx context.Context, id string) (brief, error) {
	q, err := s.loadQuestion(ctx, id)
	if err != nil {
		return brief{}, err
	}
	b := brief{courseID: q.courseID, problem: homework.GuideProblem{ID: id, Label: q.label, Statement: runsOf(q.text), Typed: !q.find}}
	p := &b.problem
	var notes string
	if err := s.c.Store.DB.QueryRowContext(ctx, `SELECT notes FROM questions WHERE id = ?`, id).Scan(&notes); err != nil {
		return b, errs.Database.Wrap(err)
	}
	if err := json.Unmarshal([]byte(notes), &p.Notes); err != nil {
		return b, errs.Data.Wrap(err)
	}
	f, ok, err := s.placedFind(ctx, id)
	if err != nil {
		return b, err
	}
	if f.findID != "" && len(f.statement) > 0 {
		p.Statement = f.statement
	}
	if f.label != "" {
		p.Label = f.label
	}
	if !ok {
		ids, err := s.textbooks(ctx, q)
		if err == nil && len(ids) > 0 {
			b.versionID = ids[0]
		}
		return b, err
	}
	b.versionID, p.Page, p.Figures = f.versionID, &f.page, f.figures
	var lines string
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT lines, corrected FROM readings WHERE question_id = ? AND removed_at = ''`, id).
		Scan(&lines, &p.ReadingCorrected)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return b, nil
	case err != nil:
		return b, errs.Database.Wrap(err)
	}
	return b, errs.Data.Of(json.Unmarshal([]byte(lines), &p.Reading))
}

// guideBook is the version a guide reads, as a book; the empty book for
// none.
func (s *Service) guideBook(ctx context.Context, b brief) (homework.Library, homework.Book, error) {
	lib := s.c.Materials.Books()
	if b.versionID == "" {
		return lib, homework.Book{}, nil
	}
	book, err := lib.Book(ctx, b.versionID)
	return lib, book, err
}

// guideRounds is a guide's tool rounds as they are saved with its document,
// with what it was being written from: rounds on a problem since changed are
// not carried on.
type guideRounds struct {
	Inputs string        `json:"inputs"`
	Rounds []llm.Message `json:"rounds"`
}

func (s *Service) guideStep(ctx context.Context, run *runner.Run) error {
	id := run.SubjectID
	// One session for the guide's rounds and repairs: they stay on one
	// host, whose cache has the rounds before.
	ctx = llm.WithSession(ctx, "question-"+id+"-guide")
	inputs, err := s.guideInput(ctx, s.c.Store.DB, id)
	if err != nil {
		return err
	}
	b, err := s.brief(ctx, id)
	if err != nil {
		return err
	}
	if b.versionID != "" {
		if busy, err := s.reading(ctx, []string{b.versionID}, ""); err != nil || busy {
			if err == nil {
				err = runner.Later(readingWait, "Waiting for the textbook to be read in")
			}
			return err
		}
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return err
	}
	lib, book, err := s.guideBook(ctx, b)
	if err != nil {
		return err
	}
	var docID string
	err = run.Write(ctx, func(tx *sql.Tx) (err error) {
		if docID, err = document.Create(ctx, tx, change.ResourceQuestion, id); err != nil {
			return err
		}
		if run.Attempt > 1 {
			// Its solve is paid for, and asking starts the check's count
			// of tries over: a guide that keeps failing asks once, and
			// again only when it is done.
			return nil
		}
		return s.askCheck(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	s.c.Runner.Wake()
	var saved guideRounds
	if err := s.c.Documents.Rounds(ctx, docID, &saved); err != nil || saved.Inputs != inputs {
		// None, unreadable, or on the problem as it was: from the start.
		saved = guideRounds{Inputs: inputs}
	}

	before, _, err := s.c.Documents.Of(ctx, change.ResourceQuestion, id)
	if err != nil {
		return err
	}
	// The try being written; one before the first, to end the document by
	// if the guide fails before a try is opened.
	w := s.c.Documents.Write(ctx, docID, doc.Options{})
	run.Activity("Writing the guide")
	blocks, err := homework.WriteGuide(ctx, m, lib, book, b.problem, homework.GuideHooks{
		Open: func(opt doc.Options) homework.GuideDocument {
			// A try given up (no hint, no answer) is not what the next one
			// falls back on: the guide before it is.
			w.Reset()
			w = s.c.Documents.Write(ctx, docID, opt)
			return w
		},
		Rounds: saved.Rounds,
		SaveRounds: func(rounds []llm.Message) {
			if err := s.c.Documents.SaveRounds(ctx, docID, guideRounds{inputs, rounds}); err != nil {
				slog.Warn("guide: save its rounds", "question", id, "err", err)
			}
		},
		Reread:      func(lines, doubts []string) { s.saveReread(ctx, run, id, lines, doubts) },
		Preferences: func(ctx context.Context) ([]string, error) { return s.preferences(ctx, b.courseID) },
		Activity:    run.Activity,
	})
	if ctx.Err() != nil {
		// PSet is closing, or the problem was removed: it carries on from
		// its last round, the document still being written.
		return fmt.Errorf("stopped: %w", ctx.Err())
	}
	if err != nil {
		if before.State == document.StateDone {
			// The whole guide it was to replace is worth more than the
			// part of this one there is.
			w.Reset()
		}
		cleanup.Log("guide: end the document", w.Stop())
		return err
	}
	return run.Write(ctx, func(tx *sql.Tx) error {
		if err := document.Save(ctx, tx, docID, document.StateDone, blocks, nil); err != nil {
			return err
		}
		// Asked again: a check that gave up on this guide's last run, as
		// this one started, is not left behind.
		return s.askCheck(ctx, tx, id)
	})
}

// askCheck asks for a guide's check, at the guide's own priority.
func (s *Service) askCheck(ctx context.Context, tx *sql.Tx, questionID string) error {
	var priority int
	if err := tx.QueryRowContext(ctx, `SELECT priority FROM steps WHERE subject_kind = 'question' AND subject_id = ? AND name = 'guide'`, questionID).
		Scan(&priority); err != nil {
		return errs.Database.Wrap(err)
	}
	return s.c.Runner.Ask(ctx, tx, change.ResourceQuestion, questionID, step.NameCheck, priority)
}

// saveReread keeps the reading the guide's writer had made again, unless
// the student corrected it meanwhile.
func (s *Service) saveReread(ctx context.Context, run *runner.Run, questionID string, lines, doubts []string) {
	l, err := json.Marshal(runLists(lines))
	if err == nil {
		var d []byte
		if d, err = json.Marshal(runLists(doubts)); err == nil {
			err = run.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE readings SET lines = ?, doubts = ? WHERE question_id = ? AND corrected = 0 AND removed_at = ''`,
					string(l), string(d), questionID)
				return errs.Database.Of(err)
			})
		}
	}
	if err != nil {
		slog.Warn("guide: save the reading made again", "question", questionID, "err", err)
	}
}

// guideLook is how often a check looks whether its guide is written.
const guideLook = 500 * time.Millisecond

// guideDone waits for a problem's guide: true once it is written, false
// when it is not on its way (it failed, waits on the student, or went out of
// date).
func (s *Service) guideDone(ctx context.Context, questionID string) (bool, error) {
	for {
		var state string
		var under bool
		// Not stepsUnder: a guide waiting for a key may wait for days, and
		// one let run again while the provider fails (probes) waits up to
		// half an hour. This run would be held open with it; the guide asks
		// for its check again when it is done.
		err := s.c.Store.DB.QueryRowContext(ctx, `SELECT state, state = 'running' OR (state = 'retrying' AND probes = 0) OR (state = 'waiting' AND incident_id = '') FROM steps
			WHERE subject_kind = 'question' AND subject_id = ? AND name = 'guide'`, questionID).Scan(&state, &under)
		switch {
		case err != nil:
			return false, errs.Database.Wrap(err)
		case state == string(step.StateDone):
			return true, nil
		case !under:
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, fmt.Errorf("stopped: %w", ctx.Err())
		case <-time.After(guideLook):
		}
	}
}

// checkStep solves the problem apart, beside its guide, then compares: a
// guide whose final answers differ is written again once, away from the
// page, and takes the old one's place whole, its corrected blocks marked
// (A6). Its reading corrected or made again while it waited, the problem is
// solved again from that.
func (s *Service) checkStep(ctx context.Context, run *runner.Run) error {
	id := run.SubjectID
	ctx = llm.WithSession(ctx, "question-"+id+"-check")
	var b brief
	var solved string
	for {
		next, err := s.brief(ctx, id)
		if err != nil {
			return err
		}
		if solved != "" && reflect.DeepEqual(b, next) {
			break
		}
		b = next
		if solved, err = s.solve(ctx, run, b); err != nil {
			return s.checkErr(ctx, b, err)
		}
		written, err := s.guideDone(ctx, id)
		if err != nil {
			return err
		}
		if !written {
			return runner.NotAsked("its guide isn't being written")
		}
	}
	d, ok, err := s.c.Documents.Of(ctx, change.ResourceQuestion, id)
	if err != nil || !ok {
		return err
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return err
	}
	lib, book, err := s.guideBook(ctx, b)
	if err != nil {
		return err
	}
	run.Activity("Checking the answer")
	blocks, err := homework.CheckGuide(ctx, m, lib, book, b.problem, homework.GuideHooks{
		Preferences: func(ctx context.Context) ([]string, error) { return s.preferences(ctx, b.courseID) },
		Activity:    run.Activity,
	}, d.Blocks, solved)
	if ctx.Err() != nil {
		return fmt.Errorf("stopped: %w", ctx.Err())
	}
	if err != nil {
		return s.checkErr(ctx, b, err)
	}
	if reflect.DeepEqual(blocks, d.Blocks) {
		return nil
	}
	moved := false
	err = run.Write(ctx, func(tx *sql.Tx) error {
		var seq int64
		var raw string
		if err := tx.QueryRowContext(ctx, `SELECT d.seq, q.revealed FROM documents d JOIN questions q ON q.id = d.owner_id WHERE d.id = ?`, d.ID).
			Scan(&seq, &raw); err != nil {
			return errs.Database.Wrap(err)
		}
		if moved = seq != d.Seq; moved {
			return nil
		}
		var revealed []Reveal
		if err := json.Unmarshal([]byte(raw), &revealed); err != nil {
			return errs.Data.Wrap(err)
		}
		return document.Save(ctx, tx, d.ID, document.StateDone, blocks, correctedBlocks(d.Blocks, blocks, revealed))
	})
	if err == nil && moved {
		// Being written again since: that one is checked instead.
		return runner.Later(guideLook, "Waiting for the guide")
	}
	return err
}

// solve is the Checker's own answers to the problem.
func (s *Service) solve(ctx context.Context, run *runner.Run, b brief) (string, error) {
	m, err := s.findModel(ctx, run)
	if err != nil {
		return "", err
	}
	lib, book, err := s.guideBook(ctx, b)
	if err != nil {
		return "", err
	}
	run.Activity("Solving it apart, to check the guide")
	solved, err := homework.SolveApart(ctx, m, lib, book, b.problem)
	if err == nil && strings.TrimSpace(solved) == "" {
		err = errors.New("work: the check's solve is empty")
	}
	return solved, err
}

// checkErr is a check's failure as it is said: one that passes or waits on
// the student as it is, for the runner; anything else that the guide went
// unchecked, never that it was checked.
func (s *Service) checkErr(ctx context.Context, b brief, err error) error {
	if kind, _ := errs.KindOf(err); ctx.Err() != nil || kind == errs.KindPassing || kind == errs.KindWaitingOnYou {
		return err
	}
	return checkFailed.Wrap(err, "name", problemName(question{label: b.problem.Label, text: doc.Plain(b.problem.Statement)}))
}

// correctedBlocks are the blocks the check corrected that the student could
// have read (A6), by index in the new guide: in each part whose final answer
// changed, the blocks that are not in the old guide word for word, and a
// note the check added. A part it only worded anew is not marked, nor is
// help the student had not opened: neither has anything to look at again.
func correctedBlocks(before, after []doc.Block, revealed []Reveal) []int {
	had := map[string]bool{}
	for _, b := range before {
		had[string(b)] = true
	}
	answers := map[string]string{}
	for _, a := range doc.Answers(before) {
		answers[a.Label] = doc.Plain(a.Text)
	}
	read := func(b doc.Block) bool {
		switch doc.TypeOf(b) {
		case doc.TypeHint:
			return slices.Contains(revealed, RevealHint)
		case doc.TypeAnswer:
			return slices.Contains(revealed, RevealAnswers) || slices.Contains(revealed, RevealWalkthrough)
		}
		return slices.Contains(revealed, RevealWalkthrough)
	}
	var out, part []int
	fixed := false
	for i, b := range after {
		if !had[string(b)] && read(b) {
			part = append(part, i)
		}
		if doc.TypeOf(b) != doc.TypeAnswer {
			if doc.TypeOf(b) == doc.TypeNote && homework.CheckNote(b) && read(b) {
				out = append(out, i)
			}
			continue
		}
		// A part ends with its answer.
		for _, a := range doc.Answers([]doc.Block{b}) {
			if was, ok := answers[a.Label]; !ok || was != doc.Plain(a.Text) {
				fixed = true
				out = append(out, part...)
			}
		}
		part = nil
	}
	if fixed {
		out = append(out, part...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// The caps on a corrected reading, as the old homework kept them.
const (
	maxReadingLines = 80
	maxReadingLine  = 400
)

// correctReading writes how a problem's figures read as the student says:
// the guide takes it as the problem, so one written goes out of date
// (guideInput), and no figures step writes over it.
func (s *Service) correctReading(ctx context.Context, do *action.Do, in CorrectReading) error {
	var lines []string
	for _, l := range in.Lines {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
		if l == "" {
			continue
		}
		if len([]rune(l)) > maxReadingLine {
			return readingLineTooLong.New("max", strconv.Itoa(maxReadingLine)).OnField("lines")
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return readingEmpty.New().OnField("lines")
	}
	if len(lines) > maxReadingLines {
		return readingTooLong.New("max", strconv.Itoa(maxReadingLines)).OnField("lines")
	}
	next, err := json.Marshal(runLists(lines))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return do.Write(ctx, change.ResourceQuestion, in.QuestionID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceQuestion, in.QuestionID, "problem"); err != nil {
			return err
		}
		var same bool
		err := tx.QueryRowContext(ctx, `SELECT lines = ? AND removed_at = '' FROM readings WHERE question_id = ?`, string(next), in.QuestionID).Scan(&same)
		switch {
		case err == nil && same:
			return action.ErrUnchanged
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return errs.Database.Wrap(err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO readings (id, question_id, lines, corrected) VALUES (?, ?, ?, 1)
			ON CONFLICT (question_id) DO UPDATE SET lines = excluded.lines, corrected = 1, removed_at = ''`,
			uuid.NewString(), in.QuestionID, string(next))
		return errs.Database.Of(err)
	})
}
