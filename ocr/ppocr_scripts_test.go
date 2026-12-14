// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPPOCRCleanScripts(t *testing.T) {
	p := &PPOCR{}
	for in, want := range map[string]string{
		"":                 "latin",
		"deu":              "latin",
		"rus":              "cyrillic",
		"srp+ukr":          "cyrillic",
		"ell":              "greek",
		"jpn_vert":         "japanese",
		"rus+deu":          "latin+cyrillic",
		"Japanese+eng+ELL": "latin+greek+japanese",
		"cyrillic+latin":   "latin+cyrillic",
		"deu+frak2021+bel": "latin+cyrillic",
	} {
		o, err := p.Clean(Options{Languages: in})
		if err != nil || o.Languages != want {
			t.Errorf("%q: %q %v, want %q", in, o.Languages, err, want)
		}
	}
	if _, err := p.Clean(Options{Languages: "deu+chi_sim"}); !errors.Is(err, ErrOptions) {
		t.Errorf("chi_sim: %v", err)
	}
}

// Each script needs detection and its own recognition: v6 reads Latin and Japanese with one model,
// v5 takes Japanese from v6 small; Cyrillic and Greek have models of their own.
func TestScriptFiles(t *testing.T) {
	v6, _ := PPOCRModelOf("v6-small")
	v5, _ := PPOCRModelOf("v5")
	for _, tc := range []struct {
		m      PPOCRModel
		script string
		want   []string
	}{
		{v6, ScriptLatin, v6.Files()},
		{v6, ScriptJapanese, v6.Files()},
		{v6, ScriptCyrillic, []string{"PP-OCRv6_small_det.onnx", "cyrillic_PP-OCRv5_rec_mobile.onnx"}},
		{v5, ScriptGreek, []string{"ch_PP-OCRv5_det_mobile.onnx", "el_PP-OCRv5_rec_mobile.onnx"}},
		{v5, ScriptJapanese, []string{"ch_PP-OCRv5_det_mobile.onnx", "PP-OCRv6_small_rec.onnx", "PP-OCRv6_small_rec.yml"}},
	} {
		if got := tc.m.ScriptFiles(tc.script); !slices.Equal(got, tc.want) {
			t.Errorf("%s %s: %v, want %v", tc.m.ID, tc.script, got, tc.want)
		}
	}
	if v6.ScriptSize(ScriptJapanese) != 0 || v5.ScriptSize(ScriptJapanese) == 0 || v6.ScriptSize(ScriptCyrillic) == 0 {
		t.Error("sizes")
	}
}

// Info lists the scripts whose files are there, and those that come on first use.
func TestPPOCRInfoScripts(t *testing.T) {
	dir := t.TempDir()
	m, _ := PPOCRModelOf("")
	for _, f := range append(m.Files(), greekRec.file) {
		if err := os.WriteFile(filepath.Join(dir, f), []byte{8}, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &PPOCR{Nets: fakeNets{}, ModelDir: dir}
	info := p.Info()
	if !slices.Equal(info.Languages, []string{"latin", "greek", "japanese"}) || len(info.Download) != 0 || !info.Ready {
		t.Errorf("installed only: %+v", info)
	}
	p.Fetch = func(ctx context.Context, file string) error { return nil }
	info = p.Info()
	if !slices.Equal(info.Download, []string{"cyrillic"}) {
		t.Errorf("with downloads: %+v", info)
	}
}

// Latin and Japanese read with one model: a line without Japanese is read again with the Latin part
// of the alphabet, a Japanese line keeps the whole.
func TestPickLatinOrJapanese(t *testing.T) {
	chars := []string{"", "A", "，", "日", " "}
	rm := &recModel{chars: chars, latin: latinClasses(chars)}
	g := recGroup{rec: rm, readers: []reader{
		{script: ScriptLatin, chars: chars, allowed: rm.latin},
		{script: ScriptJapanese, chars: chars},
	}}
	probs := func(cols ...[]float32) []float32 {
		var out []float32
		for _, c := range cols {
			out = append(out, c...)
		}
		return out
	}
	// A then "，" (0.6, the comma of the Latin part 0.0) then A
	latin := probs([]float32{0, .9, 0, 0, 0}, []float32{.4, 0, .6, 0, 0}, []float32{0, .9, 0, 0, 0})
	if l := g.pick(latin, 3, 5, 8, 24); l.text != "AA" {
		t.Errorf("latin line: %q", l.text)
	}
	japanese := probs([]float32{0, 0, 0, .9, 0}, []float32{.4, 0, .6, 0, 0}, []float32{0, .9, 0, 0, 0})
	if l := g.pick(japanese, 3, 5, 8, 24); l.text != "日，A" {
		t.Errorf("japanese line: %q", l.text)
	}
}

// Columns of vertical writing are read from right to left, pieces of one column top to bottom.
func TestJoinColumns(t *testing.T) {
	w := func(s string, b Box) []Word { return []Word{{W: s, BBox: b}} }
	lines := joinColumns([]part{
		{box: Box{140, 10, 20, 200}, words: w("左", Box{140, 10, 20, 200})},
		{box: Box{200, 120, 20, 100}, words: w("右下", Box{200, 120, 20, 100})},
		{box: Box{170, 10, 20, 200}, words: w("中", Box{170, 10, 20, 200})},
		{box: Box{201, 10, 20, 60}, words: w("右上", Box{201, 10, 20, 60})},
		{box: Box{60, 10, 20, 200}, words: w("遠", Box{60, 10, 20, 200})},
	})
	var got []string
	var paras []int
	for _, l := range lines {
		got = append(got, l.Text)
		paras = append(paras, l.Para)
	}
	if !slices.Equal(got, []string{"右上 右下", "中", "左", "遠"}) || !slices.Equal(paras, []int{0, 0, 0, 1}) {
		t.Errorf("%v %v", got, paras)
	}
	if lines[0].BBox != (Box{200, 10, 21, 210}) {
		t.Errorf("box %v", lines[0].BBox)
	}
}

func TestScriptFit(t *testing.T) {
	for _, tc := range []struct {
		text, script string
		want         int
	}{
		{"Inv.-Nr. 1987/214", ScriptLatin, 2},
		{"Inv.-Nr. 1987/214", ScriptCyrillic, 0},
		{"Левко Боровиковський", ScriptCyrillic, 2},
		{"Левко Боровиковський", ScriptJapanese, 0},
		{"Bopobnkobcbkuu", ScriptJapanese, 0},
		{"第一條　大日本帝國ハ", ScriptJapanese, 2},
		{"ΟΙ ΓΑΜΟΙ.", ScriptGreek, 2},
		{". 1889-", ScriptJapanese, 1},
	} {
		if got := scriptFit(tc.text, tc.script); got != tc.want {
			t.Errorf("%q as %s: %v", tc.text, tc.script, got)
		}
	}
}
