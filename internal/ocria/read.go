// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Ported to Go from LiteParse (crates/liteparse/src/ocr/ocria/mod.rs, Apache License 2.0,
// LlamaIndex; see NOTICE).

package ocria

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/ocr"
)

// models are the loaded networks.
type models struct {
	det, router ocr.Net
	detMin      float32
	recs        [len(groups)]*recognizer
}

func (m *models) close() {
	for _, n := range []ocr.Net{m.det, m.router} {
		if n != nil {
			n.Close()
		}
	}
	for _, r := range m.recs {
		if r != nil {
			r.net.Close()
		}
	}
}

// line is a line read: where it is in the image it was read in, and what it says.
type line struct {
	quad
	reading
}

// page is what was read of an image, in the frame the text stands upright in: the image turned
// counter-clockwise by a quarter (sideways) and then upside down (flip).
type page struct {
	lines          []line
	sideways, flip bool
}

// The thresholds of looking at a page a quarter turn round; LiteParse's.
const (
	garbledConf  = 0.56 // a page read no more surely than this …
	garbledBoxes = 4    // … from so many boxes …
	garbledLong  = 0.45 // … of which at most this share are long lines is tried turned
	garbledGain  = 0.15 // and kept turned when it reads this much better
	routerGain   = 0.08 // … or this, when the router says it lies on its side
	sparseLong   = 5    // so is a page with no more long lines than this

	faintConf = 0.9 // a faint single character counts only when read this surely
)

