// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"cmp"
	"slices"
	"strings"
)

// Layout is the structure of one page: how it is turned, its regions in reading order, its sections
// (Label: value) and tables. The test set's ground truth (testdata/ocr/<name>.layout.json, schema
// testdata/ocr/layout.schema.json) is a Layout, and so is what a reader made of a page (LayoutOf for
// an engine's lines, Moliri's import heuristics for theirs), so ScoreLayout can compare the two.
// Boxes are in pixels of the image as delivered. A part that is nil was not marked (ground truth)
// or not made (reading) and is not scored.
type Layout struct {
	// Orientation is how far the page's content is turned clockwise in the image (0, 90, 180, 270):
	// turning the image that far counter-clockwise makes it upright.
	Orientation int             `json:"orientation"`
	Regions     []LayoutRegion  `json:"regions,omitempty"`
	Sections    []LayoutSection `json:"sections,omitempty"`
	Tables      []LayoutTable   `json:"tables,omitempty"`
	// Reading is the page's text in the order it was read, as boxes (lines, sections); without it
	// the ordered regions count. Only a reading has it, not the ground truth.
	Reading []Box `json:"reading,omitempty"`
}

// LayoutRegion is a block of the page: text, title, table, figure, header or footer.
type LayoutRegion struct {
	Kind string `json:"kind"`
	BBox Box    `json:"bbox"`
	// Order is the region's place in reading order, from 1; 0 = outside it (a figure, a page
	// number).
	Order int    `json:"order,omitempty"`
	Text  string `json:"text,omitempty"` // for people reading the file; not scored
}

// LayoutSection is a unit of meaning that gets a field in Moliri's import: a "Label: value" entry
// of a card or form (Label without the colon), or a paragraph, title or line of its own (no
// Label).
type LayoutSection struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value"`
	BBox  Box    `json:"bbox,omitzero"`
}

// LayoutTable is a table with its cells; Rows and Cols count the grid, HeaderRows the rows of column
// names at its top.
type LayoutTable struct {
	BBox       Box          `json:"bbox,omitzero"`
	Rows       int          `json:"rows"`
	Cols       int          `json:"cols"`
	HeaderRows int          `json:"header_rows,omitempty"`
	Cells      []LayoutCell `json:"cells"`
}

// LayoutCell is one cell of a table, from row 0 and column 0 at the top left.
type LayoutCell struct {
	Row     int    `json:"row"`
	Col     int    `json:"col"`
	RowSpan int    `json:"rowspan,omitempty"`
	ColSpan int    `json:"colspan,omitempty"`
	BBox    Box    `json:"bbox,omitzero"`
	Text    string `json:"text"`
}

// LayoutScore compares a reading's layout with the ground truth. Every score is 0–1; nil = the
// ground truth has nothing to compare (no regions marked, only one region in reading order …).
type LayoutScore struct {
	Orientation  *float64 `json:"orientation,omitempty"`   // 1 = turned right, 0 = wrong
	Regions      *float64 `json:"regions,omitempty"`       // region IoU
	ReadingOrder *float64 `json:"reading_order,omitempty"` // share of pairs read in the right order
	Sections     *float64 `json:"sections,omitempty"`      // section F1
	TableCells   *float64 `json:"table_cells,omitempty"`   // table-cell F1
}

// Threshold of the layout scores, the same in Moliri's port (scoreLayout.js).
const (
	// MatchCharErrors is the share of character errors up to which two texts (a section's value, a
	// cell) count as the same.
	MatchCharErrors = 0.2
)

// LayoutOf is the layout an engine's page gives by itself: its regions (Page.Regions) when it found
// any, else a text region per paragraph (Para) in the order the lines come; its tables
// (Page.Tables); the lines as the reading; the page's orientation is how far the engine turned it
// (Page.Rotation). Sections are left out: engines do not make them.
func LayoutOf(p Page) Layout {
	l := Layout{Orientation: p.Rotation, Regions: []LayoutRegion{}, Reading: []Box{}}
	for _, t := range p.Tables {
		lt := LayoutTable{BBox: t.BBox, Rows: t.Rows, Cols: t.Cols, HeaderRows: t.HeaderRows, Cells: []LayoutCell{}}
		for _, c := range t.Cells {
			lt.Cells = append(lt.Cells, LayoutCell{Row: c.Row, Col: c.Col, RowSpan: c.RowSpan, ColSpan: c.ColSpan, BBox: c.BBox, Text: c.Text})
		}
		l.Tables = append(l.Tables, lt)
	}
	if len(p.Regions) > 0 {
		for _, line := range p.Lines {
			if line.BBox != (Box{}) {
				l.Reading = append(l.Reading, line.BBox)
			}
		}
		for _, r := range p.Regions {
			l.Regions = append(l.Regions, LayoutRegion{Kind: r.Kind, BBox: r.BBox, Order: r.Order})
		}
		return l
	}
	at := map[int]int{}
	for _, line := range p.Lines {
		if line.BBox == (Box{}) {
			continue
		}
		l.Reading = append(l.Reading, line.BBox)
		i, ok := at[line.Para]
		if !ok {
			i = len(l.Regions)
			at[line.Para] = i
			l.Regions = append(l.Regions, LayoutRegion{Kind: "text", BBox: line.BBox, Order: i + 1})
			continue
		}
		l.Regions[i].BBox = unionBox(l.Regions[i].BBox, line.BBox)
	}
	return l
}

