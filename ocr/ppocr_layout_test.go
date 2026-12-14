// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"slices"
	"testing"
)

func TestOrderOf(t *testing.T) {
	// 2 → 0 → 1 as direct successors
	succ := func(i, j int) float64 {
		if (i == 2 && j == 0) || (i == 0 && j == 1) {
			return 3
		}
		return -3
	}
	before := func(i, j int) float64 {
		rank := []int{1, 2, 0}
		if rank[i] < rank[j] {
			return 4
		}
		return -4
	}
	if got := orderOf(3, succ, before); !slices.Equal(got, []int{1, 2, 0}) {
		t.Errorf("chain: %v", got)
	}
	// a cycle 0 → 1 → 0 is broken at its weaker edge (1 → 0)
	succ = func(i, j int) float64 {
		switch {
		case i == 0 && j == 1:
			return 5
		case i == 1 && j == 0:
			return 1
		}
		return -1
	}
	if got := orderOf(2, succ, func(i, j int) float64 { return 0 }); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("cycle: %v", got)
	}
	// no edges: separate parts ordered by how likely the others come before them
	before = func(i, j int) float64 {
		if i == 1 {
			return 5 // 1 comes before everything
		}
		return -5
	}
	if got := orderOf(2, func(i, j int) float64 { return -1 }, before); !slices.Equal(got, []int{1, 0}) {
		t.Errorf("parts: %v", got)
	}
}

func TestLayoutNMS(t *testing.T) {
	boxes := []layoutBox{
		{label: "text", p: 0.9, box: [4]float64{0, 0, 100, 100}},
		{label: "text", p: 0.6, box: [4]float64{5, 5, 100, 100}},    // same class, IoU 0.9: dropped
		{label: "table", p: 0.7, box: [4]float64{10, 10, 100, 100}}, // other class, IoU 0.81: kept
	}
	got := layoutNMS(boxes)
	if len(got) != 2 || got[0].p != 0.9 || got[1].label != "table" {
		t.Errorf("%+v", got)
	}
}

func TestStructuredReadsColumnsOneAfterTheOther(t *testing.T) {
	w := func(s string, x, y int) part {
		b := Box{x, y, 80, 20}
		return part{box: b, words: []Word{{W: s, BBox: b}}}
	}
	// two columns side by side: without structure each row is read across
	parts := []part{w("a1", 0, 0), w("b1", 200, 0), w("a2", 0, 30), w("b2", 200, 30), w("foot", 0, 300)}
	if got := joinRows(parts); got[0].Text != "a1 b1" {
		t.Fatalf("without structure: %q", got[0].Text)
	}
	boxes := []layoutBox{
		{label: "text", p: 0.9, box: [4]float64{0, 0, 90, 55}, rank: 0},
		{label: "text", p: 0.8, box: [4]float64{195, 0, 290, 55}, rank: 1},
		{label: "image", p: 0.9, box: [4]float64{0, 100, 290, 250}, rank: 2},
		{label: "number", p: 0.7, box: [4]float64{0, 295, 90, 325}, rank: 3},
		{label: "text", p: 0.3, box: [4]float64{0, 400, 90, 420}, rank: 4}, // unsure: holds nothing
	}
	lines, regions := structured(parts, boxes, 330, regionThreshold)
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	if !slices.Equal(texts, []string{"a1", "a2", "b1", "b2", "foot"}) {
		t.Errorf("lines %q", texts)
	}
	if lines[1].Para != lines[0].Para || lines[2].Para == lines[1].Para {
		t.Errorf("paragraphs %d %d %d", lines[0].Para, lines[1].Para, lines[2].Para)
	}
	kinds := []string{"text", "text", "figure", "footer", "text"}
	orders := []int{1, 2, 0, 0, 3}
	for i, r := range regions {
		if r.Kind != kinds[i] || r.Order != orders[i] || r.By != LayoutBy || r.P == nil {
			t.Errorf("region %d: %+v", i, r)
		}
	}
	if !slices.Equal(regions[0].Lines, []int{0, 1}) || !slices.Equal(regions[1].Lines, []int{2, 3}) ||
		!slices.Equal(regions[3].Lines, []int{4}) || regions[2].Lines != nil {
		t.Errorf("region lines %v %v %v %v", regions[0].Lines, regions[1].Lines, regions[2].Lines, regions[3].Lines)
	}
}

