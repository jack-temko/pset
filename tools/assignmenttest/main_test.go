package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/backend"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/library"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/llm/llmtest"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

var bg = context.Background()

func needsPoppler(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("needs poppler")
	}
}

// Every document builds as a PDF whose text a model could read the answer
// from: each note a right reading must carry is in it.
func TestEveryDocumentBuilds(t *testing.T) {
	needsPoppler(t)
	for _, d := range docs {
		t.Run(d.Name, func(t *testing.T) {
			pdf, err := d.pdf()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "doc.pdf")
			if err := os.WriteFile(path, pdf, 0o600); err != nil {
				t.Fatal(err)
			}
			// Column by column: line by line, a wrapped note in two columns
			// is broken up, as that document means it to be.
			out, err := exec.Command("pdftotext", path, "-").Output()
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ToLower(strings.Join(strings.Fields(string(out)), " "))
			if len(text) < 50 {
				t.Fatalf("hardly any text: %q", text)
			}
			for _, w := range d.Want {
				for label, note := range w.Notes {
					if !strings.Contains(text, strings.ToLower(note)) {
						t.Errorf("%s's note %q is not in %q", label, note, text)
					}
				}
			}
		})
	}
}

// A web page's rows are uploaded with their headers, as PSet keeps a page
// it fetched.
func TestAWebPageKeepsItsHeaders(t *testing.T) {
	needsPoppler(t)
	for _, d := range docs {
		if d.Name != "eecs202" {
			continue
		}
		pdf, err := d.pdf()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("pdftotext", "-layout", "-", "-")
		cmd.Stdin = bytes.NewReader(pdf)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), "HW Due Date: 9/11") {
			t.Fatalf("a row lost its headers:\n%s", out)
		}
		return
	}
	t.Fatal("no eecs202")
}

func TestScore(t *testing.T) {
	d := doc{
		Want: []want{
			{Due: "2026-10-01", Labels: []string{"2.1 #3", "2.1 #4"}, Notes: map[string]string{"2.1 #4": "terms of q"}, Own: 1},
			{Due: "2026-10-08", Labels: []string{"2.2 #1"}},
		},
		Maybe: []string{"2026-09-24"},
	}
	book := func(note string, labels ...string) row {
		return row{Kind: "textbook", Labels: labels, Notes: []string{note}}
	}
	first := group{Due: "2026-10-01", Rows: []row{book("", "2.1 #3"), book("in terms of $q$", "2.1 #4"), {Kind: "own"}, {Kind: "other"}}}
	second := group{Due: "2026-10-08", Rows: []row{book("", "2.2 #1")}}
	for _, tc := range []struct {
		name   string
		groups []group
		good   int
		// says is what each line must hold, in order.
		says []string
	}{
		{"right", []group{first, second}, 2, []string{"ok     2026-10-01  2 problems, 1 written out", "ok     2026-10-08"}},
		{"a date split in two is one date", []group{{Due: first.Due, Rows: first.Rows[:1]}, {Due: first.Due, Rows: first.Rows[1:]}, second}, 2, []string{"ok", "ok"}},
		{"an optional date", []group{first, second, {Due: "2026-09-24", Rows: second.Rows}}, 2, []string{"ok", "ok"}},
		{"a date missed", []group{first}, 1, []string{"ok", "MISS   2026-10-08"}},
		{"a date too many", []group{first, second, {Rows: second.Rows}}, 2, []string{"ok", "ok", "EXTRA  (no date)  1 lines"}},
		{"a date with no homework is no date", []group{first, second, {Due: "2026-11-01", Rows: []row{{Kind: "other"}}}}, 2, []string{"ok", "ok"}},
		{"faults", []group{{Due: "2026-10-01", Rows: []row{book("alone", "2.1 #4", "2.1 #9"), {Kind: "textbook", Text: "see the board", Unread: true}}}, second}, 1, []string{
			`WRONG  2026-10-01  missing 2.1 #3; extra 2.1 #9; 2.1 #4's notes lack "terms of q" ("alone"); 0 written-out problems, want 1; unreadable line "see the board"`, "ok",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			good, lines := score(d, assignment{tc.groups})
			if good != tc.good || len(lines) != len(tc.says) {
				t.Fatalf("%d right, %q", good, lines)
			}
			for i, l := range lines {
				if !strings.HasPrefix(l, tc.says[i]) {
					t.Errorf("said %q, want %q", l, tc.says[i])
				}
			}
		})
	}
}

// A document with no homework is right only when that is what PSet said of
// it: a read that failed for another reason measured nothing.
func TestNoHomeworkIsNotAnyFailure(t *testing.T) {
	failed := func(id string) *run {
		rn := &run{d: doc{NoHomework: true}}
		testx.Check(t, json.Unmarshal([]byte(`{"steps":[{"state":"failed","incidentId":"INC001"}]}`), &rn.r))
		rn.failure.ID, rn.failure.Error.ID = "INC001", id
		return rn
	}
	if _, lines := failed("work.no_homework_found").verdict(time.Minute); !strings.HasPrefix(lines[0], "ok") {
		t.Errorf("no homework found: %q", lines)
	}
	if _, lines := failed("provider.down").verdict(time.Minute); !strings.HasPrefix(lines[0], "FAIL") {
		t.Errorf("another failure: %q", lines)
	}
}

