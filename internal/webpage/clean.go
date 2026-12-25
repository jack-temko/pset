package webpage

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The HTML parser follows browsers in repairing a broken page, and a page
// can be written so that the repairs cost far more than the page: a
// formatting tag left open is copied, attributes and all, into every
// paragraph after it. So a page is cleaned before it is parsed: only the tags
// and attributes its text depends on are written out again, and everything
// else is escaped. The parser is then given few tags, none of them made to
// be copied, whatever the page holds.

// The limits on a page's HTML, far past any course page. Over one a page is
// refused, not cut: half a page would read as homework taken away.
const (
	maxHTML  = 5 << 20
	maxTags  = 100_000
	maxLines = 20_000
)

// tooBigError is a page past one of the limits, and which.
type tooBigError struct{ max string }

func (e tooBigError) Error() string { return "webpage: more than " + e.max }

func tooMany(n int, what string) error {
	s := strconv.Itoa(n)
	if n >= 1000 {
		s = s[:len(s)-3] + "," + s[len(s)-3:]
	}
	return tooBigError{s + " " + what}
}

// kept are the attributes the page's text depends on.
var kept = map[string]bool{
	"type": true, "alttext": true, "encoding": true, "colspan": true, "rowspan": true,
	"start": true, "reversed": true, "value": true,
}

// formatting are the elements the parser copies into what follows when they
// are left open. Only bold says something about the text (a table's
// headers), and it is kept bare: the parser copies three alike at most.
var formatting = map[atom.Atom]bool{
	atom.A: true, atom.B: true, atom.Big: true, atom.Code: true, atom.Em: true, atom.Font: true, atom.I: true,
	atom.Nobr: true, atom.S: true, atom.Small: true, atom.Strike: true, atom.Strong: true, atom.Tt: true, atom.U: true,
}

// raw are the elements whose content is not markup; their own is dropped,
// but for a page's title, text shown as it is, and a formula's TeX.
var raw = map[string]bool{
	"script": true, "style": true, "noscript": true, "iframe": true, "noembed": true, "noframes": true,
	"textarea": true, "title": true, "xmp": true, "plaintext": true,
}

// clean is a page's HTML with only what its text depends on.
func clean(ctx context.Context, page string) (string, error) {
	c := &cleaner{z: html.NewTokenizer(strings.NewReader(page)), open: map[atom.Atom][]string{}}
	for {
		if err := ctx.Err(); err != nil {
			return "", err //nolint:wrapcheck // refusal says what it means
		}
		kind := c.z.Next()
		if kind == html.ErrorToken {
			if err := c.z.Err(); !errors.Is(err, io.EOF) {
				return "", err //nolint:wrapcheck // refusal says what it means
			}
			return c.out.String(), nil
		}
		c.token(kind, c.z.Token())
		if c.tags > maxTags {
			return "", tooMany(maxTags, "HTML tags")
		}
	}
}

type cleaner struct {
	z    *html.Tokenizer
	out  strings.Builder
	tags int
	// in is the raw element whose content is next; "" for none. tex is set when
	// it is a script holding a formula.
	in  string
	tex bool
	// drawing is how many svg and math elements are open: in one, a tag
	// closed in itself is closed.
	drawing int
	// run is how much text was written since the parser was last made to
	// start a new piece.
	run int
	// open is what each formatting element still open was written as.
	open map[atom.Atom][]string
}

func (c *cleaner) token(kind html.TokenType, t html.Token) {
	in := c.in
	c.in = ""
	switch kind {
	case html.DoctypeToken:
		c.out.WriteString("<!DOCTYPE " + html.EscapeString(t.Data) + ">")
	case html.TextToken:
		switch {
		case in == "":
			c.text(t.Data)
		case in == "title" || in == "xmp" || in == "plaintext":
			c.out.WriteString(html.EscapeString(t.Data))
		case in == "script" && c.tex:
			c.out.WriteString("$" + html.EscapeString(tidy(t.Data)) + "$")
		}
	case html.StartTagToken, html.SelfClosingTagToken:
		c.start(t, kind == html.SelfClosingTagToken)
	case html.EndTagToken:
		c.end(t)
	case html.CommentToken, html.ErrorToken:
	}
}

