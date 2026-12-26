// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/prefs"
)

// OCRia is OCRia nano (internal/ocria), an extra for reading images on the app's own pages. Its
// models are not open source: nothing downloads them before the user agreed to their licence, and
// Automatic never reads with them. The package shares nothing with Images but the runtime.
const OCRia = "ocria"

// Terms is the licence a package asks to agree to before its download.
type Terms struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	// Agreed is when the user agreed to this version; nil: not yet.
	Agreed *time.Time `json:"agreed,omitempty"`
}

// termsOf is the licence of a package, nil for those that ask for nothing.
func termsOf(id string, p prefs.Prefs) *Terms {
	if id != OCRia {
		return nil
	}
	t := &Terms{Version: ocria.TermsVersion, URL: ocria.TermsURL}
	if a := p.Terms[id]; a.Version == t.Version {
		t.Agreed = &a.At
	}
	return t
}

var errTerms = msg.New("package.terms", "Bestätige zuerst die Lizenzbedingungen dieses Pakets.")

// Agree notes that the user agreed to version of a package's licence. Another version than the
// one the files come with does not count.
func (p *Packages) Agree(id, version string) error {
	t := termsOf(id, prefs.Prefs{})
	if t == nil || t.Version != version {
		return errTerms
	}
	_, err := prefs.Update(p.DataDir, func(pr *prefs.Prefs) { pr.Agree(id, version) })
	return err
}

// FetchOCRia downloads one of the models' files from LlamaIndex's repository unless it is there,
// and puts the licence beside them.
func FetchOCRia(ctx context.Context, dataDir string, f ocria.File) error {
	dir := ocria.Dir(dataDir)
	path := filepath.Join(dir, f.Name)
	if ocriaThere(dataDir, f) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte(ocria.License), 0o644); err != nil {
		return err
	}
	tmp := path + ".tmp"
	defer os.Remove(tmp)
	if err := download(ctx, OCRia, f.URL(), f.Sum, tmp); err != nil {
		return err
	}
	return fileutil.Rename(tmp, path)
}

func ocriaThere(dataDir string, f ocria.File) bool {
	st, err := os.Stat(filepath.Join(ocria.Dir(dataDir), f.Name))
	return err == nil && st.Size() == f.Size
}
