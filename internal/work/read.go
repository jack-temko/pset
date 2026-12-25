package work

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/pagenum"
	"github.com/jackt/pset/internal/pdf"
	"github.com/jackt/pset/internal/probnum"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
)

// Materials is where a read keeps its sheet: an upload or a web address
// brought in as a material in the read's own write, and the file it was kept
// as.
type Materials interface {
	Bring(ctx context.Context, uploadID, url string) (*material.Adopted, error)
	// Again brings in what a sheet is now: a new upload of it, or, with
	// none, what its web address gives.
	Again(ctx context.Context, materialID, uploadID string) (*material.Adopted, error)
	// VersionFile is where a version's file is.
	VersionFile(versionID string) string
	// Books is the material versions as the finder reads books.
	Books() homework.Library
}

// The old homework's caps on what a read takes in and gives back.
const (
	maxAssignmentText = 60000
	maxGroups         = 40
	maxRows           = 80
	// scanPages is how many pages of a sheet without text are looked at.
	scanPages = 4
)

// declareReads adds the reads' actions and, with a runner, their step.
func (s *Service) declareReads() {
	a := s.c.Actions
	action.Add(a, action.Def[StartRead]{
		ID: "read.start", Name: "Read an assignment", Undoable: true, Costs: true,
		Undone: "Took back the reading.", Redone: "Reading it again.",
		Run: s.startRead,
		Try: func(sd action.Seed) StartRead { return StartRead{CourseID: sd.CourseID, UploadID: sd.UploadID} },
	})
	action.Add(a, action.Def[CheckRead]{
		ID: "read.check", Name: "Check the sheet again", Undoable: true, Costs: true,
		Undone: "The sheet is back to the version before.", Redone: "Put the new version of the sheet back.",
		Run: s.checkRead,
		Try: func(sd action.Seed) CheckRead { return CheckRead{SheetID: sd.WebMaterialID} },
	})
	action.Add(a, action.Def[DismissRead]{
		ID: "read.dismiss", Name: "Dismiss", Undoable: true,
		Undone: "Brought the reading back.", Redone: "Dismissed it again.",
		Run: s.dismissRead,
		Try: func(sd action.Seed) DismissRead { return DismissRead{ID: sd.ReadID} },
	})
	action.Add(a, action.Def[ImportRead]{
		ID: "read.import", Name: "Add the homework", Undoable: true,
		Undone: "Took back the homework added.", Redone: "Added the homework again.",
		Run: s.importRead,
		Try: func(sd action.Seed) ImportRead {
			return ImportRead{ReadID: sd.ReadID, Groups: []ImportGroup{{Title: "Problem set 6", Due: "2026-12-15", Rows: []Draft{{Text: "Sketch the circuit."}}}}}
		},
	})
	if s.c.Runner != nil {
		s.c.Runner.Add(runner.Pipeline{Kind: change.ResourceRead, Steps: []runner.Handler{
			{Name: step.NameRead, Model: llm.Reader.Model, Run: s.readStep},
		}})
		s.c.Runner.Add(runner.Pipeline{Kind: change.ResourceQuestion, Steps: []runner.Handler{
			{Name: step.NameFind, Model: llm.Finder.Model, Input: findInput, Run: s.findStep},
			{Name: step.NameFigures, Model: llm.Reader.Model, Input: figuresInput, Run: s.figuresStep},
		}})
		s.c.Runner.Add(runner.Pipeline{Kind: change.ResourceSet, Steps: []runner.Handler{
			{Name: step.NameRank, Model: llm.Reader.Model, Input: rankInput, Run: s.rankStep},
		}})
	}
}

// startRead keeps the sheet, uploaded or from a web address, as a material
// (the same file or address the course already has is that one) and the
// read, in one write, and starts reading. It is the student's to undo, since
// it may move a sheet the course has to a new version: Undo takes the
// reading back with it.
func (s *Service) startRead(ctx context.Context, do *action.Do, in StartRead) error {
	if s.c.Materials == nil {
		return errs.Unexpected.Wrap(errors.New("work: reads need the materials"))
	}
	up, err := s.c.Materials.Bring(ctx, in.UploadID, in.URL)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	err = do.Write(ctx, change.ResourceRead, id, func(tx *sql.Tx) error {
		sheet, err := up.Insert(ctx, tx, in.CourseID, true)
		if err != nil {
			return err
		}
		return s.addRead(ctx, tx, newRead{id: id, source: up.Name(), sheetID: sheet, courseID: in.CourseID, setID: in.SetID, reading: "null"})
	})
	up.Settle(err)
	return err
}

