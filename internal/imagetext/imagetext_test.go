// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package imagetext

import (
	"testing"

	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/ocr"
)

func card() *ocr.Result {
	return &ocr.Result{Format: 1, Engine: "desktop:tesseract-5.0.0", Language: "deu", Layout: "lines", Pages: []ocr.Page{{Width: 1000, Height: 600, Lines: []ocr.Line{
		{BBox: ocr.Box{100, 50, 400, 40}, Para: 0, Text: "Inventarnr. 1234"},
		{BBox: ocr.Box{100, 100, 500, 40}, Para: 0, Text: "Zinnteiler, graviert"},
		{BBox: ocr.Box{100, 300, 300, 40}, Para: 1, Text: "Schenkung 1912"},
	}}}}
}

func TestApply(t *testing.T) {
	c := Corrections{Lines: []Correction{
		{Page: 0, BBox: ocr.Box{102, 101, 498, 40}, Text: "Zinnteller, graviert"}, // the same line, its box a little off
		{Page: 0, BBox: ocr.Box{100, 300, 300, 40}, Text: ""},                     // removed
		{Page: 0, BBox: ocr.Box{800, 500, 50, 20}, Text: "nirgends"},              // matches no line
		{Page: 3, BBox: ocr.Box{100, 50, 400, 40}, Text: "keine Seite"},
	}}
	f := Apply(card(), c)
	l := f.Pages[0].Lines
	if l[1].Text != "Zinnteller, graviert" || !l[1].Edited || l[1].MachineText == nil || *l[1].MachineText != "Zinnteiler, graviert" {
		t.Errorf("corrected line: %+v", l[1])
	}
	if l[0].Edited || l[0].MachineText != nil {
		t.Errorf("untouched line: %+v", l[0])
	}
	if l[2].Text != "" || !l[2].Edited {
		t.Errorf("removed line: %+v", l[2])
	}
	if f.CorrectionsUnmatched != 2 {
		t.Errorf("unmatched %d, want 2", f.CorrectionsUnmatched)
	}
	if f.Edited() != 2 {
		t.Errorf("edited %d, want 2", f.Edited())
	}
	if got, want := f.Text(), "Inventarnr. 1234\nZinnteller, graviert"; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
	if got, want := Apply(card(), Corrections{}).Text(), "Inventarnr. 1234\nZinnteiler, graviert\n\nSchenkung 1912"; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
}

func TestClean(t *testing.T) {
	c := Clean(Corrections{Lines: []Correction{
		{Page: 0, BBox: ocr.Box{1, 2, 3, 4}, Text: "  erst \n so "},
		{Page: -1, BBox: ocr.Box{1, 2, 3, 4}, Text: "keine Seite"},
		{Page: 0, BBox: ocr.Box{1, 2, 0, 4}, Text: "kein Kasten"},
		{Page: 0, BBox: ocr.Box{1, 2, 3, 4}, Text: "dann so"},
	}})
	if len(c.Lines) != 1 || c.Lines[0].Text != "dann so" {
		t.Errorf("clean: %+v", c.Lines)
	}
}

func TestStore(t *testing.T) {
	d := t.TempDir()
	if f, _, err := Load(d, "karte"); f != nil || err != nil {
		t.Fatalf("before reading: %v %v", f, err)
	}
	if err := SaveMachine(d, "karte", Machine{Options: jobs.OCROptions{Languages: "deu", Layout: "lines"}, Result: card()}); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCorrections(d, "karte", Corrections{Lines: []Correction{{Page: 0, BBox: ocr.Box{100, 100, 500, 40}, Text: "Zinnteller"}}}); err != nil {
		t.Fatal(err)
	}
	// read again: the corrections stay
	if err := SaveMachine(d, "karte", Machine{Options: jobs.OCROptions{Engine: "onnx"}, Result: card()}); err != nil {
		t.Fatal(err)
	}
	f, c, err := Load(d, "karte")
	if err != nil || f == nil || len(c.Lines) != 1 || f.Pages[0].Lines[1].Text != "Zinnteller" {
		t.Fatalf("load: %v %+v %+v", err, f, c)
	}
	m, _ := LoadMachine(d, "karte")
	if m.Options.Engine != "onnx" {
		t.Errorf("options: %+v", m.Options)
	}
}
