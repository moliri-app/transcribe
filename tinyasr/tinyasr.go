// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package tinyasr binds TinyASR (https://github.com/dkaraush/tinyasr, Apache-2.0): small speech
// recognition models of one to a few languages each, made for text while somebody speaks, and
// TinyLID, which tells the languages apart. Live transcription and recordings in the languages Parakeet
// does not know run on it (package pipeline).
//
// TinyASR has no builds of its own for the desktop, so its library comes with the program: built by
// build.sh from the commit pinned there, packed into the program (lib/), written to disk once and
// loaded from there, without cgo.
package tinyasr

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/moliri-app/transcribe/fileutil"
)

// SR is the sample rate of all audio (mono float32).
const SR = 16000

// version is the API the functions below are declared for (tinyasr_version).
const version = 10

var (
	loadMu sync.Mutex
	loaded bool

	versionF    func() uint32
	loadFileF   func(asr, vad string, err *byte, n uintptr) uintptr
	freeF       func(m uintptr)
	threadsF    func(m uintptr, n uint32)
	langCountF  func(m uintptr) uint32
	langF       func(m uintptr, i uint32) string
	sessionNewF func(m uintptr, lang string, clock uintptr, beam uint32, lowCPU int32, err *byte, n uintptr) uintptr
	contextF    func(s uintptr, title, description, caption uintptr, score float32)
	pushF       func(s uintptr, pcm *float32, n uintptr) string
	finishF     func(s uintptr) string
	sessFreeF   func(s uintptr)
	fileNewF    func(m uintptr, lang string, beam uint32, err *byte, n uintptr) uintptr
	fileCtxF    func(f uintptr, title, description, caption uintptr, score float32)
	filePushF   func(f uintptr, pcm *float32, n uintptr)
	fileFinishF func(f uintptr)
	fileNextF   func(f uintptr) string
	fileFreeF   func(f uintptr)

	lidLoadF    func(model *byte, n uintptr) uintptr
	lidFreeF    func(m uintptr)
	lidVadF     func(m uintptr, vad *byte, n uintptr) int32
	lidThreadsF func(m uintptr, n uint32)
	lidCountF   func(m uintptr) uint32
	lidLangF    func(m uintptr, i uint32) string
	lidDetectF  func(m uintptr, pcm *float32, n uintptr, candidates string, lang *byte, langLen uintptr, p *float32) int32
)

// Supported reports whether there is a library for this system.
func Supported() bool { return len(packed) > 0 }

// Load writes the library into a folder of its own below dir and loads it, once per process. Where
// dir cannot be written to (a container's models), a temporary folder takes its place.
func Load(dir string) error {
	loadMu.Lock()
	defer loadMu.Unlock()
	if loaded {
		return nil
	}
	if !Supported() {
		return fmt.Errorf("tinyasr: no library for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	path, err := unpack(dir)
	if err != nil {
		return fmt.Errorf("tinyasr: %w", err)
	}
	h, err := open(path)
	if err != nil {
		return fmt.Errorf("tinyasr: %w", err)
	}
	for name, f := range map[string]any{
		"tinyasr_version": &versionF, "tinyasr_load_file": &loadFileF, "tinyasr_free": &freeF,
		"tinyasr_set_threads": &threadsF, "tinyasr_lang_count": &langCountF, "tinyasr_lang": &langF,
		"tinyasr_session_new": &sessionNewF, "tinyasr_session_set_context": &contextF,
		"tinyasr_session_push": &pushF, "tinyasr_session_finish": &finishF, "tinyasr_session_free": &sessFreeF,
		"tinyasr_file_new": &fileNewF, "tinyasr_file_set_context": &fileCtxF, "tinyasr_file_push": &filePushF, "tinyasr_file_finish": &fileFinishF,
		"tinyasr_file_next": &fileNextF, "tinyasr_file_free": &fileFreeF,
		"tinylid_load": &lidLoadF, "tinylid_free": &lidFreeF, "tinylid_set_vad": &lidVadF,
		"tinylid_set_threads": &lidThreadsF, "tinylid_detect": &lidDetectF,
		"tinylid_num_languages": &lidCountF, "tinylid_language": &lidLangF,
	} {
		purego.RegisterLibFunc(f, h, name)
	}
	if v := versionF(); v != version {
		return fmt.Errorf("tinyasr: the library has version %d, not %d", v, version)
	}
	loaded = true
	return nil
}

// unpack gives the library's file, writing it if it is not there as it was packed. Its folder is
// named after its content, so that a new version does not have to replace one that is loaded.
func unpack(dir string) (string, error) {
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return "", err
	}
	lib, err := io.ReadAll(z)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "tinyasr-lib", fmt.Sprintf("%x", sha256.Sum256(lib))[:12], libName)
	if have, err := os.ReadFile(path); err == nil && bytes.Equal(have, lib) {
		return path, nil
	}
	if err := write(path, lib); err == nil {
		return path, nil
	}
	tmp, err := os.MkdirTemp("", "tinyasr") // readable for this user alone
	if err != nil {
		return "", err
	}
	path = filepath.Join(tmp, libName)
	return path, write(path, lib)
}