// checkRead brings in what a sheet is now (its web address opened again, or
// a new upload of it) as the sheet's new version, and reads it for review,
// in one write. A sheet that has not changed since it was last read is not
// read again: what was left of it is offered from that reading, with nothing
// spent, and when nothing was, nothing happens.
func (s *Service) checkRead(ctx context.Context, do *action.Do, in CheckRead) error {
	if s.c.Materials == nil {
		return errs.Unexpected.Wrap(errors.New("work: reads need the materials"))
	}
	up, err := s.c.Materials.Again(ctx, in.SheetID, in.UploadID)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	err = do.Write(ctx, change.ResourceRead, id, func(tx *sql.Tx) error {
		r := newRead{id: id, source: up.Name(), sheetID: in.SheetID, setID: in.SetID, reading: "null"}
		replaced := up.Replace(ctx, tx, in.SheetID)
		if replaced != nil && !errors.Is(replaced, action.ErrUnchanged) {
			return replaced
		}
		if err := tx.QueryRowContext(ctx, `SELECT course_id FROM materials WHERE id = ?`, in.SheetID).Scan(&r.courseID); err != nil {
			return errs.Database.Wrap(err)
		}
		if replaced != nil {
			var err error
			if r.reading, err = s.stillToReview(ctx, tx, r); err != nil {
				return err
			}
		}
		return s.addRead(ctx, tx, r)
	})
	up.Settle(err)
	return err
}

// stillToReview is the reading of a sheet's current version, when it still
// has something to offer; "null" when no one has read that version yet (its
// address was checked as a material's); and action.ErrUnchanged when it has
// nothing, or is being read now.
func (s *Service) stillToReview(ctx context.Context, tx *sql.Tx, r newRead) (string, error) {
	var reading string
	var underWay bool
	if err := tx.QueryRowContext(ctx, `SELECT v.reading, EXISTS (SELECT 1 FROM reads r JOIN steps s ON s.subject_kind = 'read' AND s.subject_id = r.id
			WHERE r.sheet_id = m.id AND r.version_id = v.id AND r.removed_at = '' AND r.result = 'null' AND s.state != ?)
		FROM materials m JOIN versions v ON v.id = m.version_id WHERE m.id = ?`, step.StateFailed, r.sheetID).Scan(&reading, &underWay); err != nil {
		return "", errs.Database.Wrap(err)
	}
	switch {
	case underWay:
		return "", action.ErrUnchanged
	case reading == "null":
		return reading, nil
	}
	_, st, err := textbook(ctx, tx, r.courseID)
	if err != nil {
		return "", err
	}
	a, err := assignment(reading, st)
	if err != nil {
		return "", err
	}
	if err := mark(ctx, tx, st, &Read{SheetID: r.sheetID, SetID: r.setID}, &a); err != nil {
		return "", err
	}
	if !slices.ContainsFunc(a.Groups, AssignmentGroup.offers) {
		return "", action.ErrUnchanged
	}
	return reading, nil
}

// newRead is a read about to be added. reading is what was read before, its
// step then done at once; "null" to read the sheet.
type newRead struct{ id, source, sheetID, courseID, setID, reading string }

// addRead adds a read of a sheet as it is now, for the set it updates if it
// names one, and starts reading. The sheet's reads still open are dismissed:
// they would offer the sheet as it was.
func (s *Service) addRead(ctx context.Context, tx *sql.Tx, r newRead) error {
	if r.setID != "" {
		if err := inCourse(ctx, tx, r.setID, r.courseID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reads SET removed_at = ? WHERE sheet_id = ? AND removed_at = ''`, db.Now(), r.sheetID); err != nil {
		return errs.Database.Wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO reads (id, course_id, source, sheet_id, version_id, set_id, result, created_at)
		SELECT ?, ?, ?, id, version_id, ?, ?, ? FROM materials WHERE id = ?`,
		r.id, r.courseID, r.source, r.setID, r.reading, db.Now(), r.sheetID); err != nil {
		return errs.Database.Wrap(err)
	}
	if s.c.Runner == nil {
		return nil
	}
	return s.c.Runner.Start(ctx, tx, change.ResourceRead, r.id)
}

// inCourse fails Gone unless the set is there and in the course: a read
// never names, nor updates, another course's set.
func inCourse(ctx context.Context, tx *sql.Tx, setID, courseID string) error {
	if err := visible(ctx, tx, change.ResourceSet, setID, "assignment"); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sets WHERE id = ? AND course_id = ?`, setID, courseID).Scan(&n); err != nil {
		return errs.Database.Wrap(err)
	}
	if n == 0 {
		return errs.Gone.New("thing", "assignment")
	}
	return nil
}

func (s *Service) dismissRead(ctx context.Context, do *action.Do, in DismissRead) error {
	return do.Write(ctx, change.ResourceRead, in.ID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceRead, in.ID, "reading"); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE reads SET removed_at = ? WHERE id = ?`, db.Now(), in.ID)
		return action.One(res, err, "reading")
	})
}

