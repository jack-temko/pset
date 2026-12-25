package work

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/runner"
)

// A found problem's figures are read into words by its question's figures
// step, after its find (track 5b): the old guide's reading, three quick
// readings settled into one, with the points they disagreed on kept as
// doubts for the student to check. The guide is written from the reading.
// A reading that fails leaves none, as the old one did: the guide then
// reads the figures itself. A reading the student corrected is theirs and
// is never written over.

// placed is a find as its figures are read and cropped: the version and
// page they are on, and the figures. A find on an earlier problem has its
// figures where that problem's find has them.
type placed struct {
	findID, versionID string
	label             string
	page              int
	statement         []doc.Run
	figures           []homework.FoundFigure
	// boxes are around its words, on the find that holds the page.
	boxes []Box
}

// maxEarlier is how many earlier problems a find is followed through to
// where its figures are.
const maxEarlier = 5

// placedFind is a question's live find, followed through earlier problems
// to the version its figures are on; ok is false with none.
func (s *Service) placedFind(ctx context.Context, questionID string) (placed, bool, error) {
	var p placed
	var earlier, statement, figures, boxes string
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT id, version_id, page, earlier_id, label, statement, figures, boxes FROM finds
		WHERE question_id = ? AND removed_at = ''`, questionID).Scan(&p.findID, &p.versionID, &p.page, &earlier, &p.label, &statement, &figures, &boxes)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return p, false, nil
	case err != nil:
		return p, false, errs.Database.Wrap(err)
	}
	if err := errors.Join(json.Unmarshal([]byte(statement), &p.statement), json.Unmarshal([]byte(figures), &p.figures)); err != nil {
		return p, false, errs.Data.Wrap(err)
	}
	// An earlier problem's find holds the page: its statement and figures
	// were copied, so only where they are (the page, the boxes) is taken
	// from it.
	for range maxEarlier + 1 {
		if earlier == "" {
			if err := json.Unmarshal([]byte(boxes), &p.boxes); err != nil {
				return p, false, errs.Data.Wrap(err)
			}
			return p, p.versionID != "", nil
		}
		err := s.c.Store.DB.QueryRowContext(ctx, `SELECT version_id, page, earlier_id, boxes FROM finds
			WHERE question_id = ? AND removed_at = ''`, earlier).Scan(&p.versionID, &p.page, &earlier, &boxes)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return p, false, nil
		case err != nil:
			return p, false, errs.Database.Wrap(err)
		}
	}
	return p, false, nil
}

// figuresInput is what a reading reads: the find's figures and where they
// are. Not its statement, which a find found again words anew: the figures
// are read again only when they change.
func figuresInput(ctx context.Context, d *sql.DB, id string) (string, error) {
	var raw string
	err := d.QueryRowContext(ctx, `SELECT coalesce((SELECT json_array(version_id, page, earlier_id, figures) FROM finds
		WHERE question_id = ? AND removed_at = ''), '')`, id).Scan(&raw)
	return raw, errs.Database.Of(err)
}

// clearReading removes a question's reading PSet made, when what it read is
// gone (a find found again without figures, a reading that failed): a
// reading is never shown for figures the problem no longer has. A
// corrected one is the student's, and stays.
func clearReading(ctx context.Context, run *runner.Run, questionID string) error {
	return run.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE readings SET removed_at = ? WHERE question_id = ? AND corrected = 0 AND removed_at = ''`,
			db.Now(), questionID)
		return errs.Database.Of(err)
	})
}

