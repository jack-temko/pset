// Command findertest measures the finder against Jack's books: for each
// book in cases.json it makes an assignment in the course that has it, adds
// the references, waits for each find to end, compares the page with the
// known answer, says what it cost, and removes the assignment. It drives a running PSet over
// HTTP, so it tests the real thing, model calls included (each find costs
// one to three). Spec: ideas/finder-tests.md.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackt/pset/internal/cleanup"
)

type cases struct {
	Books []struct {
		Title string `json:"title"`
		Cases []struct {
			Text string         `json:"text"`
			Want map[string]int `json:"want"`
		} `json:"cases"`
	} `json:"books"`
}

type material struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	PageRuns []struct {
		From   int `json:"from"`
		Offset int `json:"offset"`
	} `json:"pageRuns"`
	courseID string
}

type question struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Text  string `json:"text"`
	Steps []struct {
		Name       string `json:"name"`
		State      string `json:"state"`
		IncidentID string `json:"incidentId"`
	} `json:"steps"`
	// page is where its find is, nil for none.
	page *int
}

// find is its find step's state, and the incident it failed or waits on.
func (q question) find() (state, incident string) {
	for _, s := range q.Steps {
		if s.Name == "find" {
			return s.State, s.IncidentID
		}
	}
	return "missing", ""
}

// ended says whether its find is over, or waits on the student (no key),
// which waiting longer won't change.
func (q question) ended() bool {
	state, incident := q.find()
	return state == "done" || state == "failed" || (state == "waiting" && incident != "")
}

func main() {
	addr := flag.String("addr", "http://127.0.0.1:8420", "the running PSet")
	file := flag.String("cases", "tools/findertest/cases.json", "the cases")
	only := flag.String("book", "", "only the book whose title contains this")
	wait := flag.Duration("wait", 20*time.Minute, "how long to wait for every find")
	flag.Parse()

	var cs cases
	data, err := os.ReadFile(*file)
	if err == nil {
		err = json.Unmarshal(data, &cs)
	}
	if err != nil {
		fatal("cases: %v", err)
	}
	books, err := materials(*addr)
	if err != nil {
		fatal("materials: %v", err)
	}

	misses, total, cost := 0, 0, 0.0
	for _, want := range cs.Books {
		if *only != "" && !strings.Contains(want.Title, *only) {
			continue
		}
		var b *material
		for i := range books {
			if books[i].Title == want.Title {
				b = &books[i]
			}
		}
		if b == nil {
			fmt.Printf("%s: in no course, skipped\n", want.Title)
			continue
		}
		var set struct{ ID string }
		if err := act(*addr, "set.add", map[string]string{"courseId": b.courseID, "title": "Finder test " + time.Now().Format("15:04")}, &set); err != nil {
			fatal("new set: %v", err)
		}
		type draft struct {
			Text string `json:"text"`
			Find bool   `json:"find"`
		}
		var drafts []draft
		expect := map[string]int{}
		for _, c := range want.Cases {
			drafts = append(drafts, draft{c.Text, true})
			for l, p := range c.Want {
				expect[l] = p
			}
		}
		began := time.Now()
		if err := act(*addr, "question.add", map[string]any{"setId": set.ID, "drafts": drafts}, nil); err != nil {
			fatal("add: %v", err)
		}

		deadline := began.Add(*wait)
		var qs []question
		for {
			if qs, err = questions(*addr, set.ID); err != nil {
				fatal("poll: %v", err)
			}
			ended := 0
			for _, q := range qs {
				if q.ended() {
					ended++
				}
			}
			if ended == len(qs) || time.Now().After(deadline) {
				break
			}
			time.Sleep(3 * time.Second)
		}
		fmt.Printf("%s: %d references, %d questions, in %s\n", want.Title, len(drafts), len(qs), time.Since(began).Round(time.Second))
		// Read before the set goes: its calls are purged with it.
		var spend struct {
			Total struct {
				Calls int     `json:"calls"`
				Cost  float64 `json:"cost"`
			} `json:"total"`
		}
		cleanup.Log("read the spend", call(*addr, "GET", "/api/sets/"+set.ID+"/spend", nil, &spend))
		cost += spend.Total.Cost
		fmt.Printf("  %d calls, $%.4f\n", spend.Total.Calls, spend.Total.Cost)
		// Found is all this measures: hidden, the set's other steps pause.
		cleanup.Log("remove the set", act(*addr, "set.remove", map[string]string{"id": set.ID}, nil))

		printed := func(pdf int) int {
			off := 0
			for _, r := range b.PageRuns {
				if r.From <= pdf {
					off = r.Offset
				}
			}
			return pdf - off
		}
		sort.SliceStable(qs, func(i, j int) bool { return qs[i].Label < qs[j].Label })
		seen := map[string]bool{}
		for _, q := range qs {
			total++
			seen[q.Label] = true
			exp, known := expect[q.Label]
			switch {
			case !known:
				misses++
				fmt.Printf("  ?     %-10s read as a label the cases don't have (%q)\n", q.Label, q.Text)
			case q.page == nil:
				misses++
				fmt.Printf("  MISS  %-10s want PDF %d (p. %d): %s\n", q.Label, exp, printed(exp), why(*addr, q))
			case *q.page != exp:
				misses++
				fmt.Printf("  WRONG %-10s got PDF %d (p. %d), want PDF %d (p. %d)\n", q.Label, *q.page, printed(*q.page), exp, printed(exp))
			default:
				fmt.Printf("  ok    %-10s PDF %d (p. %d)\n", q.Label, *q.page, printed(*q.page))
			}
		}
		for l := range expect {
			if !seen[l] {
				misses++
				total++
				fmt.Printf("  LOST  %-10s no question was read as this\n", l)
			}
		}
	}
	if total == 0 {
		fatal("nothing was measured: none of the cases' books is in a course")
	}
	fmt.Printf("\n%d of %d found where they should be, $%.4f\n", total-misses, total, cost)
	if misses > 0 {
		os.Exit(1)
	}
}