// textbook is the course's textbook a read and a split go by: the oldest
// that has worked out its numbering (track 5b picks per set, D11), else the
// oldest still being read in, with no numbering yet. Empty when the course
// has none.
func textbook(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, courseID string) (title string, st probnum.Style, err error) {
	var raw string
	// The oldest whose numbering is known, else the oldest still being
	// read in (its title is known, its numbering not yet). Never a sheet.
	err = q.QueryRowContext(ctx, `SELECT `+store.MaterialTitle+`, v.problems FROM materials m JOIN versions v ON v.id = m.version_id
		WHERE m.course_id = ? AND `+store.MaterialTextbook+` = 1 AND m.removed_at = ''
		AND NOT EXISTS (SELECT 1 FROM sets WHERE sets.sheet_id = m.id) AND NOT EXISTS (SELECT 1 FROM reads WHERE reads.sheet_id = m.id)
		ORDER BY v.problems = 'null', m.added_at, m.id LIMIT 1`, courseID).Scan(&title, &raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", st, nil
	case err != nil:
		return "", st, errs.Database.Wrap(err)
	}
	return title, st, errs.Data.Of(json.Unmarshal([]byte(raw), &st))
}

// readStep reads the sheet out into dates and lines, with one Reader call
// and the old homework's prompt, and keeps the result on the read, and on
// the version it read, for a check that finds the sheet unchanged. A read
// that began with an earlier reading of the version has nothing to do.
func (s *Service) readStep(ctx context.Context, run *runner.Run) error {
	var courseID, version, had string
	if err := s.c.Store.DB.QueryRowContext(ctx, `SELECT course_id, version_id, result FROM reads WHERE id = ?`, run.SubjectID).
		Scan(&courseID, &version, &had); err != nil {
		return errs.Database.Wrap(err)
	}
	if had != "null" {
		return nil
	}
	title, st, err := textbook(ctx, s.c.Store.DB, courseID)
	if err != nil {
		return err
	}
	run.Activity("Looking at the sheet")
	content, err := sheetParts(ctx, s.c.Materials.VersionFile(version))
	if err != nil {
		return err
	}
	client, err := run.Client(ctx)
	if err != nil {
		return err
	}
	msg := llm.PartsContent(llm.TextPart("The assignment:"))
	for _, p := range content {
		msg.AppendPart(p)
	}
	run.Activity("Reading the assignment")
	reply, err := client.ChatOnce(ctx, run.Request(llm.ChatRequest{Model: llm.Reader.Model, Messages: []llm.Message{
		llm.TextMessage("system", assignmentBrief(title, st, time.Now())),
		{Role: "user", Content: msg},
	}}))
	if err != nil {
		return err
	}
	a, err := readOut(reply, st)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return run.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE versions SET reading = ? WHERE id = ?`, string(raw), version); err != nil {
			return errs.Database.Wrap(err)
		}
		_, err := tx.ExecContext(ctx, `UPDATE reads SET result = ? WHERE id = ?`, string(raw), run.SubjectID)
		return errs.Database.Of(err)
	})
}

// sheetParts is a sheet as the model is shown it: a PDF's text, or, for a
// scan, its first pages as images.
func sheetParts(ctx context.Context, path string) ([]llm.Part, error) {
	text, err := pdf.Text(ctx, path)
	if err != nil {
		return nil, pdfUnreadable.Wrap(err)
	}
	if len(strings.TrimSpace(strings.ReplaceAll(text, "\f", ""))) > 40 {
		return []llm.Part{llm.TextPart(clip(text, maxAssignmentText))}, nil
	}
	var parts []llm.Part
	for n := 1; n <= scanPages; n++ {
		img, err := pdf.PageImage(ctx, path, n, 150)
		if err != nil {
			break
		}
		parts = append(parts, llm.ImagePart("data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(img)))
	}
	if len(parts) == 0 {
		return nil, pdfUnreadable.New()
	}
	return parts, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// readOut is the model's reply as an assignment: dates as groups, within
// the caps, each textbook line read as the questions it becomes.
func readOut(reply string, st probnum.Style) (Assignment, error) {
	var read struct {
		Title  string `json:"title"`
		Groups []struct {
			Due   string `json:"due"`
			Title string `json:"title"`
			Rows  []struct {
				Kind RowKind `json:"kind"`
				Text string  `json:"text"`
			} `json:"rows"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(llm.Unfence(reply)), &read); err != nil {
		slog.Warn("assignment: reply wasn't JSON", "err", err)
		return Assignment{}, replyUnreadable.Wrap(err)
	}
	out := Assignment{Title: strings.TrimSpace(read.Title), Groups: []AssignmentGroup{}}
	for _, g := range read.Groups {
		if len(out.Groups) == maxGroups {
			break
		}
		due, _ := cleanDate(g.Due)
		group := AssignmentGroup{Due: due, Title: strings.TrimSpace(g.Title), Rows: []AssignmentRow{}, Gone: []SetQuestion{}}
		for _, r := range g.Rows {
			text := strings.TrimSpace(r.Text)
			if text == "" || len(group.Rows) == maxRows {
				continue
			}
			row := AssignmentRow{Kind: r.Kind, Text: text, Labels: []string{}, Notes: []string{}, Present: []string{}, Changed: []NotesChange{}}
			switch r.Kind {
			case RowKindTextbook:
				row.Labels, row.Notes, row.Unread = readLine(text, st)
			case RowKindOwn, RowKindOther:
			default:
				row.Kind = RowKindOther
			}
			group.Rows = append(group.Rows, row)
		}
		if len(group.Rows) > 0 {
			out.Groups = append(out.Groups, group)
		}
	}
	if len(out.Groups) == 0 {
		return Assignment{}, noHomeworkFound.New()
	}
	for i, g := range out.Groups {
		if g.Title == "" {
			out.Groups[i].Title = defaultTitle(out.Title, g.Due, len(out.Groups) > 1)
		}
	}
	return out, nil
}

