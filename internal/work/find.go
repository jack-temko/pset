package work

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
)

// A looked-up problem is found by its question's find step (track 5b of
// ideas/backend-courses.md; dependencies-grill D10, D11). In order:
//
//  1. Text naming an earlier set ("HW 3 #4") is that set's problem, by rule.
//  2. The course's textbooks: the one this set's other problems were found
//     in first, then the others, oldest first. A reference is looked for
//     only in a textbook whose numbering places it, where it must be; text
//     is searched for. The old finder's ladder does the looking.
//  3. A label no textbook had ("3.12" from last week) is an earlier set's
//     problem with that label, newest set first.
//  4. The earlier sets' sheets, searched by the problem's words.
//
// Rules 1 and 3 cost no model call. The first that finds it wins; nothing
// found fails the step as something PSet can't do, saying how to point it
// out.

// question is a question as its find reads it.
type question struct {
	id, setID, courseID, text, label string
	pin                              int
	find                             bool
	// boxedOn and boxes are the version the student boxed it on, and where;
	// "" when they haven't.
	boxedOn string
	boxes   []Box
}

func (s *Service) loadQuestion(ctx context.Context, id string) (question, error) {
	var q question
	var boxes string
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT q.id, q.set_id, t.course_id, q.text, q.label, q.pin_page, q.find, q.boxed_version_id, q.boxes
		FROM questions q JOIN sets t ON t.id = q.set_id WHERE q.id = ?`, id).
		Scan(&q.id, &q.setID, &q.courseID, &q.text, &q.label, &q.pin, &q.find, &q.boxedOn, &boxes)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return q, errs.Gone.New("thing", "problem")
	case err != nil:
		return q, errs.Database.Wrap(err)
	}
	return q, errs.Data.Of(json.Unmarshal([]byte(boxes), &q.boxes))
}

// found is a find as it is written.
type found struct {
	versionID, earlierID, label string
	page                        int
	boxes                       []Box
	figures                     []homework.FoundFigure
	statement                   string
	// runs is the statement as runs already, an earlier find's, kept as it
	// is (its math marked up) in place of statement.
	runs json.RawMessage
}

// findInput is what a find reads from the question: a change to it finds the
// problem again.
func findInput(ctx context.Context, d *sql.DB, id string) (string, error) {
	var text, label string
	var pin int
	var find bool
	var boxedOn, boxes string
	err := d.QueryRowContext(ctx, `SELECT text, label, pin_page, find, boxed_version_id, boxes FROM questions WHERE id = ?`, id).
		Scan(&text, &label, &pin, &find, &boxedOn, &boxes)
	if err != nil {
		return "", errs.Database.Wrap(err)
	}
	raw, err := json.Marshal([]any{text, label, pin, find, boxedOn, boxes})
	return string(raw), errs.Data.Of(err)
}

// findStep finds a question's problem. One it can't find has no find: what
// an earlier text, pin or box led to is not this problem, so it is never
// left to show, print or build on.
func (s *Service) findStep(ctx context.Context, run *runner.Run) error {
	err := s.lookUp(ctx, run)
	if err == nil || !endsStep(ctx, run, err) {
		return err
	}
	if werr := run.Write(ctx, func(tx *sql.Tx) error { return dropFind(ctx, tx, run.SubjectID) }); werr != nil {
		// Why it failed is still what the student is told.
		slog.Warn("find: drop what was found before", "question", run.SubjectID, "err", werr)
	}
	return err
}

// endsStep says whether err fails the step, rather than have it run again:
// later, when a try is left, or when what it waits on is back.
func endsStep(ctx context.Context, run *runner.Run, err error) bool {
	if ctx.Err() != nil || runner.IsLater(err) {
		return false
	}
	kind, clears := errs.KindOf(err)
	switch kind {
	case errs.KindWaitingOnYou:
		return false
	case errs.KindPassing:
		return clears == "" && run.Attempt >= runner.Tries
	}
	return true
}

// dropFind takes a question's find away, and the reading of its figures
// (not one the student corrected).
func dropFind(ctx context.Context, tx *sql.Tx, questionID string) error {
	now := db.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE finds SET removed_at = ? WHERE question_id = ? AND removed_at = ''`, now, questionID); err != nil {
		return errs.Database.Wrap(err)
	}
	_, err := tx.ExecContext(ctx, `UPDATE readings SET removed_at = ? WHERE question_id = ? AND corrected = 0 AND removed_at = ''`, now, questionID)
	return errs.Database.Of(err)
}

