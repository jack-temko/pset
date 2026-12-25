// Package runner runs every piece of PSet's background work as steps
// (ideas/backend-courses-grill.md, D3 and D4): a material's import, a
// question's find, figures, guide and check, a set's ranking, an Ask
// turn's answer. A step's state is a row in the store's steps table, logged
// like any change, so the page sees each step as it moves. What a step
// makes lives in its own table.
//
// The runner owns, once, what each feature used to write for itself: order,
// limits per model, retry, resume after a restart, failure as an incident,
// healing when a cause is gone, going out of date when an input changes, and
// keying model calls to the step that made them.
package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/condition"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
)

// Handler is one kind of step.
type Handler struct {
	Name step.Name
	// After names the steps of the same subject that must be done first.
	// Nil is every step before this one in its pipeline.
	After []step.Name
	// Lazy steps are made not_asked and run only once asked for (Ask): a
	// guide is written three ahead, or when its problem is opened (D9).
	// When their inputs change after they ran, they go out_of_date and
	// wait to be asked again (D6); an eager step just runs again.
	Lazy bool
	// With names the step a lazy one goes with (a guide's check): once that
	// one is done, this one is done on the same inputs, on its way, or
	// failed. The runner asks for it whenever it is neither, however the
	// two came apart (settleLazy). Its Input is the same as that step's.
	With step.Name
	// Model is the limit the step counts against (DefaultLimit when not in
	// the runner's limits). Steps calling one model share its limit.
	Model string
	// Input hashes what the step reads, from committed data. A done step
	// whose inputs hash the same is never run again. Nil: no inputs to
	// watch.
	Input func(ctx context.Context, d *sql.DB, subjectID string) (string, error)
	// Run does the work. It gets the model client from run.Client, writes
	// what it makes through run.Write, keys its model calls with
	// run.Request, and says what it is doing with run.Activity. A failure's
	// catalog kind decides what happens next.
	Run func(ctx context.Context, run *Run) error
	// Stopped marks what the step was making as stopped, when Stop stops it
	// and again once its run has ended, however it did (PSet closing first
	// included), since a run can still save as Stop lands. In the same write
	// as the step's own state, so the two never disagree for good. Nil:
	// nothing to mark.
	Stopped func(ctx context.Context, tx *sql.Tx, subjectID string) error
}

// Pipeline is the steps of one kind of subject, in order.
type Pipeline struct {
	Kind  change.Resource
	Steps []Handler
}

// DefaultLimit is how many steps of one model run at once when the runner
// is given no limit for it.
const DefaultLimit = 2

// Tries is how many times a passing failure is tried before it is said.
const Tries = 3

// Options are what main gives the runner, once.
type Options struct {
	// Limits are steps at once per model.
	Limits map[string]int
	// Key is the OpenRouter key saved now, blank when none is. The model
	// client is built once from it and reads it for every call.
	Key func(context.Context) (string, error)
	// BaseURL is where the client sends chat requests: OpenRouter, or a
	// test's server.
	BaseURL string
	// DataDir is the data folder: a permission refused under it means the
	// folder is the trouble (condition data_folder).
	DataDir string
}

// Runner schedules and runs steps.
type Runner struct {
	store  *store.Store
	pipes  map[change.Resource]Pipeline
	limits map[string]int
	key    func(context.Context) (string, error)
	client *llm.Client
	// Now is the clock and Backoff the waits before a passing failure is
	// tried again, after the first, second, ... failure. Tests set both.
	Now     func() time.Time
	Backoff []time.Duration
	// SettleRetry is the wait before writing how a run ended is tried again,
	// after that write failed.
	SettleRetry time.Duration
	// Probe is how often a step waiting on credit or the provider is let
	// run, to find out whether it is back.
	Probe time.Duration

	dataDir string
	wake    chan struct{}

	mu      sync.Mutex
	running map[string]*running // by step id
	busy    map[string]int      // running steps per model
	broken  map[string]bool     // conditions known not to hold
	// healed counts each condition's Holds, so a run that fails for want
	// of a condition can tell it came back while the run was going.
	healed map[string]int
	// brought counts those that were someone bringing it back (a key saved,
	// Try again), not a call that worked.
	brought map[string]int
	// forced is the development switch's errors, by step name: the next
	// runs of that step fail with them (A5 of ideas/errors-grill.md).
	forced map[step.Name]forcing
	// failing, in tests, runs inside a failure's write, after it has
	// decided to wait on a condition and before it commits.
	failing func()
	wg      sync.WaitGroup
}

type running struct {
	cancel  context.CancelCauseFunc
	handler *Handler
}

// New is a runner for the given pipelines.
func New(s *store.Store, o Options, pipes ...Pipeline) *Runner {
	if o.BaseURL == "" {
		o.BaseURL = llm.OpenRouter
	}
	if o.Key == nil {
		o.Key = func(context.Context) (string, error) { return "", nil }
	}
	r := &Runner{
		store: s, pipes: map[change.Resource]Pipeline{}, limits: o.Limits,
		key: o.Key, client: llm.NewKeyed(o.BaseURL, o.Key),
		Now:         time.Now,
		Backoff:     []time.Duration{8 * time.Second, 30 * time.Second, 2 * time.Minute},
		SettleRetry: time.Second,
		Probe:       5 * time.Minute,
		dataDir:     o.DataDir,
		wake:        make(chan struct{}, 1),
		running:     map[string]*running{}, busy: map[string]int{}, broken: map[string]bool{}, healed: map[string]int{}, brought: map[string]int{},
	}
	for _, p := range pipes {
		r.pipes[p.Kind] = p
	}
	return r
}

// forcing is an error the next runs of a step fail with, and how many.
type forcing struct {
	entry *errs.Entry
	times int
}

// Force makes the next times runs of the named step fail with entry, so
// every state can be looked at on a real screen; times 0 stops it. For
// development only: the route that calls it is built only with the dev
// tag (A5). A step no pipeline on the runner has is refused, so a typo
// does not silently force nothing.
func (r *Runner) Force(name step.Name, entry *errs.Entry, times int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasStep(name) {
		return errs.Gone.New("thing", "step")
	}
	if r.forced == nil {
		r.forced = map[step.Name]forcing{}
	}
	if times <= 0 {
		delete(r.forced, name)
		return nil
	}
	r.forced[name] = forcing{entry, times}
	return nil
}

