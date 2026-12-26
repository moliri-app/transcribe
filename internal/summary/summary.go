// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package summary has a language model summarise a transcript: a short overview, the main points
// and what was agreed. A recording longer than the model can read at once is read in parts, each
// noted down on its own, and the notes are summarised at the end.
package summary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Turn is what one person says until somebody else speaks.
type Turn struct {
	Speaker string // a name or "Speaker 1"; empty if nobody told the speakers apart
	Text    string
}

// Text is a summary as the model wrote it.
type Text struct {
	Overview string   `json:"overview"`
	Points   []string `json:"points,omitempty"`
	// Agreed: decisions and next steps, only where the recording has some.
	Agreed []string `json:"agreed,omitempty"`
}

// Empty reports whether there is nothing in it.
func (t Text) Empty() bool { return t.Overview == "" && len(t.Points) == 0 }

// Ask puts a question to a language model and returns its answer, a JSON object of at most
// maxTokens. ErrTooLong says that the question does not fit; written hears how many tokens of the
// answer there are.
type Ask func(ctx context.Context, system, user string, maxTokens int, report func(read, write float64)) (string, error)

// ErrTooLong is returned by an Ask for a question longer than the model's context.
var ErrTooLong = errors.New("summary: longer than the model's context")

// ErrNoAnswer is returned when the model's answer holds no summary.
var ErrNoAnswer = errors.New("summary: the model gave no summary")

// ErrNoText is returned for a transcript with next to nothing in it.
var ErrNoText = errors.New("summary: too little text")

// Options of a summary.
type Options struct {
	// Language the summary is written in, as an English name ("German"); empty: that of the text.
	Language string
	// Budget is how many tokens of transcript the model reads at once (0: 11000, which leaves room
	// for the question and the answer in a context of 16384).
	Budget int
	// Progress hears how much of the work is done, 0 to 1.
	Progress func(float64)
}

const (
	defaultBudget = 11000
	// answerTokens bound a summary, noteTokens the notes on one part.
	answerTokens = 1200
	noteTokens   = 900
	minWords     = 40
)

const rules = `You summarise transcripts of recordings. The transcript was made by speech recognition: words may be misheard, names misspelt, sentences broken. Work out what was meant; leave out what you cannot make sense of.

Rules:
- Only say what the transcript says. Add no knowledge of your own, no opinion, no guesses.
- Be specific: who, what, when, how much. Name who holds a view when people disagree.
- Take names and numbers from the transcript exactly.
- A label such as "Speaker 1" is not a name. Use the person's name only if it is clear from what is said who they are, for example because somebody addresses them; otherwise write "one participant" or their role. When you cannot tell who does a task, say what is to be done without a name. Never guess.
- Write plain, complete sentences for a reader who has not heard the recording. Do not write "the transcript" or "the recording says".
- Write everything in %s.`

const wholeTask = `Answer with a JSON object:
{"overview": "two to four sentences: what this is, who speaks, what it comes to", "points": ["the main points in their order, one or two sentences each; three for a short recording, up to eight for a long one"], "agreed": ["what the people in it decided or still have to do, with who and by when; an empty list if there is nothing of the kind"]}`

const partTask = `This is part %d of %d of a longer recording. Take notes for a summary of the whole. Answer with a JSON object:
{"overview": "one or two sentences: what this part is about and who speaks", "points": ["the main points of this part in their order, one or two sentences each, at most eight"], "agreed": ["what the people decided or still have to do, with who and by when; an empty list if there is nothing of the kind"]}`

const joinTask = `These are notes on the %d parts of one long recording, in their order. Summarise the whole recording from them, not part by part; what comes up in several parts is said once. ` + wholeTask

