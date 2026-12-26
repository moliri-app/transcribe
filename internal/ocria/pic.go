// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Ported to Go from LiteParse (crates/liteparse/src/ocr/ocria/img.rs, Apache License 2.0,
// LlamaIndex; see NOTICE). The models were trained on images OpenCV had scaled and cut, so these
// follow OpenCV's definitions: its pixel mapping, fixed-point weights and borders.

package ocria

import (
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"slices"
	"sync"

	"github.com/moliri-app/transcribe/ocr"
)

// pic is an image of 8 bits with ch interleaved channels (1 = grey, 3 = RGB).
type pic struct {
	w, h, ch int
	pix      []uint8
}

func newPic(w, h, ch int) *pic { return &pic{w: w, h: h, ch: ch, pix: make([]uint8, w*h*ch)} }

// openPic reads an image file (the decoders are those package ocr registers), on white: transparent
// parts are paper.
func openPic(path string) (*pic, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ocr.ErrImage, err)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, fmt.Errorf("%w: empty image", ocr.ErrImage)
	}
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Over)
	p := newPic(b.Dx(), b.Dy(), 3)
	for i, o := 0, 0; i < len(rgba.Pix); i, o = i+4, o+3 {
		copy(p.pix[o:o+3], rgba.Pix[i:i+3])
	}
	return p, nil
}

// grey is OpenCV's conversion: BT.601 weights of 14 bits.
func (p *pic) grey() *pic {
	if p.ch == 1 {
		return p
	}
	out := newPic(p.w, p.h, 1)
	for i := range out.pix {
		s := p.pix[i*3 : i*3+3]
		out.pix[i] = uint8((uint32(s[0])*4899 + uint32(s[1])*9617 + uint32(s[2])*1868 + 1<<13) >> 14)
	}
	return out
}

// mean is the average of the channels.
func (p *pic) mean() *pic {
	if p.ch == 1 {
		return p
	}
	out := newPic(p.w, p.h, 1)
	for i := range out.pix {
		s := p.pix[i*3 : i*3+3]
		out.pix[i] = uint8((uint32(s[0]) + uint32(s[1]) + uint32(s[2])) / 3)
	}
	return out
}

// turned is the image turned counter-clockwise by k quarters.
func (p *pic) turned(k int) *pic {
	k = ((k % 4) + 4) % 4
	if k == 0 {
		return p
	}
	w, h := p.w, p.h
	if k != 2 {
		w, h = h, w
	}
	out := newPic(w, h, p.ch)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sx, sy int
			switch k {
			case 1:
				sx, sy = p.w-1-y, x
			case 2:
				sx, sy = p.w-1-x, p.h-1-y
			case 3:
				sx, sy = y, p.h-1-x
			}
			copy(out.pix[(y*w+x)*p.ch:][:p.ch], p.pix[(sy*p.w+sx)*p.ch:][:p.ch])
		}
	}
	return out
}

func toByte(v int64) uint8 { return uint8(min(max(v, 0), 255)) }

func round(v float64) int64 { return int64(math.RoundToEven(v)) }

// tap is the source index and the two weights (11 bits) of an output index in linear scaling.
type tap struct {
	at     int
	a0, a1 int64
}

func linearTaps(src, dst int, area bool) []tap {
	inv := float64(dst) / float64(src)
	scale := 1 / inv
	out := make([]tap, dst)
	for d := range out {
		var at int
		var f float32
		if area { // INTER_AREA enlarging
			at = int(math.Floor(float64(d) * scale))
			if f = float32(float64(d+1) - float64(at+1)*inv); f <= 0 {
				f = 0
			} else {
				f -= float32(math.Floor(float64(f)))
			}
		} else {
			fx := float32((float64(d)+0.5)*scale - 0.5)
			at = int(math.Floor(float64(fx)))
			f = fx - float32(at)
		}
		if at < 0 {
			at, f = 0, 0
		}
		if at >= src-1 {
			at, f = src-1, 0
		}
		out[d] = tap{at, round(float64((1 - f) * 2048)), round(float64(f * 2048))}
	}
	return out
}

