// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/live"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/memo"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/queue"
	"github.com/moliri-app/transcribe/internal/shelf"
	"github.com/moliri-app/transcribe/internal/voices"
	"github.com/moliri-app/transcribe/model"
)

// The library page shows each transcribed recording with what it holds: how long, who speaks,
// how it begins and how much people have worked on it. Reading a long transcript takes a moment,
// so the summary is kept until _final.json or _annotations.json changes, in <data>/cache for the
// next start too (internal/memo).

// glimpse is what the library shows of a transcribed recording.
type glimpse struct {
	Duration float64   `json:"duration"`
	Speakers []speaker `json:"speakers"` // in the order they first speak; the preview begins with the first
	Preview  string    `json:"preview"`  // the first words
	Edits    int       `json:"edits"`    // corrections by hand
	Clips    int       `json:"clips"`
	Done     int64     `json:"done"`            // when the transcript was last written (unix seconds)
	Lines    int       `json:"lines,omitempty"` // of an image: the lines of its text
}

// speaker is who speaks: id is the speaker's number, which picks the color as in the editor.
type speaker struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

const previewLen = 240

// summarize reads the summary of the recording whose results are in rdir, or takes the one kept
// in kept; ok is false if it has no transcript.
func summarize(kept *memo.Store, rdir string) (glimpse, bool) {
	fst, err := os.Stat(filepath.Join(rdir, "_final.json"))
	if err != nil {
		return glimpse{}, false
	}
	stamp := "2 " + memo.Stamp(fst) // 2: previews without spaces between Japanese phrases
	if ast, err := os.Stat(filepath.Join(rdir, "_annotations.json")); err == nil {
		stamp += " " + memo.Stamp(ast)
	}
	key := "summary:" + filepath.Base(rdir)
	var ks glimpse
	if kept.Get(key, stamp, &ks) {
		return ks, true
	}
	var fin model.Final
	if fileutil.ReadJSON(filepath.Join(rdir, "_final.json"), &fin) != nil {
		return glimpse{}, false
	}
	s := glimpse{Duration: fin.Duration, Speakers: []speaker{}, Done: fst.ModTime().Unix()}
	// what people said about the speakers wins over _final.json, which the editor may not have
	// rewritten yet: their names, and who was merged into whom
	var ann model.Annotations
	if fileutil.ReadJSON(filepath.Join(rdir, "_annotations.json"), &ann) == nil {
		s.Edits, s.Clips = len(ann.Edits), len(ann.Clips)
	}
	who := func(id int) (int, string) {
		for range 8 { // a chain of merges, but never a loop
			info, ok := ann.Speakers[strconv.Itoa(id)]
			if !ok || info.MergeInto == "" {
				break
			}
			to, err := strconv.Atoi(info.MergeInto)
			if err != nil {
				break
			}
			id = to
		}
		key := strconv.Itoa(id)
		return id, cmp.Or(ann.Speakers[key].Name, fin.Speakers[key].Name, "S"+strconv.Itoa(id+1))
	}
	var text strings.Builder
	for _, seg := range fin.Segments {
		if seg.Speaker != nil {
			if id, name := who(*seg.Speaker); !slices.ContainsFunc(s.Speakers, func(p speaker) bool { return p.ID == id }) {
				s.Speakers = append(s.Speakers, speaker{id, name})
			}
		}
		if text.Len() < previewLen {
			if t := strings.TrimSpace(seg.Text); t != "" {
				if text.Len() > 0 {
					text.WriteByte(' ')
				}
				text.WriteString(t)
			}
		}
	}
	s.Preview = cut(model.Tidy(text.String()), previewLen)
	kept.Put(key, stamp, s)
	return s, true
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

// deleteRecording handles POST /api/delete?name=<file in audio/> (or many, see deleteMany): the recording (or image) goes
// from the library with all it has in results/<stem>/, transcript (or text) and corrections
// included. A job of it still waiting in the queue is cancelled; while one runs, it stays (409).
func (s *Server) deleteRecording(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	if !r.URL.Query().Has("name") {
		s.deleteMany(w, r)
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" || strings.ContainsAny(name, `/\:`) || !media.InLibrary(name) {
		fail(w, 400, "unknown file")
		return
	}
	if media.IsLinked(name) {
		fail(w, 400, msg.New("library.linkedNoDelete", "Transcribe löscht nichts in einem verbundenen Ordner."))
		return
	}
	if st, err := os.Stat(filepath.Join(s.audioDir(), name)); err != nil || st.IsDir() {
		fail(w, 404, "unknown file")
		return
	}
	if err := s.Queue.Forget(name); errors.Is(err, queue.ErrBusy) {
		fail(w, 409, msg.New("library.deleteRunning", "Die Aufnahme wird gerade transkribiert. Brich das zuerst ab."))
		return
	}
	if err := s.removeRecordings([]string{name}); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// deleteWait is how long deleteMany waits for jobs that are being cancelled: what was just put in
// the trash may take a moment to stop.
const deleteWait = 10 * time.Second

// deleteMany handles POST /api/delete with {"names": [files in audio/]}: "Delete forever" and
// "Empty trash"; a live recording without a file goes by its stem (live.Stem). Names that are no file
// in audio/ are left out, above all those in connected folders, where the app deletes nothing. It answers with the names that are gone now ("deleted")
// and those still being transcribed ("busy").
func (s *Server) deleteMany(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Names []string `json:"names"`
	}
	body, _ := readBody(r)
	if json.Unmarshal(body, &in) != nil {
		fail(w, 400, "bad request")
		return
	}
	there := map[string]bool{}
	entries, _ := os.ReadDir(s.audioDir())
	for _, e := range entries {
		there[e.Name()] = !e.IsDir() && media.InLibrary(e.Name())
	}
	var names []string
	for _, n := range in.Names {
		if there[n] {
			there[n] = false // once
			names = append(names, n)
		}
	}
	var notes []string // live recordings without a file, by their stems
	for _, n := range in.Names {
		if s.isNote(n) {
			id, _ := live.IDOf(n)
			if err := s.Live.Delete(id); err != nil { // it still runs
				fail(w, 400, err)
				return
			}
			notes = append(notes, n)
		}
	}
	busy := s.Queue.ForgetAll(names)
	for end := time.Now().Add(deleteWait); len(busy) > 0 && s.Queue.OnlyCanceling(busy) && time.Now().Before(end) && r.Context().Err() == nil; {
		time.Sleep(100 * time.Millisecond)
		busy = s.Queue.ForgetAll(busy)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(busy, n) })
	if err := s.removeRecordings(names); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "deleted": append(append([]string{}, names...), notes...), "busy": append([]string{}, busy...)})
}

