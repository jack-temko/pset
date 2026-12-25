package turn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/llm/llmtest"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/pagenum"
	"github.com/jackt/pset/internal/remember"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

var bg = context.Background()

// shelf is the materials as Ask reads them: every version is a book whose
// printed page 1 is PDF page 3, titled by its id.
type shelf struct{}

var pages = []string{"Cover", "Contents", "Eigenvalues. An eigenvalue of T is a scalar λ with Tv = λv.", "Minimal polynomials."}

func (shelf) Books() homework.Library { return shelf{} }
func (shelf) Book(_ context.Context, id string) (homework.Book, error) {
	return homework.Book{ID: id, Title: "Book " + id, PageCount: len(pages), Pages: pagenum.Single(2)}, nil
}
func (shelf) Search(context.Context, string, string, int) ([]int, error)  { return []int{3}, nil }
func (shelf) PageText(_ context.Context, _ string, n int) (string, error) { return pages[n-1], nil }
func (shelf) PageTexts(context.Context, string) ([]string, error)         { return pages, nil }
func (shelf) PageJPEG(context.Context, string, int, int) ([]byte, error) {
	return []byte{0xff, 0xd8}, nil
}
func (shelf) SearchAll(_ context.Context, ids []string, _ string, _ int) ([]material.Hit, error) {
	return []material.Hit{{VersionID: ids[len(ids)-1], Page: 4}}, nil
}

type env struct {
	t     *testing.T
	s     *store.Store
	c     *action.Catalog
	r     *runner.Runner
	svc   *Service
	docs  *document.Service
	mem   *remember.Service
	model *llmtest.Server
	halt  func()
}

