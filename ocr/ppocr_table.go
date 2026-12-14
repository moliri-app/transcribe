// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Tables: SLANet_plus reads the image of a table region as a sequence of HTML tokens (<tr>, <td,
// colspan="2" …) and gives a box for every cell; the grid comes from the tokens, the text of a cell
// from the words whose middle lies in its box.

// slanetTokens are SLANet_plus's classes: its character_dict (inference.yml) with "<td>" replaced
// by "<td></td>" at the end (merge_no_span_structure), between the start and the end token.
var slanetTokens = func() []string {
	t := []string{"sos", "<thead>", "</thead>", "<tbody>", "</tbody>", "<tr>", "</tr>", "<td", ">", "</td>"}
	for n := 2; n <= 20; n++ {
		t = append(t, fmt.Sprintf(` colspan="%d"`, n))
	}
	for n := 2; n <= 20; n++ {
		t = append(t, fmt.Sprintf(` rowspan="%d"`, n))
	}
	return append(t, "<td></td>", "eos")
}()

// slanetSide is the square SLANet_plus reads a table in: the table scaled so its longer side fits,
// the rest padded.
const slanetSide = 488

// tableCell is a cell SLANet found, before the words are put in.
type tableCell struct {
	row, col, rowSpan, colSpan int
	box                        [4]float64 // x0, y0, x1, y1 in pixels of the page read
	p                          float64
}

// tableGrid is a table's structure: its cells, the size of its grid, the rows of its head, and how
// sure the model was of its tokens (their mean probability).
type tableGrid struct {
	cells      []tableCell
	rows, cols int
	headRows   int
	p          float64
}

// tableStructure reads the structure of the table in box (pixels of img), preprocessed as PaddleX
// does for SLANet_plus: blue, green, red normalised like ImageNet, the longer side scaled to 488,
// padded with zeros to 488×488.
func tableStructure(net Net, img *raster, box Box) (*tableGrid, error) {
	x0, y0 := max(box[0], 0), max(box[1], 0)
	x1, y1 := min(box[0]+box[2], img.w), min(box[1]+box[3], img.h)
	if x1-x0 < 8 || y1-y0 < 8 {
		return nil, nil
	}
	crop := img.crop(x0, y0, x1, y1)
	long := max(crop.w, crop.h)
	f := float64(slanetSide) / float64(long)
	w, h := max(int(math.Round(float64(crop.w)*f)), 1), max(int(math.Round(float64(crop.h)*f)), 1)
	small := crop.resize(w, h)
	in := make([]float32, 3*slanetSide*slanetSide)
	plane := slanetSide * slanetSide
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			for c := range 3 {
				in[c*plane+y*slanetSide+x] = (small.pix[i+c]/255 - imagenetMean[c]) / imagenetStd[c]
			}
		}
	}
	mn, ok := net.(MultiNet)
	if !ok {
		return nil, fmt.Errorf("the runtime cannot run the table model")
	}
	out, err := mn.RunAll([]Tensor{{Name: "x", Float: in, Shape: []int64{1, 3, slanetSide, slanetSide}}},
		[]string{"fetch_name_0", "fetch_name_1"})
	if err != nil {
		return nil, err
	}
	locs, probs := out[0], out[1]
	if len(locs.Shape) != 3 || locs.Shape[2] != 8 || len(probs.Shape) != 3 || int(probs.Shape[2]) != len(slanetTokens) ||
		locs.Shape[1] != probs.Shape[1] {
		return nil, fmt.Errorf("table model gave shapes %v %v", locs.Shape, probs.Shape)
	}
	steps, classes := int(probs.Shape[1]), len(slanetTokens)
	var tokens []slanetToken
	for s := range steps {
		row := probs.Float[s*classes : (s+1)*classes]
		best := 0
		for k := range row {
			if row[k] > row[best] {
				best = k
			}
		}
		t := slanetTokens[best]
		if s > 0 && t == "eos" {
			break
		}
		if t == "sos" || t == "eos" {
			continue
		}
		tk := slanetToken{text: t, p: float64(row[best])}
		if t == "<td" || t == "<td></td>" {
			l := locs.Float[s*8 : s*8+8]
			bx := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
			for k := 0; k < 4; k++ { // the box of the four corners, in pixels of the page
				px := float64(l[2*k])*float64(long) + float64(x0)
				py := float64(l[2*k+1])*float64(long) + float64(y0)
				bx = [4]float64{min(bx[0], px), min(bx[1], py), max(bx[2], px), max(bx[3], py)}
			}
			tk.box = bx
		}
		tokens = append(tokens, tk)
	}
	return gridOf(tokens), nil
}

