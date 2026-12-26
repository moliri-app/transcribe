// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package summary

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/llm"
)

// TestWithModel summarises real transcripts with a real model and logs time and memory: the
// measurements of docs/summary-models.md. TRANSCRIBE_SUMMARY_PROGRAM is llama-server,
// TRANSCRIBE_SUMMARY_MODEL the GGUF file, TRANSCRIBE_SUMMARY_ARGS the device arguments,
// TRANSCRIBE_SUMMARY_TEXTS a folder of transcripts (<name>.json: a list of turns) and
// TRANSCRIBE_SUMMARY_OUT the folder for the summaries (<name>.json each).
func TestWithModel(t *testing.T) {
	env := func(k string) string { return os.Getenv("TRANSCRIBE_SUMMARY_" + k) }
	if env("MODEL") == "" {
		t.Skip("TRANSCRIBE_SUMMARY_MODEL not set")
	}
	build := llm.Build{Name: "test", Program: env("PROGRAM"), Args: strings.Fields(env("ARGS"))}
	s := &llm.Server{Program: build.Program, Model: env("MODEL"),
		Builds: func(context.Context) ([]llm.Build, error) { return []llm.Build{build}, nil }}
	defer s.Stop()
	began := time.Now()
	if err := s.Warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	loaded := time.Since(began).Seconds()
	// the first question on a graphics card also prepares its kernels
	s.Chat(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: "Hallo"}}, MaxTokens: 1}, nil)
	files, _ := filepath.Glob(filepath.Join(env("TEXTS"), "*.json"))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var turns []Turn
		if err := json.Unmarshal(data, &turns); err != nil {
			t.Fatal(err)
		}
		var read, wrote, asked int
		var readSec, writeSec float64
		var answers []string
		ask := func(ctx context.Context, system, user string, maxTokens int, report func(read, written float64)) (string, error) {
			start := time.Now()
			var first time.Time
			a, err := s.Chat(ctx, llm.Request{JSON: true, MaxTokens: maxTokens, Messages: []llm.Message{
				{Role: "system", Content: system}, {Role: "user", Content: user}}}, func(p llm.Progress) {
				if p.Stage == "writing" && first.IsZero() {
					first = time.Now()
				}
			})
			if errors.Is(err, llm.ErrTooLong) {
				t.Logf("%s: too long at an estimate of %d tokens", name, Tokens(user))
				return "", ErrTooLong
			}
			if err != nil {
				return "", err
			}
			asked++
			read += a.PromptTokens - a.CachedTokens
			wrote += a.Tokens
			readSec += first.Sub(start).Seconds()
			writeSec += time.Since(first).Seconds()
			answers = append(answers, a.Content)
			t.Logf("%s: question %d, %d tokens (estimated %d), wrote %d", name, asked, a.PromptTokens, Tokens(system+user), a.Tokens)
			return a.Content, nil
		}
		start := time.Now()
		got, err := Make(context.Background(), ask, turns, Options{Language: "German"})
		if err != nil {
			t.Errorf("%s: %v (%q)", name, err, answers)
			continue
		}
		out := map[string]any{"summary": got, "seconds": time.Since(start).Seconds(), "loaded": loaded, "questions": asked,
			"read": read, "wrote": wrote, "readPerSecond": float64(read) / readSec, "writePerSecond": float64(wrote) / writeSec,
			"memory": memory()}
		data, _ = json.MarshalIndent(out, "", "  ")
		os.MkdirAll(env("OUT"), 0o755)
		if err := os.WriteFile(filepath.Join(env("OUT"), name+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %.1f s, read %.0f/s, wrote %.0f/s", name, time.Since(start).Seconds(), float64(read)/readSec, float64(wrote)/writeSec)
	}
}

// memory is what llama-server takes, in MB: on the graphics card, and the most it held in main
// memory, of which the model's file is a part (Windows maps it).
func memory() map[string]string {
	run := func(name string, args ...string) string {
		out, _ := exec.Command(name, args...).Output()
		return strings.TrimSpace(string(out))
	}
	return map[string]string{
		"card": run("nvidia-smi", "--query-gpu=memory.used", "--format=csv,noheader,nounits"),
		"main": run("powershell", "-NoProfile", "-Command",
			"(Get-Process llama-server | Measure-Object PeakWorkingSet64 -Maximum).Maximum / 1MB -as [int]"),
		"private": run("powershell", "-NoProfile", "-Command",
			"(Get-Process llama-server | Measure-Object PrivateMemorySize64 -Maximum).Maximum / 1MB -as [int]"),
	}
}