// hasStep is whether a pipeline on the runner has the named step. The
// caller holds r.mu.
func (r *Runner) hasStep(name step.Name) bool {
	for _, p := range r.pipes {
		for _, h := range p.Steps {
			if h.Name == name {
				return true
			}
		}
	}
	return false
}

// forcedFor takes one forced failure for a step, if there is one.
func (r *Runner) forcedFor(name step.Name) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.forced[name]
	if !ok {
		return nil
	}
	if f.times--; f.times <= 0 {
		delete(r.forced, name)
	} else {
		r.forced[name] = f
	}
	return f.entry.New()
}

// Add puts a pipeline on the runner, before Run: a feature that starts its
// subjects' steps through the runner is built with it, then hands it its
// pipeline.
func (r *Runner) Add(p Pipeline) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pipes[p.Kind] = p
}

func (r *Runner) handler(kind change.Resource, name step.Name) (*Handler, int, bool) {
	p, ok := r.pipes[kind]
	if !ok {
		return nil, 0, false
	}
	for i := range p.Steps {
		if p.Steps[i].Name == name {
			return &p.Steps[i], i, true
		}
	}
	return nil, 0, false
}

// after is the names h waits for.
func (r *Runner) after(kind change.Resource, h *Handler, pos int) []step.Name {
	if h.After != nil {
		return h.After
	}
	var out []step.Name
	for _, prev := range r.pipes[kind].Steps[:pos] {
		out = append(out, prev.Name)
	}
	return out
}

