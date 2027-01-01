// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/tinyasr"
)

// Speech is heard in short pieces that end at a pause.
func TestPieces(t *testing.T) {
	speech := []iv{{0, 2}, {2.4, 5}, {5.5, 7.9}, {8.3, 11}, {11.3, 24}, {26, 27}, {27.3, 28}}
	langs := []string{"ja", "ja", "ja", "ja", "ja", "ja", "ko"}
	var got []string
	for _, p := range pieces(speech, langs, tinyPiece, tinyApart) {
		got = append(got, fmt.Sprintf("%g-%g %s", p.a(), p.b(), p.lang))
	}
	if s := strings.Join(got, "|"); s != "0-7.9 ja|8.3-11 ja|11.3-24 ja|26-27 ja|27.3-28 ko" {
		t.Error(s)
	}
}

// What the VAD finds in the recording and in its levelled copy is one list.
func TestUnited(t *testing.T) {
	if s := fmt.Sprint(united([][2]int{{0, 5}, {9, 12}, {4, 7}, {10, 11}, {20, 21}})); s != "[[0 7] [9 12] [20 21]]" {
		t.Error(s)
	}
}

// Without Silero v5, as on a server that has only the models it was given, the older VAD tells speech.
func TestSpeechVADFallsBack(t *testing.T) {
	m := models.Set{Dir: t.TempDir(), Offline: true}
	if vad, err := NewEngine(m, 1, nil).speechVAD(t.Context()); err == nil {
		t.Errorf("no VAD there, got %s", vad)
	}
	put := func(path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(m.SileroVAD())
	if vad, err := NewEngine(m, 1, nil).speechVAD(t.Context()); err != nil || vad != m.SileroVAD() {
		t.Errorf("got %s, %v", vad, err)
	}
	v5, _, _ := m.Locate(models.TinyVAD)
	put(v5)
	if vad, err := NewEngine(m, 1, nil).speechVAD(t.Context()); err != nil || vad != v5 {
		t.Errorf("got %s, %v", vad, err)
	}
}

// A short stretch alone in a pause that the VAD hears only in the recording or only in its levelled copy
// is a noise; a longer one, one beside others and one heard in both are speech.
func TestWithoutNoises(t *testing.T) {
	const s = audio.SR
	raw := [][2]int{{0, 5 * s}, {8 * s, 8*s + s/2}, {12 * s, 12*s + s/2}, {20 * s, 20*s + s/2}, {21 * s, 24 * s}}
	loud := [][2]int{{0, 5 * s}, {12 * s, 12*s + s/2}, {16 * s, 18 * s}, {21 * s, 24 * s}, {30 * s, 30*s + s/2}}
	show := func(xs [][2]int) (out string) {
		for _, x := range xs {
			out += fmt.Sprintf("%g-%g ", float64(x[0])/s, float64(x[1])/s)
		}
		return out
	}
	if got := show(withoutNoises(raw, loud, hearing{alone: 1, apart: 1.5})); got != "0-5 12-12.5 16-18 20-20.5 21-24 " {
		t.Error(got)
	}
	if got := show(withoutNoises(raw, loud, hearing{})); got != "0-5 8-8.5 12-12.5 16-18 20-20.5 21-24 30-30.5 " {
		t.Error("all of it is speech for TinyASR: ", got)
	}
}

// Text without spaces is cut into phrases at the pauses near its commas and at the ends of sentences.
func TestPhrases(t *testing.T) {
	show := func(ws []model.Word) string {
		var out []string
		for _, w := range ws {
			out = append(out, fmt.Sprintf("%.1f-%.1f %s", w.Start, w.End, w.W))
		}
		return strings.Join(out, "|")
	}
	for _, c := range []struct {
		why    string
		ws     []tinyasr.Word
		speech []iv
		want   string
	}{
		{"words with spaces stay", []tinyasr.Word{{Text: "Καλή", Start: 0, End: 0.4}, {Text: "μέρα.", Start: 0.4, End: 1}}, []iv{{0, 1}},
			"0.0-0.4 Καλή|0.4-1.0 μέρα."},
		{"a pause at a comma, none at another", []tinyasr.Word{{Text: "ああああ、いいいい、うううう。", Start: 0, End: 7}}, []iv{{0, 4}, {5, 7}},
			"0.0-4.0 ああああ、いいいい、|5.0-7.0 うううう。"},
		{"sentences without a pause", []tinyasr.Word{{Text: "ああああ。「いい」。うう", Start: 0, End: 8}}, []iv{{0, 8}},
			"0.0-4.0 ああああ。|4.0-6.0 「いい」。|6.0-8.0 うう"},
		{"characters with times of their own", []tinyasr.Word{{Text: "你", Start: 0, End: 0.2}, {Text: "好。", Start: 0.2, End: 0.5, Join: true}, {Text: "再", Start: 2, End: 2.2, Join: true}, {Text: "见。", Start: 2.2, End: 2.5, Join: true}}, []iv{{0, 0.5}, {2, 2.5}},
			"0.0-0.5 你好。|2.0-2.5 再见。"},
		{"a decimal point ends nothing", []tinyasr.Word{{Text: "约3.5公里。", Start: 0, End: 2}}, []iv{{0, 2}}, "0.0-2.0 约3.5公里。"},
	} {
		if got := show(phrases(c.ws, c.speech)); got != c.want {
			t.Errorf("%s: %s, not %s", c.why, got, c.want)
		}
	}
}

func TestInvented(t *testing.T) {
	for _, c := range []struct {
		w    tinyasr.Word
		want bool
	}{
		{tinyasr.Word{Text: "そうです。", Start: 4.2, End: 4.4}, true},   // after the speech
		{tinyasr.Word{Text: "出ています。", Start: 3.5, End: 3.58}, true}, // in no time
		{tinyasr.Word{Text: "出ています。", Start: 3, End: 3.9}, false},
		{tinyasr.Word{Text: "να", Start: 3.8, End: 3.9}, false},
	} {
		if invented(c.w, 4) != c.want {
			t.Errorf("%+v: not %v", c.w, c.want)
		}
	}
}

// Speech no word covers is found, and what is heard in it comes in between, without what was said
// beside it already.
func TestWordless(t *testing.T) {
	w := func(s string, a, b float64) model.Word { return model.Word{W: s, Start: a, End: b} }
	ws := []model.Word{w("ένα", 0, 0.5), w("τρία.", 2, 2.5)}
	gaps := wordless([]iv{{0, 2.5}, {4, 5}, {6, 6.5}}, ws, tinyGap)
	if s := fmt.Sprintf("%.2f", gaps); s != "[{0.65 1.85} {4.00 5.00}]" {
		t.Fatal(s)
	}
	got := between(ws, []model.Word{w("Ένα", 0.65, 0.8), w("δύο", 1, 1.5), w("τρία", 1.6, 1.8)}, gaps[0])
	if s := JoinWords(got); s != "ένα δύο τρία." {
		t.Error(s)
	}
	if s := JoinWords(between(ws, nil, gaps[1])); s != "ένα τρία." {
		t.Error(s)
	}
}

// Quiet speech is raised, loud speech and silence stay as they are.
func TestLevelled(t *testing.T) {
	pcm := make([]float32, 30*audio.SR)
	for i := range pcm {
		amp := map[int]float64{0: 0.01, 2: 0.4}[i/(10*audio.SR)]
		pcm[i] = float32(amp * math.Sin(float64(i)*0.1))
	}
	out := levelled(pcm)
	level := func(x []float32, a, b int) float64 { return rms(x[a*audio.SR : b*audio.SR]) }
	if l := level(out, 2, 8); l < 5*level(pcm, 2, 8) || l > 0.3 {
		t.Errorf("quiet speech is at %.3f", l)
	}
	if level(out, 14, 16) != 0 || math.Abs(level(out, 22, 28)-level(pcm, 22, 28)) > 1e-6 {
		t.Error("silence or loud speech changed")
	}
}

func TestTinyKnows(t *testing.T) {
	if !tinyasr.Supported() {
		t.Skip("no library for this system")
	}
	if !tinyKnows([]string{"ca", "ja"}) || tinyKnows([]string{"ca"}) || tinyKnows([]string{""}) {
		t.Error("the languages TinyASR has a model for")
	}
}
