package work

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/probnum"
	"github.com/jackt/pset/internal/store"
)

// A sheet read again is compared three ways: with what the set last took
// from it, and with the set as it is now. What the professor changed is the
// difference between the sheet and what was taken; what the student changed
// since is theirs, and is never offered back (ideas/material-sources-
// grill.md, D10).

// accepted is what a set last took from its sheet (sets.accepted).
type accepted struct {
	// Due is the date the sheet gave.
	Due string `json:"due"`
	// Items are the problems taken, one each.
	Items []acceptedItem `json:"items"`

	// keys finds an item by any label it is known by, or by its text.
	keys map[string]*acceptedItem
}

// acceptedItem is one problem as the sheet gave it.
type acceptedItem struct {
	Text  string   `json:"text"`
	Find  bool     `json:"find"`
	Label string   `json:"label"`
	Notes []string `json:"notes"`
}

// item is the problem taken under a label, or a written-out one by its text
// (normText); nil when there is none.
func (a *accepted) item(key string) *acceptedItem {
	if a == nil {
		return nil
	}
	return a.keys[key]
}

// index fills keys. A label is read again from the problem's text, as a
// set's questions are: the textbook's numbering may not have been known when
// it was taken.
func (a *accepted) index(st probnum.Style) {
	a.keys = map[string]*acceptedItem{}
	for i := range a.Items {
		it := &a.Items[i]
		if !it.Find {
			a.keys[normText(it.Text)] = it
			continue
		}
		a.keys[it.Label] = it
		for _, q := range splitDraft(Draft{Text: it.Text, Find: true}, st) {
			a.keys[q.label] = it
		}
	}
}

// sheetSet is a set made from a sheet.
type sheetSet struct {
	id, due string
	// took is what it last took from the sheet; nil when that isn't known.
	took *accepted
}

