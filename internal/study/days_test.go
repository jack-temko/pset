package study

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func (e *env) days(query string) string {
	e.t.Helper()
	mux := http.NewServeMux()
	e.svc.Routes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/time/days?"+query, nil))
	if w.Code != http.StatusOK {
		e.t.Fatalf("%s: %d %s", query, w.Code, w.Body)
	}
	var out Days
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	raw, err := json.Marshal(out.Days)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(raw)
}

// Minutes go to the day they were in, four in the morning the line between
// two, an overlap counted once and a removed course left out.
func TestStudyByDay(t *testing.T) {
	e := newEnv(t)
	put := func(id, course, from, to string) {
		e.write(`INSERT INTO study (id, course_id, kind, started, ended) VALUES (?, ?, 'homework', ?, ?)`,
			id, course, from+".000000000Z", to+".000000000Z")
	}
	put("a", "c1", "2026-11-16T03:30:00", "2026-11-16T04:20:00") // across the line
	put("b", "c1", "2026-11-17T22:00:00", "2026-11-17T23:00:00")
	put("c", "c1", "2026-11-17T22:30:00", "2026-11-17T23:10:00") // overlaps b
	put("d", "c2", "2026-11-18T01:00:00", "2026-11-18T01:15:00") // past midnight
	want := `[{"date":"2026-11-15","byCourse":[{"courseId":"c1","minutes":30}],"done":0,"left":0},` +
		`{"date":"2026-11-16","byCourse":[{"courseId":"c1","minutes":20}],"done":0,"left":0},` +
		`{"date":"2026-11-17","byCourse":[{"courseId":"c1","minutes":70},{"courseId":"c2","minutes":15}],"done":0,"left":0}]`
	if got := e.days("since=2026-11-01&tz=UTC"); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// From the 16th, the part before four that morning is left out.
	want = `[{"date":"2026-11-16","byCourse":[{"courseId":"c1","minutes":20}],"done":0,"left":0},` +
		`{"date":"2026-11-17","byCourse":[{"courseId":"c1","minutes":70}],"done":0,"left":0}]`
	if got := e.days("since=2026-11-16&tz=UTC&courseId=c1"); got != want {
		t.Errorf("one course: got  %s\nwant %s", got, want)
	}
	e.write(`UPDATE courses SET removed_at = '2'`)
	if got := e.days("since=2026-11-01&tz=UTC"); got != "[]" {
		t.Errorf("with every course removed: %s", got)
	}
}

// Done is by the day a problem was marked; left is what was not done as the
// day ended, in assignments due within a week of it and not turned in.
func TestProblemsDoneAndLeftByDay(t *testing.T) {
	e := newEnv(t)
	set := func(id, due, turnedIn string) {
		e.write(`INSERT INTO sets (id, course_id, title, due, turned_in_at, created_at) VALUES (?, 'c1', ?, ?, ?, '2026-11-14T12:00:00.000000000Z')`,
			id, id, due, turnedIn)
	}
	n := 0
	question := func(set, made, done string) {
		n++
		e.write(`INSERT INTO questions (id, set_id, position, text, created_at, done_at) VALUES (?, ?, ?, '2.1', ?, ?)`,
			set+string(rune('a'+n)), set, n, made, done)
	}
	set("soon", "2026-11-19", "")
	question("soon", "2026-11-16T12:00:00.000000000Z", "2026-11-17T12:00:00.000000000Z")
	question("soon", "2026-11-16T12:00:00.000000000Z", "2026-11-18T02:00:00.000000000Z") // still the 17th
	question("soon", "2026-11-16T12:00:00.000000000Z", "")
	set("far", "2026-11-25", "") // within a week from the 18th on
	question("far", "2026-11-16T12:00:00.000000000Z", "")
	set("in", "2026-11-18", "2026-11-17T12:00:00.000000000Z") // turned in with one not done
	question("in", "2026-11-16T12:00:00.000000000Z", "")
	set("none", "", "") // no date: never due
	question("none", "2026-11-16T12:00:00.000000000Z", "")
	want := `[{"date":"2026-11-16","byCourse":[],"done":0,"left":4},` +
		`{"date":"2026-11-17","byCourse":[],"done":2,"left":1},` +
		`{"date":"2026-11-18","byCourse":[],"done":0,"left":2}]`
	if got := e.days("since=2026-11-10&tz=UTC"); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