// Wake tells the runner there may be work: call it after the commit that
// made some (the store's write, which Start and Ask run inside of).
func (r *Runner) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Start makes the steps of a new subject, inside the caller's store.Write:
// eager ones waiting, lazy ones not asked. Call Wake after the commit.
func (r *Runner) Start(ctx context.Context, tx *sql.Tx, kind change.Resource, id string) error {
	p, ok := r.pipes[kind]
	if !ok {
		return errs.Data.Wrap(fmt.Errorf("runner: no pipeline for %s", kind))
	}
	now := db.Now()
	for i, h := range p.Steps {
		state := step.StateWaiting
		if h.Lazy {
			state = step.StateNotAsked
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO steps (id, subject_kind, subject_id, name, position, state, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (subject_kind, subject_id, name) DO NOTHING`,
			uuid.NewString(), kind, id, h.Name, i, state, now)
		if err != nil {
			return errs.Database.Wrap(err)
		}
	}
	return nil
}

// Priorities. A step asked for by the student opening its subject goes
// ahead of what PSet does on its own (D10).
const (
	PriorityOwn    = 0
	PriorityOpened = 10
)

// Ask asks for a step, inside the caller's store.Write: a lazy step not yet
// asked, a step out of date (Rewrite), or a failed or stopped one (Try again). A done
// step, or one already on its way, only takes the higher priority. Call
// Wake after the commit.
func (r *Runner) Ask(ctx context.Context, tx *sql.Tx, kind change.Resource, id string, name step.Name, priority int) error {
	var stepID, state, incident, ended string
	err := tx.QueryRowContext(ctx, `SELECT id, state, incident_id, ended_at FROM steps WHERE subject_kind = ? AND subject_id = ? AND name = ?`,
		kind, id, name).Scan(&stepID, &state, &incident, &ended)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE steps SET priority = max(priority, ?) WHERE id = ?`, priority, stepID); err != nil {
		return errs.Database.Wrap(err)
	}
	switch step.State(state) {
	case step.StateNotAsked, step.StateOutOfDate, step.StateFailed:
	case step.StateStopped:
		if ended == "" {
			// Its run is still being cancelled: asked again now, that run's
			// ending would be taken for the new one's.
			return nil
		}
	default:
		return nil
	}
	// Asked again is a new run: its tries start over. What a failed one was
	// given is not what it was made from, for Changed to find it again.
	if _, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'waiting', incident_id = '', retry_at = '', attempts = 0, probes = 0,
		input_hash = CASE state WHEN 'failed' THEN '' ELSE input_hash END WHERE id = ?`, stepID); err != nil {
		return errs.Database.Wrap(err)
	}
	if incident != "" {
		// Trying again resolves what it failed on; failing again opens a
		// new one, so a cause that is still there is said again.
		_, err := tx.ExecContext(ctx, `UPDATE incidents SET state = 'tried_again', resolved_at = ?
			WHERE id = ? AND state = 'open' AND kind != 'waiting_on_you'`, db.Now(), incident)
		return errs.Database.Of(err)
	}
	return nil
}

// Stop stops a step for the student, inside the caller's store.Write: one on
// its way or running is stopped, which is no failure and opens no incident.
// Its state says so at once; a run under way is then cancelled (Stopped tells
// it why), keeps what it made, and is not run again unless asked. It says
// whether there was anything to stop. Call Wake after the commit.
func (r *Runner) Stop(ctx context.Context, tx *sql.Tx, kind change.Resource, id string, name step.Name) (bool, error) {
	// ended_at stays blank while a run is still to be cancelled: that is
	// how the scheduler finds it (pauseHidden).
	res, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'stopped', incident_id = '', retry_at = '',
			ended_at = CASE state WHEN 'running' THEN '' ELSE ? END
		WHERE subject_kind = ? AND subject_id = ? AND name = ? AND state IN ('waiting', 'running', 'retrying')`,
		db.At(r.Now()), kind, id, name)
	if err != nil {
		return false, errs.Database.Wrap(err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, errs.Database.Of(err)
	}
	return true, r.markStopped(ctx, tx, kind, id, name)
}

// markStopped has a stopped step's handler mark what it was making.
func (r *Runner) markStopped(ctx context.Context, tx *sql.Tx, kind change.Resource, id string, name step.Name) error {
	if h, _, ok := r.handler(kind, name); ok && h.Stopped != nil {
		return h.Stopped(ctx, tx, id)
	}
	return nil
}

// closeStopped ends the stopped runs a crash left: PSet went away before
// they had ended.
func (r *Runner) closeStopped(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `UPDATE steps SET ended_at = ? WHERE state = 'stopped' AND ended_at = ''
		RETURNING subject_kind, subject_id, name`, db.At(r.Now()))
	if err != nil {
		return errs.Database.Wrap(err)
	}
	type stopped struct {
		kind change.Resource
		id   string
		name step.Name
	}
	var all []stopped
	for rows.Next() {
		var s stopped
		if err := rows.Scan(&s.kind, &s.id, &s.name); err != nil {
			return errs.Database.Of(errors.Join(err, rows.Close()))
		}
		all = append(all, s)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return errs.Database.Wrap(err)
	}
	for _, s := range all {
		if err := r.markStopped(ctx, tx, s.kind, s.id, s.name); err != nil {
			return err
		}
	}
	return nil
}

// Stopped says whether ctx, a running step's, ended because the student
// stopped it: keep what was made. Ended any other way (PSet closing, its
// subject removed), the step runs again.
func Stopped(ctx context.Context) bool { return errors.Is(context.Cause(ctx), errStopped) }

// Outdate puts a step out of date whatever its inputs are, inside the
// caller's store.Write: what it worked on is made again (a guide its check
// had checked). Its inputs coming back does not make it done again. One
// that is not done or out of date is left as it is.
func (r *Runner) Outdate(ctx context.Context, tx *sql.Tx, kind change.Resource, id string, name step.Name) error {
	_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'out_of_date', input_hash = ''
		WHERE subject_kind = ? AND subject_id = ? AND name = ? AND state IN ('done', 'out_of_date')`, kind, id, name)
	return errs.Database.Of(err)
}

// settleLazy keeps two promises about lazy steps, before each look for work,
// so they hold however the steps got where they are:
//   - one waiting behind a step that failed goes back to not asked (or out
//     of date): it would wait for good with nothing said, and the failed
//     step says what is wrong;
//   - one that goes With a step that is done is asked for unless it is
//     done, on its way, or failed. That can't go round for ever: only the
//     other step being done again, or the student, takes it back to where it
//     is asked for.
func (r *Runner) settleLazy(ctx context.Context) error {
	r.mu.Lock()
	pipes := maps.Clone(r.pipes)
	r.mu.Unlock()
	for kind, p := range pipes {
		for i := range p.Steps {
			h := &p.Steps[i]
			if !h.Lazy {
				continue
			}
			after, err := json.Marshal(r.after(kind, h, i))
			if err != nil {
				return errs.Data.Wrap(err)
			}
			const blocked = `EXISTS (SELECT 1 FROM steps b WHERE b.subject_kind = s.subject_kind AND b.subject_id = s.subject_id
				AND b.state = 'failed' AND b.name IN (SELECT value FROM json_each(?3)))`
			back, err := r.ids(ctx, `SELECT s.id FROM steps s WHERE s.subject_kind = ?1 AND s.name = ?2
				AND (s.state = 'retrying' OR (s.state = 'waiting' AND s.incident_id = '')) AND `+blocked, kind, h.Name, string(after))
			if err != nil {
				return err
			}
			var due []string
			if h.With != "" {
				due, err = r.ids(ctx, `SELECT s.subject_id FROM steps s
					JOIN steps w ON w.subject_kind = s.subject_kind AND w.subject_id = s.subject_id AND w.name = ?4 AND w.state = 'done'
					WHERE s.subject_kind = ?1 AND s.name = ?2 AND s.state IN ('not_asked', 'out_of_date') AND NOT `+blocked+` AND `+visible,
					kind, h.Name, string(after), h.With)
				if err != nil {
					return err
				}
			}
			if len(back)+len(due) == 0 {
				continue
			}
			err = r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
				for _, id := range back {
					if _, err := tx.ExecContext(ctx, `UPDATE steps SET state = CASE input_hash WHEN '' THEN 'not_asked' ELSE 'out_of_date' END,
						attempts = 0, probes = 0, retry_at = '' WHERE id = ? AND state IN ('waiting', 'retrying')`, id); err != nil {
						return errs.Database.Wrap(err)
					}
				}
				for _, id := range due {
					var priority int
					var state string
					if err := tx.QueryRowContext(ctx, `SELECT priority, state FROM steps WHERE subject_kind = ? AND subject_id = ? AND name = ?`,
						kind, id, h.With).Scan(&priority, &state); err != nil {
						return errs.Database.Wrap(err)
					}
					if state != string(step.StateDone) {
						continue // moved on since it was read
					}
					if err := r.Ask(ctx, tx, kind, id, h.Name, priority); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ids is a query's one column.
func (r *Runner) ids(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := r.store.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		out = append(out, id)
	}
	return out, errs.Database.Of(rows.Err())
}

// InputHash is what a step's inputs hash to now, "" for a step with none. A
// tool that writes a step's results itself (tools/fixturelib) keeps it on
// the step, or the first change to its subject would run it again.
func (r *Runner) InputHash(ctx context.Context, kind change.Resource, id string, name step.Name) (string, error) {
	h, _, ok := r.handler(kind, name)
	if !ok || h.Input == nil {
		return "", nil
	}
	return h.Input(ctx, r.store.DB, id)
}

// Changed is called after a subject's inputs changed and committed (a note
// edited, a reading corrected): every done step whose inputs no longer hash
// the same goes out of date, or runs again if it is eager. One out of date
// whose inputs are what it was made from again (the edit undone) is done
// again, with nothing spent. A failed eager one runs again too, its failure
// resolved as Try again resolves it: what it failed on changed (a problem
// not found, its reference corrected). A failed lazy one stays failed, and
// said, until it is asked for: it made nothing to be out of date. A step
// waiting on the student (a key) stays waiting: its cause is not its inputs.
func (r *Runner) Changed(ctx context.Context, kind change.Resource, id string) error {
	type done struct {
		id, hash, state, incident string
		h                         *Handler
	}
	rows, err := r.store.DB.QueryContext(ctx, `SELECT id, name, input_hash, state, incident_id FROM steps
		WHERE subject_kind = ? AND subject_id = ? AND state IN ('done', 'failed', 'out_of_date') ORDER BY position`, kind, id)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	var ds []done
	for rows.Next() {
		var d done
		var name string
		if err := rows.Scan(&d.id, &name, &d.hash, &d.state, &d.incident); err != nil {
			cleanup.Close(rows)
			return errs.Database.Wrap(err)
		}
		h, _, ok := r.handler(kind, step.Name(name))
		if ok && h.Input != nil && (!h.Lazy || d.state != string(step.StateFailed)) {
			d.h = h
			ds = append(ds, d)
		}
	}
	cleanup.Close(rows)
	if err := rows.Err(); err != nil {
		return errs.Database.Wrap(err)
	}
	var stale []done
	for _, d := range ds {
		hash, err := d.h.Input(ctx, r.store.DB, id)
		if err != nil {
			return err
		}
		if (hash != d.hash) == (d.state != string(step.StateOutOfDate)) {
			stale = append(stale, d)
		}
	}
	if len(stale) == 0 {
		return nil
	}
	err = r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, d := range stale {
			state := step.StateWaiting
			switch {
			case d.state == string(step.StateOutOfDate):
				state = step.StateDone
			case d.h.Lazy:
				state = step.StateOutOfDate
			}
			res, err := tx.ExecContext(ctx, `UPDATE steps SET state = ?, attempts = 0, probes = 0, incident_id = '', retry_at = ''
				WHERE id = ? AND state = ?`, state, d.id, d.state)
			if err != nil {
				return errs.Database.Wrap(err)
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 || d.incident == "" {
				// Moved on since it was read (a Try again), or no failure.
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE incidents SET state = 'tried_again', resolved_at = ?
				WHERE id = ? AND state = 'open' AND kind != 'waiting_on_you'`, db.Now(), d.incident); err != nil {
				return errs.Database.Wrap(err)
			}
		}
		return nil
	})
	r.Wake()
	return err
}

