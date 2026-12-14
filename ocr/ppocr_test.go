// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr_test

import (
	"context"
	"os"
	"testing"

	"github.com/moliri-app/transcribe/ocr"
	"github.com/moliri-app/transcribe/ocr/ocrtest"
	"github.com/moliri-app/transcribe/ort"
)

// PPOCRCases are the bounds of PP-OCR's models on the test set, by model (ocr.PPOCRModels).
// Both read typed text better than Tesseract and Fraktur worse (no Fraktur model); PP-OCRv6 small,
// the default, misses more words of Fraktur than PP-OCRv5 (docs/plan/paddleocr-plan.md §5.4). The
// bounds of Cyrillic, Greek and Japanese (§5.8) hold for every model: they read with models of their own.
var PPOCRCases = map[string][]ocrtest.Case{
	"v6-small": {
		{Image: "karteikarte", Languages: "deu", Layout: "lines", MaxCharErrors: 0.02, MinWordsFound: 0.88},
		{Image: "etikett", Languages: "deu", Layout: "block", MaxCharErrors: 0.02, MinWordsFound: 0.9},
		{Image: "fraktur", Languages: "deu", Layout: "auto", MaxCharErrors: 0.10, MinWordsFound: 0.55},
		// the other scripts (§5.8): Cyrillic with its own model, Greek without the polytonic accents,
		// vertical Japanese with PP-OCRv6
		{Image: "cyrillic-taras-bulba", Languages: "srp", Layout: "auto", MaxCharErrors: 0.07, MinWordsFound: 0.75},
		{Image: "cyrillic-krestovsky", Languages: "rus", Layout: "auto", MaxCharErrors: 0.07, MinWordsFound: 0.65},
		{Image: "greek-vizyinos", Languages: "ell", Layout: "auto", MaxCharErrors: 0.15, MinWordsFound: 0.3},
		{Image: "japanese-kanpo-1946", Languages: "jpn_vert", Layout: "auto", MaxCharErrors: 0.12, MinWordsFound: 0.85},
		{Image: "karteikarte", Languages: "deu+rus+ell+jpn", Layout: "lines", MaxCharErrors: 0.03, MinWordsFound: 0.85},
	},
	"v5": {
		{Image: "karteikarte", Languages: "deu", Layout: "lines", MaxCharErrors: 0.02, MinWordsFound: 0.9},
		{Image: "etikett", Languages: "deu", Layout: "block", MaxCharErrors: 0.02, MinWordsFound: 0.9},
		{Image: "fraktur", Languages: "deu", Layout: "auto", MaxCharErrors: 0.06, MinWordsFound: 0.8},
	},
}

// TestTestSetPPOCR reads the test set with PP-OCR's default model, or the one TRANSCRIBE_OCR_MODEL
// names ("v5"), when an onnxruntime library
// (TRANSCRIBE_ORT_LIB: its folder, e.g. <data>/lib) and the models (TRANSCRIBE_OCR_MODELS: their
// folder, e.g. <data>/ppocr) are given. TRANSCRIBE_ORT_CUDA=1 runs it on the graphics card (the
// lib-cuda runtime, with the NVIDIA libraries on the PATH).
func TestTestSetPPOCR(t *testing.T) {
	lib, dir := os.Getenv("TRANSCRIBE_ORT_LIB"), os.Getenv("TRANSCRIBE_OCR_MODELS")
	if lib == "" || dir == "" {
		t.Skip("TRANSCRIBE_ORT_LIB and TRANSCRIBE_OCR_MODELS not set")
	}
	cuda := os.Getenv("TRANSCRIBE_ORT_CUDA") != ""
	nets := &ort.Nets{Runtime: func(context.Context) (string, bool, error) { return lib, cuda, nil }}
	model, _ := ocr.PPOCRModelOf(os.Getenv("TRANSCRIBE_OCR_MODEL"))
	cases, ok := PPOCRCases[model.ID]
	if !ok {
		t.Skipf("no bounds for the model %q", model.ID)
	}
	p := &ocr.PPOCR{Nets: nets, ModelDir: dir, Model: func() string { return model.ID }}
	if !p.Info().Ready && !p.Info().Usable {
		t.Fatalf("not usable: %+v", p.Info())
	}
	ocrtest.RunCases(t, ocr.NewRegistry("test", p), "onnx", cases)
}

// TestPPOCRWordsWithinLines reads the unruled table with its structure (when the runtime and the
// models are given, as TestTestSetPPOCR): every word's box stays within its line's. The single
// digits of its second column, each detected as a narrow box of its own and read turned, had boxes
// reaching two lines down.
func TestPPOCRWordsWithinLines(t *testing.T) {
	lib, dir := os.Getenv("TRANSCRIBE_ORT_LIB"), os.Getenv("TRANSCRIBE_OCR_MODELS")
	if lib == "" || dir == "" {
		t.Skip("TRANSCRIBE_ORT_LIB and TRANSCRIBE_OCR_MODELS not set")
	}
	cuda := os.Getenv("TRANSCRIBE_ORT_CUDA") != ""
	nets := &ort.Nets{Runtime: func(context.Context) (string, bool, error) { return lib, cuda, nil }}
	model, _ := ocr.PPOCRModelOf(os.Getenv("TRANSCRIBE_OCR_MODEL"))
	p := &ocr.PPOCR{Nets: nets, ModelDir: dir, Model: func() string { return model.ID }}
	res, err := p.Read(context.Background(), "../testdata/ocr/table-unruled.jpg", ocr.Options{Languages: "deu", Layout: "auto", Structure: true}, 4)
	if err != nil {
		t.Fatal(err)
	}
	words := 0
	for _, l := range res.Pages[0].Lines {
		b := l.BBox
		for _, w := range l.Words {
			words++
			if w.BBox[0] < b[0] || w.BBox[0]+w.BBox[2] > b[0]+b[2] || w.BBox[1] < b[1] || w.BBox[1]+w.BBox[3] > b[1]+b[3] {
				t.Errorf("%q: word %q has the box %v beyond its line's %v", l.Text, w.W, w.BBox, b)
			}
		}
	}
	if words < 40 {
		t.Errorf("only %d words read", words)
	}
}
