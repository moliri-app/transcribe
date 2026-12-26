// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prio"
	"github.com/moliri-app/transcribe/jobs"
)

const (
	Queued    = "queued"
	Running   = "running"
	Paused    = "paused" // running, but held where it stopped (Pause, Hold)
	Canceling = "canceling"
	Canceled  = "canceled"
	Done      = "done"
	Failed    = "error"

	LogLines = 40
)

var ErrUnknownJob = errors.New("unknown job")

// Interrupted is the error of a job that was running when the app ended without shutting down.
var Interrupted = msg.New("job.interrupted", "Transcribe wurde während dieser Transkription unerwartet beendet. „Erneut“ startet sie noch einmal.")

// requeued is the note on a job a shutdown put back in the queue.
var requeued = msg.New("job.requeued", "nach Neustart erneut eingereiht")

// Runner must produce results/<stem>/_final.json; audioFile is a file name inside <data>/audio or
// the name of a recording in a connected folder (media.Path finds both).
type Runner func(ctx context.Context, dataDir, audioFile string, o jobs.Options, p jobs.Progress) error

type Job struct {
	ID       string       `json:"id"`
	Audio    string       `json:"audio"`
	Stem     string       `json:"stem"`
	Options  jobs.Options `json:"options"`
	Status   string       `json:"status"`
	Progress float64      `json:"progress"`
	Step     *string      `json:"step"`
	Log      []string     `json:"log"`
	Created  float64      `json:"created"`
	Started  *float64     `json:"started"`
	Finished *float64     `json:"finished"`
	Error    *string      `json:"error"`
	ErrorMsg *msg.M       `json:"errorMsg,omitempty"` // Error for the interface to translate (internal/msg)
	Note     *string      `json:"note"`
	NoteMsg  *msg.M       `json:"noteMsg,omitempty"` // Note for the interface to translate
}

func (j *Job) active() bool {
	return j.Status == Queued || j.Status == Running || j.Status == Paused || j.Status == Canceling
}

// started reports whether the job's work has begun and not yet ended.
func (j *Job) started() bool {
	return j.Status == Running || j.Status == Paused || j.Status == Canceling
}

type Queue struct {
	DataDir        string
	DefaultThreads int

	run     Runner
	mu      sync.Mutex
	jobs    []*Job
	current *Job               // the running job
	cancel  context.CancelFunc // of the running job
	paused  bool               // by the user (Pause); kept in _queue.json until Resume
	holds   int                // live transcriptions holding the queue (Hold)
	gate    jobs.Gate          // shut while paused or held: the running job waits at its next step
	low     bool               // Background was last called with true

	// unread: there is a _queue.json that could not be read yet, as while another program locks it.
	// It is left alone until it can be (load), and jobs holds only what came since. chosen: Pause or
	// Resume was called, which counts more than what the file says.
	unread, chosen bool

	// Background is told whether a job is working (running, not waiting at the gate), to lower
	// the app's priority meanwhile (prio.Background unless set otherwise).
	Background func(on bool)
	wake       chan struct{}
	done       chan struct{}
}

func New(dataDir string, run Runner, defaultThreads int) *Queue {
	if defaultThreads <= 0 {
		defaultThreads = 4
	}
	q := &Queue{DataDir: dataDir, DefaultThreads: defaultThreads, run: run, wake: make(chan struct{}, 1),
		Background: prio.Background}
	if err := q.load(fileutil.ReadFile); err != nil {
		log.Println("queue: cannot be read yet, trying again:", err)
	}
	return q
}

func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

func ptr[T any](v T) *T { return &v }

func (q *Queue) path() string { return filepath.Join(q.DataDir, "results", "_queue.json") }

// load takes over the jobs kept in _queue.json, read with read; what was queued since the app
// started comes after them. It fails, and is to be tried again, when the file is there but cannot be
// read. It must be called with mu held (or before the queue is shared).
func (q *Queue) load(read func(string) ([]byte, error)) error {
	var f struct {
		Jobs   []*Job `json:"jobs"`
		Paused bool   `json:"paused"`
	}
	b, err := read(q.path())
	q.unread = err != nil && !errors.Is(err, fs.ErrNotExist)
	if q.unread {
		return err
	}
	if err != nil || json.Unmarshal(b, &f) != nil {
		return nil
	}
	if !q.chosen {
		q.paused = f.Paused
		q.hold()
	}
	since := q.jobs
	q.jobs = nil
	for _, j := range f.Jobs {
		if j.Status == Queued && slices.ContainsFunc(since, func(x *Job) bool { return x.Audio == j.Audio }) {
			continue // queued once more meanwhile
		}
		switch j.Status {
		case Running, Paused:
			// a shutdown puts its job back in the queue (runNext), so this one was running when the
			// app crashed or was killed; running it again at once could crash it again, at every start
			j.Status, j.Finished = Failed, ptr(now())
			j.Error, j.ErrorMsg = ptr(Interrupted.Error()), Interrupted
		case Canceling:
			j.Status, j.Finished = Canceled, ptr(now())
		}
		if j.Log == nil {
			j.Log = []string{}
		}
		q.jobs = append(q.jobs, j)
	}
	q.jobs = append(q.jobs, since...)
	q.save()
	return nil
}

