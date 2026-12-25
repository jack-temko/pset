package turn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/ask"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/condition"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/remember"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
)

// Materials is what an answer reads of the course's materials.
type Materials interface {
	// Books is the versions as the loop reads books.
	Books() homework.Library
	// SearchAll searches several versions at once.
	SearchAll(ctx context.Context, versionIDs []string, query string, k int) ([]material.Hit, error)
}

// Config is what Ask is built from.
type Config struct {
	Store   *store.Store
	Actions *action.Catalog
	// Runner is nil when the service is built only to declare its actions.
	Runner    *runner.Runner
	Materials Materials
	Documents *document.Service
	Memories  *remember.Service
	// ChatModel writes the answers.
	ChatModel string
	// Name is the student's name, "" when they gave none; nil for none.
	Name func(ctx context.Context) string
}

// Service is a course's Ask: its turns, and the step that answers one.
type Service struct {
	c Config

	mu sync.Mutex
	// answering is the turn each course is being answered in now.
	answering map[string]string
	// decoding holds one picture at a time: a big one takes hundreds of
	// MB while it is made (keep).
	decoding chan struct{}
}

// maxLabel is how long a chip's label may be, in characters.
const maxLabel = 200

// lane is the answers' own limit on the runner: a student waiting at Ask
// never waits behind the guides, which ask the same model.
const lane = "ask"

