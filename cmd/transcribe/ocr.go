// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"context"
	"path/filepath"

	"github.com/moliri-app/transcribe/embed"
	"github.com/moliri-app/transcribe/internal/llm"
	"github.com/moliri-app/transcribe/internal/ocrapi"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/osocr"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/runner"
	"github.com/moliri-app/transcribe/internal/server"
	"github.com/moliri-app/transcribe/internal/setup"
	"github.com/moliri-app/transcribe/internal/tesslib"
	"github.com/moliri-app/transcribe/ocr"
	"github.com/moliri-app/transcribe/ort"
)

// ocrEngines are the text recognition engines of the app (docs/ocr-api.md). Tesseract is not
// shipped: on Windows its library and models are downloaded on first use; elsewhere the tesseract
// program of the system reads (with its own models). PP-OCR (engine "onnx", PP-OCRv6, or PP-OCRv5
// when the settings choose it) downloads its models on first use and runs on the onnxruntime of
// speech recognition, on the graphics card when that uses it. On Windows the system's own text
// recognition (os) follows. Last the AI service (api)
// with the user's own key from the settings: it reads only when a request names it or the settings
// make it the default, never by itself (it costs money, the image leaves the computer). Without an
// engine in the settings, the automatic choice reads (ocr/automatic.go); a request without a
// language is read in that of the interface. Both are looked up at every request.
//
// own are the engines of the app's own pages: the same ones, and OCRia nano once the user
// downloaded it. Programs do not get it, as its licence allows no service that competes with its
// makers'.
func ocrEngines(dataDir string, pl *runner.Runner) (programs, own *ocr.Registry) {
	t := &ocr.Tesseract{Hint: "apt install tesseract-ocr tesseract-ocr-deu, brew install tesseract tesseract-lang"}
	if setup.TesseractLibSupported() {
		t = &ocr.Tesseract{
			TessData:     setup.TesseractDataDir(dataDir),
			Lib:          tesslib.New(dataDir),
			Downloadable: setup.TesseractModels(),
			Fetch: func(ctx context.Context, model string) error {
				return setup.FetchTesseractModel(ctx, dataDir, model)
			},
		}
	}
	p := &ocr.PPOCR{
		Nets:     &ort.Nets{Runtime: pl.Runtime, Present: pl.RuntimePresent, WantsGPU: pl.WantsGPU},
		ModelDir: setup.PPOCRDir(dataDir),
		Fetch: func(ctx context.Context, file string) error {
			return setup.FetchPPOCRModel(ctx, dataDir, file)
		},
		Model: func() string { return prefs.Load(dataDir).OCRModel },
	}
	engines := []ocr.Engine{t, p}
	if e := osocr.New(); e != nil {
		engines = append(engines, e)
	}
	engines = append(engines, &ocrapi.Engine{Config: func() ocrapi.Config { return ocrapi.Of(prefs.Load(dataDir)) }})
	nano := &ocria.Engine{
		Dir: ocria.Dir(dataDir),
		// on the processor, whichever runtime is loaded: small models of whole numbers
		Nets: &ort.Nets{Present: pl.RuntimePresent, Runtime: func(ctx context.Context) (string, bool, error) {
			dir, _, err := pl.Runtime(ctx)
			return dir, false, err
		}},
	}
	registry := func(engines ...ocr.Engine) *ocr.Registry {
		r := ocr.NewRegistry("desktop", engines...)
		r.Default = func() string { return prefs.Load(dataDir).OCREngine }
		r.Languages = func() string { return ocrLanguage(prefs.Load(dataDir).UILocale) }
		return r
	}
	return registry(engines...), registry(append(engines[:len(engines):len(engines)], nano)...)
}

// ocrLanguage is what an image is read in when nobody said: the language of the interface
// (prefs.UILocales); "" leaves it to the engine (German).
func ocrLanguage(locale string) string {
	return map[string]string{"en": "eng", "de": "deu", "es": "spa", "fr": "fra", "ja": "jpn", "uk": "ukr", "el": "ell"}[locale]
}

// embedModel is EmbeddingGemma for Moliri's field search by meaning (docs/embed-api.md): its files
// come when Moliri or the settings page asks for them, and it runs on the onnxruntime of speech
// recognition, on the CPU.
func embedModel(dataDir string, pl *runner.Runner, threads int) *embed.Model {
	return &embed.Model{
		Dir:     setup.EmbedDir(dataDir),
		Threads: threads,
		Runtime: func(ctx context.Context) (string, error) {
			dir, _, err := pl.Runtime(ctx)
			return dir, err
		},
	}
}

// filterModel is Gemma 4 E4B on llama.cpp's server for summaries (docs/summaries.md) and Moliri's
// filter in plain words (docs/filter-api.md): program and model come when Moliri or the settings page asks for them,
// and it runs on the graphics card where that is faster (setup.LLMBuilds). nil where llama.cpp
// has no build for this system.
func filterModel(dataDir string) server.Chatter {
	if !setup.LLMSupported() {
		return nil
	}
	return &llm.Server{
		Program:   setup.LlamaServer(dataDir),
		Model:     setup.LLMModel(dataDir),
		CacheDir:  filepath.Join(setup.LLMDir(dataDir), "cache"),
		Installed: func() bool { return setup.LLMInstalled(dataDir) },
		Builds:    func(ctx context.Context) ([]llm.Build, error) { return setup.LLMBuilds(ctx, dataDir) },
	}
}
