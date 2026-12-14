// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// The page's structure, when a reading asks for it (Options.Structure): after detection a layout
// model (PP-DocLayoutV4, PaddleOCR's layout analysis) finds the page's regions, their kinds and
// their reading order; the lines are then made region by region, in that order, so two columns side
// by side are no longer read across. A table structure model (SLANet_plus, the light table model of
// PaddleOCR's PP-Structure) finds the rows, columns and cells of each table region
// (ppocr_table.go). Both are PaddlePaddle's own ONNX exports (Apache 2.0), downloaded the first time
// a reading asks for structure. Page.Regions and Page.Tables carry what they found, with the
// model's confidence (p) and its name (by).

// The files of the two models in ModelDir.
const (
	DocLayoutFile = "PP-DocLayoutV4.onnx"
	TableFile     = "SLANet_plus.onnx"
)

// StructureFiles are the files of the two models, fetched the first time a reading asks for
// structure.
var StructureFiles = []string{DocLayoutFile, TableFile}

// StructureSize is the download of StructureFiles in bytes.
const StructureSize = 136_864_450 + 7_782_138

// What results name as the deciding model (Region.By, Table.By).
const (
	LayoutBy = "model:pp-doclayoutv4"
	TableBy  = "model:slanet-plus"
)

// Thresholds from the benchmark on the OCR test set (docs/plan/paddleocr-plan.md §5.7).
const (
	// layoutKeep is the confidence from which a region found by the layout model is in the result
	// at all: the model's own draw_threshold.
	layoutKeep = 0.5
	// regionThreshold is the confidence from which a region holds its lines together: the lines in
	// it are made from its parts alone and come in the region's reading order. Below it the parts
	// are joined as without structure. On the set 0.5 reads every two-column page in the right
	// order (label-bilingual, photo-label-dim, the two photographed forms, the Gartenlaube: 23–76 %
	// character errors down to 0–5.5 %); 0.7 loses the forms and the dim label again, 0.9 every one
	// of them; nothing read more than a point worse at 0.5 than without structure.
	regionThreshold = 0.5
	// tableThreshold is the confidence of a table region from which its cells are read. Every table
	// of the set's ground truth came at 0.978 or more; blocks of "Label: value" (cards, forms) came
	// as tables at 0.51–0.88, their cells pairing labels and values. Both are read; readers that
	// want tables only take a table region from 0.95 on (docs/ocr-api.md).
	tableThreshold = 0.5
)

// docLayoutLabels are the classes of PP-DocLayoutV4 (label_list of its inference.yml).
var docLayoutLabels = []string{"abstract", "algorithm", "aside_text", "chart", "content", "display_formula",
	"doc_title", "figure_title", "footer", "footer_image", "footnote", "formula_number", "header",
	"header_image", "image", "inline_formula", "number", "paragraph_title", "reference",
	"reference_content", "seal", "table", "text", "vertical_text", "vision_footnote"}

// regionKind is the kind of region (Region.Kind) a class of the layout model is: text, title,
// table, figure, header or footer. A page number ("number") is a header or a footer by where it
// stands.
func regionKind(label string, box [4]float64, pageH int) string {
	switch label {
	case "doc_title", "paragraph_title":
		return "title"
	case "table":
		return "table"
	case "chart", "image", "seal", "header_image", "footer_image":
		return "figure"
	case "header":
		return "header"
	case "footer":
		return "footer"
	case "number":
		if (box[1]+box[3])/2 < float64(pageH)/2 {
			return "header"
		}
		return "footer"
	}
	return "text"
}

// ordered says whether a region of the kind has a place in the reading order: figures, running
// heads, page numbers and footers have none (as in the test set's ground truth).
func ordered(kind string) bool {
	return kind == "text" || kind == "title" || kind == "table"
}

// layoutBox is one region the layout model found, in pixels of the image it read.
type layoutBox struct {
	label string
	p     float64
	box   [4]float64 // x0, y0, x1, y1
	query int        // the model's query that found it
	rank  int        // place in the model's reading order, from 0
}

func (b layoutBox) area() float64 { return max(0, b.box[2]-b.box[0]) * max(0, b.box[3]-b.box[1]) }

// docLayoutSide is the size the layout model reads every page at.
const docLayoutSide = 800

