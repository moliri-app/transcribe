// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package search

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"L’Été, 1968!":         "lete 1968",
		"Straße STRASSE":       "strasse strasse",
		"Mu\u0308ller  Müller": "muller muller",
		"E-Mail – don't":       "e mail dont",
		"Οδυσσέας οδυσσεασ":    "οδυσσεασ οδυσσεασ",
		"Під’їзд Їжак":         "підізд іжак",
		"東京 都、ガラス か":           "東京都ガラスか",
		"ｶﾞﾗｽ ﬁlm":             "ガラス film",
		"Łódź, Århus, cœur":    "lodz arhus coeur",
		" … ":                  "",
	} {
		// the signs that voice a Japanese syllable stay apart: compared alike on both sides
		if got := Fold(in); got != Fold(want) || !strings.ContainsAny(want, "ガ") && got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
	if Fold("か") == Fold("が") {
		t.Error("か and が are not the same")
	}
}

func marked(parts []Part) string {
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

func TestMark(t *testing.T) {
	for _, c := range [][3]string{
		{"Übergabe Müller.mp3", "muller", "Übergabe [Müller].mp3"},
		{"Mu\u0308ller, Mu\u0308hle", "mu", "[Mu\u0308]ller, [Mu\u0308]hle"},
		{"Große Straße", "strasse", "Große [Straße]"},
		{"ein, zwei", "ein zwei", "[ein, zwei]"},
		{"nichts", "etwas", ""},
	} {
		if got := marked(Mark(c[0], c[1])); got != c[2] {
			t.Errorf("Mark(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func text() *Text {
	x := &Text{}
	for i, w := range strings.Fields("Guten Tag. Herr Berger, Sie waren in der Papierfabrik. Wie hat das angefangen?") {
		x.Add(w, int32(i*100), "Frau Köhler")
	}
	for i, w := range strings.Fields("Als Lehrling, an der Papiermaschine – 1968. " + strings.Repeat("Und so weiter. ", 40) + "Dann kam die Papierkrise.") {
		x.Add(w, int32(2000+i*100), "Herr Berger")
	}
	return x.Ready()
}

func TestFind(t *testing.T) {
	x := text()
	// kept as JSON it is the same
	b, _ := json.Marshal(x)
	again := &Text{}
	if err := json.Unmarshal(b, again); err != nil {
		t.Fatal(err)
	}
	for _, x := range []*Text{x, again.Ready()} {
		got, n := x.Find([]string{Fold("BERGER sie")}, 3)
		if n != 1 || got[0].At != 300 || got[0].Who != "Frau Köhler" || got[0].Hit != "Berger, Sie" ||
			!strings.HasPrefix(marked(got[0].Parts), "Herr [Berger, Sie] waren in der Papierfabrik.") {
			t.Errorf("found %d: %+v", n, got)
		}
		got, n = x.Find([]string{"papiermaschine 1968"}, 3)
		if n != 1 || got[0].Hit != "Papiermaschine – 1968" || got[0].At != 2400 || got[0].Who != "Herr Berger" {
			t.Errorf("across punctuation, %d: %+v", n, got)
		}
		// three places; the two close to each other share a passage
		got, n = x.Find([]string{"papier"}, 3)
		if n != 3 || len(got) != 2 || strings.Count(marked(got[0].Parts), "[Papier]") != 2 || !strings.HasSuffix(marked(got[1].Parts), "kam die [Papier]krise.") {
			t.Errorf("found %d: %+v", n, got)
		}
		if got, n = x.Find([]string{"papier"}, 1); n != 3 || len(got) != 1 {
			t.Errorf("only one wanted, %d: %+v", n, got)
		}
		if got, n = x.Find([]string{"zellstoff"}, 3); n != 0 || got != nil {
			t.Errorf("found %d: %+v", n, got)
		}
	}
}

func TestSpeakers(t *testing.T) {
	x := text()
	if got := strings.Join(x.Speakers(), ", "); got != "Frau Köhler, Herr Berger" {
		t.Errorf("speakers: %s", got)
	}
	p, ok := x.Begins("Herr Berger")
	if !ok || p.At != 2000 || !strings.HasPrefix(marked(p.Parts), "Als Lehrling, an") || !strings.HasSuffix(marked(p.Parts), " …") {
		t.Errorf("begins: %+v", p)
	}
}

// In the lines of an image or a live recording, what is found is marked in the line it begins in.
func TestLines(t *testing.T) {
	x := &Text{Lines: true}
	x.Add("Ausweis für den Besuch", 0, "")
	x.Add("der Papierfabrik", 1, "")
	x.Ready()
	got, n := x.Find([]string{"besuch der papier"}, 3)
	if n != 1 || got[0].At != 0 || got[0].Hit != "Besuch" || marked(got[0].Parts) != "Ausweis für den [Besuch der Papier]fabrik" {
		t.Errorf("%d: %+v", n, got)
	}
}

func TestJapanese(t *testing.T) {
	x := &Text{Lines: true}
	x.Add(strings.Repeat("紙を漉く。", 60)+"東京都の工場です", 4, "")
	got, n := x.Ready().Find([]string{Fold("東京 都")}, 3)
	if n != 1 || got[0].Hit != "東京都" || len([]rune(marked(got[0].Parts))) > 100 {
		t.Errorf("%d: %+v", n, got)
	}
}

func TestInText(t *testing.T) {
	for term, want := range map[string]bool{"a": false, "ab": true, "ü": false, "紙": true, "": false} {
		if term = Fold(term); InText(term) != want {
			t.Errorf("InText(%q) = %v", term, !want)
		}
	}
}

// Phrases stand without spaces in a passage, as in the editor, and are found across the gap.
func TestJapanesePhrases(t *testing.T) {
	x := &Text{}
	for i, w := range []string{"お母と二人で、", "暮らしました。", "これは", "iPhone", "です。"} {
		x.Add(w, int32(i), "")
	}
	got, n := x.Ready().Find([]string{Fold("二人で、暮らし")}, 3)
	if n != 1 || got[0].At != 0 || got[0].Hit != "二人で、暮らし" || marked(got[0].Parts) != "お母と[二人で、暮らし]ました。これは iPhone です。" {
		t.Errorf("%d: %+v", n, got)
	}
}
