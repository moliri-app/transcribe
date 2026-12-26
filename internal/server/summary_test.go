// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/sidecar"
)

// summaryServer has the transcribed recording "talk", long enough for a summary.
func summaryServer(t *testing.T, m *fakeModel) *Server {
	t.Helper()
	s := newFilterServer(t, m)
	dir := results.Dir(s.cfg.DataDir, "talk")
	for path, body := range map[string]string{
		filepath.Join(media.AudioDir(s.cfg.DataDir), "talk.mp3"): "x",
		filepath.Join(dir, "_machine.json"): `{"audio":"talk.mp3","duration":60,"events":[],"segments":[{"start":0,"end":60,"text":"","words":[
 {"w":"` + strings.TrimSpace(strings.Repeat("Wir treffen uns am Dienstag und die Kasse ist auch dabei. ", 10)) + `","start":0,"end":60,"p":0.9,"speaker":0}]}]}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := results.Apply(t.Context(), s.cfg.DataDir, "talk", nil); err != nil {
		t.Fatal(err)
	}
	return s
}

type summaryView struct {
	Summary *struct {
		Overview string
		Points   []string
		Model    string
		Made     int64
		Stale    bool
	}
	Job *struct {
		Status   string
		Progress float64
		ErrorMsg *struct{ Key string }
	}
	By struct {
		Server, Ready bool
		Model         string
		WhyMsg        *struct{ Key string }
	}
}

func summaryOf(t *testing.T, s *Server, until func(summaryView) bool) summaryView {
	t.Helper()
	var v summaryView
	for range 200 {
		w := do(s, "GET", "/api/summary?stem=talk", "", nil)
		v = summaryView{}
		if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != 200 || err != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if until(v) {
			return v
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("still %+v", v)
	return v
}

func idle(v summaryView) bool { return v.Job == nil }

const summaryAnswer = `{"overview": "Ein Treffen am Dienstag.", "points": ["Die Kasse ist dabei."], "agreed": []}`

func TestSummaryMadeAndOutOfDate(t *testing.T) {
	m := &fakeModel{ready: true, answer: summaryAnswer, release: make(chan struct{})}
	s := summaryServer(t, m)
	if w := do(s, "POST", "/api/summary/make?stem=talk", "", nil); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	do(s, "POST", "/api/summary/make?stem=talk", "", nil) // twice is once
	v := summaryOf(t, s, func(v summaryView) bool { return v.Job != nil && v.Job.Progress > 0 })
	if v.Job.Status != "running" || v.Job.Progress != 0.3 || v.Summary != nil {
		t.Errorf("while it reads: %+v", v.Job)
	}
	if w := do(s, "GET", "/api/queue", "", nil); !strings.Contains(w.Body.String(), `"stem":"talk"`) {
		t.Errorf("the queue does not say it: %s", w.Body)
	}
	if w := do(s, "POST", "/api/packages/remove", `{"id":"summaries"}`, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "package.busySummary") {
		t.Errorf("the package can be removed meanwhile: %d %s", w.Code, w.Body)
	}
	close(m.release)
	v = summaryOf(t, s, idle)
	if v.Summary == nil || v.Summary.Overview != "Ein Treffen am Dienstag." || v.Summary.Model != "Qwen" || v.Summary.Stale || v.Summary.Made == 0 {
		t.Fatalf("made: %+v", v.Summary)
	}
	if len(m.reqs) != 1 || !strings.Contains(m.reqs[0].Messages[0].Content, "German") {
		t.Errorf("asked %d times", len(m.reqs))
	}
	for _, format := range []string{"txt", "md", "html"} {
		w := do(s, "GET", "/api/export?stem=talk&format="+format, "", nil)
		if b := w.Body.String(); !strings.Contains(b, "Zusammenfassung") || !strings.Contains(b, "Die Kasse ist dabei.") || !strings.Contains(b, "Qwen") || strings.Contains(b, "seitdem geändert") {
			t.Errorf("%s: %s", format, b)
		}
	}
	if w := do(s, "GET", "/api/export?stem=talk&format=srt", "", nil); strings.Contains(w.Body.String(), "Zusammenfassung") {
		t.Error("subtitles hold the summary")
	}

	// a name is a change too: the summary may call the person "one of them"
	if w := do(s, "POST", "/api/annotations?stem=talk", `{"stem":"talk","speakers":{"0":{"name":"Anna"}}}`, nil); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if v = summaryOf(t, s, idle); !v.Summary.Stale {
		t.Error("the text changed, the summary does not say so")
	}
	if w := do(s, "GET", "/api/export?stem=talk&format=txt", "", nil); !strings.Contains(w.Body.String(), "seitdem geändert") {
		t.Error("nor does the export")
	}
	if w := do(s, "POST", "/api/summary/remove?stem=talk", "", nil); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if v = summaryOf(t, s, idle); v.Summary != nil {
		t.Errorf("removed, but there: %+v", v.Summary)
	}
	if w := do(s, "POST", "/api/summary/restore?stem=talk", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"overview":"`) {
		t.Errorf("not back: %d %s", w.Code, w.Body)
	}
}

