// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/moliri-app/transcribe/fileutil"
	"github.com/moliri-app/transcribe/internal/imagetext"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/memo"
	"github.com/moliri-app/transcribe/internal/msg"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/queue"
	"github.com/moliri-app/transcribe/internal/shelf"
	"github.com/moliri-app/transcribe/jobs"
	"github.com/moliri-app/transcribe/ocr"
)

// Images in the library are handled like recordings: they are uploaded or found in the connected
// folders, queued and read by the text recognition (the queue's job for an image is reading its
// text, readImage), and their text is corrected in the OCR editor (the page /image, Moliri's
// editor). What was read and corrected stays in results/<stem>/ (internal/imagetext).
//
//   GET  /api/image?stem=<stem>              the image, its text (with the corrections) and the options it was read with
//   POST /api/image/corrections?stem=<stem>  the corrections, {"lines": [{"page", "bbox", "text"}]}; answers with the text
//   GET  /api/image/view?name=<name>         the image as a browser shows it (a TIFF as JPEG)
//   GET  /api/image/engines                  the engines these pages read with, as /api/ocr/engines
//   POST /api/image/read                     reads an image without keeping it, as /api/ocr

// errNoOCR is the error of a job for an image in an app without text recognition.
var errNoOCR = msg.New("ocr.unavailable", "Texterkennung ist nicht verfügbar")

// dispatch runs a job of the queue: an image is read by the text recognition, a recording transcribed
// by run.
func (s *Server) dispatch(run queue.Runner) queue.Runner {
	return func(ctx context.Context, dataDir, name string, o jobs.Options, p jobs.Progress) error {
		if media.IsImage(name) {
			return s.readImage(ctx, dataDir, name, o, p)
		}
		if run == nil {
			return errors.New("no transcription in this app")
		}
		return run(ctx, dataDir, name, o, p)
	}
}

// readImage reads the text of the image called name with the options of the job; without any, as
// it was read the last time, else with the defaults (the engine chosen in the settings, the language of the interface,
// the layout of a page). The corrections stay.
func (s *Server) readImage(ctx context.Context, dataDir, name string, o jobs.Options, p jobs.Progress) error {
	reg := s.ownOCR()
	if reg == nil {
		return errNoOCR
	}
	path := media.Path(dataDir, name)
	if path == "" {
		return fmt.Errorf("unknown file: %s", name)
	}
	stem := media.Stem(name)
	var asked jobs.OCROptions
	if o.OCR != nil {
		asked = *o.OCR
	} else if before, err := imagetext.LoadMachine(dataDir, stem); err == nil && before != nil {
		asked = before.Options
	}
	p(1, 1, "recognize text")
	engine, oo, err := reg.Prepare(asked.Engine, ocr.Options{Languages: asked.Languages, Layout: asked.Layout})
	if err != nil {
		return ownError(asked.Engine, err)
	}
	if err := s.packageFor(engine); err != nil {
		return err
	}
	s.reading.Add(1)
	defer s.reading.Add(-1)
	queue.Logf(ctx, "%s, %s, %s", engineName(engine.Info()), cmp.Or(oo.Languages, "-"), cmp.Or(oo.Layout, "-"))
	res, err := reg.Read(ctx, engine, path, oo, o.Threads)
	if err != nil {
		return imageError(err)
	}
	queue.Logf(ctx, "%d words", res.Words())
	return imagetext.SaveMachine(dataDir, stem, imagetext.Machine{Options: asked, Result: res})
}

// ownError is why an engine named for reading cannot read, as the pages can say it.
func ownError(engine string, err error) error {
	if engine == ocria.ID && errors.Is(err, ocr.ErrUnavailable) {
		return msg.New("package.missing.ocria", "OCRia nano ist nicht heruntergeladen (Einstellungen, Modelle, Text in Bildern).")
	}
	return err
}

// ownPage reports whether the request comes from a page of the app itself, not from another
// program or page.
func ownPage(r *http.Request) bool {
	if !allowedPost(r) {
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return true
	}
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && u.Host == r.Host
}

// asksForOCRia reports whether a job's options name OCRia nano, which only the app's pages may.
func asksForOCRia(m map[string]any) bool {
	o, _ := m["ocr"].(map[string]any)
	id, _ := o["engine"].(string)
	return strings.EqualFold(strings.TrimSpace(id), ocria.ID)
}

func (s *Server) imageEngines(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	s.listEngines(w, s.ownOCR())
}

func (s *Server) imageRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !ownPage(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.readRequest(w, r, s.ownOCR())
}

// imageError is an engine's error as the interface can say it: an image it cannot read is a message
// (what the engine said stays in it, as its cause), any other error stays as it is.
func imageError(err error) error {
	if errors.Is(err, ocr.ErrImage) {
		return msg.New("image.unreadable", "Das Bild lässt sich nicht lesen.", "error", err)
	}
	return err
}

