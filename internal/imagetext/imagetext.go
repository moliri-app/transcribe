// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package imagetext keeps the text of the images in the library, read by the app's text
// recognition (package ocr) and corrected by people in the OCR editor, as Moliri keeps the text of
// its images (its file window, tab "Text"): in <data>/results/<stem>/ beside what a recording keeps
// there.
//
//   - _ocr.json: what the engine read (format 1, docs/ocr-api.md) with the options it was asked for;
//     a new reading replaces it.
//   - _ocr_annotations.json: the corrections, {"lines": [{"page", "bbox", "text"}]}, each matched to
//     the line of the machine result whose box covers its box best (at least half); so they stay
//     when the image is read again and the line is found again.
//
// Final is the machine result with the corrections, the shape the OCR editor (mirrored from Moliri,
// files/ocr/ocrModel.js) reads: a corrected line has its text, "edited" and the machine's text in
// "machine_text"; corrections that match no line are counted in "corrections_unmatched".
// The matching is Moliri's (apps/api/src/services/textJobs/common.ts: ocrApply).
package imagetext

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/ocr"
)

const (
	MachineFile     = "_ocr.json"
	CorrectionsFile = "_ocr_annotations.json"

	// maxCorrections and maxText bound what a page may save, as in Moliri.
	maxCorrections = 5000
	maxText        = 2000
)

// Machine is what the engine read, and how it was asked to.
type Machine struct {
	Options jobs.OCROptions `json:"options"`
	Result  *ocr.Result     `json:"result"`
}

// Correction is a line people typed anew: on which page, where (the box of the line as it was
// read) and what it says. An empty text removes the line from the text.
type Correction struct {
	Page int     `json:"page"`
	BBox ocr.Box `json:"bbox"`
	Text string  `json:"text"`
}

// Corrections are all of an image.
type Corrections struct {
	Lines []Correction `json:"lines"`
}

// Line is a line of the final text.
type Line struct {
	ocr.Line
	Edited      bool    `json:"edited,omitempty"`
	MachineText *string `json:"machine_text,omitempty"`
}

type Page struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Lines  []Line `json:"lines"`
}

// Final is the machine result with the corrections.
type Final struct {
	Format               int    `json:"format"`
	Engine               string `json:"engine"`
	Language             string `json:"language,omitempty"`
	Layout               string `json:"layout,omitempty"`
	Pages                []Page `json:"pages"`
	CorrectionsUnmatched int    `json:"corrections_unmatched,omitempty"`
}

func dir(dataDir, stem string) string { return filepath.Join(dataDir, "results", stem) }

// LoadMachine reads what the engine read of the image of stem; nil, nil if it was not read yet.
func LoadMachine(dataDir, stem string) (*Machine, error) {
	var m Machine
	err := fileutil.ReadJSON(filepath.Join(dir(dataDir, stem), MachineFile), &m)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if m.Result == nil {
		return nil, errors.New(MachineFile + " holds no result")
	}
	return &m, nil
}

// SaveMachine keeps a new reading; the corrections stay.
func SaveMachine(dataDir, stem string, m Machine) error {
	d := dir(dataDir, stem)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	return fileutil.WriteJSON(filepath.Join(d, MachineFile), m)
}

// LoadCorrections reads the corrections of the image of stem; none if there are none.
func LoadCorrections(dataDir, stem string) (Corrections, error) {
	var c Corrections
	err := fileutil.ReadJSON(filepath.Join(dir(dataDir, stem), CorrectionsFile), &c)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Corrections{Lines: []Correction{}}, err
	}
	return Clean(c), nil
}

// SaveCorrections keeps the corrections as given (cleaned).
func SaveCorrections(dataDir, stem string, c Corrections) (Corrections, error) {
	c = Clean(c)
	d := dir(dataDir, stem)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return c, err
	}
	return c, fileutil.WriteJSON(filepath.Join(d, CorrectionsFile), c)
}