// materials is every course's materials.
func materials(addr string) ([]material, error) {
	var courses struct {
		Courses []struct{ ID string }
	}
	if err := call(addr, "GET", "/api/courses", nil, &courses); err != nil {
		return nil, err
	}
	var out []material
	for _, c := range courses.Courses {
		var got struct{ Materials []material }
		if err := call(addr, "GET", "/api/courses/"+c.ID+"/materials", nil, &got); err != nil {
			return nil, err
		}
		for _, m := range got.Materials {
			m.courseID = c.ID
			out = append(out, m)
		}
	}
	return out, nil
}

// questions is a set's questions, each with the page of its find.
func questions(addr, setID string) ([]question, error) {
	var detail struct {
		Questions []question
		Finds     []struct {
			QuestionID string `json:"questionId"`
			Page       *int   `json:"page"`
		}
	}
	if err := call(addr, "GET", "/api/sets/"+setID, nil, &detail); err != nil {
		return nil, err
	}
	for i := range detail.Questions {
		for _, f := range detail.Finds {
			if f.QuestionID == detail.Questions[i].ID {
				detail.Questions[i].page = f.Page
			}
		}
	}
	return detail.Questions, nil
}

// why is why a question has no page: its incident's words, else its step's
// state.
func why(addr string, q question) string {
	state, incident := q.find()
	if incident == "" {
		return "still " + state
	}
	var got struct {
		Incident struct {
			Error struct{ What, Why string } `json:"error"`
		} `json:"incident"`
	}
	if err := call(addr, "GET", "/api/incidents/"+incident, nil, &got); err != nil {
		return state + ", incident " + incident
	}
	return got.Incident.Error.What + " " + got.Incident.Error.Why
}

// act runs a student action.
func act(addr, id string, in, out any) error {
	return call(addr, "POST", "/api/actions/"+id, in, out)
}

func call(addr, method, path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, addr+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer cleanup.Close(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct{ What, Why string }
		cleanup.Log("read the error", json.NewDecoder(resp.Body).Decode(&e))
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(e.What+" "+e.Why))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "findertest: "+format+"\n", args...)
	os.Exit(2)
}
