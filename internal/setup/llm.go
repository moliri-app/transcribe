// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/models"
	"github.com/moliri-app/transcribe/proc"
)

// The language model for summaries (docs/summaries.md) and for Moliri's filter in plain words
// (docs/filter-api.md) is not shipped either: Gemma 4 E4B (4-bit, Google's own GGUF, 5.2 GB; why this
// one is in docs/summary-models.md) and llama.cpp's server program (25 MB) come when Moliri first asks
// or on the settings page, each pinned by its checksum. The server runs as a child process of the
// app (internal/llm).

// LLMDir holds the server program (llama/) and the model.
func LLMDir(dataDir string) string { return filepath.Join(dataDir, "llm") }

// LlamaDir holds llama.cpp's server and its libraries.
func LlamaDir(dataDir string) string { return filepath.Join(LLMDir(dataDir), "llama") }

// LLMModel is the model's file.
func LLMModel(dataDir string) string { return filepath.Join(LLMDir(dataDir), llmFile.name) }

// LLMModelName names the model for callers that say which one answered.
const LLMModelName = "Gemma 4 E4B (QAT, Q4_0)"

// llama.cpp b12110 is its release v0.9.0 (2026-11-04).
const llamaBase = "https://github.com/ggml-org/llama.cpp/releases/download/b12110/"

type llamaArchive struct{ name, sum string }

var llamaArchives = map[string]llamaArchive{
	"windows/amd64": {"llama-b12110-bin-win-cpu-x64.zip", "98901e327c252875accaf2d1bf364e10e868843b0b63468baad1aa945cdc5da2"},
	"windows/arm64": {"llama-b12110-bin-win-cpu-arm64.zip", "f8d20fb07d0b499988ced8963afcd5ded2d2cdd9983b757fbc7e51c4abd722e8"},
	"linux/amd64":   {"llama-b12110-bin-ubuntu-x64.tar.gz", "368227edcc229be5f9bed16a2223d79b5e41d0ac2e19bcf5825e82291c060e55"},
	"linux/arm64":   {"llama-b12110-bin-ubuntu-arm64.tar.gz", "4758b51335e37b4346251f2687d64841ff1c07ecb27fc46323945bb2ec9c44d2"},
	"darwin/arm64":  {"llama-b12110-bin-macos-arm64.tar.gz", "4f5b8de12e0b9516658ca6a5764c6ffb3d7c659c3dd538556b1413c7b4050662"},
}

const llmBase = "https://huggingface.co/google/gemma-4-E4B-it-qat-q4_0-gguf/resolve/4b4a2c1d584be7264f87aac328a1bc739ce81b6c/"

var llmFile = struct {
	name, sum string
	size      int64
}{"gemma-4-E4B_q4_0-it.gguf", "676c35070db6dbe52f93e9c864ee0fba4eddea94b9c875d9cb10daff453fbaee", 5154941280}

// llmFormer is the model of the versions before (Qwen 2.5 7B, 4.7 GB). It goes once the present
// one is there.
const llmFormer = "qwen2.5-7b-instruct-q4_k_m-*.gguf*"

// LLMSizeMB is the whole download, for a page to say what a click costs.
const LLMSizeMB = 4940

var llmMu sync.Mutex

// LlamaServer is the path of llama.cpp's server program.
func LlamaServer(dataDir string) string {
	name := "llama-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(LlamaDir(dataDir), name)
}

// LLMSupported reports whether there is a server program for this system.
func LLMSupported() bool {
	_, ok := llamaArchives[runtime.GOOS+"/"+runtime.GOARCH]
	return ok
}

// LLMInstalled reports whether the server program and the model are in place.
func LLMInstalled(dataDir string) bool {
	if _, err := os.Stat(LlamaServer(dataDir)); err != nil {
		return false
	}
	st, err := os.Stat(LLMModel(dataDir))
	return err == nil && st.Size() == llmFile.size
}

// FetchLLM downloads what is missing: the server program, then the model. A model download that
// broke off goes on where it stopped. One download runs at a time; a second caller waits for it
// and then finds the files there.
func FetchLLM(ctx context.Context, dataDir string) (err error) {
	llmMu.Lock()
	defer llmMu.Unlock()
	defer func() {
		if err != nil {
			models.Track("llm", "error", 0, 0, err)
		} else {
			models.Track("llm", "done", 0, 0, nil)
		}
	}()
	if LLMInstalled(dataDir) {
		return nil
	}
	models.Track("llm", "downloading", 0, 0, nil)
	if _, err := os.Stat(LlamaServer(dataDir)); err != nil {
		if err := fetchLlama(ctx, dataDir); err != nil {
			return err
		}
	}
	if !LLMInstalled(dataDir) {
		if err := resumeDownload(ctx, llmBase+llmFile.name, llmFile.sum, LLMModel(dataDir), llmFile.size); err != nil {
			return err
		}
	}
	dropFormerLLM(dataDir)
	// Then the build for the graphics card, where there is one the model runs faster on.
	chooseLLMBuild(ctx, dataDir)
	return nil
}

