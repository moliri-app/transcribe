// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package live

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/prefs"
)

// writeTone writes a tone of that many seconds to path and returns it as a recording of the file
// gives it.
func writeTone(t *testing.T, path string, hz float64, seconds int) []float32 {
	t.Helper()
	w, err := createWav(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write(tone(hz, SR, SR*seconds)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return s16le(b[44:])
}

// recordLimit is how long recordUntil waits for the sound it needs. On a busy computer ffmpeg alone
// can take more than ten seconds to start.
const recordLimit = 60 * time.Second

// recordUntil runs capture until enough says that what it handed out so far will do, or for
// recordLimit, and returns that. The checks on it are the caller's: they also tell what is missing
// when the limit ended the recording.
func recordUntil(t *testing.T, source string, enough func(pcm, mic, sys []float32) bool) (pcm, mic, sys []float32) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), recordLimit)
	defer cancel()
	var mu sync.Mutex
	done := false
	err := capture(ctx, source, "", func(p, m, s []float32) {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return // handed out while the recording ends
		}
		if len(p) != SR/10 || (m != nil && len(m) != len(p)) || (s != nil && len(s) != len(p)) {
			t.Errorf("pieces of %d, %d, %d samples; want 100 ms", len(p), len(m), len(s))
		}
		pcm, mic, sys = append(pcm, p...), append(mic, m...), append(sys, s...)
		if enough(pcm, mic, sys) {
			done = true
			cancel()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return
}

// last is the end of pcm, n samples long, or all of it if it is shorter.
func last(pcm []float32, n int) []float32 { return pcm[max(0, len(pcm)-n):] }

// checkNothingLost checks that got is played from its start, in order: between its 100 ms pieces
// there may be silence (a source that starts late or stalls), but none of them may be missing.
func checkNothingLost(t *testing.T, name string, got, played []float32) {
	t.Helper()
	silence := make([]float32, SR/10)
	next := 0
	for i := 0; i+SR/10 <= len(got); i += SR / 10 {
		p := got[i : i+SR/10]
		if slices.Equal(p, silence) {
			continue
		}
		if next+SR/10 > len(played) || !slices.Equal(p, played[next:next+SR/10]) {
			t.Errorf("%s: what was recorded at %.1f s is not what was played at %.1f s", name, float64(i)/SR, float64(next)/SR)
			return
		}
		next += SR / 10
	}
}

func TestBothSourcesAreMixed(t *testing.T) {
	if _, err := exec.LookPath(media.Tool("ffmpeg")); err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	// the tones last as long as a recording may, and no two 100 ms of one are alike for a long time
	seconds := int(recordLimit/time.Second) + 1
	micTone := writeTone(t, filepath.Join(dir, "mic.wav"), 440.13, seconds)
	sysTone := writeTone(t, filepath.Join(dir, "system.wav"), 1000.17, seconds)
	t.Setenv("TRANSCRIBE_LIVE_INPUT", filepath.Join(dir, "mic.wav"))
	t.Setenv("TRANSCRIBE_LIVE_SYSTEM_INPUT", filepath.Join(dir, "system.wav"))

	// Either source may start seconds after the other, and silence stands in for one that stalls:
	// so wait for two seconds in which both are there.
	const window = 2 * SR
	loud := func(pcm []float32) bool { return len(pcm) >= window && rms(last(pcm, window)) >= 0.3 }
	pcm, mic, sys := recordUntil(t, SourceBoth, func(_, mic, sys []float32) bool { return loud(mic) && loud(sys) })
	if !loud(mic) {
		t.Errorf("microphone: %d samples, RMS %.3f at the end", len(mic), rms(last(mic, window)))
	}
	if !loud(sys) {
		t.Errorf("system sound: %d samples, RMS %.3f at the end", len(sys), rms(last(sys, window)))
	}
	for i := range pcm {
		if pcm[i] != mic[i]+sys[i] {
			t.Fatalf("sample %d: %v is not %v + %v", i, pcm[i], mic[i], sys[i])
		}
	}
	checkNothingLost(t, "microphone", mic, micTone)
	checkNothingLost(t, "system sound", sys, sysTone)

	_, mic, sys = recordUntil(t, SourceSystem, func(_, _, sys []float32) bool { return len(sys) >= SR })
	if mic != nil || len(sys) < SR || rms(sys) < 0.3 {
		t.Errorf("system sound alone: %d samples of the microphone, %d of the system (RMS %.3f)", len(mic), len(sys), rms(sys))
	}
	checkNothingLost(t, "system sound alone", sys, sysTone)
}

// stepper is a recorder for mix that hands out a piece each time the test says so.
type stepper struct {
	step chan []float32
	done chan struct{}
}

func newStepper() *stepper { return &stepper{make(chan []float32), make(chan struct{})} }

func (s *stepper) record(ctx context.Context, piece func([]float32)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case p := <-s.step:
			piece(p)
			s.done <- struct{}{}
		}
	}
}