func write(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return fileutil.Rename(tmp.Name(), path)
}

// message calls f with room for an error's text and gives what it wrote there.
func message(f func(err *byte, n uintptr) uintptr) (uintptr, error) {
	buf := make([]byte, 512)
	h := f(&buf[0], uintptr(len(buf)))
	if h != 0 {
		return h, nil
	}
	text, _, _ := bytes.Cut(buf, []byte{0})
	return 0, errors.New("tinyasr: " + string(text))
}

// Model is a recognition model. Several sessions may use it at once.
type Model struct{ h uintptr }

// Open loads the model file asr (.tzf) with Silero's VAD (v5 or v6, .onnx); its calls run on threads
// threads.
func Open(asr, vad string, threads int) (*Model, error) {
	h, err := message(func(e *byte, n uintptr) uintptr { return loadFileF(asr, vad, e, n) })
	if err != nil {
		return nil, err
	}
	threadsF(h, uint32(max(1, threads)))
	return &Model{h}, nil
}

// Langs are the codes of the model's languages.
func (m *Model) Langs() []string {
	var out []string
	for i := range langCountF(m.h) {
		out = append(out, langF(m.h, i))
	}
	return out
}

func (m *Model) Close() { freeF(m.h) }

// Word is a word recognised, with its times in seconds since the session or the file began. Join: it
// is written without a space before it (Chinese, Japanese).
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Join  bool    `json:"join"`
}

// Heard is what a session made of the audio given to it.
type Heard struct {
	Final   [][]Word // sentences that are done, in order
	Open    []Word   // the words since then, which may still change
	Changed bool     // Open is new
}

type event struct {
	Type              string
	Words, Open, Tail []Word
}

func heard(js string) (h Heard) {
	if js == "" || js == "[]" {
		return h
	}
	var evs []event
	if json.Unmarshal([]byte(js), &evs) != nil {
		return h
	}
	for _, e := range evs {
		mend(e.Words, e.Open, e.Tail)
		switch e.Type {
		case "commit":
			if len(e.Words) > 0 {
				h.Final = append(h.Final, e.Words)
			}
			h.Open, h.Changed = nil, true // what is left of it comes with the next partial
		case "partial":
			h.Open, h.Changed = append(e.Open, e.Tail...), true
		}
	}
	return h
}

// mend takes off the full stop the library sets after „。“: the Japanese model's file does not tell it
// that a sentence ends there.
func mend(lists ...[]Word) {
	for _, ws := range lists {
		for i, w := range ws {
			if t := strings.TrimRight(w.Text, "."); t != w.Text && strings.TrimRight(t, "。！？") != t {
				ws[i].Text = t
			}
		}
	}
}

// Session is live recognition of one language; not safe for concurrent use.
type Session struct{ h uintptr }

// Beam widths for the passes that give the final text.
const (
	BeamDefault = 0 // 4
	Greedy      = 1
)

// Session starts live recognition in lang (Pack.Code).
func (m *Model) Session(lang string, beam int) (*Session, error) {
	h, err := message(func(e *byte, n uintptr) uintptr { return sessionNewF(m.h, lang, 0, uint32(beam), 0, e, n) })
	if err != nil {
		return nil, err
	}
	return &Session{h}, nil
}