func (p *pic) scaledLinear(w, h int, area bool) *pic {
	if w == p.w && h == p.h {
		return p
	}
	xt, yt := linearTaps(p.w, w, area), linearTaps(p.h, h, area)
	ch := p.ch
	rows := make([]int64, w*ch*p.h)
	for y := 0; y < p.h; y++ {
		src, dst := p.pix[y*p.w*ch:(y+1)*p.w*ch], rows[y*w*ch:]
		for x, t := range xt {
			next := min(t.at+1, p.w-1)
			for c := 0; c < ch; c++ {
				dst[x*ch+c] = int64(src[t.at*ch+c])*t.a0 + int64(src[next*ch+c])*t.a1
			}
		}
	}
	out := newPic(w, h, ch)
	for y, t := range yt {
		r0, r1 := rows[t.at*w*ch:], rows[min(t.at+1, p.h-1)*w*ch:]
		for i := 0; i < w*ch; i++ {
			out.pix[y*w*ch+i] = toByte((r0[i]*t.a0 + r1[i]*t.a1 + 1<<21) >> 22)
		}
	}
	return out
}

// share is a source index with its part of an output pixel.
type share struct {
	at int
	a  float32
}

func areaShares(src, dst int, scale float64) [][]share {
	out := make([][]share, dst)
	for d := range out {
		from := float64(d) * scale
		to := from + scale
		cell := min(scale, float64(src)-from)
		s2 := min(int(math.Floor(to)), src-1)
		s1 := min(int(math.Ceil(from)), s2)
		if float64(s1)-from > 1e-3 {
			out[d] = append(out[d], share{s1 - 1, float32((float64(s1) - from) / cell)})
		}
		for s := s1; s < s2; s++ {
			out[d] = append(out[d], share{s, float32(1 / cell)})
		}
		if to-float64(s2) > 1e-3 {
			out[d] = append(out[d], share{s2, float32(min(to-float64(s2), 1, cell) / cell)})
		}
	}
	return out
}

// scaledArea is cv2.resize with INTER_AREA: the average of the covered pixels when both sides
// shrink, weighted linear scaling otherwise.
func (p *pic) scaledArea(w, h int) *pic {
	if w == p.w && h == p.h {
		return p
	}
	sx, sy := float64(p.w)/float64(w), float64(p.h)/float64(h)
	if sx < 1 || sy < 1 {
		return p.scaledLinear(w, h, true)
	}
	xt, yt := areaShares(p.w, w, sx), areaShares(p.h, h, sy)
	ch := p.ch
	out := newPic(w, h, ch)
	row, sum, have := make([]float32, w*ch), make([]float32, w*ch), -1
	for y, ys := range yt {
		clear(sum)
		for _, s := range ys {
			if have != s.at {
				have = s.at
				clear(row)
				src := p.pix[s.at*p.w*ch:]
				for x, xs := range xt {
					for _, t := range xs {
						for c := 0; c < ch; c++ {
							row[x*ch+c] += float32(src[t.at*ch+c]) * t.a
						}
					}
				}
			}
			for i, v := range row {
				sum[i] += v * s.a
			}
		}
		for i, v := range sum {
			out.pix[y*w*ch+i] = toByte(round(float64(v)))
		}
	}
	return out
}

// perspective is the homography that takes the corners src to dst.
func perspective(src, dst quad) [9]float64 {
	var a [8][9]float64
	for i := range src {
		x, y, u, v := src[i][0], src[i][1], dst[i][0], dst[i][1]
		a[i] = [9]float64{x, y, 1, 0, 0, 0, -x * u, -y * u, u}
		a[i+4] = [9]float64{0, 0, 0, x, y, 1, -x * v, -y * v, v}
	}
	for col := range a {
		piv := col
		for r := col; r < 8; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[piv][col]) {
				piv = r
			}
		}
		a[col], a[piv] = a[piv], a[col]
		if math.Abs(a[col][col]) < 1e-300 {
			continue
		}
		for r := range a {
			if f := a[r][col] / a[col][col]; r != col && f != 0 {
				for k := col; k < 9; k++ {
					a[r][k] -= f * a[col][k]
				}
			}
		}
	}
	m := [9]float64{8: 1}
	for i := range a {
		if a[i][i] != 0 {
			m[i] = a[i][8] / a[i][i]
		}
	}
	return m
}

