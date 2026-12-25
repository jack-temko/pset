package work

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/llm/llmtest"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/pagenum"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/store"
)

// shelf is the course's materials as the finder reads them: every version
// is a book of the same three pages.
type shelf struct{}

var shelfPages = []string{
	"Chapter 2. Circuits. Ohm's law relates voltage and current.",
	"2.1 Problems\n4. Find the voltage across the resistor R2 in Figure 2.7.",
	"Answers to selected problems.",
}

func (shelf) Adopt(string) (*material.Adopted, error)      { return nil, nil }
func (shelf) File(context.Context, string) (string, error) { return "", nil }
func (shelf) Books() homework.Library                      { return shelf{} }
func (shelf) PageText(_ context.Context, _ string, n int) (string, error) {
	return shelfPages[n-1], nil
}
func (shelf) PageTexts(context.Context, string) ([]string, error) { return shelfPages, nil }

func (shelf) Book(_ context.Context, id string) (homework.Book, error) {
	return homework.Book{ID: id, Title: "Book " + id, PageCount: len(shelfPages), Pages: pagenum.Map{}}, nil
}

func (shelf) Search(_ context.Context, _, query string, k int) ([]int, error) {
	var out []int
	for i, p := range shelfPages {
		for _, w := range strings.Fields(strings.ToLower(query)) {
			if len(w) > 3 && strings.Contains(strings.ToLower(p), w) {
				out = append(out, i+1)
				break
			}
		}
	}
	return out[:min(k, len(out))], nil
}

var blankPage = sync.OnceValue(func() []byte {
	img := image.NewGray(image.Rect(0, 0, 170, 220))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.Set(40, 40, color.Black)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		panic(err)
	}
	return b.Bytes()
})

func (shelf) PageJPEG(context.Context, string, int, int) ([]byte, error) { return blankPage(), nil }

// readFails makes the figures' readings fail, as a request the provider
// refuses does.
var readFails atomic.Bool

// rankAnswer is how the ranking is answered: 0 well, 1 unreadably, 2
// with the account out of credit.
var rankAnswer atomic.Int32

// finder answers like the old finder's well-behaved models: the Finder
// finds any problem but one about kettles on the first image it's shown,
// and the Reader writes it out.
func finder(req llm.ChatRequest) llmtest.Reply {
	if r, ok := guideReply(req); ok {
		return r
	}
	sys := req.Messages[0].Content.Text()
	switch {
	case strings.Contains(sys, "You find one homework problem"):
		user := req.Messages[1].Content.Parts()
		if strings.Contains(user[0].Text, "kettle") {
			return llmtest.Reply{Text: `{"image": 0}`}
		}
		label := "4"
		if m := regexp.MustCompile(`\d+\.\d+`).FindString(user[0].Text); m != "" {
			label = m
		}
		figures := ""
		if strings.Contains(user[0].Text, "Figure") {
			figures = `, "figures": [{"label": "Figure 2.7", "rect": {"x": 0.1, "y": 0.5, "w": 0.4, "h": 0.3}}]`
		}
		return llmtest.Reply{Text: `{"image": 1, "label": "` + label + `", "question_rect": {"x": 0.1, "y": 0.2, "w": 0.8, "h": 0.2}` + figures + `}`}
	case strings.Contains(sys, "You write out one homework problem"):
		return llmtest.Reply{Text: "Find the voltage across $R_2$."}
	case strings.Contains(sys, "cut from a textbook in the order"):
		return llmtest.Reply{Text: `{"label": "2.9", "statement": "Find the current through $R_3$."}`}
	case strings.Contains(sys, "You read the figures"):
		if readFails.Load() {
			return llmtest.Reply{Status: 400, Text: `{"error": {"message": "bad request"}}`}
		}
		return llmtest.Reply{Text: "- Node A: top of $R_1$.\n- 2 A current source from B to A."}
	case strings.Contains(sys, "You rate how hard each question"):
		switch rankAnswer.Load() {
		case 1:
			return llmtest.Reply{Text: "I can't rank these."}
		case 2:
			return llmtest.Reply{Status: 402, Text: `{"error": {"message": "insufficient credits"}}`}
		}
		// The first easiest, each after it one harder.
		var scores []string
		for _, m := range regexp.MustCompile(`(?m)^(\d+)\. `).FindAllStringSubmatch(req.Messages[1].Content.Text(), -1) {
			n, _ := strconv.Atoi(m[1])
			scores = append(scores, fmt.Sprintf(`{"n": %d, "d": %d}`, n, min(n, 5)))
		}
		return llmtest.Reply{Text: `{"scores": [` + strings.Join(scores, ", ") + `]}`}
	case strings.Contains(sys, "several readings"):
		return llmtest.Reply{Text: "- Node A: top of $R_1$.\n- 2 A current source from A to B.\n\nDiffered:\n- The source's direction: B to A, or A to B."}
	}
	return llmtest.Reply{Text: "{}"}
}

