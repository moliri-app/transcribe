// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prefs"
)

// shelf is Packages whose parts are small files written at once, or when gate lets them.
func shelf(t *testing.T) (*Packages, chan error) {
	t.Helper()
	dir := t.TempDir()
	gate := make(chan error)
	p := &Packages{DataDir: dir, GPU: func(bool) GPU { return GPU{} }}
	file := func(name, path string, extra bool) part {
		path = filepath.Join(dir, path)
		return part{name: name, download: 10, disk: 20, extra: extra, have: func() bool { return exists(path) },
			fetch: func(ctx context.Context) error {
				select {
				case err := <-gate:
					if err != nil {
						return err
					}
				case <-ctx.Done():
					return ctx.Err()
				}
				_ = os.MkdirAll(filepath.Dir(path), 0o755)
				return os.WriteFile(path, []byte("model"), 0o644)
			}}
	}
	p.partsOf = func(id string) []part {
		lib := file("runtime", "lib/runtime.dll", false)
		switch id {
		case Speech:
			return []part{lib, file("silero", "models/silero_vad.onnx", false), file("tinyasr", "models/tinyasr/fr-de.tzf", true)}
		case Images:
			return []part{lib, file("ppocr", "ppocr/det.onnx", false)}
		}
		return nil
	}
	return p, gate
}

