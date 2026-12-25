package work

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/store"
)

func semester(dates ...string) string {
	return `{"title": "Homework", "groups": [` + strings.Join(dates, ",") + `]}`
}

// setsByDue is the course's sets by the date each is due.
func (e *readEnv) setsByDue() map[string]string {
	e.t.Helper()
	sets, err := e.svc.Sets(bg, "c1")
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, s := range sets.Sets {
		out[s.Due] = s.ID
	}
	return out
}

// A schedule pushed back a week puts each homework on the next one's old
// date: each is still its own set's, by its problems, and all that is
// offered is the dates.
func TestASchedulePushedBackAWeek(t *testing.T) {
	e := newReadEnv(t)
	e.take(e.check(semester(oneDate("2026-12-01", "2.1: 1, 4"), oneDate("2026-12-08", "2.2: 3, 5, 7"), oneDate("2026-12-15", "2.3: 2"))))
	sets := e.setsByDue()
	r := e.check(semester(oneDate("2026-12-01", "1.1: 1"), oneDate("2026-12-08", "2.1: 1, 4"), oneDate("2026-12-15", "2.2: 3, 5, 7"), oneDate("2026-12-22", "2.3: 2")))
	g := r.Assignment.Groups
	if g[0].SetID != "" || g[0].Rows[0].Added {
		t.Errorf("the new homework: %+v", g[0])
	}
	for i, was := range []string{"2026-12-01", "2026-12-08", "2026-12-15"} {
		g := g[i+1]
		if g.SetID != sets[was] || len(g.Gone) != 0 || !g.Rows[0].Added || g.DueChange == nil || g.DueChange.Was != was {
			t.Errorf("the homework due %s: set %q (want %q), gone %v, %+v, %+v", was, g.SetID, sets[was], g.Gone, g.Rows, g.DueChange)
		}
	}
}

