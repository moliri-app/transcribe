// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/moliri-app/transcribe/annotate"
	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/imagetext"
	"github.com/moliri-app/transcribe/internal/live"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/memo"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/search"
	"github.com/moliri-app/transcribe/internal/shelf"
	"github.com/moliri-app/transcribe/model"
)

// The search covers everything of the library but the trash: names, tags, who speaks, the text of
// transcripts and images with every correction, and what was written down live. The texts are read
// once and kept until their files change, in memory and in <data>/cache/search.json for the next
// start.

const (
	maxQuery    = 200 // bytes
	maxFound    = 50  // recordings an answer lists
	minUnread   = 15  // of them files without a text, if that many are found
	maxPassages = 3   // of a recording
)

// texts are the texts read so far, by stem.
type texts struct {
	reading sync.Mutex // one reads them; who waits then finds them read
	mu      sync.Mutex
	kept    map[string]keptText
}

type keptText struct {
	stamp string
	text  *search.Text
}

func textKey(stem string) string { return "text:" + stem }

func (t *texts) get(stem, stamp string) *search.Text {
	t.mu.Lock()
	defer t.mu.Unlock()
	if k := t.kept[stem]; k.stamp == stamp {
		return k.text
	}
	return nil
}

func (t *texts) put(stem, stamp string, text *search.Text) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kept == nil {
		t.kept = map[string]keptText{}
	}
	t.kept[stem] = keptText{stamp, text}
}

// forget drops the text of a recording that is deleted.
func (t *texts) forget(dataDir, stem string) {
	t.mu.Lock()
	delete(t.kept, stem)
	t.mu.Unlock()
	memo.In(dataDir, "search").Delete(textKey(stem))
}

// only drops all texts but those of stems.
func (t *texts) only(stems map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for stem := range t.kept {
		if !stems[stem] {
			delete(t.kept, stem)
		}
	}
}

// searched is one recording or image as the search sees it.
type searched struct {
	stem, name string
	title      string // as people see it; "" for a live recording nobody named, which the page names itself
	file       string // the file's name, where that is not the title
	dir, app   string // the subfolder it lies in; the program that made it
	tags       []string
	image      bool
	when       int64

	stamp string              // of its text, "" if it has none
	read  func() *search.Text // nil if that cannot be read now
	keep  bool                // the text for the next start
	text  *search.Text
}

// searchable lists what is searched, with the texts.
func (s *Server) searchable() []*searched {
	files := s.sources()
	shelved := shelf.All(s.cfg.DataDir)
	hasResults := s.withResults()
	noteOf, alone := s.notes(files)
	items := make([]*searched, 0, len(files)+len(alone))
	for _, f := range files {
		stem := media.Stem(f.name)
		e := shelved[stem]
		if e.Hidden {
			continue
		}
		it := &searched{stem: stem, name: f.name, title: e.Title, file: media.Title(stem), tags: e.Tags, image: media.IsImage(f.name), when: f.mod / 1e9}
		if f.birth != 0 {
			it.when = min(it.when, f.birth)
		}
		if f.linked != nil {
			it.dir = f.linked.Dir
		}
		if n, ok := noteOf[f.name]; ok {
			it.note(n)
		} else if it.title == "" {
			it.title, it.file = it.file, ""
		}
		items = append(items, it)
	}
	for _, n := range alone {
		stem := live.Stem(n.ID)
		if e := shelved[stem]; !e.Hidden {
			it := &searched{stem: stem, name: stem, title: e.Title, tags: e.Tags}
			it.note(n)
			items = append(items, it)
		}
	}
	sideBySide(len(items), func(i int) {
		it := items[i]
		if !hasResults[it.stem] {
			return
		}
		dir := filepath.Join(s.resultsDir(), it.stem)
		if it.image {
			if stamp := stampOf(dir, imagetext.MachineFile, imagetext.CorrectionsFile); stamp != "" {
				it.stamp, it.keep = stamp, true
				it.read = func() *search.Text { return imageText(s.cfg.DataDir, it.stem) }
			}
		} else if stamp := stampOf(dir, "_final.json", "_annotations.json"); stamp != "" {
			it.stamp, it.keep = stamp, true
			it.read = func() *search.Text { return transcriptText(s.cfg.DataDir, it.stem) }
		}
	})
	s.readTexts(items)
	return items
}

// note takes the text of a live recording, until there is a transcript of its file.
func (it *searched) note(n live.Entry) {
	it.app = strings.TrimPrefix(strings.TrimPrefix(n.Client, "https://"), "http://")
	it.when = n.Started.Unix()
	size := 0
	for _, l := range n.Lines {
		size += len(l.Text)
	}
	it.stamp = fmt.Sprintf("%s %d %d", n.ID, len(n.Lines), size)
	it.read = func() *search.Text {
		t := &search.Text{Lines: true}
		for _, l := range n.Lines {
			t.Add(l.Text, hundredths(l.Start), "")
		}
		return t
	}
}

