package work

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackt/pset/internal/errs"
)

// A set prints a sheet a problem: one found as crops of its page, one
// typed as its words, with the set's title over the first.
func TestASetPrintsASheetAProblem(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	e.settle(qs[0])
	e.must("question.add", AddQuestions{SetID: setID, Drafts: []Draft{{Text: "Sketch the circuit."}}})

	mux := http.NewServeMux()
	e.svc.Routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sets/"+setID+"/worksheet", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("%d %s: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	b := rec.Body.Bytes()
	if !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Fatal("not a PDF")
	}
	if n := bytes.Count(b, []byte("/Type /Page\n")) + bytes.Count(b, []byte("/Type /Page ")) + bytes.Count(b, []byte("/Type /Page/")); n != 2 {
		t.Fatalf("%d sheets, want 2", n)
	}
	// The found problem's words and its figure are images on its sheet.
	if n := bytes.Count(b, []byte("/Subtype /Image")); n < 2 {
		t.Fatalf("%d images, want the words and the figure", n)
	}
}

// An empty set has nothing to print, and a removed one is gone.
func TestAnEmptyOrRemovedSetPrintsNothing(t *testing.T) {
	e := newFindEnv(t)
	setID, _ := e.set("Problem set 1", "2026-11-01")
	if _, err := e.svc.Worksheet(bg, setID); errs.Resolve(err).ID != "homework.empty_worksheet" {
		t.Fatalf("an empty set: %v", err)
	}
	e.must("set.remove", RemoveSet{ID: setID})
	if _, err := e.svc.Worksheet(bg, setID); errs.Resolve(err).ID != errs.Gone.ID {
		t.Fatalf("a removed set: %v", err)
	}
}

// A problem not found prints as written, saying so; one whose material is
// gone prints as its words, and the set still prints.
func TestASheetPrintsWhatItCan(t *testing.T) {
	e := newFindEnv(t)
	setID, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7", "Boil the kettle problem")
	e.settle(qs[0])
	if got := e.settle(qs[1]); got != "failed" {
		t.Fatalf("the kettle find ended %s", got)
	}
	b, err := e.svc.Worksheet(bg, setID)
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Fatalf("with a problem not found: %v", err)
	}
	if !bytes.Contains(b, []byte("Not found in your materials yet")) {
		t.Fatal("the problem not found is not marked")
	}
	e.write(`UPDATE finds SET version_id = 'gone' WHERE question_id = ?`, qs[0])
	if _, err := e.svc.Worksheet(bg, setID); err != nil {
		t.Fatalf("with its material gone: %v", err)
	}
}