// reload tries once more to read a _queue.json that could not be read, without waiting for it; it
// reports whether the jobs kept there are known. It must be called with mu held.
func (q *Queue) reload() bool {
	return !q.unread || q.load(os.ReadFile) == nil
}

// save must be called with mu held (or before the queue is shared). It never replaces a file whose
// jobs are not known yet.
func (q *Queue) save() {
	if !q.reload() {
		return
	}
	_ = os.MkdirAll(filepath.Dir(q.path()), 0o755)
	jobs := q.jobs
	if jobs == nil {
		jobs = []*Job{}
	}
	_ = fileutil.WriteJSON(q.path(), map[string]any{"jobs": jobs, "paused": q.paused})
}

// hold shuts the gate while the queue is paused or held and opens it otherwise, and shows on the
// running job whether it waits; it must be called with mu held, after paused or holds changed.
func (q *Queue) hold() {
	shut := q.paused || q.holds > 0
	if shut {
		q.gate.Shut()
	} else {
		q.gate.Open()
	}
	if j := q.current; j != nil {
		switch {
		case shut && j.Status == Running:
			j.Status = Paused
		case !shut && j.Status == Paused:
			j.Status = Running
		}
	}
	q.priority()
}

// priority lowers the app's priority while a job works and gives it back as soon as none does
// (waiting at the gate for a live transcription, which then has the computer first); it must be
// called with mu held.
func (q *Queue) priority() {
	low := q.current != nil && !q.paused && q.holds == 0
	if low != q.low && q.Background != nil {
		q.low = low
		q.Background(low)
	}
}

// Pause stops the transcriptions until Resume, also across a restart: the running one waits where
// it is (on its next piece of audio), the waiting ones do not start.
func (q *Queue) Pause() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.paused, q.chosen = true, true
	q.hold()
	q.save()
}

// Resume lets the transcriptions go on after Pause (unless a live transcription holds them).
func (q *Queue) Resume() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.paused, q.chosen = false, true
	q.hold()
	q.save()
	q.poke()
}

// Hold pauses the transcriptions like Pause until release is called, for a live transcription
// to have the computer first. Holds add up; release may be called more than once.
func (q *Queue) Hold() (release func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.holds++
	q.hold()
	q.save()
	var once sync.Once
	return func() {
		once.Do(func() {
			q.mu.Lock()
			defer q.mu.Unlock()
			q.holds--
			q.hold()
			q.save()
			q.poke()
		})
	}
}

// Paused reports whether the user paused the transcriptions and whether a live transcription
// holds them.
func (q *Queue) Paused() (byUser, byLive bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.paused, q.holds > 0
}

func (q *Queue) poke() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func newID() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Busy reports whether any job is queued or running.
func (q *Queue) Busy() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.active() {
			return true
		}
	}
	return false
}

// List returns a snapshot of all jobs.
func (q *Queue) List() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Job, len(q.jobs))
	for i, j := range q.jobs {
		out[i] = *j
		out[i].Log = append([]string{}, j.Log...)
	}
	return out
}