// docLayout finds the regions of the page and their reading order, as PaddleX post-processes
// PP-DocLayoutV4: regions from layoutKeep, the reading order decoded from the model's relations of
// all of them, then overlapping regions of one class (IoU above 0.6) or of any two (above 0.98)
// reduced to the surer one, and a picture that covers nearly the whole page dropped. Returned in
// reading order.
func docLayout(net Net, img *raster) ([]layoutBox, error) {
	mn, ok := net.(MultiNet)
	if !ok {
		return nil, errors.New("the runtime cannot run the layout model")
	}
	const side = docLayoutSide
	small := img.resize(side, side)
	in := make([]float32, 3*side*side)
	plane := side * side
	for i := 0; i < plane; i++ { // RGB, 0…1
		in[i] = small.pix[i*3+2] / 255
		in[plane+i] = small.pix[i*3+1] / 255
		in[2*plane+i] = small.pix[i*3] / 255
	}
	out, err := mn.RunAll([]Tensor{
		{Name: "im_shape", Float: []float32{side, side}, Shape: []int64{1, 2}},
		{Name: "image", Float: in, Shape: []int64{1, 3, side, side}},
		{Name: "scale_factor", Float: []float32{float32(side) / float32(img.h), float32(side) / float32(img.w)}, Shape: []int64{1, 2}},
	}, []string{"fetch_name_0", "fetch_name_1", "fetch_name_2", "fetch_name_3", "fetch_name_4"})
	if err != nil {
		return nil, err
	}
	rows, num, qi, rel, roor := out[0], out[1], out[2], out[3], out[4]
	if len(rows.Shape) != 2 || rows.Shape[1] != 10 || len(num.Int64) != 1 || len(qi.Shape) != 2 ||
		len(rel.Shape) != 3 || len(roor.Shape) != 3 || rel.Shape[1] != qi.Shape[1] {
		return nil, fmt.Errorf("layout model gave shapes %v %v %v %v", rows.Shape, num.Shape, qi.Shape, rel.Shape)
	}
	n := min(int(num.Int64[0]), int(rows.Shape[0]), int(qi.Shape[1]))
	queries := int(rel.Shape[1])
	var boxes []layoutBox
	for i := range n {
		r := rows.Float[i*10 : i*10+10]
		c := int(r[0])
		if c < 0 || c >= len(docLayoutLabels) || float64(r[1]) <= layoutKeep {
			continue
		}
		b := layoutBox{label: docLayoutLabels[c], p: float64(r[1]), query: int(qi.Int64[i]),
			box: [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}}
		if b.query < 0 || b.query >= queries {
			continue
		}
		for k := 0; k < 4; k++ { // the axis-aligned box of the quadrilateral, within the page
			x := min(max(float64(r[2+2*k]), 0), float64(img.w))
			y := min(max(float64(r[3+2*k]), 0), float64(img.h))
			b.box = [4]float64{min(b.box[0], x), min(b.box[1], y), max(b.box[2], x), max(b.box[3], y)}
		}
		if b.box[2]-b.box[0] < 1 || b.box[3]-b.box[1] < 1 {
			continue
		}
		boxes = append(boxes, b)
	}
	readingOrder(boxes, rel.Float, roor.Float, queries)
	boxes = layoutNMS(boxes)
	if len(boxes) > 1 {
		limit := 0.93
		if img.w > img.h {
			limit = 0.82
		}
		kept := boxes[:0]
		for _, b := range boxes {
			if b.label == "image" && b.area() > limit*float64(img.w*img.h) {
				continue
			}
			kept = append(kept, b)
		}
		if len(kept) > 0 {
			boxes = kept
		}
	}
	slices.SortStableFunc(boxes, func(a, b layoutBox) int { return cmp.Compare(a.rank, b.rank) })
	return boxes, nil
}

// layoutNMS keeps of two regions of one class overlapping by more than 0.6 IoU, or of any two by
// more than 0.98, the surer one.
func layoutNMS(boxes []layoutBox) []layoutBox {
	idx := make([]int, len(boxes))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int { return cmp.Compare(boxes[b].p, boxes[a].p) })
	var out []layoutBox
	for _, i := range idx {
		b := boxes[i]
		keep := true
		for _, k := range out {
			v := boxIoU(b.box, k.box)
			if (k.label == b.label && v > 0.6) || v > 0.98 {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, b)
		}
	}
	return out
}

func boxIoU(a, b [4]float64) float64 {
	w := min(a[2], b[2]) - max(a[0], b[0])
	h := min(a[3], b[3]) - max(a[1], b[1])
	if w <= 0 || h <= 0 {
		return 0
	}
	in := w * h
	return in / ((a[2]-a[0])*(a[3]-a[1]) + (b[2]-b[0])*(b[3]-b[1]) - in)
}

