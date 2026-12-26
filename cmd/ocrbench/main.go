// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Command ocrbench reads the OCR test set (testdata/ocr, set.json) with the desktop app's engines
// and writes the benchmark's Markdown tables (ocrtest.Markdown): character errors, words found,
// seconds per page, and the layout scores where a sample has a layout.
//
//	go run ./cmd/ocrbench [-data DIR] [-engines tesseract,onnx,onnx-gpu,onnx:v5,onnx-gpu:v6-tiny…] [-only KIND,NAME…]
//	    [-also LANGS] [-tessdata DIR] [-threads 4] [-repeat 1] [-out bench.md] [-json rows.json] [-results DIR]
//	go run ./cmd/ocrbench -rescore rows.json -results DIR [-out bench.md]
//
// The engines come from the app's data folder (-data, the app's by default) as the app installed
// them: Tesseract's library and models (tesseract/), onnxruntime (lib/, lib-cuda/ with the NVIDIA
// libraries) and PP-OCR's models (ppocr/). onnx and onnx-gpu read with PP-OCR's default model,
// onnx:<model> and onnx-gpu:<model> with another of ocr.PPOCRModels ("v5", "v6-medium", or
// "v5+v6-small" for the detection of one and the recognition of another). A suffix sets the
// corrections of photographed pages (ocr.Straighten), else the engine's default: /plain reads every
// page as delivered, /turn only turns, /unwarp only flattens, /always turns and flattens every page
// without the test for clean scans and the thresholds ("onnx/plain", "onnx-gpu:v5/always"). A
// suffix /structure asks for the page's regions and tables (ocr.Options.Structure), /structure@0.7
// or /structure@0.7,0.6 with other thresholds for the regions holding their lines and for the
// tables ("onnx-gpu/structure", "onnx/plain/structure@0.9"). -also adds languages to every
// sample's for PP-OCR ("rus": a German page read with "deu+rus", a Russian one with "rus"), to
// measure requests naming several scripts; the settings are then named "onnx+rus". PP-OCR's
// missing files are
// downloaded into ppocr/ as the app would. Nothing else is downloaded: a language whose model is
// missing shows as "–". auto is the app's automatic choice (ocr.Registry without a default): the
// engine the language asks for, and pages that turn out to be Fraktur read again; the Fraktur models
// of the set are left out of the request, so that it has to notice. -tessdata reads Tesseract's models from another folder (one with rus, ell, jpn …
// besides the app's). onnx-gpu runs in a child process: a process holds only one onnxruntime.
// ocria reads with OCRia nano (internal/ocria), which the user has to have downloaded in the app
// (ocria-nano/).
// -results writes every result as <DIR>/<setting>/<sample>.json, the input of Moliri's baseline of
// the import heuristics (src/lib/components/ImExport/OcrImport/bench), with the seconds per sample in
// <DIR>/<setting>/times.json. -rescore ROWS.json reads nothing and scores the rows of an earlier run
// (its -json file) again from its -results folder: after a correction of the ground truth or the
// scoring, the timings stay those of the run.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/moliri-app/transcribe/internal/datadir"
	"github.com/moliri-app/transcribe/internal/ocria"
	"github.com/moliri-app/transcribe/internal/setup"
	"github.com/moliri-app/transcribe/internal/tesslib"
	"github.com/moliri-app/transcribe/ocr"
	"github.com/moliri-app/transcribe/ocr/ocrtest"
	"github.com/moliri-app/transcribe/ort"
)

// repeat is how often each sample is read (-repeat); the fastest time counts.
var repeat int

// also are languages PP-OCR reads every sample with besides its own (-also).
var also string

