// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import "github.com/moliri-app/transcribe/internal/prefs"

// „Meine Stimme“ in the settings: the user's own words, what they are heard as, and spoken
// punctuation (pipeline/voice.go). All count from the next recording on.

func voiceMsg(p prefs.Prefs) map[string]any {
	words := p.LiveWords
	if words == nil {
		words = []string{}
	}
	heard := p.LiveHeard
	if heard == nil {
		heard = map[string][]string{}
	}
	return map[string]any{"type": "voice", "words": words, "heard": heard, "commands": !p.LiveNoCommands}
}

// Order is where a change stands among those its page sent. Requests may overtake each other, and
// each carries the whole state: one that arrives after a later one of its page is out of date. The
// zero Order, of programs that send none, is never out of date.
type Order struct {
	Page string `json:"page"`
	Nr   int    `json:"nr"`
}

// SetWords keeps the user's own words, with what some of them are heard as (nil leaves that as it
// is), and has recognition loaded with them. It returns the voice settings as they are then.
func (h *Hub) SetWords(words []string, heard map[string][]string, o Order) (map[string]any, error) {
	return h.setVoice("words", o, func(p *prefs.Prefs) {
		p.LiveWords = words
		if heard != nil {
			p.LiveHeard = heard
		}
	})
}

// SetCommands switches spoken punctuation on or off. It returns the voice settings as they are then.
func (h *Hub) SetCommands(on bool, o Order) (map[string]any, error) {
	return h.setVoice("commands", o, func(p *prefs.Prefs) { p.LiveNoCommands = !on })
}

// setVoice makes one change after the other, so the pages hear of them in the order they were
// saved, and leaves out what is out of date.
func (h *Hub) setVoice(kind string, o Order, change func(*prefs.Prefs)) (map[string]any, error) {
	h.voiceMu.Lock()
	defer h.voiceMu.Unlock()
	from := kind + " " + o.Page
	if o.Page != "" && o.Nr <= h.voiceNr[from] {
		return h.voiceLocked(prefs.Load(h.dataDir)), nil
	}
	p, err := prefs.Update(h.dataDir, change)
	if err != nil {
		return nil, err
	}
	if o.Page != "" {
		h.voiceNr[from] = o.Nr
	}
	h.voiceRev++
	m := h.voiceLocked(p)
	h.broadcast(m)
	if kind == "words" {
		h.Warm() // the recognizers favour them
	}
	return m, nil
}

// voiceLocked is voiceMsg with its revision, by which a page tells the newer of two. It expects
// h.voiceMu held.
func (h *Hub) voiceLocked(p prefs.Prefs) map[string]any {
	m := voiceMsg(p)
	m["rev"] = h.voiceRev
	return m
}

// SetConsent switches the reminder to ask for consent before the system audio is recorded.
func (h *Hub) SetConsent(on bool) error {
	p, err := prefs.Update(h.dataDir, func(p *prefs.Prefs) { p.LiveNoConsent = !on })
	if err != nil {
		return err
	}
	h.broadcast(map[string]any{"type": "consent", "on": !p.LiveNoConsent})
	return nil
}