func (s *Service) lookUp(ctx context.Context, run *runner.Run) error {
	q, err := s.loadQuestion(ctx, run.SubjectID)
	if err != nil {
		return err
	}
	if !q.find {
		// Written out by the student: its text is its statement, and a find
		// from when it was looked up goes (its reading with it).
		return run.Write(ctx, func(tx *sql.Tx) error { return dropFind(ctx, tx, q.id) })
	}
	if q.boxedOn != "" {
		// The student drew where it is: read off their boxes.
		f, err := s.readBoxes(ctx, run, q)
		if err != nil {
			return err
		}
		return run.Write(ctx, func(tx *sql.Tx) error { return writeFind(ctx, tx, q.id, f) })
	}
	if q.pin > 0 {
		// The student said where it is: there, in the first textbook, or
		// nowhere.
		f, ok, err := s.inTextbooks(ctx, run, q)
		switch {
		case ok:
			return run.Write(ctx, func(tx *sql.Tx) error { return writeFind(ctx, tx, q.id, f) })
		case err != nil && !homework.NotFound(err):
			return err
		}
		return notFound.New("name", problemName(q))
	}
	f, ok, err := s.earlierBySet(ctx, q)
	if err != nil {
		return err
	}
	if !ok {
		// An earlier problem with this label still being found is waited
		// for before anything is spent on the textbooks: each look again
		// would pay for their ladders anew.
		if _, _, err := s.earlierByLabel(ctx, q); runner.IsLater(err) {
			return err
		}
		f, ok, err = s.inTextbooks(ctx, run, q)
		if err != nil && !homework.NotFound(err) {
			return err
		}
	}
	missed := err
	if !ok {
		f, ok, err = s.earlierByLabel(ctx, q)
		if err != nil {
			return err
		}
	}
	if !ok {
		f, ok, err = s.inSheets(ctx, run, q)
		if err != nil && !homework.NotFound(err) {
			return err
		}
	}
	if !ok {
		// The last book's "not found" names only that book: the student is
		// told where all PSet looked.
		if missed != nil {
			slog.Info("find: not found", "question", q.id, "last", missed)
		}
		return notFound.New("name", problemName(q))
	}
	return run.Write(ctx, func(tx *sql.Tx) error { return writeFind(ctx, tx, q.id, f) })
}

// problemName is how an error names the problem: by its number when its
// label is one ("problem 2.14"), else by its first words.
var numbered = regexp.MustCompile(`^[A-Za-z]?\d+([.\-]\d+)*[a-z]?$`)

func problemName(q question) string {
	if numbered.MatchString(q.label) {
		return "problem " + q.label
	}
	if len([]rune(q.text)) > 40 {
		return "“" + string([]rune(q.text)[:39]) + "…”"
	}
	return "“" + q.text + "”"
}