// Touched is Changed for things and every thing that owns them (a
// question, then its set and course), each once: what is built from what a
// thing owns (a set's ranking, from its questions and their finds) runs
// again when one of them changes. Called after the student's change
// commits (an action, its undo) and after a step is done.
func (r *Runner) Touched(ctx context.Context, things ...store.Thing) error {
	seen := map[store.Thing]bool{}
	var all []store.Thing
	add := func(t store.Thing) {
		if !seen[t] {
			seen[t] = true
			all = append(all, t)
		}
	}
	var out []error
	for _, t := range things {
		add(t)
		up, err := r.store.Owners(ctx, t.Kind, t.ID)
		out = append(out, err)
		for _, o := range up {
			add(o)
		}
	}
	for _, t := range all {
		if r.hasPipeline(t.Kind) {
			out = append(out, r.Changed(ctx, t.Kind, t.ID))
		}
	}
	return errors.Join(out...)
}

func (r *Runner) hasPipeline(kind change.Resource) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.pipes[kind]
	return ok
}

// poll is the backstop for a Wake missed, and how often a retrying step's
// time is looked at.
const poll = time.Second

// Run schedules steps until ctx ends, then waits for the running ones to
// stop; they go back to waiting and resume on the next start. Steps left
// running by a crash go back to waiting first, the run cut short not
// counted as a try.
func (r *Runner) Run(ctx context.Context) error {
	err := r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'waiting', attempts = max(attempts - 1, 0) WHERE state = 'running'`); err != nil {
			return errs.Database.Wrap(err)
		}
		return r.closeStopped(ctx, tx)
	})
	if err == nil {
		err = r.loadBroken(ctx)
	}
	switch {
	case err != nil && ctx.Err() != nil:
		// Stopped while starting: a stop, as at any later point.
		return nil
	case err != nil:
		return err
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	p := time.NewTicker(r.Probe)
	defer p.Stop()
	for {
		if err := r.schedule(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("runner: schedule", "err", err)
		}
		select {
		case <-ctx.Done():
			r.wg.Wait()
			return nil
		case <-r.wake:
		case <-t.C:
		case <-p.C:
			if err := r.probe(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("runner: probe", "err", err)
			}
		}
	}
}

// maxProbes is how often one step is let run again without anyone asking,
// to find out whether what it waits on is back (probe) or because another
// step's call showed it is (holds): about twenty hours of probing, each wait
// twice the last, so an outage overnight ends by itself.
const maxProbes = 8

// spaced is when a step let run again by another step's working call for the
// nth time (from 0) may run: at once the first time, then longer and longer
// after it last ended, up to half an hour. A minute in which some calls work
// and some don't must not use up all its tries.
func (r *Runner) spaced(ended time.Time, n int) time.Time {
	return ended.Add(min(r.Probe*time.Duration(1<<n-1), 6*r.Probe))
}

// probe lets one step waiting on credit, and one waiting on the provider,
// run: only a call that works shows either is back (callWorked, which then
// heals the rest), and with everything waiting nothing else would make one.
// The oldest goes first, as the others may wait on what it makes. A step may
// be failing for its own sake (one request too big to answer in time) and
// pay for its other calls each time, so each step is let run maxProbes
// times; after that it waits for Try again. A key has no probe: only saving
// one brings it back.
func (r *Runner) probe(ctx context.Context) error {
	r.mu.Lock()
	waiting := r.broken["credit"] || r.broken["provider"]
	r.mu.Unlock()
	if !waiting {
		return nil
	}
	// The latest a step probed so many times may have ended to be due.
	due := make([]string, maxProbes)
	for n := range due {
		due[n] = db.At(r.Now().Add(-r.Probe * time.Duration(1<<n-1)))
	}
	raw, err := json.Marshal(due)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		for _, c := range []string{"credit", "provider"} {
			if _, err := tx.ExecContext(ctx, `UPDATE steps SET incident_id = '', probes = probes + 1 WHERE id = (SELECT s.id FROM steps s
				JOIN incidents i ON i.id = s.incident_id AND i.state = 'open' AND i.clears = ?
				WHERE s.state = 'waiting' AND s.ended_at <= json_extract(?, '$[' || s.probes || ']') AND `+visible+`
				ORDER BY s.created_at, s.position LIMIT 1)`, c, string(raw)); err != nil {
				return errs.Database.Wrap(err)
			}
		}
		return nil
	})
}

// visible is SQL true when step s's subject is not hidden, from the store's
// dependency map: a step of a removed thing waits where it is, and carries
// on if the removal is undone.
var visible = store.VisibleSubject("s.subject_kind", "s.subject_id",
	change.ResourceQuestion, change.ResourceSet, change.ResourceVersion, change.ResourceTurn, change.ResourceRead)

type candidate struct {
	id, kind, subject, name string
	attempts                int
}

// schedule starts every runnable step its model has room for: waiting and
// not held by an incident, or retrying and due; its subject visible; the
// steps it waits for done. Highest priority first, then oldest (D8: finds,
// then readings, then guides, by the pipeline's order of creation).
func (r *Runner) schedule(ctx context.Context) error {
	if err := r.pauseHidden(ctx); err != nil {
		return err
	}
	if err := r.settleLazy(ctx); err != nil {
		return err
	}
	rows, err := r.store.DB.QueryContext(ctx, `
SELECT s.id, s.subject_kind, s.subject_id, s.name, s.attempts FROM steps s
WHERE ((s.state = 'waiting' AND s.incident_id = '') OR (s.state = 'retrying' AND s.retry_at <= ?))
  AND `+visible+`
ORDER BY s.priority DESC, s.created_at, s.position`, db.At(r.Now()))
	if err != nil {
		return errs.Database.Wrap(err)
	}
	var cs []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.kind, &c.subject, &c.name, &c.attempts); err != nil {
			cleanup.Close(rows)
			return errs.Database.Wrap(err)
		}
		cs = append(cs, c)
	}
	cleanup.Close(rows)
	if err := rows.Err(); err != nil {
		return errs.Database.Wrap(err)
	}
	for _, c := range cs {
		h, pos, ok := r.handler(change.Resource(c.kind), step.Name(c.name))
		if !ok {
			continue // a step of a pipeline this build no longer has
		}
		r.mu.Lock()
		_, already := r.running[c.id]
		full := r.busy[h.Model] >= r.limit(h.Model)
		r.mu.Unlock()
		if already || full {
			continue
		}
		ready, err := r.ready(ctx, c, r.after(change.Resource(c.kind), h, pos))
		if err != nil {
			return err
		}
		if ready {
			if err := r.start(ctx, c, h); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Runner) limit(model string) int {
	if n, ok := r.limits[model]; ok {
		return n
	}
	return DefaultLimit
}

// ready is whether every step c waits for is done.
func (r *Runner) ready(ctx context.Context, c candidate, after []step.Name) (bool, error) {
	if len(after) == 0 {
		return true, nil
	}
	var notDone int
	args := []any{c.kind, c.subject}
	marks := ""
	for i, n := range after {
		if i > 0 {
			marks += ", "
		}
		marks += "?"
		args = append(args, string(n))
	}
	err := r.store.DB.QueryRowContext(ctx, `SELECT count(*) FROM steps WHERE subject_kind = ? AND subject_id = ?
		AND name IN (`+marks+`) AND state != 'done'`, args...).Scan(&notDone)
	return notDone == 0, errs.Database.Of(err)
}

// start claims a step and runs it in its own goroutine.
func (r *Runner) start(ctx context.Context, c candidate, h *Handler) error {
	attempt := c.attempts + 1
	claimed := false
	err := r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'running', attempts = ?, started_at = ?, ended_at = '', retry_at = ''
			WHERE id = ? AND state IN ('waiting', 'retrying')`, attempt, db.At(r.Now()), c.id)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		n, err := res.RowsAffected()
		claimed = n == 1
		return errs.Database.Of(err)
	})
	if err != nil || !claimed {
		return err
	}
	stepCtx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	run := &Run{r: r, StepID: c.id, Kind: change.Resource(c.kind), SubjectID: c.subject, Name: step.Name(c.name), Attempt: attempt}
	r.mu.Lock()
	r.running[c.id] = &running{cancel: cancel, handler: h}
	r.busy[h.Model]++
	run.healed, run.brought = maps.Clone(r.healed), maps.Clone(r.brought)
	r.mu.Unlock()
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		// Shutdown stops the step; it goes back to waiting.
		stop := context.AfterFunc(ctx, func() { cancel(errShutdown) })
		defer stop()
		// What the inputs are as it starts: a failure to read them is this
		// step's own, not the scheduler's.
		err := r.forcedFor(run.Name)
		if err == nil && h.Input != nil {
			run.hash, err = h.Input(stepCtx, r.store.DB, c.subject)
		}
		if err == nil {
			err = safely(stepCtx, h, run)
		}
		cause := context.Cause(stepCtx)
		cancel(nil)
		// The step stays in running, so nothing starts it again, until how
		// it ended is written: a full disk or a locked database can refuse
		// that write too, and a step left running in the table would show
		// as running for good.
		for {
			werr := r.settle(run, err, cause)
			if werr == nil {
				break
			}
			slog.Error("runner: settle a step", "step", run.StepID, "err", werr)
			select {
			case <-ctx.Done():
				// Left running in the table: the next start puts it back.
			case <-time.After(r.SettleRetry):
				continue
			}
			break
		}
		r.mu.Lock()
		delete(r.running, c.id)
		r.busy[h.Model]--
		r.mu.Unlock()
		r.Wake()
	}()
	return nil
}

