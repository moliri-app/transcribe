// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package ocria reads images with OCRia nano, LlamaIndex's small models for text recognition, the
// way LlamaIndex's own tool LiteParse runs them: one network finds the lines, one tells their
// script, and one of four reads them.
//
// The models are not open source. Their licence (License) allows research, personal use and use by
// organisations under 2 million dollars in both yearly revenue and funding, and not in software
// that competes with LlamaIndex. They are therefore neither shipped nor hosted with the app: the
// user downloads them from LlamaIndex after accepting the licence. Only the app's own pages read
// with them. The engine other programs import (package ocr and its neighbours) and the interface
// for other programs (/api/ocr) do not know this package.
package ocria

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/ocr"
)

// ID is the engine's in the app's settings and reading options.
const ID = "ocria"

// Engine reads with the models in Dir. It never downloads them.
type Engine struct {
	Nets ocr.Nets
	Dir  string

	mu      sync.Mutex // one reading at a time
	m       *models
	threads int
}

func (e *Engine) Info() ocr.Info {
	i := ocr.Info{ID: ID, Name: "OCRia nano", Version: Version, Layouts: []string{"auto"}, Boxes: "words",
		Languages: []string{}, Download: []string{}}
	if len(Missing(e.Dir)) > 0 {
		return i
	}
	i.Languages = []string{ocr.ScriptLatin, ocr.ScriptCyrillic}
	i.Usable, i.Ready = true, e.Nets.Installed()
	return i
}

// ByChoice: the automatic choice never takes it.
func (e *Engine) ByChoice() bool { return true }

// Clean: the models tell the script themselves, so neither languages nor layout matter.
func (e *Engine) Clean(o ocr.Options) (ocr.Options, error) {
	return ocr.Options{Layout: "auto"}, nil
}

// Close frees the models, so that their files can be removed.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.m != nil {
		e.m.close()
		e.m = nil
	}
}

func (e *Engine) Read(ctx context.Context, path string, o ocr.Options, threads int) (*ocr.Result, error) {
	img, err := openPic(path)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.m != nil && e.threads != threads {
		e.m.close()
		e.m = nil
	}
	if e.m == nil {
		m, err := load(ctx, e.Nets, e.Dir, threads)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: OCRia nano: %v", ocr.ErrUnavailable, err)
		}
		e.m, e.threads = m, threads
	}
	p, err := e.m.readPage(ctx, img)
	if err != nil {
		return nil, err
	}
	return &ocr.Result{Engine: "ocria-nano-" + Version, Layout: "auto", Pages: []ocr.Page{p.result(img.w, img.h)}}, nil
}

func load(ctx context.Context, nets ocr.Nets, dir string, threads int) (_ *models, err error) {
	if miss := Missing(dir); len(miss) > 0 {
		return nil, fmt.Errorf("%s is missing", miss[0].Name)
	}
	m := &models{detMin: detDefault}
	defer func() {
		if err != nil {
			m.close()
		}
	}()
	var det struct {
		Thresh *float32 `json:"thresh"`
	}
	if err := readJSON(dir, "det.meta.json", &det); err != nil {
		return nil, err
	}
	if det.Thresh != nil {
		m.detMin = *det.Thresh
	}
	if m.det, err = nets.Open(ctx, filepath.Join(dir, "det.onnx"), threads); err != nil {
		return nil, err
	}
	if m.router, err = nets.Open(ctx, filepath.Join(dir, "router.onnx"), threads); err != nil {
		return nil, err
	}
	for g, name := range groups {
		meta := struct {
			Visual bool `json:"visual_rtl"`
			H      int  `json:"input_h"`
		}{H: 48}
		r := &recognizer{}
		if err := readJSON(dir, "rec_"+name+".meta.json", &meta); err != nil {
			return nil, err
		}
		if err := readJSON(dir, "rec_"+name+".charset.json", &r.chars); err != nil {
			return nil, err
		}
		r.h, r.visual = meta.H, meta.Visual
		if r.net, err = nets.Open(ctx, filepath.Join(dir, recFile(name)), threads); err != nil {
			return nil, err
		}
		m.recs[g] = r
	}
	return m, nil
}

