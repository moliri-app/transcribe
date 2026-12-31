// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/sherpa"
	"github.com/moliri-app/transcribe/stream"
	"github.com/moliri-app/transcribe/tinyasr"
)

// Live transcription with TinyASR: one small model of the language spoken gives both the text while
// somebody speaks and, from a second pass over the sentence, the final one. It takes well under half
// the computing live transcription took before it (docs/live-models.md).
//
// A session of TinyASR hears one language. Where several may be spoken (auto, or several chosen),
// the stream goes on in the one heard last and has TinyLID check it a few seconds into each
// utterance; until then its sentences are only shown as preview. When it was another language, the
// utterance is heard again in that one, whose model is downloaded if need be.

// tinyThreads: more do not help on a busy machine.
const tinyThreads = 2

// tinyFavor is how much TinyASR favours the user's words, twice its default: at the default English
// names went wrong, and at this one names nobody said still did not turn up.
const tinyFavor = 3

const (
	// how much more of an utterance is heard before its language is checked (again), until it is sure
	tinyCheck = 3 * stream.SR / 2
	// or until as much as this was heard, and what it says then is likely enough
	tinyEnough = 6 * stream.SR
	// how sure TinyLID must be of a language: it never was that sure of a wrong one, even of 1.5 s
	tinySure   = 0.8
	tinyLikely = 0.5
	// the audio kept while the model of another language is downloaded; then the stream does without
	tinyKeep = 90 * stream.SR
	// speech without a word recognised after which a session starts afresh: it would grow and grow
	tinyLost = 30 * stream.SR
)

// tinyAuto are the languages live transcription tells apart by itself: those Parakeet knows, which
// did it before.
const tinyAuto = "de,en,fr,es,it,pt,nl,pl,uk,ru,cs,sk,hu,ro,bg,hr,sl,el,da,sv,fi,et,lt,lv"

