// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/tiff"

	"github.com/moliri-app/transcribe/internal/imagetext"
	"github.com/moliri-app/transcribe/internal/queue"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/ocr"
)

// waitQueue runs the queue until it has nothing left to do.
func waitQueue(t *testing.T, s *Server) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s.Queue.Start(ctx)
	defer func() { cancel(); s.Queue.Wait() }()
	for range 200 {
		busy := false
		for _, j := range s.Queue.List() {
			busy = busy || j.Status == "queued" || j.Status == "running"
		}
		if !busy {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the queue did not finish")
}

func TestImageInTheLibrary(t *testing.T) {
	s, f := newOCRServer(t)
	w := do(s, "POST", "/api/upload?name=Karteikarte.jpg", "jpeg bytes", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Karteikarte.jpg"`) {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	// a recording of the same stem gets a name of its own
	w = do(s, "POST", "/api/upload?name=Karteikarte.mp3", "mp3", nil)
	if !strings.Contains(w.Body.String(), `"Karteikarte (2).mp3"`) {
		t.Errorf("same stem: %s", w.Body)
	}

	var items []map[string]any
	_ = json.Unmarshal(do(s, "GET", "/api/index", "", nil).Body.Bytes(), &items)
	var item map[string]any
	for _, it := range items {
		if it["name"] == "Karteikarte.jpg" {
			item = it
		}
	}
	if item == nil || item["image"] != true || item["summary"] != nil || item["view"] != "/api/image/view?name=Karteikarte.jpg" {
		t.Fatalf("index before reading: %v", item)
	}

	w = do(s, "POST", "/api/queue/add", `{"audio":["Karteikarte.jpg"],"ocr":{"languages":"eng","layout":"block"}}`, nil)
	if w.Code != 200 {
		t.Fatalf("queue: %d %s", w.Code, w.Body)
	}
	waitQueue(t, s)
	if j := s.Queue.List()[0]; j.Status != "done" {
		t.Fatalf("job: %+v %v", j, j.Error)
	}
	if string(f.image) != "jpeg bytes" || f.options != (ocr.Options{Languages: "eng", Layout: "block"}) {
		t.Errorf("engine got %q %+v", f.image, f.options)
	}

	var got struct {
		OK          bool                  `json:"ok"`
		Name        string                `json:"name"`
		Result      *imagetext.Final      `json:"result"`
		Options     jobs.OCROptions       `json:"options"`
		Corrections imagetext.Corrections `json:"corrections"`
	}
	w = do(s, "GET", "/api/image?stem=Karteikarte", "", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || !got.OK || got.Result == nil || got.Result.Text() != "Zinnteller" ||
		got.Options.Languages != "eng" {
		t.Fatalf("image: %v %s", err, w.Body)
	}

	w = do(s, "POST", "/api/image/corrections?stem=Karteikarte", `{"lines":[{"page":0,"bbox":[0,0,10,5],"text":"Zinnteller, graviert"}]}`, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"machine_text":"Zinnteller"`) {
		t.Fatalf("corrections: %d %s", w.Code, w.Body)
	}

	// read again without options: as before, and the correction stays
	do(s, "POST", "/api/queue/add", `{"audio":["Karteikarte.jpg"]}`, nil)
	f.options = ocr.Options{}
	waitQueue(t, s)
	if f.options.Languages != "eng" {
		t.Errorf("read again with %+v", f.options)
	}
	_ = json.Unmarshal(do(s, "GET", "/api/index", "", nil).Body.Bytes(), &items)
	for _, it := range items {
		if it["name"] == "Karteikarte.jpg" {
			sum, _ := it["summary"].(map[string]any)
			if sum["preview"] != "Zinnteller, graviert" || sum["edits"] != 1.0 || sum["lines"] != 1.0 {
				t.Errorf("summary: %v", sum)
			}
		}
	}

	if w := do(s, "GET", "/api/image?stem=Karteikarte%20(2)", "", nil); w.Code != 404 {
		t.Errorf("a recording is no image: %d", w.Code)
	}
	if w := do(s, "POST", "/api/delete?name=Karteikarte.jpg", "", nil); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(s.resultsDir(), "Karteikarte")); !os.IsNotExist(err) {
		t.Errorf("results stay: %v", err)
	}
}

// An image the engine cannot read ends its job with a message the interface translates; what the
// engine said stays in it. A program asking gets the same message beside the German text.
func TestUnreadableImageIsAMessage(t *testing.T) {
	s, _ := newOCRServer(t)
	do(s, "POST", "/api/upload?name=Foto.webp", "kaputt", nil)
	do(s, "POST", "/api/queue/add", `{"audio":["Foto.webp"]}`, nil)
	waitQueue(t, s)
	j := s.Queue.List()[0]
	if j.Status != queue.Failed || j.Error == nil || *j.Error != "Das Bild lässt sich nicht lesen." ||
		j.ErrorMsg == nil || j.ErrorMsg.Key != "image.unreadable" || j.ErrorMsg.Args["error"] != ocr.ErrImage.Error() {
		t.Errorf("job: %+v %+v", j, j.ErrorMsg)
	}
	w := do(s, "POST", "/api/ocr", "kaputt", nil)
	if w.Code != 422 || !strings.Contains(w.Body.String(), `"key":"image.unreadable"`) {
		t.Errorf("/api/ocr: %d %s", w.Code, w.Body)
	}
}

func TestImageViewTIFF(t *testing.T) {
	s, _ := newOCRServer(t)
	img := image.NewGray(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.White)
	var b bytes.Buffer
	if err := tiff.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(s.audioDir(), 0o755)
	_ = os.WriteFile(filepath.Join(s.audioDir(), "Scan.tif"), b.Bytes(), 0o644)
	w := do(s, "GET", "/api/image/view?name=Scan.tif", "", nil)
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte{0xff, 0xd8}) {
		t.Fatalf("view: %d %q", w.Code, w.Body.Bytes()[:min(8, w.Body.Len())])
	}
	w = do(s, "GET", "/api/fileinfo?name=Scan.tif", "", nil)
	if !strings.Contains(w.Body.String(), `"image":{"format":"TIFF","height":3,"width":4}`) {
		t.Errorf("fileinfo: %s", w.Body)
	}
}
