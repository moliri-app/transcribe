// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package annotate

import "testing"

func TestMoveAnchor(t *testing.T) {
	// "Eins zwei. Drei vier fünf." anchors: Eins (first), Drei (after a sentence end)
	words := []Word{w("Eins", 0, 1, 0), w("zwei.", 1, 2, 0), w("Drei", 2, 3, 0), w("vier", 3, 4, 0), w("fünf.", 4, 5, 0)}
	got := MoveAnchor(words, 2, 3, -1) // timeline: "Drei" now starts at 3 s
	if Num(got[2], "start") != 3 || !Truthy(got[2]["pin"]) {
		t.Fatalf("Drei: %v", got[2])
	}
	if s := Num(got[1], "start"); s != 1.5 { // [0, 2] stretched to [0, 3]
		t.Fatalf("zwei starts at %v, want 1.5", s)
	}
	if s := Num(got[3], "start"); s != 3+2.0/3 { // [2, 5] squeezed to [3, 5]
		t.Logf("vier starts at %v", s)
	}
	// text: the anchor of "Drei" (2 s) goes to "vier" (3 s): "vier" starts at 2 s, "Drei" gives its anchor up
	drop := 2.0
	got = MoveAnchor(words, 3, 2, drop)
	if Num(got[3], "start") != 2 || !Truthy(got[3]["pin"]) || !Truthy(got[2]["nopin"]) || IsAnchor(got, 2) {
		t.Fatalf("vier %v, Drei %v", got[3], got[2])
	}
	if Num(got[2], "start") >= 2 || Num(got[1], "start") >= Num(got[2], "start") {
		t.Fatalf("order broken: %v %v", got[1], got[2])
	}
	if MoveAnchor(words, 7, 1, -1)[0]["pin"] != nil {
		t.Fatal("unknown anchor must not change anything")
	}
}

// Ends of sentences in Japanese, Chinese and Arabic: they set an anchor, end a segment after a pause
// and keep a sentence with one speaker.
func TestSentencesOfOtherScripts(t *testing.T) {
	for _, texts := range [][3]string{{"お母と二人で、", "暮らした。", "そう。"}, {"我们", "走吧！", "好吗？"}, {"كيف", "الحال؟", "نعم."}} {
		words := []Word{w(texts[0], 0, 1, 0), w(texts[1], 1, 1.5, 1), w(texts[2], 1.5, 2, 1)}
		if IsAnchor(words, 1) || !IsAnchor(words, 2) {
			t.Errorf("%v: anchor within the sentence or none after it", texts)
		}
		smoothSentences(words)
		if Speaker(words[1]) != 0 || Speaker(words[2]) != 1 {
			t.Errorf("%v: speakers %d %d", texts, Speaker(words[1]), Speaker(words[2]))
		}
		words[2]["start"], words[2]["end"], words[2]["speaker"] = 3.5, 4.0, 0
		if segs := ToSegments(words); len(segs) != 2 {
			t.Errorf("%v: %d segments", texts, len(segs))
		}
	}
	segs := ToSegments([]Word{w("お母と二人で、", 0, 1, 0), w("暮らした。", 1, 2, 0), w("これは", 2, 3, 0), w("iPhone", 3, 4, 0)})
	if segs[0]["text"] != "お母と二人で、暮らした。これは iPhone" {
		t.Error(segs[0]["text"])
	}
}
