// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package shelf keeps what people say about their recordings in the library: a name of their own,
// tags, and whether the recording is in the trash ("hidden", as the file and the API have always
// called it). None of it touches the recording itself, so it works alike for files in audio/ and in
// connected folders, where the app never renames or deletes anything. It is one file in the data dir, library.json, keyed by stem (the folder under results/).
package shelf

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/msg"
)

// Entry is what the library knows of a recording beyond its file.
type Entry struct {
	Title  string   `json:"title,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	Hidden bool     `json:"hidden,omitempty"` // in the trash
	// HiddenAt is when it went to the trash (unix seconds); 0 for what was hidden before there was one
	HiddenAt int64 `json:"hiddenAt,omitempty"`
}

func (e Entry) empty() bool { return e.Title == "" && len(e.Tags) == 0 && !e.Hidden }

type file struct {
	Recordings map[string]Entry `json:"recordings"`
}

const (
	maxTitle = 200 // bytes
	maxTag   = 60
	maxTags  = 30
)

var mu sync.Mutex

func path(dataDir string) string { return filepath.Join(dataDir, "library.json") }

// load returns every entry; when there is a file that cannot be read, none and an error.
func load(dataDir string) (map[string]Entry, error) {
	var f file
	b, err := fileutil.ReadFile(path(dataDir))
	if err == nil {
		_ = json.Unmarshal(b, &f)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, msg.New("library.unreadable", "Es wurde nichts geändert: Die Datei mit den Namen und Schlagworten (library.json) lässt sich gerade nicht lesen, wahrscheinlich benutzt sie ein anderes Programm. Versuche es gleich noch einmal.", "error", err)
	}
	if f.Recordings == nil {
		f.Recordings = map[string]Entry{}
	}
	return f.Recordings, nil
}

func save(dataDir string, all map[string]Entry) error {
	b, err := fileutil.JSON(file{all}, "  ")
	if err != nil {
		return err
	}
	return fileutil.WriteAtomic(path(dataDir), b)
}

// All returns every entry, by stem, and none when they cannot be read. What may only be done to a
// recording without an entry needs Read.
func All(dataDir string) map[string]Entry {
	all, _ := Read(dataDir)
	return all
}

// Read is All that says when the entries cannot be read, as while another program locks their file.
func Read(dataDir string) (map[string]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	return load(dataDir)
}

// Get returns the entry of a stem (empty if there is none).
func Get(dataDir, stem string) Entry {
	return All(dataDir)[stem]
}

// Title is how the pages name the recording of a stem: by the name people gave it, else by its file.
func Title(dataDir, stem string) string {
	if t := Get(dataDir, stem).Title; t != "" {
		return t
	}
	return media.Title(stem)
}

// Update lets f change the entry of a stem, cleans it up and saves it; an entry left empty goes.
func Update(dataDir, stem string, f func(*Entry)) (Entry, error) {
	all, err := UpdateAll(dataDir, []string{stem}, f)
	return all[stem], err
}

// UpdateAll is Update for many stems at once; it returns their entries, by stem. Entries that cannot
// be read are left as they are: saving would leave only the ones of stems.
func UpdateAll(dataDir string, stems []string, f func(*Entry)) (map[string]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	all, err := load(dataDir)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Entry, len(stems))
	for _, stem := range stems {
		e := all[stem]
		was := e.Hidden
		f(&e)
		e = clean(e, stem)
		switch {
		case !e.Hidden:
			e.HiddenAt = 0
		case !was:
			e.HiddenAt = time.Now().Unix()
		}
		if e.empty() {
			delete(all, stem)
		} else {
			all[stem] = e
		}
		out[stem] = e
	}
	return out, save(dataDir, all)
}

// Forget drops the entries of stems, when their recordings are deleted. Like UpdateAll it leaves
// entries that cannot be read as they are.
func Forget(dataDir string, stems ...string) error {
	mu.Lock()
	defer mu.Unlock()
	all, err := load(dataDir)
	if err != nil {
		return err
	}
	n := len(all)
	for _, stem := range stems {
		delete(all, stem)
	}
	if len(all) == n {
		return nil
	}
	return save(dataDir, all)
}

// clean trims the title and the tags; a title that only repeats the file's name is no title of its
// own, and a tag is there once (whatever its case), in the order given.
func clean(e Entry, stem string) Entry {
	e.Title = cut(oneLine(e.Title), maxTitle)
	if e.Title == media.Title(stem) {
		e.Title = ""
	}
	var tags []string
	for _, t := range e.Tags {
		t = cut(oneLine(t), maxTag)
		if t == "" || slices.ContainsFunc(tags, func(o string) bool { return strings.EqualFold(o, t) }) {
			continue
		}
		tags = append(tags, t)
		if len(tags) == maxTags {
			break
		}
	}
	e.Tags = tags
	return e
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimSpace(s[:n])
}

// FileName is Title made fit to name a file (an export): without the characters Windows forbids.
func FileName(dataDir, stem string) string {
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, Title(dataDir, stem))
	if name = strings.Trim(name, ". "); name == "" {
		return media.Title(stem)
	}
	return name
}
