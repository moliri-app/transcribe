// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// The scripts the engine "onnx" reads, each with a recognition model of its own; detection is
// shared (docs/plan/paddleocr-plan.md §3.5). Options.Languages takes these names or Tesseract's
// names of the languages (languageScripts); Info lists the scripts.
const (
	ScriptLatin    = "latin"
	ScriptCyrillic = "cyrillic"
	ScriptGreek    = "greek"
	ScriptJapanese = "japanese"
)

// PPOCRScripts are the scripts in the order Info and cleaned options list them.
var PPOCRScripts = []string{ScriptLatin, ScriptCyrillic, ScriptGreek, ScriptJapanese}

// languageScripts maps Tesseract's names of languages (and of Fraktur, read with the Latin model)
// to the script whose model reads them, so a caller may name the language as it would for
// Tesseract.
var languageScripts = map[string]string{
	"afr": ScriptLatin, "cat": ScriptLatin, "ces": ScriptLatin, "cym": ScriptLatin, "dan": ScriptLatin,
	"deu": ScriptLatin, "eng": ScriptLatin, "est": ScriptLatin, "eus": ScriptLatin, "fin": ScriptLatin,
	"fra": ScriptLatin, "frk": ScriptLatin, "fraktur": ScriptLatin, "frak2021": ScriptLatin,
	"gle": ScriptLatin, "glg": ScriptLatin, "hrv": ScriptLatin, "hun": ScriptLatin, "ind": ScriptLatin,
	"isl": ScriptLatin, "ita": ScriptLatin, "lat": ScriptLatin, "lav": ScriptLatin, "lit": ScriptLatin,
	"ltz": ScriptLatin, "mlt": ScriptLatin, "msa": ScriptLatin, "nld": ScriptLatin, "nor": ScriptLatin,
	"pol": ScriptLatin, "por": ScriptLatin, "ron": ScriptLatin, "slk": ScriptLatin, "slv": ScriptLatin,
	"spa": ScriptLatin, "sqi": ScriptLatin, "swe": ScriptLatin, "tur": ScriptLatin,

	"rus": ScriptCyrillic, "ukr": ScriptCyrillic, "bel": ScriptCyrillic, "bul": ScriptCyrillic,
	"srp": ScriptCyrillic, "mkd": ScriptCyrillic,

	"ell": ScriptGreek, "grc": ScriptGreek,

	"jpn": ScriptJapanese, "jpn_vert": ScriptJapanese,
}

