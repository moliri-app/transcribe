// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package summary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/model"
)

const sentence = "Der Verein trifft sich am Dienstag im Rathaus und spricht über das Sommerfest. "

func long(n int) []Turn {
	var out []Turn
	for i := range n {
		out = append(out, Turn{Speaker: fmt.Sprintf("Speaker %d", i%2+1), Text: strings.TrimSpace(strings.Repeat(sentence, 5))})
	}
	return out
}

func TestShortIsAskedOnce(t *testing.T) {
	var asked []string
	var steps []float64
	got, err := Make(context.Background(), func(_ context.Context, system, user string, _ int, report func(read, written float64)) (string, error) {
		asked = append(asked, user)
		if !strings.Contains(system, "in German.") {
			t.Errorf("the language is missing in %q", system)
		}
		report(0.5, 0)
		report(1, 1)
		return `{"overview": " Ein Treffen. ", "points": ["- Das Fest", ""], "agreed": []}`, nil
	}, long(3), Options{Language: "German", Progress: func(f float64) { steps = append(steps, f) }})
	want := Text{Overview: "Ein Treffen.", Points: []string{"Das Fest"}}
	if err != nil || !reflect.DeepEqual(got, want) || len(asked) != 1 {
		t.Fatalf("%+v %v after %d questions", got, err, len(asked))
	}
	if !strings.Contains(asked[0], "Speaker 1: Der Verein") || steps[len(steps)-1] != 1 {
		t.Errorf("asked %q, progress %v", asked[0][:80], steps)
	}
}

// A long recording is read in parts that hold every sentence once, then their notes are joined.
func TestLongInParts(t *testing.T) {
	turns := long(200)
	read, joined, last := 0, 0, 0.0
	got, err := Make(context.Background(), func(_ context.Context, _, user string, _ int, report func(read, written float64)) (string, error) {
		report(1, 1)
		if strings.Contains(user, "These are notes on the") {
			joined++
			if !strings.Contains(user, "Part 1:\nTeil") || !strings.Contains(user, "- (agreed) Anna kauft ein") {
				t.Errorf("the notes are not in the last question: %q", user[:200])
			}
			return `{"overview": "Ganz", "points": ["a"]}`, nil
		}
		if Tokens(user) > 3500 {
			t.Errorf("a part of %d tokens", Tokens(user))
		}
		read += strings.Count(user, "Der Verein")
		return `{"overview": "Teil", "points": ["b"], "agreed": ["Anna kauft ein"]}`, nil
	}, turns, Options{Budget: 3000, Progress: func(f float64) {
		if f < last || f > 1 {
			t.Errorf("progress %v after %v", f, last)
		}
		last = f
	}})
	if err != nil || got.Overview != "Ganz" || joined != 1 || read != 1000 || last != 1 {
		t.Fatalf("%+v %v: %d sentences read, joined %d times, progress %v", got, err, read, joined, last)
	}
}

// Where the model's context is smaller than thought, the parts get smaller.
func TestTooLongGoesOnInSmallerParts(t *testing.T) {
	refused := 0
	got, err := Make(context.Background(), func(_ context.Context, _, user string, _ int, _ func(read, written float64)) (string, error) {
		if Tokens(user) > 4000 {
			refused++
			return "", ErrTooLong
		}
		return `{"overview": "Gut"}`, nil
	}, long(200), Options{})
	if err != nil || got.Overview != "Gut" || refused == 0 {
		t.Fatalf("%+v %v, refused %d", got, err, refused)
	}
	_, err = Make(context.Background(), func(context.Context, string, string, int, func(read, written float64)) (string, error) {
		return "", ErrTooLong
	}, long(20), Options{})
	if !errors.Is(err, ErrTooLong) {
		t.Fatalf("a model that reads nothing: %v", err)
	}
}

func TestTooLittleText(t *testing.T) {
	_, err := Make(context.Background(), nil, []Turn{{Text: "Hallo, hört man mich?"}}, Options{})
	if !errors.Is(err, ErrNoText) {
		t.Fatal(err)
	}
}

// One endless turn, without a speaker and without sentences, is cut too; nothing gets lost.
func TestPieces(t *testing.T) {
	for _, s := range []string{strings.Repeat("wort ", 3000), strings.Repeat(sentence, 300), strings.Repeat("これは会議の記録です。", 400), strings.Repeat("x", 9000)} {
		s = strings.TrimSpace(s)
		var back strings.Builder
		for _, p := range split([]Turn{{Text: s}}, 1000) {
			size := 0
			for _, x := range p {
				size += Tokens(x.Text)
				back.WriteString(strings.ReplaceAll(x.Text, " ", ""))
			}
			if size > 1000 {
				t.Errorf("a part of %d tokens of %q", size, s[:20])
			}
		}
		if back.String() != strings.ReplaceAll(s, " ", "") {
			t.Errorf("%q does not come back whole", s[:20])
		}
	}
}

