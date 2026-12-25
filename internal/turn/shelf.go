package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackt/pset/internal/agent"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/store"
)

// The old tutor reads one book, and cites it as [p. N]. In a course that
// book is one of its materials, picked here for each question; the others
// are reached by two tools of their own, which are there, with what the
// prompt says of them, only when the course has others. A course with one
// textbook asks exactly as the old app did.

// maxOthers bounds the other materials a prompt lists.
const maxOthers = 40

// shelved is a material as Ask may read it: by its current version.
type shelved struct{ materialID, versionID string }

// shelf is the course's materials with pages, in the order Ask would take
// them as its book: textbooks before the rest and assignment sheets last,
// the one most of the course's problems were found in first, then the
// oldest.
func (s *Service) shelf(ctx context.Context, courseID string) ([]shelved, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT m.id, v.id FROM materials m JOIN versions v ON v.id = m.version_id
		WHERE m.course_id = ? AND m.removed_at = '' AND v.page_count > 0
		ORDER BY `+store.MaterialTextbook+` DESC,
			EXISTS (SELECT 1 FROM sets t WHERE t.sheet_id = m.id),
			(SELECT count(*) FROM finds f JOIN versions fv ON fv.id = f.version_id
				WHERE fv.material_id = m.id AND f.removed_at = '') DESC,
			m.added_at, m.id`, courseID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	var out []shelved
	for rows.Next() {
		var m shelved
		if err := rows.Scan(&m.materialID, &m.versionID); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		out = append(out, m)
	}
	return out, errs.Database.Of(rows.Err())
}

// pick is the course's book for this question and its other materials: the
// textbook the problem it is about was found in; else the one the last
// question was answered from, so a follow-up stays on it; else the shelf's
// first. ok is false in a course with nothing to read.
func (s *Service) pick(ctx context.Context, t Turn) (book shelved, others []shelved, ok bool, err error) {
	shelf, err := s.shelf(ctx, t.CourseID)
	if err != nil || len(shelf) == 0 {
		return shelved{}, nil, false, err
	}
	about := ""
	if t.About != nil {
		about = t.About.QuestionID
	}
	var found, last string
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT
		ifnull((SELECT v.material_id FROM finds f JOIN versions v ON v.id = f.version_id JOIN materials m ON m.id = v.material_id
			WHERE f.question_id = ?1 AND f.removed_at = ''
			AND (SELECT `+store.MaterialTextbook+` FROM versions v WHERE v.id = m.version_id) = 1), ''),
		ifnull((SELECT v.material_id FROM turns t JOIN versions v ON v.id = t.version_id
			WHERE t.course_id = ?2 AND t.removed_at = '' AND `+earlier+`
			ORDER BY t.created_at DESC, t.rowid DESC LIMIT 1), '')`, about, t.CourseID, t.ID).Scan(&found, &last)
	if err != nil {
		return shelved{}, nil, false, errs.Database.Wrap(err)
	}
	at := 0
	for _, want := range []string{last, found} { // found has the last word
		for i, m := range shelf {
			if m.materialID == want {
				at = i
			}
		}
	}
	for i, m := range shelf {
		if i != at && len(others) < maxOthers {
			others = append(others, m)
		}
	}
	return shelf[at], others, true, nil
}

// earlier is SQL true for a turn t asked before the one with id ?3.
const earlier = `(t.created_at, t.rowid) < (SELECT created_at, rowid FROM turns WHERE id = ?3)`

// nothingToRead is what the prompt adds in a course with no materials.
const nothingToRead = `This course has no textbook or other material yet, so there is nothing to search, read or cite.
If the question needs one, say so; otherwise answer from general knowledge.`

// others are the course's other materials, as the model's two tools for them
// read them.
type others struct {
	s     *Service
	lib   homework.Library
	books []homework.Book
	step  func(label string, running bool)
}

func (o *others) name(i int) string { return fmt.Sprintf("m%d", i+1) }

