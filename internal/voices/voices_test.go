// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package voices

import (
	"errors"
	"math"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/pipeline"
)

// at is a voice at an angle: two of them are alike by the cosine of the angle between them.
func at(degrees, seconds float64) pipeline.Profile {
	r := degrees * math.Pi / 180
	return pipeline.Profile{Vector: []float32{float32(math.Cos(r)), float32(math.Sin(r))}, Seconds: seconds}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func suggestions(t *testing.T, dir, stem, run string) map[int]string {
	t.Helper()
	m, err := Suggestions(dir, stem, run)
	must(t, err)
	return m
}

func TestRememberAndSuggest(t *testing.T) {
	dir := t.TempDir()
	must(t, Remember(dir, "Anna Berger", "a", at(0, 60)))
	must(t, Remember(dir, "Jan", "a", at(90, 60)))

	// 0 is Anna, 1 is not sure enough, 2 says too little, 3 is between Anna and Jan
	must(t, Compare(dir, "b", "run1", map[int]pipeline.Profile{0: at(-10, 30), 1: at(-50, 30), 2: at(0, 5), 3: at(44, 60)}))
	if got := suggestions(t, dir, "b", "run1"); !reflect.DeepEqual(got, map[int]string{0: "Anna Berger"}) {
		t.Errorf("suggestions %v", got)
	}
	// another transcript took its place (a sidecar from someone else): its speakers are others
	if got := suggestions(t, dir, "b", "run2"); len(got) != 0 {
		t.Errorf("suggestions for a transcript never compared: %v", got)
	}

	// declined, it stays declined, also when the recording is transcribed again
	must(t, Decline(dir, "b", 0))
	must(t, Compare(dir, "b", "run3", map[int]pipeline.Profile{0: at(-10, 30), 1: at(95, 30)}))
	if got := suggestions(t, dir, "b", "run3"); !reflect.DeepEqual(got, map[int]string{1: "Jan"}) {
		t.Errorf("after declining: %v", got)
	}

	// a deleted recording leaves nothing behind but the voices
	must(t, ForgetRecording(dir, "b"))
	if got := suggestions(t, dir, "b", "run3"); len(got) != 0 {
		t.Errorf("a deleted recording is still known: %v", got)
	}
	if l, _ := List(dir, "a"); len(l) != 2 || !l[0].Here || l[0].Name != "Anna Berger" {
		t.Errorf("voices %+v", l)
	}
}

// The same name again is the same voice, learnt from one more recording: how it sounds there
// counts beside how it sounded before.
func TestLearnFromAnotherRecording(t *testing.T) {
	dir := t.TempDir()
	must(t, Remember(dir, "Anna", "room", at(0, 60)))
	must(t, Remember(dir, " anna ", "phone", at(70, 60)))
	must(t, Remember(dir, "Anna", "phone", at(80, 60))) // again: replaces what it was learnt there
	l, err := List(dir, "")
	must(t, err)
	if len(l) != 1 || l[0].Recordings != 2 || l[0].Name != "Anna" {
		t.Fatalf("voices %+v", l)
	}
	must(t, Compare(dir, "c", "r", map[int]pipeline.Profile{0: at(5, 30), 1: at(85, 30), 2: at(40, 9)}))
	if got := suggestions(t, dir, "c", "r"); !reflect.DeepEqual(got, map[int]string{0: "Anna", 1: "Anna"}) {
		t.Errorf("suggestions %v", got)
	}
}

// On the telephone voices sound more alike: two recordings from it must agree more.
func TestTelephone(t *testing.T) {
	dir := t.TempDir()
	phone := func(degrees float64) pipeline.Profile {
		p := at(degrees, 60)
		p.Narrow = true
		return p
	}
	must(t, Remember(dir, "Anna", "a", phone(0)))
	must(t, Compare(dir, "b", "r", map[int]pipeline.Profile{0: phone(35), 1: phone(25), 2: at(35, 60)}))
	if got := suggestions(t, dir, "b", "r"); !reflect.DeepEqual(got, map[int]string{1: "Anna", 2: "Anna"}) {
		t.Errorf("suggestions %v", got)
	}
}

func TestForget(t *testing.T) {
	dir := t.TempDir()
	must(t, Remember(dir, "Anna", "a", at(0, 60)))
	must(t, Remember(dir, "Jan", "a", at(90, 60)))
	must(t, Compare(dir, "b", "r", map[int]pipeline.Profile{0: at(0, 60), 1: at(90, 60)}))
	l, _ := List(dir, "")
	if ok, err := Forget(dir, l[0].ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if got := suggestions(t, dir, "b", "r"); !reflect.DeepEqual(got, map[int]string{1: "Jan"}) {
		t.Errorf("suggestions %v", got)
	}
	if ok, _ := Forget(dir, "nobody"); ok {
		t.Error("forgot a voice that was not there")
	}
	must(t, ForgetAll(dir))
	if _, err := os.Stat(path(dir)); !os.IsNotExist(err) {
		t.Errorf("voices.json is still there: %v", err)
	}
	if Any(dir) {
		t.Error("still a voice")
	}

	// a file that cannot be read any more is not overwritten by accident, but can be deleted
	must(t, os.WriteFile(path(dir), []byte("{"), 0o600))
	if err := Remember(dir, "Anna", "a", at(0, 60)); err == nil {
		t.Error("wrote over a damaged file")
	}
	must(t, ForgetAll(dir))
	if l, err := List(dir, ""); err != nil || len(l) != 0 {
		t.Error(l, err)
	}
}

func TestTooShort(t *testing.T) {
	dir := t.TempDir()
	if err := Remember(dir, "Anna", "a", at(0, 9)); !errors.Is(err, ErrTooShort) {
		t.Errorf("%v", err)
	}
	if err := Remember(dir, "Anna", "a", pipeline.Profile{Seconds: 60}); !errors.Is(err, ErrTooShort) {
		t.Errorf("%v", err)
	}
	if Any(dir) {
		t.Error("remembered it all the same")
	}
}

// On Windows a file another program has open cannot be replaced: the voice is remembered all the same.
func TestRememberWhileAnotherProgramReads(t *testing.T) {
	dir := t.TempDir()
	must(t, Remember(dir, "Anna", "a", at(0, 60)))
	f, err := os.Open(path(dir))
	must(t, err)
	time.AfterFunc(200*time.Millisecond, func() { f.Close() })
	must(t, Remember(dir, "Jan", "a", at(90, 60)))
	if l, _ := List(dir, ""); len(l) != 2 {
		t.Errorf("voices %+v", l)
	}
}
