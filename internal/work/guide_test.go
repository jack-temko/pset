package work

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/llm/llmtest"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/store"
)

// aGuide is a guide as the writer streams it, its answer v.
func aGuide(v string) string {
	return `{"type":"hint","text":"Start from Ohm's law."}
{"type":"para","text":"The current is 2 A, so the voltage is ` + v + `."}
{"type":"answer","label":"","text":"` + v + `"}
`
}

const agrees = `{"agree": true, "parts": []}`

const differs = `{"agree": false, "parts": [{"label": "", "guide": "6 V", "solve": "8 V"}]}`

// guideReply answers the guide's calls as well-behaved models do: a whole
// guide, a solve of its own, and that they agree. ok is false for another
// call.
func guideReply(req llm.ChatRequest) (llmtest.Reply, bool) {
	switch {
	case isGuide(req):
		return llmtest.Reply{Text: aGuide("6 V")}, true
	case isSolve(req):
		return llmtest.Reply{Text: "6 V"}, true
	case isCompare(req):
		return llmtest.Reply{Text: agrees}, true
	}
	return llmtest.Reply{}, false
}

func asks(req llm.ChatRequest, what string) bool {
	return strings.Contains(req.Messages[0].Content.Text(), what)
}

func isGuide(req llm.ChatRequest) bool {
	return asks(req, "You write the guide for one homework problem")
}
func isSolve(req llm.ChatRequest) bool   { return asks(req, "to check a tutor's worked answer") }
func isCompare(req llm.ChatRequest) bool { return asks(req, "You compare two sets of final answers") }

// opening is a request's first message to the model, its text.
func opening(req llm.ChatRequest) string {
	m := req.Messages[1].Content
	if len(m.Parts()) == 0 {
		return m.Text()
	}
	var b strings.Builder
	for _, p := range m.Parts() {
		b.WriteString(p.Text)
	}
	return b.String()
}

// openings is what each guide was asked for with: its first round's opening.
func (e *findEnv) openings() []string {
	var out []string
	for _, r := range e.model.Chats() {
		if isGuide(r) && len(r.Messages) == 2 {
			out = append(out, opening(r))
		}
	}
	return out
}

func (e *findEnv) state(id, name string) string {
	e.t.Helper()
	var state string
	if err := e.s.DB.QueryRow(`SELECT state FROM steps WHERE subject_kind = 'question' AND subject_id = ? AND name = ?`, id, name).Scan(&state); err != nil {
		e.t.Fatal(err)
	}
	return state
}

func (e *findEnv) states(ids []string, name string) string {
	var out []string
	for _, id := range ids {
		out = append(out, e.state(id, name))
	}
	return strings.Join(out, " ")
}