// writeFind keeps a question's find, replacing what an earlier find made:
// a question has one.
func writeFind(ctx context.Context, tx *sql.Tx, questionID string, f found) error {
	boxes, err := json.Marshal(orNone(f.boxes))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	figures, err := json.Marshal(orNone(f.figures))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	statement := []byte(f.runs)
	if f.runs == nil {
		if statement, err = json.Marshal(runsOf(f.statement)); err != nil {
			return errs.Data.Wrap(err)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finds (id, question_id, version_id, page, earlier_id, label, boxes, figures, statement)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (question_id) DO UPDATE SET version_id = excluded.version_id, page = excluded.page,
			earlier_id = excluded.earlier_id, label = excluded.label, boxes = excluded.boxes,
			figures = excluded.figures, statement = excluded.statement, removed_at = ''`,
		uuid.NewString(), questionID, f.versionID, f.page, f.earlierID, f.label, string(boxes), string(figures), string(statement))
	return errs.Database.Of(err)
}

func orNone[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// textbooks are the course's textbooks' current versions, in the order a
// find tries them: the one this set's other problems were found in most
// first, then the others, oldest first. Sheets never count.
func (s *Service) textbooks(ctx context.Context, q question) ([]string, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT v.id FROM materials m JOIN versions v ON v.id = m.version_id
		WHERE m.course_id = ?1 AND m.removed_at = '' AND `+store.MaterialTextbook+` = 1
		AND NOT EXISTS (SELECT 1 FROM sets t WHERE t.sheet_id = m.id)
		ORDER BY (SELECT count(*) FROM finds f JOIN versions fv ON fv.id = f.version_id JOIN questions o ON o.id = f.question_id
			WHERE fv.material_id = m.id AND o.set_id = ?2 AND o.id != ?3 AND o.removed_at = '' AND f.removed_at = '') DESC,
			m.added_at, m.id`, q.courseID, q.setID, q.id)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	return scanIDs(rows)
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer cleanup.Close(rows)
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		out = append(out, id)
	}
	return out, errs.Database.Of(rows.Err())
}

// inTextbooks looks for the problem in the course's textbooks, in their
// order. A reference is looked for only in a textbook whose numbering
// places it; when none does, the reference is rewritten by the model in the
// first textbook's form, if it can be. Text that isn't a reference is
// searched for in each. The page the student pointed to is in the first.
func (s *Service) inTextbooks(ctx context.Context, run *runner.Run, q question) (found, bool, error) {
	ids, err := s.textbooks(ctx, q)
	if err != nil {
		return found{}, false, err
	}
	if len(ids) == 0 {
		return found{}, false, s.unshelved(ctx, q)
	}
	// A textbook still being read in has pages and search on the way: look
	// once it is read, rather than call it not there. One whose import
	// failed is looked in as it is.
	if busy, err := s.reading(ctx, ids, ""); err != nil || busy {
		if err == nil {
			err = runner.Later(readingWait, "Waiting for the textbook to be read in")
		}
		return found{}, false, err
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return found{}, false, err
	}
	lib := s.c.Materials.Books()
	books := make([]homework.Book, 0, len(ids))
	for _, id := range ids {
		b, err := lib.Book(ctx, id)
		if err != nil {
			return found{}, false, err
		}
		books = append(books, b)
	}
	p := homework.Problem{ID: q.id, Text: q.text, Label: q.label}
	if q.pin > 0 {
		pin := q.pin
		p.Pinned = &pin
		return s.findIn(ctx, run, m, lib, books[0], p)
	}
	placed := false
	for _, b := range books {
		placed = placed || homework.Placeable(b, p.Text)
	}
	if !placed {
		// Before anything is spent: the book it is in may be one just added.
		if err := s.unshelved(ctx, q); err != nil {
			return found{}, false, err
		}
		run.Activity("Reading the reference")
		rewrite, err := homework.RewriteReference(ctx, m, books[0], p)
		if err != nil {
			return found{}, false, err
		}
		if rewrite != "" {
			p.Text = rewrite
			placed = true
		}
	}
	var last error
	for _, b := range books {
		if placed && !homework.Placeable(b, p.Text) {
			continue
		}
		f, ok, err := s.findIn(ctx, run, m, lib, b, p)
		switch {
		case ok:
			return f, true, nil
		case err != nil && !homework.NotFound(err):
			return found{}, false, err
		case err != nil:
			last = err
		}
	}
	return found{}, false, last
}

