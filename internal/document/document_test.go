package document

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

type env struct {
	t *testing.T
	s *store.Store
	*Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	e := &env{t: t, s: s, Service: New(s)}
	e.exec(`INSERT INTO courses (id, name, created_at) VALUES ('c1', 'ECE 210', ?)`, db.Now())
	e.exec(`INSERT INTO sets (id, course_id, title, created_at) VALUES ('s1', 'c1', 'HW 1', ?)`, db.Now())
	e.exec(`INSERT INTO questions (id, set_id, position, text, created_at) VALUES ('q1', 's1', 0, '2.4', ?)`, db.Now())
	e.exec(`INSERT INTO turns (id, course_id, question, created_at) VALUES ('t1', 'c1', 'What is a pole?', ?)`, db.Now())
	return e
}

func (e *env) write(fn func(*sql.Tx) error) {
	e.t.Helper()
	if err := e.s.Write(context.Background(), change.ActorPSet, "", fn); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	e.write(func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err })
}

func (e *env) create(owner change.Resource, id string) string {
	e.t.Helper()
	var doc string
	e.write(func(tx *sql.Tx) (err error) { doc, err = Create(context.Background(), tx, owner, id); return err })
	return doc
}

func (e *env) get(id string) Document {
	e.t.Helper()
	d, err := e.Get(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

func types(bs []doc.Block) string {
	var out []string
	for _, b := range bs {
		out = append(out, doc.TypeOf(b))
	}
	return strings.Join(out, " ")
}

func (e *env) is(id string, state State, blocks string) {
	e.t.Helper()
	if d := e.get(id); d.State != state || types(d.Blocks) != blocks {
		e.t.Fatalf("document is %s with [%s], want %s with [%s]", d.State, types(d.Blocks), state, blocks)
	}
}

// page follows the stream as a page does, and gives each event's type and
// data as they come.
func (e *env) page() func(want string) json.RawMessage {
	srv := httptest.NewServer(http.HandlerFunc(e.s.Handler))
	e.t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	e.t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { cleanup.Close(res.Body) })
	sc := bufio.NewScanner(res.Body)
	// next is the data of the next event of a type, those of other types
	// passed over.
	next := func(want string) json.RawMessage {
		e.t.Helper()
		for sc.Scan() {
			raw, ok := strings.CutPrefix(sc.Text(), "data: ")
			var ev store.Event
			if !ok || json.Unmarshal([]byte(raw), &ev) != nil || ev.Type != want {
				continue
			}
			return ev.Data
		}
		e.t.Fatalf("the stream ended before a %s: %v", want, sc.Err())
		return nil
	}
	next(change.EventOpen)
	return next
}

const (
	hint   = `{"type":"hint","text":"Start from Ohm's law."}` + "\n"
	para   = `{"type":"para","text":"The current is the same in both."}` + "\n"
	answer = `{"type":"answer","label":"","text":"5 V"}` + "\n"
)

// A document fills in block by block: each is sent as it is written, with
// its place, and is on the document as soon as it is whole.
func TestADocumentFillsInAsItIsWritten(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceTurn, "t1")
	e.is(id, StateWriting, "")
	next := e.page()
	w := e.Write(context.Background(), id, doc.Options{Mode: doc.Ask})
	w.Feed(para[:len(para)/2])
	var start change.BlockStart
	if err := json.Unmarshal(next(change.EventBlockStart), &start); err != nil || start != (change.BlockStart{DocumentID: id, Index: 0, Type: "para"}) {
		t.Fatalf("start %+v %v", start, err)
	}
	var text change.BlockText
	if err := json.Unmarshal(next(change.EventBlockText), &text); err != nil || text.DocumentID != id || text.Index != 0 || len(text.Runs) == 0 {
		t.Fatalf("text %+v %v", text, err)
	}
	e.is(id, StateWriting, "")
	w.Feed(para[len(para)/2:] + answer)
	for i, typ := range []string{"para", "answer"} {
		var done change.BlockDone
		if err := json.Unmarshal(next(change.EventBlock), &done); err != nil || done.DocumentID != id || done.Index != i || doc.TypeOf(done.Block) != typ {
			t.Fatalf("block %d: %+v %v", i, done, err)
		}
	}
	if w.Len() != 2 {
		t.Fatalf("%d blocks written, want 2", w.Len())
	}
	e.is(id, StateWriting, "para answer")
	w.Finish()
	if err := w.Done(); err != nil {
		t.Fatal(err)
	}
	e.is(id, StateDone, "para answer")
}

