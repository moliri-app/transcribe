// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/live"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/jobs"
)

// liveServer has 250 live recordings, older ones first: 0 to 247 without a file, 248 with one, and
// 249 whose file is gone.
func liveServer(t *testing.T) (s *Server, d string, id func(int) string) {
	t.Helper()
	d = t.TempDir()
	for _, p := range []string{"audio", "live"} {
		_ = os.MkdirAll(filepath.Join(d, p), 0o755)
	}
	at := time.Date(2026, 10, 1, 9, 0, 0, 0, time.Local)
	id = func(i int) string { return at.Add(time.Duration(i)*time.Hour).Format("20060102-150405") + "-1" }
	for i := range 250 {
		began := at.Add(time.Duration(i) * time.Hour)
		ended := began.Add(time.Minute)
		n := live.Note{ID: id(i), Kind: live.KindDauer, Started: began, Ended: &ended, Lines: []live.Line{{Text: fmt.Sprintf("Führung Nummer %d.", i)}}}
		switch i {
		case 248:
			n.Audio = "Live 2026-10-11 17-00.wav"
			_ = os.WriteFile(filepath.Join(d, "audio", n.Audio), []byte("RIFF"), 0o644)
		case 249:
			n.Audio = "gone.wav"
		}
		b, _ := json.Marshal(n)
		_ = os.WriteFile(filepath.Join(d, "live", n.ID+".json"), b, 0o644)
	}
	run := func(context.Context, string, string, jobs.Options, jobs.Progress) error { return nil }
	noLive := func(context.Context, string) (live.Stream, error) { return nil, os.ErrInvalid }
	return New(Config{DataDir: d, Runner: run, Live: noLive}), d, id
}

func itemsByStem(s *Server) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, it := range s.buildIndex() {
		out[it["stem"].(string)] = it
	}
	return out
}

func TestLibraryListsLiveRecordings(t *testing.T) {
	s, _, id := liveServer(t)
	items := itemsByStem(s)
	if len(items) != 250 {
		t.Fatalf("%d entries, want all 250", len(items))
	}
	oldest := items[live.Stem(id(0))]
	if oldest == nil || oldest["source"] != "live" || oldest["title"] != "" || oldest["live"].(live.Entry).Preview != "Führung Nummer 0." {
		t.Errorf("a recording without a file: %+v", oldest)
	}
	if f := items["Live 2026-10-11 17-00"]; f == nil || f["source"] != "live" || f["live"].(live.Entry).ID != id(248) {
		t.Errorf("a recording with a file: %+v", f)
	}
	if items[live.Stem(id(249))] == nil {
		t.Error("the text went with its file")
	}
	if got := asked(t, s, "/api/live/find?q=nummer+1."); fmt.Sprint(got["ids"]) != fmt.Sprint([]string{id(1)}) {
		t.Errorf("found: %v", got["ids"])
	}
	if got := asked(t, s, "/api/live/recording?id="+id(1)); got["id"] != id(1) {
		t.Errorf("an older recording: %v", got)
	}
}

// Names, tags and the trash are kept on the server for recordings without a file too, however old.
func TestLiveRecordingsAreShelved(t *testing.T) {
	s, d, id := liveServer(t)
	stem := live.Stem(id(0))
	if got := answer(t, s, "/api/recording?stem="+stem, `{"title":"Rundgang","tags":["museum"]}`); got["title"] != "Rundgang" {
		t.Fatalf("named: %v", got)
	}
	if got := answer(t, s, "/api/recording?stem="+live.Stem(id(1)), `{"tags":["museum"]}`); got["title"] != "" {
		t.Errorf("without a name: %v", got)
	}
	answer(t, s, "/api/recordings", `{"stems":["`+stem+`"],"hidden":true}`)
	it := itemsByStem(s)[stem]
	if it["title"] != "Rundgang" || fmt.Sprint(it["tags"]) != "[museum]" || it["hidden"] != true || it["hiddenAt"] == nil {
		t.Errorf("in the trash: %+v", it)
	}

	got := answer(t, s, "/api/delete", `{"names":["`+stem+`","Live 2026-10-11 17-00.wav","live:none"]}`)
	if fmt.Sprint(got["deleted"]) != "[Live 2026-10-11 17-00.wav "+stem+"]" {
		t.Errorf("deleted: %v", got)
	}
	items := itemsByStem(s)
	if len(items) != 248 || items[stem] != nil || items[live.Stem(id(248))] != nil {
		t.Errorf("%d entries left, want 248 without the two", len(items))
	}
	if _, err := os.Stat(filepath.Join(d, "live", id(0)+".json")); !os.IsNotExist(err) {
		t.Error("the note is still there:", err)
	}
}

func TestRecordedIsTranscribed(t *testing.T) {
	s, d, id := liveServer(t)
	if _, err := prefs.Update(d, func(p *prefs.Prefs) { p.Speakers = 3; p.Language = "fr" }); err != nil {
		t.Fatal(err)
	}
	n := s.Live.Note(id(248))
	s.Live.Recorded(n)
	list := s.Queue.List()
	if len(list) != 1 || list[0].Audio != n.Audio {
		t.Fatalf("queued: %+v", list)
	}
	if o := list[0].Options; o.Language != "fr" || o.Speakers != 3 {
		t.Errorf("options: %+v", o)
	}
}

// asked is the answer to a GET.
func asked(t *testing.T, s *Server, target string) map[string]any {
	t.Helper()
	w := do(s, "GET", target, "", nil)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); w.Code != 200 || err != nil {
		t.Fatalf("%s: %d %s", target, w.Code, w.Body)
	}
	return out
}