func (e *findEnv) waitState(id, name, want string) {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for e.state(id, name) != want {
		if time.Now().After(deadline) {
			e.t.Fatalf("the %s step is %s, want %s", name, e.state(id, name), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (e *findEnv) guideOf(id string) document.Document {
	e.t.Helper()
	d, ok, err := e.svc.c.Documents.Of(bg, change.ResourceQuestion, id)
	if err != nil || !ok {
		e.t.Fatalf("the guide of %s: %v %v", id, ok, err)
	}
	return d
}

func blockTypes(bs []doc.Block) string {
	var out []string
	for _, b := range bs {
		out = append(out, doc.TypeOf(b))
	}
	return strings.Join(out, " ")
}

func answerOf(bs []doc.Block) string {
	var out []string
	for _, a := range doc.Answers(bs) {
		out = append(out, doc.Plain(a.Text))
	}
	return strings.Join(out, ", ")
}

var fiveProblems = []string{
	"Find the voltage across the resistor R1", "Find the voltage across the resistor R2",
	"Find the voltage across the resistor R3", "Find the voltage across the resistor R4", "Find the voltage across the resistor R5",
}

// Guides are written for the next three problems not done, and no further
// until one is done; a problem opened has its guide written wherever it is.
func TestGuidesAreWrittenThreeAhead(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", fiveProblems...)
	for _, id := range qs {
		e.settleStep(id, "figures")
	}
	for _, id := range qs[:3] {
		e.waitState(id, "check", "done")
	}
	if got := e.states(qs, "guide") + ", " + e.states(qs, "check"); got != "done done done not_asked not_asked, done done done not_asked not_asked" {
		t.Fatalf("three ahead: %s", got)
	}
	d := e.guideOf(qs[0])
	if d.State != document.StateDone || blockTypes(d.Blocks) != "hint para answer" || len(d.Corrected) != 0 {
		t.Fatalf("the guide: %s [%s] corrected %v", d.State, blockTypes(d.Blocks), d.Corrected)
	}
	detail, err := e.svc.Detail(bg, set)
	if err != nil || detail.Questions[0].GuideID != d.ID || detail.Questions[4].GuideID != "" {
		t.Fatalf("guide ids on the wire: %+v %v", detail.Questions, err)
	}
	// Its calls are its steps', so they are counted as spent.
	for _, name := range []string{"guide", "check"} {
		var n int
		if err := e.s.DB.QueryRow(`SELECT count(*) FROM calls c JOIN steps s ON s.id = c.step_id WHERE s.subject_id = ? AND s.name = ?`, qs[0], name).Scan(&n); err != nil || n == 0 {
			t.Fatalf("the %s step has %d calls (%v)", name, n, err)
		}
	}

	e.must("question.guide", QuestionGuide{ID: qs[4]})
	e.waitState(qs[4], "guide", "done")
	if got := e.state(qs[3], "guide"); got != "not_asked" {
		t.Fatalf("opening the fifth asked for the fourth: %s", got)
	}
	e.must("question.done", QuestionMark{ID: qs[0], Done: true})
	e.waitState(qs[3], "guide", "done")
}

// A set turned in has no guides written ahead.
func TestASetTurnedInHasNoGuidesAhead(t *testing.T) {
	e := newFindEnv(t)
	set, _ := e.set("Problem set 1", "2026-11-01")
	e.must("set.turn_in", TurnIn{ID: set, TurnedIn: true})
	e.must("question.add", AddQuestions{SetID: set, Drafts: []Draft{{Text: "Sketch the circuit."}}})
	id := e.questionIDs(set)[0]
	if got := e.state(id, "guide"); got != "not_asked" {
		t.Fatalf("turned in, its guide is %s", got)
	}
	e.must("set.turn_in", TurnIn{ID: set, TurnedIn: false})
	e.waitState(id, "guide", "done")
}

// A guide opened goes ahead of those PSet writes on its own.
func TestAGuideOpenedGoesAhead(t *testing.T) {
	e := newFindEnv(t)
	hold := make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(hold) })
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isGuide(req) {
			<-hold
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", fiveProblems...)
	for _, id := range qs {
		e.settleStep(id, "figures")
	}
	// Two of the first three are being written and one waits; the fifth is
	// opened.
	deadline := time.Now().Add(10 * time.Second)
	for strings.Count(e.states(qs, "guide"), "running") != 2 {
		if time.Now().After(deadline) {
			t.Fatalf("the guides: %s", e.states(qs, "guide"))
		}
		time.Sleep(10 * time.Millisecond)
	}
	var waiting string
	for _, id := range qs[:3] {
		if e.state(id, "guide") == "waiting" {
			waiting = id
		}
	}
	e.must("question.guide", QuestionGuide{ID: qs[4]})
	release.Do(func() { close(hold) })
	e.waitState(waiting, "guide", "done")
	e.waitState(qs[4], "guide", "done")
	started := func(id string) (at string) {
		if err := e.s.DB.QueryRow(`SELECT started_at FROM steps WHERE name = 'guide' AND subject_id = ?`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	if started(qs[4]) > started(waiting) {
		t.Fatalf("the opened guide started at %s, after one written ahead at %s", started(qs[4]), started(waiting))
	}
}

// A note changed after the guide was written puts it out of date, with
// nothing spent; undone, it is in date again; opening the problem leaves it,
// and Rewrite writes it from the note.
func TestAChangedNotePutsTheGuideOutOfDate(t *testing.T) {
	e := newFindEnv(t)
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "check", "done")
	first := e.guideOf(id)
	both := func() string { return e.state(id, "guide") + " " + e.state(id, "check") }

	note := e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
	if both() != "out_of_date out_of_date" {
		t.Fatalf("after a note the guide and its check are %s", both())
	}
	if _, err := e.c.Undo(bg, note.Action, false); err != nil {
		t.Fatal(err)
	}
	if both() != "done done" {
		t.Fatalf("with the note undone they are %s", both())
	}
	e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
	e.must("question.guide", QuestionGuide{ID: id})
	if g := e.state(id, "guide"); g != "out_of_date" || len(e.openings()) != 1 {
		t.Fatalf("opening it wrote it again: %s, %d guides asked for", g, len(e.openings()))
	}
	e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
	e.waitState(id, "guide", "done")
	e.waitState(id, "check", "done")
	if got := e.openings(); len(got) != 2 || !strings.Contains(got[1], "Only part (c).") {
		t.Fatalf("rewritten from %q", got)
	}
	if again := e.guideOf(id); again.ID != first.ID || again.State != document.StateDone {
		t.Fatalf("the rewritten guide is %s (%s), was %s", again.ID, again.State, first.ID)
	}
}

// A reading the student corrects is what the guide is written from next,
// and puts one written out of date.
func TestACorrectedReadingPutsTheGuideOutOfDate(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	id := qs[0]
	e.waitState(id, "check", "done")
	if got := e.openings()[0]; !strings.Contains(got, "current source from A to B") || !strings.Contains(got, "call check_reading") {
		t.Fatalf("the guide wasn't written from the reading: %q", got)
	}
	reading := func() Reading {
		t.Helper()
		d, err := e.svc.Detail(bg, set)
		if err != nil || len(d.Readings) != 1 {
			t.Fatalf("the readings: %+v %v", d.Readings, err)
		}
		return d.Readings[0]
	}
	fix := e.must("reading.correct", CorrectReading{QuestionID: id, Lines: []string{"- 3 A current source from B to A.", ""}})
	if g := e.state(id, "guide"); g != "out_of_date" {
		t.Fatalf("after a correction the guide is %s", g)
	}
	if r := reading(); !r.Corrected || len(r.Doubts) != 0 || len(r.Lines) != 1 || doc.Plain(r.Lines[0]) != "3 A current source from B to A." {
		t.Fatalf("the corrected reading: %+v", r)
	}
	if _, err := e.c.Undo(bg, fix.Action, false); err != nil {
		t.Fatal(err)
	}
	if r := reading(); r.Corrected || len(r.Lines) != 2 || len(r.Doubts) == 0 || e.state(id, "guide") != "done" {
		t.Fatalf("undone: %+v, the guide %s", r, e.state(id, "guide"))
	}
	e.must("reading.correct", CorrectReading{QuestionID: id, Lines: []string{"3 A current source from B to A."}})
	e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
	e.waitState(id, "guide", "done")
	got := e.openings()
	if last := got[len(got)-1]; !strings.Contains(last, "as the student corrected it") || !strings.Contains(last, "3 A current source") {
		t.Fatalf("rewritten from %q", last)
	}
	for _, bad := range [][]string{nil, {" "}, {strings.Repeat("x", maxReadingLine+1)}, strings.Split(strings.Repeat("x\n", maxReadingLines+1), "\n")} {
		if _, err := e.run("reading.correct", CorrectReading{QuestionID: id, Lines: bad}); err == nil {
			t.Fatalf("a reading of %d lines was taken", len(bad))
		}
	}
}

// The writer has the figures read again when it sees the reading wrong: the
// new reading is kept, the guide written from it is not out of date, and
// the check solves from it too.
func TestAReadingMadeAgainByTheGuideLeavesItInDate(t *testing.T) {
	e := newFindEnv(t)
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isGuide(req) && len(req.Messages) == 2 {
			var c llm.ToolCall
			c.ID, c.Type = "c1", "function"
			c.Function.Name, c.Function.Arguments = "check_reading", `{"concern":"The figure shows 120 V."}`
			return llmtest.Reply{ToolCalls: []llm.ToolCall{c}}
		}
		if asks(req, "several readings") && strings.Contains(opening(req), "questioned this point") {
			return llmtest.Reply{Text: "- 120 V source from B to A.\n\nDiffered:\nNone"}
		}
		return finder(req)
	})
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	e.waitState(qs[0], "check", "done")
	if got := e.state(qs[0], "guide"); got != "done" {
		t.Fatalf("the guide is %s", got)
	}
	d, err := e.svc.Detail(bg, set)
	if err != nil || len(d.Readings) != 1 || doc.Plain(d.Readings[0].Lines[0]) != "120 V source from B to A." {
		t.Fatalf("the reading: %+v %v", d.Readings, err)
	}
	var last string
	for _, r := range e.model.Chats() {
		if isSolve(r) {
			last = opening(r)
		}
	}
	if !strings.Contains(last, "120 V source") {
		t.Fatalf("the check solved last from %q", last)
	}
}

// The check's own rewrite may have the figures read again as well: the
// Checker then solves it once more from that reading, which is kept.
func TestTheChecksRewriteReadsTheFiguresAgain(t *testing.T) {
	e := newFindEnv(t)
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		switch {
		case isGuide(req) && strings.Contains(opening(req), "An independent check"):
			if len(req.Messages) == 2 {
				var c llm.ToolCall
				c.ID, c.Type = "c1", "function"
				c.Function.Name, c.Function.Arguments = "check_reading", `{"concern":"The figure shows 120 V."}`
				return llmtest.Reply{ToolCalls: []llm.ToolCall{c}}
			}
			return llmtest.Reply{Text: aGuide("120 V")}
		case asks(req, "several readings") && strings.Contains(opening(req), "questioned this point"):
			return llmtest.Reply{Text: "- 120 V source from B to A.\n\nDiffered:\nNone"}
		case isSolve(req) && strings.Contains(opening(req), "120 V source"):
			return llmtest.Reply{Text: "120 V"}
		case isSolve(req):
			return llmtest.Reply{Text: "8 V"}
		case isCompare(req) && !strings.Contains(req.Messages[1].Content.Text(), "solve's final answers:\n120 V"):
			return llmtest.Reply{Text: differs}
		}
		return finder(req)
	})
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	id := qs[0]
	e.waitState(id, "check", "done")
	if d := e.guideOf(id); answerOf(d.Blocks) != "120 V" || blockTypes(d.Blocks) != "hint para answer" {
		t.Fatalf("the corrected guide is [%s] %s", blockTypes(d.Blocks), answerOf(d.Blocks))
	}
	d, err := e.svc.Detail(bg, set)
	if err != nil || len(d.Readings) != 1 || doc.Plain(d.Readings[0].Lines[0]) != "120 V source from B to A." {
		t.Fatalf("the reading: %+v %v", d.Readings, err)
	}
	if got := e.state(id, "guide"); got != "done" {
		t.Fatalf("the guide is %s", got)
	}
}

