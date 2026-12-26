// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/live"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/ocr"
)

// nanoFake stands for OCRia nano: read by choice only.
type nanoFake struct {
	ocrFake
	there bool
}

func (f *nanoFake) Info() ocr.Info {
	return ocr.Info{ID: ocria.ID, Name: "OCRia nano", Usable: f.there, Ready: f.there, Layouts: []string{"auto"}, Boxes: "words"}
}
func (f *nanoFake) ByChoice() bool { return true }
func (f *nanoFake) Clean(ocr.Options) (ocr.Options, error) {
	return ocr.Options{Layout: "auto"}, nil
}
func (f *nanoFake) Read(ctx context.Context, path string, o ocr.Options, n int) (*ocr.Result, error) {
	r, err := f.ocrFake.Read(ctx, path, o, n)
	if err == nil {
		r.Engine = "ocria-nano-1.5.2"
	}
	return r, err
}

func newOCRiaServer(t *testing.T) (*Server, *nanoFake) {
	t.Helper()
	nano, other := &nanoFake{there: true}, &ocrFake{}
	run := func(context.Context, string, string, jobs.Options, jobs.Progress) error { return nil }
	noLive := func(context.Context, string) (live.Stream, error) { return nil, errors.New("no live in tests") }
	return startServer(t, Config{DataDir: t.TempDir(), Runner: run, Live: noLive,
		OCR: ocr.NewRegistry("desktop", other), OwnOCR: ocr.NewRegistry("desktop", other, nano)}), nano
}

var fromPage = map[string]string{"Origin": "http://localhost:8765", "Content-Type": "image/png"}

// OCRia nano reads for the app's own pages alone: its licence does not let the app offer it to others.
func TestOCRiaIsForOwnPages(t *testing.T) {
	s, nano := newOCRiaServer(t)
	if b := do(s, "GET", "/api/ocr/engines", "", nil).Body.String(); strings.Contains(b, "ocria") || !strings.Contains(b, "tesseract") {
		t.Errorf("offered to programs: %s", b)
	}
	if b := do(s, "GET", "/api/image/engines", "", nil).Body.String(); !strings.Contains(b, `"id":"ocria"`) {
		t.Errorf("not offered to the pages: %s", b)
	}
	if w := do(s, "POST", "/api/ocr?engine=ocria", "bild", fromPage); w.Code != 404 {
		t.Errorf("read for a program: %d %s", w.Code, w.Body)
	}
	for _, h := range []map[string]string{{"Content-Type": "image/png"}, {"Origin": "http://localhost:5173"}, {"Origin": "https://moliri.example"}} {
		if w := do(s, "POST", "/api/image/read?engine=ocria", "bild", h); w.Code != 403 || nano.image != nil {
			t.Errorf("%v: %d %s", h, w.Code, w.Body)
		}
	}
	if w := do(s, "POST", "/api/image/read?engine=ocria", "bild", fromPage); w.Code != 200 || !strings.Contains(w.Body.String(), "ocria-nano-1.5.2") {
		t.Errorf("page: %d %s", w.Code, w.Body)
	}
	// the default of the settings is the pages', a program without a choice gets the automatic one
	if w := do(s, "POST", "/api/prefs", `{"ocrEngine":"ocria"}`, nil); w.Code != 200 {
		t.Fatalf("default: %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/ocr", "bild", fromPage); w.Code != 200 || !strings.Contains(w.Body.String(), "tesseract-5.0.0") {
		t.Errorf("program, by default: %d %s", w.Code, w.Body)
	}
}

func TestOCRiaInTheQueue(t *testing.T) {
	s, _ := newOCRiaServer(t)
	audio := filepath.Join(s.cfg.DataDir, "audio")
	_ = os.MkdirAll(audio, 0o755)
	if err := os.WriteFile(filepath.Join(audio, "Karte.jpg"), []byte("bild"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := `{"audio":["Karte.jpg"],"ocr":{"engine":"ocria"}}`
	for _, to := range []string{"add", "again"} {
		if w := do(s, "POST", "/api/queue/"+to, job, nil); w.Code != 403 {
			t.Errorf("%s by a program: %d %s", to, w.Code, w.Body)
		}
	}
	if w := do(s, "POST", "/api/queue/add", job, fromPage); w.Code != 200 {
		t.Errorf("by a page: %d %s", w.Code, w.Body)
	}
	waitQueue(t, s)
}

// The pages can say what is missing when nano was removed after an image was set to it.
func TestOCRiaNotThere(t *testing.T) {
	s, nano := newOCRiaServer(t)
	nano.there = false
	if w := do(s, "POST", "/api/image/read?engine=ocria", "bild", fromPage); w.Code == 200 || !strings.Contains(w.Body.String(), "package.missing.ocria") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestPackageTerms(t *testing.T) {
	s, _ := newOCRiaServer(t)
	if w := do(s, "GET", "/api/packages/terms?id=ocria", "", nil); w.Code != 200 || w.Body.String() != ocria.License {
		t.Errorf("terms: %d", w.Code)
	}
	if w := do(s, "GET", "/api/packages/terms?id=images", "", nil); w.Code != 404 {
		t.Errorf("terms of an open package: %d", w.Code)
	}
}

// The service LlamaParse is set up only together with the agreement to what it costs and keeps.
func TestAgreementToTheService(t *testing.T) {
	s, _ := newOCRiaServer(t)
	b := do(s, "POST", "/api/prefs", `{"ocrApi":{"provider":"llamaparse"},"ocrAgreed":"2026-12-26"}`, nil).Body.String()
	if !strings.Contains(b, `"provider":"llamaparse","url":"https://api.cloud.eu.llamaindex.ai","model":"ocria-1.7-2b"`) {
		t.Errorf("set up: %s", b)
	}
	if a := prefs.Load(s.cfg.DataDir).Terms["llamaparse"]; a.Version != "2026-12-26" || time.Since(a.At) > time.Minute {
		t.Errorf("kept: %+v", a)
	}
}
