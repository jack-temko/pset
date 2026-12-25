package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/store"
)

// setsPerCourse and turnsPerCourse are how many of each course's assignments
// and Ask questions the snapshot keeps, the newest.
const (
	setsPerCourse  = 3
	turnsPerCourse = 4
)

// dropped are the tables the snapshot empties.
var dropped = []string{"memories", "reads", "study", "places", "incidents", "actions", "changes", "change_ctx"}

// kept are the tables the snapshot keeps (pages_fts and its shadow tables
// with them). Check refuses any table in neither list, so a table a new
// migration adds stops the snapshot until someone decides what to do with it.
var kept = []string{
	"courses", "materials", "versions", "pages", "embeddings", "sections", "sets", "questions", "finds", "readings",
	"documents", "turns", "images", "conditions", "steps", "calls", "settings", "schema_migrations",
}

func isKept(name string) bool {
	if strings.HasPrefix(name, "pages_fts") || strings.HasPrefix(name, "sqlite_") {
		return true
	}
	for _, k := range kept {
		if k == name {
			return true
		}
	}
	for _, k := range dropped {
		if k == name {
			return true
		}
	}
	return false
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// longAgo is when the snapshot says the things it drops were removed, so
// the store's own purge takes them and all that is theirs.
const longAgo = "2000-01-01T00:00:00.000000000Z"

// settled are the states of a step nothing runs by itself.
const settled = `'done', 'out_of_date', 'not_asked', 'stopped'`

// pastNewest selects the ids of a table's rows past the newest n of each course.
func pastNewest(table string, n int) string {
	return fmt.Sprintf(`SELECT id FROM (
		SELECT id, row_number() OVER (PARTITION BY course_id ORDER BY created_at DESC, id DESC) AS n FROM %s WHERE removed_at = ''
	) WHERE n > %d`, table, n)
}

// Strip removes from an open copy of a library everything the test library
// does not keep: the dropped tables, every assignment past the newest three
// of its course, all but its newest four Ask questions, whatever the student
// had removed, the words of memories in what is kept, and every secret in
// settings. It marks them removed long ago and runs the store's own purge, so
// what goes with a thing (its problems, finds, guides, steps and calls) is
// what goes with it in the app. A step that was not done is left stopped, so
// a copy opened with a key calls no model until someone asks. It returns the
// secret values it removed, for Check to look for; never print them.
func Strip(ctx context.Context, d *sql.DB) ([]string, error) {
	s := store.New(d)
	const goneQuestion = `SELECT q.id FROM questions q JOIN sets t ON t.id = q.set_id WHERE q.removed_at != '' OR t.removed_at != ''`
	marks := []string{
		`UPDATE sets SET removed_at = '` + longAgo + `' WHERE id IN (` + pastNewest("sets", setsPerCourse) + `)`,
		`UPDATE turns SET removed_at = '` + longAgo + `' WHERE id IN (` + pastNewest("turns", turnsPerCourse) + `)`,
		`UPDATE memories SET removed_at = '` + longAgo + `'`,
		// A sheet goes with its assignments, unless it is a textbook too.
		`UPDATE materials SET removed_at = '` + longAgo + `' WHERE id IN (SELECT sheet_id FROM sets WHERE removed_at != '' UNION SELECT sheet_id FROM reads)
			AND id NOT IN (SELECT sheet_id FROM sets WHERE removed_at = '')
			AND id NOT IN (SELECT m.id FROM materials m JOIN versions v ON v.id = m.version_id WHERE ` + store.MaterialTextbook + `)`,
		`UPDATE reads SET removed_at = '` + longAgo + `'`,
		// The purge keeps what something else refers to: a kept problem may
		// have been found in one that goes, an answer cite a book that does.
		`UPDATE finds SET earlier_id = '' WHERE earlier_id IN (` + goneQuestion + `)`,
		`UPDATE turns SET version_id = '' WHERE version_id IN (SELECT v.id FROM versions v JOIN materials m ON m.id = v.material_id WHERE m.removed_at != '')`,
		// Memories are said again where they were saved.
		`UPDATE turns SET remembered = '[]', tools = (SELECT json_group_array(json(value)) FROM json_each(turns.tools) WHERE json_extract(value, '$.tool') != 'remember')`,
		// A question about a problem quotes it.
		`UPDATE turns SET about = 'null' WHERE json_extract(about, '$.questionId') != '' AND json_extract(about, '$.questionId') NOT IN (
			SELECT q.id FROM questions q JOIN sets t ON t.id = q.set_id WHERE q.removed_at = '' AND t.removed_at = '')`,
		`UPDATE documents SET rounds = '[]', state = iif(state = 'writing', 'stopped', state)`,
		`UPDATE places SET value = '{}'`,
		`UPDATE incidents SET state = 'dismissed', resolved_at = '` + longAgo + `'`,
		`UPDATE steps SET state = 'stopped', incident_id = '', retry_at = '', ended_at = iif(ended_at = '', created_at, ended_at)
			WHERE state NOT IN (` + settled + `)`,
	}
	for _, t := range []string{"courses", "materials", "sets", "questions", "finds", "readings", "turns"} {
		marks = append(marks, `UPDATE `+t+` SET removed_at = '`+longAgo+`' WHERE removed_at != ''`)
	}
	if err := s.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, q := range marks {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("mark what is not kept: %w", err)
	}
	if err := s.Purge(ctx, time.Now()); err != nil {
		return nil, fmt.Errorf("purge: %w", err)
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer cleanup.Rollback(tx)
	// Kept by no thing, so the purge leaves them: time spent, and the log,
	// which holds the words of what is gone.
	for _, q := range []string{
		`DELETE FROM study`, `DELETE FROM actions`, `DELETE FROM changes`,
		// Pictures added to a question that was never sent.
		`DELETE FROM images WHERE turn_id IS NULL`,
		// The search index keeps the words of deleted pages until it merges.
		`INSERT INTO pages_fts (pages_fts) VALUES ('optimize')`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return nil, fmt.Errorf("%s: %w", q, err)
		}
	}
	secrets, err := stripSecrets(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("remove secrets: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	_, err = d.ExecContext(ctx, `VACUUM`)
	return secrets, err
}

// secretWords mark a settings field as a secret by its name, wherever it
// sits in a row (chat, embeddings or profile) and however deep, so an older
// or newer shape of a row is covered too. The non-secret choices (models,
// endpoints, the name) stay.
var secretWords = []string{"key", "secret", "token", "password", "auth", "credential"}

func isSecret(field string) bool {
	f := strings.ToLower(field)
	for _, w := range secretWords {
		if strings.Contains(f, w) {
			return true
		}
	}
	return false
}

// minSecret is the shortest removed value Check looks for in the file; a
// shorter one would match by chance.
const minSecret = 8

// skPattern is what an OpenRouter or OpenAI style key looks like. It starts
// at a word edge, so the "ask-<id>" session ids in calls are not taken for one.
var skPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9])sk-[A-Za-z0-9_-]{16,}`)

// skPrefixed is a key with a known provider prefix (sk-or-, sk-ant-, sk-proj-),
// matched wherever it sits, even right after another letter.
var skPrefixed = regexp.MustCompile(`sk-(?:or|ant|proj)-[A-Za-z0-9_-]{16,}`)

// scrub removes every secret-named field from a decoded JSON value, at any
// depth, and appends the strings it removed to out.
func scrub(v any, out *[]string) (any, bool) {
	changed := false
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if isSecret(k) {
				collect(x, out)
				delete(t, k)
				changed = true
				continue
			}
			if nx, c := scrub(x, out); c {
				t[k] = nx
				changed = true
			}
		}
	case []any:
		for i, x := range t {
			if nx, c := scrub(x, out); c {
				t[i] = nx
				changed = true
			}
		}
	}
	return v, changed
}

func collect(v any, out *[]string) {
	switch t := v.(type) {
	case string:
		if len(t) >= minSecret {
			*out = append(*out, t)
		}
	case map[string]any:
		for _, x := range t {
			collect(x, out)
		}
	case []any:
		for _, x := range t {
			collect(x, out)
		}
	}
}

func secretsLeft(v any, path string, out *[]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if isSecret(k) {
				*out = append(*out, path+"."+k)
				continue
			}
			secretsLeft(x, path+"."+k, out)
		}
	case []any:
		for i, x := range t {
			secretsLeft(x, fmt.Sprintf("%s[%d]", path, i), out)
		}
	}
}

func settingRows(ctx context.Context, q queryer) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func stripSecrets(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := settingRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	var secrets []string
	for row, raw := range rows {
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			continue
		}
		v, changed := scrub(v, &secrets)
		if !changed {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET value = ? WHERE key = ?`, string(b), row); err != nil {
			return nil, err
		}
	}
	return secrets, nil
}

