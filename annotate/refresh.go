// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package annotate

import (
	"fmt"
	"maps"
	"math"
	"strings"
	"unicode"
)

// A passage recognised afresh has other words at other times than the recognition it replaces:
// Whisper gives no word times, the words are spread over the speech by their length. Text corrections
// (EditAnn) name their words by time alone, so they would hit the neighbours of the words they were
// made for, and a word someone added by hand would stand there twice once Whisper hears it too.
// refresh therefore finds the corrected places in the fresh words by their text and gives the words
// there the times the corrections expect.

// span is the words of a passage between two corrections, or those one correction stands for.
type span struct {
	fixed bool   // corrected by hand
	old   []Word // words of the earlier recognition
	typed []Word // fixed: the words written by hand
	fresh []Word
}

// ref is a word the fresh ones are compared with.
type ref struct {
	w     Word
	text  []rune
	span  int
	fixed bool
}

const idKey = "_id"

// refresh returns the fresh words of the passage with times at which edits do to them what they did
// to the earlier recognition old. outside are all other words of the transcript, next is where the
// first of them after the passage starts. If that does not work out, the earlier words stay.
func refresh(old, fresh, outside []Word, edits []EditAnn, next float64) []Word {
	if len(fresh) == 0 { // nothing heard this time: no reason to take away what there was
		return old
	}
	if len(edits) == 0 || len(old) == 0 {
		return fresh
	}
	spans := spansOf(old, outside, edits)
	touched := false
	for _, s := range spans {
		touched = touched || s.fixed
		for _, w := range s.old {
			touched = touched || anchored(w)
		}
	}
	if !touched {
		return fresh
	}
	tagged := make([]Word, len(fresh))
	for i, w := range fresh {
		tagged[i] = maps.Clone(w)
		tagged[i][idKey] = fmt.Sprintf("f%d", i)
	}
	head, tail := share(spans, tagged)

	var out []Word
	var want []string // the words of the passage once the edits are made again
	known := map[string]bool{}
	expect := func(ws []Word) {
		for _, w := range ws {
			want = append(want, w[idKey].(string))
		}
	}
	if len(head) > 0 {
		to := Num(append(append([]Word{}, spans[0].old...), spans[0].typed...)[0], "start")
		spread(head, to-0.05*float64(len(head)), to)
		out = append(out, head...)
		expect(head)
	}
	for i, s := range spans {
		if !s.fixed {
			end := Num(s.old[len(s.old)-1], "end")
			if i+1 < len(spans) && len(spans[i+1].typed) > 0 { // an insertion may begin within the last word
				end = math.Min(end, Num(spans[i+1].typed[0], "start"))
			}
			retime(s, end)
			out = append(out, s.fresh...)
			expect(s.fresh)
			continue
		}
		expect(s.typed)
		if n := len(s.old); n > 0 { // what was inserted stands for the fresh words, a replaced word takes them along
			for a := 0; a < len(s.fresh); {
				slot := a * n / len(s.fresh)
				b := a + 1
				for b < len(s.fresh) && b*n/len(s.fresh) == slot {
					b++
				}
				spread(s.fresh[a:b], Num(s.old[slot], "start"), Num(s.old[slot], "end"))
				a = b
			}
			out = append(out, s.fresh...)
		}
	}
	if len(tail) > 0 {
		last, from := spans[len(spans)-1], 0.0
		for _, w := range append(append([]Word{}, last.old...), last.typed...) {
			from = math.Max(from, Num(w, "end"))
		}
		step := math.Max(0.002, math.Min(0.3, (next-from)/float64(len(tail))))
		spread(tail, from, from+step*float64(len(tail)))
		out = append(out, tail...)
		expect(tail)
	}

	// make the edits again: every word has to end up where it belongs
	for _, w := range tagged {
		known[w[idKey].(string)] = true
	}
	for _, id := range want {
		known[id] = true
	}
	var got []string
	for _, w := range replay(append(append([]Word{}, outside...), out...), edits) {
		if id, _ := w[idKey].(string); known[id] {
			got = append(got, id)
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		return old
	}
	for _, w := range out {
		delete(w, idKey)
	}
	return out
}

// replay makes the edits on copies of words; each word written by hand gets an id („e…“).
func replay(words []Word, edits []EditAnn) []Word {
	out := make([]Word, len(words))
	for i, w := range words {
		out[i] = maps.Clone(w)
		if _, ok := w[idKey]; !ok {
			out[i][idKey] = "x"
		}
	}
	sortByStart(out)
	for i, e := range edits {
		out = applyEditAnn(out, e)
		n := 0
		for _, w := range out {
			if _, ok := w[idKey]; !ok {
				w[idKey] = fmt.Sprintf("e%d.%d", i, n)
				n++
			}
		}
	}
	return out
}

func anchored(w Word) bool { return Truthy(w["pin"]) || Truthy(w["nopin"]) }

// spansOf divides the words of a passage by the corrections made in it. Words that carry an anchor
// set by hand are marked with it.
func spansOf(old, outside []Word, edits []EditAnn) []*span {
	mine := make([]Word, len(old))
	at := map[string]int{}
	for i, w := range old {
		mine[i] = maps.Clone(w)
		id := fmt.Sprintf("o%d", i)
		mine[i][idKey], at[id] = id, i
	}
	done := replay(append(append([]Word{}, outside...), mine...), edits)

	// what was written by hand before each of the words that are still there, and after the last of
	// them (len(old)); gone are the words replaced or deleted
	typed := map[int][]Word{}
	gone := make([]bool, len(old))
	for i := range gone {
		gone[i] = true
	}
	byHand := func(w Word) bool { return strings.HasPrefix(w[idKey].(string), "e") }
	last := -1
	for p, w := range done {
		i, ok := at[w[idKey].(string)]
		if !ok {
			continue
		}
		gone[i], last = false, p
		for _, k := range []string{"pin", "nopin"} {
			if v, has := w[k]; has {
				mine[i][k] = v
			}
		}
		from := p
		for from > 0 && byHand(done[from-1]) {
			from--
		}
		typed[i] = done[from:p]
	}
	if last >= 0 {
		to := last + 1
		for to < len(done) && byHand(done[to]) {
			to++
		}
		typed[len(old)] = done[last+1 : to]
	} else { // nothing of the passage is left
		for _, w := range done {
			if byHand(w) && inRange(w, Num(old[0], "start"), Num(old[len(old)-1], "end")) {
				typed[len(old)] = append(typed[len(old)], w)
			}
		}
	}

	var spans []*span
	var lost []Word
	fix := func(written []Word) {
		if len(lost)+len(written) > 0 {
			spans = append(spans, &span{fixed: true, old: lost, typed: written})
		}
		lost = nil
	}
	for i, w := range mine {
		if gone[i] {
			lost = append(lost, w)
			continue
		}
		fix(typed[i])
		if n := len(spans); n == 0 || spans[n-1].fixed {
			spans = append(spans, &span{})
		}
		s := spans[len(spans)-1]
		s.old = append(s.old, w)
	}
	fix(typed[len(old)])
	for _, w := range mine {
		delete(w, idKey)
	}
	return spans
}

// share gives every fresh word to the span it belongs to. What is new before the first or after the
// last correction, with no other words beside it, comes back as head and tail.
func share(spans []*span, fresh []Word) (head, tail []Word) {
	var refs []ref
	for i, s := range spans {
		for _, w := range s.old {
			refs = append(refs, ref{w, letters(w), i, s.fixed})
		}
		for _, w := range s.typed {
			refs = append(refs, ref{w, letters(w), i, s.fixed})
		}
	}
	match := align(refs, fresh)
	heard := map[int]bool{} // spans with a fresh word like theirs
	for _, r := range match {
		if r >= 0 {
			heard[refs[r].span] = true
		}
	}
	left := -1
	for a := 0; a < len(fresh); {
		if r := match[a]; r >= 0 {
			left = refs[r].span
			if s := spans[left]; !s.fixed && anchored(refs[r].w) {
				fresh[a]["_at"] = Num(refs[r].w, "start") // the anchor finds its word by its start
			}
			spans[left].fresh = append(spans[left].fresh, fresh[a])
			a++
			continue
		}
		b := a
		for b < len(fresh) && match[b] < 0 {
			b++
		}
		right := len(spans)
		if b < len(fresh) {
			right = refs[match[b]].span
		}
		to := -1
		for i := left + 1; i < right; i++ { // a correction of something Whisper now hears quite differently
			if s := spans[i]; to < 0 && len(s.old) > 0 && len(s.typed) > 0 && !heard[i] {
				to = i
			}
		}
		for _, i := range []int{left, right, left + 1, left + 2} {
			if to < 0 && i >= max(left, 0) && i <= min(right, len(spans)-1) && !spans[i].fixed {
				to = i
			}
		}
		if len(spans) == 1 { // the whole passage was replaced or deleted by hand
			to = 0
		}
		switch {
		case to >= 0:
			spans[to].fresh = append(spans[to].fresh, fresh[a:b]...)
			left = to
		case right == len(spans):
			tail = fresh[a:b]
		case left < 0:
			head = fresh[a:b]
		default: // between two corrections, without room of its own
			spans[left].fresh = append(spans[left].fresh, fresh[a:b]...)
		}
		a = b
	}
	return head, tail
}

// letters are what two words are compared by: without case and punctuation.
func letters(w Word) []rune {
	t := strings.ToLower(Text(w))
	if s := strings.TrimFunc(t, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) }); s != "" {
		t = s
	}
	return []rune(t)
}

