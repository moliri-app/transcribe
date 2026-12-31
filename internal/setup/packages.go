// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/tinyasr"
)

// What the app downloads comes in packages, each for one thing people want to do
// (docs/plan/ui-overhaul-plan.md §3.6). The first three are the model packages of the settings; the
// next two belong to a setting of their own (the graphics card) and to Moliri's field search, the
// last (OCRia) is an extra beside Images.
const (
	Speech    = "speech"
	Images    = "images"
	Summaries = "summaries"
	GPUParts  = "gpu"
	Embed     = "embed"
)

// Turbo is a part of Speech that comes when a recording needs it; it can be fetched beforehand, as
// a package of its own that is only listed while it loads.
const Turbo = "whisper-turbo"

// PackageIDs are the packages in the order they are shown.
var PackageIDs = []string{Speech, Images, Summaries, GPUParts, Embed, OCRia}

// part is one component of a package, with what it weighs.
type part struct {
	name     string // of the component (Info, models.Track)
	download int64  // bytes that come over the net
	disk     int64  // bytes it takes once it is in place
	extra    bool   // comes with the package, but the package works without it until it is needed
	have     func() bool
	fetch    func(context.Context) error
}

// partSizes are download and disk size of each component in bytes, measured 2026-12-25 with the
// versions pinned here (Windows; other systems differ by a few MB).
var partSizes = map[string][2]int64{
	"runtime":            {19_164_933, 20_157_440},
	"ffmpeg":             {119_467_219, 220_965_888},
	"parakeet":           {488_140_948, 671_239_000},
	"german":             {108_124_747, 136_610_134},
	"whisper-base":       {207_557_382, 453_070_103},
	"ced":                {101_186_923, 113_123_755},
	"segmentation":       {6_958_444, 7_566_812},
	"campplus":           {28_281_165, 28_281_164},
	"silero":             {643_854, 643_854},
	"tesseract":          {5_697_774, 6_956_544},
	"tesseract-deu":      {1_525_436, 1_525_436},
	"tesseract-eng":      {4_113_088, 4_113_088},
	"tesseract-frak2021": {3_421_140, 3_421_140},
	"embed":              {329_781_810, 329_781_810},
	"runtime-cuda":       {478_110_488, 290_000_000},   // the build for CUDA 13; the one for 12 has 595 MB
	"whisper-turbo":      {563_790_207, 1_037_438_452}, // when needed
	models.TinyVAD:       {1_936_861, 2_204_103},
	models.TinyLID:       {3_877_996, 4_443_098},
}

func (p *Packages) part(name string, have func() bool, fetch func(context.Context) error) part {
	s := partSizes[name]
	return part{name: name, download: s[0], disk: s[1], have: have, fetch: fetch}
}