// unshelved is Later while a material of the course is being read in that
// may turn out a textbook: a new one is only known to be when its
// numbering is read, and a problem added right after it would otherwise be
// called not found, for good. One the student shelved is what they said.
func (s *Service) unshelved(ctx context.Context, q question) error {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT v.id FROM materials m JOIN versions v ON v.id = m.version_id
		WHERE m.course_id = ? AND m.removed_at = '' AND m.textbook_set = 0 AND v.textbook = 0
		AND NOT EXISTS (SELECT 1 FROM sets t WHERE t.sheet_id = m.id)`, q.courseID)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return err
	}
	// Making it searchable comes after its numbering, and says nothing of it.
	busy, err := s.reading(ctx, ids, step.NameSearch)
	if err == nil && busy {
		err = runner.Later(readingWait, "Waiting for the course's materials to be read in")
	}
	return err
}

// readingWait and findingWait are how long a find waits before looking
// again while a textbook is read in, or an earlier problem it names is
// found.
const (
	readingWait = 20 * time.Second
	findingWait = 5 * time.Second
)

// onModel is SQL for a step waiting for the model to answer again: a key,
// credit, the provider. A find needs the model too, so it waits with it:
// called not found now, it would stay so once the key is saved. Anything
// else a step waits on (search's embeddings) may never come, and a find
// does without it.
const onModel = `(state = 'waiting' AND incident_id IN (SELECT i.id FROM incidents i WHERE i.clears IN ('key', 'credit', 'provider')))`

// stepsUnder is SQL for a step still under way: running, due again, waiting
// its turn or waiting for the model.
const stepsUnder = `(state IN ('running', 'retrying') OR (state = 'waiting' AND incident_id = '') OR ` + onModel + `)`

// reading says whether any of these versions is still being read in: a
// step of its import running, due again, waiting its turn or waiting for the
// model. One whose import failed, or waits on anything else, is looked in as
// it is, so a find never waits on what may never come. but is a step that
// does not count, or "".
func (s *Service) reading(ctx context.Context, versionIDs []string, but step.Name) (bool, error) {
	ids, err := json.Marshal(versionIDs)
	if err != nil {
		return false, errs.Data.Wrap(err)
	}
	var n int
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM json_each(?1) j
		WHERE NOT EXISTS (SELECT 1 FROM steps WHERE subject_kind = 'version' AND subject_id = j.value
			AND name != ?2 AND (state = 'failed' OR (incident_id != '' AND NOT `+onModel+`)))
		AND EXISTS (SELECT 1 FROM steps WHERE subject_kind = 'version' AND subject_id = j.value
			AND name != ?2 AND state IN ('waiting', 'running', 'retrying'))`, string(ids), but).Scan(&n)
	return n > 0, errs.Database.Of(err)
}

// findIn runs the old finder in one book.
func (s *Service) findIn(ctx context.Context, run *runner.Run, m homework.FindModel, lib homework.Library, b homework.Book, p homework.Problem) (found, bool, error) {
	loc, err := homework.Find(ctx, m, lib, b, p, run.Activity)
	if err != nil {
		return found{}, false, err
	}
	f := found{versionID: b.ID, page: loc.Page, label: loc.Label, statement: loc.Statement, figures: loc.Figures}
	if loc.Rect != nil {
		r := *loc.Rect
		f.boxes = []Box{{Page: loc.Page, X: r.X, Y: r.Y, W: r.W, H: r.H, Kind: BoxKindText}}
	}
	return f, true, nil
}

func (s *Service) findModel(ctx context.Context, run *runner.Run) (homework.FindModel, error) {
	client, err := run.Client(ctx)
	if err != nil {
		return homework.FindModel{}, err
	}
	return homework.NewFindModel(client, s.c.ChatModel, run.Request), nil
}