// scriptsOf gives the scripts of the languages of a request ("deu+rus"), in the order of
// PPOCRScripts; "" is Latin.
func scriptsOf(languages string) ([]string, error) {
	var want []string
	for _, l := range strings.Split(languages, "+") {
		l = strings.ToLower(strings.TrimSpace(l))
		s := l
		switch {
		case l == "":
			s = ScriptLatin
		case slices.Contains(PPOCRScripts, l):
		case languageScripts[l] != "":
			s = languageScripts[l]
		default:
			return nil, fmt.Errorf("%w: PP-OCR reads Latin, Cyrillic, Greek and Japanese script (languages latin, deu, eng, rus, ukr, ell, jpn, …), not %q",
				ErrOptions, l)
		}
		if !slices.Contains(want, s) {
			want = append(want, s)
		}
	}
	out := make([]string, 0, len(want))
	for _, s := range PPOCRScripts {
		if slices.Contains(want, s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// Recognition of the other scripts: PP-OCRv5's language models as RapidOCR 3.10 publishes them
// (the alphabet in the model's metadata), measured on the OCR test set (docs/plan/paddleocr-plan.md
// §5.8), and PP-OCRv6 for Japanese, whose one alphabet holds Latin, Chinese and Japanese. Cyrillic
// reads with the model of all Cyrillic languages (Serbian ј, љ, њ, pre-reform ѣ), which made fewer
// errors on the set than the East Slavic one (eslav, 5.8 % against 8.1 %); the Greek model knows only
// the monotonic accents.
var (
	cyrillicRec = ppocrRec{file: "cyrillic_PP-OCRv5_rec_mobile.onnx"}
	greekRec    = ppocrRec{file: "el_PP-OCRv5_rec_mobile.onnx"}
)

// ScriptSize is the download in bytes of the recognition model of a script beyond the files of the
// model itself (Files), 0 when it has none of its own.
func (m PPOCRModel) ScriptSize(script string) int64 {
	switch script {
	case ScriptCyrillic:
		return 8_074_092
	case ScriptGreek:
		return 7_832_350
	case ScriptJapanese:
		if !m.rec.multiScript {
			return 21_159_378 + 150_579 // v6 small's recognition and its alphabet
		}
	}
	return 0
}

// recOf is the recognition model that reads a script.
func (m PPOCRModel) recOf(script string) ppocrRec {
	switch script {
	case ScriptCyrillic:
		return cyrillicRec
	case ScriptGreek:
		return greekRec
	case ScriptJapanese:
		if !m.rec.multiScript { // PP-OCRv5's Latin model: Japanese comes from v6 small
			return v6Rec("small")
		}
	}
	return m.rec
}

// ScriptFiles are the files of the model that reading a script needs, in ModelDir: detection and
// the script's recognition.
func (m PPOCRModel) ScriptFiles(script string) []string {
	r := m.recOf(script)
	files := []string{m.det.file, r.file}
	if r.dict != "" {
		files = append(files, r.dict)
	}
	return files
}

// japaneseRune tells the characters that make a line Japanese rather than Latin script for a model
// reading both (PP-OCRv6): Han and kana. Full-width punctuation does not: that is what the model
// puts into Latin lines read with its whole alphabet.
func japaneseRune(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

// latinText reports whether a line read with the whole alphabet of a multi-script model holds no
// Japanese: it is then read again with the Latin part only (latinClasses).
func latinText(s string) bool {
	for _, r := range s {
		if japaneseRune(r) {
			return false
		}
	}
	return true
}

// scriptFit tells how well a line fits the script it was read as: 2 when at least half its letters
// belong to the script, 1 when it holds no letters (digits and punctuation), 0 when most of its
// letters belong to another script.
func scriptFit(text, script string) int {
	var table []*unicode.RangeTable
	switch script {
	case ScriptLatin:
		table = []*unicode.RangeTable{unicode.Latin}
	case ScriptCyrillic:
		table = []*unicode.RangeTable{unicode.Cyrillic}
	case ScriptGreek:
		table = []*unicode.RangeTable{unicode.Greek}
	case ScriptJapanese:
		table = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana}
	}
	letters, own := 0, 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
			if unicode.In(r, table...) {
				own++
			}
		}
	}
	switch {
	case letters == 0:
		return 1
	case 2*own >= letters:
		return 2
	}
	return 0
}

// joinColumns makes lines of the parts of a page in vertical writing (Japanese): the columns are
// read from right to left, each a line; parts in one column (a heading and its text with a gap
// between) are read top to bottom and joined. A gap between two columns wider than the usual column
// (an empty column) starts a paragraph.
func joinColumns(parts []part) []Line {
	var ps []part
	for _, pa := range parts {
		if len(pa.words) > 0 {
			ps = append(ps, pa)
		}
	}
	if len(ps) == 0 {
		return []Line{}
	}
	centre := func(b Box) float64 { return float64(b[0]) + float64(b[2])/2 }
	slices.SortStableFunc(ps, func(a, b part) int { return cmp.Compare(centre(b.box), centre(a.box)) })
	// columns: parts whose horizontal extent overlaps the column's by half the narrower
	type column struct {
		box   Box
		parts []part
	}
	var cols []column
	for _, pa := range ps {
		if n := len(cols); n > 0 {
			c := &cols[n-1]
			left, right := max(c.box[0], pa.box[0]), min(c.box[0]+c.box[2], pa.box[0]+pa.box[2])
			if right-left >= min(c.box[2], pa.box[2])/2 {
				c.parts = append(c.parts, pa)
				c.box = union(c.box, pa.box)
				continue
			}
		}
		cols = append(cols, column{box: pa.box, parts: []part{pa}})
	}
	lines := make([]Line, 0, len(cols))
	widths := make([]int, 0, len(cols))
	for _, c := range cols {
		slices.SortStableFunc(c.parts, func(a, b part) int { return cmp.Compare(a.box[1], b.box[1]) })
		l := Line{BBox: c.box}
		var texts []string
		for _, pa := range c.parts {
			l.Words = append(l.Words, pa.words...)
			for _, w := range pa.words {
				texts = append(texts, w.W)
			}
		}
		l.Text = strings.Join(texts, " ")
		lines = append(lines, l)
		widths = append(widths, c.box[2])
	}
	slices.Sort(widths)
	usual := float64(widths[len(widths)/2])
	para := 0
	for i := range lines {
		if i > 0 && float64(lines[i-1].BBox[0]-(lines[i].BBox[0]+lines[i].BBox[2])) > usual {
			para++
		}
		lines[i].Para = para
	}
	return lines
}