// parts are the components of a package, in the order they are fetched; none for a package this
// computer cannot use.
func (p *Packages) parts(id string) []part {
	dir := p.DataDir
	lib := p.part("runtime", func() bool { return runtimeThere(dir) },
		func(ctx context.Context) error { return models.EnsureLib(ctx, filepath.Join(dir, "lib"), nil) })
	switch id {
	case Speech:
		ff := p.part("ffmpeg", func() bool { return ffmpegThere(dir) },
			func(ctx context.Context) error { return EnsureFFmpeg(ctx, filepath.Join(dir, "bin"), nil) })
		if !prefs.Load(dir).UsesModels() { // an external service recognises speech
			return []part{ff}
		}
		out := []part{lib, ff}
		s := models.Set{Dir: filepath.Join(dir, "models")}
		add := func(n string, size [2]int64, extra bool) {
			name := n
			if strings.HasPrefix(n, TinyASR) {
				name = TinyASR
			}
			out = append(out, part{name: name, download: size[0], disk: size[1], extra: extra,
				have:  func() bool { check, _, _ := s.Locate(n); return exists(check) },
				fetch: func(ctx context.Context) error { return s.Ensure(ctx, nil, n) }})
		}
		names := []string{"ced", "segmentation", "campplus", "silero", "parakeet", "german"}
		if !tinyasr.Supported() {
			names = append(names, "whisper-base") // tells the languages apart, as TinyASR does elsewhere
		}
		for _, n := range names {
			add(n, partSizes[n], false)
		}
		if tinyasr.Supported() {
			add(models.TinyVAD, partSizes[models.TinyVAD], false)
			add(models.TinyLID, partSizes[models.TinyLID], false)
			for _, x := range livePacks(prefs.Load(dir)) { // the others come when they are spoken
				add(models.TinyPack(x.Name), [2]int64{x.Size, x.Size * 23 / 20}, true)
			}
		}
		return out
	case Images:
		out := []part{lib}
		for _, f := range PPOCRModels(dir) {
			size := ppocrSizes[f]
			out = append(out, part{name: "ppocr", download: size, disk: size,
				have:  func() bool { return exists(filepath.Join(PPOCRDir(dir), f)) },
				fetch: func(ctx context.Context) error { return FetchPPOCRModel(ctx, dir, f) }})
		}
		if TesseractLibSupported() {
			out = append(out, p.part("tesseract", func() bool { return TesseractLibInstalled(dir) },
				func(ctx context.Context) error { return EnsureTesseractLib(ctx, dir) }))
			for _, m := range []string{"deu", "eng", "frak2021"} {
				out = append(out, p.part("tesseract-"+m, func() bool { return exists(filepath.Join(TesseractDataDir(dir), m+".traineddata")) },
					func(ctx context.Context) error { return FetchTesseractModel(ctx, dir, m) }))
			}
		}
		return out
	case Summaries:
		if !LLMSupported() {
			return nil
		}
		const size = LLMSizeMB << 20
		return []part{{name: "llm", download: size, disk: size, have: func() bool { return LLMInstalled(dir) },
			fetch: func(ctx context.Context) error { return FetchLLM(ctx, dir) }}}
	case GPUParts:
		g := p.gpu(false)
		if !g.Present || !g.Supported {
			return nil
		}
		var out []part
		if !g.Ready || sizeOf(NvidiaLibDir(dir)) > 0 {
			out = append(out, part{name: "nvidia", download: g.Fetch, disk: g.Fetch * 3 / 2, have: func() bool { return p.gpu(false).Ready },
				fetch: func(ctx context.Context) error {
					err := FetchNvidiaLibs(ctx, dir)
					p.gpu(true)
					return err
				}})
		}
		return append(out, p.part("runtime-cuda", func() bool { return models.FindLib(CudaLibDir(dir)) != "" },
			func(ctx context.Context) error { return EnsureCudaLib(ctx, dir, max(12, g.CudaMajor)) }))
	case Embed:
		return []part{lib, p.part("embed", func() bool { return EmbedInstalled(dir) },
			func(ctx context.Context) error { return FetchEmbedModel(ctx, dir) })}
	case OCRia:
		out := []part{lib}
		for _, f := range ocria.Files() {
			out = append(out, part{name: OCRia, download: f.Size, disk: f.Size,
				have:  func() bool { return ocriaThere(dir, f) },
				fetch: func(ctx context.Context) error { return FetchOCRia(ctx, dir, f) }})
		}
		return out
	case Turbo:
		s := models.Set{Dir: filepath.Join(dir, "models")}
		return []part{p.part(Turbo, func() bool { check, _, _ := s.Locate(Turbo); return exists(check) },
			func(ctx context.Context) error { return s.Ensure(ctx, nil, Turbo) })}
	}
	return nil
}

// TinyASR is the component live transcription runs on: a small model per language or a few.
const TinyASR = "tinyasr"