// Check verifies a stripped library: d is its open database, file the path of
// that database and dir the folder holding materials/. It fails on a table
// the snapshot has no decision about, a secret-named field left in settings,
// a row in a dropped table, a course with more than three assignments or four
// questions, a step mid-way, a material's version without its PDF, and any of
// the removed secrets (or a key-shaped "sk-" string) in the database file's
// bytes. d must have no WAL pending, or the file scan misses what is in it.
func Check(ctx context.Context, d *sql.DB, dir, file string, secrets []string) error {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	tables, err := d.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return err
	}
	for tables.Next() {
		var name string
		if err := tables.Scan(&name); err != nil {
			cleanup.Close(tables)
			return err
		}
		if !isKept(name) {
			fail("table %s is in neither the keep nor the drop list", name)
		}
	}
	cleanup.Close(tables)

	rows, err := settingRows(ctx, d)
	if err != nil {
		return err
	}
	for row, raw := range rows {
		var v any
		if isSecret(row) || json.Unmarshal([]byte(raw), &v) != nil {
			fail("settings %s is a secret by its name, or not JSON to look in", row)
			continue
		}
		var left []string
		secretsLeft(v, row, &left)
		for _, f := range left {
			fail("settings %s is still there", f)
		}
	}

	none := func(q, format string, args ...any) error {
		var n int
		if err := d.QueryRowContext(ctx, q).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			fail("%d "+format, append([]any{n}, args...)...)
		}
		return nil
	}
	for _, t := range dropped {
		if err := none("SELECT count(*) FROM "+t, "rows in %s", t); err != nil {
			return err
		}
	}
	for t, most := range map[string]int{"sets": setsPerCourse, "turns": turnsPerCourse} {
		if err := none("SELECT count(*) FROM ("+pastNewest(t, most)+")", "%s past the newest %d of their course", t, most); err != nil {
			return err
		}
	}
	for q, what := range map[string]string{
		`SELECT count(*) FROM steps WHERE state NOT IN (` + settled + `) OR incident_id != ''`:                "steps would run by themselves, or wait on something",
		`SELECT count(*) FROM images WHERE turn_id IS NULL`:                                                   "pictures were never sent",
		`SELECT count(*) FROM turns WHERE remembered != '[]'`:                                                 "answers hold memories",
		`SELECT count(*) FROM turns, json_each(turns.tools) WHERE json_extract(value, '$.tool') = 'remember'`: "tool lines hold memories",
		`SELECT count(*) FROM materials m WHERE m.removed_at != ''
			AND NOT EXISTS (SELECT 1 FROM versions v JOIN finds f ON f.version_id = v.id WHERE v.material_id = m.id)
			AND NOT EXISTS (SELECT 1 FROM versions v JOIN questions q ON q.boxed_version_id = v.id WHERE v.material_id = m.id)
			AND NOT EXISTS (SELECT 1 FROM sets t WHERE t.sheet_id = m.id)`: "removed materials are still there, used by nothing kept",
		`SELECT count(*) FROM documents WHERE rounds != '[]'`: "documents hold a writing's notes",
	} {
		if err := none(q, what); err != nil {
			return err
		}
	}
	// A material someone removed stays only while a kept problem was found
	// in it or an assignment read from it; nothing else removed is there.
	for _, t := range []string{"courses", "sets", "questions", "finds", "readings", "turns"} {
		if err := none("SELECT count(*) FROM "+t+" WHERE removed_at != ''", "removed %s are still there", t); err != nil {
			return err
		}
	}
	vrows, err := d.QueryContext(ctx, `SELECT id FROM versions`)
	if err != nil {
		return err
	}
	for vrows.Next() {
		var id string
		if err := vrows.Scan(&id); err != nil {
			cleanup.Close(vrows)
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, "materials", id+".pdf")); err != nil {
			fail("version %s has no PDF", id)
		}
	}
	cleanup.Close(vrows)

	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	for _, s := range secrets {
		if bytes.Contains(raw, []byte(s)) {
			fail("a removed secret is still in %s", filepath.Base(file))
		}
	}
	if skPattern.Match(raw) || skPrefixed.Match(raw) {
		fail("a key-shaped string (sk-...) is in %s", filepath.Base(file))
	}
	if len(errs) > 0 {
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		return errors.New("check failed: " + strings.Join(msgs, "; "))
	}
	return nil
}
