// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package fileutil

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// A file that is held open for a moment, as a virus scanner does, is replaced and deleted all the same.
func TestFileHeldOpenForAMoment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.json")
	hold := func() {
		t.Helper()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(150*time.Millisecond, func() { f.Close() })
	}
	if err := WriteAtomic(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	hold()
	if err := WriteAtomic(path, []byte("new")); err != nil {
		t.Fatal("replacing:", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Errorf("the file holds %q", b)
	}
	hold()
	if err := Remove(path); err != nil {
		t.Fatal("deleting:", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the file is still there:", err)
	}
}

// One that stays open is reported after a while and keeps what it held.
func TestFileThatStaysOpen(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows minds an open file")
	}
	path := filepath.Join(t.TempDir(), "note.json")
	if err := WriteAtomic(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	begun := time.Now()
	if err := WriteAtomic(path, []byte("new")); err == nil {
		t.Error("replaced a file that is open")
	}
	if d := time.Since(begun); d < patience/2 {
		t.Errorf("gave up after %v", d)
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Errorf("the file holds %q", b)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("the file beside it was left:", err)
	}
}

// A failure that waiting does not help is reported at once.
func TestOtherFailuresDoNotWait(t *testing.T) {
	begun := time.Now()
	dir := t.TempDir()
	if err := Rename(filepath.Join(dir, "none"), filepath.Join(dir, "x")); !os.IsNotExist(err) {
		t.Error(err)
	}
	if d := time.Since(begun); d > patience/2 {
		t.Errorf("took %v", d)
	}
}

// Writers of one file do not get into each other's way: each write succeeds and is whole.
func TestWritersOfOneFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.json")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for range 20 {
				if err := WriteAtomic(path, []byte(strings.Repeat(fmt.Sprint(i), 100*(i+1)))); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := int(b[0] - '0'); string(b) != strings.Repeat(fmt.Sprint(n), 100*(n+1)) {
		t.Errorf("mixed up: %q", b)
	}
}
