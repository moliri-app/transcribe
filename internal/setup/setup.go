// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package setup prepares what the app needs beside the engine's models: ffmpeg, the GPU runtime
// and NVIDIA's libraries, Tesseract and PP-OCR for text recognition, EmbeddingGemma for Moliri's
// field search, Gemma 4 and llama.cpp for summaries and its filter in plain words; it lists them all for the
// settings page and downloads them on request.
package setup

import "github.com/moliri-app/transcribe/models"

func init() {
	for name, label := range map[string]string{
		"runtime-cuda": "GPU-Runtime (CUDA)",
		"nvidia":       "NVIDIA-Bibliotheken (CUDA, cuDNN)",
		"ffmpeg":       "ffmpeg (Audio/Video)",
		"tesseract":    "Texterkennung (Tesseract)",
		// the Tesseract models, fetched on first use
		"tesseract-deu":      "Texterkennung Deutsch",
		"tesseract-eng":      "Texterkennung Englisch",
		"tesseract-frk":      "Texterkennung Fraktur (frk)",
		"tesseract-Fraktur":  "Texterkennung Fraktur-Schrift",
		"tesseract-frak2021": "Texterkennung Fraktur (frak2021)",
		"tesseract-spa":      "Texterkennung Spanisch",
		"tesseract-fra":      "Texterkennung Französisch",
		"tesseract-rus":      "Texterkennung Russisch",
		"tesseract-ukr":      "Texterkennung Ukrainisch",
		"tesseract-srp":      "Texterkennung Serbisch",
		"tesseract-bel":      "Texterkennung Belarussisch",
		"tesseract-bul":      "Texterkennung Bulgarisch",
		"tesseract-mkd":      "Texterkennung Mazedonisch",
		"tesseract-ell":      "Texterkennung Griechisch",
		"tesseract-grc":      "Texterkennung Altgriechisch",
		"ppocr":              "Texterkennung (PP-OCR)",
		"ocria":              "Texterkennung (OCRia nano)",
		"embed":              "Suche nach Bedeutung (EmbeddingGemma)",
		"llm":                "Sprachmodell (Gemma 4 E4B)",
	} {
		models.SetLabel(name, label)
	}
}
