package day

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/errs"
)

func query(since, tz string) url.Values { return url.Values{"since": {since}, "tz": {tz}} }

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// A day ends at four in the morning where the student is.
func TestTheDayEndsAtFourLocalTime(t *testing.T) {
	d, err := Query(query("2026-11-01", "America/Chicago"), at(t, "2026-11-20T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	for moment, want := range map[string]string{
		"2026-11-18T09:59:59Z": "2026-11-17", // 3:59 am in Chicago
		"2026-11-18T10:00:00Z": "2026-11-18",
		"2026-11-19T05:30:00Z": "2026-11-18", // half past eleven at night
	} {
		if got := d.Of(at(t, moment)); got != want {
			t.Errorf("%s is in %s, want %s", moment, got, want)
		}
	}
	if got := d.End(at(t, "2026-11-18T09:00:00Z")); !got.Equal(at(t, "2026-11-18T10:00:00Z")) {
		t.Errorf("the day ends %s", got.UTC())
	}
}

// The day the clocks go back is 25 hours long, and none is lost or doubled.
func TestTheClocksChanging(t *testing.T) {
	d, err := Query(query("2026-10-30", "America/Chicago"), at(t, "2026-11-03T18:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	days := d.Until(at(t, "2026-11-03T18:00:00Z"))
	if got := strings.Join(days, " "); got != "2026-10-30 2026-10-31 2026-11-01 2026-11-02 2026-11-03" {
		t.Fatalf("the days are %s", got)
	}
	if n := d.Ends("2026-10-31").Sub(d.Ends("2026-10-30")); n != 25*time.Hour {
		t.Errorf("the day the clocks go back is %s long", n)
	}
	if got := d.Since(); !got.Equal(at(t, "2026-10-30T09:00:00Z")) {
		t.Errorf("the first day begins %s", got.UTC())
	}
}

func TestQueryRefusesWhatItCantRead(t *testing.T) {
	now := at(t, "2026-11-20T12:00:00Z")
	for _, c := range []struct{ since, tz, id string }{
		{"2026-11-01", "Mars/Olympus", "day.bad_zone"},
		{"2026-11-01", "", "day.bad_zone"},
		{"2026-11-01", "Local", "day.bad_zone"},
		{"last week", "UTC", "day.bad_since"},
		{"", "UTC", "day.bad_since"},
	} {
		if _, err := Query(query(c.since, c.tz), now); errs.Resolve(err).ID != c.id {
			t.Errorf("since %q tz %q: %v, want %s", c.since, c.tz, err, c.id)
		}
	}
	d, err := Query(query("1900-01-01", "UTC"), now)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(d.Until(now)); n != Most+1 {
		t.Errorf("a since in 1900 gives %d days, want %d", n, Most+1)
	}
}

func TestAfter(t *testing.T) {
	if got := After("2026-12-28", 7); got != "2027-01-04" {
		t.Error(got)
	}
}

// The day the clocks go forward is 23 hours long.
func TestTheClocksGoingForward(t *testing.T) {
	d, err := Query(query("2026-03-05", "America/Chicago"), at(t, "2026-03-10T18:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(d.Until(at(t, "2026-03-10T18:00:00Z")), " "); got != "2026-03-05 2026-03-06 2026-03-07 2026-03-08 2026-03-09 2026-03-10" {
		t.Fatalf("the days are %s", got)
	}
	if n := d.Ends("2026-03-07").Sub(d.Ends("2026-03-06")); n != 23*time.Hour {
		t.Errorf("the day the clocks go forward is %s long", n)
	}
}
