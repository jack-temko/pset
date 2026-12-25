package work

import (
	"strings"
	"testing"

	"github.com/jackt/pset/internal/errs"
)

// Editing a problem finds it again: typed into a reference it is looked up;
// back to typed, its find goes; undone, it is found again.
func TestEditingAProblemFindsItAgain(t *testing.T) {
	e := newFindEnv(t)
	setID, _ := e.set("HW 1", "1")
	e.must("question.add", AddQuestions{SetID: setID, Drafts: []Draft{{Text: "Sketch the circuit in Figure 2.7"}}})
	id := e.questionIDs(setID)[0]
	e.settleStep(id, "figures")

	e.must("question.edit", QuestionEdit{ID: id, Text: "Problem 2.4, the circuit in Figure 2.7", Find: true})
	if got := e.settle(id); got != "done" {
		t.Fatalf("the find after the edit ended %s", got)
	}
	if f := e.find(setID, id); f.VersionID != "v1" || len(f.Figures) != 1 {
		t.Fatalf("the find: %+v", f)
	}
	e.settleStep(id, "figures")

	typed := e.must("question.edit", QuestionEdit{ID: id, Text: "Sketch it.", Find: false, PinPage: 95})
	e.settle(id)
	e.settleStep(id, "figures")
	d, err := e.svc.Detail(bg, setID)
	if err != nil || len(d.Finds) != 0 || len(d.Readings) != 0 {
		t.Fatalf("written out, it still has %d finds and %d readings (%v)", len(d.Finds), len(d.Readings), err)
	}
	if d.Questions[0].PinPage != 0 {
		t.Fatalf("a problem written out keeps its pin %d", d.Questions[0].PinPage)
	}

	if _, err := e.c.Undo(bg, typed.Action, false); err != nil {
		t.Fatal(err)
	}
	if got := e.settle(id); got != "done" {
		t.Fatalf("the find after the undo ended %s", got)
	}
	if f := e.find(setID, id); f.VersionID != "v1" {
		t.Fatalf("the find after the undo: %+v", f)
	}
}

// A pin is where it is looked, and a reference names one problem.
func TestAnEditIsChecked(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Problem 2.4")
	e.settle(qs[0])
	cases := []struct {
		in   QuestionEdit
		want string
	}{
		{QuestionEdit{ID: qs[0], Text: "  "}, noDrafts.ID},
		{QuestionEdit{ID: qs[0], Text: "2.1: 1, 4, 6", Find: true}, editManyProblems.ID},
		{QuestionEdit{ID: qs[0], Text: "2.4", Find: true, PinPage: -1}, badPinPage.ID},
	}
	for _, c := range cases {
		if _, err := e.run("question.edit", c.in); errs.Resolve(err).ID != c.want {
			t.Errorf("%+v: %v, want %s", c.in, err, c.want)
		}
	}
	// The same again changes nothing: nothing to undo.
	q := e.questionIDs(setID)[0]
	d, _ := e.svc.Detail(bg, setID)
	if done := e.must("question.edit", QuestionEdit{ID: q, Text: d.Questions[0].Text, Find: true}); done.Action != "" {
		t.Fatal("an edit that changes nothing can be undone")
	}
}

// A problem not found is found once its reference is corrected, its
// failure put away; undone, it is looked for as it was, and fails again.
func TestCorrectingAProblemNotFoundFindsIt(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Boil the kettle problem")
	if got := e.settle(qs[0]); got != "failed" {
		t.Fatalf("the kettle find ended %s", got)
	}
	fixed := e.must("question.edit", QuestionEdit{ID: qs[0], Text: "Problem 2.4", Find: true})
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("after the edit the find ended %s", got)
	}
	var open int
	if err := e.s.DB.QueryRow(`SELECT count(*) FROM incidents WHERE state = 'open'`).Scan(&open); err != nil || open != 0 {
		t.Fatalf("%d incidents still open (%v)", open, err)
	}
	if f := e.find(setID, qs[0]); f.VersionID != "v1" {
		t.Fatalf("the find: %+v", f)
	}
	if _, err := e.c.Undo(bg, fixed.Action, false); err != nil {
		t.Fatal(err)
	}
	if got := e.settle(qs[0]); got != "failed" {
		t.Fatalf("after the undo the find ended %s", got)
	}
	// What the corrected text led to is not this problem.
	if n := len(e.detail(setID).Finds); n != 0 {
		t.Fatalf("after the undo it still has %d finds", n)
	}
}

// A find that fails leaves nothing to show, or for a later set to build on.
func TestAProblemNoLongerFoundHasNoFind(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Problem 2.4, the circuit in Figure 2.7")
	e.settle(qs[0])
	e.settleStep(qs[0], "figures")
	if d := e.detail(setID); len(d.Finds) != 1 || len(d.Readings) != 1 {
		t.Fatalf("before the edit: %d finds, %d readings", len(d.Finds), len(d.Readings))
	}
	e.must("question.edit", QuestionEdit{ID: qs[0], Text: "Boil the kettle problem", Find: true})
	if got := e.settle(qs[0]); got != "failed" {
		t.Fatalf("the kettle find ended %s", got)
	}
	if d := e.detail(setID); len(d.Finds) != 0 || len(d.Readings) != 0 {
		t.Fatalf("not found, it still has %d finds, %d readings", len(d.Finds), len(d.Readings))
	}
	later, next := e.set("HW 2", "2", "HW 1 #1")
	if got := e.settle(next[0]); got != "failed" {
		t.Fatalf("built on a problem not found, the find ended %s: %+v", got, e.detail(later).Finds)
	}
}

// A reference's notes come with it when it is edited in.
func TestAnEditedReferenceKeepsItsNotes(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Problem 2.4")
	e.settle(qs[0])
	e.must("question.edit", QuestionEdit{ID: qs[0], Text: "2.4 (only part c)", Find: true})
	d, err := e.svc.Detail(bg, setID)
	if err != nil || len(d.Questions[0].Notes) != 1 {
		t.Fatalf("notes %+v (%v)", d.Questions[0].Notes, err)
	}
	// The student's own notes outlive an edit that is only of the pin.
	e.write(`UPDATE questions SET notes = '[[{"text":"My own"}]]' WHERE id = ?`, qs[0])
	e.must("question.edit", QuestionEdit{ID: qs[0], Text: "2.4 (only part c)", Find: true, PinPage: 2})
	var notes string
	if err := e.s.DB.QueryRow(`SELECT notes FROM questions WHERE id = ?`, qs[0]).Scan(&notes); err != nil || !strings.Contains(notes, "My own") {
		t.Fatalf("after a pin alone the notes are %s (%v)", notes, err)
	}
}
