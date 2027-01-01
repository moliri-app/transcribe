// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/sherpa"
	"github.com/moliri-app/transcribe/tinyasr"
)

// TestLongRecordings compares how whole recordings are recognised in one language: the errors, the
// seconds of speech that got no words, the words in the pauses between the sentences, which nobody
// said, the processor time. It needs the environment of TestTinyASR and
//
//	LONG_RECORDINGS  names, separated by spaces: el_vouna is LONG_DIR/el_vouna.wav, read from
//	                 el_vouna.txt; el_gr, a folder of TINYASR_FLEURS, its sentences in one recording,
//	                 with pauses between them of 0.1 to 20 s
//	LONG_DIR         the folder of the long ones (optional)
//	LONG_NOISE       a folder of recordings (.wav) of things that are no speech: the pauses are filled
//	                 with them, one after the other, half as loud as the speech (optional)
//	LONG_ENGINES     tiny (as the app does it), whole (TinyASR given the recording as it is), turbo
//	                 (Whisper), turbo4 (Whisper, without Silero v5), parakeet; the first three if empty
//	LONG_GPU         1 = Whisper on the graphics card, with SHERPA_LIB the CUDA build (optional)
//	LONG_OUT         a folder for the words with their times, <engine>-<recording>.json (optional)
//
// Japanese and Chinese errors are counted per character: a book in old spelling has many.
func TestLongRecordings(t *testing.T) {
	recs := strings.Fields(os.Getenv("LONG_RECORDINGS"))
	if len(recs) == 0 {
		t.Skip("set LONG_RECORDINGS")
	}
	m, _ := loadBench(t)
	tiny := loadTiny(t)
	if os.Getenv("LONG_GPU") != "" {
		sherpa.SetProvider("cuda")
	}
	ctx := context.Background()
	for _, rec := range recs {
		pcm, ref, words, pauses := longRecording(t, rec)
		lang, _, _ := strings.Cut(rec, "_")
		lang = strings.Replace(lang, "cmn", "zh", 1)
		for _, engine := range strings.Fields(cmp.Or(os.Getenv("LONG_ENGINES"), "tiny whole turbo")) {
			eng := NewEngine(m, 4, nil)
			c := cpuTime()
			var segs []tseg
			var err error
			switch engine {
			case "tiny":
				segs, err = eng.TranscribeTiny(ctx, pcm, []string{lang})
			case "turbo", "turbo4":
				if engine == "turbo4" {
					eng.vad = m.SileroVAD()
				}
				segs, err = eng.TranscribeWhisper(ctx, pcm, []string{lang})
			case "parakeet":
				r, e := eng.recognizer(ctx, "parakeet")
				if e != nil {
					t.Fatal(e)
				}
				segs, err = decodeStream(ctx, r, nil, m.SileroVAD(), fileTune, voice{}, pcm, nil)
			case "whole":
				mod, e := tiny.model(lang)
				if e != nil {
					t.Fatal(e)
				}
				heard, e := mod.File(tinyasr.Code(lang), tinyasr.BeamDefault, nil, 0, pcm)
				segs, err = []tseg{{Segment: model.Segment{Words: phrases(heard, nil)}}}, e
			default:
				t.Fatal("no such engine: ", engine)
			}
			if err != nil {
				t.Fatal(err)
			}
			cpu := (cpuTime() - c) / (float64(len(pcm)) / audio.SR)
			turboed := eng.turboed
			eng.Close()
			var ws []model.Word
			for _, sg := range segs {
				ws = append(ws, sg.Words...)
			}
			if out := os.Getenv("LONG_OUT"); out != "" {
				b, _ := json.Marshal(ws)
				if err := os.WriteFile(filepath.Join(out, engine+"-"+rec+".json"), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			w := wordErrors(ref, words(JoinWords(ws)))
			spoken, lost, gaps := withoutWords(t, tiny.dir.Dir+"/tinyasr/silero_vad.onnx", pcm, ws)
			var invented []string
			for _, w := range ws {
				if slices.ContainsFunc(pauses, func(p iv) bool { return p.a <= w.Start && w.End <= p.b }) {
					invented = append(invented, fmt.Sprintf("%.1f %s", w.Start, w.W))
				}
			}
			t.Logf("%-12s %-8s errors %.1f %% (%d: -%d ~%d +%d); no words in %.1f of %.0f s of speech %s; words in pauses: %q; processor %.2f s per s; Whisper turbo helped: %v",
				rec, engine, 100*w.rate(), w.n, w.del, w.sub, w.ins, lost, spoken, gaps, invented, cpu, turboed)
		}
	}
}

// longRecording is a recording of LONG_RECORDINGS with what is said in it, cut by words.
func longRecording(t *testing.T, rec string) (pcm []float32, ref []string, words func(string) []string, quiet []iv) {
	perChar := strings.HasPrefix(rec, "ja_") || strings.HasPrefix(rec, "cmn_")
	// old books set the accents of Greek otherwise
	plain := strings.NewReplacer("ά", "α", "έ", "ε", "ή", "η", "ί", "ι", "ό", "ο", "ύ", "υ", "ώ", "ω", "ϊ", "ι", "ϋ", "υ", "ΐ", "ι", "ΰ", "υ")
	long := filepath.Join(os.Getenv("LONG_DIR"), rec)
	text, err := os.ReadFile(long + ".txt")
	isLong := os.Getenv("LONG_DIR") != "" && err == nil
	words = func(s string) []string {
		if isLong {
			s = plain.Replace(strings.ToLower(s))
		}
		if perChar {
			return strings.Split(strings.Join(benchWords(s), ""), "")
		}
		return benchWords(s)
	}
	if isLong {
		if pcm, err = audio.Decode(context.Background(), long+".wav"); err != nil {
			t.Fatal(err)
		}
		return pcm, words(string(text)), words, nil
	}
	rnd := rand.New(rand.NewSource(1))
	var noises [][]float32
	if dir := os.Getenv("LONG_NOISE"); dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
		for _, f := range files {
			x, err := audio.Decode(context.Background(), f)
			if err != nil {
				t.Fatal(err)
			}
			noises = append(noises, x)
		}
	}
	pauses := []float64{0.2, 0.7, 1.5, 0.4, 3.5, 1, 8, 0.1, 2.5, 20}
	for i, u := range loadFleurs(t, rec) {
		pcm = append(pcm, u.pcm["clean"]...)
		from := len(pcm)
		for range int(pauses[i%len(pauses)] * audio.SR) {
			pcm = append(pcm, float32(rnd.NormFloat64())*0.0005)
		}
		if len(noises) > 0 {
			x := noises[i%len(noises)]
			gain := rms(u.pcm["clean"]) / 2 / max(1e-4, rms(x))
			for _, s := range x {
				pcm = append(pcm, float32(max(-1, min(1, float64(s)*gain))))
			}
		}
		quiet = append(quiet, iv{float64(from) / audio.SR, float64(len(pcm)) / audio.SR})
		ref = append(ref, words(u.name)...)
	}
	return pcm, ref, words, quiet
}

// withoutWords tells how many seconds of the speech in pcm no word of ws covers, and where, counting
// from half a second on.
func withoutWords(t *testing.T, vad string, pcm []float32, ws []model.Word) (spoken, lost float64, gaps []string) {
	speech, err := sherpa.SegmentSpeech(sherpa.VADConfig{Model: vad, Threshold: 0.5, MinSilence: 0.3, MinSpeech: 0.25, MaxSpeech: 60, Threads: 1}, pcm)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range speech {
		sp := iv{float64(s.Start) / audio.SR, float64(s.Start+len(s.Samples)) / audio.SR}
		spoken += sp.b - sp.a
		for _, g := range wordless([]iv{sp}, ws, 0.5) {
			lost += g.b - g.a
			gaps = append(gaps, fmt.Sprintf("%.1f-%.1f", g.a, g.b))
		}
	}
	return spoken, lost, gaps
}

// A passage recognised again in a script other than Latin has all its letters and goes on to its
// end: sherpa-onnx loses characters spread over two of Whisper's tokens and stops after six tokens
// a second, which gave a third of the Greek words wrong. Opt-in, with the environment of
// TestLongRecordings, LONG_RECORDINGS aside.
func TestWhisperWholeWords(t *testing.T) {
	m, _ := loadBench(t)
	eng := NewEngine(m, 4, nil)
	defer eng.Close()
	for _, rec := range []string{"el_gr", "uk_ua", "ja_jp"} {
		t.Run(rec, func(t *testing.T) {
			_, _, words, _ := longRecording(t, rec)
			var pcm []float32
			var ref []string
			for _, u := range loadFleurs(t, rec) {
				if len(pcm)+len(u.pcm["clean"]) > 25*audio.SR {
					break
				}
				pcm = append(pcm, u.pcm["clean"]...)
				ref = append(ref, words(u.name)...)
			}
			lang, _, _ := strings.Cut(rec, "_")
			ws, err := eng.whisperSnippet(context.Background(), pcm, 0, float64(len(pcm))/audio.SR, lang)
			if err != nil {
				t.Fatal(err)
			}
			text := JoinWords(ws)
			w := wordErrors(ref, words(text))
			t.Logf("%.0f s, errors %.1f %% (%d: -%d ~%d +%d): %s", float64(len(pcm))/audio.SR, 100*w.rate(), w.n, w.del, w.sub, w.ins, text)
			if w.rate() > 0.2 {
				t.Errorf("errors %.1f %%, want at most 20 %%", 100*w.rate())
			}
			if float64(w.del) > 0.05*float64(w.n) {
				t.Errorf("%d of %d missing", w.del, w.n)
			}
		})
	}
}
