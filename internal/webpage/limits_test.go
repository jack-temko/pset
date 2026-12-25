package webpage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
)

// An IPv6 address naming a network interface is this computer's or its
// network's, however it is written: not opened typed, nor redirected to.
func TestAZonedAddressIsNeverAsked(t *testing.T) {
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		httpx.Write(w, []byte(course))
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	for _, host := range []string{"[::%25x]", "[::%25lo]", "[::1%25lo]", "[fe80::1%25eth0]", "[::ffff:127.0.0.1%25lo]", "[2606:4700::1111%25x]"} {
		at := "http://" + host + port + "/"
		if _, err := (Fetcher{}).Get(bg, at); !errors.Is(err, BadAddress) && !errors.Is(err, NotPublic) {
			t.Errorf("%s: %v", at, err)
		}
		// Its own server may be asked; where that sends it may not.
		from := httptest.NewServer(http.RedirectHandler(at, http.StatusFound))
		if _, err := (Fetcher{Private: true}).Get(bg, from.URL); err == nil {
			t.Errorf("redirected to %s: it was opened", at)
		}
		from.Close()
	}
	if asked {
		t.Fatal("a zoned address was asked")
	}
}

// A page that is not a PDF is never kept as one for naming one, and a PDF
// that broke off is not a PDF.
func TestWhatIsAPDF(t *testing.T) {
	sample, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-digital.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	naming := "<!-- made with a %PDF-1.4 exporter -->" + course
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if kind := r.URL.Query().Get("type"); kind != "" {
			w.Header().Set("Content-Type", kind)
		}
		switch r.URL.Path {
		case "/page":
			httpx.Write(w, []byte(naming))
		case "/cut":
			httpx.Write(w, sample[:len(sample)*2/3])
		case "/junk":
			httpx.Write(w, append([]byte("\r\n\xef\xbb\xbf"), sample...))
		default:
			httpx.Write(w, sample)
		}
	}))
	defer srv.Close()
	f := Fetcher{Private: true}
	for _, at := range []string{"/page?type=text/html", "/page"} {
		if p, err := f.Get(bg, srv.URL+at); err != nil || p.PDF != nil || len(p.Lines) == 0 {
			t.Errorf("%s: %d bytes of PDF, %v", at, len(p.PDF), err)
		}
	}
	for _, at := range []string{"/", "/?type=text/html", "/?type=application/octet-stream", "/junk?type=application/pdf"} {
		if p, err := f.Get(bg, srv.URL+at); err != nil || p.PDF == nil {
			t.Errorf("%s: not a PDF, %v", at, err)
		}
	}
	if _, err := f.Get(bg, srv.URL+"/cut"); !errors.Is(err, CutOff) {
		t.Errorf("a PDF cut off: %v", err)
	}
}

// hostile are pages made to cost far more than their size.
var hostile = map[string]func() string{
	"unclosed formatting, copied into every paragraph": func() string {
		var b strings.Builder
		b.WriteString("<p>")
		for i := range 500 {
			fmt.Fprintf(&b, "<b a=%d>", i)
		}
		return b.String() + "</p>" + strings.Repeat("<p>x</p>", 20000)
	},
	"the same, hidden from a tag count in a drawing's style": func() string {
		var b strings.Builder
		b.WriteString("<p><svg><g><desc></svg></desc><style>")
		for i := range 500 {
			fmt.Fprintf(&b, "<b a=%d>", i)
		}
		return b.String() + "</p>" + strings.Repeat("<p>x</p>", 20000)
	},
	"a formatting tag with a great many attributes": func() string {
		var b strings.Builder
		b.WriteString("<p><b")
		for i := range 5000 {
			b.WriteString(" a" + strconv.Itoa(i))
		}
		return b.String() + "></p>" + strings.Repeat("<p>x</p>", 20000)
	},
	"a body tag again and again, each with an attribute of its own": func() string {
		var b strings.Builder
		for i := range 60000 {
			b.WriteString("<body a" + strconv.Itoa(i) + ">")
		}
		return b.String()
	},
	"a row of cells over a great many rows": func() string {
		return "<table><tr>" + strings.Repeat("<td>", 32000) + "x" + strings.Repeat("<tr><td>x", 32000)
	},
	"nothing but header rows": func() string {
		return "<table>" + strings.Repeat("<tr><th>a<th>b", 32000)
	},
	"one huge header over every column": func() string {
		head := "<th colspan=100>" + strings.Repeat("word ", 150000)
		return "<table><tr>" + head + head + "<tr>" + strings.Repeat("<td>x", 200)
	},
	"bold left open over as many paragraphs as a page may have": func() string {
		return "<p><b><b><b></p>" + strings.Repeat("<p>x", maxTags-10)
	},
	"cells spanning every row and column": func() string {
		return "<table><tr><td colspan=100 rowspan=0><td colspan=100 rowspan=0><td>x" + strings.Repeat("<tr>", maxTags/2)
	},
	"paragraphs moved out of a table, one by one": func() string {
		return "<table>" + strings.Repeat("<p>x</p>", maxTags/2-10)
	},
	"tables in tables": func() string {
		return strings.Repeat("<table><tr><td>"+strings.Repeat("<p>x", 500), 120)
	},
	"tags alone": func() string { return strings.Repeat("<p>x", 1<<20) },
	"text broken up by tags that count for nothing": func() string {
		return strings.Repeat(strings.Repeat("x", 40)+"</tr>", maxTags-10)
	},
	"the same in a table, and in a list to pick from": func() string {
		return "<table>" + strings.Repeat(strings.Repeat("x", 40)+"</p1>", maxTags/2-10) + "</table><select>" + strings.Repeat(strings.Repeat("x", 40)+"</p1>", maxTags/2-10)
	},
}

