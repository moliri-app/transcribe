// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package search finds words in the texts of recordings: in what case and with which accents they
// are written does not matter, nor does the punctuation between them. A hit comes as the passage
// around it, with the place it stands at.
package search

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// spelled are letters that a decomposition leaves whole, as people type them without the right key.
var spelled = map[rune]string{
	'ß': "ss", 'ς': "σ", 'ı': "i", 'ł': "l", 'ø': "o", 'đ': "d", 'ð': "d", 'þ': "th", 'æ': "ae", 'œ': "oe",
}

// Fold is s as it is compared: small letters without accents, words one space apart, no punctuation.
// "l’Été, 1968" is "lete 1968".
func Fold(s string) string { return fold(s, nil) }

// fold calls at, if given, before each letter or digit it writes, with its place in s and in the result.
func fold(s string, at func(in, out int)) string {
	var b strings.Builder
	b.Grow(len(s))
	var last rune  // the last one written
	apart := false // something stood between it and the next
	put := func(i int, r rune, as string) {
		if apart && last != 0 && !(unspaced(last) && unspaced(r)) {
			b.WriteByte(' ')
		}
		apart, last = false, r
		if at != nil {
			at(i, b.Len())
		}
		b.WriteString(as)
	}
	for i, r := range s {
		if r < utf8.RuneSelf {
			switch {
			case 'a' <= r && r <= 'z', '0' <= r && r <= '9':
				put(i, r, s[i:i+1])
			case 'A' <= r && r <= 'Z':
				put(i, r, string(r+'a'-'A'))
			case r != '\'':
				apart = true
			}
			continue
		}
		if dropped(r) {
			continue
		}
		var as strings.Builder
		for _, d := range norm.NFKD.String(string(r)) {
			switch d = unicode.ToLower(d); {
			case spelled[d] != "":
				as.WriteString(spelled[d])
			case isMark(d):
			case unicode.IsLetter(d), unicode.IsNumber(d), unicode.IsMark(d):
				as.WriteRune(d)
			}
		}
		switch {
		case as.Len() > 0:
			put(i, r, as.String())
		case !isMark(r):
			apart = true
		}
	}
	return b.String()
}

// dropped are signs within a word that many people leave out: apostrophes and the soft hyphen.
func dropped(r rune) bool { return r == '’' || r == '‘' || r == 'ʼ' || r == '\u00ad' }

// isMark reports whether r is an accent. The two signs that make another syllable of a Japanese one
// (か, が) are none.
func isMark(r rune) bool { return unicode.Is(unicode.Mn, r) && r != '\u3099' && r != '\u309a' }

// unspaced reports whether r belongs to a script written without spaces: Chinese, Japanese.
func unspaced(r rune) bool {
	return r >= 0x2e80 && (r >= 0x3040 && r <= 0x30ff || unicode.Is(unicode.Han, r))
}

// Terms are the words of a query, folded.
func Terms(q string) []string { return strings.Fields(Fold(q)) }

// InText reports whether a folded word is long enough to be looked for in whole texts: a single
// letter stands in all of them, a single Chinese or Japanese character does not.
func InText(term string) bool {
	r, n := utf8.DecodeRuneInString(term)
	return n < len(term) || unspaced(r)
}

// Part is a piece of a text; On: it is what was searched for.
type Part struct {
	T  string `json:"t"`
	On bool   `json:"on,omitempty"`
}

// Mark cuts s into pieces, those that are one of terms (folded) marked; nil if there is none.
func Mark(s string, terms ...string) []Part {
	var ins, outs []int
	folded := fold(s, func(in, out int) { ins, outs = append(ins, in), append(outs, out) })
	on := make([]bool, len(s))
	found := false
	for _, t := range terms {
		for from := 0; t != ""; {
			k := strings.Index(folded[from:], t)
			if k < 0 {
				break
			}
			a, b := span(s, ins, outs, from+k, from+k+len(t))
			for ; a < b; a++ {
				on[a] = true
			}
			found = true
			from += k + len(t)
		}
	}
	if !found {
		return nil
	}
	var parts []Part
	for a := 0; a < len(s); {
		b := a + 1
		for b < len(s) && on[b] == on[a] {
			b++
		}
		parts = append(parts, Part{s[a:b], on[a]})
		a = b
	}
	return parts
}

// span is where the piece [a, b) of the folded s stands in s; ins and outs are what fold said of
// each letter. Accents written as signs of their own belong to the letter before them.
func span(s string, ins, outs []int, a, b int) (from, to int) {
	from, to = 0, len(s)
	for i, o := range outs {
		if o <= a {
			from = ins[i]
		}
		if o < b {
			to = ins[i]
		}
	}
	_, n := utf8.DecodeRuneInString(s[to:])
	for to += n; to < len(s); to += n {
		var r rune
		if r, n = utf8.DecodeRuneInString(s[to:]); !isMark(r) {
			break
		}
	}
	return from, to
}
