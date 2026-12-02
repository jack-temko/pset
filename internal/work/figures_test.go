package work

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jackt/pset/internal/doc"
)

// A found problem's figures are read into facts, with the points the
// readings disagreed on as doubts, and each figure is cropped from its page.
func TestAProblemsFiguresAreReadAndCropped(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	if got := e.settleStep(qs[0], "figures"); got != "done" {
		t.Fatalf("the reading ended %s", got)
	}
	d, err := e.svc.Detail(bg, set)
	if err != nil || len(d.Finds) != 1 || len(d.Finds[0].Figures) != 1 || len(d.Readings) != 1 {
		t.Fatalf("finds %+v readings %+v, %v", d.Finds, d.Readings, err)
	}
	r := d.Readings[0]
	if len(r.Lines) != 2 || !strings.Contains(doc.Plain(r.Lines[1]), "A to B") || len(r.Doubts) != 1 || r.Corrected {
		t.Fatalf("the reading: %+v", r)
	}
	img, err := e.svc.Figure(bg, d.Finds[0].ID, 0)
	if err != nil || !bytes.HasPrefix(img, []byte{0xff, 0xd8}) {
		t.Fatalf("the figure: %d bytes, %v", len(img), err)
	}
	if _, err := e.svc.Figure(bg, d.Finds[0].ID, 1); err == nil {
		t.Fatal("a figure it doesn't have")
	}
}

// A problem with no figures has no reading.
func TestAProblemWithoutFiguresHasNoReading(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2")
	if got := e.settleStep(qs[0], "figures"); got != "done" {
		t.Fatalf("the reading ended %s", got)
	}
	if d, err := e.svc.Detail(bg, set); err != nil || len(d.Readings) != 0 {
		t.Fatalf("readings %+v, %v", d.Readings, err)
	}
}

// A reading the student corrected is never written over.
func TestACorrectedReadingStands(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	e.settleStep(qs[0], "figures")
	e.write(`UPDATE readings SET lines = '[[{"t":"Mine."}]]', corrected = 1 WHERE question_id = ?`, qs[0])
	e.write(`UPDATE steps SET state = 'waiting', input_hash = '' WHERE subject_id = ? AND name = 'figures'`, qs[0])
	e.r.Wake()
	e.settleStep(qs[0], "figures")
	d, err := e.svc.Detail(bg, set)
	if err != nil || len(d.Readings) != 1 || doc.Plain(d.Readings[0].Lines[0]) != "Mine." || len(d.Readings[0].Doubts) != 0 {
		t.Fatalf("readings %+v, %v", d.Readings, err)
	}
}
