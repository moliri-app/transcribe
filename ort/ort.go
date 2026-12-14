// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package ort binds the few calls of the ONNX Runtime C API (onnxruntime_c_api.h) that run a model
// with float or int64 inputs and float or integer outputs, at runtime via purego (no cgo). The library is the
// onnxruntime of the speech recognition runtime (sherpa-onnx ships it next to its own library), so
// both share one runtime in the process, on the CPU or, in the CUDA build, on the graphics card.
package ort

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// apiVersion is the ORT_API_VERSION asked for: 1.17, older than every runtime the app downloads.
// The table of functions only grows, so the indices below stay valid in newer runtimes.
const apiVersion = 17

// Indices of the functions in struct OrtApi (onnxruntime_c_api.h of 1.17).
const (
	fnGetErrorMessage                = 2
	fnCreateEnv                      = 3
	fnCreateSession                  = 7
	fnRun                            = 9
	fnCreateSessionOptions           = 10
	fnDisableCpuMemArena             = 19
	fnSetSessionGraphOptimization    = 23
	fnSetIntraOpNumThreads           = 24
	fnSetInterOpNumThreads           = 25
	fnSessionGetInputCount           = 30
	fnSessionGetOutputCount          = 31
	fnSessionGetInputName            = 36
	fnSessionGetOutputName           = 37
	fnCreateTensorWithDataAsOrtValue = 49
	fnGetTensorMutableData           = 51
	fnGetTensorElementType           = 60
	fnGetDimensionsCount             = 61
	fnGetDimensions                  = 62
	fnGetTensorTypeAndShape          = 65
	fnCreateCpuMemoryInfo            = 69
	fnAllocatorFree                  = 76
	fnGetAllocatorWithDefaultOptions = 78
	fnReleaseStatus                  = 93
	fnReleaseSession                 = 95
	fnReleaseValue                   = 96
	fnReleaseTensorTypeAndShapeInfo  = 99
	fnReleaseSessionOptions          = 100
	fnAddSessionConfigEntry          = 130
	fnAppendCUDAV2                   = 204
	fnCreateCUDAProviderOptions      = 205
	fnUpdateCUDAProviderOptions      = 206
	fnReleaseCUDAProviderOptions     = 208
)

const (
	loggingError      = 3  // ORT_LOGGING_LEVEL_ERROR
	optimizeAll       = 99 // ORT_ENABLE_ALL
	arenaAllocator    = 1  // OrtArenaAllocator
	memTypeDefault    = 0  // OrtMemTypeDefault
	elementTypeFloat  = 1  // ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT
	elementTypeInt32  = 6  // ONNX_TENSOR_ELEMENT_DATA_TYPE_INT32
	elementTypeInt64  = 7  // ONNX_TENSOR_ELEMENT_DATA_TYPE_INT64
	runtimeLogID      = "transcribe-ocr\x00"
	cudaDefaultDevice = "0"
)

// Runtime is the ONNX Runtime loaded into the process. There is one per process.
type Runtime struct {
	Dir     string // folder of the library
	Version string // e.g. "1.23.2"
	api     uintptr
	env     uintptr
	mem     uintptr
	alloc   uintptr
}

var (
	loadMu sync.Mutex
	loaded *Runtime
)

