// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/models"
)

// Without Whisper turbo and without internet a transcript with gaps is still a transcript.
func TestGapsStayOpenWithoutTurbo(t *testing.T) {
	pcm := make([]float32, 6*audio.SR)
	for i := range pcm {
		pcm[i] = float32(i%2)*0.2 - 0.1
	}
	w := model.Word{W: "Guten", Start: 0, End: 1}
	segs := []tseg{{Segment: model.Segment{Start: 0, End: 1, Text: "Guten", Words: []model.Word{w}}}}
	e := NewEngine(models.Set{Dir: t.TempDir(), Offline: true}, 1, nil)
	got, err := e.fillGaps(context.Background(), segs, pcm, TextOptions{Speakers: []SpeakerSeg{{Start: 0, End: 6}}, Fill: true, Lang: "de"})
	if err != nil || len(got) != 1 || !e.unfilled {
		t.Fatalf("got %v, unfilled %v, error %v", got, e.unfilled, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.fillGaps(ctx, segs, pcm, TextOptions{Speakers: []SpeakerSeg{{Start: 0, End: 6}}, Fill: true, Lang: "de"}); err == nil {
		t.Error("a cancelled job goes on")
	}
}

// An empty live recording made the speaker analysis panic, a very short one crashed the app.
func TestTooShortRecordingsAreExplained(t *testing.T) {
	if err := TooShort(nil); err == nil || !strings.Contains(err.Error(), "leer") {
		t.Errorf("empty: %v", err)
	}
	if err := TooShort(make([]float32, audio.SR/10)); err == nil || !strings.Contains(err.Error(), "0,1 s") {
		t.Errorf("0.1 s: %v", err)
	}
	if err := TooShort(make([]float32, audio.SR)); err != nil {
		t.Errorf("1 s: %v", err)
	}
}

// The text step decodes a recording as a whole and splits its lines at the speaker turns.
func TestSplitSegmentsAtSpeakerTurns(t *testing.T) {
	w := func(s string, a float64) model.Word { return model.Word{W: s, Start: a, End: a + 0.3} }
	segs := []tseg{
		{Segment: model.Segment{Start: 0, End: 3, Text: "a b c", Words: []model.Word{w("a", 0.1), w("b", 1.1), w("c", 2.1)}}},
		{Segment: model.Segment{Start: 4, End: 5, Text: "d", Words: []model.Word{w("d", 4.2)}}},
	}
	got := splitSegments(segs, []float64{1, 2, 4.5})
	var texts []string
	for _, sg := range got {
		texts = append(texts, fmt.Sprintf("%g-%g %s", sg.Start, sg.End, sg.Text))
	}
	if want := "0-1 a|1-2 b|2-3 c|4-5 d"; strings.Join(texts, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(texts, "|"), want)
	}
}

// The local models write the user's words in a full transcript too, and in a passage recognised
// again. Opt-in, with SHERPA_LIB and TRANSCRIBE_MODELS (the app's data/lib and data/models).
func TestRunWritesOwnWords(t *testing.T) {
	lib, dir := os.Getenv("SHERPA_LIB"), os.Getenv("TRANSCRIBE_MODELS")
	if lib == "" || dir == "" {
		t.Skip("set SHERPA_LIB, TRANSCRIBE_MODELS")
	}
	// what the test recording says, in several words and in one
	v := Voice{Words: []string{"Kieselberg", "Mahlzeit"}, Commands: true,
		Heard: map[string][]string{"Mahlzeit": {"Guten Tag"}, "Kieselberg": {"Papierfabrik"}}}
	r := &Runner{Models: models.Set{Dir: dir, Offline: true}, LibDir: lib, Voice: func() Voice { return v }}
	path := filepath.Join("..", "e2e", "testdata", "audio", "Papierfabrik Interview.mp3")
	res, err := r.Run(t.Context(), path, jobs.Options{Language: "de", Speakers: 2, Quality: "best"}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for _, sg := range res.Machine.Segments {
		text += sg.Text + "\n"
		for _, w := range sg.Words {
			if w.Speaker == nil || w.End < w.Start {
				t.Errorf("word %+v", w)
			}
		}
	}
	final := fmt.Sprint(res.Final["segments"])
	for _, w := range v.Words {
		if !strings.Contains(text, w) || !strings.Contains(final, w) {
			t.Errorf("no %q in\n%s", w, text)
		}
	}
	ws, err := r.Retranscribe(t.Context(), path, 0, 3, "de")
	if err != nil || !strings.Contains(JoinWords(ws), "Mahlzeit") {
		t.Errorf("recognised again: %q, %v", JoinWords(ws), err)
	}
}