func main() {
	data := flag.String("data", datadir.Default(), "the app's data folder")
	engines := flag.String("engines", "tesseract,onnx,onnx-gpu", "settings to read with: tesseract, onnx, onnx-gpu, auto, ocria")
	only := flag.String("only", "", "only these kinds or samples, comma-separated")
	tessdata := flag.String("tessdata", "", "Tesseract's models from this folder instead of the app's")
	threads := flag.Int("threads", 4, "threads per reading")
	flag.IntVar(&repeat, "repeat", 1, "read each sample this often, keep the fastest time")
	out := flag.String("out", "", "write the Markdown tables here (else to stdout)")
	jsonOut := flag.String("json", "", "write the rows as JSON here (- = stdout, no tables)")
	results := flag.String("results", "", "write every result as DIR/<setting>/<sample>.json")
	rescore := flag.String("rescore", "", "read nothing: score the rows of this -json file again from -results")
	flag.StringVar(&also, "also", "", "PP-OCR reads every sample with these languages besides its own (\"rus\", \"deu+jpn\")")
	flag.Parse()
	log.SetFlags(0)

	all, err := ocrtest.LoadSet()
	if err != nil {
		log.Fatal(err)
	}
	samples := ocrtest.Select(all, *only)
	if len(samples) == 0 {
		log.Fatal("no samples")
	}
	ctx := context.Background()
	var rows []ocrtest.Row
	if *rescore != "" {
		rows, err = rescoreRows(*rescore, *results, samples)
		if err != nil {
			log.Fatal(err)
		}
		*engines = ""
	}
	for _, name := range strings.Split(*engines, ",") {
		if name == "" {
			continue
		}
		name = strings.TrimSpace(name)
		start := time.Now()
		spec, fix, _ := strings.Cut(name, "/")
		base, model, _ := strings.Cut(spec, ":")
		label := spec // the setting in the rows and folder names: onnx-v5, onnx-gpu-v6-tiny-plain
		if model != "" {
			if _, ok := ocr.PPOCRModelOf(model); !ok || (base != "onnx" && base != "onnx-gpu") {
				log.Fatalf("unknown setting %q", name)
			}
			label = base + "-" + model
		}
		straighten, structure, ok := settingOf(fix)
		if !ok || (fix != "" && base != "onnx" && base != "onnx-gpu") {
			log.Fatalf("unknown setting %q", name)
		}
		if fix != "" {
			label += "-" + strings.ReplaceAll(fix, "/", "-")
		}
		if also != "" && base != "tesseract" {
			label += "+" + also
		}
		dir := setup.TesseractDataDir(*data)
		if *tessdata != "" {
			dir = *tessdata
		}
		tess := &ocr.Tesseract{TessData: dir, Lib: tesslib.New(*data)}
		switch base {
		case "auto":
			rows = append(rows, ppocr(ctx, *data, false, model, straighten, structure, label, samples, *threads, keep(*results, label), tess)...)
		case "tesseract":
			reg := ocr.NewRegistry("bench", tess)
			rows = append(rows, ocrtest.Bench(ctx, reg, ocrtest.Setting{Name: "tesseract", Engine: "tesseract", Device: "cpu", Repeat: repeat},
				samples, *threads, keep(*results, name))...)
		case "ocria":
			lib := filepath.Join(*data, "lib")
			reg := ocr.NewRegistry("bench", &ocria.Engine{Dir: ocria.Dir(*data),
				Nets: &ort.Nets{Runtime: func(context.Context) (string, bool, error) { return lib, false, nil }}})
			rows = append(rows, ocrtest.Bench(ctx, reg, ocrtest.Setting{Name: "ocria", Engine: ocria.ID, Device: "cpu", Repeat: repeat},
				samples, *threads, keep(*results, name))...)
		case "onnx":
			rows = append(rows, ppocr(ctx, *data, false, model, straighten, structure, label, samples, *threads, keep(*results, label))...)
		case "onnx-gpu":
			if *jsonOut == "-" { // the child
				rows = append(rows, ppocr(ctx, *data, true, model, straighten, structure, label, samples, *threads, keep(*results, label))...)
				break
			}
			child, err := gpuChild(*data, name, *only, *threads, *results)
			if err != nil {
				log.Printf("%s: %v", name, err)
				continue
			}
			rows = append(rows, child...)
		default:
			log.Fatalf("unknown setting %q", name)
		}
		writeTimes(*results, label, rows)
		log.Printf("%s: %d samples in %.0f s", label, len(samples), time.Since(start).Seconds())
	}

	if *jsonOut != "" {
		b, _ := json.MarshalIndent(rows, "", "  ")
		if *jsonOut == "-" {
			os.Stdout.Write(b)
			return
		}
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	gpu := ""
	if g := setup.DetectGPU(*data); g.Name != "" {
		gpu = ", GPU " + g.Name
	}
	md := fmt.Sprintf("Measured %s on %s/%s, %d CPUs%s, %d threads per reading.\n\n",
		time.Now().Format("2006-01-02"), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), gpu, *threads) + ocrtest.Markdown(rows)
	if *out == "" {
		fmt.Print(md)
		return
	}
	if err := os.WriteFile(*out, []byte(md), 0o644); err != nil {
		log.Fatal(err)
	}
}

