package remember

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/agent"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

var bg = context.Background()

type env struct {
	t   *testing.T
	s   *store.Store
	c   *action.Catalog
	svc *Service
}

// setup is a store with two courses, a question asked in the first, and no
// memories.
func setup(t *testing.T) *env {
	t.Helper()
	s, err := store.Open(bg, filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	e := &env{t: t, s: s, c: action.New(s)}
	e.svc = New(s, e.c)
	e.write(`INSERT INTO courses (id, name, created_at) VALUES ('c1', 'ECE 210', ?), ('c2', 'PHYS 211', ?)`, db.Now(), db.Now())
	e.write(`INSERT INTO turns (id, course_id, question, created_at) VALUES ('t1', 'c1', 'Remember I use j', ?)`, db.Now())
	return e
}

func (e *env) write(q string, args ...any) {
	e.t.Helper()
	testx.Check(e.t, e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(q, args...)
		return err
	}))
}

func (e *env) do(id string, in any) (action.Done, error) {
	e.t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.c.Run(bg, id, raw)
}

func (e *env) must(id string, in any) action.Done {
	e.t.Helper()
	d, err := e.do(id, in)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

func (e *env) list(course string) []Memory {
	e.t.Helper()
	ms, err := e.svc.List(bg, course)
	if err != nil {
		e.t.Fatal(err)
	}
	return ms.Memories
}

func (e *env) texts(course string) []string {
	out := []string{}
	for _, m := range e.list(course) {
		out = append(out, m.Text)
	}
	return out
}

func TestTheStudentsOwnMemories(t *testing.T) {
	e := setup(t)
	a := e.must("memory.add", Add{CourseID: "c1", Text: "  Show   units \n\n on every answer "})
	b := e.must("memory.add", Add{CourseID: "c1", Text: "No PSpice"})
	e.must("memory.add", Add{CourseID: "c2", Text: "No PSpice"})
	got := e.list("c1")
	if len(got) != 2 || got[0].ID != b.ID || got[1].Text != "Show units\non every answer" {
		t.Fatalf("the list %+v, want both, newest first, tidied with their line breaks", got)
	}
	if m := got[1]; m.Source != SourceYou || !m.Kept || m.Seq == 0 || m.CourseID != "c1" || m.TurnID != "" {
		t.Fatalf("the student's own %+v", m)
	}
	e.must("memory.edit", Edit{ID: b.ID, Text: "Use Octave"})
	e.must("memory.remove", Remove{ID: a.ID})
	if got := e.texts("c1"); !reflect.DeepEqual(got, []string{"Use Octave"}) {
		t.Fatalf("after an edit and a removal: %q", got)
	}
	if d := e.must("memory.edit", Edit{ID: b.ID, Text: "Use Octave "}); d.Action != "" {
		t.Fatalf("an edit that changes nothing left something to undo: %+v", d)
	}
	if _, err := e.do("memory.edit", Edit{ID: a.ID, Text: "x"}); !errors.Is(err, errs.Gone) {
		t.Fatalf("editing one that is gone: %v", err)
	}
}

func TestAMemorysTextIsChecked(t *testing.T) {
	e := setup(t)
	id := e.must("memory.add", Add{CourseID: "c1", Text: "Use V_0, V_1 for nodal voltages."}).ID
	e.must("memory.add", Add{CourseID: "c1", Text: strings.Repeat("é", maxText)})
	for text, want := range map[string]string{
		" \n ":                               "remember.empty",
		strings.Repeat("x", maxText+1):       "remember.too_long",
		"use v_0, v_1 for NODAL\n voltages ": "remember.duplicate",
	} {
		_, err := e.do("memory.add", Add{CourseID: "c1", Text: text})
		if v := errs.Resolve(err); err == nil || v.ID != want || v.Field != "text" {
			t.Errorf("%.40q: %v, want %s under the text field", text, err, want)
		}
	}
	// Symbols tell two apart.
	e.must("memory.add", Add{CourseID: "c1", Text: "Use C"})
	e.must("memory.add", Add{CourseID: "c1", Text: "Use C++"})
	e.must("memory.add", Add{CourseID: "c1", Text: "Write n"})
	e.must("memory.add", Add{CourseID: "c1", Text: "Write n!"})
	e.must("memory.add", Add{CourseID: "c1", Text: "Round to 3 places"})
	e.must("memory.add", Add{CourseID: "c1", Text: "Round to -3 places"})
	// Its own words over again are no duplicate of itself.
	e.must("memory.edit", Edit{ID: id, Text: "Use V_0, V_1 for nodal voltages"})
	if _, err := e.do("memory.edit", Edit{ID: id, Text: strings.Repeat("É", maxText)}); errs.Resolve(err).ID != "remember.duplicate" {
		t.Errorf("edited into another's words: %v", err)
	}
	// Once removed, the words are free again.
	e.must("memory.remove", Remove{ID: id})
	e.must("memory.add", Add{CourseID: "c1", Text: "Use V_0, V_1 for nodal voltages"})
}

func TestARemovedCourseTakesItsMemories(t *testing.T) {
	e := setup(t)
	id := e.must("memory.add", Add{CourseID: "c1", Text: "No PSpice"}).ID
	e.write(`UPDATE courses SET removed_at = ? WHERE id = 'c1'`, db.Now())
	if _, err := e.svc.List(bg, "c1"); !errors.Is(err, errs.Gone) {
		t.Fatalf("a removed course's list: %v", err)
	}
	for act, in := range map[string]any{
		"memory.add": Add{CourseID: "c1", Text: "x"}, "memory.edit": Edit{ID: id, Text: "x"},
		"memory.keep": Keep{ID: id}, "memory.remove": Remove{ID: id},
		"memory.save": Save{CourseID: "c1", Text: "x"},
	} {
		if _, err := e.do(act, in); !errors.Is(err, errs.Gone) {
			t.Errorf("%s in a removed course: %v", act, err)
		}
	}
	if ps, err := e.svc.Preferences(bg, "c1"); err != nil || len(ps) != 0 {
		t.Fatalf("a removed course's preferences: %q, %v", ps, err)
	}
}

// What Ask saves is New, in the turn that saved it, until it is kept or
// edited; it is followed from the start.
func TestAskSavesAndTheStudentKeeps(t *testing.T) {
	e := setup(t)
	var act string
	n := e.svc.Notebook("c1").ForTurn("t1", func(_ Memory, a string) { act = a })
	kept, out, err := n.Remember(bg, "a version", agent.NewNote{Text: "Use j for the imaginary unit"})
	if err != nil || out != agent.Saved || act == "" {
		t.Fatalf("remembered %+v, %q, %v, undone by %q", kept, out, err, act)
	}
	if m := e.list("c1")[0]; m.Source != SourceAsk || m.Kept || m.TurnID != "t1" {
		t.Fatalf("Ask's save %+v, want it New, from its turn", m)
	}
	if ps, err := e.svc.Preferences(bg, "c1"); err != nil || !reflect.DeepEqual(ps, []string{"Use j for the imaginary unit"}) {
		t.Fatalf("preferences %q, %v: a New one is followed", ps, err)
	}
	e.must("memory.keep", Keep{ID: kept.ID})
	if m := e.list("c1")[0]; !m.Kept || m.Source != SourceAsk {
		t.Fatalf("kept %+v", m)
	}
	if d := e.must("memory.keep", Keep{ID: kept.ID}); d.Action != "" {
		t.Fatal("keeping it twice left something to undo")
	}
	edited, _, err := n.Remember(bg, "", agent.NewNote{Text: "No PSpice"})
	testx.Check(t, err)
	e.must("memory.edit", Edit{ID: edited.ID, Text: "No simulators"})
	if m := e.list("c1")[0]; !m.Kept {
		t.Fatalf("an edited one is still New: %+v", m)
	}
	// The turn cleared, the way back to it goes and the memory stays.
	e.write(`UPDATE turns SET removed_at = ? WHERE id = 't1'`, db.Now())
	if m := e.list("c1")[1]; m.ID != kept.ID || m.TurnID != "" {
		t.Fatalf("its turn cleared: %+v", m)
	}
}

// A correction takes the old words' place, and its Undo brings them back
// whole.
func TestAskCorrectsAndForgets(t *testing.T) {
	e := setup(t)
	id := e.must("memory.add", Add{CourseID: "c1", Text: "Use i for the imaginary unit"}).ID
	before := e.list("c1")
	var act string
	n := e.svc.Notebook("c1").ForTurn("t1", func(_ Memory, a string) { act = a })
	if _, out, err := n.Remember(bg, "", agent.NewNote{Text: "Use j for the imaginary unit", Replaces: "[" + id[:6] + "]"}); err != nil || out != agent.Replaced {
		t.Fatalf("replaced: %q, %v", out, err)
	}
	if ms := e.list("c1"); len(ms) != 1 || ms[0].ID != id || ms[0].Kept || ms[0].Source != SourceAsk || ms[0].Text != "Use j for the imaginary unit" {
		t.Fatalf("corrected: %+v", ms)
	}
	if _, err := e.c.Undo(bg, act, false); err != nil {
		t.Fatal(err)
	}
	after := e.list("c1")
	after[0].Seq = before[0].Seq
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("undone %+v, want %+v", after, before)
	}
	// The same words again are already remembered.
	if m, out, err := n.Remember(bg, "", agent.NewNote{Text: "use I for the imaginary unit."}); err != nil || out != agent.Duplicate || m.ID != id {
		t.Fatalf("said again: %+v, %q, %v", m, out, err)
	}
	if _, _, err := n.Remember(bg, "", agent.NewNote{Text: "x", Replaces: "nope"}); !errors.Is(err, errNone) {
		t.Fatalf("replacing nothing: %v", err)
	}
	// Another course's memory is out of its reach.
	if _, err := e.svc.Notebook("c2").Forget(bg, "", id); !errors.Is(err, errNone) {
		t.Fatalf("forgetting another course's: %v", err)
	}
	if m, err := n.Forget(bg, "", id[:6]); err != nil || m.ID != id || len(e.list("c1")) != 0 {
		t.Fatalf("forgot %+v, %v", m, err)
	}
}

