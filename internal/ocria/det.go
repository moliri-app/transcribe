// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Ported to Go from LiteParse (crates/liteparse/src/ocr/ocria/det.rs, Apache License 2.0,
// LlamaIndex; see NOTICE).

package ocria

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/moliri-app/transcribe/ocr"
)

// Finding the lines: det.onnx gives a map of how likely each spot belongs to the core of a line;
// each connected region of it, widened again, is one. Pages of small print are looked at a second
// time, larger. The thresholds are LiteParse's.
const (
	detSide     = 1600 // longest side of the image the detector sees
	detMinScore = 0.6  // least average likelihood of a line
	detMerge    = 0.6  // pieces of a line with a gap below this many line heights are joined
	detShrink   = 0.3  // how much smaller than its line the core is
	detDefault  = 0.5  // threshold when det.meta.json has none

	faintMin  = 0.1 // candidates for faint single characters ("1" in a table) beside the lines
	faintMost = 24

	// a second look, when a quarter of the text is lower than smallBelow and covers smallCover of the
	// page: so large that it becomes smallTarget high
	smallBelow  = 14.0
	smallTarget = 22.0
	smallSide   = 3200
	smallCover  = 0.003
	smallGain   = 1.15 // less than this is not worth it
	specks      = 6.0  // lower than this is no text
	display     = 3.0  // so many times the small print's height is a headline, which the first look has whole
)

func infer(net ocr.Net, shape []int64, x []float32, outputs ...string) ([]ocr.Tensor, error) {
	m, ok := net.(ocr.MultiNet)
	if !ok {
		return nil, fmt.Errorf("the runtime gives no named outputs")
	}
	return m.RunAll([]ocr.Tensor{{Name: "x", Float: x, Shape: shape}}, outputs)
}

// detect finds the lines of the page, in reading order as far as rows go, and the faint candidates.
func (m *models) detect(p *pic) (lines, faint []quad, err error) {
	first, scale, faint, err := m.detectAt(p, detSide)
	if err != nil {
		return nil, nil, err
	}
	h, small := smallPrint(first, scale, p)
	if !small {
		return first, faint, nil
	}
	side := min(min(int(detSide*smallTarget/h), smallSide)/32*32, max(p.w, p.h))
	if float64(side) < detSide*smallGain {
		return first, faint, nil
	}
	fine, _, faint, err := m.detectAt(p, side)
	if err != nil {
		return nil, nil, err
	}
	lines = joinLooks(first, fine, display*h/scale)
	inReadingOrder(lines)
	bs := boundsOf(lines)
	faint = slices.DeleteFunc(faint, func(f quad) bool {
		return slices.ContainsFunc(bs, func(b bounds) bool { return b.has(f.centre()) })
	})
	return lines, faint, nil
}

// smallPrint is the height of the page's small print in the first look, if it has enough of it.
func smallPrint(lines []quad, scale float64, p *pic) (float64, bool) {
	if len(lines) < 8 {
		return 0, false
	}
	type size struct{ h, len float64 }
	var sizes []size
	total, covered := 0.0, 0.0
	for _, q := range lines {
		h := q.height() * scale
		if h < specks {
			continue
		}
		sizes = append(sizes, size{h, dist(q[0], q[1])})
		total += dist(q[0], q[1])
		if h < smallBelow {
			b := q.bounds()
			covered += b.w() * b.h()
		}
	}
	if len(sizes) == 0 {
		return 0, false
	}
	slices.SortStableFunc(sizes, func(a, b size) int { return cmp.Compare(a.h, b.h) })
	h, sum := sizes[len(sizes)-1].h, 0.0
	for _, s := range sizes {
		if sum += s.len; sum >= total/4 {
			h = s.h
			break
		}
	}
	return h, h < smallBelow && covered/float64(p.w*p.h) >= smallCover
}