// New is Ask, with its actions declared in c.Actions and its step on
// c.Runner.
func New(c Config) *Service {
	s := &Service{c: c, answering: map[string]string{}, decoding: make(chan struct{}, 1)}
	a := c.Actions
	key := []condition.ID{condition.IDKey}
	action.Add(a, action.Def[Send]{
		ID: "ask.send", Name: "Ask", Needs: key, Costs: true, Run: s.send,
	})
	action.Add(a, action.Def[Stop]{
		ID: "ask.stop", Name: "Stop answering", Run: s.stop,
	})
	action.Add(a, action.Def[Retry]{
		ID: "ask.retry", Name: "Answer again", Needs: key, Costs: true, Run: s.retry,
	})
	action.Add(a, action.Def[Clear]{
		ID: "ask.clear", Name: "Clear conversation", Undoable: true,
		Undone: "Brought back {name}'s conversation.", Redone: "Cleared {name}'s conversation again.",
		Run: s.clear,
		Try: func(sd action.Seed) Clear { return Clear{CourseID: sd.CourseID} },
	})
	if c.Runner != nil {
		c.Runner.Add(runner.Pipeline{Kind: change.ResourceTurn, Steps: []runner.Handler{
			{Name: step.NameAnswer, Model: lane, Run: s.answerStep, Stopped: markStopped},
		}})
	}
	return s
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

// free fails when the course is being answered in: nothing queues (K11). An
// answer waiting for credit or the provider is not in the way, nor one whose
// next try is still ahead; one running, or due to, is.
func free(ctx context.Context, tx *sql.Tx, courseID string) error {
	var busy bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM turns t
		JOIN steps s ON s.subject_kind = 'turn' AND s.subject_id = t.id
		WHERE t.course_id = ? AND t.removed_at = '' AND s.state IN ('waiting', 'running', 'retrying') AND s.incident_id = ''
			AND NOT (s.state = 'retrying' AND s.retry_at > ?))`,
		courseID, db.Now()).Scan(&busy)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	if busy {
		return stillAnswering.New()
	}
	return nil
}

func (s *Service) send(ctx context.Context, do *action.Do, in Send) error {
	in.Question = strings.TrimSpace(in.Question)
	switch {
	case in.Question == "" && len(in.Images) == 0:
		return ask.EmptyQuestion.New().OnField("question")
	case len(in.Question) > ask.MaxQuestion:
		return ask.QuestionTooLong.New().OnField("question")
	case len(in.Images) > maxImages:
		return tooManyImages.New("max", strconv.Itoa(maxImages)).OnField("images")
	}
	about := "null"
	if a := in.About; a != nil {
		a.Label, a.Text = strings.TrimSpace(a.Label), strings.TrimSpace(a.Text)
		if len(a.Text) > ask.MaxAbout || utf8.RuneCountInString(a.Label) > maxLabel {
			return ask.SelectionTooLong.New().OnField("about")
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return errs.Data.Wrap(err)
		}
		about = string(raw)
	}
	id := uuid.NewString()
	err := do.Write(ctx, change.ResourceTurn, id, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceCourse, in.CourseID, "course"); err != nil {
			return err
		}
		if in.About != nil && in.About.QuestionID != "" {
			if err := there(ctx, tx, change.ResourceQuestion, in.About.QuestionID, "problem"); err != nil {
				return err
			}
			var its string
			if err := tx.QueryRowContext(ctx, `SELECT t.course_id FROM questions q JOIN sets t ON t.id = q.set_id WHERE q.id = ?`, in.About.QuestionID).Scan(&its); err != nil {
				return errs.Database.Wrap(err)
			}
			if its != in.CourseID {
				return errs.Gone.New("thing", "problem")
			}
		}
		if err := free(ctx, tx, in.CourseID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO turns (id, course_id, question, about, created_at) VALUES (?, ?, ?, ?, ?)`,
			id, in.CourseID, in.Question, about, db.Now()); err != nil {
			return errs.Database.Wrap(err)
		}
		answer, err := document.Create(ctx, tx, change.ResourceTurn, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE turns SET answer_id = ? WHERE id = ?`, answer, id); err != nil {
			return errs.Database.Wrap(err)
		}
		for i, img := range in.Images {
			res, err := tx.ExecContext(ctx, `UPDATE images SET turn_id = ?, position = ? WHERE id = ? AND turn_id IS NULL`, id, i, img)
			if err := action.One(res, err, "picture"); err != nil {
				return err
			}
		}
		if s.c.Runner == nil {
			return nil
		}
		if err := s.c.Runner.Start(ctx, tx, change.ResourceTurn, id); err != nil {
			return err
		}
		return s.c.Runner.Ask(ctx, tx, change.ResourceTurn, id, step.NameAnswer, runner.PriorityOpened)
	})
	s.wake()
	return err
}

func (s *Service) wake() {
	if s.c.Runner != nil {
		s.c.Runner.Wake()
	}
}

func (s *Service) stop(ctx context.Context, do *action.Do, in Stop) error {
	err := do.Write(ctx, change.ResourceTurn, in.ID, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceTurn, in.ID, "question"); err != nil {
			return err
		}
		if s.c.Runner == nil {
			return action.ErrUnchanged
		}
		stopped, err := s.c.Runner.Stop(ctx, tx, change.ResourceTurn, in.ID, step.NameAnswer)
		if err != nil {
			return err
		}
		if !stopped {
			return action.ErrUnchanged // it was done first
		}
		return nil
	})
	s.wake()
	return err
}

// markStopped is the step's Stopped: an answer being written is one that was
// stopped.
func markStopped(ctx context.Context, tx *sql.Tx, turnID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE documents SET state = 'stopped'
		WHERE owner_kind = 'turn' AND owner_id = ? AND state = 'writing'`, turnID)
	return errs.Database.Of(err)
}

func (s *Service) retry(ctx context.Context, do *action.Do, in Retry) error {
	err := do.Write(ctx, change.ResourceTurn, in.ID, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceTurn, in.ID, "question"); err != nil {
			return err
		}
		// One the runner will only try again later, to see whether what it
		// needs is back, can be asked to go now. So can one that waits for
		// credit and won't go by itself (runner.Spent).
		var courseID, ended string
		var again bool
		err := tx.QueryRowContext(ctx, `SELECT t.course_id, s.ended_at, s.state IN ('failed', 'stopped') OR (s.state = 'retrying' AND s.probes > 0)
				OR (s.state = 'waiting' AND s.spent = 1)
			FROM turns t JOIN steps s ON s.subject_kind = 'turn' AND s.subject_id = t.id WHERE t.id = ?`, in.ID).Scan(&courseID, &ended, &again)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		if !again {
			return action.ErrUnchanged // done, or on its way
		}
		if ended == "" {
			return stillAnswering.New() // stopped a moment ago, its run still ending
		}
		if err := free(ctx, tx, courseID); err != nil {
			return err
		}
		return s.c.Runner.Ask(ctx, tx, change.ResourceTurn, in.ID, step.NameAnswer, runner.PriorityOpened)
	})
	s.wake()
	return err
}