// app is a PSet with the Boyce in a course and a model that reads three of
// the documents, one of them wrong.
func app(t *testing.T) (client, *store.Store) {
	t.Helper()
	needsPoppler(t)
	dir := t.TempDir()
	s, err := store.Open(bg, filepath.Join(dir, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup.Close(s.DB) })
	if err := s.Write(bg, change.ActorPSet, "", func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO courses (id, name, created_at) VALUES ('c1', 'MATH 220', ?)`, db.Now()); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO materials (id, course_id, version_id, added_at) VALUES ('m1', 'c1', 'v1', ?)`, db.Now()); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO versions (id, material_id, title, textbook, problems, added_at) VALUES ('v1', 'm1', ?, 1, '{"form":"local","where":"section"}', ?)`, boyce, db.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	model := llmtest.New(t)
	model.Fallback(func(req llm.ChatRequest) llmtest.Reply {
		var said strings.Builder
		for _, m := range req.Messages {
			said.WriteString(m.Content.Text())
			for _, p := range m.Content.Parts() {
				said.WriteString(p.Text)
			}
		}
		switch text := said.String(); {
		case !strings.Contains(text, "homework assignment"):
			return llmtest.Reply{Text: "{}"}
		case strings.Contains(text, "Prof. Lindqvist"):
			return llmtest.Reply{Text: `{"title": "", "groups": [{"due": "2026-10-01", "rows": [
				{"kind": "textbook", "text": "2.6: 3, 4, 10"}, {"kind": "textbook", "text": "2.7: 2 (parts a through c only)"}]}]}`}
		case strings.Contains(text, "due Tuesday October 20"):
			return llmtest.Reply{Text: `{"title": "HW 9", "groups": [{"due": "2026-10-20", "rows": [{"kind": "textbook", "text": "3.1: 1-8 all"}]}]}`}
		}
		return llmtest.Reply{Text: `{"title": "", "groups": []}`}
	})
	r := runner.New(s, runner.Options{Key: func(context.Context) (string, error) { return "test", nil }, BaseURL: model.URL, DataDir: dir})
	b := backend.New(s, backend.Options{Runner: r, DataDir: dir, Tools: library.LiveTools(), ChatModel: "fake-chat"})
	ctx, cancel := context.WithCancel(bg)
	done := make(chan struct{})
	go func() {
		if err := r.Run(ctx); err != nil {
			t.Error(err)
		}
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })
	mux := http.NewServeMux()
	b.Routes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return client(srv.URL), s
}

// left is how many reads and sheets the student has.
func left(t *testing.T, s *store.Store) (reads, sheets int) {
	t.Helper()
	if err := s.DB.QueryRow(`SELECT (SELECT count(*) FROM reads WHERE removed_at = ''),
		(SELECT count(*) FROM materials WHERE removed_at = '' AND id != 'm1')`).Scan(&reads, &sheets); err != nil {
		t.Fatal(err)
	}
	return reads, sheets
}

// The whole run against the backend, its model made up: the course found by
// its book, each document uploaded, read, scored and taken back whole.
func TestMeasure(t *testing.T) {
	c, s := app(t)
	var out bytes.Buffer
	right, total, err := measure(c, options{wait: time.Minute, poll: 20 * time.Millisecond}, &out)
	if err != nil {
		t.Fatal(err)
	}
	// Boyce's four: math220's reading finds nothing, ranges' misses a line,
	// and the email and the announcement are right.
	if right != 2 || total != 4 {
		t.Fatalf("%d of %d right:\n%s", right, total, &out)
	}
	for _, want := range []string{
		"eecs461: " + yates + " is in no course, skipped",
		"ok     2026-10-01  4 problems",
		"FAIL   failed: Didn't find any homework in it.",
		"WRONG  2026-10-20  missing 3.2 #1, 3.2 #3",
		"ok     nothing to assign, and nothing read",
		"2 of 4 documents read right; 1 of 5 due dates right; 4 calls",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report doesn't say %q:\n%s", want, &out)
		}
	}
	if reads, sheets := left(t, s); reads != 0 || sheets != 0 {
		t.Errorf("it left %d reads and %d sheets", reads, sheets)
	}
}

func TestMeasureKeeping(t *testing.T) {
	c, s := app(t)
	dir := t.TempDir()
	var out bytes.Buffer
	if _, total, err := measure(c, options{only: "email", out: dir, keep: true, wait: time.Minute, poll: 20 * time.Millisecond}, &out); err != nil || total != 1 {
		t.Fatalf("%d documents, %v", total, err)
	}
	if reads, sheets := left(t, s); reads != 1 || sheets != 1 {
		t.Errorf("it kept %d reads and %d sheets", reads, sheets)
	}
	if _, err := os.Stat(filepath.Join(dir, "email.pdf")); err != nil {
		t.Error(err)
	}
	if _, _, err := measure(c, options{only: "eecs"}, &out); err == nil {
		t.Error("measuring nothing passed")
	}
}
