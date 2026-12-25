package homework

import (
	"context"
	"errors"

	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/llm"
	"github.com/jackt/pset/internal/pdf"
)

// The finder's craft, for the new backend's find step (track 5b of
// ideas/backend-courses.md): the old finder's own code, unchanged but for
// its model calls going through a wrap, so what was won by an eval carries
// over word for word, as library/craft.go does for the import. When the
// old service goes at the cut-over, what is left of this package is the
// craft, and it is renamed then.

// FindModel is the model a find asks.
type FindModel = model

// NewFindModel is the model a find asks. Wrap, when set, is given every
// request first: the step runner keys its calls so.
func NewFindModel(client *llm.Client, name string, wrap func(llm.ChatRequest) llm.ChatRequest) FindModel {
	return model{client: client, name: name, wrap: wrap}
}

// FoundFigure is a figure a find shows: its label, its page when not the
// problem's, and its box.
type FoundFigure = figure

// Located is where a problem was found in a book and what it says: its
// page, its label as printed, its words, the box around it on the page, and
// its figures.
type Located = location

// Problem is what a find looks for: the student's text (a reference, or the
// problem's words), the label it was read as, and the page they pointed to,
// if any.
type Problem struct {
	ID     string
	Text   string
	Label  string
	Pinned *int
}

// Find looks for a problem in one book with the old finder's ladder: a
// pinned page only; else where the book's numbering says it must be; else
// search, wider, then a sweep of the chapter. Activity is told what it is
// doing. A problem not in the book fails with an error NotFound says so of.
func Find(ctx context.Context, m FindModel, lib Library, book Book, p Problem, activity func(string)) (Located, error) {
	if activity == nil {
		activity = func(string) {}
	}
	s := &Service{c: Config{Library: lib, Activity: activity}}
	q := row{Question: Question{ID: p.ID, Text: p.Text, Label: p.Label, InBook: true}, BookID: book.ID, Pinned: p.Pinned}
	return s.locate(ctx, m, book, q)
}

// NotFound says whether err is a find's "not in this book".
func NotFound(err error) bool { return errors.Is(err, notFoundInBook) }

// Placeable says whether a problem's text is a reference the book's
// numbering places, so a find there looks only where it must be.
func Placeable(book Book, text string) bool {
	_, ok := ParseRefs(text, book.Problems)
	return ok
}

// RewriteReference is a reference the parser can't read ("the 7th one in
// section three") rewritten by the model in the book's own form, when the
// text is worth asking about and the parser reads the rewrite: the first
// problem it names. Empty otherwise; only a help.
func RewriteReference(ctx context.Context, m FindModel, book Book, p Problem) (string, error) {
	if !wantsRewrite(row{Question: Question{Text: p.Text, InBook: true}}, book) {
		return "", nil
	}
	lines, err := rewriteLines(ctx, m, book, p.ID, p.Text)
	if err != nil {
		return "", err
	}
	for _, l := range lines {
		if _, ok := ParseRefs(l, book.Problems); ok {
			return l, nil
		}
	}
	return "", nil
}

// ReadFigures reads a found problem's figures into facts, a line each, and
// the points its readings disagreed on (doubts), as the old guide did: three
// quick readings at once, settled into one with more thought. None when it
// has no figures. id names the problem in the log; activity is told what it
// is doing.
func ReadFigures(ctx context.Context, m FindModel, lib Library, book Book, id string, page int, statement []doc.Run, figures []FoundFigure, activity func(string)) (lines, doubts []string, err error) {
	if activity == nil {
		activity = func(string) {}
	}
	s := &Service{c: Config{Library: lib, Activity: activity}}
	q := row{Question: Question{ID: id, Page: &page, Statement: statement}, FigRect: figures}
	return s.readFigures(ctx, m, book, q, "")
}

// CropFigure is a figure cut from its page, padded as the old worksheet
// padded it, a JPEG width pixels across.
func CropFigure(ctx context.Context, lib Library, bookID string, page int, r pdf.Rect, width int) ([]byte, error) {
	s := &Service{c: Config{Library: lib}}
	return s.crop(ctx, bookID, page, r, width)
}

// FigureWidth is how wide a figure is cropped for the page.
const FigureWidth = cropWidth

// PageOf is the page a figure is on: its own, else the problem's.
func (f figure) PageOf(problemPage int) int {
	if f.Page > 0 {
		return f.Page
	}
	return problemPage
}
