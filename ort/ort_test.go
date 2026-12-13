// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ort

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRun runs the detection model of PP-OCRv5 on an empty image. It needs an onnxruntime library
// (TRANSCRIBE_ORT_LIB: its folder, e.g. <data>/lib) and the model (TRANSCRIBE_OCR_MODELS: the
// folder holding ch_PP-OCRv5_det_mobile.onnx, e.g. <data>/models/ocr).
func TestRun(t *testing.T) {
	lib, dir := os.Getenv("TRANSCRIBE_ORT_LIB"), os.Getenv("TRANSCRIBE_OCR_MODELS")
	if lib == "" || dir == "" {
		t.Skip("TRANSCRIBE_ORT_LIB and TRANSCRIBE_OCR_MODELS not set")
	}
	rt, err := Load(lib)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("onnxruntime", rt.Version)
	s, err := rt.NewSession(filepath.Join(dir, "ch_PP-OCRv5_det_mobile.onnx"), 2, os.Getenv("TRANSCRIBE_ORT_CUDA") != "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	in := make([]float32, 3*64*96)
	out, shape, err := s.Run(in, []int64{1, 3, 64, 96})
	if err != nil {
		t.Fatal(err)
	}
	if len(shape) != 4 || shape[2] != 64 || shape[3] != 96 || len(out) != 64*96 {
		t.Fatalf("shape %v, %d values", shape, len(out))
	}
	t.Logf("gpu %v, out shape %v", s.GPU, shape)
}

// TestSessionsOnFreshStacks loads the model again and again on new goroutines, from a little
// deeper each time, so that their small stacks grow at every point of the calls into onnxruntime,
// once also inside the call that hands it the address of a variable: every session must come back
// with its input and output (call keeps those variables on the heap). Same variables as TestRun.
func TestSessionsOnFreshStacks(t *testing.T) {
	lib, dir := os.Getenv("TRANSCRIBE_ORT_LIB"), os.Getenv("TRANSCRIBE_OCR_MODELS")
	if lib == "" || dir == "" {
		t.Skip("TRANSCRIBE_ORT_LIB and TRANSCRIBE_OCR_MODELS not set")
	}
	rt, err := Load(lib)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ch_PP-OCRv5_det_mobile.onnx")
	for depth := range 400 {
		errc := make(chan error)
		go func() { errc <- loadAt(rt, path, depth) }()
		if err := <-errc; err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
	}
}

// loadAt loads the model depth small frames down the stack.
//
//go:noinline
func loadAt(rt *Runtime, path string, depth int) error {
	var pad [8]byte
	if depth > 0 {
		err := loadAt(rt, path, depth-1)
		pad[depth%8] = 1
		return err
	}
	s, err := rt.NewSession(path, 1, false)
	if err == nil {
		s.Close()
	}
	return err
}
