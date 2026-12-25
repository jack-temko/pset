package webpage

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Line is one line of a page's text: a paragraph, a list's item, a table's
// row, or a heading.
type Line struct {
	Text string
	// Heading is a heading's level, 1 to 6; 0 for any other line.
	Heading int
}

// maxText is how much text a page may hold, in characters: a tenth of a
// textbook, far past any course page.
const maxText = 1 << 20

// parsed is a page as it was read out.
type parsed struct {
	title string
	lines []Line
	// password says the page asks for one.
	password bool
}

// parseTime is how long one page may take to lay out: seconds are far more
// than any takes, even on a busy computer.
const parseTime = 10 * time.Second

// parse reads a page's HTML out as lines, in reading order.
func parse(ctx context.Context, page string) (p parsed, err error) {
	page, err = clean(ctx, page)
	if err != nil {
		return parsed{}, err
	}
	root, err := html.Parse(stopping{ctx, strings.NewReader(page)})
	if err != nil {
		return parsed{}, err //nolint:wrapcheck // refusal says what it means
	}
	w := &writer{ctx: ctx, page: &p}
	w.children(root)
	w.flush()
	if w.stopped() {
		return parsed{}, w.err
	}
	p.lines = w.lines
	return p, nil
}

// plain is a text file's lines.
func plain(text string) []Line {
	var out []Line
	for l := range strings.Lines(text) {
		if l = tidy(l); l != "" {
			out = append(out, Line{Text: l})
		}
	}
	return out
}

// tidy is text on one line: runs of space as one, and nothing unprintable.
func tidy(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// writer lays a page's text out as lines.
type writer struct {
	ctx   context.Context //nolint:containedctx // one page's, for as long as it is written
	page  *parsed
	lines []Line
	cur   strings.Builder
	// heading is the level of the heading being written, 0 outside one.
	heading int
	// list is the numbered list being written, nil outside one or in one of
	// dashes.
	list *list
	// pre is set inside preformatted text, whose line ends are its own.
	pre bool
	// size is the text written so far.
	size int
	// err is why nothing more is written: the page is past a limit, or the
	// time for it is up.
	err error
}

// stopped says whether to write no more.
func (w *writer) stopped() bool {
	if w.err == nil {
		w.err = w.ctx.Err()
	}
	return w.err != nil
}

// room says whether n more bytes of text may fit a page, before they are put
// together.
func (w *writer) room(n int) bool {
	if w.err == nil && w.size+n > utf8.UTFMax*maxText {
		w.err = errTooLong
	}
	return w.err == nil
}

var errTooLong = tooBigError{"1 MB of text"}

func (w *writer) flush() {
	text := tidy(w.cur.String())
	w.cur.Reset()
	if text != "" {
		w.line(Line{Text: text, Heading: w.heading})
	}
}

func (w *writer) line(l Line) {
	if w.err != nil {
		return
	}
	switch w.size += utf8.RuneCountInString(l.Text); {
	case w.size > maxText:
		w.err = errTooLong
		return
	case len(w.lines) == maxLines:
		w.err = tooMany(maxLines, "lines of text")
		return
	}
	w.lines = append(w.lines, l)
}

func (w *writer) children(n *html.Node) {
	for c := range n.ChildNodes() {
		if w.stopped() {
			return
		}
		w.node(c)
	}
}

// dropped are elements that are not the page's text, beside those clean
// drops.
var dropped = map[atom.Atom]bool{
	atom.Template: true, atom.Object: true, atom.Svg: true, atom.Select: true, atom.Audio: true, atom.Video: true, atom.Canvas: true,
}

// inline are elements within a line, beside the formatting clean drops; any
// other starts one of its own.
var inline = map[atom.Atom]bool{
	atom.Abbr: true, atom.B: true, atom.Cite: true, atom.Del: true, atom.Ins: true, atom.Kbd: true, atom.Label: true, atom.Mark: true,
	atom.Q: true, atom.Samp: true, atom.Span: true, atom.Time: true, atom.Var: true, atom.Img: true, atom.Input: true, atom.Wbr: true,
}

func (w *writer) node(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.text(n.Data)
		return
	case html.ElementNode:
	case html.DocumentNode:
		w.children(n)
		return
	default:
		return
	}
	if _, hidden := attr(n, "hidden"); hidden || dropped[n.DataAtom] {
		return
	}
	switch n.DataAtom {
	case atom.Head:
		if t := find(n, atom.Title); t != nil && w.page.title == "" {
			w.page.title = tidy(textOf(t))
		}
	case atom.Math:
		w.math(n)
	case atom.Input:
		if kind, _ := attr(n, "type"); strings.EqualFold(kind, "password") {
			w.page.password = true
		}
	case atom.Br, atom.Hr:
		w.flush()
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		w.flush()
		was := w.heading
		w.heading = int(n.Data[1] - '0')
		w.children(n)
		w.flush()
		w.heading = was
	case atom.Sup, atom.Sub:
		w.raised(n)
	case atom.Ol, atom.Ul:
		w.flush()
		was := w.list
		w.list = nil
		if n.DataAtom == atom.Ol {
			w.list = newList(n)
		}
		w.children(n)
		w.flush()
		w.list = was
	case atom.Li:
		w.flush()
		w.cur.WriteString(w.list.marker(n))
		w.children(n)
		w.flush()
	case atom.Pre:
		w.flush()
		w.pre = true
		w.children(n)
		w.flush()
		w.pre = false
	case atom.Table:
		w.flush()
		w.table(n)
		w.flush()
	default:
		if inline[n.DataAtom] {
			w.children(n)
			return
		}
		w.flush()
		w.children(n)
		w.flush()
	}
}