// A correction may change only what duplicates are compared without: case,
// symbols, punctuation.
func TestACorrectionOfOneSymbol(t *testing.T) {
	e := setup(t)
	n := e.svc.Notebook("c1").ForTurn("t1", func(Memory, string) {})
	id := e.must("memory.add", Add{CourseID: "c1", Text: "Call it v"}).ID
	other := e.must("memory.add", Add{CourseID: "c1", Text: "Round to 3 places"}).ID
	e.write(`UPDATE memories SET created_at = CASE id WHEN ? THEN '2026-01-01' ELSE '2026-01-02' END`, id)
	before := e.list("c1")
	m, out, err := n.Remember(bg, "", agent.NewNote{Text: "Call it V", Replaces: id})
	if err != nil || out != agent.Replaced || m.Text != "Call it V" {
		t.Fatalf("v to V: %+v, %q, %v", m, out, err)
	}
	// Now the newest thing known, until it is undone.
	if got := e.texts("c1"); !reflect.DeepEqual(got, []string{"Call it V", "Round to 3 places"}) {
		t.Fatalf("corrected: %q, want it first", got)
	}
	if _, err := e.c.Undo(bg, "", true); err != nil {
		t.Fatal(err)
	}
	after := e.list("c1")
	for i := range after {
		after[i].Seq = before[i].Seq
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("undone %+v, want %+v", after, before)
	}
	// The very same words, or another memory's, change nothing.
	for text, as := range map[string]string{"Call it  v": id, "round to 3 places.": other} {
		if m, out, err := n.Remember(bg, "", agent.NewNote{Text: text, Replaces: id}); err != nil || out != agent.Duplicate || m.ID != as {
			t.Errorf("%q: %+v, %q, %v", text, m, out, err)
		}
	}
	if d := e.must("memory.save", Save{CourseID: "c1", Text: "Call it v", Replaces: id}); d.Action != "" {
		t.Error("a correction that changes nothing left something to undo")
	}
}

