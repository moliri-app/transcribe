// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMinAreaRectOfTurnedRectangle(t *testing.T) {
	r := rect{c: pt{50, 40}, u: pt{math.Cos(0.2), math.Sin(0.2)}, w: 60, h: 10}
	c := r.corners()
	got := minAreaRect(convexHull(c[:]))
	if math.Abs(got.w*got.h-600) > 1e-6 || math.Abs(min(got.w, got.h)-10) > 1e-6 {
		t.Fatalf("got %+v", got)
	}
	if got.c.sub(r.c).norm() > 1e-6 {
		t.Fatalf("centre %v", got.c)
	}
}

func TestUnclipGrowsEverySide(t *testing.T) {
	box := quad{{10, 10}, {50, 10}, {50, 20}, {10, 20}}
	got, side := unclip(box, v5Det.unclip)
	d := 40.0 * 10 * v5Det.unclip / (2 * 50) // 6.4
	if math.Abs(side-(10+2*d)) > 1e-6 {
		t.Fatalf("shorter side %v, want %v", side, 10+2*d)
	}
	b := boundingBox(got[:])
	if b != (Box{3, 3, 54, 24}) {
		t.Fatalf("box %v", b)
	}
}

// detBoxes finds two lines of a probability map, in reading order, grown to about their full
// height.
func TestDetBoxes(t *testing.T) {
	w, h := 128, 64
	prob := make([]float32, w*h)
	fill := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				prob[y*w+x] = 0.9
			}
		}
	}
	fill(70, 10, 110, 16) // right, slightly higher: same row as the left one
	fill(10, 12, 60, 18)
	fill(10, 40, 100, 46)
	boxes := detBoxes(prob, w, h, w*2, h*2, v5Det) // the image is twice the map
	if len(boxes) != 3 {
		t.Fatalf("%d boxes: %v", len(boxes), boxes)
	}
	first, second := boundingBox(boxes[0][:]), boundingBox(boxes[1][:])
	if first[0] > second[0] {
		t.Errorf("row not left to right: %v then %v", first, second)
	}
	third := boundingBox(boxes[2][:])
	if third[1] < 70 || third[3] < 14 || third[3] > 30 {
		t.Errorf("second row %v", third)
	}
}

func TestJoinRows(t *testing.T) {
	word := func(s string, x, y int) Word { return Word{W: s, BBox: Box{x, y, 40, 20}, P: conf(0.9)} }
	parts := []part{
		{box: Box{10, 10, 60, 20}, words: []Word{word("Titel:", 10, 10)}},
		{box: Box{200, 12, 90, 20}, words: []Word{word("Zinn", 200, 12), word("teller", 250, 12)}},
		{box: Box{10, 36, 80, 20}, words: []Word{word("Maße:", 10, 36)}},
		{box: Box{10, 100, 80, 20}, words: []Word{word("Neu", 10, 100)}},
	}
	lines := joinRows(parts)
	if len(lines) != 3 {
		t.Fatalf("%d lines: %+v", len(lines), lines)
	}
	if lines[0].Text != "Titel: Zinn teller" || lines[0].BBox != (Box{10, 10, 280, 22}) {
		t.Errorf("first line %q %v", lines[0].Text, lines[0].BBox)
	}
	if lines[0].Para != 0 || lines[1].Para != 0 || lines[2].Para != 1 {
		t.Errorf("paragraphs %d %d %d", lines[0].Para, lines[1].Para, lines[2].Para)
	}

	// the label sits a little lower than its value and comes second: it still goes first
	lines = joinRows([]part{
		{box: Box{200, 10, 90, 20}, words: []Word{word("Zinn", 200, 10), word("teller", 250, 10)}},
		{box: Box{10, 18, 60, 20}, words: []Word{word("Titel:", 10, 18)}},
	})
	if len(lines) != 1 || lines[0].Text != "Titel: Zinn teller" || lines[0].BBox != (Box{10, 10, 280, 28}) {
		t.Errorf("label after its value: %+v", lines)
	}
}

