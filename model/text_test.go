// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package model

import (
	"strings"
	"testing"
)

// The same cases as in Moliri's model.test.js, for the same rule in the editor.
func TestJoin(t *testing.T) {
	for words, want := range map[string]string{
		"お母と二人で、|お母が|死んで…|そう。": "お母と二人で、お母が死んで…そう。",
		"你好。|我们|走吧！|“好。”|他说":   "你好。我们走吧！“好。”他说",
		"你好,|我们走吧.|再见":         "你好,我们走吧.再见", // marks as in English
		"コーヒー|を|飲む。|(笑)|はい":    "コーヒーを飲む。(笑)はい",
		"か\u3099|き":             "か\u3099き", // the voicing sign on its own
		"これは|iPhone|です。":        "これは iPhone です。",
		"です。|iPhone|は、|3人":      "です。iPhone は、3人",
		"「OK」|and|then":         "「OK」and then",
		"안녕하세요.|저는|학생입니다。|네":    "안녕하세요. 저는 학생입니다。 네",
		"Xin|chào.|Tôi|là":      "Xin chào. Tôi là",
		"Guten|Tag.|(Ja)|–|gut": "Guten Tag. (Ja) – gut",
		"สวัสดีครับ|ผมชื่อ":     "สวัสดีครับ ผมชื่อ", // Thai has spaces between phrases
		"مرحبا؟|نعم":            "مرحبا؟ نعم",
		"":                      "",
	} {
		got := Join(strings.Split(words, "|"))
		if got != want {
			t.Errorf("Join(%s) = %q, want %q", words, got, want)
		}
		if again := Tidy(strings.ReplaceAll(words, "|", " ")); again != want {
			t.Errorf("Tidy(%s) = %q, want %q", words, again, want)
		}
	}
}

func TestSentenceEnd(t *testing.T) {
	for word, want := range map[string]bool{
		"Tag.": true, "Tag.“": true, "wer?": true, "so…": true, "Tag": false, "Tag,": false, "3.5": false,
		"です。": true, "走吧！": true, "吗？": true, "「いい。」": true, "（笑）": false, "で、": false, "نعم؟": true,
	} {
		if SentenceEnd(word) != want {
			t.Errorf("SentenceEnd(%s) = %v", word, !want)
		}
	}
}

func TestWordCount(t *testing.T) {
	for word, want := range map[string]int{"Papierfabrik": 1, "–": 1, "はい。": 1, "お母と二人で、": 3, "안녕하세요": 1} {
		if got := WordCount(word); got != want {
			t.Errorf("WordCount(%s) = %d, want %d", word, got, want)
		}
	}
}