// An answer stopped as its save commits still learns what was saved, so the
// row with its Undo is there; one already stopped saves nothing.
func TestASaveIsSeenThrough(t *testing.T) {
	e := setup(t)
	ctx, stop := context.WithCancel(bg)
	defer stop()
	e.c.OnTouched(func(context.Context, ...store.Thing) error { stop(); return nil }) // as it commits
	var did string
	n := e.svc.Notebook("c1").ForTurn("t1", func(_ Memory, a string) { did = a })
	if _, _, err := n.Remember(ctx, "", agent.NewNote{Text: "No PSpice"}); err != nil || did == "" || ctx.Err() == nil {
		t.Fatalf("remembered: %v, undone by %q", err, did)
	}
	if _, _, err := n.Remember(ctx, "", agent.NewNote{Text: "Show units"}); err == nil || len(e.list("c1")) != 1 {
		t.Fatalf("saved after the stop: %v, %q", err, e.texts("c1"))
	}
}

// Ask's save is PSet's to run: the page can't, and it names a question of
// its own course.
func TestOnlyAskRunsItsSave(t *testing.T) {
	e := setup(t)
	mux := http.NewServeMux()
	e.c.Routes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/actions/memory.save", strings.NewReader(`{"courseId":"c1","text":"x"}`)))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "action.unknown") || len(e.list("c1")) != 0 {
		t.Fatalf("the page's own save: %d %s", w.Code, w.Body)
	}
	for _, a := range e.c.Entries() {
		if a.ID == "memory.save" {
			t.Error("memory.save is on the page's list")
		}
	}
	if _, err := e.do("memory.save", Save{CourseID: "c2", TurnID: "t1", Text: "x"}); !errors.Is(err, errs.Gone) {
		t.Fatalf("saved into c2 from c1's question: %v", err)
	}
}

