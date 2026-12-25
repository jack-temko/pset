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
	// Dropped says the student has removed the set (set.remove writes it): a
	// set hidden by undoing the import that made it is not one.
	Dropped bool `json:"dropped,omitempty"`

	// keys finds an item by any label it is known by, or by its text.
	keys map[string]*acceptedItem
}

// acceptedItem is one problem as the sheet gave it.
type acceptedItem struct {
	Text  string   `json:"text"`
	Find  bool     `json:"find"`
	Label string   `json:"label"`
	Notes []string `json:"notes"`
	// QuestionID is the question it became: the student may edit a
	// written-out one, whose text is all else it is known by.
	QuestionID string `json:"questionId,omitempty"`

	// key is what it is known by among a sheet's lines.
	key string
}

// item is the problem taken under a key, a label or a written-out one's
// text (normText); nil when there is none.
func (a *accepted) item(key string) *acceptedItem {
	if a == nil {
		return nil
	}
	return a.keys[key]
}

// question is the problem a question was made from; nil when it was made
// from none.
func (a *accepted) question(q *setQ) *acceptedItem {
	if a == nil {
		return nil
	}
	for i := range a.Items {
		if it := &a.Items[i]; it.QuestionID != "" && it.QuestionID == q.id {
			return it
		}
	}
	for _, k := range q.keys() {
		if it := a.keys[k]; it != nil {
			return it
		}
	}
	return nil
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
		for _, l := range splitItems(it.Text, st) {
			a.keys[l.key] = it
		}
		if _, ok := ParseRefs(it.Text, st); ok {
			a.keys[it.Label] = it
		}
	}
}

// splitItems is a textbook line as the problems it becomes when it is added
// (splitDraft), each known by its label, or by its words when it is not a
// reference.
func splitItems(text string, st probnum.Style) []acceptedItem {
	_, ok := ParseRefs(text, st)
	var out []acceptedItem
	for _, q := range splitDraft(Draft{Text: text, Find: true}, st) {
		it := acceptedItem{Text: q.text, Find: true, Label: q.label, Notes: append([]string{}, q.notes...), key: normText(q.text)}
		if ok {
			it.key = q.label
		}
		out = append(out, it)
	}
	return out
}

// items is a line as the problems it becomes. A textbook line read without
// labels, its numbering unknown, is what adding it would make of it.
func (r *AssignmentRow) items(st probnum.Style) []acceptedItem {
	switch {
	case r.Kind == RowKindTextbook && len(r.Labels) > 0:
		out := make([]acceptedItem, len(r.Labels))
		for i, l := range r.Labels {
			out[i] = acceptedItem{Text: l, Find: true, Label: l, Notes: r.Notes, key: l}
		}
		return out
	case r.Kind == RowKindTextbook:
		return splitItems(r.Text, st)
	}
	return []acceptedItem{{Text: r.Text, Notes: []string{}, key: normText(r.Text)}}
}

// homework is a date's problems, its lines that are not homework left out.
func (g *AssignmentGroup) homework(st probnum.Style) []acceptedItem {
	var out []acceptedItem
	for i := range g.Rows {
		if g.Rows[i].Kind != RowKindOther {
			out = append(out, g.Rows[i].items(st)...)
		}
	}
	return out
}

// sheetSet is a set made from a sheet.
type sheetSet struct {
	id, due string
	// took is what it last took from the sheet; nil when that isn't known.
	took *accepted
}

// dropped says whether the student has removed it.
func (t *sheetSet) dropped() bool { return t.took != nil && t.took.Dropped }

