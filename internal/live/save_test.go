// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// heldNote runs a session whose note's file another program opens before the session ends, and
// returns the note's id and what lets go of the file.
func heldNote(t *testing.T, h *Hub, dir string) (id string, letGo func()) {
	t.Helper()
	s, err := h.Audio(context.Background(), "Moliri", func(Event) {})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "live", s.Note()+".json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	s.Write(make([]float32, SR/2))
	s.End(nil) // recognises "Rest" and saves the note for the last time
	return s.Note(), func() { f.Close() }
}

func savedText(dir, id string) string {
	if n := readNote(dir, id+".json"); n != nil {
		return n.Text()
	}
	return ""
}

// The last state of a note reaches its file even if that stays open longer than saving waits.
func TestLastStateIsSavedLater(t *testing.T) {
	was := saveAgain
	saveAgain = 50 * time.Millisecond
	defer func() { saveAgain = was }()
	dir := t.TempDir()
	h := NewHub(dir, func(context.Context, string) (Stream, error) { return &fakeStream{}, nil })
	id, letGo := heldNote(t, h, dir)
	if runtime.GOOS == "windows" && savedText(dir, id) != "" {
		t.Fatal("the file was replaced while it was open")
	}
	letGo()
	for end := time.Now().Add(10 * time.Second); savedText(dir, id) != "Rest\n"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the file holds %q", savedText(dir, id))
		}
	}
}

// When the app ends before the next try, Flush saves the note.
func TestFlushSavesTheLastState(t *testing.T) {
	was := saveAgain
	saveAgain = time.Hour
	defer func() { saveAgain = was }()
	dir := t.TempDir()
	h := NewHub(dir, func(context.Context, string) (Stream, error) { return &fakeStream{}, nil })
	id, letGo := heldNote(t, h, dir)
	letGo()
	h.Flush()
	if got := savedText(dir, id); got != "Rest\n" {
		t.Errorf("the file holds %q", got)
	}
}

// Notes the app reads in the background while they are saved and deleted, as after the start, get
// into neither's way.
func TestSavedWhileRead(t *testing.T) {
	dir := t.TempDir()
	n := &Note{ID: "20261226-120000-1", Kind: KindAudio, Lines: []Line{}}
	if err := saveNote(dir, n); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					readNote(dir, n.ID+".json")
				}
			}
		})
	}
	for i := range 100 {
		n.Lines = append(n.Lines, Line{Text: "Satz"})
		if err := saveNote(dir, n); err != nil {
			t.Errorf("save %d: %v", i, err)
			break
		}
	}
	if err := removeNote(dir, n.ID); err != nil {
		t.Error("deleting:", err)
	}
	close(done)
	wg.Wait()
}