// match on its own: what decides which set a date is.
func TestMatch(t *testing.T) {
	group := func(due string, labels ...string) AssignmentGroup {
		return AssignmentGroup{Due: due, Rows: []AssignmentRow{{Kind: RowKindTextbook, Labels: labels}}}
	}
	set := func(id, due string, labels ...string) sheetSet {
		took := &accepted{Due: due}
		for _, l := range labels {
			took.Items = append(took.Items, acceptedItem{Text: l, Find: true, Label: l})
		}
		took.index(bySection)
		return sheetSet{id: id, due: due, took: took}
	}
	removed := func(s sheetSet) sheetSet {
		s.took.Dropped = true
		return s
	}
	for _, c := range []struct {
		name   string
		groups []AssignmentGroup
		sets   []sheetSet
		want   []string
	}{
		{
			"nothing in common but the date: the professor replaced it",
			[]AssignmentGroup{group("d1", "2.1.1")},
			[]sheetSet{set("a", "d1", "1.1.1")}, []string{"a"},
		},
		{
			"nothing in common at all",
			[]AssignmentGroup{group("d2", "2.1.1")},
			[]sheetSet{set("a", "d1", "1.1.1")}, []string{""},
		},
		{
			"the problems decide over the date",
			[]AssignmentGroup{group("d2", "1.1.1", "1.1.2")},
			[]sheetSet{set("a", "d1", "1.1.1", "1.1.2"), set("b", "d2", "2.1.1")}, []string{"a"},
		},
		{
			"alike in problems, the date decides",
			[]AssignmentGroup{group("d2", "1.1.1"), group("d1", "1.1.1", "1.1.9")},
			[]sheetSet{set("a", "d1", "1.1.1"), set("b", "d2", "1.1.1")},
			[]string{"b", "a"},
		},
		{
			"a set of a few of the date's problems is still its",
			[]AssignmentGroup{group("d2", "1.1.1", "1.1.2", "1.1.3", "1.1.4", "1.1.5"), group("d3", "2.1.1")},
			[]sheetSet{set("a", "d1", "1.1.2")}, []string{"a", ""},
		},
		{
			"one problem in common between two long lists is no match",
			[]AssignmentGroup{group("d2", "1.1.1", "1.1.2", "1.1.3", "1.1.4")},
			[]sheetSet{set("a", "d1", "1.1.1", "9.1.2", "9.1.3", "9.1.4")}, []string{""},
		},
		{
			"alike in all else, the set with less besides",
			[]AssignmentGroup{group("d3", "1.1.1", "1.1.2")},
			[]sheetSet{set("a", "d1", "1.1.1", "1.1.2", "1.1.3", "1.1.4"), set("b", "d2", "1.1.1", "1.1.2")},
			[]string{"b"},
		},
		{
			"a removed set only by its problems",
			[]AssignmentGroup{group("d2", "1.1.1"), group("d3", "3.1.1")},
			[]sheetSet{removed(set("a", "d1", "1.1.1")), removed(set("c", "d3", "2.1.1"))},
			[]string{"a", ""},
		},
		{
			"the set there before the removed one, alike in problems",
			[]AssignmentGroup{group("d1", "1.1.1")},
			[]sheetSet{removed(set("a", "d1", "1.1.1")), set("b", "d2", "1.1.1")},
			[]string{"b"},
		},
		{
			"no set for a date without problems, nor for none",
			[]AssignmentGroup{{Due: "", Rows: []AssignmentRow{{Kind: RowKindOther, Text: "Read 2.1"}}}},
			[]sheetSet{{id: "a"}}, []string{""},
		},
		{
			"a set whose taking isn't known goes by its date",
			[]AssignmentGroup{group("d1", "1.1.1")},
			[]sheetSet{{id: "a", due: "d1"}}, []string{"a"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := []string{}
			for _, s := range match(c.groups, c.sets, bySection) {
				id := ""
				if s != nil {
					id = s.id
				}
				got = append(got, id)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// A sheet taken before the textbook's numbering is known is still what it
// was once it is: not offered again, nor its removed problems, and found when
// its date moves.
func TestTakenBeforeTheNumberingIsKnown(t *testing.T) {
	e := newReadEnv(t)
	var known string
	if err := e.s.DB.QueryRow(`SELECT problems FROM versions WHERE id = 'v1'`).Scan(&known); err != nil {
		t.Fatal(err)
	}
	e.write(`UPDATE versions SET problems = 'null' WHERE id = 'v1'`)
	sheet := func(due string) string { return oneSheet(due, "2.1: 1, 4 (do c)", "2.2.3", "Problem 7 on the handout") }
	e.take(e.check(sheet("2026-12-01")))
	set, qs := e.onlySet()
	if len(qs) != 4 {
		t.Fatalf("the questions made: %+v", qs)
	}
	if g := e.check(sheet("2026-12-01")).Assignment.Groups[0]; g.SetID != set.ID || !quiet(g) {
		t.Fatalf("the same sheet, still unknown: %+v", g)
	}
	e.must("question.remove", RemoveQuestion{ID: qs["2.1 #4"].ID})
	if g := e.check(sheet("2026-12-01")).Assignment.Groups[0]; !quiet(g) {
		t.Fatalf("a problem removed is offered back: %+v", g)
	}
	e.write(`UPDATE versions SET problems = ? WHERE id = 'v1'`, known)
	if g := e.check(sheet("2026-12-01")).Assignment.Groups[0]; !quiet(g) || !slices.Equal(g.Rows[0].Labels, []string{"2.1.1", "2.1.4"}) {
		t.Fatalf("once the numbering is known: %+v", g)
	}
	g := e.check(sheet("2026-12-04")).Assignment.Groups[0]
	if g.SetID != set.ID || g.DueChange == nil || slices.ContainsFunc(g.Rows, func(r AssignmentRow) bool { return !r.Added }) {
		t.Fatalf("a moved date: %+v", g)
	}
}

// An assignment the student removed is theirs to have removed: a sheet
// checked again doesn't offer it, a week after neither; only what the
// professor adds to it. Undoing the import that made it is no removal.
func TestARemovedAssignmentIsNotOfferedBack(t *testing.T) {
	e := newReadEnv(t)
	sheet := func(first ...string) string {
		return semester(oneDate("2026-12-01", first...), oneDate("2026-12-08", "2.2: 3, 5"))
	}
	r := e.check(sheet("2.1: 1, 4"))
	groups := []ImportGroup{}
	for i, g := range r.Assignment.Groups {
		groups = append(groups, ImportGroup{Group: &i, Title: g.Title, Due: g.Due, Rows: drafts(g)})
	}
	taken := e.must("read.import", ImportRead{ReadID: r.ID, Groups: groups})
	if _, err := e.c.Undo(bg, taken.Action, false); err != nil {
		t.Fatal(err)
	}
	if g := e.check(sheet("2.1: 1, 4")).Assignment.Groups[0]; g.Removed || g.Rows[0].Added {
		t.Fatalf("an import undone is not offered again: %+v", g)
	}
	e.take(e.check(sheet("2.1: 1, 4")))

	first := e.setsByDue()["2026-12-01"]
	removed := e.must("set.remove", RemoveSet{ID: first})
	if g := e.check(sheet("2.1: 1, 4")).Assignment.Groups; !g[0].Removed || g[0].SetID != "" || !quiet(g[0]) || g[1].Removed || !quiet(g[1]) {
		t.Fatalf("a removed assignment: %+v", g)
	}
	if _, err := e.c.Undo(bg, removed.Action, false); err != nil {
		t.Fatal(err)
	}
	if g := e.check(sheet("2.1: 1, 4")).Assignment.Groups[0]; g.Removed || g.SetID != first || !quiet(g) {
		t.Fatalf("brought back: %+v", g)
	}

	// Removed long enough to be purged: its problems go, what it was stays
	// known.
	e.must("set.remove", RemoveSet{ID: first})
	e.write(`UPDATE sets SET removed_at = ? WHERE id = ?`, db.At(time.Now().Add(-2*store.Keep)), first)
	if err := e.s.Purge(bg, time.Now()); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := e.s.DB.QueryRow(`SELECT count(*) FROM questions WHERE set_id = ?`, first).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d of its problems outlived the purge (%v)", left, err)
	}
	r = e.check(sheet("2.1: 1, 4", "2.1: 9"))
	g := r.Assignment.Groups[0]
	if !g.Removed || !g.Rows[0].Added || g.Rows[1].Added {
		t.Fatalf("a problem the professor added to it: %+v", g)
	}
	// Taken, it is an assignment of its own, and what was removed stays so.
	zero := 0
	e.must("read.import", ImportRead{ReadID: r.ID, Groups: []ImportGroup{{Group: &zero, Title: "Extra", Due: g.Due, Rows: []Draft{{Text: "2.1: 9", Find: true}}}}})
	g = e.check(sheet("2.1: 1, 4", "2.1: 9")).Assignment.Groups[0]
	if g.SetID != e.setsByDue()["2026-12-01"] || g.Removed || !quiet(g) {
		t.Fatalf("after taking it: %+v", g)
	}
}

// With the sheet itself gone, the purge has nothing to remember a removed
// assignment for.
func TestARemovedAssignmentGoesWithItsSheet(t *testing.T) {
	e := newReadEnv(t)
	r := e.check(oneSheet("2026-12-01", "2.1: 1, 4"))
	e.take(r)
	set, _ := e.onlySet()
	e.must("set.remove", RemoveSet{ID: set.ID})
	old := db.At(time.Now().Add(-2 * store.Keep))
	e.write(`UPDATE sets SET removed_at = ? WHERE id = ?`, old, set.ID)
	e.write(`UPDATE reads SET removed_at = ? WHERE sheet_id = ?`, old, r.SheetID)
	e.write(`UPDATE materials SET removed_at = ? WHERE id = ?`, old, r.SheetID)
	if err := e.s.Purge(bg, time.Now()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.s.DB.QueryRow(`SELECT (SELECT count(*) FROM sets) + (SELECT count(*) FROM materials WHERE id = ?)`, r.SheetID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d of the set and its sheet are left (%v)", n, err)
	}
}

// Checking a sheet that has not changed opens the review again when
// something in it was left, from what was read before, with no model call;
// and says nothing changed only when there is nothing to offer.
func TestAnUnchangedSheetOffersWhatWasLeft(t *testing.T) {
	e := newReadEnv(t)
	e.says(oneSheet("2026-12-01", "2.1: 1, 4", "2.2.3", "Reading: Section 2.1"))
	r := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload()}).ID)
	zero := 0
	e.must("read.import", ImportRead{ReadID: r.ID, Groups: []ImportGroup{{Group: &zero, Title: "HW", Due: "2026-12-01", Rows: []Draft{{Text: "2.1: 1, 4", Find: true}}}}})

	calls := e.calls()
	done := e.must("read.check", CheckRead{SheetID: r.SheetID, UploadID: e.upload()})
	if done.ID == "" || done.Action == "" {
		t.Fatal("a sheet with a line left says nothing changed")
	}
	again := e.waitRead(done.ID)
	if g := again.Assignment.Groups[0]; !g.Rows[0].Added || g.Rows[1].Added || g.SetID == "" {
		t.Fatalf("what was left: %+v", g)
	}
	// Checked once more with that review open, it is opened anew, alone.
	third := e.waitRead(e.must("read.check", CheckRead{SheetID: r.SheetID, UploadID: e.upload()}).ID)
	if reads, err := e.svc.Reads(bg, "c1"); err != nil || len(reads.Reads) != 1 || reads.Reads[0].ID != third.ID {
		t.Fatalf("the reviews open: %+v (%v)", reads, err)
	}
	e.take(third)
	if done := e.must("read.check", CheckRead{SheetID: r.SheetID, UploadID: e.upload()}); done.ID != "" || done.Action != "" {
		t.Fatalf("with nothing left to offer: %+v", done)
	}
	if n := e.calls(); n != calls {
		t.Fatalf("checking an unchanged sheet asked the model %d times", n-calls)
	}
}

// A sheet moved to a new version without a review (material.check, or the
// address added as a material) is read when it is checked: what counts is
// the version last read, not the one last fetched.
func TestAVersionNotReviewedIsRead(t *testing.T) {
	e := newReadEnv(t)
	var page atomic.Value
	page.Store("<h1>Homework</h1><p>Due December 1: 2.1: 1, 4, from the textbook, by hand.</p>")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body, _ := page.Load().(string)
		httpx.Write(w, []byte(body))
	}))
	defer srv.Close()
	e.says(oneSheet("2026-12-01", "2.1: 1, 4"))
	r := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", URL: srv.URL}).ID)
	e.take(r)
	if done := e.must("read.check", CheckRead{SheetID: r.SheetID}); done.ID != "" {
		t.Fatalf("nothing to offer: %+v", done)
	}

	page.Store("<h1>Homework</h1><p>Due December 4: 2.1: 1, 4, from the textbook, by hand.</p>")
	e.says(oneSheet("2026-12-04", "2.1: 1, 4"))
	moved := e.must("material.check", material.Check{ID: r.SheetID})
	if moved.ID == "" {
		t.Fatal("the page's change was not seen")
	}
	done := e.must("read.check", CheckRead{SheetID: r.SheetID})
	if done.ID == "" {
		t.Fatal("a version no one has reviewed says nothing changed")
	}
	if g := e.waitRead(done.ID).Assignment.Groups[0]; g.DueChange == nil || g.DueChange.Now != "2026-12-04" {
		t.Fatalf("the moved date: %+v", g)
	}
}