// A line that never becomes a block is sent and kept as its source.
func TestABlockThatCantBeReadIsKeptAsItsSource(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceTurn, "t1")
	next := e.page()
	w := e.Write(context.Background(), id, doc.Options{Mode: doc.Ask})
	w.Feed(`{"type":"para","te`)
	w.Finish()
	next(change.EventBlockFailed)
	if err := w.Stop(); err != nil {
		t.Fatal(err)
	}
	e.is(id, StateStopped, "raw")
	if w.Failed() != 1 {
		t.Fatalf("%d failed, want 1", w.Failed())
	}
}

// A guide written again keeps showing the old one until the new one's
// first block, and keeps it when nothing comes.
func TestAGuideWrittenAgainReplacesTheOldOnceThereIsSomething(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceQuestion, "q1")
	w := e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	w.Feed(hint + para + answer)
	if err := w.Done(); err != nil {
		t.Fatal(err)
	}
	// Asked for again, it is the same document.
	if again := e.create(change.ResourceQuestion, "q1"); again != id {
		t.Fatalf("a second guide %s beside %s", again, id)
	}
	w = e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	if err := w.Stop(); err != nil {
		t.Fatal(err)
	}
	e.is(id, StateDone, "hint para answer")
	w = e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	w.Feed(hint)
	e.is(id, StateWriting, "hint")
	// What a round said before it reached for a tool is not the guide.
	w.Reset()
	e.is(id, StateDone, "hint para answer")
	w.Feed(hint + answer)
	e.is(id, StateWriting, "hint answer")
	if err := w.Done(); err != nil {
		t.Fatal(err)
	}
	e.is(id, StateDone, "hint answer")
}

// A rewrite of a whole guide that PSet died in, at any point, still has the
// old one to go back to: whatever the next run comes to but Done.
func TestARewriteCutShortNeverCostsTheOldGuide(t *testing.T) {
	const cut = `{"type":"hint","text":"Sta`
	first := map[string]func(w *Writer){
		"before a block":            func(*Writer) {},
		"inside its first block":    func(w *Writer) { w.Feed(cut); w.Finish() },
		"after its first block":     func(w *Writer) { w.Feed(hint) },
		"inside its second block":   func(w *Writer) { w.Feed(hint + cut); w.Finish() },
		"after a Reset":             func(w *Writer) { w.Feed(hint); w.Reset() },
		"after a Reset and a block": func(w *Writer) { w.Feed(hint); w.Reset(); w.Feed(para) },
	}
	next := map[string]struct {
		write  func(w *Writer) error
		blocks string
	}{
		"fails at once":        {func(w *Writer) error { return w.Stop() }, "hint para answer"},
		"fails after a block":  {func(w *Writer) error { w.Feed(hint); return w.Stop() }, "hint para answer"},
		"is reset, then fails": {func(w *Writer) error { w.Feed(hint); w.Reset(); return w.Stop() }, "hint para answer"},
		"is done with nothing": {func(w *Writer) error { return w.Done() }, "hint para answer"},
		"dies too, then a third stops": {func(w *Writer) error {
			w.Feed(hint)
			return w.s.Write(context.Background(), w.id, doc.Options{Mode: doc.Guide}).Stop()
		}, "hint para answer"},
		"is whole": {func(w *Writer) error { w.Feed(hint + answer); return w.Done() }, "hint answer"},
	}
	for at, die := range first {
		for then, n := range next {
			t.Run(at+", the next "+then, func(t *testing.T) {
				e := newEnv(t)
				id := e.create(change.ResourceQuestion, "q1")
				w := e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
				w.Feed(hint + para + answer)
				testx.Check(t, w.Done())
				testx.Check(t, e.Set(context.Background(), id, StateDone, w.Blocks(), []int{1}))
				die(e.Write(context.Background(), id, doc.Options{Mode: doc.Guide}))
				testx.Check(t, n.write(e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})))
				e.is(id, StateDone, n.blocks)
				if old := n.blocks == "hint para answer"; old != (len(e.get(id).Corrected) == 1) {
					t.Fatalf("corrected %v", e.get(id).Corrected)
				}
				var previous string
				testx.Check(t, e.s.DB.QueryRow(`SELECT previous FROM documents WHERE id = ?`, id).Scan(&previous))
				if previous != "" {
					t.Fatalf("still keeping %s", previous)
				}
			})
		}
	}
}

