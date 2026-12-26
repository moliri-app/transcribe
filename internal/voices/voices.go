// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package voices keeps the voices the user asked to remember, and which of them were heard in
// recordings transcribed later, so that their names can be suggested there.
//
// A voice profile recognises a person: it is sensitive personal data. All of it stays in one file,
// <data>/voices.json. A profile is kept only when the user asks for it, and the profiles of the
// other speakers of a recording are compared and thrown away. What leaves this package are names
// (Voice, Suggestions), never a profile: none reaches a transcript, a sidecar in a shared folder,
// an export, the log or the API (TestNoProfileLeaves in internal/server).
package voices

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/pipeline"
)

// Voice is a remembered voice as the settings show it.
type Voice struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Added      time.Time `json:"added"`          // when it was first remembered
	Recordings int       `json:"recordings"`     // from how many recordings it was learnt
	Here       bool      `json:"here,omitempty"` // it was learnt from the recording asked about
}

// file is the content of voices.json.
type file struct {
	Version int      `json:"version"`
	Voices  []*voice `json:"voices"`
	// Heard are the remembered voices found in recordings transcribed since, by stem.
	Heard map[string]heard `json:"heard,omitempty"`
}

type voice struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Added   time.Time `json:"added"`
	Samples []sample  `json:"samples"`
}

// sample is the voice as one recording has it. A voice sounds different on the telephone and in a
// room, so the samples stay apart and the one most alike counts.
type sample struct {
	Stem    string    `json:"stem,omitempty"` // the recording, until it is deleted
	Model   string    `json:"model"`          // profiles of different models do not compare
	Seconds float64   `json:"seconds"`
	Narrow  bool      `json:"narrow,omitempty"` // telephone sound
	Vector  []float32 `json:"vector"`
}

// heard is what comparing the speakers of one transcription found.
type heard struct {
	Run      string           `json:"run"` // the transcription it belongs to
	Speakers map[int]*finding `json:"speakers"`
}

type finding struct {
	Voice    string `json:"voice"`
	Declined bool   `json:"declined,omitempty"` // the user said it is someone else
}

var mu sync.Mutex

func path(dataDir string) string { return filepath.Join(dataDir, "voices.json") }

func load(dataDir string) (*file, error) {
	f := &file{Version: 1}
	b, err := fileutil.ReadFile(path(dataDir))
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	} else if err != nil {
		return nil, err
	}
	return f, json.Unmarshal(b, f)
}