// removeRecordings deletes the files names of audio/ and, unless another file of the same stem is
// left, what there is of each in results/<stem>/ and elsewhere.
func (s *Server) removeRecordings(names []string) error {
	var failed error
	gone := map[string]bool{}
	for _, name := range names {
		if err := os.Remove(filepath.Join(s.audioDir(), name)); err != nil && !os.IsNotExist(err) {
			failed = err
			continue
		}
		if s.Live != nil {
			s.Live.DeleteAudio(name) // what was written down while it was recorded
		}
		gone[media.Stem(name)] = true
	}
	files := media.FilesIn(s.cfg.DataDir)
	stems := []string{}
	for stem := range gone {
		if !files.HasStem(stem) {
			stems = append(stems, stem)
		}
	}
	if len(stems) == 0 {
		return failed
	}
	for _, stem := range stems {
		s.summaries.drop(stem)
		s.kept().Delete("summary:" + stem)
		s.kept().Delete("image:" + stem)
		s.texts.forget(s.cfg.DataDir, stem)
		if err := os.RemoveAll(filepath.Join(s.resultsDir(), stem)); err != nil {
			failed = err
		}
	}
	if err := shelf.Forget(s.cfg.DataDir, stems...); err != nil {
		log.Println("library: forgetting the names of deleted recordings:", err)
	}
	_ = voices.ForgetRecording(s.cfg.DataDir, stems...)
	return failed
}