// ppocr reads the samples with a PP-OCR model ("" = the default) on the app's onnxruntime, on the CPU
// or the graphics card, with the corrections of photographed pages straighten; name is the setting's
// name in the rows. With another engine beside it, the registry's automatic choice reads.
func ppocr(ctx context.Context, data string, gpu bool, model string, straighten ocr.Straighten, structure *structureSetting, name string, samples []ocrtest.Sample, threads int, keep func(ocrtest.Sample, *ocr.Result), beside ...ocr.Engine) []ocrtest.Row {
	lib, device := filepath.Join(data, "lib"), "cpu"
	if gpu {
		g := setup.DetectGPU(data)
		if !g.Present {
			log.Fatal("no NVIDIA graphics card found (nvidia-smi gave no answer)")
		}
		if !g.Ready {
			log.Fatalf("GPU not usable: missing %v", g.Missing)
		}
		setup.UseLibDirs(g.Dirs)
		lib, device = setup.CudaLibDir(data), "gpu"
	}
	nets := &ort.Nets{Runtime: func(context.Context) (string, bool, error) { return lib, gpu, nil }}
	p := &ocr.PPOCR{Nets: nets, ModelDir: setup.PPOCRDir(data), Model: func() string { return model },
		Straighten: func() ocr.Straighten { return straighten },
		Fetch:      func(ctx context.Context, file string) error { return setup.FetchPPOCRModel(ctx, data, file) }}
	if structure != nil {
		p.RegionMin, p.TableMin = structure.regionMin, structure.tableMin
	}
	reg, engine := ocr.NewRegistry("bench", append(beside, p)...), "onnx"
	if len(beside) > 0 {
		engine = ""
	}
	set := ocrtest.Setting{Name: name, Engine: engine, Device: device, Repeat: repeat, Options: func(s ocrtest.Sample) ocr.Options {
		// PP-OCR has no model of its own for Fraktur: it reads such pages with its Latin one
		var langs []string
		for _, l := range strings.Split(s.Languages, "+") {
			if l != "frak2021" && l != "frk" && l != "Fraktur" {
				langs = append(langs, l)
			}
		}
		if len(langs) == 0 {
			langs = []string{"latin"}
		}
		if also != "" {
			langs = append(langs, also)
		}
		return ocr.Options{Languages: strings.Join(langs, "+"), Layout: s.Layout, Structure: structure != nil}
	}}
	return ocrtest.Bench(ctx, reg, set, samples, threads, keep)
}

