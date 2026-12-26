// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package shelf

import (
	"os"
	"sync"
	"syscall"
	"testing"
	"time"
)

// lock keeps others even from reading the file, as some programs do, until release is called.
func lock(t *testing.T, file string) (release func()) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return sync.OnceFunc(func() { syscall.CloseHandle(h) })
}

// A file locked for a moment is waited for, and every other entry is still there afterwards.
func TestChangeWhileAnotherProgramLocks(t *testing.T) {
	dir := t.TempDir()
	if _, err := UpdateAll(dir, []string{"a", "b", "c"}, func(e *Entry) { e.Title = "Interview" }); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, lock(t, path(dir)))
	if _, err := Update(dir, "a", func(e *Entry) { e.Title = "Papierfabrik" }); err != nil {
		t.Error(err)
	}
	time.AfterFunc(200*time.Millisecond, lock(t, path(dir)))
	if err := Forget(dir, "b"); err != nil {
		t.Error(err)
	}
	if all := All(dir); len(all) != 2 || all["a"].Title != "Papierfabrik" || all["c"].Title != "Interview" {
		t.Errorf("kept: %v", all)
	}
}

// One that stays locked keeps what it holds, and the change is reported as failed.
func TestChangeWhileLockedForLong(t *testing.T) {
	dir := t.TempDir()
	if _, err := UpdateAll(dir, []string{"a", "b"}, func(e *Entry) { e.Title = "Interview" }); err != nil {
		t.Fatal(err)
	}
	was, err := os.ReadFile(path(dir))
	if err != nil {
		t.Fatal(err)
	}
	release := lock(t, path(dir))
	defer release()
	if _, err := Update(dir, "a", func(e *Entry) { e.Title = "Papierfabrik" }); err == nil {
		t.Error("Update: no error")
	}
	if err := Forget(dir, "b"); err == nil {
		t.Error("Forget: no error")
	}
	release()
	if b, _ := os.ReadFile(path(dir)); string(b) != string(was) {
		t.Errorf("the file holds %s", b)
	}
}