// readLine is a textbook line as the questions it becomes, in the
// textbook's numbering, and the notes they carry; unread when it isn't a
// reference the numbering can place, and, with no textbook whose numbering
// is known, as typed, for the student to look at.
func readLine(text string, st probnum.Style) (labels, notes []string, unread bool) {
	if _, ok := ParseRefs(text, st); !ok || st.Form == "" {
		return []string{}, []string{}, true
	}
	labels, notes = []string{}, []string{}
	for _, q := range splitDraft(Draft{Text: text, Find: true}, st) {
		labels = append(labels, q.label)
		for _, n := range q.notes {
			if !slices.Contains(notes, n) {
				notes = append(notes, n)
			}
		}
	}
	return labels, notes, false
}

// assignment is a kept reading, its textbook lines read again in the
// textbook's numbering as it is known now: a set's problems are, and the two
// are compared.
func assignment(raw string, st probnum.Style) (Assignment, error) {
	var a Assignment
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return Assignment{}, errs.Data.Wrap(err)
	}
	for gi := range a.Groups {
		for ri := range a.Groups[gi].Rows {
			if r := &a.Groups[gi].Rows[ri]; r.Kind == RowKindTextbook {
				r.Labels, r.Notes, r.Unread = readLine(r.Text, st)
			}
		}
	}
	return a, nil
}

// defaultTitle names a set without a title of its own. One date's sheet is
// the document's name ("Assignment #3"); a semester's table names every
// date the same, so there it's when it's due, which tells the sets apart.
func defaultTitle(name, due string, several bool) string {
	t, err := time.Parse("2006-01-02", due)
	switch {
	case name != "" && !several:
		return name
	case err == nil:
		return "Homework due " + t.Format("Jan 2")
	case name != "":
		return name
	}
	return "Homework"
}

// assignmentBrief is the prompt filled in: today, and the course's textbook
// and its numbering, or that it has none yet (the old homework always had a
// book; a course may not).
func assignmentBrief(title string, st probnum.Style, now time.Time) string {
	textbook := fmt.Sprintf("The course's textbook is %q, and in it\n%s.", title, styleSentence(st))
	switch {
	case title == "":
		textbook = "The course has no textbook yet."
	case st.Form == "":
		textbook = fmt.Sprintf("The course's textbook is %q.", title)
	}
	return fmt.Sprintf(assignmentPrompt, now.Format("Monday, January 2, 2006"), textbook)
}

