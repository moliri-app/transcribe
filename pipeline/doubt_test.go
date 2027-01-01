// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"cmp"
	"context"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/tinyasr"
)

// With GermanWithoutTiny, TinyASR's German model is not even asked for and Whisper tells the languages
// in a German recording; other languages keep their second opinion and TinyLID.
func TestGermanWithoutTiny(t *testing.T) {
	if !tinyasr.Supported() {
		t.Skip("no TinyASR library for this system")
	}
	for _, c := range []struct {
		lang           string
		without        bool
		asked, whisper bool
	}{
		{"de", false, true, false},
		{"de", true, false, true},
		{"uk", true, true, false},
	} {
		e := NewEngine(models.Set{Dir: t.TempDir(), Offline: true}, 1, nil)
		e.Spoken, e.GermanWithoutTiny = []string{c.lang}, c.without
		words := []model.Word{{W: "Bitz", End: 1, P: 0.4}}
		segs := []tseg{{Segment: model.Segment{End: 1, Text: "Bitz", Words: words}}}
		got, err := e.secondOpinion(context.Background(), segs, make([]float32, audio.SR))
		if err != nil || len(got) != 1 || got[0].Text != "Bitz" {
			t.Fatalf("%+v: %+v, %v", c, got, err)
		}
		if _, asked := e.packs[tinyKey(c.lang)]; asked != c.asked || e.whisperLID != c.whisper {
			t.Errorf("%+v: TinyASR asked for: %v, languages by Whisper: %v", c, asked, e.whisperLID)
		}
	}
}

// lidStub is a TinyLID that says of each line what the line says (the value of its first sample).
type lidStub []struct {
	lang string
	p    float64
}

func (l lidStub) Detect(pcm []float32, _ ...string) (string, float64, bool) {
	s := l[int(pcm[len(pcm)/2])]
	return s.lang, s.p, s.lang != ""
}
func (l lidStub) Knows(string) bool { return true }
func (l lidStub) Close()            {}

// A line Parakeet wrote in half English reaches the German model unless TinyLID is certain that it is in
// another language, or the rest of the recording is: its guesses at badly heard German („I had me nie
// trümpers.“ was Norwegian by 0.35, „Forscher the Princeton University“ Albanian by 0.09) kept it away.
func TestGermanCheckUnsureLanguage(t *testing.T) {
	type heard = struct {
		lang string
		p    float64
	}
	for _, c := range []struct {
		why    string
		heard  lidStub // of each line
		spoken []string
		want   string // the languages of the lines, ? told by the others; _ none, so that it is checked
	}{
		{"nothing is certain", lidStub{heard{"no", 0.35}}, nil, "_?"},
		{"German around it", lidStub{heard{"de", 0.97}, heard{"no", 0.35}, heard{"sq", 0.09}}, nil, "de de? de?"},
		{"English around it", lidStub{heard{"en", 0.97}, heard{"de", 0.5}, heard{"en", 0.9}}, nil, "en en? en"},
		{"English in between", lidStub{heard{"de", 0.97}, heard{"de", 0.96}, heard{"en", 0.95}}, nil, "de de en"},
		{"nobody speaks", lidStub{heard{}}, nil, "_?"},
		{"German was chosen", lidStub{heard{"en", 0.95}}, []string{"de"}, "de"},
	} {
		e := &Engine{tiny: c.heard, Spoken: c.spoken}
		const secs = 10
		var segs []tseg
		var lines []int
		pcm := make([]float32, len(c.heard)*secs*audio.SR)
		for i := range pcm {
			pcm[i] = float32(i / (secs * audio.SR))
		}
		for i := range c.heard {
			segs = append(segs, tseg{Segment: model.Segment{Start: float64(secs * i), End: float64(secs * (i + 1))}})
			lines = append(lines, i)
		}
		langs, err := e.suspectLangs(context.Background(), segs, lines, pcm)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, i := range lines {
			l := cmp.Or(langs[i].lang, "_")
			if !langs[i].sure {
				l += "?"
			}
			got = append(got, l)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %s, not %s", c.why, s, c.want)
		}
	}
}

