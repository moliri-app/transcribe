// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Text recognition of PP-OCR (SVTR with CTC; the export of PP-OCRv6 has only its CTC head, not NRTR): each line, cut out and scaled to 48 pixels high,
// gives a probability per character of the model's alphabet for each 8-pixel column; the most
// likely character per column, repeats and blanks dropped, is the text, with the spaces that the
// blank columns between two characters hold together (spaceWithin). Where its characters fall
// gives the boxes of the words (RapidOCR's cal_rec_boxes).
const (
	recHeight    = 48
	recMinWidth  = 320 // lines are padded to at least this width
	recBatch     = 6
	recTextScore = 0.5 // lines read with less confidence are dropped
	// spaceWithin: a space goes between two characters when the probability that none of the blank
	// columns between them is a space falls below this, also where no single column has the space
	// as its most likely class.
	spaceWithin = 0.5
)

// crop is one detected line cut out of the image, upright.
type crop struct {
	img     *raster
	toImage homography // crop pixel -> image pixel (of the image detection ran on)
	turned  bool       // turned a quarter: the box was upright, the text vertical
}

// cropLine cuts the box out of r, straightened (RapidOCR's get_rotate_crop_image).
func cropLine(r *raster, b quad) (crop, bool) {
	w := int(max(b[0].sub(b[1]).norm(), b[2].sub(b[3]).norm()))
	h := int(max(b[0].sub(b[3]).norm(), b[1].sub(b[2]).norm()))
	if w <= 0 || h <= 0 {
		return crop{}, false
	}
	m, ok := solveHomography([4]pt{{0, 0}, {float64(w), 0}, {float64(w), float64(h)}, {0, float64(h)}}, b)
	if !ok {
		return crop{}, false
	}
	c := crop{img: r.warp(m, w, h), toImage: m}
	if float64(h)/float64(w) >= 1.5 {
		c.img, c.turned = c.img.rot90(), true
	}
	return c, true
}

// point maps a point of the (possibly turned) crop to the image.
func (c crop) point(p pt) pt {
	if c.turned {
		// rot90: crop pixel (x, y) came from (w-1-y, x) of the unturned crop, w its width
		p = pt{float64(c.img.h) - p.y, p.x}
	}
	return c.toImage.apply(p)
}

// recLine is what recognition read in one crop.
type recLine struct {
	text   string
	score  float64
	words  []recWord
	script string // the script it was read as
}

type recWord struct {
	text   string
	p      float64
	x0, x1 float64 // in pixels of the crop
}