// held is a model whose answers to what is asked wait until let go.
type held struct {
	asked chan struct{}
	gate  chan struct{}
	once  sync.Once
	let   sync.Once
}

func hold(t *testing.T) *held {
	h := &held{asked: make(chan struct{}), gate: make(chan struct{})}
	t.Cleanup(h.release)
	return h
}

func (h *held) wait()    { h.once.Do(func() { close(h.asked) }); <-h.gate }
func (h *held) release() { h.let.Do(func() { close(h.gate) }) }

// A done guide's check is done, on its way or failed, whatever happens while
// it runs: here a note is added while it solves, and undone after it gave up.
func TestAnEditUndoneWhileTheCheckSolvesStillChecks(t *testing.T) {
	e := newFindEnv(t)
	h := hold(t)
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isSolve(req) {
			h.wait()
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	<-h.asked
	e.waitState(id, "guide", "done")
	note := e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
	e.waitState(id, "guide", "out_of_date")
	h.release()
	e.waitState(id, "check", "not_asked")
	if _, err := e.c.Undo(bg, note.Action, false); err != nil {
		t.Fatal(err)
	}
	e.waitState(id, "guide", "done")
	e.waitState(id, "check", "done")
	if n := len(e.openings()); n != 1 {
		t.Fatalf("%d guides written, want 1", n)
	}
}

// A check still comparing the old guide when its rewrite is done checks the
// new one, and says nothing of the old.
func TestACheckOutrunByARewriteChecksTheNewGuide(t *testing.T) {
	for name, late := range map[string]string{"it agreed": agrees, "it differed": differs, "it failed": "I can't tell."} {
		t.Run(name, func(t *testing.T) {
			e := newFindEnv(t)
			h := hold(t)
			var mu sync.Mutex
			compares := 0
			e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
				if isCompare(req) {
					mu.Lock()
					compares++
					first := compares == 1
					mu.Unlock()
					if first {
						h.wait()
						return llmtest.Reply{Text: late}
					}
				}
				if isGuide(req) && strings.Contains(opening(req), "Only part (c).") {
					return llmtest.Reply{Text: aGuide("9 V")}
				}
				return finder(req)
			})
			_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
			id := qs[0]
			<-h.asked
			e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
			e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
			e.waitState(id, "guide", "done")
			h.release()
			e.waitState(id, "check", "done")
			if d := e.guideOf(id); answerOf(d.Blocks) != "9 V" {
				t.Fatalf("the guide says %s", answerOf(d.Blocks))
			}
			checked := false
			for _, r := range e.model.Chats() {
				checked = checked || isCompare(r) && strings.Contains(r.Messages[1].Content.Text(), "9 V")
			}
			if !checked {
				t.Fatal("the new guide was never compared")
			}
			var n int
			if err := e.s.DB.QueryRow(`SELECT count(*) FROM incidents`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("%d failures said (%v)", n, err)
			}
		})
	}
}