// sheetSets is the sets made from a sheet that are still there, newest
// first.
func (s *Service) sheetSets(ctx context.Context, sheetID string, st probnum.Style) ([]sheetSet, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT id, due, accepted FROM sets t WHERE sheet_id = ? AND `+
		store.Visible(change.ResourceSet, "t.id")+` ORDER BY created_at DESC, id`, sheetID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	var out []sheetSet
	for rows.Next() {
		var t sheetSet
		var raw string
		if err := rows.Scan(&t.id, &t.due, &raw); err != nil {
			return nil, errs.Database.Of(errors.Join(err, rows.Close()))
		}
		if err := json.Unmarshal([]byte(raw), &t.took); err != nil {
			return nil, errs.Data.Of(errors.Join(err, rows.Close()))
		}
		if t.took != nil {
			t.took.index(st)
		}
		out = append(out, t)
	}
	return out, errs.Database.Of(errors.Join(rows.Err(), rows.Close()))
}

// match is each group's set, nil for a group that is none's yet, and no set
// twice. A set is its group's when the sheet gave it that date, or, when the
// professor has moved the date, when it took at least half of the group's
// problems; the best match is taken first.
func match(groups []AssignmentGroup, sets []sheetSet) []*sheetSet {
	const sameDate = 1000 // more than a group has problems
	scores := make([][]int, len(groups))
	for gi, g := range groups {
		scores[gi] = make([]int, len(sets))
		keys := keysOf(g)
		for si, t := range sets {
			taken, due := 0, t.due
			for _, k := range keys {
				if t.took.item(k) != nil {
					taken++
				}
			}
			if t.took != nil {
				due = t.took.Due
			}
			switch {
			case g.Due != "" && g.Due == due:
				scores[gi][si] = sameDate + taken
			case 2*taken >= len(keys):
				scores[gi][si] = taken
			}
		}
	}
	out := make([]*sheetSet, len(groups))
	used := make([]bool, len(sets))
	for {
		best, bg, bs := 0, 0, 0
		for gi := range groups {
			for si := range sets {
				if n := scores[gi][si]; out[gi] == nil && !used[si] && n > best {
					best, bg, bs = n, gi, si
				}
			}
		}
		if best == 0 {
			return out
		}
		out[bg], used[bs] = &sets[bs], true
	}
}

// keysOf is what a group's problems are known by: a textbook line's labels,
// a written-out one's text.
func keysOf(g AssignmentGroup) []string {
	var out []string
	for _, r := range g.Rows {
		switch {
		case r.Kind == RowKindTextbook && len(r.Labels) > 0:
			out = append(out, r.Labels...)
		case r.Kind != RowKindOther:
			out = append(out, normText(r.Text))
		}
	}
	return out
}

// groupOf is the read's group an imported one is from: the one it names, or
// the only one it can be; nil when that can't be told.
func groupOf(a Assignment, g ImportGroup) (*AssignmentGroup, error) {
	if g.Group != nil {
		if *g.Group < 0 || *g.Group >= len(a.Groups) {
			return nil, errs.InvalidJSON.Wrap(fmt.Errorf("read.import: no group %d", *g.Group))
		}
		return &a.Groups[*g.Group], nil
	}
	if len(a.Groups) == 1 {
		return &a.Groups[0], nil
	}
	var one *AssignmentGroup
	for i := range a.Groups {
		if g.Due != "" && a.Groups[i].Due == g.Due {
			if one != nil {
				return nil, nil //nolint:nilnil // two dates alike: neither can be told
			}
			one = &a.Groups[i]
		}
	}
	return one, nil
}

// accept keeps what the set has taken from its sheet, once an import has
// been applied: every problem of the group the set now has, with the notes
// the sheet gives unless the student left a change of them for later, and
// the date once the set has it. What was not taken stays as it was, so it is
// offered again.
func accept(ctx context.Context, tx *sql.Tx, setID, sheetID string, g *AssignmentGroup, st probnum.Style) error {
	if g == nil {
		return nil
	}
	var due, sheet, raw string
	if err := tx.QueryRowContext(ctx, `SELECT due, sheet_id, accepted FROM sets WHERE id = ?`, setID).Scan(&due, &sheet, &raw); err != nil {
		return errs.Database.Wrap(err)
	}
	if sheet != sheetID {
		return nil // updated from another sheet than its own
	}
	var was *accepted
	if err := json.Unmarshal([]byte(raw), &was); err != nil {
		return errs.Data.Wrap(err)
	}
	now := accepted{Due: g.Due, Items: []acceptedItem{}}
	if was != nil {
		was.index(st)
		if due != g.Due {
			now.Due = was.Due
		}
	}
	has, err := setHas(ctx, tx, setID, st)
	if err != nil {
		return err
	}
	kept := map[*acceptedItem]bool{}
	for _, r := range g.Rows {
		if r.Kind != RowKindTextbook || len(r.Labels) == 0 {
			key := normText(r.Text)
			switch it := was.item(key); {
			case has.texts[key]:
				now.Items = append(now.Items, acceptedItem{Text: r.Text, Notes: []string{}})
			case it != nil && !kept[it]:
				kept[it] = true
				now.Items = append(now.Items, *it)
			}
			continue
		}
		for _, l := range r.Labels {
			it := was.item(l)
			q := has.byLabel[l]
			switch {
			case q != nil && (it == nil || slices.Equal(q.notes, r.Notes)):
				now.Items = append(now.Items, acceptedItem{Text: l, Find: true, Label: l, Notes: r.Notes})
			case it != nil && !kept[it]:
				kept[it] = true
				now.Items = append(now.Items, *it)
			}
		}
	}
	// What the sheet no longer lists and the set still has: gone from the
	// sheet, and offered again until the student removes it.
	if was != nil {
		listed := map[*acceptedItem]bool{}
		for _, k := range keysOf(*g) {
			listed[was.item(k)] = true
		}
		for i := range was.Items {
			it := &was.Items[i]
			if !listed[it] && it.Find && has.byLabel[it.Label] != nil {
				now.Items = append(now.Items, *it)
			}
		}
	}
	b, err := json.Marshal(now)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE sets SET accepted = ? WHERE id = ?`, string(b), setID)
	return errs.Database.Of(err)
}
