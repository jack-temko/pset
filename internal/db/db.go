// Package db opens PSet's one SQLite database and applies the features'
// migrations. It knows no feature's tables: each feature hands in its own
// migrations, in dependency order, and this package only keeps the ledger.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/errs"
)

// Every connection gets these. Foreign keys are what make a book's removal
// take its homework and turns with it. A transaction takes the write lock
// when it begins (_txlock=immediate), so it waits its turn behind a job's
// write rather than failing at once (SQLITE_BUSY_SNAPSHOT) when it reads
// and then writes.
const pragmas = "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"

// Open opens (creating if needed) the database at path. Each extra is one
// more pragma for every connection, as "name(value)".
func Open(path string, extra ...string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	dsn := fmt.Sprintf("file:%s?%s", path, pragmas)
	for _, p := range extra {
		dsn += "&_pragma=" + p
	}
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	if err := d.Ping(); err != nil {
		cleanup.Close(d)
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return d, nil
}

// Migration is one schema step. Name is unique across the app and is what
// the ledger records, so it never changes once shipped ("library/1").
type Migration struct {
	Name string
	SQL  string
	// Do, if set, runs after SQL in the same transaction: for a change
	// that needs code, like splitting stored text into runs.
	Do func(ctx context.Context, tx *sql.Tx) error
}

const ledger = `CREATE TABLE IF NOT EXISTS schema_migrations (
	name       TEXT PRIMARY KEY,
	applied_at TEXT NOT NULL
)`

// Migrate applies every migration not yet in the ledger, in the order
// given, each in its own transaction.
func Migrate(ctx context.Context, d *sql.DB, migs []Migration) error {
	if _, err := d.ExecContext(ctx, ledger); err != nil {
		return errs.Database.Wrap(err)
	}
	for _, m := range migs {
		var n int
		if err := d.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE name = ?`, m.Name).Scan(&n); err != nil {
			return errs.Database.Wrap(err)
		}
		if n > 0 {
			continue
		}
		if err := Tx(ctx, d, func(tx *sql.Tx) error { return apply(ctx, tx, m) }); err != nil {
			return err
		}
	}
	return nil
}

// apply runs one migration and writes it in the ledger.
func apply(ctx context.Context, tx *sql.Tx, m Migration) error {
	if m.SQL != "" {
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return fmt.Errorf("migration %s: %w", m.Name, errs.Database.Wrap(err))
		}
	}
	if m.Do != nil {
		if err := m.Do(ctx, tx); err != nil {
			return fmt.Errorf("migration %s: %w", m.Name, err)
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`,
		m.Name, time.Now().UTC().Format(time.RFC3339))
	return errs.Database.Of(err)
}

// Pending names the migrations not yet applied.
func Pending(ctx context.Context, d *sql.DB, migs []Migration) ([]string, error) {
	if _, err := d.ExecContext(ctx, ledger); err != nil {
		return nil, errs.Database.Wrap(err)
	}
	var out []string
	for _, m := range migs {
		var n int
		if err := d.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE name = ?`, m.Name).Scan(&n); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		if n == 0 {
			out = append(out, m.Name)
		}
	}
	return out, nil
}

// Wipe drops every table, the ledger included, and migrates afresh: the
// database a first launch would create. It is one transaction, so no one
// sees a database with no tables, and a wipe that fails leaves everything
// as it was. before and after, when given, run in it before anything is
// dropped and last.
func Wipe(ctx context.Context, d *sql.DB, migs []Migration, before, after func(*sql.Tx) error) error {
	conn, err := d.Conn(ctx)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	defer cleanup.Close(conn)
	// Off while it drops, so the order doesn't matter, and only settable
	// outside a transaction. The connection goes back to the pool, so it is
	// on again however this ends.
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return errs.Database.Wrap(err)
	}
	defer func() {
		_, err := conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys = ON`)
		cleanup.Log("db: foreign keys on again after a wipe", err)
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	if err := wipe(ctx, tx, migs, before, after); err != nil {
		cleanup.Rollback(tx)
		return err
	}
	if err := tx.Commit(); err != nil {
		return errs.Database.Wrap(err)
	}
	// What was there is gone from the file too, not only from the tables. The
	// wipe is done by now, whatever this says: failing here would have a
	// caller stop halfway through a reset.
	_, err = conn.ExecContext(ctx, `VACUUM`)
	cleanup.Log("db: shrink the file after a wipe", err)
	return nil
}

func wipe(ctx context.Context, tx *sql.Tx, migs []Migration, before, after func(*sql.Tx) error) error {
	if before != nil {
		if err := before(tx); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			cleanup.Close(rows)
			return errs.Database.Wrap(err)
		}
		tables = append(tables, t)
	}
	cleanup.Close(rows)
	if err := rows.Err(); err != nil {
		return errs.Database.Wrap(err)
	}
	for _, t := range tables {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS "%s"`, t)); err != nil {
			return errs.Database.Wrap(err)
		}
	}
	if _, err := tx.ExecContext(ctx, ledger); err != nil {
		return errs.Database.Wrap(err)
	}
	for _, m := range migs {
		if err := apply(ctx, tx, m); err != nil {
			return err
		}
	}
	if after == nil {
		return nil
	}
	return after(tx)
}

// Tx runs fn in a transaction, committing when it returns nil.
func Tx(ctx context.Context, d *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	if err := fn(tx); err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			err = errors.Join(err, rerr)
		}
		return err
	}
	return errs.Database.Of(tx.Commit())
}

// Stamp is the one timestamp format the database stores: UTC, RFC 3339,
// with all nine digits of nanoseconds, so stamps compare correctly as
// strings (in SQL and in the client).
const Stamp = "2006-01-02T15:04:05.000000000Z07:00"

// Now is the current time as a stamp.
func Now() string { return At(time.Now()) }

// At is a time as a stamp.
func At(t time.Time) string { return t.UTC().Format(Stamp) }

// keepBackups is how many database backups are kept.
const keepBackups = 3

// BackupBeforeMigrating copies the database aside, to dir/backups, when
// migrations are about to change one that already has data (a first start has
// nothing to protect). The copy is a consistent snapshot (VACUUM INTO), named
// for when it was made and the version that is about to change the schema,
// and only the newest few are kept. It returns where the copy went, or "" when
// nothing needed backing up.
func BackupBeforeMigrating(ctx context.Context, d *sql.DB, migs []Migration, dir, version string) (string, error) {
	pending, err := Pending(ctx, d, migs)
	if err != nil {
		return "", err
	}
	if len(pending) == 0 || len(pending) == len(migs) {
		return "", nil
	}
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o700); err != nil {
		return "", errs.Disk.Wrap(err)
	}
	name := "pset-" + time.Now().UTC().Format("20060102-150405") + "-before-" + safeLabel(version) + ".db"
	path := filepath.Join(backups, name)
	if _, err := d.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return "", fmt.Errorf("backing up the database: %w", err)
	}
	pruneBackups(backups)
	return path, nil
}

// safeLabel keeps a version fit to go in a file name.
func safeLabel(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		}
		return '_'
	}, s)
}

// pruneBackups deletes all but the newest few (the names sort by time).
func pruneBackups(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "pset-") && strings.HasSuffix(e.Name(), ".db") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > keepBackups {
		cleanup.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}
