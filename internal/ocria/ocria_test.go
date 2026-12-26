// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocria

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/ocr"
	"github.com/moliri-app/transcribe/ort"
)

// The licence travels with the app exactly as published: a changed text needs a new TermsVersion.
func TestLicenceUnchanged(t *testing.T) {
	sum := sha256.Sum256([]byte(License))
	if got := hex.EncodeToString(sum[:]); got != "e371da791402bf9595ecf02adc455905ae453225a978024b9ebe5da9979b16cd" {
		t.Errorf("licence %s (TermsVersion %s)", got, TermsVersion)
	}
}

func TestFilesPinned(t *testing.T) {
	for _, f := range Files() {
		if len(f.Sum) != 64 || f.Size <= 0 || !strings.Contains(f.URL(), "/resolve/"+commit+"/") {
			t.Errorf("%+v %s", f, f.URL())
		}
	}
	if n := len(Missing(t.TempDir())); n != len(Files()) {
		t.Errorf("missing in an empty folder: %d of %d", n, len(Files()))
	}
}

func TestNotReadyWithoutModels(t *testing.T) {
	e := &Engine{Nets: &ort.Nets{}, Dir: t.TempDir()}
	if i := e.Info(); i.Usable || i.Ready || i.ID != ID {
		t.Errorf("%+v", i)
	}
	if !e.ByChoice() {
		t.Error("the automatic choice may take it")
	}
	e.Close() // nothing loaded
}

func TestCleanLatin(t *testing.T) {
	for in, want := range map[string]string{
		"Мuseum":           "Museum", // Cyrillic М
		"Inventаr Nr. 12":  "Inventar Nr. 12",
		"Москва":           "Москва",
		"α = 0.05":         "α = 0.05",
		"Zinnteller  1857": "Zinnteller  1857",
		"":                 "",
	} {
		if got := cleanLatin(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestLogicalOrder(t *testing.T) {
	// "שלום 12" seen from the left: the number, then the word's letters from its end
	if got := logical("12 םולש"); got != "שלום 12" {
		t.Errorf("%q", got)
	}
}

// Four quarter turns are the picture again, and one moves the first pixel to the edge it belongs to.
func TestTurned(t *testing.T) {
	p := newPic(3, 2, 1)
	for i := range p.pix {
		p.pix[i] = uint8(i)
	}
	q := p
	for range 4 {
		q = q.turned(1)
	}
	if q.w != 3 || q.h != 2 || string(q.pix) != string(p.pix) {
		t.Errorf("four turns: %d×%d %v", q.w, q.h, q.pix)
	}
	if h := p.turned(2); h.pix[0] != 5 || h.pix[5] != 0 {
		t.Errorf("half a turn: %v", h.pix)
	}
}

func TestPerspective(t *testing.T) {
	src, dst := quad{{10, 10}, {110, 20}, {105, 60}, {12, 50}}, box(0, 0, 100, 40)
	m := perspective(src, dst)
	inv := inverse(m)
	at := func(m [9]float64, p point) point {
		w := m[6]*p[0] + m[7]*p[1] + m[8]
		return point{(m[0]*p[0] + m[1]*p[1] + m[2]) / w, (m[3]*p[0] + m[4]*p[1] + m[5]) / w}
	}
	for i := range src {
		if d := dist(at(m, src[i]), dst[i]); d > 1e-6 || math.IsNaN(d) {
			t.Errorf("corner %d: off by %g", i, d)
		}
		if d := dist(at(inv, dst[i]), src[i]); d > 1e-6 || math.IsNaN(d) {
			t.Errorf("corner %d back: off by %g", i, d)
		}
	}
}

func TestNestedEchoes(t *testing.T) {
	qs := []quad{box(0, 0, 300, 20), box(200, 2, 290, 18), box(0, 40, 90, 60)}
	got := nestedEchoes(qs, []reading{{text: "Eiche, 12 cm"}, {text: "12 cm"}, {text: "12 cm"}})
	if got[0] || !got[1] || got[2] {
		t.Errorf("%v", got)
	}
}

// TestReadsTypedCard reads two images of the test set when the runtime and the models are given:
// TRANSCRIBE_ORT_LIB (the folder of onnxruntime) and TRANSCRIBE_OCRIA_MODELS (the folder of OCRia nano).
func TestReadsTypedCard(t *testing.T) {
	lib, dir := os.Getenv("TRANSCRIBE_ORT_LIB"), os.Getenv("TRANSCRIBE_OCRIA_MODELS")
	if lib == "" || dir == "" {
		t.Skip("TRANSCRIBE_ORT_LIB and TRANSCRIBE_OCRIA_MODELS not set")
	}
	e := &Engine{Nets: &ort.Nets{Runtime: func(context.Context) (string, bool, error) { return lib, false, nil }}, Dir: dir}
	defer e.Close()
	if i := e.Info(); !i.Usable {
		t.Fatalf("not usable: %+v", i)
	}
	for name, most := range map[string]float64{"typed-card": 0.02, "karteikarte": 0.02} {
		path := filepath.Join("..", "..", "testdata", "ocr", name)
		res, err := e.Read(t.Context(), path+".jpg", ocr.Options{}, 4)
		if err != nil {
			t.Fatal(err)
		}
		var text []string
		for _, l := range res.Pages[0].Lines {
			text = append(text, l.Text)
			for _, w := range l.Words {
				if w.BBox[0] < l.BBox[0]-2 || w.BBox[0]+w.BBox[2] > l.BBox[0]+l.BBox[2]+2 {
					t.Errorf("%s: word %q at %v leaves its line %v", name, w.W, w.BBox, l.BBox)
				}
			}
		}
		gt, err := os.ReadFile(path + ".gt.txt")
		if err != nil {
			t.Fatal(err)
		}
		words, found := strings.Fields(string(gt)), 0
		read := " " + strings.Join(strings.Fields(strings.Join(text, " ")), " ") + " "
		for _, w := range words {
			if strings.Contains(read, " "+w+" ") {
				found++
			}
		}
		if miss := 1 - float64(found)/float64(len(words)); miss > most+0.03 {
			t.Errorf("%s: %.0f %% of the words missing\n%s", name, 100*miss, strings.Join(text, "\n"))
		}
	}
}
