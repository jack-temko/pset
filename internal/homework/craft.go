package homework

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"

	"github.com/jackt/pset/internal/agent"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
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

// RankItem is a problem as a set's ranking reads it: its label, its words
// (the statement found, else the student's text), the professor's notes and
// how many figures it has.
type RankItem struct {
	ID        string
	Label     string
	Text      string
	Statement []doc.Run
	Notes     [][]doc.Run
	Figures   int
}

// Rank is how hard each problem of a set is against the others, 1 to 5,
// as the old ranking scored it: one cheap Reader call over the whole set,
// else (an answer that doesn't check out, or a call that failed for good)
// the heuristic from each statement's length, parts and figures. A failure
// that passes or waits on the student (a key, credit) is returned, for
// the caller to retry or wait on: the heuristic is a fallback, not a
// ranking to keep for an outage.
func Rank(ctx context.Context, m FindModel, items []RankItem) (map[string]int, error) {
	qs := make([]Question, len(items))
	for i, it := range items {
		qs[i] = Question{ID: it.ID, Label: it.Label, Text: it.Text, Statement: it.Statement, Notes: it.Notes, Figures: make([]Figure, it.Figures)}
	}
	if len(qs) == 1 {
		return map[string]int{qs[0].ID: 3}, nil
	}
	reply, err := m.chatOnce(ctx, llm.Reader.Ask(llm.ChatRequest{ReasoningEffort: "low", Messages: []llm.Message{
		llm.TextMessage("system", rankPrompt),
		llm.TextMessage("user", rankList(qs)),
	}}))
	if err == nil {
		scores, perr := parseRank(reply, qs)
		if perr == nil {
			return scores, nil
		}
		err = perr
	}
	if ctx.Err() != nil || passes(err) {
		return nil, err
	}
	slog.Warn("rank: no answer to use, ranking by the heuristic", "err", err)
	return heuristicScores(qs), nil
}

// SheetProblem is one problem as the worksheet prints it: its number and
// label, the page it is on ("p. 95"), its words as crops of the page in
// order (one box, or several when it runs over pages or columns), else its
// statement as text, and its figures' crops.
type SheetProblem struct {
	Position  int
	Label     string
	PageName  string
	Words     [][]byte
	Statement []doc.Run
	Figures   [][]byte
	// Note is said in grey under its label: why it is printed as it is
	// ("Not found yet: as you wrote it").
	Note string
}

// Worksheet is a set as a PDF to print, as the old worksheet laid it out:
// each problem's words and figures, one to a Letter sheet with room to
// work, the first under the set's title and due date ("2006-01-02").
// Nothing revealed: no hints, no walkthroughs. No problems is
// homework.empty_worksheet.
func Worksheet(title, due string, ps []SheetProblem) ([]byte, error) {
	if len(ps) == 0 {
		return nil, emptyWorksheet.New()
	}
	d := pdf.NewSheetDoc()
	for i, p := range ps {
		sheet := d.AddSheet()
		y := margin
		if i == 0 {
			y = header(sheet, title, due, len(ps))
		}
		sheet.Text(margin, y, 11, true, 0, fmt.Sprintf("%d.  %s", p.Position, p.Label))
		if p.PageName != "" {
			sheet.Text(sheetW-margin-60, y+1.5, 8, false, 0.45, p.PageName)
		}
		y += 20
		if p.Note != "" {
			sheet.Text(margin, y, 9, false, 0.45, p.Note)
			y += 16
		}
		if len(p.Words) == 0 {
			y = wrap(sheet, y, 10.5, doc.Plain(p.Statement)) + 6
		} else {
			figBlock := 0.0
			if len(p.Figures) > 0 {
				figBlock = figureH + figureGap
			}
			room := math.Max(sheetH-margin-y-minWorkSpace-figBlock, 60) / float64(len(p.Words))
			for _, img := range p.Words {
				used, err := sheet.ImageFit(margin, y, contentW, room, img)
				if err != nil {
					return nil, err
				}
				y += used + 10
			}
		}
		if len(p.Figures) > 0 {
			w := (contentW - figureGap*float64(len(p.Figures)-1)) / float64(len(p.Figures))
			x := margin
			for _, img := range p.Figures {
				if _, err := sheet.ImageFit(x, y, w, figureH, img); err != nil {
					return nil, err
				}
				x += w + figureGap
			}
		}
		footer(sheet, i+1, len(ps))
	}
	return d.Bytes()
}

// FoundBox is a box the student drew around part of a problem: its page
// and where on it, as fractions of the page, around its words or a figure.
type FoundBox = Box

// Box kinds, for FoundBox.
const (
	BoxText   = BoxKindText
	BoxFigure = BoxKindFigure
)

// CheckBoxes says what is wrong with boxes drawn on a book of pageCount
// pages: none, too many, off the book or the page, a kind it doesn't know,
// or none around the problem's words. Errors are your input, on "boxes".
func CheckBoxes(boxes []FoundBox, pageCount int) error {
	return checkBoxes(boxes, pageCount)
}

