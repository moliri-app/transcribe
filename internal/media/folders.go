// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package media

import (
	"crypto/sha1"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/prefs"
)

// Recordings in a connected folder (prefs.Folders) stay where they are. The app knows each by a
// name of its own, "~<hash of its path>~<file name>", which stands for a file in audio/ everywhere
// else: in the queue, under results/ and in the addresses of the pages.

// Linked is a recording in a connected folder.
type Linked struct {
	Name   string // the app's name for it (LinkedName)
	Path   string // where it is
	Folder string // the connected folder it is in
	Dir    string // the subfolder of Folder it is in, with "/" between folders; "" at the top

	// The file as the walk of the folder saw it: listing thousands of them needs no look at each.
	Size  int64 `json:",omitempty"`
	Mod   int64 `json:",omitempty"` // last changed, unix nanoseconds; 0 in a listing kept by an older version
	Birth int64 `json:",omitempty"` // created, unix seconds; 0 where the system does not say
}

const hashLen = 10

// LinkedName is the app's name for the recording at path.
func LinkedName(path string) string {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	sum := sha1.Sum([]byte(key))
	return "~" + hex.EncodeToString(sum[:])[:hashLen] + "~" + filepath.Base(path)
}

// IsLinked reports whether name (or a stem) is the name of a recording in a connected folder.
func IsLinked(name string) bool {
	if len(name) < hashLen+3 || name[0] != '~' || name[hashLen+1] != '~' {
		return false
	}
	_, err := hex.DecodeString(name[1 : hashLen+1])
	return err == nil
}

// Title is how the pages name the recording of a stem: a linked one by its file name.
func Title(stem string) string {
	if IsLinked(stem) {
		return stem[hashLen+2:]
	}
	return stem
}

// skipDir reports whether a folder below a connected one is not searched for recordings: hidden
// ones, and the data folder of the app (a folder next to the EXE holds it).
func skipDir(path, name, dataDir string) bool {
	return strings.HasPrefix(name, ".") || prefs.SamePath(path, dataDir)
}

// MaxLinked is how many files the connected folders give at most, together, so that connecting a
// whole drive by mistake does not stall the library. Which folders had more, LeftOut says.
const MaxLinked = 20000

// maxLinked is MaxLinked; tests set it lower.
var maxLinked = MaxLinked

type scan struct {
	at      time.Time
	key     string
	items   []Linked
	leftOut []string         // the folders with more files than were taken
	byName  map[string]int32 // the place in items of each name
	byStem  map[string]int32 // and of each stem
}

func newScan(at time.Time, key string, items []Linked, leftOut []string) scan {
	s := scan{at, key, items, leftOut, make(map[string]int32, len(items)), make(map[string]int32, len(items))}
	for i, l := range items {
		s.byName[l.Name] = int32(i)
		if stem := Stem(l.Name); !has(s.byStem, stem) {
			s.byStem[stem] = int32(i)
		}
	}
	return s
}

func has[V any](m map[string]V, k string) bool { _, ok := m[k]; return ok }

var (
	scanMu sync.Mutex // guards scans, rescans and forgets
	scans  = map[string]scan{}
	// rescans are the data dirs whose listing is being renewed in the background
	rescans = map[string]bool{}
	// forgets counts the calls of Forget per data dir, so that a listing begun before one is not kept
	forgets = map[string]int{}
	// walkMu lets one walk of the folders run at a time: who waits for a listing takes the one
	// another just made
	walkMu sync.Mutex
	// kept are the data dirs whose listing from the last run was looked for already: it is taken
	// only for the first listing, never after Forget
	kept = map[string]bool{}
)

// listing is the last listing of the folders, kept in <data>/cache/folders.json: the first listing
// after a start gives it at once and walks the folders in the background, which on a big or slow
// folder takes long.
type listing struct {
	Key     string   `json:"key"`
	Items   []Linked `json:"items"`
	LeftOut []string `json:"leftOut,omitempty"`
}

