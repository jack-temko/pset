package remember

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackt/pset/internal/agent"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
)

// Notebook is one course's memories as the model's loop reads and writes
// them (agent.Memory). The loop names a book, which is the material it
// reads; the notes are the course's, so the notebook is made for one and
// ignores it.
type Notebook struct {
	s                *Service
	courseID, turnID string
	did              func(m Memory, action string)
}

var _ agent.Memory = (*Notebook)(nil)

// Notebook is a course's memories for a loop that only reads them: a
// guide's.
func (s *Service) Notebook(courseID string) *Notebook {
	return &Notebook{s: s, courseID: courseID}
}

// ForTurn is the notebook for one of Ask's answers: what it saves names the
// turn, and did is told each memory it saved, corrected or forgot (RemovedAt
// is set) with the action that Undo takes back.
func (n *Notebook) ForTurn(turnID string, did func(m Memory, action string)) *Notebook {
	return &Notebook{s: n.s, courseID: n.courseID, turnID: turnID, did: did}
}

func note(m Memory) agent.Note {
	return agent.Note{ID: m.ID, Text: oneLine(m.Text), Source: string(m.Source)}
}

// Notes is what goes in the prompt, in the order it is shown.
func (n *Notebook) Notes(ctx context.Context, _ string) ([]agent.Note, error) {
	ms, err := list(ctx, n.s.store.DB, n.courseID)
	if err != nil {
		return nil, err
	}
	var out []agent.Note
	for _, m := range pick(ms) {
		out = append(out, note(m))
	}
	return out, nil
}

// errMany is a short id that names more than one memory.
var errMany = errors.New("that id matches more than one memory: give more of it")

// resolve finds a memory by its id or the start of it, as the model saw it.
func resolve(ms []Memory, ref string) (Memory, error) {
	ref = strings.ToLower(strings.Trim(strings.TrimSpace(ref), "[]"))
	var found []Memory
	for _, m := range ms {
		if ref != "" && strings.HasPrefix(m.ID, ref) {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 0:
		return Memory{}, errNone
	case 1:
		return found[0], nil
	}
	return Memory{}, errMany
}

// run runs one of the memory actions as the student, whose words told Ask
// to. Once begun it is seen through: an answer stopped as it commits still
// learns what it did, so the row with its Undo is there.
func (n *Notebook) run(ctx context.Context, id string, in any) (memoryID, action string, err error) {
	if ctx.Err() != nil {
		return "", "", fmt.Errorf("not begun: %w", ctx.Err())
	}
	ctx = context.WithoutCancel(ctx)
	raw, err := json.Marshal(in)
	if err != nil {
		return "", "", errs.Unexpected.Wrap(err)
	}
	done, err := n.s.actions.Run(ctx, id, raw)
	return done.ID, done.Action, err
}

// Remember saves a note and says what it did.
func (n *Notebook) Remember(ctx context.Context, _ string, in agent.NewNote) (agent.Note, string, error) {
	ms, err := list(ctx, n.s.store.DB, n.courseID)
	if err != nil {
		return agent.Note{}, "", err
	}
	outcome := agent.Saved
	save := Save{CourseID: n.courseID, TurnID: n.turnID, Text: in.Text}
	if in.Replaces != "" {
		old, err := resolve(ms, in.Replaces)
		if err != nil {
			return agent.Note{}, "", err
		}
		save.Replaces, outcome = old.ID, agent.Replaced
	}
	if m, dup := same(ms, in.Text, save.Replaces); dup {
		return note(m), agent.Duplicate, nil
	}
	id, act, err := n.run(ctx, "memory.save", save)
	if err != nil {
		return agent.Note{}, "", err
	}
	// It is saved: a stop from here on doesn't lose which it was.
	if ms, err = list(context.WithoutCancel(ctx), n.s.store.DB, n.courseID); err != nil {
		return agent.Note{}, "", err
	}
	if id == "" {
		// The memory it corrects says exactly this, or someone saved the
		// same words between the look and the write.
		if m, dup := same(ms, in.Text, ""); dup {
			return note(m), agent.Duplicate, nil
		}
		return agent.Note{}, "", errNone
	}
	m, err := resolve(ms, id)
	if err != nil {
		return agent.Note{}, "", err
	}
	if n.did != nil {
		n.did(m, act)
	}
	return note(m), outcome, nil
}

// Forget removes a note by the short id the model saw.
func (n *Notebook) Forget(ctx context.Context, _, ref string) (agent.Note, error) {
	ms, err := list(ctx, n.s.store.DB, n.courseID)
	if err != nil {
		return agent.Note{}, err
	}
	m, err := resolve(ms, ref)
	if err != nil {
		return agent.Note{}, err
	}
	_, act, err := n.run(ctx, "memory.remove", Remove{ID: m.ID})
	if err != nil {
		return note(m), err
	}
	if n.did != nil {
		m.RemovedAt = db.Now()
		n.did(m, act)
	}
	return note(m), nil
}
