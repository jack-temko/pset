package spend

import (
	"math"
	"net/url"
	"testing"
	"time"

	"github.com/jackt/pset/internal/day"
)

// Spend goes to the study day its call was in, one course's when asked.
func TestSpendByDay(t *testing.T) {
	s := newStore(t)
	for _, c := range []struct {
		step, at string
		cost     float64
	}{
		{"st-m1", "2020-03-02T03:59:00.000000000Z", 0.01}, // the 1st still
		{"st-q1", "2020-03-02T12:00:00.000000000Z", 0.02},
		{"st-m2", "2020-03-02T13:00:00.000000000Z", 0.04},
		{"st-q1", "2020-03-03T12:00:00.000000000Z", 0},
	} {
		if _, err := s.DB.Exec(`INSERT INTO calls (step_id, attempt, at, model, cost, counted) VALUES (?, 1, ?, 'm', ?, 1)`, c.step, c.at, c.cost); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2020, 3, 4, 12, 0, 0, 0, time.UTC)
	on, err := day.Query(url.Values{"since": {"2020-03-01"}, "tz": {"UTC"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for course, want := range map[string][]Day{
		"":   {{"2020-03-01", 0.01}, {"2020-03-02", 0.06}},
		"c1": {{"2020-03-01", 0.01}, {"2020-03-02", 0.02}},
	} {
		got, err := New(s).Days(bg, on, course)
		if err != nil {
			t.Fatal(err)
		}
		// newStore's own calls are of today.
		if len(got.Days) < len(want) {
			t.Fatalf("course %q: %+v", course, got.Days)
		}
		for i, w := range want {
			if g := got.Days[i]; g.Date != w.Date || math.Abs(g.Cost-w.Cost) > 1e-9 {
				t.Errorf("course %q day %d is %+v, want %+v", course, i, g, w)
			}
		}
	}
}
