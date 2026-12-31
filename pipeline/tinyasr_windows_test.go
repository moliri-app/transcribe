// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ebitengine/purego"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/stream"
)

// TestTinyASR measures TinyASR (https://github.com/dkaraush/tinyasr) against what Live uses, on
// the recordings of TestLiveBench and on read speech in other languages. Opt-in: besides that
// test's variables it needs
//
//	TINYASR_LIB     tinyasr.dll: cargo rustc --release --features c-api --crate-type cdylib
//	TINYASR_MODELS  the unpacked .tzf models and silero_vad.onnx of its repository
//	TINYASR_FLEURS  folders de_de, en_us, … of FLEURS, each with dev.tsv and wavs (optional)
//
// TINYASR_LANGS (de_de ja_jp …) picks languages, TINYASR_N the utterances per language (40),
// TRANSCRIBE_LIVE_TEXT=1 logs the texts, TINYASR_PREVIEW=1 lets Parakeet decode its preview too (more
// than three times the length of the audio; the errors stay the same). go test -run 'TinyASR/' -v ./pipeline
// Findings: docs/live-models.md.
func TestTinyASR(t *testing.T) {
	m, excerpts := loadBench(t)
	tiny := loadTiny(t)
	parakeet := benchRecognizer(t, m, "parakeet")
	kroko, err := newKroko(m)
	if err != nil {
		t.Skip(err)
	}
	defer kroko.Close()

	open := func(engine, lang string) stream.Stream {
		if tinyBeam, ok := map[string]uint32{"tinyasr": 0, "tinyasr greedy": 1}[engine]; ok {
			return tiny.session(t, lang, tinyBeam)
		}
		if engine == "live now" && lang == "de" {
			s, err := newKrokoStream(kroko, parakeet, "", "", m.SileroVAD(), liveTune, voice{})
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		s, err := newLiveStream(parakeet, nil, "", m.SileroVAD(), liveTune, voice{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	t.Run("conversation", func(t *testing.T) {
		for _, engine := range []string{"live now", "tinyasr", "tinyasr greedy"} {
			for _, kind := range []string{"clean", "headset"} {
				var sum tinyRun
				for _, e := range excerpts {
					sum.add(playBench(t, open(engine, "de"), e.pcm[kind], e.ref, benchWords))
				}
				t.Logf("%-14s %-8s %s", engine, kind, sum)
			}
		}
		for _, kind := range []string{"clean", "headset"} {
			var sum tinyRun
			for _, e := range excerpts {
				sum.add(tiny.file(t, "de", e.pcm[kind], e.ref))
			}
			t.Logf("%-14s %-8s %s", "tinyasr file", kind, sum)
		}
	})

	langs := strings.Fields(os.Getenv("TINYASR_LANGS"))
	if len(langs) == 0 {
		langs = []string{"de_de", "en_us", "es_419", "fr_fr", "uk_ua", "el_gr", "ja_jp"}
	}
	for _, dir := range langs {
		t.Run(dir, func(t *testing.T) {
			list := loadFleurs(t, dir)
			lang, _, _ := strings.Cut(dir, "_")
			words := benchWords
			if lang == "ja" { // written without spaces: errors per character
				words = func(s string) []string { return strings.Split(strings.Join(benchWords(s), ""), "") }
			}
			for _, engine := range []string{"live now", "tinyasr"} {
				var sum tinyRun
				for _, u := range list {
					sum.add(playBench(t, open(engine, lang), u.pcm["clean"], words(u.name), words))
				}
				t.Logf("%-8s %s", engine, sum)
			}
		})
	}
}

type tinyRun struct {
	w               werResult
	secs, wall, cpu float64
	longest         float64
	lags            []float64
}

func (r *tinyRun) add(o tinyRun) {
	r.w.n, r.w.sub, r.w.del, r.w.ins = r.w.n+o.w.n, r.w.sub+o.w.sub, r.w.del+o.w.del, r.w.ins+o.w.ins
	r.secs, r.wall, r.cpu = r.secs+o.secs, r.wall+o.wall, r.cpu+o.cpu
	r.longest = max(r.longest, o.longest)
	r.lags = append(r.lags, o.lags...)
}

func (r tinyRun) String() string {
	s := fmt.Sprintf("WER %5.1f %% (%d words: %d missing, %d wrong, %d extra), per second of audio %.3f s computing, %.3f s of processor time; longest call %.2f s",
		100*r.w.rate(), r.w.n, r.w.del, r.w.sub, r.w.ins, r.wall/r.secs, r.cpu/r.secs, r.longest)
	if len(r.lags) > 0 {
		slices.Sort(r.lags)
		var sum float64
		for _, l := range r.lags {
			sum += l
		}
		s += fmt.Sprintf("; preview %.2f s after a word began (90 %%: %.2f s)", sum/float64(len(r.lags)), r.lags[len(r.lags)*9/10])
	}
	return s
}

// playBench plays pcm in pieces of 100 ms, with a second of silence after it, and closes s.
func playBench(t *testing.T, s stream.Stream, pcm []float32, ref []string, words func(string) []string) tinyRun {
	defer s.Close()
	pcm = append(slices.Clone(pcm), make([]float32, stream.SR)...)
	var r tinyRun
	var texts []string
	add := func(evs []stream.Event) {
		for _, ev := range evs {
			if ev.Final {
				texts = append(texts, ev.Text)
			}
		}
	}
	// Parakeet's preview decodes the utterance again and again, which takes longer than the audio
	preview := os.Getenv("TINYASR_PREVIEW") != ""
	seen, cpu, t0 := -1.0, cpuTime(), time.Now()
	const piece = stream.SR / 10
	for i := 0; i < len(pcm); i += piece {
		j := min(len(pcm), i+piece)
		c0 := time.Now()
		add(s.Accept(pcm[i:j]))
		shown := false
		if _, slow := s.(*liveStream); !slow || preview {
			_, shown = s.Preview()
		}
		r.longest = max(r.longest, time.Since(c0).Seconds())
		if h, ok := s.(interface{ wordStarts() []float64 }); ok && shown {
			for _, w := range h.wordStarts() {
				if w > seen {
					r.lags = append(r.lags, float64(j)/stream.SR-w)
					seen = w
				}
			}
		}
	}
	add(s.Flush())
	r.wall, r.cpu, r.secs = time.Since(t0).Seconds(), cpuTime()-cpu, float64(len(pcm))/stream.SR
	text := strings.Join(texts, " ")
	r.w = wordErrors(ref, words(text))
	if os.Getenv("TRANSCRIBE_LIVE_TEXT") != "" {
		t.Logf("  %s", text)
	}
	return r
}

func (s *krokoStream) wordStarts() []float64 {
	var out []float64
	for _, w := range s.heardWords() {
		out = append(out, w.Start)
	}
	return out
}

// cpuTime is the processor time this process has used, in seconds: on a busy machine it says more
// than the clock.
func cpuTime() float64 {
	var c, e, k, u syscall.Filetime
	h, _ := syscall.GetCurrentProcess()
	if syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	sec := func(f syscall.Filetime) float64 {
		return float64(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) / 1e7
	}
	return sec(k) + sec(u)
}

// loadFleurs reads the utterances of a FLEURS folder, each sentence once; its text is in name.
func loadFleurs(t *testing.T, lang string) []benchExcerpt {
	dir := filepath.Join(os.Getenv("TINYASR_FLEURS"), lang)
	f, err := os.Open(filepath.Join(dir, "dev.tsv"))
	if os.Getenv("TINYASR_FLEURS") == "" || err != nil {
		t.Skip("no FLEURS for " + lang)
	}
	defer f.Close()
	n := 40
	fmt.Sscan(os.Getenv("TINYASR_N"), &n)
	var out []benchExcerpt
	had := map[string]bool{}
	for sc := bufio.NewScanner(f); sc.Scan() && len(out) < n; {
		c := strings.Split(sc.Text(), "\t") // id, file, text as written, …
		if len(c) < 3 || had[c[0]] {
			continue
		}
		pcm, err := audio.Decode(context.Background(), filepath.Join(dir, c[1]))
		if err != nil || len(pcm) == 0 { // only part of the set is there
			continue
		}
		had[c[0]] = true
		out = append(out, benchExcerpt{name: c[2], pcm: map[string][]float32{"clean": pcm}})
	}
	return out
}

type tinyLib struct {
	dir    string
	models map[string]uintptr // by file

	loadFile   func(asr, vad string, err *byte, n uintptr) uintptr
	threads    func(m uintptr, n uint32)
	langCount  func(m uintptr) uint32
	lang       func(m uintptr, i uint32) string
	sessionNew func(m uintptr, lang string, clock uintptr, beam uint32, lowCPU int32, err *byte, n uintptr) uintptr
	push       func(s uintptr, pcm *float32, n uintptr) string
	finish     func(s uintptr) string
	free       func(s uintptr)
	fileNew    func(m uintptr, lang string, beam uint32, err *byte, n uintptr) uintptr
	filePush   func(f uintptr, pcm *float32, n uintptr)
	fileFinish func(f uintptr)
	fileNext   func(f uintptr) string
	fileFree   func(f uintptr)
}

func loadTiny(t *testing.T) *tinyLib {
	path := os.Getenv("TINYASR_LIB")
	l := &tinyLib{dir: os.Getenv("TINYASR_MODELS"), models: map[string]uintptr{}}
	if path == "" || l.dir == "" {
		t.Skip("set TINYASR_LIB, TINYASR_MODELS")
	}
	h, err := syscall.LoadLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]any{
		"tinyasr_load_file": &l.loadFile, "tinyasr_set_threads": &l.threads,
		"tinyasr_lang_count": &l.langCount, "tinyasr_lang": &l.lang,
		"tinyasr_session_new": &l.sessionNew, "tinyasr_session_push": &l.push,
		"tinyasr_session_finish": &l.finish, "tinyasr_session_free": &l.free,
		"tinyasr_file_new": &l.fileNew, "tinyasr_file_push": &l.filePush,
		"tinyasr_file_finish": &l.fileFinish, "tinyasr_file_next": &l.fileNext, "tinyasr_file_free": &l.fileFree,
	} {
		purego.RegisterLibFunc(f, uintptr(h), name)
	}
	return l
}

// model loads the model that has lang; it stays loaded for the test.
func (l *tinyLib) model(t *testing.T, lang string) uintptr {
	files, _ := filepath.Glob(filepath.Join(l.dir, "*.tzf"))
	if en := filepath.Join(l.dir, "en-ru-uk.tzf"); lang == "en" { // several have English; its benchmarks use this one
		files = []string{en}
	}
	for _, f := range files {
		if !slices.Contains(strings.Split(strings.TrimSuffix(filepath.Base(f), ".tzf"), "-"), lang) {
			continue
		}
		if l.models[f] == 0 {
			msg := make([]byte, 512)
			t0 := time.Now()
			m := l.loadFile(f, filepath.Join(l.dir, "silero_vad.onnx"), &msg[0], uintptr(len(msg)))
			if m == 0 {
				t.Fatalf("%s: %s", f, msg)
			}
			l.threads(m, 2) // as Kroko
			var langs []string
			for i := range l.langCount(m) {
				langs = append(langs, l.lang(m, i))
			}
			t.Logf("%s: loaded in %.2f s, languages %s", filepath.Base(f), time.Since(t0).Seconds(), strings.Join(langs, " "))
			l.models[f] = m
		}
		return l.models[f]
	}
	t.Skip("no TinyASR model for " + lang)
	return 0
}

type tinyWord struct {
	Text       string
	Start, End float64
}

type tinyEvent struct {
	Type              string
	Words, Open, Tail []tinyWord
}

// tinyStream is a live session of TinyASR as a stream.Stream.
type tinyStream struct {
	l       *tinyLib
	s       uintptr
	partial []tinyWord
	changed bool
}

func (l *tinyLib) session(t *testing.T, lang string, beam uint32) *tinyStream {
	msg := make([]byte, 512)
	s := l.sessionNew(l.model(t, lang), lang, 0, beam, 0, &msg[0], uintptr(len(msg)))
	if s == 0 {
		t.Fatalf("tinyasr %s: %s", lang, msg)
	}
	return &tinyStream{l: l, s: s}
}

func (s *tinyStream) events(js string) []stream.Event {
	var evs []tinyEvent
	json.Unmarshal([]byte(js), &evs)
	var out []stream.Event
	for _, e := range evs {
		switch e.Type {
		case "commit":
			if len(e.Words) > 0 {
				out = append(out, stream.Event{Final: true, Text: tinyText(e.Words), Start: e.Words[0].Start, End: e.Words[len(e.Words)-1].End})
			}
		case "partial":
			s.partial, s.changed = append(e.Open, e.Tail...), true
		}
	}
	return out
}

func tinyText(ws []tinyWord) string {
	var out []string
	for _, w := range ws {
		out = append(out, w.Text)
	}
	return strings.Join(out, " ")
}

func (s *tinyStream) Accept(pcm []float32) []stream.Event {
	return s.events(s.l.push(s.s, &pcm[0], uintptr(len(pcm))))
}

func (s *tinyStream) Preview() (stream.Event, bool) {
	c := s.changed
	s.changed = false
	return stream.Event{Text: tinyText(s.partial)}, c
}

func (s *tinyStream) wordStarts() []float64 {
	var out []float64
	for _, w := range s.partial {
		out = append(out, w.Start)
	}
	return out
}

func (s *tinyStream) Flush() []stream.Event { return s.events(s.l.finish(s.s)) }
func (s *tinyStream) Close()                { s.l.free(s.s) }

// file is TinyASR's pass over a whole recording.
func (l *tinyLib) file(t *testing.T, lang string, pcm []float32, ref []string) tinyRun {
	msg := make([]byte, 512)
	cpu, t0 := cpuTime(), time.Now()
	f := l.fileNew(l.model(t, lang), lang, 0, &msg[0], uintptr(len(msg)))
	if f == 0 {
		t.Fatalf("tinyasr %s: %s", lang, msg)
	}
	defer l.fileFree(f)
	l.filePush(f, &pcm[0], uintptr(len(pcm)))
	l.fileFinish(f)
	var words []tinyWord
	for js := l.fileNext(f); js != ""; js = l.fileNext(f) {
		var ws []tinyWord
		json.Unmarshal([]byte(js), &ws)
		words = append(words, ws...)
	}
	r := tinyRun{wall: time.Since(t0).Seconds(), cpu: cpuTime() - cpu, secs: float64(len(pcm)) / stream.SR}
	text := tinyText(words)
	r.w = wordErrors(ref, benchWords(text))
	if os.Getenv("TRANSCRIBE_LIVE_TEXT") != "" {
		t.Logf("  %s", text)
	}
	return r
}