// FromBoxes is a problem read off the boxes the student drew, as the old
// boxing did: its words read in order from the text boxes by one Reader
// call, its figures the figure boxes, its page the first text box's, its
// label the reference they typed, else the number read. Boxes that can't
// be read are homework.boxes_unreadable.
func FromBoxes(ctx context.Context, m FindModel, lib Library, book Book, p Problem, boxes []FoundBox, activity func(string)) (Located, error) {
	if activity == nil {
		activity = func(string) {}
	}
	s := &Service{c: Config{Library: lib, Activity: activity}}
	q := row{Question: Question{ID: p.ID, Text: p.Text, Label: p.Label, InBook: true, Boxes: boxes}, BookID: book.ID}
	return s.fromBoxes(ctx, m, book, q)
}

// passes is whether a failure passes, or waits on the student (a key,
// credit): the caller's to try again or wait on.
func passes(err error) bool {
	kind, _ := errs.KindOf(err)
	return kind == errs.KindPassing || kind == errs.KindWaitingOnYou
}

// GuideProblem is a problem as its guide is written and checked from: its
// words, where it is in the book, the professor's notes, its figures and
// how they read.
type GuideProblem struct {
	ID        string
	Label     string
	Statement []doc.Run
	// Typed is true for a problem the student wrote out, in no book.
	Typed bool
	// Page is where it was found in the book; nil when it was not.
	Page    *int
	Figures []FoundFigure
	Notes   [][]doc.Run
	Reading [][]doc.Run
	// ReadingCorrected is true once the student corrected the reading: the
	// guide then takes it as the problem, and never has it read again.
	ReadingCorrected bool
}

func (p GuideProblem) row(book Book) row {
	return row{Question: Question{
		ID: p.ID, Label: p.Label, Statement: p.Statement, InBook: !p.Typed, Page: p.Page,
		Notes: p.Notes, Reading: p.Reading, ReadingEdited: p.ReadingCorrected,
	}, BookID: book.ID, FigRect: p.Figures}
}

// GuideHooks is where a guide's writing goes: what the old service kept on
// the questions table. Open and SaveRounds are needed to write one, and not
// to check one.
type GuideHooks struct {
	// Open gives what the guide is written into, once a try: a try that
	// ended without a whole guide is followed by one more, from the start.
	Open func(doc.Options) GuideDocument
	// Rounds are the tool rounds a run cut short had made, and SaveRounds
	// keeps them as each is done.
	Rounds     []llm.Message
	SaveRounds func([]llm.Message)
	// Reread keeps the figures' reading when the writer had it made again
	// (check_reading), writing the guide or correcting it.
	Reread func(lines, doubts []string)
	// reread is that reading, for what is still to come.
	reread []string
	// Preferences are how the student wants guides written; nil is none.
	Preferences func(context.Context) ([]string, error)
	// Activity is told what the writer is doing.
	Activity func(string)
}

func guideService(lib Library, h GuideHooks) *Service {
	if h.Activity == nil {
		h.Activity = func(string) {}
	}
	return &Service{c: Config{Library: lib, Activity: h.Activity, Memory: preferences{h.Preferences}}, guide: &h}
}

// preferences is the student's preferences as the agent's memory, read
// only: the guide's writer has no student in its conversation.
type preferences struct {
	read func(context.Context) ([]string, error)
}

func (p preferences) Notes(ctx context.Context, _ string) ([]agent.Note, error) {
	if p.read == nil {
		return nil, nil
	}
	texts, err := p.read(ctx)
	out := make([]agent.Note, len(texts))
	for i, t := range texts {
		out[i] = agent.Note{ID: strconv.Itoa(i + 1), Text: t}
	}
	return out, err
}

var errReadOnly = errors.New("homework: a guide's preferences are read only")

func (preferences) Remember(context.Context, string, agent.NewNote) (agent.Note, string, error) {
	return agent.Note{}, "", errReadOnly
}

func (preferences) Forget(context.Context, string, string) (agent.Note, error) {
	return agent.Note{}, errReadOnly
}

// WriteGuide writes a problem's guide, a hint then the walkthrough, into
// what h opens, with the old writer: the book's tools, compute, and
// check_reading when it has a reading PSet made. It gives the whole guide,
// its hint first. A book with no id is none: the problem is solved from its
// own words.
func WriteGuide(ctx context.Context, m FindModel, lib Library, book Book, p GuideProblem, h GuideHooks) ([]doc.Block, error) {
	hint, walk, err := guideService(lib, h).writeGuide(ctx, m, book, p.row(book), "")
	return slices.Concat(hint, walk), err
}

// SolveApart is the Checker's own final answers to a problem, from what its
// guide is written from and never the guide: so it can run beside it.
func SolveApart(ctx context.Context, m FindModel, lib Library, book Book, p GuideProblem) (string, error) {
	return guideService(lib, GuideHooks{}).solveAgain(ctx, m, book, p.row(book))
}

// CheckGuide compares a written guide's final answers with the Checker's
// (solved). Where they differ the guide is written again once, told which
// parts to check, and where they still differ a note after the answer says
// so. It gives the guide back as it was when they agree.
func CheckGuide(ctx context.Context, m FindModel, lib Library, book Book, p GuideProblem, h GuideHooks, blocks []doc.Block, solved string) ([]doc.Block, error) {
	hint, walk := doc.SplitGuide(blocks)
	hint, walk, err := guideService(lib, h).settleAnswers(ctx, m, book, p.row(book), hint, walk, solved)
	return slices.Concat(hint, walk), err
}
