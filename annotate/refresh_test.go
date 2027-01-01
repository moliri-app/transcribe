// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package annotate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/model"
)

// spoken spreads the words of text over [a, b] by their length, as the pipeline does with Whisper's.
func spoken(text string, a, b float64) []model.Word {
	var out []model.Word
	fields := strings.Fields(text)
	total := 0
	for _, f := range fields {
		total += len([]rune(f)) + 1
	}
	for _, f := range fields {
		d := (b - a) * float64(len([]rune(f))+1) / float64(total)
		out = append(out, model.Word{W: f, Start: round3(a), End: round3(a + d), P: 0.8, Lang: "el", Redone: true})
		a += d
	}
	return out
}

type textRT struct {
	text  string
	calls int
}

func (f *textRT) Retranscribe(_ context.Context, _ string, a, b float64, _ string) ([]model.Word, error) {
	f.calls++
	return spoken(f.text, a, b), nil
}

func segmentsText(final map[string]any) string {
	var out []string
	for _, s := range final["segments"].([]Word) {
		out = append(out, s["text"].(string))
	}
	return strings.Join(out, " ")
}

const (
	// „Βραδιάζει“ and the others as sherpa-onnx 1.13.8 gave them, and the end cut off
	lettersLost = "ραδιάει και η θάασσα είναι ήυχη απόψε στο λιμ"
	wholeWords  = "Βραδιάζει και η θάλασσα είναι ήσυχη απόψε στο λιμάνι της πόλης."
)