// align finds for each fresh word the ref it stands for, -1 for none: the cheapest way from one
// text to the other, where a corrected place can be either, what was there or what was written.
func align(refs []ref, fresh []Word) []int {
	const near = 30 // seconds; the words of one piece of 25 s can lie apart that much
	n, m := len(refs), len(fresh)
	texts := make([][]rune, m)
	for j, w := range fresh {
		texts[j] = letters(w)
	}
	const (
		both = iota
		skipRef
		skipFresh
	)
	step := make([][]byte, n+1)
	cost := make([]float64, m+1)
	step[0] = make([]byte, m+1)
	for j := 1; j <= m; j++ {
		cost[j], step[0][j] = float64(j), skipFresh
	}
	for i, r := range refs {
		skip := 1.0
		if r.fixed {
			skip = 0
		}
		row := make([]byte, m+1)
		now := make([]float64, m+1)
		now[0], row[0] = cost[0]+skip, skipRef
		for j := 1; j <= m; j++ {
			now[j], row[j] = cost[j]+skip, skipRef
			if c := now[j-1] + 1; c < now[j] {
				now[j], row[j] = c, skipFresh
			}
			if math.Abs(Num(fresh[j-1], "start")-Num(r.w, "start")) <= near {
				if c := cost[j-1] + 2*unlike(r.text, texts[j-1]); c < now[j] {
					now[j], row[j] = c, both
				}
			}
		}
		cost, step[i+1] = now, row
	}
	match := make([]int, m)
	for i, j := n, m; j > 0; {
		switch step[i][j] {
		case both:
			i, j = i-1, j-1
			match[j] = i
		case skipRef:
			i--
		default:
			j--
			match[j] = -1
		}
	}
	return match
}

