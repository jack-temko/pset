package material

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/webpage"
)

// site is a course's web site: what each of its addresses gives now.
type site struct {
	*httptest.Server
	mu    sync.Mutex
	pages map[string]string
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{pages: map[string]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		body, ok := s.pages[strings.TrimSuffix(r.URL.Path, "/")]
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		httpx.Write(w, []byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *site) set(at, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages[at] = body
}

func (e *env) run(id string, in any) (action.Done, error) {
	e.t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.c.Run(bg, id, raw)
}

const coursePage = `<title>ECE 210 homework</title><h1>Homework</h1><h2>Week 1</h2><table><tr><th>Due</th><th>Problems</th></tr>
	<tr><td>Nov 3</td><td>2.1 #4, about the kettle array</td></tr></table>`

// A web page is read in like any material, however short, with no page
// recognized and its contents from its own headings; checked again it moves
// to what the page says now, and Undo moves it back (D3, D7 and D8).
func TestAWebPageIsAMaterial(t *testing.T) {
	e := newEnv(t)
	e.start()
	web := newSite(t)
	web.set("/hw", coursePage)
	done, err := e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/hw#week1"})
	if err != nil {
		t.Fatal(err)
	}
	id := done.ID
	e.wait(id, step.NameSearch, step.StateDone)
	m, err := e.svc.Get(bg, id)
	if err != nil || m.Origin != OriginWeb || m.URL != web.URL+"/hw" || m.Title != "ECE 210 homework" || m.PageCount != 1 {
		t.Fatalf("the material %+v %v", m, err)
	}
	if e.ocrCount() != 0 {
		t.Fatal("a web page was sent to OCR")
	}
	first := e.vid(id)
	text, err := e.svc.PageText(bg, first, 1)
	if err != nil || !strings.Contains(text, "Due: Nov 3 | Problems: 2.1 #4, about the kettle array") {
		t.Fatalf("its page: %q %v", text, err)
	}
	c, err := e.svc.Contents(bg, id)
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Title != "Homework" || len(c.Entries[0].Children) != 1 {
		t.Fatalf("its contents %+v %v", c, err)
	}
	if img, err := e.svc.PageImage(bg, first, 1, 300); err != nil || len(img) == 0 {
		t.Fatalf("its page image: %v", err)
	}

	// The same text again, whatever its scripts: nothing changes.
	web.set("/hw", coursePage+"<script>visits(7)</script>")
	if done, err := e.run("material.check", Check{ID: id}); err != nil || done.ID != "" || done.Action != "" || e.vid(id) != first {
		t.Fatalf("checking a page that has not changed: %+v %v", done, err)
	}

	web.set("/hw", strings.Replace(coursePage, "Nov 3", "Nov 5", 1))
	done, err = e.run("material.check", Check{ID: id})
	if err != nil || done.ID != id || e.vid(id) == first {
		t.Fatalf("checking a page that changed: %+v %v", done, err)
	}
	e.wait(id, step.NameSearch, step.StateDone)
	if text, err := e.svc.PageText(bg, e.vid(id), 1); err != nil || !strings.Contains(text, "Due: Nov 5") {
		t.Fatalf("the new version's page: %q %v", text, err)
	}
	if _, err := e.c.Undo(bg, done.Action, false); err != nil || e.vid(id) != first {
		t.Fatalf("undoing the check: %v", err)
	}
}

// A check that finds nothing usable changes nothing, and leaves no file
// behind (D9).
func TestACheckThatFindsNothingChangesNothing(t *testing.T) {
	e := newEnv(t)
	web := newSite(t)
	web.set("/hw", coursePage)
	done, err := e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/hw"})
	if err != nil {
		t.Fatal(err)
	}
	first := e.vid(done.ID)
	for body, want := range map[string]*errs.Entry{
		"<div id=root></div>": webpage.Empty,
		"<p>Sign in to your university account to go on.</p><input type=password>": webpage.SignIn,
	} {
		web.set("/hw", body)
		if _, err := e.run("material.check", Check{ID: done.ID}); !errors.Is(err, want) {
			t.Errorf("%q: %v", body, err)
		}
	}
	web.Close()
	if _, err := e.run("material.check", Check{ID: done.ID}); !errors.Is(err, webpage.Unreachable) {
		t.Errorf("a site that is down: %v", err)
	}
	if e.vid(done.ID) != first || e.count(`SELECT count(*) FROM versions`) != 1 {
		t.Fatal("a failed check changed the material")
	}
	if files, err := os.ReadDir(e.svc.filesDir()); err != nil || len(files) != 1 {
		t.Fatalf("%d files kept (%v)", len(files), err)
	}
	up := e.add("sample-flat.pdf")
	if _, err := e.run("material.check", Check{ID: up}); !errors.Is(err, noAddress) {
		t.Errorf("checking an upload: %v", err)
	}
	if _, err := e.run("material.remove", Remove{ID: done.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run("material.check", Check{ID: done.ID}); !errors.Is(err, errs.Gone) {
		t.Errorf("checking a removed material: %v", err)
	}
}

// An address a course has is one material: added again, it moves to what the
// address gives now, or says the course has it (D4). A PDF's address keeps
// the PDF itself, and is the same file as its upload.
func TestAnAddressIsOneMaterial(t *testing.T) {
	e := newEnv(t)
	web := newSite(t)
	web.set("/hw", coursePage)
	done, err := e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/hw"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/hw/#top"})
	if v := errs.Resolve(err); v.ID != duplicate.ID {
		t.Fatalf("the same page again: %v", err)
	}
	web.set("/hw", strings.Replace(coursePage, "Nov 3", "Nov 5", 1))
	first := e.vid(done.ID)
	again, err := e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/hw/"})
	if err != nil || again.ID != done.ID || e.vid(done.ID) == first || e.count(`SELECT count(*) FROM materials`) != 1 {
		t.Fatalf("the page added again once it changed: %+v %v", again, err)
	}
	if _, err := e.c.Undo(bg, again.Action, false); err != nil || e.vid(done.ID) != first || e.count(`SELECT count(*) FROM materials WHERE removed_at = ''`) != 1 {
		t.Fatalf("undoing it: %v", err)
	}

	sample, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-digital.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	web.set("/files/hw3.pdf", string(sample))
	pdf, err := e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/files/hw3.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := os.ReadFile(e.svc.path(e.vid(pdf.ID))); err != nil || string(kept) != string(sample) {
		t.Fatalf("the PDF kept is %d bytes, not the one given (%v)", len(kept), err)
	}
	if m, err := e.svc.Get(bg, pdf.ID); err != nil || m.Origin != OriginWeb || m.Title != "hw3" {
		t.Fatalf("the PDF's material %+v %v", m, err)
	}
	if _, err := e.run("material.add", Add{CourseID: "c1", UploadID: e.stage("sample-digital.pdf")}); !errors.Is(err, duplicate) {
		t.Fatalf("the same PDF uploaded: %v", err)
	}
	if _, err := e.run("material.add", Add{CourseID: "c1", UploadID: "x", URL: web.URL}); !errors.Is(err, errs.InvalidJSON) {
		t.Fatalf("an upload and an address both: %v", err)
	}
	if _, err := e.run("material.add", Add{CourseID: "c1"}); !errors.Is(err, uploadGone) {
		t.Fatalf("neither: %v", err)
	}
}

// A PDF an address gives is opened before it is kept: one that can't be
// changes nothing, and a page that only names one is a page.
func TestAPDFThatWontOpenChangesNothing(t *testing.T) {
	e := newEnv(t)
	sample, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-digital.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	web := newSite(t)
	web.set("/hw.pdf", string(sample))
	done, err := e.run("material.add", Add{CourseID: "c1", URL: web.URL + "/hw.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	first := e.vid(done.ID)
	for name, body := range map[string]string{
		"garbage":             "%PDF-1.4 garbage, and more of it",
		"garbage with an end": "%PDF-1.4 garbage, and more of it\n%%EOF\n",
		"cut off":             string(sample[:len(sample)*2/3]),
	} {
		web.set("/hw.pdf", body)
		if _, err := e.run("material.check", Check{ID: done.ID}); err == nil || errs.Resolve(err).Field != "url" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if e.vid(done.ID) != first || e.count(`SELECT count(*) FROM versions`) != 1 {
		t.Fatal("a PDF that won't open changed the material")
	}
	if files, err := os.ReadDir(e.svc.filesDir()); err != nil || len(files) != 1 {
		t.Fatalf("%d files kept (%v)", len(files), err)
	}
}