// shelfChange is what a request says about recordings, each part optional. An empty title gives
// the file's name back; hidden puts them in the trash (true) or takes them out.
type shelfChange struct {
	Title      *string   `json:"title"`
	Tags       *[]string `json:"tags"`
	AddTags    []string  `json:"addTags"`
	RemoveTags []string  `json:"removeTags"`
	Hidden     *bool     `json:"hidden"`
}

func (c shelfChange) apply(e *shelf.Entry) {
	if c.Title != nil {
		e.Title = *c.Title
	}
	if c.Tags != nil {
		e.Tags = *c.Tags
	}
	if len(c.RemoveTags) > 0 {
		e.Tags = slices.DeleteFunc(slices.Clone(e.Tags), func(t string) bool {
			return slices.ContainsFunc(c.RemoveTags, func(r string) bool { return strings.EqualFold(r, t) })
		})
	}
	e.Tags = append(slices.Clip(e.Tags), c.AddTags...)
	if c.Hidden != nil {
		e.Hidden = *c.Hidden
	}
}

// change applies c to the recordings of stems. What goes to the trash is not transcribed any more:
// cancelled are the files whose job that ended, for the page to queue them again on "Undo".
func (s *Server) change(stems []string, c shelfChange) (entries map[string]shelf.Entry, cancelled []string, err error) {
	entries, err = shelf.UpdateAll(s.cfg.DataDir, stems, c.apply)
	cancelled = []string{}
	if err == nil && c.Hidden != nil && *c.Hidden {
		cancelled = s.Queue.CancelStems(stems)
	}
	return entries, cancelled, err
}

// shelfView is an entry as the pages know it from the index.
func shelfView(stem string, e shelf.Entry) map[string]any {
	title := e.Title
	if _, note := live.IDOf(stem); !note {
		title = cmp.Or(title, media.Title(stem))
	}
	v := map[string]any{"title": title, "tags": append([]string{}, e.Tags...), "hidden": e.Hidden}
	if e.HiddenAt != 0 {
		v["hiddenAt"] = e.HiddenAt
	}
	return v
}

// isNote reports whether stem is that of a live recording without a file.
func (s *Server) isNote(stem string) bool {
	id, ok := live.IDOf(stem)
	return ok && s.Live != nil && s.Live.Has(id)
}

// shelve handles POST /api/recording?stem=<stem> with a shelfChange: what people say about a
// recording in the library. Nothing happens to the recording itself, so this works in connected
// folders too.
func (s *Server) shelve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	stem := r.URL.Query().Get("stem")
	if !s.isNote(stem) && (!validStem(stem) || media.FindMedia(s.cfg.DataDir, stem) == "") {
		fail(w, 404, "unknown recording")
		return
	}
	var in shelfChange
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		fail(w, 400, "bad request")
		return
	}
	entries, cancelled, err := s.change([]string{stem}, in)
	if err != nil {
		fail(w, 500, err)
		return
	}
	out := shelfView(stem, entries[stem])
	out["ok"], out["cancelled"] = true, cancelled
	writeJSON(w, 200, out)
}

// shelveMany handles POST /api/recordings with {"stems": […]} and a shelfChange for all of them at
// once. Stems without a recording are left out. The answer holds the entries as they are now, by
// stem ("recordings"), and the files whose transcription ended because they went to the trash
// ("cancelled").
func (s *Server) shelveMany(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	var in struct {
		Stems []string `json:"stems"`
		shelfChange
	}
	body, _ := readBody(r)
	if json.Unmarshal(body, &in) != nil || len(in.Stems) == 0 {
		fail(w, 400, "bad request")
		return
	}
	files := media.FilesIn(s.cfg.DataDir)
	stems := slices.DeleteFunc(in.Stems, func(stem string) bool { return !files.HasStem(stem) && !s.isNote(stem) })
	entries, cancelled, err := s.change(stems, in.shelfChange)
	if err != nil {
		fail(w, 500, err)
		return
	}
	views := make(map[string]any, len(entries))
	for stem, e := range entries {
		views[stem] = shelfView(stem, e)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "recordings": views, "cancelled": cancelled})
}
