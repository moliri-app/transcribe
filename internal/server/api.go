// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/moliri-app/transcribe/annotate"
	"github.com/moliri-app/transcribe/export"
	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/live"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/memo"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/queue"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/shelf"
	"github.com/moliri-app/transcribe/internal/sidecar"
	"github.com/moliri-app/transcribe/jobs"
)

// pyQuote mirrors Python's urllib.parse.quote (safe="/").
func pyQuote(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '_', c == '.', c == '-', c == '~', c == '/':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

type variant struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

// variants are the results of stem of one kind ("_speakers@pyannote.json"), among files.
func variants(files []string, stem, kind string) []variant {
	out := []variant{}
	for _, base := range files {
		rest, ok := strings.CutPrefix(base, "_"+kind+"@")
		if !ok {
			continue
		}
		if id, ok := strings.CutSuffix(rest, ".json"); ok {
			out = append(out, variant{id, "results/" + stem + "/" + base})
		}
	}
	return out
}

// liveName matches the recordings the Live page saves (internal/live: recordingName).
var liveName = regexp.MustCompile(`^Live \d{4}-\d{2}-\d{2} \d{2}-\d{2}( \(\d+\))?\.wav$`)

// slots is how many recordings buildIndex looks at side by side: most of the time goes into
// waiting for the disk.
const slots = 16

// source is a file of the library as the listing of its folder says it.
type source struct {
	name, path       string
	size, mod, birth int64 // bytes; unix nanoseconds; unix seconds, 0 if the system does not say
	linked           *media.Linked
}

// sources are the files of the library: those in audio/ (uploaded or recorded on the Live page),
// by name, then those in the connected folders.
func (s *Server) sources() []source {
	entries, _ := os.ReadDir(s.audioDir())
	out := make([]source, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !media.InLibrary(e.Name()) {
			continue
		}
		f := source{name: e.Name(), path: filepath.Join(s.audioDir(), e.Name())}
		if st, err := e.Info(); err == nil {
			f.look(st)
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
	linked := media.LinkedIn(s.cfg.DataDir)
	for i := range linked {
		l := &linked[i]
		f := source{l.Name, l.Path, l.Size, l.Mod, l.Birth, l}
		if f.mod == 0 { // from a listing an older version kept
			if st, err := os.Stat(l.Path); err == nil {
				f.look(st)
			}
		}
		out = append(out, f)
	}
	return out
}

func (f *source) look(st os.FileInfo) {
	f.size, f.mod = st.Size(), st.ModTime().UnixNano()
	if b := media.Birth(st); !b.IsZero() {
		f.birth = b.Unix()
	}
}

// sideBySide calls do for each of n, several at a time, and waits for all.
func sideBySide(n int, do func(i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(slots, n) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				do(i)
			}
		})
	}
	wg.Wait()
}

// notes are the live recordings: those that belong to one of files, which they saved, by its name,
// and the others, which are entries of their own.
func (s *Server) notes(files []source) (of map[string]live.Entry, alone []live.Entry) {
	of = map[string]live.Entry{}
	if s.Live == nil {
		return of, nil
	}
	there := map[string]bool{}
	for _, f := range files {
		there[f.name] = f.linked == nil
	}
	for _, n := range s.Live.Entries() {
		if n.Audio != "" && there[n.Audio] {
			of[n.Audio] = n
		} else {
			alone = append(alone, n)
		}
	}
	return of, alone
}

// withResults are the stems that have a folder results/<stem>/: most files of a big library have
// none, and there is nothing to look for.
func (s *Server) withResults() map[string]bool {
	has := map[string]bool{}
	dirs, _ := os.ReadDir(s.resultsDir())
	for _, d := range dirs {
		has[d.Name()] = d.IsDir()
	}
	return has
}