// Favor makes the session favour words; score 0 is the library's default.
func (s *Session) Favor(words []string, score float32) { favor(contextF, s.h, words, score) }

func favor(set func(h uintptr, title, description, caption uintptr, score float32), h uintptr, words []string, score float32) {
	if len(words) == 0 {
		return
	}
	text := append([]byte(strings.Join(words, "\n")), 0)
	set(h, uintptr(unsafe.Pointer(&text[0])), 0, 0, score)
	runtime.KeepAlive(text)
}

// Push gives the session the next samples.
func (s *Session) Push(pcm []float32) Heard {
	if len(pcm) == 0 {
		return Heard{}
	}
	return heard(pushF(s.h, &pcm[0], uintptr(len(pcm))))
}

// Finish ends the session: all it heard is final then.
func (s *Session) Finish() Heard { return heard(finishF(s.h)) }

func (s *Session) Close() { sessFreeF(s.h) }

// File recognises pcm as a whole, in lang; it favours words as Session.Favor does.
func (m *Model) File(lang string, beam int, words []string, score float32, pcm []float32) ([]Word, error) {
	if len(pcm) == 0 {
		return nil, nil
	}
	f, err := message(func(e *byte, n uintptr) uintptr { return fileNewF(m.h, lang, uint32(beam), e, n) })
	if err != nil {
		return nil, err
	}
	defer fileFreeF(f)
	favor(fileCtxF, f, words, score)
	filePushF(f, &pcm[0], uintptr(len(pcm)))
	fileFinishF(f)
	var out []Word
	for js := fileNextF(f); js != ""; js = fileNextF(f) {
		var ws []Word
		if err := json.Unmarshal([]byte(js), &ws); err != nil {
			return nil, err
		}
		mend(ws)
		out = append(out, ws...)
	}
	return out, nil
}

// LangID tells which language is spoken; safe for concurrent use.
type LangID struct{ h uintptr }

// OpenLangID loads TinyLID's model file with Silero's VAD, so that it hears only the speech.
func OpenLangID(model, vad string, threads int) (*LangID, error) {
	b, err := os.ReadFile(model)
	if err != nil {
		return nil, err
	}
	v, err := os.ReadFile(vad)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(v) == 0 {
		return nil, errors.New("tinyasr: empty language model")
	}
	h := lidLoadF(&b[0], uintptr(len(b)))
	if h == 0 {
		return nil, fmt.Errorf("tinyasr: %s is no language model", filepath.Base(model))
	}
	if lidVadF(h, &v[0], uintptr(len(v))) != 0 {
		lidFreeF(h)
		return nil, fmt.Errorf("tinyasr: %s is no Silero VAD", filepath.Base(vad))
	}
	lidThreadsF(h, uint32(max(1, threads)))
	return &LangID{h}, nil
}

// Detect gives the one of candidates (codes as in Pack.Code; none: any it knows) spoken in pcm, of
// which it hears the first 30 s of speech, and how sure it is among them. ok is false where nobody
// speaks or it knows none of them.
func (l *LangID) Detect(pcm []float32, candidates ...string) (lang string, p float64, ok bool) {
	if len(pcm) == 0 {
		return "", 0, false
	}
	buf := make([]byte, 64)
	var q float32
	if lidDetectF(l.h, &pcm[0], uintptr(len(pcm)), strings.Join(candidates, ","), &buf[0], uintptr(len(buf)), &q) != 1 {
		return "", 0, false
	}
	b, _, _ := bytes.Cut(buf, []byte{0})
	return string(b), float64(q), true
}

// Langs are the codes of the languages it tells apart.
func (l *LangID) Langs() []string {
	var out []string
	for i := range lidCountF(l.h) {
		out = append(out, lidLangF(l.h, i))
	}
	return out
}

// Knows reports whether it can tell lang (by the app's code), whatever the spelling or variant.
func (l *LangID) Knows(lang string) bool {
	base, _, _ := strings.Cut(Code(lang), "-")
	return slices.ContainsFunc(l.Langs(), func(c string) bool {
		b, _, _ := strings.Cut(c, "-")
		return b == base
	})
}

func (l *LangID) Close() { lidFreeF(l.h) }