func TestGridOf(t *testing.T) {
	td := func(x0, y0, x1, y1 float64) slanetToken {
		return slanetToken{text: "<td></td>", p: 1, box: [4]float64{x0, y0, x1, y1}}
	}
	tok := func(s string) slanetToken { return slanetToken{text: s, p: 0.5} }
	// a head row whose first cell spans two rows, then a body row of one cell
	tokens := []slanetToken{tok("<thead>"), tok("<tr>"),
		{text: "<td", p: 1, box: [4]float64{0, 0, 10, 20}}, tok(` rowspan="2"`), tok(">"), tok("</td>"),
		td(10, 0, 20, 10), td(20, 0, 30, 10), tok("</tr>"), tok("</thead>"),
		tok("<tbody>"), tok("<tr>"), td(10, 10, 30, 20), tok("</tr>"), tok("</tbody>")}
	g := gridOf(tokens)
	if g == nil || g.rows != 2 || g.cols != 3 || g.headRows != 1 || len(g.cells) != 4 {
		t.Fatalf("%+v", g)
	}
	if c := g.cells[0]; c.rowSpan != 2 || c.col != 0 {
		t.Errorf("spanning cell %+v", c)
	}
	if c := g.cells[3]; c.row != 1 || c.col != 1 {
		t.Errorf("cell after the span %+v", c)
	}

	lines := []Line{{Words: []Word{{W: "Nr.", BBox: Box{1, 1, 5, 5}}, {W: "Name", BBox: Box{11, 1, 5, 5}}}},
		{Words: []Word{{W: "Zinn", BBox: Box{12, 12, 5, 5}}, {W: "teller", BBox: Box{19, 12, 5, 5}}}}}
	tab := fillTable(g, 0, Region{Kind: "table", Lines: []int{0, 1}}, lines)
	if tab.Cells[0].Text != "Nr." || tab.Cells[1].Text != "Name" || tab.Cells[2].Text != "" || tab.Cells[3].Text != "Zinn teller" ||
		!slices.Equal(tab.Cells[3].Words, [][2]int{{1, 0}, {1, 1}}) || tab.Cells[0].RowSpan != 2 || tab.By != TableBy {
		t.Errorf("%+v", tab.Cells)
	}
}

func TestCheckStructure(t *testing.T) {
	p1 := 0.5
	good := Result{Format: Format, Engine: "x", Pages: []Page{{Width: 10, Height: 10,
		Lines:   []Line{{Text: "a", Words: []Word{{W: "a"}}}},
		Regions: []Region{{Kind: "table", BBox: Box{0, 0, 5, 5}, Order: 1, Lines: []int{0}, P: &p1}},
		Tables:  []Table{{Region: 0, Rows: 1, Cols: 2, Cells: []Cell{{Row: 0, Col: 1, Text: "a", Words: [][2]int{{0, 0}}}}}}}}}
	if err := good.Check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(p *Page){
		"kind":      func(p *Page) { p.Regions[0].Kind = "picture" },
		"line":      func(p *Page) { p.Regions[0].Lines = []int{1} },
		"region":    func(p *Page) { p.Tables[0].Region = 1 },
		"cell":      func(p *Page) { p.Tables[0].Cells[0].Col = 2 },
		"span":      func(p *Page) { p.Tables[0].Cells[0].ColSpan = 2 },
		"word":      func(p *Page) { p.Tables[0].Cells[0].Words = [][2]int{{0, 1}} },
		"empty":     func(p *Page) { p.Tables[0].Rows = 0 },
		"p of cell": func(p *Page) { x := 2.0; p.Tables[0].Cells[0].P = &x },
	} {
		bad := good
		pg := good.Pages[0]
		pg.Regions = slices.Clone(pg.Regions)
		pg.Tables = []Table{pg.Tables[0]}
		pg.Tables[0].Cells = slices.Clone(pg.Tables[0].Cells)
		change(&pg)
		bad.Pages = []Page{pg}
		if bad.Check() == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSplitRows(t *testing.T) {
	word := func(s string, x, y int) Word { return Word{W: s, BBox: Box{x, y, 20, 10}} }
	lines := []Line{
		{BBox: Box{0, 0, 100, 10}, Words: []Word{word("Month", 0, 0), word("Total", 50, 0)}},
		{BBox: Box{0, 20, 100, 10}, Words: []Word{word("January", 0, 20), word("7", 50, 20)}},
		{BBox: Box{0, 40, 100, 10}, Words: []Word{word("February", 0, 40), word("8", 50, 40)}},
		{BBox: Box{0, 60, 100, 10}, Words: []Word{word("Note", 0, 60), word("wrapped", 50, 60)}},
		{BBox: Box{0, 70, 100, 10}, Words: []Word{word("text", 50, 70)}},
	}
	tab := Table{Rows: 3, Cols: 2, Cells: []Cell{
		{Row: 0, Col: 0, Words: [][2]int{{0, 0}}}, {Row: 0, Col: 1, Words: [][2]int{{0, 1}}},
		// SLANet took the two months for one row
		{Row: 1, Col: 0, BBox: Box{0, 18, 45, 35}, Words: [][2]int{{1, 0}, {2, 0}}}, {Row: 1, Col: 1, Words: [][2]int{{1, 1}, {2, 1}}},
		// one wrapped cell beside a cell of one line: stays
		{Row: 2, Col: 0, Words: [][2]int{{3, 0}}}, {Row: 2, Col: 1, Words: [][2]int{{3, 1}, {4, 0}}},
	}}
	splitRows(&tab, lines)
	if tab.Rows != 4 || len(tab.Cells) != 8 {
		t.Fatalf("%d rows, %+v", tab.Rows, tab.Cells)
	}
	want := []struct{ row, col, line int }{{0, 0, 0}, {0, 1, 0}, {1, 0, 1}, {1, 1, 1}, {2, 0, 2}, {2, 1, 2}, {3, 0, 3}, {3, 1, 3}}
	for i, w := range want {
		c := tab.Cells[i]
		if c.Row != w.row || c.Col != w.col || c.Words[0][0] != w.line {
			t.Errorf("cell %d: %+v, want %+v", i, c, w)
		}
	}
	if b := tab.Cells[4].BBox; b != (Box{0, 40, 45, 10}) {
		t.Errorf("box of a split cell %v", b)
	}
	if len(tab.Cells[7].Words) != 2 {
		t.Errorf("wrapped cell split: %+v", tab.Cells[7])
	}
}