// What the stream says of the student's changes is what the read says: kept
// is a bool, and one brought back carries an empty removedAt.
func TestTheStreamPatchesAMemory(t *testing.T) {
	e := setup(t)
	m, _, err := e.svc.Notebook("c1").Remember(bg, "", agent.NewNote{Text: "No PSpice"})
	testx.Check(t, err)
	last := func(since int64) string {
		t.Helper()
		cs, err := e.s.Since(bg, since, 100)
		testx.Check(t, err)
		if len(cs) != 1 || cs[0].Kind != change.ResourceMemory || cs[0].ID != m.ID || cs[0].CourseID != "c1" {
			t.Fatalf("the stream sent %+v", cs)
		}
		return string(cs[0].After)
	}
	at := e.list("c1")[0].Seq
	kept := e.must("memory.keep", Keep{ID: m.ID})
	if got := last(at); got != `{"kept":true}` {
		t.Fatalf("kept: %s", got)
	}
	removed := e.must("memory.remove", Remove{ID: m.ID})
	if got := last(kept.Seq); !strings.HasPrefix(got, `{"removedAt":"2`) {
		t.Fatalf("removed: %s", got)
	}
	if _, err := e.c.Undo(bg, removed.Action, false); err != nil {
		t.Fatal(err)
	}
	if got := last(removed.Seq); got != `{"removedAt":""}` {
		t.Fatalf("brought back: %s", got)
	}
}

func TestWhatFitsInAPrompt(t *testing.T) {
	long := strings.Repeat("x", 290)
	var ms []Memory
	for range 20 {
		ms = append(ms, Memory{Text: long, Source: SourceAsk})
	}
	ms = append(ms, Memory{Text: "mine", Source: SourceYou})
	got := pick(ms)
	if got[0].Text != "mine" || len(got) != 1+(promptMaxChars-4)/290 {
		t.Fatalf("%d fit, first %q: want the student's own first, then Ask's to the cap", len(got), got[0].Text)
	}
	e := setup(t)
	e.must("memory.add", Add{CourseID: "c1", Text: "Name every node\nas the figure does"})
	if ps, err := e.svc.Preferences(bg, "c1"); err != nil || ps[0] != "Name every node as the figure does" {
		t.Fatalf("in a prompt: %q, %v, want one line", ps, err)
	}
}

func TestTheReadRoute(t *testing.T) {
	e := setup(t)
	mux := http.NewServeMux()
	e.svc.Routes(mux)
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	if code, body := get("/api/courses/c1/memories"); code != http.StatusOK || body != `{"memories":[]}` {
		t.Fatalf("none yet: %d %s", code, body)
	}
	if code, _ := get("/api/courses/nope/memories"); code != http.StatusNotFound {
		t.Fatalf("no such course: %d", code)
	}
}