// stampOf is the stamp of the file first in dir with that of second, if there is one; "" without the first.
func stampOf(dir, first, second string) string {
	stamp := memo.FileStamp(filepath.Join(dir, first))
	if stamp != "" {
		if more := memo.FileStamp(filepath.Join(dir, second)); more != "" {
			stamp += " " + more
		}
	}
	return stamp
}

// readTexts gives each item its text: the one in memory, the one kept from an earlier run, or read
// from its files.
func (s *Server) readTexts(items []*searched) {
	missing := func() (out []*searched) {
		for _, it := range items {
			if it.stamp != "" && it.text == nil {
				if it.text = s.texts.get(it.stem, it.stamp); it.text == nil {
					out = append(out, it)
				}
			}
		}
		return out
	}
	if len(missing()) == 0 {
		return
	}
	s.texts.reading.Lock()
	defer s.texts.reading.Unlock()
	kept := memo.In(s.cfg.DataDir, "search")
	todo := missing()
	sideBySide(len(todo), func(i int) {
		it := todo[i]
		t := &search.Text{}
		if !it.keep || !kept.Get(textKey(it.stem), it.stamp, t) {
			if t = it.read(); t == nil {
				return // unreadable just now: the next search tries again
			}
			t.Ready()
			if it.keep {
				kept.Put(textKey(it.stem), it.stamp, t)
			}
		} else {
			t.Ready()
		}
		it.text = t
		s.texts.put(it.stem, it.stamp, t)
	})
	stems := make(map[string]bool, len(items))
	for _, it := range items {
		stems[it.stem] = true
	}
	s.texts.only(stems)
}

func hundredths(sec float64) int32 { return int32(math.Round(sec * 100)) }

// transcriptText is a transcript with every correction, also those "Recalculate" has not written yet,
// as the editor shows it; nil if it cannot be read.
func transcriptText(dataDir, stem string) *search.Text {
	var fin model.Final
	if fileutil.ReadJSON(filepath.Join(results.Dir(dataDir, stem), "_final.json"), &fin) != nil {
		return nil
	}
	var words []model.Word
	for _, seg := range fin.Segments {
		words = append(words, seg.Words...)
	}
	names := map[int]string{}
	for id, sp := range fin.Speakers {
		if n, err := strconv.Atoi(id); err == nil {
			names[n] = sp.Name
		}
	}
	if ann, err := results.LoadAnnotations(dataDir, stem); err == nil && (len(ann.Edits) > 0 || len(ann.Spans) > 0 || len(ann.Speakers) > 0) {
		if corrected, _, err := results.Words(dataDir, stem); err == nil {
			words = corrected
		}
		for id, sp := range ann.Speakers {
			if n, ok := annotate.Flex(id).Int(); ok && sp.Name != "" {
				names[n] = sp.Name
			}
		}
	}
	t := &search.Text{}
	for _, w := range words {
		who := ""
		if w.Speaker != nil {
			who = names[*w.Speaker]
		}
		t.Add(w.W, hundredths(w.Start), who)
	}
	return t
}

// lineBits are those of the number of a line on its page, in the place of a line of an image: above
// them stands the page.
const lineBits = 16

// imageText is the text of an image with its corrections; nil if it cannot be read.
func imageText(dataDir, stem string) *search.Text {
	f, _, err := imagetext.Load(dataDir, stem)
	if err != nil || f == nil {
		return nil
	}
	t := &search.Text{Lines: true}
	for i, p := range f.Pages {
		for j, l := range p.Lines {
			t.Add(l.Text, int32(i<<lineBits|j), "")
		}
	}
	return t
}

// passage is a place in a recording: what to show of it and where to open it.
type passage struct {
	Parts []search.Part `json:"parts"`
	Time  *float64      `json:"time,omitempty"` // seconds
	Line  string        `json:"line,omitempty"` // of an image: its page and its number there, "0:3"
	Who   string        `json:"who,omitempty"`  // who says it
	// Named: the speaker's name is what was found, and this is what they say first
	Named bool   `json:"named,omitempty"`
	Hit   string `json:"hit,omitempty"` // what was found as it stands there, for the page to mark
}

// found is a recording or image with what was found in it.
type found struct {
	Stem     string        `json:"stem"`
	Name     string        `json:"name"`
	Title    []search.Part `json:"title,omitempty"`  // its name, if that is what was found
	Fields   []field       `json:"fields,omitempty"` // what else of it was found, beside the text
	Named    bool          `json:"named,omitempty"`  // found by what it is called, not only by its text
	Passages []passage     `json:"passages,omitempty"`
	Places   int           `json:"places,omitempty"` // in the text, also those no passage shows

	rank int
	when int64
}

