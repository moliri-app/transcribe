// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Net is one loaded ONNX model with one float input and one float output (ort).
type Net interface {
	Run(input []float32, shape []int64) ([]float32, []int64, error)
	Close()
}

// Tensor is one named input or output of a MultiNet: float or integer values (one of the two) in
// the given shape.
type Tensor struct {
	Name  string
	Float []float32
	Int64 []int64
	Shape []int64
}

// MultiNet is a Net with several inputs and outputs, of integers too (the layout model); the Nets of
// the app's runtime give such Nets.
type MultiNet interface {
	RunAll(inputs []Tensor, outputs []string) ([]Tensor, error)
}

// Nets loads ONNX models on the runtime of the app.
type Nets interface {
	// Installed reports whether the runtime is there, nothing left to download.
	Installed() bool
	// Open loads the model at path, after the runtime (downloading it when missing). threads
	// bounds the cores one run uses (0: the runtime's default).
	Open(ctx context.Context, path string, threads int) (Net, error)
	// GPU reports whether the models run on the graphics card; before the first one is loaded,
	// whether they would.
	GPU() bool
}

// PPOCR reads with PaddleOCR's PP-OCR models (Apache 2.0), PP-OCRv6 or PP-OCRv5 (PPOCRModels), the
// way RapidOCR runs them: detection finds the lines, recognition reads each, the columns of its
// characters place the words. Latin script is read by the chosen model, Cyrillic, Greek and
// Japanese by a recognition model of their own behind the same detection (ppocr_scripts.go); a
// request naming several scripts reads each line with the model that reads it most confidently.
// The models are downloaded on first use; they run on the app's ONNX
// runtime, on the graphics card when the app uses it. Lines of one row become one line of the
// result. Results name the model: "onnx:ppocr-v6-small".
type PPOCR struct {
	Nets     Nets
	ModelDir string
	// Fetch downloads one model file into ModelDir; nil = only installed models are used.
	Fetch func(ctx context.Context, file string) error
	// Model gives the ID of the model to read with (PPOCRModels), asked at every reading; nil, ""
	// or an unknown ID = DefaultPPOCRModel.
	Model func() string
	// Straighten gives the corrections of photographed pages to make (ppocr_page.go), asked at
	// every reading; nil = DefaultStraighten.
	Straighten func() Straighten
	// RegionMin and TableMin, when above 0, replace regionThreshold and tableThreshold (for the
	// benchmark).
	RegionMin, TableMin float64

	mu         sync.Mutex // one reading at a time
	det        Net
	recs       map[string]*recModel // the loaded recognition models, by file
	ori, uvdoc Net                  // the page's orientation and unwarping, loaded when first needed
	layout     Net                  // the page's regions (ppocr_layout.go), loaded when first asked for
	table      Net                  // the tables' cells (ppocr_table.go), loaded when first needed
	loaded     string               // ID of the model whose detection is loaded
	threads    int
}

// recModel is one loaded recognition model.
type recModel struct {
	net   Net
	chars []string // its alphabet, blank first
	latin []int    // latinClasses of a multi-script alphabet
}

// reader reads one script with a loaded recognition model.
type reader struct {
	script   string
	chars    []string
	allowed  []int   // the classes a reading may give (latinClasses); nil = all
	spaceGap float64 // withSpaces' factor; 0 = the model's spaces only
}

// model is the model to read with.
func (p *PPOCR) model() PPOCRModel {
	if p.Model != nil {
		if m, ok := PPOCRModelOf(p.Model()); ok {
			return m
		}
	}
	m, _ := PPOCRModelOf("")
	return m
}

func (p *PPOCR) haveAll(files []string) bool {
	for _, f := range files {
		if !p.have(f) {
			return false
		}
	}
	return true
}

func (p *PPOCR) have(file string) bool {
	st, err := os.Stat(filepath.Join(p.ModelDir, file))
	return err == nil && st.Size() > 0
}