func inverse(m [9]float64) [9]float64 {
	det := m[0]*(m[4]*m[8]-m[5]*m[7]) - m[1]*(m[3]*m[8]-m[5]*m[6]) + m[2]*(m[3]*m[7]-m[4]*m[6])
	if det == 0 {
		return [9]float64{}
	}
	d := 1 / det
	return [9]float64{
		(m[4]*m[8] - m[5]*m[7]) * d, (m[2]*m[7] - m[1]*m[8]) * d, (m[1]*m[5] - m[2]*m[4]) * d,
		(m[5]*m[6] - m[3]*m[8]) * d, (m[0]*m[8] - m[2]*m[6]) * d, (m[2]*m[3] - m[0]*m[5]) * d,
		(m[3]*m[7] - m[4]*m[6]) * d, (m[1]*m[6] - m[0]*m[7]) * d, (m[0]*m[4] - m[1]*m[3]) * d,
	}
}

// bicubic are OpenCV's weights (15 bits) of the 4 × 4 pixels around each of 32 × 32 positions
// within a pixel; those of one position add up to exactly one.
var bicubic = sync.OnceValue(func() *[1024][16]int64 {
	var one [32][4]float32
	for i := range one {
		const a = float32(-0.75)
		x := float32(i) / 32
		c0 := ((a*(x+1)-5*a)*(x+1)+8*a)*(x+1) - 4*a
		c1 := ((a+2)*x-(a+3))*x*x + 1
		c2 := ((a+2)*(1-x)-(a+3))*(1-x)*(1-x) + 1
		one[i] = [4]float32{c0, c1, c2, 1 - c0 - c1 - c2}
	}
	tab := new([1024][16]int64)
	for iy := range one {
		for ix := range one {
			t := &tab[iy*32+ix]
			sum := int64(0)
			for k := range t {
				t[k] = min(max(round(float64(one[iy][k/4]*one[ix][k%4]*32768)), math.MinInt16), math.MaxInt16)
				sum += t[k]
			}
			if diff := sum - 32768; diff != 0 { // put right at the largest or smallest of the inner four
				lo, hi := 10, 10
				for _, k := range []int{10, 11, 14, 15} {
					if t[k] < t[lo] {
						lo = k
					} else if t[k] > t[hi] {
						hi = k
					}
				}
				if diff < 0 {
					t[hi] -= diff
				} else {
					t[lo] -= diff
				}
			}
		}
	}
	return tab
})

// warped is cv2.warpPerspective, bicubic, with the edge pixels continued outwards.
func (p *pic) warped(m [9]float64, w, h int) *pic {
	inv, tab := inverse(m), bicubic()
	out := newPic(w, h, p.ch)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x), float64(y)
			ww := inv[6]*fx + inv[7]*fy + inv[8]
			if ww != 0 {
				ww = 32 / ww
			}
			clip := func(v float64) int64 { return round(min(max(v, math.MinInt32), math.MaxInt32)) }
			xi := clip((inv[0]*fx + inv[1]*fy + inv[2]) * ww)
			yi := clip((inv[3]*fx + inv[4]*fy + inv[5]) * ww)
			sx, sy := int(xi>>5), int(yi>>5)
			wt := &tab[(yi&31)*32+(xi&31)]
			var cols [4]int
			for j := range cols {
				cols[j] = min(max(sx-1+j, 0), p.w-1) * p.ch
			}
			var sum [3]int64
			for i := 0; i < 4; i++ {
				row := p.pix[min(max(sy-1+i, 0), p.h-1)*p.w*p.ch:]
				for j, at := range cols {
					for c := 0; c < p.ch; c++ {
						sum[c] += int64(row[at+c]) * wt[i*4+j]
					}
				}
			}
			for c := 0; c < p.ch; c++ {
				out.pix[(y*w+x)*p.ch+c] = toByte((sum[c] + 1<<14) >> 15)
			}
		}
	}
	return out
}

