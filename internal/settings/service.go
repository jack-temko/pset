// Package settings is the Settings screen's engine: the OpenRouter key, the
// student's name, Reset, and About. The health checks are internal/health.
package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/condition"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/store"
)

// Dialer tries a key for real. The live one speaks to OpenRouter; tests
// swap in a fake.
type Dialer interface {
	// Chat sends a one-token request to OpenRouter with this key.
	Chat(ctx context.Context, apiKey string) error
}

// Library is what Reset's dry run needs to count.
type Library interface {
	Count(ctx context.Context) (books, pages int, err error)
}

// Config is what the service is built from.
type Config struct {
	// DB is the old database, which Reset empties too until the cut-over
	// deletes it (track 9 of ideas/backend-courses.md).
	DB *sql.DB
	// Store is the new backend's store: the key and the name are kept in
	// its settings table, and Reset empties it.
	Store      *store.Store
	DataDir    string
	DBPath     string
	Version    string
	Migrations []db.Migration // every feature's, for the database check and Reset
	Dialer     Dialer
	Library    Library
	// StorePath is the store's file: open, so Reset empties it in place.
	StorePath string
	// Halted runs Reset's wipe with no step running (runner.Halted).
	Halted func(ctx context.Context, wipe func() error) error
	// Checked, when set, is told Reset is done: what PSet depends on is
	// checked again, as on a first launch.
	Checked func()
	// Heal, when set, is told a condition holds again: a key was saved. The step runner runs what waited on it.
	Heal func(ctx context.Context, condition condition.ID)
}

// heal tells the runner each condition holds again.
func (s *Service) heal(ctx context.Context, ids ...condition.ID) {
	if s.c.Heal == nil {
		return
	}
	for _, id := range ids {
		s.c.Heal(ctx, id)
	}
}

// Service keeps the student's settings: the name, the keys and the health of what PSet needs.
type Service struct {
	c Config
	// mu is held as a key is written and as Reset empties the store, and
	// resets counts the resets: a key still being tested as PSet is reset
	// must not be saved into the fresh one.
	mu     sync.Mutex
	resets int
}

// New builds the service.
func New(c Config) *Service { return &Service{c: c} }

// SetLibrary connects Reset's dry run once the library exists: the
// library is built after settings, because it reads its connections here.
func (s *Service) SetLibrary(l Library) { s.c.Library = l }

// Get returns what the page shows: the saved key, and the models PSet
// uses with it.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	out := Settings{Models: models()}
	var c chatRow
	saved, err := load(ctx, s.c.Store.DB, keyChat, &c)
	if err != nil {
		return Settings{}, err
	}
	out.APIKey, out.Ready.Key = c.APIKey, saved && c.APIKey != ""
	if _, err = load(ctx, s.c.Store.DB, keyProfile, &out.Profile); err != nil {
		return Settings{}, err
	}
	return out, nil
}

// chatRow is the saved key.
type chatRow struct {
	APIKey string `json:"apiKey"`
}

// models is each job and its model, for the page to say.
func models() []ModelUse {
	out := make([]ModelUse, len(llm.Jobs))
	for i, j := range llm.Jobs {
		out[i] = ModelUse{Job: j.Name, Model: j.Model}
	}
	return out
}

// maxName keeps a name a name.
const maxName = 60

// SaveProfile stores who's studying. There is nothing to test, so it
// writes straight away.
func (s *Service) SaveProfile(ctx context.Context, p Profile) (Profile, error) {
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	if len([]rune(p.Name)) > maxName {
		return Profile{}, nameTooLong.New("max", strconv.Itoa(maxName)).OnField("name")
	}
	return p, save(ctx, s.c.Store.DB, keyProfile, p)
}

// Name is what the tutor calls the student; empty when they haven't said.
func (s *Service) Name(ctx context.Context) string {
	var p Profile
	_, err := load(ctx, s.c.Store.DB, keyProfile, &p)
	cleanup.Log("settings: read the profile", err)
	return p.Name
}

// LLM is the connections, for the features that call models: OpenRouter
// with the saved key and the Writer's model, once a key is saved, and the
// local Ollama always. Without a key the chat side is blank, so llm.Config's
// Ready methods say what can run.
func (s *Service) LLM(ctx context.Context) (llm.Config, error) {
	cur, err := s.Get(ctx)
	if err != nil {
		return llm.Config{}, err
	}
	c := llm.Config{EmbedEndpoint: llm.EmbedEndpoint, EmbedModel: llm.EmbedModel}
	if cur.Ready.Key {
		c.ChatEndpoint, c.APIKey, c.ChatModel = llm.OpenRouter, cur.APIKey, llm.Writer.Model
	}
	return c, nil
}