// tinyLangs are the languages live transcription of lang chooses among, by the app's codes; none if
// TinyASR has none of them.
func tinyLangs(lang string) []string {
	if lang == "" || lang == "auto" {
		lang = tinyAuto
	}
	var out []string
	for _, l := range strings.Split(lang, ",") {
		if _, ok := tinyasr.PackOf(l); ok && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// tinyHeard is the language live transcription heard last, which the next stream begins in.
var (
	tinyHeardMu sync.Mutex
	tinyHeard   string
)

// tinyFirst is the language of langs a stream begins in: the one heard last, else the one the user
// probably speaks (Runner.Home), else the first.
func (r *Runner) tinyFirst(langs []string) string {
	tinyHeardMu.Lock()
	l := tinyHeard
	tinyHeardMu.Unlock()
	if slices.Contains(langs, l) {
		return l
	}
	if r.Home != nil {
		if l = r.Home(); slices.Contains(langs, l) {
			return l
		}
	}
	return langs[0]
}

// tinyKey names the model of lang, for models.Set and among the live recognizers.
func tinyKey(lang string) string {
	p, _ := tinyasr.PackOf(lang)
	return models.TinyPack(p.Name)
}

// tinyNeeds are the models a stream among langs that begins in first needs.
func tinyNeeds(langs []string, first string) []string {
	out := []string{tinyKey(first), models.TinyVAD}
	if len(langs) > 1 {
		out = append(out, models.TinyLID)
	}
	return out
}

// newTiny loads the model of key (tinyKey, or models.TinyLID).
func newTiny(m models.Set, key string) (interface{ Close() }, error) {
	if err := tinyasr.Load(m.Dir); err != nil {
		return nil, err
	}
	path, _, _ := m.Locate(key)
	vad, _, _ := m.Locate(models.TinyVAD)
	if key == models.TinyLID {
		return tinyasr.OpenLangID(path, vad, tinyThreads)
	}
	return tinyasr.Open(path, vad, tinyThreads)
}

// openTiny opens live transcription among langs with TinyASR, downloading what it needs for the
// language it begins in.
func (r *Runner) openTiny(ctx context.Context, langs []string, v voice) (stream.Stream, error) {
	m := r.models()
	first := r.tinyFirst(langs)
	needs := tinyNeeds(langs, first)
	if err := m.Ensure(ctx, nil, needs...); err != nil {
		return nil, err
	}
	s := &tinyStream{langs: langs, lang: first, loaded: map[string]*tinyasr.Model{}}
	s.load = func(lang string) (*tinyasr.Model, error) {
		// the download first: takeLive has every other stream wait
		if err := m.Ensure(context.Background(), nil, tinyKey(lang)); err != nil {
			return nil, err
		}
		rec, err := r.takeLive(context.Background(), tinyKey(lang))
		if err != nil {
			return nil, err
		}
		return rec.(*tinyasr.Model), nil
	}
	mod, err := s.load(first)
	if err == nil {
		s.loaded[first], s.keys = mod, []string{tinyKey(first)}
		if len(langs) > 1 {
			var lid interface{ Close() }
			if lid, err = r.takeLive(ctx, models.TinyLID); err == nil {
				s.lid, s.keys = lid.(*tinyasr.LangID), append(s.keys, models.TinyLID)
			}
		}
	}
	if err == nil {
		err = s.start(m.SileroVAD(), v)
	}
	if err != nil {
		for _, k := range s.keys {
			releaseLiveRecognizer(k)
		}
		return nil, err
	}
	return s, nil
}

type tinyStream struct {
	langs  []string        // the languages that may be spoken
	lid    *tinyasr.LangID // nil when it is one
	loaded map[string]*tinyasr.Model
	load   func(lang string) (*tinyasr.Model, error)
	keys   []string // of the models in use, released by Close

	vad  *sherpa.VAD
	gain gainControl
	dictation

	lang string
	sess *tinyasr.Session
	base float64        // where the session began, in seconds
	open []tinyasr.Word // what it hears that may still change; all words are in the stream's time
	last int            // sample index of the last word it gave, or where it began

	rest      []float32 // less than a VAD window, waiting for more
	vadBase   int       // sample index where the VAD started counting (it is reset on Flush)
	hist      []float32 // the audio since an unsure utterance began, or the lead before speech
	histStart int       // sample index of hist[0]
	spoke     int       // sample index where the speech going on began; -1 while silent
	speech    [][2]int  // where the VAD heard speech; the end is -1 while it goes on

	// an utterance whose language is not known for sure
	unsure  bool
	from    int              // where it began
	checked int              // how much of it was checked
	held    [][]tinyasr.Word // its sentences so far
	want    string           // the language whose model is being loaded for it
	loading chan tinyLoaded
	lacking map[string]bool // the languages whose model cannot be had

	covered int    // end of the audio the last event covered
	shown   string // the text of the last preview
	closed  bool
}

type tinyLoaded struct {
	model *tinyasr.Model
	err   error
}

// start opens the VAD (Silero's, for sherpa-onnx) and the first session.
func (s *tinyStream) start(vadModel string, v voice) error {
	var err error
	s.vad, err = sherpa.NewVAD(sherpa.VADConfig{Model: vadModel, Threshold: liveTune.threshold, MinSilence: liveTune.minSilence, MinSpeech: 0.25, MaxSpeech: 60, Threads: 1}, 90)
	if err != nil {
		return err
	}
	s.voice, s.spoke, s.lacking = v, -1, map[string]bool{}
	if err := s.begin(0); err != nil {
		s.vad.Close()
		return err
	}
	return nil
}

func (s *tinyStream) end() int { return s.histStart + len(s.hist) }

// begin starts a session in the stream's language at sample at.
func (s *tinyStream) begin(at int) error {
	sess, err := s.loaded[s.lang].Session(tinyasr.Code(s.lang), tinyasr.BeamDefault)
	if err != nil {
		return err
	}
	sess.Favor(s.voice.words, tinyFavor)
	if s.sess != nil {
		s.sess.Close()
	}
	s.sess, s.base, s.last, s.open = sess, float64(at)/stream.SR, at, nil
	return nil
}

func (s *tinyStream) Accept(pcm []float32) []stream.Event {
	pcm = s.gain.apply(pcm, s.vad.Speaking())
	s.hist = append(s.hist, pcm...)
	s.rest = append(s.rest, pcm...)
	for len(s.rest) >= liveWin {
		s.vad.Accept(s.rest[:liveWin])
		s.rest = s.rest[liveWin:]
		s.vad.Pop()
		pos := s.end() - len(s.rest)
		switch on := s.vad.Speaking(); {
		case on && s.spoke < 0:
			s.spoke = max(s.vadBase, pos-liveOnset)
			s.speech = append(s.speech, [2]int{s.spoke, -1})
			if s.lid != nil && !s.unsure {
				s.unsure, s.from, s.checked = true, s.spoke, 0
			}
		case !on && s.spoke >= 0:
			s.speech[len(s.speech)-1][1] = pos
			s.spoke = -1
		}
	}
	s.rest = append([]float32(nil), s.rest...)
	out := s.heard(s.sess.Push(pcm))
	for s.unsure {
		from := s.from
		out = append(out, s.check(false)...)
		if s.from == from { // else that one is settled, and the next has begun already
			break
		}
	}
	if s.spoke >= 0 && len(s.open) == 0 && s.end()-max(s.last, s.spoke) > tinyLost {
		if err := s.begin(s.end()); err != nil {
			log.Println("live:", err)
		}
	}
	s.trim()
	return out
}

// heard takes what the session made of the last audio and gives the sentences that are done, but
// holds those of an unsure utterance.
func (s *tinyStream) heard(h tinyasr.Heard) []stream.Event {
	if h.Changed {
		s.open = s.spoken(h.Open)
	}
	if n := len(s.open); n > 0 {
		s.last = max(s.last, sample(s.open[n-1].End))
	}
	var out []stream.Event
	for _, ws := range h.Final {
		if ws = s.spoken(ws); len(ws) == 0 {
			continue
		}
		end := sample(ws[len(ws)-1].End)
		s.last = max(s.last, end)
		if s.unsure && end > s.from {
			s.held = append(s.held, ws)
		} else {
			out = append(out, s.final(ws)...)
		}
	}
	return out
}

func sample(seconds float64) int { return int(seconds * stream.SR) }

// spoken gives the session's words in the stream's time, without those where nobody spoke: in the
// silence after a sentence the Japanese model likes to write „はい。“.
func (s *tinyStream) spoken(ws []tinyasr.Word) []tinyasr.Word {
	const near = stream.SR / 2 // a word's time is not exact
	const late = stream.SR / 2 // TinyASR hears the first word before the VAD is sure of it
	var out []tinyasr.Word
	for _, w := range ws {
		w.Start += s.base
		w.End += s.base
		if sample(w.End) > s.end()-late || slices.ContainsFunc(s.speech, func(sp [2]int) bool {
			return sample(w.End) >= sp[0]-near && (sp[1] < 0 || sample(w.Start) <= sp[1]+near)
		}) {
			out = append(out, w)
		}
	}
	return out
}

// final is a sentence as it goes out.
func (s *tinyStream) final(ws []tinyasr.Word) []stream.Event {
	end := ws[len(ws)-1].End
	s.covered = max(s.covered, sample(end))
	s.shown = "" // the preview shows what is left
	text := liveText(s.own(tinyWords(ws), false))
	if text == "" {
		return nil
	}
	return []stream.Event{{Final: true, Text: text, Start: round(ws[0].Start, 2), End: round(end, 2)}}
}

// tinyWords are ws as words of a transcript; those written without a space between them are one.
func tinyWords(ws []tinyasr.Word) []model.Word {
	var out []model.Word
	for _, w := range ws {
		if k := len(out) - 1; w.Join && k >= 0 {
			out[k].W += w.Text
			out[k].End = round(w.End, 3)
			continue
		}
		out = append(out, model.Word{W: w.Text, Start: round(w.Start, 3), End: round(w.End, 3), P: 1})
	}
	return out
}

// utterance is where the unsure one ends, or the audio so far, and whether it has ended.
func (s *tinyStream) utterance() (end int, ended bool) {
	for _, sp := range s.speech {
		if sp[0] == s.from && sp[1] >= 0 {
			return sp[1], true
		}
	}
	return s.end(), false
}

// check has TinyLID tell the language of the unsure utterance; flush: nothing comes after it.
func (s *tinyStream) check(flush bool) []stream.Event {
	if s.loading != nil {
		select {
		case got := <-s.loading:
			return s.arrived(got)
		default:
			if s.end()-s.from < tinyKeep {
				return nil
			}
			return s.arrived(tinyLoaded{err: context.DeadlineExceeded})
		}
	}
	end, ended := s.utterance()
	ended = ended || flush
	n := end - s.from
	if n < tinyCheck && ended {
		return s.sure()
	}
	if n < s.checked+tinyCheck && !ended {
		return nil
	}
	s.checked = n
	last := ended || n >= tinyEnough
	var codes []string
	for _, l := range s.langs {
		if !s.lacking[l] {
			codes = append(codes, tinyasr.Code(l))
		}
	}
	code, p, ok := s.lid.Detect(s.hist[max(0, s.from-s.histStart):end-s.histStart], codes...)
	lang := tinyasr.Lang(code)
	switch {
	case ok && lang != s.lang && (p >= tinySure || last && p >= tinyLikely && n >= tinyEnough):
		if s.loaded[lang] != nil {
			return s.change(lang)
		}
		s.want, s.loading = lang, make(chan tinyLoaded, 1)
		go func(done chan<- tinyLoaded) {
			m, err := s.load(lang)
			done <- tinyLoaded{m, err}
		}(s.loading)
		return nil
	case last, ok && lang == s.lang && p >= tinySure:
		return s.sure()
	}
	return nil
}

// arrived is the end of loading the model of the language wanted. A download given up may still
// come: it is there for the next recording then.
func (s *tinyStream) arrived(got tinyLoaded) []stream.Event {
	lang := s.want
	if got.err != nil {
		log.Printf("live: no model for %s: %v", lang, got.err)
		s.abandon()
		s.lacking[lang] = true
		return s.sure()
	}
	s.loading = nil
	s.loaded[lang] = got.model
	s.keys = append(s.keys, tinyKey(lang))
	return s.change(lang)
}

// abandon lets go of a model that may still arrive.
func (s *tinyStream) abandon() {
	if s.loading == nil {
		return
	}
	go func(done <-chan tinyLoaded, key string) {
		if got := <-done; got.err == nil {
			releaseLiveRecognizer(key)
		}
	}(s.loading, tinyKey(s.want))
	s.loading = nil
}

// sure lets the sentences held go: their language is the one spoken, as far as can be told. When
// somebody has spoken again since (while a model was loaded, say), that utterance is unsure now:
// it may be in yet another language.
func (s *tinyStream) sure() []stream.Event {
	s.unsure = false
	if s.lid != nil {
		tinyHeardMu.Lock()
		tinyHeard = s.lang
		tinyHeardMu.Unlock()
	}
	if s.lid != nil {
		if i := slices.IndexFunc(s.speech, func(sp [2]int) bool { return sp[0] > s.from }); i >= 0 {
			s.unsure, s.from, s.checked = true, s.speech[i][0], 0
		}
	}
	held := s.held
	s.held = nil
	var out []stream.Event
	for _, ws := range held {
		if s.unsure && sample(ws[len(ws)-1].End) > s.from {
			s.held = append(s.held, ws)
		} else {
			out = append(out, s.final(ws)...)
		}
	}
	return out
}

// change hears the unsure utterance again, in lang, and what came after it.
func (s *tinyStream) change(lang string) []stream.Event {
	was, before := s.lang, s.before()
	at := max(s.histStart, s.from-liveLead)
	s.lang = lang
	if err := s.begin(at); err != nil {
		log.Println("live:", err)
		s.lang = was
		return s.sure()
	}
	var out []stream.Event
	if len(before) > 0 {
		out = s.final(before)
	}
	s.held = nil
	out = append(out, s.sure()...)
	return append(out, s.heard(s.sess.Push(s.hist[at-s.histStart:]))...)
}

// before are the words not given out yet that belong to the speech before the unsure utterance:
// they stay as they were heard.
func (s *tinyStream) before() []tinyasr.Word {
	end := 0
	for _, sp := range s.speech {
		if sp[0] < s.from {
			end = sp[1]
		}
	}
	var out []tinyasr.Word
	for _, ws := range append(slices.Clone(s.held), s.open) {
		for _, w := range ws {
			if sample(w.Start) < end {
				out = append(out, w)
			}
		}
	}
	return out
}

// Preview is what was heard that is not final yet.
func (s *tinyStream) Preview() (stream.Event, bool) {
	var ws []tinyasr.Word
	if s.loading == nil { // else it is known to be in the wrong language
		for _, h := range s.held {
			ws = append(ws, h...)
		}
		ws = append(ws, s.open...)
	}
	t := round(float64(s.end())/stream.SR, 2)
	ev := stream.Event{Start: t, End: t}
	if n := len(ws); n > 0 {
		words := tinyWords(ws)
		uncut(words)
		ev.Text, ev.Start = liveText(s.own(words, true)), round(ws[0].Start, 2)
	}
	if ev.Text == s.shown {
		return stream.Event{}, false
	}
	s.shown = ev.Text
	if ev.Text != "" {
		s.covered = s.end()
	}
	return ev, true
}

// uncut takes off the „...“ TinyASR ends the last word with when a sentence is not finished.
func uncut(ws []model.Word) {
	if k := len(ws) - 1; k >= 0 {
		if w := strings.TrimSuffix(ws[k].W, "..."); w != "" {
			ws[k].W = w
		}
	}
}

// Pending implements stream.Hearer: the speech going on that no event has covered yet.
func (s *tinyStream) Pending() (from, to float64, ok bool) {
	if s.spoke < 0 {
		return 0, 0, false
	}
	return float64(max(s.spoke, s.covered)) / stream.SR, float64(s.end()) / stream.SR, true
}

// trim drops the audio no utterance needs any more, and the speech no word can come from.
func (s *tinyStream) trim() {
	keep := s.end() - liveLead - liveOnset
	if s.unsure {
		keep = min(keep, s.from-liveLead)
	}
	if n := keep - s.histStart; n > 0 {
		s.hist = append([]float32(nil), s.hist[n:]...)
		s.histStart += n
	}
	for len(s.speech) > 1 && s.speech[0][1] < s.end()-2*tinyKeep {
		s.speech = s.speech[1:]
	}
}

// Flush ends what is open and starts afresh.
func (s *tinyStream) Flush() []stream.Event {
	var out []stream.Event
	for s.unsure {
		if s.loading == nil {
			out = append(out, s.check(true)...) // settles it, or loads the model of another language
			continue
		}
		select {
		case got := <-s.loading:
			out = append(out, s.arrived(got)...)
		case <-time.After(20 * time.Second):
			out = append(out, s.arrived(tinyLoaded{err: context.DeadlineExceeded})...)
		}
	}
	h := s.sess.Finish()
	if n := len(h.Final); n > 0 {
		last := h.Final[n-1]
		if w := strings.TrimSuffix(last[len(last)-1].Text, "..."); w != "" {
			last[len(last)-1].Text = w
		}
	}
	out = append(out, s.heard(h)...)
	s.vad.Reset()
	s.vadBase = s.end()
	s.spoke, s.covered, s.rest, s.speech, s.shown = -1, s.vadBase, nil, nil, ""
	if err := s.begin(s.vadBase); err != nil {
		log.Println("live:", err)
	}
	s.trim()
	return out
}

func (s *tinyStream) Close() {
	if s.closed {
		return
	}
	s.closed = true
	s.abandon()
	s.sess.Close()
	s.vad.Close()
	for _, k := range s.keys {
		releaseLiveRecognizer(k)
	}
}