func (c *cleaner) start(t html.Token, closed bool) {
	switch {
	case raw[t.Data]:
		if closed && c.drawing > 0 {
			c.z.NextIsNotRawText()
			return
		}
		c.in = t.Data
		// MathJax keeps a formula's TeX in a script.
		c.tex = t.Data == "script" && strings.HasPrefix(value(t, "type"), "math/tex")
		switch t.Data {
		case "title":
			c.write("title", "")
		case "xmp", "plaintext":
			c.write("pre", "")
		}
		return
	case formatting[t.DataAtom]:
		as := ""
		switch {
		case hides(t):
			as = "span"
			c.write(as, " hidden")
		case t.DataAtom == atom.B || t.DataAtom == atom.Strong:
			as = "b"
			c.write(as, "")
		}
		c.open[t.DataAtom] = append(c.open[t.DataAtom], as)
		return
	case !named(t.Data):
		return
	}
	if (t.DataAtom == atom.Svg || t.DataAtom == atom.Math) && !closed {
		c.drawing++
	}
	var attrs strings.Builder
	if hides(t) {
		attrs.WriteString(" hidden")
	}
	for _, a := range t.Attr {
		if kept[a.Key] {
			attrs.WriteString(" " + a.Key + `="` + html.EscapeString(a.Val) + `"`)
		}
	}
	if closed {
		attrs.WriteString("/")
	}
	c.write(t.Data, attrs.String())
}

func (c *cleaner) end(t html.Token) {
	switch {
	case t.Data == "title":
		c.write("/title", "")
	case t.Data == "xmp":
		c.write("/pre", "")
	case raw[t.Data] || !named(t.Data):
	case formatting[t.DataAtom]:
		if open := c.open[t.DataAtom]; len(open) > 0 {
			c.open[t.DataAtom] = open[:len(open)-1]
			if as := open[len(open)-1]; as != "" {
				c.write("/"+as, "")
			}
		}
	default:
		if (t.DataAtom == atom.Svg || t.DataAtom == atom.Math) && c.drawing > 0 {
			c.drawing--
		}
		c.write("/"+t.Data, "")
	}
}

// maxRun is how much text the parser may put together piece by piece.
const maxRun = 4 << 10

// text writes a piece of text. The parser joins pieces with nothing between
// them that it keeps, copying what it has each time, so every so often it is
// given something: a comment, and where it moves text elsewhere, an element
// that shows nothing.
func (c *cleaner) text(s string) {
	if c.run > maxRun {
		c.out.WriteString("<!----><wbr>")
		c.run = 0
	}
	c.run += len(s)
	c.out.WriteString(html.EscapeString(s))
}

func (c *cleaner) write(tag, attrs string) {
	c.tags++
	c.out.WriteString("<" + tag + attrs + ">")
}

// hides says whether an element is not shown: marked so, or KaTeX's drawing
// of a formula whose TeX is beside it.
func hides(t html.Token) bool {
	return slices.ContainsFunc(t.Attr, func(a html.Attribute) bool {
		return a.Key == "hidden" || (a.Key == "class" && slices.Contains(strings.Fields(a.Val), "katex-html"))
	})
}

func value(t html.Token, key string) string {
	for _, a := range t.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// named says whether a tag's name is one any page has, so what is written
// out again reads as the same tag.
func named(s string) bool {
	return len(s) < 64 && !strings.ContainsFunc(s, func(r rune) bool {
		return r >= utf8.RuneSelf || (r != '-' && r != ':' && r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z'))
	})
}

// stopping is a reader that ends when ctx does, so a page being parsed can
// be stopped.
type stopping struct {
	ctx context.Context //nolint:containedctx // a Reader has no other way to be told
	r   io.Reader
}

func (s stopping) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err //nolint:wrapcheck // refusal says what it means
	}
	return s.r.Read(p) //nolint:wrapcheck // a Reader passes its source's errors as they are: the parser needs io.EOF itself
}