// buildIndex lists the recordings and images, each with what there is of its transcript or text. A
// recording in a connected folder takes a sidecar someone else changed first.
func (s *Server) buildIndex() []map[string]any {
	files := s.sources()
	shelved := shelf.All(s.cfg.DataDir)
	write := !prefs.Load(s.cfg.DataDir).SidecarOff
	hasResults := s.withResults()
	noteOf, alone := s.notes(files)
	items := make([]map[string]any, len(files), len(files)+len(alone))
	one := func(i int) {
		f := files[i]
		stem := media.Stem(f.name)
		image := media.IsImage(f.name)
		if f.linked == nil {
			n, isLive := noteOf[f.name]
			if isLive && n.Running { // its file still grows: nothing to look at yet
				items[i] = noteItem(n, media.Stem(f.name), shelved[stem])
				items[i]["name"], items[i]["file"] = f.name, media.Title(stem)
				return
			}
			items[i] = s.indexItem(f, shelved[stem], hasResults[stem])
			items[i]["source"] = map[bool]string{true: "live", false: "upload"}[isLive || liveName.MatchString(f.name)]
			if isLive {
				items[i]["live"] = n
			}
			return
		}
		side := false
		if !image { // the text of an image stays in Transcribe
			took := sidecar.Sync(s.cfg.DataDir, stem, f.path, write)
			_, err := os.Stat(sidecar.Path(f.path))
			side = err == nil
			items[i] = s.indexItem(f, shelved[stem], hasResults[stem] || took)
		} else {
			items[i] = s.indexItem(f, shelved[stem], hasResults[stem])
		}
		items[i]["source"], items[i]["folder"], items[i]["dir"], items[i]["path"] = "folder", f.linked.Folder, f.linked.Dir, f.path
		items[i]["sidecar"] = side
	}
	sideBySide(len(files), one)
	for _, n := range alone {
		stem := live.Stem(n.ID)
		items = append(items, noteItem(n, stem, shelved[stem]))
	}
	return items
}

// noteItem is what the pages know of a live recording without a file of its own (yet): its text is
// all there is. "live" is what the library shows of it, the title is empty until someone gave it one.
func noteItem(n live.Entry, stem string, e shelf.Entry) map[string]any {
	at := n.Started.Unix()
	item := map[string]any{
		"name": stem, "stem": stem, "title": e.Title, "file": "", "tags": append([]string{}, e.Tags...), "hidden": e.Hidden,
		"video": false, "added": at, "created": at, "size": 0, "source": "live", "live": n,
	}
	if e.HiddenAt != 0 {
		item["hiddenAt"] = e.HiddenAt
	}
	return item
}

// indexItem is what the pages know of the file f, whose entry on the shelf (a name of its own,
// tags, in the trash) is e; hasResults is whether there is a folder results/<stem>/. Nothing in it
// waits for ffprobe: what it says (length, format, when recorded) comes once it was asked in the
// background.
func (s *Server) indexItem(f source, e shelf.Entry, hasResults bool) map[string]any {
	stem, image := media.Stem(f.name), media.IsImage(f.name)
	engines, speakers, events := []map[string]any{}, []variant{}, []variant{}
	item := map[string]any{
		"name": f.name, "stem": stem, "title": cmp.Or(e.Title, media.Title(stem)), "file": media.Title(stem),
		"tags": append([]string{}, e.Tags...), "hidden": e.Hidden, "url": "audio/" + pyQuote(f.name),
		"video": !image && media.LooksLikeVideo(f.name),
		"added": f.mod / 1e9, "size": f.size,
	}
	if e.HiddenAt != 0 {
		item["hiddenAt"] = e.HiddenAt
	}
	if f.birth != 0 {
		item["created"] = f.birth
	}
	if image {
		// "image" marks it, "view" is where the page gets it, "summary" is its text
		item["image"], item["view"] = true, "/api/image/view?name="+pyQuote(f.name)
		if hasResults {
			if sum, ok := imageSummary(s.kept(), s.cfg.DataDir, stem); ok {
				item["summary"] = sum
			}
		}
	} else {
		if info, pending := media.Known(f.path, memo.StampOf(f.size, f.mod)); info != nil {
			item["video"] = info.Video != nil
			item["media"] = map[string]any{"duration": info.Duration, "format": info.Format, "codec": info.Codec, "recorded": info.Recorded}
		} else if pending {
			item["probing"] = true
		}
		if hasResults {
			rdir := filepath.Join(s.resultsDir(), stem)
			var files []string // sorted by name, as ReadDir gives them
			entries, _ := os.ReadDir(rdir)
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".json") {
					files = append(files, e.Name())
				}
			}
			engines = s.engines(rdir, stem, files)
			speakers, events = variants(files, stem, "speakers"), variants(files, stem, "events")
			if sum, ok := summarize(s.kept(), rdir); ok {
				item["summary"] = sum
			}
		}
	}
	item["engines"], item["speakers"], item["events"] = engines, speakers, events
	return item
}