func listingPath(dataDir string) string { return filepath.Join(dataDir, "cache", "folders.json") }

// fresh is how long a listing is given as it is. An older one is still given at once (a walk of a
// large folder, such as Downloads, can take seconds while a transcription keeps the computer
// busy, and the library, the queue and every file the pages load ask for it), and renewed in the
// background for the next one to ask.
const fresh = 2 * time.Second

// LinkedIn lists the recordings in the connected folders, also in their subfolders. Only the first
// listing, or the first after the folders changed or Forget, waits for the folders to be walked;
// the first after a start not even then, when the last run kept its listing.
func LinkedIn(dataDir string) []Linked { return linked(dataDir).items }

// LeftOut are the connected folders that hold more files than the library takes (MaxLinked), as
// the last listing found them; it never waits for a walk.
func LeftOut(dataDir string) []string {
	scanMu.Lock()
	defer scanMu.Unlock()
	return scans[dataDir].leftOut
}

func linked(dataDir string) scan {
	folders := prefs.Load(dataDir).Folders
	key := strings.Join(folders, "\x00")
	scanMu.Lock()
	if _, ok := scans[dataDir]; !ok && !kept[dataDir] {
		kept[dataDir] = true
		var l listing
		if fileutil.ReadJSON(listingPath(dataDir), &l) == nil && l.Key == key {
			scans[dataDir] = newScan(time.Time{}, key, l.Items, l.LeftOut) // as old as can be: walked again at once
		}
	}
	if s, ok := scans[dataDir]; ok && s.key == key {
		if time.Since(s.at) >= fresh && !rescans[dataDir] {
			rescans[dataDir] = true
			go func() {
				defer func() {
					scanMu.Lock()
					delete(rescans, dataDir)
					scanMu.Unlock()
				}()
				rescan(dataDir, folders, key, time.Time{})
			}()
		}
		scanMu.Unlock()
		return s
	}
	scanMu.Unlock()
	return rescan(dataDir, folders, key, time.Now())
}

// rescan walks folders and keeps the listing, unless Forget was called meanwhile. With since, it
// first takes a listing made by another walk that ended after since.
func rescan(dataDir string, folders []string, key string, since time.Time) scan {
	walkMu.Lock()
	defer walkMu.Unlock()
	scanMu.Lock()
	s, ok := scans[dataDir]
	gen := forgets[dataDir]
	scanMu.Unlock()
	if ok && s.key == key && !since.IsZero() && !s.at.Before(since) {
		return s
	}
	items, leftOut := walkFolders(dataDir, folders)
	now := newScan(time.Now(), key, items, leftOut)
	scanMu.Lock()
	keep := forgets[dataDir] == gen
	if keep {
		scans[dataDir] = now
	}
	scanMu.Unlock()
	if keep && (!ok || s.key != key || !slices.Equal(s.items, items) || !slices.Equal(s.leftOut, leftOut)) {
		if b, err := fileutil.JSON(listing{key, items, leftOut}, ""); err == nil {
			_ = fileutil.WriteAtomic(listingPath(dataDir), b)
		}
	}
	return now
}

// walkFolders lists the recordings and images in folders, up to maxLinked, and the folders that
// had more.
func walkFolders(dataDir string, folders []string) (items []Linked, leftOut []string) {
	abs, _ := filepath.Abs(dataDir)
	seen := map[string]bool{}
	for _, folder := range folders {
		_ = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d == nil {
				return nil // a folder that cannot be read (or is gone) gives nothing
			}
			if d.IsDir() {
				if path != folder && skipDir(path, d.Name(), abs) {
					return filepath.SkipDir
				}
				return nil
			}
			if !InLibrary(d.Name()) || strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			dir, _ := filepath.Rel(folder, filepath.Dir(path))
			if dir == "." {
				dir = ""
			}
			name := LinkedName(path)
			if seen[name] { // in a folder connected twice, as itself and below another
				return nil
			}
			if len(items) >= maxLinked {
				leftOut = append(leftOut, folder)
				return fs.SkipAll
			}
			seen[name] = true
			l := Linked{Name: name, Path: path, Folder: folder, Dir: filepath.ToSlash(dir)}
			if st, err := fileInfo(path, d); err == nil {
				l.Size, l.Mod = st.Size(), st.ModTime().UnixNano()
				if b := Birth(st); !b.IsZero() {
					l.Birth = b.Unix()
				}
			}
			items = append(items, l)
			return nil
		})
	}
	return items, leftOut
}

