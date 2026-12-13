// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PPOCRModel is one pair of PP-OCR models the engine "onnx" reads with: text detection and text
// recognition, the files they come in and how detection's output is read.
type PPOCRModel struct {
	ID   string // "v6-small"; the engine names itself "onnx:ppocr-<ID>" in results
	Name string // "PP-OCRv6 small"
	det  ppocrDet
	rec  ppocrRec
	// Size is the download in bytes of all its files.
	Size int64
}

// ppocrDet is a text detection model (DB) and the settings it was trained for.
type ppocrDet struct {
	file      string
	mean, std [3]float32 // per channel in the order blue, green, red, of values 0…1
	thresh    float64    // pixel is text
	boxThresh float64    // mean probability of a region kept
	unclip    float64    // how far a region is grown, relative to its area per perimeter
}

// ppocrRec is a text recognition model (CTC) and where its alphabet is.
type ppocrRec struct {
	file string
	// multiScript: the alphabet holds other scripts besides Latin (PP-OCRv6); Latin requests read only
	// latinClasses.
	multiScript bool
	// dict is PaddleX's inference.yml with the alphabet (PostProcess.character_dict); "" = the
	// alphabet is in the model's metadata ("character"), as RapidOCR's exports carry it.
	dict string
}

// Files are the files of the model, in ModelDir.
func (m PPOCRModel) Files() []string {
	files := []string{m.det.file, m.rec.file}
	if m.rec.dict != "" {
		files = append(files, m.rec.dict)
	}
	return files
}

func (m PPOCRModel) version() string { return "onnx:ppocr-" + m.ID }

// v5 is RapidOCR 3.10's export of PP-OCRv5 mobile, with RapidOCR's settings; v6 are PaddleOCR's
// own exports of PP-OCRv6 (Hugging Face, PaddlePaddle/PP-OCRv6_<size>_{det,rec}_onnx) with the
// settings of their inference.yml. v6 normalises like ImageNet, applied to the channels in the
// order PaddleOCR reads them (blue, green, red).
var (
	v5Det = ppocrDet{file: "ch_PP-OCRv5_det_mobile.onnx", mean: [3]float32{0.5, 0.5, 0.5}, std: [3]float32{0.5, 0.5, 0.5},
		thresh: 0.3, boxThresh: 0.5, unclip: 1.6}
	imagenetMean = [3]float32{0.485, 0.456, 0.406}
	imagenetStd  = [3]float32{0.229, 0.224, 0.225}
)

func v6Det(size string, boxThresh float64) ppocrDet {
	return ppocrDet{file: "PP-OCRv6_" + size + "_det.onnx", mean: imagenetMean, std: imagenetStd,
		thresh: 0.2, boxThresh: boxThresh, unclip: 1.4}
}

func v6Rec(size string) ppocrRec {
	return ppocrRec{file: "PP-OCRv6_" + size + "_rec.onnx", dict: "PP-OCRv6_" + size + "_rec.yml", multiScript: true}
}

// PPOCRModels are the models the engine knows, the default first.
var PPOCRModels = []PPOCRModel{
	{ID: "v6-small", Name: "PP-OCRv6 small", det: v6Det("small", 0.45), rec: v6Rec("small"), Size: 9_880_512 + 21_159_378 + 150_579},
	{ID: "v6-tiny", Name: "PP-OCRv6 tiny", det: v6Det("tiny", 0.4), rec: v6Rec("tiny"), Size: 1_780_590 + 4_462_639 + 55_571},
	{ID: "v6-medium", Name: "PP-OCRv6 medium", det: v6Det("medium", 0.45), rec: v6Rec("medium"), Size: 62_032_837 + 76_554_979 + 150_580},
	{ID: "v5", Name: "PP-OCRv5 mobile", det: v5Det, rec: ppocrRec{file: "latin_PP-OCRv5_rec_mobile.onnx"}, Size: 4_819_576 + 7_904_513},
}

// DefaultPPOCRModel is the model the engine reads with unless told otherwise.
const DefaultPPOCRModel = "v6-small"

// PPOCRModelOf finds a model by its ID; "" is the default. "<det>+<rec>" combines the detection of
// one model with the recognition of another ("v5+v6-small"), for the benchmark.
func PPOCRModelOf(id string) (PPOCRModel, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		id = DefaultPPOCRModel
	}
	if d, r, ok := strings.Cut(id, "+"); ok {
		dm, ok1 := PPOCRModelOf(d)
		rm, ok2 := PPOCRModelOf(r)
		if !ok1 || !ok2 || d == "" || r == "" {
			return PPOCRModel{}, false
		}
		return PPOCRModel{ID: dm.ID + "+" + rm.ID, Name: dm.Name + " + " + rm.Name, det: dm.det, rec: rm.rec}, true
	}
	for _, m := range PPOCRModels {
		if m.ID == id {
			return m, true
		}
	}
	return PPOCRModel{}, false
}

