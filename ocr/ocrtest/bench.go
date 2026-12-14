// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocrtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/moliri-app/transcribe/ocr"
)

// Sample is one image of the test set as testdata/ocr/set.json lists it.
type Sample struct {
	Name string `json:"name"`
	// Kind groups the samples in the benchmark's tables: card, label, form, typed, table, photo,
	// handwriting, kurrent, fraktur, cyrillic, greek, japanese.
	Kind string `json:"kind"`
	// Languages are the models to read it with, in Tesseract's names ("deu", "deu+frak2021", "rus").
	Languages string `json:"languages"`
	// Layout is Tesseract's page layout for it (auto when empty; lines for cards, block for labels).
	Layout string `json:"layout,omitempty"`
	// Split is how Moliri's import should cut the page into objects (its detectSplit: "document" =
	// one object), where that is clear; scored by Moliri's baseline of the import heuristics only.
	Split string `json:"split,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Image is the path of the sample's image.
func (s Sample) Image() string { return filepath.Join(Dir(), s.Name+".jpg") }

// GroundTruth is the sample's text (<name>.gt.txt).
func (s Sample) GroundTruth() (string, error) {
	b, err := os.ReadFile(filepath.Join(Dir(), s.Name+".gt.txt"))
	return string(b), err
}

// LayoutTruth is the sample's layout (<name>.layout.json); nil when it has none.
func (s Sample) LayoutTruth() (*ocr.Layout, error) {
	b, err := os.ReadFile(filepath.Join(Dir(), s.Name+".layout.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var l ocr.Layout
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("%s.layout.json: %w", s.Name, err)
	}
	return &l, nil
}

// LoadSet reads the list of samples (testdata/ocr/set.json).
func LoadSet() ([]Sample, error) {
	b, err := os.ReadFile(filepath.Join(Dir(), "set.json"))
	if err != nil {
		return nil, err
	}
	var set struct {
		Samples []Sample `json:"samples"`
	}
	if err := json.Unmarshal(b, &set); err != nil {
		return nil, fmt.Errorf("set.json: %w", err)
	}
	return set.Samples, nil
}

// Select keeps the samples whose name or kind is one of the comma-separated words of only; all
// when only is empty.
func Select(samples []Sample, only string) []Sample {
	if strings.TrimSpace(only) == "" {
		return samples
	}
	want := strings.Split(only, ",")
	var out []Sample
	for _, s := range samples {
		if slices.Contains(want, s.Name) || slices.Contains(want, s.Kind) {
			out = append(out, s)
		}
	}
	return out
}

// Setting is one way of reading the test set: an engine of a registry with its options per sample.
type Setting struct {
	Name   string // the column in the tables: "tesseract", "onnx", "onnx (GPU)"
	Engine string // the engine's ID in the registry
	Device string // cpu or gpu, for the tables
	// Options for one sample; nil = the sample's languages and layout.
	Options func(Sample) ocr.Options
	// Repeat reads each sample this often and keeps the fastest time (a graphics card tunes itself
	// to every new page size on the first reading); 0 or 1 = once.
	Repeat int
}

// Row is the result of one sample read with one setting.
type Row struct {
	Sample     string           `json:"sample"`
	Kind       string           `json:"kind"`
	Setting    string           `json:"setting"`
	Engine     string           `json:"engine,omitempty"` // what the result says: "test:onnx-ppocr-v5"
	Device     string           `json:"device,omitempty"`
	Seconds    float64          `json:"seconds"`
	CharErrors float64          `json:"char_errors"` // 0–1
	WordsFound float64          `json:"words_found"` // 0–1
	Layout     *ocr.LayoutScore `json:"layout,omitempty"`
	Error      string           `json:"error,omitempty"`
}

// Bench reads every sample with the setting and scores the text (ocr.Score) and, where the sample
// has a layout, the layout the engine's lines give (ocr.LayoutOf, ocr.ScoreLayout). The first
// sample is read once before, untimed, so loading the models does not count. keep, when not nil,
// gets every result (to write it out for Moliri's baseline of the import heuristics).
func Bench(ctx context.Context, reg *ocr.Registry, set Setting, samples []Sample, threads int, keep func(Sample, *ocr.Result)) []Row {
	opts := set.Options
	if opts == nil {
		opts = func(s Sample) ocr.Options { return ocr.Options{Languages: s.Languages, Layout: s.Layout} }
	}
	read := func(s Sample) (*ocr.Result, error) {
		e, o, err := reg.Prepare(set.Engine, opts(s))
		if err != nil {
			return nil, err
		}
		return reg.Read(ctx, e, s.Image(), o, threads)
	}
	if len(samples) > 0 {
		_, _ = read(samples[0])
	}
	var rows []Row
	for _, s := range samples {
		row := Row{Sample: s.Name, Kind: s.Kind, Setting: set.Name, Device: set.Device}
		if _, err := s.GroundTruth(); err != nil {
			row.Error = err.Error()
			rows = append(rows, row)
			continue
		}
		var res *ocr.Result
		var err error
		for i := range max(1, set.Repeat) {
			start := time.Now()
			res, err = read(s)
			if secs := time.Since(start).Seconds(); i == 0 || secs < row.Seconds {
				row.Seconds = secs
			}
			if err != nil {
				break
			}
		}
		if err != nil {
			row.Error = err.Error()
			rows = append(rows, row)
			continue
		}
		scoreRow(s, &row, res)
		if keep != nil {
			keep(s, res)
		}
		rows = append(rows, row)
	}
	return rows
}

// scoreRow fills in a row's scores from the result read.
func scoreRow(s Sample, row *Row, res *ocr.Result) {
	row.Engine = res.Engine
	gt, err := s.GroundTruth()
	if err != nil {
		row.Error = err.Error()
		return
	}
	row.CharErrors, row.WordsFound = ocr.Score(gt, res.Text())
	row.Layout = nil
	if lt, err := s.LayoutTruth(); err != nil {
		row.Error = err.Error()
	} else if lt != nil && len(res.Pages) > 0 {
		sc := ocr.ScoreLayout(*lt, ocr.LayoutOf(res.Pages[0]))
		row.Layout = &sc
	}
}

// Rescore scores the rows of an earlier run again against the set as it is now, from the results
// kept then (load gives a row's result), so a corrected ground truth or scoring needs no new
// reading; the seconds stay. Rows that failed and rows of samples no longer selected are kept as
// they are or dropped.
func Rescore(rows []Row, samples []Sample, load func(Row) (*ocr.Result, error)) ([]Row, error) {
	byName := map[string]Sample{}
	for _, s := range samples {
		byName[s.Name] = s
	}
	var out []Row
	for _, r := range rows {
		s, ok := byName[r.Sample]
		if !ok {
			continue
		}
		if r.Error == "" {
			res, err := load(r)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", r.Setting, r.Sample, err)
			}
			r.Kind = s.Kind
			scoreRow(s, &r, res)
		}
		out = append(out, r)
	}
	return out, nil
}

// Markdown writes the benchmark's tables: per kind of sample the mean character errors, words found
// and seconds per page of every setting, then the layout scores per kind, then every sample.
func Markdown(rows []Row) string {
	var settings, kinds, samples []string
	kindOf := map[string]string{}
	for _, r := range rows {
		if !slices.Contains(settings, r.Setting) {
			settings = append(settings, r.Setting)
		}
		if !slices.Contains(kinds, r.Kind) {
			kinds = append(kinds, r.Kind)
		}
		if !slices.Contains(samples, r.Sample) {
			samples = append(samples, r.Sample)
		}
		kindOf[r.Sample] = r.Kind
	}
	at := map[[2]string]Row{}
	for _, r := range rows {
		at[[2]string{r.Sample, r.Setting}] = r
	}
	var b strings.Builder
	head := func(first string, n bool) {
		b.WriteString("| " + first + " |")
		if n {
			b.WriteString(" n |")
		}
		for _, s := range settings {
			b.WriteString(" " + s + " |")
		}
		b.WriteString("\n|---|")
		if n {
			b.WriteString("--:|")
		}
		b.WriteString(strings.Repeat("--:|", len(settings)) + "\n")
	}

	b.WriteString("Character errors / words found / seconds per page, mean per kind:\n\n")
	head("Kind", true)
	for _, k := range kinds {
		var names []string
		for _, s := range samples {
			if kindOf[s] == k {
				names = append(names, s)
			}
		}
		fmt.Fprintf(&b, "| %s | %d |", k, len(names))
		for _, set := range settings {
			var cer, words, secs []float64
			failed := 0
			for _, s := range names {
				r := at[[2]string{s, set}]
				if r.Error != "" || r.Setting == "" {
					failed++
					continue
				}
				cer, words, secs = append(cer, r.CharErrors), append(words, r.WordsFound), append(secs, r.Seconds)
			}
			b.WriteString(" " + textCell(cer, words, secs, failed) + " |")
		}
		b.WriteString("\n")
	}

	b.WriteString("\nLayout from the engine's result (its regions, else paragraphs as regions): orientation right / region IoU / reading order / table cells, mean per kind:\n\n")
	head("Kind", true)
	for _, k := range kinds {
		var names []string
		for _, s := range samples {
			if kindOf[s] != k {
				continue
			}
			for _, set := range settings {
				if at[[2]string{s, set}].Layout != nil {
					names = append(names, s)
					break
				}
			}
		}
		if len(names) == 0 {
			continue
		}
		fmt.Fprintf(&b, "| %s | %d |", k, len(names))
		for _, set := range settings {
			var o, reg, ord, cells []float64
			for _, s := range names {
				l := at[[2]string{s, set}].Layout
				if l == nil {
					continue
				}
				o, reg, ord, cells = add(o, l.Orientation), add(reg, l.Regions), add(ord, l.ReadingOrder), add(cells, l.TableCells)
			}
			fmt.Fprintf(&b, " %s / %s / %s / %s |", pct(o), pct(reg), pct(ord), pct(cells))
		}
		b.WriteString("\n")
	}

	b.WriteString("\nEvery sample: character errors / words found / seconds:\n\n")
	head("Sample", false)
	for _, s := range samples {
		fmt.Fprintf(&b, "| %s (%s) |", s, kindOf[s])
		for _, set := range settings {
			r, ok := at[[2]string{s, set}]
			switch {
			case !ok:
				b.WriteString(" |")
			case r.Error != "":
				b.WriteString(" – |")
			default:
				fmt.Fprintf(&b, " %.1f %% / %.0f %% / %.1f s |", r.CharErrors*100, r.WordsFound*100, r.Seconds)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\nEvery sample with a layout: region IoU / reading order / table cells:\n\n")
	head("Sample", false)
	for _, s := range samples {
		var cells []string
		any := false
		for _, set := range settings {
			l := at[[2]string{s, set}].Layout
			if l == nil {
				cells = append(cells, " |")
				continue
			}
			any = true
			cells = append(cells, fmt.Sprintf(" %s / %s / %s |", pct(add(nil, l.Regions)), pct(add(nil, l.ReadingOrder)), pct(add(nil, l.TableCells))))
		}
		if any {
			fmt.Fprintf(&b, "| %s (%s) |%s\n", s, kindOf[s], strings.Join(cells, ""))
		}
	}
	var errs []string
	for _, r := range rows {
		if r.Error != "" {
			errs = append(errs, fmt.Sprintf("- %s, %s: %s", r.Sample, r.Setting, firstLine(r.Error)))
		}
	}
	if len(errs) > 0 {
		b.WriteString("\n– = not read:\n\n" + strings.Join(errs, "\n") + "\n")
	}
	return b.String()
}

func textCell(cer, words, secs []float64, failed int) string {
	if len(cer) == 0 {
		return "–"
	}
	s := fmt.Sprintf("%.1f %% / %.0f %% / %.1f s", mean(cer)*100, mean(words)*100, mean(secs))
	if failed > 0 {
		s += fmt.Sprintf(" (%d –)", failed)
	}
	return s
}

func add(xs []float64, p *float64) []float64 {
	if p == nil {
		return xs
	}
	return append(xs, *p)
}

func pct(xs []float64) string {
	if len(xs) == 0 {
		return "–"
	}
	return fmt.Sprintf("%.0f %%", mean(xs)*100)
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}