// field is a tag, the file's name (where the recording has another one), its folder or the program
// it came from.
type field struct {
	In    string        `json:"in"` // "tag", "file", "dir", "app"
	Parts []search.Part `json:"parts"`
}

// match looks for terms in one item: all of them in what it is called (names, tags, who speaks), or
// all of them one after the other in its text, or else each of them somewhere in either.
func (it *searched) match(terms []string) *found {
	var speakers []string
	if it.text != nil {
		speakers = it.text.Speakers()
	}
	called := make([]string, 0, 4+len(it.tags)+len(speakers))
	for _, c := range append(append([]string{it.title, it.file, it.dir, it.app}, it.tags...), speakers...) {
		if c != "" {
			called = append(called, search.Fold(c))
		}
	}
	var rest []string // what it is not called
	for _, t := range terms {
		if !slices.ContainsFunc(called, func(c string) bool { return strings.Contains(c, t) }) {
			rest = append(rest, t)
		}
	}
	r := &found{Stem: it.stem, Name: it.name, Named: len(rest) == 0, when: it.when}
	var list []search.Passage
	if phrase := strings.Join(terms, " "); it.text != nil && search.InText(phrase) {
		if list, r.Places = it.text.Find([]string{phrase}, maxPassages); r.Places == 0 && len(rest) > 0 && len(terms) > 1 {
			if slices.ContainsFunc(rest, func(t string) bool { return !search.InText(t) || !it.text.Has(t) }) {
				return nil
			}
			list, r.Places = it.text.Find(rest, maxPassages)
		}
	}
	if !r.Named && r.Places == 0 {
		return nil
	}
	if r.Named {
		for _, name := range speakers {
			if search.Mark(name, terms...) != nil {
				if p, ok := it.text.Begins(name); ok {
					r.Passages = append(r.Passages, it.passage(p, true))
				}
			}
		}
	}
	for _, p := range list {
		r.Passages = append(r.Passages, it.passage(p, false))
	}
	r.Passages = r.Passages[:min(len(r.Passages), maxPassages)]
	r.Title = search.Mark(it.title, terms...)
	add := func(in, s string) {
		if parts := search.Mark(s, terms...); parts != nil {
			r.Fields = append(r.Fields, field{in, parts})
		}
	}
	for _, t := range it.tags {
		add("tag", t)
	}
	add("file", it.file)
	add("dir", it.dir)
	add("app", it.app)
	switch {
	case it.text == nil:
		r.rank = 2
	case !r.Named || r.Title == nil:
		r.rank = 1
	}
	return r
}

func (it *searched) passage(p search.Passage, named bool) passage {
	out := passage{Parts: p.Parts, Who: p.Who, Named: named, Hit: p.Hit}
	if it.image {
		out.Line = fmt.Sprintf("%d:%d", p.At>>lineBits, p.At&(1<<lineBits-1))
	} else {
		at := float64(p.At) / 100
		out.Time = &at
	}
	return out
}

// search handles GET /api/search?q=: the recordings and images in which the words stand ("results"),
// first those called so, then those in whose text they stand, then files without a text; the newest
// first in each. "found" is how many there are in all. With &list it answers only with all their
// "stems". Without words it finds nothing, but reads the texts, so that the search is quick then.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query().Get("q")
	terms := search.Terms(q[:min(len(q), maxQuery)])
	items := s.searchable()
	var all []*found
	if len(terms) > 0 {
		hits := make([]*found, len(items))
		sideBySide(len(items), func(i int) { hits[i] = items[i].match(terms) })
		all = slices.DeleteFunc(hits, func(f *found) bool { return f == nil })
	}
	if r.URL.Query().Has("list") {
		stems := make([]string, len(all))
		for i, f := range all {
			stems[i] = f.Stem
		}
		writeJSON(w, 200, map[string]any{"stems": stems})
		return
	}
	slices.SortStableFunc(all, func(a, b *found) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.when, a.when), strings.Compare(a.Stem, b.Stem))
	})
	n := len(all)
	// files without a text come last, but not only when there is nothing else
	unread := slices.IndexFunc(all, func(f *found) bool { return f.rank == 2 })
	if unread < 0 {
		unread = n
	}
	first := min(unread, max(maxFound-min(n-unread, minUnread), 0))
	all = append(all[:first:first], all[unread:min(n, unread+maxFound-first)]...)
	writeJSON(w, 200, map[string]any{"results": append([]*found{}, all...), "found": n})
}
