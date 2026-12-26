// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/moliri-app/transcribe/fileutil"
)

// Photographed pages: before detection the engine turns a page whose text does not stand upright
// (PP-LCNet_x1_0_doc_ori, PaddleOCR's document orientation classifier) and flattens a page that was
// photographed lying on something, curled or at a slant (UVDoc, PaddleOCR's document unwarping).
// Both are PaddlePaddle's own ONNX exports (Apache 2.0), downloaded on first use like the reading
// models. Boxes in the result stay in pixels of the image as delivered: the engine maps them back
// through both steps; Page.Rotation and Page.Unwarped say what it did.

// The files of the two models in ModelDir.
const (
	DocOrientationFile = "PP-LCNet_x1_0_doc_ori.onnx"
	UVDocFile          = "UVDoc.onnx"
	// uvdocGridFile is UVDoc rewritten to give its grid (uvdocGridModel), made beside it on first use.
	uvdocGridFile = "UVDoc.grid.onnx"
)

// StraightenFiles are the files of the two models, for installing them with the reading models.
var StraightenFiles = []string{DocOrientationFile, UVDocFile}

// StraightenSize is the download of StraightenFiles in bytes.
const StraightenSize = 6_788_069 + 31_684_150

// Straighten says which corrections of a photographed page run before detection.
type Straighten struct {
	Turn   bool // turn the page upright when the orientation classifier is sure (orientThreshold)
	Unwarp bool // flatten a page lying on a background when UVDoc moves it enough (unwarpThreshold)
	// Always skips the test for clean scans and the thresholds: every page is turned as the
	// classifier says and flattened (for the benchmark).
	Always bool
}

// DefaultStraighten is what the engine does unless told otherwise.
var DefaultStraighten = Straighten{Turn: true, Unwarp: true}

// Thresholds from the benchmark on the OCR test set (docs/plan/paddleocr-plan.md §5.5).
const (
	// orientThreshold is the probability of the classifier's answer from which the page is turned.
	// On the 32 pages of the set, each turned by 0, 90, 180 and 270°, the classifier was right 128
	// times out of 128, at 0.60 to 0.93 (Kurrent and a smudged carbon copy lowest; it saturates at
	// 0.93): above 0.5 it is surer of its answer than of the three others together.
	orientThreshold = 0.5
	// unwarpThreshold is UVDoc's mean shift of the page (share of its sides) from which the
	// flattened page is read instead of the delivered one. UVDoc moves the flat scans of the set by
	// 0.010–0.059 when made to run on them and the pages photographed lying on a table by
	// 0.081–0.119, so a scan that passes the test for a background is still read as delivered.
	unwarpThreshold = 0.06
)

// straighten returns the corrections to make, Straighten nil meaning DefaultStraighten.
func (p *PPOCR) straighten() Straighten {
	if p.Straighten != nil {
		return p.Straighten()
	}
	return DefaultStraighten
}

// pageNet loads one of the two models (fetching it when missing and Fetch allows); nil when it
// cannot be had: the page is then read as it is.
func (p *PPOCR) pageNet(ctx context.Context, file string, net *Net) (Net, error) {
	if *net != nil {
		return *net, nil
	}
	if !p.have(file) {
		if p.Fetch == nil {
			return nil, nil
		}
		if err := p.Fetch(ctx, file); err != nil {
			return nil, fmt.Errorf("model %s: %w", file, err)
		}
	}
	path := filepath.Join(p.ModelDir, file)
	if file == UVDocFile {
		var err error
		if path, err = p.uvdocGrid(); err != nil {
			return nil, err
		}
	}
	n, err := p.Nets.Open(ctx, path, p.threads)
	if err != nil {
		return nil, err
	}
	*net = n
	return n, nil
}