// Why a running step was cancelled by the runner itself: either way it
// goes back to waiting, the run not counted as a try.
var (
	errShutdown = fmt.Errorf("runner: shutting down")
	errPaused   = fmt.Errorf("runner: its subject was removed")
	// errStopped is the student's Stop: the step stays stopped.
	errStopped = fmt.Errorf("runner: stopped by the student")
)

// pauseHidden stops the running steps whose subject was removed since they
// started, so nothing is spent on it: they wait, and carry on if the
// removal is undone. It also ends the runs the student stopped (Stop).
func (r *Runner) pauseHidden(ctx context.Context) error {
	r.mu.Lock()
	n := len(r.running)
	r.mu.Unlock()
	if n == 0 {
		return nil
	}
	rows, err := r.store.DB.QueryContext(ctx, `SELECT s.id, s.state FROM steps s
		WHERE (s.state = 'running' AND NOT (`+visible+`)) OR (s.state = 'stopped' AND s.ended_at = '')`)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	for rows.Next() {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			return errs.Database.Wrap(err)
		}
		why := errPaused
		if state == string(step.StateStopped) {
			why = errStopped
		}
		r.mu.Lock()
		if run, ok := r.running[id]; ok {
			run.cancel(why)
		}
		r.mu.Unlock()
	}
	return errs.Database.Of(rows.Err())
}

// later is a step's "not ready yet" (Later).
type later struct {
	wait   time.Duration
	reason string
}

func (l later) Error() string { return "not ready: " + l.reason }

// Later's reason is said to the student as the step's activity ("Waiting
// for the textbook to be read in").

// Later is a step's answer when what it needs is still being made by
// another step (a textbook still being read in, an earlier problem still
// being found): the runner runs it again after wait, without counting a
// try or saying a failure. A step that is never ready waits for good, so
// use it only for work that is under way.
func Later(wait time.Duration, reason string) error { return later{wait: wait, reason: reason} }

// IsLater says whether err is a step's Later.
func IsLater(err error) bool { return isLater(err) }

func isLater(err error) bool {
	var l later
	return errors.As(err, &l)
}

func laterOf(err error) time.Duration {
	var l later
	errors.As(err, &l)
	return l.wait
}

// notAsked is a lazy step's "nothing to work on" (NotAsked).
type notAsked struct{ reason string }

func (n notAsked) Error() string { return "not asked: " + n.reason }

