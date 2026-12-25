// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"context"
	"errors"
	"math"
	"slices"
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
	Narrow  bool      // telephone sound: nothing above 4 kHz, which makes all voices sound more alike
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

	// Where others talk into a passage, its embedding is a mix. Such windows are left out: those
	// that sound less like the voice than the middle one by more than profileStray. If the rest
	// still agree less than profileAgree on average, no single voice is heard in them.
	profileStray = 0.15
	profileAgree = 0.5
)

// ErrNoVoice says that a speaker has no passages in which one voice is heard well enough for a
// profile.
var ErrNoVoice = errors.New("too little clear speech for a voice profile")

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
	var vs []window
	var high, all float64
	for _, w := range windows {
		if err := jobs.Hold(ctx); err != nil {
			return Profile{}, err
		}
		x := audio.Slice(pcm, w.Start, w.End)
		if v := ex.Embed(x); v != nil {
			vs = append(vs, window{normalize(v), w.End - w.Start})
			h, a := highEnergy(x)
			high, all = high+h, all+a
		}
	}
	p, err := oneVoice(vs)
	p.Narrow = high < 1e-5*all
	return p, err
}

// window is the unit embedding of one window and its length in seconds.
type window struct {
	vector  []float32
	seconds float64
}

// oneVoice is the profile of the voice most of the windows hold.
func oneVoice(ws []window) (Profile, error) {
	p := meanOf(ws)
	kept := ws
	for range 3 {
		if len(kept) == 0 {
			return p, ErrNoVoice
		}
		like := make([]float64, len(ws))
		for i, w := range ws {
			like[i] = p.Like(Profile{Vector: w.vector})
		}
		sorted := slices.Sorted(slices.Values(like))
		least := (sorted[(len(sorted)-1)/2]+sorted[len(sorted)/2])/2 - profileStray
		kept = nil
		for i, w := range ws {
			if like[i] >= least {
				kept = append(kept, w)
			}
		}
		p = meanOf(kept)
	}
	if n := len(kept); n > 1 {
		var sum float64
		for i, a := range kept {
			for _, b := range kept[:i] {
				sum += Profile{Vector: a.vector}.Like(Profile{Vector: b.vector})
			}
		}
		if sum/float64(n*(n-1)/2) < profileAgree {
			return Profile{}, ErrNoVoice
		}
	}
	return p, nil
}

func meanOf(ws []window) Profile {
	var p Profile
	for _, w := range ws {
		if p.Vector == nil {
			p.Vector = make([]float32, len(w.vector))
		}
		for i, x := range w.vector {
			p.Vector[i] += float32(w.seconds) * x
		}
		p.Seconds += w.seconds
	}
	if p.Vector != nil {
		p.Vector = normalize(p.Vector)
	}
	return p
}

// highPass lets through what lies above 5 kHz (at 16 kHz) and holds back what is below 4.6 kHz.
var highPass = func() []float32 {
	const n, cut = 129, 5000.0 / 16000
	h := make([]float32, n)
	for i := range h {
		x := float64(i - n/2)
		v := -2 * cut
		if x != 0 {
			v = -math.Sin(2*math.Pi*cut*x) / (math.Pi * x)
		} else {
			v++
		}
		t := 2 * math.Pi * float64(i) / (n - 1)
		h[i] = float32(v * (0.42 - 0.5*math.Cos(t) + 0.08*math.Cos(2*t))) // Blackman
	}
	return h
}()

// highEnergy is the energy of x above 5 kHz, and all of it.
func highEnergy(x []float32) (high, all float64) {
	for i := len(highPass); i <= len(x); i++ {
		var s float32
		for j, v := range x[i-len(highPass) : i] {
			s += v * highPass[j]
		}
		high += float64(s) * float64(s)
		all += float64(x[i-1]) * float64(x[i-1])
	}
	return high, all
}
