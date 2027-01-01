// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"log"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/tinyasr"
)

// A second opinion on the words Parakeet is unsure of in a whole recording: TinyASR, another kind of
// model, hears the line too. Where it heard the same, the word is right nearly always, and is no
// longer marked as doubtful; where it heard something alike, its word is right more often than
// Parakeet's and replaces it, still marked. Measured with TestSecondOpinion (docs/live-models.md).
const (
	unsureP = 0.6 // Parakeet's confidence below which a word is unsure (the editor marks it then)
	settled = 0.9 // the confidence of such a word TinyASR heard too: how often it was right
	// how much (sameness) a word must have in common with another to replace it; else the two models
	// were hearing different things, and either may have skipped something
	likeness = 0.5
	// at most so many words in a row are replaced
	doubtWords = 3
	// seconds heard before and after a line, as its first word may begin a little before it; a word of
	// the next line in them stands beside no word of this one and is left out
	doubtPad = 0.3
	// seconds that tell a language nearly always: 83 of 84 times
	langSeconds = 6
)

// secondOpinion has TinyASR hear the lines of segs with doubtful words. It changes nothing where
// TinyASR is not to be had or does not know the language. Greek lines are TinyASR's altogether.
// With GermanWithoutTiny it leaves a German recording as it is, and the German lines of any other.
func (e *Engine) secondOpinion(ctx context.Context, segs []tseg, pcm []float32) ([]tseg, error) {
	if err := e.greekLines(ctx, segs, pcm); err != nil {
		return nil, err
	}
	var lines []int
	for i, sg := range segs {
		if slices.ContainsFunc(sg.Words, unsure) {
			lines = append(lines, i)
		}
	}
	e.whisperLID = e.GermanWithoutTiny // unless most of the doubtful lines are in another language
	if len(lines) == 0 || !tinyasr.Supported() {
		return segs, nil
	}
	among := e.Spoken
	if len(among) == 0 {
		among = strings.Fields(parakeetLangs)
	}
	among = slices.DeleteFunc(slices.Clone(among), func(l string) bool { return !tinyKnows([]string{l}) })
	langs, most, err := e.lineLangs(ctx, segs, lines, pcm, among)
	if err != nil {
		return nil, err
	}
	if e.GermanWithoutTiny {
		if most == "de" {
			// neither the lines taken for another language: as a rule they are German too, badly heard
			return segs, nil
		}
		e.whisperLID = most == ""
	}
	for k, i := range lines {
		if err := jobs.Hold(ctx); err != nil {
			return nil, err
		}
		sg, lang := &segs[i], langs[k]
		if lang == "de" && e.GermanWithoutTiny {
			continue
		}
		mod := e.pack(ctx, lang)
		if mod == nil {
			continue
		}
		heard, err := mod.File(tinyasr.Code(lang), tinyasr.BeamDefault, e.Words, tinyFavor, audio.Slice(pcm, max(0, sg.Start-doubtPad), sg.End+doubtPad))
		if err != nil {
			log.Println("second opinion:", err)
			continue
		}
		words := tinyWords(heard)
		uncut(words)
		sg.first = sg.Words
		sg.Words = settle(sg.Words, words, e.Words)
		sg.Text = JoinWords(sg.Words)
		e.helped = true
	}
	return segs, ctx.Err()
}

func unsure(w model.Word) bool { return w.P < unsureP }