func (p *PPOCR) Info() Info {
	m := p.model()
	info := Info{ID: "onnx", Name: m.Name, Layouts: []string{"auto"}, Boxes: "words", Languages: []string{}, Structure: true}
	for _, s := range PPOCRScripts {
		switch {
		case p.haveAll(m.ScriptFiles(s)):
			info.Languages = append(info.Languages, s)
		case p.Fetch != nil:
			info.Download = append(info.Download, s)
		}
	}
	have := p.haveAll(m.Files())
	info.Usable = p.Nets != nil && (len(info.Languages) > 0 || p.Fetch != nil)
	info.Ready = info.Usable && have && p.Nets.Installed()
	if p.Nets != nil {
		info.GPU = p.Nets.GPU()
	} else {
		info.Error = "no ONNX runtime"
	}
	return info
}

// Clean accepts the scripts (PPOCRScripts: "latin", "cyrillic", …) and Tesseract's names of the
// languages written in them ("deu", "eng+rus", "jpn", …), and gives the scripts ("latin+cyrillic");
// the layouts of Tesseract are accepted too and make no difference here.
func (p *PPOCR) Clean(o Options) (Options, error) {
	scripts, err := scriptsOf(o.Languages)
	if err != nil {
		return o, err
	}
	layout := strings.ToLower(strings.TrimSpace(o.Layout))
	if _, ok := Layouts[layout]; layout != "" && !ok {
		return o, fmt.Errorf("%w: layout must be auto, lines, block or sparse, not %q", ErrOptions, o.Layout)
	}
	return Options{Languages: strings.Join(scripts, "+"), Layout: "auto", Structure: o.Structure}, nil
}

// load fetches the files of the model that reading the scripts needs and are missing, and loads
// detection and the scripts' recognition (again when the model or threads change).
func (p *PPOCR) load(ctx context.Context, m PPOCRModel, scripts []string, threads int) error {
	if p.Nets == nil {
		return errors.New("no ONNX runtime")
	}
	for _, s := range scripts {
		for _, f := range m.ScriptFiles(s) {
			if p.have(f) {
				continue
			}
			if p.Fetch == nil {
				return fmt.Errorf("model %s is not installed", f)
			}
			if err := p.Fetch(ctx, f); err != nil {
				return fmt.Errorf("model %s: %w", f, err)
			}
		}
	}
	if p.det != nil && (p.loaded != m.ID || p.threads != threads) {
		p.close()
	}
	if p.det == nil {
		det, err := p.Nets.Open(ctx, filepath.Join(p.ModelDir, m.det.file), threads)
		if err != nil {
			return err
		}
		p.det, p.threads, p.loaded = det, threads, m.ID
	}
	for _, s := range scripts {
		r := m.recOf(s)
		if p.recs[r.file] != nil {
			continue
		}
		chars, err := p.alphabet(r)
		if err != nil {
			return err
		}
		net, err := p.Nets.Open(ctx, filepath.Join(p.ModelDir, r.file), threads)
		if err != nil {
			return err
		}
		rm := &recModel{net: net, chars: chars}
		if r.multiScript {
			rm.latin = latinClasses(chars)
		}
		if p.recs == nil {
			p.recs = map[string]*recModel{}
		}
		p.recs[r.file] = rm
	}
	return nil
}

// recGroup is one loaded recognition model and the scripts it reads in a request.
type recGroup struct {
	rec     *recModel
	readers []reader
}

// groups are the recognition models that read the scripts, each once.
func (p *PPOCR) groups(m PPOCRModel, scripts []string) []recGroup {
	var out []recGroup
	for _, s := range scripts {
		rm := p.recs[m.recOf(s).file]
		rd := reader{script: s, chars: rm.chars}
		if s == ScriptLatin && rm.latin != nil {
			rd.allowed, rd.spaceGap = rm.latin, spaceGap
		}
		i := slices.IndexFunc(out, func(g recGroup) bool { return g.rec == rm })
		if i < 0 {
			out = append(out, recGroup{rec: rm})
			i = len(out) - 1
		}
		out[i].readers = append(out[i].readers, rd)
	}
	return out
}