func TestParse(t *testing.T) {
	for answer, want := range map[string]Text{
		"<think>{hm}</think>```json\n{\"overview\": \"A\"}\n```":    {Overview: "A"},
		`{"overview": "A", "points": ["b", "c"], "agreed": ["d"]}`:  {Overview: "A", Points: []string{"b", "c"}, Agreed: []string{"d"}},
		`{"overview": "A", "points": ["b", "c und dann noch`:        {Overview: "A", Points: []string{"b"}},
		`{"overview": "A", "points": ["b"], "agreed": ["d", "e bis`: {Overview: "A", Points: []string{"b"}, Agreed: []string{"d"}},
	} {
		if got, ok := Parse(answer); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v %v", answer, got, ok)
		}
	}
	for _, answer := range []string{"", "Das kann ich nicht.", `{"points": []}`, `{"overview": "abgebroch`} {
		if got, ok := Parse(answer); ok {
			t.Errorf("%q: %+v", answer, got)
		}
	}
}

func TestLanguage(t *testing.T) {
	for want, text := range map[string]string{
		"de": "Ja, also wir haben das dann gemacht, und die Leute sind auch gekommen, das war nicht schlecht.",
		"en": "So we went there and it was the best day of the year, but you know what they say.",
		"fr": "Et puis nous avons dit que ce n'est pas la peine, mais les gens sont venus avec des amis.",
		"nl": "Nou, dat is niet wat ik bedoel, maar we hebben het er ook over gehad met een paar mensen.",
		"uk": "Ми зібралися, щоб поговорити про її проєкт і що буде далі.",
		"el": "Συναντηθήκαμε για να μιλήσουμε για το έργο.",
		"ja": "今日は会議について話します。よろしくお願いします。",
		"":   "Hmm.",
	} {
		if got := Language([]Turn{{Text: text}}); got != want {
			t.Errorf("%q is %q, want %q", text, got, want)
		}
	}
}

func TestTurns(t *testing.T) {
	a, b := 0, 1
	words := []model.Word{{W: "Guten", Speaker: &a}, {W: "Tag.", Speaker: &a}, {W: "Hallo."}, {W: "Moin.", Speaker: &b}}
	got := Turns(words, nil)
	want := []Turn{{"Speaker 1", "Guten Tag."}, {"", "Hallo."}, {"Speaker 2", "Moin."}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if alone := Turns(words[:2], nil); alone[0].Speaker != "" {
		t.Errorf("a single speaker is named %q", alone[0].Speaker)
	}
	if Fingerprint(got) == Fingerprint(got[:2]) || Fingerprint(got) != Fingerprint(want) {
		t.Error("the fingerprint does not follow the text")
	}
}

// The user's own server: what it is asked, and what its refusals become.
func TestOnServer(t *testing.T) {
	var body map[string]any
	reply := func(w http.ResponseWriter) {}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body = nil
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer geheim" {
			t.Errorf("%s with %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		reply(w)
	}))
	defer srv.Close()
	ask := OnServer(prefs.Service{URL: srv.URL + "/v1/", Model: "gemma", Key: "geheim"})
	question := strings.Repeat(sentence, 100)
	try := func() (string, error) {
		return ask(context.Background(), "System", question, 100, func(float64, float64) {})
	}

	reply = func(w http.ResponseWriter) {
		fmt.Fprint(w, `{"choices": [{"message": {"content": "{\"overview\": \"A\"}"}}], "usage": {"prompt_tokens": 2000}}`)
	}
	if got, err := try(); err != nil || got != `{"overview": "A"}` || body["model"] != "gemma" {
		t.Errorf("%q %v, asked %v", got, err, body["model"])
	}
	// Ollama's silent cut
	reply = func(w http.ResponseWriter) {
		fmt.Fprint(w, `{"choices": [{"message": {"content": "{\"overview\": \"A\"}"}}], "usage": {"prompt_tokens": 1000}}`)
	}
	if _, err := try(); !errors.Is(err, ErrTooLong) {
		t.Errorf("cut to its context: %v", err)
	}
	// a server that does not know the JSON mode
	reply = func(w http.ResponseWriter) {
		if body["response_format"] != nil {
			http.Error(w, `{"error": {"message": "response_format is not supported"}}`, 400)
			return
		}
		fmt.Fprint(w, `{"choices": [{"message": {"content": "{}"}}]}`)
	}
	if _, err := try(); err != nil {
		t.Errorf("without JSON mode: %v", err)
	}
	for status, want := range map[int]string{401: "summary.refused", 404: "summary.notFound", 500: "summary.serverError"} {
		reply = func(w http.ResponseWriter) { http.Error(w, `{"error": "nein"}`, status) }
		if _, err := try(); msg.Of(err) == nil || msg.Of(err).Key != want {
			t.Errorf("%d: %v", status, err)
		}
	}
	srv.Close()
	if _, err := try(); msg.Of(err) == nil || msg.Of(err).Key != "summary.unreachable" || strings.Contains(err.Error(), "geheim") {
		t.Errorf("gone: %v", err)
	}
	for _, s := range []prefs.Service{{}, {URL: srv.URL}, {URL: "localhost:11434", Model: "x"}} {
		if Usable(s) == nil {
			t.Errorf("%+v is usable", s)
		}
	}
}