// styleSentence says how a textbook numbers its problems, for the prompt.
func styleSentence(st probnum.Style) string {
	switch st.Form {
	case probnum.FormLocal:
		return `problems start again in each section, so a reference names the section and the number ("2.1: 1, 4" or "3.1 #7")`
	case probnum.FormSection:
		return `problems are numbered like 2.1.4 (section, then problem)`
	}
	return "problems are numbered like 4.27 (chapter, then problem)"
}

// assignmentPrompt is the old homework's, word for word (rule 1), but for two
// changes: "book" became "textbook", in the row kind and the prose about it
// (the contract's word), and the textbook's sentence is filled in, saying so
// when the course has none or its numbering isn't known yet. No eval covers
// assignment reads: track 0's bar has none, and track 5's evals should.
// Filled by assignmentBrief.
const assignmentPrompt = `You read a course's homework assignment for a student, from what their professor gave them: a
PDF, a web page, a photo, or pasted text. Today is %s. %s

Reply with only JSON, no prose and no code fence:
{"title": "Assignment #3", "groups": [{"due": "2026-09-15", "title": "Assignment #3", "rows": [
  {"kind": "textbook", "text": "Problem 2.1.4, p. 57."},
  {"kind": "own", "text": "There are 24 letters in the Greek alphabet. (a) How many ...? (b) ..."},
  {"kind": "other", "text": "Reading: Sections 2.1 to 2.4"}]}]}

- title: the document's own name for the assignment, or "".
- A group is everything due on one date, in the document's order. due is the date as YYYY-MM-DD,
  its year worked out from the document and today, or "" when none is given. title is the
  group's own name if it has one, else "".
- A table with a row a lecture and a column of problems (a semester schedule) is one group per
  due date, gathering every row due then.
- rows, one per line of homework as the document gives it:
  - "textbook": problems from the textbook. text is the line as written, the reference and every
    note with it, like "2.1: 1, 4, 6 (do c, 6 pts each)", "4.25 (no PSpice or MultiSim)" or
    "Problem 2.3.4, p. 60. Express your answer in terms of p." Keep notes in the line.
  - "own": a problem the professor wrote out. text is all of it, every part, as written, with
    math in LaTeX between $...$. A textbook problem with changes ("do problem 2.5.2, but for 500
    packets") is "textbook", the changes kept as its note.
  - "other": anything that isn't a problem to hand in: reading, quizzes done but not handed in,
    lecture notes, links.
- Leave out headings, footers, copyright lines and page numbers.`

// importRead makes each group the student kept into a set pointing at the
// sheet, or updates the set it names, and is done with the read: one write,
// so one Undo takes it all back.
func (s *Service) importRead(ctx context.Context, do *action.Do, in ImportRead) error {
	if len(in.Groups) == 0 {
		return noGroups.New().OnField("groups")
	}
	return do.Write(ctx, change.ResourceRead, in.ReadID, func(tx *sql.Tx) error {
		if err := visible(ctx, tx, change.ResourceRead, in.ReadID, "reading"); err != nil {
			return err
		}
		var courseID, sheet, result string
		if err := tx.QueryRowContext(ctx, `SELECT course_id, sheet_id, result FROM reads WHERE id = ?`, in.ReadID).Scan(&courseID, &sheet, &result); err != nil {
			return errs.Database.Wrap(err)
		}
		_, st, err := textbook(ctx, tx, courseID)
		if err != nil {
			return err
		}
		a, err := assignment(result, st)
		if err != nil {
			return err
		}
		sets, err := sheetSets(ctx, tx, sheet, st)
		if err != nil {
			return err
		}
		own := match(a.Groups, sets, st)
		changed := false
		for _, g := range in.Groups {
			i, err := groupOf(a, g)
			if err != nil {
				return err
			}
			from := sheetGroup{sheet: sheet}
			if i >= 0 {
				from.group = &a.Groups[i]
				if own[i] != nil && own[i].dropped() {
					from.removed = own[i].took
				}
			}
			did, err := s.importGroup(ctx, tx, courseID, from, g, st)
			if err != nil {
				return err
			}
			changed = changed || did
		}
		if !changed {
			return nothingToAdd.New().OnField("groups")
		}
		_, err = tx.ExecContext(ctx, `UPDATE reads SET removed_at = ? WHERE id = ?`, db.Now(), in.ReadID)
		return errs.Database.Of(err)
	})
}

