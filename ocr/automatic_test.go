// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"errors"
	"testing"
)

// stand stands in for a real engine: its id and languages, and a text it reads on every image.
type stand struct {
	id, text string
	langs    []string
	off      bool
	err      error
	asked    []Options
}

func (s *stand) Info() Info {
	return Info{ID: s.id, Name: s.id, Usable: !s.off, Ready: !s.off, Languages: s.langs, Layouts: layoutNames, Boxes: "words"}
}

func (s *stand) Clean(o Options) (Options, error) {
	if s.id == idPPOCR {
		return (&PPOCR{}).Clean(o)
	}
	return Clean(o, s.langs)
}

func (s *stand) Read(_ context.Context, _ string, o Options, _ int) (*Result, error) {
	s.asked = append(s.asked, o)
	if s.err != nil {
		return nil, s.err
	}
	return &Result{Engine: s.id, Language: o.Languages, Pages: []Page{{Width: 9, Height: 9, Lines: []Line{{Text: s.text}}}}}, nil
}

const (
	misread = "Es ift ursprünglich das Krönchen, welche diefer einer Magd, die fich dort fehen ließ"
	print   = "Es ist ursprünglich das Krönchen, welche dieser einer Magd, die sich dort sehen ließ"
)

func place(onnxText string) (*Registry, *stand, *stand) {
	t := &stand{id: idTesseract, text: print, langs: []string{"deu", "eng", "frak2021", "rus", "ell"}}
	p := &stand{id: idPPOCR, text: onnxText, langs: PPOCRScripts}
	return NewRegistry("test", t, p), t, p
}

func readBy(t *testing.T, r *Registry, id string, o Options) (*Result, Options) {
	t.Helper()
	e, o, err := r.Prepare(id, o)
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Read(context.Background(), e, "x", o, 1)
	if err != nil {
		t.Fatal(err)
	}
	return res, o
}

func TestAutomaticFollowsTheScript(t *testing.T) {
	for _, c := range []struct {
		o    Options
		want string
	}{
		{Options{}, "test:onnx"},
		{Options{Languages: "deu+eng"}, "test:onnx"},
		{Options{Languages: "jpn"}, "test:onnx"},
		{Options{Languages: "cyrillic"}, "test:onnx"}, // PP-OCR's own name of the script
		{Options{Languages: "ukr"}, "test:onnx"},      // no model for Tesseract here
		{Options{Languages: "rus"}, "test:tesseract"},
		{Options{Languages: "rus", Structure: true}, "test:onnx"},
		{Options{Languages: "ell"}, "test:tesseract"},
		{Options{Languages: "deu+frak2021"}, "test:tesseract"},
	} {
		r, _, _ := place(print)
		if res, _ := readBy(t, r, "", c.o); res.Engine != c.want {
			t.Errorf("%+v read by %s, want %s", c.o, res.Engine, c.want)
		}
	}
	r, _, p := place(print)
	p.off = true
	if res, _ := readBy(t, r, "", Options{}); res.Engine != "test:tesseract" {
		t.Errorf("without PP-OCR read by %s", res.Engine)
	}
}

func TestAutomaticReadsFrakturAgain(t *testing.T) {
	r, tess, _ := place(misread)
	if res, _ := readBy(t, r, "", Options{Languages: "deu", Layout: "block"}); res.Engine != "test:tesseract" ||
		len(tess.asked) != 1 || tess.asked[0] != (Options{Languages: "deu+frak2021", Layout: "block"}) {
		t.Errorf("read by %s, Tesseract asked %+v", res.Engine, tess.asked)
	}
	// an engine named, in the request or in the settings, reads alone
	if res, _ := readBy(t, r, "onnx", Options{}); res.Engine != "test:onnx" {
		t.Errorf("onnx named, read by %s", res.Engine)
	}
	r.Default = func() string { return "onnx" }
	if res, _ := readBy(t, r, "", Options{}); res.Engine != "test:onnx" {
		t.Errorf("onnx chosen, read by %s", res.Engine)
	}
	// the first reading stays when the second fails or loses the page
	for _, broken := range []*stand{{err: errors.New("offline")}, {text: "Es"}} {
		r, tess, _ := place(misread)
		tess.err, tess.text = broken.err, broken.text
		if res, _ := readBy(t, r, "", Options{}); res.Engine != "test:onnx" || res.Text() != misread+"\n" {
			t.Errorf("second reading %+v: %s %q", broken, res.Engine, res.Text())
		}
	}
}

func TestLooksLikeFraktur(t *testing.T) {
	for text, want := range map[string]bool{
		misread:                     true,
		print:                       false,
		"Wenn es ift":               false, // one slip on a page of handwriting
		"Fehr Fehr Fehr Fei":        false,
		"fie, fie, his fine friend": false,
	} {
		res := &Result{Pages: []Page{{Lines: []Line{{Text: text}}}}}
		if got := looksLikeFraktur(res); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestDefaultLanguages(t *testing.T) {
	r, _, _ := place(print)
	lang := "eng"
	r.Languages = func() string { return lang }
	if _, o := readBy(t, r, "tesseract", Options{}); o.Languages != "eng" {
		t.Errorf("none named: %+v", o)
	}
	if _, o := readBy(t, r, "tesseract", Options{Languages: "deu"}); o.Languages != "deu" {
		t.Errorf("named: %+v", o)
	}
	lang = "ell"
	if res, _ := readBy(t, r, "", Options{}); res.Engine != "test:tesseract" {
		t.Errorf("Greek read by %s", res.Engine)
	}
	lang = "spa" // no model for Tesseract here
	if _, o := readBy(t, r, "tesseract", Options{}); o.Languages != "deu" {
		t.Errorf("no model: %+v", o)
	}
}
