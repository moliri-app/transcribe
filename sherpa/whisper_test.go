// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package sherpa

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tokens of a text, their characters cut at any byte, come out of sherpa-onnx as the text they
// were, though it takes from each token on its own what is no whole character.
func TestWhisperCharactersAcrossTokens(t *testing.T) {
	// as sherpa-onnx 1.13.8 puts the tokens numbered ids together
	joined := func(tokensFile string, ids []int) string {
		b, err := os.ReadFile(tokensFile)
		if err != nil {
			t.Fatal(err)
		}
		tokens := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			tok, id, _ := strings.Cut(line, " ")
			raw, _ := base64.StdEncoding.DecodeString(tok)
			tokens[id] = strings.ToValidUTF8(string(raw), "")
		}
		var text strings.Builder
		for _, id := range ids {
			text.WriteString(tokens[fmt.Sprint(id)])
		}
		return text.String()
	}
	for _, text := range []string{" Βραδιάζει, είπε ο Φάνης.", " Ґанок і їжак", "月のいい晩でした。麦を研いで", " Grüße, naïve café 😀"} {
		for size := 1; size <= 4; size++ {
			var file strings.Builder
			var ids []int
			for i := 0; i < len(text); i += size {
				ids = append(ids, len(ids))
				fmt.Fprintf(&file, "%s %d\n", base64.StdEncoding.EncodeToString([]byte(text[i:min(i+size, len(text))])), len(ids)-1)
			}
			file.WriteString("= 50256\n") // the last line of Whisper's
			plain := filepath.Join(t.TempDir(), "tokens.txt")
			if err := os.WriteFile(plain, []byte(file.String()), 0o644); err != nil {
				t.Fatal(err)
			}
			if size == 1 && joined(plain, ids) == text {
				t.Fatal("this test loses no characters, so it shows nothing")
			}
			spelled, err := spelledTokens(plain)
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(spelled)
			if got := unspell(joined(spelled, ids)); got != text {
				t.Errorf("tokens of %d bytes: %q, want %q", size, got, text)
			}
		}
	}
	// a character Whisper did not finish is left out, and text of tokens not spelled stays
	if got := unspell(spell([]byte("ουρα\xce"))); got != "ουρα" {
		t.Errorf("%q", got)
	}
	if got := unspell("Βράδυ"); got != "Βράδυ" {
		t.Errorf("%q", got)
	}
}

func TestWhisperCut(t *testing.T) {
	for _, c := range []struct {
		tokens  int
		seconds float64
		cut     bool
	}{{0, 0.1, false}, {30, 10, false}, {58, 10, false}, {59, 10, true}, {60, 10, true}, {175, 29.4, true}, {120, 29.4, false}} {
		if got := whisperCut(Result{Tokens: make([]Token, c.tokens)}, int(c.seconds*16000)); got != c.cut {
			t.Errorf("%d tokens in %.1f s: cut %v", c.tokens, c.seconds, got)
		}
	}
}
