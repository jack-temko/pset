package remember

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/store"
)

// maxText bounds one memory: a sentence or two, not a page of notes.
const maxText = 300

// Service keeps what PSet remembers about the student, per course.
type Service struct {
	store   *store.Store
	actions *action.Catalog
}

// Save is memory.save's input, PSet's own, so not on the wire: a memory Ask
// saves when the student tells it to. Replaces is the memory it corrects, if
// any.
type Save struct {
	CourseID string `json:"courseId"`
	TurnID   string `json:"turnId,omitempty"`
	Text     string `json:"text"`
	Replaces string `json:"replaces,omitempty"`
}

// New is the memories on s, with their actions declared in c.
func New(s *store.Store, c *action.Catalog) *Service {
	svc := &Service{store: s, actions: c}
	action.Add(c, action.Def[Add]{
		ID: "memory.add", Name: "Add memory", Undoable: true,
		Undone: "Took back adding “{name}”.", Redone: "Added “{name}” again.",
		Run: svc.add,
		Try: func(sd action.Seed) Add { return Add{CourseID: sd.CourseID, Text: "Show units on every answer"} },
	})
	action.Add(c, action.Def[Edit]{
		ID: "memory.edit", Name: "Edit memory", Undoable: true,
		Undone: "It says “{name}” again.", Redone: "Changed it to “{name}” again.",
		Run: svc.edit,
		Try: func(sd action.Seed) Edit { return Edit{ID: sd.MemoryID, Text: "Use V_1, V_2 for node voltages"} },
	})
	action.Add(c, action.Def[Keep]{
		ID: "memory.keep", Name: "Keep memory", Undoable: true,
		Undone: "“{name}” is New again.", Redone: "Kept “{name}” again.",
		Run: svc.keep,
		Try: func(sd action.Seed) Keep { return Keep{ID: sd.MemoryID} },
	})
	action.Add(c, action.Def[Remove]{
		ID: "memory.remove", Name: "Forget memory", Undoable: true, Removes: true,
		Undone: "Brought back “{name}”.", Redone: "Forgot “{name}” again.",
		Run: svc.remove,
		Try: func(sd action.Seed) Remove { return Remove{ID: sd.MemoryID} },
	})
	// Ask's own save goes through the catalog too (C4 of the actions
	// grill), so its row's Undo takes back exactly what it did, a
	// replacement included.
	action.Add(c, action.Def[Save]{
		ID: "memory.save", Name: "Remember", Undoable: true, Internal: true,
		Undone: "Took back what Ask remembered.", Redone: "Remembered it again.",
		Run: svc.save,
		Try: func(sd action.Seed) Save {
			return Save{CourseID: sd.CourseID, Text: "Use j for the imaginary unit", Replaces: sd.MemoryID}
		},
	})
	return svc
}

// clean is a memory's text as typed, tidied and checked: spaces collapsed,
// the student's own line breaks kept.
func clean(text string) (string, error) {
	var lines []string
	for l := range strings.Lines(text) {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	text = strings.Join(lines, "\n")
	switch {
	case text == "":
		return "", textEmpty.New().OnField("text")
	case utf8.RuneCountInString(text) > maxText:
		return "", textTooLong.New("max", strconv.Itoa(maxText)).OnField("text")
	}
	return text, nil
}

// normalize is a sentence as duplicates are compared: case, spacing and the
// sentence punctuation it ends with aside. Symbols count: "Use C" is not
// "Use C++", nor "Write n" "Write n!".
func normalize(s string) string {
	return strings.TrimRight(strings.Join(strings.Fields(strings.ToLower(s)), " "), ".,;: ")
}

// queryer is a database or a transaction.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// list is a course's memories that are there, newest first.
func list(ctx context.Context, q queryer, courseID string) ([]Memory, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.id, m.seq, m.course_id, m.text, m.source, m.kept,
			CASE WHEN `+store.Visible(change.ResourceTurn, "m.turn_id")+` THEN m.turn_id ELSE '' END, m.created_at, m.removed_at
		FROM memories m WHERE m.course_id = ? AND `+store.Visible(change.ResourceMemory, "m.id")+`
		ORDER BY m.created_at DESC, m.rowid DESC`, courseID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	out := []Memory{}
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Seq, &m.CourseID, &m.Text, &m.Source, &m.Kept, &m.TurnID, &m.CreatedAt, &m.RemovedAt); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		out = append(out, m)
	}
	return out, errs.Database.Of(rows.Err())
}

// same is the memory among ms that says text already, leaving out the one
// with id but.
func same(ms []Memory, text, but string) (Memory, bool) {
	norm := normalize(text)
	for _, m := range ms {
		if m.ID != but && normalize(m.Text) == norm {
			return m, true
		}
	}
	return Memory{}, false
}

// there fails Gone unless the thing is there and nothing it is in was
// removed.
func there(ctx context.Context, tx *sql.Tx, k change.Resource, id, thing string) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT `+store.Visible(k, "?"), id).Scan(&ok); err != nil {
		return errs.Database.Wrap(err)
	}
	if !ok {
		return errs.Gone.New("thing", thing)
	}
	return nil
}