// save writes the file, readable for this user only where the system knows such rights, and
// removes it once nothing is remembered.
func save(dataDir string, f *file) error {
	if len(f.Voices) == 0 {
		if err := os.Remove(path(dataDir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp := path(dataDir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := fileutil.Rename(tmp, path(dataDir)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// update lets change work on the file and saves it when change returns true.
func update(dataDir string, change func(*file) bool) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := load(dataDir)
	if err != nil {
		return err
	}
	if !change(f) {
		return nil
	}
	return save(dataDir, f)
}

func (f *file) voice(id string) *voice {
	for _, v := range f.Voices {
		if v.ID == id {
			return v
		}
	}
	return nil
}

func sameName(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// List returns the remembered voices by name; stem, if not empty, is the recording asked about.
func List(dataDir, stem string) ([]Voice, error) {
	mu.Lock()
	defer mu.Unlock()
	f, err := load(dataDir)
	if err != nil {
		return nil, err
	}
	out := make([]Voice, 0, len(f.Voices))
	for _, v := range f.Voices {
		out = append(out, Voice{ID: v.ID, Name: v.Name, Added: v.Added, Recordings: len(v.Samples),
			Here: stem != "" && slices.ContainsFunc(v.Samples, func(s sample) bool { return s.Stem == stem })})
	}
	slices.SortStableFunc(out, func(a, b Voice) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// Any reports whether a voice is remembered: without one there is nothing to compare.
func Any(dataDir string) bool {
	l, err := List(dataDir, "")
	return err == nil && len(l) > 0
}

// ErrTooShort says that a speaker talks too little in a recording to remember the voice.
var ErrTooShort = errors.New("too little speech to remember the voice")

// Remember keeps the profile p, heard in the recording stem, under name. A voice already
// remembered under that name learns it as one more sample, in place of the one it had from the
// same recording.
func Remember(dataDir, name, stem string, p pipeline.Profile) error {
	if p.Seconds < rememberSeconds || len(p.Vector) == 0 {
		return ErrTooShort
	}
	name = strings.TrimSpace(name)
	s := sample{Stem: stem, Model: pipeline.ProfileModel, Seconds: p.Seconds, Narrow: p.Narrow, Vector: p.Vector}
	return update(dataDir, func(f *file) bool {
		i := slices.IndexFunc(f.Voices, func(v *voice) bool { return sameName(v.Name, name) })
		if i < 0 {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			f.Voices = append(f.Voices, &voice{ID: hex.EncodeToString(b), Name: name, Added: time.Now().UTC(), Samples: []sample{s}})
			return true
		}
		v := f.Voices[i]
		v.Samples = slices.DeleteFunc(v.Samples, func(o sample) bool { return o.Stem == stem })
		v.Samples = append(v.Samples, s)
		if n := len(v.Samples) - maxSamples; n > 0 {
			v.Samples = v.Samples[n:]
		}
		return true
	})
}

// maxSamples is from how many recordings a voice is learnt; a further one replaces the oldest.
const maxSamples = 10

// Forget deletes a voice and what was found with it. It reports whether there was one.
func Forget(dataDir, id string) (bool, error) {
	found := false
	err := update(dataDir, func(f *file) bool {
		n := len(f.Voices)
		f.Voices = slices.DeleteFunc(f.Voices, func(v *voice) bool { return v.ID == id })
		found = len(f.Voices) < n
		for stem, h := range f.Heard {
			for k, x := range h.Speakers {
				if x.Voice == id {
					delete(h.Speakers, k)
				}
			}
			if len(h.Speakers) == 0 {
				delete(f.Heard, stem)
			}
		}
		return found
	})
	return found, err
}

// ForgetAll deletes every voice, also when the file cannot be read any more.
func ForgetAll(dataDir string) error {
	mu.Lock()
	defer mu.Unlock()
	return save(dataDir, &file{})
}

// ForgetRecording drops what is known of recordings that were deleted. The voices learnt from it
// stay: the user asked to remember them.
func ForgetRecording(dataDir string, stems ...string) error {
	return update(dataDir, func(f *file) bool {
		changed := false
		for _, stem := range stems {
			if _, ok := f.Heard[stem]; ok {
				delete(f.Heard, stem)
				changed = true
			}
		}
		for _, v := range f.Voices {
			for i := range v.Samples {
				if v.Samples[i].Stem != "" && slices.Contains(stems, v.Samples[i].Stem) {
					v.Samples[i].Stem, changed = "", true
				}
			}
		}
		return changed
	})
}

// Compare looks for the remembered voices among the speakers of a transcription (run names it) of
// the recording stem and notes those it is sure of. What an earlier run found is replaced; a voice
// the user declined for a speaker stays declined.
func Compare(dataDir, stem, run string, speakers map[int]pipeline.Profile) error {
	return update(dataDir, func(f *file) bool {
		old, had := f.Heard[stem]
		h := heard{Run: run, Speakers: map[int]*finding{}}
		for k, p := range speakers {
			v := f.match(p)
			if v == nil {
				continue
			}
			x := &finding{Voice: v.ID}
			if o := old.Speakers[k]; o != nil && o.Voice == v.ID {
				x.Declined = o.Declined
			}
			h.Speakers[k] = x
		}
		if len(h.Speakers) == 0 {
			delete(f.Heard, stem)
			return had
		}
		if f.Heard == nil {
			f.Heard = map[string]heard{}
		}
		f.Heard[stem] = h
		return true
	})
}

// Suggestions are the names to suggest for the speakers of the transcription run of stem.
func Suggestions(dataDir, stem, run string) (map[int]string, error) {
	mu.Lock()
	defer mu.Unlock()
	f, err := load(dataDir)
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	if h := f.Heard[stem]; h.Run == run {
		for k, x := range h.Speakers {
			if v := f.voice(x.Voice); v != nil && !x.Declined {
				out[k] = v.Name
			}
		}
	}
	return out, nil
}

// Decline notes that a speaker of stem is not whom the suggestion named.
func Decline(dataDir, stem string, speaker int) error {
	return update(dataDir, func(f *file) bool {
		x := f.Heard[stem].Speakers[speaker]
		if x == nil || x.Declined {
			return false
		}
		x.Declined = true
		return true
	})
}

// How sure a suggestion must be: rather none than a wrong one. Measured on recordings with known
// speakers, see docs/voices.md; TestVoiceBench measures again.
const (
	rememberSeconds = 10.0 // less speech makes no reliable profile
	suggestSeconds  = 10.0
	suggestLike     = 0.75 // how alike a speaker and a remembered voice must sound (Profile.Like)
	suggestNarrow   = 0.85 // the same between two recordings with telephone sound
	suggestLead     = 0.1  // and how much more than any voice of another name
)

// match is the remembered voice p belongs to, nil when that is not sure.
func (f *file) match(p pipeline.Profile) *voice {
	if p.Seconds < suggestSeconds {
		return nil
	}
	var best *voice
	like, second, sure := 0.0, 0.0, false
	for _, v := range f.Voices {
		l, ok := 0.0, false
		for _, s := range v.Samples {
			if s.Model != pipeline.ProfileModel {
				continue
			}
			x, least := p.Like(pipeline.Profile{Vector: s.Vector}), suggestLike
			if p.Narrow && s.Narrow {
				least = suggestNarrow
			}
			l, ok = max(l, x), ok || x >= least
		}
		if l > like {
			best, like, second, sure = v, l, like, ok
		} else {
			second = max(second, l)
		}
	}
	if !sure || like-second < suggestLead {
		return nil
	}
	return best
}