func TestPPOCRClean(t *testing.T) {
	p := &PPOCR{}
	o, err := p.Clean(Options{Languages: "deu+frak2021", Layout: "lines"})
	if err != nil || o.Languages != "latin" || o.Layout != "auto" {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := p.Clean(Options{Languages: "chi_sim"}); !errors.Is(err, ErrOptions) {
		t.Fatalf("chi_sim: %v", err)
	}
	if _, err := p.Clean(Options{Layout: "columns"}); !errors.Is(err, ErrOptions) {
		t.Fatalf("columns: %v", err)
	}
}

// metadataModel is an ONNX file holding nothing but the alphabet in its metadata.
func metadataModel(chars string) []byte {
	str := func(field byte, s string) []byte { return append([]byte{field<<3 | 2, byte(len(s))}, s...) }
	entry := append(str(1, "character"), str(2, chars)...)
	return append([]byte{0x08, 0x08, 14<<3 | 2, byte(len(entry))}, entry...)
}

func TestAlphabet(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rec.onnx"), metadataModel("A\nb\n:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &PPOCR{ModelDir: dir}
	chars, err := p.alphabet(ppocrRec{file: "rec.onnx"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(chars, "|") != "|A|b|:| " {
		t.Fatalf("%q", chars)
	}
}

// PP-OCRv6's alphabet is the list PostProcess.character_dict of its inference.yml, as PyYAML
// writes it: plain, quoted where YAML needs it, other lists before and keys after it.
func TestAlphabetFromYAML(t *testing.T) {
	yml := "Global:\n  model_name: PP-OCRv6_small_rec\nPreProcess:\n  transform_ops:\n  - DecodeImage:\n" +
		"      img_mode: BGR\n  - RecResizeImg:\n      image_shape:\n      - 3\n      - 48\nPostProcess:\n" +
		"  name: CTCLabelDecode\n  character_dict:\n  - '!'\n  - ''''\n  - '#'\n  - A\n  - ß\n  - ſ\n  - ü\n" +
		"  - \"\\u00e4\"\n  - \u3000\n  - '0'\n  - ~a\n  use_space_char: true\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rec.yml"), []byte(strings.ReplaceAll(yml, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &PPOCR{ModelDir: dir}
	chars, err := p.alphabet(ppocrRec{file: "rec.onnx", dict: "rec.yml"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "!", "'", "#", "A", "ß", "ſ", "ü", "ä", "\u3000", "0", "~a", " "}
	if strings.Join(chars, "|") != strings.Join(want, "|") {
		t.Fatalf("%q, want %q", chars, want)
	}
	if _, err := yamlCharDict([]byte("PostProcess:\n  character_dict:\n  - 'x\n")); err == nil {
		t.Error("an unterminated quote is read")
	}
	if _, err := yamlCharDict([]byte("PostProcess:\n  name: CTCLabelDecode\n")); err == nil {
		t.Error("a file without an alphabet is read")
	}
}

// The models the engine knows: v6 small is the default, every one has its files and size, a
// combination takes detection from the first and recognition from the second.
func TestPPOCRModels(t *testing.T) {
	m, ok := PPOCRModelOf("")
	if !ok || m.ID != DefaultPPOCRModel || m.version() != "onnx:ppocr-"+DefaultPPOCRModel {
		t.Fatalf("default %+v", m)
	}
	for _, m := range PPOCRModels {
		if m.Size <= 0 || len(m.Files()) < 2 || m.det.thresh <= 0 || m.det.unclip <= 0 {
			t.Errorf("model %+v", m)
		}
	}
	c, ok := PPOCRModelOf("V5+v6-tiny")
	if !ok || c.det.file != "ch_PP-OCRv5_det_mobile.onnx" || c.rec.file != "PP-OCRv6_tiny_rec.onnx" || c.ID != "v5+v6-tiny" {
		t.Fatalf("combined %+v", c)
	}
	for _, bad := range []string{"v7", "v5+", "+v5", "v5+v8"} {
		if _, ok := PPOCRModelOf(bad); ok {
			t.Errorf("%q is a model", bad)
		}
	}
	p := &PPOCR{Model: func() string { return "nope" }}
	if p.model().ID != DefaultPPOCRModel {
		t.Errorf("unknown model gives %q", p.model().ID)
	}
}

// fakeNet stands in for the models: detection marks one block of the image as text, recognition
// reads "Ab A" in every line.
type fakeNet struct{ det bool }

func (f fakeNet) Close() {}

func (f fakeNet) Run(in []float32, shape []int64) ([]float32, []int64, error) {
	n, h, w := int(shape[0]), int(shape[2]), int(shape[3])
	if f.det {
		prob := make([]float32, h*w)
		for y := h / 4; y < h/4+h/8; y++ {
			for x := w / 8; x < w/2; x++ {
				prob[y*w+x] = 0.95
			}
		}
		return prob, []int64{1, 1, int64(h), int64(w)}, nil
	}
	// alphabet: blank, A, b, space; the text sits in the first 12 columns
	steps, classes := w/8, 4
	out := make([]float32, n*steps*classes)
	text := []int{1, 0, 2, 0, 3, 0, 0, 1}
	for k := 0; k < n; k++ {
		for t := 0; t < steps; t++ {
			c := 0
			if t < len(text) {
				c = text[t]
			}
			out[(k*steps+t)*classes+c] = 0.9
		}
	}
	return out, []int64{int64(n), int64(steps), int64(classes)}, nil
}

type fakeNets struct{}

func (fakeNets) Installed() bool { return true }
func (fakeNets) GPU() bool       { return false }
func (fakeNets) Open(_ context.Context, path string, _ int) (Net, error) {
	return fakeNet{det: strings.Contains(filepath.Base(path), "_det")}, nil
}

// Both kinds of model read through the same engine: v5 with its alphabet in the model, v6 with it in
// its inference.yml; the result names the model, and its box is grown by the model's unclip.
func TestPPOCRReadFormat(t *testing.T) {
	for _, tc := range []struct {
		model string
		grow  int // 375 × 50 × unclip / 850: how far unclip grows the block on every side
	}{{"v5", 35}, {"v6-small", 31}, {"", 31}} {
		t.Run(tc.model, func(t *testing.T) {
			m, _ := PPOCRModelOf(tc.model)
			dir := t.TempDir()
			files := map[string][]byte{m.det.file: {0x08, 0x08}, m.rec.file: metadataModel("A\nb\n")}
			if m.rec.dict != "" {
				files[m.rec.file] = []byte{0x08, 0x08}
				files[m.rec.dict] = []byte("PostProcess:\n  character_dict:\n  - A\n  - b\n")
			}
			for name, b := range files {
				if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			img := image.NewGray(image.Rect(0, 0, 1000, 400))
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

			p := &PPOCR{Nets: fakeNets{}, ModelDir: dir, Model: func() string { return tc.model }}
			if info := p.Info(); !info.Ready || info.Languages[0] != "latin" || info.Name != m.Name {
				t.Fatalf("info %+v", info)
			}
			reg := NewRegistry("desktop", p)
			e, o, err := reg.Prepare("onnx", Options{Languages: "deu"})
			if err != nil {
				t.Fatal(err)
			}
			res, err := reg.Read(context.Background(), e, path, o, 2)
			if err != nil {
				t.Fatal(err)
			}
			if res.Engine != "desktop:onnx:ppocr-"+m.ID || res.Pages[0].Width != 1000 || res.Pages[0].Height != 400 {
				t.Fatalf("result %+v", res)
			}
			lines := res.Pages[0].Lines
			if len(lines) != 1 || lines[0].Text != "Ab A" || len(lines[0].Words) != 2 {
				t.Fatalf("lines %+v", lines)
			}
			l, a, b := lines[0].BBox, lines[0].Words[0].BBox, lines[0].Words[1].BBox
			// the block is x 125–500, y 100–150 of the page
			want := Box{125 - tc.grow, 100 - tc.grow, 375 + 2*tc.grow, 50 + 2*tc.grow}
			for k := range want {
				if math.Abs(float64(l[k]-want[k])) > 4 {
					t.Errorf("line box %v, want about %v", l, want)
					break
				}
			}
			if a[0] < l[0] || a[0]+a[2] > b[0]+1 || b[0]+b[2] > l[0]+l[2] || a[1] < l[1]-1 {
				t.Errorf("word boxes %v %v in %v", a, b, l)
			}
		})
	}
}

// A multi-script alphabet read for Latin text keeps letters with accents, ß, ſ, digits and European
// punctuation, and drops full-width forms, Chinese, Greek and Cyrillic.
func TestLatinClasses(t *testing.T) {
	chars := []string{"", "a", "ß", "ſ", "ü", "Ő", "€", "„", "–", "½", "，", "β", "一", "ж", "　", "0", " "}
	var got []string
	for _, c := range latinClasses(chars)[1:] {
		got = append(got, chars[c])
	}
	if want := "a|ß|ſ|ü|Ő|€|„|–|½|0| "; strings.Join(got, "|") != want {
		t.Fatalf("%q, want %q", strings.Join(got, "|"), want)
	}
	if latinClasses(chars)[0] != 0 {
		t.Fatal("blank not first")
	}
}

// withSpaces puts a space after a punctuation mark that lies much further from the next character
// than characters usually lie apart, and only there.
func TestWithSpaces(t *testing.T) {
	type c struct {
		s   string
		col int
	}
	text := func(cs []c) string {
		var b strings.Builder
		for _, x := range cs {
			b.WriteString(x.s)
		}
		return b.String()
	}
	at := func(s string, cols ...int) []c {
		var out []c
		for i, r := range []rune(s) {
			out = append(out, c{string(r), cols[i]})
		}
		return out
	}
	add := func(cs []c) []c {
		return withSpaces(cs, 1.5, func(x c) string { return x.s }, func(x c) int { return x.col }, func(col int) c { return c{" ", col} })
	}
	// "Dm.24,5": a gap of 4 after the full stop, the decimal comma as close as the letters
	if got := add(at("Dm.24,5", 0, 2, 4, 8, 10, 12, 14)); text(got) != "Dm. 24,5" {
		t.Errorf("got %q", text(got))
	}
	// a gap between letters is no space; a space the model read stays the only one
	if got := add(at("abcdefg", 0, 2, 4, 10, 12, 14, 16)); text(got) != "abcdefg" {
		t.Errorf("got %q", text(got))
	}
	// a decimal comma that lies wide is still no gap between words
	if got := add(at("Dm. 24,5 cm", 0, 2, 4, 6, 8, 10, 14, 16, 18, 20, 22)); text(got) != "Dm. 24,5 cm" {
		t.Errorf("got %q", text(got))
	}
	if got := add(at("ab, cdef", 0, 2, 4, 7, 9, 11, 13, 15)); text(got) != "ab, cdef" {
		t.Errorf("got %q", text(got))
	}
}

// decode puts a space between two characters where the blank columns between them together more
// likely hold one than not, also when the space loses to the blank in each of them, and nowhere else.
func TestDecodeNarrowSpace(t *testing.T) {
	p := reader{chars: []string{"", "r", "p", " "}}
	const classes = 4
	// rows: blank, r, p, space
	read := func(rows ...[classes]float32) string {
		prob := make([]float32, 0, len(rows)*classes)
		for _, r := range rows {
			prob = append(prob, r[:]...)
		}
		return p.decode(prob, len(rows), classes, 8, float64(8*len(rows))).text
	}
	r, pp := [classes]float32{0.05, 0.9, 0.02, 0.03}, [classes]float32{0.05, 0.02, 0.9, 0.03}
	blank := func(space float32) [classes]float32 { return [classes]float32{1 - space, 0, 0, space} }
	// the italic "r p" of the label, flattened: 0.496 and 0.181 in two blank columns
	if got := read(r, blank(0.496), blank(0.181), pp); got != "r p" {
		t.Errorf("narrow space: got %q", got)
	}
	// a gap with a little space in it stays a gap
	if got := read(r, blank(0.2), blank(0.15), blank(0.05), pp); got != "rp" {
		t.Errorf("no space: got %q", got)
	}
	// a space the model read stays the only one
	if got := read(r, blank(0.4), [classes]float32{0.1, 0, 0, 0.9}, blank(0.4), pp); got != "r p" {
		t.Errorf("read space: got %q", got)
	}
	// nothing before the first character
	if got := read(blank(0.45), blank(0.45), r); got != "r" {
		t.Errorf("leading: got %q", got)
	}
}

// A word's box stays within its line, also when the line is narrower than the batch it was read
// in: a single "2" in a table column, its narrow box read turned and padded with wider lines to 40
// columns, got a box of the whole padded width (110 px down a line 44 px high).
func TestDecodeWordWithinLine(t *testing.T) {
	p := reader{chars: []string{"", "2", "a", "b", " "}}
	const classes, steps, colWidth = 5, 40, 8.0
	read := func(width float64, cols map[int]int) []recWord {
		prob := make([]float32, steps*classes)
		for t := range steps {
			c, ok := cols[t]
			if !ok {
				c = 0
			}
			prob[t*classes+c] = 0.9
		}
		return p.decode(prob, steps, classes, colWidth, width).words
	}
	// the line covers 6 of the 40 columns, 46 px: "2" alone gets at most the line
	ws := read(46, map[int]int{2: 1})
	if len(ws) != 1 || ws[0].x0 < 0 || ws[0].x1 > 46 || ws[0].x1 <= ws[0].x0 {
		t.Errorf("single character: %+v", ws)
	}
	// "ab 2" in a line of 120 px: the words stay inside, the "2" as wide as a character of "ab"
	ws = read(120, map[int]int{2: 2, 4: 3, 7: 4, 10: 1})
	if len(ws) != 2 || ws[1].x1 > 120 || ws[1].x1-ws[1].x0 > 2*colWidth+1 {
		t.Errorf("words: %+v", ws)
	}
}

func TestWithin(t *testing.T) {
	line := Box{100, 50, 200, 40}
	for _, c := range []struct{ in, want Box }{
		{Box{120, 52, 30, 36}, Box{120, 52, 30, 36}}, // inside: unchanged
		{Box{120, 48, 30, 44}, Box{120, 50, 30, 40}}, // a pixel or two beyond: cut
		{Box{290, 60, 30, 20}, Box{290, 60, 10, 20}}, // beyond the right end
		{Box{400, 60, 30, 20}, Box{300, 60, 0, 20}},  // wholly outside: at the edge
	} {
		if got := within(c.in, line); got != c.want {
			t.Errorf("within(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