// imageSummary is what the library shows of an image whose text was read, kept like the summary of
// a transcript until _ocr.json or _ocr_annotations.json changes.
func imageSummary(kept *memo.Store, dataDir, stem string) (glimpse, bool) {
	rdir := filepath.Join(media.ResultsDir(dataDir), stem)
	mst, err := os.Stat(filepath.Join(rdir, imagetext.MachineFile))
	if err != nil {
		return glimpse{}, false
	}
	stamp := memo.Stamp(mst)
	if cst, err := os.Stat(filepath.Join(rdir, imagetext.CorrectionsFile)); err == nil {
		stamp += " " + memo.Stamp(cst)
	}
	key := "image:" + stem
	var ks glimpse
	if kept.Get(key, stamp, &ks) {
		return ks, true
	}
	f, _, err := imagetext.Load(dataDir, stem)
	if err != nil || f == nil {
		return glimpse{}, false
	}
	s := glimpse{Speakers: []speaker{}, Preview: cut(strings.Join(strings.Fields(f.Text()), " "), previewLen),
		Edits: f.Edited(), Done: mst.ModTime().Unix()}
	for _, p := range f.Pages {
		for _, l := range p.Lines {
			if strings.TrimSpace(l.Text) != "" {
				s.Lines++
			}
		}
	}
	kept.Put(key, stamp, s)
	return s, true
}

// imageName is the image of stem: its name in the library; "" if there is no such image.
func (s *Server) imageName(stem string) string {
	if !validStem(stem) {
		return ""
	}
	path := media.FindMedia(s.cfg.DataDir, stem)
	if path == "" || !media.IsImage(path) {
		return ""
	}
	if media.IsLinked(stem) {
		return media.LinkedName(path)
	}
	return filepath.Base(path)
}

// imageAPI handles GET /api/image?stem=<stem>.
func (s *Server) imageAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	stem := r.URL.Query().Get("stem")
	name := s.imageName(stem)
	if name == "" {
		fail(w, 404, msg.New("image.unknown", "Dieses Bild gibt es in der Bibliothek nicht (mehr)."))
		return
	}
	out := map[string]any{"ok": true, "name": name, "stem": stem, "file": media.Title(stem),
		"title": cmp.Or(shelf.All(s.cfg.DataDir)[stem].Title, media.Title(stem)),
		"view":  "/api/image/view?name=" + pyQuote(name), "ocr": s.cfg.OCR != nil}
	m, err := imagetext.LoadMachine(s.cfg.DataDir, stem)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if m != nil {
		c, err := imagetext.LoadCorrections(s.cfg.DataDir, stem)
		if err != nil {
			fail(w, 500, err)
			return
		}
		f := imagetext.Apply(m.Result, c)
		out["result"], out["corrections"], out["options"] = f, c, m.Options
		if st, err := os.Stat(filepath.Join(s.resultsDir(), stem, imagetext.MachineFile)); err == nil {
			out["done"] = st.ModTime().Unix()
		}
	}
	writeJSON(w, 200, out)
}

// imageCorrections handles POST /api/image/corrections?stem=<stem>: the corrections as they are
// now, all of them (the editor keeps them and sends them whole, so undo is a save too).
func (s *Server) imageCorrections(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !allowedPost(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	stem := r.URL.Query().Get("stem")
	if s.imageName(stem) == "" {
		fail(w, 404, msg.New("image.unknown", "Dieses Bild gibt es in der Bibliothek nicht (mehr)."))
		return
	}
	m, err := imagetext.LoadMachine(s.cfg.DataDir, stem)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if m == nil {
		fail(w, 409, msg.New("image.notRead", "Der Text dieses Bildes ist noch nicht erkannt."))
		return
	}
	var in imagetext.Corrections
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&in); err != nil {
		fail(w, 400, "bad request")
		return
	}
	c, err := imagetext.SaveCorrections(s.cfg.DataDir, stem, in)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "result": imagetext.Apply(m.Result, c), "corrections": c})
}

// browserShows are the images a browser shows as they are; others (TIFF) are sent as JPEG.
var browserShows = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".bmp": true, ".gif": true}

// imageView handles GET /api/image/view?name=<name>: the image for the page. A TIFF becomes a JPEG
// once, kept in results/<stem>/_view.jpg until the image changes.
func (s *Server) imageView(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	path := media.Path(s.cfg.DataDir, name)
	if path == "" || !media.IsImage(name) {
		http.NotFound(w, r)
		return
	}
	if browserShows[strings.ToLower(filepath.Ext(name))] {
		http.ServeFile(w, r, path)
		return
	}
	src, err := os.Stat(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view := filepath.Join(s.resultsDir(), media.Stem(name), "_view.jpg")
	if st, err := os.Stat(view); err != nil || st.ModTime().Before(src.ModTime()) {
		if err := toJPEG(path, view); err != nil {
			fail(w, 422, msg.New("image.unreadable", "Das Bild lässt sich nicht lesen."))
			return
		}
	}
	http.ServeFile(w, r, view)
}

// toJPEG writes the image at path as a JPEG to out.
func toJPEG(path, out string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	tmp := out + ".part"
	g, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = jpeg.Encode(g, img, &jpeg.Options{Quality: 90})
	if cerr := g.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return fileutil.Rename(tmp, out)
}

// imageSize is the size and kind of the image at path ("jpeg", "png", "tiff" …), as the details
// of the library show it.
func imageSize(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c, kind, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	return map[string]any{"width": c.Width, "height": c.Height, "format": strings.ToUpper(kind)}, nil
}