// engines are the transcripts of stem, the finished one first, then those of single engines among
// the files of rdir.
func (s *Server) engines(rdir, stem string, files []string) []map[string]any {
	kept := s.kept()
	engines := []map[string]any{}
	if slices.Contains(files, "_final.json") {
		engines = append(engines, map[string]any{
			"id": "★ Ergebnis", "file": "results/" + stem + "/_final.json", "final": true})
	}
	for _, base := range files {
		if strings.HasPrefix(base, "_") {
			continue
		}
		f := filepath.Join(rdir, base)
		// what a run of an engine says of itself, read once from its (long) result
		var meta struct {
			Engine  json.RawMessage `json:"engine"`
			Speed   json.RawMessage `json:"speed"`
			Elapsed json.RawMessage `json:"elapsed"`
			Threads json.RawMessage `json:"threads"`
		}
		key, stamp := "engine:"+stem+"/"+base, memo.FileStamp(f)
		if !kept.Get(key, stamp, &meta) {
			if fileutil.ReadJSON(f, &meta) != nil {
				continue
			}
			kept.Put(key, stamp, meta)
		}
		if len(meta.Engine) == 0 {
			continue
		}
		engines = append(engines, map[string]any{
			"id": meta.Engine, "file": "results/" + stem + "/" + base,
			"speed": rawOrNull(meta.Speed), "elapsed": rawOrNull(meta.Elapsed), "threads": rawOrNull(meta.Threads),
		})
	}
	return engines
}

// kept is where the library keeps what took long to read, for the next start too.
func (s *Server) kept() *memo.Store { return memo.In(s.cfg.DataDir, "library") }

func rawOrNull(r json.RawMessage) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage("null")
	}
	return r
}

func (s *Server) peaks(w http.ResponseWriter, r *http.Request) {
	stem := r.URL.Query().Get("stem")
	if !validStem(stem) {
		http.Error(w, "bad stem", 400)
		return
	}
	b, err := media.Peaks(s.cfg.DataDir, stem)
	switch {
	case errors.Is(err, media.ErrNoMedia):
		http.Error(w, "no media", 404)
	case err != nil:
		http.Error(w, "peaks failed: "+err.Error(), 500)
	default:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(b)
	}
}

func (s *Server) thumbs(w http.ResponseWriter, r *http.Request) {
	stem := r.URL.Query().Get("stem")
	if !validStem(stem) {
		http.Error(w, "bad stem", 400)
		return
	}
	meta, err := media.Thumbs(s.cfg.DataDir, stem)
	switch {
	case err != nil:
		http.Error(w, "thumbnails failed", 500)
	case meta == nil:
		http.Error(w, "no video", 404)
	default:
		writeJSON(w, 200, meta)
	}
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	stem, format := q.Get("stem"), q.Get("format")
	if !validStem(stem) {
		http.Error(w, "bad stem", 400)
		return
	}
	if _, ok := export.Formats[format]; !ok {
		http.Error(w, "bad format", 400)
		return
	}
	body, ctype, name, err := results.Export(s.cfg.DataDir, stem, format)
	if errors.Is(err, results.ErrNoTranscript) {
		http.Error(w, "no transcript yet", 404)
		return
	} else if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+pyQuote(name))
	_, _ = w.Write(body)
}