// readingOrder sets each box's rank in the reading order the model's relations give
// (compute_reading_order of PaddleX): rel and roor are the queries' pairwise logits (queries ×
// queries), roor that one query directly precedes another, rel that it comes before it at all. A
// query that found several boxes gives them one rank.
func readingOrder(boxes []layoutBox, rel, roor []float32, queries int) {
	if len(boxes) <= 1 {
		for i := range boxes {
			boxes[i].rank = 0
		}
		return
	}
	var qs []int
	for _, b := range boxes {
		qs = append(qs, b.query)
	}
	slices.Sort(qs)
	qs = slices.Compact(qs)
	n := len(qs)
	at := func(m []float32, i, j int) float64 { return float64(m[qs[i]*queries+qs[j]]) }
	pos := orderOf(n, func(i, j int) float64 { return at(roor, i, j) }, func(i, j int) float64 { return at(rel, i, j) })
	for i := range boxes {
		k, _ := slices.BinarySearch(qs, boxes[i].query)
		boxes[i].rank = pos[k]
	}
}

// orderOf decodes the reading order of n elements (_get_order_single_image of PaddleX): edges where
// the successor logit is positive, cycles broken at their least sure edge, each connected part
// sorted topologically (of the elements free to come next, the one most likely before the others
// first), the parts by how likely the others come before them. It returns each element's rank.
func orderOf(n int, succ, before func(i, j int) float64) []int {
	type edge = orderEdge
	conf := map[edge]float64{}
	var edges []edge // in the order numpy's nonzero gives them
	for i := range n {
		for j := range n {
			if i != j && succ(i, j) > 0 {
				e := edge{i, j}
				conf[e] = succ(i, j)
				edges = append(edges, e)
			}
		}
	}
	for {
		cycle := findCycle(n, edges)
		if cycle == nil {
			break
		}
		var worst edge
		best := math.Inf(1)
		for k := range cycle {
			e := edge{cycle[k], cycle[(k+1)%len(cycle)]}
			if c, ok := conf[e]; ok && c < best {
				worst, best = e, c
			}
		}
		edges = slices.DeleteFunc(edges, func(e edge) bool { return e == worst })
		delete(conf, worst)
	}

	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, e := range edges {
		if a, b := find(e.i), find(e.j); a != b {
			parent[a] = b
		}
	}
	var comps [][]int
	compOf := map[int]int{}
	for i := range n {
		r := find(i)
		c, ok := compOf[r]
		if !ok {
			c = len(comps)
			compOf[r] = c
			comps = append(comps, nil)
		}
		comps[c] = append(comps[c], i)
	}

	sig := func(x float64) float64 { return 1 / (1 + math.Exp(-x)) }
	score := make([][]float64, n)
	votes := make([]float64, n)
	for i := range n {
		score[i] = make([]float64, n)
		for j := range n {
			if i != j {
				score[i][j] = sig(before(i, j))
				votes[j] += score[i][j]
			}
		}
	}

	type seq struct {
		order []int
		avg   float64
		ci    int
	}
	seqs := make([]seq, len(comps))
	for ci, comp := range comps { // members ascending, as numpy sorts them
		in := map[int]bool{}
		for _, v := range comp {
			in[v] = true
		}
		indeg := map[int]int{}
		next := map[int][]int{}
		for _, e := range edges {
			if in[e.i] && in[e.j] {
				next[e.i] = append(next[e.i], e.j)
				indeg[e.j]++
			}
		}
		var cand, order []int
		for _, v := range comp {
			if indeg[v] == 0 {
				cand = append(cand, v)
			}
		}
		for len(cand) > 0 {
			bi := 0
			if len(cand) > 1 {
				bestScore := -1.0
				for k, c := range cand {
					s := 0.0
					for _, o := range cand {
						if o != c {
							s += score[c][o]
						}
					}
					if s > bestScore || (s == bestScore && c < cand[bi]) {
						bestScore, bi = s, k
					}
				}
			}
			v := cand[bi]
			cand = slices.Delete(cand, bi, bi+1)
			order = append(order, v)
			for _, w := range next[v] {
				indeg[w]--
				if indeg[w] == 0 {
					cand = append(cand, w)
				}
			}
		}
		sum := 0.0
		for _, v := range comp {
			sum += votes[v]
		}
		seqs[ci] = seq{order, sum / float64(len(comp)), ci}
	}
	slices.SortStableFunc(seqs, func(a, b seq) int {
		if c := cmp.Compare(a.avg, b.avg); c != 0 {
			return c
		}
		return cmp.Compare(a.ci, b.ci)
	})
	pos := make([]int, n)
	r := 0
	for _, s := range seqs {
		for _, v := range s.order {
			pos[v] = r
			r++
		}
	}
	return pos
}

// orderEdge says that element i comes directly before element j.
type orderEdge struct{ i, j int }