// newEnv is a course with one textbook and a question in a set, and Ask over
// a fake model, its runner going.
func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(bg, filepath.Join(dir, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	e := &env{t: t, s: s, c: action.New(s), docs: document.New(s), model: llmtest.New(t)}
	e.mem = remember.New(s, e.c)
	e.r = runner.New(s, runner.Options{
		Key:     func(context.Context) (string, error) { return "test", nil },
		BaseURL: e.model.URL, DataDir: dir,
	})
	e.r.Backoff = []time.Duration{10 * time.Millisecond}
	e.c.OnTouched(e.r.Touched)
	e.svc = New(Config{
		Store: s, Actions: e.c, Runner: e.r, Materials: shelf{}, Documents: e.docs, Memories: e.mem,
		ChatModel: "fake-chat", Name: func(context.Context) string { return "Jack" },
	})
	e.write(`INSERT INTO courses (id, name, created_at) VALUES ('c1', 'ECE 210', '1'), ('c2', 'PHYS 211', '1')`)
	e.material("m1", "v1", true)
	e.write(`INSERT INTO sets (id, course_id, title, created_at) VALUES ('s1', 'c1', 'Set 1', '1')`)
	e.write(`INSERT INTO questions (id, set_id, position, text, label, find, created_at) VALUES ('q1', 's1', 0, '5.A.1', '5.A.1', 1, '1')`)
	e.start()
	return e
}

func (e *env) start() {
	ctx, cancel := context.WithCancel(bg)
	done := make(chan struct{})
	go func() {
		if err := e.r.Run(ctx); err != nil {
			e.t.Error(err)
		}
		close(done)
	}()
	e.halt = func() { cancel(); <-done }
	e.t.Cleanup(e.halt)
}

func (e *env) material(id, version string, textbook bool) {
	e.t.Helper()
	e.write(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES (?, 'c1', ?, ?)`, id, version, db.Now())
	e.write(`INSERT INTO versions (id, material_id, title, textbook, page_count, added_at) VALUES (?, ?, ?, ?, 4, '1')`, version, id, "Book "+version, textbook)
}

func (e *env) write(q string, args ...any) {
	e.t.Helper()
	testx.Check(e.t, e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(q, args...)
		return err
	}))
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	testx.Check(e.t, e.s.DB.QueryRow(q, args...).Scan(&n))
	return n
}

func (e *env) do(id string, in any) (action.Done, error) {
	e.t.Helper()
	raw, err := json.Marshal(in)
	testx.Check(e.t, err)
	return e.c.Run(bg, id, raw)
}

func (e *env) must(id string, in any) action.Done {
	e.t.Helper()
	d, err := e.do(id, in)
	if err != nil {
		e.t.Fatalf("%s: %v", id, err)
	}
	return d
}

func (e *env) ask(question string) string {
	e.t.Helper()
	return e.must("ask.send", Send{CourseID: "c1", Question: question}).ID
}

func (e *env) turn(id string) Turn {
	e.t.Helper()
	t, err := e.svc.Get(bg, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return t
}

// until waits for ok.
func (e *env) until(what string, ok func() bool) {
	e.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); {
		if time.Now().After(deadline) {
			e.t.Fatalf("%s: never", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// settle waits for a turn's answer to end in a state.
func (e *env) settle(id string, want step.State) (Turn, document.Document) {
	e.t.Helper()
	var t Turn
	e.until(fmt.Sprintf("the answer is %s", want), func() bool {
		t = e.turn(id)
		s := t.Steps[0]
		if s.State == step.StateFailed && want != step.StateFailed {
			e.t.Fatalf("the answer failed: %+v", s)
		}
		return s.State == want && s.EndedAt != ""
	})
	return t, e.answer(id)
}

func (e *env) answer(id string) document.Document {
	e.t.Helper()
	d, err := e.docs.Get(bg, e.turn(id).AnswerID)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

// chat is the last request the model had.
func (e *env) chat() llm.ChatRequest {
	e.t.Helper()
	cs := e.model.Chats()
	return cs[len(cs)-1]
}

// words is a message's text, wherever it holds it.
func words(m llm.Message) string {
	out := m.Content.Text()
	for _, p := range m.Content.Parts() {
		out += p.Text
	}
	return out
}

func offered(c llm.ChatRequest) []string {
	var out []string
	for _, t := range c.Tools {
		out = append(out, t.Function.Name)
	}
	return out
}

func call(id, name, args string) llm.ToolCall {
	return llm.ToolCall{ID: id, Type: "function", Function: llm.ToolCallFunc{Name: name, Arguments: args}}
}

const answered = `{"type":"para","text":"An eigenvalue is a scalar \\(\\lambda\\) with \\(Tv = \\lambda v\\) [p. 1]."}
{"type":"para","text":"Hope that helps, Jack."}
`

func TestAQuestionIsAnsweredFromTheCoursesTextbook(t *testing.T) {
	e := newEnv(t)
	e.model.Script(
		llmtest.Reply{Reasoning: "Search first.", ToolCalls: []llm.ToolCall{call("c1", "search_pages", `{"query":"eigenvalue"}`)}},
		llmtest.Reply{Text: `{"type":"para","text":"Let me check."}` + "\n", ToolCalls: []llm.ToolCall{call("c2", "compute", `{"expression":"2+2"}`), call("c3", "view_page", `{"page":1}`)}},
		llmtest.Reply{Text: answered},
	)
	done := e.must("ask.send", Send{CourseID: "c1", Question: " What's an eigenvalue? ", About: &About{QuestionID: "q1", Label: "5.A.1", Text: "Show λ is an eigenvalue."}})
	if done.Action != "" || done.Kind != change.ResourceTurn {
		t.Fatalf("asking gave %+v, want a turn and nothing to undo", done)
	}
	got, d := e.settle(done.ID, step.StateDone)
	// What it did, in order, where it did it; its thinking is not kept.
	want := []ToolUse{
		{Tool: "search", Label: "Searched ‘eigenvalue’ · 1 page"},
		{Tool: "compute", Label: "Computed 2+2 = 4", After: 1},
		{Tool: "read_pages", Label: "Looked at p. 1", After: 1},
	}
	if !reflect.DeepEqual(got.Tools, want) {
		t.Fatalf("tools %+v", got.Tools)
	}
	if got.Question != "What's an eigenvalue?" || got.VersionID != "v1" || got.About.Label != "5.A.1" || got.About.QuestionID != "q1" ||
		got.Images == nil || got.Remembered == nil {
		t.Fatalf("turn %+v", got)
	}
	if d.State != document.StateDone || d.OwnerID != got.ID || len(d.Blocks) != 3 || !strings.Contains(string(d.Blocks[1]), `"cite":3`) {
		t.Fatalf("answer %s %s", d.State, d.Blocks)
	}
	// Every call is the step's, for what it cost.
	if u := got.Steps[0].Usage; u == nil || u.Total.Calls != 3 {
		t.Fatalf("usage %+v", u)
	}
	// One textbook: the old tutor's prompt and tools, nothing added.
	c := e.chat()
	sys := words(c.Messages[0])
	if c.Model != "fake-chat" || !strings.Contains(sys, `The textbook is "Book v1"`) || !strings.Contains(sys, "talking with Jack") || strings.Contains(sys, "other materials") {
		t.Fatalf("asked %s: %s", c.Model, sys)
	}
	if n := offered(c); !reflect.DeepEqual(n, []string{"search_pages", "read_page", "view_page", "compute", "solve_linear", "remember", "forget"}) {
		t.Fatalf("tools offered %v", n)
	}
	if q := words(c.Messages[1]); !strings.Contains(q, `"5.A.1"`) || !strings.Contains(q, "Show λ is an eigenvalue.") {
		t.Fatalf("the question was sent as %q", q)
	}

	// The next one sees this one, its citations on printed pages again.
	e.model.Script(llmtest.Reply{Text: `{"type":"para","text":"Yes."}`})
	e.settle(e.ask("And again?"), step.StateDone)
	m := e.chat().Messages
	if len(m) != 4 || !strings.Contains(words(m[1]), "What's an eigenvalue?") || !strings.Contains(words(m[2]), "[p. 1]") || words(m[3]) != "And again?" {
		t.Fatalf("the conversation sent: %d messages, %q", len(m), words(m[2]))
	}
	ts, err := e.svc.List(bg, "c1")
	if err != nil || len(ts.Turns) != 2 || ts.Turns[0].ID != got.ID {
		t.Fatalf("the conversation %+v, %v, want both, oldest first", ts, err)
	}
	if other, err := e.svc.List(bg, "c2"); err != nil || len(other.Turns) != 0 || other.Turns == nil {
		t.Fatalf("another course's: %+v, %v", other, err)
	}
}

func TestWhatIsSentIsChecked(t *testing.T) {
	e := newEnv(t)
	for name, c := range map[string]struct {
		in        Send
		id, field string // id blank: something it names is gone
	}{
		"blank":                    {Send{CourseID: "c1", Question: "  "}, "ask.empty_question", "question"},
		"long":                     {Send{CourseID: "c1", Question: strings.Repeat("x", 8001)}, "ask.question_too_long", "question"},
		"long selection":           {Send{CourseID: "c1", Question: "x", About: &About{Text: strings.Repeat("x", 40001)}}, "ask.selection_too_long", "about"},
		"long label":               {Send{CourseID: "c1", Question: "x", About: &About{Label: strings.Repeat("λ", maxLabel+1)}}, "ask.selection_too_long", "about"},
		"many pictures":            {Send{CourseID: "c1", Images: make([]string, maxImages+1)}, "turn.too_many_images", "images"},
		"no such course":           {Send{CourseID: "nope", Question: "x"}, "", ""},
		"another course's problem": {Send{CourseID: "c2", Question: "x", About: &About{QuestionID: "q1"}}, "", ""},
		"no such problem":          {Send{CourseID: "c1", Question: "x", About: &About{QuestionID: "nope"}}, "", ""},
		"no such picture":          {Send{CourseID: "c1", Question: "x", Images: []string{"nope"}}, "", ""},
	} {
		_, err := e.do("ask.send", c.in)
		if c.id == "" {
			if !errors.Is(err, errs.Gone) {
				t.Errorf("%s: %v, want it gone", name, err)
			}
			continue
		}
		if v := errs.Resolve(err); err == nil || v.ID != c.id || v.Field != c.field {
			t.Errorf("%s: %v, want %s under %q", name, err, c.id, c.field)
		}
	}
	if n := e.count(`SELECT count(*) FROM turns`) + e.count(`SELECT count(*) FROM documents`) + e.count(`SELECT count(*) FROM steps WHERE subject_kind = 'turn'`); n != 0 {
		t.Fatalf("refused questions left %d rows", n)
	}
}

// slow is an answer of many blocks, a little at a time.
func slow() llmtest.Reply {
	return llmtest.Reply{Text: strings.Repeat(`{"type":"para","text":"Slowly, block by block."}`+"\n", 60), Pause: 15 * time.Millisecond}
}

func TestStopKeepsWhatWasWritten(t *testing.T) {
	e := newEnv(t)
	e.model.Script(slow())
	id := e.ask("Go slowly")
	e.until("two blocks", func() bool { return len(e.answer(id).Blocks) >= 2 })
	// Nothing queues while it answers.
	if _, err := e.do("ask.send", Send{CourseID: "c1", Question: "And?"}); err == nil || errs.Resolve(err).ID != "turn.still_answering" {
		t.Fatalf("a second question: %v", err)
	}
	e.must("ask.stop", Stop{ID: id})
	_, d := e.settle(id, step.StateStopped)
	if d.State != document.StateStopped || len(d.Blocks) < 2 || len(d.Blocks) > 59 || doc.TypeOf(d.Blocks[0]) != doc.TypePara {
		t.Fatalf("stopped: %s, %d blocks", d.State, len(d.Blocks))
	}
	if n := e.count(`SELECT count(*) FROM incidents`); n != 0 {
		t.Fatalf("stopping opened %d incidents", n)
	}
	if again := e.must("ask.stop", Stop{ID: id}); again.Kind != "" {
		t.Fatalf("stopped twice: %+v", again)
	}
	// The next question can go, and sees what was written.
	e.model.Script(llmtest.Reply{Text: answered})
	e.settle(e.ask("Shorter"), step.StateDone)
	if m := e.chat().Messages; len(m) != 4 || !strings.Contains(words(m[2]), "Slowly") {
		t.Fatalf("after a stop the model saw %d messages", len(m))
	}
	// Tried again, the stopped one starts over, and sees only what came
	// before it.
	e.model.Script(llmtest.Reply{Text: `{"type":"para","text":"Whole."}`})
	e.must("ask.retry", Retry{ID: id})
	if _, d := e.settle(id, step.StateDone); d.State != document.StateDone || len(d.Blocks) != 1 {
		t.Fatalf("answered again: %s, %d blocks", d.State, len(d.Blocks))
	}
	if m := e.chat().Messages; len(m) != 2 {
		t.Fatalf("answered again, the model saw %d messages, want the prompt and the question", len(m))
	}
}

func TestAQuestionStoppedBeforeItStarted(t *testing.T) {
	e := newEnv(t)
	e.halt()
	id := e.ask("Hi")
	e.must("ask.stop", Stop{ID: id})
	if _, d := e.settle(id, step.StateStopped); d.State != document.StateStopped || len(d.Blocks) != 0 {
		t.Fatalf("answer %+v", d)
	}
	e.start()
	time.Sleep(50 * time.Millisecond)
	if n := len(e.model.Chats()); n != 0 {
		t.Fatalf("a stopped question made %d calls", n)
	}
}

// A failed answer keeps what it had, says why in an incident of its own, and
// Try again starts it over.
func TestAFailedAnswerIsTriedAgain(t *testing.T) {
	e := newEnv(t)
	e.model.Script(
		llmtest.Reply{Text: `{"type":"para","text":"First."}` + "\n", ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"1+1"}`)}},
		llmtest.Reply{Status: 400, Text: "bad request"},
	)
	id := e.ask("Hi")
	got, d := e.settle(id, step.StateFailed)
	if d.State != document.StateStopped || len(d.Blocks) != 1 || len(got.Tools) != 1 {
		t.Fatalf("failed: %s, %d blocks, tools %+v", d.State, len(d.Blocks), got.Tools)
	}
	var raw, subject, course string
	testx.Check(t, e.s.DB.QueryRow(`SELECT error, subject_id, course_id FROM incidents WHERE id = ?`, got.Steps[0].IncidentID).Scan(&raw, &subject, &course))
	if subject != id || course != "c1" || !strings.Contains(raw, "ask.turn_failed") || !strings.Contains(raw, "model.rejected") {
		t.Fatalf("incident on %s in %s: %s", subject, course, raw)
	}
	e.model.Script(llmtest.Reply{Text: answered})
	e.must("ask.retry", Retry{ID: id})
	if got, d := e.settle(id, step.StateDone); d.State != document.StateDone || len(d.Blocks) != 2 || len(got.Tools) != 0 {
		t.Fatalf("tried again: %s, %d blocks, tools %+v", d.State, len(d.Blocks), got.Tools)
	}
	if again := e.must("ask.retry", Retry{ID: id}); again.Kind != "" {
		t.Fatalf("a finished answer was asked again: %+v", again)
	}
}

