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
