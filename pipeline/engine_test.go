// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"math"
	"testing"

	"github.com/moliri-app/transcribe/audio"
	"github.com/moliri-app/transcribe/sherpa"
)

// A passage with too much text for one decode of Whisper is cut in its longest pause, not in the
// speech closer to the middle, but never so far out that one part is hardly shorter than the whole.
func TestMiddlePause(t *testing.T) {
	x := make([]float32, 23*audio.SR)
	for i := range x {
		x[i] = float32(math.Sin(float64(i) / 5)) // no quiet point anywhere
	}
	speech := func(ivs ...iv) (out []sherpa.Speech) {
		for _, s := range ivs {
			out = append(out, sherpa.Speech{Start: int(s.a * audio.SR), Samples: x[int(s.a*audio.SR):int(s.b*audio.SR)]})
		}
		return out
	}
	for _, c := range []struct {
		speech   []sherpa.Speech
		from, to float64
	}{
		{speech(iv{1, 8}, iv{10, 18}, iv{18.3, 22}), 8.9, 9.1},  // the pause of two seconds
		{speech(iv{0, 2}, iv{6, 12}, iv{12.4, 23}), 12.1, 12.3}, // not the longer one at the start
		{speech(iv{0, 23}), 9.5, 13.5},                          // no pause: near the middle
		{speech(iv{0, 1}, iv{4, 23}), 9.5, 13.5},                // only one at the start
		{nil, 9.5, 13.5},                                        // no speech found
	} {
		if got := middlePause(x, c.speech); got < c.from || got > c.to {
			t.Errorf("cut at %.2f s, want %.1f to %.1f", got, c.from, c.to)
		}
	}
}