// Answering again loses nothing until it has something better: a try that
// fails before its first block leaves the earlier answer, its tools and its
// book as they were.
func TestATryThatFailsKeepsTheEarlierAnswer(t *testing.T) {
	e := newEnv(t)
	first := llmtest.Reply{Text: `{"type":"para","text":"First."}` + "\n", ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"1+1"}`)}}
	e.model.Script(first, llmtest.Reply{Status: 400, Text: "bad request"})
	id := e.ask("Hi")
	before, was := e.settle(id, step.StateFailed)
	same := func(when string) {
		t.Helper()
		got, d := e.settle(id, step.StateFailed)
		if d.State != document.StateStopped || !reflect.DeepEqual(d.Blocks, was.Blocks) || !reflect.DeepEqual(got.Tools, before.Tools) || got.VersionID != before.VersionID {
			t.Fatalf("%s: %s, blocks %s, tools %+v, want what it had", when, d.State, d.Blocks, got.Tools)
		}
	}
	// Another book is the course's now; it fails at once, then after a tool.
	e.material("m0", "v0", true)
	e.write(`UPDATE materials SET removed_at = ? WHERE id = 'm1'`, db.Now())
	e.model.Script(llmtest.Reply{Status: 400, Text: "bad request"})
	e.must("ask.retry", Retry{ID: id})
	e.until("it failed again", func() bool { return e.count(`SELECT count(*) FROM incidents`) == 2 })
	same("failed at once")
	e.model.Script(llmtest.Reply{ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"2+2"}`)}}, llmtest.Reply{Status: 400, Text: "bad request"})
	e.must("ask.retry", Retry{ID: id})
	e.until("it failed a third time", func() bool { return e.count(`SELECT count(*) FROM incidents`) == 3 })
	same("failed after a tool")
	// Cut in its first block, all it has is a fragment.
	e.model.Script(llmtest.Reply{Text: `{"type":"para","text":"Half a sen`})
	e.must("ask.retry", Retry{ID: id})
	e.until("it failed a fourth time", func() bool { return e.count(`SELECT count(*) FROM incidents`) == 4 })
	same("cut mid-block")
	// One that writes replaces all three.
	e.model.Script(llmtest.Reply{ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"3+3"}`)}}, llmtest.Reply{Text: answered})
	e.must("ask.retry", Retry{ID: id})
	got, d := e.settle(id, step.StateDone)
	if len(d.Blocks) != 2 || len(got.Tools) != 1 || got.Tools[0].Label != "Computed 3+3 = 6" || got.VersionID != "v0" {
		t.Fatalf("answered again: %d blocks, tools %+v, book %s", len(d.Blocks), got.Tools, got.VersionID)
	}
}

// The runner's own tries keep it too: the provider dropping every try of a
// retry leaves what was there.
func TestAutomaticTriesKeepWhatWasWritten(t *testing.T) {
	e := newEnv(t)
	e.model.Script(llmtest.Reply{Text: `{"type":"para","text":"First."}` + "\n", ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"1+1"}`)}})
	e.model.Fallback(func(llm.ChatRequest) llmtest.Reply { return llmtest.Reply{Reasoning: "Hm.", Cut: true} })
	id := e.ask("Hi")
	e.settle(id, step.StateFailed)
	e.must("ask.retry", Retry{ID: id})
	e.until("its tries run out", func() bool { return e.count(`SELECT count(*) FROM incidents`) == 2 })
	if got, d := e.settle(id, step.StateFailed); got.Steps[0].Attempts != runner.Tries || d.State != document.StateStopped || len(d.Blocks) != 1 || len(got.Tools) != 1 {
		t.Fatalf("after %d tries: %s, %d blocks, tools %+v", got.Steps[0].Attempts, d.State, len(d.Blocks), got.Tools)
	}
}

