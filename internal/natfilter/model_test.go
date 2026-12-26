// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package natfilter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/llm"
)

// TestWithModel asks the real model, when TRANSCRIBE_LLM_DIR names a folder with llama/ (the
// server program) and the model's GGUF files, and TRANSCRIBE_FILTER_CATALOG a catalog text
// (Moliri's), with TRANSCRIBE_FILTER_FIELDS the field catalog as JSON (entries with `value`).
// It asks twice, then once more after a restart, and logs the times: the second and third
// question should read only the sentence. TRANSCRIBE_LLM_BUILD names another build's folder
// beside llama/ (llama-cuda13, llama-vulkan) and TRANSCRIBE_LLM_ARGS its device arguments
// (default "-ngl 0").
func TestWithModel(t *testing.T) {
	dir, catalogFile := os.Getenv("TRANSCRIBE_LLM_DIR"), os.Getenv("TRANSCRIBE_FILTER_CATALOG")
	if dir == "" || catalogFile == "" {
		t.Skip("TRANSCRIBE_LLM_DIR and TRANSCRIBE_FILTER_CATALOG not set")
	}
	catalog, err := os.ReadFile(catalogFile)
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct{ Value string }
	if data, err := os.ReadFile(os.Getenv("TRANSCRIBE_FILTER_FIELDS")); err == nil {
		json.Unmarshal(data, &entries)
	}
	var fields []string
	for _, e := range entries {
		fields = append(fields, e.Value)
	}
	models, _ := filepath.Glob(filepath.Join(dir, "*00001-of-*.gguf"))
	if len(models) == 0 {
		t.Fatal("no model in", dir)
	}
	build := llm.Build{Name: "test", Program: filepath.Join(dir, "llama", "llama-server.exe"), Args: []string{"-ngl", "0"}}
	if b := os.Getenv("TRANSCRIBE_LLM_BUILD"); b != "" {
		build.Program = filepath.Join(dir, b, "llama-server.exe")
	}
	if a := os.Getenv("TRANSCRIBE_LLM_ARGS"); a != "" {
		build.Args = strings.Fields(a)
	}
	newServer := func() *llm.Server {
		return &llm.Server{Program: build.Program, Model: models[0], CacheDir: filepath.Join(dir, "cache"),
			Builds: func(context.Context) ([]llm.Build, error) { return []llm.Build{build}, nil }}
	}
	key := sha256.Sum256([]byte(Prefix(string(catalog))))
	ask := func(s *llm.Server, text string) {
		req := llm.Request{JSON: true, MaxTokens: MaxTokens, CacheKey: hex.EncodeToString(key[:12])}
		for _, m := range Messages(text, string(catalog)) {
			req.Messages = append(req.Messages, llm.Message{Role: m.Role, Content: m.Content})
		}
		var last llm.Progress
		began := time.Now()
		ans, err := s.Chat(context.Background(), req, func(p llm.Progress) {
			if p.Stage != last.Stage || p.Stage == "reading" {
				t.Logf("%6.1f s %s %d/%d (cached %d)", time.Since(began).Seconds(), p.Stage, p.Done, p.Total, p.Cached)
			}
			last = p
		})
		if err != nil {
			t.Fatal(err)
		}
		res, ok := Parse(ans.Content, fields)
		t.Logf("%q: %.1f s, prompt %d (cached %d), %d tokens written; %v %+v", text, ans.Seconds, ans.PromptTokens, ans.CachedTokens, ans.Tokens, ok, res)
	}
	s := newServer()
	ask(s, "Gemälde nach 1900 ohne Standort")
	ask(s, "Skulpturen aus Japan")
	s.Stop()
	time.Sleep(time.Second)
	s = newServer()
	defer s.Stop()
	ask(s, "Objekte von Frans Hals mit Bild")
}