// clipExport serves saved clips (ids, comma separated) as one file: format mp3 or mp4 cuts them out of the
// recording and joins them in time order, txt writes their transcript.
func (s *Server) clipExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	stem, format := q.Get("stem"), q.Get("format")
	if !validStem(stem) {
		http.Error(w, "bad stem", 400)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	if format != "mp3" && format != "mp4" && format != "txt" {
		http.Error(w, "bad format", 400)
		return
	}
	final, ann, err := results.Load(s.cfg.DataDir, stem)
	if errors.Is(err, results.ErrNoTranscript) {
		http.Error(w, "no transcript yet", 404)
		return
	} else if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	want := map[string]bool{}
	for _, id := range strings.Split(q.Get("ids"), ",") {
		want[id] = true
	}
	var clips []annotate.Clip
	for _, c := range ann.Clips {
		if want[c.ID] && c.End > c.Start {
			clips = append(clips, c)
		}
	}
	if len(clips) == 0 {
		http.Error(w, "no such clip", 404)
		return
	}
	sort.SliceStable(clips, func(i, j int) bool { return clips[i].Start < clips[j].Start })
	name := clipFileName(clips[0].Title)
	if len(clips) > 1 {
		name = fmt.Sprintf("%s – Zusammenschnitt (%d Clips)", shelf.FileName(s.cfg.DataDir, stem), len(clips))
	}
	disposition := "attachment; filename*=UTF-8''" + pyQuote(name+"."+format)
	if format == "txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", disposition)
		_, _ = io.WriteString(w, export.ClipsTXT(final, ann, clips))
		return
	}
	src := media.FindMedia(s.cfg.DataDir, stem)
	if src == "" {
		http.Error(w, "audio not found", 404)
		return
	}
	video := format == "mp4"
	if video && !media.HasVideo(src) {
		http.Error(w, "recording has no video", 400)
		return
	}
	tmp, err := os.MkdirTemp("", "clips-")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer os.RemoveAll(tmp)
	ranges := make([]media.Range, len(clips))
	for i, c := range clips {
		ranges[i] = media.Range{A: c.Start, B: c.End}
	}
	out := filepath.Join(tmp, "clip."+format)
	if err := media.Cut(r.Context(), src, ranges, video, out); err != nil {
		http.Error(w, "cutting failed: "+err.Error(), 500)
		return
	}
	f, err := os.Open(out)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", map[bool]string{true: "video/mp4", false: "audio/mpeg"}[video])
	w.Header().Set("Content-Disposition", disposition)
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// clipFileName makes a clip title safe as a file name on every system.
func clipFileName(title string) string {
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(title))
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "Clip"
	}
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	return name
}

func (s *Server) queueList(w http.ResponseWriter, r *http.Request) {
	// paused: by the user until they go on; live: while a live transcription runs
	// recording: started by hand and running, which the sidebar shows on every page
	paused, live := s.Queue.Paused()
	// setup: until the packages chosen at the first start are there
	setup := live && s.settingUp()
	out := map[string]any{"jobs": s.Queue.List(), "paused": paused, "live": live && !setup, "setup": setup, "summaries": s.summaries.list()}
	if s.Live != nil {
		if rec := s.Live.Recording(); rec != nil {
			out["recording"] = rec
		}
		out["liveChanges"] = s.Live.Changes() // grown: the library has other live recordings now
	}
	writeJSON(w, 200, out)
}

func stringsOf(list []any) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		n, _ := v.(string)
		out = append(out, n)
	}
	return out
}

func readBody(r *http.Request) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r.Body, 64<<20))
}