// probeTimeout keeps Test from hanging on a connection that opens and
// then says nothing.
const probeTimeout = 60 * time.Second

// Test tries a key and writes nothing.
func (s *Service) Test(ctx context.Context, in KeyInput) (TestResult, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	key := strings.TrimSpace(in.APIKey)
	if key == "" {
		return TestResult{}, keyEmpty.New().OnField("apiKey")
	}
	if err := s.c.Dialer.Chat(ctx, key); err != nil {
		return TestResult{}, explain(err)
	}
	return TestResult{Detail: "Connected"}, nil
}

// Save tests a key, and writes it only if the test passes: what's stored
// always worked when it was stored.
func (s *Service) Save(ctx context.Context, in KeyInput) (SaveResult, error) {
	s.mu.Lock()
	began := s.resets
	s.mu.Unlock()
	r, err := s.Test(ctx, in)
	if err != nil {
		return SaveResult{}, err
	}
	if err := s.write(ctx, began, chatRow{APIKey: strings.TrimSpace(in.APIKey)}); err != nil {
		return SaveResult{}, err
	}
	// A key that passed its test is accepted and its account has credit.
	s.heal(ctx, condition.IDKey, condition.IDCredit)
	cur, err := s.Get(ctx)
	return SaveResult{Settings: cur, Detail: r.Detail}, err
}

// write keeps a key that passed its test, unless PSet was reset since the
// test began.
func (s *Service) write(ctx context.Context, began int, row chatRow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resets != began {
		return resetMeanwhile.New().OnField("apiKey")
	}
	return save(ctx, s.c.Store.DB, keyChat, row)
}

// explain turns a failed test into what to do about it: the cause is in the
// chain (a refused key, no credit, no connection), and the notice points at
// the key field.
func explain(err error) error {
	var cause *errs.Error
	if !errors.As(err, &cause) {
		var ne net.Error
		var ue *url.Error
		if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) || errors.As(err, &ue) {
			err = llm.ModelUnreachable.Wrap(err)
		}
	}
	return testFailed.Wrap(err).OnField("apiKey")
}

// About is the version and where the data lives.
func (s *Service) About() About { return About{Version: s.c.Version, DataDir: s.c.DataDir} }

// ResetCounts is Reset's dry run.
func (s *Service) ResetCounts(ctx context.Context) (ResetCounts, error) {
	var n ResetCounts
	if s.c.Library != nil {
		var err error
		if n.Books, n.Pages, err = s.c.Library.Count(ctx); err != nil {
			return ResetCounts{}, err
		}
	}
	// What the student can see: a removed course takes what is in it along.
	err := s.c.Store.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM courses c WHERE `+store.Visible(change.ResourceCourse, "c.id")+`),
		(SELECT count(*) FROM materials m WHERE `+store.Visible(change.ResourceMaterial, "m.id")+`),
		(SELECT count(*) FROM sets t WHERE `+store.Visible(change.ResourceSet, "t.id")+`)`).
		Scan(&n.Courses, &n.Materials, &n.Sets)
	return n, errs.Database.Of(err)
}

// Reset is a fresh install: every step stops, both databases are emptied to
// what a first launch makes (the key and the name go with the store), and
// every file in the data directory except the open databases goes.
func (s *Service) Reset(ctx context.Context) error {
	err := s.c.Halted(ctx, func() error {
		// Once it has begun, it ends: a page closed half way through must
		// not leave files with no database behind.
		ctx := context.WithoutCancel(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.resets++
		if err := s.c.Store.Wipe(ctx); err != nil {
			return fmt.Errorf("wipe the store: %w", err)
		}
		if err := db.Wipe(ctx, s.c.DB, s.c.Migrations, nil, nil); err != nil {
			return fmt.Errorf("wipe database: %w", err)
		}
		return s.clearFiles()
	})
	if err == nil && s.c.Checked != nil {
		s.c.Checked()
	}
	return err
}

// clearFiles removes everything in the data directory but the open databases.
func (s *Service) clearFiles() error {
	entries, err := os.ReadDir(s.c.DataDir)
	if err != nil {
		return errs.Disk.Wrap(err)
	}
	keep := map[string]bool{}
	for _, path := range []string{s.c.DBPath, s.c.StorePath} {
		base := filepath.Base(path)
		keep[base], keep[base+"-wal"], keep[base+"-shm"] = true, true, true
	}
	for _, e := range entries {
		if keep[e.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(s.c.DataDir, e.Name())); err != nil {
			return errs.Disk.Wrap(err)
		}
	}
	return nil
}
