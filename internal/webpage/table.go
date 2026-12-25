package webpage

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A table reads out a row a line, each cell with its column's header:
// "Date: Nov 3 | Homework: 2.1 #4". A cell spanning rows is in each of them,
// so a due date given once for a week is on every line of the week
// (ideas/material-sources-grill.md, D11).

// The caps on a table: past them a page is broken, or means harm. More
// columns than maxColumns is refused; a cell spans at most maxSpan of them,
// and headers are at most maxHeads rows deep.
const (
	maxSpan    = 100
	maxColumns = 200
	maxHeads   = 5
)

// cell is one cell of a table, in one or more columns and rows.
type cell struct {
	text   string
	header bool
	// bold says all its text is: how old pages mark a header.
	bold bool
	// cols is how many columns it is in.
	cols int
	// left is how many more rows it goes on for; -1 to its section's end.
	left int
}

func (w *writer) table(t *html.Node) {
	if layout(t) {
		// Columns laid out with a table: each cell is a part of the page.
		w.children(t)
		return
	}
	g := &grid{w: w}
	for c := range t.ChildNodes() {
		switch c.DataAtom {
		case atom.Caption:
			w.node(c)
			w.flush()
		case atom.Thead, atom.Tbody, atom.Tfoot:
			// No cell spans out of its section.
			g.carried = nil
			for r := range c.ChildNodes() {
				if r.DataAtom == atom.Tr && !w.stopped() {
					g.row(r, c.DataAtom == atom.Thead)
				}
			}
		}
	}
	g.heads()
}

// layout says whether a table only places parts of the page: one holding
// another table, or, with no header cell, a heading.
func layout(t *html.Node) bool {
	headers, headings := false, false
	for d := range t.Descendants() {
		switch d.DataAtom {
		case atom.Table:
			return true
		case atom.Th:
			headers = true
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
			headings = true
		}
	}
	return headings && !headers
}

// grid reads a table's rows in order, keeping the headers they are under and
// the cells still spanning down.
type grid struct {
	w *writer
	// headers is each column's header; "" for one without.
	headers []string
	// pending are header rows not yet followed by a row of the table.
	pending [][]*cell
	// unheaded is set once the header rows turn out to be the table's rows,
	// every cell marked a header.
	unheaded bool
	carried  []*cell
	started  bool
}

func (g *grid) row(tr *html.Node, head bool) {
	slots, own := g.place(tr)
	if g.w.err != nil {
		return
	}
	distinct := distinctCells(slots)
	filled := 0
	for _, c := range distinct {
		if c.text != "" {
			filled++
		}
	}
	if filled == 0 {
		return
	}
	switch {
	case len(distinct) == 1 && len(own) == 1:
		// One cell across the table: a title, or "Fall break".
		g.heads()
		g.w.line(Line{Text: distinct[0].text})
	case len(own) > 0 && !g.unheaded && (head || headerRow(own, distinct, !g.started)):
		if g.pending = append(g.pending, slots); len(g.pending) > maxHeads {
			rows := g.pending
			g.pending, g.unheaded = nil, true
			for _, r := range rows {
				g.body(r)
			}
		}
	default:
		g.heads()
		g.body(slots)
	}
	if len(distinct) > 1 {
		g.started = true
	}
}

// headerRow says whether a row holds its columns' headers: only header
// cells, or, for a table's first row, only bold ones.
func headerRow(own, all []*cell, first bool) bool {
	th, bold := true, len(all) > 1
	for _, c := range own {
		th = th && c.header
	}
	for _, c := range all {
		bold = bold && (c.bold || c.text == "")
	}
	return th || (first && bold)
}

// heads takes the header rows read since the last row as the headers from
// here on, one row under another as one header ("Homework" over "Due" is
// "Homework Due"), and writes them as a line of their own.
func (g *grid) heads() {
	if len(g.pending) == 0 {
		return
	}
	g.headers = nil
	size := 0
	for ri, slots := range g.pending {
		for i, c := range slots {
			if i == len(g.headers) {
				g.headers = append(g.headers, "")
			}
			spansDown := ri > 0 && i < len(g.pending[ri-1]) && g.pending[ri-1][i] == c
			if c != nil && !spansDown {
				if size += len(c.text); !g.w.room(size) {
					return
				}
				g.headers[i] = strings.TrimSpace(g.headers[i] + " " + strings.TrimSuffix(c.text, ":"))
			}
		}
	}
	g.pending = nil
	named := slices.DeleteFunc(slices.Compact(slices.Clone(g.headers)), func(h string) bool { return h == "" })
	if len(named) > 0 {
		g.w.line(Line{Text: strings.Join(named, " | ")})
	}
}

