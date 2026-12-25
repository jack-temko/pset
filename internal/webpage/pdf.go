package webpage

import (
	"context"
	_ "embed" // the font
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"golang.org/x/text/unicode/norm"

	"github.com/jackt/pset/internal/errs"
)

// font is DejaVu Sans Condensed: it has the Greek and the math symbols a
// course page uses (DejaVuSansCondensed-LICENSE.txt).
//
//go:embed DejaVuSansCondensed.ttf
var font []byte

// The page a web page's text is written on, in points: US Letter.
const (
	margin   = 54.0
	bodySize = 10.5
	// indent sets a line's own continuation in, so a table's row reads as
	// one.
	indent = 14.0
)

// PrintHTML writes a page's HTML as the PDF PSet keeps of it, as if an
// address had answered with it: for a page that is at no address
// (tools/assignmenttest's made-up ones). It opens nothing.
func PrintHTML(ctx context.Context, out io.Writer, page string) error {
	p, err := read(ctx, []byte(page), "text/html", &url.URL{Scheme: "https", Host: "example.edu"})
	if err != nil {
		return err
	}
	return WritePDF(out, p.Name, p.Lines)
}

// WritePDF writes a page's text as a PDF: a line a paragraph, its headings
// larger and in the PDF's outline, so its contents need no model to read.
// The same text gives the same file.
func WritePDF(out io.Writer, title string, lines []Line) error {
	f := fpdf.New("P", "pt", "Letter", "")
	f.SetCreationDate(time.Unix(0, 0).UTC())
	f.SetModificationDate(time.Unix(0, 0).UTC())
	f.SetTitle(printable(title), true)
	f.SetMargins(margin, margin, margin)
	f.SetAutoPageBreak(false, margin)
	f.AddUTF8FontFromBytes("page", "", font)
	f.SetFont("page", "", bodySize)
	f.AddPage()
	width, height := f.GetPageSize()
	y := margin
	// depth is the open headings' levels, outermost first: the outline has
	// no gaps, whatever levels the page skips.
	var depth []int
	for _, l := range lines {
		size, before := bodySize, 3.0
		if l.Heading > 0 {
			size, before = max(18-1.5*float64(l.Heading), bodySize+1), 9.0
		}
		f.SetFontSize(size)
		leading := size * 1.35
		text := printable(l.Text)
		if y > margin {
			y += before
		}
		for i, part := range wrap(f, text, width-2*margin, indent) {
			if y+leading > height-margin {
				f.AddPage()
				y = margin
			}
			x := margin
			if i > 0 {
				x += indent
			}
			f.Text(x, y+size, part)
			if i == 0 && l.Heading > 0 {
				for len(depth) > 0 && depth[len(depth)-1] >= l.Heading {
					depth = depth[:len(depth)-1]
				}
				f.Bookmark(text, len(depth), y)
				depth = append(depth, l.Heading)
			}
			y += leading
		}
	}
	if err := f.Output(out); err != nil {
		return errs.Disk.Wrap(err)
	}
	return nil
}

// printable is text in the characters the PDF can hold, the first 65,536:
// the math alphabets past them become the letters they stand for, and what
// has none (an emoji) goes.
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r <= 0xFFFF {
			b.WriteRune(r)
			continue
		}
		for _, n := range norm.NFKC.String(string(r)) {
			if n <= 0xFFFF {
				b.WriteRune(n)
			}
		}
	}
	return b.String()
}

// wrap breaks text into lines of at most width, those after the first
// narrower by in: between words, or inside one longer than a line.
func wrap(f *fpdf.Fpdf, text string, width, in float64) []string {
	var out []string
	room := func() float64 {
		if len(out) > 0 {
			return width - in
		}
		return width
	}
	space := f.GetStringWidth(" ")
	line, used := "", 0.0
	for _, word := range strings.Fields(text) {
		w := f.GetStringWidth(word)
		if line != "" && used+space+w <= room() {
			line, used = line+" "+word, used+space+w
			continue
		}
		if line != "" {
			out = append(out, line)
		}
		line, used = "", 0
		if w <= room() {
			line, used = word, w
			continue
		}
		for _, r := range word {
			rw := f.GetStringWidth(string(r))
			if line != "" && used+rw > room() {
				out = append(out, line)
				line, used = "", 0
			}
			line, used = line+string(r), used+rw
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}
