// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/setup"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/ocr"
)

// The packages of what the app downloads (internal/setup.Packages): the pages ask GET /api/packages
// what there is and what loads, and act with POST /api/packages/{first,download,cancel,remove}.

// firstStart holds the queue from the first start until what was chosen there has come, so files
// can be added meanwhile, and the first of them is transcribed on the graphics card if that was chosen.
type firstStart struct {
	mu      sync.Mutex
	release func()
}

// Begin goes on with the downloads of the last run, or waits for the first start's page. Call it
// once, before serving.
func (s *Server) Begin() {
	gpu := slices.Contains(prefs.Load(s.cfg.DataDir).PackagesWanted, setup.GPUParts)
	first := s.Packages.Begin()
	if first || gpu && s.Packages.Loading(setup.GPUParts) {
		s.first.mu.Lock()
		s.first.release = s.Queue.Hold()
		s.first.mu.Unlock()
	} else if s.Live != nil {
		// while the live mode is on, recognition is loaded once it can be; not before the graphics
		// card's parts are there, as the runtime stays the one loaded first until the next start
		s.Live.Warm()
	}
	go s.knownGPU(false) // so the pages need not wait for it
	if !first && !s.Packages.Loading("") {
		s.packagesIdle()
	}
}

// settingUp reports whether the queue waits for the packages of the first start.
func (s *Server) settingUp() bool {
	s.first.mu.Lock()
	defer s.first.mu.Unlock()
	return s.first.release != nil
}

// packagesIdle is called when no download is left: the queue may go on, live recognition may load.
func (s *Server) packagesIdle() {
	if !prefs.Load(s.cfg.DataDir).FirstStart {
		s.first.mu.Lock()
		if s.first.release != nil {
			s.first.release()
			s.first.release = nil
		}
		s.first.mu.Unlock()
	}
	if s.Live != nil {
		s.Live.Warm()
	}
}

// packageFor says whether the package an engine of text recognition comes in may be used; the
// other engines (Windows, the AI service) need none.
func (s *Server) packageFor(e ocr.Engine) error {
	if id := e.Info().ID; id == "tesseract" || id == "onnx" {
		return setup.Allowed(s.cfg.DataDir, setup.Images)
	}
	return nil
}

// ownOCR are the engines the app's own pages read with: those of the programs, and OCRia nano,
// whose licence does not let the app offer it to them.
func (s *Server) ownOCR() *ocr.Registry {
	if s.cfg.OwnOCR != nil {
		return s.cfg.OwnOCR
	}
	return s.cfg.OCR
}

func (s *Server) packagesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, 200, s.packagesView())
}

func (s *Server) packagesView() map[string]any {
	list := s.Packages.List()
	// what a job fetches by itself, because it needs it now (a language's model, say)
	type fetching struct {
		Name  string `json:"name"`
		Label string `json:"label"`
		Done  int64  `json:"done"`
		Total int64  `json:"total"`
	}
	others := []fetching{}
	items, _ := models.Snapshot()
	for _, it := range items {
		if it.State == "downloading" && !slices.ContainsFunc(list, func(p setup.Package) bool { return p.State == "loading" && p.Part == it.Name }) {
			others = append(others, fetching{it.Name, it.Label, it.Done, it.Total})
		}
	}
	p := prefs.Load(s.cfg.DataDir)
	return map[string]any{
		"first":    p.FirstStart,
		"free":     s.Packages.Free(),
		"packages": list,
		"others":   others,
	}
}

// packageTerms gives the licence of a package as text: GET /api/packages/terms?id=ocria.
func (s *Server) packageTerms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Query().Get("id") != setup.OCRia {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(ocria.License))
}

func (s *Server) packageAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	var in struct {
		ID       string   `json:"id"`
		Packages []string `json:"packages"` // first: those to download now
		GPU      bool     `json:"gpu"`      // first: use the graphics card
		Agreed   string   `json:"agreed"`   // download: the version of the licence the user agrees to
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	var err error
	switch strings.TrimPrefix(r.URL.Path, "/api/packages/") {
	case "first":
		if err = s.Packages.First(in.Packages, in.GPU); err == nil && !s.Packages.Loading("") {
			s.packagesIdle() // nothing to wait for
		}
	case "download":
		if in.Agreed != "" {
			err = s.Packages.Agree(in.ID, in.Agreed)
		}
		if err == nil {
			err = s.Packages.Start(in.ID)
		}
	case "cancel":
		s.Packages.Cancel(in.ID)
	case "remove":
		if why := s.packageBusy(in.ID); why != nil {
			fail(w, http.StatusConflict, why)
			return
		}
		s.packageStop(in.ID)
		err = s.Packages.Remove(in.ID)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, 200, s.packagesView())
}

// packageBusy says why a package cannot be removed now, nil if it can: something works with it.
func (s *Server) packageBusy(id string) *msg.M {
	if s.Packages.Loading(id) {
		return msg.New("package.busyLoading", "Das Paket wird gerade heruntergeladen. Brich den Download zuerst ab.")
	}
	speech := id == setup.Speech || id == setup.GPUParts
	images := id == setup.Images || id == setup.GPUParts || id == setup.OCRia
	switch {
	case (speech || images) && s.Queue.Busy():
		return msg.New("package.busyJob", "Gerade läuft oder wartet ein Auftrag. Das Paket lässt sich entfernen, wenn alle Aufträge fertig sind.")
	case speech && s.Live != nil && s.Live.Busy():
		return msg.New("package.busyRecording", "Gerade läuft eine Aufnahme. Das Paket lässt sich entfernen, wenn sie beendet ist.")
	case id == setup.Summaries && s.summaries.busy() && !prefs.Load(s.cfg.DataDir).SummaryServer:
		return msg.New("package.busySummary", "Gerade entsteht eine Zusammenfassung. Das Paket lässt sich entfernen, wenn sie fertig ist.")
	case images && s.reading.Load() > 0, id == setup.Summaries && s.filters.busy(), id == setup.Embed && s.embedding.Load() > 0:
		return msg.New("package.busyProgram", "Gerade arbeitet ein anderes Programm damit, etwa Moliri. Versuche es gleich noch einmal.")
	}
	return nil
}

// packageStop ends what runs of a package, so that its files can go: the language model is a
// program of its own.
func (s *Server) packageStop(id string) {
	if m, ok := s.cfg.Filter.(interface{ Stop() }); ok && id == setup.Summaries {
		m.Stop()
	}
	if s.cfg.Embed != nil && id == setup.Embed {
		s.cfg.Embed.Close()
	}
	if id == setup.OCRia && s.ownOCR() != nil {
		if e, err := s.ownOCR().Get(ocria.ID); err == nil {
			if c, ok := e.(interface{ Close() }); ok {
				c.Close()
			}
		}
	}
}

func (q *filterQueue) busy() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running || len(q.pending) > 0
}