// dropFormerLLM removes the model of the versions before and what was kept for it: the prompts it
// has read, and the choice of the device where that came from measuring it.
func dropFormerLLM(dataDir string) {
	files, _ := filepath.Glob(filepath.Join(LLMDir(dataDir), llmFormer))
	if len(files) == 0 {
		return
	}
	prompts, _ := filepath.Glob(filepath.Join(LLMDir(dataDir), "cache", "prompt-*.bin"))
	for _, f := range append(files, prompts...) {
		os.Remove(f)
	}
	var c llmChoice
	if data, err := os.ReadFile(llmChoiceFile(dataDir)); err == nil && json.Unmarshal(data, &c) == nil && len(c.Speeds) > 0 {
		os.Remove(llmChoiceFile(dataDir))
	}
}

// fetchLlama unpacks llama.cpp's server program and its libraries into LlamaDir.
func fetchLlama(ctx context.Context, dataDir string) error {
	a, ok := llamaArchives[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return fmt.Errorf("no language model server for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return fetchLlamaInto(ctx, dataDir, LlamaDir(dataDir), []llamaArchive{a})
}

// fetchLlamaInto unpacks the archives of one build into dir; the first one holds the server.
func fetchLlamaInto(ctx context.Context, dataDir, dir string, archives []llamaArchive) error {
	if err := os.MkdirAll(LLMDir(dataDir), 0o755); err != nil {
		return err
	}
	tmp := dir + ".tmp"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	for _, a := range archives {
		archive := filepath.Join(LLMDir(dataDir), a.name+".tmp")
		err := download(ctx, "llm", llamaBase+a.name, a.sum, archive)
		if err == nil {
			err = unpackLlama(ctx, archive, a.name, tmp)
		}
		os.Remove(archive)
		if err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(tmp, filepath.Base(LlamaServer(dataDir)))); err != nil {
		return fmt.Errorf("llama-server not found in %s", archives[0].name)
	}
	os.RemoveAll(dir)
	return fileutil.Rename(tmp, dir)
}

func unpackLlama(ctx context.Context, archive, name, dir string) error {
	if strings.HasSuffix(name, ".zip") {
		return unzipLlama(archive, dir)
	}
	cmd := proc.Hide(exec.CommandContext(ctx, "tar", "-xzf", archive, "-C", dir, "--strip-components=1"))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("tar: %w: %s", err, out)
	}
	return nil
}

// unzipLlama takes the server program and the libraries; the archive's other tools stay out.
func unzipLlama(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		base := filepath.Base(zf.Name)
		if zf.FileInfo().IsDir() || !(base == "llama-server.exe" || strings.HasSuffix(base, ".dll") || strings.HasPrefix(base, "LICENSE")) {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		err = writeAtomically(filepath.Join(dir, base), rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// resumeDownload fetches url into path, going on from path+".part" where an earlier try stopped,
// and checks the SHA-256 of the whole. total is its size, for the progress.
func resumeDownload(ctx context.Context, url, sum, path string, total int64) error {
	part := path + ".part"
	h := sha256.New()
	var have int64
	if f, err := os.Open(part); err == nil {
		have, _ = io.Copy(h, f)
		f.Close()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	switch {
	case resp.StatusCode == http.StatusPartialContent && have > 0:
	case resp.StatusCode == http.StatusOK:
		// The server sends it all again: start over.
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		h.Reset()
		have = 0
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && have > 0:
		// The part is whole already (or longer than the file): check it below.
	default:
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		models.Track("llm", "downloading", have, total, nil)
		_, err = io.Copy(io.MultiWriter(f, h), &trackedReader{r: resp.Body, done: have, total: total})
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		os.Remove(part) // a broken part would fail every next try
		return fmt.Errorf("%s: checksum %s, want %s", url, got, sum)
	}
	return fileutil.Rename(part, path)
}

// trackedReader reports the progress of the model download.
type trackedReader struct {
	r           io.Reader
	done, total int64
	last        int64
}

func (t *trackedReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	t.done += int64(n)
	if t.done-t.last >= 4<<20 || errors.Is(err, io.EOF) {
		t.last = t.done
		models.Track("llm", "downloading", t.done, t.total, nil)
	}
	return n, err
}
