// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/prefs"
)

// The first listing after a start is the one the last run kept, without waiting for the walk;
// the walk then renews it in the background.
func TestListingKeptForTheNextStart(t *testing.T) {
	data, folder := t.TempDir(), t.TempDir()
	if _, err := prefs.Update(data, func(p *prefs.Prefs) { p.Folders = []string{folder} }); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(folder, "a.mp3"), nil, 0o644)
	if got := LinkedIn(data); len(got) != 1 {
		t.Fatalf("first listing: %v", got)
	}
	if _, err := os.Stat(listingPath(data)); err != nil {
		t.Fatal("listing not kept:", err)
	}

	// a new run: a.mp3 is gone, but the kept listing comes first
	_ = os.Remove(filepath.Join(folder, "a.mp3"))
	scanMu.Lock()
	delete(scans, data)
	delete(kept, data)
	scanMu.Unlock()
	if got := LinkedIn(data); len(got) != 1 || got[0].Name != LinkedName(filepath.Join(folder, "a.mp3")) {
		t.Fatalf("kept listing: %v", got)
	}
	// after Forget, never the kept one again
	Forget(data)
	if got := LinkedIn(data); len(got) != 0 {
		t.Fatalf("after Forget: %v", got)
	}
}

// A folder with more files than the library takes says so; the others are listed with their size
// and date, so nobody has to look at each.
func TestLeftOut(t *testing.T) {
	defer func(n int) { maxLinked = n }(maxLinked)
	maxLinked = 3
	d, small, big := t.TempDir(), t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(small, "one.mp3"), []byte("abc"), 0o644)
	for _, n := range []string{"1.png", "2.png", "3.png"} {
		_ = os.WriteFile(filepath.Join(big, n), []byte("x"), 0o644)
	}
	if _, err := prefs.Update(d, func(p *prefs.Prefs) { p.Folders = []string{small, big} }); err != nil {
		t.Fatal(err)
	}
	items := LinkedIn(d)
	if len(items) != 3 || items[0].Size != 3 || time.Since(time.Unix(0, items[0].Mod)) > time.Minute {
		t.Errorf("listing: %+v", items)
	}
	if out := LeftOut(d); len(out) != 1 || out[0] != big {
		t.Errorf("left out: %v", out)
	}
	f := FilesIn(d)
	if !f.Has(items[0].Name) || !f.HasStem(Stem(items[0].Name)) || f.Has("one.mp3") {
		t.Error("FilesIn does not know the listing")
	}
}
