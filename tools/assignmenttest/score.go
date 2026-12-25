package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// score compares a reading with what the document says: a line per due
// date, and one for any date read that the document doesn't give.
func score(d doc, a assignment) (good int, lines []string) {
	byDue := map[string][]group{}
	for _, g := range a.Groups {
		byDue[g.Due] = append(byDue[g.Due], g)
	}
	for _, w := range d.Want {
		gs := byDue[w.Due]
		delete(byDue, w.Due)
		if len(gs) == 0 {
			lines = append(lines, fmt.Sprintf("MISS   %s  not read as a due date", w.Due))
			continue
		}
		labels := map[string]bool{}
		notes := map[string]string{}
		own := 0
		var unread []string
		for _, g := range gs {
			for _, rw := range g.Rows {
				switch rw.Kind {
				case "textbook":
					if rw.Unread {
						unread = append(unread, rw.Text)
					}
					for _, l := range rw.Labels {
						labels[l] = true
						notes[l] += " " + strings.Join(rw.Notes, "; ")
					}
				case "own":
					own++
				}
			}
		}
		var faults []string
		var missing, extra []string
		for _, l := range w.Labels {
			if !labels[l] {
				missing = append(missing, l)
			}
		}
		for l := range labels {
			if !slices.Contains(w.Labels, l) {
				extra = append(extra, l)
			}
		}
		sort.Strings(extra)
		if len(missing) > 0 {
			faults = append(faults, "missing "+strings.Join(missing, ", "))
		}
		if len(extra) > 0 {
			faults = append(faults, "extra "+strings.Join(extra, ", "))
		}
		for l, phrase := range w.Notes {
			// Math may come back as LaTeX: "in terms of $q$" says "terms of q".
			said := strings.NewReplacer("$", "", "\\", "").Replace(strings.ToLower(notes[l]))
			if labels[l] && !strings.Contains(said, strings.ToLower(phrase)) {
				faults = append(faults, fmt.Sprintf("%s's notes lack %q (%q)", l, phrase, strings.TrimSpace(notes[l])))
			}
		}
		if own != w.Own {
			faults = append(faults, fmt.Sprintf("%d written-out problems, want %d", own, w.Own))
		}
		for _, u := range unread {
			faults = append(faults, fmt.Sprintf("unreadable line %q", clip(u, 60)))
		}
		if len(faults) == 0 {
			good++
			lines = append(lines, fmt.Sprintf("ok     %s  %d problems%s", w.Due, len(w.Labels), ownNote(w.Own)))
		} else {
			lines = append(lines, fmt.Sprintf("WRONG  %s  %s", w.Due, strings.Join(faults, "; ")))
		}
	}
	var rest []string
	for due, gs := range byDue {
		if slices.Contains(d.Maybe, due) {
			continue
		}
		n := 0
		for _, g := range gs {
			n += g.work()
		}
		if n > 0 {
			rest = append(rest, fmt.Sprintf("EXTRA  %s  %d lines of homework on a date the document doesn't give", orNone(due), n))
		}
	}
	sort.Strings(rest)
	return good, append(lines, rest...)
}

// work is how many of a date's lines are homework.
func (g group) work() int {
	n := 0
	for _, r := range g.Rows {
		if r.Kind != "other" {
			n++
		}
	}
	return n
}

// work is how many lines of homework were read in all.
func (a assignment) work() int {
	n := 0
	for _, g := range a.Groups {
		n += g.work()
	}
	return n
}

func ownNote(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(", %d written out", n)
}

func orNone(due string) string {
	if due == "" {
		return "(no date)"
	}
	return due
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
