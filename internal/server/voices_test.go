// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/export"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/voices"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/pipeline"
)

// profile's numbers and marks are found again wherever they turn up.
var profile = pipeline.Profile{Vector: []float32{0.7310585, -0.6823278}, Seconds: 42.4242}

var marks = []string{"0.7310585", "0.6823278", "42.4242", "vector", pipeline.ProfileModel}

type listener struct{ err error }

func (l listener) Listen(context.Context, string, int) (pipeline.Profile, error) {
	return profile, l.err
}

const machineJSON = `{"audio":"x.mp3","duration":20,"events":[],"segments":[{"start":0,"end":20,"text":"Guten Tag.","words":[
 {"w":"Guten","start":0,"end":10,"p":0.9,"speaker":0},{"w":" Tag.","start":10,"end":20,"p":0.9,"speaker":0}]}]}`

// voiceServer has a recording of its own ("talk") and one in a connected folder, both transcribed
// and compared, so that both have a suggestion.
func voiceServer(t *testing.T) (s *Server, data, folder, linked string) {
	t.Helper()
	data, folder = t.TempDir(), t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(data, "audio"), 0o755))
	must(os.WriteFile(filepath.Join(data, "audio", "talk.mp3"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(folder, "team.mp3"), []byte("x"), 0o644))
	_, err := prefs.Update(data, func(p *prefs.Prefs) { p.Folders = []string{folder} })
	must(err)
	ls := media.LinkedIn(data)
	if len(ls) != 1 {
		t.Fatalf("linked: %v", ls)
	}
	linked = ls[0].Name

	// a transcription as the runner does it: the transcript, then the comparison
	run := func(ctx context.Context, dataDir, audioFile string, o jobs.Options, p jobs.Progress) error {
		stem := media.Stem(audioFile)
		if err := os.MkdirAll(results.Dir(dataDir, stem), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(results.Dir(dataDir, stem), "_machine.json"), []byte(machineJSON), 0o644); err != nil {
			return err
		}
		if err := results.Apply(ctx, dataDir, stem, nil); err != nil {
			return err
		}
		return voices.Compare(dataDir, stem, results.Run(dataDir, stem), map[int]pipeline.Profile{0: profile})
	}
	s = startServer(t, Config{DataDir: data, Runner: run, Voices: listener{}})
	must(s.dispatch(withSidecar(run))(context.Background(), data, "talk.mp3", jobs.Options{}, nil))
	if w := do(s, "POST", "/api/voices/remember", `{"stem":"talk","speaker":0,"name":"Anna Berger"}`, nil); w.Code != 200 {
		t.Fatalf("remember: %d %s", w.Code, w.Body)
	}
	must(s.dispatch(withSidecar(run))(context.Background(), data, "talk.mp3", jobs.Options{}, nil))
	must(s.dispatch(withSidecar(run))(context.Background(), data, linked, jobs.Options{}, nil))
	return s, data, folder, linked
}

func voicesOf(t *testing.T, w *httptest.ResponseRecorder) (v struct {
	Voices      []voices.Voice    `json:"voices"`
	Suggestions map[string]string `json:"suggestions"`
}) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	return v
}