// Two checks asked for one after the other are one reading, not two paid
// for.
func TestCheckingASheetBeingReadWaitsForIt(t *testing.T) {
	e := newIdleReadEnv(t)
	first := e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload()})
	reads, err := e.svc.Reads(bg, "c1")
	if err != nil || len(reads.Reads) != 1 {
		t.Fatalf("%+v %v", reads, err)
	}
	if done := e.must("read.check", CheckRead{SheetID: reads.Reads[0].SheetID, UploadID: e.upload()}); done.ID != "" {
		t.Fatalf("a second reading began: %+v", done)
	}
	e.start()
	e.waitRead(first.ID)
}

// A new reading of a sheet takes the place of the one waiting for review,
// which would offer the sheet as it was; Undo gives it back.
func TestANewReadingReplacesTheOneOpen(t *testing.T) {
	e := newReadEnv(t)
	e.says(oneSheet("2026-12-01", "2.1: 1, 4"))
	old := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload()}).ID)
	open := func() []string {
		t.Helper()
		reads, err := e.svc.Reads(bg, "c1")
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, r := range reads.Reads {
			out = append(out, r.ID)
		}
		return out
	}
	e.says(oneSheet("2026-12-08", "2.1: 1, 4"))
	started := e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload()})
	e.waitRead(started.ID)
	if got := open(); !slices.Equal(got, []string{started.ID}) {
		t.Fatalf("open: %v, want %s alone", got, started.ID)
	}
	if _, err := e.c.Undo(bg, started.Action, false); err != nil {
		t.Fatal(err)
	}
	if got := open(); !slices.Equal(got, []string{old.ID}) {
		t.Fatalf("after Undo: %v, want %s", got, old.ID)
	}
}

