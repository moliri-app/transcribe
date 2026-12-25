// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package voices

import (
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/pipeline"
)

// TestVoiceBench measures how often a remembered voice is suggested, and how often a wrong one, on
// recordings with known speakers (docs/voices.md says where they come from): TRANSCRIBE_VOICES is a
// folder with files <speaker>_<recording>.wav, each holding one speaker. It also needs SHERPA_LIB
// and TRANSCRIBE_MODELS.
//
// Ten people are remembered, each from one recording; then every other recording is compared, of
// these ten and of everybody else. Recordings of the same name (a meeting) are never compared with
// each other.
//
// go test -run VoiceBench -v -timeout 1h ./internal/voices
func TestVoiceBench(t *testing.T) {
	lib, dir, set := os.Getenv("SHERPA_LIB"), os.Getenv("TRANSCRIBE_MODELS"), os.Getenv("TRANSCRIBE_VOICES")
	if lib == "" || dir == "" || set == "" {
		t.Skip("set SHERPA_LIB, TRANSCRIBE_MODELS, TRANSCRIBE_VOICES")
	}
	r := &pipeline.Runner{Models: models.Set{Dir: dir, Offline: true}, LibDir: lib}
	type rec struct {
		speaker, recording string
		p                  pipeline.Profile
	}
	files, _ := filepath.Glob(filepath.Join(set, "*_*.wav"))
	recs := make([]rec, len(files))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, f := range files {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			spk, name, _ := strings.Cut(strings.TrimSuffix(filepath.Base(f), ".wav"), "_")
			ps, err := r.Profiles(context.Background(), f, map[int][]pipeline.Passage{0: {{Start: 0, End: 90}}})
			if err != nil {
				t.Error(err)
			}
			recs[i] = rec{spk, name, ps[0]}
		}()
	}
	wg.Wait()

	bySpeaker := map[string][]rec{}
	var speakers []string
	for _, x := range recs {
		if len(bySpeaker[x.speaker]) == 0 {
			speakers = append(speakers, x.speaker)
		}
		bySpeaker[x.speaker] = append(bySpeaker[x.speaker], x)
	}
	rnd := rand.New(rand.NewSource(1))
	var known, found, wrong, strangers, falsely int
	for range 200 {
		rnd.Shuffle(len(speakers), func(i, j int) { speakers[i], speakers[j] = speakers[j], speakers[i] })
		f := &file{}
		from := map[string]string{}
		for _, s := range speakers[:min(10, len(speakers)/2)] {
			x := bySpeaker[s][rnd.Intn(len(bySpeaker[s]))]
			from[s] = x.recording
			f.Voices = append(f.Voices, &voice{ID: s, Name: s, Samples: []sample{{Model: pipeline.ProfileModel, Narrow: x.p.Narrow, Vector: x.p.Vector}}})
		}
		used := map[string]bool{}
		for _, n := range from {
			used[n] = true
		}
		for _, x := range recs {
			if used[x.recording] {
				continue
			}
			v := f.match(x.p)
			if _, ok := from[x.speaker]; ok {
				known++
				if v != nil && v.ID == x.speaker {
					found++
				} else if v != nil {
					wrong++
				}
			} else {
				strangers++
				if v != nil {
					falsely++
				}
			}
		}
	}
	pct := func(n, of int) float64 { return 100 * float64(n) / float64(max(1, of)) }
	t.Logf("%d speakers, %d recordings", len(speakers), len(recs))
	t.Logf("remembered voices: %d comparisons, %.1f %% suggested, %d wrong", known, pct(found, known), wrong)
	t.Logf("strangers: %d comparisons, %d suggested a name (%.3f %%)", strangers, falsely, pct(falsely, strangers))
}
