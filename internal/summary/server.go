// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package summary

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/moliri-app/transcribe/internal/llm"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prefs"
)

// DefaultURL is the address the settings suggest: Ollama on this computer.
const DefaultURL = "http://localhost:11434/v1"

// Usable explains what is missing before the user's own server (prefs.Prefs.SummaryAPI) can be
// asked; nil if nothing. A key is not needed everywhere.
func Usable(s prefs.Service) error {
	switch {
	case s.URL == "":
		return msg.New("summary.noURL", "Für den eigenen Server fehlt die Adresse (Einstellungen, Modelle)")
	case s.Model == "":
		return msg.New("summary.noModel", "Für den eigenen Server fehlt das Modell (Einstellungen, Modelle)")
	}
	if u, err := url.Parse(s.URL); err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return msg.New("summary.badURL", "Die Adresse des eigenen Servers muss mit http:// oder https:// beginnen (Einstellungen, Modelle)")
	}
	return nil
}

// serverTimeout bounds one question: a server without a graphics card may take many minutes.
const serverTimeout = 30 * time.Minute

// OnServer asks the user's own server, over the interface most of them speak (OpenAI's chat
// completions: Ollama, LM Studio, vLLM, llama.cpp and the services).
func OnServer(s prefs.Service) Ask {
	return func(ctx context.Context, system, user string, maxTokens int, report func(read, written float64)) (string, error) {
		if err := Usable(s); err != nil {
			return "", err
		}
		body := map[string]any{
			"model":    s.Model,
			"messages": []llm.Message{{Role: "system", Content: system}, {Role: "user", Content: user}},
			"stream":   false,
			// Room for a model that thinks before it answers; what it thinks counts here too.
			"max_tokens":      maxTokens + 3000,
			"response_format": map[string]string{"type": "json_object"},
		}
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens int `json:"prompt_tokens"`
			} `json:"usage"`
		}
		status, said, err := send(ctx, s, body, &out)
		if status == http.StatusBadRequest && mentions(said, "response_format", "max_tokens") {
			// OpenAI's newer models want another name for the bound; some servers know no JSON mode.
			// The question itself asks for JSON.
			delete(body, "response_format")
			delete(body, "max_tokens")
			status, said, err = send(ctx, s, body, &out)
		}
		switch {
		case ctx.Err() != nil:
			return "", ctx.Err()
		case err != nil:
			return "", msg.New("summary.unreachable", "Der eigene Server ist nicht erreichbar: {error}", "error", err)
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			return "", msg.New("summary.refused", "Der eigene Server lehnt den Schlüssel ab (Einstellungen, Modelle)")
		case status == http.StatusBadRequest && mentions(said, "context", "too long", "maximum"), status == http.StatusRequestEntityTooLarge:
			return "", ErrTooLong
		case status == http.StatusNotFound:
			return "", msg.New("summary.notFound", "Der eigene Server kennt die Adresse oder das Modell „{model}“ nicht. {detail}", "model", s.Model, "detail", said)
		case status != http.StatusOK:
			return "", msg.New("summary.serverError", "Der eigene Server meldet einen Fehler ({status}). {detail}", "status", status, "detail", said)
		case len(out.Choices) == 0:
			return "", ErrNoAnswer
		}
		// Ollama cuts a question that is longer than its context (4096 tokens unless set otherwise)
		// at the beginning and says nothing: only the count of what it read tells.
		if n := out.Usage.PromptTokens; n > 0 && n < Tokens(system+user)*6/10 {
			return "", ErrTooLong
		}
		report(1, 1)
		return out.Choices[0].Message.Content, nil
	}
}

func mentions(s string, words ...string) bool {
	s = strings.ToLower(s)
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// send posts a question; said is what the server says of an error.
func send(ctx context.Context, s prefs.Service, body map[string]any, out any) (status int, said string, err error) {
	ctx, cancel := context.WithTimeout(ctx, serverTimeout)
	defer cancel()
	data, err := json.Marshal(body)
	if err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(s.URL, "/")+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return 0, "", err
	}
	req.Close = true // minutes pass between two questions, and the server may be closing the connection by then
	req.Header.Set("Content-Type", "application/json")
	if s.Key != "" {
		req.Header.Set("Authorization", "Bearer "+s.Key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // without the address, which the message need not repeat
		}
		return 0, "", err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return 0, "", err
	}
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, errorText(answer), nil
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return res.StatusCode, "", fmt.Errorf("no JSON: %w", err)
	}
	return res.StatusCode, "", nil
}

// errorText is what a server says of an error: {"error": {"message": …}} or {"error": "…"}, else
// the beginning of its answer.
func errorText(body []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	s := string(body)
	if json.Unmarshal(body, &e) == nil && len(e.Error) > 0 {
		var o struct {
			Message string `json:"message"`
		}
		var plain string
		if json.Unmarshal(e.Error, &o) == nil && o.Message != "" {
			s = o.Message
		} else if json.Unmarshal(e.Error, &plain) == nil {
			s = plain
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + " …"
	}
	return s
}

// Chatter is the language model of the app (llm.Server).
type Chatter interface {
	Chat(ctx context.Context, req llm.Request, progress func(llm.Progress)) (llm.Answer, error)
}

// OnComputer asks the language model on this computer.
func OnComputer(m Chatter) Ask {
	return func(ctx context.Context, system, user string, maxTokens int, report func(read, written float64)) (string, error) {
		a, err := m.Chat(ctx, llm.Request{JSON: true, MaxTokens: maxTokens,
			Messages: []llm.Message{{Role: "system", Content: system}, {Role: "user", Content: user}}},
			func(p llm.Progress) {
				switch {
				case p.Stage == "reading" && p.Total > 0:
					report(float64(p.Done)/float64(p.Total), 0)
				case p.Stage == "writing":
					// a summary is usually half as long as it may be
					report(1, min(1, float64(p.Done)/float64(maxTokens)*2))
				}
			})
		if errors.Is(err, llm.ErrTooLong) {
			return "", ErrTooLong
		}
		return a.Content, err
	}
}
