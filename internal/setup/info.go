// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/tinyasr"
)

// Component is one thing the app needs on disk, as shown on the settings page.
type Component struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	Size      int64  `json:"size"`
	State     string `json:"state"` // "", pending, downloading, done, error
	Done      int64  `json:"done"`
	Total     int64  `json:"total"`
	Error     string `json:"error,omitempty"`
	ErrorMsg  *msg.M `json:"errorMsg,omitempty"` // Error for the interface to translate (internal/msg)
	OnDemand  bool   `json:"onDemand"`           // not fetched at startup
	Device    string `json:"device,omitempty"`   // the graphics card it runs on
	Package   string `json:"package"`            // the package it belongs to (Packages)
	Weight    int64  `json:"weight,omitempty"`   // about what its download weighs, where known
}

// DirSize sums the size of all files below dir.
func DirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, e := d.Info(); e == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func sizeOf(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if st.IsDir() {
		return DirSize(path)
	}
	return st.Size()
}

// packageOf is the package a component is listed under.
func packageOf(name string) string {
	switch name {
	case "ppocr", "tesseract":
		return Images
	case "llm":
		return Summaries
	case "embed":
		return Embed
	case "runtime-cuda", "nvidia":
		return GPUParts
	}
	return Speech
}

var modelOrder = []string{"parakeet", "german", models.TinyLID, "whisper-base", "whisper-turbo", "ced", "segmentation", "campplus", "silero"}

// Info lists runtime, ffmpeg and all models with their locations, sizes and download state.
// ffmpegPath is whatever media.Tool("ffmpeg") resolved to.
func Info(dataDir, ffmpegPath string) []Component {
	status := map[string]models.Status{}
	items, _ := models.Snapshot()
	for _, it := range items {
		status[it.Name] = it
	}
	var out []Component
	add := func(c Component) {
		c.Label, c.Package, c.Weight = models.Label(c.Name), packageOf(c.Name), partSizes[c.Name][0]
		switch c.Name {
		case "ppocr":
			for _, f := range PPOCRModels(dataDir) {
				c.Weight += ppocrSizes[f]
			}
		case TinyASR:
			c.Weight = partSizes[models.TinyVAD][0] + partSizes[models.TinyLID][0]
			for _, x := range livePacks(prefs.Load(dataDir)) {
				c.Weight += x.Size
			}
		case "llm":
			c.Weight = LLMSizeMB << 20
		}
		if st, ok := status[c.Name]; ok {
			c.State, c.Done, c.Total, c.Error, c.ErrorMsg = st.State, st.Done, st.Total, st.Error, msg.Of(st.Err())
		}
		out = append(out, c)
	}

	libDir := models.FindLib(os.Getenv("SHERPA_LIB"), exeDir(), filepath.Join(dataDir, "lib"))
	if libDir == "" {
		libDir = filepath.Join(dataDir, "lib")
	}
	add(Component{Name: "runtime", Path: libDir, Installed: models.FindLib(libDir) != "", Size: sizeUnder(dataDir, libDir)})
	cudaDir := CudaLibDir(dataDir)
	add(Component{Name: "runtime-cuda", Path: cudaDir, Installed: models.FindLib(cudaDir) != "", Size: sizeOf(cudaDir), OnDemand: true})
	nvDir := NvidiaLibDir(dataDir)
	nvSize := sizeOf(nvDir)
	add(Component{Name: "nvidia", Path: nvDir, Installed: nvSize > 0, Size: nvSize, OnDemand: true})

	ff := Component{Name: "ffmpeg", Path: ffmpegPath}
	if p, err := exec.LookPath(ffmpegPath); err == nil {
		ff.Path, ff.Installed, ff.Size = p, true, sizeUnder(dataDir, p)
	}
	add(ff)

	if TesseractLibSupported() {
		dir := TesseractDir(dataDir)
		add(Component{Name: "tesseract", Path: dir, Installed: TesseractLibInstalled(dataDir), Size: sizeOf(dir), OnDemand: true})
	}
	ppocr := PPOCRDir(dataDir)
	add(Component{Name: "ppocr", Path: ppocr, Installed: PPOCRInstalled(dataDir), Size: sizeOf(ppocr), OnDemand: true})
	emb := EmbedDir(dataDir)
	add(Component{Name: "embed", Path: emb, Installed: EmbedInstalled(dataDir), Size: sizeOf(emb), OnDemand: true})
	if LLMSupported() {
		llm := LLMDir(dataDir)
		_, device := LLMDevice(dataDir)
		add(Component{Name: "llm", Path: llm, Installed: LLMInstalled(dataDir), Size: sizeOf(llm), OnDemand: true, Device: device})
	}

	s := models.Set{Dir: filepath.Join(dataDir, "models")}
	for _, n := range modelOrder {
		check, root, _ := s.Locate(n)
		_, err := os.Stat(check)
		onDemand := n == "whisper-turbo" || n == "whisper-base" && tinyasr.Supported()
		if n == models.TinyLID { // all of TinyASR's files are shown as one, in one folder
			n = TinyASR
			if !tinyasr.Supported() {
				continue
			}
		}
		add(Component{Name: n, Path: root, Installed: err == nil, Size: sizeOf(root), OnDemand: onDemand})
	}
	return out
}

// sizeUnder measures path only if it lives inside dataDir (never the whole exe folder or system dirs).
func sizeUnder(dataDir, path string) int64 {
	rel, err := filepath.Rel(dataDir, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return 0
	}
	return sizeOf(path)
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}
