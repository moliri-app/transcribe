// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Ported to Go from LiteParse (crates/liteparse/src/ocr/ocria/rec.rs, Apache License 2.0,
// LlamaIndex; see NOTICE).

package ocria

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/bidi"

	"github.com/moliri-app/transcribe/ocr"
)

// The groups of scripts, each with a recognizer of its own.
const (
	latin = iota
	cjk
	rtl
	world
)

var groups = [...]string{"latin", "cjk", "rtl", "world"}

const (
	routerH, routerW = 32, 512
	recMaxW          = 40 // widest line, in line heights
	recBucket        = 128
	recBatch         = 32
)

// reading is what a line says: its text, how sure the recognizer is (0–1), and from where to where
// each word reaches, as shares of the line's length (none for right-to-left script).
type reading struct {
	text  string
	conf  float64
	words [][2]float64
}

type recognizer struct {
	net    ocr.Net
	chars  []string
	h      int
	visual bool // reads right-to-left script in the order it stands, from the left
}

// strip is a line's crop in grey, h pixels high, in proportion.
func strip(p *pic, h, minW, maxW int) *pic {
	g := p.grey()
	w := min(max(int(round(float64(g.w)*float64(h)/float64(max(g.h, 1)))), minW), maxW)
	if g.h > h {
		return g.scaledArea(w, h)
	}
	return g.scaledLinear(w, h, false)
}

// read reads the crops, in batches of similar width as the models were tested with: what a line
// reads as depends a little on the width it is padded to.
func (r *recognizer) read(ctx context.Context, crops []*pic) ([]reading, error) {
	lines := make([]*pic, len(crops))
	order := make([]int, len(crops))
	for i, c := range crops {
		lines[i], order[i] = strip(c, r.h, 8, recMaxW*r.h), i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(lines[a].w, lines[b].w) })
	out := make([]reading, len(crops))
	for batch := range slices.Chunk(order, recBatch) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		w := (lines[batch[len(batch)-1]].w + recBucket - 1) / recBucket * recBucket
		x := make([]float32, len(batch)*r.h*w)
		for i := range x {
			x[i] = 1
		}
		for j, i := range batch {
			l := lines[i]
			for y := 0; y < r.h; y++ {
				for k, v := range l.pix[y*l.w : (y+1)*l.w] {
					x[(j*r.h+y)*w+k] = float32(float64(v)/127.5 - 1)
				}
			}
		}
		res, err := infer(r.net, []int64{int64(len(batch)), 1, int64(r.h), int64(w)}, x, "ids", "conf")
		if err != nil {
			return nil, fmt.Errorf("recognition: %w", err)
		}
		ids, conf := res[0].Int64, res[1].Float
		if len(res[0].Shape) != 2 || res[0].Shape[1] <= 0 || len(ids) != len(batch)*int(res[0].Shape[1]) || len(conf) != len(ids) {
			return nil, fmt.Errorf("recognition gave shape %v for %d lines", res[0].Shape, len(batch))
		}
		steps := int(res[0].Shape[1])
		for j, i := range batch {
			out[i] = r.decode(ids[j*steps:(j+1)*steps], conf[j*steps:(j+1)*steps], lines[i].w, max(1, w/steps))
		}
	}
	return out, nil
}

// decode turns the class of each step into text (CTC: 0 is none, repetitions count once); stride is
// how many of the line's w pixels a step covers.
func (r *recognizer) decode(ids []int64, conf []float32, w, stride int) reading {
	var text strings.Builder
	var spans [][2]int
	sum, n, prev, inWord := 0.0, 0, int64(0), false
	for k := range ids[:min(w/stride, len(ids))] {
		c := ids[k]
		if c != 0 && c != prev {
			if int(c) <= len(r.chars) && c > 0 {
				s := r.chars[c-1]
				text.WriteString(s)
				switch {
				case strings.TrimSpace(s) == "":
					inWord = false
				case inWord:
					spans[len(spans)-1][1] = k
				default:
					spans, inWord = append(spans, [2]int{k, k}), true
				}
			}
			sum, n = sum+float64(conf[k]), n+1
		}
		prev = c
	}
	out := reading{text: text.String()}
	if n > 0 {
		out.conf = sum / float64(n)
	}
	if r.visual && strings.IndexFunc(out.text, isRTL) >= 0 {
		out.text = logical(out.text)
		return out
	}
	// a character spans about a step on either side of the one it is seen at
	for _, s := range spans {
		out.words = append(out.words, [2]float64{
			float64(max(0, (s[0]-1)*stride)) / float64(w), float64(min(w, (s[1]+2)*stride)) / float64(w)})
	}
	return out
}

func isRTL(c rune) bool { return c >= 0x0590 && c <= 0x08ff || c >= 0xfb1d && c <= 0xfeff }

