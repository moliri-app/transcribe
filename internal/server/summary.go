// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/moliri-app/transcribe/internal/llm"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/setup"
	"github.com/moliri-app/transcribe/internal/summary"
)

// Summaries of transcripts, for the app's own pages: GET /api/summary?stem=… says what there is
// and how far one being made has got, POST /api/summary/{make,cancel,remove,restore}?stem=… acts. They
// are made one after the other, by the language model on this computer or by the user's own server
// (settings), and wait while a live recording runs. What waits is lost when the app ends.

// summaryJob is a summary being made, or the last one of a recording that failed.
type summaryJob struct {
	Stem string `json:"stem"`
	// Status: "waiting", "loading" (the model), "running", "failed".
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Error    string  `json:"error,omitempty"`
	ErrorMsg *msg.M  `json:"errorMsg,omitempty"`
	Started  float64 `json:"started,omitempty"` // Unix seconds
	cancel   context.CancelFunc
	ctx      context.Context
}

type summaries struct {
	mu      sync.Mutex
	jobs    []*summaryJob          // the one at work first, then those waiting
	failed  map[string]*summaryJob // the last one of a recording, where it failed
	running bool
}

// transcript is what a summary is made of.
func (s *Server) transcript(stem string) ([]summary.Turn, error) {
	words, ann, err := results.Words(s.cfg.DataDir, stem)
	if err != nil {
		return nil, err
	}
	return summary.Turns(words, ann), nil
}

// summaryBy is what writes summaries now: its name, and why it cannot (nil: it can).
func (s *Server) summaryBy(p prefs.Prefs) (name string, err error) {
	if p.SummaryServer {
		return p.SummaryAPI.Model, summary.Usable(p.SummaryAPI)
	}
	if s.cfg.Filter == nil || !setup.LLMSupported() {
		return "", msg.New("summary.unsupported", "Auf diesem Computer läuft das Sprachmodell nicht. In den Einstellungen lässt sich ein eigener Server angeben.")
	}
	if !s.cfg.Filter.Ready() {
		return s.cfg.FilterModel, msg.New("package.missing.summaries", "Das Paket „Sprachmodell“ ist nicht heruntergeladen (Einstellungen, Modelle).")
	}
	return s.cfg.FilterModel, nil
}

// summaryAPI handles GET /api/summary?stem=….
func (s *Server) summaryAPI(w http.ResponseWriter, r *http.Request) {
	stem := r.URL.Query().Get("stem")
	switch {
	case r.Method != http.MethodGet:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	case !allowedPost(r):
		http.Error(w, "forbidden", 403)
	case !validStem(stem):
		http.Error(w, "bad stem", 400)
	default:
		s.summaryState(w, stem)
	}
}

func (s *Server) summaryState(w http.ResponseWriter, stem string) {
	// first the job, then the summary: one that is done in between is otherwise answered as "nothing under
	// way" together with the summary before it, and the page does not ask again
	j := s.summaries.of(stem)
	have, err := summary.Load(s.cfg.DataDir, stem)
	if err != nil {
		fail(w, 500, err)
		return
	}
	out := map[string]any{"ok": true, "summary": nil, "job": nil}
	if have != nil {
		// not while a new one is made: the page asks every second then, and reading a long recording takes a while
		stale := false
		if j == nil || j.Status == "failed" {
			turns, err := s.transcript(stem)
			stale = err == nil && summary.Fingerprint(turns) != have.Of
		}
		out["summary"] = map[string]any{"overview": have.Overview, "points": have.Points, "agreed": have.Agreed,
			"model": have.Model, "made": have.Made, "language": have.Language, "stale": stale}
	}
	p := prefs.Load(s.cfg.DataDir)
	name, why := s.summaryBy(p)
	by := map[string]any{"server": p.SummaryServer, "model": name, "ready": why == nil}
	if why != nil {
		by["why"], by["whyMsg"] = why.Error(), msg.Of(why)
	}
	// without a graphics card it takes minutes, which the page says beforehand
	if build, _ := setup.LLMDevice(s.cfg.DataDir); !p.SummaryServer && why == nil && build == "cpu" {
		by["slow"] = true
	}
	out["by"] = by
	if j != nil {
		out["job"] = j
	}
	writeJSON(w, 200, out)
}

// of is the job of stem as it stands; nil if there is none.
func (q *summaries) of(stem string) *summaryJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.Stem == stem {
			c := *j
			return &c
		}
	}
	if j := q.failed[stem]; j != nil {
		c := *j
		return &c
	}
	return nil
}

// list are the summaries being made or waiting, for the sidebar.
func (q *summaries) list() []summaryJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]summaryJob, len(q.jobs))
	for i, j := range q.jobs {
		out[i] = *j
	}
	return out
}

// Summarising reports whether a summary is made or waits, which the end of the app would lose.
func (s *Server) Summarising() bool { return s.summaries.busy() }

// busy reports whether a summary is made or waits.
func (q *summaries) busy() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.jobs) > 0
}

// drop cancels what is made or waits for stem and forgets what failed.
func (q *summaries) drop(stem string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.failed, stem)
	for i, j := range q.jobs {
		if j.Stem == stem {
			j.cancel()
			q.jobs = append(q.jobs[:i:i], q.jobs[i+1:]...)
			return
		}
	}
}

func (q *summaries) set(j *summaryJob, change func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	change()
}

