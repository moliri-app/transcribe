// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/moliri-app/transcribe/ocr"
	"github.com/moliri-app/transcribe/ocr/ocrtest"
)

// TestScoreLayout checks the layout scores on the cases Moliri's port (scoreLayout.js) is checked
// on too (testdata/ocr/scoring.fixture.json), so both count the same.
func TestScoreLayout(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(ocrtest.Dir(), "scoring.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name    string
			GT, Got ocr.Layout
			Want    map[string]float64
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Cases {
		s := ocr.ScoreLayout(c.GT, c.Got)
		got := map[string]*float64{"orientation": s.Orientation, "regions": s.Regions,
			"reading_order": s.ReadingOrder, "sections": s.Sections, "table_cells": s.TableCells}
		for k, v := range got {
			want, ok := c.Want[k]
			switch {
			case !ok && v != nil:
				t.Errorf("%s: %s = %v, want none", c.Name, k, *v)
			case ok && v == nil:
				t.Errorf("%s: %s missing, want %v", c.Name, k, want)
			case ok && math.Abs(*v-want) > 1e-9:
				t.Errorf("%s: %s = %v, want %v", c.Name, k, *v, want)
			}
		}
	}
}

// TestScoreTexts checks ocr.Score on the text cases of scoring.fixture.json, which Moliri's port
// (scoreLayout.js) is checked on too.
func TestScoreTexts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(ocrtest.Dir(), "scoring.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Texts []struct {
			Name, GT, Text string
			CharErrors     float64 `json:"char_errors"`
			WordsFound     float64 `json:"words_found"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Texts {
		cer, found := ocr.Score(c.GT, c.Text)
		if math.Abs(cer-c.CharErrors) > 1e-9 || math.Abs(found-c.WordsFound) > 1e-9 {
			t.Errorf("%s: %v / %v, want %v / %v", c.Name, cer, found, c.CharErrors, c.WordsFound)
		}
	}
}

// TestLayoutOf: a region per paragraph in the order of the lines, the lines as the reading.
func TestLayoutOf(t *testing.T) {
	p := ocr.Page{Width: 100, Height: 100, Lines: []ocr.Line{
		{BBox: ocr.Box{0, 0, 50, 10}, Para: 0, Text: "a"},
		{BBox: ocr.Box{0, 12, 60, 10}, Para: 0, Text: "b"},
		{Para: 1, Text: "no box"},
		{BBox: ocr.Box{0, 40, 30, 10}, Para: 1, Text: "c"},
	}}
	l := ocr.LayoutOf(p)
	if len(l.Regions) != 2 || l.Regions[0].BBox != (ocr.Box{0, 0, 60, 22}) || l.Regions[1].Order != 2 {
		t.Errorf("regions: %+v", l.Regions)
	}
	if len(l.Reading) != 3 {
		t.Errorf("reading: %v", l.Reading)
	}
}
