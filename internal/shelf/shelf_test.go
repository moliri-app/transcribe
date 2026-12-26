// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package shelf

import (
	"os"
	"slices"
	"testing"
)

// Entries that are there but cannot be read are not replaced by the one that changes, nor by none.
func TestChangeUnreadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(path(dir), 0o755); err != nil { // a folder in its place cannot be read on any system
		t.Fatal(err)
	}
	if _, err := UpdateAll(dir, []string{"a"}, func(*Entry) { t.Error("an entry was changed, to be saved") }); err == nil {
		t.Error("UpdateAll: no error")
	}
	if err := Forget(dir, "a"); err == nil {
		t.Error("Forget: no error")
	}
	if _, err := Read(dir); err == nil {
		t.Error("Read: no error")
	}
	if all := All(dir); len(all) != 0 {
		t.Errorf("All: %v", all)
	}
}

// Without a file there is nothing to lose: it is made with the first entry.
func TestUpdateAndForget(t *testing.T) {
	dir := t.TempDir()
	if err := Forget(dir, "a"); err != nil {
		t.Error(err)
	}
	if _, err := UpdateAll(dir, []string{"a", "b"}, func(e *Entry) { e.Tags = []string{"Papier"} }); err != nil {
		t.Fatal(err)
	}
	if err := Forget(dir, "a"); err != nil {
		t.Error(err)
	}
	if all := All(dir); len(all) != 1 || !slices.Equal(all["b"].Tags, []string{"Papier"}) {
		t.Errorf("kept: %v", all)
	}
}