// What an answer has paid for is not bought again by itself: the runner's
// tries are the only ones, and there are none once a round is finished or
// some of the answer came. Each case is every call it makes, with the runner
// looking every few milliseconds whether the provider is back.
func TestNothingPaidForIsBoughtAgain(t *testing.T) {
	cut := llmtest.Reply{Reasoning: "Hm.", Cut: true}
	tool := llmtest.Reply{ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"1+1"}`)}}
	block := llmtest.Reply{Text: `{"type":"para","text":"First."}` + "\n", CutText: true}
	for name, c := range map[string]struct {
		script []llmtest.Reply
		then   llmtest.Reply
		calls  int
		blocks int
	}{
		"cut before anything":             {nil, cut, runner.Tries, 0},
		"a tool round, then cut":          {[]llmtest.Reply{tool}, cut, 2, 0},
		"two tool rounds, then cut":       {[]llmtest.Reply{tool, tool}, cut, 3, 0},
		"cut after a block":               {nil, block, 1, 1},
		"cut in its first block":          {nil, llmtest.Reply{Text: `{"type":"para","text":"Fir`, CutText: true}, 1, 0},
		"a tool round, a block, then cut": {[]llmtest.Reply{tool}, block, 2, 1},
		"only thought, then cut":          {[]llmtest.Reply{{Reasoning: "Hm."}}, cut, 2, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.halt()
			e.r.Probe = 5 * time.Millisecond
			e.start()
			e.model.Script(c.script...)
			e.model.Fallback(func(llm.ChatRequest) llmtest.Reply { return c.then })
			id := e.ask("Hi")
			got, d := e.settle(id, step.StateFailed)
			time.Sleep(60 * time.Millisecond)
			if n := len(e.model.Chats()); n != c.calls {
				t.Errorf("%d calls, want %d", n, c.calls)
			}
			if readable(d) != c.blocks || d.State != document.StateStopped || got.Steps[0].IncidentID == "" {
				t.Errorf("%s with %s, incident %q", d.State, d.Blocks, got.Steps[0].IncidentID)
			}
			// Asked again, it goes.
			e.model.Script(llmtest.Reply{Text: answered})
			e.must("ask.retry", Retry{ID: id})
			e.settle(id, step.StateDone)
		})
	}
}