// A written-out problem the professor rewords is a new one, and the one it
// replaces is offered to be taken out, whatever the student did to it since;
// one the student wrote is not.
func TestAProblemRewordedReplacesItself(t *testing.T) {
	e := newReadEnv(t)
	e.take(e.check(oneSheet("2026-12-01", "own: Sketch the circuit.", "own: Find the current in R1.")))
	set, qs := e.onlySet()
	e.must("question.add", AddQuestions{SetID: set.ID, Drafts: []Draft{{Text: "Ask about R2."}}})
	e.must("question.edit", QuestionEdit{ID: qs["Find the current in R1."].ID, Text: "Find the current in R1, by mesh."})
	same := e.check(oneSheet("2026-12-01", "own: Sketch the circuit.", "own: Find the current in R1.")).Assignment.Groups[0]
	if !quiet(same) {
		t.Fatalf("the same sheet: %+v", same)
	}
	reworded := oneSheet("2026-12-01", "own: Sketch the circuit and label it.", "own: Find the current in R1 and R3.")
	r := e.check(reworded)
	g := r.Assignment.Groups[0]
	var gone []string
	for _, q := range g.Gone {
		gone = append(gone, q.QuestionID)
	}
	slices.Sort(gone)
	want := []string{qs["Sketch the circuit."].ID, qs["Find the current in R1."].ID}
	slices.Sort(want)
	if g.SetID != set.ID || !slices.Equal(gone, want) || g.Rows[0].Added || g.Rows[1].Added {
		t.Fatalf("reworded: gone %v, want %v; %+v", gone, want, g)
	}
	zero := 0
	e.must("read.import", ImportRead{ReadID: r.ID, Groups: []ImportGroup{{Group: &zero, SetID: set.ID, Rows: drafts(g), Remove: gone}}})
	if _, qs := e.onlySet(); len(qs) != 3 {
		t.Fatalf("after taking both: %+v", qs)
	}
	if g := e.check(reworded).Assignment.Groups[0]; !quiet(g) {
		t.Fatalf("and checked again: %+v", g)
	}
}