func (q *Queue) find(id string) *Job {
	for _, j := range q.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

// Add queues files; active duplicates are skipped. It returns the number added.
func (q *Queue) Add(audio []string, raw map[string]any) (int, error) {
	o, err := jobs.CleanOptions(raw, q.DefaultThreads)
	if err != nil {
		return 0, err
	}
	files := media.FilesIn(q.DataDir)
	for _, name := range audio {
		if !files.Has(name) {
			return 0, jobs.JobError("unknown file: " + name)
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	active := map[string]bool{}
	for _, j := range q.jobs {
		if j.active() {
			active[j.Audio] = true
		}
	}
	added := 0
	for _, name := range audio {
		if active[name] {
			continue
		}
		active[name] = true
		q.jobs = append(q.jobs, newJob(name, o))
		added++
	}
	q.save()
	if added > 0 {
		q.poke()
	}
	return added, nil
}

func newJob(audio string, o jobs.Options) *Job {
	return &Job{ID: newID(), Audio: audio, Stem: media.Stem(audio), Options: o,
		Status: Queued, Log: []string{}, Created: now()}
}

// Again transcribes files (once more) with the options raw, or, without any, with those each had
// last ("Try again", or a file back from the trash). A file still waiting gets the new options and
// keeps its place; one that runs with others is cancelled and starts anew right after. Files
// without a job need options, else they are left out, as are those gone from the library. It
// returns how many wait now because of it.
func (q *Queue) Again(audio []string, raw map[string]any) (int, error) {
	var o jobs.Options
	if raw != nil {
		var err error
		if o, err = jobs.CleanOptions(raw, q.DefaultThreads); err != nil {
			return 0, err
		}
	}
	files := media.FilesIn(q.DataDir)
	q.mu.Lock()
	defer q.mu.Unlock()
	last := map[string]*Job{}
	for _, j := range q.jobs {
		last[j.Audio] = j
	}
	n := 0
	for _, name := range audio {
		j := last[name]
		if !files.Has(name) || j == nil && raw == nil {
			continue
		}
		want := o
		if raw == nil {
			want = j.Options
		}
		switch {
		case j == nil:
			j = newJob(name, want)
			q.jobs = append(q.jobs, j)
		case j.Status == Queued:
			j.Options = want
		case j.started():
			if j.Status != Canceling && reflect.DeepEqual(j.Options, want) {
				continue // that is what it is doing
			}
			q.cancelLocked(j)
			next := newJob(name, want)
			q.jobs = slices.Insert(q.jobs, slices.Index(q.jobs, j)+1, next)
			j = next
		default:
			j.reset()
			j.Options = want
		}
		last[name] = j
		n++
	}
	if n > 0 {
		q.save()
		q.poke()
	}
	return n, nil
}

// OnlyCanceling reports whether whatever runs for the files audio is being cancelled already.
func (q *Queue) OnlyCanceling(audio []string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.started() && j.Status != Canceling && slices.Contains(audio, j.Audio) {
			return false
		}
	}
	return true
}

// CancelStems cancels what waits or runs for the recordings of stems and returns their file names.
func (q *Queue) CancelStems(stems []string) []string {
	want := map[string]bool{}
	for _, s := range stems {
		want[s] = true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	names := []string{}
	for _, j := range q.jobs {
		if want[j.Stem] && j.active() && j.Status != Canceling {
			q.cancelLocked(j)
			names = append(names, j.Audio)
		}
	}
	if len(names) > 0 {
		q.save()
	}
	return names
}

func (q *Queue) cancelLocked(j *Job) {
	switch j.Status {
	case Queued:
		j.Status, j.Finished = Canceled, ptr(now())
	case Running, Paused:
		j.Status = Canceling
		if q.cancel != nil {
			q.cancel()
		}
	}
}

func (q *Queue) Cancel(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.find(id)
	if j == nil {
		return ErrUnknownJob
	}
	q.cancelLocked(j)
	q.save()
	return nil
}

func (q *Queue) CancelAll() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		q.cancelLocked(j)
	}
	q.save()
}

func (q *Queue) Retry(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.find(id)
	if j == nil {
		return ErrUnknownJob
	}
	if j.active() {
		return jobs.JobError("job is still active")
	}
	j.reset()
	q.save()
	q.poke()
	return nil
}

// reset puts a job that ended back in the queue.
func (j *Job) reset() {
	j.Status, j.Progress, j.Step, j.Log = Queued, 0, nil, []string{}
	j.Error, j.ErrorMsg, j.Note, j.NoteMsg, j.Started, j.Finished = nil, nil, nil, nil, nil, nil
}

func (q *Queue) Remove(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.find(id)
	if j == nil {
		return ErrUnknownJob
	}
	if j.started() {
		return jobs.JobError("cancel the running job first")
	}
	for i, x := range q.jobs {
		if x == j {
			q.jobs = append(q.jobs[:i:i], q.jobs[i+1:]...)
			break
		}
	}
	q.save()
	return nil
}

// ErrBusy is Forget's answer while the recording is being transcribed.
var ErrBusy = errors.New("the recording is being transcribed")

// Forget drops every job of the recording audio, so it can be deleted: one still waiting is
// cancelled with it. While one is running (or cancelling) it keeps them all and returns ErrBusy.
func (q *Queue) Forget(audio string) error {
	if len(q.ForgetAll([]string{audio})) > 0 {
		return ErrBusy
	}
	return nil
}

// ForgetAll is Forget for many recordings; it returns those it kept because one of their jobs is
// running.
func (q *Queue) ForgetAll(audio []string) (busy []string) {
	want := map[string]bool{}
	for _, a := range audio {
		want[a] = true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if want[j.Audio] && j.started() {
			want[j.Audio] = false
			busy = append(busy, j.Audio)
		}
	}
	keep := q.jobs[:0:0]
	for _, j := range q.jobs {
		if !want[j.Audio] {
			keep = append(keep, j)
		}
	}
	if len(keep) != len(q.jobs) {
		q.jobs = keep
		q.save()
	}
	return busy
}

type logKey struct{}

// Logf appends a line to the log of the job running under ctx.
func Logf(ctx context.Context, format string, a ...any) {
	if f, ok := ctx.Value(logKey{}).(func(string)); ok {
		f(fmt.Sprintf(format, a...))
	}
}

func (q *Queue) appendLog(j *Job, line string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j.Log = append(j.Log, line)
	if len(j.Log) > LogLines {
		j.Log = j.Log[len(j.Log)-LogLines:]
	}
	q.save()
}

// Start runs the worker until ctx is cancelled; Wait blocks until it has stopped.
func (q *Queue) Start(ctx context.Context) {
	q.done = make(chan struct{})
	go q.loop(ctx)
}

func (q *Queue) Wait() {
	if q.done != nil {
		<-q.done
	}
}

func (q *Queue) loop(ctx context.Context) {
	defer close(q.done)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		if !q.runNext(ctx) {
			select {
			case <-ctx.Done():
			case <-q.wake:
			case <-tick.C:
			}
		}
	}
}