// ScoreLayout scores a reading's layout (got) against the ground truth (gt):
//
//   - orientation: 1 when got turns the page as gt says, else 0;
//   - regions: the regions are paired one to one, the best overlap first; the score is the sum of
//     the pairs' IoU over the larger of the two numbers of regions, so missing, extra and split
//     regions all cost (kinds are not compared);
//   - reading order: each box of got's reading (else its ordered regions) goes to the ordered region
//     of gt holding most of it; of all pairs of boxes in different regions, the share read in the
//     order of gt's regions;
//   - sections: paired one to one where the labels are the same (case, colon and spacing aside)
//     and the values differ by at most MatchCharErrors, closest first; F1 of the pairs;
//   - table cells: tables are paired by IoU of their boxes (in order when one lacks a box); a cell
//     of a paired table counts when got has a cell in the same row and column whose text differs by
//     at most MatchCharErrors; F1 over all cells of all tables.
func ScoreLayout(gt, got Layout) LayoutScore {
	var s LayoutScore
	s.Orientation = ptr(boolScore(gt.Orientation == got.Orientation))
	if gt.Regions != nil {
		s.Regions = scoreRegions(gt.Regions, got.Regions)
		s.ReadingOrder = scoreReadingOrder(gt.Regions, got)
	}
	if gt.Sections != nil {
		s.Sections = ptr(scoreSections(gt.Sections, got.Sections))
	}
	if gt.Tables != nil {
		s.TableCells = ptr(scoreTables(gt.Tables, got.Tables))
	}
	return s
}

func scoreRegions(gt, got []LayoutRegion) *float64 {
	n := max(len(gt), len(got))
	if n == 0 {
		return nil
	}
	sum := 0.0
	for _, p := range pairBoxes(boxesOf(gt), boxesOf(got), 0) {
		sum += p.iou
	}
	return ptr(sum / float64(n))
}

func boxesOf(rs []LayoutRegion) []Box {
	out := make([]Box, len(rs))
	for i, r := range rs {
		out[i] = r.BBox
	}
	return out
}

func scoreReadingOrder(gt []LayoutRegion, got Layout) *float64 {
	var ordered []LayoutRegion
	for _, r := range gt {
		if r.Order > 0 {
			ordered = append(ordered, r)
		}
	}
	if len(ordered) < 2 {
		return nil
	}
	read := got.Reading
	if read == nil {
		var rs []LayoutRegion
		for _, r := range got.Regions {
			if r.Order > 0 {
				rs = append(rs, r)
			}
		}
		slices.SortStableFunc(rs, func(a, b LayoutRegion) int { return cmp.Compare(a.Order, b.Order) })
		read = boxesOf(rs)
	}
	// the order of gt's region holding most of each box; -1 = none
	at := make([]int, len(read))
	for i, b := range read {
		at[i] = -1
		best := 0
		for _, r := range ordered {
			if a := intersection(b, r.BBox); a > best {
				best, at[i] = a, r.Order
			}
		}
	}
	pairs, right := 0, 0
	for i := range read {
		for j := i + 1; j < len(read); j++ {
			if at[i] < 0 || at[j] < 0 || at[i] == at[j] {
				continue
			}
			pairs++
			if at[i] < at[j] {
				right++
			}
		}
	}
	if pairs == 0 {
		// everything read went into one region (or none): the order is not known to be right
		return ptr(0)
	}
	return ptr(float64(right) / float64(pairs))
}