// spot is a connected region of a mask: its bounds (inclusive) and its cells.
type spot struct {
	x0, y0, x1, y1 int
	cells          []int
}

// spots are the regions of mask whose cells touch at an edge, in the order of their first cell.
func spots(mask []bool, w, h int) []spot {
	seen := make([]bool, w*h)
	var out []spot
	var stack []int
	for start := range mask {
		if !mask[start] || seen[start] {
			continue
		}
		seen[start] = true
		stack = append(stack[:0], start)
		s := spot{x0: w, y0: h}
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := c%w, c/w
			s.x0, s.y0, s.x1, s.y1 = min(s.x0, x), min(s.y0, y), max(s.x1, x), max(s.y1, y)
			s.cells = append(s.cells, c)
			visit := func(ok bool, q int) {
				if ok && mask[q] && !seen[q] {
					seen[q] = true
					stack = append(stack, q)
				}
			}
			visit(x > 0, c-1)
			visit(x+1 < w, c+1)
			visit(y > 0, c-w)
			visit(y+1 < h, c+w)
		}
		out = append(out, s)
	}
	return out
}

// rect is a rectangle turned by angle (radians): w runs along the angle, h across.
type rect struct{ cx, cy, w, h, angle float64 }

// smallestRect is the rectangle of least area around the points: one side lies on the hull.
func smallestRect(pts []point) rect {
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b point) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	ps = slices.Compact(ps)
	if len(ps) == 1 {
		return rect{cx: ps[0][0], cy: ps[0][1]}
	}
	cross := func(o, a, b point) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	var hull []point
	add := func(q point, least int) {
		for len(hull) >= least && cross(hull[len(hull)-2], hull[len(hull)-1], q) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, q)
	}
	for _, q := range ps {
		add(q, 2)
	}
	lower := len(hull) + 1
	for i := len(ps) - 2; i >= 0; i-- {
		add(ps[i], lower)
	}
	hull = hull[:len(hull)-1]
	best, area := rect{}, math.Inf(1)
	for i, a := range hull {
		b := hull[(i+1)%len(hull)]
		n := dist(a, b)
		if n == 0 {
			continue
		}
		ux, uy := (b[0]-a[0])/n, (b[1]-a[1])/n
		u0, u1, v0, v1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, q := range hull {
			u, v := q[0]*ux+q[1]*uy, q[1]*ux-q[0]*uy
			u0, u1, v0, v1 = min(u0, u), max(u1, u), min(v0, v), max(v1, v)
		}
		if s := (u1 - u0) * (v1 - v0); s < area {
			area = s
			cu, cv := (u0+u1)/2, (v0+v1)/2
			best = rect{cu*ux - cv*uy, cu*uy + cv*ux, u1 - u0, v1 - v0, math.Atan2(uy, ux)}
		}
	}
	return best
}

// corners are the rectangle's four corners.
func (r rect) corners() quad {
	b, a := math.Cos(r.angle)*0.5, math.Sin(r.angle)*0.5
	p0 := point{r.cx - a*r.h - b*r.w, r.cy + b*r.h - a*r.w}
	p1 := point{r.cx + a*r.h - b*r.w, r.cy - b*r.h - a*r.w}
	return quad{p0, p1, {2*r.cx - p0[0], 2*r.cy - p0[1]}, {2*r.cx - p1[0], 2*r.cy - p1[1]}}
}

// otsu is the threshold that parts dark from light best, from a histogram of n values.
func otsu(hist *[256]int, n int) uint8 {
	total := float64(max(n, 1))
	mean := 0.0
	for i, c := range hist {
		mean += float64(c) / total * float64(i)
	}
	best, at, w, mu := math.Inf(-1), 0, 0.0, 0.0
	for i, c := range hist {
		w += float64(c) / total
		mu += float64(c) / total * float64(i)
		s := (mean*w - mu) * (mean*w - mu) / (w * (1 - w))
		if !math.IsNaN(s) && !math.IsInf(s, 0) && s > best {
			best, at = s, i
		}
	}
	return uint8(at)
}
