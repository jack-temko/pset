package material

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/execx"
	"github.com/jackt/pset/internal/library"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/llm/llmtest"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

var bg = context.Background()

func needPoppler(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"pdfinfo", "pdftotext", "pdftohtml", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("poppler not installed")
		}
	}
}

// env is a store with one course, c1, the catalog and runner over it, a
// fake model and embedder, and a fake OCR the test can steer.
type env struct {
	t       *testing.T
	s       *store.Store
	c       *action.Catalog
	r       *runner.Runner
	svc     *Service
	model   *llmtest.Server
	mu      sync.Mutex
	ocr     func(ctx context.Context, page int) (string, error)
	ocrRuns map[int]int
	stop    func()
}

func newEnv(t *testing.T) *env {
	t.Helper()
	needPoppler(t)
	dir := t.TempDir()
	s, err := store.Open(bg, filepath.Join(dir, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	if err := s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO courses (id, name, created_at) VALUES ('c1', 'ECE 210', ?)`, db.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, s: s, model: llmtest.New(t), ocrRuns: map[int]int{}}
	// Naming and the contents read nothing unless a test says otherwise.
	e.model.Fallback(func(llm.ChatRequest) llmtest.Reply { return llmtest.Reply{Text: "{}"} })
	e.ocr = func(_ context.Context, page int) (string, error) {
		return fmt.Sprintf("Recognized text of page %d about eigenvalues and kettles.\n%d", page, page), nil
	}
	tools := library.LiveTools()
	tools.OCR = func(ctx context.Context, _ string, page int) (string, error) {
		e.mu.Lock()
		fn := e.ocr
		e.ocrRuns[page]++
		e.mu.Unlock()
		return fn(ctx, page)
	}
	e.c = action.New(s)
	e.r = runner.New(s, runner.Options{
		Key:     func(context.Context) (string, error) { return "test", nil },
		BaseURL: e.model.URL, DataDir: dir,
	})
	e.r.Backoff = []time.Duration{10 * time.Millisecond}
	embed := llm.New("", "", e.model.URL, "fake-embed")
	e.svc = New(Config{
		Store: s, Actions: e.c, Runner: e.r, DataDir: dir, Tools: tools,
		ChatModel: "fake-chat", Embed: embed.Embed, EmbedModel: "fake-embed",
	})
	return e
}

func (e *env) setOCR(fn func(context.Context, int) (string, error)) {
	e.mu.Lock()
	e.ocr = fn
	e.mu.Unlock()
}

// start runs the runner until the returned stop, which waits for it.
func (e *env) start() {
	ctx, cancel := context.WithCancel(bg)
	done := make(chan struct{})
	go func() {
		if err := e.r.Run(ctx); err != nil {
			e.t.Error(err)
		}
		close(done)
	}()
	var once sync.Once
	e.stop = func() { once.Do(func() { cancel(); <-done }) }
	e.t.Cleanup(e.stop)
}

// add stages a sample PDF and adds it to c1, returning the material's id.
func (e *env) add(sample string) string {
	e.t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "testdata", sample))
	if err != nil {
		e.t.Fatal(err)
	}
	defer cleanup.Close(f)
	up, err := e.svc.Stage(f, sample)
	if err != nil {
		e.t.Fatal(err)
	}
	in, err := json.Marshal(Add{CourseID: "c1", UploadID: up.ID})
	if err != nil {
		e.t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.add", in)
	if err != nil {
		e.t.Fatal(err)
	}
	return done.ID
}

// wait polls until the material's step is in state.
func (e *env) wait(id string, name step.Name, state step.State) step.Step {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		steps, err := e.r.Steps(bg, change.ResourceVersion, e.vid(id))
		if err != nil {
			e.t.Fatal(err)
		}
		for _, st := range steps {
			if st.Name == name {
				if st.State == state {
					return st
				}
				if time.Now().After(deadline) {
					e.t.Fatalf("%s is %s, want %s", name, st.State, state)
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// vid is a material's current version.
func (e *env) vid(id string) string {
	e.t.Helper()
	var v string
	if err := e.s.DB.QueryRow(`SELECT version_id FROM materials WHERE id = ?`, id).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

// write runs one statement as PSet, as a step would.
func (e *env) write(q string, args ...any) {
	e.t.Helper()
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(q, args...)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.s.DB.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// A digital PDF is read in by its five steps: its title from its metadata,
// its pages from its text layer, contents, numbering, and search over its
// words and vectors.
func TestADigitalMaterialIsReadIn(t *testing.T) {
	e := newEnv(t)
	e.start()
	id := e.add("sample-digital.pdf")
	e.wait(id, step.NameSearch, step.StateDone)
	m, err := e.svc.Get(bg, id)
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Foundations of Brontolithics" || m.PageCount != 6 || m.Aspect <= 0 || m.Progress != nil || len(m.Steps) != 5 {
		t.Fatalf("material %+v", m)
	}
	for _, st := range m.Steps {
		if st.State != step.StateDone {
			t.Fatalf("step %s is %s", st.Name, st.State)
		}
	}
	if n := e.count(`SELECT count(*) FROM pages WHERE version_id = ?`, e.vid(id)); n != 6 {
		t.Fatalf("%d pages stored", n)
	}
	c, err := e.svc.Contents(bg, id)
	if err != nil || len(c.Entries) == 0 {
		t.Fatalf("contents %+v (%v)", c, err)
	}
	if n := e.count(`SELECT count(*) FROM embeddings WHERE version_id = ?`, e.vid(id)); n == 0 {
		t.Fatal("no page was given a vector")
	}
	hits, err := e.svc.Search(bg, e.vid(id), "kettle array", 3)
	if err != nil || len(hits) == 0 {
		t.Fatalf("search %v (%v)", hits, err)
	}
	// Among several versions, each hit says whose page it is.
	all, err := e.svc.SearchAll(bg, []string{"another", e.vid(id)}, "kettle array", 3)
	if err != nil || len(all) != len(hits) || all[0] != (Hit{e.vid(id), hits[0]}) {
		t.Fatalf("search among versions %v (%v), want the pages of %v", all, err, hits)
	}
	img, err := e.svc.PageImage(bg, e.vid(id), 1, 600)
	if err != nil || len(img) < 100 {
		t.Fatalf("page image: %d bytes (%v)", len(img), err)
	}
	if _, err := e.svc.PageImage(bg, e.vid(id), 7, 600); !errors.Is(err, errs.Gone) {
		t.Fatalf("a page past the end: %v", err)
	}
	if e.ocrCount() != 0 {
		t.Fatal("a digital material was sent to OCR")
	}
}

func (e *env) ocrCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, c := range e.ocrRuns {
		n += c
	}
	return n
}

// A scan's pages are recognized one by one.
func TestAScanIsRecognizedPageByPage(t *testing.T) {
	e := newEnv(t)
	e.start()
	id := e.add("sample-scanned.pdf")
	e.wait(id, step.NameSearch, step.StateDone)
	m, err := e.svc.Get(bg, id)
	if err != nil {
		t.Fatal(err)
	}
	if e.ocrCount() != m.PageCount || e.count(`SELECT pages_read FROM versions WHERE id = ?`, e.vid(id)) != m.PageCount {
		t.Fatalf("%d pages recognized of %d", e.ocrCount(), m.PageCount)
	}
	if text, err := e.svc.PageText(bg, e.vid(id), 2); err != nil || text == "" {
		t.Fatalf("page 2's text %q (%v)", text, err)
	}
}

// A scan's pages are read several at once, as many as there are workers and
// no more, and every page is kept.
func TestAScanIsReadSeveralPagesAtOnce(t *testing.T) {
	e := newEnv(t)
	e.svc.c.OCRWorkers = 3
	var mu sync.Mutex
	var now, most int
	e.setOCR(func(_ context.Context, page int) (string, error) {
		mu.Lock()
		now++
		most = max(most, now)
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		now--
		mu.Unlock()
		return fmt.Sprintf("page %d text", page), nil
	})
	e.start()
	id := e.add("sample-scanned.pdf")
	e.wait(id, step.NameReadPages, step.StateDone)
	mu.Lock()
	got := most
	mu.Unlock()
	if got != 3 {
		t.Fatalf("at most %d pages were read at once, want 3", got)
	}
	if n := e.count(`SELECT count(*) FROM pages WHERE version_id = ? AND status = 'text'`, e.vid(id)); n != 6 {
		t.Fatalf("%d of 6 pages kept", n)
	}
}

// Killed while it reads a scan, it resumes where it stopped on the next
// start: the pages already read are not read again.
func TestReadingAScanResumesAfterAKill(t *testing.T) {
	e := newEnv(t)
	entered := make(chan struct{})
	var once sync.Once
	e.setOCR(func(ctx context.Context, page int) (string, error) {
		if page == 3 {
			once.Do(func() { close(entered) })
			<-ctx.Done() // until killed, as tesseract is
			return "", ctx.Err()
		}
		return fmt.Sprintf("page %d text", page), nil
	})
	e.start()
	id := e.add("sample-scanned.pdf")
	<-entered
	// Killed while it reads page 3: the step goes back to waiting.
	e.stop()
	e.waitState(id, step.NameReadPages, step.StateWaiting)

	e.setOCR(func(_ context.Context, page int) (string, error) { return fmt.Sprintf("page %d text", page), nil })
	e.r = runner.New(e.s, runner.Options{
		Key:     func(context.Context) (string, error) { return "test", nil },
		BaseURL: e.model.URL,
	})
	e.r.Add(e.svc.pipeline())
	e.svc.c.Runner = e.r
	e.start()
	e.wait(id, step.NameSearch, step.StateDone)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ocrRuns[1] != 1 || e.ocrRuns[2] != 1 {
		t.Fatalf("pages read before the kill were read again: %v", e.ocrRuns)
	}
}

// waitState is wait, reading the steps table directly: for a runner that
// has stopped.
func (e *env) waitState(id string, name step.Name, state step.State) {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e.count(`SELECT count(*) FROM steps WHERE subject_id = ? AND name = ? AND state = ?`, e.vid(id), name, state) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("%s never became %s", name, state)
}

// A page the reader chokes on fails the step with the list; Try again reads
// only what failed.
func TestAPageThatFailsIsReadAgainAlone(t *testing.T) {
	e := newEnv(t)
	var fail sync.Map
	fail.Store(4, true)
	e.setOCR(func(_ context.Context, page int) (string, error) {
		if _, ok := fail.Load(page); ok {
			return "", errors.New("tesseract: bad page")
		}
		return fmt.Sprintf("page %d text", page), nil
	})
	e.start()
	id := e.add("sample-scanned.pdf")
	failed := e.wait(id, step.NameReadPages, step.StateFailed)
	var why string
	if err := e.s.DB.QueryRow(`SELECT json_extract(error, '$.id') FROM incidents WHERE id = ?`, failed.IncidentID).Scan(&why); err != nil || why != "material.pages_unread" {
		t.Fatalf("the failure is %q (%v)", why, err)
	}
	fail.Delete(4)
	if err := e.r.TryAgain(bg, failed.IncidentID); err != nil {
		t.Fatal(err)
	}
	e.wait(id, step.NameSearch, step.StateDone)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ocrRuns[4] != 2 || e.ocrRuns[1] != 1 {
		t.Fatalf("Try again read %v, want page 4 again and nothing else", e.ocrRuns)
	}
}

// With no scan reader installed, reading a scan waits on it.
func TestAScanWaitsForTheReader(t *testing.T) {
	e := newEnv(t)
	e.setOCR(func(context.Context, int) (string, error) { return "", &execx.NotInstalledError{Name: "tesseract"} })
	e.start()
	id := e.add("sample-scanned.pdf")
	deadline := time.Now().Add(10 * time.Second)
	for e.count(`SELECT count(*) FROM incidents WHERE clears = 'scan_reader' AND state = 'open'`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("reading never waited on the scan reader")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := e.wait(id, step.NameReadPages, step.StateWaiting); st.IncidentID == "" {
		t.Fatalf("read pages is %+v", st)
	}
}

// A reader that isn't installed stops the other workers, which are mid-page
// (as tesseract would be), and the step waits on it: nothing hangs, and no
// page is kept.
func TestOneWorkersMissingReaderStopsTheRest(t *testing.T) {
	e := newEnv(t)
	e.svc.c.OCRWorkers = 3
	e.setOCR(func(ctx context.Context, page int) (string, error) {
		if page == 1 {
			return "", &execx.NotInstalledError{Name: "tesseract"}
		}
		<-ctx.Done()
		return "", ctx.Err()
	})
	e.start()
	id := e.add("sample-scanned.pdf")
	deadline := time.Now().Add(10 * time.Second)
	for e.count(`SELECT count(*) FROM incidents WHERE clears = 'scan_reader' AND state = 'open'`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("reading never waited on the scan reader: the other workers hung")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := e.count(`SELECT count(*) FROM pages WHERE version_id = ?`, e.vid(id)); n != 0 {
		t.Fatalf("%d pages kept from workers that were stopped", n)
	}
}

// Pages the reader chokes on, finished out of order by different workers,
// are listed in page order.
func TestFailedPagesAreListedInOrder(t *testing.T) {
	e := newEnv(t)
	e.svc.c.OCRWorkers = 3
	e.setOCR(func(_ context.Context, page int) (string, error) {
		switch page {
		case 2:
			time.Sleep(100 * time.Millisecond)
			return "", errors.New("tesseract choked")
		case 5:
			return "", errors.New("tesseract choked")
		}
		return fmt.Sprintf("page %d text", page), nil
	})
	e.start()
	id := e.add("sample-scanned.pdf")
	st := e.wait(id, step.NameReadPages, step.StateFailed)
	var raw string
	if err := e.s.DB.QueryRow(`SELECT error FROM incidents WHERE id = ?`, st.IncidentID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "p. 2, p. 5") {
		t.Fatalf("the failed pages are not listed in order: %s", raw)
	}
}

// Removing a material while it is read in pauses it; undoing the removal
// lets it carry on.
func TestRemovingAMaterialPausesItsReading(t *testing.T) {
	e := newEnv(t)
	gate := make(chan struct{})
	entered := make(chan struct{})
	var once sync.Once
	e.setOCR(func(_ context.Context, page int) (string, error) {
		once.Do(func() { close(entered) })
		select {
		case <-gate:
		case <-time.After(200 * time.Millisecond):
		}
		return fmt.Sprintf("page %d", page), nil
	})
	e.start()
	id := e.add("sample-scanned.pdf")
	<-entered
	in, err := json.Marshal(Remove{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.remove", in)
	if err != nil {
		t.Fatal(err)
	}
	e.r.Wake()
	e.wait(id, step.NameReadPages, step.StateWaiting)
	if _, err := e.c.Undo(bg, done.Action, false); err != nil {
		t.Fatal(err)
	}
	close(gate)
	e.r.Wake()
	e.wait(id, step.NameSearch, step.StateDone)
}

// With Ollama down, search waits on embeddings; everything before it is
// done.
func TestSearchWaitsForTheEmbedder(t *testing.T) {
	e := newEnv(t)
	e.model.FailEmbeddings(500)
	e.start()
	id := e.add("sample-digital.pdf")
	st := e.wait(id, step.NameSearch, step.StateWaiting)
	deadline := time.Now().Add(10 * time.Second)
	for st.IncidentID == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		st = e.wait(id, step.NameSearch, step.StateWaiting)
	}
	var clears string
	if err := e.s.DB.QueryRow(`SELECT clears FROM incidents WHERE id = ?`, st.IncidentID).Scan(&clears); err != nil || clears != "embeddings" {
		t.Fatalf("search waits on %q (%v)", clears, err)
	}
	// Words still search.
	if hits, err := e.svc.Search(bg, e.vid(id), "kettle array", 3); err != nil || len(hits) == 0 {
		t.Fatalf("search by words alone: %v (%v)", hits, err)
	}
}

// The same file twice in one course is refused, naming the one it has.
func TestTheSameFileTwiceIsRefused(t *testing.T) {
	e := newEnv(t)
	first := e.add("sample-flat.pdf")
	f, err := os.Open(filepath.Join("..", "..", "testdata", "sample-flat.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup.Close(f)
	up, err := e.svc.Stage(f, "again.pdf")
	if err != nil {
		t.Fatal(err)
	}
	in, err := json.Marshal(Add{CourseID: "c1", UploadID: up.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.c.Run(bg, "material.add", in)
	if !errors.Is(err, duplicate) || errs.Resolve(err).Ref != first {
		t.Fatalf("the same file again: %v (%+v)", err, errs.Resolve(err))
	}
	// The refused upload is kept, to add elsewhere.
	if _, err := os.Stat(e.svc.staged(up.ID)); err != nil {
		t.Fatalf("the refused upload was lost: %v", err)
	}
}

func TestAFileThatIsntAPDFIsRefused(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Stage(stringsReader("hello"), "notes.txt")
	if !errors.Is(err, notPDF) || errs.Resolve(err).Field != "file" {
		t.Fatalf("a text file: %v", err)
	}
}

func stringsReader(s string) *strings.Reader { return strings.NewReader(s) }

// Detection puts every material that numbers its problems under Textbooks,
// so a course can have several; once the student moves one, detection
// leaves it where they put it, and Undo puts it back.
func TestDetectionShelvesUntilTheStudentMovesIt(t *testing.T) {
	e := newEnv(t)
	shelf := func(id string, textbook bool) {
		t.Helper()
		if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
			return shelve(bg, tx, row{Material: Material{ID: id, VersionID: "v" + id}}, textbook)
		}); err != nil {
			t.Fatal(err)
		}
	}
	textbook := func(id string) bool {
		return e.count(`SELECT `+store.MaterialTextbook+` FROM materials m JOIN versions v ON v.id = m.version_id WHERE m.id = ?`, id) == 1
	}
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, id := range []string{"m1", "m2", "m3"} {
			if _, err := tx.Exec(`INSERT INTO materials (id, course_id, title, version_id, added_at) VALUES (?, 'c1', ?, ?, ?)`, id, id, "v"+id, db.Now()); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO versions (id, material_id, added_at) VALUES (?, ?, ?)`, "v"+id, id, db.Now()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	shelf("m1", true)
	shelf("m2", true)
	shelf("m3", false)
	if !textbook("m1") || !textbook("m2") || textbook("m3") {
		t.Fatal("detection did not put both books with problems under Textbooks, and the handout under Materials")
	}

	in, err := json.Marshal(Textbook{ID: "m2", Textbook: false})
	if err != nil {
		t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.textbook", in)
	if err != nil {
		t.Fatal(err)
	}
	shelf("m2", true) // numbering run again
	if textbook("m2") {
		t.Fatal("detection moved a material the student had put under Materials")
	}
	if _, err := e.c.Undo(bg, done.Action, false); err != nil {
		t.Fatal(err)
	}
	if !textbook("m2") || e.count(`SELECT textbook_set FROM materials WHERE id = 'm2'`) != 0 {
		t.Fatal("undoing the move did not put it back under Textbooks, for detection again")
	}

	// Confirming where detection put it pins it: detection no longer moves it.
	in, err = json.Marshal(Textbook{ID: "m3", Textbook: false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.Run(bg, "material.textbook", in); err != nil {
		t.Fatal(err)
	}
	shelf("m3", true)
	if textbook("m3") {
		t.Fatal("detection moved a material the student had confirmed under Materials")
	}
	if again, err := e.c.Run(bg, "material.textbook", in); err != nil || again.Action != "" {
		t.Fatalf("the same move again changed something: %+v %v", again, err)
	}

	// A removed material can't be moved.
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE materials SET removed_at = ? WHERE id = 'm1'`, db.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	in, err = json.Marshal(Textbook{ID: "m1", Textbook: false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.Run(bg, "material.textbook", in); !errors.Is(err, errs.Gone) {
		t.Fatalf("moving a removed material: %v", err)
	}
}

// A removed material keeps serving what points into it (D3 of
// ideas/dependencies-grill.md): its pages' text and images, its contents
// and search, for the finds that still show its pages.
func TestARemovedMaterialStillServesItsPages(t *testing.T) {
	e := newEnv(t)
	e.start()
	id := e.add("sample-digital.pdf")
	e.wait(id, step.NameSearch, step.StateDone)
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE materials SET removed_at = ? WHERE id = ?`, db.Now(), id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if m, err := e.svc.Get(bg, id); err != nil || m.RemovedAt == "" {
		t.Fatalf("the removed material: %+v %v", m, err)
	}
	if text, err := e.svc.PageText(bg, e.vid(id), 1); err != nil || text == "" {
		t.Fatalf("its page 1's text %q (%v)", text, err)
	}
	if img, err := e.svc.PageImage(bg, e.vid(id), 1, 400); err != nil || len(img) == 0 {
		t.Fatalf("its page 1's image: %d bytes (%v)", len(img), err)
	}
	if _, err := e.svc.Contents(bg, id); err != nil {
		t.Fatalf("its contents: %v", err)
	}
}

// The routes: an upload staged by multipart, then the course's list, a
// material's contents and a page image, over HTTP.
func TestTheRoutes(t *testing.T) {
	e := newEnv(t)
	e.start()
	mux := http.NewServeMux()
	e.svc.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "sample-digital.pdf")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-digital.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	testx.Check(t, testx.Err(fw.Write(data)))
	cleanup.Close(mw)
	resp, err := http.Post(srv.URL+"/api/uploads", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	var up Upload
	testx.Check(t, json.NewDecoder(resp.Body).Decode(&up))
	cleanup.Close(resp.Body)
	if resp.StatusCode != http.StatusCreated || up.ID == "" || up.Name != "sample-digital.pdf" {
		t.Fatalf("upload %d %+v", resp.StatusCode, up)
	}
	in, err := json.Marshal(Add{CourseID: "c1", UploadID: up.ID})
	if err != nil {
		t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.add", in)
	if err != nil {
		t.Fatal(err)
	}
	e.wait(done.ID, step.NameSearch, step.StateDone)

	get := func(path string, out any) *http.Response {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if out != nil {
			testx.Check(t, json.NewDecoder(resp.Body).Decode(out))
		}
		cleanup.Close(resp.Body)
		return resp
	}
	var list Materials
	get("/api/courses/c1/materials", &list)
	if len(list.Materials) != 1 || list.Materials[0].ID != done.ID || len(list.Materials[0].Steps) != 5 {
		t.Fatalf("the course's materials %+v", list)
	}
	var c Contents
	get("/api/materials/"+done.ID+"/contents", &c)
	if c.MaterialID != done.ID || len(c.Entries) == 0 {
		t.Fatalf("contents %+v", c)
	}
	img := get("/api/versions/"+e.vid(done.ID)+"/pages/2/image?w=600", nil)
	if img.StatusCode != http.StatusOK || img.Header.Get("Content-Type") != "image/jpeg" || img.Header.Get("Cache-Control") == "" {
		t.Fatalf("page image %d %v", img.StatusCode, img.Header)
	}
	if r := get("/api/versions/"+e.vid(done.ID)+"/pages/x/image", nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("a page that isn't a number: %d", r.StatusCode)
	}
}

// redo marks a material's done steps waiting, as a kill between a step's
// write and its being marked done leaves one, and waits for them to finish.
func (e *env) redo(id string, names ...step.Name) {
	e.t.Helper()
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, n := range names {
			if _, err := tx.Exec(`UPDATE steps SET state = 'waiting' WHERE subject_id = ? AND name = ?`, e.vid(id), n); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	e.r.Wake()
	for _, n := range names {
		e.wait(id, n, step.StateDone)
	}
}

// Every step runs again safely: examine and contents write over what they
// wrote, deleting nothing, and a scan keeps the pages it read.
func TestStepsRunAgainSafely(t *testing.T) {
	e := newEnv(t)
	e.start()
	digital := e.add("sample-digital.pdf")
	scan := e.add("sample-scanned.pdf")
	e.wait(digital, step.NameSearch, step.StateDone)
	e.wait(scan, step.NameSearch, step.StateDone)
	before, err := e.svc.Contents(bg, digital)
	if err != nil {
		t.Fatal(err)
	}
	e.redo(digital, step.NameExamine, step.NameContents, step.NameNumbering, step.NameSearch)
	e.redo(scan, step.NameExamine)
	after, err := e.svc.Contents(bg, digital)
	if err != nil {
		t.Fatal(err)
	}
	if b, a := fmt.Sprint(before), fmt.Sprint(after); a != b {
		t.Fatalf("contents changed when read again:\n%s\n%s", b, a)
	}
	if n := e.count(`SELECT count(*) FROM pages WHERE version_id = ?`, e.vid(digital)); n != 6 {
		t.Fatalf("%d pages after examine ran again", n)
	}
	if n := e.count(`SELECT pages_read FROM versions WHERE id = ?`, e.vid(scan)); n != 6 {
		t.Fatalf("a scan examined again says %d pages read", n)
	}
	// Fewer sections on a read again: the extra are retired, then purged.
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		return saveSections(bg, tx, e.vid(digital), []library.Section{{Level: 1, Title: "Whole book", StartPage: 1, EndPage: 6}})
	}); err != nil {
		t.Fatal(err)
	}
	if c, err := e.svc.Contents(bg, digital); err != nil || len(c.Entries) != 1 || c.Entries[0].Title != "Whole book" {
		t.Fatalf("contents after fewer sections: %+v (%v)", c, err)
	}
	if err := e.s.Purge(bg, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM sections WHERE version_id = ?`, e.vid(digital)); n != 1 {
		t.Fatalf("%d sections after the purge, want the one", n)
	}
	// More sections, at new depths, over the ids kept: each nests under its
	// own parent.
	deeper := []library.Section{
		{Level: 1, Title: "Part I", StartPage: 1, EndPage: 4},
		{Level: 2, Title: "Chapter 1", StartPage: 1, EndPage: 2},
		{Level: 3, Title: "1.1 Kettles", StartPage: 2, EndPage: 2},
		{Level: 1, Title: "Part II", StartPage: 5, EndPage: 6},
		{Level: 2, Title: "Chapter 2", StartPage: 5, EndPage: 6},
	}
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error { return saveSections(bg, tx, e.vid(digital), deeper) }); err != nil {
		t.Fatal(err)
	}
	c, err := e.svc.Contents(bg, digital)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Entries) != 2 || c.Entries[0].Title != "Part I" || len(c.Entries[0].Children) != 1 ||
		c.Entries[0].Children[0].Title != "Chapter 1" || len(c.Entries[0].Children[0].Children) != 1 ||
		c.Entries[0].Children[0].Children[0].Title != "1.1 Kettles" ||
		len(c.Entries[1].Children) != 1 || c.Entries[1].Children[0].Title != "Chapter 2" {
		t.Fatalf("the deeper contents nest as %+v", c)
	}
}

// A rename holds: neither the file's own title nor the one read off its
// first pages writes over it.
func TestARenameHoldsAgainstReadingTheTitle(t *testing.T) {
	e := newEnv(t)
	e.model.Fallback(func(llm.ChatRequest) llmtest.Reply {
		return llmtest.Reply{Text: `{"title":"Foundations of Brontolithics","authors":["Voss"]}`}
	})
	id := e.add("sample-digital.pdf")
	in, err := json.Marshal(Rename{ID: id, Title: "My thunder notes"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.Run(bg, "material.rename", in); err != nil {
		t.Fatal(err)
	}
	e.start()
	e.wait(id, step.NameSearch, step.StateDone)
	if m, err := e.svc.Get(bg, id); err != nil || m.Title != "My thunder notes" {
		t.Fatalf("after reading it in, the title is %q (%v)", m.Title, err)
	}
}

// An upload id that names anything but an upload is refused before any
// file is touched.
func TestAnUploadIDIsOnlyAnUploads(t *testing.T) {
	e := newEnv(t)
	for _, id := range []string{"", "../store", "..", "a/b", `a\b`, "nope"} {
		in, err := json.Marshal(Add{CourseID: "c1", UploadID: id})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.c.Run(bg, "material.add", in); !errors.Is(err, uploadGone) {
			t.Errorf("upload id %q: %v", id, err)
		}
	}
}

// The sweep drops a file no material names once it is a minute old, and an
// upload once it is a day old; younger ones may be in the middle of being
// added.
func TestTheSweep(t *testing.T) {
	e := newEnv(t)
	kept := e.add("sample-flat.pdf")
	dir := e.svc.filesDir()
	old := time.Now().Add(-2 * time.Minute)
	for _, f := range []string{"orphan.pdf", "young.pdf"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("%PDF-"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	testx.Check(t, os.Chtimes(filepath.Join(dir, "orphan.pdf"), old, old))
	testx.Check(t, os.Chtimes(e.svc.path(e.vid(kept)), old, old))
	f, err := os.Open(filepath.Join("..", "..", "testdata", "sample-digital.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	up, err := e.svc.Stage(f, "x.pdf")
	cleanup.Close(f)
	if err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-25 * time.Hour)
	testx.Check(t, os.Chtimes(e.svc.staged(up.ID), stale, stale))
	testx.Check(t, e.svc.Sweep(bg))
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if exists(filepath.Join(dir, "orphan.pdf")) || !exists(filepath.Join(dir, "young.pdf")) || !exists(e.svc.path(e.vid(kept))) {
		t.Fatal("the sweep took the wrong files")
	}
	if exists(e.svc.staged(up.ID)) {
		t.Fatal("an upload a day old was kept")
	}
}

// stage stages a sample PDF, returning the upload's id.
func (e *env) stage(sample string) string {
	e.t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "testdata", sample))
	if err != nil {
		e.t.Fatal(err)
	}
	defer cleanup.Close(f)
	up, err := e.svc.Stage(f, sample)
	if err != nil {
		e.t.Fatal(err)
	}
	return up.ID
}

// A new version is read in on its own, and the version it replaces keeps
// its pages for whatever was found on it; Undo puts the old one back, and
// the same file again changes nothing (ideas/material-sources-grill.md, D7).
func TestANewVersionLeavesTheOldOneWhole(t *testing.T) {
	e := newEnv(t)
	e.start()
	id := e.add("sample-digital.pdf")
	e.wait(id, step.NameSearch, step.StateDone)
	first := e.vid(id)
	oldText, err := e.svc.PageText(bg, first, 1)
	if err != nil || oldText == "" {
		t.Fatalf("the first version's page: %q %v", oldText, err)
	}

	in, err := json.Marshal(NewVersion{ID: id, UploadID: e.stage("sample-flat.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.version", in)
	if err != nil {
		t.Fatal(err)
	}
	second := e.vid(id)
	if second == first {
		t.Fatal("the material still names its first version")
	}
	e.wait(id, step.NameSearch, step.StateDone)
	if e.count(`SELECT count(*) FROM versions WHERE id = ? AND removed_at != ''`, first) != 1 {
		t.Fatal("the version replaced is not marked removed")
	}
	if text, err := e.svc.PageText(bg, first, 1); err != nil || text != oldText {
		t.Fatalf("the replaced version's page changed: %q %v", text, err)
	}
	if e.count(`SELECT count(*) FROM pages WHERE version_id = ?`, second) == 0 {
		t.Fatal("the new version was not read in")
	}
	m, err := e.svc.Get(bg, id)
	if err != nil || m.VersionID != second || len(m.Steps) != 5 {
		t.Fatalf("the material as the page has it: %+v %v", m, err)
	}
	if img, err := e.svc.PageImage(bg, first, 1, 300); err != nil || len(img) == 0 {
		t.Fatalf("the replaced version's page image: %v", err)
	}

	mark := e.count(`SELECT ifnull(max(seq), 0) FROM changes`)
	undone, err := e.c.Undo(bg, done.Action, false)
	if err != nil {
		t.Fatal(err)
	}
	if e.vid(id) != first || e.count(`SELECT count(*) FROM versions WHERE id = ? AND removed_at = ''`, first) != 1 ||
		e.count(`SELECT count(*) FROM versions WHERE id = ? AND removed_at != ''`, second) != 1 {
		t.Fatal("Undo did not put the first version back")
	}
	if text, err := e.svc.PageText(bg, first, 1); err != nil || text != oldText {
		t.Fatalf("the first version's page after the undo: %q %v", text, err)
	}
	// The page reads the material again for the facts of the version it is
	// back on: the versions' removals echo to it.
	if e.count(`SELECT count(*) FROM changes WHERE seq > ? AND kind = 'material' AND res_id = ? AND echo = 1`, mark, id) == 0 {
		t.Fatal("the undo did not echo to the material")
	}
	redone, err := e.c.Undo(bg, undone.Undo, false)
	if err != nil {
		t.Fatalf("redoing the new version: %v", err)
	}
	if e.vid(id) != second || e.count(`SELECT count(*) FROM versions WHERE id = ? AND removed_at != ''`, first) != 1 {
		t.Fatal("the redo did not move the material to the new version")
	}
	if _, err := e.c.Undo(bg, redone.Undo, false); err != nil {
		t.Fatalf("undoing it again: %v", err)
	}

	// The current version's own file again: nothing changes, and the copy
	// is dropped.
	in, err = json.Marshal(NewVersion{ID: id, UploadID: e.stage("sample-digital.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.Run(bg, "material.version", in); err != nil {
		t.Fatal(err)
	}
	if e.vid(id) != first || e.count(`SELECT count(*) FROM versions WHERE material_id = ?`, id) != 2 {
		t.Fatal("the same file made a version")
	}
	entries, err := os.ReadDir(e.svc.filesDir())
	if err != nil || len(entries) != 2 {
		t.Fatalf("files kept: %d %v", len(entries), err)
	}
}

// The purge keeps a replaced version while a find is on it, and takes it,
// its pages and its file once nothing is.
func TestThePurgeKeepsAVersionAFindIsOn(t *testing.T) {
	e := newEnv(t)
	e.start()
	id := e.add("sample-digital.pdf")
	e.wait(id, step.NameSearch, step.StateDone)
	first := e.vid(id)
	in, err := json.Marshal(NewVersion{ID: id, UploadID: e.stage("sample-flat.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.Run(bg, "material.version", in); err != nil {
		t.Fatal(err)
	}
	e.wait(id, step.NameSearch, step.StateDone)
	old := db.At(time.Now().Add(-2 * store.Keep))
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO sets (id, course_id, title, created_at) VALUES ('s1', 'c1', 'PS 1', '` + old + `')`,
			`INSERT INTO questions (id, set_id, position, text, created_at) VALUES ('q1', 's1', 0, '1.1', '` + old + `')`,
			`INSERT INTO finds (id, question_id, version_id, page) VALUES ('f1', 'q1', '` + first + `', 1)`,
			`UPDATE versions SET removed_at = '` + old + `' WHERE id = '` + first + `'`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	purge := func() {
		t.Helper()
		if err := e.s.Purge(bg, time.Now()); err != nil {
			t.Fatal(err)
		}
		testx.Check(t, e.svc.Sweep(bg))
	}
	purge()
	if e.count(`SELECT count(*) FROM versions WHERE id = ?`, first) != 1 || e.count(`SELECT count(*) FROM pages WHERE version_id = ?`, first) == 0 {
		t.Fatal("a version a find is on was purged")
	}
	if _, err := os.Stat(e.svc.path(first)); err != nil {
		t.Fatal("the swept took the file of a version a find is on")
	}
	if err := e.s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE sets SET removed_at = ? WHERE id = 's1'`, old)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	purge()
	purge() // the set and its find go first, then the version they held
	if e.count(`SELECT count(*) FROM versions WHERE id = ?`, first) != 0 || e.count(`SELECT count(*) FROM pages WHERE version_id = ?`, first) != 0 {
		t.Fatal("a version nothing refers to outlived the purge")
	}
	// Its file goes once it is a minute old, as any file nothing names.
	testx.Check(t, os.Chtimes(e.svc.path(first), time.Now().Add(-2*time.Minute), time.Now().Add(-2*time.Minute)))
	testx.Check(t, e.svc.Sweep(bg))
	if _, err := os.Stat(e.svc.path(first)); err == nil {
		t.Fatal("the purged version's file was kept")
	}
	if e.vid(id) == "" || e.count(`SELECT count(*) FROM versions WHERE id = ?`, e.vid(id)) != 1 {
		t.Fatal("the current version was touched")
	}
}

// Adding a material starts its import; undoing the add still works, and
// its steps wait while it is hidden.
func TestUndoingAnAddWhileItIsReadIn(t *testing.T) {
	e := newEnv(t)
	e.start()
	in, err := json.Marshal(Add{CourseID: "c1", UploadID: e.stage("sample-digital.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.add", in)
	if err != nil {
		t.Fatal(err)
	}
	undone, err := e.c.Undo(bg, done.Action, false)
	if err != nil {
		t.Fatalf("undoing an add with its import started: %v", err)
	}
	if e.count(`SELECT count(*) FROM materials WHERE id = ? AND removed_at != ''`, done.ID) != 1 {
		t.Fatal("the material is not hidden")
	}
	// It still names its version, so a removed material stays readable.
	if e.vid(done.ID) == "" {
		t.Fatal("undoing the add emptied the material's version")
	}
	if _, err := e.c.Undo(bg, undone.Undo, false); err != nil {
		t.Fatalf("redoing the add: %v", err)
	}
	if e.count(`SELECT count(*) FROM materials m JOIN versions v ON v.id = m.version_id
		WHERE m.id = ? AND m.removed_at = '' AND v.removed_at = ''`, done.ID) != 1 {
		t.Fatal("the redo did not bring the material and its version back")
	}
	e.wait(done.ID, step.NameSearch, step.StateDone)
}

// The title and shelf the import found belong to the version: undoing a
// new version brings back the old one's, and a new version starts with the
// shelf and numbering of the one it replaces, so a textbook stays one while
// it is read in (and if its detection fails).
func TestTheTitleAndShelfAreTheVersions(t *testing.T) {
	e := newEnv(t)
	id := e.add("sample-digital.pdf")
	first := e.vid(id)
	e.write(`UPDATE versions SET title = 'Boyce', textbook = 1, problems = '{"form":"section"}' WHERE id = ?`, first)
	in, err := json.Marshal(NewVersion{ID: id, UploadID: e.stage("sample-flat.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	done, err := e.c.Run(bg, "material.version", in)
	if err != nil {
		t.Fatal(err)
	}
	// The new version is not read in yet (no runner): named for its file,
	// shelf and numbering still the first version's.
	m, err := e.svc.Get(bg, id)
	if err != nil || m.Title != "sample flat" || !m.Textbook || m.Problems == nil {
		t.Fatalf("while the new version is read in: %q textbook %v problems %v, %v", m.Title, m.Textbook, m.Problems, err)
	}
	// Read in: not a textbook, and its pages named it.
	second := e.vid(id)
	e.write(`UPDATE versions SET title = 'Lecture notes', textbook = 0, problems = 'null' WHERE id = ?`, second)
	if m, err = e.svc.Get(bg, id); err != nil || m.Title != "Lecture notes" || m.Textbook || m.Problems != nil {
		t.Fatalf("with the new version read in: %q textbook %v problems %v, %v", m.Title, m.Textbook, m.Problems, err)
	}
	if _, err := e.c.Undo(bg, done.Action, false); err != nil {
		t.Fatal(err)
	}
	if m, err = e.svc.Get(bg, id); err != nil || m.Title != "Boyce" || !m.Textbook || m.Problems == nil {
		t.Fatalf("after the undo: %q textbook %v problems %v, %v", m.Title, m.Textbook, m.Problems, err)
	}
	// The student's own title and shelf stand over any version's.
	e.write(`UPDATE materials SET title = 'Mine', renamed = 1, textbook = 0, textbook_set = 1 WHERE id = ?`, id)
	if m, err = e.svc.Get(bg, id); err != nil || m.Title != "Mine" || m.Textbook {
		t.Fatalf("with the student's own: %q textbook %v, %v", m.Title, m.Textbook, err)
	}
}

// A new version that is already another material's file in the course is
// refused, as adding it twice is.
func TestANewVersionThatIsAnotherMaterialIsRefused(t *testing.T) {
	e := newEnv(t)
	e.start()
	id := e.add("sample-digital.pdf")
	other := e.add("sample-flat.pdf")
	in, err := json.Marshal(NewVersion{ID: id, UploadID: e.stage("sample-flat.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.Run(bg, "material.version", in); !errors.Is(err, duplicate) || errs.Resolve(err).Ref != other {
		t.Fatalf("a new version that is %s's file: %v, want the duplicate refusal", other, err)
	}
	if e.count(`SELECT count(*) FROM versions WHERE material_id = ?`, id) != 1 {
		t.Fatal("a refused version was added")
	}
}