func (s *Service) add(ctx context.Context, do *action.Do, in Add) error {
	text, err := clean(in.Text)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	return do.Write(ctx, change.ResourceMemory, id, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceCourse, in.CourseID, "course"); err != nil {
			return err
		}
		ms, err := list(ctx, tx, in.CourseID)
		if err != nil {
			return err
		}
		if _, dup := same(ms, text, ""); dup {
			return duplicate.New().OnField("text")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO memories (id, course_id, text, created_at) VALUES (?, ?, ?, ?)`,
			id, in.CourseID, text, db.Now())
		return errs.Database.Of(err)
	})
}

func (s *Service) edit(ctx context.Context, do *action.Do, in Edit) error {
	text, err := clean(in.Text)
	if err != nil {
		return err
	}
	return do.Write(ctx, change.ResourceMemory, in.ID, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceMemory, in.ID, "memory"); err != nil {
			return err
		}
		var courseID, cur string
		if err := tx.QueryRowContext(ctx, `SELECT course_id, text FROM memories WHERE id = ?`, in.ID).Scan(&courseID, &cur); err != nil {
			return errs.Database.Wrap(err)
		}
		if cur == text {
			return action.ErrUnchanged
		}
		ms, err := list(ctx, tx, courseID)
		if err != nil {
			return err
		}
		if _, dup := same(ms, text, in.ID); dup {
			return duplicate.New().OnField("text")
		}
		res, err := tx.ExecContext(ctx, `UPDATE memories SET text = ?, kept = 1 WHERE id = ?`, text, in.ID)
		return action.One(res, err, "memory")
	})
}

func (s *Service) keep(ctx context.Context, do *action.Do, in Keep) error {
	return do.Write(ctx, change.ResourceMemory, in.ID, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceMemory, in.ID, "memory"); err != nil {
			return err
		}
		var kept bool
		if err := tx.QueryRowContext(ctx, `SELECT kept FROM memories WHERE id = ?`, in.ID).Scan(&kept); err != nil {
			return errs.Database.Wrap(err)
		}
		if kept {
			return action.ErrUnchanged
		}
		res, err := tx.ExecContext(ctx, `UPDATE memories SET kept = 1 WHERE id = ?`, in.ID)
		return action.One(res, err, "memory")
	})
}

func (s *Service) remove(ctx context.Context, do *action.Do, in Remove) error {
	return do.Write(ctx, change.ResourceMemory, in.ID, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceMemory, in.ID, "memory"); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE memories SET removed_at = ? WHERE id = ? AND removed_at = ''`, db.Now(), in.ID)
		return action.One(res, err, "memory")
	})
}