// NotAsked is a lazy step's answer when what it works on is not there and
// not on its way (a guide's check, the guide having failed): it goes back to
// not asked, with no failure said, until it is asked for again.
func NotAsked(reason string) error { return notAsked{reason} }

// safely runs a handler, a panic being a failure rather than a dead server.
func safely(ctx context.Context, h *Handler, run *Run) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errs.Unexpected.Wrap(fmt.Errorf("runner: %s panicked: %v", h.Name, p))
		}
	}()
	return h.Run(ctx, run)
}

// end writes how a run ended with fn, as PSet, unless the student stopped
// the step meanwhile: then it stays stopped, whatever its run came to.
func (r *Runner) end(ctx context.Context, run *Run, fn func(*sql.Tx) error) error {
	return r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE steps SET ended_at = ? WHERE id = ? AND state = 'stopped'`, db.At(r.Now()), run.StepID)
		if err != nil {
			return errs.Database.Wrap(err)
		}
		switch n, err := res.RowsAffected(); {
		case err != nil:
			return errs.Database.Wrap(err)
		case n > 0:
			return r.markStopped(ctx, tx, run.Kind, run.SubjectID, run.Name)
		}
		return fn(tx)
	})
}

// settle writes how a run ended.
func (r *Runner) settle(run *Run, err, cause error) error {
	ctx := context.Background()
	now := db.At(r.Now())
	var werr error
	switch {
	case err == nil:
		// What read this step's last output goes back to waiting (or out of
		// date) before this one is done: a step after both would otherwise
		// see them done and start, one of them made from what is gone.
		if err := r.Changed(ctx, run.Kind, run.SubjectID); err != nil {
			slog.Warn("runner: check what read a finishing step", "step", run.StepID, "err", err)
		}
		werr = r.end(ctx, run, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'done', ended_at = ?, input_hash = ?, incident_id = '', probes = 0 WHERE id = ?`,
				now, run.hash, run.StepID); err != nil {
				return errs.Database.Wrap(err)
			}
			// A failure this step had, now that it worked.
			_, err := tx.ExecContext(ctx, `UPDATE incidents SET state = 'healed', resolved_at = ?
				WHERE step_id = ? AND state = 'open'`, now, run.StepID)
			return errs.Database.Of(err)
		})
		if werr == nil {
			// Its own inputs may have moved while it ran, and what owns its
			// subject may read its output. Not part of the ending: inputs
			// that can't be read are logged, not retried, or this finished
			// step would hold its slot for good.
			if err := r.Touched(ctx, store.Thing{Kind: run.Kind, ID: run.SubjectID}); err != nil {
				slog.Warn("runner: check what read a finished step", "step", run.StepID, "err", err)
			}
		}
	case isLater(err):
		// Not ready: run again after the wait, a try not counted, and no
		// failure said (Later); what it waits for is its activity.
		var l later
		errors.As(err, &l)
		r.store.Publish(change.EventStepActivity, change.StepActivity{StepID: run.StepID, Label: l.reason})
		werr = r.end(ctx, run, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'retrying', ended_at = ?, retry_at = ?, attempts = max(attempts - 1, 0) WHERE id = ?`,
				now, db.At(r.Now().Add(laterOf(err))), run.StepID)
			return errs.Database.Of(err)
		})
	case errors.As(err, new(notAsked)):
		werr = r.end(ctx, run, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'not_asked', ended_at = ?, attempts = 0 WHERE id = ?`, now, run.StepID)
			return errs.Database.Of(err)
		})
	case cause == errShutdown || cause == errPaused: //nolint:errorlint // the runner's own sentinels, never wrapped
		werr = r.end(ctx, run, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'waiting', ended_at = ?, attempts = max(attempts - 1, 0) WHERE id = ?`,
				now, run.StepID)
			return errs.Database.Of(err)
		})
	default:
		werr = r.fail(ctx, run, err)
		if werr == nil && run.hash != "" {
			// Its inputs may have changed while it ran, which Changed leaves
			// to the running step; now that it failed, nothing else would run
			// it again. One that failed before its inputs were read has no
			// hash to compare, and would run for good.
			if err := r.Touched(ctx, store.Thing{Kind: run.Kind, ID: run.SubjectID}); err != nil {
				slog.Warn("runner: check a failed step's inputs", "step", run.StepID, "err", err)
			}
		}
	}
	return werr
}

// fail writes a failure by its kind (ideas/errors-grill.md):
//   - passing: tried again after a growing wait, Tries times, then said;
//     one that names a condition (the provider) then waits on it;
//   - waiting on you: the step waits on one incident per cause, shared with
//     every step waiting on it (E1), and its condition stops holding;
//   - anything else: the step fails, with an incident on its subject.
//
// A cause the computer shows (a full disk, Poppler missing) is named first,
// whatever entry the step wrapped it in.
func (r *Runner) fail(ctx context.Context, run *Run, err error) error {
	if c := condition.Cause(err, r.dataDir); c != nil {
		err = c
	}
	kind, clears := errs.KindOf(err)
	now := db.At(r.Now())
	if kind == errs.KindPassing && run.Attempt < Tries {
		wait := r.Backoff[min(run.Attempt-1, len(r.Backoff)-1)]
		return r.end(ctx, run, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'retrying', ended_at = ?, retry_at = ? WHERE id = ?`,
				now, db.At(r.Now().Add(wait)), run.StepID)
			return errs.Database.Of(err)
		})
	}
	switch {
	case kind == errs.KindPassing && clears != "":
		// Still failing after every try: what it needs is gone for now.
		kind = errs.KindWaitingOnYou
	case kind == errs.KindPassing || kind == errs.KindYourInput:
		// Tried enough: it is not passing. A step has no field to show a
		// "your input" under.
		kind = errs.KindOurs
	case kind == errs.KindWaitingOnYou && clears == "":
		// Waiting on nothing that can come back would wait for good.
		kind = errs.KindCant
	}
	view := errs.Resolve(err)
	if kind == errs.KindWaitingOnYou {
		return r.end(ctx, run, func(tx *sql.Tx) error {
			// The condition came back while this run went (a key saved as
			// the call failed for want of one): run again, rather than wait
			// on something that already holds. Otherwise it is marked broken,
			// under the same lock Holds counts under: a Holds from here on
			// sees the mark, takes its write path, waits for this write and
			// heals what it wrote. The mark is set before the write, so a
			// call that works heals it even if the write fails.
			// If only another step's call showed it, that counts as a probe
			// and is spaced as one: two steps failing for their own sake can
			// each show the other that what it waits on is back.
			var probes int
			if err := tx.QueryRowContext(ctx, `SELECT probes FROM steps WHERE id = ?`, run.StepID).Scan(&probes); err != nil {
				return errs.Database.Wrap(err)
			}
			r.mu.Lock()
			brought := r.brought[clears] != run.brought[clears]
			healed := r.healed[clears] != run.healed[clears] && probes < maxProbes
			if !brought && !healed {
				r.broken[clears] = true
			}
			r.mu.Unlock()
			if brought {
				_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'waiting', ended_at = ?, attempts = 0, probes = 0 WHERE id = ?`, now, run.StepID)
				return errs.Database.Of(err)
			}
			if healed {
				_, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'retrying', ended_at = ?, retry_at = ?, probes = probes + 1 WHERE id = ?`,
					now, db.At(r.spaced(r.Now(), probes)), run.StepID)
				return errs.Database.Of(err)
			}
			if r.failing != nil {
				r.failing()
			}
			id, err := r.incident(ctx, tx, view, kind, clears, run, true, err)
			if err != nil {
				return err
			}
			// A step's failure names no fix: Settings' check finds one.
			if err := setCondition(ctx, tx, clears, false, view, ""); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `UPDATE steps SET state = 'waiting', ended_at = ?, incident_id = ? WHERE id = ?`,
				now, id, run.StepID)
			return errs.Database.Of(err)
		})
	}
	return r.end(ctx, run, func(tx *sql.Tx) error {
		id, err := r.incident(ctx, tx, view, kind, "", run, false, err)
		if err != nil {
			return err
		}
		// The inputs it failed on: a change to them runs it again (Changed).
		_, err = tx.ExecContext(ctx, `UPDATE steps SET state = 'failed', ended_at = ?, incident_id = ?, input_hash = ? WHERE id = ?`,
			now, id, run.hash, run.StepID)
		return errs.Database.Of(err)
	})
}

