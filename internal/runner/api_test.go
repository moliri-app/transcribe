// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package runner

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/sttapi/sttapitest"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/pipeline"
)

// apiData is a data directory with the staged interview, its recognition set to the service.
func apiData(t *testing.T, api prefs.Service) (string, *sttapitest.Fake) {
	t.Helper()
	f := &sttapitest.Fake{}
	srv := httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)
	api.URL = strings.Replace(api.URL, "FAKE", srv.URL, 1)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "audio"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "e2e", "testdata", "audio", "Papierfabrik Interview.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "audio", "a.mp3"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := prefs.Update(dir, func(p *prefs.Prefs) { p.Recognition, p.API = prefs.API, api }); err != nil {
		t.Fatal(err)
	}
	return dir, f
}

func machine(t *testing.T, dir string) model.Machine {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "results", "a", "_machine.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m model.Machine
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// A recording sent to ElevenLabs as it is: words, speakers and sounds land in _machine.json,
// without any model on this computer.
func TestRunElevenLabs(t *testing.T) {
	dir, f := apiData(t, prefs.Service{Provider: "elevenlabs", URL: "FAKE", Key: "key"})
	r := New(dir)
	o := jobs.Options{Preset: "interview", Language: "auto", Engine: prefs.API}
	if err := r.Run(context.Background(), dir, "a.mp3", o, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.Requests[0]; got["num_speakers"] != "2" || got["language_code"] != "" || got["model_id"] != "scribe_v2" || got["file"] != "a.mp3" {
		t.Errorf("request: %v", got)
	}
	m := machine(t, dir)
	if m.EngineUsed != "api-elevenlabs~scribe_v2" || m.Duration != 35.14 || len(m.Segments) < 8 {
		t.Fatalf("machine: %s %v %d", m.EngineUsed, m.Duration, len(m.Segments))
	}
	first, second := m.Segments[0], m.Segments[1]
	if first.Text != "Guten Tag." || second.Text != "Herr Berger." || *first.Words[0].Speaker != 0 || first.Words[0].Lid != "" {
		t.Errorf("segments: %+v / %+v", first, second)
	}
	spk := map[int]bool{}
	for _, s := range m.Segments {
		spk[*s.Words[0].Speaker] = true
	}
	if len(spk) != 2 {
		t.Errorf("speakers: %v", spk)
	}
	if len(m.Events) != 1 || m.Events[0].Label != "Lachen" {
		t.Errorf("events: %+v", m.Events)
	}
	if _, err := os.Stat(filepath.Join(dir, "results", "a", "_final.json")); err != nil {
		t.Error("no _final.json:", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "models")); err == nil {
		t.Error("models were fetched")
	}

	// recognition on this computer is switched off: a local job is refused, not started
	if err := r.Run(context.Background(), dir, "a.mp3", jobs.Options{Preset: "auto"}, nil); err == nil || !strings.Contains(err.Error(), "ausgeschaltet") {
		t.Errorf("local job: %v", err)
	}
}

// A service with the OpenAI-compatible API gets the recording as WAV; it tells no speakers apart.
func TestRunOpenAI(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not on the PATH")
	}
	dir, f := apiData(t, prefs.Service{Provider: "custom", URL: "FAKE/v1"})
	r := New(dir)
	if err := r.Run(context.Background(), dir, "a.mp3", jobs.Options{Preset: "interview", Language: "de", Engine: prefs.API}, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.Requests[0]; got["model"] != "whisper-1" || got["language"] != "de" || got["file"] != "teil-1.wav" {
		t.Errorf("request: %v", got)
	}
	m := machine(t, dir)
	if m.EngineUsed != "api-custom~whisper-1" || m.SpeakersVariant != nil || len(m.Segments) < 8 || m.Segments[1].Text != "Herr Berger." {
		t.Fatalf("machine: %s %v %+v", m.EngineUsed, m.SpeakersVariant, m.Segments)
	}
}

// What the user set as their own words holds for a service's live text too.
func TestServiceWritesOwnWords(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not on the PATH")
	}
	dir, _ := apiData(t, prefs.Service{Provider: "custom", URL: "FAKE/v1"})
	if _, err := prefs.Update(dir, func(p *prefs.Prefs) {
		p.LiveWords, p.LiveHeard = []string{"Frau Borger"}, map[string][]string{"Frau Borger": {"Herr Berger"}}
	}); err != nil {
		t.Fatal(err)
	}
	pcm, err := audio.Decode(t.Context(), filepath.Join(dir, "audio", "a.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := New(dir).OpenLive(t.Context(), "de")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got := ""
	for _, ev := range append(st.Accept(pcm), st.Flush()...) {
		got += ev.Text + " "
	}
	if !strings.Contains(got, "Frau Borger") || strings.Contains(got, "Herr Berger") {
		t.Errorf("live text: %q", got)
	}
}

// They hold for a recording transcribed in full as well, with whichever service, and for a passage
// recognised again; what was transcribed before stays as it is.
func TestFullTranscriptWritesOwnWords(t *testing.T) {
	services := map[string]prefs.Service{"elevenlabs": {Provider: "elevenlabs", URL: "FAKE", Key: "key"}}
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		services["custom"] = prefs.Service{Provider: "custom", URL: "FAKE/v1"}
	}
	for name, api := range services {
		t.Run(name, func(t *testing.T) {
			dir, _ := apiData(t, api)
			r := New(dir)
			o := jobs.Options{Preset: "interview", Language: "de", Engine: prefs.API}
			run := func() (string, model.Machine) {
				t.Helper()
				if err := r.Run(t.Context(), dir, "a.mp3", o, nil); err != nil {
					t.Fatal(err)
				}
				final, err := os.ReadFile(filepath.Join(dir, "results", "a", "_final.json"))
				if err != nil {
					t.Fatal(err)
				}
				return string(final), machine(t, dir)
			}
			_, before := run()
			if _, err := prefs.Update(dir, func(p *prefs.Prefs) {
				p.LiveWords, p.LiveHeard = []string{"Kieselberg"}, map[string][]string{"Kieselberg": {"Herr Berger"}}
			}); err != nil {
				t.Fatal(err)
			}
			if got := machine(t, dir); got.Segments[1].Text != "Herr Berger." {
				t.Errorf("a finished transcript changed: %q", got.Segments[1].Text)
			}
			final, after := run()
			old, sg := before.Segments[1], after.Segments[1]
			if sg.Text != "Kieselberg." || len(sg.Words) != 1 || !strings.Contains(final, "Kieselberg.") {
				t.Fatalf("segment: %+v", sg)
			}
			w := sg.Words[0]
			if w.Start != old.Words[0].Start || w.End != old.Words[1].End || *w.Speaker != *old.Words[0].Speaker {
				t.Errorf("word %+v for %+v", w, old.Words)
			}
			if len(after.Segments) != len(before.Segments) {
				t.Errorf("%d segments, %d before", len(after.Segments), len(before.Segments))
			}
		})
	}
	if services["custom"].URL == "" {
		return
	}
	dir, _ := apiData(t, services["custom"])
	if _, err := prefs.Update(dir, func(p *prefs.Prefs) {
		p.LiveWords, p.LiveHeard = []string{"Kieselberg"}, map[string][]string{"Kieselberg": {"Herr Berger"}}
	}); err != nil {
		t.Fatal(err)
	}
	got := ""
	for range 2 { // the stand-in answers each passage with the next sentence
		ws, err := New(dir).Retranscribe(t.Context(), filepath.Join(dir, "audio", "a.mp3"), 0, 3, "de")
		if err != nil {
			t.Fatal(err)
		}
		got += pipeline.JoinWords(ws) + " "
	}
	if !strings.Contains(got, "Kieselberg") {
		t.Errorf("recognised again: %q", got)
	}
}