func scoreSections(gt, got []LayoutSection) float64 {
	type pair struct {
		i, j int
		cer  float64
	}
	var pairs []pair
	for i, a := range gt {
		for j, b := range got {
			if labelNorm(a.Label) != labelNorm(b.Label) {
				continue
			}
			if c := textErrors(a.Value, b.Value); c <= MatchCharErrors {
				pairs = append(pairs, pair{i, j, c})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int { return cmp.Compare(a.cer, b.cer) })
	usedA, usedB := map[int]bool{}, map[int]bool{}
	matched := 0
	for _, p := range pairs {
		if usedA[p.i] || usedB[p.j] {
			continue
		}
		usedA[p.i], usedB[p.j] = true, true
		matched++
	}
	return f1(matched, len(gt), len(got))
}

func scoreTables(gt, got []LayoutTable) float64 {
	nGT, nGot := 0, 0
	for _, t := range gt {
		nGT += len(t.Cells)
	}
	for _, t := range got {
		nGot += len(t.Cells)
	}
	matched := 0
	for _, p := range pairTables(gt, got) {
		matched += matchCells(gt[p.a].Cells, got[p.b].Cells)
	}
	return f1(matched, nGT, nGot)
}

// pairTables pairs tables by the IoU of their boxes; when a table has no box, by their order.
func pairTables(gt, got []LayoutTable) []boxPair {
	boxed := true
	for _, t := range append(slices.Clone(gt), got...) {
		boxed = boxed && t.BBox != (Box{})
	}
	if !boxed {
		var out []boxPair
		for i := range min(len(gt), len(got)) {
			out = append(out, boxPair{a: i, b: i})
		}
		return out
	}
	a, b := make([]Box, len(gt)), make([]Box, len(got))
	for i, t := range gt {
		a[i] = t.BBox
	}
	for i, t := range got {
		b[i] = t.BBox
	}
	return pairBoxes(a, b, 1e-9)
}

func matchCells(gt, got []LayoutCell) int {
	at := map[[2]int][]int{}
	for j, c := range got {
		k := [2]int{c.Row, c.Col}
		at[k] = append(at[k], j)
	}
	used := map[int]bool{}
	n := 0
	for _, c := range gt {
		for _, j := range at[[2]int{c.Row, c.Col}] {
			if !used[j] && textErrors(c.Text, got[j].Text) <= MatchCharErrors {
				used[j] = true
				n++
				break
			}
		}
	}
	return n
}

type boxPair struct {
	a, b int
	iou  float64
}

// pairBoxes pairs boxes of a and b one to one, the largest IoU first, keeping pairs above minIoU.
func pairBoxes(a, b []Box, minIoU float64) []boxPair {
	var all []boxPair
	for i, x := range a {
		for j, y := range b {
			if v := iou(x, y); v > minIoU {
				all = append(all, boxPair{i, j, v})
			}
		}
	}
	slices.SortStableFunc(all, func(p, q boxPair) int { return cmp.Compare(q.iou, p.iou) })
	usedA, usedB := map[int]bool{}, map[int]bool{}
	var out []boxPair
	for _, p := range all {
		if usedA[p.a] || usedB[p.b] {
			continue
		}
		usedA[p.a], usedB[p.b] = true, true
		out = append(out, p)
	}
	return out
}

func iou(a, b Box) float64 {
	in := intersection(a, b)
	if in == 0 {
		return 0
	}
	return float64(in) / float64(a[2]*a[3]+b[2]*b[3]-in)
}

func intersection(a, b Box) int {
	w := min(a[0]+a[2], b[0]+b[2]) - max(a[0], b[0])
	h := min(a[1]+a[3], b[1]+b[3]) - max(a[1], b[1])
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

func unionBox(a, b Box) Box {
	x0, y0 := min(a[0], b[0]), min(a[1], b[1])
	x1, y1 := max(a[0]+a[2], b[0]+b[2]), max(a[1]+a[3], b[1]+b[3])
	return Box{x0, y0, x1 - x0, y1 - y0}
}

// textErrors is the share of character errors of b against a, as Score counts them; two empty
// texts are the same.
func textErrors(a, b string) float64 {
	x, y := []rune(scoreNorm(a)), []rune(scoreNorm(b))
	if len(x) == 0 {
		if len(y) == 0 {
			return 0
		}
		return 1
	}
	return float64(editDistance(x, y)) / float64(len(x))
}

// labelNorm makes labels comparable: case, a trailing colon or full stop and spacing aside.
func labelNorm(s string) string {
	s = strings.ToLower(scoreNorm(s))
	return strings.TrimSpace(strings.TrimRight(s, ":：. "))
}

func f1(matched, nGT, nGot int) float64 {
	if nGT == 0 && nGot == 0 {
		return 1
	}
	if matched == 0 {
		return 0
	}
	p, r := float64(matched)/float64(nGot), float64(matched)/float64(nGT)
	return 2 * p * r / (p + r)
}

func boolScore(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func ptr(f float64) *float64 { return &f }