func (s *Service) clear(ctx context.Context, do *action.Do, in Clear) error {
	defer s.wake() // an answer being written pauses now, not a second on
	return do.Write(ctx, change.ResourceCourse, in.CourseID, func(tx *sql.Tx) error {
		if err := there(ctx, tx, change.ResourceCourse, in.CourseID, "course"); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE turns SET removed_at = ? WHERE course_id = ? AND removed_at = ''`, db.Now(), in.CourseID)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		n, err := res.RowsAffected()
		if err == nil && n == 0 {
			return action.ErrUnchanged
		}
		return errs.Database.Of(err)
	})
}

const columns = `t.id, t.seq, t.course_id, t.question, t.about, t.version_id, t.answer_id, t.tools, t.remembered, t.created_at, t.removed_at`

// where is the visible turns matching cond, oldest first.
func (s *Service) where(ctx context.Context, cond string, args ...any) ([]Turn, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT `+columns+` FROM turns t WHERE `+cond+` AND `+
		store.Visible(change.ResourceTurn, "t.id")+` ORDER BY t.created_at, t.rowid`, args...)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	out := []Turn{}
	for rows.Next() {
		var t Turn
		var about, tools, remembered string
		if err := rows.Scan(&t.ID, &t.Seq, &t.CourseID, &t.Question, &about, &t.VersionID, &t.AnswerID, &tools, &remembered, &t.CreatedAt, &t.RemovedAt); err != nil {
			return nil, errs.Database.Of(errors.Join(err, rows.Close()))
		}
		if err := errors.Join(json.Unmarshal([]byte(about), &t.About), json.Unmarshal([]byte(tools), &t.Tools),
			json.Unmarshal([]byte(remembered), &t.Remembered)); err != nil {
			return nil, errs.Data.Of(errors.Join(err, rows.Close()))
		}
		out = append(out, t)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, errs.Database.Wrap(err)
	}
	for i := range out {
		t := &out[i]
		if t.Images, err = s.imagesOf(ctx, t.ID); err != nil {
			return nil, err
		}
		t.Steps = []step.Step{}
		if s.c.Runner != nil {
			if t.Steps, err = s.c.Runner.Steps(ctx, change.ResourceTurn, t.ID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// List is a course's whole conversation, oldest first.
func (s *Service) List(ctx context.Context, courseID string) (Turns, error) {
	var ok bool
	if err := s.c.Store.DB.QueryRowContext(ctx, `SELECT `+store.Visible(change.ResourceCourse, "?"), courseID).Scan(&ok); err != nil {
		return Turns{}, errs.Database.Wrap(err)
	}
	if !ok {
		return Turns{}, errs.Gone.New("thing", "course")
	}
	ts, err := s.where(ctx, `t.course_id = ?`, courseID)
	return Turns{Turns: ts}, err
}

// Get is one turn.
func (s *Service) Get(ctx context.Context, id string) (Turn, error) {
	ts, err := s.where(ctx, `t.id = ?`, id)
	if err != nil {
		return Turn{}, err
	}
	if len(ts) == 0 {
		return Turn{}, errs.Gone.New("thing", "question")
	}
	return ts[0], nil
}

// Routes mounts the reads and the pictures; asking, stopping, trying again
// and clearing are actions.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/courses/{id}/turns", httpx.Reply(func(r *http.Request) (Turns, error) {
		return s.List(r.Context(), r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/turns/{id}", httpx.Reply(func(r *http.Request) (Turn, error) {
		return s.Get(r.Context(), r.PathValue("id"))
	}))
	s.imageRoutes(mux)
}