func (q *Queue) runNext(parent context.Context) bool {
	q.mu.Lock()
	q.reload()
	if q.paused || q.holds > 0 {
		q.mu.Unlock()
		return false
	}
	var j *Job
	for _, x := range q.jobs {
		if x.Status == Queued {
			j = x
			break
		}
	}
	if j == nil {
		q.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(parent)
	q.cancel, q.current = cancel, j
	j.Status, j.Started, j.Progress, j.Step = Running, ptr(now()), 0, ptr("Start")
	j.Log, j.Error, j.ErrorMsg = []string{}, nil, nil
	q.priority()
	q.save()
	audio, o := j.Audio, j.Options
	q.mu.Unlock()
	defer cancel()

	ctx = context.WithValue(ctx, logKey{}, func(s string) { q.appendLog(j, s) })
	ctx = jobs.WithGate(ctx, &q.gate)
	prog := func(step, total int, label string) {
		q.mu.Lock()
		defer q.mu.Unlock()
		if total > 0 {
			j.Progress = float64(step-1) / float64(total)
		}
		j.Step = ptr(label)
		q.save()
	}
	err := q.safeRun(ctx, audio, o, prog)

	q.mu.Lock()
	defer q.mu.Unlock()
	q.cancel, q.current = nil, nil
	q.priority()
	if parent.Err() != nil && (j.Status == Running || j.Status == Paused) {
		// shutting down: the job runs again on the next start
		j.Status, j.Progress, j.Step, j.Started = Queued, 0, nil, nil
		j.Note, j.NoteMsg = ptr(requeued.Error()), requeued
		q.save()
		return true
	}
	j.Finished = ptr(now())
	switch {
	case j.Status == Canceling:
		j.Status = Canceled
		if slices.ContainsFunc(q.jobs, func(x *Job) bool { return x.Audio == j.Audio && x.Status == Queued }) {
			q.jobs = slices.DeleteFunc(q.jobs, func(x *Job) bool { return x == j }) // Again: the next one takes its place
		}
	case err != nil:
		j.Status, j.Error, j.ErrorMsg = Failed, ptr(err.Error()), msg.Of(err)
		// a message says it in plain words; what the engine said stays in the log
		if j.ErrorMsg != nil && j.ErrorMsg.Unwrap() != nil {
			j.Log = append(j.Log, j.ErrorMsg.Unwrap().Error())
		}
	default:
		j.Status, j.Progress, j.Step = Done, 1, nil
	}
	q.save()
	return true
}

func (q *Queue) safeRun(ctx context.Context, audio string, o jobs.Options, p jobs.Progress) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return q.run(ctx, q.DataDir, audio, o, p)
}
