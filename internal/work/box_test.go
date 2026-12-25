package work

import (
	"testing"

	"github.com/jackt/pset/internal/errs"
)

var drawn = []Box{
	{Page: 3, X: 0.1, Y: 0.6, W: 0.4, H: 0.3, Kind: BoxKindFigure},
	{Page: 2, X: 0.1, Y: 0.1, W: 0.8, H: 0.2, Kind: BoxKindText},
}

// A problem not found is read where the student boxes it, with no search:
// its page the words', its figures the ones drawn. Undone, it is as it was.
func TestAProblemNotFoundIsReadWhereItIsBoxed(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Boil the kettle problem")
	if got := e.settle(qs[0]); got != "failed" {
		t.Fatalf("the kettle find ended %s", got)
	}
	searched := e.finderCalls()
	boxed := e.must("question.point_out", QuestionPointOut{ID: qs[0], VersionID: "v1", Boxes: drawn})
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("the boxed find ended %s", got)
	}
	f := e.find(setID, qs[0])
	if f.VersionID != "v1" || f.Page == nil || *f.Page != 2 || len(f.Boxes) != 2 || len(f.Figures) != 1 || len(f.Statement) == 0 {
		t.Fatalf("the find: %+v", f)
	}
	if n := e.finderCalls(); n != searched {
		t.Fatalf("a boxed problem was searched for (%d calls)", n-searched)
	}
	if again := e.must("question.point_out", QuestionPointOut{ID: qs[0], VersionID: "v1", Boxes: drawn}); again.Action != "" {
		t.Fatal("the same boxes again can be undone")
	}
	e.settleStep(qs[0], "figures")

	if _, err := e.c.Undo(bg, boxed.Action, false); err != nil {
		t.Fatal(err)
	}
	if got := e.settle(qs[0]); got != "failed" {
		t.Fatalf("after the undo the find ended %s", got)
	}
	d, err := e.svc.Detail(bg, setID)
	if err != nil || d.Questions[0].BoxedVersionID != "" || len(d.Questions[0].Boxes) != 0 {
		t.Fatalf("after the undo the question is still boxed: %+v (%v)", d.Questions[0], err)
	}
	if len(d.Finds) != 0 {
		t.Fatalf("after the undo it still shows what the boxes held: %+v", d.Finds)
	}
}

// Editing a boxed problem looks it up instead; undone, it is read off the
// boxes again, though PSet found it elsewhere in between.
func TestEditingABoxedProblemLooksItUp(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Boil the kettle problem")
	e.settle(qs[0])
	e.must("question.point_out", QuestionPointOut{ID: qs[0], VersionID: "v1", Boxes: drawn})
	e.settle(qs[0])
	edited := e.must("question.edit", QuestionEdit{ID: qs[0], Text: "Problem 2.4", Find: true})
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("the find after the edit ended %s", got)
	}
	if f := e.find(setID, qs[0]); len(f.Boxes) != 1 {
		t.Fatalf("edited, it is still read off the boxes: %+v", f)
	}
	if _, err := e.c.Undo(bg, edited.Action, false); err != nil {
		t.Fatal(err)
	}
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("the find after the undo ended %s", got)
	}
	if f := e.find(setID, qs[0]); len(f.Boxes) != 2 {
		t.Fatalf("undone, it is not read off the boxes: %+v", f)
	}
}

// Boxing adds a problem to a set, named by what is read; undone, it goes.
func TestBoxingAddsAProblem(t *testing.T) {
	e := newFindEnv(t)
	setID, _ := e.set("HW 1", "1")
	added := e.must("question.box", QuestionBox{SetID: setID, VersionID: "v1", Boxes: drawn})
	id := e.questionIDs(setID)[0]
	if got := e.settle(id); got != "done" {
		t.Fatalf("the boxed find ended %s", got)
	}
	if f := e.find(setID, id); f.Label != "2.9" {
		t.Fatalf("the find: %+v", f)
	}
	// Next week's "2.9" that no textbook has builds on it.
	later, qs := e.set("HW 2", "2", "2.9 kettle")
	e.settle(qs[0])
	if f := e.find(later, qs[0]); f.EarlierID != id {
		t.Fatalf("next week's find: %+v, want it built on %s", f, id)
	}
	if u, err := e.c.Undo(bg, added.Action, false); err != nil || u.Said == "" {
		t.Fatalf("undo said %q (%v)", u.Said, err)
	}
	if n := len(e.detail(setID).Questions); n != 0 {
		t.Fatalf("%d problems left after the undo", n)
	}
}

// Boxes are on the version's pages, around the problem's words, and in the
// set's own course.
func TestBoxesAreChecked(t *testing.T) {
	e := newFindEnv(t)
	setID, _ := e.set("HW 1", "1")
	e.write(`INSERT INTO courses (id, name, created_at) VALUES ('c2', 'MATH 220', '1')`)
	e.write(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES ('m2', 'c2', 'v2', '1')`)
	e.write(`INSERT INTO versions (id, material_id, title, added_at) VALUES ('v2', 'm2', 'Lay', '1')`)
	cases := []struct {
		version string
		boxes   []Box
		want    string
	}{
		{"v1", nil, "homework.no_boxes"},
		{"v1", drawn[:1], "homework.box_no_text"},
		{"v1", []Box{{Page: 9, X: 0.1, Y: 0.1, W: 0.5, H: 0.2, Kind: BoxKindText}}, "homework.box_off_book"},
		{"v2", drawn, errs.Gone.ID},
	}
	for _, c := range cases {
		if _, err := e.run("question.box", QuestionBox{SetID: setID, VersionID: c.version, Boxes: c.boxes}); errs.Resolve(err).ID != c.want {
			t.Errorf("%s %+v: %v, want %s", c.version, c.boxes, err, c.want)
		}
	}
}
