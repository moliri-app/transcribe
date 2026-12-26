// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import (
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/shelf"
)

// What programs transcribe over the live API is saved as a note like everything else, unless the
// settings say otherwise (prefs.LiveAPINoSave): then its note is only held in memory, while it
// runs and for transientKeep after it ended, so that the library lists it and the program can
// still read the text. Saved notes of programs can be
// deleted some time after they ended (prefs.LiveAPIKeepHours). Recordings started by hand and
// dictations are not touched.

// transientKeep is how long a note that is not saved stays after it ended.
var transientKeep = 5 * time.Minute

// pruneEvery is how often old notes of programs are looked for.
const pruneEvery = 10 * time.Minute

// idTime is how a note's id begins: the time it started.
const idTime = "20060102-150405"

// save keeps what changed in note n: in its entry, and in its file unless it is not to be saved; with
// h.mu held.
func (h *Hub) save(n *Note) {
	h.keep(n)
	if n.Transient {
		return
	}
	if err := saveNote(h.dataDir, n); err != nil {
		log.Println("live: saving note:", err)
		h.unsaved[n.ID] = n
		h.saveLater(saveAgain) // soon again, however long earlier states have been waiting
		return
	}
	delete(h.unsaved, n.ID)
}

// saveAgain is how long after a note could not be saved it is tried again; the pause doubles up to
// saveAgainMax while that fails, and begins anew when a note changes.
var saveAgain = 2 * time.Second

const saveAgainMax = 5 * time.Minute

// saveLater saves what could not be saved after a pause, in place of a try due already; with h.mu held.
func (h *Hub) saveLater(pause time.Duration) {
	if h.again != nil {
		h.again.Stop()
	}
	h.again = time.AfterFunc(pause, func() { h.saveUnsaved(min(2*pause, saveAgainMax)) })
}

// saveUnsaved saves the notes whose last state did not reach their files, as nothing may
// change them, and so save them, any more; when that fails, it is tried again after next.
func (h *Hub) saveUnsaved(next time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, n := range h.unsaved {
		if saveNote(h.dataDir, n) != nil {
			// the others wait too: each try may take a moment, and h.mu is held
			h.saveLater(next)
			return
		}
		delete(h.unsaved, id)
	}
}

// Flush tries once more to save what could not be saved, before the app ends.
func (h *Hub) Flush() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, n := range h.unsaved {
		if err := saveNote(h.dataDir, n); err != nil {
			log.Println("live: saving note:", err)
			continue
		}
		delete(h.unsaved, id)
	}
}

// forgetLater drops note n transientKeep from now if it is not saved; with h.mu held.
func (h *Hub) forgetLater(n *Note) {
	if !n.Transient {
		return
	}
	time.AfterFunc(transientKeep, func() {
		h.mu.Lock()
		h.drop(n.ID)
		h.mu.Unlock()
		removeImage(h.dataDir, n.ID)
		h.forget(n.ID)
	})
}

// drop takes the note with this id off the pages, its file aside; with h.mu held.
func (h *Hub) drop(id string) {
	delete(h.unsaved, id)
	if h.entries[id] != nil {
		delete(h.entries, id)
		h.changes++
	}
	if n := h.byID[id]; n != nil {
		delete(h.byID, id)
		h.notes = slices.DeleteFunc(h.notes, func(x *Note) bool { return x == n })
		h.broadcastLocked(map[string]any{"type": "removed", "id": id})
	}
}

// SetAPINotes sets whether the notes of programs are saved and how many hours after they ended
// they are deleted (0 keeps them); nil leaves either as it is. It applies to notes starting from
// now; deleting, to those saved before too.
func (h *Hub) SetAPINotes(save *bool, keepHours *int) error {
	p, err := prefs.Update(h.dataDir, func(p *prefs.Prefs) {
		if save != nil {
			p.LiveAPINoSave = !*save
		}
		if keepHours != nil {
			p.LiveAPIKeepHours = *keepHours
		}
	})
	if err != nil {
		return err
	}
	h.broadcast(map[string]any{"type": "apiNotes", "save": !p.LiveAPINoSave, "keepHours": p.LiveAPIKeepHours})
	go h.prune()
	return nil
}

func (h *Hub) pruneLoop() {
	for {
		h.prune()
		time.Sleep(pruneEvery)
	}
}

// prune deletes the saved notes of programs that ended longer ago than the settings keep them,
// also those too old for the pages to follow. One that someone gave a name or tags stays.
func (h *Hub) prune() {
	<-h.loaded
	h.pruneMu.Lock()
	defer h.pruneMu.Unlock()
	hours := prefs.Load(h.dataDir).LiveAPIKeepHours
	if hours <= 0 {
		return
	}
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour)
	shelved, err := shelf.Read(h.dataDir)
	if err != nil { // which ones have a name is not known: next time
		log.Println("live: deleting old notes:", errors.Unwrap(err))
		return
	}
	var gone []string
	for _, name := range noteFiles(h.dataDir) {
		id := strings.TrimSuffix(name, ".json")
		if len(id) >= len(idTime) {
			if t, err := time.ParseInLocation(idTime, id[:len(idTime)], time.Local); err == nil && !t.Before(cutoff) {
				break // the ones after it started later still
			}
		}
		n := readNote(h.dataDir, name)
		if n == nil || n.ID != id || !byProgram(n.Kind) || !n.Ended.Before(cutoff) || labelled(shelved, n) {
			continue
		}
		h.mu.Lock()
		m := h.byID[id]
		if m == nil || (m.Ended != nil && m.Ended.Before(cutoff)) {
			if err := removeNote(h.dataDir, id); err != nil {
				log.Println("live: deleting an old note:", err)
			} else {
				h.drop(id)
				gone = append(gone, id)
			}
		}
		h.mu.Unlock()
	}
	if len(gone) > 0 {
		h.forget(gone...) // those in the trash
	}
}