// prompt lists them, with how to use them.
func (o *others) prompt() string {
	var b strings.Builder
	b.WriteString("The course has other materials too, beside the textbook:\n")
	for i, m := range o.books {
		fmt.Fprintf(&b, "- %s: %q, %d pages\n", o.name(i), m.Title, m.PageCount)
	}
	b.WriteString(`search_materials looks through all of them and read_material reads one's pages. Use them when the
question is about one, or when the textbook doesn't cover it. Say in words which one you used and
where ("Lecture 4, page 3"): [p. N] always means a page of the textbook.`)
	return b.String()
}

const (
	otherHits    = 6
	maxOtherRead = 3
	maxPageText  = 5000
)

// tools are the two the loop gets beside the textbook's.
func (o *others) tools() []agent.Tool {
	return []agent.Tool{{
		Def: llm.NewTool("search_materials", "Search the course's other materials (not the textbook) for pages about something. Returns the best pages with a snippet of each.",
			json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"What to look for, in a few words."}},"required":["query"]}`)),
		Run: o.search,
	}, {
		Def: llm.NewTool("read_material", "Read the text of a page of one of the course's other materials, or of up to three pages in a row.",
			json.RawMessage(`{"type":"object","properties":{"material":{"type":"string","description":"Which one, by its id: m1, m2, …"},"page":{"type":"integer","description":"The page number."},"to":{"type":"integer","description":"The last page, to read a range."}},"required":["material","page"]}`)),
		Run: o.read,
	}}
}

const badArguments = "Error: the arguments weren't valid JSON."

func (o *others) search(ctx context.Context, raw string) string {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return badArguments
	}
	q := strings.TrimSpace(args.Query)
	o.step(fmt.Sprintf("Searching the course for ‘%s’…", q), true)
	ids := make([]string, len(o.books))
	at := map[string]int{}
	for i, b := range o.books {
		ids[i], at[b.ID] = b.ID, i
	}
	hits, err := o.s.c.Materials.SearchAll(ctx, ids, q, otherHits)
	if err != nil {
		o.step(fmt.Sprintf("Searched the course for ‘%s’ · failed", q), false)
		return "Error: search failed: " + err.Error()
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Pages matching %q, best first:\n", q)
	for _, h := range hits {
		b := o.books[at[h.VersionID]]
		text, err := o.lib.PageText(ctx, h.VersionID, h.Page)
		if err != nil {
			continue
		}
		fmt.Fprintf(&out, "\n%s, %q, %s:\n%s\n", o.name(at[h.VersionID]), b.Title, agent.PageName(h.Page, b.Pages), agent.Snippet(text, q))
	}
	pages := "pages"
	if len(hits) == 1 {
		pages = "page"
	}
	o.step(fmt.Sprintf("Searched the course for ‘%s’ · %d %s", q, len(hits), pages), false)
	return out.String()
}

func (o *others) read(ctx context.Context, raw string) string {
	var args struct {
		Material string `json:"material"`
		Page     int    `json:"page"`
		To       int    `json:"to"`
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return badArguments
	}
	b, err := o.book(args.Material)
	if err != nil {
		return "Error: " + err.Error()
	}
	from, to := args.Page, min(max(args.To, args.Page), args.Page+maxOtherRead-1)
	label := fmt.Sprintf("%s, p. %d", b.Title, from)
	if to > from {
		label = fmt.Sprintf("%s, p. %d–%d", b.Title, from, to)
	}
	o.step("Reading "+label+"…", true)
	var out strings.Builder
	for p := from; p <= to; p++ {
		pdf, ok := b.Pages.PDF(p)
		if !ok || pdf < 1 || pdf > b.PageCount {
			fmt.Fprintf(&out, "p. %d: %q has no such page.\n", p, b.Title)
			continue
		}
		text, err := o.lib.PageText(ctx, b.ID, pdf)
		if err != nil {
			fmt.Fprintf(&out, "p. %d: it couldn't be read.\n", p)
			continue
		}
		fmt.Fprintf(&out, "p. %d:\n%s\n\n", p, agent.Clip(text, maxPageText))
	}
	o.step("Read "+label, false)
	return out.String()
}

func (o *others) book(name string) (homework.Book, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	for i, b := range o.books {
		if name == o.name(i) || strings.EqualFold(name, b.Title) {
			return b, nil
		}
	}
	return homework.Book{}, errors.New("there's no material called " + name)
}