func (s *Service) figuresStep(ctx context.Context, run *runner.Run) error {
	p, ok, err := s.placedFind(ctx, run.SubjectID)
	if err != nil {
		return err
	}
	if !ok || len(p.figures) == 0 {
		return clearReading(ctx, run, run.SubjectID)
	}
	// Corrected, even if removed since: the student's, never read over.
	var corrected bool
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT corrected FROM readings WHERE question_id = ?`, run.SubjectID).Scan(&corrected)
	switch {
	case err == nil && corrected:
		// The student's reading stands.
		return nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return errs.Database.Wrap(err)
	}
	lib := s.c.Materials.Books()
	book, err := lib.Book(ctx, p.versionID)
	if err != nil {
		return err
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return err
	}
	run.Activity("Reading the figures")
	lines, doubts, err := homework.ReadFigures(ctx, m, lib, book, run.SubjectID, p.page, p.statement, p.figures, run.Activity)
	if err != nil {
		// What passes, or waits on the student (a key, credit), is the
		// runner's to retry or wait on; anything else leaves no reading,
		// only a help: the guide reads the figures itself without it.
		if kind, _ := errs.KindOf(err); ctx.Err() != nil || kind == errs.KindPassing || kind == errs.KindWaitingOnYou {
			return err
		}
		slog.Warn("figures: no reading", "question", run.SubjectID, "err", err)
		return clearReading(ctx, run, run.SubjectID)
	}
	if len(lines) == 0 {
		return clearReading(ctx, run, run.SubjectID)
	}
	linesJSON, err := json.Marshal(runLists(lines))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	doubtsJSON, err := json.Marshal(runLists(orNone(doubts)))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return run.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO readings (id, question_id, lines, doubts) VALUES (?, ?, ?, ?)
			ON CONFLICT (question_id) DO UPDATE SET lines = excluded.lines, doubts = excluded.doubts, removed_at = ''
			WHERE readings.corrected = 0`,
			uuid.NewString(), run.SubjectID, string(linesJSON), string(doubtsJSON))
		return errs.Database.Of(err)
	})
}

// readings are the readings of a set's questions still there.
func (s *Service) readings(ctx context.Context, setID string) ([]Reading, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT r.id, r.seq, r.question_id, r.lines, r.doubts, r.corrected
		FROM readings r JOIN questions q ON q.id = r.question_id
		WHERE q.set_id = ? AND q.removed_at = '' AND r.removed_at = '' ORDER BY q.position, q.id`, setID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	out := []Reading{}
	for rows.Next() {
		var r Reading
		var lines, doubts string
		if err := rows.Scan(&r.ID, &r.Seq, &r.QuestionID, &lines, &doubts, &r.Corrected); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		if err := errors.Join(json.Unmarshal([]byte(lines), &r.Lines), json.Unmarshal([]byte(doubts), &r.Doubts)); err != nil {
			return nil, errs.Data.Wrap(err)
		}
		if r.Corrected {
			r.Doubts = [][]doc.Run{}
		}
		out = append(out, r)
	}
	return out, errs.Database.Of(rows.Err())
}

// Figure is a find's figure n (from 0), cropped from its page as a JPEG.
func (s *Service) Figure(ctx context.Context, findID string, n int) ([]byte, error) {
	var questionID string
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT question_id FROM finds WHERE id = ?`, findID).Scan(&questionID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, errs.Gone.New("thing", "figure")
	case err != nil:
		return nil, errs.Database.Wrap(err)
	}
	p, ok, err := s.placedFind(ctx, questionID)
	if err != nil {
		return nil, err
	}
	if !ok || n < 0 || n >= len(p.figures) {
		return nil, errs.Gone.New("thing", "figure")
	}
	f := p.figures[n]
	return homework.CropFigure(ctx, s.c.Materials.Books(), p.versionID, f.PageOf(p.page), f.Rect, homework.FigureWidth)
}

func (s *Service) figureRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/finds/{id}/figures/{n}", httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		n, err := strconv.Atoi(r.PathValue("n"))
		if err != nil {
			return errs.Gone.New("thing", "figure")
		}
		img, err := s.Figure(r.Context(), r.PathValue("id"), n)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "image/jpeg")
		// A find found again keeps its id with new figures: asked again
		// each time.
		w.Header().Set("Cache-Control", "no-cache")
		httpx.Write(w, img)
		return nil
	}))
}
