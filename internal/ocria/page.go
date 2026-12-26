// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Ported to Go from LiteParse (crates/liteparse/src/ocr/ocria/page.rs, Apache License 2.0,
// LlamaIndex; see NOTICE).

package ocria

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// crop cuts a line out of the page, straight; one standing upright is laid down.
func crop(p *pic, q quad) *pic {
	w, h := q.size()
	c := p.warped(perspective(q, box(0, 0, w, h)), int(w), int(h))
	if h >= 1.5*w {
		return c.turned(1)
	}
	return c
}

func crops(p *pic, qs []quad) []*pic {
	out := make([]*pic, len(qs))
	for i, q := range qs {
		out[i] = crop(p, q)
	}
	return out
}

// longLines counts the boxes that clearly are horizontal lines of text.
func longLines(qs []quad) int {
	n := 0
	for _, b := range boundsOf(qs) {
		if b.w() >= 30 && b.w() >= 3*b.h() {
			n++
		}
	}
	return n
}

// looksSideways: many boxes and hardly a horizontal line among them.
func looksSideways(qs []quad) bool {
	return len(qs) >= 15 && float64(longLines(qs)) < 0.25*float64(len(qs))
}

// mostlyTall: the boxes of a page with few of them stand upright.
func mostlyTall(qs []quad) bool {
	tall := 0
	for _, b := range boundsOf(qs) {
		if b.h() > 1.5*b.w() {
			tall++
		}
	}
	return len(qs) >= 4 && tall*10 >= len(qs)*4
}

// gutterMin is the least width of a gutter between columns, in line heights.
const gutterMin = 0.4

// splitGutters cuts boxes that run across the gutter between two columns: at blank runs that line
// up with the edges of other boxes and stay clear in the lines above and below.
func splitGutters(p *pic, qs []quad) []quad {
	if len(qs) < 3 {
		return qs
	}
	g := p.mean()
	at := func(x, y int) uint8 { return g.pix[y*g.w+x] }
	bs := boundsOf(qs)
	out := make([]quad, 0, len(qs))
	for i, q := range qs {
		cuts := gutters(g, at, bs, i, math.Abs(q[1][1]-q[0][1]))
		if len(cuts) == 0 {
			out = append(out, q)
			continue
		}
		b := bs[i]
		pad, from := 0.15*b.h(), b.x0
		add := func(to float64) {
			if to-from > 0.5*b.h() {
				out = append(out, box(from, b.y0, to, b.y1))
			}
		}
		for _, c := range cuts {
			add(c[0] + pad)
			from = c[1] - pad
		}
		add(b.x1)
	}
	return out
}

