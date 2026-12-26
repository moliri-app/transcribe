// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocrapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/ocr"
)

// What LlamaParse puts into its grounded_items file: a page of 1000×500 with a heading, a line
// with words, a table and a text without places.
const parsedText = `{"success":true,"page_width":1000,"page_height":500,"items":[
 {"type":"heading","md":"# **Zinnteller**","grounding":{"source":"md","lines":[{"span":[0,16],"bbox":{"x":100,"y":50,"w":300,"h":40}}]}},
 {"type":"text","md":"Höhe 12\\_a cm","grounding":{"source":"md","lines":[{"span":[0,14],"bbox":{"x":100,"y":100,"w":200,"h":20},"words":[
   {"span":[0,5],"bbox":{"x":100,"y":100,"w":60,"h":20}},{"span":[6,11],"bbox":{"x":170,"y":100,"w":50,"h":20}},{"span":[12,14],"bbox":{"x":230,"y":100,"w":70,"h":20}}]}]}},
 {"type":"table","md":"<td>Nr.</td><td>7</td>","grounding":{"source":"md","rows":[[
   {"span":[4,7],"bbox":{"x":100,"y":200,"w":50,"h":20}},null,{"span":[16,17],"bbox":{"x":300,"y":200,"w":20,"h":20}}]]}},
 {"type":"text","md":"ohne Ort","bbox":[{"x":100,"y":300,"w":100,"h":20}]}]}`

func parseService(t *testing.T, upload func(w http.ResponseWriter, r *http.Request) bool, states ...string) (string, *[]string) {
	t.Helper()
	old := parsePoll
	parsePoll = time.Millisecond
	t.Cleanup(func() { parsePoll = old })
	calls := &[]string{}
	var srv *httptest.Server
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the key went to the file host")
		}
		_, _ = io.WriteString(w, strings.ReplaceAll(parsedText, "\n", "")+"\n")
	}))
	t.Cleanup(files.Close)
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer llx-key" {
			t.Errorf("key: %q", r.Header.Get("Authorization"))
		}
		if r.Method == http.MethodPost {
			if upload == nil || upload(w, r) {
				_, _ = io.WriteString(w, `{"id":"pjb-1","status":"PENDING"}`)
			}
			return
		}
		state := states[0]
		if len(states) > 1 {
			states = states[1:]
		}
		fmt.Fprintf(w, `{"job":{"id":"pjb-1","status":%q,"error_message":"no luck"},"result_content_metadata":{"grounded_items":{"presigned_url":%q}}}`, state, files.URL)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, calls
}

func parseEngine(url, model string) *Engine {
	return engine(Config{Provider: "llamaparse", URL: url, Model: model, Key: "llx-key", Agreed: parseTerms})
}

func TestLlamaParse(t *testing.T) {
	url, calls := parseService(t, func(w http.ResponseWriter, r *http.Request) bool {
		var c struct{ Tier, Version string }
		if err := json.Unmarshal([]byte(r.FormValue("configuration")), &c); err != nil || c.Tier != "agentic" || c.Version != parseVersion {
			t.Errorf("configuration: %v %+v", err, c)
		}
		f, h, err := r.FormFile("file")
		if err != nil || h.Filename != "image.jpg" {
			t.Fatalf("file: %v %+v", err, h)
		}
		f.Close()
		return true
	}, "PENDING", "RUNNING", "COMPLETED")
	res, err := parseEngine(url, ocria4B).Read(t.Context(), testImage(t), ocr.Options{Layout: "auto"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 4 || (*calls)[0] != "POST /api/v2/parse/upload" || (*calls)[3] != "GET /api/v2/parse/pjb-1" {
		t.Errorf("calls: %v", *calls)
	}
	p := res.Pages[0]
	var got []string
	for _, l := range p.Lines {
		got = append(got, l.Text)
	}
	if strings.Join(got, "|") != "Zinnteller|Höhe 12_a cm|Nr. 7|ohne Ort" {
		t.Fatalf("text: %q", got)
	}
	// the boxes are the image's: the service's page is 1000 wide
	fx := float64(p.Width) / 1000
	if b := p.Lines[0].BBox; b[0] != int(100*fx+0.5) || b[2] != int(400*fx+0.5)-int(100*fx+0.5) {
		t.Errorf("box %v of a page %d wide", b, p.Width)
	}
	if w := p.Lines[1].Words; len(w) != 3 || w[1].W != "12_a" {
		t.Errorf("words: %+v", w)
	}
	if p.Lines[0].Para == p.Lines[1].Para {
		t.Error("heading and text in one paragraph")
	}
}

func TestLlamaParseFails(t *testing.T) {
	kind := func(err error) string {
		var s *ServiceError
		if !errors.As(err, &s) {
			return fmt.Sprint(err)
		}
		return s.Kind
	}
	refuse := func(status int) func(http.ResponseWriter, *http.Request) bool {
		return func(w http.ResponseWriter, _ *http.Request) bool {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"detail":"no"}`)
			return false
		}
	}
	for status, want := range map[int]string{401: KindAuth, 402: KindRateLimit, 429: KindRateLimit, 500: KindServer} {
		url, _ := parseService(t, refuse(status), "COMPLETED")
		if _, err := parseEngine(url, ocria2B).Read(t.Context(), testImage(t), ocr.Options{}, 1); kind(err) != want {
			t.Errorf("%d: %v, want %s", status, err, want)
		}
	}
	url, _ := parseService(t, nil, "FAILED")
	if _, err := parseEngine(url, ocria2B).Read(t.Context(), testImage(t), ocr.Options{}, 1); kind(err) != KindServer || !strings.Contains(err.Error(), "no luck") {
		t.Errorf("failed job: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	url, _ = parseService(t, func(http.ResponseWriter, *http.Request) bool { cancel(); return true }, "PENDING")
	if _, err := parseEngine(url, ocria2B).Read(ctx, testImage(t), ocr.Options{}, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// Nothing goes to LlamaIndex before the user agreed to what it costs and how long it keeps images,
// as the app says it now.
func TestLlamaParseNeedsAgreement(t *testing.T) {
	url, calls := parseService(t, nil, "COMPLETED")
	for _, agreed := range []string{"", "2020-01-01"} {
		e := engine(Config{Provider: "llamaparse", URL: url, Model: ocria2B, Key: "llx-key", Agreed: agreed})
		if _, err := e.Read(t.Context(), testImage(t), ocr.Options{}, 1); !errors.Is(err, ErrNotAgreed) || len(*calls) != 0 {
			t.Errorf("agreed %q: %v, calls %v", agreed, err, *calls)
		}
	}
	p := prefs.Prefs{}
	p.OCRAPI.Provider = "llamaparse"
	if c := Of(p).Filled(); !strings.Contains(c.URL, ".eu.") || c.Model != ocria2B || c.Agreed != "" {
		t.Errorf("as it comes: %+v", c)
	}
	p.Agree("llamaparse", parseTerms)
	if c := Of(p); c.Agreed != parseTerms {
		t.Errorf("agreed: %+v", c)
	}
}
