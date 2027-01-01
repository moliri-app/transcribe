// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/sherpa"
	"github.com/moliri-app/transcribe/tinyasr"
)

// hallucinated is how many characters a text has at most that is one of the hallucinations.
const hallucinated = 80

var (
	enWords = map[string]bool{}
	// hallucinations Whisper produces on silence/music
	hallucinations = []string{"untertitel", "amara.org", "vielen dank", "copyright", "swr 20", "zdf",
		"اشتركوا في القناة", "نانسي قنقر", "дякую за перегляд", "thanks for watching"}
	fillHalluc = []string{"wdr", "ard text", "ard-text", "mediagroup", "im auftrag", "funk.net", "musik",
		"abonnier", "bis zum nächsten mal", "danke fürs zuschauen"}
	// what Whisper writes for a noise: *cough*, [laughter]
	soundNote       = regexp.MustCompile(`\*\p{L}[\p{L} ]*\*|\[\p{L}[\p{L} ]*\]`)
	subtitleCredits = []string{"titrage", "sous-titre", "st' 501", "subtitles by", "untertitel"}
)

func init() {
	for _, w := range strings.Fields("the and you is it that to of this what we they are have with not but for my me " +
		"your he she his her them there been would could should about just very i") {
		enWords[w] = true
	}
}

func englishRatio(text string) float64 {
	toks := strings.Fields(text)
	n, hit := 0, 0
	for _, t := range toks {
		t = strings.ToLower(strings.Trim(t, ".,!?;:\"'"))
		if t == "" {
			continue
		}
		n++
		if enWords[t] {
			hit++
		}
	}
	return float64(hit) / float64(max(1, n))
}