// slanetToken is one token SLANet read, with its probability and, for a cell, its box in pixels of
// the page.
type slanetToken struct {
	text string
	p    float64
	box  [4]float64
}

// gridOf makes the grid of a table from its tokens: a row per <tr>, a cell per <td (with its spans)
// or <td></td>, each in the next column its row has free; nil when there are no cells.
func gridOf(tokens []slanetToken) *tableGrid {
	if len(tokens) == 0 {
		return nil
	}
	sum := 0.0
	for _, t := range tokens {
		sum += t.p
	}
	g := &tableGrid{p: sum / float64(len(tokens))}
	taken := map[[2]int]bool{}
	row, col, inHead := -1, 0, false
	var cur *tableCell
	for _, t := range tokens {
		switch {
		case t.text == "<thead>":
			inHead = true
		case t.text == "</thead>":
			inHead = false
		case t.text == "<tr>":
			if cur != nil {
				g.place(cur, &col, taken)
				cur = nil
			}
			row++
			col = 0
			if inHead {
				g.headRows = row + 1
			}
		case t.text == "<td" || t.text == "<td></td>":
			if row < 0 {
				row = 0
			}
			if cur != nil { // a cell whose ">" did not come
				g.place(cur, &col, taken)
			}
			g.cells = append(g.cells, tableCell{row: row, rowSpan: 1, colSpan: 1, box: t.box, p: t.p})
			cur = &g.cells[len(g.cells)-1]
			if t.text == "<td></td>" {
				g.place(cur, &col, taken)
				cur = nil
			}
		case strings.HasPrefix(t.text, " colspan="), strings.HasPrefix(t.text, " rowspan="):
			if cur != nil {
				var n int
				fmt.Sscanf(t.text[strings.Index(t.text, `"`)+1:], "%d", &n)
				if strings.HasPrefix(t.text, " colspan=") {
					cur.colSpan = n
				} else {
					cur.rowSpan = n
				}
			}
		case t.text == ">":
			if cur != nil {
				g.place(cur, &col, taken)
				cur = nil
			}
		}
	}
	if cur != nil {
		g.place(cur, &col, taken)
	}
	for _, c := range g.cells {
		g.rows = max(g.rows, c.row+c.rowSpan)
		g.cols = max(g.cols, c.col+c.colSpan)
	}
	if len(g.cells) == 0 {
		return nil
	}
	return g
}

// place puts a cell at the next free column of its row, after cells of rows above that reach down
// into it.
func (g *tableGrid) place(c *tableCell, col *int, taken map[[2]int]bool) {
	for taken[[2]int{c.row, *col}] {
		*col++
	}
	c.col = *col
	for r := c.row; r < c.row+c.rowSpan; r++ {
		for k := c.col; k < c.col+c.colSpan; k++ {
			taken[[2]int{r, k}] = true
		}
	}
	*col += c.colSpan
}

// crop cuts the rectangle x0…x1, y0…y1 out of the raster.
func (r *raster) crop(x0, y0, x1, y1 int) *raster {
	out := newRaster(x1-x0, y1-y0)
	for y := y0; y < y1; y++ {
		copy(out.pix[(y-y0)*out.w*3:(y-y0+1)*out.w*3], r.pix[(y*r.w+x0)*3:(y*r.w+x1)*3])
	}
	return out
}