// summaryAction handles POST /api/summary/{make,cancel,remove,restore}?stem=…, and /api/summary/try, which
// asks the user's own server a short question.
func (s *Server) summaryAction(w http.ResponseWriter, r *http.Request) {
	what := strings.TrimPrefix(r.URL.Path, "/api/summary/")
	if what == "try" {
		s.summaryTry(w, r)
		return
	}
	stem, ok := s.stemPost(w, r)
	if !ok {
		return
	}
	switch what {
	case "make":
		if _, err := s.summaryBy(prefs.Load(s.cfg.DataDir)); err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
		s.summaryStart(stem)
	case "cancel":
		s.summaries.drop(stem)
	case "remove":
		if err := summary.Remove(s.cfg.DataDir, stem); err != nil {
			fail(w, 500, err)
			return
		}
	case "restore":
		if err := summary.Restore(s.cfg.DataDir, stem); err != nil {
			fail(w, 500, err)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	s.summaryState(w, stem)
}

func (s *Server) summaryStart(stem string) {
	q := &s.summaries
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.Stem == stem {
			return
		}
	}
	delete(q.failed, stem)
	ctx, cancel := context.WithCancel(context.Background())
	q.jobs = append(q.jobs, &summaryJob{Stem: stem, Status: "waiting", ctx: ctx, cancel: cancel})
	if !q.running {
		q.running = true
		go s.summaryWork()
	}
}

// summaryWork makes the waiting summaries one after the other.
func (s *Server) summaryWork() {
	q := &s.summaries
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		j := q.jobs[0]
		q.mu.Unlock()

		err := s.summarise(j)
		if err != nil && j.ctx.Err() == nil {
			log.Printf("summary of %q: %v", j.Stem, err)
		}

		q.mu.Lock()
		canceled := j.ctx.Err() != nil
		j.cancel()
		if err != nil && !canceled {
			j.Status = "failed"
			if errors.Is(err, llm.ErrNotInstalled) {
				_, err = s.summaryBy(prefs.Load(s.cfg.DataDir))
			}
			if j.ErrorMsg = msg.Of(err); j.ErrorMsg == nil {
				j.ErrorMsg = msg.New("summary.failed", "Die Zusammenfassung ist nicht gelungen: {error}", "error", err)
			}
			j.Error = j.ErrorMsg.Error()
			if q.failed == nil {
				q.failed = map[string]*summaryJob{}
			}
			q.failed[j.Stem] = j
		}
		if len(q.jobs) > 0 && q.jobs[0] == j { // cancelled, it is gone already
			q.jobs = q.jobs[1:]
		}
		q.mu.Unlock()
	}
}

func (s *Server) summarise(j *summaryJob) error {
	q := &s.summaries
	p := prefs.Load(s.cfg.DataDir)
	name, err := s.summaryBy(p)
	if err != nil {
		return err
	}
	turns, err := s.transcript(j.Stem)
	if errors.Is(err, results.ErrNoTranscript) {
		return msg.New("summary.noTranscript", "Die Aufnahme hat noch kein Transkript.")
	} else if err != nil {
		return err
	}
	if err := s.awaitLive(j.ctx); err != nil {
		return err
	}
	loaded := p.SummaryServer || s.cfg.Filter.Loaded()
	q.set(j, func() {
		j.Status, j.Started = "running", float64(time.Now().UnixMilli())/1000
		if !loaded {
			j.Status = "loading"
		}
	})
	ask := summary.OnComputer(s.cfg.Filter)
	if p.SummaryServer {
		ask = summary.OnServer(p.SummaryAPI)
	}
	lang := summary.Language(turns)
	text, err := summary.Make(j.ctx, func(ctx context.Context, system, user string, n int, report func(read, written float64)) (string, error) {
		if err := s.awaitLive(ctx); err != nil { // between the parts of a long one
			return "", err
		}
		return ask(ctx, system, user, n, report)
	}, turns, summary.Options{Language: summary.LanguageName(lang), Progress: func(f float64) {
		q.set(j, func() { j.Status, j.Progress = "running", f })
	}})
	switch {
	case errors.Is(err, summary.ErrNoText):
		return msg.New("summary.tooShort", "Das Transkript ist zu kurz für eine Zusammenfassung.")
	case errors.Is(err, summary.ErrNoAnswer):
		return msg.New("summary.noAnswer", "Die Antwort des Sprachmodells enthielt keine Zusammenfassung. Versuche es noch einmal.")
	case errors.Is(err, summary.ErrTooLong):
		return msg.New("summary.tooLong", "Das Sprachmodell kann nur sehr kurze Texte auf einmal lesen. Stelle auf dem Server mehr Kontext ein.")
	case err != nil:
		return err
	case j.ctx.Err() != nil:
		return j.ctx.Err()
	}
	return summary.Save(s.cfg.DataDir, j.Stem, &summary.Saved{Text: text, Model: name, Made: time.Now().Unix(),
		Language: lang, Of: summary.Fingerprint(turns)})
}

// awaitLive waits while a live recording runs, which has the computer first (as in the queue).
func (s *Server) awaitLive(ctx context.Context) error {
	for {
		if s.Live == nil || s.Live.Recording() == nil {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// summaryTry asks the user's own server as it stands in the settings for a summary of two
// sentences, so that a wrong address shows there and not at the first recording.
func (s *Server) summaryTry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1<<16))
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	answer, err := summary.OnServer(prefs.Load(s.cfg.DataDir).SummaryAPI)(ctx, "Answer with a JSON object.",
		`Answer with {"overview": "It works."}`, 50, func(float64, float64) {})
	if err == nil {
		if _, ok := summary.Parse(answer); !ok {
			err = summary.ErrNoAnswer
		}
	}
	switch {
	case errors.Is(err, summary.ErrNoAnswer), errors.Is(err, summary.ErrTooLong):
		err = msg.New("summary.noAnswer", "Die Antwort des Sprachmodells enthielt keine Zusammenfassung. Versuche es noch einmal.")
	case errors.Is(err, context.DeadlineExceeded):
		err = msg.New("summary.unreachable", "Der eigene Server ist nicht erreichbar: {error}", "error", "timeout")
	}
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