// livePacks are the models live transcription will want first: those of the languages chosen for it,
// or, where it tells the language itself, of the interface's language and English.
func livePacks(p prefs.Prefs) []tinyasr.Pack {
	langs := strings.Split(p.LiveLanguage, ",")
	if p.LiveLanguage == "" || p.LiveLanguage == "auto" {
		langs = []string{cmp.Or(p.UILocale, "en"), "en"}
	}
	var out []tinyasr.Pack
	for _, l := range langs {
		if x, ok := tinyasr.PackOf(l); ok && !slices.ContainsFunc(out, func(o tinyasr.Pack) bool { return o.Name == x.Name }) {
			out = append(out, x)
		}
	}
	return out
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func runtimeThere(dataDir string) bool {
	return models.FindLib(os.Getenv("SHERPA_LIB"), exeDir(), filepath.Join(dataDir, "lib")) != ""
}

func ffmpegThere(dataDir string) bool {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exists(filepath.Join(dataDir, "bin", name)) {
		return true
	}
	return ffmpegOnPath(os.Getenv("PATH"))
}

var onPath sync.Map // PATH -> bool

// ffmpegOnPath reports whether the PATH has ffmpeg and ffprobe. It is looked up once: that is over
// a thousand file accesses on Windows, and the pages ask every second while something downloads.
func ffmpegOnPath(path string) bool {
	if there, ok := onPath.Load(path); ok {
		return there.(bool)
	}
	_, err := exec.LookPath("ffmpeg")
	_, err2 := exec.LookPath("ffprobe")
	onPath.Store(path, err == nil && err2 == nil)
	return err == nil && err2 == nil
}

// Package is a package as the pages show it.
type Package struct {
	ID string `json:"id"`
	// State: "absent", "partial" (some of its parts are there), "waiting" (behind another one),
	// "loading", "ready", or "error" (the last download failed).
	State string `json:"state"`
	// Removed: the user took it off, or did not want it. It does not download itself then.
	Removed bool `json:"removed,omitempty"`
	// Unneeded: speech is recognised by an external service (prefs.API), which needs no models.
	Unneeded bool  `json:"unneeded,omitempty"`
	Size     int64 `json:"size"`     // on disk now
	Download int64 `json:"download"` // bytes still to download
	Whole    int64 `json:"whole"`    // bytes of the whole download

	// while it loads: how far, and which component
	Done  int64  `json:"done,omitempty"`
	Total int64  `json:"total,omitempty"`
	Part  string `json:"part,omitempty"`

	Error    string `json:"error,omitempty"`
	ErrorMsg *msg.M `json:"errorMsg,omitempty"`

	// Terms is the licence to agree to first, for a package that has one.
	Terms *Terms `json:"terms,omitempty"`
}

// Packages downloads and removes the packages of a data folder, one download at a time.
type Packages struct {
	DataDir string
	// Idle is called whenever the last download ended (also when it failed or was cancelled).
	Idle func()
	// GPU says which graphics card there is; fresh asks again. nil looks for itself.
	GPU func(fresh bool) GPU

	mu      sync.Mutex
	runs    []*run              // the one going on first, then those waiting
	failed  map[string]*run     // the last download of a package, where it failed
	partsOf func(string) []part // for tests
}

// run is the download of one package.
type run struct {
	id       string
	parts    []part
	extras   bool  // also what the package only needs later (part.extra)
	at       int   // the part going on
	was, saw int64 // bytes of its earlier files, and of the one going on
	cancel   context.CancelFunc
	canceled bool
	part     string
	err      error
	ended    chan struct{}
}

func (p *Packages) gpu(fresh bool) GPU {
	if p.GPU != nil {
		return p.GPU(fresh)
	}
	return DetectGPU(p.DataDir)
}

func (p *Packages) of(id string) []part {
	if p.partsOf != nil {
		return p.partsOf(id)
	}
	return p.parts(id)
}

func missing(parts []part, extras bool) []part {
	var out []part
	for _, x := range parts {
		if (extras || !x.extra) && !x.have() {
			out = append(out, x)
		}
	}
	return out
}

func weigh(parts []part) (download, disk int64) {
	for _, x := range parts {
		download += x.download
		disk += x.disk
	}
	return download, disk
}

// List describes the packages this computer can use.
func (p *Packages) List() []Package {
	out := []Package{}
	pr := prefs.Load(p.DataDir)
	ids := PackageIDs
	if p.Loading(Turbo) {
		ids = append(slices.Clone(ids), Turbo)
	}
	for _, id := range ids {
		parts := p.of(id)
		if len(parts) == 0 {
			continue
		}
		v := Package{ID: id, State: "absent", Removed: slices.Contains(pr.PackagesOff, id), Size: packageSize(p.DataDir, id),
			Unneeded: id == Speech && !pr.UsesModels(), Terms: termsOf(id, pr)}
		v.Whole, _ = weigh(parts)
		ready, own := true, false
		for _, x := range parts { // each looked for once: the pages ask often
			if x.have() {
				own = own || x.name != "runtime" && x.name != "ffmpeg"
				continue
			}
			v.Download += x.download
			ready = ready && x.extra
		}
		if ready {
			v.State = "ready"
		} else if own {
			v.State = "partial"
		}
		p.mu.Lock()
		if r := p.failed[id]; r != nil && v.State != "ready" {
			v.State, v.Part, v.Error, v.ErrorMsg = "error", r.part, r.err.Error(), msg.Of(r.err)
		}
		for i, r := range p.runs {
			if r.id != id || r.canceled {
				continue
			}
			v.Error, v.ErrorMsg = "", nil
			if v.State = "waiting"; i == 0 {
				v.State = "loading"
				v.Part = r.part
				v.Done = r.done()
			}
			v.Total, _ = weigh(r.parts)
		}
		p.mu.Unlock()
		out = append(out, v)
	}
	return out
}

// done is how many bytes of the run have come. A part of several files counts each from zero
// (models.Track); what the earlier ones weighed is kept in was.
func (r *run) done() int64 {
	d, _ := weigh(r.parts[:min(r.at, len(r.parts))])
	if r.at >= len(r.parts) {
		return d
	}
	items, _ := models.Snapshot()
	for _, it := range items {
		if it.Name != r.parts[r.at].name || it.State != "downloading" {
			continue
		}
		if it.Done < r.saw {
			r.was += r.saw
		}
		r.saw = it.Done
	}
	return d + min(r.was+r.saw, r.parts[r.at].download)
}

// Free is how many bytes are free on the disk of the data folder, -1 if that cannot be told.
func (p *Packages) Free() int64 {
	n, err := diskFree(p.DataDir)
	if err != nil {
		return -1
	}
	return n
}

// spare is kept free beside what the packages take: their archives are unpacked on the same disk,
// the largest of them 120 MB, and Windows needs room to work.
const spare = 500 << 20

// Start downloads what the packages lack, after those already under way. It wants them again if
// they had been removed. An error (no room on the disk, unknown package) starts nothing.
func (p *Packages) Start(ids ...string) error { return p.start(ids, true) }

func (p *Packages) start(ids []string, extras bool) error {
	var runs []*run
	var there []string // nothing of them lacks
	var disk int64
	lib := false
	pr := prefs.Load(p.DataDir)
	for _, id := range ids {
		parts := p.of(id)
		if len(parts) == 0 {
			return msg.New("package.unknown", "Dieses Paket gibt es hier nicht.")
		}
		if t := termsOf(id, pr); t != nil && t.Agreed == nil {
			return errTerms
		}
		lack := missing(parts, extras)
		if len(lack) == 0 {
			there = append(there, id)
			continue
		}
		for _, x := range lack {
			if x.name == "runtime" { // several packages bring it, it comes once
				if lib {
					continue
				}
				lib = true
			}
			disk += x.disk
		}
		runs = append(runs, &run{id: id, parts: lack, extras: extras, ended: make(chan struct{})})
	}
	if free := p.Free(); disk > 0 && free >= 0 && free < disk+spare {
		return msg.New("package.noSpace", "Auf dem Datenträger ist zu wenig Platz: gebraucht werden {need} MB, frei sind {free} MB.",
			"need", (disk+spare)>>20, "free", free>>20)
	}
	if _, err := prefs.Update(p.DataDir, func(pr *prefs.Prefs) {
		pr.PackagesOff = without(pr.PackagesOff, ids...)
		if extras {
			pr.FirstStart = false // asked for by hand elsewhere: that answers the first start's page too
		}
		for _, r := range runs {
			if !slices.Contains(pr.PackagesWanted, r.id) {
				pr.PackagesWanted = append(pr.PackagesWanted, r.id)
			}
		}
	}); err != nil {
		return err
	}
	for _, id := range there {
		p.settled(id)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	idle := len(p.runs) == 0
	for _, r := range runs {
		delete(p.failed, r.id)
		if !slices.ContainsFunc(p.runs, func(o *run) bool { return o.id == r.id && !o.canceled }) {
			p.runs = append(p.runs, r)
		}
	}
	if idle && len(p.runs) > 0 {
		go p.work()
	}
	return nil
}

// Fetch downloads a package and waits for it, for callers that report the end themselves.
func (p *Packages) Fetch(id string) error {
	if err := p.Start(id); err != nil {
		return err
	}
	p.mu.Lock()
	i := slices.IndexFunc(p.runs, func(r *run) bool { return r.id == id && !r.canceled })
	if i < 0 { // it has come already
		p.mu.Unlock()
		return nil
	}
	r := p.runs[i]
	p.mu.Unlock()
	<-r.ended
	if r.canceled {
		return context.Canceled
	}
	return r.err
}

// work downloads one package after the other until none waits.
func (p *Packages) work() {
	for {
		p.mu.Lock()
		if len(p.runs) == 0 {
			p.mu.Unlock()
			if p.Idle != nil {
				p.Idle()
			}
			return
		}
		r := p.runs[0]
		ctx, cancel := context.WithCancel(context.Background())
		r.cancel = cancel
		if r.canceled {
			cancel()
		}
		p.mu.Unlock()

		err := p.fetch(ctx, r)
		cancel()

		p.mu.Lock()
		canceled := r.canceled
		p.mu.Unlock()
		if err != nil && !canceled {
			log.Printf("download of %s (%s): %v", r.id, r.part, err)
		}
		if err == nil {
			p.settled(r.id)
			p.resume() // before this one leaves the queue, so that it does not look idle in between
		}
		p.mu.Lock()
		if err != nil && !canceled {
			r.err = err
			p.fail(r)
		}
		p.runs = p.runs[1:]
		p.mu.Unlock()
		close(r.ended)
	}
}

// fail keeps a download that failed, for the pages to show; p.mu is held.
func (p *Packages) fail(r *run) {
	if p.failed == nil {
		p.failed = map[string]*run{}
	}
	p.failed[r.id] = r
}

// resume tries the other packages whose download failed once more: one has just come, so what
// stopped them, the internet as a rule, is probably back. It is called only after a success, so
// packages that keep failing do not take turns for ever.
func (p *Packages) resume() {
	p.mu.Lock()
	var again []*run
	for _, id := range append(slices.Clone(PackageIDs), Turbo) {
		if r := p.failed[id]; r != nil {
			again = append(again, r)
		}
	}
	p.mu.Unlock()
	for _, r := range again {
		p.tryStart(r.id, r.extras)
	}
}

// tryStart starts a download nobody waits for an answer to: when it cannot start, the package shows why.
func (p *Packages) tryStart(id string, extras bool) {
	if err := p.start([]string{id}, extras); err != nil {
		log.Println("setup:", err)
		p.mu.Lock()
		p.fail(&run{id: id, extras: extras, err: err})
		p.mu.Unlock()
	}
}

func (p *Packages) fetch(ctx context.Context, r *run) error {
	for i, x := range r.parts {
		p.mu.Lock()
		r.at, r.part, r.was, r.saw = i, x.name, 0, 0
		p.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		if x.have() { // came with another package, or a job fetched it meanwhile
			continue
		}
		models.Track(x.name, "downloading", 0, 0, nil)
		if err := x.fetch(ctx); err != nil {
			if ctx.Err() != nil {
				models.Track(x.name, "", 0, 0, nil)
				return ctx.Err()
			}
			models.Track(x.name, "error", 0, 0, err)
			return err
		}
		models.Track(x.name, "done", 0, 0, nil)
	}
	return nil
}

// settled notes that a package has come.
func (p *Packages) settled(id string) {
	_, err := prefs.Update(p.DataDir, func(pr *prefs.Prefs) {
		pr.PackagesWanted = without(pr.PackagesWanted, id)
		if id == GPUParts {
			pr.Accel = "cuda"
		}
	})
	if err != nil {
		log.Println("settings:", err)
	}
}

func without(list []string, ids ...string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(s string) bool { return slices.Contains(ids, s) })
}

// Cancel stops the download of a package, or takes it out of those waiting. What has come of it
// stays, for the next try; it does not go on by itself.
func (p *Packages) Cancel(id string) {
	p.mu.Lock()
	found := false
	for i, r := range p.runs {
		if r.id != id {
			continue
		}
		found, r.canceled = true, true
		if i > 0 {
			p.runs = slices.Delete(p.runs, i, i+1)
			close(r.ended)
		} else if r.cancel != nil {
			r.cancel()
		}
		break
	}
	p.mu.Unlock()
	if !found {
		return
	}
	off := len(missing(p.of(id), false)) > 0
	_, _ = prefs.Update(p.DataDir, func(pr *prefs.Prefs) {
		pr.PackagesWanted = without(pr.PackagesWanted, id)
		if off && optional(id) && !slices.Contains(pr.PackagesOff, id) {
			pr.PackagesOff = append(pr.PackagesOff, id)
		}
	})
}

// optional: the package downloads itself when something needs it, unless the user took it off. The
// others come only when asked for.
func optional(id string) bool { return id == Speech || id == Images }

// Loading reports whether the package is being downloaded or waits for it; "" asks for any.
func (p *Packages) Loading(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.ContainsFunc(p.runs, func(r *run) bool { return id == "" || r.id == id })
}

// Begin goes on where the last run of the app stopped: with the downloads it did not finish, and
// with what speech recognition lacks. On a new installation it downloads nothing and returns true:
// the first start's page asks what to download (First).
func (p *Packages) Begin() (first bool) {
	go os.RemoveAll(removedDir(p.DataDir)) // what a removal could not delete while it was loaded
	go os.RemoveAll(krokoDir(p.DataDir))
	pr := prefs.Load(p.DataDir)
	if pr.FirstStart || p.isNew(pr) {
		if !pr.FirstStart {
			_, _ = prefs.Update(p.DataDir, func(pr *prefs.Prefs) { pr.FirstStart = true })
		}
		return true
	}
	ids := pr.PackagesWanted
	if !slices.Contains(ids, Speech) && !slices.Contains(pr.PackagesOff, Speech) {
		ids = append(ids, Speech)
	}
	for _, id := range ids {
		if len(p.of(id)) == 0 {
			continue // the graphics card is gone
		}
		p.tryStart(id, slices.Contains(pr.PackagesWanted, id))
	}
	return false
}

// isNew reports whether nothing was ever downloaded or chosen here.
func (p *Packages) isNew(pr prefs.Prefs) bool {
	if !pr.UsesModels() || len(pr.PackagesOff)+len(pr.PackagesWanted) > 0 {
		return false
	}
	for _, id := range PackageIDs {
		if id != GPUParts && packageSize(p.DataDir, id) > 0 {
			return false
		}
	}
	return !slices.ContainsFunc(p.of(Speech), func(x part) bool { return x.name != "runtime" && x.name != "ffmpeg" && x.have() })
}

// First is the answer to the first start's page: the packages to download now, and whether to use
// the graphics card. A package not chosen counts as removed.
func (p *Packages) First(ids []string, gpu bool) error {
	for _, id := range ids {
		if !optional(id) {
			return msg.New("package.unknown", "Dieses Paket gibt es hier nicht.")
		}
	}
	want := slices.Clone(ids)
	if gpu {
		// before the rest: what is transcribed first then runs on the card already, without a restart
		want = append([]string{GPUParts}, want...)
	}
	if err := p.start(want, true); err != nil {
		return err
	}
	// a card found only later (nvidia-smi did not answer) is still worth the notice
	asked := gpu || p.gpu(false).Present
	_, err := prefs.Update(p.DataDir, func(pr *prefs.Prefs) {
		pr.FirstStart, pr.GpuAsked = false, asked
		for _, id := range PackageIDs {
			if optional(id) && !slices.Contains(ids, id) && !slices.Contains(pr.PackagesOff, id) {
				pr.PackagesOff = append(pr.PackagesOff, id)
			}
		}
	})
	return err
}

// Allowed says whether something may use (and so download) the package: not on a new installation
// whose first start was not answered, nor when the user removed the package. The error is a message
// with the package's id, for the pages to offer the download.
func Allowed(dataDir, id string) error {
	pr := prefs.Load(dataDir)
	if !pr.FirstStart && !slices.Contains(pr.PackagesOff, id) {
		return nil
	}
	switch id {
	case Speech:
		return msg.New("package.missing.speech", "Das Paket „Spracherkennung“ ist nicht heruntergeladen (Einstellungen, Modelle).")
	case Images:
		return msg.New("package.missing.images", "Das Paket „Text in Bildern“ ist nicht heruntergeladen (Einstellungen, Modelle).")
	}
	return nil
}

// ---- removing ----

// folders are the files and folders only this package uses.
func folders(dataDir, id string) []string {
	switch id {
	case Speech:
		s := models.Set{Dir: filepath.Join(dataDir, "models")}
		var out []string
		for _, n := range modelOrder {
			_, root, _ := s.Locate(n)
			out = append(out, root)
		}
		return append(out, krokoDir(dataDir))
	case Images:
		return []string{PPOCRDir(dataDir), TesseractDir(dataDir)}
	case Summaries:
		return []string{LLMDir(dataDir)}
	case GPUParts:
		return []string{CudaLibDir(dataDir), NvidiaLibDir(dataDir)}
	case Embed:
		return []string{EmbedDir(dataDir)}
	case OCRia:
		return []string{ocria.Dir(dataDir)}
	}
	return nil
}

// usesRuntime: the packages that run on the speech recognition runtime (lib/).
func usesRuntime(id string) bool { return id == Speech || id == Images || id == Embed || id == OCRia }

func packageSize(dataDir, id string) int64 {
	var n int64
	for _, f := range folders(dataDir, id) {
		n += sizeOf(f)
	}
	return n
}

// Remove deletes a package and remembers that it is not wanted. The runtime stays while another
// package needs it, and ffmpeg always: the library plays and exports recordings with it.
func (p *Packages) Remove(id string) error {
	if folders(p.DataDir, id) == nil {
		return msg.New("package.unknown", "Dieses Paket gibt es hier nicht.")
	}
	if p.Loading(id) {
		return errors.New("still downloading")
	}
	gone := folders(p.DataDir, id)
	if usesRuntime(id) && !slices.ContainsFunc(PackageIDs, func(o string) bool {
		return o != id && usesRuntime(o) && packageSize(p.DataDir, o) > 0
	}) {
		gone = append(gone, filepath.Join(p.DataDir, "lib"))
	}
	if _, err := prefs.Update(p.DataDir, func(pr *prefs.Prefs) {
		pr.PackagesWanted = without(pr.PackagesWanted, id)
		if optional(id) && !slices.Contains(pr.PackagesOff, id) {
			pr.PackagesOff = append(pr.PackagesOff, id)
		}
		if id == GPUParts {
			pr.Accel = "cpu"
		}
		if id == OCRia && pr.OCREngine == ocria.ID {
			pr.OCREngine = ""
		}
	}); err != nil {
		return err
	}
	p.mu.Lock()
	delete(p.failed, id)
	p.mu.Unlock()
	for _, x := range p.of(id) {
		models.Track(x.name, "", 0, 0, nil)
	}
	for _, path := range gone {
		if err := discard(p.DataDir, path); err != nil {
			return err
		}
	}
	return nil
}

// krokoDir held the model live transcription of German ran on before TinyASR; nothing reads it now.
func krokoDir(dataDir string) string {
	return filepath.Join(dataDir, "models", "sherpa-onnx-streaming-zipformer-de-kroko-2025-08-06")
}

func removedDir(dataDir string) string { return filepath.Join(dataDir, ".removed") }

// discard deletes a file or folder. Windows does not delete a library the app has loaded, but
// moves it: such a file goes to a folder that the next start deletes (Begin).
func discard(dataDir, path string) error {
	if os.RemoveAll(path) == nil {
		return nil
	}
	bin := removedDir(dataDir)
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(path, func(f string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || os.Remove(f) == nil {
			return nil
		}
		to, err := os.MkdirTemp(bin, "")
		if err != nil {
			return err
		}
		return os.Rename(f, filepath.Join(to, filepath.Base(f)))
	})
}
