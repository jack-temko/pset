package work

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackt/pset/internal/errs"
)

// oneSheet is the model's reading of a sheet with one date.
func oneSheet(due string, rows ...string) string {
	return fmt.Sprintf(`{"title": "Homework 3", "groups": [%s]}`, oneDate(due, rows...))
}

// oneDate is a date's lines: textbook references, or, after "own: ",
// problems written out.
func oneDate(due string, rows ...string) string {
	var out []string
	for _, r := range rows {
		kind := "textbook"
		if own, ok := strings.CutPrefix(r, "own: "); ok {
			kind, r = "own", own
		}
		out = append(out, fmt.Sprintf(`{"kind": %q, "text": %q}`, kind, r))
	}
	return fmt.Sprintf(`{"due": %q, "title": "", "rows": [%s]}`, due, strings.Join(out, ","))
}

// check reads the sheet again as reply and returns the read, the older ones
// dismissed.
func (e *readEnv) check(reply string) Read {
	e.t.Helper()
	reads, err := e.svc.Reads(bg, "c1")
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range reads.Reads {
		e.must("read.dismiss", DismissRead{ID: r.ID})
	}
	e.says(reply)
	return e.waitRead(e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload()}).ID)
}

// take adds each of a read's groups as a set, as the sheet has it.
func (e *readEnv) take(r Read) {
	e.t.Helper()
	var groups []ImportGroup
	for i, g := range r.Assignment.Groups {
		groups = append(groups, ImportGroup{Group: &i, Title: g.Title, Due: g.Due, SetID: g.SetID, Rows: drafts(g)})
	}
	e.must("read.import", ImportRead{ReadID: r.ID, Groups: groups})
}

func drafts(g AssignmentGroup) []Draft {
	var out []Draft
	for _, row := range g.Rows {
		out = append(out, Draft{Text: row.Text, Find: row.Kind == RowKindTextbook})
	}
	return out
}

// quiet says whether a group offers nothing: every line taken, nothing
// changed or gone, and its date as it was.
func quiet(g AssignmentGroup) bool {
	return len(g.Gone) == 0 && g.DueChange == nil &&
		!slices.ContainsFunc(g.Rows, func(r AssignmentRow) bool { return !r.Added || len(r.Changed) > 0 })
}

// onlySet is the course's one set and its questions by label.
func (e *readEnv) onlySet() (Set, map[string]Question) {
	e.t.Helper()
	sets, err := e.svc.Sets(bg, "c1")
	if err != nil || len(sets.Sets) != 1 {
		e.t.Fatalf("the sets %+v (%v)", sets.Sets, err)
	}
	qs := map[string]Question{}
	for _, q := range e.detail(sets.Sets[0].ID).Questions {
		qs[q.Label] = q
	}
	return sets.Sets[0], qs
}

// What the student changed since is theirs: a sheet that has not changed
// offers nothing back, and one that has offers only what the professor
// changed (D10).
func TestTheStudentsChangesAreNotOfferedBack(t *testing.T) {
	e := newReadEnv(t)
	sheet := func(due, note string, more ...string) string {
		return oneSheet(due, append([]string{"2.1: 1, 4, 6 (" + note + ")", "own: Sketch the circuit."}, more...)...)
	}
	e.take(e.check(sheet("2026-12-01", "do c")))
	set, qs := e.onlySet()

	e.must("set.due", SetDue{ID: set.ID, Due: "2026-12-04"})
	e.must("question.notes", QuestionNotes{ID: qs["2.1.1"].ID, Notes: []string{"ask about c"}})
	e.must("question.remove", RemoveQuestion{ID: qs["2.1.4"].ID})
	e.must("question.remove", RemoveQuestion{ID: qs["Sketch the circuit."].ID})
	e.must("question.add", AddQuestions{SetID: set.ID, Drafts: []Draft{{Text: "2.2.9", Find: true}}})

	r := e.check(sheet("2026-12-01", "do c"))
	if g := r.Assignment.Groups[0]; !g.Imported || g.SetID != set.ID || !quiet(g) {
		t.Fatalf("the same sheet offers the student's own changes back: %+v", g)
	}

	// The professor moves the date, changes the notes, drops 6 and adds a
	// problem: each is offered, and still nothing of the student's.
	r = e.check(oneSheet("2026-12-08", "2.1: 1, 4 (do b)", "own: Sketch the circuit.", "2.2.3"))
	g := r.Assignment.Groups[0]
	if g.SetID != set.ID || g.DueChange == nil || *g.DueChange != (DueChange{Was: "2026-12-04", Now: "2026-12-08"}) {
		t.Fatalf("the moved date: set %q, %+v", g.SetID, g.DueChange)
	}
	if len(g.Gone) != 1 || g.Gone[0].Label != "2.1.6" {
		t.Fatalf("gone %+v, want 2.1.6 alone (2.2.9 is the student's)", g.Gone)
	}
	if c := g.Rows[0].Changed; len(c) != 1 || c[0].Label != "2.1.1" || !g.Rows[0].Added || !g.Rows[1].Added || g.Rows[2].Added {
		t.Fatalf("the lines %+v", g.Rows)
	}

	// Taking the new problem and the date, and leaving the rest for later:
	// what was left is offered again, what was taken is not.
	zero := 0
	done := e.must("read.import", ImportRead{ReadID: r.ID, Groups: []ImportGroup{{
		Group: &zero, SetID: set.ID, Due: g.Due, MoveDue: true, Rows: []Draft{{Text: "2.2.3", Find: true}},
	}}})
	if set, qs := e.onlySet(); set.Due != "2026-12-08" || qs["2.2.3"].ID == "" {
		t.Fatalf("the set updated: %+v", set)
	}
	same := oneSheet("2026-12-08", "2.1: 1, 4 (do b)", "own: Sketch the circuit.", "2.2.3")
	g = e.check(same).Assignment.Groups[0]
	if g.DueChange != nil || !g.Rows[2].Added || len(g.Gone) != 1 || len(g.Rows[0].Changed) != 1 {
		t.Fatalf("after a part of it was taken: %+v", g)
	}

	// Undo of the update puts back what the set had taken, too.
	if _, err := e.c.Undo(bg, done.Action, false); err != nil {
		t.Fatal(err)
	}
	g = e.check(same).Assignment.Groups[0]
	if g.DueChange == nil || g.Rows[2].Added {
		t.Fatalf("after undoing the update: %+v", g)
	}
}