// Make summarises the turns.
func Make(ctx context.Context, ask Ask, turns []Turn, o Options) (Text, error) {
	budget := o.Budget
	if budget <= 0 {
		budget = defaultBudget
	}
	words := 0
	for _, t := range turns {
		words += len(strings.Fields(t.Text))
		if tokens := Tokens(t.Text); words == 1 && tokens > minWords { // no spaces between words
			words = tokens
		}
	}
	if words < minWords {
		return Text{}, ErrNoText
	}
	lang := o.Language
	if lang == "" {
		lang = "the language of the transcript"
	}
	m := &maker{ask: ask, rules: fmt.Sprintf(rules, lang), progress: o.Progress}
	for {
		t, err := m.make(ctx, turns, budget)
		// The estimate of the tokens was too low for this text: in smaller parts.
		if errors.Is(err, ErrTooLong) && budget > 1500 {
			budget = budget * 2 / 3
			continue
		}
		return t, err
	}
}

type maker struct {
	ask      Ask
	rules    string
	progress func(float64)
	steps    int
	step     int
	seen     float64
}

func (m *maker) report(f float64) {
	if m.progress != nil && f > m.seen { // never back, also when it starts over in smaller parts
		m.seen = f
		m.progress(f)
	}
}

func (m *maker) make(ctx context.Context, turns []Turn, budget int) (Text, error) {
	parts := split(turns, budget)
	m.step = 0
	if len(parts) == 1 {
		m.steps = 1
		return m.question(ctx, wholeTask, write(parts[0]), answerTokens)
	}
	m.steps = len(parts) + 1
	var notes []string
	for i, p := range parts {
		n, err := m.question(ctx, fmt.Sprintf(partTask, i+1, len(parts)), write(p), noteTokens)
		if err != nil {
			return Text{}, err
		}
		notes = append(notes, n.notes())
	}
	// The notes of a very long recording (some twelve hours) can be too long in turn.
	for {
		groups := pack(notes, budget)
		if len(groups) == 1 {
			return m.question(ctx, fmt.Sprintf(joinTask, len(notes)), numbered(notes), answerTokens)
		}
		m.steps += len(groups)
		var next []string
		for _, g := range groups {
			n, err := m.question(ctx, fmt.Sprintf(joinTask, len(g)), numbered(g), noteTokens)
			if err != nil {
				return Text{}, err
			}
			next = append(next, n.notes())
		}
		if len(next) >= len(notes) {
			return Text{}, ErrTooLong
		}
		notes = next
	}
}

// question asks once, and once more if the answer cannot be read.
func (m *maker) question(ctx context.Context, task, text string, maxTokens int) (Text, error) {
	defer func() { m.step++ }()
	report := func(read, written float64) {
		// Reading and writing take about the same time on a graphics card and on a processor
		// alike for a part of some ten thousand tokens.
		m.report((float64(m.step) + read*0.6 + written*0.4) / float64(m.steps))
	}
	var err error
	for range 2 {
		var answer string
		if answer, err = m.ask(ctx, m.rules, text+"\n\n---\n\n"+task, maxTokens, report); err != nil {
			return Text{}, err
		}
		if t, ok := Parse(answer); ok {
			return t, nil
		}
		err = ErrNoAnswer
	}
	return Text{}, err
}

func (t Text) notes() string {
	var b strings.Builder
	b.WriteString(t.Overview)
	for _, p := range t.Points {
		b.WriteString("\n- " + p)
	}
	for _, p := range t.Agreed {
		b.WriteString("\n- (agreed) " + p)
	}
	return b.String()
}

func numbered(notes []string) string {
	var b strings.Builder
	for i, n := range notes {
		fmt.Fprintf(&b, "Part %d:\n%s\n\n", i+1, n)
	}
	return strings.TrimSpace(b.String())
}

// Parse reads a model's answer. An answer that broke off in the middle (the bound of its length)
// keeps what was complete.
func Parse(answer string) (Text, bool) {
	if i := strings.LastIndex(answer, "</think>"); i >= 0 {
		answer = answer[i+len("</think>"):]
	}
	i := strings.IndexByte(answer, '{')
	if i < 0 {
		return Text{}, false
	}
	answer = answer[i:]
	var t Text
	if !decode(answer, &t) {
		// cut off: close it after the last whole string
		cut := false
		for j := len(answer) - 1; j > 0 && !cut; j-- {
			if answer[j] != '"' {
				continue
			}
			for _, end := range []string{"]}", "}"} {
				if cut = decode(answer[:j+1]+end, &t); cut {
					break
				}
			}
		}
		if !cut {
			return Text{}, false
		}
	}
	t.Overview = clean(t.Overview)
	t.Points, t.Agreed = cleanAll(t.Points), cleanAll(t.Agreed)
	return t, !t.Empty()
}

