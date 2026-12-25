package work

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/webpage"
)

// A course's homework page is a sheet: read out from its address, checked
// again as a new version with its own review, taken back by one Undo; and a
// check that finds the page as it was, or finds nothing, starts no reading.
func TestAHomeworkPageIsReadAndCheckedAgain(t *testing.T) {
	e := newReadEnv(t)
	var page atomic.Value
	page.Store("<h1>Homework</h1><p>Due December 1: 2.1: 1, 4. Sketch the circuit.</p>")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body, _ := page.Load().(string)
		httpx.Write(w, []byte(body))
	}))
	defer srv.Close()

	first := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", URL: srv.URL + "/hw"}).ID)
	m, err := e.mats.Get(bg, first.SheetID)
	if err != nil || first.Source != srv.URL+"/hw" || m.URL != srv.URL+"/hw" || m.Origin != material.OriginWeb || first.Assignment == nil {
		t.Fatalf("the read %+v of %+v (%v)", first, m, err)
	}
	version := func() string {
		t.Helper()
		m, err := e.mats.Get(bg, first.SheetID)
		if err != nil {
			t.Fatal(err)
		}
		return m.VersionID
	}
	// open is the one review open.
	open := func() string {
		t.Helper()
		r, err := e.svc.Reads(bg, "c1")
		if err != nil || len(r.Reads) != 1 {
			t.Fatalf("the reviews open: %+v (%v)", r, err)
		}
		return r.Reads[0].ID
	}

	calls := e.calls()
	// Nothing of it was taken yet, so an unchanged page is offered again.
	same := e.waitRead(e.must("read.check", CheckRead{SheetID: first.SheetID}).ID)
	if same.Assignment == nil || version() != m.VersionID || open() != same.ID {
		t.Fatalf("a page that has not changed: %+v", same)
	}
	page.Store("<div id=app></div>")
	if _, err := e.run("read.check", CheckRead{SheetID: first.SheetID}); !errors.Is(err, webpage.Empty) || open() != same.ID {
		t.Fatalf("a page with nothing on it: %v", err)
	}
	if n := e.calls(); n != calls {
		t.Fatalf("checks that found nothing asked the model %d times", n-calls)
	}

	page.Store("<h1>Homework</h1><p>Due December 3: 2.1: 1, 4. Sketch the circuit.</p>")
	checked := e.must("read.check", CheckRead{SheetID: first.SheetID})
	second := e.waitRead(checked.ID)
	if second.SheetID != first.SheetID || version() == m.VersionID || open() != second.ID {
		t.Fatalf("the check read %+v", second)
	}
	if _, err := e.c.Undo(bg, checked.Action, false); err != nil || version() != m.VersionID || open() != same.ID {
		t.Fatalf("undoing the check left version %s and read %s open (%v)", version(), open(), err)
	}

	// The address given again as a new sheet is the sheet the course has,
	// read again whether or not it changed: the student asked for it.
	again := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", URL: srv.URL + "/hw/"}).ID)
	if again.SheetID != first.SheetID || version() == m.VersionID {
		t.Fatalf("the same address again: %+v", again)
	}
	if r := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", URL: srv.URL + "/hw"}).ID); r.SheetID != first.SheetID {
		t.Fatalf("and unchanged: %+v", r)
	}
}

// An uploaded sheet is checked with a new upload of it: its new version,
// read for review.
func TestAnUploadedSheetIsCheckedWithANewUpload(t *testing.T) {
	e := newReadEnv(t)
	first := e.waitRead(e.must("read.start", StartRead{CourseID: "c1", UploadID: e.upload()}).ID)
	if _, err := e.run("read.check", CheckRead{SheetID: first.SheetID}); err == nil || !strings.Contains(errs.Resolve(err).What, "no web address") {
		t.Fatalf("checking an upload with no new file: %v", err)
	}
	calls := e.calls()
	if r := e.waitRead(e.must("read.check", CheckRead{SheetID: first.SheetID, UploadID: e.upload()}).ID); r.Assignment == nil || e.calls() != calls {
		t.Fatalf("the same file again was read again: %+v", r)
	}
	f, err := os.Open(filepath.Join("..", "..", "testdata", "sample-flat.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup.Close(f)
	up, err := e.mats.Stage(f, "assignment-3-corrected.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if r := e.waitRead(e.must("read.check", CheckRead{SheetID: first.SheetID, UploadID: up.ID}).ID); r.SheetID != first.SheetID || r.Source != "assignment-3-corrected.pdf" {
		t.Fatalf("the corrected sheet %+v", r)
	}
	if _, err := e.run("read.check", CheckRead{SheetID: "nope", UploadID: e.upload()}); !errors.Is(err, errs.Gone) {
		t.Fatalf("a sheet that isn't there: %v", err)
	}
}
