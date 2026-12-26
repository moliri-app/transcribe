// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package prefs

import (
	"syscall"
	"testing"
	"time"
)

// Some programs keep others even from reading a file they have open. The settings must not be taken
// for missing then: the change would be saved on top of the defaults, and everything else lost.
func TestUpdateWhileAnotherProgramLocks(t *testing.T) {
	dir := t.TempDir()
	if _, err := Update(dir, func(p *Prefs) { p.LiveWords = []string{"Moliri"} }); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(path(dir))
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { syscall.CloseHandle(h) })
	if _, err := Update(dir, func(p *Prefs) { p.LiveWords = append(p.LiveWords, "Obeya") }); err != nil {
		t.Error(err)
	}
	if p := Load(dir); len(p.LiveWords) != 2 {
		t.Errorf("kept: %v", p.LiveWords)
	}
}