// yamlCharDict reads the alphabet of a PaddleX inference.yml: the list PostProcess.character_dict,
// one character per entry, as PyYAML writes it (plain, 'single' or "double" quoted scalars).
func yamlCharDict(data []byte) ([]string, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var chars []string
	section, inDict := "", false
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		indent := len(line) - len(strings.TrimLeft(line, " "))
		body := line[indent:]
		if body == "" || strings.HasPrefix(body, "#") {
			continue
		}
		if indent == 0 {
			section, inDict = strings.TrimSuffix(body, ":"), false
			continue
		}
		if section != "PostProcess" {
			continue
		}
		if !inDict {
			inDict = body == "character_dict:"
			continue
		}
		if !strings.HasPrefix(body, "- ") {
			break // the next key of PostProcess
		}
		s, err := yamlScalar(body[2:])
		if err != nil {
			return nil, fmt.Errorf("character_dict entry %d (%q): %w", len(chars)+1, body, err)
		}
		chars = append(chars, s)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(chars) == 0 {
		return nil, errors.New("no PostProcess.character_dict")
	}
	return chars, nil
}

// yamlScalar reads one scalar of a YAML list entry. Only YAML's own blanks (space, tab) around it
// are dropped: a plain entry may be another space character, such as the ideographic space.
func yamlScalar(s string) (string, error) {
	s = strings.Trim(s, " \t")
	switch {
	case strings.HasPrefix(s, "'"):
		if len(s) < 2 || !strings.HasSuffix(s, "'") {
			return "", errors.New("unterminated quote")
		}
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	case strings.HasPrefix(s, `"`):
		if len(s) < 2 || !strings.HasSuffix(s, `"`) {
			return "", errors.New("unterminated quote")
		}
		return yamlDoubleQuoted(s[1 : len(s)-1])
	}
	return s, nil
}

// yamlEscapes are YAML's escapes of one character after the backslash.
var yamlEscapes = map[byte]string{'0': "\x00", 'a': "\a", 'b': "\b", 't': "\t", '\t': "\t", 'n': "\n",
	'v': "\v", 'f': "\f", 'r': "\r", 'e': "\x1b", ' ': " ", '"': `"`, '/': "/", '\\': `\`,
	'N': string(rune(0x85)), '_': string(rune(0xa0)), 'L': string(rune(0x2028)), 'P': string(rune(0x2029))}

// yamlDoubleQuoted resolves the escapes of a "double-quoted" YAML scalar.
func yamlDoubleQuoted(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(s) {
			return "", errors.New("escape at the end")
		}
		if r, ok := yamlEscapes[s[i]]; ok {
			b.WriteString(r)
			continue
		}
		n := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[i]]
		if n == 0 {
			return "", fmt.Errorf("unknown escape \\%c", s[i])
		}
		if i+1+n > len(s) {
			return "", errors.New("short escape")
		}
		v, err := strconv.ParseUint(s[i+1:i+1+n], 16, 32)
		if err != nil || !utf8.ValidRune(rune(v)) {
			return "", fmt.Errorf("bad escape \\%c%s", s[i], s[i+1:i+1+n])
		}
		b.WriteRune(rune(v))
		i += n
	}
	return b.String(), nil
}

// latinClasses are the classes of an alphabet (blank first) that Latin-script text may hold: Latin
// letters with their accents (ß, umlauts, ſ), digits, and the punctuation and symbols of European
// print. A multi-script model (PP-OCRv6 reads Latin, Chinese and Japanese) reading only these does
// not put a full-width comma "，" or a Greek "β" for "ß" into German text.
func latinClasses(chars []string) []int {
	out := []int{0}
	for i, s := range chars {
		if i == 0 || s == "" {
			continue
		}
		ok := true
		for _, r := range s {
			if !latinRune(r) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, i)
		}
	}
	return out
}

func latinRune(r rune) bool {
	switch {
	case r >= 0x20 && r <= 0x7e, // ASCII
		r >= 0xa0 && r <= 0x24f,    // Latin-1, Latin Extended-A and -B
		r >= 0x2b0 && r <= 0x36f,   // modifier letters, combining accents
		r >= 0x1e00 && r <= 0x1eff, // Latin Extended Additional
		r >= 0x2010 && r <= 0x205e, // dashes, quotes, ‰, †, …
		r >= 0x20a0 && r <= 0x20bf, // currency (€)
		r >= 0x2100 && r <= 0x218f, // letterlike symbols, number forms (№, ½, Ⅳ)
		r == 0x2212:                // minus
		return true
	}
	return false
}