// questions are asked by TestAnswers about the fields of Moliri's demo collection (Cleveland). Each
// has the conditions it stands for, one line each: field, comparison and value as patterns, since
// several can be right; "|||" parts whole answers that would both do.
var questions = []struct{ text, want string }{
	{"Gemälde nach 1900 ohne Standort", `Objektart;equals|contains;Painting
Datierung (von|bis);greater;1900
Dauerstandort;empty;
|||
Objektart;equals|contains;Painting
Datierung (von|bis);greater;1900
__links.location;has_no_link;`},
	{"Skulpturen aus Japan", `Objektart;equals|contains;Sculpture
Kulturkreis|Entstehungsort;equals|contains;Japan`},
	{"Objekte von Edgar Degas mit Versicherungswert", `Urheber|Künstler/in|Urheber .Normdatensatz.;equals|contains;.*Degas.*
Versicherungswert;not_empty;`},
	{"Objekte, die höher als 50 cm sind", `Höhe;greater;50`},
	{"alles ohne Zustandsbericht", `Zustandsbericht;empty;`},
	{"ausgeliehene Objekte, deren Leihe vor dem 1. März 2026 endet", `Leihstatus;equals|contains;Entliehen
Leihende;less;2026-03-01`},
	{"Objekte mit Verdacht auf NS-Raubkunst", `NS-Provenienzverdacht;equals;1|ja`},
	{"Objekte, bei denen Pflichtfelder fehlen", `__conditions.required;violated;`},
	{"Öl auf Leinwand vor 1800", `Technik;equals|contains;oil on canvas
Datierung (von|bis);less;1800`},
	{"Objekte mit verknüpften Dokumenten", `__links.document;has_link;`},
	{"zwischen 1950 und 1960 erworben", `Zugangsdatum;greater(_or_equal)?;19(50|49).*
Zugangsdatum;less(_or_equal)?;19(60|61).*`},
	{"Objekte aus Frankreich oder Italien", `Kulturkreis|Entstehungsort;equals|contains;France
Kulturkreis|Entstehungsort;equals|contains;Italy`},
	{"Objekte, die nicht ausgestellt sind", `Ausgestellt;equals;0|nein
|||
Ausgestellt;not_equals;1|ja`},
	{"Inventarnummern mit 1914", `Inventarnummer;contains;1914`},
	{"Gemälde aus dem 19. Jahrhundert", `Objektart;equals|contains;Painting
Epoche;equals|contains;19th century
|||
Objektart;equals|contains;Painting
Datierung von;greater(_or_equal)?;1(800|801|799)
Datierung (bis|von);less(_or_equal)?;1(900|899|901)`},
	{"schwerer als 10 Kilo und mit Kurierbegleitung", `Gewicht;greater;10(000)?
Kurierbegleitung;equals;1|ja`},
	{"grüne Objekte ohne Bild", `Bilddateiname|Bildadresse;empty;
|||
Bilddateiname|Bildadresse;empty;
Objektbeschreibung;contains;grün.*`},
	{"Leihgaben der Sammlung Grünewald", `Leihgeber|Kreditlinie;equals|contains;.*Grünewald.*`},
}

func meant(got []Condition, want string) bool {
	lines := strings.Split(strings.TrimSpace(want), "\n")
	if len(lines) != len(got) {
		return false
	}
	used := map[int]bool{}
next:
	for _, line := range lines {
		p := strings.Split(line, ";")
		for i, c := range got {
			is := func(pattern, s string) bool { return regexp.MustCompile("^(" + pattern + ")$").MatchString(s) }
			if !used[i] && is(p[0], c.Field) && is(p[1], c.Comparison) && (p[2] == "" || is(p[2], c.Value)) {
				used[i] = true
				continue next
			}
		}
		return false
	}
	return true
}

// TestAnswers counts how many of the questions a model gets right; docs/summary-models.md has the
// results. The variables are those of TestWithModel, and TRANSCRIBE_LLM_MODEL the model's file.
func TestAnswers(t *testing.T) {
	model := os.Getenv("TRANSCRIBE_LLM_MODEL")
	catalog, err := os.ReadFile(os.Getenv("TRANSCRIBE_FILTER_CATALOG"))
	if model == "" || err != nil {
		t.Skip("TRANSCRIBE_LLM_MODEL and TRANSCRIBE_FILTER_CATALOG not set")
	}
	var entries []struct{ Value string }
	data, err := os.ReadFile(os.Getenv("TRANSCRIBE_FILTER_FIELDS"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	var fields []string
	for _, e := range entries {
		fields = append(fields, e.Value)
	}
	build := llm.Build{Name: "test", Program: os.Getenv("TRANSCRIBE_LLM_PROGRAM"), Args: strings.Fields(os.Getenv("TRANSCRIBE_LLM_ARGS"))}
	s := &llm.Server{Program: build.Program, Model: model, Builds: func(context.Context) ([]llm.Build, error) { return []llm.Build{build}, nil }}
	defer s.Stop()
	right, seconds := 0, 0.0
	for i, q := range questions {
		req := llm.Request{JSON: true, MaxTokens: MaxTokens}
		for _, m := range Messages(q.text, string(catalog)) {
			req.Messages = append(req.Messages, llm.Message{Role: m.Role, Content: m.Content})
		}
		ans, err := s.Chat(context.Background(), req, nil)
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 { // the first one reads the catalog
			seconds += ans.Seconds
		} else {
			t.Logf("first question: %.1f s, %d tokens", ans.Seconds, ans.PromptTokens)
		}
		res, _ := Parse(ans.Content, fields)
		ok := false
		for _, want := range strings.Split(q.want, "|||") {
			ok = ok || meant(res.Conditions, want)
		}
		if ok {
			right++
		} else {
			t.Logf("wrong: %q: %v, not understood %q, made up %q", q.text, res.Conditions, res.NotUnderstood, res.Dropped)
		}
	}
	t.Logf("%d of %d right, %.1f s a question", right, len(questions), seconds/float64(len(questions)-1))
}