// No page takes long or much memory to read, whatever is in it: it is read,
// or refused.
func TestAHostilePageIsCheap(t *testing.T) {
	for name, page := range hostile {
		t.Run(name, func(t *testing.T) {
			body := page()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			_, err := parse(bg, body)
			took := time.Since(start)
			runtime.ReadMemStats(&after)
			// Everything allocated, freed since or not.
			if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; took > 10*time.Second || mb > 600 {
				t.Errorf("%d KB took %s and %d MB (%v)", len(body)>>10, took, mb, err)
			} else {
				t.Logf("%d KB took %s and %d MB (%v)", len(body)>>10, took, mb, err)
			}
		})
	}
}

// A page too big to lay out is refused, never cut: its limits, each just
// past.
func TestAPageTooBigIsRefused(t *testing.T) {
	for name, page := range map[string]string{
		"columns": "<table><tr>" + strings.Repeat("<td>x</td>", maxColumns+1) + "</tr></table>",
		"tags":    strings.Repeat("<p>x</p>", maxTags),
		"lines":   strings.Repeat("x<br>", maxLines+1),
	} {
		if _, err := parse(bg, page); errs.Resolve(refusal(err)).ID != TooBig.ID {
			t.Errorf("%s: %v", name, err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		httpx.Write(w, []byte("<style>"+strings.Repeat(" ", maxHTML)+"</style>"+course))
	}))
	defer srv.Close()
	if _, err := (Fetcher{Private: true}).Get(bg, srv.URL); !errors.Is(err, TooBig) {
		t.Errorf("bytes: %v", err)
	}
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := parse(ctx, course); !errors.Is(err, context.Canceled) {
		t.Errorf("a reading stopped: %v", err)
	}
}

// What dropping a page's formatting tags must not change: what is bold,
// what is hidden, and formulas.
func TestFormattingStillCounts(t *testing.T) {
	for _, c := range []struct {
		page string
		want []string
	}{
		{`<p><a href=x hidden>skip</a><a href=y>Due <i class=z>Nov</i> 5</a>, <font size=2>2.1<b hidden>no</b> #4`, []string{"Due Nov 5, 2.1 #4"}},
		{`<table><tr><td><font size=2><strong>Due</strong></font><td><b>Do</b><tr><td>Fri<td>1.1</table>`, []string{"Due | Do", "Due: Fri | Do: 1.1"}},
		{`<p>a &lt;b&gt; &amp;amp; c</p><svg><title>t</title><style/><path d=M0/></svg><p>after</p>`, []string{"a <b> &amp; c", "after"}},
		{`<script type="math/tex; mode=display">a<b</script>`, []string{"$a<b$"}},
		{"<p>" + strings.Repeat("a<i>b</i> ", 3000) + "</p>", []string{strings.TrimSpace(strings.Repeat("ab ", 3000))}},
	} {
		if got := texts(t, c.page); !slices.Equal(got, c.want) {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// An accordion's button is its heading, a list counted down starts at its
// length, and a Greek power is a power.
func TestTextThatWasLost(t *testing.T) {
	for _, c := range []struct {
		page string
		want []string
	}{
		{`<h3><button aria-expanded=false>Week 3: due Nov 5</button></h3><p>2.1 #4</p>`, []string{"Week 3: due Nov 5", "2.1 #4"}},
		{`<ol reversed><li>c<li>b<li>a</ol><ol reversed start=9><li>x<li>y</ol>`, []string{"3. c", "2. b", "1. a", "9. x", "8. y"}},
		{`<p>e<sup>π</sup> + x<sub>α</sub> + e<sup>∞</sup>, 30<sup>°</sup>C, PSet<sup>®</sup></p>`, []string{"e^π + x_α + e^∞, 30°C, PSet®"}},
	} {
		if got := texts(t, c.page); !slices.Equal(got, c.want) {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// A table that marks every cell a header has none: its rows are rows.
func TestATableOfOnlyHeaderCells(t *testing.T) {
	got := texts(t, "<table>"+strings.Repeat("<tr><th>9/4</th><th>1.18</th></tr>", 7)+"</table>")
	if len(got) != 7 || got[0] != "9/4 | 1.18" || got[6] != got[0] {
		t.Errorf("%q", got)
	}
}