// fileInfo is what the walk knows of the file already (on Windows without asking for it again), or
// for a link, of the file it leads to.
func fileInfo(path string, d fs.DirEntry) (fs.FileInfo, error) {
	if d.Type()&fs.ModeSymlink != 0 {
		return os.Stat(path)
	}
	return d.Info()
}

// Forget drops the kept listing of the connected folders, after they changed: the next one walks
// them again.
func Forget(dataDir string) {
	scanMu.Lock()
	delete(scans, dataDir)
	forgets[dataDir]++
	kept[dataDir] = true
	scanMu.Unlock()
}

// findLinked is the recording in a connected folder whose name or stem is s; looking again once
// if it is new.
func findLinked(dataDir, s string, stem bool) (Linked, bool) {
	for try := range 2 {
		if try == 1 {
			Forget(dataDir)
		}
		sc := linked(dataDir)
		if i, ok := sc.byName[s]; ok {
			return sc.items[i], true
		}
		if i, ok := sc.byStem[s]; ok && stem {
			return sc.items[i], true
		}
	}
	return Linked{}, false
}

// Path is where the recording or image called name is: in audio/ or in a connected folder; "" if
// there is none.
func Path(dataDir, name string) string {
	if name == "" || strings.ContainsAny(name, `/\`) || !InLibrary(name) {
		return ""
	}
	if IsLinked(name) {
		l, _ := findLinked(dataDir, name, false)
		return l.Path
	}
	p := filepath.Join(AudioDir(dataDir), name)
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return ""
	}
	return p
}

// Files are the recordings and images in audio/ and the connected folders at one moment, to look up
// many without going through the folders for each.
type Files struct {
	names  map[string]bool // in audio/
	stems  map[string]bool
	linked scan
}

// FilesIn looks at what there is in dataDir's audio/ and in the connected folders.
func FilesIn(dataDir string) Files {
	f := Files{names: map[string]bool{}, stems: map[string]bool{}, linked: linked(dataDir)}
	entries, _ := os.ReadDir(AudioDir(dataDir))
	for _, e := range entries {
		if !e.IsDir() && InLibrary(e.Name()) {
			f.names[e.Name()], f.stems[Stem(e.Name())] = true, true
		}
	}
	return f
}

// Has reports whether there is a recording or image called name.
func (f Files) Has(name string) bool { return f.names[name] || has(f.linked.byName, name) }

// HasStem reports whether there is a recording or image whose stem is stem.
func (f Files) HasStem(stem string) bool { return f.stems[stem] || has(f.linked.byStem, stem) }

// CountMedia counts the recordings in dir and the folders below it, down to depth levels, up to
// max; skipping hidden folders and the data folder.
func CountMedia(dir, dataDir string, depth, max int) int {
	abs, _ := filepath.Abs(dataDir)
	n := 0
	var walk func(d string, level int)
	walk = func(d string, level int) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if n >= max {
				return
			}
			p := filepath.Join(d, e.Name())
			switch {
			case e.IsDir():
				if level < depth && !skipDir(p, e.Name(), abs) {
					walk(p, level+1)
				}
			case IsMedia(e.Name()) && !strings.HasPrefix(e.Name(), "."):
				n++
			}
		}
	}
	walk(dir, 0)
	return n
}
