// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/model"
)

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
