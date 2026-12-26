// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import (
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/shelf"
)

// The library lists recordings made live beside the files (internal/server: buildIndex): what was
// recorded by hand, dictated, or sent and asked for by programs, but not their calls (calls.go). It
// lists all of them, not only the newest keepNotes a page follows, so the hub keeps an entry of each
// in memory, read from the notes' files once after the start.

// Entry is what the library shows of a note.
type Entry struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Client    string    `json:"client,omitempty"`
	Started   time.Time `json:"started"`
	Duration  float64   `json:"duration"`          // seconds; 0 while it runs
	Running   bool      `json:"running,omitempty"` // it goes on right now
	Preview   string    `json:"preview,omitempty"` // the first words, once it has ended
	Error     string    `json:"error,omitempty"`
	ErrorMsg  *msg.M    `json:"errorMsg,omitempty"`
	Transient bool      `json:"transient,omitempty"` // never saved, gone a few minutes after it ended
	Audio     string    `json:"-"`                   // the recording it saved in audio/

	text string // all of it in lower case, for Find
}

// stemPrefix begins what the library calls a note without a file. No recording's stem begins like
// this: a file name holds no colon on Windows.
const stemPrefix = "live:"

// Stem is what the library calls the note with this id when it has no file, in place of the file's
// name without its ending: its name and tags are kept under it (internal/shelf).
func Stem(id string) string { return stemPrefix + id }

// IDOf is the id of the note a stem from Stem means.
func IDOf(stem string) (id string, ok bool) {
	id, ok = strings.CutPrefix(stem, stemPrefix)
	return id, ok && validID(id)
}

// previewLen is how much of the text the library shows (bytes).
const previewLen = 240

func entryOf(n *Note) *Entry {
	e := &Entry{ID: n.ID, Kind: n.Kind, Client: n.Client, Started: n.Started, Running: n.Ended == nil,
		Error: n.Error, ErrorMsg: n.ErrorMsg, Transient: n.Transient, Audio: n.Audio}
	var b strings.Builder
	for _, l := range n.Lines {
		if t := strings.Join(strings.Fields(l.Text), " "); t != "" {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(t)
		}
	}
	e.text = strings.ToLower(b.String())
	if n.Ended != nil {
		e.Duration = max(0, n.Ended.Sub(n.Started).Seconds())
		e.Preview = cut(b.String(), previewLen)
	}
	return e
}

// cut shortens s to about n bytes at a word boundary, with an ellipsis.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := strings.LastIndexByte(s[:n], ' ')
	if i < n/2 {
		i = n
		for i > 0 && !utf8.RuneStart(s[i]) {
			i--
		}
	}
	return strings.TrimRight(s[:i], " ,;:") + " …"
}

// loadEntries reads the entries of all notes kept in files; those of notes that began meanwhile are
// there already.
func (h *Hub) loadEntries() {
	defer close(h.loaded)
	names := slices.DeleteFunc(noteFiles(h.dataDir), callID)
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(8, len(names)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(names) {
					return
				}
				n := readNote(h.dataDir, names[i])
				if n == nil || n.ID+".json" != names[i] || isCall(n.Kind) {
					continue
				}
				e := entryOf(n)
				h.mu.Lock()
				if h.entries[n.ID] == nil {
					h.entries[n.ID] = e
				}
				h.mu.Unlock()
			}
		})
	}
	wg.Wait()
}

// keep renews the entry of note n; with h.mu held.
func (h *Hub) keep(n *Note) {
	if isCall(n.Kind) {
		return
	}
	was := h.entries[n.ID]
	e := entryOf(n)
	h.entries[n.ID] = e
	if was == nil || was.Running != e.Running {
		h.changes++
	}
}

// Entries are the entries of all notes, oldest first. Right after the start it waits until their
// files are read.
func (h *Hub) Entries() []Entry {
	<-h.loaded
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Entry, 0, len(h.entries))
	for _, e := range h.entries {
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Changes counts what changes the list of entries: notes that begin, end or go. The library asks
// for the list anew when it has grown.
func (h *Hub) Changes() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.changes
}

// Find returns the ids of the notes in whose text q stands, whatever its case.
func (h *Hub) Find(q string) []string {
	q = strings.ToLower(strings.Join(strings.Fields(q), " "))
	out := []string{}
	if q == "" {
		return out
	}
	<-h.loaded
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, e := range h.entries {
		if strings.Contains(e.text, q) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// Has reports whether there is a note with this id (no call).
func (h *Hub) Has(id string) bool {
	<-h.loaded
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.entries[id] != nil
}

// DeleteAudio deletes the notes that saved their recording as name in audio/, once that was deleted.
func (h *Hub) DeleteAudio(name string) {
	for _, e := range h.Entries() {
		if e.Audio == name && !e.Running {
			if err := h.Delete(e.ID); err != nil {
				log.Println("live: deleting a note with its recording:", err)
			}
		}
	}
}

// forget drops what the library kept about notes that are gone.
func (h *Hub) forget(ids ...string) {
	stems := make([]string, len(ids))
	for i, id := range ids {
		stems[i] = Stem(id)
	}
	if err := shelf.Forget(h.dataDir, stems...); err != nil {
		log.Println("live: forgetting a note's name:", err)
	}
}

// labelled reports whether someone gave the note a name or tags.
func labelled(shelved map[string]shelf.Entry, n *Note) bool {
	e := shelved[Stem(n.ID)]
	if n.Audio != "" {
		e = shelved[media.Stem(n.Audio)]
	}
	return e.Title != "" || len(e.Tags) > 0
}
