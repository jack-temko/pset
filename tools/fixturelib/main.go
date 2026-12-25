// Command fixturelib builds a sample library on the new backend's store, to
// look at every screen with no model call, no key and none of Jack's books:
// two courses with materials from testdata/ (one a scan with no contents),
// assignments in progress, finished and turned in, one with a problem in
// each state and one with a guide in each, answered questions in Ask, memories, study time and what the
// calls cost.
//
//	go run ./tools/fixturelib DATA_DIR     (make sample: .dev/data)
//
// What the student does goes through the real actions and the PDFs through
// the real import; only what a model would make is written here. It refuses
// a directory that already holds a store.db, and Jack's library and the
// test library however the path is spelled. Run it from the repo root.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/backend"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/pagenum"
	"github.com/jackt/pset/internal/probnum"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
)

func main() {
	if len(os.Args) != 2 || strings.HasPrefix(os.Args[1], "-") {
		fmt.Fprintln(os.Stderr, "usage: fixturelib <data-dir>")
		os.Exit(2)
	}
	if err := build(context.Background(), os.Args[1], time.Now().UTC()); err != nil {
		fmt.Fprintln(os.Stderr, "fixturelib:", err)
		os.Exit(1)
	}
	fmt.Println("sample library in", os.Args[1])
}

// manifest is the part of testdata/manifest.json the sample reads.
type manifest struct {
	Digital entry `json:"digital"`
	Flat    entry `json:"flat"`
	Scanned entry `json:"scanned"`
}

type entry struct {
	File    string `json:"file"`
	Pages   int    `json:"pages"`
	Title   string `json:"title"`
	Outline []head `json:"outline"`
	Heads   []head `json:"headings"`
}

type head struct {
	Title string `json:"title"`
	Page  int    `json:"page"`
	Level int    `json:"level"`
}

func share(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return name
	}
	return filepath.Join(home, ".local", "share", name)
}