// readable is how many of a document's blocks are more than a kept fragment.
func readable(d document.Document) int {
	n := 0
	for _, b := range d.Blocks {
		if doc.TypeOf(b) == "para" {
			n++
		}
	}
	return n
}

// Out of credit after a tool round, it waits as any answer does; the credit
// back, it is stopped rather than paid for again, until Answer again. Asked
// while it waits, it goes at once.
func TestCreditGoneAfterSpendingIsNotSpentAgain(t *testing.T) {
	broke := []llmtest.Reply{
		{ToolCalls: []llm.ToolCall{call("c1", "compute", `{"expression":"1+1"}`)}},
		{Status: 402, Text: `{"error":{"message":"insufficient credits"}}`},
	}
	for name, back := range map[string]func(e *env, id string){
		"credit is back": func(e *env, id string) {
			testx.Check(e.t, e.r.Holds(bg, "credit"))
			if _, d := e.settle(id, step.StateStopped); d.State != document.StateStopped {
				e.t.Errorf("its answer is %s", d.State)
			}
			time.Sleep(30 * time.Millisecond)
			if n := len(e.model.Chats()); n != 2 {
				e.t.Errorf("%d calls once credit is back, want 2", n)
			}
		},
		"asked while it waits": func(*env, string) {},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.halt()
			e.r.Probe = 5 * time.Millisecond
			e.start()
			e.model.Script(broke...)
			id := e.ask("Hi")
			e.until("it waits on credit", func() bool {
				s := e.turn(id).Steps[0]
				return s.State == step.StateWaiting && s.IncidentID != ""
			})
			time.Sleep(60 * time.Millisecond)
			if n := len(e.model.Chats()); n != 2 {
				t.Fatalf("%d calls while it waits, want 2", n)
			}
			back(e, id)
			e.model.Script(llmtest.Reply{Text: answered})
			e.must("ask.retry", Retry{ID: id})
			e.settle(id, step.StateDone)
			if n := len(e.model.Chats()); n != 3 {
				t.Errorf("%d calls, want 3", n)
			}
		})
	}
}