// detectAt looks at the page scaled to side (never larger than it is); it also returns the scale.
func (m *models) detectAt(p *pic, side int) (lines []quad, scale float64, faint []quad, err error) {
	scale = min(float64(side)/float64(max(p.w, p.h)), 1)
	w := max(32, int(round(float64(p.w)*scale/32))*32)
	h := max(32, int(round(float64(p.h)*scale/32))*32)
	sx, sy := float64(w)/float64(p.w), float64(h)/float64(p.h)
	small := p.scaledArea(w, h)
	x := make([]float32, 3*h*w)
	for i := 0; i < h*w; i++ {
		for c := 0; c < 3; c++ {
			x[c*h*w+i] = float32(small.pix[i*3+c])/127.5 - 1
		}
	}
	out, err := infer(m.det, []int64{1, 3, int64(h), int64(w)}, x, "prob")
	if err != nil {
		return nil, 0, nil, fmt.Errorf("detection: %w", err)
	}
	shape, prob := out[0].Shape, out[0].Float
	if len(shape) != 4 || shape[2] <= 0 || shape[3] <= 0 || int64(len(prob)) != shape[2]*shape[3] {
		return nil, 0, nil, fmt.Errorf("detection gave shape %v for %d×%d", shape, w, h)
	}
	mh, mw := int(shape[2]), int(shape[3])
	stride := float64(h / mh)
	mask := make([]bool, len(prob))
	for i, v := range prob {
		mask[i] = v > m.detMin
	}
	for _, s := range spots(mask, mw, mh) {
		if len(s.cells) < 2 {
			continue
		}
		sum := 0.0
		type span struct{ from, to int }
		rows := make([]span, s.y1-s.y0+1)
		for i := range rows {
			rows[i] = span{mw, -1}
		}
		for _, c := range s.cells {
			sum += float64(prob[c])
			r := &rows[c/mw-s.y0]
			r.from, r.to = min(r.from, c%mw), max(r.to, c%mw)
		}
		if sum/float64(len(s.cells)) < detMinScore {
			continue
		}
		pts := make([]point, 0, 4*len(rows))
		for i, r := range rows {
			y, x0, x1 := float64(s.y0+i)*stride, float64(r.from)*stride, float64(r.to+1)*stride
			pts = append(pts, point{x0, y}, point{x0, y + stride}, point{x1, y}, point{x1, y + stride})
		}
		r := smallestRect(pts)
		// the line's height is the side nearer the vertical, not the shorter one: the core of a
		// single digit is higher than wide
		core := r.w
		if math.Abs(math.Remainder(r.angle, math.Pi)) < math.Pi/4 {
			core = r.h
		}
		grow := 2 * detShrink * core / (1 - 2*detShrink)
		r.w, r.h = r.w+grow, r.h+grow
		q := r.corners()
		for i := range q {
			q[i] = point{min(max(q[i][0]/sx, 0), float64(p.w)), min(max(q[i][1]/sy, 0), float64(p.h))}
		}
		lines = append(lines, q.ordered())
	}
	lines = joinPieces(lines)
	inReadingOrder(lines)
	faint = faintSpots(prob, mask, mw, mh, stride/sx, stride/sy, lines, p)
	return lines, scale, faint, nil
}

// faintSpots are single characters the detector is not sure of, in the middle of a line's row.
func faintSpots(prob []float32, mask []bool, mw, mh int, kx, ky float64, lines []quad, p *pic) []quad {
	const pad = 0.35 // the margin a line has around its text
	bs := boundsOf(lines)
	var rows []bounds
	for i, q := range lines {
		if math.Abs(q[1][1]-q[0][1]) <= 0.1*bs[i].w() {
			rows = append(rows, bs[i])
		}
	}
	if len(rows) == 0 {
		return nil
	}
	weak := make([]bool, len(prob))
	for i, v := range prob {
		weak[i] = v > faintMin
	}
	type candidate struct {
		peak float32
		q    quad
	}
	var found []candidate
	for _, s := range spots(weak, mw, mh) {
		peak, inLine := float32(0), false
		for _, c := range s.cells {
			peak = max(peak, prob[c])
			if mask[c] && !inLine {
				at := point{(float64(c%mw) + 0.5) * kx, (float64(c/mw) + 0.5) * ky}
				inLine = slices.ContainsFunc(bs, func(b bounds) bool { return b.has(at) })
			}
		}
		if inLine {
			continue
		}
		b := bounds{float64(s.x0) * kx, float64(s.y0) * ky, float64(s.x1+1) * kx, float64(s.y1+1) * ky}
		row, ok := rowAt(rows, (b.y0+b.y1)/2)
		if !ok {
			continue
		}
		h := row.h()
		if b.h() > 0.8*h || b.w() > 1.5*h {
			continue
		}
		c := bounds{max(b.x0-pad*h, 0), max(row.y0, 0), min(b.x1+pad*h, float64(p.w)), min(row.y1, float64(p.h))}
		if slices.ContainsFunc(bs, func(l bounds) bool { return l.shared(c) > 0.2*c.w()*c.h() }) {
			continue
		}
		found = append(found, candidate{peak, box(c.x0, c.y0, c.x1, c.y1)})
	}
	slices.SortStableFunc(found, func(a, b candidate) int { return cmp.Compare(b.peak, a.peak) })
	var out []quad
	for _, c := range found[:min(len(found), faintMost)] {
		out = append(out, c.q)
	}
	return out
}

// rowAt is the row whose middle half holds the height y, the nearest of several.
func rowAt(rows []bounds, y float64) (bounds, bool) {
	best, off := bounds{}, math.Inf(1)
	for _, r := range rows {
		if y < r.y0+0.25*r.h() || y > r.y1-0.25*r.h() {
			continue
		}
		if d := math.Abs(r.y0 + r.y1 - 2*y); d < off {
			best, off = r, d
		}
	}
	return best, !math.IsInf(off, 1)
}

// inReadingOrder sorts lines by row (bands of 8 pixels), then from the left.
func inReadingOrder(lines []quad) {
	slices.SortStableFunc(lines, func(a, b quad) int {
		x, y := a.bounds(), b.bounds()
		return cmp.Or(cmp.Compare(math.RoundToEven(x.y0/8), math.RoundToEven(y.y0/8)), cmp.Compare(x.x0, y.x0))
	})
}