// The check's solve starts while the guide is being written: here the
// writer answers only once it has.
func TestTheCheckSolvesBesideTheGuide(t *testing.T) {
	e := newFindEnv(t)
	solving := make(chan struct{})
	var once sync.Once
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isSolve(req) {
			once.Do(func() { close(solving) })
		}
		if isGuide(req) {
			select {
			case <-solving:
			case <-time.After(10 * time.Second):
				return llmtest.Reply{Status: 400, Text: `{"error": {"message": "the check never started"}}`}
			}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	e.waitState(qs[0], "check", "done")
	if got := e.state(qs[0], "guide"); got != "done" {
		t.Fatalf("the guide is %s", got)
	}
}

// A guide the check differs with is written again, told where, and takes
// the old one's place with what the student could have read marked.
func TestTheCheckCorrectsAGuide(t *testing.T) {
	e := newFindEnv(t)
	hold := make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(hold) })
	var mu sync.Mutex
	compares := 0
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isCompare(req) {
			mu.Lock()
			compares++
			first := compares == 1
			mu.Unlock()
			if first {
				<-hold
				return llmtest.Reply{Text: differs}
			}
			return llmtest.Reply{Text: agrees}
		}
		if isGuide(req) && strings.Contains(opening(req), "An independent check") {
			return llmtest.Reply{Text: aGuide("8 V")}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "guide", "done")
	if d := e.guideOf(id); d.State != document.StateDone || answerOf(d.Blocks) != "6 V" {
		t.Fatalf("before its check the guide is %s, %s", d.State, answerOf(d.Blocks))
	}
	e.must("question.reveal", QuestionReveal{ID: id, Reveal: RevealWalkthrough})
	release.Do(func() { close(hold) })
	e.waitState(id, "check", "done")
	d := e.guideOf(id)
	if answerOf(d.Blocks) != "8 V" || d.State != document.StateDone {
		t.Fatalf("the corrected guide says %s (%s)", answerOf(d.Blocks), d.State)
	}
	// The hint is as it was; the para and the answer changed.
	if len(d.Corrected) != 2 || d.Corrected[0] != 1 || d.Corrected[1] != 2 {
		t.Fatalf("corrected %v, want [1 2]", d.Corrected)
	}
	if g := e.state(id, "guide"); g != "done" {
		t.Fatalf("the check left its guide %s", g)
	}
}