// incident opens an incident, or counts again on the open one for the same
// cause: on the same subject, or for a general one (waiting on a key) on
// anything.
func (r *Runner) incident(ctx context.Context, tx *sql.Tx, view errs.View, kind errs.Kind, clears string, run *Run, general bool, cause error) (string, error) {
	now := db.At(r.Now())
	subjectKind, subjectID := string(run.Kind), run.SubjectID
	if general {
		subjectKind, subjectID = "", ""
	}
	// One per cause (E1): a general one is its condition, whatever step
	// error it came wrapped in; a step's own is its error, on that step, so
	// Try again on it and its healing are the step's alone.
	q, args := `SELECT id FROM incidents WHERE state = 'open' AND born = 'step'
		AND json_extract(error, '$.id') = ? AND step_id = ?`, []any{view.ID, run.StepID}
	if general {
		q, args = `SELECT id FROM incidents WHERE state = 'open' AND born = 'step' AND clears = ?`, []any{clears}
	}
	var id string
	err := tx.QueryRowContext(ctx, q, args...).Scan(&id)
	switch {
	case err == nil:
		_, err = tx.ExecContext(ctx, `UPDATE incidents SET count = count + 1, last_at = ? WHERE id = ?`, now, id)
		return id, errs.Database.Of(err)
	case err != sql.ErrNoRows: //nolint:errorlint // QueryRow's Scan returns the sentinel itself
		return "", errs.Database.Wrap(err)
	}
	id = errs.NewIncident()
	view.Incident = id
	raw, err := jsonText(view)
	if err != nil {
		return "", err
	}
	// The step's own log row already says its set and course.
	_, err = tx.ExecContext(ctx, `INSERT INTO incidents (id, error, kind, subject_kind, subject_id, course_id, set_id, step_id, born, state, first_at, last_at, detail, clears)
		SELECT ?, ?, ?, ?, ?,
			ifnull((SELECT course_id FROM changes WHERE kind = 'step' AND res_id = ? ORDER BY seq DESC LIMIT 1), ''),
			ifnull((SELECT set_id FROM changes WHERE kind = 'step' AND res_id = ? ORDER BY seq DESC LIMIT 1), ''),
			?, 'step', 'open', ?, ?, ?, ?`,
		id, raw, string(kind), subjectKind, subjectID, run.StepID, run.StepID, stepIDUnlessGeneral(run, general), now, now, cause.Error(), clears)
	return id, errs.Database.Of(err)
}

// A general incident belongs to no one step: Try again on it is healing.
func stepIDUnlessGeneral(run *Run, general bool) string {
	if general {
		return ""
	}
	return run.StepID
}

// loadBroken reads which conditions do not hold, so a call that works can
// heal them without a write per call.
func (r *Runner) loadBroken(ctx context.Context) error {
	rows, err := r.store.DB.QueryContext(ctx, `SELECT id FROM conditions WHERE holds = 0`)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	r.mu.Lock()
	defer r.mu.Unlock()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return errs.Database.Wrap(err)
		}
		r.broken[id] = true
	}
	return errs.Database.Of(rows.Err())
}

// Holds says a condition is the case again: a key was saved, a call worked,
// Settings fixed it, or the student pressed Try again. Its waiting
// incidents heal and the steps waiting on them run again from their first
// try (E2). A step that fails again for the same cause opens a new
// incident, so nothing loops.
func (r *Runner) Holds(ctx context.Context, condition string) error {
	return r.holds(ctx, condition, true)
}