func decode(s string, t *Text) bool {
	*t = Text{}
	return json.NewDecoder(strings.NewReader(s)).Decode(t) == nil
}

func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(strings.TrimLeft(s, "-•* "))
}

func cleanAll(list []string) []string {
	var out []string
	for _, s := range list {
		if s = clean(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// write puts the turns as the model reads them.
func write(turns []Turn) string {
	var b strings.Builder
	last := ""
	for i, t := range turns {
		if t.Speaker != "" && (i == 0 || t.Speaker != last) {
			fmt.Fprintf(&b, "%s: ", t.Speaker)
		}
		last = t.Speaker
		b.WriteString(strings.TrimSpace(t.Text))
		b.WriteByte('\n')
	}
	return b.String()
}

// Tokens estimates how many tokens a text has for a language model, rather too many than too few:
// about 3 letters of a Latin word are one, 2 of a Cyrillic or Greek one, a Japanese character is
// one and more.
func Tokens(s string) int {
	n := 0.0
	for _, r := range s {
		switch {
		case r < utf8.RuneSelf:
			n += 0.30
		case r < 0x370: // accents
			n += 0.6
		case unicode.In(r, unicode.Cyrillic, unicode.Greek):
			n += 0.5
		default:
			n += 1.1
		}
	}
	return int(n) + 1
}

// split cuts the turns into parts of about the same length, none above budget. A turn longer than
// that is cut between two sentences, else two words.
func split(turns []Turn, budget int) [][]Turn {
	total := 0
	for _, t := range turns {
		total += Tokens(t.Text) + 8 // the name
	}
	if total <= budget {
		return [][]Turn{turns}
	}
	// Parts of the same length: a short rest would weigh as much in the summary as the others.
	n := total/budget + 1
	for {
		parts := cut(turns, total/n+budget/20)
		ok := true
		for _, p := range parts {
			size := 0
			for _, t := range p {
				size += Tokens(t.Text) + 8
			}
			ok = ok && size <= budget
		}
		if ok || n > total {
			return parts
		}
		n++
	}
}

func cut(turns []Turn, size int) [][]Turn {
	var parts [][]Turn
	var part []Turn
	have := 0
	for _, t := range turns {
		for _, piece := range pieces(t.Text, max(size/4, 50)) {
			w := Tokens(piece) + 8
			if have+w > size && len(part) > 0 {
				parts = append(parts, part)
				part, have = nil, 0
			}
			part = append(part, Turn{Speaker: t.Speaker, Text: piece})
			have += w
		}
	}
	if len(part) > 0 {
		parts = append(parts, part)
	}
	return parts
}

// pieces cuts a text into some of at most size tokens, after a sentence where there is one.
func pieces(s string, size int) []string {
	if Tokens(s) <= size {
		return []string{s}
	}
	var out []string
	for Tokens(s) > size {
		end, sentence, word, n := 0, 0, 0, 0.0
		for i, r := range s {
			if n > float64(size) {
				break
			}
			end = i
			n += float64(Tokens(string(r))-1) + 0.35
			next := i + utf8.RuneLen(r)
			if unicode.IsSpace(r) {
				word = next
			}
			if strings.ContainsRune(".!?。！？", r) && next < len(s) && (r > utf8.RuneSelf || s[next] == ' ') {
				sentence = next
			}
		}
		switch {
		case sentence > end/2:
			end = sentence
		case word > 0:
			end = word
		}
		if end == 0 {
			break
		}
		out = append(out, strings.TrimSpace(s[:end]))
		s = strings.TrimSpace(s[end:])
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

// pack puts notes together into groups that the model reads at once.
func pack(notes []string, budget int) [][]string {
	var out [][]string
	have := 0
	for _, n := range notes {
		w := Tokens(n) + 8
		if len(out) == 0 || have+w > budget {
			out, have = append(out, nil), 0
		}
		out[len(out)-1] = append(out[len(out)-1], n)
		have += w
	}
	return out
}