// Each date of a semester's sheet is its own set's, when one moves to
// another's old date and when a new one appears; the date the student chose
// in the review is not the sheet's.
func TestDatesThatMoveKeepTheirSets(t *testing.T) {
	e := newReadEnv(t)
	semester := func(dates ...string) string {
		return `{"title": "Homework", "groups": [` + strings.Join(dates, ",") + `]}`
	}
	r := e.check(semester(oneDate("2026-12-01", "2.1: 1, 4"), oneDate("2026-12-08", "2.2: 3, 5")))
	zero, one := 0, 1
	e.must("read.import", ImportRead{ReadID: r.ID, Groups: []ImportGroup{
		{Group: &zero, Title: "First", Due: "2026-12-02", Rows: drafts(r.Assignment.Groups[0])},
		{Group: &one, Title: "Second", Due: "2026-12-08", Rows: drafts(r.Assignment.Groups[1])},
	}})
	sets, err := e.svc.Sets(bg, "c1")
	if err != nil || len(sets.Sets) != 2 {
		t.Fatalf("%+v %v", sets, err)
	}
	first, second := sets.Sets[0].ID, sets.Sets[1].ID

	r = e.check(semester(oneDate("2026-12-01", "2.1: 1, 4"), oneDate("2026-12-08", "2.2: 3, 5")))
	if g := r.Assignment.Groups; g[0].SetID != first || g[1].SetID != second || !quiet(g[0]) || !quiet(g[1]) {
		t.Fatalf("the same sheet: %+v", g)
	}
	r = e.check(semester(oneDate("2026-12-03", "2.1.9"), oneDate("2026-12-05", "2.1: 1, 4"), oneDate("2026-12-15", "2.2: 3, 5, 7")))
	g := r.Assignment.Groups
	if g[0].SetID != "" || g[0].Imported || g[1].SetID != first || g[2].SetID != second {
		t.Fatalf("the moved dates' sets: %q %q %q, want none, %q, %q", g[0].SetID, g[1].SetID, g[2].SetID, first, second)
	}
	if g[1].DueChange == nil || g[1].DueChange.Was != "2026-12-02" || g[2].DueChange == nil || !slices.Equal(g[2].Rows[0].Present, []string{"2.2.3", "2.2.5"}) {
		t.Fatalf("what moved: %+v, %+v", g[1], g[2])
	}

	// Read for one of the sheet's own sets, each date is still its set's.
	r = e.waitRead(e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload(), SetID: first}).ID)
	if g := r.Assignment.Groups; g[0].SetID != "" || g[1].SetID != first || g[2].SetID != second {
		t.Fatalf("read for one set: %q %q %q", g[0].SetID, g[1].SetID, g[2].SetID)
	}
	bad := 3
	if _, err := e.run("read.import", ImportRead{ReadID: r.ID, Groups: []ImportGroup{{Group: &bad, Title: "x", Rows: []Draft{{Text: "y"}}}}}); errs.Resolve(err).ID != errs.InvalidJSON.ID {
		t.Fatalf("a group the read doesn't have: %v", err)
	}
}