func resolve(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	// The deepest part that exists is resolved, so a symlink can't hide a
	// protected folder.
	rest := ""
	for cur := abs; ; cur = filepath.Dir(cur) {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		if filepath.Dir(cur) == cur {
			return abs
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}

func inside(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// refuse says why dir may not be built into, or returns nil.
func refuse(dir string) error {
	dst := resolve(dir)
	if _, err := os.Stat(filepath.Join(dst, "store.db")); err == nil {
		return fmt.Errorf("%s already has a store.db: not building over it", dst)
	}
	protected := []string{resolve(share("pset")), resolve(share("pset-test-library"))}
	if v := os.Getenv("PSET_DATA"); v != "" {
		protected = append(protected, resolve(v))
	}
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		protected = append(protected, resolve(filepath.Join(v, "pset")))
	}
	for _, p := range protected {
		if dst == p || inside(dst, p) || inside(p, dst) {
			return fmt.Errorf("%s is, holds or is inside %s: not building there", dst, p)
		}
	}
	return nil
}

// sample is the library being built.
type sample struct {
	ctx   context.Context
	store *store.Store
	steps *runner.Runner
	back  *backend.Backend
	now   time.Time
}

func build(ctx context.Context, dir string, now time.Time) error {
	b, err := open(ctx, dir, now)
	if err != nil {
		return err
	}
	defer cleanup.Close(b.store.DB)
	return b.fill()
}

// open is an empty library in dir, with the features on it.
func open(ctx context.Context, dir string, now time.Time) (*sample, error) {
	if err := refuse(dir); err != nil {
		return nil, err
	}
	if _, err := os.Stat("testdata"); err != nil {
		// Before anything is made that the next run would refuse.
		return nil, fmt.Errorf("run it from the repo root: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	st, err := store.Open(ctx, filepath.Join(dir, "store.db"))
	if err != nil {
		return nil, err
	}
	// No room for a model, the scan reader or the embedder: an import only
	// looks at its file and reads a digital one's pages.
	limits := map[string]int{"embedder": 0, "reader": 0}
	for _, j := range llm.Jobs {
		limits[j.Model] = 0
	}
	b := &sample{ctx: ctx, store: st, now: now, steps: runner.New(st, runner.Options{DataDir: dir, Limits: limits})}
	b.back = backend.New(st, backend.Options{Runner: b.steps, DataDir: dir, ChatModel: llm.Writer.Model, EmbedModel: llm.EmbedModel})
	return b, nil
}

func (b *sample) fill() error {
	raw, err := os.ReadFile(filepath.Join("testdata", "manifest.json"))
	if err != nil {
		return err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	thunder, err := b.act("course.add", in{"name": "ECE 210"}, "")
	if err != nil {
		return err
	}
	weather, err := b.act("course.add", in{"name": "ATMS 201"}, "")
	if err != nil {
		return err
	}
	// Staggered, so the shelves have an order.
	digital, err := b.addMaterial(thunder, m.Digital, m.Digital.Outline, true, 96*time.Hour)
	if err != nil {
		return err
	}
	scanned, err := b.addMaterial(thunder, m.Scanned, nil, false, 72*time.Hour)
	if err != nil {
		return err
	}
	flat, err := b.addMaterial(weather, m.Flat, m.Flat.Heads, true, 48*time.Hour)
	if err != nil {
		return err
	}
	if err := b.importAll(digital, flat, scanned); err != nil {
		return err
	}
	if err := errors.Join(b.addSets(thunder, digital, true), b.addSets(weather, flat, false),
		b.addTurns(thunder, digital), b.addMemories(thunder), b.addStudy(thunder, weather)); err != nil {
		return err
	}
	// Nothing to take back: Ctrl+Z on a sample must not undo its making.
	return b.sql(`DELETE FROM actions`)
}

// in is an action's input.
type in map[string]any

// act runs a student action, and returns the id of what it made or changed.
// at, when given, is when what it made was made, in table.column form.
func (b *sample) act(id string, input in, madeAt string, ago ...time.Duration) (string, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	done, err := b.back.Actions.Run(b.ctx, id, raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", id, err)
	}
	if madeAt != "" {
		table, col, _ := strings.Cut(madeAt, ".")
		err = b.sql(`UPDATE `+table+` SET `+col+` = ? WHERE id = ?`, db.At(b.now.Add(-ago[0])), done.ID)
	}
	return done.ID, err
}

// sql writes as PSet: what a model or time itself would have made.
func (b *sample) sql(q string, args ...any) error {
	return b.store.Write(b.ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(b.ctx, q, args...)
		return err
	})
}

// shelved is a material and the version it is.
type shelved struct {
	id, version string
	entry       entry
	heads       []head
	textbook    bool
	at          time.Time
}

func (b *sample) addMaterial(course string, e entry, heads []head, textbook bool, ago time.Duration) (shelved, error) {
	f, err := os.Open(filepath.Join("testdata", e.File))
	if err != nil {
		return shelved{}, err
	}
	defer cleanup.Close(f)
	up, err := b.back.Materials.Stage(f, e.File)
	if err != nil {
		return shelved{}, err
	}
	id, err := b.act("material.add", in{"courseId": course, "uploadId": up.ID}, "materials.added_at", ago)
	if err != nil {
		return shelved{}, err
	}
	m := shelved{id: id, entry: e, heads: heads, textbook: textbook, at: b.now.Add(-ago)}
	return m, b.store.DB.QueryRowContext(b.ctx, `SELECT version_id FROM materials WHERE id = ?`, id).Scan(&m.version)
}

// importAll has the runner look at each file, then writes what the rest of
// an import would have read off it.
func (b *sample) importAll(ms ...shelved) error {
	ctx, stop := context.WithTimeout(b.ctx, time.Minute)
	defer stop()
	ran := make(chan error, 1)
	go func() { ran <- b.steps.Run(ctx) }()
	for done := 0; done < len(ms); {
		var bad string
		if err := b.store.DB.QueryRowContext(b.ctx, `SELECT count(*) FILTER (WHERE state = 'done'),
			coalesce((SELECT detail FROM incidents LIMIT 1), '') FROM steps WHERE name = ?`, step.NameExamine).Scan(&done, &bad); err != nil {
			return err
		}
		if bad != "" || ctx.Err() != nil {
			stop()
			return errors.Join(fmt.Errorf("a file could not be looked at (is poppler installed?): %s", bad), <-ran)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if err := <-ran; err != nil {
		return err
	}
	for _, m := range ms {
		if err := b.imported(m); err != nil {
			return fmt.Errorf("%s: %w", m.entry.File, err)
		}
	}
	return nil
}

func (b *sample) imported(m shelved) error {
	title := m.entry.Title
	if title == "" {
		title = "Station primer (scan)"
		for n := 1; n <= m.entry.Pages; n++ {
			if err := b.sql(`INSERT INTO pages (version_id, number, text, status) VALUES (?, ?, 'A page of the scanned primer.', 'text')`, m.version, n); err != nil {
				return err
			}
		}
	}
	for i, h := range m.heads {
		end := m.entry.Pages
		if i+1 < len(m.heads) {
			end = max(h.Page, m.heads[i+1].Page-1)
		}
		if err := b.sql(`INSERT INTO sections (id, version_id, title, page, end_page, level, position) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), m.version, h.Title, h.Page, end, h.Level, i); err != nil {
			return err
		}
	}
	runs, err := json.Marshal([]pagenum.Run{{From: 1, Offset: 0}})
	if err != nil {
		return err
	}
	problems := []byte("null")
	if m.textbook {
		problems, err = json.Marshal(probnum.Style{
			Form: probnum.FormChapter, Where: probnum.WhereChapter, Heading: "Problems", Sure: true,
			Example: &probnum.Example{Label: "2.1", Page: min(4, m.entry.Pages)},
		})
		if err != nil {
			return err
		}
	}
	if err := b.sql(`UPDATE versions SET title = ?, textbook = ?, page_runs = ?, problems = ?, pages_read = page_count WHERE id = ?`,
		title, m.textbook, string(runs), string(problems), m.version); err != nil {
		return err
	}
	if err := b.done(change.ResourceVersion, m.version, m.at); err != nil {
		return err
	}
	return b.addCalls(change.ResourceVersion, m.version, step.NameContents, m.at, importCalls)
}

// done marks every step of a thing done, on its inputs as they are, but a
// problem's guide and check, which guide does.
func (b *sample) done(kind change.Resource, id string, at time.Time) error {
	rows, err := b.store.DB.QueryContext(b.ctx, `SELECT name FROM steps WHERE subject_kind = ? AND subject_id = ?`, kind, id)
	if err != nil {
		return err
	}
	var names []step.Name
	for rows.Next() {
		var n step.Name
		if err := rows.Scan(&n); err != nil {
			cleanup.Close(rows)
			return err
		}
		if n != step.NameGuide && n != step.NameCheck {
			names = append(names, n)
		}
	}
	cleanup.Close(rows)
	if err := rows.Err(); err != nil {
		return err
	}
	for i, n := range names {
		hash, err := b.steps.InputHash(b.ctx, kind, id, n)
		if err != nil {
			return err
		}
		from := at.Add(time.Duration(i) * 20 * time.Second)
		if err := b.sql(`UPDATE steps SET state = 'done', attempts = 1, input_hash = ?, started_at = ?, ended_at = ? WHERE subject_kind = ? AND subject_id = ? AND name = ?`,
			hash, db.At(from), db.At(from.Add(20*time.Second)), kind, id, n); err != nil {
			return err
		}
	}
	return nil
}

// problem is one problem of a sample assignment and how it stands.
type problem struct {
	text   string
	state  string // found (the default), typed, missing or waiting
	guide  string // written and checked (the default), or as guides.go lists
	figure bool
	done   bool
}

const (
	typed   = "typed"
	missing = "missing"
	waiting = "waiting"
)

// addSets adds a course's assignments. every gives it each kind: one in
// progress, one all done, one turned in, one with a problem in each state
// and one with a guide in each; else it has one in progress and one with no problems.
func (b *sample) addSets(course string, m shelved, every bool) error {
	day := func(d int) string { return b.now.AddDate(0, 0, d).Format("2006-01-02") }
	progress := []problem{{text: "Problem 2.1", figure: true, done: true}, {text: "Problem 2.2", figure: true}, {text: "Problem 2.3"}, {text: "Problem 3.4"}}
	allDone := []problem{{text: "Problem 1.1", done: true}, {text: "Problem 1.2", figure: true, done: true}, {text: "Problem 1.5", done: true}}
	type set struct {
		title    string
		due      int
		turnedIn bool
		problems []problem
	}
	sets := []set{{"Problem set 2", 2, false, progress}, {"Problem set 3", 9, false, nil}}
	if every {
		sets = []set{
			{"Problem set 0", -8, true, allDone},
			{"Problem set 1", 1, false, allDone},
			{"Problem set 2", 3, false, progress},
			{"Problem set 3 (every state)", 10, false, []problem{
				{text: "Problem 4.1", figure: true},
				{text: "Explain in your own words why a kettle's collar must be re-silvered.", state: typed},
				{text: "Problem 9.99", state: missing},
				{text: "Problem 4.2", state: waiting},
			}},
			// The one not asked for is past the first three not done, which
			// PSet writes ahead.
			{"Problem set 4 (every guide)", 12, false, []problem{
				{text: "Problem 5.1", guide: corrected},
				{text: "Problem 5.2", figure: true, guide: failed},
				{text: "Problem 5.3", guide: stale},
				{text: "Problem 5.4", figure: true, guide: writing},
				{text: "Problem 5.5", guide: unchecked},
				{text: "Problem 5.6", guide: notAsked},
			}},
		}
	}
	for i, s := range sets {
		ago := time.Duration(len(sets)-i) * 6 * time.Hour
		id, err := b.act("set.add", in{"courseId": course, "title": s.title, "due": day(s.due)}, "sets.created_at", ago)
		if err != nil {
			return err
		}
		if err := b.addProblems(id, m, s.problems, b.now.Add(-ago)); err != nil {
			return fmt.Errorf("%s: %w", s.title, err)
		}
		if s.turnedIn {
			if _, err := b.act("set.turn_in", in{"id": id, "turnedIn": true}, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *sample) addProblems(setID string, m shelved, ps []problem, at time.Time) error {
	if len(ps) == 0 {
		return b.done(change.ResourceSet, setID, at)
	}
	drafts := []in{}
	for _, p := range ps {
		drafts = append(drafts, in{"text": p.text, "find": p.state != typed})
	}
	if _, err := b.act("question.add", in{"setId": setID, "drafts": drafts}, ""); err != nil {
		return err
	}
	rows, err := b.store.DB.QueryContext(b.ctx, `SELECT id FROM questions WHERE set_id = ? ORDER BY position`, setID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			cleanup.Close(rows)
			return err
		}
		ids = append(ids, id)
	}
	cleanup.Close(rows)
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) != len(ps) {
		return fmt.Errorf("%d problems became %d", len(ps), len(ids))
	}
	left := false
	for i, p := range ps {
		if err := b.sql(`UPDATE questions SET difficulty = ? WHERE id = ?`, 1+(i*2)%5, ids[i]); err != nil {
			return err
		}
		switch p.state {
		case waiting:
			// Its steps are left to run: with no key saved, on the key.
			left = true
			continue
		case missing:
			// Its guide is not asked for until it is found.
			if err := errors.Join(b.notFound(ids[i], p, at), b.guideSteps(ids[i], step.StateNotAsked, step.StateNotAsked, at)); err != nil {
				return err
			}
			continue
		case typed:
		default:
			if err := b.found(ids[i], m, p, i); err != nil {
				return err
			}
		}
		if err := b.done(change.ResourceQuestion, ids[i], at); err != nil {
			return err
		}
		if p.state != typed {
			if err := errors.Join(b.addCalls(change.ResourceQuestion, ids[i], step.NameFind, at, findCalls),
				b.addCalls(change.ResourceQuestion, ids[i], step.NameFigures, at, figureCalls)); err != nil {
				return err
			}
		}
		if err := b.guide(ids[i], m, p, at); err != nil {
			return err
		}
		if p.done {
			if _, err := b.act("question.done", in{"id": ids[i], "done": true}, ""); err != nil {
				return err
			}
		}
	}
	if left {
		// The ranking waits for every find.
		return nil
	}
	if err := b.done(change.ResourceSet, setID, at); err != nil {
		return err
	}
	return b.addCalls(change.ResourceSet, setID, step.NameRank, at, rankCalls)
}

// found writes the find a problem has, on a page of the material: the
// page's heading boxed as its words, and the text under it as its figure
// (the sample PDFs have no drawings), with how it reads.
func (b *sample) found(id string, m shelved, p problem, i int) error {
	page := min(3+i%3, m.entry.Pages)
	label := strings.TrimPrefix(p.text, "Problem ")
	figures := []in{}
	boxes := []in{{"page": page, "x": 0.1, "y": 0.065, "w": 0.8, "h": 0.035, "kind": "text"}}
	said := "Use the chapter to explain the result, and say which reading you relied on."
	if p.figure {
		figures = []in{{"label": "Figure " + label, "rect": in{"x": 0.1, "y": 0.105, "w": 0.8, "h": 0.12}}}
		boxes = append(boxes, in{"page": page, "x": 0.1, "y": 0.105, "w": 0.8, "h": 0.12, "kind": "figure"})
		said = "For the arrangement in Figure " + label + ", find the collar's reading and say when it must next be re-silvered."
	}
	vals := make([]string, 0, 3)
	for _, v := range []any{boxes, figures, []doc.Run{{T: said}}} {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		vals = append(vals, string(raw))
	}
	if err := b.sql(`INSERT INTO finds (id, question_id, version_id, page, label, boxes, figures, statement) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), id, m.version, page, label, vals[0], vals[1], vals[2]); err != nil || !p.figure {
		return err
	}
	lines, err := json.Marshal([][]doc.Run{{{T: "The collar meter reads 0.37 karsts."}}, {{T: "The kettle is moored at 40 fathoms."}}})
	if err != nil {
		return err
	}
	doubts, err := json.Marshal([][]doc.Run{{{T: "Whether the striker is above or below the collar."}}})
	if err != nil {
		return err
	}
	return b.sql(`INSERT INTO readings (id, question_id, lines, doubts) VALUES (?, ?, ?, ?)`, uuid.NewString(), id, string(lines), string(doubts))
}

// notFound fails a problem's find as the finder would.
func (b *sample) notFound(id string, p problem, at time.Time) error {
	entry, ok := errs.Lookup("work.not_found")
	if !ok {
		return errors.New("no work.not_found in the error catalog")
	}
	return b.fail(id, step.NameFind, entry.New("name", "problem "+strings.TrimPrefix(p.text, "Problem ")), "cant", at)
}

// addTurns adds two answered questions to a course's Ask. They carry what
// real answers do, so every block has somewhere to be looked at: inline
// math, a fraction, a matrix and an equation on its own line, a derivation,
// a callout, and paragraphs long enough to wrap.
func (b *sample) addTurns(course string, m shelved) error {
	tools := `[{"tool":"search","label":"Searched 'Voss Register'","after":0},{"tool":"read_pages","label":"Read page 3","after":0}]`
	for i, t := range turnAnswers {
		at := b.now.Add(-time.Duration(5-i) * time.Hour)
		id, answer := uuid.NewString(), ""
		if err := b.store.Write(b.ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(b.ctx, `INSERT INTO turns (id, course_id, question, version_id, tools, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
				id, course, t.question, m.version, tools, db.At(at)); err != nil {
				return err
			}
			var err error
			if answer, err = document.Create(b.ctx, tx, change.ResourceTurn, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(b.ctx, `UPDATE turns SET answer_id = ? WHERE id = ?`, answer, id); err != nil {
				return err
			}
			return b.steps.Start(b.ctx, tx, change.ResourceTurn, id)
		}); err != nil {
			return err
		}
		w := b.back.Documents.Write(b.ctx, answer, doc.Options{Mode: doc.Ask, PageCount: m.entry.Pages})
		w.Feed(t.answer + "\n")
		w.Finish()
		if err := errors.Join(w.Done(), b.done(change.ResourceTurn, id, at), b.addCalls(change.ResourceTurn, id, step.NameAnswer, at, turnCalls)); err != nil {
			return err
		}
	}
	return nil
}

func (b *sample) addMemories(course string) error {
	for _, text := range []string{"Write complex numbers in polar form.", "Our professor calls the collar reading \"the karst\"."} {
		if _, err := b.act("memory.add", in{"courseId": course, "text": text}, ""); err != nil {
			return err
		}
	}
	return nil
}

// The answers of the two Ask turns, as model-format lines. The shapes copy a
// real answer's (a paragraph with inline math and a page cite, a math block, a
// derivation, a callout); the words are about the sample book.
var turnAnswers = []struct{ question, answer string }{
	{
		"What is the Voss Register, and how are storms counted in it?",
		`{"type":"para","text":"The Voss Register of 1912 catalogued \\(n = 34\\) storm families across the Mirefill Basin [p. 3]. Each family is counted once however many storms it produced in a season, so the register is a count of kinds of storm and not of storms, which is why the number barely moves from one decade to the next even when the weather itself changes a great deal."}
{"type":"math","tex":"\\frac{\\text{families seen}}{\\text{storms recorded}} = \\frac{34}{1{,}208} \\approx 0.028"}
{"type":"para","text":"Read the ratio as how repetitive the basin's weather is: a small value means many storms share a family. The register also stores each family's mean intensity \\(\\bar I\\) and its spread \\(\\sigma_I\\) as a vector, so a family is a point you can compare with another."}
{"type":"callout","tone":"insight","title":"Why count families","text":"Counting families keeps the register short enough to read in an afternoon, and it is what lets two stations compare notes without sharing every record."}`,
	},
	{
		"How often must a collar be re-silvered, and what does the meter read when it is healthy?",
		`{"type":"para","text":"A collar must be re-silvered every \\(T = 82\\) days; ringers call the chore silverpoint [p. 4]. A healthy gavel reads \\(0.37\\) karsts on the collar meter [p. 5], and the reading drifts down as the silver wears, so the two facts go together: the meter tells you when you are close to \\(T\\) before the calendar does."}
{"type":"derivation","steps":[{"tex":"r(t) = r_0 \\left(1 - \\frac{t}{2T}\\right)","why":"A simple model: the reading falls linearly to half its starting value over \\(T\\) days."},{"tex":"r(T) = \\frac{r_0}{2} = \\frac{0.37}{2} = 0.185","why":"At the re-silvering date the meter should read about half of a healthy gavel."}]}
{"type":"math","tex":"M = \\begin{pmatrix} 0.37 & 0.185 \\\\ 82 & 41 \\end{pmatrix}"}
{"type":"note","text":"The matrix \\(M\\) only lists the two readings against the two ages (new and due), one row for the meter and one for the days."}`,
	},
}

// A call the sample records: real-shaped, never made.
type call struct {
	after     time.Duration
	ms        int64
	in, out   int
	reasoning int
	cached    int
	cost      float64
}

var (
	findCalls   = []call{{0, 2100, 8200, 212, 0, 0, 0.0004}, {3 * time.Second, 1900, 5100, 160, 0, 2000, 0.0003}}
	figureCalls = []call{{0, 1700, 2400, 140, 0, 0, 0.0002}, {0, 1800, 2400, 151, 0, 0, 0.0002}, {0, 1600, 2400, 133, 0, 0, 0.0002}}
	rankCalls   = []call{{0, 1300, 1400, 88, 0, 0, 0.0003}}
	guideCalls  = []call{{0, 5200, 5200, 900, 640, 0, 0.0016}, {6 * time.Second, 14800, 7400, 2600, 1100, 5000, 0.0034}}
	checkCalls  = []call{{0, 9400, 1900, 1500, 1300, 0, 0.0021}, {20 * time.Second, 1500, 700, 60, 0, 0, 0.0002}}
	turnCalls   = []call{
		{0, 3100, 3000, 240, 180, 0, 0.0007},
		{4 * time.Second, 3600, 4800, 310, 220, 2600, 0.0006},
		{8 * time.Second, 6800, 6100, 920, 400, 4400, 0.0012},
	}
	importCalls = []call{{0, 2700, 4600, 300, 0, 0, 0.0006}, {time.Minute, 13000, 23000, 3600, 2000, 0, 0.0032}}
)

// addCalls records what a step's work cost.
func (b *sample) addCalls(kind change.Resource, id string, name step.Name, at time.Time, cs []call) error {
	model := llm.Reader.Model
	if name == step.NameAnswer || name == step.NameContents || name == step.NameGuide || name == step.NameCheck {
		model = llm.Writer.Model
	}
	for _, c := range cs {
		if err := b.sql(`INSERT INTO calls (step_id, attempt, at, model, answered, ms, prompt_tokens, completion_tokens, reasoning_tokens, cached_tokens, cost, counted)
			SELECT id, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1 FROM steps WHERE subject_kind = ? AND subject_id = ? AND name = ?`,
			db.At(at.Add(c.after)), model, model, c.ms, c.in, c.out, c.reasoning, c.cached, c.cost, kind, id, name); err != nil {
			return err
		}
	}
	return nil
}

// weekStart is Monday 00:00 of now's week in the local time zone, the way the
// app asks for the week (web/src/api/activity.ts).
func weekStart(now time.Time) time.Time {
	l := now.In(time.Local)
	d := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.Local)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// addStudy adds this week's study time in two courses, so Home draws its
// week. The stretches sit between the week's start and now, squeezed
// together when little of the week has passed, so they are always inside
// the week the app asks for.
func (b *sample) addStudy(first, second string) error {
	stretches := []struct {
		course, kind string
		ago, mins    float64 // minutes before now it started, and its length
	}{
		{first, "homework", 150, 40},
		{first, "reading", 100, 25},
		{first, "asking", 60, 10},
		{second, "reading", 45, 30},
	}
	const need = 200 // minutes the layout above spans, with room to spare
	scale := 1.0
	if span := b.now.Sub(weekStart(b.now)).Minutes(); span < need {
		scale = span / need
	}
	mins := func(m float64) time.Duration { return time.Duration(m * scale * float64(time.Minute)) }
	for _, st := range stretches {
		from := b.now.Add(-mins(st.ago))
		if err := b.sql(`INSERT INTO study (id, course_id, kind, started, ended) VALUES (?, ?, ?, ?, ?)`,
			uuid.NewString(), st.course, st.kind, db.At(from), db.At(from.Add(mins(st.mins)))); err != nil {
			return err
		}
	}
	return nil
}
