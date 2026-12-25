// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/results"
	"github.com/moliri-app/transcribe/internal/voices"
	"github.com/moliri-app/transcribe/pipeline"
)

// Listener makes the voice profile of a speaker in the transcript of stem.
type Listener interface {
	Listen(ctx context.Context, stem string, speaker int) (pipeline.Profile, error)
}

// voicesList handles GET /api/voices: the remembered voices by name and date, for the app's own
// pages. With ?stem= it also names, by speaker, whom that recording's voices were recognised as.
// The profiles themselves never go out.
func (s *Server) voicesList(w http.ResponseWriter, r *http.Request) {
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	stem := r.URL.Query().Get("stem")
	if stem != "" && !validStem(stem) {
		http.Error(w, "bad stem", 400)
		return
	}
	list, err := voices.List(s.cfg.DataDir, stem)
	if err != nil {
		fail(w, 500, err)
		return
	}
	out := map[string]any{"voices": list}
	if stem != "" {
		sug := map[int]string{}
		if len(list) > 0 {
			if sug, err = voices.Suggestions(s.cfg.DataDir, stem, results.Run(s.cfg.DataDir, stem)); err != nil {
				fail(w, 500, err)
				return
			}
		}
		out["suggestions"] = sug
	}
	writeJSON(w, 200, out)
}

// voicesAction handles POST /api/voices/…: remember and decline with {"stem", "speaker", "name"},
// forget?id= and forget-all.
func (s *Server) voicesAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	var in struct {
		Stem    string `json:"stem"`
		Speaker int    `json:"speaker"`
		Name    string `json:"name"`
	}
	what := strings.TrimPrefix(r.URL.Path, "/api/voices/")
	if what == "remember" || what == "decline" {
		if json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in) != nil || !validStem(in.Stem) || in.Speaker < 0 {
			fail(w, 400, "bad request")
			return
		}
	}
	var err error
	switch what {
	case "remember":
		if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len(in.Name) > 200 || s.cfg.Voices == nil {
			fail(w, 400, "bad request")
			return
		}
		var p pipeline.Profile
		if p, err = s.cfg.Voices.Listen(r.Context(), in.Stem, in.Speaker); err == nil {
			err = voices.Remember(s.cfg.DataDir, in.Name, in.Stem, p)
		}
		switch {
		case err == nil:
		case errors.Is(err, voices.ErrTooShort):
			fail(w, 422, msg.New("voices.tooShort", "Von dieser Stimme allein ist hier zu wenig zu hören, um sie später wiederzuerkennen."))
			return
		case errors.Is(err, results.ErrNoTranscript):
			fail(w, 404, msg.New("voices.noTranscript", "Die Aufnahme hat noch kein Transkript."))
			return
		case msg.Of(err) == nil:
			err = msg.New("voices.failed", "Die Stimme konnte nicht gemerkt werden: {error}", "error", err)
		}
	case "decline":
		err = voices.Decline(s.cfg.DataDir, in.Stem, in.Speaker)
	case "forget":
		var found bool
		if found, err = voices.Forget(s.cfg.DataDir, r.URL.Query().Get("id")); err == nil && !found {
			fail(w, 404, "unknown voice "+strconv.Quote(r.URL.Query().Get("id")))
			return
		}
	case "forget-all":
		err = voices.ForgetAll(s.cfg.DataDir)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