// Load loads the onnxruntime library of dir (once; later calls return the runtime loaded first,
// whatever dir they name, because a process can hold only one).
func Load(dir string) (*Runtime, error) {
	loadMu.Lock()
	defer loadMu.Unlock()
	if loaded != nil {
		return loaded, nil
	}
	h, err := openLib(dir)
	if err != nil {
		return nil, err
	}
	sym, err := symbol(h, "OrtGetApiBase")
	if err != nil {
		return nil, err
	}
	base, _, _ := purego.SyscallN(sym)
	if base == 0 {
		return nil, errors.New("onnxruntime: OrtGetApiBase returned nothing")
	}
	// struct OrtApiBase { const OrtApi* GetApi(uint32_t); const char* GetVersionString(void); }
	getAPI := *(*uintptr)(unsafe.Pointer(base))
	getVersion := *(*uintptr)(unsafe.Pointer(base + unsafe.Sizeof(uintptr(0))))
	v, _, _ := purego.SyscallN(getVersion)
	rt := &Runtime{Dir: dir, Version: goString(v)}
	rt.api, _, _ = purego.SyscallN(getAPI, apiVersion)
	if rt.api == 0 {
		return nil, fmt.Errorf("onnxruntime %s is older than 1.%d", rt.Version, apiVersion)
	}
	id := []byte(runtimeLogID)
	if err := rt.call(fnCreateEnv, loggingError, uintptr(unsafe.Pointer(&id[0])), uintptr(unsafe.Pointer(&rt.env))); err != nil {
		return nil, fmt.Errorf("onnxruntime: %w", err)
	}
	runtime.KeepAlive(id)
	if err := rt.call(fnCreateCpuMemoryInfo, arenaAllocator, memTypeDefault, uintptr(unsafe.Pointer(&rt.mem))); err != nil {
		return nil, fmt.Errorf("onnxruntime: %w", err)
	}
	if err := rt.call(fnGetAllocatorWithDefaultOptions, uintptr(unsafe.Pointer(&rt.alloc))); err != nil {
		return nil, fmt.Errorf("onnxruntime: %w", err)
	}
	loaded = rt
	return rt, nil
}

// LibPresent reports whether dir holds an onnxruntime library.
func LibPresent(dir string) bool {
	_, err := libPath(dir)
	return err == nil
}

func libPath(dir string) (string, error) {
	var pats []string
	switch runtime.GOOS {
	case "windows":
		pats = []string{"onnxruntime.dll"}
	case "darwin":
		pats = []string{"libonnxruntime.dylib", "libonnxruntime.*.dylib"}
	default:
		pats = []string{"libonnxruntime.so", "libonnxruntime.so.*"}
	}
	for _, p := range pats {
		m, _ := filepath.Glob(filepath.Join(dir, p))
		for _, f := range m {
			if st, err := os.Stat(f); err == nil && !st.IsDir() {
				return f, nil
			}
		}
	}
	return "", fmt.Errorf("no onnxruntime library in %s", dir)
}

func (rt *Runtime) fn(i int) uintptr {
	return *(*uintptr)(unsafe.Pointer(rt.api + uintptr(i)*unsafe.Sizeof(uintptr(0))))
}

// call calls a function of the table that returns an OrtStatus* and turns that into an error.
//
// Callers pass the addresses of their variables as uintptr (&so, &n, &p): go:uintptrescapes moves
// those variables to the heap for the call, as purego.SyscallN does for its own arguments. Without
// it a variable may live on the goroutine's stack, which moves when the call grows the stack, and
// onnxruntime then writes to the old place: a session read back without inputs now and then (seen
// in Moliri's server container, one load in 25).
//
//go:uintptrescapes
func (rt *Runtime) call(i int, args ...uintptr) error {
	st, _, _ := purego.SyscallN(rt.fn(i), args...)
	if st == 0 {
		return nil
	}
	msg, _, _ := purego.SyscallN(rt.fn(fnGetErrorMessage), st)
	err := errors.New(goString(msg))
	purego.SyscallN(rt.fn(fnReleaseStatus), st)
	return err
}

// Session is one model loaded for running.
type Session struct {
	rt      *Runtime
	h       uintptr
	in, out []byte // the names of the first input and output, NUL-terminated
	GPU     bool   // runs on the graphics card
	// Inputs and Outputs are the names of the model's inputs and outputs, in its order.
	Inputs, Outputs []string
	mu              sync.Mutex
}

