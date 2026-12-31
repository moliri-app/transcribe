// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package search

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/model"
)

// Text is all that is said or written in one recording, made with Add and then Ready. As JSON it is
// kept for the next start (internal/memo).
type Text struct {
	Words string  `json:"t"`           // one space apart, also Japanese ones: a passage is shown without (model.Tidy)
	At    []int32 `json:"a"`           // where each word stands, whatever the number means to who added it
	Turns []Turn  `json:"w,omitempty"` // who speaks, from which word on
	// Lines: words of the same place are one line, and a hit is only what stands in its first one
	Lines bool `json:"l,omitempty"`

	added  strings.Builder // Words, until Ready
	folded string          // Words, folded
	foldAt []int32         // where each word begins in folded; one of punctuation only where the next does
	wordAt []int32         // and in Words

	speakers []string
}

// Turn is a passage of one speaker.
type Turn struct {
	From int32  `json:"f"`
	Name string `json:"n"`
}

// Add appends what stands at a place, said by who ("" if nobody has a name).
func (t *Text) Add(s string, at int32, who string) {
	for _, w := range strings.Fields(s) {
		if n := len(t.Turns); n == 0 && who != "" || n > 0 && t.Turns[n-1].Name != who {
			t.Turns = append(t.Turns, Turn{int32(len(t.At)), who})
		}
		if t.added.Len() > 0 {
			t.added.WriteByte(' ')
		}
		t.added.WriteString(w)
		t.At = append(t.At, at)
	}
}

// Ready prepares the text to be searched, once all of it is there.
func (t *Text) Ready() *Text {
	if t.added.Len() > 0 {
		t.Words = t.added.String()
		t.added.Reset()
	}
	t.speakers = nil
	for _, u := range t.Turns {
		if u.Name != "" && !slices.Contains(t.speakers, u.Name) {
			t.speakers = append(t.speakers, u.Name)
		}
	}
	t.wordAt = make([]int32, 0, len(t.At))
	t.foldAt = make([]int32, 0, len(t.At))
	for i := range t.Words {
		if i == 0 || t.Words[i-1] == ' ' {
			t.wordAt = append(t.wordAt, int32(i))
		}
	}
	t.folded = fold(t.Words, func(in, out int) {
		for n := len(t.foldAt); n < len(t.wordAt) && in >= int(t.wordAt[n]); n++ {
			t.foldAt = append(t.foldAt, int32(out))
		}
	})
	for len(t.foldAt) < len(t.wordAt) {
		t.foldAt = append(t.foldAt, int32(len(t.folded)))
	}
	return t
}

// Has reports whether a folded word or phrase stands in the text.
func (t *Text) Has(term string) bool { return strings.Contains(t.folded, term) }

// Passage is a hit with what stands around it.
type Passage struct {
	Parts []Part
	At    int32
	Who   string // who says it, "" if nobody has a name
	Hit   string // what was found, as it stands in the text
}

// how much of the text a passage shows, in letters
const (
	showBefore = 60
	showAfter  = 120
)

// Find returns the first passages, at most most, in which one of terms (folded) stands, and how many
// places there are in all. Hits close to each other share a passage.
func (t *Text) Find(terms []string, most int) (list []Passage, places int) {
	next := make([]int, len(terms)) // where each term stands next, -1 if nowhere anymore
	look := func(i, from int) {
		if next[i] = strings.Index(t.folded[from:], terms[i]); next[i] >= 0 {
			next[i] += from
		}
	}
	for i, term := range terms {
		if next[i] = -1; term != "" {
			look(i, 0)
		}
	}
	shown := -1 // the last word of the passage before
	for len(list) < most {
		k := -1 // the first hit of all that are left
		for i, at := range next {
			if at >= 0 && (k < 0 || at < next[k]) {
				k = i
			}
		}
		if k < 0 {
			return list, places
		}
		h := [2]int{next[k], next[k] + len(terms[k])}
		places++
		look(k, h[1])
		if i := t.wordOf(h[0]); i > shown {
			var p Passage
			p, shown = t.around(i, h, terms)
			list = append(list, p)
		}
	}
	for i, at := range next {
		if at >= 0 {
			places += strings.Count(t.folded[at:], terms[i])
		}
	}
	return list, places
}