// rescoreRows scores the rows of an earlier run (its -json file) again from the results it kept
// (its -results folder), against the set as it is now.
func rescoreRows(rowsFile, results string, samples []ocrtest.Sample) ([]ocrtest.Row, error) {
	if results == "" {
		return nil, fmt.Errorf("-rescore needs -results, the folder of that run's results")
	}
	b, err := os.ReadFile(rowsFile)
	if err != nil {
		return nil, err
	}
	var rows []ocrtest.Row
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	return ocrtest.Rescore(rows, samples, func(r ocrtest.Row) (*ocr.Result, error) {
		b, err := os.ReadFile(filepath.Join(results, r.Setting, r.Sample+".json"))
		if err != nil {
			return nil, err
		}
		var res ocr.Result
		return &res, json.Unmarshal(b, &res)
	})
}

// gpuChild runs the setting (onnx-gpu, onnx-gpu:<model>) in a process of its own and returns its rows.
func gpuChild(data, name, only string, threads int, results string) ([]ocrtest.Row, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "-data", data, "-engines", name, "-only", only,
		"-threads", fmt.Sprint(threads), "-repeat", fmt.Sprint(repeat), "-results", results, "-also", also, "-json", "-")
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	var rows []ocrtest.Row
	return rows, json.Unmarshal(stdout.Bytes(), &rows)
}

// keep writes every result to dir/<setting>/<sample>.json; nil without a dir.
func keep(dir, setting string) func(ocrtest.Sample, *ocr.Result) {
	if dir == "" {
		return nil
	}
	return func(s ocrtest.Sample, res *ocr.Result) {
		d := filepath.Join(dir, setting)
		if err := os.MkdirAll(d, 0o755); err != nil {
			log.Fatal(err)
		}
		b, _ := json.MarshalIndent(res, "", " ")
		if err := os.WriteFile(filepath.Join(d, s.Name+".json"), b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// writeTimes writes the seconds per sample of one setting to dir/<setting>/times.json, beside its
// results, for Moliri's baseline; nothing without a dir.
func writeTimes(dir, setting string, rows []ocrtest.Row) {
	if dir == "" {
		return
	}
	times := map[string]float64{}
	for _, r := range rows {
		if r.Setting == setting && r.Error == "" {
			times[r.Sample] = r.Seconds
		}
	}
	if len(times) == 0 {
		return
	}
	b, _ := json.MarshalIndent(times, "", " ")
	if err := os.WriteFile(filepath.Join(dir, setting, "times.json"), b, 0o644); err != nil {
		log.Print(err)
	}
}

// structureSetting asks for the page's structure, with the engine's thresholds unless set (above 0).
type structureSetting struct{ regionMin, tableMin float64 }

// settingOf reads a setting's suffixes: the corrections of photographed pages to make (plain, turn,
// unwarp, always; else the engine's default), and structure, asked for by "structure", with the
// threshold of the regions holding their lines and of the tables after an @ ("structure@0.7",
// "structure@0.7,0.6").
func settingOf(fix string) (ocr.Straighten, *structureSetting, bool) {
	straighten := ocr.DefaultStraighten
	var structure *structureSetting
	seen := false
	for _, tok := range strings.Split(fix, "/") {
		if tok == "" {
			continue
		}
		if t, ok := strings.CutPrefix(tok, "structure"); ok {
			structure = &structureSetting{}
			if t, ok = strings.CutPrefix(t, "@"); ok {
				a, b, _ := strings.Cut(t, ",")
				if _, err := fmt.Sscanf(a, "%g", &structure.regionMin); err != nil {
					return straighten, nil, false
				}
				if b != "" {
					if _, err := fmt.Sscanf(b, "%g", &structure.tableMin); err != nil {
						return straighten, nil, false
					}
				}
			} else if t != "" {
				return straighten, nil, false
			}
			continue
		}
		if seen {
			return straighten, nil, false
		}
		seen = true
		switch tok {
		case "plain":
			straighten = ocr.Straighten{}
		case "turn":
			straighten = ocr.Straighten{Turn: true}
		case "unwarp":
			straighten = ocr.Straighten{Unwarp: true}
		case "always":
			straighten = ocr.Straighten{Turn: true, Unwarp: true, Always: true}
		default:
			return straighten, nil, false
		}
	}
	return straighten, structure, true
}