// NewSession loads the model at path. threads bounds the cores one run uses (0: the runtime's
// default); cuda puts it on the graphics card when the runtime is the CUDA build, else it runs on
// the CPU.
func (rt *Runtime) NewSession(path string, threads int, cuda bool) (*Session, error) {
	return rt.NewSessionWith(path, threads, cuda, nil)
}

// NewSessionWith is NewSession with entries of the session's configuration
// (onnxruntime_session_options_config_keys.h), e.g. "session.disable_quant_qdq": "1".
func (rt *Runtime) NewSessionWith(path string, threads int, cuda bool, config map[string]string) (*Session, error) {
	var so uintptr
	if err := rt.call(fnCreateSessionOptions, uintptr(unsafe.Pointer(&so))); err != nil {
		return nil, err
	}
	defer purego.SyscallN(rt.fn(fnReleaseSessionOptions), so)
	for k, v := range config {
		c := newCStrings(k, v)
		err := rt.call(fnAddSessionConfigEntry, so, c.p[0], c.p[1])
		runtime.KeepAlive(c)
		if err != nil {
			return nil, fmt.Errorf("onnxruntime: %s: %w", k, err)
		}
	}
	if threads > 0 {
		if err := rt.call(fnSetIntraOpNumThreads, so, uintptr(threads)); err != nil {
			return nil, err
		}
	}
	if err := rt.call(fnSetInterOpNumThreads, so, 1); err != nil {
		return nil, err
	}
	// images of every size: an arena would keep the largest one's memory
	if err := rt.call(fnDisableCpuMemArena, so); err != nil {
		return nil, err
	}
	if err := rt.call(fnSetSessionGraphOptimization, so, optimizeAll); err != nil {
		return nil, err
	}
	gpu := cuda && rt.appendCUDA(so) == nil

	p, err := nativePath(path)
	if err != nil {
		return nil, err
	}
	s := &Session{rt: rt, GPU: gpu}
	err = rt.call(fnCreateSession, rt.env, uintptr(p), so, uintptr(unsafe.Pointer(&s.h)))
	runtime.KeepAlive(p)
	if err != nil {
		return nil, fmt.Errorf("onnxruntime: %s: %w", filepath.Base(path), err)
	}
	if s.Inputs, err = s.names(fnSessionGetInputCount, fnSessionGetInputName); err == nil {
		s.Outputs, err = s.names(fnSessionGetOutputCount, fnSessionGetOutputName)
	}
	if err == nil && (len(s.Inputs) == 0 || len(s.Outputs) == 0) {
		err = fmt.Errorf("onnxruntime: %s has no input or no output", filepath.Base(path))
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	s.in, s.out = append([]byte(s.Inputs[0]), 0), append([]byte(s.Outputs[0]), 0)
	return s, nil
}

// appendCUDA asks for the CUDA execution provider; the CPU build of the runtime refuses it.
// Convolution algorithms are chosen by heuristic, not by trying them all: detection sees a new
// image size with every page, and an exhaustive search would run again for each.
func (rt *Runtime) appendCUDA(so uintptr) error {
	var opts uintptr
	if err := rt.call(fnCreateCUDAProviderOptions, uintptr(unsafe.Pointer(&opts))); err != nil {
		return err
	}
	defer purego.SyscallN(rt.fn(fnReleaseCUDAProviderOptions), opts)
	k := newCStrings("device_id", "cudnn_conv_algo_search", "arena_extend_strategy")
	v := newCStrings(cudaDefaultDevice, "HEURISTIC", "kSameAsRequested")
	err := rt.call(fnUpdateCUDAProviderOptions, opts, k.ptr(), v.ptr(), uintptr(len(k.p)))
	runtime.KeepAlive(k)
	runtime.KeepAlive(v)
	if err != nil {
		return err
	}
	return rt.call(fnAppendCUDAV2, so, opts)
}

// names lists the inputs or outputs of the session.
func (s *Session) names(countFn, nameFn int) ([]string, error) {
	var n uintptr
	if err := s.rt.call(countFn, s.h, uintptr(unsafe.Pointer(&n))); err != nil {
		return nil, err
	}
	out := make([]string, 0, n)
	for i := uintptr(0); i < n; i++ {
		var p uintptr
		if err := s.rt.call(nameFn, s.h, i, s.rt.alloc, uintptr(unsafe.Pointer(&p))); err != nil {
			return nil, err
		}
		out = append(out, goString(p))
		_ = s.rt.call(fnAllocatorFree, s.rt.alloc, p)
	}
	return out, nil
}

// Run runs the model on one float tensor of the given shape and returns its first output and the
// output's shape.
func (s *Session) Run(input []float32, shape []int64) ([]float32, []int64, error) {
	out, err := s.run([]Input{{Float: input, Shape: shape}}, [][]byte{s.in}, [][]byte{s.out})
	if err != nil {
		return nil, nil, err
	}
	return out[0].floats()
}

// Input is one tensor of a run: float or int64 values (one of the two) in the given shape.
type Input struct {
	Name  string
	Float []float32
	Int64 []int64
	Shape []int64
}

// Output is one tensor a run gave: float values, or the values of an integer tensor (int32 or
// int64) as int64.
type Output struct {
	Float []float32
	Int64 []int64
	Shape []int64
}

func (o Output) floats() ([]float32, []int64, error) {
	if o.Float == nil && o.Int64 != nil {
		return nil, nil, errors.New("onnxruntime: the output is not a float tensor")
	}
	return o.Float, o.Shape, nil
}

// RunNamed runs the model on the named inputs and returns the named float output and its shape.
func (s *Session) RunNamed(inputs []Input, output string) ([]float32, []int64, error) {
	out, err := s.RunAll(inputs, []string{output})
	if err != nil {
		return nil, nil, err
	}
	return out[0].floats()
}

// RunAll runs the model on the named inputs and returns the named outputs, in that order.
func (s *Session) RunAll(inputs []Input, outputs []string) ([]Output, error) {
	names := make([][]byte, len(inputs))
	for i, in := range inputs {
		names[i] = append([]byte(in.Name), 0)
	}
	outNames := make([][]byte, len(outputs))
	for i, o := range outputs {
		outNames[i] = append([]byte(o), 0)
	}
	return s.run(inputs, names, outNames)
}

func (s *Session) run(inputs []Input, inNames, outNames [][]byte) ([]Output, error) {
	if len(inputs) == 0 || len(outNames) == 0 {
		return nil, errors.New("onnxruntime: no input or no output")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.h == 0 {
		return nil, errors.New("onnxruntime: session closed")
	}
	rt := s.rt
	var pin runtime.Pinner
	defer pin.Unpin()

	k := len(inputs)
	names := make([]uintptr, k+len(outNames))
	values := make([]uintptr, k+len(outNames))
	defer func() {
		for _, v := range values {
			if v != 0 {
				purego.SyscallN(rt.fn(fnReleaseValue), v)
			}
		}
	}()
	for i, in := range inputs {
		n := int64(1)
		for _, d := range in.Shape {
			n *= d
		}
		var data unsafe.Pointer
		var size, count int
		elem := uintptr(elementTypeFloat)
		if in.Int64 != nil {
			count, size, elem = len(in.Int64), len(in.Int64)*8, elementTypeInt64
			if count > 0 {
				data = unsafe.Pointer(&in.Int64[0])
			}
		} else {
			count, size = len(in.Float), len(in.Float)*4
			if count > 0 {
				data = unsafe.Pointer(&in.Float[0])
			}
		}
		if n != int64(count) || n == 0 {
			return nil, fmt.Errorf("onnxruntime: %d values for shape %v", count, in.Shape)
		}
		pin.Pin(data)
		pin.Pin(&in.Shape[0])
		pin.Pin(&inNames[i][0])
		if err := rt.call(fnCreateTensorWithDataAsOrtValue, rt.mem, uintptr(data), uintptr(size),
			uintptr(unsafe.Pointer(&in.Shape[0])), uintptr(len(in.Shape)), elem, uintptr(unsafe.Pointer(&values[i]))); err != nil {
			return nil, err
		}
		names[i] = uintptr(unsafe.Pointer(&inNames[i][0]))
	}
	for i, o := range outNames {
		pin.Pin(&o[0])
		names[k+i] = uintptr(unsafe.Pointer(&o[0]))
	}
	pin.Pin(&names[0])
	pin.Pin(&values[0])
	if err := rt.call(fnRun, s.h, 0, uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&values[0])), uintptr(k),
		uintptr(unsafe.Pointer(&names[k])), uintptr(len(outNames)), uintptr(unsafe.Pointer(&values[k]))); err != nil {
		return nil, err
	}
	out := make([]Output, len(outNames))
	for i := range outNames {
		o, err := rt.tensor(values[k+i], &pin)
		if err != nil {
			return nil, err
		}
		out[i] = o
	}
	return out, nil
}

