// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/shelf"
)

func TestEntriesFollowTheNotes(t *testing.T) {
	h := NewHub(t.TempDir(), nil)
	n := h.newNote(KindDauer, "")
	if e := h.Entries(); len(e) != 1 || !e[0].Running || e[0].Preview != "" {
		t.Fatalf("while it runs: %+v", e)
	}
	was := h.Changes()
	h.mu.Lock()
	n.Lines = append(n.Lines, Line{Text: "Guten Tag,"}, Line{Text: " zur  Führung.\n"})
	h.mu.Unlock()
	h.finish(&tap{note: n, ended: make(chan struct{})}, nil)
	if e := h.Entries(); len(e) != 1 || e[0].Running || e[0].Preview != "Guten Tag, zur Führung." {
		t.Fatalf("once it has ended: %+v", e)
	}
	if h.Changes() == was {
		t.Error("nobody is told that it ended")
	}
	if got := h.Entries()[0].Lines; len(got) != 2 || got[0].Text != "Guten Tag," {
		t.Errorf("its text: %+v", got)
	}
	if err := h.Delete(n.ID); err != nil || h.Has(n.ID) || len(h.Entries()) != 0 {
		t.Errorf("deleted: %v, %v", err, h.Entries())
	}
}

// What programs had transcribed goes after the time set for it, unless someone named or tagged it.
func TestPruneKeepsWhatWasNamed(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-50 * time.Hour)
	ended := old.Add(time.Minute)
	ids := []string{old.Format(idTime) + "-1", old.Format(idTime) + "-2"}
	for _, id := range ids {
		if err := saveNote(dir, &Note{ID: id, Kind: KindAudio, Started: old, Ended: &ended, Lines: []Line{}}); err != nil {
			t.Fatal(err)
		}
	}
	title := "Interview"
	if _, err := shelf.Update(dir, Stem(ids[0]), func(e *shelf.Entry) { e.Title = title }); err != nil {
		t.Fatal(err)
	}
	h := NewHub(dir, nil)
	hours := 24
	if err := h.SetAPINotes(nil, &hours); err != nil {
		t.Fatal(err)
	}
	h.prune()
	if e := h.Entries(); len(e) != 1 || e[0].ID != ids[0] {
		t.Errorf("left: %+v", e)
	}
}

// While the names cannot be read, nothing tells which notes have one: none is deleted.
func TestPruneWaitsForTheNames(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-50 * time.Hour)
	ended := old.Add(time.Minute)
	if err := saveNote(dir, &Note{ID: old.Format(idTime) + "-1", Kind: KindAudio, Started: old, Ended: &ended, Lines: []Line{}}); err != nil {
		t.Fatal(err)
	}
	names := filepath.Join(dir, "library.json")
	if err := os.Mkdir(names, 0o755); err != nil { // a folder in its place cannot be read on any system
		t.Fatal(err)
	}
	if _, err := prefs.Update(dir, func(p *prefs.Prefs) { p.LiveAPIKeepHours = 24 }); err != nil {
		t.Fatal(err)
	}
	h := NewHub(dir, nil)
	h.prune()
	if n := len(h.Entries()); n != 1 {
		t.Errorf("%d notes left", n)
	}
	if err := os.Remove(names); err != nil {
		t.Fatal(err)
	}
	h.prune()
	if n := len(h.Entries()); n != 0 {
		t.Errorf("%d notes left once the names can be read", n)
	}
}

func TestPreviewEndsAtAWord(t *testing.T) {
	if got := cut(strings.Repeat("Übergrößen, ", 40), 100); len(got) > 110 || !strings.HasSuffix(got, "Übergrößen …") {
		t.Errorf("cut: %q", got)
	}
}

func TestHeardAsNeedsItsWord(t *testing.T) {
	h := NewHub(t.TempDir(), func(context.Context, string) (Stream, error) { return &fakeStream{}, nil })
	if _, err := h.SetWords([]string{"Moliri"}, map[string][]string{"Moliri": {" Molly  Riley ", "Moliri"}, "gone": {"x"}}, Order{}); err != nil {
		t.Fatal(err)
	}
	if got := voiceMsg(prefs.Load(h.dataDir))["heard"].(map[string][]string); len(got) != 1 || !slices.Equal(got["Moliri"], []string{"Molly Riley"}) {
		t.Errorf("heard as: %v", got)
	}
	// a page that only knows the words keeps the rest
	if _, err := h.SetWords([]string{"Moliri", "Obeya"}, nil, Order{}); err != nil {
		t.Fatal(err)
	}
	if got := voiceMsg(prefs.Load(h.dataDir))["heard"].(map[string][]string); len(got) != 1 {
		t.Errorf("heard as, with another word: %v", got)
	}
}

// A page sends its whole list with every change: one that arrives late must not undo a later one.
func TestVoiceChangesOvertaken(t *testing.T) {
	h := NewHub(t.TempDir(), nil)
	set := func(o Order, words ...string) map[string]any {
		t.Helper()
		m, err := h.SetWords(words, nil, o)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	set(Order{"a", 2}, "Moliri", "Obeya")
	// a change of something else is none of the words
	if _, err := h.SetCommands(false, Order{"a", 1}); err != nil {
		t.Fatal(err)
	}
	late := set(Order{"a", 1}, "Moliri")
	if got := late["words"].([]string); !slices.Equal(got, []string{"Moliri", "Obeya"}) || late["commands"] != false {
		t.Errorf("after a late request: %v", late)
	}
	// another page, and a program that sends no order, count from their own beginning
	for _, o := range []Order{{"b", 1}, {}, {}} {
		if m := set(o, "Kieselberg"); !slices.Equal(m["words"].([]string), []string{"Kieselberg"}) || m["rev"].(int64) <= late["rev"].(int64) {
			t.Errorf("%+v: %v", o, m)
		}
	}
}