func normWord(w string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(w) {
		if hasAlnum(string(r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// tseg is a transcript segment plus internal markers.
type tseg struct {
	model.Segment
	fallback bool
	// first are the words as Parakeet wrote them, where secondOpinion weighed them
	first []model.Word
}

// parakeet are the words of the line as Parakeet wrote them.
func (sg tseg) parakeet() []model.Word {
	if sg.first != nil {
		return sg.first
	}
	return sg.Words
}

// langTeller is TinyLID (tinyasr.LangID), or what stands in for it in tests.
type langTeller interface {
	Detect(pcm []float32, candidates ...string) (lang string, p float64, ok bool)
	Knows(lang string) bool
	Close()
}

// Engine lazily loads the sherpa models.
type Engine struct {
	M       models.Set
	Threads int
	Status  func(string)
	// Langs, when two or more, are the languages spoken in the recording: language identification
	// chooses only among them, so a passage is not taken for a third language.
	Langs []string
	// Spoken are the languages chosen for the recording, one or more; none: whatever is spoken.
	Spoken []string
	// Words are the user's own words, which Parakeet favours (hotwords in voice.go).
	Words []string
	// GermanWithoutTiny is the Runner's.
	GermanWithoutTiny bool

	mu     sync.Mutex
	rec     map[string]*sherpa.Recognizer
	tiny    langTeller           // tells the language of passages
	noTiny  bool                      // it cannot here: lid does
	packs   map[string]*tinyasr.Model // TinyASR's models; nil for one that cannot be had
	lid     *sherpa.LangID
	missing map[string]bool
	vad     string // the file of the VAD for recordings (speechVAD), once it is known

	// unfilled: gaps were left open, as Whisper turbo is not there and could not be downloaded
	unfilled bool
	helped   bool // TinyASR heard the recording (TranscribeTiny) or its doubtful lines (secondOpinion)
	turboed  bool // Whisper turbo heard what TinyASR had no words for (TranscribeTiny)
	// whisperLID: Whisper tells the language of passages even where TinyLID could
	whisperLID bool
	mostly     string // mainLang, "" before it was asked for, "?" if nothing tells it
}

func NewEngine(m models.Set, threads int, status func(string)) *Engine {
	return &Engine{M: m, Threads: threads, Status: status, rec: map[string]*sherpa.Recognizer{}}
}

func (e *Engine) Close() {
	for _, r := range e.rec {
		r.Close()
	}
	if e.tiny != nil {
		e.tiny.Close()
	}
	for _, m := range e.packs {
		if m != nil {
			m.Close()
		}
	}
	if e.lid != nil {
		e.lid.Close()
	}
}

func (e *Engine) say(s string) {
	if e.Status != nil {
		e.Status(s)
	}
}

// recognizer gives the recognizer of key, loading it the first time. There is one per key: Whisper
// turbo serves every language, set per decode (sherpa.Recognizer.DecodeIn), as a copy of it per
// language would take another 1.6 GB each.
func (e *Engine) recognizer(ctx context.Context, key string) (*sherpa.Recognizer, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r := e.rec[key]; r != nil {
		return r, nil
	}
	var cfg sherpa.RecognizerConfig
	switch key {
	case "parakeet":
		if err := e.M.Ensure(ctx, e.say, "parakeet"); err != nil {
			return nil, err
		}
		t := e.M.Parakeet()
		cfg = sherpa.RecognizerConfig{Kind: "transducer", Encoder: t.Encoder, Decoder: t.Decoder, Joiner: t.Joiner, Tokens: t.Tokens,
			Hotwords: hotwords(e.Words), HotwordsScore: hotwordScore}
	case "german":
		if err := e.M.Ensure(ctx, e.say, "german"); err != nil {
			return nil, err
		}
		t := e.M.GermanFastConformer()
		cfg = sherpa.RecognizerConfig{Kind: "transducer", Encoder: t.Encoder, Decoder: t.Decoder, Joiner: t.Joiner, Tokens: t.Tokens}
	case "turbo":
		if err := e.M.Ensure(ctx, e.say, "whisper-turbo"); err != nil {
			return nil, err
		}
		w := e.M.Whisper("turbo")
		cfg = sherpa.RecognizerConfig{Kind: "whisper", Encoder: w.Encoder, Decoder: w.Decoder, Tokens: w.Tokens, UseGPU: true}
	default:
		return nil, fmt.Errorf("unknown recognizer %q", key)
	}
	cfg.Threads = e.Threads
	if os.Getenv("TRANSCRIBE_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "load recognizer %s\n", key)
	}
	r, err := sherpa.NewRecognizer(cfg)
	if err != nil {
		return nil, err
	}
	e.rec[key] = r
	return r, nil
}

// tinyLID is TinyLID, which tells the language of a recording's passages; nil where it cannot: there
// is no library for this system, or it does not know one of the languages given (Langs).
func (e *Engine) tinyLID(ctx context.Context) (langTeller, error) {
	if e.tiny != nil || e.noTiny {
		return e.tiny, nil
	}
	e.noTiny = true
	if !tinyasr.Supported() {
		return nil, nil
	}
	if err := e.M.Ensure(ctx, e.say, models.TinyLID, models.TinyVAD); err != nil {
		return nil, err
	}
	l, err := newTiny(e.M, models.TinyLID)
	if err != nil {
		return nil, err
	}
	lid := l.(*tinyasr.LangID)
	if slices.ContainsFunc(e.Langs, func(lang string) bool { return !lid.Knows(lang) }) {
		lid.Close()
		return nil, nil
	}
	e.tiny, e.noTiny = lid, false
	return lid, nil
}

// langID is Whisper's identification, for the languages TinyLID does not know.
func (e *Engine) langID(ctx context.Context) (*sherpa.LangID, error) {
	if e.lid != nil {
		return e.lid, nil
	}
	if err := e.M.Ensure(ctx, e.say, "whisper-base"); err != nil {
		return nil, err
	}
	w := e.M.Whisper("base")
	enc := w.Encoder
	if len(e.Langs) > 1 {
		// languages Whisper does not know leave nothing to restrict: then it chooses among all
		if r, err := e.M.LangIDEncoder(e.Langs); err == nil {
			enc = r
		} else if os.Getenv("TRANSCRIBE_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "language id among %v: %v\n", e.Langs, err)
		}
	}
	l, err := sherpa.NewLangID(enc, w.Decoder, e.Threads)
	if err != nil {
		return nil, err
	}
	e.lid = l
	return l, nil
}

// spokenLanguage detects the language of pcm[a-pad : b+pad]; "?" if that is too short, or nobody
// speaks in it.
func (e *Engine) spokenLanguage(ctx context.Context, pcm []float32, a, b, pad float64) string {
	x := audio.Slice(pcm, math.Max(0, a-pad), b+pad)
	if len(x) < audio.SR/2 {
		return "?"
	}
	if tiny, err := e.tinyLID(ctx); err == nil && tiny != nil && !e.whisperLID {
		var codes []string
		for _, l := range e.Langs {
			codes = append(codes, tinyasr.Code(l))
		}
		code, _, ok := tiny.Detect(x, codes...)
		if !ok {
			return "?"
		}
		return tinyasr.Lang(code)
	}
	l, err := e.langID(ctx)
	if err != nil {
		return "?"
	}
	if lang := l.Detect(x); lang != "" {
		return lang
	}
	return "?"
}

// parakeetLangs are the languages Parakeet recognises.
const parakeetLangs = "bg hr cs da nl en et fi fr de el hu it lv lt mt pl pt ro sk sl es sv ru uk"

// parakeetPoor is the one of them it cannot write: its vocabulary has no final ς, and it makes
// several times TinyASR's errors in the other words too.
const parakeetPoor = "el"

// foreign is the language of a recording that Parakeet does not know, which it would turn into words
// nobody said, or cannot write (parakeetPoor); "" where it can, or where it is not certain: every one of
// up to three passages spread over the recording must be in that language beyond doubt.
func (e *Engine) foreign(ctx context.Context, pcm []float32) string {
	tiny, err := e.tinyLID(ctx)
	if err != nil || tiny == nil {
		return ""
	}
	const window = 30 * audio.SR
	found := ""
	for _, at := range []float64{0.1, 0.45, 0.8} {
		a := int(at * float64(len(pcm)))
		if len(pcm) <= window {
			a = 0
		}
		code, p, ok := tiny.Detect(pcm[a:min(len(pcm), a+window)])
		if !ok {
			continue // nobody speaks there
		}
		l := tinyasr.Lang(code)
		if p < tinySure || found != "" && l != found || l != parakeetPoor && slices.Contains(strings.Fields(parakeetLangs), l) {
			return ""
		}
		found = l
		if len(pcm) <= window {
			break
		}
	}
	return found
}

// TextOptions mirrors the engine option set used by the Python pipeline (defbr5 [+ fill6]).
type TextOptions struct {
	Speakers []SpeakerSeg // nil: no speaker cuts (VAD chunks only)
	Fill     bool
	Lang     string
}

// fileTune is how the text step decodes a whole recording: as live transcription does, with the
// seconds before each line as context, quiet input raised, from where the line before ended
// (TestFileBench). Doubtful lines are left to deFallback, which knows the language too.
var fileTune = liveTune

// Transcribe runs Parakeet over the recording as the live stream does, splits its lines at the
// speaker turns and applies the post-processing.
func (e *Engine) Transcribe(ctx context.Context, pcm []float32, o TextOptions) ([]tseg, error) {
	return e.transcribe(ctx, pcm, o, fileTune, false)
}

// transcribe is Transcribe with the stream tuned as tune; with flush the stream ends its line at
// each speaker turn rather than having it split afterwards.
func (e *Engine) transcribe(ctx context.Context, pcm []float32, o TextOptions, tune liveTuning, flush bool) ([]tseg, error) {
	dur := float64(len(pcm)) / audio.SR
	var cuts []float64
	if o.Speakers != nil {
		chunks := speakerCuts(o.Speakers, dur, 4.0, pcm, 1.5)
		for _, c := range chunks[:len(chunks)-1] {
			cuts = append(cuts, c[1])
		}
	}
	rec, err := e.recognizer(ctx, "parakeet")
	if err != nil {
		return nil, err
	}
	if err := e.M.Ensure(ctx, e.say, "silero"); err != nil {
		return nil, err
	}
	var segs []tseg
	if flush {
		segs, err = decodeStream(ctx, rec, nil, e.M.SileroVAD(), tune, voice{}, pcm, cuts)
	} else {
		segs, err = decodeStream(ctx, rec, nil, e.M.SileroVAD(), tune, voice{}, pcm, nil)
		segs = splitSegments(segs, cuts)
	}
	if err != nil {
		return nil, err
	}
	if os.Getenv("TRANSCRIBE_DEBUG") != "" {
		for _, sg := range segs {
			fmt.Fprintf(os.Stderr, "seg %.1f-%.1f: %q\n", sg.Start, sg.End, sg.Text)
		}
	}
	// TinyASR first: it is much better than the German model, which gets what is still doubtful then
	if segs, err = e.secondOpinion(ctx, segs, pcm); err != nil {
		return nil, err
	}
	segs, err = e.deFallback(ctx, segs, pcm, o.Lang)
	if err != nil {
		return nil, err
	}
	if o.Fill {
		segs, err = e.fillGaps(ctx, segs, pcm, o)
		if err != nil {
			return nil, err
		}
	}
	return segs, nil
}

// splitSegments splits segments at the cuts (seconds, in order), each word going with its start.
func splitSegments(segs []tseg, cuts []float64) []tseg {
	var out []tseg
	for _, sg := range segs {
		i := sort.SearchFloat64s(cuts, sg.Start)
		for len(sg.Words) > 0 && i < len(cuts) && cuts[i] < sg.End {
			k := 0
			for k < len(sg.Words) && sg.Words[k].Start < cuts[i] {
				k++
			}
			if k > 0 && k < len(sg.Words) {
				head := sg
				head.End, head.Words = cuts[i], sg.Words[:k]
				head.Text = JoinWords(head.Words)
				out = append(out, head)
				sg.Start, sg.Words = cuts[i], sg.Words[k:]
				sg.Text = JoinWords(sg.Words)
			}
			i++
		}
		out = append(out, sg)
	}
	return out
}

func meanP(ws []model.Word) (float64, bool) {
	if len(ws) == 0 {
		return 1, false
	}
	var s float64
	for _, w := range ws {
		s += w.P
	}
	return s / float64(len(ws)), true
}

// deFallback redoes suspicious segments with the German FastConformer (rule en+conf, language ID,
// only when more confident than the original, number words as digits).
func (e *Engine) deFallback(ctx context.Context, segs []tseg, pcm []float32, lang string) ([]tseg, error) {
	var lines []int
	for i, sg := range segs {
		if suspicious(sg) {
			lines = append(lines, i)
		}
	}
	langs, err := e.suspectLangs(ctx, segs, lines, pcm)
	if err != nil {
		return nil, err
	}
	var out []tseg
	for i, sg := range segs {
		if err := jobs.Hold(ctx); err != nil {
			return nil, err
		}
		l, check := langs[i]
		if check && l.lang != "" && l.lang != lang {
			check = false
			sg.Lid = []byte(fmt.Sprintf(`[%q,0,0]`, l.lang))
		}
		if check {
			de, err := e.recognizer(ctx, "german")
			if err != nil {
				return nil, err
			}
			res := de.Decode(audio.Slice(pcm, sg.Start, sg.End))
			words, drop := germanCheck(JoinWords(sg.parakeet()), sg.parakeet(), tokensToWords(res.Tokens, sg.Start, sg.End), l.sure)
			if drop {
				continue // noise the main model turned into a word
			}
			if words != nil {
				sg.Words, sg.Text, sg.fallback = words, JoinWords(words), true
			}
		}
		out = append(out, sg)
	}
	return out, nil
}

// suspicious: the line looks like one Parakeet misheard, or wrote in English though it was not. Its own
// confidence tells, not what the second opinion made of it: some words TinyASR heard too say nothing for
// the others („but I find keine gründlich. Ich gucke in jedem Winkel.“).
func suspicious(sg tseg) bool {
	ws := sg.parakeet()
	text := JoinWords(ws)
	n := len(strings.Fields(text))
	conf, _ := meanP(ws)
	return (n >= 3 && (englishRatio(text) > 0.15 || conf < 0.7)) || (n < 3 && conf < 0.4)
}

// suspectLang is the language of a suspicious line, "" where nothing tells it; sure: the line itself
// told it, not the rest of the recording.
type suspectLang struct {
	lang string
	sure bool
}

// suspectLangs are the languages of the suspicious lines of segs, by index. A line TinyLID is not
// certain of is taken for what most of the others are in, or the recording is as a whole: its guess at a
// German line Parakeet wrote in half English kept the German model from it.
func (e *Engine) suspectLangs(ctx context.Context, segs []tseg, lines []int, pcm []float32) (map[int]suspectLang, error) {
	e.mostly = ""
	out := make(map[int]suspectLang, len(lines))
	if len(lines) == 0 {
		return out, nil
	}
	lid, err := e.tinyLID(ctx)
	if err != nil || lid == nil || e.whisperLID {
		for _, i := range lines {
			if err := jobs.Hold(ctx); err != nil {
				return nil, err
			}
			l := e.spokenLanguage(ctx, pcm, segs[i].Start, segs[i].End, 1.0)
			out[i] = suspectLang{strings.TrimPrefix(l, "?"), true}
		}
		return out, nil
	}
	langs, most, err := e.lineLangs(ctx, segs, lines, pcm, e.Langs)
	if err != nil {
		return nil, err
	}
	e.mostly = most
	for k, i := range lines {
		if out[i] = (suspectLang{langs[k], true}); langs[k] == "" {
			out[i] = suspectLang{e.mainLang(ctx, pcm), false}
		}
	}
	return out, nil
}

// mainLang is the language most of the recording is in, as its suspicious lines or its beginning tell;
// "" if they do not.
func (e *Engine) mainLang(ctx context.Context, pcm []float32) string {
	if e.mostly == "" {
		e.mostly = "?"
		if l, sure := e.tellLang(ctx, audio.Slice(pcm, 0, 120)); sure {
			e.mostly = l
		}
	}
	return strings.TrimPrefix(e.mostly, "?")
}

// tellLang is which of the languages given (Langs; none: any) TinyLID hears in pcm, and whether it is
// certain of it.
func (e *Engine) tellLang(ctx context.Context, pcm []float32) (lang string, sure bool) {
	lid, err := e.tinyLID(ctx)
	if err != nil || lid == nil {
		return "", false
	}
	var codes []string
	for _, l := range e.Langs {
		codes = append(codes, tinyasr.Code(l))
	}
	code, p, ok := lid.Detect(pcm, codes...)
	return tinyasr.Lang(code), ok && p >= tinySure
}

// germanCheck weighs what the German model heard (de) in a suspicious segment against the words
// of the main model: de's words (numbers as digits) when it is surer and heard about as many, drop
// when it heard nothing in a short one, else nil to keep the segment as it is. In a line certain to be
// German (sure) that Parakeet wrote in English it need not be surer; else it may be English.
func germanCheck(text string, words, de []model.Word, sure bool) (out []model.Word, drop bool) {
	n := len(strings.Fields(text))
	conf, _ := meanP(words)
	rejected := false
	if len(de) > 0 && (!sure || englishRatio(text) <= 0.15) {
		if pNew, _ := meanP(de); pNew <= conf {
			de, rejected = nil, true
		}
	}
	switch {
	case len(de) > 0 && float64(len(de)) >= 0.6*float64(n):
		for i := range de {
			de[i].W = toDigits(de[i].W)
		}
		return de, false
	case len(de) == 0 && n < 3 && !rejected:
		return nil, true
	}
	return nil, false
}

// gapLang is the language spoken in the gap g and around it, or what most of the recording is in where
// TinyLID is not certain; "" if nothing tells it.
func (e *Engine) gapLang(ctx context.Context, pcm []float32, g iv) string {
	const pad = 3.0
	if lid, err := e.tinyLID(ctx); err != nil || lid == nil || e.whisperLID {
		return strings.TrimPrefix(e.spokenLanguage(ctx, pcm, g.a, g.b, pad), "?")
	}
	if l, sure := e.tellLang(ctx, audio.Slice(pcm, max(0, g.a-pad), g.b+pad)); sure {
		return l
	}
	return e.mainLang(ctx, pcm)
}

// whisperSnippet transcribes pcm[a:b] with Whisper turbo forced to lang. sherpa's Whisper gives no
// word times or confidences, so words are spread over the detected speech by length (p fixed).
func (e *Engine) whisperSnippet(ctx context.Context, pcm []float32, a, b float64, lang string) ([]model.Word, error) {
	r, err := e.recognizer(ctx, "turbo")
	if err != nil {
		return nil, err
	}
	const pad = 0.5
	x := audio.Slice(pcm, a, math.Min(b, a+28))
	piece := make([]float32, 0, len(x)+2*int(pad*audio.SR))
	piece = append(piece, make([]float32, int(pad*audio.SR))...)
	piece = append(piece, x...)
	piece = append(piece, make([]float32, int(pad*audio.SR))...)
	var speech []sherpa.Speech // in x
	if vad, err := e.speechVAD(ctx); err == nil {
		speech, _ = sherpa.SegmentSpeech(sherpa.VADConfig{Model: vad, Threshold: 0.5, MinSilence: 0.3, MinSpeech: 0.1, MaxSpeech: 30, Threads: 1}, x)
	}
	res := r.DecodeIn(lang, piece)
	if res.Cut && len(x) > 5*audio.SR {
		// more was said than sherpa-onnx lets Whisper write at once: in two parts
		cut := middlePause(x, speech)
		var words []model.Word
		for _, h := range []iv{{a, a + cut}, {a + cut, a + float64(len(x))/audio.SR}} {
			ws, err := e.whisperSnippet(ctx, pcm, h.a, h.b, lang)
			if err != nil {
				return nil, err
			}
			words = append(words, ws...)
		}
		return words, nil
	}
	text := strings.TrimSpace(soundNote.ReplaceAllString(res.Text, " "))
	low := strings.ToLower(text)
	for _, h := range hallucinations {
		// in a longer text it is something somebody said
		if strings.Contains(low, h) && utf8.RuneCountInString(text) <= hallucinated {
			return nil, nil
		}
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil, nil
	}
	heard := []iv{{a, math.Min(b, a+28)}}
	if len(speech) > 0 {
		heard = heard[:0]
		for _, sp := range speech {
			t := a + float64(sp.Start)/audio.SR
			heard = append(heard, iv{t, t + float64(len(sp.Samples))/audio.SR})
		}
	}
	return spread(fields, heard), nil
}

// spread gives words, heard in speech, their times by their length: none of them lies in a pause.
func spread(words []string, speech []iv) []model.Word {
	total := 0
	for _, w := range words {
		total += utf8.RuneCountInString(w) + 1
	}
	at := voicedClock(speech, speech[0].a, speech[len(speech)-1].b)
	out := make([]model.Word, 0, len(words))
	n := 0
	for _, w := range words {
		k := utf8.RuneCountInString(w) + 1
		share := func(x float64) float64 { return at((float64(n) + x*float64(k)) / float64(total)) }
		from, mid, to := share(0), share(0.5), share(1)
		// one that would go on over a pause is said on the side its middle is on
		for _, sp := range speech {
			if sp.a <= mid && mid <= sp.b {
				from, to = math.Max(from, sp.a), math.Min(to, sp.b)
			}
		}
		out = append(out, model.Word{W: w, Start: round(from, 3), End: round(to, 3), P: 0.8})
		n += k
	}
	return out
}

// middlePause is where to cut x in two: in the longest pause of the middle half, as Whisper passes
// over the few words between a long pause and the end of what it is given; without one, at a quiet
// point near the middle.
func middlePause(x []float32, speech []sherpa.Speech) float64 {
	cut, longest := -1, 0
	for i := 1; i < len(speech); i++ {
		from, to := speech[i-1].Start+len(speech[i-1].Samples), speech[i].Start
		if mid := (from + to) / 2; to-from > longest && mid >= len(x)/4 && mid <= len(x)*3/4 {
			cut, longest = mid, to-from
		}
	}
	if cut < 0 {
		return SnapToPause(x, float64(len(x))/audio.SR/2, 2)
	}
	return float64(cut) / audio.SR
}

type iv struct{ a, b float64 }

// fillGaps transcribes speech the engine has no words for (fill6: edge trimming, language ID, loose repeat filter).
func (e *Engine) fillGaps(ctx context.Context, segs []tseg, pcm []float32, o TextOptions) ([]tseg, error) {
	dur := float64(len(pcm)) / audio.SR
	turns := speakerTurns(o.Speakers, dur)
	var words []model.Word
	for _, sg := range segs {
		words = append(words, sg.Words...)
	}
	sort.SliceStable(words, func(i, j int) bool { return words[i].Start < words[j].Start })
	var covered []iv
	for _, w := range words {
		covered = append(covered, iv{w.Start - 0.15, w.End + 0.15})
	}
	for _, sg := range segs {
		if sg.fallback {
			covered = append(covered, iv{sg.Start, sg.End})
		}
	}
	sort.Slice(covered, func(i, j int) bool { return covered[i].a < covered[j].a })

	var lv []float64
	for i := 0; i < len(words); i += 5 {
		if words[i].End > words[i].Start {
			lv = append(lv, rms(audio.Slice(pcm, words[i].Start, words[i].End)))
		}
	}
	ref := 0.05
	if len(lv) > 0 {
		sort.Float64s(lv)
		ref = lv[len(lv)/2]
		if len(lv)%2 == 0 {
			ref = (lv[len(lv)/2-1] + lv[len(lv)/2]) / 2
		}
	}
	var gaps []iv
	for _, tr := range turns {
		t := tr[0]
		for _, c := range covered {
			if c.b <= t || c.a >= tr[1] {
				continue
			}
			if c.a-t >= 0.4 {
				gaps = append(gaps, iv{t, c.a})
			}
			t = math.Max(t, c.b)
		}
		if tr[1]-t >= 0.4 {
			gaps = append(gaps, iv{t, tr[1]})
		}
	}
	added := []tseg{}
	for _, g := range gaps {
		if err := jobs.Hold(ctx); err != nil {
			return nil, err
		}
		if speechActivity(pcm, g.a, g.b, ref) < 0.25 {
			continue
		}
		// Without the model (no internet) the gaps stay open: the rest is no worse for it, and
		// losing the whole transcript over half a second would be.
		if err := e.M.Ensure(ctx, e.say, "whisper-turbo"); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			log.Println("gaps in the transcript stay open:", err)
			e.unfilled = true
			return segs, nil
		}
		lang := o.Lang
		if l := e.gapLang(ctx, pcm, g); l != "" {
			lang = l
		}
		ws, err := e.whisperSnippet(ctx, pcm, g.a, g.b, lang)
		if err != nil {
			return nil, err
		}
		var before, after []string
		for _, w := range words {
			if w.End >= g.a-3 && w.End <= g.a+0.3 {
				before = append(before, normWord(w.W))
			}
			if w.Start >= g.b-0.3 && w.Start <= g.b+3 {
				after = append(after, normWord(w.W))
			}
		}
		if len(before) > 4 {
			before = before[len(before)-4:]
		}
		if len(after) > 4 {
			after = after[:4]
		}
		for len(ws) > 0 && contains(before, normWord(ws[0].W)) {
			ws = ws[1:]
		}
		for len(ws) > 0 && contains(after, normWord(ws[len(ws)-1].W)) {
			ws = ws[:len(ws)-1]
		}
		joined := strings.ToLower(JoinWords(ws))
		for _, h := range fillHalluc {
			if strings.Contains(joined, h) {
				ws = nil
				break
			}
		}
		if len(ws) < 2 {
			ws = nil
		}
		if len(ws) > 0 && isRepeatNoise(ws, joined) {
			ws = nil
		}
		if len(ws) == 0 {
			continue
		}
		for i := range ws {
			ws[i].Fill = true
		}
		added = append(added, tseg{Segment: model.Segment{Start: ws[0].Start, End: ws[len(ws)-1].End, Text: JoinWords(ws), Words: ws}})
	}
	segs = append(segs, added...)
	sort.SliceStable(segs, func(i, j int) bool { return segs[i].Start < segs[j].Start })
	return segs, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// JoinWords is the text of ws, with spaces between them where their script has some.
func JoinWords(ws []model.Word) string {
	p := make([]string, len(ws))
	for i, w := range ws {
		p[i] = w.W
	}
	return model.Join(p)
}

// isRepeatNoise is fill6 "loose": one repeated word, >= 4 words with one over half, or subtitle credits.
func isRepeatNoise(ws []model.Word, joined string) bool {
	var toks []string
	count := map[string]int{}
	top, topN := "", 0
	for _, w := range ws {
		if t := normWord(w.W); t != "" {
			toks = append(toks, t)
			count[t]++
			if count[t] > topN {
				top, topN = t, count[t]
			}
		}
	}
	_ = top
	noise := len(toks) > 0 && (len(count) == 1 || (len(toks) >= 4 && float64(topN)/float64(len(toks)) > 0.5))
	if noise {
		return true
	}
	for _, h := range subtitleCredits {
		if strings.Contains(joined, h) {
			return true
		}
	}
	return false
}
