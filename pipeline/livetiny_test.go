// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"slices"
	"testing"

	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/stream"
	"github.com/moliri-app/transcribe/tinyasr"
)

func TestTinyLangs(t *testing.T) {
	if l := tinyLangs("auto"); len(l) != 24 || !slices.Contains(l, "de") || slices.Contains(l, "ja") {
		t.Errorf("auto: %v", l)
	}
	if l := tinyLangs("de,ca,ja"); !slices.Equal(l, []string{"de", "ja"}) {
		t.Errorf("Catalan, which TinyASR does not have, and two it has: %v", l)
	}
	if l := tinyLangs("ca"); len(l) != 0 {
		t.Errorf("Catalan alone: %v", l)
	}
}

// A stream begins in the language heard last, else in the user's own, and needs TinyLID only where
// there is something to tell apart.
func TestTinyFirst(t *testing.T) {
	was := tinyHeard
	defer func() { tinyHeard = was }()
	tinyHeard = ""
	r := &Runner{Home: func() string { return "es" }}
	auto := tinyLangs("auto")
	if l := r.tinyFirst(auto); l != "es" {
		t.Errorf("nothing heard yet: %s", l)
	}
	tinyHeard = "de"
	if l := r.tinyFirst(auto); l != "de" {
		t.Errorf("German heard last: %s", l)
	}
	if l := r.tinyFirst([]string{"fr", "it"}); l != "fr" {
		t.Errorf("neither of them to choose: %s", l)
	}
	if n := tinyNeeds([]string{"de"}, "de"); slices.Contains(n, models.TinyLID) || !slices.Contains(n, "tinyasr-fr-de") {
		t.Errorf("German alone needs %v", n)
	}
	if n := tinyNeeds(auto, "de"); !slices.Contains(n, models.TinyLID) {
		t.Errorf("auto needs %v", n)
	}
}

func TestTinyWords(t *testing.T) {
	ws := tinyWords([]tinyasr.Word{{Text: "今日", Start: 1, End: 1.2}, {Text: "は。", Start: 1.2, End: 1.4, Join: true}, {Text: "Wi-Fi", Start: 2, End: 2.5}})
	if len(ws) != 2 || ws[0].W != "今日は。" || ws[0].End != 1.4 {
		t.Errorf("%+v", ws)
	}
	uncut(ws)
	ws[1].W = "ich..."
	if uncut(ws); ws[1].W != "ich" {
		t.Errorf("a sentence not finished: %q", ws[1].W)
	}
}

// Words nobody said, in the silence after speech, go; the first ones, which TinyASR hears before the
// VAD is sure of the speech, stay.
func TestTinySpoken(t *testing.T) {
	s := &tinyStream{hist: make([]float32, 10*stream.SR), speech: [][2]int{{1 * stream.SR, 5 * stream.SR}}}
	var got []string
	for _, w := range s.spoken([]tinyasr.Word{{Text: "eins", Start: 1.1, End: 1.4}, {Text: "zwei", Start: 5.2, End: 5.4}, {Text: "はい。", Start: 8, End: 8.1}, {Text: "neu", Start: 9.7, End: 9.9}}) {
		got = append(got, w.Text)
	}
	if !slices.Equal(got, []string{"eins", "zwei", "neu"}) {
		t.Errorf("kept %v", got)
	}
}

// What is said while the model of another language is loaded may be in yet another one: once the
// utterance before it is settled, it is unsure itself, and its sentences wait.
func TestTinyNextUnsure(t *testing.T) {
	const sr = stream.SR
	word := func(w string, start, end float64) []tinyasr.Word {
		return []tinyasr.Word{{Text: w, Start: start, End: end}}
	}
	s := &tinyStream{lid: &tinyasr.LangID{}, lang: "es", unsure: true, from: 1 * sr, checked: 3 * sr,
		hist: make([]float32, 12*sr), speech: [][2]int{{1 * sr, 5 * sr}, {7 * sr, 10 * sr}, {11 * sr, -1}},
		held: [][]tinyasr.Word{word("uno", 1, 4), word("zwei", 7, 9), word("drei", 11, 12)}}
	for _, want := range []struct {
		text   string
		unsure bool
		from   int
	}{{"uno", true, 7}, {"zwei", true, 11}, {"drei", false, 11}} {
		if b := s.before(); len(b) > 0 {
			t.Errorf("before %s: %v", want.text, b)
		}
		evs := s.sure()
		if len(evs) != 1 || evs[0].Text != want.text || s.unsure != want.unsure || s.from != want.from*sr || s.checked != 0 && s.unsure {
			t.Errorf("gave %v, unsure %v from %d; want %+v", evs, s.unsure, s.from/sr, want)
		}
	}
}
