// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// A point of the turned image maps back to where its pixel was before the turn.
func TestTurnAndUnturn(t *testing.T) {
	const w, h = 7, 4
	img := newRaster(w, h)
	img.pix[(2*w+5)*3] = 255 // pixel x 5, y 2
	for _, deg := range []int{0, 90, 180, 270} {
		turned := turn(img, deg)
		if deg%180 == 90 && (turned.w != h || turned.h != w) {
			t.Fatalf("%d°: size %d×%d", deg, turned.w, turned.h)
		}
		found := false
		for y := 0; y < turned.h; y++ {
			for x := 0; x < turned.w; x++ {
				if turned.pix[(y*turned.w+x)*3] == 0 {
					continue
				}
				found = true
				q := unturn(pt{float64(x) + 0.5, float64(y) + 0.5}, w, h, deg)
				if math.Abs(q.x-5.5) > 1e-9 || math.Abs(q.y-2.5) > 1e-9 {
					t.Errorf("%d°: pixel %d,%d maps back to %v, want 5.5,2.5", deg, x, y, q)
				}
			}
		}
		if !found {
			t.Errorf("%d°: pixel lost", deg)
		}
	}
}

// identityGrid is UVDoc's answer for a page it leaves as it is.
func identityGrid(gw, gh, w, h int) *uvGrid {
	xs, ys := make([]float32, gw*gh), make([]float32, gw*gh)
	for y := range gh {
		for x := range gw {
			xs[y*gw+x] = float32(2*float64(x)/float64(gw-1) - 1)
			ys[y*gw+x] = float32(2*float64(y)/float64(gh-1) - 1)
		}
	}
	return newUVGrid(gw, gh, xs, ys, w, h)
}

// A grid that leaves the page as it is moves nothing: no shift, the same image, points in place;
// one that shrinks it to its middle moves it and maps points into the middle.
func TestUnwarpGrid(t *testing.T) {
	const w, h = 40, 30
	img := newRaster(w, h)
	for i := range img.pix {
		img.pix[i] = float32(i % 251)
	}
	g := identityGrid(5, 4, w, h)
	if s := g.shift(); s > 1e-6 {
		t.Errorf("identity shifts by %v", s)
	}
	out := g.apply(img)
	for i := range out.pix {
		if math.Abs(float64(out.pix[i]-img.pix[i])) > 1e-3 {
			t.Fatalf("identity changes pixel %d: %v, want %v", i/3, out.pix[i], img.pix[i])
		}
	}
	if q := g.source(pt{12, 7}); math.Abs(q.x-12) > 1e-6 || math.Abs(q.y-7) > 1e-6 {
		t.Errorf("identity maps 12,7 to %v", q)
	}
	for i := range g.xs {
		g.xs[i] /= 2
		g.ys[i] /= 2
	}
	if s := g.shift(); s < 0.1 {
		t.Errorf("half size shifts by only %v", s)
	}
	if q := g.source(pt{0, 0}); math.Abs(q.x-float64(w-1)/4) > 1e-6 || math.Abs(q.y-float64(h-1)/4) > 1e-6 {
		t.Errorf("half size maps the corner to %v", q)
	}
	fix := pageFix{w: w, h: h, grid: g}
	if b := fix.mapBox(Box{0, 0, w - 1, h - 1}); b[0] < 9 || b[1] < 7 || b[0]+b[2] > 31 || b[1]+b[3] > 23 {
		t.Errorf("half size maps the page to %v", b)
	}
}

// A page lying on a dark table is on a background; a clean scan with text up to its edges is not.
func TestOnBackground(t *testing.T) {
	page := func(margin float64, text bool) *raster {
		r := newRaster(600, 800)
		for y := 0; y < r.h; y++ {
			for x := 0; x < r.w; x++ {
				v := float32(230)
				inside := float64(x) >= margin*600 && float64(x) < (1-margin)*600 && float64(y) >= margin*800 && float64(y) < (1-margin)*800
				if !inside {
					v = 80
				} else if text && y%20 < 4 && x%10 < 7 {
					v = 20
				}
				i := (y*r.w + x) * 3
				r.pix[i], r.pix[i+1], r.pix[i+2] = v, v, v
			}
		}
		return r
	}
	if !onBackground(page(0.1, true)) {
		t.Error("page on a table: no background found")
	}
	if onBackground(page(0, true)) {
		t.Error("clean scan with text to the edges: background found")
	}
	if onBackground(page(0.005, false)) {
		t.Error("scan with a thin dark border: background found")
	}
}

