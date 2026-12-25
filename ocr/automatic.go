// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"context"
	"strings"
	"unicode"
)

// The automatic choice of an engine, for a request that names none while the settings name none
// either. It rests on the measurements on the test set (docs/plan/paddleocr-plan.md §5.10): PP-OCR
// reads print, typescript and photographs best, Tesseract Fraktur, Cyrillic and Greek. The language
// asked for decides where it names one of those scripts. A German page may be set in Fraktur
// without anyone saying so: PP-OCR reads it first, and a page whose text shows Fraktur
// (looksLikeFraktur) is read again by Tesseract with a Fraktur model.

const (
	idTesseract = "tesseract"
	idPPOCR     = "onnx"
)

// frakturModels are the languages Tesseract reads a page in Fraktur with, best first; a place
// reads with the first it has or can fetch.
var frakturModels = []string{"deu+frak2021", "deu+Fraktur", "deu+frk"}

// isFraktur reports whether languages name a Fraktur model.
func isFraktur(languages string) bool {
	for _, l := range strings.Split(strings.ToLower(languages), "+") {
		switch strings.TrimSpace(l) {
		case "frk", "fraktur", "frak2021":
			return true
		}
	}
	return false
}

// forTesseract reports whether Tesseract reads o better than PP-OCR: Fraktur always, Cyrillic and
// Greek unless the page's structure is asked for, which only PP-OCR finds.
func forTesseract(o Options) bool {
	if isFraktur(o.Languages) {
		return true
	}
	if o.Structure {
		return false
	}
	scripts, err := scriptsOf(o.Languages)
	if err != nil {
		return true // a language only Tesseract may have a model of
	}
	for _, s := range scripts {
		if s == ScriptCyrillic || s == ScriptGreek {
			return true
		}
	}
	return false
}

// automatic picks the engine that reads o best among the usable ones, never one that is ByChoice;
// nil if none is usable.
func (r *Registry) automatic(o Options) Engine {
	first, second := idPPOCR, idTesseract
	if forTesseract(o) {
		first, second = second, first
	}
	var usable []Engine
	for _, id := range []string{first, second, ""} {
		for _, x := range r.engines {
			named := x.id == first || x.id == second
			if (x.id == id || id == "" && !named) && !byChoice(x.e) && x.e.Info().Usable {
				usable = append(usable, x.e)
			}
		}
	}
	for _, e := range usable {
		if _, err := e.Clean(o); err == nil {
			return r.watched(e, o)
		}
	}
	if len(usable) > 0 {
		return usable[0] // its Clean says what is wrong with the options
	}
	return nil
}

// watched gives e, or e with a second reading by Tesseract where e is PP-OCR reading Latin script
// and Tesseract could read Fraktur here.
func (r *Registry) watched(e Engine, o Options) Engine {
	if e.Info().ID != idPPOCR {
		return e
	}
	if scripts, err := scriptsOf(o.Languages); err != nil || len(scripts) != 1 || scripts[0] != ScriptLatin {
		return e
	}
	for _, x := range r.engines {
		if x.id != idTesseract || !x.e.Info().Usable {
			continue
		}
		for _, l := range frakturModels {
			if fo, err := x.e.Clean(Options{Languages: l, Layout: o.Layout}); err == nil {
				return &frakturWatch{Engine: e, fraktur: x.e, options: fo}
			}
		}
	}
	return e
}

// frakturWatch reads with its engine, and again with fraktur when the text shows Fraktur.
type frakturWatch struct {
	Engine
	fraktur Engine
	options Options // of the second reading
}

func (w *frakturWatch) Read(ctx context.Context, path string, o Options, threads int) (*Result, error) {
	res, err := w.Engine.Read(ctx, path, o, threads)
	if err != nil || !looksLikeFraktur(res) {
		return res, err
	}
	again, err := w.fraktur.Read(ctx, path, w.options, threads)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// A first reading is worth more than none (the model cannot be fetched now) or than one that
	// lost most of the page.
	if err != nil || 2*len(again.Text()) < len(res.Text()) {
		return res, nil
	}
	return again, nil
}

// longS are frequent German words as PP-OCR reads them in Fraktur, where it takes the long s for an
// f. None is a word itself. A long s never begins a sentence or a noun, so only words all in lower
// case count, which leaves out names such as Fehr.
var longS = map[string]bool{
	"ift": true, "fie": true, "fich": true, "foll": true, "follte": true, "follen": true, "fehr": true,
	"feit": true, "fonft": true, "fondern": true, "fagte": true, "fagen": true, "fagt": true, "fehen": true,
	"felbft": true, "felbst": true, "selbft": true, "diefe": true, "diefer": true, "diefen": true, "diefes": true, "diefem": true,
	"unfer": true, "unfere": true, "unfern": true, "unferer": true, "deffen": true, "beffen": true, "wiffen": true, "laffen": true,
	"müffen": true, "zufammen": true, "befonders": true, "gewefen": true, "wefen": true, "fchon": true, "fchön": true,
	"fchwer": true, "ftehen": true, "fteht": true, "ftand": true, "ftark": true, "deutfche": true, "deutfchen": true,
	"erft": true, "erfte": true, "erften": true, "meift": true, "zwifchen": true, "menfchen": true, "ebenfo": true, "alfo": true,
}

// looksLikeFraktur reports whether a text PP-OCR read stood in Fraktur: at least three words of
// longS, and one in two hundred. On the test set the three pages in Fraktur have 5 to 12 (1.1 % to
// 3.8 % of their words), one of the 29 others has a single one and the rest none. The confidence
// does not tell them apart (0.94 to 0.97 in Fraktur, 0.97 on a typed card).
func looksLikeFraktur(res *Result) bool {
	words, hits := 0, 0
	for _, p := range res.Pages {
		for _, l := range p.Lines {
			for _, w := range strings.FieldsFunc(l.Text, func(c rune) bool { return !unicode.IsLetter(c) }) {
				words++
				if longS[w] {
					hits++
				}
			}
		}
	}
	return hits >= 3 && 200*hits >= words
}