func meanConf(rs []reading) float64 {
	sum, n := 0.0, 0.0
	for _, r := range rs {
		c := float64(max(utf8.RuneCountInString(strings.TrimSpace(r.text)), 1))
		sum, n = sum+r.conf*c, n+c
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

// readPage finds and reads the lines of the image.
func (m *models) readPage(ctx context.Context, img *pic) (*page, error) {
	lines, faint, err := m.detect(img)
	if err != nil {
		return nil, err
	}
	work := img
	out := &page{}
	var flip *bool // which way up, settled by the sample of a turned page
	if tall := mostlyTall(lines); looksSideways(lines) || tall {
		t := img.turned(1)
		tl, _, err := m.detect(t)
		if err != nil {
			return nil, err
		}
		// a table of numbers has few long lines too, and turned, each of its columns looks like one:
		// turned, the page must also read better
		longer, gain := longLines(tl) > 2*longLines(lines)+5, 0.1
		if longer {
			gain = 0.05
		}
		if longer || tall {
			ct, f, err := m.sample(ctx, t, tl)
			if err != nil {
				return nil, err
			}
			c, _, err := m.sample(ctx, img, lines)
			if err != nil {
				return nil, err
			}
			if ct > c+gain {
				work, lines, faint, out.sideways, flip = t, tl, nil, true, &f
			}
		}
	}
	lines = splitGutters(work, lines)
	r, err := m.read(ctx, work, lines, flip)
	if err != nil {
		return nil, err
	}
	if !out.sideways {
		byRouter := r.stands[1]+r.stands[3] > 0.55
		long := longLines(lines)
		garbled := len(lines) >= garbledBoxes && meanConf(r.read) < garbledConf && float64(long) <= garbledLong*float64(len(lines))
		if byRouter || garbled || long <= sparseLong {
			t := img.turned(1)
			try := byRouter || garbled
			if !try {
				coarse, _, _, err := m.detectAt(t, detSide)
				if err != nil {
					return nil, err
				}
				try = longLines(coarse) > 2*long+5
			}
			if try {
				tl, _, err := m.detect(t)
				if err != nil {
					return nil, err
				}
				ct, f, err := m.sample(ctx, t, tl)
				if err != nil {
					return nil, err
				}
				gain := garbledGain
				if byRouter {
					gain = routerGain
				}
				if ct > meanConf(r.read)+gain {
					work, lines, faint, out.sideways = t, splitGutters(t, tl), nil, true
					if r, err = m.read(ctx, work, lines, &f); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	out.flip = r.flip
	upright := !out.flip && !out.sideways
	pageRec := m.recs[r.main]

	if upright { // a short token that reads as junk: again, as high as its row
		var at []int
		var again []quad
		for i, q := range lines {
			if isJunk(r.read[i]) {
				if b, ok := rowBox(q, lines, work); ok {
					at, again = append(at, i), append(again, b)
				}
			}
		}
		res, err := pageRec.read(ctx, crops(work, again))
		if err != nil {
			return nil, err
		}
		for k, i := range at {
			n := reading{text: cleanLatin(res[k].text), conf: res[k].conf}
			if n.conf > r.read[i].conf && (!isJunk(n) && isShortToken(n.text) || isTableSymbol(n)) && !inGutter(lines[i], lines) {
				r.read[i] = n
			}
		}
	}
	var kept []line
	var found []quad
	for i, echo := range nestedEchoes(lines, r.read) {
		if !echo {
			kept, found = append(kept, line{lines[i], r.read[i]}), append(found, lines[i])
		}
	}
	for _, l := range kept {
		if isJunk(l.reading) {
			_, inRow := rowBox(l.quad, found, work)
			if !upright || !isTableSymbol(l.reading) || !inRow || inGutter(l.quad, found) {
				continue
			}
		}
		out.lines = append(out.lines, l)
	}
	if !out.flip {
		res, err := pageRec.read(ctx, crops(work, faint))
		if err != nil {
			return nil, err
		}
		for i, q := range faint {
			n := reading{text: cleanLatin(res[i].text), conf: res[i].conf}
			if (n.conf >= faintConf && isShortToken(n.text) || isTableSymbol(n)) && !inGutter(q, found) {
				out.lines = append(out.lines, line{q, n})
			}
		}
	}
	return out, nil
}

// sample reads the widest lines: how surely, and whether they stand upside down.
func (m *models) sample(ctx context.Context, p *pic, lines []quad) (float64, bool, error) {
	if len(lines) == 0 {
		return 0, false, nil
	}
	wide := slices.Clone(lines)
	slices.SortStableFunc(wide, func(a, b quad) int { return cmp.Compare(b.bounds().w(), a.bounds().w()) })
	r, err := m.read(ctx, p, wide[:min(len(wide), 24)], nil)
	return meanConf(r.read), r.flip, err
}

// pageRead is what each line of a page says, the group of scripts most are in, and how they stand.
type pageRead struct {
	read   []reading
	main   int
	flip   bool
	stands [4]float64
}

// The thresholds of reading lines again with the recognizer of another script; LiteParse's.
const (
	keepConf    = 0.75 // read this surely, a line keeps its reading
	rescueConf  = 0.75 // a Latin page read less surely is tried in the scripts …
	rescueShare = 0.2  // … the router saw this much of …
	rescueGain  = 0.15 // … and changes to one that reads this much better
	lineShare   = 0.15 // the same for single lines
	lineConf    = 0.8
	lineGain    = 0.1
)

// read reads the lines, each with the recognizer of its script; flip says whether the page is
// upside down, nil lets the router decide.
func (m *models) read(ctx context.Context, p *pic, lines []quad, flip *bool) (pageRead, error) {
	cs := crops(p, lines)
	ro, err := m.route(ctx, cs)
	if err != nil {
		return pageRead{}, err
	}
	out := pageRead{read: make([]reading, len(cs)), flip: ro.flip, stands: ro.stands}
	if len(cs) == 0 {
		return out, nil
	}
	if flip != nil {
		out.flip = *flip
	}
	if out.flip {
		for i := range cs {
			cs[i] = cs[i].turned(2)
		}
	}
	group := ro.group
	with := func(g int, at []int) ([]reading, error) {
		sub := make([]*pic, len(at))
		for k, i := range at {
			sub[k] = cs[i]
		}
		return m.recs[g].read(ctx, sub)
	}
	where := func(is func(g int) bool) (at []int) {
		for i, g := range group {
			if is(g) {
				at = append(at, i)
			}
		}
		return at
	}
	for g := range m.recs {
		at := where(func(x int) bool { return x == g })
		res, err := with(g, at)
		if err != nil {
			return out, err
		}
		for k, i := range at {
			out.read[i] = res[k]
		}
	}
	out.main = majority(group)
	if out.main == latin {
		if err := m.rescue(&out, group, ro.share, where, with); err != nil {
			return out, err
		}
	}
	// lines sent elsewhere than most: the page's recognizer reads them too, and another script must
	// win clearly
	odd := where(func(g int) bool { return g != out.main })
	res, err := with(out.main, odd)
	if err != nil {
		return out, err
	}
	for k, i := range odd {
		own := out.read[i]
		n := inScript(group[i], own.text)
		stands := own.conf >= keepConf && n >= 2 && n > latinLetters(own.text)
		if !stands && (own.conf < res[k].conf+0.1 || n < 3) {
			out.read[i] = res[k]
		}
	}
	for i := range out.read {
		out.read[i].text = cleanLatin(out.read[i].text)
	}
	return out, nil
}

// rescue reads the lines of a page taken for Latin again with the recognizers of the scripts the
// router saw a fair share of: another script reads as plausible Latin, only less surely.
func (m *models) rescue(out *pageRead, group []int, share [4]float64, where func(func(int) bool) []int, with func(int, []int) ([]reading, error)) error {
	isLatinGroup := func(g int) bool { return g == latin }
	mean := func(rs []reading) float64 {
		sum := 0.0
		for _, r := range rs {
			sum += r.conf
		}
		return sum / float64(max(len(rs), 1))
	}
	at := where(isLatinGroup)
	own := make([]reading, len(at))
	for k, i := range at {
		own[k] = out.read[i]
	}
	if conf := mean(own); conf < rescueConf {
		best, bar := latin, conf+rescueGain
		for g := cjk; g <= world; g++ {
			if share[g] < rescueShare {
				continue
			}
			res, err := with(g, at[:min(len(at), 40)])
			if err != nil {
				return err
			}
			if c := mean(res); c >= bar {
				best, bar = g, c
			}
		}
		if best != latin {
			res, err := with(best, at)
			if err != nil {
				return err
			}
			for k, i := range at { // a page in two languages keeps its sure Latin lines
				if own[k].conf < keepConf || own[k].conf < res[k].conf {
					out.read[i], group[i] = res[k], best
				}
			}
			out.main = best
			return nil
		}
	}
	for g := cjk; g <= world; g++ {
		if share[g] < lineShare {
			continue
		}
		at := where(isLatinGroup)
		res, err := with(g, at)
		if err != nil {
			return err
		}
		for k, i := range at {
			n := inScript(g, res[k].text)
			if res[k].conf >= out.read[i].conf+lineGain && res[k].conf >= lineConf && n >= 3 && n > latinLetters(res[k].text) {
				out.read[i], group[i] = res[k], g
			}
		}
	}
	return nil
}
