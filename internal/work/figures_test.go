package work

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jackt/pset/internal/change"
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

// A reading goes with the figures it read: found again without them, or
// read again and failing, the problem has no reading.
func TestAReadingGoesWithItsFigures(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01", "Find the voltage across the resistor R2 in Figure 2.7")
	e.settleStep(qs[0], "figures")
	readings := func() int {
		d, err := e.svc.Detail(bg, set)
		if err != nil {
			t.Fatal(err)
		}
		return len(d.Readings)
	}
	if readings() != 1 {
		t.Fatal("no reading to start with")
	}
	// Found again with other figures, and their reading fails.
	readFails.Store(true)
	t.Cleanup(func() { readFails.Store(false) })
	e.write(`UPDATE finds SET figures = '[{"label":"Figure 2.8","rect":{"x":0.2,"y":0.5,"w":0.3,"h":0.3}}]' WHERE question_id = ?`, qs[0])
	if err := e.r.Changed(bg, change.ResourceQuestion, qs[0]); err != nil {
		t.Fatal(err)
	}
	e.settleStep(qs[0], "figures")
	if readings() != 0 {
		t.Fatal("a reading of other figures is still shown after the new one failed")
	}
	// Found again without figures.
	readFails.Store(false)
	e.write(`UPDATE finds SET figures = '[]' WHERE question_id = ?`, qs[0])
	if err := e.r.Changed(bg, change.ResourceQuestion, qs[0]); err != nil {
		t.Fatal(err)
	}
	e.settleStep(qs[0], "figures")
	if readings() != 0 {
		t.Fatal("a problem without figures has a reading")
	}
}

// A find on an earlier problem is followed, through as many as five, to
// where its figures are.
func TestAnEarlierFindIsFollowedToItsPage(t *testing.T) {
	e := newFindEnv(t)
	set, qs := e.set("Problem set 1", "2026-11-01")
	_ = qs
	ids := []string{"a0", "a1", "a2", "a3", "a4", "a5"}
	for i, id := range ids {
		e.write(`INSERT INTO questions (id, set_id, position, text, created_at) VALUES (?, ?, ?, 'x', 'now')`, id, set, i)
		version, earlier := "", ""
		if i == len(ids)-1 {
			version = "v1"
		} else {
			earlier = ids[i+1]
		}
		e.write(`INSERT INTO finds (id, question_id, version_id, page, earlier_id, figures) VALUES (?, ?, ?, 2, ?, '[{"label":"F","rect":{"x":0.1,"y":0.1,"w":0.3,"h":0.3}}]')`,
			"f"+id, id, version, earlier)
	}
	p, ok, err := e.svc.placedFind(bg, "a0")
	if err != nil || !ok || p.versionID != "v1" || p.page != 2 {
		t.Fatalf("five links on: %+v %v %v", p, ok, err)
	}
	if img, err := e.svc.Figure(bg, "fa0", 0); err != nil || len(img) == 0 {
		t.Fatalf("its figure: %v", err)
	}
	e.write(`UPDATE finds SET removed_at = 'now' WHERE question_id = 'a3'`)
	if _, ok, err := e.svc.placedFind(bg, "a0"); ok || err != nil {
		t.Fatalf("a broken chain: %v %v", ok, err)
	}
}