// greekLines has TinyASR write the lines of segs in Greek, which Parakeet cannot (parakeetPoor).
func (e *Engine) greekLines(ctx context.Context, segs []tseg, pcm []float32) error {
	if !tinyasr.Supported() || len(e.Spoken) > 0 && !slices.Contains(e.Spoken, parakeetPoor) {
		return nil
	}
	for i := range segs {
		sg := &segs[i]
		greek := 0
		for _, r := range sg.Text {
			if unicode.Is(unicode.Greek, r) {
				greek++
			}
		}
		if len(sg.Words) == 0 || 2*greek < lettersIn(sg.Words) {
			continue
		}
		if err := jobs.Hold(ctx); err != nil {
			return err
		}
		before, after := 0.0, float64(len(pcm))/audio.SR
		if i > 0 {
			before = segs[i-1].End
		}
		if i+1 < len(segs) {
			after = segs[i+1].Start
		}
		for _, beam := range []int{tinyasr.BeamDefault, tinyasr.Greedy} {
			words, err := e.hearAlone(ctx, pcm, piece{speech: []iv{{sg.Start, sg.End}}, lang: parakeetPoor}, before, after, beam)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				log.Println("Greek:", err)
				break
			}
			if float64(lettersIn(words)) >= tinySparse*float64(lettersIn(sg.Words)) { // else it missed some
				sg.Words, sg.Text = words, JoinWords(words)
				e.helped = true
				break
			}
		}
	}
	return nil
}

// lineLangs are the languages of the lines of segs, by the app's codes: the one chosen for the
// recording, else which of among (none: any) TinyLID hears in the line, for a short one also around it,
// and where that is not certain, what most of the others are in; "" if none is certain. The string is
// that language. What TinyLID is not certain of is no better than a guess: a German line badly heard is
// Norwegian to it, or Albanian.
func (e *Engine) lineLangs(ctx context.Context, segs []tseg, lines []int, pcm []float32, among []string) ([]string, string, error) {
	out := make([]string, len(lines))
	if len(e.Spoken) == 1 {
		for i := range out {
			out[i] = e.Spoken[0]
		}
		return out, e.Spoken[0], nil
	}
	lid, err := e.tinyLID(ctx)
	if err != nil || lid == nil {
		return out, "", ctx.Err()
	}
	var codes []string
	for _, l := range among {
		codes = append(codes, tinyasr.Code(l))
	}
	seconds := map[string]float64{}
	most := ""
	for k, i := range lines {
		if err := jobs.Hold(ctx); err != nil {
			return nil, "", err
		}
		sg := segs[i]
		code, p, ok := lid.Detect(audio.Slice(pcm, sg.Start, sg.End), codes...)
		if more := (langSeconds - (sg.End - sg.Start)) / 2; more > 0 && (!ok || p < tinySure) {
			code, p, ok = lid.Detect(audio.Slice(pcm, max(0, sg.Start-more), sg.End+more), codes...)
		}
		if !ok || p < tinySure {
			continue
		}
		out[k] = tinyasr.Lang(code)
		seconds[out[k]] += sg.End - sg.Start
		if seconds[out[k]] > seconds[most] {
			most = out[k]
		}
	}
	for k := range out {
		if out[k] == "" {
			out[k] = most
		}
	}
	return out, most, nil
}

// pack is TinyASR's model for lang, nil if it has none or it cannot be had.
func (e *Engine) pack(ctx context.Context, lang string) *tinyasr.Model {
	if _, ok := tinyasr.PackOf(lang); !ok {
		return nil
	}
	key := tinyKey(lang)
	if m, tried := e.packs[key]; tried {
		return m
	}
	if e.packs == nil {
		e.packs = map[string]*tinyasr.Model{}
	}
	e.packs[key] = nil
	if err := e.M.Ensure(ctx, e.say, tinyNeeds([]string{lang}, lang)...); err != nil {
		log.Println("TinyASR:", err)
		return nil
	}
	m, err := newTiny(e.M, key)
	if err != nil {
		log.Println("TinyASR:", err)
		return nil
	}
	e.packs[key] = m.(*tinyasr.Model)
	return e.packs[key]
}

