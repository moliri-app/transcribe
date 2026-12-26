// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestResumeDownload: a model download that broke off goes on where it stopped, and a broken part
// is not kept.
func TestResumeDownload(t *testing.T) {
	data := bytes.Repeat([]byte("Gemma 4 E4B "), 100000)
	sum := sha256.Sum256(data)
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "model.gguf", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "model.gguf")
	os.WriteFile(path+".part", data[:300000], 0o644)
	if err := resumeDownload(context.Background(), srv.URL, hex.EncodeToString(sum[:]), path, int64(len(data))); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, data) || len(ranges) != 1 || ranges[0] != "bytes=300000-" {
		t.Fatalf("%d bytes, ranges %v", len(got), ranges)
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Error("part left behind")
	}

	// A part that does not belong to the file fails the checksum and is dropped.
	other := filepath.Join(t.TempDir(), "other.gguf")
	os.WriteFile(other+".part", []byte("not Gemma"), 0o644)
	err := resumeDownload(context.Background(), srv.URL, hex.EncodeToString(sum[:]), other, int64(len(data)))
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("broken part: %v", err)
	}
	if _, err := os.Stat(other + ".part"); !os.IsNotExist(err) {
		t.Error("broken part kept")
	}
}

// TestDropFormerLLM: once the present model is there, the one before goes with the prompts it has
// read and the choice of the device it was measured for; an NVIDIA graphics card stays chosen.
func TestDropFormerLLM(t *testing.T) {
	for choice, stays := range map[string]bool{
		`{"build":"cuda13","device":"RTX"}`:                    true,
		`{"build":"cpu","speeds":{"cpu":{"read":30,"write":2}}}`: false,
	} {
		dir := t.TempDir()
		put := func(name, text string) string {
			p := filepath.Join(LLMDir(dir), name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(text), 0o644)
			return p
		}
		model := put(llmFile.name, "new")
		device := put("device.json", choice)
		dropFormerLLM(dir) // nothing to drop: the prompts of the present model stay
		prompt := put("cache/prompt-abc-cuda13.bin", "read")
		dropFormerLLM(dir)
		if !exists(prompt) || !exists(device) {
			t.Fatal("the present model lost what is kept for it")
		}
		gone := []string{prompt, put("qwen2.5-7b-instruct-q4_k_m-00001-of-00002.gguf", "old"), put("qwen2.5-7b-instruct-q4_k_m-00002-of-00002.gguf.part", "old")}
		dropFormerLLM(dir)
		for _, f := range gone {
			if exists(f) {
				t.Errorf("%s is still there", filepath.Base(f))
			}
		}
		if !exists(model) || exists(device) != stays {
			t.Errorf("model %v, device %v, want true, %v", exists(model), exists(device), stays)
		}
	}
}

// TestVulkanDevice: the graphics cards in what llama-server --list-devices prints.
func TestVulkanDevice(t *testing.T) {
	out := "load_backend: loaded Vulkan backend from ggml-vulkan.dll\nAvailable devices:\n  Vulkan0: Intel(R) UHD Graphics (32631 MiB, 32631 MiB free)\n  Vulkan1: NVIDIA RTX A3000 Laptop GPU (5989 MiB, 5221 MiB free)\n"
	m := vulkanLine.FindAllStringSubmatch(out, -1)
	if len(m) != 2 || m[0][1] != "Intel(R) UHD Graphics" || m[1][1] != "NVIDIA RTX A3000 Laptop GPU" {
		t.Errorf("got %q", m)
	}
	if vulkanLine.MatchString("Available devices:\n") {
		t.Error("a device where there is none")
	}
}