// Clean keeps the corrections that say where they are (a page, a box with a size), with their
// text on one line; of two for the same place the later.
func Clean(c Corrections) Corrections {
	out := Corrections{Lines: []Correction{}}
	seen := map[[5]int]int{}
	for i, l := range c.Lines {
		if i >= maxCorrections {
			break
		}
		if l.Page < 0 || l.BBox[2] <= 0 || l.BBox[3] <= 0 {
			continue
		}
		l.Text = cleanText(l.Text)
		key := [5]int{l.Page, l.BBox[0], l.BBox[1], l.BBox[2], l.BBox[3]}
		if at, ok := seen[key]; ok {
			out.Lines[at] = l
			continue
		}
		seen[key] = len(out.Lines)
		out.Lines = append(out.Lines, l)
	}
	return out
}

// cleanText is the text on one line, without spaces at its ends, cut at maxText characters.
func cleanText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxText {
		s = string([]rune(s)[:maxText])
	}
	return s
}

// overlap is how much two boxes cover each other (intersection over union).
func overlap(a, b ocr.Box) float64 {
	w := min(a[0]+a[2], b[0]+b[2]) - max(a[0], b[0])
	h := min(a[1]+a[3], b[1]+b[3]) - max(a[1], b[1])
	if w <= 0 || h <= 0 {
		return 0
	}
	inter := float64(w * h)
	return inter / (float64(a[2]*a[3]+b[2]*b[3]) - inter)
}

// Apply is the machine result with the corrections: each goes to the line of its page whose box
// covers its box best, at least half.
func Apply(r *ocr.Result, c Corrections) Final {
	f := Final{Format: r.Format, Engine: r.Engine, Language: r.Language, Layout: r.Layout, Pages: make([]Page, len(r.Pages))}
	for i, p := range r.Pages {
		lines := make([]Line, len(p.Lines))
		for j, l := range p.Lines {
			lines[j] = Line{Line: l}
		}
		f.Pages[i] = Page{Width: p.Width, Height: p.Height, Lines: lines}
	}
	for _, corr := range c.Lines {
		if corr.Page < 0 || corr.Page >= len(f.Pages) {
			f.CorrectionsUnmatched++
			continue
		}
		lines := f.Pages[corr.Page].Lines
		best, bestOverlap := -1, 0.5
		for j, l := range lines {
			if l.BBox[2] <= 0 || l.BBox[3] <= 0 {
				continue
			}
			if o := overlap(l.BBox, corr.BBox); o >= bestOverlap {
				best, bestOverlap = j, o
			}
		}
		if best < 0 {
			f.CorrectionsUnmatched++
			continue
		}
		l := &lines[best]
		if l.MachineText == nil {
			machine := l.Text
			l.MachineText = &machine
		}
		l.Text, l.Edited = corr.Text, true
	}
	return f
}

// Text is the plain text: one line per line, an empty line between paragraphs and pages; lines
// people emptied left out.
func (f Final) Text() string {
	var b strings.Builder
	lastPage, lastPara := -1, -1
	for i, p := range f.Pages {
		for _, l := range p.Lines {
			t := strings.Join(strings.Fields(l.Text), " ")
			if t == "" {
				continue
			}
			switch {
			case lastPage < 0:
			case lastPage != i || lastPara != l.Para:
				b.WriteString("\n\n")
			default:
				b.WriteByte('\n')
			}
			b.WriteString(t)
			lastPage, lastPara = i, l.Para
		}
	}
	return b.String()
}

// Edited counts the lines people corrected.
func (f Final) Edited() int {
	n := 0
	for _, p := range f.Pages {
		for _, l := range p.Lines {
			if l.Edited {
				n++
			}
		}
	}
	return n
}

// Load is the final text of the image of stem; nil, nil if it was not read yet.
func Load(dataDir, stem string) (*Final, Corrections, error) {
	m, err := LoadMachine(dataDir, stem)
	if err != nil || m == nil {
		return nil, Corrections{Lines: []Correction{}}, err
	}
	c, err := LoadCorrections(dataDir, stem)
	if err != nil {
		return nil, c, err
	}
	f := Apply(m.Result, c)
	return &f, c, nil
}
