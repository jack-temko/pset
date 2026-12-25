package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

// exec writes as the app does: through the store, so every change is logged.
func exec(t *testing.T, d *sql.DB, q string, args ...any) {
	t.Helper()
	if err := store.New(d).Write(context.Background(), change.ActorStudent, "act", func(tx *sql.Tx) error {
		_, err := tx.Exec(q, args...)
		return err
	}); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func count(t *testing.T, d *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := d.QueryRow(q).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// fixture builds a library in a temp dir with every kind of row the snapshot
// keeps or drops.
func fixture(t *testing.T) (string, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(context.Background(), filepath.Join(dir, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	d := s.DB
	t.Cleanup(func() { cleanup.Close(d) })
	testx.Check(t, os.MkdirAll(filepath.Join(dir, "materials"), 0o755))
	for _, v := range []string{"v1", "v2", "v3"} {
		testx.Check(t, os.WriteFile(filepath.Join(dir, "materials", v+".pdf"), []byte("%PDF"), 0o644))
	}
	const ts = "2026-01-01T00:00:00.000000000Z"
	exec(t, d, `INSERT INTO courses (id, name, created_at) VALUES ('c1', 'ECE 210', ?)`, ts)
	exec(t, d, `INSERT INTO materials (id, course_id, version_id, added_at, removed_at) VALUES ('m1', 'c1', 'v1', ?1, ''), ('m2', 'c1', 'v2', ?1, ?1), ('m3', 'c1', 'v3', ?1, '')`, ts)
	exec(t, d, `INSERT INTO versions (id, material_id, title, textbook, added_at) VALUES ('v1', 'm1', 'Book', 1, ?1), ('v2', 'm2', 'Gone', 0, ?1), ('v3', 'm3', 'Sheet', 0, ?1)`, ts)
	for n := 1; n <= 3; n++ {
		exec(t, d, `INSERT INTO pages (version_id, number, text, status) VALUES ('v1', ?, 'hello page', 'text')`, n)
	}
	step := func(id, kind, subject, name, state string) {
		exec(t, d, `INSERT INTO steps (id, subject_kind, subject_id, name, position, state, created_at) VALUES (?, ?, ?, ?, 0, ?, ?)`, id, kind, subject, name, state, ts)
		if _, err := d.Exec(`INSERT INTO calls (step_id, attempt, at, model) VALUES (?, 1, ?, 'm')`, id, ts); err != nil {
			t.Fatal(err)
		}
	}
	step("s-v1", "version", "v1", "contents", "done")
	for i := 1; i <= 5; i++ {
		at := fmt.Sprintf("2026-02-0%dT00:00:00.000000000Z", i)
		set, q := fmt.Sprint("h", i), fmt.Sprint("q", i)
		exec(t, d, `INSERT INTO sets (id, course_id, title, sheet_id, created_at) VALUES (?, 'c1', ?, iif(?1 = 'h1', 'm3', ''), ?)`, set, "Set "+set, at)
		exec(t, d, `INSERT INTO questions (id, set_id, position, text, created_at) VALUES (?, ?, 1, 'q', ?)`, q, set, at)
		exec(t, d, `INSERT INTO finds (id, question_id, version_id, page) VALUES (?, ?, 'v1', 2)`, "f-"+q, q)
		step("s-"+q, "question", q, "find", "done")
	}
	for n := 1; n <= 6; n++ {
		at, id := fmt.Sprintf("2026-03-0%dT00:00:00.000000000Z", n), fmt.Sprint("t", n)
		exec(t, d, `INSERT INTO turns (id, course_id, question, created_at) VALUES (?, 'c1', 'why', ?)`, id, at)
		exec(t, d, `INSERT INTO documents (id, owner_kind, owner_id, state) VALUES (?, 'turn', ?, 'done')`, "d-"+id, id)
		step("s-"+id, "turn", id, "answer", "done")
	}
	exec(t, d, `INSERT INTO memories (id, course_id, text, created_at) VALUES ('mem', 'c1', 't', ?)`, ts)
	exec(t, d, `INSERT INTO places (id, owner_kind, owner_id, kind, value, updated_at) VALUES ('p', 'course', 'c1', 'k', '{"a":1}', ?)`, ts)
	exec(t, d, `INSERT INTO incidents (id, error, kind, born, first_at, last_at) VALUES ('i1', '{}', 'cant', 'step', ?1, ?1)`, ts)
	for _, q := range []string{
		`INSERT INTO study (id, course_id, kind, started, ended) VALUES ('s1', 'c1', 'reading', '1', '2')`,
		`INSERT INTO settings (key, value, updated_at) VALUES ('chat', '{"model":"m/one","apiKey":"sk-secret-00000000000"}', '1')`,
		`INSERT INTO settings (key, value, updated_at) VALUES ('more', '{"api_key":"sk-embed-0000000000000","accessToken":"tok-1234567890","nested":{"auth":{"password":"pw-1234567890"},"list":[{"secret":"scrt-1234567890","ok":"fine"}]}}', '1')`,
		`INSERT INTO settings (key, value, updated_at) VALUES ('profile', '{"name":"Sam"}', '1')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return dir, d
}

func TestStripKeepsTheSampleAndDropsTheRest(t *testing.T) {
	ctx := context.Background()
	dir, d := fixture(t)
	file := filepath.Join(dir, "store.db")
	if err := Check(ctx, d, dir, file, nil); err == nil {
		t.Fatal("check passed on a library still holding a key")
	}
	exec(t, d, `UPDATE steps SET state = 'waiting', incident_id = 'i1', attempts = 3 WHERE id = 's-q5'`)
	// What says it is dropped must not stay in some corner of what is kept.
	const mark = "dropped0marker"
	exec(t, d, `UPDATE turns SET version_id = 'v2', remembered = json_array(json_object('text', ?1)),
		tools = json_array(json_object('tool', 'remember', 'label', ?1), json_object('tool', 'search', 'label', 'Searched')) WHERE id = 't6'`, mark)
	exec(t, d, `UPDATE turns SET about = json_object('questionId', 'q1', 'text', ?) WHERE id = 't5'`, mark)
	exec(t, d, `UPDATE documents SET state = 'writing', rounds = json_array(?) WHERE id = 'd-t6'`, mark)
	exec(t, d, `UPDATE questions SET text = ? WHERE id IN ('q1', 'q2')`, mark)
	exec(t, d, `UPDATE questions SET removed_at = '2026-05-01T00:00:00.000000000Z' WHERE id = 'q2'`)
	exec(t, d, `UPDATE finds SET earlier_id = 'q1' WHERE id = 'f-q5'`)
	exec(t, d, `UPDATE finds SET earlier_id = 'q2' WHERE id = 'f-q4'`)
	exec(t, d, `INSERT INTO pages (version_id, number, text, status) VALUES ('v2', 1, ?, 'text')`, mark)
	if _, err := d.Exec(`INSERT INTO images (id, type, ratio, data, created_at) VALUES ('unsent', 'image/png', 1, CAST(? AS BLOB), ?)`, mark, db.Now()); err != nil {
		t.Fatal(err)
	}
	exec(t, d, `UPDATE steps SET state = 'running' WHERE id = 's-q4'`)
	secrets, err := Strip(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if len(secrets) != 5 {
		t.Errorf("removed %d secret values, want 5", len(secrets))
	}
	if _, err := d.Exec(`PRAGMA journal_mode = DELETE`); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx, d, dir, file, append(secrets, mark)); err != nil {
		t.Fatal(err)
	}
	// The same file with a secret put back is caught by the byte scan.
	if err := Check(ctx, d, dir, file, []string{"courses"}); err == nil {
		t.Error("check passed with a removed secret still in the file")
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM courses`:                                           1,
		`SELECT count(*) FROM materials`:                                         1,
		`SELECT count(*) FROM versions`:                                          1,
		`SELECT count(*) FROM pages`:                                             3,
		`SELECT count(*) FROM pages_fts WHERE pages_fts MATCH 'hello'`:           3,
		`SELECT count(*) FROM sets WHERE id IN ('h3', 'h4', 'h5')`:               3,
		`SELECT count(*) FROM sets`:                                              3,
		`SELECT count(*) FROM questions`:                                         3,
		`SELECT count(*) FROM finds`:                                             3,
		`SELECT count(*) FROM turns WHERE id IN ('t3', 't4', 't5', 't6')`:        4,
		`SELECT count(*) FROM turns`:                                             4,
		`SELECT count(*) FROM documents`:                                         4,
		`SELECT count(*) FROM steps`:                                             8, // the import, 3 finds, 4 answers
		`SELECT count(*) FROM turns WHERE id = 't6' AND tools LIKE '%Searched%'`: 1,
		`SELECT count(*) FROM calls`:                                             8,
		`SELECT count(*) FROM steps WHERE state = 'stopped' AND ended_at != '' AND incident_id = ''`: 2,
		`SELECT count(*) FROM settings WHERE key = 'chat' AND value = '{"model":"m/one"}'`:           1,
		`SELECT count(*) FROM settings WHERE key = 'profile' AND value LIKE '%Sam%'`:                 1,
	} {
		if got := count(t, d, q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
	// A table nobody decided about stops the snapshot.
	if _, err := d.Exec(`CREATE TABLE later (id TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx, d, dir, file, secrets); err == nil || !strings.Contains(err.Error(), "later") {
		t.Errorf("check with an unknown table: %v", err)
	}
}

func TestCheckFailsOnAMissingPDF(t *testing.T) {
	dir, d := fixture(t)
	if _, err := Strip(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	testx.Check(t, os.Remove(filepath.Join(dir, "materials", "v1.pdf")))
	if err := Check(context.Background(), d, dir, filepath.Join(dir, "store.db"), nil); err == nil || !strings.Contains(err.Error(), "no PDF") {
		t.Fatalf("check with a material missing its PDF: %v", err)
	}
}

// snapshotTree is every file under root with its mode and size, for comparing.
func snapshotTree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		st, _ := e.Info()
		fmt.Fprintf(&b, "%s %v %d %d\n", p, st.Mode(), st.Size(), st.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestSnapshotThenSeed(t *testing.T) {
	src, d := fixture(t)
	if err := os.MkdirAll(filepath.Join(src, "cache", "pages", "v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "cache", "pages", "v1", "1.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`PRAGMA journal_mode = DELETE`); err != nil {
		t.Fatal(err)
	}
	cleanup.Close(d)
	before := snapshotTree(t, src)

	root := t.TempDir()
	snap := filepath.Join(root, "lib")
	t.Cleanup(func() { makeWritable(root) })
	if err := snapshot([]string{"-from", src, "-to", snap}); err != nil {
		t.Fatal(err)
	}
	if after := snapshotTree(t, src); after != before {
		t.Errorf("the source changed:\n%s\n--\n%s", before, after)
	}
	snapBefore := snapshotTree(t, snap)

	data := filepath.Join(root, "data")
	if err := seed([]string{data, "-from", snap}); err != nil {
		t.Fatal(err)
	}
	if after := snapshotTree(t, snap); after != snapBefore {
		t.Errorf("seeding changed the snapshot")
	}
	for _, f := range []string{"materials/v1.pdf", "cache/pages/v1/1.png"} {
		st, err := os.Stat(filepath.Join(data, f))
		if err != nil {
			t.Fatal(err)
		}
		if n := st.Sys().(*syscall.Stat_t).Nlink; n != 2 {
			t.Errorf("%s has %d links, want 2", f, n)
		}
	}
	for _, f := range []string{"store.db", "materials/v1.pdf"} {
		if st, _ := os.Stat(filepath.Join(snap, f)); st.Mode().Perm()&0o222 != 0 {
			t.Errorf("snapshot %s is writable", f)
		}
	}
	if st, _ := os.Stat(filepath.Join(data, "store.db")); st.Mode().Perm()&0o200 == 0 {
		t.Error("the seeded db is not writable")
	}
	for _, f := range []string{filepath.Join(snap, "store.db"), filepath.Join(data, "store.db")} {
		raw, _ := os.ReadFile(f)
		for _, s := range []string{"sk-secret-00000000000", "sk-embed-0000000000000", "tok-1234567890", "pw-1234567890", "scrt-1234567890"} {
			if strings.Contains(string(raw), s) {
				t.Errorf("%s holds a secret", f)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(snap, "MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	testx.Check(t, json.Unmarshal(raw, &m))
	if len(m.Courses) != 1 || len(m.Courses[0].Sets) != 3 || m.Courses[0].Turns != 4 || len(m.Courses[0].Materials) != 1 ||
		!m.Courses[0].Materials[0].Textbook || m.Courses[0].Materials[0].Title != "Book" {
		t.Errorf("the manifest is %+v", m)
	}
	// Neither what the student had removed nor a dropped assignment's sheet
	// left its file behind.
	for _, f := range []string{"v2.pdf", "v3.pdf"} {
		if exists(filepath.Join(snap, "materials", f)) {
			t.Errorf("the snapshot holds %s, whose material is dropped", f)
		}
	}
	// A second seed refuses; -force replaces; the snapshot and Jack's dir are never targets.
	if err := seed([]string{data, "-from", snap}); err == nil {
		t.Error("seed replaced a library without -force")
	}
	if err := seed([]string{"-force", data, "-from", snap}); err != nil {
		t.Errorf("seed -force: %v", err)
	}
	if err := seed([]string{"-force", snap, "-from", snap}); err == nil {
		t.Error("seed -force went into the snapshot")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(snap, link); err != nil {
		t.Fatal(err)
	}
	if err := seed([]string{"-force", link, "-from", snap}); err == nil {
		t.Error("seed -force went into the snapshot through a symlink")
	}
}

// A library with no course in it (one the new app has only just opened)
// never replaces a snapshot that has some, and an unfinished copy, with the
// key in it, is gone after the next run.
func TestSnapshotOfAnEmptyLibraryIsRefused(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	s, err := store.Open(context.Background(), filepath.Join(src, "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	cleanup.Close(s.DB)
	testx.Check(t, os.MkdirAll(filepath.Join(src, "materials"), 0o755))
	snap := filepath.Join(root, "lib")
	stale := snap + ".tmp-999999999" // above any pid
	testx.Check(t, os.MkdirAll(stale, 0o700))
	if err := snapshot([]string{"-from", src, "-to", snap}); err == nil || !strings.Contains(err.Error(), "no courses") {
		t.Errorf("snapshot of an empty library: %v", err)
	}
	if exists(snap) || exists(stale) {
		t.Error("something is left of a refused snapshot, or of an unfinished one before it")
	}
}

func TestSeedAndSnapshotGuards(t *testing.T) {
	src, d := fixture(t)
	if _, err := d.Exec(`PRAGMA journal_mode = DELETE`); err != nil {
		t.Fatal(err)
	}
	cleanup.Close(d)
	root := t.TempDir()
	t.Cleanup(func() { makeWritable(root) })
	snap := filepath.Join(root, "lib")

	// -to must be absent or an earlier snapshot.
	other := filepath.Join(root, "other")
	testx.Check(t, os.MkdirAll(other, 0o755))
	testx.Check(t, os.WriteFile(filepath.Join(other, "mine.txt"), []byte("x"), 0o644))
	if err := snapshot([]string{"-from", src, "-to", other}); err == nil {
		t.Error("snapshot replaced a directory that is not a test library")
	}
	if _, err := os.Stat(filepath.Join(other, "mine.txt")); err != nil {
		t.Error("snapshot touched a directory that is not a test library")
	}
	if err := snapshot([]string{"-from", src, "-to", filepath.Join(root, "a?b")}); err == nil {
		t.Error("snapshot accepted a path with a ?")
	}
	if err := snapshot([]string{"-from", src, "-to", snap}); err != nil {
		t.Fatal(err)
	}

	// A seed does not empty materials or caches it did not start.
	data := filepath.Join(root, "data")
	testx.Check(t, os.MkdirAll(filepath.Join(data, "materials"), 0o700))
	testx.Check(t, os.WriteFile(filepath.Join(data, "materials", "keep.pdf"), []byte("x"), 0o600))
	if err := seed([]string{data, "-from", snap}); err == nil {
		t.Error("seed went over a non-empty materials dir with no store.db")
	}
	if _, err := os.Stat(filepath.Join(data, "materials", "keep.pdf")); err != nil {
		t.Error("seed removed a file it did not own")
	}
	testx.Check(t, os.Remove(filepath.Join(data, "materials", "keep.pdf")))
	// A seed that stopped halfway (marker left) is cleared and redone.
	testx.Check(t, os.MkdirAll(filepath.Join(data, "cache", "pages"), 0o700))
	testx.Check(t, os.WriteFile(filepath.Join(data, "cache", "pages", "half"), []byte("x"), 0o600))
	testx.Check(t, os.WriteFile(filepath.Join(data, ".seeding"), nil, 0o600))
	if err := seed([]string{data, "-from", snap}); err != nil {
		t.Fatalf("seed after an interrupted seed: %v", err)
	}
	if exists(filepath.Join(data, ".seeding")) || exists(filepath.Join(data, "cache", "pages", "half")) {
		t.Error("an interrupted seed's leftovers remain")
	}

	// The environment's data dirs are protected, and so are odd paths.
	t.Setenv("PSET_DATA", filepath.Join(root, "env"))
	if err := seed([]string{"-force", filepath.Join(root, "env"), "-from", snap}); err == nil {
		t.Error("seed went into $PSET_DATA")
	}
	t.Setenv("PSET_DATA", "")
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg"))
	if err := seed([]string{"-force", filepath.Join(root, "xdg", "pset"), "-from", snap}); err == nil {
		t.Error("seed went into $XDG_DATA_HOME/pset")
	}
	if err := seed([]string{filepath.Join(root, "d#1"), "-from", snap}); err == nil {
		t.Error("seed accepted a path with a #")
	}

	// A refresh leaves the files a seeded worktree shares read-only.
	if err := snapshot([]string{"-from", src, "-to", snap}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{filepath.Join(data, "materials", "v1.pdf"), filepath.Join(snap, "materials", "v1.pdf")} {
		if st, err := os.Stat(f); err != nil || st.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s is writable or missing after a refresh (%v)", f, err)
		}
	}
}
