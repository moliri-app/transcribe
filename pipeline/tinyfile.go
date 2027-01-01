// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/sherpa"
	"github.com/moliri-app/transcribe/tinyasr"
)

// Whole recordings in the languages Parakeet does not know, or without German among those chosen:
// TinyASR, with Whisper turbo for the languages it has no model for and for speech it finds no words
// in. Measured with TestLongRecordings (docs/live-models.md).
//
// Given a long recording as it is, TinyASR loses speech: it cuts what goes on for 20 s, and seconds
// before the cut are gone. So the recording is cut here, at the speaker's pauses, and each piece is
// heard on its own, with silence around it (without a quiet start it misses the first words).
const (
	// seconds of a piece: it ends at a pause before that. Short, as what is missing in one is only
	// noticed by how little it has
	tinyPiece = 8
	// seconds of speech without a pause: it is cut before TinyASR would do so
	tinyLongest = 18
	// and at any pause of this length
	tinyApart = 1.5
	// silence heard before and after a piece
	tinyQuiet = 0.4
	// how much of the recording around a piece is heard with it, at most half the pause
	tinyMargin = 0.2
	// a piece with less than this share of the letters the others have in the time is heard again, as
	// words may be missing; one with less than the second was not heard
	tinySparse = 0.8
	tinyThin   = 0.4
	// how many times the letters a second hearing must have to take the place of the first
	tinyMore = 1.08
	// seconds of speech without a word that are heard again
	tinyGap = 0.8
	// and that Whisper turbo hears, if there is still no word; shorter ones are mostly breath
	tinyLoss = 1.2
)

