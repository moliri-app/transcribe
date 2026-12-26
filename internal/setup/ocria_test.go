// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/prefs"
)

// OCRia nano comes only after the user agreed to its licence as it is now; removing it touches
// nothing else, and images are read with the automatic choice again.
func TestOCRiaAsksForItsLicence(t *testing.T) {
	p, gate := shelf(t)
	shelfParts := p.partsOf
	p.partsOf = func(id string) []part {
		if id != OCRia {
			return shelfParts(id)
		}
		out := shelfParts(Images)
		path := filepath.Join(ocria.Dir(p.DataDir), "det.onnx")
		out[1].name, out[1].have = OCRia, func() bool { return exists(path) }
		fetch := out[1].fetch
		out[1].fetch = func(ctx context.Context) error {
			if err := fetch(ctx); err != nil {
				return err
			}
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			return os.WriteFile(path, []byte("model"), 0o644)
		}
		return out
	}
	go func() {
		for range 2 {
			gate <- nil
		}
	}()

	if v := p.one(t, OCRia); v.Terms == nil || v.Terms.Version != ocria.TermsVersion || v.Terms.Agreed != nil || v.State != "absent" {
		t.Fatalf("before: %+v %+v", v, v.Terms)
	}
	if v := p.one(t, Images); v.Terms != nil {
		t.Errorf("terms of an open package: %+v", v.Terms)
	}
	if err := p.Start(OCRia); err != errTerms || p.Loading(OCRia) {
		t.Errorf("without agreement: %v", err)
	}
	for _, wrong := range [][2]string{{OCRia, "2020-01-01"}, {OCRia, ""}, {Images, ocria.TermsVersion}} {
		if err := p.Agree(wrong[0], wrong[1]); err != errTerms {
			t.Errorf("agreed to %v: %v", wrong, err)
		}
	}
	if err := p.Agree(OCRia, ocria.TermsVersion); err != nil {
		t.Fatal(err)
	}
	if a := prefs.Load(p.DataDir).Terms[OCRia]; a.Version != ocria.TermsVersion || time.Since(a.At) > time.Minute {
		t.Errorf("kept: %+v", a)
	}
	if err := p.Start(OCRia); err != nil {
		t.Fatal(err)
	}
	eventually(t, "ocria", func() bool { return p.one(t, OCRia).State == "ready" })

	if _, err := prefs.Update(p.DataDir, func(pr *prefs.Prefs) { pr.OCREngine = ocria.ID }); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(p.DataDir, "ppocr", "det.onnx")
	if err := p.Remove(OCRia); err != nil {
		t.Fatal(err)
	}
	if exists(ocria.Dir(p.DataDir)) || !exists(other) || prefs.Load(p.DataDir).OCREngine != "" {
		t.Errorf("removed: folder %v, other models %v, engine %q", exists(ocria.Dir(p.DataDir)), exists(other), prefs.Load(p.DataDir).OCREngine)
	}
}

// Agreement to an older licence does not count for the models of a newer one.
func TestOldAgreementDoesNotCount(t *testing.T) {
	old := prefs.Prefs{Terms: map[string]prefs.Agreed{OCRia: {Version: "2026-01-01", At: time.Now()}}}
	if x := termsOf(OCRia, old); x.Agreed != nil {
		t.Errorf("%+v", x)
	}
}
