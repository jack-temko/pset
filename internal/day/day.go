// Package day is the student's study day: it ends at four in the morning
// where they are, so work past midnight counts for the evening it belongs
// to (D6 of ideas/home-info-grill.md). The page sends its time zone, since
// the server need not run in it.
package day

import (
	"net/url"
	"time"
	_ "time/tzdata" // a computer without a time zone database still has every zone

	"github.com/jackt/pset/internal/errs"
)

// ends is the hour a study day ends, local time.
const ends = 4

// layout is how a day is written: the date it began on.
const layout = "2006-01-02"

// Most is how many days back a read by day goes: a year and a bit, more
// than any screen draws.
const Most = 400

var (
	badZone = errs.Define(errs.Entry{
		ID:    "day.bad_zone",
		Kind:  errs.KindYourInput,
		What:  "There's no time zone called {zone}.",
		Scope: errs.ScopeField,
	})
	badSince = errs.Define(errs.Entry{
		ID:    "day.bad_since",
		Kind:  errs.KindYourInput,
		What:  "Say which day to start from, as YYYY-MM-DD.",
		Scope: errs.ScopeField,
	})
)

// Days are study days in one time zone, from one of them on.
type Days struct {
	loc   *time.Location
	since time.Time // the first day, at midnight UTC: a date, not a moment
}

// Query reads ?since= (a study day) and ?tz= (an IANA zone) of a read by
// day. A since further back than Most days before now is that day.
func Query(q url.Values, now time.Time) (Days, error) {
	// LoadLocation takes "" for UTC and "Local" for the server's own.
	zone := q.Get("tz")
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		return Days{}, badZone.New("zone", `"`+zone+`"`).OnField("tz")
	}
	since, err := time.Parse(layout, q.Get("since"))
	if err != nil {
		return Days{}, badSince.New().OnField("since")
	}
	d := Days{loc: loc, since: since}
	if first := d.date(now).AddDate(0, 0, -Most); since.Before(first) {
		d.since = first
	}
	return d, nil
}

// date is the day a moment is in, as its date at midnight UTC.
func (d Days) date(t time.Time) time.Time {
	l := t.In(d.loc)
	date := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	if l.Hour() < ends {
		date = date.AddDate(0, 0, -1)
	}
	return date
}

// Of is the day a moment is in (YYYY-MM-DD).
func (d Days) Of(t time.Time) string { return d.date(t).Format(layout) }

// Since is the moment the first day begins.
func (d Days) Since() time.Time { return d.start(d.since) }

// start is when the day of a date begins. It is worked out for each date, as
// a day is 23 or 25 hours long when the clocks change.
func (d Days) start(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), ends, 0, 0, 0, d.loc)
}

// End is when the day a moment is in ends, and the next begins.
func (d Days) End(t time.Time) time.Time { return d.start(d.date(t).AddDate(0, 0, 1)) }

// Until is every day from the first to the one now is in.
func (d Days) Until(now time.Time) []string {
	var out []string
	for date, last := d.since, d.date(now); !date.After(last); date = date.AddDate(0, 0, 1) {
		out = append(out, date.Format(layout))
	}
	return out
}

// Ends is when a day, as Until gives it, ends.
func (d Days) Ends(day string) time.Time {
	date, err := time.Parse(layout, day)
	if err != nil {
		return time.Time{}
	}
	return d.start(date.AddDate(0, 0, 1))
}

// After is the date n days after a day (YYYY-MM-DD).
func After(day string, n int) string {
	date, err := time.Parse(layout, day)
	if err != nil {
		return day
	}
	return date.AddDate(0, 0, n).Format(layout)
}