// readCrops reads every crop with the recognition models of groups and keeps, per crop, the reading
// that fits its script best (scriptFit), and of those the most confident: a model reads lines of
// another script too, often confidently, but then in letters not of its script (the Cyrillic model
// reads a German line in Latin letters) or in punctuation and digits only (PP-OCRv6 reads
// "Р. 1889-го Левко" as ". 1889-").
func readCrops(crops []crop, groups []recGroup, check func() error) ([]recLine, error) {
	out := make([]recLine, len(crops))
	read := make([]bool, len(crops))
	fits := make([]int, len(crops))
	for _, g := range groups {
		err := recognise(g.rec, crops, check, func(i int, prob []float32, steps, classes int, colWidth, width float64) {
			l := g.pick(prob, steps, classes, colWidth, width)
			f := scriptFit(l.text, l.script)
			if !read[i] || f > fits[i] || f == fits[i] && l.score > out[i].score {
				out[i], read[i], fits[i] = l, true, f
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// pick reads one line with the readers of a model. Latin and Japanese share PP-OCRv6: the line is
// read with the whole alphabet, and again with only the Latin part when that holds no Japanese
// (latinText), so a Latin line gets no full-width comma.
func (g recGroup) pick(prob []float32, steps, classes int, colWidth, width float64) recLine {
	var best recLine
	for k, r := range g.readers {
		if r.allowed != nil && len(g.readers) > 1 {
			continue // the Latin reader of a shared model: below
		}
		if l := r.decode(prob, steps, classes, colWidth, width); k == 0 || l.score > best.score {
			best = l
		}
	}
	for _, r := range g.readers {
		if r.allowed != nil && len(g.readers) > 1 && latinText(best.text) {
			best = r.decode(prob, steps, classes, colWidth, width)
		}
	}
	return best
}

// recognise runs the recognition model over the crops, recBatch at a time, those of similar width
// together, and hands use the probabilities of each (steps × classes) with the width of one column
// and the width of the crop, both in pixels of the crop: the batch is padded to its widest line, so
// the columns past the crop's width cover only padding.
func recognise(rec *recModel, crops []crop, check func() error, use func(i int, prob []float32, steps, classes int, colWidth, width float64)) error {
	idx := make([]int, len(crops))
	ratio := make([]float64, len(crops))
	for i, c := range crops {
		idx[i] = i
		ratio[i] = float64(c.img.w) / float64(c.img.h)
	}
	sort.SliceStable(idx, func(a, b int) bool { return ratio[idx[a]] < ratio[idx[b]] })
	for beg := 0; beg < len(idx); beg += recBatch {
		if err := check(); err != nil {
			return err
		}
		batch := idx[beg:min(beg+recBatch, len(idx))]
		maxRatio := float64(recMinWidth) / recHeight
		for _, i := range batch {
			maxRatio = max(maxRatio, ratio[i])
		}
		width := int(recHeight * maxRatio)
		plane := 3 * recHeight * width
		in := make([]float32, len(batch)*plane)
		for k, i := range batch {
			rw := min(width, int(math.Ceil(recHeight*ratio[i])))
			crops[i].img.resize(rw, recHeight).chw(in[k*plane:(k+1)*plane], width)
		}
		res, shape, err := rec.net.Run(in, []int64{int64(len(batch)), 3, recHeight, int64(width)})
		if err != nil {
			return err
		}
		if len(shape) != 3 || int(shape[0]) != len(batch) || int(shape[2]) != len(rec.chars) {
			return fmt.Errorf("recognition gave shape %v for %d lines and %d characters", shape, len(batch), len(rec.chars))
		}
		steps, classes := int(shape[1]), int(shape[2])
		for k, i := range batch {
			// the columns that cover the line, not the padding
			cover := float64(steps) * ratio[i] / maxRatio
			w := float64(crops[i].img.w)
			use(i, res[k*steps*classes:(k+1)*steps*classes], steps, classes, w/cover, w)
		}
	}
	return nil
}

// decode reads the characters of one line from its probabilities (steps × classes), greedily, and
// places the words; colWidth is the width of one column and width the width of the line (the crop,
// without the padding of its batch), both in pixels of the crop. Every word's box stays within the
// line: a word of a single character on a line of its own (a "2" in a table column, whose narrow
// box is read turned) gets at most the line's width, not the padded batch's.
func (p reader) decode(prob []float32, steps, classes int, colWidth, width float64) recLine {
	type char struct {
		s   string
		col int
		p   float64
	}
	var chars []char
	prev := -1
	// The blank columns since the last character: the probability that none of them is a space,
	// and the one most likely to be.
	space := -1
	if n := len(p.chars); n > 0 && p.chars[n-1] == " " && n == classes {
		space = n - 1
	}
	noSpace, spaceP, spaceCol := 1.0, 0.0, -1
	for t := 0; t < steps; t++ {
		row := prob[t*classes : (t+1)*classes]
		best := 0
		if p.allowed != nil {
			for _, c := range p.allowed[1:] {
				if row[c] > row[best] {
					best = c
				}
			}
		} else {
			for c := 1; c < classes; c++ {
				if row[c] > row[best] {
					best = c
				}
			}
		}
		if best == 0 && space > 0 {
			ps := float64(row[space])
			noSpace *= 1 - ps
			if ps > spaceP {
				spaceP, spaceCol = ps, t
			}
		}
		if best != prev && best != 0 {
			// A narrow space (an italic "r p") can lose to the blank in each of two or three
			// columns although together they more likely hold one than not: the space the greedy
			// reading drops between two characters (spaceWithin).
			if best != space && noSpace < spaceWithin && len(chars) > 0 && chars[len(chars)-1].s != " " {
				chars = append(chars, char{" ", spaceCol, 1 - noSpace})
			}
			chars = append(chars, char{p.chars[best], t, float64(row[best])})
		}
		if best != 0 {
			noSpace, spaceP, spaceCol = 1, 0, -1
		}
		prev = best
	}
	if p.spaceGap > 0 {
		chars = withSpaces(chars, p.spaceGap, func(c char) string { return c.s },
			func(c char) int { return c.col }, func(col int) char { return char{" ", col, -1} }) // p −1: not read, not scored
	}
	line := recLine{script: p.script}
	if len(chars) == 0 {
		return line
	}
	sum := 0.0
	var words [][]char
	var cur []char
	scored := 0
	for _, c := range chars {
		if c.p >= 0 {
			sum += c.p
			scored++
		}
		if strings.TrimSpace(c.s) == "" {
			if len(cur) > 0 {
				words = append(words, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, c)
	}
	if len(cur) > 0 {
		words = append(words, cur)
	}
	line.score = sum / float64(max(scored, 1))

	// width of one character: the mean over words of more than one character
	var widths []float64
	for _, w := range words {
		if len(w) > 1 {
			widths = append(widths, float64(w[len(w)-1].col-w[0].col)*colWidth/float64(len(w)-1))
		}
	}
	lineWidth := min(width, colWidth*float64(steps))
	charWidth := lineWidth / float64(len(chars))
	if len(widths) > 0 {
		charWidth = 0
		for _, v := range widths {
			charWidth += v
		}
		charWidth /= float64(len(widths))
	}
	texts := make([]string, 0, len(words))
	for _, w := range words {
		var b strings.Builder
		ps := 0.0
		for _, c := range w {
			b.WriteString(c.s)
			ps += c.p
		}
		x0 := max(math.Trunc((float64(w[0].col)+0.5)*colWidth-charWidth/2), 0)
		x1 := min(math.Trunc((float64(w[len(w)-1].col)+0.5)*colWidth+charWidth/2), lineWidth)
		line.words = append(line.words, recWord{text: b.String(), p: ps / float64(len(w)), x0: x0, x1: x1})
		texts = append(texts, b.String())
	}
	// words that overlap meet halfway
	for i := 0; i+1 < len(line.words); i++ {
		a, b := &line.words[i], &line.words[i+1]
		if a.x1 > b.x0 {
			d := a.x1 - b.x0
			a.x1 -= d / 2
			b.x0 += d - d/2
		}
	}
	line.text = strings.Join(texts, " ")
	return line
}

// alphabet reads the characters of a recognition model, with CTC's blank first and the space last:
// from PaddleX's inference.yml beside it (PP-OCRv6) or from the model's metadata ("character", one
// per line, as RapidOCR's ONNX models carry them; PP-OCRv5).
func (p *PPOCR) alphabet(r ppocrRec) ([]string, error) {
	if r.dict != "" {
		data, err := os.ReadFile(filepath.Join(p.ModelDir, r.dict))
		if err != nil {
			return nil, err
		}
		dict, err := yamlCharDict(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.dict, err)
		}
		return append(append([]string{""}, dict...), " "), nil
	}
	data, err := os.ReadFile(filepath.Join(p.ModelDir, r.file))
	if err != nil {
		return nil, err
	}
	v, ok := onnxMetadata(data, "character")
	if !ok {
		return nil, errors.New("the recognition model has no alphabet (metadata \"character\")")
	}
	chars := []string{""}
	for _, l := range strings.Split(strings.TrimRight(strings.ReplaceAll(v, "\r\n", "\n"), "\n"), "\n") {
		chars = append(chars, l)
	}
	return append(chars, " "), nil
}

// onnxMetadata finds a value of metadata_props (field 14 of ModelProto, entries of key 1 and value
// 2) in an ONNX file, reading only the outer level of its protobuf.
func onnxMetadata(b []byte, key string) (string, bool) {
	for len(b) > 0 {
		tag, n := uvarint(b)
		if n <= 0 {
			return "", false
		}
		b = b[n:]
		field, typ := tag>>3, tag&7
		switch typ {
		case 0:
			_, n = uvarint(b)
			if n <= 0 {
				return "", false
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return "", false
			}
			b = b[8:]
		case 5:
			if len(b) < 4 {
				return "", false
			}
			b = b[4:]
		case 2:
			l, n := uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return "", false
			}
			msg := b[n : n+int(l)]
			b = b[n+int(l):]
			if field != 14 {
				continue
			}
			var k, v string
			for len(msg) > 0 {
				t, n := uvarint(msg)
				if n <= 0 || t&7 != 2 {
					break
				}
				l, m := uvarint(msg[n:])
				if m <= 0 || uint64(len(msg)-n-m) < l {
					break
				}
				s := string(msg[n+m : n+m+int(l)])
				msg = msg[n+m+int(l):]
				switch t >> 3 {
				case 1:
					k = s
				case 2:
					v = s
				}
			}
			if k == key {
				return v, true
			}
		default:
			return "", false
		}
	}
	return "", false
}

func uvarint(b []byte) (uint64, int) {
	var x uint64
	for i, c := range b {
		if i == 10 {
			return 0, -1
		}
		x |= uint64(c&0x7f) << (7 * i)
		if c < 0x80 {
			return x, i + 1
		}
	}
	return 0, 0
}

// withSpaces puts a space after a full stop, comma, colon or semicolon that lies further from the
// next character than gap times the usual distance of neighbouring characters in the line:
// PP-OCRv6, trained mostly on Chinese, often leaves out that space in Latin script ("Dm.24,5",
// "Stand:14.03.1989"). Between two digits ("24,5", "14.03.") no space goes in, and lines of fewer
// than five characters are left alone.
func withSpaces[C any](chars []C, gap float64, text func(C) string, col func(C) int, space func(int) C) []C {
	isSpace := func(i int) bool { return strings.TrimSpace(text(chars[i])) == "" }
	digit := func(i int) bool {
		s := text(chars[i])
		return s != "" && strings.Trim(s, "0123456789") == ""
	}
	var dists []int
	for i := 1; i < len(chars); i++ {
		if !isSpace(i) && !isSpace(i-1) {
			dists = append(dists, col(chars[i])-col(chars[i-1]))
		}
	}
	if len(dists) < 4 {
		return chars
	}
	sort.Ints(dists)
	usual := float64(dists[len(dists)/2])
	out := make([]C, 0, len(chars)+4)
	for i, c := range chars {
		if i > 0 && !isSpace(i) && strings.ContainsAny(text(chars[i-1]), ".,:;") &&
			!(i > 1 && digit(i-2) && digit(i)) && float64(col(c)-col(chars[i-1])) > gap*usual {
			out = append(out, space((col(c)+col(chars[i-1]))/2))
		}
		out = append(out, c)
	}
	return out
}
