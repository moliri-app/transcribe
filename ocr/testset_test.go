// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr_test

import (
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/ocr"
	"github.com/moliri-app/transcribe/ocr/ocrtest"
)

// TestTestSetProgram reads the test set with the tesseract program when it is installed with the
// models the cases need (deu, frak2021). The library on Windows: internal/tesslib.
func TestTestSetProgram(t *testing.T) {
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract not installed")
	}
	tess := &ocr.Tesseract{}
	if _, err := tess.Clean(ocr.Options{Languages: "deu+frak2021"}); err != nil {
		t.Skip(err)
	}
	ocrtest.Run(t, ocr.NewRegistry("test", tess), "tesseract")
}

// TestTestSetFiles checks the test set itself (testdata/ocr): every sample of set.json has its
// image, ground truth and licence, every layout file fits its image and the schema's rules, no file
// lies there that belongs to no sample, and the whole set stays within its size budget (README.md),
// so the copy in Moliri stays small.
func TestTestSetFiles(t *testing.T) {
	const budget = 15 << 20
	samples, err := ocrtest.LoadSet()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{"README.md": true, "set.json": true, "layout.schema.json": true, "scoring.fixture.json": true}
	kinds := map[string]bool{"text": true, "title": true, "table": true, "figure": true, "header": true, "footer": true}
	names := map[string]bool{}
	for _, s := range samples {
		if names[s.Name] {
			t.Errorf("%s twice in set.json", s.Name)
		}
		names[s.Name] = true
		if s.Kind == "" || s.Languages == "" {
			t.Errorf("%s: kind or languages missing", s.Name)
		}
		for _, ext := range []string{".jpg", ".gt.txt", ".license", ".gt.txt.license", ".layout.json"} {
			known[s.Name+ext] = true
		}
		f, err := os.Open(s.Image())
		if err != nil {
			t.Error(err)
			continue
		}
		cfg, err := jpeg.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Errorf("%s.jpg: %v", s.Name, err)
			continue
		}
		if max(cfg.Width, cfg.Height) > 2000 {
			t.Errorf("%s.jpg: %d×%d, more than 2000 px", s.Name, cfg.Width, cfg.Height)
		}
		if gt, err := s.GroundTruth(); err != nil || strings.TrimSpace(gt) == "" {
			t.Errorf("%s.gt.txt: empty or missing (%v)", s.Name, err)
		}
		_, e1 := os.Stat(filepath.Join(ocrtest.Dir(), s.Name+".license"))
		_, e2 := os.Stat(filepath.Join(ocrtest.Dir(), s.Name+".gt.txt.license"))
		if e1 != nil && e2 != nil {
			t.Errorf("%s: no .license", s.Name)
		}
		l, err := s.LayoutTruth()
		if err != nil {
			t.Error(err)
		}
		if l == nil {
			continue
		}
		inside := func(b ocr.Box, what string) {
			if b[0] < 0 || b[1] < 0 || b[2] <= 0 || b[3] <= 0 || b[0]+b[2] > cfg.Width || b[1]+b[3] > cfg.Height {
				t.Errorf("%s: %s %v outside the image %d×%d", s.Name, what, b, cfg.Width, cfg.Height)
			}
		}
		switch l.Orientation {
		case 0, 90, 180, 270:
		default:
			t.Errorf("%s: orientation %d", s.Name, l.Orientation)
		}
		orders := map[int]bool{}
		for _, r := range l.Regions {
			if !kinds[r.Kind] {
				t.Errorf("%s: region kind %q", s.Name, r.Kind)
			}
			if r.Order > 0 && orders[r.Order] {
				t.Errorf("%s: reading order %d twice", s.Name, r.Order)
			}
			orders[r.Order] = true
			inside(r.BBox, "region")
		}
		for _, sec := range l.Sections {
			if sec.BBox != (ocr.Box{}) {
				inside(sec.BBox, "section "+sec.Value)
			}
		}
		for _, tb := range l.Tables {
			if tb.BBox != (ocr.Box{}) {
				inside(tb.BBox, "table")
			}
			for _, c := range tb.Cells {
				if c.Row >= tb.Rows || c.Col >= tb.Cols {
					t.Errorf("%s: cell %d/%d outside %d×%d", s.Name, c.Row, c.Col, tb.Rows, tb.Cols)
				}
				if c.BBox != (ocr.Box{}) {
					inside(c.BBox, "cell "+c.Text)
				}
			}
		}
	}
	var size int64
	entries, err := os.ReadDir(ocrtest.Dir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if !known[e.Name()] {
			t.Errorf("%s belongs to no sample of set.json", e.Name())
		}
		if info, err := e.Info(); err == nil {
			size += info.Size()
		}
	}
	if size > budget {
		t.Errorf("the test set has %.1f MB, more than its budget of %d MB", float64(size)/(1<<20), budget>>20)
	}
	t.Logf("%d samples, %.1f MB", len(samples), float64(size)/(1<<20))
}
