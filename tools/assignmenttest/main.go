// Command assignmenttest measures reading assignments against made-up
// lookalikes of Jack's professors' documents and harder ones built to
// stress it (docs.go): each is uploaded to a running PSet, read with its
// real chat model, and the reading scored against what the document says:
// its due dates, the problems due on each in the book's labels, the
// professor's notes, and the problems written out.
//
// Everything is uploaded as a PDF. A web page is written as the PDF PSet
// makes of one (internal/webpage), so what is measured is the page's text
// and tables as PSet keeps them: fetching it is not, since PSet opens only
// public addresses, and never this computer's. Each document is taken back
// with Undo afterwards, the read and the sheet it was kept as, so nothing is
// added. Spec: ideas/finder-tests.md.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/webpage"
)

type options struct {
	// only is a part of the names of the documents to read; "" is all.
	only string
	// out is a folder to write each document to; "" is none.
	out  string
	keep bool
	wait time.Duration
	// poll is how often to look at a read under way.
	poll time.Duration
}

func main() {
	addr := flag.String("addr", "http://127.0.0.1:8420", "the running PSet")
	o := options{poll: 3 * time.Second}
	flag.StringVar(&o.only, "doc", "", "only the documents whose name contains this")
	flag.StringVar(&o.out, "out", "", "also write each document's PDF here, to look at")
	flag.BoolVar(&o.keep, "keep", false, "leave the reads and their sheets, to review in the app")
	flag.DurationVar(&o.wait, "wait", 20*time.Minute, "how long to wait for every read")
	flag.Parse()

	right, total, err := measure(client(*addr), o, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "assignmenttest: %v\n", err)
		os.Exit(2)
	}
	if right < total {
		os.Exit(1)
	}
}

// run is one document's reading.
type run struct {
	d     doc
	began time.Time
	took  time.Duration
	// action is what Undo takes the read and its sheet back by.
	action   string
	courseID string
	id       string
	r        read
	// failure is the incident a read failed on or waits on.
	failure incident
	err     error
}

// measure reads the documents and says how each went, and how many were
// read right.
func measure(c client, o options, out io.Writer) (right, total int, err error) {
	courseOf, err := c.books()
	if err != nil {
		return 0, 0, err
	}
	var runs []*run
	for _, d := range docs {
		if !strings.Contains(d.Name, o.only) {
			continue
		}
		courseID, ok := courseOf[d.Book]
		if !ok {
			say(out, "%s: %s is in no course, skipped\n", d.Name, d.Book)
			continue
		}
		pdf, err := d.pdf()
		if err != nil {
			return 0, 0, fmt.Errorf("build %s: %w", d.Name, err)
		}
		if o.out != "" {
			if err := os.WriteFile(filepath.Join(o.out, d.Name+".pdf"), pdf, 0o644); err != nil {
				return 0, 0, err
			}
		}
		rn := &run{d: d, courseID: courseID, began: time.Now()}
		rn.id, rn.action, rn.err = c.start(courseID, d.Name+".pdf", pdf)
		runs = append(runs, rn)
	}
	if len(runs) == 0 {
		return 0, 0, fmt.Errorf("nothing was measured: no document matches, or none of their books is in a course")
	}
	say(out, "reading %d documents…\n\n", len(runs))

	// Every read runs at once, as many at a time as the runner lets them.
	var wg sync.WaitGroup
	deadline := time.Now().Add(o.wait)
	for _, rn := range runs {
		if rn.err != nil {
			continue
		}
		wg.Go(func() {
			rn.err = rn.finish(c, o.poll, deadline)
			if !o.keep {
				cleanup.Log("take back "+rn.d.Name, c.call("POST", "/api/undo", map[string]string{"action": rn.action}, nil))
			}
		})
	}
	wg.Wait()

	dates, datesRight, calls, cost := 0, 0, 0, 0.0
	for _, rn := range runs {
		say(out, "%s · %s · %s\n  %s\n", rn.d.Name, rn.d.Book, rn.d.kind(), rn.d.About)
		good, lines := rn.verdict(o.wait)
		dates += len(rn.d.Want)
		datesRight += good
		if !slices.ContainsFunc(lines, func(l string) bool { return !strings.HasPrefix(l, "ok") }) {
			right++
		}
		for _, l := range lines {
			say(out, "  %s\n", l)
		}
		n, usd := rn.r.spend()
		calls += n
		cost += usd
		say(out, "  (%s, %d calls, $%.4f)\n\n", rn.took.Round(time.Second), n, usd)
	}
	say(out, "%d of %d documents read right; %d of %d due dates right; %d calls, $%.4f\n", right, len(runs), datesRight, dates, calls, cost)
	return right, len(runs), nil
}

// finish waits for the read to end, or for the deadline, and keeps what it
// read and why it stopped.
func (rn *run) finish(c client, poll time.Duration, deadline time.Time) error {
	for {
		r, err := c.read(rn.courseID, rn.id)
		if err != nil {
			return err
		}
		rn.r, rn.took = r, time.Since(rn.began)
		if r.ended() || time.Now().After(deadline) {
			break
		}
		time.Sleep(poll)
	}
	_, id := rn.r.step()
	if id == "" {
		return nil
	}
	var err error
	rn.failure, err = c.incident(id)
	return err
}

// verdict is how a document's reading went: how many of its dates were read
// right, and a line for each thing there is to say. Every line starts with
// "ok" when it was read right.
func (rn *run) verdict(wait time.Duration) (good int, lines []string) {
	state, _ := rn.r.step()
	switch {
	case rn.err != nil:
		return 0, []string{"FAIL   couldn't read it: " + rn.err.Error()}
	case rn.d.NoHomework && state == "failed" && rn.failure.Error.ID == "work.no_homework_found":
		return 0, []string{"ok     nothing to assign, and nothing read"}
	case state == "failed" || state == "waiting" && rn.failure.ID != "":
		return 0, []string{"FAIL   " + state + ": " + strings.TrimSpace(rn.failure.Error.What+" "+rn.failure.Error.Why)}
	case state != "done" || rn.r.Assignment == nil:
		return 0, []string{"FAIL   still " + state + " after " + wait.String()}
	case rn.d.NoHomework:
		if n := rn.r.Assignment.work(); n > 0 {
			return 0, []string{fmt.Sprintf("FAIL   read %d problems from a document with none", n)}
		}
		return 0, []string{"ok     nothing to assign, and nothing read"}
	}
	return score(rn.d, *rn.r.Assignment)
}

// pdf is the document as it is uploaded.
func (d doc) pdf() ([]byte, error) {
	switch {
	case d.PDF != nil:
		return d.PDF()
	case d.HTML != "":
		var b bytes.Buffer
		err := webpage.PrintHTML(context.Background(), &b, d.HTML)
		return b.Bytes(), err
	}
	return newSheet("").typed(d.Text).bytes()
}

func (d doc) kind() string {
	switch {
	case d.PDF != nil:
		return "PDF"
	case d.HTML != "":
		return "web page's text"
	}
	return "typed text"
}

// say prints to the report.
func say(out io.Writer, format string, args ...any) {
	cleanup.Log("print the report", func() error { _, err := fmt.Fprintf(out, format, args...); return err }())
}