// unlike is how far two words are apart: 0 the same, 1 nothing in common.
func unlike(a, b []rune) float64 {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diag := row[0]
		row[0] = i + 1
		for j := range b {
			c := diag
			if a[i] != b[j] {
				c++
			}
			diag = row[j+1]
			row[j+1] = min(c, row[j]+1, diag+1)
		}
	}
	return float64(row[len(b)]) / float64(max(len(a), len(b), 1))
}

// retime moves the fresh words of a span to where its words were, until end, in their own rhythm.
func retime(s *span, end float64) {
	ws := s.fresh
	if len(ws) == 0 {
		return
	}
	to := Num(s.old[0], "start")
	for a := 0; a < len(ws); {
		if at, ok := ws[a]["_at"].(float64); ok {
			to = at
			delete(ws[a], "_at")
		}
		b, until := a+1, end
		for ; b < len(ws); b++ {
			if at, ok := ws[b]["_at"].(float64); ok {
				until = at
				break
			}
		}
		from := Num(ws[a], "start")
		length := Num(ws[b-1], "end") - from
		if b < len(ws) {
			length = Num(ws[b], "start") - from
		}
		if length <= 0 || until <= to {
			spread(ws[a:b], to, until)
		} else {
			f := func(x float64) float64 { return round3(to + (x-from)*(until-to)/length) }
			for _, w := range ws[a:b] {
				w["start"], w["end"] = f(Num(w, "start")), f(Num(w, "end"))
			}
		}
		a, to = b, until
	}
}

// spread divides [a, b] among the words, evenly.
func spread(ws []Word, a, b float64) {
	d := (b - a) / float64(len(ws))
	for i, w := range ws {
		w["start"], w["end"] = round3(a+d*float64(i)), round3(a+d*float64(i+1))
	}
}