// Only what the student could have read is marked, and only in the parts
// whose answer changed.
func TestCorrectedBlocks(t *testing.T) {
	block := func(typ, label, text string) doc.Block {
		b, err := json.Marshal(map[string]any{"type": typ, "label": label, "text": []doc.Run{{T: text}}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := []doc.Block{block("hint", "", "h"), block("para", "", "a1"), block("answer", "a", "6 V"), block("para", "", "b1"), block("answer", "b", "2 A")}
	after := []doc.Block{block("hint", "", "h2"), block("para", "", "a1"), block("para", "", "a2"), block("answer", "a", "8 V"), block("para", "", "b2"), block("answer", "b", "2 A")}
	for _, c := range []struct {
		revealed []Reveal
		want     string
	}{
		{nil, "[]"},
		{[]Reveal{RevealHint}, "[0]"},
		{[]Reveal{RevealHint, RevealAnswers}, "[0,3]"},
		{[]Reveal{RevealWalkthrough}, "[2,3]"},
	} {
		got, err := json.Marshal(append([]int{}, correctedBlocks(before, after, c.revealed)...))
		if err != nil || string(got) != c.want {
			t.Errorf("revealed %v: %s, want %s (%v)", c.revealed, got, c.want, err)
		}
	}
	if got := correctedBlocks(before, before, []Reveal{RevealWalkthrough}); len(got) != 0 {
		t.Errorf("nothing changed: %v", got)
	}
}

// A guide that fails says so on its step, its document stopped and its
// check not asked for; tried again, both run.
func TestAGuideThatFailsIsTriedAgain(t *testing.T) {
	e := newFindEnv(t)
	var mu sync.Mutex
	broken := true
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		mu.Lock()
		defer mu.Unlock()
		if isGuide(req) && broken {
			return llmtest.Reply{Status: 400, Text: `{"error": {"message": "bad request"}}`}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "guide", "failed")
	e.waitState(id, "check", "not_asked")
	if d := e.guideOf(id); d.State != document.StateStopped {
		t.Fatalf("the failed guide is %s", d.State)
	}
	// Opening it again spends nothing on it.
	e.must("question.guide", QuestionGuide{ID: id})
	if got := e.state(id, "guide"); got != "failed" {
		t.Fatalf("opened, a failed guide is %s", got)
	}
	mu.Lock()
	broken = false
	mu.Unlock()
	e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
	e.waitState(id, "check", "done")
	if got := e.state(id, "guide"); got != "done" {
		t.Fatalf("tried again, the guide is %s", got)
	}
}

// A guide out of credit is tried again a counted number of times, and its
// check, whose own calls work, is paid for once: not again with each of
// the guide's tries.
func TestAGuideTriedAgainAsksForItsCheckOnce(t *testing.T) {
	e := newFindEnv(t, func(r *runner.Runner) { r.Probe = time.Millisecond })
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isGuide(req) {
			return llmtest.Reply{Status: 402, Text: `{"error": {"message": "out of credit"}}`}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	deadline := time.Now().Add(60 * time.Second)
	for {
		var probes int
		var incident string
		if err := e.s.DB.QueryRow(`SELECT probes, incident_id FROM steps WHERE subject_id = ? AND name = 'guide'`, id).Scan(&probes, &incident); err != nil {
			t.Fatal(err)
		}
		if probes == 8 && incident != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after %d tries let run, the guide is %s", probes, e.state(id, "guide"))
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.waitState(id, "check", "not_asked")
	solves := 0
	for _, r := range e.model.Chats() {
		if isSolve(r) {
			solves++
		}
	}
	if solves > 1 { // none when the guide failed before the check began
		t.Fatalf("the check solved it %d times, want one at most", solves)
	}
}

// A guide rewritten that comes to nothing, or is cut short, leaves the one
// before it readable: whatever the new one said on the way.
func TestAFailedRewriteKeepsTheOldGuide(t *testing.T) {
	bad := llmtest.Reply{Status: 400, Text: `{"error": {"message": "bad request"}}`}
	tool := func() llmtest.Reply {
		var c llm.ToolCall
		c.ID, c.Type = "c1", "function"
		c.Function.Name, c.Function.Arguments = "compute", `{"expression":"2*3"}`
		return llmtest.Reply{Text: aGuide("7 V"), ToolCalls: []llm.ToolCall{c}}
	}
	for name, rewrite := range map[string]func(req llm.ChatRequest) llmtest.Reply{
		"it fails at once": func(llm.ChatRequest) llmtest.Reply { return bad },
		"it fails after a tool call": func(req llm.ChatRequest) llmtest.Reply {
			if len(req.Messages) == 2 {
				return tool()
			}
			return bad
		},
		"it never has an answer": func(llm.ChatRequest) llmtest.Reply {
			return llmtest.Reply{Text: `{"type":"hint","text":"Look again."}` + "\n"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newFindEnv(t)
			var mu sync.Mutex
			again := false
			e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
				mu.Lock()
				defer mu.Unlock()
				if again && !isSolve(req) && !isCompare(req) {
					if isGuide(req) {
						return rewrite(req)
					}
					return bad // a repair of what is missing
				}
				return finder(req)
			})
			_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
			id := qs[0]
			e.waitState(id, "check", "done")
			mu.Lock()
			again = true
			mu.Unlock()
			e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
			e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
			e.waitState(id, "guide", "failed")
			if d := e.guideOf(id); answerOf(d.Blocks) != "6 V" || blockTypes(d.Blocks) != "hint para answer" {
				t.Fatalf("the old guide is now [%s] %s (%s)", blockTypes(d.Blocks), answerOf(d.Blocks), d.State)
			}
		})
	}
}

// A check that can't run says the guide went unchecked, and leaves it.
func TestACheckThatFailsLeavesTheGuide(t *testing.T) {
	e := newFindEnv(t)
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isCompare(req) {
			return llmtest.Reply{Text: "They look the same to me."}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	e.waitState(qs[0], "check", "failed")
	var entry string
	if err := e.s.DB.QueryRow(`SELECT error FROM incidents WHERE state = 'open'`).Scan(&entry); err != nil || !strings.Contains(entry, `"id":"work.check_failed"`) {
		t.Fatalf("the incident: %s %v", entry, err)
	}
	if d := e.guideOf(qs[0]); d.State != document.StateDone || answerOf(d.Blocks) != "6 V" {
		t.Fatalf("the guide is %s, %s", d.State, answerOf(d.Blocks))
	}
}

// A failed check is said until it is tried again: an edit and its Undo
// neither hide it nor pay for another.
func TestAFailedCheckOutlastsAnEditUndone(t *testing.T) {
	e := newFindEnv(t)
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isCompare(req) {
			return llmtest.Reply{Text: "They look the same to me."}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "check", "failed")
	calls := len(e.model.Chats())
	note := e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
	e.waitState(id, "guide", "out_of_date")
	if _, err := e.c.Undo(bg, note.Action, false); err != nil {
		t.Fatal(err)
	}
	e.waitState(id, "guide", "done")
	time.Sleep(100 * time.Millisecond)
	var open int
	if err := e.s.DB.QueryRow(`SELECT count(*) FROM incidents WHERE state = 'open'`).Scan(&open); err != nil || open != 1 || e.state(id, "check") != "failed" {
		t.Fatalf("the check is %s with %d failures said (%v)", e.state(id, "check"), open, err)
	}
	if n := len(e.model.Chats()); n != calls {
		t.Fatalf("%d more calls were made", n-calls)
	}
}

// A rewrite stopped part way (its problem removed) and then failing leaves
// the guide it was to replace.
func TestARewriteCutShortThenFailingKeepsTheOldGuide(t *testing.T) {
	e := newFindEnv(t)
	h := hold(t)
	var mu sync.Mutex
	rewriting, broken := false, false
	set := func(b *bool) { mu.Lock(); *b = true; mu.Unlock() }
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		mu.Lock()
		again, bad := rewriting, broken
		mu.Unlock()
		switch {
		case isGuide(req) && bad:
			return llmtest.Reply{Status: 400, Text: `{"error": {"message": "bad request"}}`}
		case isGuide(req) && again:
			r := llmtest.Reply{Text: aGuide("7 V"), Pause: 100 * time.Millisecond}
			h.once.Do(func() { close(h.asked) })
			return r
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "check", "done")
	set(&rewriting)
	e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
	e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
	<-h.asked
	deadline := time.Now().Add(20 * time.Second)
	for e.guideOf(id).State != document.StateWriting {
		if time.Now().After(deadline) {
			t.Fatal("the rewrite never had a block")
		}
		time.Sleep(5 * time.Millisecond)
	}
	set(&broken)
	gone := e.must("question.remove", RemoveQuestion{ID: id})
	e.r.Wake()
	e.waitState(id, "guide", "waiting")
	if _, err := e.c.Undo(bg, gone.Action, false); err != nil {
		t.Fatal(err)
	}
	e.waitState(id, "guide", "failed")
	if d := e.guideOf(id); d.State != document.StateDone || answerOf(d.Blocks) != "6 V" || blockTypes(d.Blocks) != "hint para answer" {
		t.Fatalf("the guide is %s [%s] %s", d.State, blockTypes(d.Blocks), answerOf(d.Blocks))
	}
}

// A guide never waits behind a find that failed: Rewrite says to fix that
// first, and once the problem is found its guide is written, with nothing
// more asked for.
func TestAGuideDoesNotWaitBehindAFailedFind(t *testing.T) {
	e := newFindEnv(t)
	_, qs := e.set("Problem set 1", "2026-11-01", "Boil the kettle problem", "Find the voltage across the resistor R2")
	lost, found := qs[0], qs[1]
	e.waitState(lost, "find", "failed")
	e.waitState(lost, "guide", "not_asked")
	e.waitState(found, "check", "done")
	if got := e.state(lost, "guide") + " " + e.state(lost, "check"); got != "not_asked not_asked" {
		t.Fatalf("behind the failed find they are %s", got)
	}
	if done := e.must("question.guide", QuestionGuide{ID: lost}); done.Action != "" || e.state(lost, "guide") != "not_asked" {
		t.Fatalf("opened, its guide is %s", e.state(lost, "guide"))
	}
	if _, err := e.run("question.guide", QuestionGuide{ID: lost, Rewrite: true}); errs.Resolve(err).ID != guideBlocked.ID {
		t.Fatalf("Rewrite said %v", err)
	}

	// One out of date, its find failing after an edit.
	e.must("question.edit", QuestionEdit{ID: found, Text: "Boil the kettle problem again", Find: true})
	e.waitState(found, "find", "failed")
	e.waitState(found, "guide", "out_of_date")
	if _, err := e.run("question.guide", QuestionGuide{ID: found, Rewrite: true}); errs.Resolve(err).ID != guideBlocked.ID {
		t.Fatalf("Rewrite said %v", err)
	}
	e.must("question.edit", QuestionEdit{ID: lost, Text: "Find the voltage across the resistor R3", Find: true})
	e.waitState(lost, "check", "done")
}

// A guide due again while its find is made again and fails is let go of, and
// so is its check, rather than hold a place for a guide that can't come.
func TestAFindFailingUnderAGuideLetsGoOfItsCheck(t *testing.T) {
	e := newFindEnv(t)
	h := hold(t)
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if isGuide(req) {
			h.wait()
			return llmtest.Reply{Status: 429, Text: `{"error": {"message": "slow down"}}`}
		}
		return finder(req)
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	<-h.asked
	e.must("question.edit", QuestionEdit{ID: id, Text: "Boil the kettle problem", Find: true})
	e.waitState(id, "find", "failed")
	h.release()
	e.waitState(id, "guide", "not_asked")
	e.waitState(id, "check", "not_asked")
}

// An edit undone looks the problem up again, and its guide is in date once
// it is found where it was, however its words and figures were read this
// time.
func TestAnEditUndoneBringsTheGuideBackInDate(t *testing.T) {
	e := newFindEnv(t)
	var mu sync.Mutex
	read := 0
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if asks(req, "You write out one homework problem") {
			mu.Lock()
			defer mu.Unlock()
			read++
			return llmtest.Reply{Text: strings.Repeat("Now find", read) + " the voltage across $R_2$."}
		}
		return finder(req)
	})
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	id := qs[0]
	e.waitState(id, "check", "done")
	was := doc.Plain(e.find(set, id).Statement)
	// Written out: its find is dropped.
	typed := e.must("question.edit", QuestionEdit{ID: id, Text: "Sketch it.", Find: false})
	e.waitState(id, "guide", "out_of_date")
	deadline := time.Now().Add(20 * time.Second)
	for there := 1; there > 0; time.Sleep(5 * time.Millisecond) {
		if err := e.s.DB.QueryRow(`SELECT count(*) FROM finds WHERE question_id = ? AND removed_at = ''`, id).Scan(&there); err != nil || time.Now().After(deadline) {
			t.Fatalf("written out, it keeps its find (%v)", err)
		}
	}
	e.settleStep(id, "figures")
	if _, err := e.c.Undo(bg, typed.Action, false); err != nil {
		t.Fatal(err)
	}
	e.waitState(id, "guide", "done")
	e.waitState(id, "check", "done")
	if now := doc.Plain(e.find(set, id).Statement); now == was {
		t.Fatalf("the find was not worded anew: %q", now)
	}
	if n := len(e.openings()); n != 1 {
		t.Fatalf("%d guides written, want 1", n)
	}
}

// A guide carries on from the rounds saved for the problem as it is, and
// starts over when the problem changed since.
func TestAGuideCarriesOnFromItsRounds(t *testing.T) {
	e := newFindEnv(t)
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "check", "done")
	d := e.guideOf(id)
	e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (c)."}})
	inputs, err := guideInput(bg, e.s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	said := []llm.Message{llm.TextMessage("assistant", "So far: 6 V."), llm.TextMessage("user", "Go on.")}
	carriedOn := func() bool {
		t.Helper()
		if err := e.svc.c.Documents.SaveRounds(bg, d.ID, guideRounds{inputs, said}); err != nil {
			t.Fatal(err)
		}
		e.must("question.guide", QuestionGuide{ID: id, Rewrite: true})
		e.waitState(id, "guide", "done")
		e.waitState(id, "check", "done")
		var last llm.ChatRequest
		for _, r := range e.model.Chats() {
			if isGuide(r) {
				last = r
			}
		}
		return len(last.Messages) == 4
	}
	if !carriedOn() {
		t.Fatal("the saved rounds were thought through again")
	}
	var left []json.RawMessage
	if err := e.svc.c.Documents.Rounds(bg, d.ID, &left); err != nil || len(left) != 0 {
		t.Fatalf("a finished guide keeps %d rounds (%v)", len(left), err)
	}
	e.must("question.notes", QuestionNotes{ID: id, Notes: []string{"Only part (d)."}})
	if carriedOn() {
		t.Fatal("carried on from rounds on the problem as it was")
	}
}

// Removing a problem stops its guide being written; brought back, it
// carries on from its last round, and its document was never called whole.
func TestAGuideStoppedPartwayCarriesOn(t *testing.T) {
	e := newFindEnv(t)
	writing := make(chan struct{})
	var once sync.Once
	e.model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		if !isGuide(req) {
			return finder(req)
		}
		if len(req.Messages) == 2 {
			var c llm.ToolCall
			c.ID, c.Type = "c1", "function"
			c.Function.Name, c.Function.Arguments = "compute", `{"expression":"2*3"}`
			return llmtest.Reply{ToolCalls: []llm.ToolCall{c}}
		}
		r := llmtest.Reply{Text: aGuide("6 V")}
		once.Do(func() {
			close(writing)
			// Long enough that the removal lands mid-guide.
			r.Pause = time.Second
		})
		return r
	})
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	<-writing
	gone := e.must("question.remove", RemoveQuestion{ID: id})
	e.r.Wake()
	e.waitState(id, "guide", "waiting")
	if d := e.guideOf(id); d.State != document.StateWriting {
		t.Fatalf("stopped partway, the guide is %s", d.State)
	}
	if _, err := e.c.Undo(bg, gone.Action, false); err != nil {
		t.Fatal(err)
	}
	e.waitState(id, "check", "done")
	if n := len(e.openings()); n != 1 {
		t.Fatalf("the first round was asked for %d times", n)
	}
	if d := e.guideOf(id); d.State != document.StateDone || blockTypes(d.Blocks) != "hint para answer" {
		t.Fatalf("carried on, the guide is %s [%s]", d.State, blockTypes(d.Blocks))
	}
}