func (s *stepper) give(p []float32) {
	s.step <- p
	<-s.done
}

// A microphone that gives no sound for longer than the mix used to wait (a Bluetooth headset that
// stalls) loses nothing of the system sound: it goes on with silence for the microphone, in order,
// and the log tells.
func TestMixKeepsTheSystemSoundWhileTheMicrophoneStalls(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	mic, sys := newStepper(), newStepper()
	ctx, cancel := context.WithCancel(context.Background())
	var pcm, micOut, sysOut []float32
	done := make(chan error)
	go func() {
		done <- mix(ctx, mic.record, sys.record, func(p, m, s []float32) {
			pcm, micOut, sysOut = append(pcm, p...), append(micOut, m...), append(sysOut, s...)
		})
	}()

	// the system sound counts its samples, in pieces of 10 ms; the microphone gives -1
	next := float32(0)
	system := func(pieces int) {
		for range pieces {
			p := make([]float32, SR/100)
			for i := range p {
				next++
				p[i] = next
			}
			sys.give(p)
		}
	}
	speak := func(seconds int) {
		for range seconds * 10 {
			system(10)
			p := make([]float32, SR/10)
			for i := range p {
				p[i] = -1
			}
			mic.give(p)
		}
	}
	speak(3)
	system(1500) // the microphone stalls for 15 s, for longer than the mix used to keep the system sound
	speak(3)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	var got []float32
	for _, v := range sysOut {
		if v != 0 {
			got = append(got, v)
		}
	}
	for i, v := range got {
		if v != float32(i+1) {
			t.Fatalf("system sample %d is %v: the system sound lost some of itself", i+1, v)
		}
	}
	if left := int(next) - len(got); left > mixDelay+SR/10 {
		t.Errorf("%.1f s of the system sound not handed out", float64(left)/SR)
	}
	for i := range pcm {
		if pcm[i] != micOut[i]+sysOut[i] {
			t.Fatalf("sample %d: %v is not %v + %v", i, pcm[i], micOut[i], sysOut[i])
		}
	}
	spoken := 0
	for _, v := range micOut {
		if v == -1 {
			spoken++
		}
	}
	if spoken != 6*SR {
		t.Errorf("%.1f s of the microphone handed out, want 6 s", float64(spoken)/SR)
	}
	for _, want := range []string{"the system audio goes on with silence for it", "the microphone gives sound again"} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("the log does not say %q:\n%s", want, logged.String())
		}
	}
}

// TestLoopback records two seconds of this computer's output; set TRANSCRIBE_TEST_LOOPBACK=1.
// While nothing plays, it is silence, without gaps: once the device has started, the sound comes
// about as fast as time passes.
func TestLoopback(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("TRANSCRIBE_TEST_LOOPBACK") == "" {
		t.Skip("set TRANSCRIBE_TEST_LOOPBACK=1 on Windows")
	}
	var first time.Time
	var took time.Duration
	pcm, _, sys := recordUntil(t, SourceSystem, func(pcm, _, _ []float32) bool {
		if first.IsZero() {
			first = time.Now()
		}
		took = time.Since(first)
		return len(pcm) >= 2*SR
	})
	t.Logf("%d samples in %v, RMS %.4f", len(pcm), took, rms(sys))
	if len(pcm) < 2*SR || took > 3300*time.Millisecond {
		t.Errorf("%d samples in %v after the first ones, want 2 s of them in about that time", len(pcm), took)
	}
}