func (s *Server) queueAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/queue/"), "/")
	var err error
	switch {
	case len(parts) == 1 && parts[0] == "add":
		body, _ := readBody(r)
		var m map[string]any
		if m, err = jobs.DecodeOptions(body); err != nil {
			break
		}
		if asksForOCRia(m) && !ownPage(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		list, ok := m["audio"].([]any)
		if !ok || len(list) == 0 {
			err = jobs.JobError("audio: list of file names expected")
			break
		}
		names := stringsOf(list)
		if err = s.chooseEngine(m); err != nil {
			break
		}
		var added int
		if added, err = s.Queue.Add(names, m); err == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "added": added})
			return
		}
	case len(parts) == 1 && parts[0] == "again":
		// {"audio": [names]} with options as for add, or without any: those each had last
		body, _ := readBody(r)
		var m map[string]any
		if m, err = jobs.DecodeOptions(body); err != nil {
			break
		}
		if asksForOCRia(m) && !ownPage(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		list, _ := m["audio"].([]any)
		delete(m, "audio")
		if len(list) == 0 {
			err = jobs.JobError("audio: list of file names expected")
			break
		}
		if len(m) == 0 {
			m = nil
		} else if err = s.chooseEngine(m); err != nil {
			break
		}
		var n int
		if n, err = s.Queue.Again(stringsOf(list), m); err == nil {
			writeJSON(w, 200, map[string]any{"ok": true, "queued": n})
			return
		}
	case len(parts) == 1 && parts[0] == "cancel":
		var in struct {
			Audio []string `json:"audio"`
		}
		body, _ := readBody(r)
		if json.Unmarshal(body, &in) != nil {
			err = jobs.JobError("audio: list of file names expected")
			break
		}
		stems := make([]string, len(in.Audio))
		for i, n := range in.Audio {
			stems[i] = media.Stem(n)
		}
		s.Queue.CancelStems(stems)
	case len(parts) == 1 && parts[0] == "cancel-all":
		s.Queue.CancelAll()
	case len(parts) == 1 && parts[0] == "pause":
		s.Queue.Pause()
	case len(parts) == 1 && parts[0] == "resume":
		s.Queue.Resume()
	case len(parts) == 2 && parts[1] == "cancel":
		err = s.Queue.Cancel(parts[0])
	case len(parts) == 2 && parts[1] == "retry":
		err = s.Queue.Retry(parts[0])
	case len(parts) == 2 && parts[1] == "remove":
		err = s.Queue.Remove(parts[0])
	default:
		http.NotFound(w, r)
		return
	}
	var je jobs.JobError
	switch {
	case err == nil:
		writeJSON(w, 200, map[string]any{"ok": true})
	case errors.Is(err, queue.ErrUnknownJob):
		fail(w, 404, err)
	case errors.As(err, &je):
		fail(w, 400, err)
	default:
		fail(w, 500, err)
	}
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	name := r.URL.Query().Get("name")
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if name == "" || name == "." || name == ".." || !media.InLibrary(name) {
		fail(w, 400, "unsupported file type")
		return
	}
	if media.IsLinked(name) { // the names of recordings in connected folders are not for files in audio/
		name = "_" + name
	}
	dir := s.audioDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(w, 500, err)
		return
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		// a free name whose stem is free too: an image and a recording of one stem would share
		// results/<stem>/ and what the library says of them
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil && media.FindMedia(s.cfg.DataDir, media.Stem(name)) == "" {
			break
		}
		name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
	target := filepath.Join(dir, name)
	part := target + ".part"
	f, err := os.Create(part)
	if err != nil {
		fail(w, 500, err)
		return
	}
	n, err := io.Copy(f, r.Body)
	f.Close()
	if err != nil || (r.ContentLength >= 0 && n < r.ContentLength) {
		os.Remove(part)
		fail(w, 400, "upload interrupted")
		return
	}
	if err := fileutil.Rename(part, target); err != nil {
		os.Remove(part)
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "name": name})
}

// stemPost handles the checks shared by /api/annotations and /api/apply.
func (s *Server) stemPost(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return "", false
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return "", false
	}
	stem := r.URL.Query().Get("stem")
	if st, err := os.Stat(results.Dir(s.cfg.DataDir, stem)); !validStem(stem) || err != nil || !st.IsDir() {
		http.Error(w, "unknown stem", 400)
		return "", false
	}
	return stem, true
}