// body writes a row, each cell under its header: one across several columns
// under all of theirs. A table without headers keeps its empty cells, so a
// column can still be told by its place.
func (g *grid) body(slots []*cell) {
	var parts []string
	size := 0
	for i := 0; i < len(slots); {
		c := slots[i]
		from := i
		for i++; i < len(slots) && c != nil && slots[i] == c; i++ {
			continue
		}
		var names []string
		for h := from; h < i && h < len(g.headers); h++ {
			if n := g.headers[h]; n != "" && !slices.Contains(names, n) {
				names = append(names, n)
				size += len(n)
			}
		}
		if c != nil {
			size += len(c.text)
		}
		if !g.w.room(size) {
			return
		}
		switch {
		case c == nil || c.text == "":
			if len(g.headers) == 0 {
				parts = append(parts, "")
			}
		case len(names) == 0:
			parts = append(parts, c.text)
		default:
			parts = append(parts, strings.Join(names, " / ")+": "+c.text)
		}
	}
	g.w.line(Line{Text: strings.TrimRight(strings.Join(parts, " | "), " |")})
}

// place puts a row's cells in their columns, around those spanning down from
// the rows above, and says which are its own.
func (g *grid) place(tr *html.Node) (slots, own []*cell) {
	for _, c := range g.carried {
		if c != nil && c.left == 0 {
			c = nil
		}
		slots = append(slots, c)
	}
	for _, c := range distinctCells(slots) {
		if c.left > 0 {
			c.left--
		}
	}
	col := 0
	for n := range tr.ChildNodes() {
		if n.DataAtom != atom.Td && n.DataAtom != atom.Th {
			continue
		}
		for col < len(slots) && slots[col] != nil {
			col++
		}
		if g.w.stopped() {
			return nil, nil
		}
		if col == maxColumns {
			g.w.err = tooMany(maxColumns, "columns in a table")
			return nil, nil
		}
		c := g.w.cell(n, maxColumns-col)
		own = append(own, c)
		for range c.cols {
			if col < len(slots) {
				if slots[col] != nil {
					break // it would run over a cell from above
				}
				slots[col] = c
			} else {
				slots = append(slots, c)
			}
			col++
		}
	}
	g.carried = slots
	return slots, own
}

// distinctCells is the cells of a row, each once.
func distinctCells(slots []*cell) []*cell {
	var out []*cell
	for i, c := range slots {
		if c != nil && (i == 0 || slots[i-1] != c) {
			out = append(out, c)
		}
	}
	return out
}

// cell reads one cell, in at most room columns: its lines on one, split by
// "; " where one doesn't end its own sentence.
func (w *writer) cell(n *html.Node, room int) *cell {
	in := &writer{ctx: w.ctx, page: w.page}
	in.children(n)
	in.flush()
	w.err = in.err
	var text strings.Builder
	for i, l := range in.lines {
		if i > 0 {
			if strings.ContainsRune(".,;:!?", rune(text.String()[text.Len()-1])) {
				text.WriteString(" ")
			} else {
				text.WriteString("; ")
			}
		}
		text.WriteString(strings.TrimPrefix(l.Text, "- "))
	}
	c := &cell{text: text.String(), header: n.DataAtom == atom.Th, bold: bold(n), cols: 1}
	if v, ok := attr(n, "colspan"); ok {
		c.cols = max(1, min(number(v, 1), maxSpan, room))
	}
	if v, ok := attr(n, "rowspan"); ok {
		// 0 is to the end of the section.
		c.left = max(number(v, 1), 0) - 1
	}
	return c
}

// bold says whether all of a cell's text is.
func bold(n *html.Node) bool {
	some := false
	for d := range n.Descendants() {
		if d.Type != html.TextNode || strings.TrimSpace(d.Data) == "" {
			continue
		}
		some = true
		in := false
		for p := d.Parent; p != nil && p != n; p = p.Parent {
			in = in || p.DataAtom == atom.B
		}
		if !in {
			return false
		}
	}
	return some
}
