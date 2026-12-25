package webpage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/pdf"
)

var bg = context.Background()

// texts is a page's lines as text.
func texts(t *testing.T, page string) []string {
	t.Helper()
	p, err := parse(bg, page)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, l := range p.lines {
		out = append(out, l.Text)
	}
	return out
}

// A table's rows read out under their columns' headers, a cell spanning rows
// or columns on every row and under every header it covers (D11).
func TestATablesRowsKeepTheirHeaders(t *testing.T) {
	for name, c := range map[string]struct {
		page string
		want []string
	}{
		"a due date spanning its week": {
			`<table><tr><th>Date</th><th>Topic</th><th>Homework</th></tr>
			 <tr><td rowspan=2>Nov 3</td><td>Fields</td><td>2.1 #4</td></tr>
			 <tr><td>Potential</td><td>2.2 <br>#1, 7</td></tr>
			 <tr><td>Nov 10</td><td></td><td>2.3 #5</td></tr></table>`,
			[]string{"Date | Topic | Homework", "Date: Nov 3 | Topic: Fields | Homework: 2.1 #4", "Date: Nov 3 | Topic: Potential | Homework: 2.2; #1, 7", "Date: Nov 10 | Homework: 2.3 #5"},
		},
		"headers in two rows": {
			`<table><thead><tr><td rowspan=2>Week</td><td colspan=2>Homework</td></tr><tr><td>Problems</td><td>Due:</td></tr></thead>
			 <tbody><tr><td>1</td><td>1.1, 1.6</td><td>Fri</td></tr></tbody></table>`,
			[]string{"Week | Homework Problems | Homework Due", "Week: 1 | Homework Problems: 1.1, 1.6 | Homework Due: Fri"},
		},
		"a cell across the table, and one across two columns": {
			`<table><tr><th colspan=3>Fall 2026</th></tr><tr><th>Date</th><th>Topic</th><th>Homework</th></tr>
			 <tr><td colspan=3>Unit 2</td></tr><tr><th>Nov 26</th><td colspan=2>No class</td></tr></table>`,
			[]string{"Fall 2026", "Date | Topic | Homework", "Unit 2", "Date: Nov 26 | Topic / Homework: No class"},
		},
		"bold cells for headers, as old pages have them": {
			`<table><tr><td><b>Due</b></td><td><p><strong>Problems</strong></p></td></tr><tr><td>9/4</td><td><b>1.18</b>, 1.28</td></tr></table>`,
			[]string{"Due | Problems", "Due: 9/4 | Problems: 1.18, 1.28"},
		},
		"no headers": {
			`<table><tr><td>9/4</td><td></td><td>1.18</td></tr><tr><td>9/11</td><td>x</td><td></td></tr></table>`,
			[]string{"9/4 |  | 1.18", "9/11 | x"},
		},
		"a table laying out the page": {
			`<table><tr><td><ul><li>Home</li></ul></td><td><h1>Homework</h1><p>One</p><table><tr><th>Due</th><th>Do</th></tr><tr><td>Fri</td><td>1.1</td></tr></table></td></tr></table>`,
			[]string{"- Home", "Homework", "One", "Due | Do", "Due: Fri | Do: 1.1"},
		},
		"a span that ends with its section, and one past the table": {
			`<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td rowspan=0>1</td><td>2</td></tr><tr><td>3</td></tr></tbody><tbody><tr><td>4</td><td rowspan=99>5</td></tr></tbody></table>`,
			[]string{"A | B", "A: 1 | B: 2", "A: 1 | B: 3", "A: 4 | B: 5"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := texts(t, c.page); !slices.Equal(got, c.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// A page's text keeps what a problem depends on: its number in a list, its
// powers and indices, its formulas; and leaves out what is not its text.
func TestAPagesText(t *testing.T) {
	for _, c := range []struct {
		page string
		want []string
	}{
		{`<title>HW  3</title><style>p{}</style><script>var x</script><p>Due <b>Fri</b>day
			<p hidden>secret</p><noscript>Turn on JavaScript</noscript>`, []string{"Due Friday"}},
		{`<ol start=4><li>Find x<sup>2</sup> + a<sub>12</sub><ol type=a><li>first</li><li>second</li></ol></li><li value=9>the 3<sup>rd</sup></li><li>last</li></ol>`,
			[]string{"4. Find x^2 + a_(12)", "a. first", "b. second", "9. the 3rd", "10. last"}},
		{`<pre>one
two</pre>`, []string{"one", "two"}},
		{`<p>Let <span class="katex"><span class="katex-mathml"><math><semantics><mi>x</mi><annotation encoding="application/x-tex">\frac{x}{2}</annotation></semantics></math></span><span class="katex-html">x2</span></span> be <script type="math/tex">y_1</script></p>`,
			[]string{`Let $\frac{x}{2}$ be $y_1$`}},
	} {
		if got := texts(t, c.page); !slices.Equal(got, c.want) {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	p, err := parse(bg, `<head><title>HW
		3</title></head><h2>Week 1</h2><form><input type=password></form>`)
	if err != nil || p.title != "HW 3" || !p.password || p.lines[0].Heading != 2 {
		t.Fatalf("%+v %v", p, err)
	}
}

// A cell spanning a long table is written on each of its rows: a page that
// would grow past any page's size is refused, quickly.
func TestAPageThatGrowsIsRefused(t *testing.T) {
	page := `<table><tr><td rowspan=0>` + strings.Repeat("word ", 20000) + `</td><td>x</td></tr>` + strings.Repeat("<tr><td>x</td></tr>", 5000) + `</table>`
	start := time.Now()
	if _, err := parse(bg, page); !errors.Is(err, errTooLong) {
		t.Fatalf("%v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("took %s", took)
	}
}

// Only the public internet's addresses are opened.
func TestPublic(t *testing.T) {
	for a, want := range map[string]bool{
		"93.184.216.34": true, "2606:4700::1111": true, "64:ff9b::5db8:d822": true,
		"127.0.0.1": false, "::1": false, "0.0.0.0": false, "::": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "fe80::1%eth0": false, "::%x": false, "2606:4700::1111%eth0": false, "fd00::1": false, "100.100.100.100": false, "224.0.0.1": false, "255.255.255.255": false,
		"::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "::7f00:1": false, "64:ff9b::7f00:1": false, "64:ff9b::a00:1": false, "2002:7f00:1::": false,
	} {
		if got := public(netip.MustParseAddr(a)); got != want {
			t.Errorf("%s: public %v", a, got)
		}
	}
}

const course = `<title>ECE 210 homework</title><h1>Homework</h1><p>Do these problems from the textbook and hand them in.</p>`

// A test's server is on this computer: the app's fetcher refuses it, by
// number or by name, before asking it anything.
func TestAPrivateAddressIsNeverAsked(t *testing.T) {
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		httpx.Write(w, []byte(course))
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	for _, a := range []string{srv.URL, "http://localhost" + port, "http://[::ffff:127.0.0.1]" + port, "http://0.0.0.0" + port} {
		if _, err := (Fetcher{}).Get(bg, a); !errors.Is(err, NotPublic) || errs.Resolve(err).Field != "url" {
			t.Errorf("%s: %v", a, err)
		}
	}
	if asked {
		t.Fatal("a private address was asked")
	}
}

// What an address answers with is a page, or says why not under the
// address.
func TestGet(t *testing.T) {
	sample, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-digital.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	serve := func(at, kind string, status int, body []byte) {
		mux.HandleFunc(at, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			w.WriteHeader(status)
			httpx.Write(w, body)
		})
	}
	serve("/hw", "text/html", 200, []byte(course))
	serve("/latin", "text/html; charset=iso-8859-1", 200, []byte("<p>Poincar\xe9 sections, and forty more characters of text</p>"))
	serve("/notes.txt", "text/plain", 200, []byte("Homework 3, due Friday\n\n2.1 #4, 7 and 12, and 2.2 #1\n"))
	serve("/files/hw3.pdf", "application/octet-stream", 200, sample)
	serve("/empty", "text/html", 200, []byte("<div id=root></div><script>app()</script>"))
	serve("/login", "text/html", 200, []byte("<p>Sign in with your university account to carry on to the course site.</p>"))
	serve("/password", "text/html", 200, []byte("<p>Sign in with your university account to carry on.</p><input type=Password>"))
	serve("/corner", "text/html", 200, []byte("<input type=password>"+strings.Repeat("<p>Problem 2.1.4, p. 57, and its notes.</p>", 60)))
	serve("/401", "text/html", 401, nil)
	serve("/404", "text/html", 404, []byte(course))
	serve("/zip", "application/zip", 200, []byte("PK\x03\x04"))
	serve("/big", "text/html", 200, []byte(strings.Repeat("<p>word</p>", 200000)))
	mux.Handle("/moved", http.RedirectHandler("/hw", http.StatusFound))
	mux.Handle("/private", http.RedirectHandler("/login", http.StatusFound))
	mux.Handle("/around", http.RedirectHandler("/around", http.StatusFound))
	mux.Handle("/file", http.RedirectHandler("file:///etc/passwd", http.StatusFound))
	mux.HandleFunc("/cut", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "9999")
		httpx.Write(w, []byte(course))
	})
	mux.HandleFunc("/slow", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	f := Fetcher{Private: true, MaxBytes: 1 << 20, Timeout: 10 * time.Second}

	for at, want := range map[string]string{
		"/hw#week3": "Do these problems from the textbook and hand them in.", "/moved": "Do these problems from the textbook and hand them in.",
		"/latin": "Poincaré sections, and forty more characters of text", "/notes.txt": "2.1 #4, 7 and 12, and 2.2 #1", "/corner": "Problem 2.1.4, p. 57, and its notes.",
	} {
		p, err := f.Get(bg, srv.URL+at)
		if err != nil || !slices.ContainsFunc(p.Lines, func(l Line) bool { return l.Text == want }) {
			t.Errorf("%s: %+v %v", at, p, err)
		}
	}
	if p, err := f.Get(bg, srv.URL+"/hw"); err != nil || p.Name != "ECE 210 homework" {
		t.Errorf("a page's name: %q %v", p.Name, err)
	}
	if p, err := f.Get(bg, srv.URL+"/files/hw3.pdf"); err != nil || p.Name != "hw3.pdf" || !bytes.Equal(p.PDF, sample) {
		t.Errorf("a PDF: %q, %d bytes, %v", p.Name, len(p.PDF), err)
	}
	for at, want := range map[string]*errs.Entry{
		"/empty": Empty, "/private": SignIn, "/password": SignIn, "/401": SignIn, "/404": Refused, "/zip": NotAPage,
		"/big": TooBig, "/around": TooManyRedirects, "/file": Unreachable, "/cut": CutOff,
	} {
		if _, err := f.Get(bg, srv.URL+at); errs.Resolve(err).ID != want.ID || errs.Resolve(err).Field != "url" {
			t.Errorf("%s: %v, want %s", at, err, want.ID)
		}
	}
	f.Timeout = 100 * time.Millisecond
	if _, err := f.Get(bg, srv.URL+"/slow"); !errors.Is(err, Unreachable) {
		t.Errorf("a page that never answers: %v", err)
	}
	for _, a := range []string{"", "math.edu/hw", "file:///etc/passwd", "ftp://math.edu/hw", "http://", "http://me:secret@math.edu/hw"} {
		if _, err := f.Get(bg, a); !errors.Is(err, BadAddress) {
			t.Errorf("%q: %v", a, err)
		}
	}
}

// A page's text comes back out of the PDF written from it, its headings in
// the outline, and the same text gives the same file.
func TestWritePDF(t *testing.T) {
	if _, err := os.Stat("/usr/bin/pdftotext"); err != nil {
		t.Skip("needs poppler")
	}
	row := "Date: Nov 3 | Homework: " + strings.Repeat("2.1 #4, ", 40) + "and that is all of it"
	lines := []Line{{"Homework", 1}, {row, 0}, {"Week 2", 4}, {"Let α ≤ β², 𝑥 ∈ ℝ, 日本 😀 " + strings.Repeat("x", 300), 0}}
	for range 80 {
		lines = append(lines, Line{Text: "2.1 #4"})
	}
	var a, b bytes.Buffer
	if err := errors.Join(WritePDF(&a, "ECE 210: ∇", lines), WritePDF(&b, "ECE 210: ∇", lines)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the same text gave two files")
	}
	path := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(path, a.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	text, err := pdf.Text(bg, path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(text), " "); !strings.Contains(got, row) || !strings.Contains(got, "Let α ≤ β², x ∈ ℝ, 日本") {
		t.Errorf("read back:\n%s", text)
	}
	doc, err := pdf.XML(bg, path)
	if err != nil {
		t.Fatal(err)
	}
	if o := doc.Outline; len(o) != 2 || o[0].Title != "Homework" || o[0].Page != 1 || o[1].Title != "Week 2" || o[1].Level != 1 {
		t.Errorf("the outline %+v", o)
	}
}