// save is Ask's: New until the student keeps it. A memory it replaces says
// the new sentence in its place, New again and the newest thing known (so it
// is among the first in a prompt), even when only its case or symbols
// changed (v to V). Words another memory says already are left alone.
func (s *Service) save(ctx context.Context, do *action.Do, in Save) error {
	text, err := clean(in.Text)
	if err != nil {
		return err
	}
	id := in.Replaces
	if id == "" {
		id = uuid.NewString()
	}
	return do.Write(ctx, change.ResourceMemory, id, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceCourse, in.CourseID, "course"); err != nil {
			return err
		}
		if in.TurnID != "" {
			if err := there(ctx, tx, change.ResourceTurn, in.TurnID, "question"); err != nil {
				return err
			}
			var its string
			if err := tx.QueryRowContext(ctx, `SELECT course_id FROM turns WHERE id = ?`, in.TurnID).Scan(&its); err != nil {
				return errs.Database.Wrap(err)
			}
			if its != in.CourseID {
				return errs.Gone.New("thing", "question")
			}
		}
		ms, err := list(ctx, tx, in.CourseID)
		if err != nil {
			return err
		}
		if _, dup := same(ms, text, in.Replaces); dup {
			return action.ErrUnchanged
		}
		if in.Replaces == "" {
			_, err := tx.ExecContext(ctx, `INSERT INTO memories (id, course_id, text, source, kept, turn_id, created_at)
				VALUES (?, ?, ?, 'ask', 0, ?, ?)`, id, in.CourseID, text, in.TurnID, db.Now())
			return errs.Database.Of(err)
		}
		if slices.ContainsFunc(ms, func(m Memory) bool { return m.ID == id && m.Text == text }) {
			return action.ErrUnchanged
		}
		if err := there(ctx, tx, change.ResourceMemory, id, "memory"); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE memories SET text = ?, source = 'ask', kept = 0, turn_id = ?, created_at = ? WHERE id = ? AND course_id = ?`,
			text, in.TurnID, db.Now(), id, in.CourseID)
		return action.One(res, err, "memory")
	})
}

// List is a course's memories, newest first.
func (s *Service) List(ctx context.Context, courseID string) (Memories, error) {
	var ok bool
	if err := s.store.DB.QueryRowContext(ctx, `SELECT `+store.Visible(change.ResourceCourse, "?"), courseID).Scan(&ok); err != nil {
		return Memories{}, errs.Database.Wrap(err)
	}
	if !ok {
		return Memories{}, errs.Gone.New("thing", "course")
	}
	ms, err := list(ctx, s.store.DB, courseID)
	return Memories{Memories: ms}, err
}

// Prompt caps: every memory of the student's own goes in, then Ask's saves
// newest first, until one of these is reached.
const (
	promptMax      = 60
	promptMaxChars = 4000
)

// pick is what fits in a prompt, in the order it is shown.
func pick(newestFirst []Memory) []Memory {
	var out []Memory
	chars := 0
	for _, m := range newestFirst {
		if m.Source == SourceYou {
			out = append(out, m)
			chars += len(m.Text)
		}
	}
	for _, m := range newestFirst {
		if m.Source == SourceYou {
			continue
		}
		if len(out) >= promptMax || chars+len(m.Text) > promptMaxChars {
			break
		}
		out = append(out, m)
		chars += len(m.Text)
	}
	return out
}

// Preferences is what a prompt says about how the student wants answers in
// a course, a sentence each on one line: their own first, then what Ask
// saved, newest first, within the prompt's caps.
func (s *Service) Preferences(ctx context.Context, courseID string) ([]string, error) {
	ms, err := list(ctx, s.store.DB, courseID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range pick(ms) {
		out = append(out, oneLine(m.Text))
	}
	return out, nil
}

// oneLine is a memory as a prompt's list holds it.
func oneLine(text string) string { return strings.ReplaceAll(text, "\n", " ") }

// errNone is no memory with the id the model gave, in words it can act on.
var errNone = errors.New("there's no memory with that id")

// Routes mounts the read; the writes are actions.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/courses/{id}/memories", httpx.Reply(func(r *http.Request) (Memories, error) {
		return s.List(r.Context(), r.PathValue("id"))
	}))
}
