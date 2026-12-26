// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"encoding/json"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/moliri-app/transcribe/fileutil"
)

// lastIndex is the last answer of /api/index: the library shows it at once (?last) while the files
// are looked at anew. It is kept in <data>/cache/index.json for the next start.
type lastIndex struct {
	mu    sync.Mutex
	body  []byte
	etag  string
	timer *time.Timer
}

// indexDelay gathers changes of the list into one write of the file: while transcriptions run, it
// changes every few seconds.
var indexDelay = 5 * time.Second

func (s *Server) indexPath() string { return filepath.Join(s.cfg.DataDir, "cache", "index.json") }

func etagOf(body []byte) string {
	h := fnv.New64a()
	_, _ = h.Write(body)
	return `"` + strconv.FormatUint(h.Sum64(), 36) + `"`
}

// keepIndex keeps body as the last list and returns its tag.
func (s *Server) keepIndex(body []byte) string {
	tag := etagOf(body)
	s.last.mu.Lock()
	defer s.last.mu.Unlock()
	if s.last.etag != tag {
		s.last.body, s.last.etag = body, tag
		if s.last.timer == nil {
			s.last.timer = time.AfterFunc(indexDelay, s.writeIndex)
		}
	}
	return tag
}

func (s *Server) writeIndex() {
	s.last.mu.Lock()
	body := s.last.body
	s.last.timer = nil
	s.last.mu.Unlock()
	if err := fileutil.WriteAtomic(s.indexPath(), body); err != nil {
		log.Println("cache:", err)
	}
}

// FlushIndex writes the last list if it waits to be written, before the app ends.
func (s *Server) FlushIndex() {
	s.last.mu.Lock()
	due := s.last.timer != nil && s.last.timer.Stop()
	s.last.mu.Unlock()
	if due {
		s.writeIndex()
	}
}

// index handles GET /api/index: the recordings and images of the library. X-Probing says how many
// of the recordings ffprobe still looks at in the background: asked again a moment later, the list
// knows more of them. With the ETag of the list the page has (If-None-Match), it gets 304 while
// nothing changed.
//
// GET /api/index?last answers at once with the list as it was last given, also by an earlier run
// of the app, or with 204 if there is none.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("last") {
		s.indexLast(w)
		return
	}
	items := s.buildIndex()
	n := 0
	for _, it := range items {
		if it["probing"] == true {
			n++
			delete(it, "probing")
		}
	}
	body, err := json.Marshal(items)
	if err != nil {
		fail(w, 500, err)
		return
	}
	tag := s.keepIndex(body)
	w.Header().Set("X-Probing", strconv.Itoa(n))
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(body)
}

func (s *Server) indexLast(w http.ResponseWriter) {
	s.last.mu.Lock()
	body := s.last.body
	s.last.mu.Unlock()
	if body == nil {
		b, err := os.ReadFile(s.indexPath())
		if err != nil || !json.Valid(b) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		body = b
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("ETag", etagOf(body))
	_, _ = w.Write(body)
}
