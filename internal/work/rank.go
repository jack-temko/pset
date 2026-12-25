package work

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/runner"
)

// A set's problems are ranked by difficulty, 1 to 5 against each other, by
// its rank step (track 5b): the old ranking, one cheap call over the whole
// set once its problems are found, else a guess from each one's length,
// parts and figures. It runs again when the set's problems change (one
// added or removed, a note edited, a find found again): the runner looks
// at a set again when anything it owns changes (Runner.Touched).

// rankWait is how long the ranking waits for the set's problems to be
// found before it looks again.
const rankWait = 2 * time.Second

// rankInput is what a ranking reads: each of the set's problems still
// there, in order, with its words, notes and what was found for it.
func rankInput(ctx context.Context, d *sql.DB, setID string) (string, error) {
	var raw string
	err := d.QueryRowContext(ctx, `SELECT coalesce(json_group_array(json_array(q.id, q.label, q.text, q.notes,
			coalesce(f.statement, ''), coalesce(json_array_length(f.figures), 0))), '[]')
		FROM (SELECT * FROM questions WHERE set_id = ? AND removed_at = '' ORDER BY position, id) q
		LEFT JOIN finds f ON f.question_id = q.id AND f.removed_at = ''`, setID).Scan(&raw)
	return raw, errs.Database.Of(err)
}

// rankItems are the set's problems still there, as the ranking reads them.
func (s *Service) rankItems(ctx context.Context, setID string) ([]homework.RankItem, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT q.id, q.label, q.text, q.notes,
			coalesce(f.statement, '[]'), coalesce(json_array_length(f.figures), 0)
		FROM questions q LEFT JOIN finds f ON f.question_id = q.id AND f.removed_at = ''
		WHERE q.set_id = ? AND q.removed_at = '' ORDER BY q.position, q.id`, setID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	var out []homework.RankItem
	for rows.Next() {
		var it homework.RankItem
		var notes, statement string
		if err := rows.Scan(&it.ID, &it.Label, &it.Text, &notes, &statement, &it.Figures); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		var ns [][]doc.Run
		if err := errors.Join(json.Unmarshal([]byte(notes), &ns), json.Unmarshal([]byte(statement), &it.Statement)); err != nil {
			return nil, errs.Data.Wrap(err)
		}
		it.Notes = ns
		out = append(out, it)
	}
	return out, errs.Database.Of(rows.Err())
}

func (s *Service) rankStep(ctx context.Context, run *runner.Run) error {
	// Ranked on what was found: a problem still being found would be
	// ranked on the student's few words. One whose find failed is ranked
	// as it is. One waiting for the model (a key, credit, the provider) is
	// waited for: the ranking needs the same.
	var finding bool
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM steps s JOIN questions q ON q.id = s.subject_id
		WHERE s.subject_kind = 'question' AND s.name = 'find' AND q.set_id = ? AND q.removed_at = '' AND `+stepsUnder+`)`,
		run.SubjectID).Scan(&finding)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	if finding {
		return runner.Later(rankWait, "Waiting for the problems to be found")
	}
	items, err := s.rankItems(ctx, run.SubjectID)
	if err != nil || len(items) == 0 {
		return err
	}
	var m homework.FindModel
	if len(items) > 1 {
		// One alone is ranked with no call, so needs no key.
		m, err = s.findModel(ctx, run)
	}
	if err != nil {
		return err
	}
	run.Activity("Ranking the problems")
	scores, err := homework.Rank(ctx, m, items)
	if err != nil {
		return err
	}
	return run.Write(ctx, func(tx *sql.Tx) error {
		for _, it := range items {
			if _, err := tx.ExecContext(ctx, `UPDATE questions SET difficulty = ? WHERE id = ? AND difficulty != ?`,
				scores[it.ID], it.ID, scores[it.ID]); err != nil {
				return errs.Database.Wrap(err)
			}
		}
		return nil
	})
}