func (p *Packages) one(t *testing.T, id string) Package {
	t.Helper()
	for _, v := range p.List() {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no package %s", id)
	return Package{}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

// A card that was on offer and not wanted is not offered again; one that was not found is, later.
func TestFirstStartRemembersTheCard(t *testing.T) {
	for _, there := range []bool{false, true} {
		p, _ := shelf(t)
		p.GPU = func(bool) GPU { return GPU{Present: there} }
		p.Begin()
		if err := p.First(nil, false); err != nil {
			t.Fatal(err)
		}
		if asked := prefs.Load(p.DataDir).GpuAsked; asked != there {
			t.Errorf("card there: %v, remembered as asked: %v", there, asked)
		}
	}
}

func TestFirstStart(t *testing.T) {
	p, gate := shelf(t)
	if !p.Begin() || p.Loading("") {
		t.Fatal("a new installation downloads before it was asked")
	}
	if err := Allowed(p.DataDir, Speech); msg.Of(err) == nil || msg.Of(err).Key != "package.missing.speech" {
		t.Errorf("before the answer: %v", err)
	}
	if !p.Begin() {
		t.Error("not asked again at the next start")
	}
	if err := p.First([]string{Speech}, false); err != nil {
		t.Fatal(err)
	}
	pr := prefs.Load(p.DataDir)
	if pr.FirstStart || pr.GpuAsked || !slices.Equal(pr.PackagesOff, []string{Images}) || !slices.Equal(pr.PackagesWanted, []string{Speech}) {
		t.Errorf("settings: %+v", pr)
	}
	if Allowed(p.DataDir, Speech) != nil || Allowed(p.DataDir, Images) == nil {
		t.Error("allowed: speech should be, images not")
	}
	gate <- nil
	eventually(t, "second part", func() bool {
		v := p.one(t, Speech)
		return v.State == "loading" && v.Part == "silero" && v.Done == 10 && v.Total == 30
	})
	gate <- nil
	gate <- nil
	eventually(t, "ready", func() bool { return p.one(t, Speech).State == "ready" && !p.Loading("") })
	if w := prefs.Load(p.DataDir).PackagesWanted; len(w) > 0 {
		t.Errorf("still wanted: %v", w)
	}
	if p.Begin() || p.Loading("") {
		t.Error("the next start asks or downloads again")
	}
}

func TestExistingInstallation(t *testing.T) {
	p, gate := shelf(t)
	_ = os.MkdirAll(filepath.Join(p.DataDir, "models"), 0o755)
	_ = os.WriteFile(filepath.Join(p.DataDir, "models", "silero_vad.onnx"), nil, 0o644)
	if p.Begin() {
		t.Fatal("asked like a new installation")
	}
	gate <- nil // the runtime it lacks; not the extra, which comes when needed
	eventually(t, "done", func() bool { return !p.Loading("") })
	if v := p.one(t, Speech); v.State != "ready" || v.Download != 10 {
		t.Errorf("%+v", v)
	}
}

func TestCancelAndFail(t *testing.T) {
	p, gate := shelf(t)
	idle := make(chan bool, 9)
	p.Idle = func() { idle <- true }
	if err := p.Start(Images); err != nil {
		t.Fatal(err)
	}
	if err := p.Start(Speech); err != nil {
		t.Fatal(err)
	}
	if v := p.one(t, Speech); v.State != "waiting" {
		t.Errorf("behind the first: %+v", v)
	}
	p.Cancel(Speech)
	eventually(t, "loading", func() bool { return p.one(t, Images).State == "loading" })
	p.Cancel(Images)
	<-idle
	pr := prefs.Load(p.DataDir)
	if v := p.one(t, Images); v.State != "absent" || !v.Removed || v.Error != "" || len(pr.PackagesWanted) > 0 {
		t.Errorf("cancelled: %+v, wanted %v", v, pr.PackagesWanted)
	}

	if err := p.Start(Images); err != nil {
		t.Fatal(err)
	}
	gate <- nil
	gate <- errors.New("no network")
	<-idle
	if v := p.one(t, Images); v.State != "error" || v.Error != "no network" || v.Part != "ppocr" || v.Removed {
		t.Errorf("failed: %+v", v)
	}
	go func() { gate <- nil }()
	if err := p.Fetch(Images); err != nil || p.one(t, Images).State != "ready" {
		t.Errorf("again: %v %+v", err, p.one(t, Images))
	}
}

// What failed goes on by itself once another download has succeeded, but only once for each: a
// package whose download fails again stays failed, with the current error.
func TestFailedPackagesGoOnAfterASuccess(t *testing.T) {
	p, gate := shelf(t)
	idle := make(chan bool, 9)
	p.Idle = func() { idle <- true }
	if err := p.Start(Speech, Images); err != nil {
		t.Fatal(err)
	}
	gate <- errors.New("no network")
	gate <- errors.New("no network")
	<-idle
	for _, id := range []string{Speech, Images} {
		if v := p.one(t, id); v.State != "error" || v.Part != "runtime" {
			t.Fatalf("%s failed: %+v", id, v)
		}
	}

	if err := p.Start(Images); err != nil {
		t.Fatal(err)
	}
	gate <- nil // runtime
	gate <- nil // ppocr
	select {
	case gate <- errors.New("server busy"): // silero, the next part speech recognition lacks
	case <-idle:
		t.Fatal("speech recognition did not go on")
	}
	<-idle
	if v := p.one(t, Speech); v.State != "error" || v.Error != "server busy" || v.Part != "silero" {
		t.Errorf("speech failed again: %+v", v)
	}
	if v := p.one(t, Images); v.State != "ready" {
		t.Errorf("images: %+v", v)
	}
}

func TestRemoveKeepsTheRuntime(t *testing.T) {
	p, gate := shelf(t)
	go func() {
		for range 4 {
			gate <- nil
		}
	}()
	if err := p.Start(Speech, Images); err != nil {
		t.Fatal(err)
	}
	eventually(t, "both", func() bool { return !p.Loading("") })
	lib := filepath.Join(p.DataDir, "lib", "runtime.dll")

	if err := p.Remove(Speech); err != nil {
		t.Fatal(err)
	}
	if v := p.one(t, Speech); v.State != "absent" || !v.Removed || v.Size != 0 || !exists(lib) || p.one(t, Images).State != "ready" {
		t.Errorf("speech removed: %+v, runtime %v", v, exists(lib))
	}
	if p.Begin() || p.Loading("") {
		t.Error("a removed package came back, or the first start did")
	}
	if err := p.Remove(Images); err != nil || exists(lib) {
		t.Errorf("both removed: %v, runtime %v", err, exists(lib))
	}
	if p.Begin() {
		t.Error("asked again after everything was removed")
	}
}

// TestPartSizes: every part that a package brings says what it weighs, or its progress stands still.
func TestPartSizes(t *testing.T) {
	p := &Packages{DataDir: t.TempDir(), GPU: func(bool) GPU { return GPU{Present: true, Supported: true, Fetch: 1, CudaMajor: 13} }}
	for _, id := range append(slices.Clone(PackageIDs), Turbo) {
		for _, x := range p.parts(id) {
			if x.download <= 0 || x.disk <= 0 {
				t.Errorf("%s: %s has no size", id, x.name)
			}
		}
	}
}

// Live transcription's models come for the languages chosen for it, else for the interface's.
func TestLivePacks(t *testing.T) {
	for _, c := range []struct {
		live, ui string
		want     []string
	}{
		{"", "de", []string{"fr-de", "en-ru-uk"}},
		{"auto", "", []string{"en-ru-uk"}},
		{"de,fr,ja", "de", []string{"fr-de", "ja"}},
		{"ca", "es", nil}, // TinyASR has no Catalan
	} {
		var got []string
		for _, x := range livePacks(prefs.Prefs{LiveLanguage: c.live, UILocale: c.ui}) {
			got = append(got, x.Name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q with the interface in %q: %v, want %v", c.live, c.ui, got, c.want)
		}
	}
}
