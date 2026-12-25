package work

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/store"
)

// Boxing by hand (track 5b; the old boxing, ideas/boxing-on-the-page.md):
// the student shows where a problem is by drawing boxes on a version's
// pages, around its words and its figures. Its find is the student's: the
// version, page and boxes they drew (boxed), which the find step never
// looks for again or writes over. It only reads the problem's words and
// label off the boxes, with one Reader call, into the find's statement.

// boxedVersion checks boxes drawn on a version: it is there, in the course
// of the set they are for, and the boxes are on its pages. It reads the
// version's pages outside the write.
func (s *Service) boxedVersion(ctx context.Context, setID, versionID string, boxes []Box) error {
	if s.c.Materials == nil {
		return errs.Unexpected.Wrap(errors.New("work: boxing needs the materials"))
	}
	var same bool
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM versions v JOIN materials m ON m.id = v.material_id
		JOIN sets t ON t.course_id = m.course_id WHERE v.id = ? AND t.id = ? AND `+store.Visible(change.ResourceVersion, "v.id")+`)`,
		versionID, setID).Scan(&same)
	switch {
	case err != nil:
		return errs.Database.Wrap(err)
	case !same:
		return errs.Gone.New("thing", "material")
	}
	book, err := s.c.Materials.Books().Book(ctx, versionID)
	if err != nil {
		return err
	}
	return homework.CheckBoxes(homeworkBoxes(boxes), book.PageCount)
}

func homeworkBoxes(boxes []Box) []homework.FoundBox {
	out := make([]homework.FoundBox, len(boxes))
	for i, b := range boxes {
		out[i] = homework.FoundBox{Page: b.Page, X: b.X, Y: b.Y, W: b.W, H: b.H, Kind: homework.BoxKind(b.Kind)}
	}
	return out
}

// firstWords is the page of the first box around the problem's words.
func firstWords(boxes []Box) int {
	for _, b := range boxes {
		if b.Kind == BoxKindText {
			return b.Page
		}
	}
	return boxes[0].Page
}

// writeBoxed makes a question's find the student's boxes, in an action's
// write: what the find had is replaced, and read again off the boxes.
func writeBoxed(ctx context.Context, tx *sql.Tx, questionID, versionID string, boxes []Box) error {
	raw, err := json.Marshal(boxes)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finds (id, question_id, version_id, page, boxes, boxed) VALUES (?, ?, ?, ?, ?, 1)
		ON CONFLICT (question_id) DO UPDATE SET version_id = excluded.version_id, page = excluded.page,
			boxes = excluded.boxes, boxed = 1, removed_at = ''`,
		uuid.NewString(), questionID, versionID, firstWords(boxes), string(raw))
	return errs.Database.Of(err)
}

func (s *Service) pointOut(ctx context.Context, do *action.Do, in QuestionPointOut) error {
	var setID string
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT set_id FROM questions WHERE id = ?`, in.ID).Scan(&setID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return errs.Gone.New("thing", "problem")
	case err != nil:
		return errs.Database.Wrap(err)
	}
	if err := s.boxedVersion(ctx, setID, in.VersionID, in.Boxes); err != nil {
		return err
	}
	return do.Write(ctx, change.ResourceQuestion, in.ID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceQuestion, in.ID, "problem"); err != nil {
			return err
		}
		// Boxed, it is a problem looked up: in the material it was boxed on.
		if _, err := tx.ExecContext(ctx, `UPDATE questions SET find = 1, pin_page = 0 WHERE id = ? AND (find = 0 OR pin_page != 0)`, in.ID); err != nil {
			return errs.Database.Wrap(err)
		}
		return writeBoxed(ctx, tx, in.ID, in.VersionID, in.Boxes)
	})
}

func (s *Service) addBoxed(ctx context.Context, do *action.Do, in QuestionBox) error {
	if err := s.boxedVersion(ctx, in.SetID, in.VersionID, in.Boxes); err != nil {
		return err
	}
	return do.Write(ctx, change.ResourceSet, in.SetID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceSet, in.SetID, "assignment"); err != nil {
			return err
		}
		var next int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position) + 1, 0) FROM questions WHERE set_id = ?`, in.SetID).Scan(&next); err != nil {
			return errs.Database.Wrap(err)
		}
		id := uuid.NewString()
		// Its words are read off the boxes; until then it has none, and is
		// named for where it is by its find.
		if _, err := tx.ExecContext(ctx, `INSERT INTO questions (id, set_id, position, text, label, find, created_at)
			VALUES (?, ?, ?, '', '', 1, ?)`, id, in.SetID, next, db.Now()); err != nil {
			return errs.Database.Wrap(err)
		}
		if err := writeBoxed(ctx, tx, id, in.VersionID, in.Boxes); err != nil {
			return err
		}
		if s.c.Runner == nil {
			return nil
		}
		return s.c.Runner.Start(ctx, tx, change.ResourceQuestion, id)
	})
}

// boxedFind is a question's live find the student boxed; ok is false with
// none.
func (s *Service) boxedFind(ctx context.Context, questionID string) (versionID string, boxes []Box, ok bool, err error) {
	var raw string
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT version_id, boxes FROM finds WHERE question_id = ? AND boxed = 1 AND removed_at = ''`,
		questionID).Scan(&versionID, &raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil, false, nil
	case err != nil:
		return "", nil, false, errs.Database.Wrap(err)
	}
	return versionID, boxes, true, errs.Data.Of(json.Unmarshal([]byte(raw), &boxes))
}

// readBoxed reads a boxed problem's words, label and figures off the
// student's boxes into its find, leaving where it is as they drew it.
func (s *Service) readBoxed(ctx context.Context, run *runner.Run, q question, versionID string, boxes []Box) error {
	lib := s.c.Materials.Books()
	book, err := lib.Book(ctx, versionID)
	if err != nil {
		return err
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return err
	}
	run.Activity("Reading what you boxed")
	loc, err := homework.FromBoxes(ctx, m, lib, book, homework.Problem{ID: q.id, Text: q.text, Label: q.label}, homeworkBoxes(boxes), run.Activity)
	if err != nil {
		return err
	}
	statement, err := json.Marshal(runsOf(loc.Statement))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	figures, err := json.Marshal(orNone(loc.Figures))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return run.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE finds SET earlier_id = '', label = ?, figures = ?, statement = ?
			WHERE question_id = ? AND boxed = 1 AND removed_at = ''`, loc.Label, string(figures), string(statement), q.id)
		return errs.Database.Of(err)
	})
}