// Stopped, and PSet closed before the run had ended (a crash): the answer
// is stopped after a restart, not being written for good.
func TestAStopACrashCutShortIsSettledAtStart(t *testing.T) {
	e := newEnv(t)
	e.halt()
	id := e.ask("Hi")
	e.write(`UPDATE steps SET state = 'stopped', ended_at = '' WHERE subject_id = ?`, id)
	// Its run is still ending: neither done nor to be asked again yet.
	if _, err := e.do("ask.retry", Retry{ID: id}); err == nil || errs.Resolve(err).ID != "turn.still_answering" {
		t.Fatalf("answered again while it was still stopping: %v", err)
	}
	e.start()
	if _, d := e.settle(id, step.StateStopped); d.State != document.StateStopped {
		t.Fatalf("after a restart the answer is %s", d.State)
	}
}

// Out of credit, a question waits, and is answered once there is some; with
// no key, asking is refused before it is tried.
func TestAQuestionWaitsForCredit(t *testing.T) {
	e := newEnv(t)
	e.model.Script(llmtest.Reply{Status: 402, Text: `{"error":{"message":"insufficient credits"}}`}, llmtest.Reply{Text: answered})
	id := e.ask("Hi")
	e.until("it waits on credit", func() bool {
		s := e.turn(id).Steps[0]
		return s.State == step.StateWaiting && s.IncidentID != ""
	})
	testx.Check(t, e.r.Holds(bg, "credit"))
	e.settle(id, step.StateDone)
	testx.Check(t, e.r.Lacks(bg, "key", llm.KeyMissing.New(), ""))
	for act, in := range map[string]any{"ask.send": Send{CourseID: "c1", Question: "x"}, "ask.retry": Retry{ID: id}} {
		if _, err := e.do(act, in); err == nil || errs.Resolve(err).ID != "action.blocked" {
			t.Errorf("%s with no key: %v", act, err)
		}
	}
}

// An answer the runner will only try later, to see whether the provider is
// back, is in nobody's way: the next question goes, and Stop ends it.
func TestAnAnswerSpacedOutIsNotInTheWay(t *testing.T) {
	e := newEnv(t)
	e.halt()
	id := e.ask("Hi")
	e.write(`UPDATE steps SET state = 'retrying', probes = 2, retry_at = ?, ended_at = '1' WHERE subject_id = ?`, db.At(time.Now().Add(time.Hour)), id)
	e.start()
	e.model.Script(llmtest.Reply{Text: answered})
	e.settle(e.ask("And this?"), step.StateDone)
	// Asked for by hand, it runs at once, not at its hour.
	e.model.Script(llmtest.Reply{Text: answered})
	e.must("ask.retry", Retry{ID: id})
	e.settle(id, step.StateDone)
	// Due, it is in the way, however often it was tried.
	e.halt()
	e.write(`UPDATE steps SET state = 'retrying', probes = 2, retry_at = ? WHERE subject_id = ?`, db.Now(), id)
	if _, err := e.do("ask.send", Send{CourseID: "c1", Question: "x"}); err == nil || errs.Resolve(err).ID != "turn.still_answering" {
		t.Fatalf("asked while an answer was due: %v", err)
	}
	e.write(`UPDATE steps SET retry_at = ? WHERE subject_id = ?`, db.At(time.Now().Add(time.Hour)), id)
	e.write(`UPDATE documents SET state = 'writing' WHERE owner_id = ?`, id)
	e.start()
	e.must("ask.stop", Stop{ID: id})
	if _, d := e.settle(id, step.StateStopped); d.State != document.StateStopped {
		t.Fatalf("stopped while it waited: the answer is %s", d.State)
	}
	e.model.Script(llmtest.Reply{Text: answered})
	e.must("ask.retry", Retry{ID: id})
	e.settle(id, step.StateDone)
}

