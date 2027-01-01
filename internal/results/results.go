// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package results keeps the transcripts of the app in <data>/results/<stem>/: the machine result
// (_machine.json), the human corrections (_annotations.json), the cache of language
// re-recognitions (_retranscribed.json) and the final transcript (_final.json). The engine
// (packages annotate, export, pipeline) works on the data; this package reads and writes it.
package results

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/moliri-app/transcribe/annotate"
	"github.com/moliri-app/transcribe/export"
	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/shelf"
	"github.com/moliri-app/transcribe/internal/summary"
	"github.com/moliri-app/transcribe/model"
)

var ErrNoTranscript = errors.New("no transcript yet")

// Dir is the folder of a stem's results.
func Dir(dataDir, stem string) string { return filepath.Join(dataDir, "results", stem) }

// LoadAnnotations reads the annotations of a stem; a missing file means none.
func LoadAnnotations(dataDir, stem string) (*annotate.Annotations, error) {
	b, err := os.ReadFile(filepath.Join(Dir(dataDir, stem), "_annotations.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return annotate.ParseAnnotations(b)
}

// loadCache reads the language re-recognitions of earlier runs; a missing file means none.
func loadCache(dataDir, stem string) (map[string]json.RawMessage, error) {
	cache := map[string]json.RawMessage{}
	if err := fileutil.ReadJSON(filepath.Join(Dir(dataDir, stem), "_retranscribed.json"), &cache); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return cache, nil
}

// saveCache writes the re-recognition cache when it changed or was not there yet.
func saveCache(dataDir, stem string, old, cache map[string]json.RawMessage) error {
	path := filepath.Join(Dir(dataDir, stem), "_retranscribed.json")
	if _, err := os.Stat(path); err != nil || !maps.EqualFunc(old, cache, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		return fileutil.WriteJSON(path, cache)
	}
	return nil
}

// Apply writes results/<stem>/_final.json: machine result + language re-transcription (if rt is set) + text
// edits + speaker spans + merges + one speaker per sentence. With rt == nil, language regions are skipped
// unless an earlier run left them in _retranscribed.json.
func Apply(ctx context.Context, dataDir, stem string, rt annotate.Retranscriber) error {
	d := Dir(dataDir, stem)
	raw, err := os.ReadFile(filepath.Join(d, "_machine.json"))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no _machine.json in %s (run the recognition first)", d)
	} else if err != nil {
		return err
	}
	ann, err := LoadAnnotations(dataDir, stem)
	if err != nil {
		return fmt.Errorf("_annotations.json: %w", err)
	}
	cache, err := loadCache(dataDir, stem)
	if err != nil {
		return fmt.Errorf("_retranscribed.json: %w", err)
	}
	in := annotate.Input{Machine: raw, Annotations: ann, Retranscribed: cache}
	if rt != nil {
		in.Audio = media.FindMedia(dataDir, stem)
	}
	final, newCache, err := annotate.Apply(ctx, in, rt)
	if err != nil {
		return err
	}
	if rt != nil && in.Audio == "" && final["languages_pending"] != 0 {
		return fmt.Errorf("audio for %q not found", stem)
	}
	if err := saveCache(dataDir, stem, cache, newCache); err != nil {
		return err
	}
	return fileutil.WriteJSON(filepath.Join(d, "_final.json"), final)
}

// Outdated counts the passages of a stem that stand there as an earlier version heard them, with letters
// missing. The next Apply with a retranscriber recognises them again.
func Outdated(dataDir, stem string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(Dir(dataDir, stem), "_machine.json"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	ann, cache, err := Inputs(dataDir, stem)
	if err != nil || len(cache) == 0 {
		return 0, err
	}
	final, _, err := annotate.Apply(context.Background(), annotate.Input{Machine: raw, Annotations: ann, Retranscribed: cache}, nil)
	if err != nil {
		return 0, err
	}
	n, _ := final["languages_outdated"].(int)
	return n, nil
}

// Save writes what a recognition run returned: _machine.json, _final.json and the re-recognition
// cache (old is the cache the run started from).
func Save(dataDir, stem string, res *model.Result, old map[string]json.RawMessage) error {
	d := Dir(dataDir, stem)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	if err := fileutil.WriteJSON(filepath.Join(d, "_machine.json"), res.Machine); err != nil {
		return err
	}
	if err := saveCache(dataDir, stem, old, res.Retranscribed); err != nil {
		return err
	}
	return fileutil.WriteJSON(filepath.Join(d, "_final.json"), res.Final)
}

// Inputs reads what a recognition run of stem puts on top of the machine result: the corrections
// and the re-recognition cache.
func Inputs(dataDir, stem string) (*annotate.Annotations, map[string]json.RawMessage, error) {
	ann, err := LoadAnnotations(dataDir, stem)
	if err != nil {
		return nil, nil, fmt.Errorf("_annotations.json: %w", err)
	}
	cache, err := loadCache(dataDir, stem)
	if err != nil {
		return nil, nil, fmt.Errorf("_retranscribed.json: %w", err)
	}
	return ann, cache, nil
}

// Run names the transcription a stem's machine result comes from: what was found out about it (which
// speaker sounds like whom, internal/voices) holds only as long as no other took its place, here or
// from a sidecar. "" without one.
func Run(dataDir, stem string) string {
	b, err := os.ReadFile(filepath.Join(Dir(dataDir, stem), "_machine.json"))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// Words are the words of a stem as they stand with every correction, also those of who speaks, that
// Apply has not written yet.
func Words(dataDir, stem string) ([]model.Word, *annotate.Annotations, error) {
	raw, err := os.ReadFile(filepath.Join(Dir(dataDir, stem), "_machine.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrNoTranscript
	} else if err != nil {
		return nil, nil, err
	}
	ann, cache, err := Inputs(dataDir, stem)
	if err != nil {
		return nil, nil, err
	}
	final, _, err := annotate.Apply(context.Background(), annotate.Input{Machine: raw, Annotations: ann, Retranscribed: cache}, nil)
	if err != nil {
		return nil, nil, err
	}
	b, err := json.Marshal(final)
	if err != nil {
		return nil, nil, err
	}
	var f struct {
		Segments []model.Segment `json:"segments"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, nil, err
	}
	var words []model.Word
	for _, s := range f.Segments {
		words = append(words, s.Words...)
	}
	return words, ann, nil
}

// Load reads the final transcript, under the name people gave the recording, and the annotations of a stem.
func Load(dataDir, stem string) (*export.Final, *annotate.Annotations, error) {
	var final export.Final
	if err := fileutil.ReadJSON(filepath.Join(Dir(dataDir, stem), "_final.json"), &final); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, ErrNoTranscript
		}
		return nil, nil, err
	}
	ann, err := LoadAnnotations(dataDir, stem)
	if err != nil {
		return nil, nil, err
	}
	final.Title = shelf.Title(dataDir, stem)
	return &final, ann, nil
}

// Export returns the content, content type and file name of a stem in the given format.
func Export(dataDir, stem, format string) ([]byte, string, string, error) {
	if _, ok := export.Formats[format]; !ok {
		return nil, "", "", fmt.Errorf("unknown format %q", format)
	}
	final, ann, err := Load(dataDir, stem)
	if err != nil {
		return nil, "", "", err
	}
	// with its summary, which says so where the text has changed since; without one nothing is missing
	if s, err := summary.Load(dataDir, stem); err == nil && s != nil {
		words, ann, err := Words(dataDir, stem)
		final.Summary = s.Export(err != nil || summary.Fingerprint(summary.Turns(words, ann)) != s.Of)
	}
	body, ctype, err := export.Render(format, final, ann, "")
	return body, ctype, shelf.FileName(dataDir, stem) + "." + format, err
}
