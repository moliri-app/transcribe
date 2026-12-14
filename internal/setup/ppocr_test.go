// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"testing"

	"github.com/moliri-app/transcribe/ocr"
)

// Every file a model or a script of the engine "onnx" may ask for has a pinned download.
func TestPPOCRFilesPinned(t *testing.T) {
	files := append([]string{}, ocr.StraightenFiles...)
	for _, m := range ocr.PPOCRModels {
		for _, s := range ocr.PPOCRScripts {
			files = append(files, m.ScriptFiles(s)...)
		}
	}
	for _, f := range files {
		if p, ok := ppocrFiles[f]; !ok || len(p.sum) != 64 || p.url == "" {
			t.Errorf("no download for %s", f)
		}
	}
}