func TestSummaryCancelledAndFailed(t *testing.T) {
	m := &fakeModel{ready: true, answer: "Das kann ich nicht.", release: make(chan struct{})}
	s := summaryServer(t, m)
	do(s, "POST", "/api/summary/make?stem=talk", "", nil)
	summaryOf(t, s, func(v summaryView) bool { return v.Job != nil && v.Job.Progress > 0 })
	do(s, "POST", "/api/summary/cancel?stem=talk", "", nil)
	if v := summaryOf(t, s, idle); v.Summary != nil {
		t.Errorf("cancelled, but there: %+v", v.Summary)
	}
	close(m.release)
	do(s, "POST", "/api/summary/make?stem=talk", "", nil)
	v := summaryOf(t, s, func(v summaryView) bool { return v.Job != nil && v.Job.Status == "failed" })
	if v.Job.ErrorMsg == nil || v.Job.ErrorMsg.Key != "summary.noAnswer" {
		t.Errorf("failed with %+v", v.Job.ErrorMsg)
	}
}

// A page stops asking once no job is there, so the answer that says so must hold the new summary, not the
// one before it.
func TestSummaryIsTheNewOneOnceTheJobIsGone(t *testing.T) {
	m := &fakeModel{ready: true}
	s := summaryServer(t, m)
	// a long one: reading it for the answer takes longer than keeping the summary
	words := make([]string, 5000)
	for i := range words {
		words[i] = fmt.Sprintf(`{"w":"Wort","start":%d.1,"end":%d.4,"p":0.9,"speaker":%d}`, i, i, i/40%2)
	}
	long := `{"audio":"talk.mp3","duration":7500,"events":[],"segments":[{"start":0,"end":7500,"text":"","words":[` + strings.Join(words, ",") + `]}]}`
	for _, f := range []string{"_machine.json", "_final.json"} {
		if err := os.WriteFile(filepath.Join(results.Dir(s.cfg.DataDir, "talk"), f), []byte(long), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 6 {
		want := fmt.Sprintf("Fassung %d.", i)
		m.answer = fmt.Sprintf(`{"overview": %q, "points": ["Ein Punkt."], "agreed": []}`, want)
		do(s, "POST", "/api/summary/make?stem=talk", "", nil)
		for {
			var v summaryView
			w := do(s, "GET", "/api/summary?stem=talk", "", nil)
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			if v.Job != nil && v.Job.Status != "failed" {
				continue
			}
			if v.Job != nil || v.Summary == nil || v.Summary.Overview != want {
				t.Fatalf("round %d: %s", i, w.Body)
			}
			break
		}
	}
}

func TestSummaryNeedsModelOrServer(t *testing.T) {
	s := summaryServer(t, &fakeModel{})
	if v := summaryOf(t, s, idle); v.By.Ready || v.By.WhyMsg == nil || v.By.WhyMsg.Key != "package.missing.summaries" {
		t.Errorf("without the model: %+v", v.By)
	}
	if w := do(s, "POST", "/api/summary/make?stem=talk", "", nil); w.Code != 409 {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, _ := json.Marshal(summaryAnswer)
		w.Write([]byte(`{"choices": [{"message": {"content": ` + string(a) + `}}]}`))
	}))
	defer own.Close()
	w := do(s, "POST", "/api/prefs", `{"summaryServer": true, "summaryApi": {"url": "`+own.URL+`", "model": "gemma", "key": "sehr-geheimer-schluessel"}}`, nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), "sehr-geheim") || !strings.Contains(w.Body.String(), `"keyHint":"ssel"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/summary/try", "", nil); w.Code != 200 {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	do(s, "POST", "/api/summary/make?stem=talk", "", nil)
	if v := summaryOf(t, s, idle); v.Summary == nil || v.Summary.Model != "gemma" || !v.By.Server {
		t.Errorf("by the own server: %+v", v)
	}
}

// Older versions of the app would drop a summary from a sidecar when they save it, so it stays out.
func TestSummaryStaysOutOfSidecar(t *testing.T) {
	s, _, folder, linked := voiceServer(t)
	stem := media.Stem(linked)
	if err := os.WriteFile(filepath.Join(results.Dir(s.cfg.DataDir, stem), "_summary.json"), []byte(`{"overview":"Nur hier"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sidecar.Sync(s.cfg.DataDir, stem, filepath.Join(folder, "team.mp3"), true)
	b, err := os.ReadFile(sidecar.Path(filepath.Join(folder, "team.mp3")))
	if err != nil || strings.Contains(string(b), "Nur hier") {
		t.Errorf("%v %s", err, b)
	}
}