// A rewrite that ends with nothing worth keeping leaves the old guide as it
// was, and sends the page nothing of its own; one with a block that could be
// read replaces it.
func TestAnOldGuideStaysUntilThereIsSomethingToReplaceIt(t *testing.T) {
	const cut = `{"type":"hint","text":"Sta`
	for name, c := range map[string]struct {
		write  func(t *testing.T, w *Writer, cancel func())
		state  State
		blocks string
		silent bool
	}{
		"cut inside its first block": {func(_ *testing.T, w *Writer, cancel func()) {
			w.Feed(cut)
			cancel()
			w.Finish()
		}, StateDone, "hint para answer", true},
		"stopped after a first block that can't be read": {func(t *testing.T, w *Writer, _ func()) {
			w.Feed(cut)
			w.Finish()
			testx.Check(t, w.Stop())
		}, StateDone, "hint para answer", true},
		"a hint, then a tool call that fails": {func(t *testing.T, w *Writer, _ func()) {
			w.Feed(hint)
			w.Reset()
			testx.Check(t, w.Stop())
		}, StateDone, "hint para answer", false},
		"done with nothing": {func(t *testing.T, w *Writer, _ func()) {
			testx.Check(t, w.Done())
		}, StateDone, "hint para answer", true},
		"done with only its source": {func(t *testing.T, w *Writer, _ func()) {
			w.Feed(cut)
			w.Finish()
			testx.Check(t, w.Done())
		}, StateDone, "hint para answer", true},
		"a hint, a tool call, then a whole guide": {func(t *testing.T, w *Writer, _ func()) {
			w.Feed(hint)
			w.Reset()
			w.Feed(hint + answer)
			testx.Check(t, w.Done())
		}, StateDone, "hint answer", false},
		"cut inside its second block": {func(_ *testing.T, w *Writer, cancel func()) {
			w.Feed(hint + cut)
			cancel()
			w.Finish()
		}, StateWriting, "hint raw", false},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			id := e.create(change.ResourceQuestion, "q1")
			w := e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
			w.Feed(hint + para + answer)
			testx.Check(t, w.Done())
			testx.Check(t, e.Set(context.Background(), id, StateDone, w.Blocks(), []int{1}))
			testx.Check(t, e.SaveRounds(context.Background(), id, []string{"looked up page 4"}))
			seq := e.get(id).Seq

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c.write(t, e.Write(ctx, id, doc.Options{Mode: doc.Guide}), cancel)
			e.is(id, c.state, c.blocks)
			d := e.get(id)
			if kept := c.blocks == "hint para answer"; kept != (len(d.Corrected) == 1) {
				t.Fatalf("corrected %v", d.Corrected)
			}
			if c.silent && d.Seq != seq {
				t.Fatalf("the document changed, from %d to %d", seq, d.Seq)
			}
		})
	}
}

// What a rewrite says before it has a block to show is not sent: the page
// still shows the old guide. Its rounds outlast a Reset.
func TestARewriteIsSentFromItsFirstWholeBlock(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceQuestion, "q1")
	w := e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	w.Feed(hint + para + answer)
	testx.Check(t, w.Done())
	next := e.page()
	w = e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	w.Feed(hint)
	testx.Check(t, e.SaveRounds(context.Background(), id, []string{"looked up page 4"}))
	w.Reset()
	var rounds []string
	if err := e.Rounds(context.Background(), id, &rounds); err != nil || len(rounds) != 1 {
		t.Fatalf("after a Reset the rounds are %v (%v)", rounds, err)
	}
	w.Feed(para)
	w.Feed(answer)
	// The first block said to be started is the second: the first came whole.
	var at change.BlockStart
	if err := json.Unmarshal(next(change.EventBlockStart), &at); err != nil || at.Index != 1 || at.Type != "answer" {
		t.Fatalf("the first block started is %+v (%v)", at, err)
	}
}