func (s *Server) annotations(w http.ResponseWriter, r *http.Request) {
	stem, ok := s.stemPost(w, r)
	if !ok {
		return
	}
	body, _ := readBody(r)
	var data map[string]json.RawMessage
	if len(strings.TrimSpace(string(body))) > 0 {
		if err := json.Unmarshal(body, &data); err != nil {
			fail(w, 400, "invalid JSON")
			return
		}
	}
	if raw, ok := data["stem"]; ok && string(raw) != "null" {
		var st string
		if json.Unmarshal(raw, &st) != nil || st != stem {
			http.Error(w, "stem mismatch", 409)
			return
		}
	}
	pick := func(key, empty string) json.RawMessage {
		if v, ok := data[key]; ok {
			return v
		}
		return json.RawMessage(empty)
	}
	ann := map[string]json.RawMessage{
		"speakers": pick("speakers", "{}"), "spans": pick("spans", "[]"), "edits": pick("edits", "[]"), "clips": pick("clips", "[]"),
	}
	rdir := results.Dir(s.cfg.DataDir, stem)
	target := filepath.Join(rdir, "_annotations.json")
	if old, err := os.ReadFile(target); err == nil {
		keepHistory(rdir, old)
	}
	if err := fileutil.WriteJSON(target, ann); err != nil {
		fail(w, 500, err)
		return
	}
	sidecar.Schedule(s.cfg.DataDir, stem)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// keepHistory saves the previous annotations at most every two minutes.
func keepHistory(rdir string, old []byte) {
	hist := filepath.Join(rdir, "_annotations_history")
	_ = os.MkdirAll(hist, 0o755)
	var last time.Time
	files, _ := filepath.Glob(filepath.Join(hist, "*.json"))
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(last) {
			last = st.ModTime()
		}
	}
	if time.Since(last) > 120*time.Second {
		_ = fileutil.WriteAtomic(filepath.Join(hist, time.Now().Format("20060102-150405")+".json"), old)
	}
}

// apply recomputes the transcript (POST); GET says how many passages it would recognise again because
// an earlier version heard them with letters missing (results.Outdated).
func (s *Server) apply(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		stem := r.URL.Query().Get("stem")
		if !validStem(stem) {
			http.Error(w, "unknown stem", 400)
			return
		}
		n, err := results.Outdated(s.cfg.DataDir, stem)
		if err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]any{"outdated": n})
		return
	}
	stem, ok := s.stemPost(w, r)
	if !ok {
		return
	}
	if media.FindMedia(s.cfg.DataDir, stem) == "" {
		http.Error(w, "audio not found", 404)
		return
	}
	if err := results.Apply(r.Context(), s.cfg.DataDir, stem, s.cfg.Retranscriber); err != nil {
		text := err.Error()
		if len(text) > 2000 {
			text = text[len(text)-2000:]
		}
		fail(w, 500, text)
		return
	}
	sidecar.Schedule(s.cfg.DataDir, stem)
	raw, err := os.ReadFile(filepath.Join(results.Dir(s.cfg.DataDir, stem), "_final.json"))
	if err != nil {
		fail(w, 500, err)
		return
	}
	var f struct {
		Speakers  json.RawMessage   `json:"speakers"`
		Words     []json.RawMessage `json:"words"`
		Annotated bool              `json:"annotated"`
	}
	_ = json.Unmarshal(raw, &f)
	var sp map[string]json.RawMessage
	_ = json.Unmarshal(f.Speakers, &sp)
	py := map[bool]string{true: "True", false: "False"}[f.Annotated]
	writeJSON(w, 200, map[string]any{
		"ok":    true,
		"log":   fmt.Sprintf("-> %s/_final.json: %d Sprecher, %d Wörter, annotiert: %s", stem, len(sp), len(f.Words), py),
		"final": json.RawMessage(raw),
	})
}
