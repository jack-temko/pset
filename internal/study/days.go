package study

import (
	"context"
	"time"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/day"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/store"
)

// dueWithin is how many days ahead an assignment's problems count as left.
const dueWithin = 7

// Days is each study day from the first of on: the minutes in each course,
// the problems done, and those left. With a course, only that course's.
func (s *Service) Days(ctx context.Context, on day.Days, courseID string) (Days, error) {
	now := s.now()
	spans, err := s.spansByDay(ctx, on, courseID)
	if err != nil {
		return Days{}, err
	}
	ps, err := s.problems(ctx, courseID)
	if err != nil {
		return Days{}, err
	}
	done := map[string]int{}
	for _, p := range ps {
		if !p.done.IsZero() {
			done[on.Of(p.done)]++
		}
	}
	out := Days{Days: []Day{}}
	for _, date := range on.Until(now) {
		d := Day{Date: date, ByCourse: byCourse(spans[date]), Done: done[date]}
		end, last := minTime(on.Ends(date), now), day.After(date, dueWithin)
		for _, p := range ps {
			if p.due >= date && p.due <= last && p.leftAt(end) {
				d.Left++
			}
		}
		if len(d.ByCourse) > 0 || d.Done > 0 || d.Left > 0 {
			out.Days = append(out.Days, d)
		}
	}
	return out, nil
}

// spansByDay is the study stretches by day and course, one that runs past
// the end of a day cut there.
func (s *Service) spansByDay(ctx context.Context, on day.Days, courseID string) (map[string]map[string][]span, error) {
	rows, err := s.s.DB.QueryContext(ctx, `SELECT st.course_id, st.started, st.ended FROM study st
		JOIN courses c ON c.id = st.course_id AND c.removed_at = ''
		WHERE st.ended > ?1 AND (?2 = '' OR st.course_id = ?2)`, db.At(on.Since()), courseID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	out := map[string]map[string][]span{}
	for rows.Next() {
		var course, from, to string
		if err := rows.Scan(&course, &from, &to); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		sp, ok := parse(from, to)
		if !ok {
			continue
		}
		for at := maxTime(sp.from, on.Since()); at.Before(sp.to); {
			end := minTime(on.End(at), sp.to)
			date := on.Of(at)
			if out[date] == nil {
				out[date] = map[string][]span{}
			}
			out[date][course] = append(out[date][course], span{at, end})
			at = end
		}
	}
	return out, errs.Database.Of(rows.Err())
}

// problem is what a day's counts need of a problem: when it was made and
// marked done (zero when it isn't), when its assignment was turned in (zero
// when it isn't), and the date that is due, or "".
type problem struct {
	made, done, turnedIn time.Time
	due                  string
}

// leftAt is whether the problem was still to do at a moment.
func (p problem) leftAt(t time.Time) bool {
	return !p.made.After(t) && (p.done.IsZero() || p.done.After(t)) && (p.turnedIn.IsZero() || p.turnedIn.After(t))
}

func (s *Service) problems(ctx context.Context, courseID string) ([]problem, error) {
	rows, err := s.s.DB.QueryContext(ctx, `SELECT q.created_at, q.done_at, t.turned_in_at, t.due
		FROM questions q JOIN sets t ON t.id = q.set_id
		WHERE (?1 = '' OR t.course_id = ?1) AND `+store.Visible(change.ResourceQuestion, "q.id"), courseID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	var out []problem
	for rows.Next() {
		var made, done, turnedIn string
		var p problem
		if err := rows.Scan(&made, &done, &turnedIn, &p.due); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		p.made, p.done, p.turnedIn = moment(made), moment(done), moment(turnedIn)
		out = append(out, p)
	}
	return out, errs.Database.Of(rows.Err())
}

// moment is a stored stamp as a time; "" (and anything unreadable) is zero.
func moment(stamp string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return time.Time{}
	}
	return t
}
