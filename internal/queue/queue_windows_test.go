// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package queue

import (
	"context"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/jobs"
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

// A _queue.json locked for a moment while the app starts is waited for.
func TestStartWhileAnotherProgramLocks(t *testing.T) {
	d := newData(t, "a.mp3", "b.mp3")
	q := New(d, nil, 0)
	if _, err := q.Add([]string{"a.mp3", "b.mp3"}, nil); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, lock(t, q.path()))
	if l := New(d, nil, 0).List(); len(l) != 2 {
		t.Errorf("after the start: %+v", l)
	}
}

// One locked for longer is read as soon as it can be: its jobs run then, without anyone doing anything.
func TestStartWhileLockedForLong(t *testing.T) {
	d := newData(t, "a.mp3")
	q := New(d, nil, 0)
	if _, err := q.Add([]string{"a.mp3"}, nil); err != nil {
		t.Fatal(err)
	}
	id := q.List()[0].ID
	release := lock(t, q.path())
	defer release()
	q = New(d, func(context.Context, string, string, jobs.Options, jobs.Progress) error { return nil }, 0)
	if l := q.List(); len(l) != 0 {
		t.Fatalf("read while locked: %+v", l)
	}
	ctx, stop := context.WithCancel(context.Background())
	q.Start(ctx)
	defer func() { stop(); q.Wait() }()
	release()
	waitFor(t, q, id, Done)
}