// uvdocGridModel makes the tensor that reaches GridSample's grid through Transpose and Resize the
// model's only output and keeps everything else.
func TestUvdocGridModel(t *testing.T) {
	node := func(op string, in []string, out string) []byte {
		var b []byte
		for _, i := range in {
			b = append(b, pbBytes(onnxNodeInput, []byte(i))...)
		}
		b = append(b, pbBytes(onnxNodeOutput, []byte(out))...)
		return append(b, pbBytes(onnxNodeOp, []byte(op))...)
	}
	var graph []byte
	graph = append(graph, pbBytes(onnxGraphNode, node("Conv", []string{"image", "w"}, "coarse"))...)
	graph = append(graph, pbBytes(onnxGraphNode, node("Resize", []string{"coarse", "", "", "size"}, "fine"))...)
	graph = append(graph, pbBytes(onnxGraphNode, node("Transpose", []string{"fine"}, "grid"))...)
	graph = append(graph, pbBytes(onnxGraphNode, node("GridSample", []string{"image", "grid"}, "out"))...)
	graph = append(graph, pbBytes(5, []byte("initializer"))...)
	graph = append(graph, pbBytes(onnxGraphOutput, pbBytes(1, []byte("out")))...)
	model := append(pbVarint(1, 8), pbBytes(onnxModelGraph, graph)...)
	model = append(model, pbBytes(14, []byte("opset"))...)

	got, err := uvdocGridModel(model)
	if err != nil {
		t.Fatal(err)
	}
	top, err := pbFields(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(top) != 3 || top[0].num != 1 || top[2].num != 14 || top[1].num != onnxModelGraph {
		t.Fatalf("top fields %+v", top)
	}
	g, err := pbFields(top[1].data)
	if err != nil {
		t.Fatal(err)
	}
	var outputs []string
	nodes := 0
	for _, f := range g {
		switch f.num {
		case onnxGraphOutput:
			vi, _ := pbFields(f.data)
			outputs = append(outputs, string(vi[0].data))
		case onnxGraphNode:
			nodes++
		}
	}
	if len(outputs) != 1 || outputs[0] != "coarse" || nodes != 4 {
		t.Errorf("outputs %v, %d nodes", outputs, nodes)
	}
	if _, err := uvdocGridModel(append(pbVarint(1, 8), pbBytes(onnxModelGraph, nil)...)); err == nil {
		t.Error("a model without GridSample was rewritten")
	}
}

// orientNet answers the orientation classifier's question with fixed probabilities.
type orientNet struct{ p [4]float32 }

func (orientNet) Close() {}
func (o orientNet) Run(_ []float32, shape []int64) ([]float32, []int64, error) {
	return o.p[:], []int64{1, 4}, nil
}

// pageNets are fakeNets with the orientation classifier.
type pageNets struct {
	fakeNets
	orient [4]float32
}

func (n pageNets) Open(ctx context.Context, path string, threads int) (Net, error) {
	if filepath.Base(path) == DocOrientationFile {
		return orientNet{n.orient}, nil
	}
	return n.fakeNets.Open(ctx, path, threads)
}

// A page whose text stands turned by 90° is read turned back, and its boxes come in pixels of the
// image as delivered; an unsure classifier and Straighten off leave it as it is.
func TestPPOCRTurnsPage(t *testing.T) {
	dir := t.TempDir()
	m, _ := PPOCRModelOf("v5")
	for name, b := range map[string][]byte{m.det.file: {0x08, 0x08}, m.rec.file: metadataModel("A\nb\n"), DocOrientationFile: {0x08}} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	img := image.NewGray(image.Rect(0, 0, 400, 1000))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.Set(0, 0, color.Gray{0})
	path := filepath.Join(dir, "page.png")
	f, _ := os.Create(path)
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	read := func(orient [4]float32, s Straighten) Page {
		t.Helper()
		p := &PPOCR{Nets: pageNets{orient: orient}, ModelDir: dir, Model: func() string { return "v5" },
			Straighten: func() Straighten { return s }}
		res, err := p.Read(context.Background(), path, Options{Languages: "latin"}, 2)
		if err != nil {
			t.Fatal(err)
		}
		res.Format = Format
		if err := res.Check(); err != nil {
			t.Fatal(err)
		}
		if len(res.Pages[0].Lines) != 1 {
			t.Fatalf("lines %+v", res.Pages[0].Lines)
		}
		return res.Pages[0]
	}

	pg := read([4]float32{0.02, 0.92, 0.03, 0.03}, DefaultStraighten)
	if pg.Rotation != 90 || pg.Unwarped || pg.Width != 400 || pg.Height != 1000 {
		t.Fatalf("page %d×%d rotation %d unwarped %v", pg.Width, pg.Height, pg.Rotation, pg.Unwarped)
	}
	// the fake detection marks x 125–500, y 100–150 of the turned page (1000×400), grown by unclip
	// (35): x 250–300, y 125–500 of the delivered one, the line standing, read from top to bottom
	b := pg.Lines[0].BBox
	want := Box{250 - 35, 125 - 35, 50 + 70, 375 + 70}
	for k := range want {
		if math.Abs(float64(b[k]-want[k])) > 4 {
			t.Errorf("line box %v, want about %v", b, want)
			break
		}
	}
	ws := pg.Lines[0].Words
	if len(ws) != 2 || ws[0].BBox[1] >= ws[1].BBox[1] {
		t.Fatalf("words %+v", ws)
	}
	for _, w := range ws {
		if w.BBox[0] < b[0]-1 || w.BBox[0]+w.BBox[2] > b[0]+b[2]+1 || w.BBox[1] < b[1]-1 || w.BBox[1]+w.BBox[3] > b[1]+b[3]+1 {
			t.Errorf("word box %v in line %v", w.BBox, b)
		}
	}
	if pg := read([4]float32{0.3, 0.45, 0.15, 0.1}, DefaultStraighten); pg.Rotation != 0 {
		t.Errorf("unsure classifier turned the page by %d", pg.Rotation)
	}
	if pg := read([4]float32{0.02, 0.92, 0.03, 0.03}, Straighten{}); pg.Rotation != 0 {
		t.Errorf("Straighten off turned the page by %d", pg.Rotation)
	}
}