// A problem that loses its find (edited into one not found) has its guide
// out of date, not written again from nothing.
func TestAProblemThatLosesItsFindPutsItsGuideOutOfDate(t *testing.T) {
	e := newFindEnv(t)
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	id := qs[0]
	e.waitState(id, "check", "done")
	e.must("question.edit", QuestionEdit{ID: id, Text: "Boil the kettle problem", Find: true})
	e.waitState(id, "find", "failed")
	e.waitState(id, "guide", "out_of_date")
	if n := len(e.openings()); n != 1 {
		t.Fatalf("%d guides asked for", n)
	}
}

// How the student wants guides written is in the writer's prompt.
func TestAGuideFollowsThePreferences(t *testing.T) {
	e := newFindEnv(t)
	e.svc.c.Preferences = func(_ context.Context, courseID string) ([]string, error) {
		return []string{"Short answers in " + courseID + "."}, nil
	}
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	e.waitState(qs[0], "check", "done")
	told := 0
	for _, r := range e.model.Chats() {
		if isGuide(r) && asks(r, "- [1] Short answers in c1.") {
			told++
		}
	}
	if told != 1 {
		t.Fatalf("%d guides were told the preference, want 1", told)
	}
	// A new one is for the guides written from then on.
	e.svc.c.Preferences = func(context.Context, string) ([]string, error) { return []string{"Long ones."}, nil }
	if err := e.r.Touched(bg, store.Thing{Kind: change.ResourceQuestion, ID: qs[0]}); err != nil {
		t.Fatal(err)
	}
	if got := e.state(qs[0], "guide") + " " + e.state(qs[0], "check"); got != "done done" {
		t.Fatalf("after a new preference they are %s", got)
	}
}

// A problem the student wrote out is solved from its own words, in a course
// with no textbook too.
func TestAWrittenOutProblemHasAGuide(t *testing.T) {
	e := newFindEnv(t)
	e.write(`UPDATE materials SET removed_at = 'x' WHERE id = 'm1'`)
	done := e.must("set.add", AddSet{CourseID: "c1", Title: "Problem set 1"})
	e.must("question.add", AddQuestions{SetID: done.ID, Drafts: []Draft{{Text: "Prove that every bounded sequence has a convergent subsequence."}}})
	id := e.questionIDs(done.ID)[0]
	e.waitState(id, "guide", "done")
	got := e.openings()[0]
	if !strings.Contains(got, "every bounded sequence") || !strings.Contains(got, "the student typed it in") || strings.Contains(got, "The book is") {
		t.Fatalf("written from %q", got)
	}
}
