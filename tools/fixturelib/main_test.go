package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/store"
)

func inRepoRoot(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	t.Chdir(filepath.Join("..", ".."))
}

func openStore(t *testing.T, dir string) *sql.DB {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(dir, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	return s.DB
}

func count(t *testing.T, d *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The sample has something for every screen and state to show.
func TestTheSampleHasEveryStateToLookAt(t *testing.T) {
	inRepoRoot(t)
	dir := filepath.Join(t.TempDir(), "sample")
	if err := build(context.Background(), dir, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	d := openStore(t, dir)
	question := func(state string) string {
		return `SELECT count(*) FROM steps WHERE subject_kind = 'question' AND name = 'find' AND ` + state
	}
	for what, c := range map[string]struct {
		q    string
		want int
	}{
		"textbooks":               {`SELECT count(*) FROM versions WHERE textbook = 1 AND problems != 'null'`, 2},
		"materials with contents": {`SELECT count(DISTINCT version_id) FROM sections`, 2},
		"scans":                   {`SELECT count(*) FROM versions WHERE kind = 'scanned'`, 1},
		"unfinished imports":      {`SELECT count(*) FROM steps WHERE subject_kind = 'version' AND state != 'done'`, 0},
		"sets turned in":          {`SELECT count(*) FROM sets WHERE turned_in_at != ''`, 1},
		"sets with no problems":   {`SELECT count(*) FROM sets WHERE id NOT IN (SELECT set_id FROM questions)`, 1},
		"problems not found":      {question(`state = 'failed' AND incident_id != ''`), 1},
		"problems left to run":    {question(`state = 'waiting'`), 1},
		"problems written out":    {`SELECT count(*) FROM questions WHERE find = 0`, 1},
		"answered questions": {`SELECT count(*) FROM turns t JOIN documents o ON o.owner_id = t.id AND o.id = t.answer_id
			JOIN steps s ON s.subject_id = t.id WHERE o.state = 'done' AND s.state = 'done' AND json_array_length(o.blocks) >= 4`, 2},
		"memories":            {`SELECT count(*) FROM memories`, 2},
		"courses studied in":  {`SELECT count(DISTINCT course_id) FROM study`, 2},
		"saved settings":      {`SELECT count(*) FROM settings`, 0},
		"things to undo":      {`SELECT count(*) FROM actions`, 0},
		"calls with no usage": {`SELECT count(*) FROM calls WHERE counted = 0`, 0},
	} {
		if got := count(t, d, c.q); got != c.want {
			t.Errorf("%d %s, want %d", got, what, c.want)
		}
	}
	if n := count(t, d, `SELECT count(*) FROM readings r JOIN finds f ON f.question_id = r.question_id WHERE f.figures != '[]'`); n == 0 {
		t.Error("no problem has a figure and how it reads")
	}
	guide := func(guide, check, document string) int {
		return count(t, d, `SELECT count(*) FROM steps g JOIN steps c ON c.subject_id = g.subject_id AND c.name = 'check'
			LEFT JOIN documents o ON o.owner_kind = 'question' AND o.owner_id = g.subject_id
			WHERE g.name = 'guide' AND g.state = ? AND c.state = ? AND coalesce(o.state, '') = ?`, guide, check, document)
	}
	for what, c := range map[string]struct{ got, want int }{
		"guides never written: two too far ahead, one not found": {guide("not_asked", "not_asked", ""), 3},
		"guides being written":        {guide("waiting", "waiting", "writing"), 1},
		"guides that failed":          {guide("failed", "not_asked", "stopped"), 1},
		"guides out of date":          {guide("out_of_date", "out_of_date", "done"), 1},
		"guides whose check failed":   {guide("done", "failed", "done"), 1},
		"guides corrected":            {count(t, d, `SELECT count(*) FROM documents o JOIN questions q ON q.id = o.owner_id WHERE json_array_length(o.corrected) = 2 AND q.revealed LIKE '%walkthrough%'`), 1},
		"failures said":               {count(t, d, `SELECT count(*) FROM incidents WHERE state = 'open'`), 3},
		"done problems with no guide": {count(t, d, `SELECT count(*) FROM questions WHERE done_at != '' AND id NOT IN (SELECT owner_id FROM documents WHERE state = 'done')`), 0},
	} {
		if c.got != c.want {
			t.Errorf("%d %s, want %d", c.got, what, c.want)
		}
	}
	if n := guide("done", "done", "done"); n < 10 {
		t.Errorf("%d guides written and checked", n)
	}
	// Every block an answer can have that is easy to break: math of each
	// kind, a derivation, a callout.
	var answers string
	if err := d.QueryRow(`SELECT group_concat(blocks) FROM documents`).Scan(&answers); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type":"hint"`, `"type":"part"`, `"type":"step"`, `"type":"answer"`, `"type":"math"`, `"type":"derivation"`, `"type":"callout"`, `"m":`, `\\frac`, `pmatrix`} {
		if !strings.Contains(answers, want) {
			t.Errorf("the answers lack %s", want)
		}
	}
}

// What the sample wrote is what the steps would hash: looking again changes
// nothing, or the first click in the app would run every step again.
func TestTheSampleStaysAsItWasMade(t *testing.T) {
	inRepoRoot(t)
	dir := filepath.Join(t.TempDir(), "sample")
	b, err := open(context.Background(), dir, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup.Close(b.store.DB)
	if err := b.fill(); err != nil {
		t.Fatal(err)
	}
	const done = `SELECT count(*) FROM steps WHERE state = 'done'`
	before := count(t, b.store.DB, done)
	rows, err := b.store.DB.Query(`SELECT 'question', id FROM questions UNION SELECT 'version', id FROM versions UNION SELECT 'turn', id FROM turns`)
	if err != nil {
		t.Fatal(err)
	}
	var things []store.Thing
	for rows.Next() {
		var th store.Thing
		if err := rows.Scan(&th.Kind, &th.ID); err != nil {
			t.Fatal(err)
		}
		things = append(things, th)
	}
	cleanup.Close(rows)
	if err := b.steps.Touched(context.Background(), things...); err != nil {
		t.Fatal(err)
	}
	if after := count(t, b.store.DB, done); after != before || len(things) == 0 {
		t.Fatalf("%d steps done, %d once all %d things were looked at again", before, after, len(things))
	}
	if n := count(t, b.store.DB, `SELECT count(*) FROM steps WHERE subject_kind = ? AND state = 'done'`, change.ResourceSet); n < 5 {
		t.Fatalf("%d sets ranked", n)
	}
}

func TestRefusals(t *testing.T) {
	inRepoRoot(t)
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("PSET_DATA", "")

	// A directory that holds a library already.
	full := filepath.Join(t.TempDir(), "full")
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "store.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := build(ctx, full, time.Now()); err == nil || !strings.Contains(err.Error(), "store.db") {
		t.Errorf("a directory with a store.db: %v", err)
	}

	for _, rel := range []string{".local/share/pset", ".local/share/pset-test-library", ".local/share/pset/sub", ".local/share"} {
		dir := filepath.Join(home, rel)
		if err := build(ctx, dir, time.Now()); err == nil {
			t.Errorf("%s was not refused", rel)
		}
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("%s was created", rel)
		}
	}

	t.Setenv("PSET_DATA", filepath.Join(home, "elsewhere"))
	if err := build(ctx, filepath.Join(home, "elsewhere"), time.Now()); err == nil {
		t.Error("PSET_DATA was not refused")
	}
}

// The study stretches always fall inside the week the app asks for, even
// just after it starts and just before it ends.
func TestStudyStaysInTheWeek(t *testing.T) {
	inRepoRoot(t)
	for name, now := range map[string]time.Time{
		"Monday 00:05": time.Date(2026, 10, 12, 0, 5, 0, 0, time.Local),
		"Monday 00:00": time.Date(2026, 10, 12, 0, 0, 30, 0, time.Local),
		"Sunday 23:55": time.Date(2026, 10, 11, 23, 55, 0, 0, time.Local),
		"midweek":      time.Date(2026, 10, 14, 15, 0, 0, 0, time.Local),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dir := filepath.Join(t.TempDir(), "fixture")
			if err := build(ctx, dir, now); err != nil {
				t.Fatal(err)
			}
			d := openStore(t, dir)
			start := weekStart(now)
			rows, err := d.Query(`SELECT course_id, started, ended FROM study`)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup.Close(rows)
			courses := map[string]bool{}
			for rows.Next() {
				var course, a, b string
				if err := rows.Scan(&course, &a, &b); err != nil {
					t.Fatal(err)
				}
				from, err1 := time.Parse(db.Stamp, a)
				to, err2 := time.Parse(db.Stamp, b)
				if err1 != nil || err2 != nil {
					t.Fatal(err1, err2)
				}
				if from.Before(start) || to.After(now) || !to.After(from) {
					t.Errorf("stretch %s to %s is outside %s to %s", from, to, start, now)
				}
				courses[course] = true
			}
			if len(courses) != 2 {
				t.Errorf("study in %d courses, want 2", len(courses))
			}
		})
	}
}