// findCycle finds the first cycle of a directed graph by depth-first search from node 0 on, edges
// followed in their order; nil when there is none.
func findCycle(n int, edges []orderEdge) []int {
	next := make([][]int, n)
	for _, e := range edges {
		next[e.i] = append(next[e.i], e.j)
	}
	visited, onStack := make([]bool, n), make([]bool, n)
	var path []int
	var dfs func(int) []int
	dfs = func(v int) []int {
		visited[v], onStack[v] = true, true
		path = append(path, v)
		for _, w := range next[v] {
			if !visited[w] {
				if c := dfs(w); c != nil {
					return c
				}
			} else if onStack[w] {
				return slices.Clone(path[slices.Index(path, w):])
			}
		}
		path = path[:len(path)-1]
		onStack[v] = false
		return nil
	}
	for v := range n {
		if !visited[v] {
			path = path[:0]
			if c := dfs(v); c != nil {
				return c
			}
		}
	}
	return nil
}

// structured makes the lines of the page region by region: the parts in a region of sureFrom
// (regionThreshold) or more are joined among themselves (joinRows), its lines come in the regions' reading order,
// running heads first and footers last; parts in no such region, or in a figure, are joined as
// without structure and placed before the first ordered region that starts below them. It returns
// the lines (boxes in pixels of the image read) and the page's regions with their lines.
func structured(parts []part, boxes []layoutBox, pageH int, sureFrom float64) ([]Line, []Region) {
	regions := make([]Region, len(boxes))
	sure := make([]bool, len(boxes))
	for i, b := range boxes {
		p := math.Round(b.p*1000) / 1000
		regions[i] = Region{Kind: regionKind(b.label, b.box, pageH), Label: b.label, P: &p, By: LayoutBy,
			BBox: boundingBox([]pt{{b.box[0], b.box[1]}, {b.box[2], b.box[3]}})}
		sure[i] = b.p >= sureFrom
	}
	order := 0
	for i := range regions {
		if ordered(regions[i].Kind) {
			order++
			regions[i].Order = order
		}
	}

	// the region each part belongs to: a table holding more than half of it, so a table keeps the
	// rows the model also took for text regions inside it; else the region holding most of it (more
	// than half), the smaller of two that hold it alike; -1 = none
	in := make([][]part, len(boxes))
	var loose []part
	for _, pa := range parts {
		best, bestShare, bestArea := -1, 0.5, 0.0
		table, tableShare := -1, 0.5
		area := float64(pa.box[2] * pa.box[3])
		for i, b := range boxes {
			if !sure[i] || area == 0 {
				continue
			}
			share := float64(intersection(pa.box, regions[i].BBox)) / area
			ra := b.area()
			if share > bestShare+1e-9 || (best >= 0 && math.Abs(share-bestShare) <= 1e-9 && ra < bestArea) {
				best, bestShare, bestArea = i, share, ra
			}
			if regions[i].Kind == "table" && share > tableShare+1e-9 {
				table, tableShare = i, share
			}
		}
		if table >= 0 {
			best = table
		}
		if best < 0 || regions[best].Kind == "figure" {
			loose = append(loose, pa)
			continue
		}
		in[best] = append(in[best], pa)
	}

	type block struct {
		region int // -1 for loose lines
		lines  []Line
		top    int
	}
	var head, body, foot []block
	for i := range regions {
		if len(in[i]) == 0 {
			continue
		}
		b := block{region: i, lines: joinRows(in[i]), top: regions[i].BBox[1]}
		switch regions[i].Kind {
		case "header":
			head = append(head, b)
		case "footer":
			foot = append(foot, b)
		default:
			body = append(body, b)
		}
	}
	slices.SortStableFunc(head, func(a, b block) int { return cmp.Compare(a.top, b.top) })
	slices.SortStableFunc(foot, func(a, b block) int { return cmp.Compare(a.top, b.top) })
	for _, l := range joinRows(loose) {
		b := block{region: -1, lines: []Line{l}, top: l.BBox[1]}
		at := len(body)
		for k, x := range body {
			if x.region >= 0 && x.top >= b.top {
				at = k
				break
			}
		}
		body = slices.Insert(body, at, b)
	}

	lines := []Line{}
	para := 0
	for _, b := range slices.Concat(head, body, foot) {
		last := -1
		for _, l := range b.lines {
			l.Para += para
			last = max(last, l.Para)
			if b.region >= 0 {
				regions[b.region].Lines = append(regions[b.region].Lines, len(lines))
			}
			lines = append(lines, l)
		}
		para = last + 1
	}
	return lines, regions
}