func (p *PPOCR) close() {
	for _, n := range []Net{p.det, p.ori, p.uvdoc, p.layout, p.table} {
		if n != nil {
			n.Close()
		}
	}
	for _, r := range p.recs {
		r.net.Close()
	}
	p.det, p.recs, p.ori, p.uvdoc, p.layout, p.table, p.loaded = nil, nil, nil, nil, nil, nil, ""
}

// Read recognises the text of the image at path. The first reading downloads the models.
func (p *PPOCR) Read(ctx context.Context, path string, o Options, threads int) (*Result, error) {
	img, err := decodeImage(path)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.model()
	scripts, err := scriptsOf(o.Languages)
	if err != nil {
		return nil, err
	}
	if err := p.load(ctx, m, scripts, threads); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s: %v", ErrUnavailable, m.Name, err)
	}
	work, fix, err := p.fixPage(ctx, img, p.straighten())
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s: %v", ErrUnavailable, m.Name, err)
	}
	parts, columns, err := p.read(ctx, work, m.det, p.groups(m, scripts), slices.Contains(scripts, ScriptJapanese))
	if err != nil {
		return nil, err
	}
	page := Page{Width: img.w, Height: img.h, Rotation: fix.rotation, Unwarped: fix.grid != nil}
	switch {
	case columns:
		// columns of vertical writing, read from right to left; the layout model's regions and
		// reading order are those of horizontal writing
		page.Lines = joinColumns(parts)
	case o.Structure:
		if err := p.structure(ctx, work, parts, &page); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: %s: %v", ErrUnavailable, m.Name, err)
		}
	default:
		page.Lines = joinRows(parts)
	}
	fix.mapPage(&page)
	return &Result{Engine: m.version(), Language: o.Languages, Layout: o.Layout, Pages: []Page{page}}, nil
}