// A line of English in a German recording that TinyLID is not certain of stays English where Parakeet is
// surer of it than the German model; half English one is German again.
func TestGermanCheckEnglish(t *testing.T) {
	line := func(p float64, s string) (ws []model.Word) {
		for _, w := range strings.Fields(s) {
			ws = append(ws, model.Word{W: w, P: p})
		}
		return ws
	}
	for _, c := range []struct {
		words, de []model.Word
		sure      bool
		taken     bool
	}{
		{line(0.94, "Okay, a man comes into a bar and puts his dog on the treason."), line(0.70, "okay a man com stoy Bar and poosis dog on the Treason"), false, false},
		{line(0.54, "I had me nie trümpers. I was poor."), line(0.69, "Ich hätte mir nie träumen lassen, jeweils Bundesrat zu werden."), false, true},
		{line(0.94, "This will the end of the chapter."), line(0.80, "Dies wird das Ende des Kapitels."), true, true},
	} {
		got, _ := germanCheck(JoinWords(c.words), c.words, c.de, c.sure)
		if (got != nil) != c.taken {
			t.Errorf("%s: %v", JoinWords(c.words), got)
		}
	}
}

// Words TinyASR heard too do not keep a line from the German check whose others are still wrong.
func TestSuspiciousByParakeet(t *testing.T) {
	line := func(p float64) (ws []model.Word) {
		for _, w := range strings.Fields("Ohne Porten bin ich beruflich ruiniert. Also such ich anders, but I find keine gründlich. Ich gucke in jedem Winkel.") {
			ws = append(ws, model.Word{W: w, P: p})
		}
		return ws
	}
	sg := tseg{Segment: model.Segment{Words: line(0.5)}}
	if !suspicious(sg) {
		t.Error("Parakeet was unsure of the line")
	}
	sg.first, sg.Words = sg.Words, line(settled)
	if !suspicious(sg) {
		t.Error("the second opinion made it unsuspicious")
	}
	if sg = (tseg{Segment: model.Segment{Words: line(0.95)}}); suspicious(sg) {
		t.Error("Parakeet was sure of the line")
	}
}

func TestSettle(t *testing.T) {
	// a word followed by ? in ws is one Parakeet was unsure of
	line := func(s string) (ws []model.Word) {
		for i, f := range strings.Fields(s) {
			w := model.Word{W: strings.TrimSuffix(f, "~"), Start: float64(i), End: float64(i) + 0.8, P: 0.95}
			if strings.HasSuffix(f, "~") {
				w.P = 0.4
			}
			ws = append(ws, w)
		}
		return ws
	}
	for _, c := range []struct{ ws, heard, want, why string }{
		{"Forum Bitz~ und Bäume.", "Forum Bits und Bäume.", "Forum Bits~ und Bäume.", "the other model's word, still unsure"},
		{"Forum Bits~ und Bäume.", "forum bits und Bäume", "Forum Bits und Bäume.", "both heard it: sure"},
		{"Forum Bitz und Bäume.", "Forum Bits und Bäume.", "Forum Bitz und Bäume.", "Parakeet was sure"},
		{"bei „Freidlich~ digitalen“, sagt er", "bei freiheitlich-digitalen sagt er", "bei „freiheitlich-digitalen“,~ sagt er", "two words for one, the punctuation stays"},
		{"Ja. Mach~ es", "ja, macht es", "Ja. Macht~ es", "the first word of a sentence"},
		{"από σ'~ ένα", "από σε ένα", "από σε~ ένα", "an apostrophe of the word replaced"},
		{"wir haben 2000~ Leute", "wir haben zweitausend Leute", "wir haben 2000~ Leute", "numbers stay"},
		{"die Obeja~ kommt", "die Oper kommt", "die Obeja~ kommt", "one of the user's words"},
		{"im Kommen~ später", "sozusagen später", "im Kommen~ später", "nothing alike"},
		{"und das~", "", "und das~", "the other model heard nothing"},
	} {
		var got []string
		prev := 0.0
		for _, w := range settle(line(c.ws), line(c.heard), []string{"Obeja"}) {
			if w.P < unsureP {
				w.W += "~"
			}
			if w.Start < prev || w.End < w.Start {
				t.Errorf("%s: %+v after %v", c.why, w, prev)
			}
			prev = w.End
			got = append(got, w.W)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, not %q", c.why, s, c.want)
		}
	}
}