// A passage recognised again before Whisper wrote whole words (key v2) is shown as it was until the
// next run with the audio, which hears it afresh, once.
func TestApplyHearsOldPassagesAfresh(t *testing.T) {
	const m = `{"segments":[{"words":[{"w":"Hallo.","start":0,"end":2,"speaker":0},
	 {"w":"Wradiasi","start":2,"end":12,"speaker":1},{"w":"Danke.","start":12,"end":13,"speaker":0}]}]}`
	old, _ := json.Marshal(spoken(lettersLost, 2, 12))
	ann, _ := ParseAnnotations([]byte(`{"spans":[{"start":2,"end":12,"language":"el"}]}`))
	in := Input{Machine: json.RawMessage(m), Annotations: ann, Retranscribed: map[string]json.RawMessage{"v2:2.00-12.00-el": old}}
	rt := &textRT{text: wholeWords}

	final, cache, err := Apply(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := segmentsText(final); got != "Hallo. "+lettersLost+" Danke." || final["languages_pending"] != 0 || final["languages_outdated"] != 1 {
		t.Errorf("until it is recomputed: %q, pending %v, outdated %v", got, final["languages_pending"], final["languages_outdated"])
	}
	if len(cache) != 1 || string(cache["v2:2.00-12.00-el"]) != string(old) {
		t.Errorf("the old recognition is not kept: %v", cache)
	}

	in.Audio = "talk.mp3"
	for range 2 {
		final, cache, err = Apply(context.Background(), in, rt)
		if err != nil {
			t.Fatal(err)
		}
		if got := segmentsText(final); got != "Hallo. "+wholeWords+" Danke." || rt.calls != 1 || final["languages_outdated"] != 0 {
			t.Errorf("recomputed: %q, %d calls, outdated %v", got, rt.calls, final["languages_outdated"])
		}
		if _, ok := cache["v3:2.00-12.00-el"]; !ok || len(cache) != 1 {
			t.Errorf("cache: %v", cache)
		}
		in.Retranscribed = cache
	}
}

// Corrections by hand in such a passage stay where they were made, and nothing beside them is lost
// or said twice, though the fresh words have other lengths and times.
func TestApplyAfreshKeepsCorrections(t *testing.T) {
	old := spoken(lettersLost, 2, 12)
	at := func(text string) model.Word {
		for _, w := range old {
			if w.W == text {
				return w
			}
		}
		t.Fatalf("no word %q", text)
		return model.Word{}
	}
	replace := func(from, to, text string) string {
		return fmt.Sprintf(`{"start":%v,"end":%v,"text":%q}`, at(from).Start, at(to).End, text)
	}
	insert := func(a, b float64, text string) string {
		return fmt.Sprintf(`{"start":%v,"end":%v,"text":%q,"mode":"insert"}`, a, b, text)
	}
	const rest = " και η θάλασσα είναι ήσυχη απόψε στο λιμάνι της πόλης."
	for name, c := range map[string]struct {
		fresh, want string
		edits       []string
	}{
		"missing letters":          {wholeWords, "ΒΡΑΔΙΑΖΕΙ" + rest, []string{replace("ραδιάει", "ραδιάει", "ΒΡΑΔΙΑΖΕΙ")}},
		"in the middle":            {wholeWords, "Βραδιάζει και η ΘΑΛΑΣΣΑ είναι ήσυχη απόψε στο λιμάνι της πόλης.", []string{replace("θάασσα", "θάασσα", "ΘΑΛΑΣΣΑ")}},
		"another word":             {wholeWords, "Βραδιάζει και η λίμνη είναι ήσυχη απόψε στο λιμάνι της πόλης.", []string{replace("θάασσα", "θάασσα", "λίμνη")}},
		"several words":            {wholeWords, "Βραδιάζει και η θάλασσα ηρέμησε απόψε στο λιμάνι της πόλης.", []string{replace("είναι", "ήυχη", "ηρέμησε")}},
		"two side by side":         {wholeWords, "Βραδιάζει και η θάλασσα ΕΙΝΑΙ ΗΣΥΧΗ απόψε στο λιμάνι της πόλης.", []string{replace("είναι", "είναι", "ΕΙΝΑΙ"), replace("ήυχη", "ήυχη", "ΗΣΥΧΗ")}},
		"deleted":                  {wholeWords, "Βραδιάζει και η θάλασσα είναι ήσυχη στο λιμάνι της πόλης.", []string{replace("απόψε", "απόψε", "")}},
		"the cut end finished":     {wholeWords, "Βραδιάζει και η θάλασσα είναι ήσυχη απόψε στο ΛΙΜΑΝΙ της ΠΟΛΗΣ.", []string{replace("λιμ", "λιμ", "ΛΙΜΑΝΙ της ΠΟΛΗΣ.")}},
		"only the last word":       {wholeWords, "Βραδιάζει και η θάλασσα είναι ήσυχη απόψε στο ΛΙΜΑΝΙ της πόλης.", []string{replace("λιμ", "λιμ", "ΛΙΜΑΝΙ")}},
		"the cut end added":        {wholeWords, "Βραδιάζει και η θάλασσα είναι ήσυχη απόψε στο λιμάνι της ΠΟΛΗΣ.", []string{insert(11.9, 12, "της ΠΟΛΗΣ.")}},
		"a missed word added":      {wholeWords, "Βραδιάζει και η θάλασσα είναι πολύ ήσυχη απόψε στο λιμάνι της πόλης.", []string{insert(at("ήυχη").Start-0.1, at("ήυχη").Start, "πολύ")}},
		"now heard as well":        {"Βραδιάζει και η θάλασσα είναι πολύ ήσυχη απόψε στο λιμάνι.", "Βραδιάζει και η θάλασσα είναι ΠΟΛΥ ήσυχη απόψε στο λιμάνι.", []string{insert(at("ήυχη").Start-0.1, at("ήυχη").Start, "ΠΟΛΥ")}},
		"corrected twice":          {wholeWords, "Βραδιάζει και η ΛΙΜΝΗ είναι ήσυχη απόψε στο λιμάνι της πόλης.", []string{replace("θάασσα", "θάασσα", "θάλασσα"), replace("θάασσα", "θάασσα", "ΛΙΜΝΗ")}},
		"everything replaced":      {wholeWords, "Όλα νέα.", []string{replace("ραδιάει", "λιμ", "Όλα νέα.")}},
		"everything deleted":       {wholeWords, "", []string{replace("ραδιάει", "λιμ", "")}},
		"heard quite differently":  {"Βραδιάζει και η πόλη κοιμάται τώρα είναι ήσυχη απόψε.", "Βραδιάζει και η λίμνη είναι ήσυχη απόψε.", []string{replace("θάασσα", "θάασσα", "λίμνη")}},
		"nothing heard":            {"", lettersLost, nil},
		"nothing in common":        {"Ένα δύο τρία τέσσερα.", "Ένα δύο τρία τέσσερα.", nil},
		"outside the passage only": {wholeWords, wholeWords, []string{`{"start":0,"end":2,"text":"Guten Tag."}`}},
	} {
		t.Run(name, func(t *testing.T) {
			const m = `{"segments":[{"words":[{"w":"Hallo.","start":0,"end":2,"speaker":0},
			 {"w":"Wradiasi","start":2,"end":12,"speaker":1},{"w":"Danke.","start":12,"end":13,"speaker":0}]}]}`
			b, _ := json.Marshal(old)
			ann, err := ParseAnnotations([]byte(`{"spans":[{"start":2,"end":12,"language":"el"}],"edits":[` + strings.Join(c.edits, ",") + `]}`))
			if err != nil {
				t.Fatal(err)
			}
			in := Input{Machine: json.RawMessage(m), Annotations: ann, Audio: "x", Retranscribed: map[string]json.RawMessage{"v2:2.00-12.00-el": b}}
			final, cache, err := Apply(context.Background(), in, &textRT{text: c.fresh})
			if err != nil {
				t.Fatal(err)
			}
			got := strings.TrimSuffix(segmentsText(final), " Danke.")
			_, got, _ = strings.Cut(got+" ", ". ")
			if got = strings.TrimSpace(got); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
			if strings.Contains(string(cache["v3:2.00-12.00-el"]), `"_`) {
				t.Errorf("marks left in the cache: %s", cache["v3:2.00-12.00-el"])
			}
		})
	}
}

// A time anchor set by hand in such a passage still finds its word.
func TestApplyAfreshKeepsAnchors(t *testing.T) {
	old := spoken(lettersLost, 2, 12)
	from := old[3].Start // θάασσα
	b, _ := json.Marshal(old)
	ann := &Annotations{Spans: []SpanAnn{{Start: 2, End: 12, Language: "el"}}, Edits: []EditAnn{{Start: from, End: from + 0.7, Mode: "anchor"}}}
	final, _, err := Apply(context.Background(), Input{Machine: json.RawMessage(`{"segments":[]}`), Annotations: ann, Audio: "x",
		Retranscribed: map[string]json.RawMessage{"v2:2.00-12.00-el": b}}, &textRT{text: wholeWords})
	if err != nil {
		t.Fatal(err)
	}
	if got := segmentsText(final); got != wholeWords {
		t.Errorf("got %q", got)
	}
	for _, s := range final["segments"].([]Word) {
		for _, w := range s["words"].([]Word) {
			if pin := Truthy(w["pin"]); pin != (Text(w) == "θάλασσα") || pin && Num(w, "start") != round3(from+0.7) {
				t.Errorf("%s at %v, anchor %v", Text(w), w["start"], pin)
			}
		}
	}
}