// sheetGroup is where an imported group is from: its sheet, the read's group
// (nil when that can't be told), and what the student took of it in a set
// since removed.
type sheetGroup struct {
	sheet   string
	group   *AssignmentGroup
	removed *accepted
}

// importGroup makes one group's set, or applies it to the set it names: new
// lines added (what the set has skipped), instructions rewritten, questions
// taken out, its due date moved. The set keeps what it took from the sheet's
// group it is from. It says whether anything changed.
func (s *Service) importGroup(ctx context.Context, tx *sql.Tx, courseID string, from sheetGroup, g ImportGroup, st probnum.Style) (bool, error) {
	var rows []Draft
	for _, r := range g.Rows {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		if utf8.RuneCountInString(r.Text) > maxDraft {
			return false, draftTooLong.New("max", strconv.Itoa(maxDraft)).OnField("groups")
		}
		rows = append(rows, r)
	}
	if g.SetID == "" {
		if len(rows) == 0 {
			return false, nil
		}
		title, err := cleanTitle(g.Title)
		if err != nil {
			return false, err
		}
		due, err := cleanDate(g.Due)
		if err != nil {
			return false, err
		}
		id := uuid.NewString()
		if _, err := tx.ExecContext(ctx, `INSERT INTO sets (id, course_id, title, due, sheet_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			id, courseID, title, due, from.sheet, db.Now()); err != nil {
			return false, errs.Database.Wrap(err)
		}
		if err := s.startRank(ctx, tx, id); err != nil {
			return false, err
		}
		drafts, err := cleanDrafts(rows)
		if err != nil {
			return false, err
		}
		if err := s.insertQuestions(ctx, tx, id, drafts); err != nil {
			return false, err
		}
		return true, accept(ctx, tx, id, from.sheet, from.group, from.removed, st)
	}
	if err := inCourse(ctx, tx, g.SetID, courseID); err != nil {
		return false, err
	}
	has, err := setHas(ctx, tx, g.SetID, st)
	if err != nil {
		return false, err
	}
	var add []Draft
	for _, r := range rows {
		for _, q := range splitDraft(r, st) {
			if !has.holds(q) {
				add = append(add, Draft{Text: q.text, Find: q.find})
			}
		}
	}
	mine := map[string]bool{}
	for _, q := range has.qs {
		mine[q.id] = true
	}
	changed := false
	for _, n := range g.Notes {
		if !mine[n.QuestionID] {
			continue
		}
		lines, err := cleanNotes(n.Notes)
		if err != nil {
			return false, err
		}
		raw, err := json.Marshal(runLists(lines))
		if err != nil {
			return false, errs.Data.Wrap(err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE questions SET notes = ? WHERE id = ?`, string(raw), n.QuestionID); err != nil {
			return false, errs.Database.Wrap(err)
		}
		changed = true
	}
	for _, id := range g.Remove {
		if !mine[id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE questions SET removed_at = ? WHERE id = ? AND removed_at = ''`, db.Now(), id); err != nil {
			return false, errs.Database.Wrap(err)
		}
		changed = true
	}
	if g.MoveDue {
		due, err := cleanDate(g.Due)
		if err != nil {
			return false, err
		}
		res, err := tx.ExecContext(ctx, `UPDATE sets SET due = ? WHERE id = ? AND due != ?`, due, g.SetID, due)
		if err != nil {
			return false, errs.Database.Wrap(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, errs.Database.Wrap(err)
		}
		changed = changed || n > 0
	}
	if len(add) > 0 {
		if err := s.insertQuestions(ctx, tx, g.SetID, add); err != nil {
			return false, err
		}
		changed = true
	}
	// A set updated from a sheet it didn't come from is checked against that
	// sheet from now on.
	if changed {
		if _, err := tx.ExecContext(ctx, `UPDATE sets SET sheet_id = ? WHERE id = ? AND sheet_id = ''`, from.sheet, g.SetID); err != nil {
			return false, errs.Database.Wrap(err)
		}
		if err := accept(ctx, tx, g.SetID, from.sheet, from.group, nil, st); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// setContents is what a set has, to tell a sheet's lines it already holds.
type setContents struct {
	st      probnum.Style
	qs      []setQ
	byLabel map[string]*setQ
	byText  map[string]*setQ
}

type setQ struct {
	id    string
	text  string
	label string
	find  bool
	notes []string
	// Looked-up questions only: every label it is known by.
	labels []string
}

// keys is what a question is known by: its labels, and its words.
func (q *setQ) keys() []string { return append(slices.Clone(q.labels), normText(q.text)) }

// question is the one known by a key; nil when there is none.
func (c setContents) question(key string) *setQ {
	if q := c.byLabel[key]; q != nil {
		return q
	}
	return c.byText[key]
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// setHas reads a set's questions still there; no set is an empty one. A
// problem is known by the labels it was added under and the one it carries.
func setHas(ctx context.Context, q queryer, setID string, st probnum.Style) (setContents, error) {
	c := setContents{st: st, byLabel: map[string]*setQ{}, byText: map[string]*setQ{}}
	if setID == "" {
		return c, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id, text, find, label, notes FROM questions WHERE set_id = ? AND removed_at = ''
		ORDER BY position, created_at, id`, setID)
	if err != nil {
		return c, errs.Database.Wrap(err)
	}
	for rows.Next() {
		var sq setQ
		var notes string
		if err := rows.Scan(&sq.id, &sq.text, &sq.find, &sq.label, &notes); err != nil {
			return c, errs.Database.Of(errors.Join(err, rows.Close()))
		}
		if sq.find {
			var runs [][]doc.Run
			if err := json.Unmarshal([]byte(notes), &runs); err != nil {
				return c, errs.Data.Of(errors.Join(err, rows.Close()))
			}
			for _, r := range runs {
				sq.notes = append(sq.notes, doc.Source(r, pagenum.Map{}))
			}
			for _, sp := range splitDraft(Draft{Text: sq.text, Find: true}, st) {
				sq.labels = append(sq.labels, sp.label)
			}
			if sq.label != "" && !slices.Contains(sq.labels, sq.label) {
				sq.labels = append(sq.labels, sq.label)
			}
			if len(sq.labels) > 0 {
				sq.label = sq.labels[0]
			}
		}
		c.qs = append(c.qs, sq)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return c, errs.Database.Wrap(err)
	}
	for i := range c.qs {
		c.byText[normText(c.qs[i].text)] = &c.qs[i]
		for _, l := range c.qs[i].labels {
			c.byLabel[l] = &c.qs[i]
		}
	}
	return c, nil
}

// compare marks a sheet's date against the set, and what the set last took
// from the sheet (nil when it took nothing from it): each line's labels the
// set has or has had, whether it has the whole line, whose instructions the
// professor changed, and the set's problems the date no longer lists. What
// the student changed since is not the professor's change (D10).
func (c setContents) compare(g *AssignmentGroup, took *accepted) {
	g.Gone = []SetQuestion{}
	listed := map[string]bool{}
	for ri := range g.Rows {
		row := &g.Rows[ri]
		row.Present, row.Changed, row.Added = []string{}, []NotesChange{}, true
		for _, it := range row.items(c.st) {
			q, had := c.question(it.key), took.item(it.key)
			if had != nil {
				listed[had.QuestionID] = true
			}
			if q == nil && had == nil {
				row.Added = false
				continue
			}
			if len(row.Labels) > 0 {
				row.Present = append(row.Present, it.Label)
			}
			if q == nil {
				continue
			}
			listed[q.id] = true
			if it.Find && q.find && !slices.Equal(q.notes, it.Notes) && (had == nil || !slices.Equal(had.Notes, it.Notes)) {
				was := q.notes
				if was == nil {
					was = []string{}
				}
				row.Changed = append(row.Changed, NotesChange{QuestionID: q.id, Label: it.Label, Was: was, Now: it.Notes})
			}
		}
	}
	for i := range c.qs {
		q := &c.qs[i]
		// With nothing known of what it took, only a textbook problem can be
		// the professor's: a written-out one may be the student's own.
		if !listed[q.id] && (took.question(q) != nil || (took == nil && q.find)) {
			g.Gone = append(g.Gone, SetQuestion{QuestionID: q.id, Label: q.label})
		}
	}
}

// offers says whether a marked date has anything for the student to take:
// homework not taken, instructions or a due date the professor changed, or a
// problem no longer listed.
func (g AssignmentGroup) offers() bool {
	return len(g.Gone) > 0 || g.DueChange != nil ||
		slices.ContainsFunc(g.Rows, func(r AssignmentRow) bool { return len(r.Changed) > 0 || (!r.Added && r.Kind != RowKindOther) })
}

// holds says whether the set has a question: a problem by label, anything
// by its text.
func (c setContents) holds(q split) bool {
	return (q.find && q.label != "" && c.byLabel[q.label] != nil) || c.byText[normText(q.text)] != nil
}

// normText is a line's text as compared: case and spacing don't count.
func normText(t string) string {
	return strings.ToLower(strings.Join(strings.Fields(t), " "))
}

// Reads is a course's reads still under way or waiting for review, oldest
// first, each read marked against the sets: the one it updates, or those
// made from the same sheet, by due date.
func (s *Service) Reads(ctx context.Context, courseID string) (Reads, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT id, seq, course_id, source, sheet_id, set_id, result, created_at
		FROM reads r WHERE course_id = ? AND `+store.Visible(change.ResourceRead, "r.id")+` ORDER BY created_at, id`, courseID)
	if err != nil {
		return Reads{}, errs.Database.Wrap(err)
	}
	out := Reads{Reads: []Read{}}
	var results []string
	for rows.Next() {
		var r Read
		var result string
		if err := rows.Scan(&r.ID, &r.Seq, &r.CourseID, &r.Source, &r.SheetID, &r.SetID, &result, &r.CreatedAt); err != nil {
			return Reads{}, errs.Database.Of(errors.Join(err, rows.Close()))
		}
		out.Reads, results = append(out.Reads, r), append(results, result)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return Reads{}, errs.Database.Wrap(err)
	}
	_, st, err := textbook(ctx, s.c.Store.DB, courseID)
	if err != nil {
		return Reads{}, err
	}
	for i := range out.Reads {
		r := &out.Reads[i]
		r.Steps = []step.Step{}
		if s.c.Runner != nil {
			if r.Steps, err = s.c.Runner.Steps(ctx, change.ResourceRead, r.ID); err != nil {
				return Reads{}, err
			}
		}
		// The reads were read before their steps: one done since had no
		// result then. Its result is written before its step is done, so
		// read again it has one: never "done" with nothing read.
		if results[i] == "null" && len(r.Steps) > 0 && r.Steps[0].State == step.StateDone {
			if err := s.c.Store.DB.QueryRowContext(ctx, `SELECT result FROM reads WHERE id = ?`, r.ID).Scan(&results[i]); err != nil {
				return Reads{}, errs.Database.Wrap(err)
			}
		}
		if results[i] == "null" {
			continue
		}
		a, err := assignment(results[i], st)
		if err != nil {
			return Reads{}, err
		}
		if err := mark(ctx, s.c.Store.DB, st, r, &a); err != nil {
			return Reads{}, err
		}
		r.Assignment = &a
	}
	return out, nil
}

// mark marks each group against the set it updates: the one the read names,
// or the one made from the same sheet that is this group's (match).
func mark(ctx context.Context, q queryer, st probnum.Style, r *Read, a *Assignment) error {
	if r.SetID != "" {
		var there bool
		if err := q.QueryRowContext(ctx, `SELECT `+store.Visible(change.ResourceSet, "?"), r.SetID).Scan(&there); err != nil {
			return errs.Database.Wrap(err)
		}
		if !there {
			// The set it was read for has gone since: its dates update
			// nothing, and read.import would refuse it.
			r.SetID = ""
		}
	}
	sets, err := sheetSets(ctx, q, r.SheetID, st)
	if err != nil {
		return err
	}
	own := match(a.Groups, sets, st)
	for gi := range a.Groups {
		g := &a.Groups[gi]
		set := own[gi]
		// The set named takes every date, but for a sheet of several dates
		// it came from itself: there each date is its own set's.
		if r.SetID != "" && (len(a.Groups) == 1 || !slices.ContainsFunc(sets, func(t sheetSet) bool { return t.id == r.SetID && t.took != nil })) {
			set = &sheetSet{id: r.SetID}
			for i := range sets {
				if sets[i].id == r.SetID {
					set = &sets[i]
				}
			}
		} else {
			g.Imported = set != nil
		}
		if set == nil {
			set = &sheetSet{}
		}
		g.SetID = set.id
		if set.dropped() {
			g.Removed, g.SetID = true, ""
		}
		c, err := setHas(ctx, q, g.SetID, st)
		if err != nil {
			return err
		}
		c.compare(g, set.took)
		if set.took != nil && !g.Removed && g.Due != "" && g.Due != set.took.Due && g.Due != set.due {
			g.DueChange = &DueChange{Was: set.due, Now: g.Due}
		}
	}
	return nil
}

// readRoutes mounts the reads a course has under way or waiting for review.
func (s *Service) readRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/courses/{id}/reads", httpx.Reply(func(r *http.Request) (Reads, error) {
		return s.Reads(r.Context(), r.PathValue("id"))
	}))
}
