// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package runner

import (
	"context"
	"log"
	"path/filepath"
	"strconv"

	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/setup"
	"github.com/moliri-app/transcribe/internal/voices"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/pipeline"
)

// Remembered voices (internal/voices): the profile of a voice the user asks to remember, and the
// comparison after each transcription. Both hear a speaker the same way, through the words of the
// transcript, whoever recognised them (the models on this computer or a service).

// Listen returns the voice profile of a speaker in the transcript of stem, from the passages the
// corrected transcript gives this speaker.
func (r *Runner) Listen(ctx context.Context, stem string, speaker int) (pipeline.Profile, error) {
	if !prefs.Load(r.DataDir).UsesModels() {
		return pipeline.Profile{}, msg.New("job.localOff", "Die Erkennung auf diesem Rechner ist ausgeschaltet (Einstellungen, Erkennung: nur externe API).")
	}
	if err := setup.Allowed(r.DataDir, setup.Speech); err != nil {
		return pipeline.Profile{}, err
	}
	words, _, err := results.Words(r.DataDir, stem)
	if err != nil {
		return pipeline.Profile{}, err
	}
	ps := pipeline.SpeakerPassages(words)[speaker]
	if len(ps) == 0 {
		return pipeline.Profile{}, voices.ErrTooShort
	}
	found, err := r.profiles(ctx, r.DataDir, media.FindMedia(r.DataDir, stem), map[int][]pipeline.Passage{speaker: ps})
	if err != nil {
		return pipeline.Profile{}, err
	}
	return found[speaker], nil
}

func (r *Runner) profiles(ctx context.Context, dataDir, audio string, ps map[int][]pipeline.Passage) (map[int]pipeline.Profile, error) {
	eng := *r.engine
	eng.Models = models.Set{Dir: filepath.Join(dataDir, "models")}
	return eng.Profiles(ctx, audio, ps)
}

// findsVoices reports whether a transcription is compared with remembered voices afterwards.
func (r *Runner) findsVoices(dataDir string) bool {
	return prefs.Load(r.DataDir).UsesModels() && setup.Allowed(r.DataDir, setup.Speech) == nil && voices.Any(dataDir)
}

// oneMoreStep counts one step more than the run itself knows of: the comparison after it.
func oneMoreStep(p jobs.Progress) jobs.Progress {
	if p == nil {
		return nil
	}
	return func(step, total int, label string) { p(step, total+1, label) }
}

// findVoices compares the speakers of a recording just transcribed with the remembered voices, so
// that the editor can suggest their names. The transcript is done by then: when the comparison
// fails, there is only no suggestion. Speakers with a name are left out.
func (r *Runner) findVoices(ctx context.Context, dataDir, audioFile string, p jobs.Progress) {
	stem := media.Stem(audioFile)
	err := func() error {
		words, ann, err := results.Words(dataDir, stem)
		if err != nil {
			return err
		}
		ps := pipeline.SpeakerPassages(words)
		for k := range ps {
			if ann != nil && ann.Speakers[strconv.Itoa(k)].Name != "" {
				delete(ps, k)
			}
		}
		var found map[int]pipeline.Profile
		if len(ps) > 0 {
			if found, err = r.profiles(ctx, dataDir, media.Path(dataDir, audioFile), ps); err != nil {
				return err
			}
		}
		return voices.Compare(dataDir, stem, results.Run(dataDir, stem), found)
	}()
	if err != nil && ctx.Err() == nil {
		log.Println("voices:", err)
	}
}
