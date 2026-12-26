// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import (
	"bytes"
	"testing"
	"time"
)

// A change while a page subscribes reaches it, in the snapshot or after it: a page that opens as a
// recording starts must learn that it runs.
func TestSubscribeMissesNothing(t *testing.T) {
	h := NewHub(t.TempDir(), nil)
	const refused = `"origin":"https://example.org"`
	for i := range 300 {
		h.mu.Lock()
		h.blocked = nil
		h.mu.Unlock()
		done := make(chan struct{})
		go func() {
			defer close(done)
			// spread over the time a subscription takes
			for t0 := time.Now(); time.Since(t0) < time.Duration(i%60)*10*time.Microsecond; {
			}
			h.Refused("https://example.org", "Test")
		}()
		snap, updates, cancel := h.Subscribe()
		<-done
		heard := bytes.Contains(snap, []byte(refused))
		for len(updates) > 0 {
			heard = bytes.Contains(<-updates, []byte(refused)) || heard
		}
		cancel()
		if !heard {
			t.Fatalf("try %d: the change is neither in the snapshot nor after it", i)
		}
	}
}
