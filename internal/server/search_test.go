// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/imagetext"
	"github.com/moliri-app/transcribe/internal/live"
	"github.com/moliri-app/transcribe/internal/memo"
	"github.com/moliri-app/transcribe/internal/search"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/ocr"
)

// spoken makes a transcript of a text: a word every half second, a segment for each speaker's turn.
// "0: Guten Tag. | 1: Ja, bitte?"
func spoken(text string) model.Machine {
	var m model.Machine
	at := 0.0
	for _, turn := range strings.Split(text, "|") {
		var id int
		id, turn = int(strings.TrimSpace(turn)[0]-'0'), strings.TrimSpace(turn)[2:]
		seg := model.Segment{Start: at, Speaker: &id, Text: strings.TrimSpace(turn)}
		for _, w := range strings.Fields(turn) {
			seg.Words = append(seg.Words, model.Word{W: w, Start: at, End: at + 0.4, P: 1, Speaker: &id})
			at += 0.5
		}
		seg.End = at - 0.1
		m.Segments = append(m.Segments, seg)
	}
	m.Duration = at
	return m
}

func putJSON(t testing.TB, v any, path ...string) {
	t.Helper()
	p := filepath.Join(path...)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := fileutil.WriteJSON(p, v); err != nil {
		t.Fatal(err)
	}
}