// PSet closing part way is no stop: the answer is written again, whole.
func TestAnAnswerCutShortByARestartIsWrittenAgain(t *testing.T) {
	e := newEnv(t)
	e.model.Script(slow(), llmtest.Reply{Text: answered})
	id := e.ask("Hi")
	e.until("a block", func() bool { return len(e.answer(id).Blocks) >= 1 })
	e.halt()
	if s, d := e.turn(id).Steps[0], e.answer(id); s.State != step.StateWaiting || d.State != document.StateWriting {
		t.Fatalf("closed: step %s, answer %s", s.State, d.State)
	}
	e.start()
	if _, d := e.settle(id, step.StateDone); d.State != document.StateDone || len(d.Blocks) != 2 {
		t.Fatalf("written again: %s, %d blocks", d.State, len(d.Blocks))
	}
}

// Clear hides the whole conversation, the answer being written included, and
// Undo brings it all back.
func TestClearAndUndo(t *testing.T) {
	e := newEnv(t)
	e.model.Script(llmtest.Reply{Text: answered}, slow())
	first := e.ask("One")
	e.settle(first, step.StateDone)
	second := e.ask("Two")
	e.until("a block", func() bool { return len(e.answer(second).Blocks) >= 1 })
	done := e.must("ask.clear", Clear{CourseID: "c1"})
	if ts, err := e.svc.List(bg, "c1"); err != nil || len(ts.Turns) != 0 {
		t.Fatalf("cleared: %+v, %v", ts, err)
	}
	if _, err := e.svc.Get(bg, first); !errors.Is(err, errs.Gone) {
		t.Fatalf("a cleared question: %v", err)
	}
	if again := e.must("ask.clear", Clear{CourseID: "c1"}); again.Action != "" {
		t.Fatal("clearing nothing left something to undo")
	}
	e.until("the answer pauses", func() bool {
		return e.count(`SELECT count(*) FROM steps WHERE subject_id = ? AND state = 'waiting'`, second) == 1
	})
	// A new question starts afresh: nothing of what was cleared.
	e.model.Script(llmtest.Reply{Text: answered})
	e.settle(e.ask("Three"), step.StateDone)
	if m := e.chat().Messages; len(m) != 2 {
		t.Fatalf("after Clear the model saw %d messages", len(m))
	}
	e.model.Script(llmtest.Reply{Text: answered})
	u, err := e.c.Undo(bg, done.Action, false)
	if err != nil || u.Said != "Brought back ECE 210's conversation." {
		t.Fatalf("undo: %+v, %v", u, err)
	}
	e.settle(second, step.StateDone)
	if ts, err := e.svc.List(bg, "c1"); err != nil || len(ts.Turns) != 3 {
		t.Fatalf("brought back: %+v, %v", ts, err)
	}
}

func TestAskRemembersAndUndoTakesItBack(t *testing.T) {
	e := newEnv(t)
	e.must("memory.add", remember.Add{CourseID: "c1", Text: "Show units"})
	e.model.Script(
		llmtest.Reply{ToolCalls: []llm.ToolCall{call("c1", "remember", `{"text":"Use j for the imaginary unit"}`)}},
		llmtest.Reply{Text: answered},
	)
	id := e.ask("Remember I use j")
	got, _ := e.settle(id, step.StateDone)
	if len(got.Remembered) != 1 || got.Remembered[0].Text != "Use j for the imaginary unit" || got.Remembered[0].Action == "" ||
		len(got.Tools) != 1 || got.Tools[0].Tool != "remember" {
		t.Fatalf("remembered %+v, tools %+v", got.Remembered, got.Tools)
	}
	// The next round already follows it, beside the student's own.
	if sys := words(e.chat().Messages[0]); !strings.Contains(sys, "Show units") || !strings.Contains(sys, "Use j for the imaginary unit") {
		t.Fatalf("the prompt's memories: %s", sys)
	}
	ms, err := e.mem.List(bg, "c1")
	if err != nil || len(ms.Memories) != 2 || ms.Memories[0].TurnID != id || ms.Memories[0].Kept {
		t.Fatalf("memories %+v, %v", ms, err)
	}
	if _, err := e.c.Undo(bg, got.Remembered[0].Action, false); err != nil {
		t.Fatal(err)
	}
	if ps, err := e.mem.Preferences(bg, "c1"); err != nil || !reflect.DeepEqual(ps, []string{"Show units"}) {
		t.Fatalf("after Undo: %q, %v", ps, err)
	}
}