type findEnv struct {
	*env
	r     *runner.Runner
	model *llmtest.Server
}

// newFindEnv is the work's env with a runner over a fake model, the shelf as
// its materials, and course c1's textbook m1 (version v1) as in newEnv,
// with no numbering.
func newFindEnv(t *testing.T, set ...func(*runner.Runner)) *findEnv {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(bg, filepath.Join(dir, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	e := &findEnv{env: &env{t: t, s: s, c: action.New(s)}, model: llmtest.New(t)}
	e.model.Fallback(finder)
	e.r = runner.New(s, runner.Options{
		Key:     func(context.Context) (string, error) { return "test", nil },
		BaseURL: e.model.URL, DataDir: dir,
	})
	e.r.Backoff = []time.Duration{10 * time.Millisecond}
	for _, fn := range set { // before it runs
		fn(e.r)
	}
	e.c.OnTouched(e.r.Touched)
	e.svc = New(Config{Store: s, Actions: e.c, Runner: e.r, Materials: shelf{}, ChatModel: "fake-chat", Documents: document.New(s)})
	e.write(`INSERT INTO courses (id, name, created_at) VALUES ('c1', 'ECE 210', ?)`, db.Now())
	e.write(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES ('m1', 'c1', 'v1', '1')`)
	e.write(`INSERT INTO versions (id, material_id, title, textbook, added_at) VALUES ('v1', 'm1', 'Hayt', 1, '1')`)
	ctx, cancel := context.WithCancel(bg)
	done := make(chan struct{})
	go func() {
		if err := e.r.Run(ctx); err != nil {
			t.Error(err)
		}
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })
	return e
}

// set adds a set with questions, made long enough ago to be earlier than
// the next one, and returns its id and its questions' ids in order.
func (e *findEnv) set(title, created string, texts ...string) (string, []string) {
	e.t.Helper()
	done := e.must("set.add", AddSet{CourseID: "c1", Title: title})
	e.write(`UPDATE sets SET created_at = ? WHERE id = ?`, created, done.ID)
	var drafts []Draft
	for _, t := range texts {
		drafts = append(drafts, Draft{Text: t, Find: true})
	}
	if len(drafts) > 0 {
		e.must("question.add", AddQuestions{SetID: done.ID, Drafts: drafts})
	}
	var ids []string
	rows, err := e.s.DB.Query(`SELECT id FROM questions WHERE set_id = ? ORDER BY position`, done.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	ids, err = scanIDs(rows)
	if err != nil {
		e.t.Fatal(err)
	}
	return done.ID, ids
}

// settle waits for a question's find step to end, and says how.
func (e *findEnv) settle(id string) string {
	e.t.Helper()
	return e.settleStep(id, "find")
}

// settleStep waits for one of a question's steps to end, and says how.
func (e *findEnv) settleStep(id, name string) string {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		err := e.s.DB.QueryRow(`SELECT state FROM steps WHERE subject_kind = 'question' AND subject_id = ? AND name = ?`, id, name).Scan(&state)
		if err == nil && (state == "done" || state == "failed") {
			return state
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("the %s step of %s did not end", name, id)
	return ""
}

func (e *findEnv) find(setID, questionID string) Find {
	e.t.Helper()
	d, err := e.svc.Detail(bg, setID)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, f := range d.Finds {
		if f.QuestionID == questionID {
			return f
		}
	}
	e.t.Fatalf("no find for %s in %+v", questionID, d.Finds)
	return Find{}
}

func (e *findEnv) finderCalls() int {
	n := 0
	for _, r := range e.model.Requests() {
		if r.Chat.Model == llm.Finder.Model {
			n++
		}
	}
	return n
}

// A problem's words are looked for in the course's textbook, and the find
// says where it is, what it says and which version it is on.
func TestAProblemIsFoundInTheTextbook(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("the find ended %s", got)
	}
	f := e.find(set, qs[0])
	if f.MaterialID != "m1" || f.VersionID != "v1" || f.Page == nil || f.EarlierID != "" {
		t.Fatalf("the find: %+v", f)
	}
	if doc.Plain(f.Statement) != "Find the voltage across R_2." || len(f.Boxes) != 1 || f.Boxes[0].Kind != BoxKindText {
		t.Fatalf("what it found: %q %+v", doc.Plain(f.Statement), f.Boxes)
	}
}

// A problem written out by the student is not looked for: its steps end at
// once, with no call and no find.
func TestATypedProblemIsNotLookedFor(t *testing.T) {
	e := newFindEnv(t)
	done := e.must("set.add", AddSet{CourseID: "c1", Title: "Problem set 1"})
	e.must("question.add", AddQuestions{SetID: done.ID, Drafts: []Draft{{Text: "Prove that every bounded sequence has a convergent subsequence."}}})
	id := e.questionIDs(done.ID)[0]
	if got := e.settleStep(id, "figures"); got != "done" {
		t.Fatalf("its figures step ended %s", got)
	}
	d, err := e.svc.Detail(bg, done.ID)
	if err != nil || len(d.Finds) != 0 || e.finderCalls() != 0 {
		t.Fatalf("a typed problem was looked for: %d finds, %d calls, %v", len(d.Finds), e.finderCalls(), err)
	}
}

// "HW 1 #2" is the second problem of the set titled with 1, by rule: no
// model call, and the find carries that problem's statement.
func TestAProblemNamingAnEarlierSetIsThatSetsProblem(t *testing.T) {
	e := newFindEnv(t)
	_, old := e.set("Homework 1", "2026-11-01", "Find the voltage across the resistor R2", "Find the voltage across the resistor R1")
	for _, id := range old {
		e.settle(id)
	}
	calls := e.finderCalls()
	set, qs := e.set("Homework 2", "2026-11-08", "Redo HW 1 #2 with R1 doubled")
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("the find ended %s", got)
	}
	f := e.find(set, qs[0])
	if f.EarlierID != old[1] || f.VersionID != "" || f.Page != nil {
		t.Fatalf("the find: %+v, want the earlier %s", f, old[1])
	}
	if doc.Plain(f.Statement) != "Find the voltage across R_2." {
		t.Fatalf("its statement: %q", doc.Plain(f.Statement))
	}
	if e.finderCalls() != calls {
		t.Fatal("a rule called the Finder")
	}
}

// A label no textbook has is the newest earlier set's problem with it.
func TestALabelNoTextbookHasIsAnEarlierProblem(t *testing.T) {
	e := newFindEnv(t)
	_, older := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	_, newer := e.set("Problem set 2", "2026-11-08", "Find the voltage across the resistor R1")
	set, qs := e.set("Problem set 3", "2026-11-15", "Find the voltage across the resistor R3")
	for _, id := range []string{older[0], newer[0], qs[0]} {
		e.settle(id)
	}
	e.write(`UPDATE questions SET label = '3.12' WHERE id IN (?, ?)`, older[0], newer[0])
	q, err := e.svc.loadQuestion(bg, qs[0])
	if err != nil {
		t.Fatal(err)
	}
	q.label = "3.12"
	f, ok, err := e.svc.earlierByLabel(bg, q)
	if err != nil || !ok || f.earlierID != newer[0] {
		t.Fatalf("by label: %+v %v %v, want the newer set's %s (set %s)", f, ok, err, newer[0], set)
	}
	q.label = "9.99"
	if _, ok, err := e.svc.earlierByLabel(bg, q); ok || err != nil {
		t.Fatalf("a label no set has: %v %v", ok, err)
	}
}

// Looked for everywhere and not found: the step fails as something PSet
// can't do, saying how to point it out, with no find.
func TestAProblemFoundNowhereFails(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Boil the kettle problem")
	if got := e.settle(qs[0]); got != "failed" {
		t.Fatalf("the find ended %s", got)
	}
	d, err := e.svc.Detail(bg, set)
	if err != nil || len(d.Finds) != 0 {
		t.Fatalf("finds %+v, %v", d.Finds, err)
	}
	var kind, entry string
	if err := e.s.DB.QueryRow(`SELECT kind, error FROM incidents ORDER BY rowid DESC LIMIT 1`).Scan(&kind, &entry); err != nil {
		t.Fatal(err)
	}
	if kind != "cant" || !strings.Contains(entry, `"id":"work.not_found"`) || !strings.Contains(entry, "earlier assignments") {
		t.Fatalf("the incident: %s %s", kind, entry)
	}
}

// The textbook this set's other problems were found in is tried first,
// then the others, oldest first.
func TestTheSetsTextbookIsTriedFirst(t *testing.T) {
	e := newFindEnv(t)
	e.write(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES ('m2', 'c1', 'v2', '2')`)
	e.write(`INSERT INTO versions (id, material_id, title, textbook, added_at) VALUES ('v2', 'm2', 'Nilsson', 1, '2')`)
	e.write(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES ('m3', 'c1', 'v3', '3')`)
	e.write(`INSERT INTO versions (id, material_id, title, textbook, added_at) VALUES ('v3', 'm3', 'Notes', 0, '3')`)
	_, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2", "Find the voltage across the resistor R1")
	for _, id := range qs {
		e.settle(id)
	}
	q, err := e.svc.loadQuestion(bg, qs[1])
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.textbooks(bg, q); err != nil || strings.Join(got, " ") != "v1 v2" {
		t.Fatalf("with no finds elsewhere in the set: %v %v", got, err)
	}
	e.write(`UPDATE finds SET version_id = 'v2' WHERE question_id = ?`, qs[0])
	if got, err := e.svc.textbooks(bg, q); err != nil || strings.Join(got, " ") != "v2 v1" {
		t.Fatalf("with the set's other problem found in Nilsson: %v %v", got, err)
	}
}

// The ways a student names an earlier set's problem.
func TestReferencesToAnEarlierSet(t *testing.T) {
	for text, want := range map[string]string{
		"Redo HW 1 #2 with R1 doubled": "1 2",
		"hw3 #4":                       "3 4",
		"Problem set 3, problem 4":     "3 4",
		"problem 4 of homework 3":      "3 4",
		"#4 from HW 3":                 "3 4",
		"question 7 in assignment 2":   "2 7",
		"Find the voltage across R2":   "",
		"Section 3.4, problem 12":      "",
	} {
		got := ""
		if m := setFirst.FindStringSubmatch(text); m != nil {
			got = m[1] + " " + m[2]
		} else if m := setLast.FindStringSubmatch(text); m != nil {
			got = m[2] + " " + m[1]
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// An earlier problem is built on only once it is found: one still being
// found is waited for, one not found is no find to build on.
func TestAnEarlierProblemMustBeFound(t *testing.T) {
	e := newFindEnv(t)
	_, old := e.set("Homework 1", "2026-11-01", "Boil the kettle problem")
	if e.settle(old[0]) != "failed" {
		t.Fatal("the kettle was found")
	}
	if _, ok, err := e.svc.earlier(bg, old[0]); ok || err != nil {
		t.Fatalf("a problem not found was built on: %v %v", ok, err)
	}
	e.write(`UPDATE steps SET state = 'retrying', retry_at = '9999' WHERE subject_id = ?`, old[0])
	if _, ok, err := e.svc.earlier(bg, old[0]); ok || err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Fatalf("a problem still being found: %v %v, want to wait", ok, err)
	}
}

// Only an earlier set's problem is built on, so two sets never point at
// each other.
func TestALaterSetIsNeverEarlier(t *testing.T) {
	e := newFindEnv(t)
	_, older := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	_, newer := e.set("Problem set 2", "2026-11-08", "Find the voltage across the resistor R1")
	e.settle(older[0])
	e.settle(newer[0])
	e.write(`UPDATE questions SET label = '3.12' WHERE id IN (?, ?)`, older[0], newer[0])
	q, err := e.svc.loadQuestion(bg, older[0])
	if err != nil {
		t.Fatal(err)
	}
	if f, ok, err := e.svc.earlierByLabel(bg, q); ok || err != nil {
		t.Fatalf("the older set built on the newer: %+v %v %v", f, ok, err)
	}
	q.text = "HW 2 #1"
	if f, ok, err := e.svc.earlierBySet(bg, q); ok || err != nil {
		t.Fatalf("the older set named the newer: %+v %v %v", f, ok, err)
	}
}

// "HW 3 #1" is the set titled as HW 3, not a newer one where 3 is just a
// number; set 0 is no set.
func TestTheSetNamedIsTheOneTitledSo(t *testing.T) {
	e := newFindEnv(t)
	_, hw3 := e.set("HW 3", "2026-11-01", "Find the voltage across the resistor R2")
	_, _ = e.set("Set 5 (covers Ch. 3)", "2026-11-08", "Find the voltage across the resistor R1")
	_, qs := e.set("HW 6", "2026-11-15", "Find the voltage across the resistor R3")
	for _, id := range []string{hw3[0], qs[0]} {
		e.settle(id)
	}
	q, err := e.svc.loadQuestion(bg, qs[0])
	if err != nil {
		t.Fatal(err)
	}
	q.text = "Redo HW 3 #1"
	if f, ok, err := e.svc.earlierBySet(bg, q); !ok || err != nil || f.earlierID != hw3[0] {
		t.Fatalf("HW 3 #1: %+v %v %v, want %s", f, ok, err, hw3[0])
	}
	q.text = "HW 0 #1"
	if _, ok, err := e.svc.earlierBySet(bg, q); ok || err != nil {
		t.Fatalf("set 0: %v %v", ok, err)
	}
}

// A set's own sheet, shared with the sets read from it, is never an
// earlier sheet; nor is a removed one.
func TestASetsOwnSheetIsNotSearched(t *testing.T) {
	e := newFindEnv(t)
	e.write(`INSERT INTO materials (id, course_id, version_id, textbook_set, added_at) VALUES ('m9', 'c1', 'v9', 1, '4')`)
	e.write(`INSERT INTO versions (id, material_id, added_at) VALUES ('v9', 'm9', '4')`)
	a, _ := e.set("Problem set 1", "2026-11-01")
	b, _ := e.set("Problem set 2", "2026-11-01")
	e.write(`UPDATE sets SET sheet_id = 'm9' WHERE id IN (?, ?)`, a, b)
	q := question{id: "q", setID: b, courseID: "c1", text: "Find the voltage"}
	if f, ok, err := e.svc.inSheets(bg, nil, q); ok || err != nil {
		t.Fatalf("its own sheet was searched: %+v %v %v", f, ok, err)
	}
}

// A find waits while a textbook is still being read in, rather than call
// the problem not there.
func TestAFindWaitsForATextbookBeingRead(t *testing.T) {
	e := newFindEnv(t)
	e.write(`INSERT INTO steps (id, subject_kind, subject_id, name, position, state, retry_at, created_at)
		VALUES ('sv1', 'version', 'v1', 'search', 4, 'retrying', '9999', 'now')`)
	set, _ := e.set("Problem set 1", "2026-11-01")
	q := question{id: "q", setID: set, courseID: "c1", text: "Find the voltage across the resistor R2", find: true}
	if _, ok, err := e.svc.inTextbooks(bg, nil, q); ok || err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Fatalf("with its textbook being read: %v %v, want to wait", ok, err)
	}
}

// A material just added is not known to be a textbook until its numbering is
// read: a problem no textbook places waits for it, unless the student
// shelved it, and one a textbook places does not.
func TestAFindWaitsForAMaterialThatMayBeATextbook(t *testing.T) {
	e := newFindEnv(t)
	set, _ := e.set("Problem set 1", "2026-11-01")
	e.write(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES ('m2', 'c1', 'v2', '2')`)
	e.write(`INSERT INTO versions (id, material_id, title, added_at) VALUES ('v2', 'm2', 'New', '2')`)
	e.write(`INSERT INTO steps (id, subject_kind, subject_id, name, position, state, retry_at, created_at)
		VALUES ('s2', 'version', 'v2', 'contents', 2, 'retrying', '9999', 'now')`)
	q := question{id: "q", setID: set, courseID: "c1", text: "Find the voltage", find: true}
	if err := e.svc.unshelved(bg, q); !runner.IsLater(err) {
		t.Fatalf("with a new material being read: %v, want to wait", err)
	}
	e.write(`UPDATE versions SET textbook = 0 WHERE id = 'v1'`)
	if _, ok, err := e.svc.inTextbooks(bg, nil, q); ok || !runner.IsLater(err) {
		t.Fatalf("with no textbook yet: %v %v, want to wait", ok, err)
	}
	e.write(`UPDATE steps SET name = 'search' WHERE id = 's2'`)
	if err := e.svc.unshelved(bg, q); err != nil {
		t.Fatalf("a material whose numbering is read, only being made searchable, is waited for: %v", err)
	}
	e.write(`UPDATE steps SET name = 'contents' WHERE id = 's2'`)
	e.write(`UPDATE materials SET textbook_set = 1 WHERE id = 'm2'`)
	if err := e.svc.unshelved(bg, q); err != nil {
		t.Fatalf("a material the student shelved is waited for: %v", err)
	}
	e.write(`UPDATE materials SET textbook_set = 0 WHERE id = 'm2'`)
	e.write(`UPDATE versions SET textbook = 1 WHERE id = 'v1'`)
	_, qs := e.set("Problem set 2", "2026-11-02", "Problem 2.4")
	if got := e.settle(qs[0]); got != "done" {
		t.Fatalf("a problem its textbook places ended %s", got)
	}
}

// A textbook whose import failed is looked in as it is: a find never
// waits for good.
func TestAFailedImportIsNotWaitedFor(t *testing.T) {
	e := newFindEnv(t)
	e.write(`INSERT INTO steps (id, subject_kind, subject_id, name, position, state, created_at) VALUES
		('sv0', 'version', 'v1', 'examine', 0, 'failed', 'now'),
		('sv1', 'version', 'v1', 'read_pages', 1, 'waiting', 'now')`)
	if busy, err := e.svc.reading(bg, []string{"v1"}, ""); busy || err != nil {
		t.Fatalf("a failed import: reading %v, %v", busy, err)
	}
	e.write(`UPDATE steps SET state = 'waiting', incident_id = 'i1' WHERE id = 'sv0'`)
	if busy, err := e.svc.reading(bg, []string{"v1"}, ""); busy || err != nil {
		t.Fatalf("an import waiting on the student: reading %v, %v", busy, err)
	}
	// One waiting on the key is: the find would need it too, and "not
	// found" would outlive the key's coming.
	e.write(`INSERT INTO incidents (id, error, kind, born, first_at, last_at, clears) VALUES
		('i2', '{}', 'waiting_on_you', 'step', 'now', 'now', 'key')`)
	e.write(`UPDATE steps SET incident_id = 'i2' WHERE id = 'sv0'`)
	if busy, err := e.svc.reading(bg, []string{"v1"}, ""); !busy || err != nil {
		t.Fatalf("an import waiting on the key: reading %v, %v", busy, err)
	}
	e.write(`UPDATE steps SET state = 'done', incident_id = '' WHERE id = 'sv0'`)
	if busy, err := e.svc.reading(bg, []string{"v1"}, ""); !busy || err != nil {
		t.Fatalf("an import under way: reading %v, %v", busy, err)
	}
}
