// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package model

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How the words of a transcript become text. Japanese and Chinese are written without spaces, and a
// "word" there is a phrase between two pauses: what stands between two words is told by the
// characters beside the gap, so transcripts made before this rule read right too. The editor
// (frontend/src/lib/moliri/components/files/transcript/editor/model.js, spaceBetween, wordCount,
// SENT_END) has the same rules.

var sentEnd = regexp.MustCompile(`[.!?…。！？．｡؟]["»«“”)」』）】》〉]?$`)

// SentenceEnd reports whether a word ends a sentence.
func SentenceEnd(word string) bool { return sentEnd.MatchString(word) }

// side is what a character says about a space beside it.
type side int

const (
	neutral  side = iota // nothing: a bracket, a quotation mark, a full stop as in English
	spaced               // a letter or digit of a script written with spaces
	hangul               // Korean, written with spaces, also beside the marks of unspaced
	unspaced             // a Chinese or Japanese character
	fullMark             // a mark as wide as such a character, with its space inside it: 。、「」
)

func sideOf(r rune) side {
	switch {
	case unicode.IsMark(r):
		return neutral
	case unicode.Is(unicode.Hangul, r):
		return hangul
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo),
		r >= 0x3000 && r <= 0x30ff, r >= 0xfe30 && r <= 0xfe4f, r >= 0xff01 && r <= 0xff9f:
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unspaced
		}
		return fullMark
	case unicode.IsLetter(r), unicode.IsNumber(r):
		return spaced
	}
	return neutral
}

// Space is what stands between two words of a text: nothing between two Chinese or Japanese ones and
// beside their full-width marks, else a space, as around a Latin word in a Japanese sentence.
func Space(prev, next string) string {
	a, b := neutral, neutral
	for len(prev) > 0 && a == neutral {
		r, n := utf8.DecodeLastRuneInString(prev)
		a, prev = sideOf(r), prev[:len(prev)-n]
	}
	for _, r := range next {
		if b = sideOf(r); b != neutral {
			break
		}
	}
	if a >= unspaced && b >= unspaced || a == fullMark && b != hangul || b == fullMark && a != hangul {
		return ""
	}
	return " "
}

// Join puts words together into a text.
func Join(words []string) string {
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteString(Space(words[i-1], w))
		}
		b.WriteString(w)
	}
	return b.String()
}

// Tidy is a text with the spaces Join would give it.
func Tidy(text string) string { return Join(strings.Fields(text)) }

// WordCount is how many words a word of a transcript counts for where a length is meant in words: a
// Chinese or Japanese phrase for one per two characters, about the length of a word there.
func WordCount(word string) int {
	n := 0
	for _, r := range word {
		if sideOf(r) == unspaced {
			n++
		}
	}
	return max(1, (n+1)/2)
}