// What Ask forgot is a row too, whose Undo brings it back.
func TestAskForgetsAndUndoBringsItBack(t *testing.T) {
	e := newEnv(t)
	m := e.must("memory.add", remember.Add{CourseID: "c1", Text: "Show units"})
	e.model.Script(
		llmtest.Reply{ToolCalls: []llm.ToolCall{call("c1", "forget", `{"id":"`+m.ID[:6]+`"}`)}},
		llmtest.Reply{Text: answered},
	)
	got, _ := e.settle(e.ask("Forget the units thing"), step.StateDone)
	if len(got.Remembered) != 1 || !got.Remembered[0].Forgotten || got.Remembered[0].Text != "Show units" || got.Remembered[0].MemoryID != m.ID {
		t.Fatalf("rows %+v", got.Remembered)
	}
	if _, err := e.c.Undo(bg, got.Remembered[0].Action, false); err != nil {
		t.Fatal(err)
	}
	if ps, err := e.mem.Preferences(bg, "c1"); err != nil || !reflect.DeepEqual(ps, []string{"Show units"}) {
		t.Fatalf("after Undo: %q, %v", ps, err)
	}
}

// With more than one material, the question's own textbook is the book, a
// follow-up stays on it, and the others are reached by two tools more.
func TestACourseOfSeveralMaterials(t *testing.T) {
	e := newEnv(t)
	e.material("m2", "v2", true)
	e.material("m3", "slides", false)
	e.write(`INSERT INTO finds (id, question_id, version_id, page) VALUES ('f1', 'q1', 'v2', 3)`)
	e.model.Script(
		llmtest.Reply{ToolCalls: []llm.ToolCall{call("c1", "search_materials", `{"query":"polynomial"}`), call("c2", "read_material", `{"material":"m2","page":1,"to":9}`),
			call("c3", "read_material", `{"material":"m9","page":1}`)}},
		llmtest.Reply{Text: answered},
	)
	id := e.must("ask.send", Send{CourseID: "c1", Question: "Why?", About: &About{QuestionID: "q1", Label: "5.A.1", Text: "x"}}).ID
	got, _ := e.settle(id, step.StateDone)
	if got.VersionID != "v2" {
		t.Fatalf("answered from %s, want the textbook its problem was found in", got.VersionID)
	}
	want := []ToolUse{{Tool: "search", Label: "Searched the course for ‘polynomial’ · 1 page"}, {Tool: "read_pages", Label: "Read Book slides, p. 1–3"}}
	if !reflect.DeepEqual(got.Tools, want) {
		t.Fatalf("tools %+v", got.Tools)
	}
	c := e.chat()
	if sys := words(c.Messages[0]); !strings.Contains(sys, `The textbook is "Book v2"`) || !strings.Contains(sys, `m1: "Book v1", 4 pages`) || !strings.Contains(sys, `m2: "Book slides"`) {
		t.Fatalf("the prompt: %s", sys)
	}
	var said []string
	for _, m := range c.Messages {
		if m.Role == "tool" {
			said = append(said, words(m))
		}
	}
	if len(said) != 3 || !strings.Contains(said[0], `m2, "Book slides", p. 2`) || !strings.Contains(said[0], "Minimal polynomials") ||
		!strings.Contains(said[1], "p. 1:\nEigenvalues") || !strings.Contains(said[1], `p. 3: "Book slides" has no such page`) || !strings.Contains(said[2], "no material called m9") {
		t.Fatalf("the tools said %q", said)
	}
	e.model.Script(llmtest.Reply{Text: answered})
	if next, _ := e.settle(e.ask("Go on"), step.StateDone); next.VersionID != "v2" {
		t.Fatalf("a follow-up moved to %s", next.VersionID)
	}
}

func TestACourseWithNothingToRead(t *testing.T) {
	e := newEnv(t)
	e.model.Script(llmtest.Reply{Text: `{"type":"para","text":"In general, yes."}`})
	id := e.must("ask.send", Send{CourseID: "c2", Question: "Is light fast?"}).ID
	got, d := e.settle(id, step.StateDone)
	if got.VersionID != "" || len(d.Blocks) != 1 {
		t.Fatalf("turn %+v, %d blocks", got, len(d.Blocks))
	}
	if sys := words(e.chat().Messages[0]); !strings.Contains(sys, "no textbook or other material yet") {
		t.Fatalf("the prompt: %s", sys)
	}
}

// Courses are answered side by side; one course, one at a time, even when
// Undo brings back a question while another is being answered.
func TestOneAnswerAtATimeInACourse(t *testing.T) {
	e := newEnv(t)
	if !e.svc.claim("c1", "a") || e.svc.claim("c1", "b") || !e.svc.claim("c2", "c") {
		t.Fatal("claims: want one a course")
	}
	e.model.Script(llmtest.Reply{Text: answered})
	id := e.ask("Hi")
	e.until("it waits its turn", func() bool { return e.turn(id).Steps[0].State == step.StateRetrying })
	e.svc.release("c1")
	e.settle(id, step.StateDone)
}