// fillTable makes the result's table of a grid: every word of the region's lines goes into the
// cell whose box holds its middle (the smallest of several), else the cell it overlaps most; a
// cell's text is its words in reading order. Boxes are in pixels of the page read.
func fillTable(g *tableGrid, region int, r Region, lines []Line) Table {
	t := Table{BBox: r.BBox, Region: region, Rows: g.rows, Cols: g.cols, HeaderRows: g.headRows, By: TableBy}
	p := math.Round(g.p*1000) / 1000
	t.P = &p
	t.Cells = make([]Cell, len(g.cells))
	for i, c := range g.cells {
		cp := math.Round(c.p*1000) / 1000
		t.Cells[i] = Cell{Row: c.row, Col: c.col, P: &cp,
			BBox: boundingBox([]pt{{c.box[0], c.box[1]}, {c.box[2], c.box[3]}})}
		if c.rowSpan > 1 {
			t.Cells[i].RowSpan = c.rowSpan
		}
		if c.colSpan > 1 {
			t.Cells[i].ColSpan = c.colSpan
		}
	}
	for _, li := range r.Lines {
		for wi, w := range lines[li].Words {
			mx, my := float64(w.BBox[0])+float64(w.BBox[2])/2, float64(w.BBox[1])+float64(w.BBox[3])/2
			best, bestArea := -1, math.Inf(1)
			for i, c := range g.cells {
				if mx >= c.box[0] && mx <= c.box[2] && my >= c.box[1] && my <= c.box[3] {
					if a := (c.box[2] - c.box[0]) * (c.box[3] - c.box[1]); a < bestArea {
						best, bestArea = i, a
					}
				}
			}
			if best < 0 {
				wb := [4]float64{float64(w.BBox[0]), float64(w.BBox[1]), float64(w.BBox[0] + w.BBox[2]), float64(w.BBox[1] + w.BBox[3])}
				most := 0.0
				for i, c := range g.cells {
					if v := boxIoU(wb, c.box); v > most {
						best, most = i, v
					}
				}
			}
			if best < 0 {
				continue
			}
			t.Cells[best].Words = append(t.Cells[best].Words, [2]int{li, wi})
		}
	}
	splitRows(&t, lines)
	for i := range t.Cells {
		var ws []string
		for _, w := range t.Cells[i].Words {
			ws = append(ws, lines[w[0]].Words[w[1]].W)
		}
		t.Cells[i].Text = strings.Join(ws, " ")
	}
	return t
}

// splitRows splits a row of the grid that holds several lines of the page in most of its cells
// into a row per line: SLANet takes the rows of a table without rules between them for one row
// (the months of a yearly statement in one cell, their numbers in the next). A row is split when
// none of its cells spans rows, at least two of its cells hold words of more than one line, and
// those are at least half of its cells with words; a cell holding a wrapped text in a row whose
// other cells hold one line each stays as it is.
func splitRows(t *Table, lines []Line) {
	var out []Cell
	shift := 0
	for row := 0; row < t.Rows; row++ {
		var cells []Cell
		spans := false
		for _, c := range t.Cells {
			if c.Row <= row && row < c.Row+max(c.RowSpan, 1) {
				if c.Row != row || c.RowSpan > 1 {
					spans = true
				}
				if c.Row == row {
					cells = append(cells, c)
				}
			}
		}
		var rowLines []int
		multi, filled := 0, 0
		for _, c := range cells {
			var ls []int
			for _, w := range c.Words {
				if !slices.Contains(ls, w[0]) {
					ls = append(ls, w[0])
				}
				if !slices.Contains(rowLines, w[0]) {
					rowLines = append(rowLines, w[0])
				}
			}
			if len(ls) > 0 {
				filled++
			}
			if len(ls) > 1 {
				multi++
			}
		}
		if spans || multi < 2 || 2*multi < filled {
			for _, c := range cells {
				c.Row += shift
				out = append(out, c)
			}
			continue
		}
		slices.Sort(rowLines)
		for k, li := range rowLines {
			lb := lines[li].BBox
			for _, c := range cells {
				n := Cell{Row: row + shift + k, Col: c.Col, ColSpan: c.ColSpan, P: c.P,
					BBox: Box{c.BBox[0], lb[1], c.BBox[2], lb[3]}}
				for _, w := range c.Words {
					if w[0] == li {
						n.Words = append(n.Words, w)
					}
				}
				out = append(out, n)
			}
		}
		shift += len(rowLines) - 1
	}
	t.Cells = out
	t.Rows += shift
}