// settle weighs the doubtful words of ws against what another model heard in the same line. The
// user's own words stay as they are.
func settle(ws, heard []model.Word, own []string) []model.Word {
	type at struct {
		key string
		i   int // index in the words
	}
	keys := func(ws []model.Word) (out []at) {
		for i, w := range ws {
			if k := lettersOf(w.W); k != "" {
				out = append(out, at{k, i})
			}
		}
		return out
	}
	a, b := keys(ws), keys(heard)
	var mine []string
	for _, w := range own {
		mine = append(mine, lettersOf(w))
	}
	out := slices.Clone(ws)
	type swap struct {
		from, to int // of ws
		words    []model.Word
	}
	var swaps []swap
	i, j := 0, 0
	same := commonOf(a, b, func(x, y at) bool { return x.key == y.key })
	for _, m := range append(same, [2]int{len(a), len(b)}) {
		if old, new := a[i:m[0]], b[j:m[1]]; len(old) > 0 && len(new) > 0 && len(new) <= doubtWords && max(len(old)-len(new), len(new)-len(old)) <= 1 {
			from, to := old[0].i, old[len(old)-1].i+1
			was, is, keep := "", "", !slices.ContainsFunc(ws[from:to], unsure)
			for _, k := range old {
				was += k.key
				keep = keep || slices.Contains(mine, k.key)
			}
			for _, k := range new {
				is += k.key
			}
			if !keep && !strings.ContainsFunc(was+is, unicode.IsDigit) && sameness(was, is) >= likeness {
				swaps = append(swaps, swap{from, to, instead(ws, from, to, heard[new[0].i:new[len(new)-1].i+1])})
			}
		}
		if m[0] < len(a) {
			if w := &out[a[m[0]].i]; unsure(*w) {
				w.P = settled
			}
		}
		i, j = m[0]+1, m[1]+1
	}
	for _, s := range slices.Backward(swaps) {
		out = slices.Replace(out, s.from, s.to, s.words...)
	}
	return out
}

// instead is heard as it is written in place of ws[from:to]: in the time and with the punctuation
// of those, and as unsure as the least sure of them.
func instead(ws []model.Word, from, to int, heard []model.Word) []model.Word {
	old := ws[from:to]
	first, last := old[0], old[len(old)-1]
	p, letters := 1.0, 0
	for _, w := range old {
		p = min(p, w.P)
	}
	for _, w := range heard {
		letters += utf8.RuneCountInString(w.W)
	}
	mark := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	out := make([]model.Word, len(heard))
	t := first.Start
	for i, w := range heard {
		d := (last.End - first.Start) * float64(utf8.RuneCountInString(w.W)) / float64(letters)
		out[i] = first // the speaker and what else is known of the place
		out[i].W, out[i].Start, out[i].End, out[i].P = w.W, round(t, 3), round(t+d, 3), p
		t += d
	}
	w := &out[0].W
	*w = strings.TrimLeftFunc(*w, mark)
	if r, n := utf8.DecodeRuneInString(*w); from == 0 || strings.ContainsAny(ws[from-1].W, ".?!") {
		*w = string(unicode.ToUpper(r)) + (*w)[n:]
	}
	*w = first.W[:len(first.W)-len(strings.TrimLeftFunc(first.W, mark))] + *w
	w = &out[len(out)-1].W
	after := last.W[len(strings.TrimRightFunc(last.W, mark)):]
	*w = strings.TrimRightFunc(*w, mark) + strings.TrimLeft(after, "'’") // an apostrophe belonged to the word
	return out
}

// sameness tells how much two words have in common: 1 the same letters, 0 none.
func sameness(a, b string) float64 {
	x, y := []rune(a), []rune(b)
	if len(x)+len(y) == 0 {
		return 1
	}
	n := len(commonOf(x, y, func(p, q rune) bool { return p == q }))
	return 2 * float64(n) / float64(len(x)+len(y))
}

// commonOf is the longest common subsequence of a and b, as pairs of indices.
func commonOf[T any](a, b []T, same func(x, y T) bool) [][2]int {
	n := make([][]int, len(a)+1) // the length of that of a[i:] and b[j:]
	for i := range n {
		n[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if same(a[i], b[j]) {
				n[i][j] = n[i+1][j+1] + 1
			} else {
				n[i][j] = max(n[i+1][j], n[i][j+1])
			}
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case same(a[i], b[j]):
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		case n[i+1][j] >= n[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}