// gutters are the blank runs [from, to) at which box i is to be cut.
func gutters(g *pic, at func(x, y int) uint8, bs []bounds, i int, tilt float64) [][2]float64 {
	b := bs[i]
	h := b.h()
	if h < 6 || b.w() < 4*h || tilt > 0.25*h {
		return nil
	}
	ya, yb := min(max(int(b.y0+0.15*h), 0), g.h), min(max(int(math.Ceil(b.y1-0.15*h)), 0), g.h)
	xa, xb := max(int(b.x0), 0), min(int(math.Ceil(b.x1)), g.w)
	if yb <= ya || xb <= xa {
		return nil
	}
	var hist [256]int
	lo, hi := uint8(255), uint8(0)
	for y := ya; y < yb; y++ {
		for x := xa; x < xb; x++ {
			v := at(x, y)
			hist[v]++
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if int(hi)-int(lo) < 60 {
		return nil
	}
	thr := otsu(&hist, (yb-ya)*(xb-xa))
	rule := ruleColumns(g, at, xa, xb, b.y0, b.y1, thr)
	inked := func(x, y0, y1 int) bool {
		if rule[x] {
			return false
		}
		for y := y0; y < y1; y++ {
			if at(x, y) < thr {
				return true
			}
		}
		return false
	}
	alike := func(o bounds) bool { return 0.5*h < o.h() && o.h() < 2*h } // a line of about this size
	away := func(o bounds) float64 { return math.Abs((o.y0+o.y1)/2 - (b.y0+b.y1)/2) }
	var cuts [][2]float64
	last := -1
	for x := xa; x < xb; x++ {
		if !inked(x, ya, yb) {
			continue
		}
		from, to := last+1, x // blank columns between two inked ones
		first := last < 0
		last = x
		if first || float64(x-from+1) <= gutterMin*h || float64(from)-b.x0 < 3*h {
			continue
		}
		left, right := 0, 0
		for j, o := range bs {
			if j == i || away(o) >= 25*h || !alike(o) {
				continue
			}
			if math.Abs(o.x0-float64(to)) < 0.6*h {
				left++
			}
			if math.Abs(o.x1-float64(from)) < 0.6*h {
				right++
			}
		}
		// both sides need a column of edges; the marker of a hanging indent has only one
		if left < 1 || right < 1 || left+right < 3 {
			continue
		}
		m := max(int(float64(to-from)*0.25), 1)
		sa, sb := from+m, to-m
		if sb <= sa {
			continue
		}
		clear, crossed := 0, 0
		for j, o := range bs {
			if j == i || away(o) > 4*h || !alike(o) {
				continue
			}
			if o.x1 <= float64(sa) || o.x0 >= float64(sb) {
				clear++
				continue
			}
			ra := min(max(int(o.y0+0.15*o.h()), 0), g.h)
			rb := min(max(int(math.Ceil(o.y1-0.15*o.h())), 0), g.h)
			hit := false
			for x := max(sa, 0); x < min(sb, g.w) && !hit; x++ {
				hit = inked(x, ra, rb)
			}
			if hit {
				crossed++
			} else {
				clear++
			}
		}
		if clear >= 2 && (crossed == 0 || crossed == 1 && clear >= 3) {
			cuts = append(cuts, [2]float64{float64(from), float64(to)})
		}
	}
	return cuts
}

// ruleColumns are the columns of a printed vertical rule crossing a line: a thin stroke, inked down
// the whole line and on above and below it, between blank columns. It belongs to the gutter; the
// stems of letters stop at the line.
func ruleColumns(g *pic, at func(x, y int) uint8, xa, xb int, y0, y1 float64, thr uint8) map[int]bool {
	h := y1 - y0
	band := int(math.Ceil(0.35 * h))
	top, bottom := int(y0), int(math.Ceil(y1))
	ink := func(x, from, to int) float64 {
		from, to = min(max(from, 0), g.h), min(max(to, 0), g.h)
		if to <= from || x < 0 || x >= g.w {
			return 0
		}
		n := 0
		for y := from; y < to; y++ {
			if at(x, y) < thr {
				n++
			}
		}
		return float64(n) / float64(to-from)
	}
	solid := func(x int) bool {
		return ink(x, top, bottom) >= 0.9 && ink(x, top-band, top) >= 0.8 && ink(x, bottom, bottom+band) >= 0.8
	}
	blank := func(from, to int) bool {
		n := 0
		for x := from; x < to; x++ {
			if ink(x, top, bottom) < 0.1 {
				n++
			}
		}
		return 2*n >= to-from
	}
	widest, flank := max(int(math.Ceil(0.15*h)), 3), max(int(math.Ceil(0.25*h)), 3)
	pad := max(int(math.Ceil(0.06*h)), 2) // the stroke's soft edges
	out := map[int]bool{}
	for x := xa; x < xb; x++ {
		if !solid(x) {
			continue
		}
		start := x
		for x < xb && solid(x) {
			x++
		}
		if x-start <= widest && blank(start-flank, start) && blank(x, x+flank) {
			for k := start - pad; k < x+pad; k++ {
				out[k] = true
			}
		}
	}
	return out
}

// majority is the group most lines belong to.
func majority(group []int) int {
	var n [4]float64
	for _, g := range group {
		n[g]++
	}
	return largest(n)
}

func isLatin(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0xc0 && c <= 0x24f && unicode.IsLetter(c)
}

func count(s string, is func(rune) bool) int {
	n := 0
	for _, c := range s {
		if is(c) {
			n++
		}
	}
	return n
}

func latinLetters(s string) int { return count(s, isLatin) }

func isCyrillic(c rune) bool { return c >= 0x400 && c <= 0x4ff }

func pairs(from, to string) map[rune]rune {
	f, t := []rune(from), []rune(to)
	m := make(map[rune]rune, len(f))
	for i, c := range f {
		if _, ok := m[c]; !ok && i < len(t) {
			m[c] = t[i]
		}
	}
	return m
}

var (
	// characters of other scripts that look like a Latin letter: Cyrillic and Greek, then what the
	// recognizers write into Latin lines besides ("REPՍBLQՍE")
	toLatin = pairs("аеорсухкіјѕԁԛԝАВЕКМНОРСТХІЈЅΑΒΕΖΗΙΚΜΝΟΡΤΥΧοαν"+"ՍսՕօոհցզաԼՏนทรอบ๐ບນຣ໐၀ဝ",
		"aeopcyxkijsdqwABEKMHOPCTXIJSABEZHIKMNOPTYXoav"+"UuOonhgqwLSunsououusooo")
	// the other way, for a Cyrillic word written partly in Latin
	toCyrillic = pairs("aceopxyiABCEHKMOPTXYIΑΒΓΕΗΚΜΟΠΡΤΧαο", "асеорхуіАВСЕНКМОРТХУІАВГЕНКМОПРТХао")
	// the zero of each script's digits
	zeros = []rune{0x0660, 0x06f0, 0x0966, 0x09e6, 0x0a66, 0x0ae6, 0x0b66, 0x0be6, 0x0c66, 0x0ce6, 0x0d66, 0x0de6,
		0x0e50, 0x0ed0, 0x0f20, 0x1040, 0x1090, 0x17e0}
)

// latinFor is the Latin letter c stands for in a Latin word; small Cyrillic т н м п г л only look
// Latin there.
func latinFor(c rune, upper bool) (rune, bool) {
	if l, ok := toLatin[c]; ok {
		return l, true
	}
	cased := func(l rune) (rune, bool) {
		if upper {
			return unicode.ToUpper(l), true
		}
		return l, true
	}
	switch c {
	case 'т':
		return cased('t')
	case 'н':
		return cased('h')
	case 'м':
		return cased('m')
	case 'п', 'л':
		return 'n', true
	case 'г':
		return 'r', true
	}
	return c, false
}

// cleanLatin puts characters of other scripts that only look like Latin letters right: in words
// that are Latin otherwise, and the other way in Cyrillic words. Lines of another script stay as
// they are.
func cleanLatin(text string) string {
	foreign := func(c rune) bool { return unicode.IsLetter(c) && !isLatin(c) }
	lat, oth := latinLetters(text), count(text, foreign)
	latinLine, cyrLine := lat > 0 && lat >= 2*oth, count(text, isCyrillic) > lat
	var out strings.Builder
	word := func(w string) {
		wl, wo := latinLetters(w), count(w, foreign)
		upper := count(w, unicode.IsUpper) > count(w, unicode.IsLower)
		greek := func(c rune) bool { return c >= 0x370 && c <= 0x3ff }
		cg, cyr := count(w, func(c rune) bool { return c >= 0x370 && c <= 0x4ff }), count(w, isCyrillic)
		allAlike, onlyAlike := wo > 0, true // Greek letters standing alone are real ("α = 0.05")
		for _, c := range w {
			if foreign(c) {
				if _, ok := latinFor(c, upper); !ok || greek(c) {
					allAlike = false
				}
			}
			if _, ok := toCyrillic[c]; unicode.IsLetter(c) && !isCyrillic(c) && !ok {
				onlyAlike = false
			}
		}
		foldCG := cg > 0 && wl >= cg
		fold := latinLine && wo > 0 && (wl >= wo || allAlike)
		cyrWord := cyr >= 2 && cyr > wl+(cg-cyr) || cyr >= 1 && cyrLine && onlyAlike
		for _, c := range w {
			switch {
			case cyrWord:
				if r, ok := toCyrillic[c]; ok {
					c = r
				}
			case fold || foldCG && c >= 0x370 && c <= 0x4ff:
				c, _ = latinFor(c, upper)
			}
			if latinLine {
				for _, z := range zeros {
					if c >= z && c < z+10 {
						c = '0' + c - z
						break
					}
				}
			}
			out.WriteRune(c)
		}
	}
	for {
		i := strings.IndexFunc(text, unicode.IsSpace)
		if i < 0 {
			word(text)
			return out.String()
		}
		word(text[:i])
		out.WriteByte(' ')
		_, n := utf8.DecodeRuneInString(text[i:])
		text = text[i+n:]
	}
}

func isAlnum(c rune) bool { return unicode.IsLetter(c) || unicode.IsNumber(c) }

// isShortToken: one short word ("1", "12", "x3").
func isShortToken(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && utf8.RuneCountInString(s) <= 6 && strings.IndexFunc(s, unicode.IsSpace) < 0 && strings.IndexFunc(s, isAlnum) >= 0
}

// nestedEchoes marks boxes the detector found again inside a longer line, whose text that line
// already has.
func nestedEchoes(qs []quad, read []reading) []bool {
	text := make([]string, len(read))
	for i, r := range read {
		text[i] = strings.Join(strings.Fields(r.text), "")
	}
	bs := boundsOf(qs)
	out := make([]bool, len(qs))
	for k, b := range bs {
		out[k] = text[k] != "" && slices.ContainsFunc(seq(len(qs)), func(j int) bool {
			o := bs[j]
			return j != k && b.x0 >= o.x0-2 && b.x1 <= o.x1+2 && b.y0 >= o.y0-2 && b.y1 <= o.y1+2 &&
				2*b.w() <= o.w() && strings.Contains(text[j], text[k])
		})
	}
	return out
}

// seq is 0 … n-1.
func seq(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i
	}
	return s
}

// rowBox is the box a short token at q would have as a faint candidate: as wide as it is, and as
// high as the line it stands beside. A lone character's own box comes out cut short.
func rowBox(q quad, qs []quad, p *pic) (quad, bool) {
	const pad = 0.35
	b := q.bounds()
	var rows []bounds
	for _, o := range qs {
		if r := o.bounds(); o != q && o.level() && r.w() >= 2*r.h() {
			rows = append(rows, r)
		}
	}
	row, ok := rowAt(rows, (b.y0+b.y1)/2)
	h := row.h()
	if !ok || b.w() > 2*h {
		return quad{}, false
	}
	cx, half := (b.x0+b.x1)/2, max(b.w()/2, 0.3*h)+pad*h
	return box(max(cx-half, 0), max(row.y0, 0), min(cx+half, float64(p.w)), min(row.y1, float64(p.h))), true
}

// inGutter: a short token at q stands between two columns, lines close on both sides (the line
// numbers of a patent), where it would join them.
func inGutter(q quad, qs []quad) bool {
	b := q.bounds()
	cy := (b.y0 + b.y1) / 2
	left, right := false, false
	for _, o := range qs {
		if o == q {
			continue
		}
		r := o.bounds()
		h := r.h()
		if r.w() < 2*h || cy < r.y0-2.5*h || cy > r.y1+2.5*h {
			continue
		}
		left = left || r.x1 <= b.x0+0.5*h && b.x0-r.x1 < h
		right = right || r.x0 >= b.x1-0.5*h && r.x0-b.x1 < h
	}
	return left && right
}

// isTableSymbol: what a table writes into a cell besides words (a dash for "none", "?", "*").
func isTableSymbol(r reading) bool {
	t := strings.TrimSpace(r.text)
	n := utf8.RuneCountInString(t)
	return r.conf >= 0.75 && n >= 1 && n <= 3 && strings.Trim(t, "-–—?*%#+=/~") == ""
}

// isJunk: a spot in a picture taken for text, without a letter or digit or one or two unsure ones.
func isJunk(r reading) bool {
	n := count(r.text, isAlnum)
	return n == 0 || n <= 2 && r.conf < 0.8
}
