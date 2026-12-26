// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package prefs

import (
	"os"
	"testing"
	"time"
)

func TestRecognition(t *testing.T) {
	dir := t.TempDir()
	if p := Load(dir); p.Recognition != Local || p.Engine("", p.FileEngine) != Local || !p.UsesModels() {
		t.Errorf("default: %+v", p)
	}
	// only the external service: everything goes there, whatever is asked
	p, _ := Update(dir, func(p *Prefs) { p.Recognition, p.LiveEngine = API, Local })
	if p.LiveEngine != API || p.FileEngine != API || p.Engine(Local, p.FileEngine) != API || p.UsesModels() {
		t.Errorf("api: %+v", p)
	}
	// both: the defaults stand as chosen, a job may ask for either
	p, _ = Update(dir, func(p *Prefs) { p.Recognition, p.LiveEngine, p.FileEngine = Both, Local, "nonsense" })
	if p.LiveEngine != Local || p.FileEngine != Local || p.Engine(API, p.FileEngine) != API || p.Engine("", p.FileEngine) != Local {
		t.Errorf("both: %+v", p)
	}
	p, _ = Update(dir, func(p *Prefs) { p.Recognition = "nonsense" })
	if p.Recognition != Local || p.Engine(API, p.FileEngine) != Local {
		t.Errorf("unknown: %+v", p)
	}
}

// On Windows a file another program has open cannot be replaced: a virus scanner that looks at the
// settings for a moment must not cost a change.
func TestUpdateWhileAnotherProgramReads(t *testing.T) {
	dir := t.TempDir()
	if _, err := Update(dir, func(p *Prefs) { p.LiveWords = []string{"Moliri"} }); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path(dir))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { f.Close() })
	if _, err := Update(dir, func(p *Prefs) { p.LiveWords = append(p.LiveWords, "Obeya") }); err != nil {
		t.Error(err)
	}
	if p := Load(dir); len(p.LiveWords) != 2 {
		t.Errorf("kept: %v", p.LiveWords)
	}
}

// Settings that are there but cannot be read are not replaced by the defaults.
func TestUpdateUnreadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(path(dir), 0o755); err != nil { // a folder in its place cannot be read on any system
		t.Fatal(err)
	}
	if _, err := Update(dir, func(*Prefs) { t.Error("the defaults were changed, to be saved") }); err == nil {
		t.Error("no error")
	}
	if p := Load(dir); p.Preset != "auto" {
		t.Errorf("loaded: %+v", p)
	}
}