// sheetSets is the sets made from a sheet, newest first: those still there,
// and those the student removed.
func sheetSets(ctx context.Context, q queryer, sheetID string, st probnum.Style) ([]sheetSet, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, due, accepted, `+store.Visible(change.ResourceSet, "t.id")+`
		FROM sets t WHERE sheet_id = ? ORDER BY created_at DESC, id`, sheetID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	var out []sheetSet
	for rows.Next() {
		var t sheetSet
		var raw string
		var there bool
		if err := rows.Scan(&t.id, &t.due, &raw, &there); err != nil {
			return nil, errs.Database.Of(errors.Join(err, rows.Close()))
		}
		if err := json.Unmarshal([]byte(raw), &t.took); err != nil {
			return nil, errs.Data.Of(errors.Join(err, rows.Close()))
		}
		// Hidden and not dropped: the import that made it was undone.
		if there == t.dropped() {
			continue
		}
		if t.took != nil {
			t.took.index(st)
		}
		out = append(out, t)
	}
	return out, errs.Database.Of(errors.Join(rows.Err(), rows.Close()))
}

// likeness is how much a set is a date's.
type likeness struct {
	group, set int
	// taken is how many of the date's problems the set took.
	taken int
	// there is false for a set the student removed.
	there, sameDate bool
	// besides is how much else the set took.
	besides int
}

// over says whether a is the better match: by the problems in common first,
// since a schedule pushed back puts a homework on the next one's old date.
func (a likeness) over(b likeness) bool {
	switch {
	case a.taken != b.taken:
		return a.taken > b.taken
	case a.there != b.there:
		return a.there
	case a.sameDate != b.sameDate:
		return a.sameDate
	}
	return a.besides < b.besides
}

// match is each date's set, nil for a date that is none's yet, and no set
// twice. A set is a date's when half of either's problems are the other's,
// the best match taken first; a date left over is that of a set left over
// that the sheet gave it, its problems replaced.
func match(groups []AssignmentGroup, sets []sheetSet, st probnum.Style) []*sheetSet {
	var byProblems, byDate []likeness
	for gi := range groups {
		g := &groups[gi]
		work := g.homework(st)
		for si := range sets {
			t := &sets[si]
			l := likeness{group: gi, set: si, there: !t.dropped()}
			due, size := t.due, 0
			if t.took != nil {
				due, size = t.took.Due, len(t.took.Items)
			}
			found := map[*acceptedItem]bool{}
			for _, it := range work {
				if had := t.took.item(it.key); had != nil {
					found[had] = true
				}
			}
			l.taken, l.besides = len(found), size-len(found)
			l.sameDate = g.Due != "" && g.Due == due
			if l.taken > 0 && 2*l.taken >= min(len(work), size) {
				byProblems = append(byProblems, l)
			}
			if l.sameDate && (l.there || l.taken > 0) {
				byDate = append(byDate, l)
			}
		}
	}
	out := make([]*sheetSet, len(groups))
	used := make([]bool, len(sets))
	for _, ls := range [][]likeness{byProblems, byDate} {
		slices.SortStableFunc(ls, func(a, b likeness) int {
			switch {
			case a.over(b):
				return -1
			case b.over(a):
				return 1
			}
			return 0
		})
		for _, l := range ls {
			if out[l.group] == nil && !used[l.set] {
				out[l.group], used[l.set] = &sets[l.set], true
			}
		}
	}
	return out
}

// groupOf is the read's group an imported one is from: the one it names, or
// the only one it can be; -1 when that can't be told.
func groupOf(a Assignment, g ImportGroup) (int, error) {
	if g.Group != nil {
		if *g.Group < 0 || *g.Group >= len(a.Groups) {
			return -1, errs.InvalidJSON.Wrap(fmt.Errorf("read.import: no group %d", *g.Group))
		}
		return *g.Group, nil
	}
	if len(a.Groups) == 1 {
		return 0, nil
	}
	one := -1
	for i := range a.Groups {
		if g.Due != "" && a.Groups[i].Due == g.Due {
			if one >= 0 {
				return -1, nil // two dates alike: neither can be told
			}
			one = i
		}
	}
	return one, nil
}

// accept keeps what the set has taken from its sheet, once an import has
// been applied: every problem of the group the set now has, with the notes
// the sheet gives unless the student left a change of them for later, and
// the date once the set has it. What was not taken stays as it was, so it is
// offered again. A new set takes over what a removed one it stands for had
// (removed; nil for none), so that is not offered to it.
func accept(ctx context.Context, tx *sql.Tx, setID, sheetID string, g *AssignmentGroup, removed *accepted, st probnum.Style) error {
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
	if was == nil {
		was = removed
	} else {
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
	keep := func(it *acceptedItem) {
		if !kept[it] {
			kept[it] = true
			now.Items = append(now.Items, *it)
		}
	}
	listed := map[*acceptedItem]bool{}
	for i := range g.Rows {
		for _, it := range g.Rows[i].items(st) {
			q, had := has.question(it.key), was.item(it.key)
			listed[had] = true
			switch {
			case q != nil && (had == nil || !it.Find || slices.Equal(q.notes, it.Notes)):
				it.QuestionID = q.id
				now.Items = append(now.Items, it)
			case had != nil:
				keep(had)
			}
		}
	}
	// What the sheet no longer lists and the set still has: gone from the
	// sheet, and offered again until the student removes it.
	for i := range has.qs {
		if it := was.question(&has.qs[i]); it != nil && !listed[it] {
			keep(it)
		}
	}
	b, err := json.Marshal(now)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE sets SET accepted = ? WHERE id = ?`, string(b), setID)
	return errs.Database.Of(err)
}
