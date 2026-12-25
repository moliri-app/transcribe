// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package pipeline

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/moliri-app/transcribe/model"
)

func TestSpeakerPassages(t *testing.T) {
	w := func(a, b float64, spk int) model.Word { return model.Word{Start: a, End: b, Speaker: &spk} }
	fill := w(8.1, 9, 0)
	fill.Fill = true
	words := []model.Word{
		w(0, 1, 0), w(1.2, 2, 0), // together
		w(2.1, 3, 1),           // someone else
		w(3.1, 4, 0),           // 0 again
		w(5, 6, 0),             // after a pause
		{Start: 6.1, End: 6.5}, // nobody's
		w(6.6, 8, 0), fill, w(9.1, 10, 0),
	}
	want := map[int][]Passage{0: {{0, 2}, {3.1, 4}, {5, 6}, {6.6, 8}, {9.1, 10}}, 1: {{2.1, 3}}}
	if got := SpeakerPassages(words); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestProfileWindows(t *testing.T) {
	ws := profileWindows([]Passage{{0, 0.8}, {10, 12}, {20, 32}, {100, 300}})
	total := 0.0
	for _, w := range ws {
		d := w.End - w.Start
		if d < profileShort || d > 1.5*profileWindow {
			t.Errorf("window of %.1f s", d)
		}
		total += d
	}
	if ws[0].Start != 100 || total < profileMax || total > profileMax+profileWindow {
		t.Errorf("%.1f s from %v", total, ws)
	}
	if ws := profileWindows([]Passage{{0, 0.8}, {10, 12}}); !reflect.DeepEqual(ws, []Passage{{10, 12}}) {
		t.Errorf("%v", ws)
	}
}

func TestProfileLike(t *testing.T) {
	a, b := Profile{Vector: normalize([]float32{1, 0})}, Profile{Vector: normalize([]float32{1, 1})}
	if l := a.Like(b); math.Abs(l-math.Sqrt2/2) > 1e-6 {
		t.Errorf("like %f", l)
	}
	if a.Like(Profile{}) != 0 || a.Like(Profile{Vector: []float32{1, 0, 0}}) != 0 {
		t.Error("profiles that do not compare are alike")
	}
}

// What a job returns has no room for a voice profile: Moliri's server, which keeps and sends that
// result, never gets one.
func TestResultHoldsNoProfile(t *testing.T) {
	var walk func(rt reflect.Type, at string, seen map[reflect.Type]bool)
	walk = func(rt reflect.Type, at string, seen map[reflect.Type]bool) {
		if rt == reflect.TypeOf(json.RawMessage{}) || seen[rt] {
			return
		}
		seen[rt] = true
		switch rt.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
			if k := rt.Elem().Kind(); rt.Kind() != reflect.Pointer && (k == reflect.Float32 || k == reflect.Float64) {
				t.Errorf("%s holds a row of numbers", at)
			}
			walk(rt.Elem(), at, seen)
		case reflect.Struct:
			if rt == reflect.TypeOf(Profile{}) {
				t.Errorf("%s holds a voice profile", at)
			}
			for i := range rt.NumField() {
				walk(rt.Field(i).Type, strings.TrimPrefix(at+"."+rt.Field(i).Name, "."), seen)
			}
		}
	}
	walk(reflect.TypeOf(model.Result{}), "", map[reflect.Type]bool{})
}
