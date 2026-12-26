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

// SetWords keeps the user's own words, with what some of them are heard as (nil leaves that as it
// is), and has recognition loaded with them.
func (h *Hub) SetWords(words []string, heard map[string][]string) error {
	p, err := prefs.Update(h.dataDir, func(p *prefs.Prefs) {
		p.LiveWords = words
		if heard != nil {
			p.LiveHeard = heard
		}
	})
	if err != nil {
		return err
	}
	h.broadcast(voiceMsg(p))
	h.Warm() // the recognizers favour them
	return nil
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

// SetCommands switches spoken punctuation on or off.
func (h *Hub) SetCommands(on bool) error {
	p, err := prefs.Update(h.dataDir, func(p *prefs.Prefs) { p.LiveNoCommands = !on })
	if err != nil {
		return err
	}
	h.broadcast(voiceMsg(p))
	return nil
}