// structure finds the regions and tables of the page read (img) and makes its lines region by
// region (ppocr_layout.go, ppocr_table.go); boxes stay in pixels of img.
func (p *PPOCR) structure(ctx context.Context, img *raster, parts []part, page *Page) error {
	net, err := p.pageNet(ctx, DocLayoutFile, &p.layout)
	if err != nil {
		return err
	}
	if net == nil {
		return fmt.Errorf("model %s is not installed", DocLayoutFile)
	}
	boxes, err := docLayout(net, img)
	if err != nil {
		return fmt.Errorf("layout: %w", err)
	}
	regionMin, tableMin := regionThreshold, tableThreshold
	if p.RegionMin > 0 {
		regionMin = p.RegionMin
	}
	if p.TableMin > 0 {
		tableMin = p.TableMin
	}
	page.Lines, page.Regions = structured(parts, boxes, img.h, regionMin)
	for i, r := range page.Regions {
		if r.Kind != "table" || *r.P < tableMin {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		net, err := p.pageNet(ctx, TableFile, &p.table)
		if err != nil {
			return err
		}
		if net == nil {
			return fmt.Errorf("model %s is not installed", TableFile)
		}
		g, err := tableStructure(net, img, r.BBox)
		if err != nil {
			return fmt.Errorf("table: %w", err)
		}
		if g != nil {
			page.Tables = append(page.Tables, fillTable(g, i, r, page.Lines))
		}
	}
	return nil
}

// Limits of the image before detection (RapidOCR's preprocessing): the longer side at most
// maxSide, the shorter at least minSide; images much wider than high get black bands above and
// below.
const (
	maxSide     = 2000
	minSide     = 30
	padRatio    = 8 // width per height beyond which an image is padded
	padMinWidth = 30
)

// read finds and reads the text of one image with the recognition models of groups: the boxes
// detection found, in its order, with their words. vertical allows columns of vertical writing
// (Japanese); columns reports that most boxes were such columns.
func (p *PPOCR) read(ctx context.Context, orig *raster, d ppocrDet, groups []recGroup, vertical bool) ([]part, bool, error) {
	img, sx, sy := withinBounds(orig)
	pad := 0
	if float64(img.w)/float64(img.h) > padRatio || img.h <= padMinWidth {
		newH := max(int(float64(img.w)/padRatio), padMinWidth) * 2
		pad = int(math.Abs(float64(newH-img.h)) / 2)
		img = img.padVertical(pad)
	}
	// back to pixels of the original
	toOrig := func(q pt) pt {
		return pt{min(max(q.x*sx, 0), float64(orig.w)), min(max((q.y-float64(pad))*sy, 0), float64(orig.h))}
	}

	dw, dh := detInput(img)
	in := make([]float32, 3*dw*dh)
	img.resize(dw, dh).normalised(in, dw, d.mean, d.std)
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	prob, shape, err := p.det.Run(in, []int64{1, 3, int64(dh), int64(dw)})
	if err != nil {
		return nil, false, fmt.Errorf("detection: %w", err)
	}
	if len(shape) != 4 || shape[2] != int64(dh) || shape[3] != int64(dw) {
		return nil, false, fmt.Errorf("detection gave shape %v for %d×%d", shape, dw, dh)
	}
	boxes := detBoxes(prob, dw, dh, img.w, img.h, d)

	crops := make([]crop, 0, len(boxes))
	kept := boxes[:0]
	for _, b := range boxes {
		if c, ok := cropLine(img, b); ok {
			crops = append(crops, c)
			kept = append(kept, b)
		}
	}
	boxes = kept
	read, err := readCrops(crops, groups, ctx.Err)
	if err != nil {
		return nil, false, err
	}

	var parts []part
	turned := 0
	for i, r := range read {
		if strings.TrimSpace(r.text) == "" || r.score < recTextScore {
			continue
		}
		var q [4]pt
		for k := range boxes[i] {
			q[k] = toOrig(boxes[i][k])
		}
		pa := part{box: boundingBox(q[:])}
		for _, w := range r.words {
			h := float64(crops[i].img.h)
			c := [4]pt{{w.x0, 0}, {w.x1, 0}, {w.x1, h}, {w.x0, h}}
			for k := range c {
				c[k] = toOrig(crops[i].point(c[k]))
			}
			p := math.Round(w.p*1000) / 1000
			// within: the crop's corners map back onto the line's only up to rounding
			pa.words = append(pa.words, Word{W: w.text, BBox: within(boundingBox(c[:]), pa.box), P: &p})
		}
		parts = append(parts, pa)
		if crops[i].turned {
			turned++
		}
	}
	return parts, vertical && 2*turned > len(parts), nil
}

// withinBounds scales the image so its longer side is at most maxSide and its shorter at least
// minSide (sides then rounded to multiples of 32), and returns the factors back to the original.
func withinBounds(r *raster) (*raster, float64, float64) {
	scaled := func(ratio float64) (int, int) {
		w := int(math.RoundToEven(float64(int(float64(r.w)*ratio))/32) * 32)
		h := int(math.RoundToEven(float64(int(float64(r.h)*ratio))/32) * 32)
		return max(w, 32), max(h, 32)
	}
	out := r
	if m := max(r.w, r.h); m > maxSide {
		out = out.resize(scaled(float64(maxSide) / float64(m)))
	}
	if m := min(out.w, out.h); m < minSide {
		ratio := float64(minSide) / float64(m)
		w := int(math.RoundToEven(float64(int(float64(out.w)*ratio))/32) * 32)
		h := int(math.RoundToEven(float64(int(float64(out.h)*ratio))/32) * 32)
		out = out.resize(max(w, 32), max(h, 32))
	}
	return out, float64(r.w) / float64(out.w), float64(r.h) / float64(out.h)
}

func boundingBox(ps []pt) Box {
	x0, y0, x1, y1 := ps[0].x, ps[0].y, ps[0].x, ps[0].y
	for _, p := range ps[1:] {
		x0, y0, x1, y1 = min(x0, p.x), min(y0, p.y), max(x1, p.x), max(y1, p.y)
	}
	x, y := int(math.Floor(x0)), int(math.Floor(y0))
	return Box{x, y, int(math.Ceil(x1)) - x, int(math.Ceil(y1)) - y}
}

// part is one detected box read: its box and words in pixels of the image.
type part struct {
	box   Box
	words []Word
}

// JoinRows makes lines of pieces of text (each with its box and words, in pixels of an upright page)
// in reading order as PP-OCR's are made: pieces side by side on one row are one line. For engines
// outside this package.
func JoinRows(pieces []Line) []Line {
	parts := make([]part, len(pieces))
	for i, l := range pieces {
		parts[i] = part{l.BBox, l.Words}
	}
	return joinRows(parts)
}

// joinRows makes lines of the parts in reading order: parts side by side on one row (a label and
// its value on an index card) are one line, as Tesseract gives them, also when the part on the left
// came second (a label a little lower than its value). A line whose top lies further
// below the line before than three quarters of the usual line height starts a paragraph.
func joinRows(parts []part) []Line {
	var lines []Line
	for _, pa := range parts {
		if len(pa.words) == 0 {
			continue
		}
		if n := len(lines); n > 0 {
			last := &lines[n-1]
			prev := last.BBox
			top, bottom := max(prev[1], pa.box[1]), min(prev[1]+prev[3], pa.box[1]+pa.box[3])
			lastWord := last.Words[len(last.Words)-1].BBox
			firstWord := last.Words[0].BBox
			if bottom-top >= min(prev[3], pa.box[3])/2 {
				switch {
				case pa.box[0] >= lastWord[0]+lastWord[2]/2:
					last.Words = append(last.Words, pa.words...)
					last.BBox = union(prev, pa.box)
					continue
				case pa.box[0]+pa.box[2] <= firstWord[0]+firstWord[2]/2:
					// a label that sits a little lower than its value came after it
					last.Words = append(append([]Word{}, pa.words...), last.Words...)
					last.BBox = union(prev, pa.box)
					continue
				}
			}
		}
		lines = append(lines, Line{BBox: pa.box, Words: pa.words})
	}
	heights := make([]int, len(lines))
	for i, l := range lines {
		ws := make([]string, len(l.Words))
		for k, w := range l.Words {
			ws[k] = w.W
		}
		lines[i].Text = strings.Join(ws, " ")
		heights[i] = l.BBox[3]
	}
	sort.Ints(heights)
	if len(heights) == 0 {
		return []Line{}
	}
	usual := float64(heights[len(heights)/2])
	para := 0
	for i := range lines {
		if i > 0 {
			prev, cur := lines[i-1].BBox, lines[i].BBox
			if float64(cur[1]-(prev[1]+prev[3])) > 0.75*usual {
				para++
			}
		}
		lines[i].Para = para
	}
	return lines
}

func union(a, b Box) Box {
	x0, y0 := min(a[0], b[0]), min(a[1], b[1])
	x1, y1 := max(a[0]+a[2], b[0]+b[2]), max(a[1]+a[3], b[1]+b[3])
	return Box{x0, y0, x1 - x0, y1 - y0}
}

// spaceGap is withSpaces' factor for multi-script models, from the benchmark on the OCR test set
// (docs/plan/paddleocr-plan.md §5.4): 1.2 finds the most words of labels, forms and tables and
// changes nothing on handwriting, Fraktur and lists; a rule for gaps between any characters, not
// only after punctuation, cost more on those than it gained.
const spaceGap = 1.2
