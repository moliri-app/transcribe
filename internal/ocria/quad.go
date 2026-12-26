// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocria

import "math"

type point [2]float64

// quad is a line of text: top left, top right, bottom right, bottom left along the text.
type quad [4]point

func dist(a, b point) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

func box(x0, y0, x1, y1 float64) quad { return quad{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }

// bounds are the upright bounds of a quad.
type bounds struct{ x0, y0, x1, y1 float64 }

func (b bounds) w() float64 { return b.x1 - b.x0 }
func (b bounds) h() float64 { return b.y1 - b.y0 }

func (b bounds) has(p point) bool {
	return p[0] >= b.x0 && p[0] <= b.x1 && p[1] >= b.y0 && p[1] <= b.y1
}

// shared is the area two bounds have in common.
func (b bounds) shared(o bounds) float64 {
	return max(0, min(b.x1, o.x1)-max(b.x0, o.x0)) * max(0, min(b.y1, o.y1)-max(b.y0, o.y0))
}

func (q quad) bounds() bounds {
	b := bounds{q[0][0], q[0][1], q[0][0], q[0][1]}
	for _, p := range q[1:] {
		b = bounds{min(b.x0, p[0]), min(b.y0, p[1]), max(b.x1, p[0]), max(b.y1, p[1])}
	}
	return b
}

func boundsOf(qs []quad) []bounds {
	out := make([]bounds, len(qs))
	for i, q := range qs {
		out[i] = q.bounds()
	}
	return out
}

func (q quad) centre() point {
	return point{(q[0][0] + q[1][0] + q[2][0] + q[3][0]) / 4, (q[0][1] + q[1][1] + q[2][1] + q[3][1]) / 4}
}

// size is the width and height of the line's crop, in whole pixels.
func (q quad) size() (w, h float64) {
	return max(math.Trunc(max(dist(q[0], q[1]), dist(q[2], q[3]))), 2), max(math.Trunc(max(dist(q[0], q[3]), dist(q[1], q[2]))), 2)
}

// height is the line's: its left edge.
func (q quad) height() float64 { return dist(q[0], q[3]) }

// level: the line hardly rises or falls, so its bounds are the band of its row.
func (q quad) level() bool { return math.Abs(q[1][1]-q[0][1]) <= 0.1*(q[1][0]-q[0][0]) }

// ordered sorts the corners along the line. A box about as wide as high (a lone "1") is read along
// the edge nearer the horizontal.
func (q quad) ordered() quad {
	c := q.centre()
	e1, e2 := point{q[1][0] - q[0][0], q[1][1] - q[0][1]}, point{q[2][0] - q[1][0], q[2][1] - q[1][1]}
	long, short := e1, e2
	n := func(v point) float64 { return math.Hypot(v[0], v[1]) }
	if n(e1) < n(e2) {
		long, short = e2, e1
	}
	u := long
	if n(long) < 1.5*n(short) && math.Abs(short[0]) > math.Abs(long[0]) {
		u = short
	}
	l := n(u) + 1e-6
	u = point{u[0] / l, u[1] / l}
	if u[0] < 0 {
		u = point{-u[0], -u[1]}
	}
	var a, b [4]float64
	for i, p := range q {
		dx, dy := p[0]-c[0], p[1]-c[1]
		a[i], b[i] = dx*u[0]+dy*u[1], dy*u[0]-dx*u[1]
	}
	// the corner furthest in the direction (s, t) of the line's own axes
	pick := func(s, t float64) point {
		best := 0
		for i := range q {
			if s*a[i]+t*b[i] > s*a[best]+t*b[best] {
				best = i
			}
		}
		return q[best]
	}
	return quad{pick(-1, -1), pick(1, -1), pick(1, 1), pick(-1, 1)}
}