// Begins is what the speaker called name says first.
func (t *Text) Begins(name string) (Passage, bool) {
	for _, u := range t.Turns {
		if u.Name == name {
			i := int(u.From)
			end := t.reach(i, showBefore+showAfter)
			return Passage{Parts: []Part{{model.Tidy(t.Words[t.wordAt[i]:t.endOf(end)]) + t.more(end), false}}, At: t.At[i], Who: name}, true
		}
	}
	return Passage{}, false
}

// Speakers are the names of who speaks, in the order they first do.
func (t *Text) Speakers() []string { return t.speakers }

// wordOf is the word that holds the byte at of the folded text.
func (t *Text) wordOf(at int) int {
	return sort.Search(len(t.foldAt), func(i int) bool { return int(t.foldAt[i]) > at }) - 1
}

// endOf is where word i ends in Words.
func (t *Text) endOf(i int) int {
	if i+1 < len(t.wordAt) {
		return int(t.wordAt[i+1]) - 1
	}
	return len(t.Words)
}

func (t *Text) word(i int) string { return t.Words[t.wordAt[i]:t.endOf(i)] }

// reach is the last word of about n letters from word i on.
func (t *Text) reach(i, n int) int {
	for n -= utf8.RuneCountInString(t.word(i)); i+1 < len(t.wordAt); i++ {
		if n -= 1 + utf8.RuneCountInString(t.word(i+1)); n < 0 {
			break
		}
	}
	return i
}

func (t *Text) more(end int) string {
	if end+1 < len(t.wordAt) {
		return " …"
	}
	return ""
}

// around is the passage of the hit h, which begins in word i, and its last word.
func (t *Text) around(i int, h [2]int, terms []string) (Passage, int) {
	j := t.wordOf(h[1] - 1)
	p := Passage{At: t.At[i]}
	if k := sort.Search(len(t.Turns), func(k int) bool { return int(t.Turns[k].From) > i }); k > 0 {
		p.Who = t.Turns[k-1].Name
	}
	// from the beginning of the sentence, if that is near
	first, n := i, showBefore
	for first > 0 && !endsSentence(t.word(first-1)) {
		if n -= 1 + utf8.RuneCountInString(t.word(first-1)); n < 0 {
			break
		}
		first--
	}
	last := t.reach(j, showAfter)
	from, _ := t.place(i, h[0], h[0]+1)
	_, to := t.place(j, h[1]-1, h[1])
	// words can be long where they are written without spaces
	before, after := t.Words[t.wordAt[first]:from], t.Words[to:t.endOf(last)]
	cutFront, cutEnd := first > 0 && !endsSentence(t.word(first-1)), false
	if r := []rune(before); len(r) > showBefore+20 {
		before, cutFront = string(r[len(r)-showBefore:]), true
	}
	if r := []rune(after); len(r) > showAfter+20 {
		after, cutEnd = string(r[:showAfter]), true
	}
	hit := t.Words[from:to]
	p.Parts = Mark(model.Tidy(before+hit+after), terms...)
	if cutFront {
		p.Parts = append([]Part{{"… ", false}}, p.Parts...)
	}
	if cutEnd {
		p.Parts = append(p.Parts, Part{" …", false})
	} else if m := t.more(last); m != "" {
		p.Parts = append(p.Parts, Part{m, false})
	}
	p.Hit = model.Tidy(hit)
	if t.Lines {
		k := i
		for k < j && t.At[k+1] == t.At[i] {
			k++
		}
		if k < j {
			p.Hit = model.Tidy(t.Words[from:t.endOf(k)])
		}
	}
	return p, last
}

// place is where the piece [a, b) of the folded text, which lies in word i, stands in Words.
func (t *Text) place(i, a, b int) (from, to int) {
	var ins, outs []int
	w := t.word(i)
	fold(w, func(in, out int) { ins, outs = append(ins, in), append(outs, out) })
	from, to = span(w, ins, outs, a-int(t.foldAt[i]), b-int(t.foldAt[i]))
	return int(t.wordAt[i]) + from, int(t.wordAt[i]) + to
}

func endsSentence(w string) bool {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(w, `"'”“»«’)]`))
	return strings.ContainsRune(".?!…。", r)
}