func (w *writer) text(s string) {
	if !w.pre {
		w.cur.WriteString(s)
		return
	}
	for l := range strings.Lines(s) {
		w.cur.WriteString(l)
		if strings.HasSuffix(l, "\n") {
			w.flush()
		}
	}
}

// math writes a formula as its TeX, where the page carries it, else as its
// symbols.
func (w *writer) math(n *html.Node) {
	tex, _ := attr(n, "alttext")
	for d := range n.Descendants() {
		if kind, _ := attr(d, "encoding"); d.DataAtom == atom.Annotation || d.Data == "annotation" {
			if kind == "application/x-tex" {
				tex = textOf(d)
			}
		}
	}
	if tex = tidy(tex); tex != "" {
		w.cur.WriteString("$" + tex + "$")
		return
	}
	w.cur.WriteString(textOf(n))
}

// ordinal is what is raised without being a power: "1st", a trademark, a
// degree, a footnote's mark.
var ordinal = regexp.MustCompile(`(?i)^(st|nd|rd|th|tm|[®™℠°º′″†‡*,.]*)$`)

// raised writes a power or an index so it stays one: x squared is "x^2",
// never "x2".
func (w *writer) raised(n *html.Node) {
	text := tidy(textOf(n))
	mark := "^"
	if n.DataAtom == atom.Sub {
		mark = "_"
	}
	switch {
	case ordinal.MatchString(text):
		w.cur.WriteString(text)
	case utf8.RuneCountInString(text) == 1:
		w.cur.WriteString(mark + text)
	default:
		w.cur.WriteString(mark + "(" + text + ")")
	}
}

// list is where a numbered list has got to.
type list struct {
	next, step int
	// letters is "a" or "A" for a lettered list.
	letters string
}

func newList(ol *html.Node) *list {
	l := &list{next: 1, step: 1}
	if _, ok := attr(ol, "reversed"); ok {
		// Counted down to 1.
		l.next, l.step = 0, -1
		for c := range ol.ChildNodes() {
			if c.DataAtom == atom.Li {
				l.next++
			}
		}
	}
	if v, ok := attr(ol, "start"); ok {
		l.next = number(v, l.next)
	}
	l.letters, _ = attr(ol, "type")
	return l
}

// marker is what a list's item starts with: its number or letter, which is
// often the problem's own, or a dash.
func (l *list) marker(li *html.Node) string {
	if l == nil {
		return "- "
	}
	if v, ok := attr(li, "value"); ok {
		l.next = number(v, l.next)
	}
	n := l.next
	l.next += l.step
	if n >= 1 && n <= 26 && (l.letters == "a" || l.letters == "A") {
		return string(rune(l.letters[0])+rune(n-1)) + ". "
	}
	return strconv.Itoa(n) + ". "
}

func number(s string, otherwise int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return otherwise
	}
	return n
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func find(n *html.Node, what atom.Atom) *html.Node {
	for d := range n.Descendants() {
		if d.DataAtom == what {
			return d
		}
	}
	return nil
}

func textOf(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return b.String()
}
