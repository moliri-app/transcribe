// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"errors"
	"math"
	"sort"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/model"
	"github.com/moliri-app/transcribe/sherpa"
)

// Voice profiles: what a voice sounds like, as numbers a later recording is compared with. A
// profile recognises a person, so the engine hands one out only when Profiles is called; Run makes
// none and no result holds one.

// ProfileModel names what makes the profiles; those of different models do not compare.
const ProfileModel = "campplus-zh-en"

// Passage is a stretch of a recording, in seconds.
type Passage struct{ Start, End float64 }

// Profile is the voice heard in some passages: the mean direction of its CAM++ embeddings.
type Profile struct {
	Vector  []float32 // unit length
	Seconds float64   // how much speech it was made from
}

// Like is how alike two voices sound: the cosine of their profiles, 1 at most. Profiles that do
// not compare (another model, none at all) are not alike: 0.
func (p Profile) Like(q Profile) float64 {
	if len(p.Vector) == 0 || len(p.Vector) != len(q.Vector) {
		return 0
	}
	var s float64
	for i, x := range p.Vector {
		s += float64(x) * float64(q.Vector[i])
	}
	return s
}

const (
	profileWindow  = 5.0  // seconds per embedding
	profileShort   = 1.0  // a shorter passage says too little about a voice
	profileMax     = 90.0 // speech beyond that changes a profile hardly
	profileTurnGap = 0.6  // a pause up to that does not end a passage
)

// ErrNoVoice says that a speaker has no passage long enough for a profile.
var ErrNoVoice = errors.New("too little speech for a voice profile")

// SpeakerPassages gathers the words of each speaker into passages: words that follow each other,
// up to a word of another speaker or a pause. Words filled into a gap (often singing) say little
// about a voice and are left out.
func SpeakerPassages(words []model.Word) map[int][]Passage {
	out := map[int][]Passage{}
	last := -1
	for _, w := range words {
		if w.Speaker == nil || w.Fill {
			last = -1
			continue
		}
		k := *w.Speaker
		ps := out[k]
		if n := len(ps); n > 0 && k == last && w.Start-ps[n-1].End <= profileTurnGap {
			ps[n-1].End = math.Max(ps[n-1].End, w.End)
		} else {
			out[k] = append(ps, Passage{w.Start, w.End})
		}
		last = k
	}
	return out
}

// profileWindows picks what a profile is made from: the longest passages first, up to profileMax
// seconds, cut into windows.
func profileWindows(ps []Passage) []Passage {
	ps = append([]Passage(nil), ps...)
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].End-ps[i].Start > ps[j].End-ps[j].Start })
	var out []Passage
	left := profileMax
	for _, p := range ps {
		n := max(1, int((p.End-p.Start)/profileWindow+0.5))
		step := (p.End - p.Start) / float64(n)
		for i := range n {
			if step < profileShort || left <= 0 {
				break
			}
			a := p.Start + float64(i)*step
			out = append(out, Passage{a, a + step})
			left -= step
		}
	}
	return out
}

// Profiles listens to the given passages of the recording at audioPath and returns the voice
// profile of each key (a speaker). A key without a passage long enough has none.
func (r *Runner) Profiles(ctx context.Context, audioPath string, passages map[int][]Passage) (map[int]Profile, error) {
	if err := r.init(ctx); err != nil {
		return nil, err
	}
	m := r.models()
	if err := m.Ensure(ctx, nil, "campplus"); err != nil {
		return nil, err
	}
	pcm, err := audio.Decode(ctx, audioPath)
	if err != nil {
		return nil, err
	}
	ex, err := sherpa.NewEmbedder(m.CampPlus(), 4)
	if err != nil {
		return nil, err
	}
	defer ex.Close()
	out := map[int]Profile{}
	for k, ps := range passages {
		p, err := profileOf(ctx, ex, pcm, profileWindows(ps))
		if errors.Is(err, ErrNoVoice) {
			continue
		} else if err != nil {
			return nil, err
		}
		out[k] = p
	}
	return out, nil
}

// profileOf is the mean of the windows' embeddings, each weighing as much as it is long.
func profileOf(ctx context.Context, ex *sherpa.Embedder, pcm []float32, windows []Passage) (Profile, error) {
	var sum []float32
	var p Profile
	for _, w := range windows {
		if err := jobs.Hold(ctx); err != nil {
			return p, err
		}
		v := ex.Embed(audio.Slice(pcm, w.Start, w.End))
		if v == nil {
			continue
		}
		if sum == nil {
			sum = make([]float32, len(v))
		}
		d := float32(w.End - w.Start)
		for i, x := range normalize(v) {
			sum[i] += d * x
		}
		p.Seconds += w.End - w.Start
	}
	if sum == nil {
		return p, ErrNoVoice
	}
	p.Vector = normalize(sum)
	return p, nil
}