func TestDictationRecordsTheMicrophone(t *testing.T) {
	if _, err := exec.LookPath(media.Tool("ffmpeg")); err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	writeTone(t, filepath.Join(dir, "mic.wav"), 440, 5)
	writeTone(t, filepath.Join(dir, "system.wav"), 1000, 5)
	t.Setenv("TRANSCRIBE_LIVE_INPUT", filepath.Join(dir, "mic.wav"))
	t.Setenv("TRANSCRIBE_LIVE_SYSTEM_INPUT", filepath.Join(dir, "system.wav"))
	if _, err := prefs.Update(dir, func(p *prefs.Prefs) { p.LiveSource = SourceBoth }); err != nil {
		t.Fatal(err)
	}
	h := NewHub(dir, func(context.Context, string) (Stream, error) { return &fakeStream{}, nil })

	// the Live page records both, a dictation only the microphone
	var mu sync.Mutex
	var finals []string
	l, err := h.Dictate(context.Background(), func(ev Event) {
		if ev.Final {
			mu.Lock()
			finals = append(finals, ev.Text)
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-l.Heard():
	case <-time.After(30 * time.Second): // ffmpeg starts slowly on a busy computer
		t.Fatal("no sound came")
	}
	time.Sleep(1500 * time.Millisecond)
	l.Stop()
	n := h.Note(l.Note())
	if n.Kind != KindDiktat || n.Source != SourceMic || n.Ended == nil {
		t.Errorf("note: kind %q, source %q, ended %v", n.Kind, n.Source, n.Ended)
	}
	mu.Lock()
	if len(finals) == 0 || len(n.Lines) != len(finals) {
		t.Errorf("finals sent: %v, lines kept: %d", finals, len(n.Lines))
	}
	mu.Unlock()

	// while only the system sound is recorded, there is nothing to dictate from
	if _, err := prefs.Update(dir, func(p *prefs.Prefs) { p.LiveSource = SourceSystem }); err != nil {
		t.Fatal(err)
	}
	if err := h.StartDauer(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	defer h.StopDauer()
	if _, err := h.Dictate(context.Background(), func(Event) {}); err != errSystemOnly {
		t.Errorf("dictating during a recording of the system sound: %v", err)
	}
}

// Once the recording on the Live page is stopped, the page is told so last: an older state of the
// microphone, still naming the recording, never comes after it.
func TestStopDauerTellsTheLivePageLast(t *testing.T) {
	if _, err := exec.LookPath(media.Tool("ffmpeg")); err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	writeTone(t, filepath.Join(dir, "mic.wav"), 440, 5)
	t.Setenv("TRANSCRIBE_LIVE_INPUT", filepath.Join(dir, "mic.wav"))
	if err := os.MkdirAll(media.AudioDir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	h := NewHub(dir, func(context.Context, string) (Stream, error) { return &fakeStream{}, nil })
	for range 5 {
		if err := h.StartDauer(context.Background(), true); err != nil {
			t.Fatal(err)
		}
		if err := h.StartDauer(context.Background(), true); err == nil {
			t.Fatal("a second recording started")
		}
		_, updates, cancel := h.Subscribe()
		time.Sleep(300 * time.Millisecond)
		// the button every page has knows of it while it runs
		if r := h.Recording(); r == nil || r.ID != h.micState().Dauer || r.Started.IsZero() {
			t.Fatalf("recording: %+v", r)
		}
		h.StopDauer()
		if r := h.Recording(); r != nil {
			t.Fatalf("still recording %+v once stopped", r)
		}
		if d := h.micState().Dauer; d != "" {
			t.Fatalf("still recording %s once stopped", d)
		}
		last := ""
		for quiet := false; !quiet; {
			select {
			case b := <-updates:
				var m struct {
					Type string
					Mic  MicState
				}
				if json.Unmarshal(b, &m) == nil && m.Type == "mic" {
					last = m.Mic.Dauer
				}
			case <-time.After(300 * time.Millisecond):
				quiet = true
			}
		}
		cancel()
		if last != "" {
			t.Fatalf("the Live page was told last that %s still records", last)
		}
	}
}
