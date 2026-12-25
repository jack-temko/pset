package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackt/pset/internal/agent"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/step"
)

// How a problem's guide stands; a problem that says nothing has one written
// and checked.
const (
	corrected = "corrected" // by its check, after the student read it
	writing   = "writing"   // part way: with no key saved, waiting on the key
	failed    = "failed"    // part of it written, its failure said
	stale     = "stale"     // a note was added since
	unchecked = "unchecked" // written, its check failed
	notAsked  = "not asked" // further ahead than PSet writes
)

// guide writes a problem's guide and its check as they would stand.
func (b *sample) guide(id string, m shelved, p problem, at time.Time) error {
	label := strings.TrimPrefix(p.text, "Problem ")
	if p.state == typed {
		label = "1" // a problem with no label of its own: its part has one
	}
	name := "problem " + label
	if p.guide == notAsked {
		return b.guideSteps(id, step.StateNotAsked, step.StateNotAsked, at)
	}
	var docID string
	if err := b.store.Write(b.ctx, change.ActorPSet, "", func(tx *sql.Tx) (err error) {
		docID, err = document.Create(b.ctx, tx, change.ResourceQuestion, id)
		return err
	}); err != nil {
		return err
	}
	lines := guideLines(label, "0.185")
	w := b.back.Documents.Write(b.ctx, docID, doc.Options{Mode: doc.Guide, PageCount: m.entry.Pages})
	switch p.guide {
	case writing, failed:
		// The hint, the part's title, its first step and a paragraph.
		w.Feed(strings.Join(lines[:4], "\n") + "\n")
	default:
		w.Feed(strings.Join(lines, "\n") + "\n")
	}
	w.Finish()
	if n := w.Failed(); n > 0 {
		return fmt.Errorf("%d blocks of the guide for %s can't be read", n, name)
	}
	if err := b.addCalls(change.ResourceQuestion, id, step.NameGuide, at, guideCalls); err != nil {
		return err
	}
	switch p.guide {
	case writing:
		// Left to run, as its check is.
		return b.guideSteps(id, step.StateWaiting, step.StateWaiting, at)
	case failed:
		return errors.Join(w.Stop(), b.guideSteps(id, step.StateNotAsked, step.StateNotAsked, at),
			b.fail(id, step.NameGuide, agent.ErrNoAnswer.New(), "ours", at))
	}
	if err := errors.Join(w.Done(), b.addCalls(change.ResourceQuestion, id, step.NameCheck, at, checkCalls),
		b.guideSteps(id, step.StateDone, step.StateDone, at)); err != nil {
		return err
	}
	switch p.guide {
	case corrected:
		// Read, then its check got another answer: what changed is marked.
		if _, err := b.act("question.reveal", in{"id": id, "reveal": "walkthrough"}, ""); err != nil {
			return err
		}
		next := doc.NewParser(b.ctx, doc.Options{Mode: doc.Guide, PageCount: m.entry.Pages}, doc.Handler{})
		next.Feed(strings.Join(guideLines(label, "0.225"), "\n") + "\n")
		next.Finish()
		var changed []int
		for i, was := range w.Blocks() {
			if string(was) != string(next.Blocks()[i]) {
				changed = append(changed, i)
			}
		}
		return b.back.Documents.Set(b.ctx, docID, document.StateDone, next.Blocks(), changed)
	case stale:
		// The runner sees the note and puts both out of date.
		_, err := b.act("question.notes", in{"id": id, "notes": []string{"Give the reading to two places."}}, "")
		return err
	case unchecked:
		entry, ok := errs.Lookup("work.check_failed")
		if !ok {
			return errors.New("no work.check_failed in the error catalog")
		}
		return b.fail(id, step.NameCheck, entry.New("name", name), "ours", at)
	}
	return nil
}

// guideSteps sets a problem's guide and check steps, on its inputs as they are.
func (b *sample) guideSteps(id string, guide, check step.State, at time.Time) error {
	for _, s := range []struct {
		name  step.Name
		state step.State
	}{{step.NameGuide, guide}, {step.NameCheck, check}} {
		hash, attempts, from, to := "", 0, "", ""
		if s.state == step.StateDone {
			var err error
			if hash, err = b.steps.InputHash(b.ctx, change.ResourceQuestion, id, s.name); err != nil {
				return err
			}
			attempts, from, to = 1, db.At(at.Add(time.Minute)), db.At(at.Add(2*time.Minute))
		}
		if err := b.sql(`UPDATE steps SET state = ?, attempts = ?, input_hash = ?, started_at = ?, ended_at = ?
			WHERE subject_kind = 'question' AND subject_id = ? AND name = ?`, s.state, attempts, hash, from, to, id, s.name); err != nil {
			return err
		}
	}
	return nil
}

// fail fails a problem's step with err, said as the runner would say it.
func (b *sample) fail(id string, name step.Name, err error, kind string, at time.Time) error {
	view := errs.Resolve(err)
	view.Incident = errs.NewIncident()
	raw, err := json.Marshal(view)
	if err != nil {
		return err
	}
	hash, err := b.steps.InputHash(b.ctx, change.ResourceQuestion, id, name)
	if err != nil {
		return err
	}
	if err := b.sql(`INSERT INTO incidents (id, error, kind, subject_kind, subject_id, course_id, set_id, step_id, born, first_at, last_at)
		SELECT ?, ?, ?, 'question', q.id, t.course_id, t.id, s.id, 'step', ?, ? FROM questions q JOIN sets t ON t.id = q.set_id
		JOIN steps s ON s.subject_kind = 'question' AND s.subject_id = q.id AND s.name = ? WHERE q.id = ?`,
		view.Incident, string(raw), kind, db.At(at), db.At(at), name, id); err != nil {
		return err
	}
	return b.sql(`UPDATE steps SET state = 'failed', attempts = 1, input_hash = ?, incident_id = ?, started_at = ?, ended_at = ?
		WHERE subject_kind = 'question' AND subject_id = ? AND name = ?`, hash, view.Incident, db.At(at), db.At(at), id, name)
}

// guideLines is a guide in the model's format: the shapes of a real one, in
// two parts, about the sample book. reading is the second part's answer.
func guideLines(label, reading string) []string {
	return []string{
		`{"type":"hint","text":"The collar meter reads \\(r_0 = 0.37\\) on a fresh collar. Ask what happens to it over one re-silvering period \\(T\\)."}`,
		`{"type":"part","label":"(a)","title":"When problem ` + label + ` needs a new collar"}`,
		`{"type":"step","title":"Find the period in the chapter"}`,
		`{"type":"para","text":"A collar must be re-silvered every \\(T = 82\\) days [p. 4], counted from the day it was last done, not from the last storm. So the only thing to look up is the period."}`,
		`{"type":"answer","label":"(a)","text":"After \\(T = 82\\) days."}`,
		`{"type":"part","label":"(b)","title":"What the meter reads then"}`,
		`{"type":"step","title":"Model how the reading falls"}`,
		`{"type":"derivation","steps":[{"tex":"r(t) = r_0 \\left(1 - \\frac{t}{2T}\\right)","why":"The reading falls evenly as the silver wears."},{"tex":"r(T) = ` + reading + `","why":"Put \\(t = T\\) and \\(r_0 = 0.37\\)."}]}`,
		`{"type":"callout","tone":"caveat","title":"Count from the silvering","text":"Counting from the last storm gives a date that is too late."}`,
		`{"type":"answer","label":"(b)","text":"About \\(` + reading + `\\) karsts."}`,
	}
}
