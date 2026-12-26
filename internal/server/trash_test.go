// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/shelf"
	"github.com/moliri-app/transcribe/jobs"
)

func answer(t *testing.T, s *Server, target, body string) map[string]any {
	t.Helper()
	w := do(s, "POST", target, body, nil)
	if w.Code != 200 {
		t.Fatalf("%s: %d %s", target, w.Code, w.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// One request tags many files, puts them in the trash, which ends their transcriptions, and takes
// them out again; "Delete forever" takes many too, but nothing in a connected folder.
func TestTrashMany(t *testing.T) {
	d := t.TempDir()
	_ = os.MkdirAll(filepath.Join(d, "audio"), 0o755)
	for _, n := range []string{"a.mp3", "b.mp3", "c.png"} {
		_ = os.WriteFile(filepath.Join(d, "audio", n), []byte("x"), 0o644)
	}
	running := make(chan string, 8)
	run := func(ctx context.Context, _, audio string, _ jobs.Options, _ jobs.Progress) error {
		running <- audio
		<-ctx.Done()
		return ctx.Err()
	}
	s := startServer(t, Config{DataDir: d, Runner: run})
	ctx, stop := context.WithCancel(context.Background())
	defer func() { stop(); s.Queue.Wait() }()
	s.Start(ctx)
	answer(t, s, "/api/queue/add", `{"audio":["a.mp3","b.mp3"],"preset":"interview"}`)
	<-running

	if c := do(s, "POST", "/api/recordings", `{"stems":["a"]}`, map[string]string{"Origin": "https://evil.example"}).Code; c != 403 {
		t.Errorf("foreign page: %d", c)
	}
	out := answer(t, s, "/api/recordings", `{"stems":["a","b","c","gone"],"addTags":["Archive","old"]}`)
	if n := len(out["recordings"].(map[string]any)); n != 3 {
		t.Errorf("%d entries, want 3: the unknown one left out", n)
	}
	answer(t, s, "/api/recordings", `{"stems":["a","b"],"removeTags":["archive"]}`)
	if e := shelf.Get(d, "a"); !reflect.DeepEqual(e.Tags, []string{"old"}) {
		t.Errorf("tags: %v", e.Tags)
	}

	out = answer(t, s, "/api/recordings", `{"stems":["a","b","c"],"hidden":true}`)
	if got := fmt.Sprint(out["cancelled"]); got != "[a.mp3 b.mp3]" {
		t.Errorf("cancelled: %s", got)
	}
	if e := shelf.Get(d, "c"); !e.Hidden || time.Since(time.Unix(e.HiddenAt, 0)) > time.Minute {
		t.Errorf("in the trash since: %+v", e)
	}
	// Undo: out of the trash and transcribed again as before
	answer(t, s, "/api/recordings", `{"stems":["a","b","c"],"hidden":false}`)
	if e := shelf.Get(d, "c"); e.Hidden || e.HiddenAt != 0 {
		t.Errorf("back from the trash: %+v", e)
	}
	if out = answer(t, s, "/api/queue/again", `{"audio":["a.mp3","b.mp3"]}`); out["queued"] != 2.0 {
		t.Errorf("queued again: %v", out)
	}
	<-running
	for _, j := range s.Queue.List() {
		if j.Options.Preset != "interview" {
			t.Errorf("%s runs with %q", j.Audio, j.Options.Preset)
		}
	}

	answer(t, s, "/api/queue/cancel", `{"audio":["b.mp3"]}`)
	if l := s.Queue.List(); l[len(l)-1].Status != "canceled" {
		t.Errorf("cancelled by name: %+v", l)
	}

	// right after going to the trash its transcription still ends: the request waits for that
	answer(t, s, "/api/recordings", `{"stems":["a","b"],"hidden":true}`)
	out = answer(t, s, "/api/delete", `{"names":["a.mp3","b.mp3","gone.mp3","../x.mp3","~0123456789~talk.wav"]}`)
	if got := fmt.Sprint(out["deleted"], out["busy"]); got != "[a.mp3 b.mp3] []" {
		t.Errorf("deleted: %s", got)
	}
	left, _ := os.ReadDir(filepath.Join(d, "audio"))
	if len(left) != 1 || left[0].Name() != "c.png" {
		t.Errorf("left: %v", left)
	}
	if all := shelf.All(d); len(all) != 1 {
		t.Errorf("shelf: %v", all)
	}
	if n := len(s.Queue.List()); n != 0 {
		t.Errorf("%d jobs left", n)
	}
}

// The list says when nothing changed, and the last one is there at once after a start.
func TestLastIndex(t *testing.T) {
	s, d := newServer(t)
	_ = os.WriteFile(filepath.Join(d, "audio", "talk.wav"), []byte("RIFF"), 0o644)
	if c := do(s, "GET", "/api/index?last", "", nil).Code; c != http.StatusNoContent {
		t.Errorf("no list yet: %d", c)
	}
	w := do(s, "GET", "/api/index", "", nil)
	tag := w.Header().Get("ETag")
	if c := do(s, "GET", "/api/index", "", map[string]string{"If-None-Match": tag}).Code; tag == "" || c != http.StatusNotModified {
		t.Errorf("unchanged: %d, tag %s", c, tag)
	}
	answer(t, s, "/api/recording?stem=talk", `{"title":"Interview"}`)
	w2 := do(s, "GET", "/api/index", "", map[string]string{"If-None-Match": tag})
	if w2.Code != 200 || !strings.Contains(w2.Body.String(), "Interview") {
		t.Errorf("changed: %d", w2.Code)
	}
	s.FlushIndex()
	next := startServer(t, Config{DataDir: d})
	if w := do(next, "GET", "/api/index?last", "", nil); w.Body.String() != w2.Body.String() || w.Header().Get("ETag") != w2.Header().Get("ETag") {
		t.Errorf("after a start: %d %.200s", w.Code, w.Body)
	}
}

// BenchmarkIndex lists a library of 5,000 files, most of them images in a connected folder.
func BenchmarkIndex(b *testing.B) {
	d, linked := b.TempDir(), b.TempDir()
	_ = os.MkdirAll(filepath.Join(d, "audio"), 0o755)
	for i := range 5000 {
		_ = os.WriteFile(filepath.Join(linked, fmt.Sprintf("Bild %d.png", i)), []byte("x"), 0o644)
	}
	f, _ := json.Marshal(map[string]any{"folders": []string{linked}})
	_ = os.WriteFile(filepath.Join(d, "settings.json"), f, 0o644)
	s := startServer(b, Config{DataDir: d})
	for b.Loop() {
		if w := do(s, "GET", "/api/index", "", nil); w.Code != 200 {
			b.Fatal(w.Code)
		}
	}
}