func TestVoicesAPI(t *testing.T) {
	s, _, _, linked := voiceServer(t)
	v := voicesOf(t, do(s, "GET", "/api/voices?stem="+pyQuote(media.Stem(linked)), "", nil))
	if len(v.Voices) != 1 || v.Voices[0].Name != "Anna Berger" || v.Voices[0].Here || v.Suggestions["0"] != "Anna Berger" {
		t.Fatalf("%+v", v)
	}
	if v := voicesOf(t, do(s, "GET", "/api/voices?stem=talk", "", nil)); !v.Voices[0].Here {
		t.Error("the recording it was learnt from is not marked")
	}
	if w := do(s, "POST", "/api/voices/decline", `{"stem":"talk","speaker":0}`, nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if v := voicesOf(t, do(s, "GET", "/api/voices?stem=talk", "", nil)); len(v.Suggestions) != 0 {
		t.Errorf("declined, still suggested: %v", v.Suggestions)
	}

	// foreign pages neither read nor change anything
	evil := map[string]string{"Origin": "http://evil.example"}
	for _, r := range [][2]string{{"GET", "/api/voices"}, {"POST", "/api/voices/forget-all"}, {"POST", "/api/voices/remember"}} {
		if w := do(s, r[0], r[1], "{}", evil); w.Code != 403 {
			t.Errorf("%s %s from a foreign page: %d", r[0], r[1], w.Code)
		}
	}
	for _, body := range []string{"", `{"stem":"../x","name":"A"}`, `{"stem":"talk","speaker":0,"name":" "}`, `{"stem":"talk","speaker":-1,"name":"A"}`} {
		if w := do(s, "POST", "/api/voices/remember", body, nil); w.Code != 400 {
			t.Errorf("remember %q: %d", body, w.Code)
		}
	}
	if w := do(s, "GET", "/api/voices/forget-all", "", nil); w.Code != 404 {
		t.Errorf("GET forgets: %d", w.Code)
	}

	s.cfg.Voices = listener{voices.ErrTooShort}
	if w := do(s, "POST", "/api/voices/remember", `{"stem":"talk","speaker":0,"name":"Jan"}`, nil); w.Code != 422 || !strings.Contains(w.Body.String(), `"voices.tooShort"`) {
		t.Errorf("too short: %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/voices/forget?id="+v.Voices[0].ID, "", nil); w.Code != 200 {
		t.Error(w.Code)
	}
	if v := voicesOf(t, do(s, "GET", "/api/voices", "", nil)); len(v.Voices) != 0 {
		t.Errorf("still remembered: %+v", v)
	}
}

// A voice profile recognises a person. It stays in voices.json: no other file of the app, no file
// in a shared folder, no export, no log and no answer of the API holds one, nor the fact that a
// voice was recognised before a person confirmed it.
func TestNoProfileLeaves(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	s, data, folder, linked := voiceServer(t)

	clean := func(what string, b []byte, name bool) {
		t.Helper()
		if name {
			if bytes.Contains(b, []byte("Anna")) {
				t.Errorf("%s names the recognised person", what)
			}
		}
		for _, m := range marks {
			if bytes.Contains(b, []byte(m)) {
				t.Errorf("%s holds a voice profile (%s)", what, m)
			}
		}
	}
	kept, sidecars := false, 0
	for _, root := range []string{data, folder} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if p == filepath.Join(data, "voices.json") {
				kept = bytes.Contains(b, []byte(marks[0]))
				return nil
			}
			if strings.HasSuffix(p, ".transcribe.json") {
				sidecars++
			}
			clean(p, b, true)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !kept || sidecars != 1 {
		t.Fatalf("the test looks at nothing: profile kept %v, %d sidecars", kept, sidecars)
	}

	for _, stem := range []string{"talk", media.Stem(linked)} {
		for f := range export.Formats {
			w := do(s, "GET", "/api/export?stem="+pyQuote(stem)+"&format="+f, "", nil)
			if w.Code != 200 {
				t.Fatalf("export %s: %d", f, w.Code)
			}
			clean("export "+f, w.Body.Bytes(), true)
		}
		for _, f := range []string{"_final.json", "_machine.json"} {
			w := do(s, "GET", "/results/"+pyQuote(stem)+"/"+f, "", nil)
			if w.Code != 200 {
				t.Fatalf("%s: %d", f, w.Code)
			}
			clean(f, w.Body.Bytes(), true)
		}
		clean("/api/voices", do(s, "GET", "/api/voices?stem="+pyQuote(stem), "", nil).Body.Bytes(), false)
	}
	for _, p := range []string{"/api/index", "/api/queue", "/api/prefs", "/api/instance"} {
		clean(p, do(s, "GET", p, "", nil).Body.Bytes(), true)
	}
	for _, p := range []string{"/voices.json", "/results/../voices.json", "/results/..%2Fvoices.json", "/audio/..%2Fvoices.json", "/audio/..%5Cvoices.json"} {
		clean(p, do(s, "GET", p, "", nil).Body.Bytes(), true)
	}
	clean("the log", logged.Bytes(), true)
}