// tensor copies the values and shape of an output tensor.
func (rt *Runtime) tensor(v uintptr, pin *runtime.Pinner) (Output, error) {
	var info, dims uintptr
	var elem uint32
	if err := rt.call(fnGetTensorTypeAndShape, v, uintptr(unsafe.Pointer(&info))); err != nil {
		return Output{}, err
	}
	defer purego.SyscallN(rt.fn(fnReleaseTensorTypeAndShapeInfo), info)
	if err := rt.call(fnGetTensorElementType, info, uintptr(unsafe.Pointer(&elem))); err != nil {
		return Output{}, err
	}
	if err := rt.call(fnGetDimensionsCount, info, uintptr(unsafe.Pointer(&dims))); err != nil {
		return Output{}, err
	}
	o := Output{Shape: make([]int64, dims)}
	if dims > 0 {
		pin.Pin(&o.Shape[0])
		if err := rt.call(fnGetDimensions, info, uintptr(unsafe.Pointer(&o.Shape[0])), dims); err != nil {
			return Output{}, err
		}
	}
	m := int64(1)
	for _, d := range o.Shape {
		m *= d
	}
	var data uintptr
	if err := rt.call(fnGetTensorMutableData, v, uintptr(unsafe.Pointer(&data))); err != nil {
		return Output{}, err
	}
	switch elem {
	case elementTypeFloat:
		o.Float = make([]float32, m)
		if m > 0 {
			copy(o.Float, unsafe.Slice((*float32)(unsafe.Pointer(data)), m))
		}
	case elementTypeInt64:
		o.Int64 = make([]int64, m)
		if m > 0 {
			copy(o.Int64, unsafe.Slice((*int64)(unsafe.Pointer(data)), m))
		}
	case elementTypeInt32:
		o.Int64 = make([]int64, m)
		if m > 0 {
			for i, x := range unsafe.Slice((*int32)(unsafe.Pointer(data)), m) {
				o.Int64[i] = int64(x)
			}
		}
	default:
		return Output{}, fmt.Errorf("onnxruntime: output of element type %d", elem)
	}
	return o, nil
}

// Close frees the session.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.h != 0 {
		purego.SyscallN(s.rt.fn(fnReleaseSession), s.h)
		s.h = 0
	}
}

// cStrings keeps NUL-terminated strings and an array of pointers to them alive for one call.
type cStrings struct {
	b [][]byte
	p []uintptr
}

func newCStrings(ss ...string) *cStrings {
	c := &cStrings{}
	for _, s := range ss {
		b := append([]byte(s), 0)
		c.b = append(c.b, b)
		c.p = append(c.p, uintptr(unsafe.Pointer(&b[0])))
	}
	return c
}

func (c *cStrings) ptr() uintptr { return uintptr(unsafe.Pointer(&c.p[0])) }

func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Pointer(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
}