// setNamed reads a reference to an earlier set's problem: "HW 3 #4",
// "problem 4 of problem set 3", "#4 from homework 3".
var (
	setFirst = regexp.MustCompile(`(?i)\b(?:hw|homework|ps|problem set|set|assignment)\s*#?\s*(\d+)\D{0,12}?(?:#|no\.?|problem|q|question)\s*(\d+)\b`)
	setLast  = regexp.MustCompile(`(?i)(?:#|no\.?|problem|q|question)\s*(\d+)\s*(?:of|from|in)\s*(?:the\s*)?(?:hw|homework|ps|problem set|set|assignment)\s*#?\s*(\d+)\b`)
)

// earlierBySet is the earlier set's problem the text names, by its set's
// number and its own: the set whose title carries that number (newest first)
// and, in it, the problem labelled so, else the one at that place.
func (s *Service) earlierBySet(ctx context.Context, q question) (found, bool, error) {
	set, n := "", ""
	if m := setFirst.FindStringSubmatch(q.text); m != nil {
		set, n = m[1], m[2]
	} else if m := setLast.FindStringSubmatch(q.text); m != nil {
		n, set = m[1], m[2]
	} else {
		return found{}, false, nil
	}
	pos, err := strconv.Atoi(n)
	if err != nil || pos < 1 {
		return found{}, false, nil
	}
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT id, title FROM sets
		WHERE course_id = ? AND removed_at = '' AND `+before+` ORDER BY created_at DESC, id DESC`, q.courseID, q.setID)
	if err != nil {
		return found{}, false, errs.Database.Wrap(err)
	}
	n0 := strings.TrimLeft(set, "0")
	if n0 == "" {
		cleanup.Close(rows)
		return found{}, false, nil
	}
	// A title naming the number as the set's ("HW 3", "Problem set 3") wins
	// over one where it is just a number ("Set 5 (covers Ch. 3)").
	named := regexp.MustCompile(`(?i)\b(?:hw|homework|ps|problem set|set|assignment)\s*#?\s*0*` + n0 + `\b`)
	bare := regexp.MustCompile(`(^|\D)0*` + n0 + `(\D|$)`)
	var setID, loose string
	func() {
		defer cleanup.Close(rows)
		for rows.Next() {
			var id, title string
			if rows.Scan(&id, &title) != nil {
				continue
			}
			if setID == "" && named.MatchString(title) {
				setID = id
			}
			if loose == "" && bare.MatchString(title) {
				loose = id
			}
		}
	}()
	if setID == "" {
		setID = loose
	}
	if setID == "" {
		return found{}, false, nil
	}
	var id string
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT id FROM questions WHERE set_id = ?1 AND removed_at = ''
		ORDER BY label = ?2 DESC, position LIMIT 1 OFFSET (CASE WHEN EXISTS
			(SELECT 1 FROM questions WHERE set_id = ?1 AND removed_at = '' AND label = ?2) THEN 0 ELSE ?3 END)`,
		setID, strconv.Itoa(pos), pos-1).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return found{}, false, nil
	case err != nil:
		return found{}, false, errs.Database.Wrap(err)
	}
	return s.earlier(ctx, id)
}

// earlierByLabel is an earlier set's problem with the question's label,
// newest set first: "3.12" that no textbook had is last week's 3.12. A
// problem the student boxed has no label of its own, so goes by its find's.
func (s *Service) earlierByLabel(ctx context.Context, q question) (found, bool, error) {
	if q.label == "" {
		return found{}, false, nil
	}
	var id string
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT o.id FROM questions o JOIN sets t ON t.id = o.set_id
		WHERE t.course_id = ? AND ? = CASE WHEN o.boxed_version_id != '' AND o.label = ''
			THEN (SELECT f.label FROM finds f WHERE f.question_id = o.id AND f.removed_at = '') ELSE o.label END
			AND o.removed_at = '' AND t.removed_at = '' AND `+setBefore("t", "?")+`
		ORDER BY t.created_at DESC, t.id DESC, o.position LIMIT 1`, q.courseID, q.label, q.setID).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return found{}, false, nil
	case err != nil:
		return found{}, false, errs.Database.Wrap(err)
	}
	return s.earlier(ctx, id)
}