// logical puts a right-to-left line read from the left into the order one writes it in: its runs
// from the right, and within a run of right-to-left script its characters too.
func logical(s string) string {
	var p bidi.Paragraph
	if _, err := p.SetString(s, bidi.DefaultDirection(bidi.RightToLeft)); err != nil {
		return s
	}
	o, err := p.Order()
	if err != nil {
		return s
	}
	var out strings.Builder
	for i := o.NumRuns() - 1; i >= 0; i-- {
		run := o.Run(i)
		if run.Direction() == bidi.RightToLeft {
			out.WriteString(bidi.ReverseString(run.String()))
		} else {
			out.WriteString(run.String())
		}
	}
	return out.String()
}

// routed is what the router says of a page: the group of each line, each group's part of the
// text, and how the text stands (upright, turned by 90°, 180°, 270°; parts too).
type routed struct {
	group  []int
	share  [4]float64
	stands [4]float64
	flip   bool // upside down
}

func softmax(z []float32) [4]float64 {
	top := slices.Max(z)
	var p [4]float64
	sum := 0.0
	for i, v := range z {
		p[i] = math.Exp(float64(v - top))
		sum += p[i]
	}
	for i := range p {
		p[i] /= sum
	}
	return p
}

func largest(p [4]float64) int {
	best := 0
	for i, v := range p {
		if v > p[best] {
			best = i
		}
	}
	return best
}

// route asks for the script of every line and how it stands. A line follows the page's main script
// unless the router is sure of another.
func (m *models) route(ctx context.Context, crops []*pic) (routed, error) {
	out := routed{stands: [4]float64{1}}
	if len(crops) == 0 {
		return out, nil
	}
	out.stands = [4]float64{}
	var scripts [][4]float64
	total := 0.0
	for part := range slices.Chunk(crops, 64) {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		x := make([]float32, 0, len(part)*routerH*routerW)
		for _, c := range part {
			g := strip(c, routerH, 8, math.MaxInt32)
			for y := 0; y < routerH; y++ {
				for k := 0; k < routerW; k++ { // a short line is repeated
					x = append(x, float32(g.pix[y*g.w+k%g.w])/127.5-1)
				}
			}
		}
		res, err := infer(m.router, []int64{int64(len(part)), 1, routerH, routerW}, x, "group", "flip")
		if err != nil {
			return out, fmt.Errorf("router: %w", err)
		}
		g, f := res[0].Float, res[1].Float
		dim := len(f) / len(part)
		if len(g) != 4*len(part) || dim != 2 && dim != 4 {
			return out, fmt.Errorf("router gave shapes %v, %v for %d lines", res[0].Shape, res[1].Shape, len(part))
		}
		for j, c := range part {
			p, o := softmax(g[j*4:j*4+4]), softmax(f[j*dim:(j+1)*dim])
			if dim == 2 {
				o = [4]float64{o[0], 0, o[1], 0}
			}
			scripts = append(scripts, p)
			total += float64(c.w)
			for k := range p {
				out.share[k] += p[k] * float64(c.w)
				out.stands[k] += o[k] * float64(c.w)
			}
		}
	}
	for k := range out.share {
		out.share[k] /= total
		out.stands[k] /= total
	}
	page := largest(out.share)
	if out.share[page] <= 0.65 {
		page = latin
	}
	for i, p := range scripts {
		own := largest(p)
		if p[own] <= 0.9 || crops[i].w < 4*crops[i].h {
			own = page
		}
		out.group = append(out.group, own)
	}
	out.flip = len(crops) >= 3 && out.stands[2] > 0.7
	return out, nil
}

// inScript counts the characters of text that belong to a group's scripts.
func inScript(group int, text string) int {
	n := 0
	in := func(c rune, ranges ...rune) bool {
		for i := 0; i < len(ranges); i += 2 {
			if c >= ranges[i] && c <= ranges[i+1] {
				return true
			}
		}
		return false
	}
	for _, c := range text {
		ok := false
		switch group {
		case latin:
			ok = c < 128 && unicode.IsLetter(c) || in(c, 0xc0, 0x24f, 0x370, 0x4ff)
		case cjk:
			ok = in(c, 0x3040, 0x30ff, 0x3400, 0x9fff, 0xac00, 0xd7af, 0xf900, 0xfaff)
		case rtl:
			ok = in(c, 0x590, 0x8ff, 0xfb1d, 0xfdff, 0xfe70, 0xfeff)
		default: // Indic, Thai and Lao, Tibetan and Myanmar, Georgian, Armenian, Ethiopic, Khmer
			ok = in(c, 0x900, 0xdff, 0xe00, 0xeff, 0xf00, 0x109f, 0x10a0, 0x10ff, 0x530, 0x58f, 0x1200, 0x139f, 0x1780, 0x17ff)
		}
		if ok {
			n++
		}
	}
	return n
}
