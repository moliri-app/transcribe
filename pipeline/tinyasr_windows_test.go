// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/sherpa"
	"github.com/moliri-app/transcribe/stream"
	"github.com/moliri-app/transcribe/tinyasr"
)

// TestTinyASR measures what Live runs on, TinyASR (livetiny.go), against the stream on Parakeet, on
// the recordings of TestLiveBench and on read speech in other languages. Opt-in: besides that
// test's variables it needs
//
//	TINYASR_MODELS  a folder with TinyASR's files in tinyasr/, as in the app's models
//	TINYASR_FLEURS  folders de_de, en_us, … of FLEURS, each with dev.tsv and wavs (optional)
//
// TINYASR_LANGS (de_de ja_jp …) picks languages, TINYASR_N the utterances per language (40), TINYASR_KINDS
// clean or headset,
// TRANSCRIBE_LIVE_TEXT=1 logs the texts, TINYASR_PREVIEW=1 lets Parakeet decode its preview too (more
// than three times the length of the audio; the errors stay the same). go test -run 'TinyASR/' -v ./pipeline
// Findings: docs/live-models.md.
func TestTinyASR(t *testing.T) {
	m, excerpts := loadBench(t)
	tiny := loadTiny(t)
	var parakeet *sherpa.Recognizer
	engines := []string{"parakeet", "tinyasr"}
	if e := os.Getenv("TINYASR_ENGINES"); e != "" {
		engines = strings.Split(e, ",")
	}
	open := func(engine string, langs ...string) stream.Stream {
		if engine == "tinyasr" {
			return tiny.stream(t, m, langs...)
		}
		if parakeet == nil {
			parakeet = benchRecognizer(t, m, "parakeet")
		}
		s, err := newLiveStream(parakeet, nil, "", m.SileroVAD(), liveTune, voice{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	t.Run("conversation", func(t *testing.T) {
		for _, engine := range engines {
			for _, kind := range strings.Fields(cmp.Or(os.Getenv("TINYASR_KINDS"), "clean headset")) {
				var sum tinyRun
				for _, e := range excerpts {
					sum.add(playBench(t, open(engine, "de"), e.pcm[kind], e.ref, benchWords))
				}
				t.Logf("%-14s %-8s %s", engine, kind, sum)
			}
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
			for _, engine := range engines {
				var sum tinyRun
				for _, u := range list {
					sum.add(playBench(t, open(engine, lang), u.pcm["clean"], words(u.name), words))
				}
				t.Logf("%-8s %s", engine, sum)
			}
		})
	}

	// a sentence of each language after the other, a second between them
	t.Run("changing", func(t *testing.T) {
		var pcm []float32
		var ref []string
		lists := map[string][]benchExcerpt{}
		for _, dir := range langs {
			lists[dir] = loadFleurs(t, dir)
		}
		for i := range 4 {
			for _, dir := range langs {
				if u := lists[dir]; i < len(u) && dir != "ja_jp" {
					pcm = append(append(pcm, u[i].pcm["clean"]...), make([]float32, stream.SR)...)
					ref = append(ref, benchWords(u[i].name)...)
				}
			}
		}
		for _, engine := range engines {
			t.Logf("%-8s %s", engine, playBench(t, open(engine, tinyLangs("auto")...), pcm, ref, benchWords))
		}
	})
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

// tinyBench has the models of TINYASR_MODELS, each loaded once.
type tinyBench struct {
	dir    models.Set
	loaded map[string]*tinyasr.Model
	lid    *tinyasr.LangID
}

func loadTiny(t *testing.T) *tinyBench {
	dir := os.Getenv("TINYASR_MODELS")
	if dir == "" {
		t.Skip("set TINYASR_MODELS")
	}
	return &tinyBench{dir: models.Set{Dir: dir, Offline: true}, loaded: map[string]*tinyasr.Model{}}
}

func (b *tinyBench) model(lang string) (*tinyasr.Model, error) {
	key := tinyKey(lang)
	if b.loaded[key] == nil {
		if err := b.dir.Ensure(context.Background(), nil, key); err != nil {
			return nil, err
		}
		m, err := newTiny(b.dir, key)
		if err != nil {
			return nil, err
		}
		b.loaded[key] = m.(*tinyasr.Model)
	}
	return b.loaded[key], nil
}

// stream is live transcription among langs, beginning in the first.
func (b *tinyBench) stream(t *testing.T, m models.Set, langs ...string) *tinyStream {
	first, err := b.model(langs[0])
	if err != nil {
		t.Skip(err)
	}
	s := &tinyStream{langs: langs, lang: langs[0], loaded: map[string]*tinyasr.Model{langs[0]: first}, load: b.model}
	if len(langs) > 1 {
		if b.lid == nil {
			l, err := newTiny(b.dir, models.TinyLID)
			if err != nil {
				t.Skip(err)
			}
			b.lid = l.(*tinyasr.LangID)
		}
		s.lid = b.lid
	}
	if err := s.start(m.SileroVAD(), voice{}); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *tinyStream) wordStarts() []float64 {
	var out []float64
	for _, w := range s.open {
		out = append(out, w.Start)
	}
	return out
}

// TestSecondOpinion measures the text of whole recordings with Parakeet alone and with TinyASR's
// second opinion on its doubtful words (doubt.go), on what TestTinyASR uses; the language is found,
// not given; then what the German check (deFallback) leaves of either, as GermanWithoutTiny and the app
// have it. It also counts the words marked as doubtful and how many of them are right.
func TestSecondOpinion(t *testing.T) {
	m, excerpts := loadBench(t)
	tiny := loadTiny(t)
	ctx := context.Background()
	eng := NewEngine(m, 3, nil)
	defer eng.Close()
	l, err := newTiny(tiny.dir, models.TinyLID)
	if err != nil {
		t.Skip(err)
	}
	eng.tiny, eng.packs = l.(*tinyasr.LangID), map[string]*tinyasr.Model{}
	without := NewEngine(m, 3, nil)
	without.GermanWithoutTiny, without.whisperLID = true, true
	defer without.Close()
	measure := func(name string, list []benchExcerpt, kind string, langs ...string) {
		var runs [4]tinyRun
		var marks, right [4]int
		for _, e := range list {
			for _, l := range langs {
				if eng.packs[tinyKey(l)], err = tiny.model(l); err != nil {
					t.Skip(err)
				}
			}
			ref := e.ref
			if ref == nil {
				ref = benchWords(e.name)
			}
			pcm := e.pcm[kind]
			c := cpuTime()
			rec, err := eng.recognizer(ctx, "parakeet")
			if err != nil {
				t.Fatal(err)
			}
			lines, err := decodeStream(ctx, rec, nil, m.SileroVAD(), fileTune, voice{}, pcm, nil)
			if err != nil {
				t.Fatal(err)
			}
			score := func(k int, lines []tseg, cpu float64) {
				var text []string
				for _, sg := range lines {
					text = append(text, sg.Text)
					for _, w := range sg.Words {
						if unsure(w) && lettersOf(w.W) != "" {
							marks[k]++
							if hasWord(ref, w.W) {
								right[k]++
							}
						}
					}
				}
				if os.Getenv("TRANSCRIBE_LIVE_TEXT") != "" {
					t.Logf("  %s", strings.Join(text, " "))
				}
				runs[k].add(tinyRun{w: wordErrors(ref, benchWords(strings.Join(text, " "))), cpu: cpu, secs: float64(len(pcm)) / audio.SR})
			}
			score(0, lines, cpuTime()-c)
			c = cpuTime()
			checked, err := without.deFallback(ctx, slices.Clone(lines), pcm, "de")
			if err != nil {
				t.Fatal(err)
			}
			score(1, checked, cpuTime()-c)
			c = cpuTime()
			if lines, err = eng.secondOpinion(ctx, lines, pcm); err != nil {
				t.Fatal(err)
			}
			score(2, lines, cpuTime()-c)
			if checked, err = eng.deFallback(ctx, lines, pcm, "de"); err != nil {
				t.Fatal(err)
			}
			score(3, checked, cpuTime()-c)
		}
		for k, step := range []string{"Parakeet", "+ German check", "+ TinyASR", "+ both"} {
			t.Logf("%-13s %-14s %s, %d words marked, %d of them right", name, step, runs[k], marks[k], right[k])
		}
	}
	for _, kind := range strings.Fields(os.Getenv("TINYASR_KINDS")) {
		measure("de "+kind, excerpts, kind, "de")
	}
	for _, dir := range strings.Fields(os.Getenv("TINYASR_LANGS")) {
		lang, _, _ := strings.Cut(dir, "_")
		measure(dir, loadFleurs(t, dir), "clean", lang)
	}
}

// hasWord: w is said somewhere in ref.
func hasWord(ref []string, w string) bool {
	for _, x := range benchWords(w) {
		if !slices.Contains(ref, x) {
			return false
		}
	}
	return true
}

// TestForeign: a recording in Japanese or Greek is told from those in the languages Parakeet writes well.
// Greek may stay uncertain: Parakeet's Greek lines are written anew (greekLines).
func TestForeign(t *testing.T) {
	_, excerpts := loadBench(t)
	l, err := newTiny(loadTiny(t).dir, models.TinyLID)
	if err != nil {
		t.Skip(err)
	}
	eng := &Engine{tiny: l.(*tinyasr.LangID)}
	defer eng.Close()
	check := func(name, want string, pcm []float32) {
		if got := eng.foreign(context.Background(), pcm); got != want && (want != "el" || got != "") {
			t.Errorf("%s: %q, not %q", name, got, want)
		}
	}
	for _, e := range excerpts {
		check("the German conversation", "", e.pcm["clean"])
		check("the German conversation through a headset", "", e.pcm["headset"])
	}
	check("silence", "", make([]float32, 40*audio.SR))
	for _, dir := range []string{"de_de", "en_us", "es_419", "fr_fr", "uk_ua", "el_gr", "ja_jp"} {
		want := ""
		if dir == "ja_jp" || dir == "el_gr" {
			want = dir[:2]
		}
		t.Run(dir, func(t *testing.T) {
			var all []float32
			for _, u := range loadFleurs(t, dir) {
				check(dir+" "+u.name, want, u.pcm["clean"])
				all = append(all, u.pcm["clean"]...)
			}
			check(dir, want, all)
		})
	}
}

// TestTinySlowLoad: the language changes twice, and the model for the first change comes only when
// the sentence after it is being spoken, has been spoken, or the recording is over.
func TestTinySlowLoad(t *testing.T) {
	m, _ := loadBench(t)
	tiny := loadTiny(t)
	de, es := loadFleurs(t, "de_de"), loadFleurs(t, "es_419")
	var pcm []float32
	var ref []string
	var begins []int
	for _, u := range []benchExcerpt{de[0], es[0], de[1]} {
		begins = append(begins, len(pcm))
		pcm = append(append(pcm, u.pcm["clean"]...), make([]float32, 3*stream.SR/2)...)
		ref = append(ref, benchWords(u.name)...)
	}
	for name, at := range map[string]int{"at once": 0, "while the next speaks": begins[2] + 4*stream.SR, "after it": len(pcm) - stream.SR/4, "at the end": len(pcm) + stream.SR} {
		t.Run(name, func(t *testing.T) {
			s := tiny.stream(t, m, strings.Split(tinyAuto, ",")...)
			defer func() { s.sess.Close(); s.vad.Close() }()
			come := make(chan struct{})
			s.load = func(lang string) (*tinyasr.Model, error) { <-come; return tiny.model(lang) }
			var text []string
			hear := func(evs []stream.Event) {
				for _, ev := range evs {
					text = append(text, ev.Text)
				}
			}
			for i := 0; i < len(pcm); i += stream.SR / 10 {
				if i <= at && at < i+stream.SR/10 {
					close(come)
				}
				hear(s.Accept(pcm[i:min(len(pcm), i+stream.SR/10)]))
				for i >= at && s.loading != nil && len(s.loading) == 0 { // it does not take time then
					time.Sleep(time.Millisecond)
				}
			}
			if at >= len(pcm) {
				close(come)
			}
			hear(s.Flush())
			errs := wordErrors(ref, benchWords(strings.Join(text, " ")))
			t.Logf("%.1f %% errors: %s", 100*errs.rate(), strings.Join(text, " | "))
			if errs.rate() > 0.25 {
				t.Error("a sentence was written in another language")
			}
		})
	}
}