func readJSON(dir, name string, to any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, to); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// result is the page in the app's format, w×h being the size of the image as delivered.
func (p *page) result(w, h int) ocr.Page {
	out := ocr.Page{Width: w, Height: h, Lines: []ocr.Line{}}
	if p.sideways {
		out.Rotation, w, h = 90, h, w
	}
	if p.flip {
		out.Rotation += 180
	}
	// rows are made in the frame the text stands upright in
	pieces := make([]ocr.Line, 0, len(p.lines))
	for _, l := range p.lines {
		q := l.quad
		if cw, ch := q.size(); ch >= 1.5*cw {
			q = quad{q[1], q[2], q[3], q[0]} // read lying down (crop)
		}
		if p.flip {
			for i, c := range q {
				q[i] = point{float64(w) - c[0], float64(h) - c[1]}
			}
			q = quad{q[2], q[3], q[0], q[1]}
		}
		pieces = append(pieces, ocr.Line{BBox: boxOf(q.bounds(), w, h), Words: words(l.reading, q, w, h)})
	}
	inRows(pieces)
	out.Lines = ocr.JoinRows(pieces)
	back := func(b ocr.Box) ocr.Box {
		if p.flip {
			b[0], b[1] = w-b[0]-b[2], h-b[1]-b[3]
		}
		if p.sideways { // the delivered image is h wide
			b = ocr.Box{h - b[1] - b[3], b[0], b[3], b[2]}
		}
		return b
	}
	for i := range out.Lines {
		l := &out.Lines[i]
		l.BBox = back(l.BBox)
		for k := range l.Words {
			l.Words[k].BBox = back(l.Words[k].BBox)
		}
	}
	return out
}

func boxOf(b bounds, w, h int) ocr.Box {
	x0, y0 := min(max(int(b.x0), 0), w-1), min(max(int(b.y0), 0), h-1)
	x1, y1 := min(max(int(math.Ceil(b.x1)), x0+1), w), min(max(int(math.Ceil(b.y1)), y0+1), h)
	return ocr.Box{x0, y0, x1 - x0, y1 - y0}
}

// words are the words of a line, each with its part of the line's box: where the recognizer saw it,
// else by its share of the characters.
func words(r reading, q quad, w, h int) []ocr.Word {
	ws := strings.Fields(r.text)
	spans := r.words
	if len(spans) != len(ws) {
		n, at := max(utf8.RuneCountInString(strings.Join(ws, " ")), 1), 0
		spans = make([][2]float64, len(ws))
		for i, s := range ws {
			l := utf8.RuneCountInString(s)
			spans[i] = [2]float64{float64(at) / float64(n), float64(at+l) / float64(n)}
			at += l + 1
		}
		if strings.IndexFunc(r.text, isRTL) >= 0 {
			for i, s := range spans {
				spans[i] = [2]float64{1 - s[1], 1 - s[0]}
			}
		}
	}
	line := boxOf(q.bounds(), w, h)
	at := func(a, b point, f float64) point { return point{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f} }
	out := make([]ocr.Word, len(ws))
	for i, s := range spans {
		b := boxOf(quad{at(q[0], q[1], s[0]), at(q[0], q[1], s[1]), at(q[3], q[2], s[1]), at(q[3], q[2], s[0])}.bounds(), w, h)
		x1, y1 := min(b[0]+b[2], line[0]+line[2]), min(b[1]+b[3], line[1]+line[3])
		x0, y0 := min(max(b[0], line[0]), x1-1), min(max(b[1], line[1]), y1-1)
		p := math.Round(r.conf*1000) / 1000
		out[i] = ocr.Word{W: ws[i], BBox: ocr.Box{x0, y0, x1 - x0, y1 - y0}, P: &p}
	}
	return out
}

// inRows sorts the pieces of a page by row and within a row from the left.
func inRows(ps []ocr.Line) {
	mid := func(l ocr.Line) int { return 2*l.BBox[1] + l.BBox[3] } // twice the middle
	slices.SortStableFunc(ps, func(a, b ocr.Line) int { return cmp.Compare(mid(a), mid(b)) })
	for from := 0; from < len(ps); {
		to := from + 1
		for to < len(ps) && mid(ps[to])-mid(ps[from]) < min(ps[from].BBox[3], ps[to].BBox[3]) {
			to++
		}
		slices.SortStableFunc(ps[from:to], func(a, b ocr.Line) int { return cmp.Compare(a.BBox[0], b.BBox[0]) })
		from = to
	}
}
