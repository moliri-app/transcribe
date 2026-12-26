// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package fileutil has the small file helpers every part of the app shares.
package fileutil

import (
	"bytes"
	"encoding/json"
	"hash/maphash"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// patience is how long ReadFile, Rename and Remove wait for a file that another program or another
// part of the app has open.
const patience = time.Second

// patiently runs f again while it fails because the file is in use. Windows neither replaces nor
// deletes a file somebody has open, be it only for the moment a virus scanner or the search index
// looks at it. It reports a file that stays in use, or the rights to it that are missing (Windows
// does not tell the two apart), after the time given.
func patiently(within time.Duration, f func() error) error {
	end := time.Now().Add(within)
	wait := time.Millisecond
	for {
		err := f()
		if err == nil || !inUse(err) || !time.Now().Add(wait).Before(end) {
			return err
		}
		time.Sleep(wait)
		wait = min(2*wait, 50*time.Millisecond)
	}
}

// ReadFile is os.ReadFile, but waits a moment for a file others are kept from reading.
func ReadFile(path string) (b []byte, err error) {
	err = patiently(patience, func() error {
		b, err = os.ReadFile(path)
		return err
	})
	return b, err
}

// Rename is os.Rename, but waits a moment for a file in use.
func Rename(from, to string) error {
	return RenameWithin(patience, from, to)
}

// RenameWithin is Rename with another time to wait.
func RenameWithin(within time.Duration, from, to string) error {
	return patiently(within, func() error { return os.Rename(from, to) })
}

// Remove is os.Remove, but waits a moment for a file in use.
func Remove(path string) error {
	return patiently(patience, func() error { return os.Remove(path) })
}

// writing lets one WriteAtomic at a time write a path: two would share the file beside it. Paths
// are spread over a fixed number of locks.
var (
	writing [64]sync.Mutex
	seed    = maphash.MakeSeed()
)

// WriteAtomic writes data next to path and renames it into place, so readers never see a half-written file.
func WriteAtomic(path string, data []byte) error {
	mu := &writing[maphash.String(seed, filepath.Clean(path))%uint64(len(writing))]
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// JSON encodes like Python's json.dumps(ensure_ascii=False): no HTML escaping. indent "" = compact.
func JSON(v any, indent string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// WriteJSON writes v atomically, indented by one space like the Python version.
func WriteJSON(path string, v any) error {
	b, err := JSON(v, " ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, b)
}

// ReadJSON decodes path into v; a missing file is reported as os.ErrNotExist.
func ReadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
