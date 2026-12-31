// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package tinyasr

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// libDir is the same every time: Windows does not delete a library that is loaded, as the end of a
// test would want with t.TempDir.
func libDir() string { return filepath.Join(os.TempDir(), "transcribe-test") }

// The library that comes with the program loads on this system and answers.
func TestLoad(t *testing.T) {
	if !Supported() {
		t.Skip("no library for this system")
	}
	if err := Load(libDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("missing.tzf", "missing.onnx", 1); err == nil {
		t.Error("a model that is not there was opened")
	}
}

func TestPacks(t *testing.T) {
	had := map[string]bool{}
	for _, p := range Packs {
		for _, l := range p.Langs {
			if had[l] {
				t.Errorf("%s is in two packs", l)
			}
			had[l] = true
			if got := Lang(Code(l)); got != l {
				t.Errorf("%s is %s to TinyASR, and that %s here", l, Code(l), got)
			}
		}
	}
	if p, ok := PackOf("de"); !ok || p.Name != "fr-de" {
		t.Errorf("German is in %q", p.Name)
	}
	if _, ok := PackOf("nds"); ok {
		t.Error("TinyASR does not have Low German")
	}
}

// What a session answers, as the library writes it.
func TestHeard(t *testing.T) {
	h := heard(`[{"type":"commit","words":[{"text":"Hallo.","start":0.52,"end":0.90}]},{"type":"eou","at":1.2,"p":0.9},{"type":"partial","open":[{"text":"Wie","start":1.4,"end":1.5}],"tail":[{"text":"geht","start":1.6,"end":1.8,"join":true}]}]`)
	if len(h.Final) != 1 || h.Final[0][0].Text != "Hallo." || !h.Changed || len(h.Open) != 2 || !h.Open[1].Join {
		t.Errorf("%+v", h)
	}
	h = heard(`[{"type":"commit","words":[{"text":"ます。.","start":0,"end":1},{"text":"idea...","start":1,"end":2}]}]`)
	if h.Final[0][0].Text != "ます。" || h.Final[0][1].Text != "idea..." {
		t.Errorf("%+v", h)
	}
	if h := heard("[]"); h.Changed || h.Final != nil {
		t.Errorf("nothing heard: %+v", h)
	}
}

// Every model knows the languages Packs lists for it, and TinyLID knows the languages of every model
// that is there. TINYASR_MODELS: a folder with TinyASR's files in tinyasr/.
func TestModels(t *testing.T) {
	dir := filepath.Join(os.Getenv("TINYASR_MODELS"), "tinyasr")
	if os.Getenv("TINYASR_MODELS") == "" || Load(libDir()) != nil {
		t.Skip("set TINYASR_MODELS")
	}
	vad := filepath.Join(dir, "silero_vad.onnx")
	lid, err := OpenLangID(filepath.Join(dir, "tinylid.bin"), vad, 1)
	if err != nil {
		t.Skip(err)
	}
	defer lid.Close()
	t.Log("TinyLID:", strings.Join(lid.Langs(), " "))
	if lid.Knows("gl") {
		t.Error("TinyLID knows Galician now: Whisper is not needed for it")
	}
	for _, p := range Packs {
		for _, l := range p.Langs {
			if !lid.Knows(l) {
				t.Errorf("TinyLID does not know %s", l)
			}
		}
		m, err := Open(filepath.Join(dir, p.Name+".tzf"), vad, 1)
		if err != nil {
			continue // not downloaded
		}
		for _, l := range p.Langs {
			if !slices.Contains(m.Langs(), Code(l)) {
				t.Errorf("%s: no %s among %v", p.Name, Code(l), m.Langs())
			}
		}
		m.Close()
	}
}