// searchLibrary has a transcript, one with corrections, an image that was read, one that was not, a
// file not transcribed yet, two live recordings, one of them with its file, and something in the trash.
func searchLibrary(t *testing.T) (*Server, string) {
	t.Helper()
	d := t.TempDir()
	files := []string{"Papierfabrik.mp3", "Gespräch Müller.mp3", "Karteikarte.jpg", "Plakat Museum.jpg", "Führung durchs Museum.mp3", "Alt.mp3", "Live 2026-10-02 09-00.wav"}
	for i, name := range files {
		p := filepath.Join(d, "audio", name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o644)
		at := time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.Local)
		_ = os.Chtimes(p, at, at)
	}
	res := filepath.Join(d, "results")

	m := spoken("0: Guten Tag. Wie hat das angefangen? | 1: Mit einer Lehre, an der großen Papiermaschine. Das Café gab es noch nicht.")
	putJSON(t, model.Final{Machine: m, Speakers: map[string]model.SpeakerInfo{"0": {Name: "Frau Köhler"}, "1": {}}}, res, "Papierfabrik", "_final.json")

	m = spoken("0: Guten Tag, Habaga Sie waren lange hier. | 1: Ja. | 2: Ja, vierzig Jahre.")
	putJSON(t, m, res, "Gespräch Müller", "_machine.json")
	putJSON(t, model.Final{Machine: m}, res, "Gespräch Müller", "_final.json")
	putJSON(t, model.Annotations{
		Speakers: map[string]model.SpeakerInfo{"1": {Name: "Herr Berger"}, "2": {MergeInto: "1"}},
		Spans:    []model.Span{}, Edits: []model.Edit{{Start: 1, End: 1.4, Text: "Herr Bürger,"}},
	}, res, "Gespräch Müller", "_annotations.json")

	page := ocr.Page{Width: 1000, Height: 600, Lines: []ocr.Line{
		{BBox: ocr.Box{100, 50, 400, 40}, Text: "Inventarnr. 1234"},
		{BBox: ocr.Box{100, 100, 500, 40}, Text: "Zinnteiler, graviert"},
	}}
	if err := imagetext.SaveMachine(d, "Karteikarte", imagetext.Machine{Result: &ocr.Result{Format: 1, Pages: []ocr.Page{{}, page}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := imagetext.SaveCorrections(d, "Karteikarte", imagetext.Corrections{Lines: []imagetext.Correction{{Page: 1, BBox: page.Lines[1].BBox, Text: "Zinnteller, graviert"}}}); err != nil {
		t.Fatal(err)
	}

	putJSON(t, model.Final{Machine: spoken("0: Diese Papiermaschine liegt im Papierkorb.")}, res, "Alt", "_final.json")
	for i, n := range []live.Note{
		{Kind: live.KindDauer, Lines: []live.Line{{Text: "Notizen zur Führung.", Start: 1.2}, {Text: "Beim Holländer brauchen wir eine Absperrung.", Start: 5.4}}},
		{Kind: live.KindDauer, Audio: "Live 2026-10-02 09-00.wav", Lines: []live.Line{{Text: "Der Holländer steht still.", Start: 0.5}}},
		{Kind: live.KindDauer, Lines: []live.Line{{Text: "Auch ein Holländer.", Start: 0}}},
	} {
		n.Started = time.Date(2026, 10, 1+i, 9, 0, 0, 0, time.Local)
		ended := n.Started.Add(time.Minute)
		n.ID, n.Ended = n.Started.Format("20060102-150405")+"-1", &ended
		putJSON(t, n, d, "live", n.ID+".json")
	}
	run := func(context.Context, string, string, jobs.Options, jobs.Progress) error { return nil }
	noLive := func(context.Context, string) (live.Stream, error) { return nil, os.ErrInvalid }
	s := startServer(t, Config{DataDir: d, Runner: run, Live: noLive})
	answer(t, s, "/api/recordings", `{"stems":["Papierfabrik","live:20261001-090000-1"],"addTags":["Museum"]}`)
	answer(t, s, "/api/recordings", `{"stems":["Alt","live:20261003-090000-1"],"hidden":true}`)
	return s, d
}

type searchAnswer struct {
	Results []found
	Found   int
}

func searchFor(t testing.TB, s *Server, q string) searchAnswer {
	t.Helper()
	w := do(s, "GET", "/api/search?q="+url.QueryEscape(q), "", nil)
	var a searchAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &a); w.Code != 200 || err != nil {
		t.Fatalf("%q: %d %s", q, w.Code, w.Body)
	}
	return a
}

func (a searchAnswer) stems() string {
	var out []string
	for _, r := range a.Results {
		out = append(out, r.Stem)
	}
	return strings.Join(out, ", ")
}

func shown(parts []search.Part) string {
	var b strings.Builder
	for _, p := range parts {
		if p.On {
			b.WriteString("[" + p.T + "]")
		} else {
			b.WriteString(p.T)
		}
	}
	return b.String()
}

func TestSearch(t *testing.T) {
	s, _ := searchLibrary(t)
	const note, noteFile = "live:20261001-090000-1", "Live 2026-10-02 09-00"
	for _, c := range []struct {
		q, stems string
		in       int    // the result looked at
		at       string // where its first passage stands: seconds, or the line
		passage  string
	}{
		{"PAPIERMASCHINE", "Papierfabrik", 0, "6", "Mit einer Lehre, an der großen [Papiermaschine]. Das Café gab es noch nicht."}, // not in the trash
		{"cafe gab", "Papierfabrik", 0, "7", "Das [Café gab] es noch nicht."},                                                      // without the accent
		{"grossen papier", "Papierfabrik", 0, "5.5", "Mit einer Lehre, an der [großen Papier]maschine. Das Café gab es noch nicht."},
		{"lehre café", "Papierfabrik", 0, "4", "Mit einer [Lehre], an der großen Papiermaschine. Das [Café] gab es noch nicht."}, // apart
		{"burger", "Gespräch Müller", 0, "1.15", "Guten Tag, Herr [Bürger], Sie waren lange hier. Ja. Ja, vierzig Jahre."},       // a correction
		{"habaga", "", 0, "", ""}, // which it replaced
		{"berger", "Gespräch Müller", 0, "3.5", "Ja. Ja, vierzig Jahre."}, // who speaks, two of them made one
		{"zinnteller", "Karteikarte", 0, "1:1", "1234 [Zinnteller], graviert"},
		{"zinnteiler", "", 0, "", ""},
		{"holländer", noteFile + ", " + note, 1, "5.4", "Beim [Holländer] brauchen wir eine Absperrung."},
		{"muller vierzig", "Gespräch Müller", 0, "4.5", "Ja, [vierzig] Jahre."}, // one in the name, one in the text
		{"fuhrung", note + ", Führung durchs Museum", 1, "", ""},                // not transcribed yet: by name, after the texts
		{"museum", note + ", Papierfabrik, Führung durchs Museum, Plakat Museum", 0, "", ""},
		{"?!", "", 0, "", ""},
		{"", "", 0, "", ""},
	} {
		a := searchFor(t, s, c.q)
		if a.stems() != c.stems || a.Found != len(a.Results) {
			t.Errorf("%q: %s (%d), want %s", c.q, a.stems(), a.Found, c.stems)
			continue
		}
		if c.at == "" {
			continue
		}
		p := a.Results[c.in].Passages[0]
		at := p.Line
		if p.Time != nil {
			at = fmt.Sprint(*p.Time)
		}
		if at != c.at || shown(p.Parts) != c.passage {
			t.Errorf("%q: %s %s, want %s %s", c.q, at, shown(p.Parts), c.at, c.passage)
		}
	}

	a := searchFor(t, s, "muller")
	if r := a.Results[0]; !r.Named || shown(r.Title) != "Gespräch [Müller]" || r.Passages != nil {
		t.Errorf("by name: %+v", r)
	}
	a = searchFor(t, s, "museum")
	if r := a.Results[1]; !r.Named || len(r.Fields) != 1 || r.Fields[0].In != "tag" || shown(r.Fields[0].Parts) != "[Museum]" {
		t.Errorf("by tag: %+v", r)
	}
	a = searchFor(t, s, "köhler")
	if p := a.Results[0].Passages[0]; !p.Named || p.Who != "Frau Köhler" || *p.Time != 0 || p.Hit != "" {
		t.Errorf("by speaker: %+v", p)
	}
	if p := searchFor(t, s, "lehre an").Results[0].Passages[0]; p.Hit != "Lehre, an" || p.Who != "" {
		t.Errorf("what the page marks: %+v", p)
	}

	got := asked(t, s, "/api/search?list&q=museum")
	stems := fmt.Sprint(got["stems"])
	if len(got["stems"].([]any)) != 4 || !strings.Contains(stems, note) {
		t.Errorf("only the stems: %v", got)
	}
}

// What changes is found as it is now, also after a restart, and a deleted text is not kept.
func TestSearchFollowsChanges(t *testing.T) {
	s, d := searchLibrary(t)
	if a := searchFor(t, s, "bürger"); a.Found != 1 {
		t.Fatalf("before: %+v", a)
	}
	ann := `{"stem":"Gespräch Müller","speakers":{},"spans":[],"edits":[{"start":1,"end":1.4,"text":"Herr Bäcker,"}],"clips":[]}`
	if w := do(s, "POST", "/api/annotations?stem="+url.QueryEscape("Gespräch Müller"), ann, nil); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if a, b := searchFor(t, s, "bürger"), searchFor(t, s, "bäcker"); a.Found != 0 || b.Found != 1 {
		t.Errorf("after another correction: %+v, %+v", a, b)
	}

	// another run of the app takes the text from the cache
	again := startServer(t, Config{DataDir: d, Runner: s.cfg.Runner})
	stamp := stampOf(filepath.Join(d, "results", "Gespräch Müller"), "_final.json", "_annotations.json")
	var kept search.Text
	if !memo.In(d, "search").Get("text:Gespräch Müller", stamp, &kept) || !strings.Contains(kept.Words, "Bäcker") {
		t.Errorf("kept: %q", kept.Words)
	}
	if a := searchFor(t, again, "bäcker sie"); a.Found != 1 || *a.Results[0].Passages[0].Time != 1.15 {
		t.Errorf("after a restart: %+v", a)
	}

	answer(t, s, "/api/delete", `{"names":["Gespräch Müller.mp3"]}`)
	if a := searchFor(t, s, "bäcker"); a.Found != 0 {
		t.Errorf("deleted: %+v", a)
	}
	if memo.In(d, "search").Get("text:Gespräch Müller", stamp, &kept) {
		t.Error("the text of a deleted recording is still kept")
	}
}

// Many files with the word in their name do not hide those in whose text it stands, nor the other
// way round.
func TestSearchMany(t *testing.T) {
	d := t.TempDir()
	_ = os.MkdirAll(filepath.Join(d, "audio"), 0o755)
	for i := range 70 {
		_ = os.WriteFile(filepath.Join(d, "audio", fmt.Sprintf("Scan %d.jpg", i)), nil, 0o644)
		_ = os.WriteFile(filepath.Join(d, "audio", fmt.Sprintf("Talk %d.mp3", i)), nil, 0o644)
		putJSON(t, model.Final{Machine: spoken("0: Der Scan liegt vor.")}, d, "results", fmt.Sprintf("Talk %d", i), "_final.json")
	}
	s := startServer(t, Config{DataDir: d})
	a := searchFor(t, s, "scan")
	images := 0
	for _, r := range a.Results {
		if strings.HasPrefix(r.Stem, "Scan") {
			images++
		}
	}
	if a.Found != 140 || len(a.Results) != maxFound || images != minUnread {
		t.Errorf("%d of %d, %d of them images", len(a.Results), a.Found, images)
	}
	if a := searchFor(t, s, "scan 69"); a.stems() != "Talk 69, Scan 69" {
		t.Errorf("scan 69: %s", a.stems())
	}
}

// BenchmarkSearch measures the search in 5,000 files and 200 transcripts of an hour each:
//
//	go test ./internal/server -run - -bench Search -benchtime 20x
func BenchmarkSearch(b *testing.B) {
	d := b.TempDir()
	_ = os.MkdirAll(filepath.Join(d, "audio"), 0o755)
	said := strings.Fields("Dann haben wir die Bögen auf dem Trockenboden aufgehängt, und niemand durfte vor Mittag die Fenster öffnen. Mein Vater kannte jede Maschine am Klang. Das Wasser musste weich sein, sonst wurde das Papier gelb.")
	var turns []string
	for k := range 300 {
		turns = append(turns, fmt.Sprintf("%d: %s", k%2, strings.Join(slices.Concat(said[k%len(said):], said[:k%len(said)]), " ")))
	}
	fin := model.Final{Machine: spoken(strings.Join(turns, " | ")), Speakers: map[string]model.SpeakerInfo{"0": {Name: "Frau Köhler"}, "1": {Name: "Herr Berger"}}}
	hour, _ := json.Marshal(fin)
	fin.Segments[250].Words[3].W = "Wasserzeichen"
	other, _ := json.Marshal(fin)
	sideBySide(5000, func(i int) {
		name := fmt.Sprintf("IMG_%04d.jpg", i)
		if i < 200 {
			name = fmt.Sprintf("Gespräch %d.mp3", i)
			dir := filepath.Join(d, "results", fmt.Sprintf("Gespräch %d", i))
			_ = os.MkdirAll(dir, 0o755)
			_ = os.WriteFile(filepath.Join(dir, "_final.json"), map[bool][]byte{true: other, false: hour}[i == 77], 0o644)
		}
		_ = os.WriteFile(filepath.Join(d, "audio", name), nil, 0o644)
	})
	s := startServer(b, Config{DataDir: d})
	began := time.Now()
	searchFor(b, s, "")
	b.Logf("all texts read: %v", time.Since(began))
	memo.Flush()
	again := startServer(b, Config{DataDir: d})
	began = time.Now()
	searchFor(b, again, "")
	b.Logf("taken from the cache: %v", time.Since(began))
	for _, q := range []string{"wasserzeichen", "papier gelb", "trockenboden köhler", "img_12", "e"} {
		b.Run(q, func(b *testing.B) {
			n := 0
			for b.Loop() {
				n = searchFor(b, s, q).Found
			}
			b.ReportMetric(float64(n), "found")
		})
	}
}