// speechVAD is the VAD that tells speech in a recording: Silero v5, which comes with TinyASR and hears
// quiet speech that the older one of sherpa-onnx misses; that one where v5 cannot be had (a server).
func (e *Engine) speechVAD(ctx context.Context) (string, error) {
	if e.vad != "" {
		return e.vad, nil
	}
	err := e.M.Ensure(ctx, e.say, models.TinyVAD)
	if err == nil {
		e.vad, _, _ = e.M.Locate(models.TinyVAD)
		return e.vad, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	log.Println("quiet speech may be missed, as the newer VAD is not there:", err)
	if err := e.M.Ensure(ctx, e.say, "silero"); err != nil {
		return "", err
	}
	e.vad = e.M.SileroVAD()
	return e.vad, nil
}

// hearing says what counts as speech.
type hearing struct {
	sure     float32 // how certain the VAD must be, 0 to 1
	shortest float32 // seconds somebody must speak
	longest  float64 // seconds of speech without a pause, which is cut there
	// seconds of a stretch that is taken for a noise (a breath, a cough) if it stands alone, apart
	// seconds from all others, and is heard only in the recording as it is or only in the raised one:
	// speech at the usual level is the same in both
	alone, apart float64
}

// speechIn finds the speech in pcm. Now and then the VAD passes over some words in the one of pcm and
// loud (levelled) and not in the other, so what it finds in either is speech.
func (e *Engine) speechIn(ctx context.Context, pcm, loud []float32, h hearing) ([]iv, error) {
	vad, err := e.speechVAD(ctx)
	if err != nil {
		return nil, err
	}
	var found [2][][2]int // samples
	for i, x := range [][]float32{pcm, loud} {
		speech, err := sherpa.SegmentSpeech(sherpa.VADConfig{Model: vad, Threshold: h.sure, MinSilence: 0.3, MinSpeech: h.shortest, MaxSpeech: 60, Threads: 1}, x)
		if err != nil {
			return nil, err
		}
		for _, sp := range speech {
			found[i] = append(found[i], [2]int{sp.Start, min(len(pcm), sp.Start+len(sp.Samples))})
		}
	}
	var out []iv
	for _, f := range withoutNoises(found[0], found[1], h) {
		for _, sp := range splitLong(sherpa.Speech{Start: f[0], Samples: loud[f[0]:f[1]]}, h.longest) {
			a := float64(sp.Start) / audio.SR
			out = append(out, iv{a, a + float64(len(sp.Samples))/audio.SR})
		}
	}
	return out, nil
}

// withoutNoises are the stretches found in a or b, without those that are a noise (hearing.alone).
func withoutNoises(a, b [][2]int, h hearing) (out [][2]int) {
	all := united(slices.Concat(a, b))
	for i, f := range all {
		in := func(xs [][2]int) bool {
			return slices.ContainsFunc(xs, func(x [2]int) bool { return x[0] < f[1] && x[1] > f[0] })
		}
		apart := int(h.apart * audio.SR)
		alone := (i == 0 || f[0]-all[i-1][1] >= apart) && (i+1 == len(all) || all[i+1][0]-f[1] >= apart)
		if alone && f[1]-f[0] < int(h.alone*audio.SR) && !(in(a) && in(b)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// united puts stretches that overlap together, in their order.
func united(xs [][2]int) (out [][2]int) {
	slices.SortFunc(xs, func(a, b [2]int) int { return a[0] - b[0] })
	for _, x := range xs {
		if k := len(out) - 1; k >= 0 && x[0] <= out[k][1] {
			out[k][1] = max(out[k][1], x[1])
		} else {
			out = append(out, x)
		}
	}
	return out
}

// levelled is pcm with quiet stretches raised towards the level of speech (as gainControl does for a
// stream, but knowing what comes): by the loudest moment within three seconds.
func levelled(pcm []float32) []float32 {
	const frame, around = audio.SR / 10, 30
	level := make([]float64, (len(pcm)+frame-1)/frame)
	for i := range level {
		level[i] = rms(pcm[i*frame : min(len(pcm), (i+1)*frame)])
	}
	out := make([]float32, len(pcm))
	last := 1.0
	for i := range level {
		gain := 1.0
		if loud := slices.Max(level[max(0, i-around):min(len(level), i+around+1)]); loud > 1e-3 { // else silence
			gain = min(gainMax, max(1, 2*gainTarget/loud))
		}
		for j := i * frame; j < min(len(pcm), (i+1)*frame); j++ {
			g := last + (gain-last)*float64(j-i*frame)/frame
			out[j] = float32(max(-1, min(1, float64(pcm[j])*g)))
		}
		last = gain
	}
	return out
}

// piece is what TinyASR hears at once: speech with short pauses, in one language.
type piece struct {
	speech []iv
	lang   string
	words  []model.Word
}

func (p piece) a() float64 { return p.speech[0].a }
func (p piece) b() float64 { return p.speech[len(p.speech)-1].b }

// spoken is how much of it is speech, in seconds.
func (p piece) spoken() (s float64) {
	for _, sp := range p.speech {
		s += sp.b - sp.a
	}
	return s
}

// pieces groups speech, each stretch in its language, into what is heard at once: most seconds, without
// a pause of apart seconds.
func pieces(speech []iv, langs []string, most, apart float64) []piece {
	var out []piece
	for i, sp := range speech {
		if k := len(out) - 1; k >= 0 && out[k].lang == langs[i] && sp.b-out[k].a() <= most && sp.a-out[k].b() < apart {
			out[k].speech = append(out[k].speech, sp)
			continue
		}
		out = append(out, piece{speech: []iv{sp}, lang: langs[i]})
	}
	return out
}

// TranscribeTiny recognises a recording in langs with TinyASR, forced to the one language, or of
// several to the one heard in each stretch of speech. What it has no model for, and speech it finds no
// words in, goes to Whisper turbo.
func (e *Engine) TranscribeTiny(ctx context.Context, pcm []float32, langs []string) ([]tseg, error) {
	if !tinyKnows(langs) {
		return e.TranscribeWhisper(ctx, pcm, langs)
	}
	if err := e.M.Ensure(ctx, e.say, models.TinyVAD); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Println("TinyASR:", err) // a server without its models, say
		return e.TranscribeWhisper(ctx, pcm, langs)
	}
	loud := levelled(pcm)
	speech, err := e.speechIn(ctx, pcm, loud, hearing{sure: 0.35, shortest: 0.1, longest: tinyLongest})
	if err != nil {
		return nil, err
	}
	spoken, err := e.speechLangs(ctx, loud, speech, langs)
	if err != nil {
		return nil, err
	}
	ps := pieces(speech, spoken, tinyPiece, tinyApart)
	for i := range ps {
		if err := jobs.Hold(ctx); err != nil {
			return nil, err
		}
		if e.pack(ctx, ps[i].lang) == nil {
			ps[i].words, err = e.turboPiece(ctx, pcm, ps[i])
		} else {
			e.helped = true
			ps[i].words, err = e.hear(ctx, loud, ps, i)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := e.hearAgain(ctx, pcm, loud, ps); err != nil {
		return nil, err
	}
	return segments(ps, len(langs) > 1), ctx.Err()
}

// segments are the pieces something was heard in, with their languages where there is more than one.
func segments(ps []piece, several bool) []tseg {
	var segs []tseg
	for _, p := range ps {
		if len(p.words) == 0 {
			continue
		}
		sg := tseg{Segment: model.Segment{Start: round(min(p.a(), p.words[0].Start), 3), End: round(max(p.b(), p.words[len(p.words)-1].End), 3), Text: JoinWords(p.words), Words: p.words}}
		if several {
			sg.Lid = []byte(fmt.Sprintf(`[%q,0,0]`, p.lang))
		}
		segs = append(segs, sg)
	}
	return segs
}

// tinyKnows reports whether TinyASR has a model for one of langs.
func tinyKnows(langs []string) bool {
	return tinyasr.Supported() && slices.ContainsFunc(langs, func(l string) bool { _, ok := tinyasr.PackOf(l); return ok })
}

// speechLangs are the languages of the stretches of speech, each one of langs.
func (e *Engine) speechLangs(ctx context.Context, pcm []float32, speech []iv, langs []string) ([]string, error) {
	out := make([]string, len(speech))
	for i := range out {
		out[i] = langs[0]
	}
	if len(langs) == 1 {
		return out, nil
	}
	for i, sp := range speech {
		if err := jobs.Hold(ctx); err != nil {
			return nil, err
		}
		// a short one with what is around it, as far as it takes to tell a language
		pad := max(0.3, (langSeconds-(sp.b-sp.a))/2)
		if l := e.spokenLanguage(ctx, pcm, sp.a, sp.b, pad); slices.Contains(langs, l) {
			out[i] = l
		} else if i > 0 {
			out[i] = out[i-1]
		}
	}
	return out, nil
}

// hear gives what TinyASR hears in ps[i].
func (e *Engine) hear(ctx context.Context, pcm []float32, ps []piece, i int) ([]model.Word, error) {
	before, after := 0.0, float64(len(pcm))/audio.SR
	if i > 0 {
		before = ps[i-1].b()
	}
	if i+1 < len(ps) {
		after = ps[i+1].a()
	}
	return e.hearAlone(ctx, pcm, ps[i], before, after, tinyasr.BeamDefault)
}

// hearAlone gives what TinyASR hears in p; the speech before it ends at before, that after it begins
// at after.
func (e *Engine) hearAlone(ctx context.Context, pcm []float32, p piece, before, after float64, beam int) ([]model.Word, error) {
	mod := e.pack(ctx, p.lang)
	if mod == nil {
		return nil, ctx.Err()
	}
	a := p.a() - min(tinyMargin, max(0, p.a()-before)/2)
	b := p.b() + min(tinyMargin, max(0, after-p.b())/2)
	quiet := make([]float32, int(tinyQuiet*audio.SR))
	heard, err := mod.File(tinyasr.Code(p.lang), beam, e.Words, tinyFavor, slices.Concat(quiet, audio.Slice(pcm, a, b), quiet))
	if err != nil {
		return nil, err
	}
	for i := range heard {
		heard[i].Start = max(a, heard[i].Start+a-tinyQuiet)
		heard[i].End = min(b, max(heard[i].Start, heard[i].End+a-tinyQuiet))
	}
	heard = slices.DeleteFunc(heard, func(w tinyasr.Word) bool { return invented(w, p.b()) })
	ws := phrases(heard, p.speech)
	uncut(ws)
	return ws, ctx.Err()
}

// invented: a word nobody said, as the Japanese model likes to add in the silence after a sentence
// („そうです。“): it begins where the speech has ended, or nobody could say it in its time.
func invented(w tinyasr.Word, end float64) bool {
	const fastest = 25 // letters a second
	if w.Start >= end-0.05 {
		return true
	}
	return unspaced(w.Text) && float64(utf8.RuneCountInString(normWord(w.Text))) > fastest*(w.End-w.Start)
}

// hearAgain looks for speech without words. A piece with fewer letters than the others have in the
// time is heard again stretch by stretch, then with the simpler search, which finds words where the
// other gives up. Text without spaces has one time for a whole piece, so that a sentence missing in it
// does not show: there every piece is heard again. Then come the stretches between two words. What
// TinyASR still has no words for goes to Whisper turbo.
func (e *Engine) hearAgain(ctx context.Context, pcm, loud []float32, ps []piece) error {
	usual := map[string]float64{} // letters per second, by language
	for _, p := range ps {
		if usual[p.lang] == 0 {
			usual[p.lang] = usualPace(ps, p.lang)
		}
	}
	for i := range ps {
		if err := jobs.Hold(ctx); err != nil {
			return err
		}
		p := &ps[i]
		if e.pack(ctx, p.lang) == nil {
			continue
		}
		below := func(share float64) bool {
			return p.spoken() >= tinyGap && float64(lettersIn(p.words)) < max(1, share*usual[p.lang]*p.spoken())
		}
		if len(p.speech) > 1 && slices.ContainsFunc(p.words, func(w model.Word) bool { return unspaced(w.W) }) || below(tinySparse) {
			if err := e.hearStretches(ctx, loud, p, tinyasr.BeamDefault); err != nil {
				return err
			}
		}
		if below(tinySparse) {
			if err := e.hearStretches(ctx, loud, p, tinyasr.Greedy); err != nil {
				return err
			}
		}
		if below(tinyThin) {
			ws, err := e.turboGap(ctx, pcm, *p)
			if err != nil {
				return err
			}
			if lettersIn(ws) > 2*lettersIn(p.words) {
				p.words = ws
			}
		}
		if len(p.words) == 0 {
			continue
		}
		for _, g := range wordless(p.speech, p.words, tinyGap) {
			gap := piece{speech: []iv{g}, lang: p.lang}
			got, err := e.hearAlone(ctx, loud, gap, g.a-2*tinyMargin, g.b+2*tinyMargin, tinyasr.Greedy)
			if err == nil && len(got) == 0 {
				got, err = e.hearAlone(ctx, loud, gap, g.a-2*tinyMargin, g.b+2*tinyMargin, tinyasr.BeamDefault)
			}
			if err == nil && len(got) == 0 && g.b-g.a >= tinyLoss {
				got, err = e.turboGap(ctx, pcm, gap)
			}
			if err != nil {
				return err
			}
			p.words = between(p.words, got, g)
		}
	}
	return nil
}

// hearStretches has TinyASR hear each stretch of speech in p on its own, and takes that if it has more.
func (e *Engine) hearStretches(ctx context.Context, pcm []float32, p *piece, beam int) error {
	var ws []model.Word
	for k, sp := range p.speech {
		before, after := sp.a-2*tinyMargin, sp.b+2*tinyMargin
		if k > 0 {
			before = p.speech[k-1].b
		}
		if k+1 < len(p.speech) {
			after = p.speech[k+1].a
		}
		got, err := e.hearAlone(ctx, pcm, piece{speech: []iv{sp}, lang: p.lang}, before, after, beam)
		if err != nil {
			return err
		}
		ws = append(ws, got...)
	}
	if float64(lettersIn(ws)) > tinyMore*float64(lettersIn(p.words)) {
		p.words = ws
	}
	return nil
}

// usualPace is how many letters the pieces in lang have per second of speech, in the middle one.
func usualPace(ps []piece, lang string) float64 {
	var pace []float64
	for _, p := range ps {
		if s := p.spoken(); p.lang == lang && s >= 2 && len(p.words) > 0 {
			pace = append(pace, float64(lettersIn(p.words))/s)
		}
	}
	if len(pace) == 0 {
		return 0
	}
	slices.Sort(pace)
	return pace[len(pace)/2]
}

func lettersIn(ws []model.Word) (n int) {
	for _, w := range ws {
		n += utf8.RuneCountInString(normWord(w.W))
	}
	return n
}

// wordless are the stretches of speech of at least `least` seconds that no word covers.
func wordless(speech []iv, ws []model.Word, least float64) []iv {
	const near = 0.15 // a word's times are not exact
	var out []iv
	for _, sp := range speech {
		t := sp.a
		take := func(to float64) {
			if to-t >= least {
				out = append(out, iv{t, to})
			}
		}
		for _, w := range ws {
			if w.End+near <= t || w.Start-near >= sp.b {
				continue
			}
			take(w.Start - near)
			t = max(t, w.End+near)
		}
		take(sp.b)
	}
	return out
}

// between puts the words heard in the gap g among ws, without those said beside it already.
func between(ws, got []model.Word, g iv) []model.Word {
	at := 0
	for at < len(ws) && ws[at].Start < g.a {
		at++
	}
	if at > 0 && len(got) > 0 && normWord(got[0].W) == normWord(ws[at-1].W) {
		got = got[1:]
	}
	if at < len(ws) && len(got) > 0 && normWord(got[len(got)-1].W) == normWord(ws[at].W) {
		got = got[:len(got)-1]
	}
	return slices.Insert(slices.Clone(ws), at, got...)
}

// turboGap has Whisper turbo hear speech TinyASR has no words for. Without its model (no internet)
// the gap stays open.
func (e *Engine) turboGap(ctx context.Context, pcm []float32, p piece) ([]model.Word, error) {
	if e.unfilled {
		return nil, nil
	}
	if err := e.M.Ensure(ctx, e.say, "whisper-turbo"); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Println("gaps in the transcript stay open:", err)
		e.unfilled = true
		return nil, nil
	}
	ws, err := e.turboPiece(ctx, pcm, p)
	if err != nil || len(ws) == 0 || isRepeatNoise(ws, strings.ToLower(JoinWords(ws))) {
		return nil, err
	}
	for i := range ws {
		ws[i].P = min(ws[i].P, unsureP-0.1) // to be checked
	}
	e.turboed = true
	return ws, nil
}

func (e *Engine) turboPiece(ctx context.Context, pcm []float32, p piece) ([]model.Word, error) {
	return e.whisperSnippet(ctx, pcm, p.a(), p.b(), p.lang)
}

// phrases are ws as words of a transcript. Chinese and Japanese are written without spaces, and
// TinyASR gives Japanese a time for all it heard at once: there a word is what is said between two
// pauses, or up to the end of a sentence. Its times come from the pauses in speech, and where there is
// none, from how much of the text comes before.
func phrases(ws []tinyasr.Word, speech []iv) []model.Word {
	var out []model.Word
	for i := 0; i < len(ws); {
		j := i + 1
		for j < len(ws) && ws[j].Join {
			j++
		}
		if j == i+1 && !unspaced(ws[i].Text) {
			out = append(out, model.Word{W: ws[i].Text, Start: round(ws[i].Start, 3), End: round(ws[i].End, 3), P: 1})
		} else {
			out = append(out, split(ws[i:j], speech)...)
		}
		i = j
	}
	return out
}

// unspaced: text is in a script written without spaces, and long enough to be more than a word.
func unspaced(text string) bool {
	n := 0
	for _, r := range text {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar) {
			n++
		}
	}
	return n > 3
}

// split cuts ws, a text without spaces, into phrases.
func split(ws []tinyasr.Word, speech []iv) []model.Word {
	type char struct {
		r    rune
		t, u float64 // where it is said, by its share of the word's time that is speech
	}
	var cs []char
	for _, w := range ws {
		text := []rune(w.Text)
		at := voicedClock(speech, w.Start, w.End)
		n := 0
		for _, r := range text {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				n++
			}
		}
		k := 0
		for _, r := range text {
			c := char{r: r, t: at(float64(k) / float64(max(1, n)))}
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				k++
			}
			c.u = at(float64(k) / float64(max(1, n)))
			cs = append(cs, c)
		}
	}
	const (
		end     = "。！？!?."
		comma   = "、，,"
		closing = "」』）)”\""
		reach   = 0.8 // seconds a pause may lie from where the text says a comma or an end is
	)
	var out []model.Word
	from, start := 0, cs[0].t
	add := func(to int, stop, next float64) {
		var b strings.Builder
		for _, c := range cs[from:to] {
			b.WriteRune(c.r)
		}
		if text := strings.TrimSpace(b.String()); text != "" {
			out = append(out, model.Word{W: text, Start: round(start, 3), End: round(max(start, stop), 3), P: 1})
		}
		from, start = to, max(start, next)
	}
	for i := 0; i+1 < len(cs); i++ {
		isEnd := strings.ContainsRune(end, cs[i].r)
		if !isEnd && !strings.ContainsRune(comma, cs[i].r) || i > 0 && unicode.IsDigit(cs[i-1].r) && unicode.IsDigit(cs[i+1].r) {
			continue
		}
		for i+1 < len(cs) && strings.ContainsRune(end+closing, cs[i+1].r) {
			i++
		}
		if i+1 == len(cs) {
			break
		}
		// the nearest pause
		pause, dist := iv{}, reach
		for k := 1; k < len(speech); k++ {
			p := iv{speech[k-1].b, speech[k].a}
			if d := max(p.a-cs[i].u, cs[i].u-p.b, 0); d < dist && p.a > start {
				pause, dist = p, d
			}
		}
		switch {
		case dist < reach:
			add(i+1, pause.a, pause.b)
		case isEnd:
			add(i+1, cs[i].u, cs[i+1].t)
		}
	}
	add(len(cs), ws[len(ws)-1].End, 0)
	return out
}

// voicedClock maps a share (0 to 1) of the speech between a and b to its time.
func voicedClock(speech []iv, a, b float64) func(float64) float64 {
	var in []iv
	var total float64
	for _, sp := range speech {
		if x := (iv{max(a, sp.a), min(b, sp.b)}); x.b > x.a {
			in = append(in, x)
			total += x.b - x.a
		}
	}
	return func(share float64) float64 {
		if total == 0 {
			return a + share*(b-a)
		}
		left := share * total
		for _, x := range in {
			if left <= x.b-x.a+1e-9 {
				return math.Min(b, x.a+left)
			}
			left -= x.b - x.a
		}
		return in[len(in)-1].b
	}
}