// joinLooks are the lines of both looks at a page: those of the second, and of the first those of
// at least headline height which the second missed or broke into pieces.
func joinLooks(first, fine []quad, headline float64) []quad {
	drop := make([]bool, len(fine))
	fb := boundsOf(fine)
	var out []quad
	for _, q := range first {
		if q.height() < headline {
			continue
		}
		b := q.bounds()
		area := max(b.w()*b.h(), 1)
		covered, lower, widest := 0.0, 0.0, 0.0
		var pieces []int
		for i, f := range fine {
			covered += b.shared(fb[i])
			switch {
			case drop[i] || !b.has(f.centre()):
			case f.height() >= 0.6*q.height():
				pieces = append(pieces, i)
				widest = max(widest, fb[i].w())
			default:
				lower += fb[i].w() * fb[i].h()
			}
		}
		switch {
		case covered < 0.2*area: // missed
			out = append(out, q)
		case len(pieces) == 0 || lower >= 0.4*area: // the first look ran several lines together
		case len(pieces) >= 2 || widest < 0.8*b.w():
			out = append(out, q)
			for _, i := range pieces {
				drop[i] = true
			}
		}
	}
	for i, f := range fine {
		if !drop[i] {
			out = append(out, f)
		}
	}
	return out
}

// joinPieces joins boxes that continue one another on a line: each with its nearest neighbour to
// the right, when that one's nearest to the left is the same box.
func joinPieces(lines []quad) []quad {
	n := len(lines)
	if n < 2 {
		return lines
	}
	type axis struct {
		c, u   point
		len, h float64
		flat   bool
	}
	ax := make([]axis, n)
	for i, q := range lines {
		l := max(dist(q[0], q[1]), 1e-3)
		a := axis{c: q.centre(), u: point{(q[1][0] - q[0][0]) / l, (q[1][1] - q[0][1]) / l}, len: l, h: max(q.height(), 1e-3)}
		a.flat = math.Abs(a.u[1]) <= 0.35 && l >= 0.5*a.h
		ax[i] = a
	}
	const dangle = 1 - 0.07*0.07/2
	next, prev, near := make([]int, n), make([]int, n), make([]float64, n)
	for i := range next {
		next[i], prev[i], near[i] = -1, -1, math.Inf(1)
	}
	for i, a := range ax {
		best := math.Inf(1)
		for j, b := range ax {
			if i == j || !a.flat || !b.flat {
				continue
			}
			d := point{b.c[0] - a.c[0], b.c[1] - a.c[1]}
			along, across := d[0]*a.u[0]+d[1]*a.u[1], math.Abs(d[1]*a.u[0]-d[0]*a.u[1])
			h := (a.h + b.h) / 2
			gap := along - (a.len+b.len)/2
			if along <= 0 || min(a.h, b.h)/max(a.h, b.h) < 0.6 || math.Abs(a.u[0]*b.u[0]+a.u[1]*b.u[1]) < dangle ||
				across > 0.35*h || gap > detMerge*h || gap < -0.5*min(a.len, b.len) {
				continue
			}
			if gap < best {
				best, next[i] = gap, j
			}
			if gap < near[j] {
				near[j], prev[j] = gap, i
			}
		}
	}
	follows := make([]bool, n)
	for i, j := range next {
		if j >= 0 && prev[j] != i {
			next[i] = -1
		} else if j >= 0 {
			follows[j] = true
		}
	}
	var out []quad
	seen := make([]bool, n)
	for i := range lines {
		if follows[i] {
			continue
		}
		var pts []point
		longest := i
		for k := i; k >= 0 && !seen[k]; k = next[k] {
			seen[k] = true
			pts = append(pts, lines[k][:]...)
			if ax[k].len > ax[longest].len {
				longest = k
			}
		}
		if len(pts) == 4 {
			out = append(out, lines[i])
			continue
		}
		var c point
		for _, p := range pts {
			c[0], c[1] = c[0]+p[0]/float64(len(pts)), c[1]+p[1]/float64(len(pts))
		}
		u := ax[longest].u
		a0, a1, b0, b1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range pts {
			dx, dy := p[0]-c[0], p[1]-c[1]
			a, b := dx*u[0]+dy*u[1], dy*u[0]-dx*u[1]
			a0, a1, b0, b1 = min(a0, a), max(a1, a), min(b0, b), max(b1, b)
		}
		at := func(a, b float64) point { return point{c[0] + u[0]*a - u[1]*b, c[1] + u[1]*a + u[0]*b} }
		out = append(out, quad{at(a0, b0), at(a1, b0), at(a1, b1), at(a0, b1)}.ordered())
	}
	for i, q := range lines { // a circle of boxes, each the other's neighbour
		if !seen[i] {
			out = append(out, q)
		}
	}
	return out
}