// before is SQL for a set added before the set ?: only an earlier set's
// problem is built on, so two sets never point at each other (a cycle the
// purge would keep for good).
var before = setBefore("sets", "?")

// setBefore is that SQL for the sets table t, with param the placeholder
// of the set's id.
func setBefore(t, param string) string {
	return `(` + t + `.created_at, ` + t + `.id) < (SELECT b.created_at, b.id FROM sets b WHERE b.id = ` + param + `)`
}

// earlier is a find on an earlier question: its statement and figures as
// that question's find has them, or its own text when it was written out.
// One still being found is waited for; one looked up and not found is no
// find to build on.
func (s *Service) earlier(ctx context.Context, id string) (found, bool, error) {
	f := found{earlierID: id}
	var text, statement, figures string
	var lookedUp, have, finding bool
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT q.text, q.find, f.id IS NOT NULL, coalesce(f.statement, ''), coalesce(f.figures, '[]'),
		coalesce(nullif(f.label, ''), q.label),
		EXISTS (SELECT 1 FROM steps WHERE subject_kind = 'question' AND subject_id = q.id AND name = 'find' AND `+stepsUnder+`)
		FROM questions q LEFT JOIN finds f ON f.question_id = q.id AND f.removed_at = '' WHERE q.id = ?`, id).
		Scan(&text, &lookedUp, &have, &statement, &figures, &f.label, &finding)
	if err != nil {
		return found{}, false, errs.Database.Wrap(err)
	}
	switch {
	case lookedUp && finding:
		// Also when it has a find: it is being found again, so that one may
		// be of another problem.
		return found{}, false, runner.Later(findingWait, "Waiting for the earlier problem to be found")
	case lookedUp && !have:
		return found{}, false, nil
	}
	f.statement = text
	if statement != "" {
		f.runs = json.RawMessage(statement)
	}
	if err := json.Unmarshal([]byte(figures), &f.figures); err != nil {
		return found{}, false, errs.Data.Wrap(err)
	}
	return f, true, nil
}

// maxSheets is how many earlier sheets a find looks through.
const maxSheets = 3

// inSheets searches the newest earlier sets' sheets for the problem's
// words, newest set first.
func (s *Service) inSheets(ctx context.Context, run *runner.Run, q question) (found, bool, error) {
	// Earlier sets' sheets only, never this set's own (sets from one sheet
	// share it), and the newest few: each is a ladder of model calls.
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT DISTINCT m.version_id FROM sets t JOIN materials m ON m.id = t.sheet_id
		WHERE t.course_id = ?1 AND t.removed_at = '' AND m.removed_at = '' AND m.version_id != ''
		AND m.id != (SELECT sheet_id FROM sets WHERE id = ?2) AND `+setBefore("t", "?2")+`
		ORDER BY t.created_at DESC, t.id DESC LIMIT ?3`, q.courseID, q.setID, maxSheets)
	if err != nil {
		return found{}, false, errs.Database.Wrap(err)
	}
	ids, err := scanIDs(rows)
	if err != nil || len(ids) == 0 {
		return found{}, false, err
	}
	m, err := s.findModel(ctx, run)
	if err != nil {
		return found{}, false, err
	}
	lib := s.c.Materials.Books()
	var last error
	for _, id := range ids {
		b, err := lib.Book(ctx, id)
		if err != nil {
			return found{}, false, err
		}
		f, ok, err := s.findIn(ctx, run, m, lib, b, homework.Problem{ID: q.id, Text: q.text, Label: q.label})
		switch {
		case ok:
			return f, true, nil
		case err != nil && !homework.NotFound(err):
			return found{}, false, err
		case err != nil:
			last = err
		}
	}
	return found{}, false, last
}