// A rewrite whose first block can't be read is sent from it once the hold
// ends, so the page never shows an old block above a new one.
func TestARewriteIsSentFromWhatWasHeldBack(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceQuestion, "q1")
	w := e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	w.Feed(hint + para + answer)
	testx.Check(t, w.Done())
	next := e.page()
	w = e.Write(context.Background(), id, doc.Options{Mode: doc.Guide})
	w.Feed(`{"type":"callout","text":"No such block."}` + "\n" + para + answer)
	for i, want := range []string{change.EventBlockFailed, change.EventBlock, change.EventBlock} {
		var got change.BlockDone
		if err := json.Unmarshal(next(want), &got); err != nil || got.Index != i {
			t.Fatalf("event %d is %s at %d (%v)", i, want, got.Index, err)
		}
	}
	e.is(id, StateWriting, "raw para answer")
}

// A document that failed before a word of it is stopped, not being written
// for good.
func TestADocumentThatNeverStartedIsStopped(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceQuestion, "q1")
	ctx, cancel := context.WithCancel(context.Background())
	w := e.Write(ctx, id, doc.Options{Mode: doc.Guide})
	cancel() // what ended it doesn't stop the save
	if err := w.Stop(); err != nil {
		t.Fatal(err)
	}
	e.is(id, StateStopped, "")
}

// Finalize puts a missing hint first; none of what it adds is sent as if it
// came last.
func TestAMissingHintIsWrittenInItsPlace(t *testing.T) {
	e := newEnv(t)
	id := e.create(change.ResourceQuestion, "q1")
	w := e.Write(context.Background(), id, doc.Options{Mode: doc.Guide, Model: func(context.Context, string, string) (string, error) {
		return strings.TrimSpace(hint), nil
	}})
	w.Feed(para + answer)
	w.Finalize()
	e.is(id, StateWriting, "para answer")
	if err := w.Done(); err != nil {
		t.Fatal(err)
	}
	e.is(id, StateDone, "hint para answer")
}

// The model's rounds are kept while the document is written, and forgotten
// once it is done.
func TestRoundsAreKeptUntilTheDocumentIsDone(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	id := e.create(change.ResourceQuestion, "q1")
	if err := e.SaveRounds(ctx, id, []string{"searched"}); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := e.Rounds(ctx, id, &got); err != nil || !slices.Equal(got, []string{"searched"}) {
		t.Fatalf("rounds %v %v", got, err)
	}
	if err := e.Set(ctx, id, StateDone, []doc.Block{doc.Block(strings.TrimSpace(hint))}, []int{2, 0}); err != nil {
		t.Fatal(err)
	}
	if err := e.Rounds(ctx, id, &got); err != nil || len(got) != 0 {
		t.Fatalf("rounds after it is done: %v %v", got, err)
	}
	if d := e.get(id); !slices.Equal(d.Corrected, []int{0, 2}) {
		t.Fatalf("corrected %v, want [0 2]", d.Corrected)
	}
}

// A document goes with its owner: hidden while the owner or what holds it
// is removed, back with it.
func TestADocumentIsGoneWhileItsOwnerIs(t *testing.T) {
	e := newEnv(t)
	guide, ans := e.create(change.ResourceQuestion, "q1"), e.create(change.ResourceTurn, "t1")
	e.exec(`UPDATE sets SET removed_at = 'x' WHERE id = 's1'`)
	if _, err := e.Get(context.Background(), guide); !errors.Is(err, errs.Gone) {
		t.Fatalf("a removed set's guide: %v, want Gone", err)
	}
	e.is(ans, StateWriting, "")
	e.exec(`UPDATE sets SET removed_at = '' WHERE id = 's1'`)
	e.is(guide, StateWriting, "")
	if d, ok, err := e.Of(context.Background(), change.ResourceQuestion, "q1"); err != nil || !ok || d.ID != guide {
		t.Fatalf("the question's guide: %+v %v %v", d, ok, err)
	}
	if _, ok, err := e.Of(context.Background(), change.ResourceQuestion, "nope"); err != nil || ok {
		t.Fatalf("a guide of nothing: %v %v", ok, err)
	}
	mux := http.NewServeMux()
	e.Routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/documents/"+guide, nil))
	var d Document
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != http.StatusOK || d.ID != guide || d.OwnerID != "q1" || d.Blocks == nil || d.Corrected == nil {
		t.Fatalf("read %d %s", rec.Code, rec.Body)
	}
}