// holds is Holds; anew says someone brought it back, so the steps waiting on
// it start over. A call that worked is weaker word: a step can be waiting on
// it for its own sake (see probe), and two of those would heal each other
// for good. So each is let run once, spaced from its last run, and it counts
// as a probe; one that has had them all keeps waiting, with its incident, for
// Try again.
func (r *Runner) holds(ctx context.Context, condition string, anew bool) error {
	// Counted first: a run failing for want of it from now on runs again
	// instead of waiting (see fail).
	r.mu.Lock()
	r.healed[condition]++
	if anew {
		r.brought[condition]++
	}
	marked := r.broken[condition]
	r.mu.Unlock()
	var open int
	err := r.store.DB.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM conditions WHERE id = ?1 AND holds = 0) +
		(SELECT count(*) FROM incidents WHERE state = 'open' AND clears = ?1)`, condition).Scan(&open)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	if open == 0 && !marked {
		// Nothing is broken or waiting: no write (Settings checks every
		// condition each time it opens). A failure still writing its wait
		// has marked it (see fail), so it never gets here.
		return nil
	}
	err = r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		var broken int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM conditions WHERE id = ? AND holds = 0`, condition).Scan(&broken); err != nil {
			return errs.Database.Wrap(err)
		}
		if broken > 0 {
			if err := setCondition(ctx, tx, condition, true, errs.View{}, ""); err != nil {
				return err
			}
		}
		if err := r.release(ctx, tx, condition, anew); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE incidents SET state = 'healed', resolved_at = ? WHERE state = 'open' AND clears = ?
			AND NOT EXISTS (SELECT 1 FROM steps WHERE incident_id = incidents.id)`, db.At(r.Now()), condition); err != nil {
			return errs.Database.Wrap(err)
		}
		// Inside the write, as failures mark it inside theirs: one that
		// comes after this write keeps its mark.
		r.mu.Lock()
		delete(r.broken, condition)
		r.mu.Unlock()
		return nil
	})
	if err != nil {
		if marked {
			r.mu.Lock()
			r.broken[condition] = true
			r.mu.Unlock()
		}
		return err
	}
	r.Wake()
	return nil
}

// release lets the steps waiting on condition run again (see holds).
func (r *Runner) release(ctx context.Context, tx *sql.Tx, condition string, anew bool) error {
	const waits = `incident_id IN (SELECT id FROM incidents WHERE state = 'open' AND clears = ?)`
	if anew {
		_, err := tx.ExecContext(ctx, `UPDATE steps SET incident_id = '', attempts = 0, probes = 0 WHERE `+waits, condition)
		return errs.Database.Of(err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, probes, ended_at FROM steps WHERE probes < ? AND `+waits, maxProbes, condition)
	if err != nil {
		return errs.Database.Wrap(err)
	}
	at := map[string]string{}
	for rows.Next() {
		var id, ended string
		var probes int
		if err := rows.Scan(&id, &probes, &ended); err != nil {
			cleanup.Close(rows)
			return errs.Database.Wrap(err)
		}
		t, err := time.Parse(time.RFC3339Nano, ended)
		if err != nil {
			cleanup.Close(rows)
			return errs.Data.Wrap(err)
		}
		at[id] = db.At(r.spaced(t, probes))
	}
	cleanup.Close(rows)
	if err := rows.Err(); err != nil {
		return errs.Database.Wrap(err)
	}
	for id, when := range at {
		if _, err := tx.ExecContext(ctx, `UPDATE steps SET state = 'retrying', retry_at = ?, incident_id = '', probes = probes + 1 WHERE id = ?`, when, id); err != nil {
			return errs.Database.Wrap(err)
		}
	}
	return nil
}

// Lacks says a condition does not hold, found by a check rather than by a
// failed step (Settings' health, at start and when it opens: A2 of
// ideas/actions-conditions-place-grill.md): why is what is missing, and fix
// the action that fixes it, if one does. An action that needs it is refused
// from then on, before the student tries, until Holds. When it already lacks
// it for the same reason the row is unchanged, so no change is logged.
func (r *Runner) Lacks(ctx context.Context, condition string, why error, fix string) error {
	view := errs.Resolve(why)
	// Marked before the write, as a failed step marks it: a call that works
	// from here on heals it. And in it: a Holds just before may clear it.
	mark := func() {
		r.mu.Lock()
		r.broken[condition] = true
		r.mu.Unlock()
	}
	mark()
	return r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		mark()
		return setCondition(ctx, tx, condition, false, view, fix)
	})
}

// IncidentGone is Try again on an incident that is not there.
var IncidentGone = errs.Define(errs.Entry{
	ID:     "runner.incident_gone",
	Kind:   errs.KindCant,
	What:   "That error is no longer there.",
	Why:    "It was resolved, or what it was about was removed.",
	Status: http.StatusNotFound,
})

// TryAgain is the student's Try again on an incident a step opened. On one
// that waits on a condition (no key, no credit, a full disk) it says the
// condition holds again, so every step waiting on it runs; on a step's own
// failure it asks that step again, ahead of PSet's own work. An incident
// already resolved needs nothing.
func (r *Runner) TryAgain(ctx context.Context, incidentID string) error {
	var stepID, clears, state string
	err := r.store.DB.QueryRowContext(ctx, `SELECT step_id, clears, state FROM incidents WHERE id = ? AND born = 'step'`,
		incidentID).Scan(&stepID, &clears, &state)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return IncidentGone.New()
	case err != nil:
		return errs.Database.Wrap(err)
	case state != "open":
		return nil
	case clears != "":
		return r.Holds(ctx, clears)
	}
	var kind, subject, name string
	err = r.store.DB.QueryRowContext(ctx, `SELECT subject_kind, subject_id, name FROM steps WHERE id = ?`, stepID).Scan(&kind, &subject, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return IncidentGone.New()
	}
	if err != nil {
		return errs.Database.Wrap(err)
	}
	err = r.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		return r.Ask(ctx, tx, change.Resource(kind), subject, step.Name(name), PriorityOpened)
	})
	r.Wake()
	return err
}

// healers are the conditions a model call that worked shows to hold.
var healers = []string{"key", "credit", "provider"}

// callWorked heals what a run's call that worked shows to hold. The run
// counts the heal as seen (run.healed): if it then fails for want of the
// same thing, that came after, and is no reason to run it again at once.
func (r *Runner) callWorked(run *Run) {
	r.mu.Lock()
	var heal []string
	for _, c := range healers {
		if r.broken[c] {
			heal = append(heal, c)
		}
	}
	r.mu.Unlock()
	for _, c := range heal {
		if err := r.holds(context.Background(), c, false); err != nil {
			slog.Warn("runner: heal", "condition", c, "err", err)
			continue
		}
		r.mu.Lock()
		run.healed[c]++
		r.mu.Unlock()
	}
}

// setCondition writes whether a condition holds, with what is wrong while
// it does not and the action that fixes it, if one does: a condition that
// holds is written with no fix, so a fix never outlives its error.
func setCondition(ctx context.Context, tx *sql.Tx, id string, holds bool, why errs.View, fix string) error {
	raw := "null"
	if !holds {
		var err error
		if raw, err = jsonText(why); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO conditions (id, holds, since, error, fix) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET holds = excluded.holds, error = excluded.error, fix = excluded.fix,
			since = CASE WHEN conditions.holds = excluded.holds THEN conditions.since ELSE excluded.since END`,
		id, holds, db.Now(), raw, fix)
	return errs.Database.Of(err)
}

// Running is the ids of the steps running now.
func (r *Runner) Running() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.running))
	for id := range r.running {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}