// uvdocGrid writes UVDoc's rewritten model (uvdocGridModel) beside it unless it is there, or into
// the temporary folder where ModelDir cannot be written, and returns its path.
func (p *PPOCR) uvdocGrid() (string, error) {
	path := filepath.Join(p.ModelDir, uvdocGridFile)
	src := filepath.Join(p.ModelDir, UVDocFile)
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		if s, err := os.Stat(src); err == nil && !s.ModTime().After(st.ModTime()) {
			return path, nil
		}
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	m, err := uvdocGridModel(b)
	if err != nil {
		return "", fmt.Errorf("%s: %w", UVDocFile, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, m, 0o644); err == nil {
		if err := fileutil.Rename(tmp, path); err == nil {
			return path, nil
		}
		os.Remove(tmp)
	}
	f, err := os.CreateTemp("", "UVDoc.grid-*.onnx")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(m); err != nil {
		return "", err
	}
	return f.Name(), nil
}

// pageFix is what was done to a page before detection, and the way back to the delivered image.
type pageFix struct {
	rotation int     // degrees the page was turned counter-clockwise: 0, 90, 180, 270
	w, h     int     // size of the delivered image
	grid     *uvGrid // the flattening, nil when none
	// shift and p are the measures the decisions were taken on (for the benchmark)
	shift, p float64
}

// back maps a point of the image read to the delivered image.
func (f pageFix) back(q pt) pt {
	if f.grid != nil {
		q = f.grid.source(q)
	}
	return unturn(q, f.w, f.h, f.rotation)
}

// mapBox maps a box of the image read to the delivered image: the bounding box of its corners and
// the middles of its sides.
func (f pageFix) mapBox(b Box) Box {
	if b == (Box{}) || (f.rotation == 0 && f.grid == nil) {
		return b
	}
	x0, y0, x1, y1 := float64(b[0]), float64(b[1]), float64(b[0]+b[2]), float64(b[1]+b[3])
	xm, ym := (x0+x1)/2, (y0+y1)/2
	ps := []pt{{x0, y0}, {xm, y0}, {x1, y0}, {x1, ym}, {x1, y1}, {xm, y1}, {x0, y1}, {x0, ym}}
	for i := range ps {
		q := f.back(ps[i])
		ps[i] = pt{min(max(q.x, 0), float64(f.w)), min(max(q.y, 0), float64(f.h))}
	}
	return boundingBox(ps)
}

// mapLines maps the boxes of lines and words back to the delivered image. A flattened page maps
// each box by its corners and middles, so a word at the edge of its line can come out a pixel or
// two beyond the line's box: it is cut back to the line.
func (f pageFix) mapLines(lines []Line) {
	for i := range lines {
		lines[i].BBox = f.mapBox(lines[i].BBox)
		for k := range lines[i].Words {
			w := &lines[i].Words[k]
			w.BBox = f.mapBox(w.BBox)
			if f.grid != nil && w.BBox != (Box{}) {
				w.BBox = within(w.BBox, lines[i].BBox)
			}
		}
	}
}

// within cuts b to the box outer; a box wholly outside shrinks to outer's nearest edge.
func within(b, outer Box) Box {
	x0, y0 := min(max(b[0], outer[0]), outer[0]+outer[2]), min(max(b[1], outer[1]), outer[1]+outer[3])
	x1, y1 := max(min(b[0]+b[2], outer[0]+outer[2]), x0), max(min(b[1]+b[3], outer[1]+outer[3]), y0)
	return Box{x0, y0, x1 - x0, y1 - y0}
}

// mapPage maps the boxes of a page's lines, words, regions and tables back to the delivered image.
func (f pageFix) mapPage(p *Page) {
	f.mapLines(p.Lines)
	for i := range p.Regions {
		p.Regions[i].BBox = f.mapBox(p.Regions[i].BBox)
	}
	for i := range p.Tables {
		t := &p.Tables[i]
		t.BBox = f.mapBox(t.BBox)
		for k := range t.Cells {
			t.Cells[k].BBox = f.mapBox(t.Cells[k].BBox)
		}
	}
}

// fixPage turns and flattens the page as s allows and returns the image to read.
func (p *PPOCR) fixPage(ctx context.Context, img *raster, s Straighten) (*raster, pageFix, error) {
	fix := pageFix{w: img.w, h: img.h}
	if s.Turn {
		net, err := p.pageNet(ctx, DocOrientationFile, &p.ori)
		if err != nil {
			return nil, fix, err
		}
		if net != nil {
			deg, prob, err := orientation(net, img)
			if err != nil {
				return nil, fix, fmt.Errorf("orientation: %w", err)
			}
			fix.p = prob
			if deg != 0 && (s.Always || prob >= orientThreshold) {
				fix.rotation = deg
				img = turn(img, deg)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, fix, err
	}
	if s.Unwarp && (s.Always || onBackground(img)) {
		net, err := p.pageNet(ctx, UVDocFile, &p.uvdoc)
		if err != nil {
			return nil, fix, err
		}
		if net != nil {
			g, err := unwarpGrid(net, img)
			if err != nil {
				return nil, fix, fmt.Errorf("unwarping: %w", err)
			}
			fix.shift = g.shift()
			if s.Always || fix.shift >= unwarpThreshold {
				fix.grid = g
				img = g.apply(img)
			}
		}
	}
	return img, fix, nil
}

// orientation classifies how far the page's content is turned clockwise (0, 90, 180, 270) and how
// sure the model is, preprocessed as PaddleX does: the shorter side scaled to 256, the middle
// 224×224 cut out, RGB normalised like ImageNet.
func orientation(net Net, img *raster) (int, float64, error) {
	const short, side = 256, 224
	f := float64(short) / float64(min(img.w, img.h))
	w, h := max(int(math.Round(float64(img.w)*f)), side), max(int(math.Round(float64(img.h)*f)), side)
	small := img.resize(w, h)
	x0, y0 := (w-side)/2, (h-side)/2
	in := make([]float32, 3*side*side)
	plane := side * side
	for y := range side {
		for x := range side {
			i := ((y+y0)*w + x + x0) * 3
			o := y*side + x
			for c := range 3 { // RGB from BGR
				in[c*plane+o] = (small.pix[i+2-c]/255 - imagenetMean[2-c]) / imagenetStd[2-c]
			}
		}
	}
	out, shape, err := net.Run(in, []int64{1, 3, side, side})
	if err != nil {
		return 0, 0, err
	}
	if len(out) != 4 {
		return 0, 0, fmt.Errorf("output of shape %v", shape)
	}
	best := 0
	for i := range out {
		if out[i] > out[best] {
			best = i
		}
	}
	return best * 90, float64(out[best]), nil
}

// imagenetMean and imagenetStd are per channel in the order blue, green, red (ppocr_models.go); the
// classifier above reads them reversed, in the order red, green, blue.

// turn turns the image deg degrees counter-clockwise (a multiple of 90), so that content turned
// that far clockwise stands upright.
func turn(img *raster, deg int) *raster {
	for range (deg / 90) % 4 {
		img = img.rot90()
	}
	return img
}

// unturn maps a point of the image turned by turn(deg) back to the image of w×h before it.
func unturn(q pt, w, h, deg int) pt {
	k := (deg / 90) % 4
	// sizes before each quarter turn
	sizes := make([][2]int, k)
	cw, ch := w, h
	for i := range k {
		sizes[i] = [2]int{cw, ch}
		cw, ch = ch, cw
	}
	for i := k - 1; i >= 0; i-- {
		// rot90: out(x, y) = in(w−y, x) for the width w before the turn
		q = pt{float64(sizes[i][0]) - q.y, q.x}
	}
	return q
}

// onBackground reports whether the page lies on a background, the cheap test that spares clean
// scans the unwarping: in a band a little inside the image's edges, most pixels of at least two
// sides are much darker than the paper in the middle. A scan's margins are paper.
func onBackground(img *raster) bool {
	const long = 400
	small := img
	if m := max(img.w, img.h); m > long {
		small = img.resize(max(img.w*long/m, 1), max(img.h*long/m, 1))
	}
	w, h := small.w, small.h
	lum := func(x, y int) float32 {
		i := (y*w + x) * 3
		return 0.114*small.pix[i] + 0.587*small.pix[i+1] + 0.299*small.pix[i+2]
	}
	var mid []float32
	for y := h / 4; y < 3*h/4; y++ {
		for x := w / 4; x < 3*w/4; x++ {
			mid = append(mid, lum(x, y))
		}
	}
	if len(mid) == 0 {
		return false
	}
	slices.Sort(mid)
	paper := mid[len(mid)*9/10]
	dark := func(x0, y0, x1, y1 int) bool {
		n, d := 0, 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				n++
				if lum(x, y) < 0.65*paper {
					d++
				}
			}
		}
		return n > 0 && d*2 > n
	}
	in, out := func(n int) int { return n * 2 / 100 }, func(n int) int { return max(n*6/100, n*2/100+1) }
	sides := 0
	for _, b := range []bool{
		dark(in(w), in(h), w-in(w), out(h)),     // top
		dark(in(w), h-out(h), w-in(w), h-in(h)), // bottom
		dark(in(w), in(h), out(w), h-in(h)),     // left
		dark(w-out(w), in(h), w-in(w), h-in(h)), // right
	} {
		if b {
			sides++
		}
	}
	return sides >= 2
}

// UVDoc's input size (height × width): it scales every page to this.
const uvdocH, uvdocW = 712, 488

// uvGrid is UVDoc's answer: for points on a coarse grid over the flattened page, where they lie in
// the image of w×h (x and y in −1…1, corners aligned). The flattened page is ow×oh: as long and as
// high as the paper's edges in the image, so the text keeps its proportions (stretched to the
// image's size, a label lying on a table loses the spaces between its words).
type uvGrid struct {
	gw, gh int
	xs, ys []float32 // gh×gw each
	w, h   int
	ow, oh int
}

// newUVGrid makes the grid of a page of w×h and the size of its flattened page.
func newUVGrid(gw, gh int, xs, ys []float32, w, h int) *uvGrid {
	g := &uvGrid{gw: gw, gh: gh, xs: xs, ys: ys, w: w, h: h}
	at := func(x, y int) pt {
		i := y*gw + x
		return pt{(float64(xs[i]) + 1) / 2 * float64(w-1), (float64(ys[i]) + 1) / 2 * float64(h-1)}
	}
	edge := func(n int, p func(k int) pt) float64 {
		l := 0.0
		for k := 1; k < n; k++ {
			l += p(k).sub(p(k - 1)).norm()
		}
		return l
	}
	width := (edge(gw, func(k int) pt { return at(k, 0) }) + edge(gw, func(k int) pt { return at(k, gh-1) })) / 2
	height := (edge(gh, func(k int) pt { return at(0, k) }) + edge(gh, func(k int) pt { return at(gw-1, k) })) / 2
	g.ow = min(max(int(math.Round(width))+1, 8), 2*max(w, h)) // from the first pixel's centre to the last's
	g.oh = min(max(int(math.Round(height))+1, 8), 2*max(w, h))
	return g
}

// unwarpGrid runs UVDoc on the page (scaled to its input, RGB 0…1).
func unwarpGrid(net Net, img *raster) (*uvGrid, error) {
	small := img.resizeCorners(uvdocW, uvdocH)
	plane := uvdocW * uvdocH
	in := make([]float32, 3*plane)
	for i := range plane {
		for c := range 3 {
			in[c*plane+i] = small.pix[i*3+2-c] / 255
		}
	}
	out, shape, err := net.Run(in, []int64{1, 3, uvdocH, uvdocW})
	if err != nil {
		return nil, err
	}
	if len(shape) != 4 || shape[1] != 2 || int64(len(out)) != 2*shape[2]*shape[3] {
		return nil, fmt.Errorf("grid of shape %v", shape)
	}
	gh, gw := int(shape[2]), int(shape[3])
	return newUVGrid(gw, gh, out[:gw*gh], out[gw*gh:], img.w, img.h), nil
}

// source is where the point q of the flattened page lies in the image.
func (g *uvGrid) source(q pt) pt {
	fx := min(max(q.x/float64(max(g.ow-1, 1)), 0), 1) * float64(g.gw-1)
	fy := min(max(q.y/float64(max(g.oh-1, 1)), 0), 1) * float64(g.gh-1)
	x0, y0 := min(int(fx), g.gw-2), min(int(fy), g.gh-2)
	ax, ay := fx-float64(x0), fy-float64(y0)
	at := func(v []float32) float64 {
		i := y0*g.gw + x0
		top := float64(v[i])*(1-ax) + float64(v[i+1])*ax
		bot := float64(v[i+g.gw])*(1-ax) + float64(v[i+g.gw+1])*ax
		return top*(1-ay) + bot*ay
	}
	return pt{(at(g.xs) + 1) / 2 * float64(g.w-1), (at(g.ys) + 1) / 2 * float64(g.h-1)}
}

// shift is how far UVDoc moves the page on the mean, as a share of its sides: 0 for a page it
// leaves as it is.
func (g *uvGrid) shift() float64 {
	sum := 0.0
	for y := range g.gh {
		for x := range g.gw {
			i := y*g.gw + x
			ix, iy := 2*float64(x)/float64(g.gw-1)-1, 2*float64(y)/float64(g.gh-1)-1
			sum += math.Hypot(float64(g.xs[i])-ix, float64(g.ys[i])-iy) / 2
		}
	}
	return sum / float64(g.gw*g.gh)
}

// apply samples the flattened page (ow×oh) bilinearly; points off the image are black (GridSample
// with zeros padding, as UVDoc does).
func (g *uvGrid) apply(img *raster) *raster {
	out := newRaster(g.ow, g.oh)
	for y := range g.oh {
		for x := range g.ow {
			s := g.source(pt{float64(x), float64(y)})
			x0, y0 := int(math.Floor(s.x)), int(math.Floor(s.y))
			ax, ay := float32(s.x-float64(x0)), float32(s.y-float64(y0))
			o := out.pix[(y*g.ow+x)*3:][:3]
			for _, c := range [4]struct {
				dx, dy int
				f      float32
			}{{0, 0, (1 - ax) * (1 - ay)}, {1, 0, ax * (1 - ay)}, {0, 1, (1 - ax) * ay}, {1, 1, ax * ay}} {
				sx, sy := x0+c.dx, y0+c.dy
				if sx < 0 || sy < 0 || sx >= img.w || sy >= img.h || c.f == 0 {
					continue
				}
				p := img.pix[(sy*img.w+sx)*3:][:3]
				o[0] += c.f * p[0]
				o[1] += c.f * p[1]
				o[2] += c.f * p[2]
			}
		}
	}
	return out
}

// resizeCorners scales r to w×h bilinearly with the corner pixels aligned (align_corners), as
// UVDoc scales its input.
func (r *raster) resizeCorners(w, h int) *raster {
	out := newRaster(w, h)
	fx, fy := 0.0, 0.0
	if w > 1 {
		fx = float64(r.w-1) / float64(w-1)
	}
	if h > 1 {
		fy = float64(r.h-1) / float64(h-1)
	}
	for y := range h {
		sy := float64(y) * fy
		y0 := min(int(sy), r.h-1)
		y1 := min(y0+1, r.h-1)
		b := float32(sy - float64(y0))
		for x := range w {
			sx := float64(x) * fx
			x0 := min(int(sx), r.w-1)
			x1 := min(x0+1, r.w-1)
			a := float32(sx - float64(x0))
			o := out.pix[(y*w+x)*3:][:3]
			for k := range 3 {
				top := r.pix[(y0*r.w+x0)*3+k]*(1-a) + r.pix[(y0*r.w+x1)*3+k]*a
				bot := r.pix[(y1*r.w+x0)*3+k]*(1-a) + r.pix[(y1*r.w+x1)*3+k]*a
				o[k] = top*(1-b) + bot*b
			}
		}
	}
	return out
}
