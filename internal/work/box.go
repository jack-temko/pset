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
// pages, around its words and its figures. The boxes are theirs and are kept
// on the question, as a pinned page is; the find stays PSet's, read off them
// (its words and label by one Reader call) instead of looked for. So Undo
// only ever takes back the question's own values, and the find follows.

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

// boxesJSON is boxes as the question keeps them.
func boxesJSON(boxes []Box) (string, error) {
	raw, err := json.Marshal(boxes)
	return string(raw), errs.Data.Of(err)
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
	boxes, err := boxesJSON(in.Boxes)
	if err != nil {
		return err
	}
	return s.updateQuestion(ctx, do, in.ID, func(tx *sql.Tx) (string, []any, error) {
		var same bool
		if err := tx.QueryRowContext(ctx, `SELECT boxed_version_id = ? AND boxes = ? FROM questions WHERE id = ?`,
			in.VersionID, boxes, in.ID).Scan(&same); err != nil {
			return "", nil, errs.Database.Wrap(err)
		}
		if same {
			return "", nil, nil
		}
		// Shown on the page, it is one looked up, there and not where it was
		// pinned.
		return "boxed_version_id = ?, boxes = ?, find = 1, pin_page = 0", []any{in.VersionID, boxes}, nil
	})
}

func (s *Service) addBoxed(ctx context.Context, do *action.Do, in QuestionBox) error {
	if err := s.boxedVersion(ctx, in.SetID, in.VersionID, in.Boxes); err != nil {
		return err
	}
	boxes, err := boxesJSON(in.Boxes)
	if err != nil {
		return err
	}
	return do.Write(ctx, change.ResourceSet, in.SetID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceSet, in.SetID, "assignment"); err != nil {
			return err
		}
		var next int
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(position) + 1, 0) FROM questions WHERE set_id = ?`, in.SetID).Scan(&next); err != nil {
			return errs.Database.Wrap(err)
		}
		// The student typed nothing: its words and its label are its find's.
		id := uuid.NewString()
		if _, err := tx.ExecContext(ctx, `INSERT INTO questions (id, set_id, position, text, find, boxed_version_id, boxes, created_at)
			VALUES (?, ?, ?, '', 1, ?, ?, ?)`, id, in.SetID, next, in.VersionID, boxes, db.Now()); err != nil {
			return errs.Database.Wrap(err)
		}
		if s.c.Runner == nil {
			return nil
		}
		return s.c.Runner.Start(ctx, tx, change.ResourceQuestion, id)
	})
}

// readBoxes is a problem found where the student boxed it: its words and
// label read off their boxes, its figures the ones they drew.
func (s *Service) readBoxes(ctx context.Context, run *runner.Run, q question) (found, error) {
	lib := s.c.Materials.Books()
	book, err := lib.Book(ctx, q.boxedOn)
	if err != nil {
		return found{}, err
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return found{}, err
	}
	loc, err := homework.FromBoxes(ctx, m, lib, book, homework.Problem{ID: q.id, Text: q.text, Label: q.label}, homeworkBoxes(q.boxes), run.Activity)
	if err != nil {
		return found{}, err
	}
	return found{versionID: q.boxedOn, page: loc.Page, label: loc.Label, statement: loc.Statement, figures: loc.Figures, boxes: q.boxes}, nil
}
