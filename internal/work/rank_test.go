package work

import (
	"strings"
	"testing"
	"time"
)

// settleRank waits for a set's rank step to end, and says how.
func (e *findEnv) settleRank(setID string) string {
	e.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		err := e.s.DB.QueryRow(`SELECT state FROM steps WHERE subject_kind = 'set' AND subject_id = ? AND name = 'rank'`, setID).Scan(&state)
		if err == nil && (state == "done" || state == "failed") {
			return state
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("the rank step of %s did not end", setID)
	return ""
}

// difficulties are the set's problems' difficulties, in order.
func (e *findEnv) difficulties(ids ...string) []int {
	e.t.Helper()
	out := make([]int, len(ids))
	for i, id := range ids {
		if err := e.s.DB.QueryRow(`SELECT difficulty FROM questions WHERE id = ?`, id).Scan(&out[i]); err != nil {
			e.t.Fatal(err)
		}
	}
	return out
}

// rankCalls are the ranking's requests' problem lists.
func (e *findEnv) rankCalls() []string {
	var out []string
	for _, r := range e.model.Requests() {
		if len(r.Chat.Messages) == 2 && strings.Contains(r.Chat.Messages[0].Content.Text(), "You rate how hard each question") {
			out = append(out, r.Chat.Messages[1].Content.Text())
		}
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A set is ranked once its problems are found, on what was found.
func TestASetIsRankedOnWhatWasFound(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Problem 2.4", "Problem 2.5")
	for _, q := range qs {
		e.settle(q)
	}
	if got := e.settleRank(setID); got != "done" {
		t.Fatalf("rank %s", got)
	}
	if got := e.difficulties(qs...); !sameInts(got, []int{1, 2}) {
		t.Fatalf("difficulties %v, want [1 2]", got)
	}
	calls := e.rankCalls()
	if len(calls) == 0 || !strings.Contains(calls[len(calls)-1], "Find the voltage") {
		t.Fatalf("ranked on %q, not the found statements", calls)
	}
}

// A problem alone is the middle, with no call.
func TestAProblemAloneIsTheMiddle(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Problem 2.4")
	e.settle(qs[0])
	e.settleRank(setID)
	if got := e.difficulties(qs...); !sameInts(got, []int{3}) {
		t.Fatalf("difficulties %v, want [3]", got)
	}
	if n := len(e.rankCalls()); n != 0 {
		t.Fatalf("%d ranking calls for one problem", n)
	}
}

// A problem added, removed or brought back ranks the set again.
func TestChangingTheProblemsRanksTheSetAgain(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("HW 1", "1", "Problem 2.4", "Problem 2.5")
	for _, q := range qs {
		e.settle(q)
	}
	e.settleRank(setID)

	added := e.must("question.add", AddQuestions{SetID: setID, Drafts: []Draft{{Text: "Sketch the circuit."}}})
	e.settleRank(setID)
	var third string
	if err := e.s.DB.QueryRow(`SELECT id FROM questions WHERE set_id = ? AND position = 2`, setID).Scan(&third); err != nil {
		t.Fatal(err)
	}
	if got := e.difficulties(qs[0], qs[1], third); !sameInts(got, []int{1, 2, 3}) {
		t.Fatalf("after adding, difficulties %v, want [1 2 3]", got)
	}

	e.must("question.remove", RemoveQuestion{ID: qs[0]})
	e.settleRank(setID)
	if got := e.difficulties(qs[1], third); !sameInts(got, []int{1, 2}) {
		t.Fatalf("after removing, difficulties %v, want [1 2]", got)
	}

	// Undoing the add takes the third problem back: two again, but which
	// two changed, so ranked again.
	if _, err := e.c.Undo(bg, added.Action, false); err != nil {
		t.Fatal(err)
	}
	e.settleRank(setID)
	if got := e.difficulties(qs[1]); !sameInts(got, []int{3}) {
		t.Fatalf("after the undo, difficulties %v, want [3]", got)
	}
}

// An answer that doesn't check out ranks by the heuristic: the longer
// problem the harder.
func TestAnUnreadableRankingIsTheHeuristic(t *testing.T) {
	rankAnswer.Store(1)
	t.Cleanup(func() { rankAnswer.Store(0) })
	e := newFindEnv(t)
	setID, _ := e.set("HW 1", "1")
	e.must("question.add", AddQuestions{SetID: setID, Drafts: []Draft{
		{Text: "Sketch the circuit, label every node, and find the current through each of the three resistors."},
		{Text: "Name it."},
	}})
	if got := e.settleRank(setID); got != "done" {
		t.Fatalf("rank %s", got)
	}
	ids := e.questionIDs(setID)
	if got := e.difficulties(ids...); !sameInts(got, []int{5, 1}) {
		t.Fatalf("difficulties %v, want [5 1]", got)
	}
}

// A ranking whose call can't be made for now (no credit) waits for it, as
// any step does: the heuristic is never kept for an outage.
func TestARankingThatCantBeAskedIsNotGuessed(t *testing.T) {
	rankAnswer.Store(2)
	t.Cleanup(func() { rankAnswer.Store(0) })
	e := newFindEnv(t)
	setID, _ := e.set("HW 1", "1")
	e.must("question.add", AddQuestions{SetID: setID, Drafts: []Draft{{Text: "Sketch it."}, {Text: "Name it."}}})
	deadline := time.Now().Add(15 * time.Second)
	for {
		var waiting bool
		if err := e.s.DB.QueryRow(`SELECT state = 'waiting' AND incident_id != '' FROM steps
			WHERE subject_kind = 'set' AND subject_id = ? AND name = 'rank'`, setID).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the ranking is not waiting on the student's credit")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ids := e.questionIDs(setID)
	if got := e.difficulties(ids...); !sameInts(got, []int{0, 0}) {
		t.Fatalf("difficulties %v, want unranked", got)
	}
}

func (e *findEnv) questionIDs(setID string) []string {
	e.t.Helper()
	rows, err := e.s.DB.Query(`SELECT id FROM questions WHERE set_id = ? ORDER BY position`, setID)
	if err != nil {
		e.t.Fatal(err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		e.t.Fatal(err)
	}
	return ids
}

// Adding a set starts its ranking in the same write, so the add is undone
// and redone whole, and the set brought back is ranked.
func TestASetsRankingGoesWithItsUndo(t *testing.T) {
	e := newFindEnv(t)
	added := e.must("set.add", AddSet{CourseID: "c1", Title: "HW 1"})
	e.settleRank(added.ID)
	undone, err := e.c.Undo(bg, added.Action, false)
	if err != nil {
		t.Fatalf("undoing the add: %v", err)
	}
	if _, err := e.c.Undo(bg, undone.Undo, false); err != nil {
		t.Fatalf("redoing the add: %v", err)
	}
	e.must("question.add", AddQuestions{SetID: added.ID, Drafts: []Draft{{Text: "Sketch it all, every node."}, {Text: "Name it."}}})
	if got := e.settleRank(added.ID); got != "done" {
		t.Fatalf("rank %s", got)
	}
	if got := e.difficulties(e.questionIDs(added.ID)...); !sameInts(got, []int{1, 2}) {
		t.Fatalf("difficulties %v, want [1 2]", got)
	}
}
