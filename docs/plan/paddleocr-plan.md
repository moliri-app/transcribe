# Better OCR with PaddleOCR: Transcribe's engine and Moliri's OCR import

Status: **planned 2026-12-12** · W0 (test set and benchmark) done 2026-12-13, baseline in §5; W1 (PP-OCRv6 small the default of `onnx`) done 2026-12-13, numbers in §5.4; W3 (photographed pages turned and flattened) done 2026-12-13, numbers in §5.5; W2 (PP-OCR on Moliri's server, Tesseract still its default) done 2026-12-13, numbers in §5.6; W4 (regions and tables, engine and import) done 2026-12-14, numbers in §5.7 and §5.9; W5 (Cyrillic, Greek, Japanese) done 2026-12-14, numbers in §5.8; W6 measured. Two repositories: this one (`transcribe-go`,
the engine package `ocr` and the desktop app) and Moliri (`server/transcribe` with the service
`transcribed`, and the OCR import under `src/lib/components/ImExport/OcrImport/`).

Question: how much better do Transcribe and Moliri read with what PaddleOCR offers now, and where
should which model sit? Answer: measure first on a larger, public-domain test set (W0), then
replace one piece at a time where the model wins: PP-OCRv6 for printed text (W1), the same engine on
Moliri's server (W2), page orientation and unwarping for photographs (W3), layout and table models
for the import (W4), more scripts (W5). PaddleOCR-VL for handwriting is only measured (W6); whether
it becomes part of the app is decided afterwards.

Basis: code survey of `main` on 2026-12-12 (`7b6db97`): `ocr/ppocr.go`, `ocr/ppocr_det.go`,
`ocr/ppocr_rec.go`, `ocr/ppocr_image.go`, `ocr/format.go`, `ocr/score.go`, `ocr/ocrtest/ocrtest.go`,
`internal/setup/ppocr.go`; Moliri `server/transcribe/cmd/transcribed/main.go` (only `ocr.Tesseract`
in the registry, engine `v0.5.2`), `server/transcribe/README.md` („OCR test set“), the import's
`functions/` (`segment.js`, `table.js`, `tables.js`, `detect.js`, `figures.js`, `pdfFigures.js`,
`assign.js`) and `src/lib/ocrPlaces/format.js`. PaddleOCR's releases checked on 2026-12-12.

References: the four OCR places and the measurements so far in Moliri
[`docs/plan/ocr-engines-plan.md`](https://github.com/Amerlander/moliri_sveltekit/blob/master/docs/plan/ocr-engines-plan.md)
§2–§3 (measured pages: Moliri `docs/ki-einsatz-skizze.md` §2.5); the result format in
[`../ocr-api.md`](../ocr-api.md) and `ocr/format.schema.json`; the engine's own rules in
[`CLAUDE.md`](../../CLAUDE.md) („The engine is a module of its own“).

---

## Goal

Text recognition in Transcribe and in Moliri's OCR import reads better, in six ways, all wanted:

1. **Fewer errors on typed cards and labels** than PP-OCRv5 mobile reaches today.
2. **PP-OCR on Moliri's server** too, next to Tesseract, so background runs („Neu erkennen“, rules,
   backfill) read as well as the desktop app.
3. **Handwriting without sending images away**, if a local model reaches it at a cost the app can
   carry; until then the AI service stays the way to read handwriting.
4. **Photographed cards** (turned, tilted, curled paper) read as well as flat scans.
5. **Tables and page layout** in the import: regions, reading order and table cells from a layout
   model feed the sections and the table where the model is sure.
6. **Cyrillic, Greek and Japanese** read by the `onnx` engine.

Every step is proven on the same material against what runs today. Where a model takes over a job
of a heuristic, the heuristic stays as the fallback below a confidence threshold, and the result
says which of the two decided. Each workstream lands on its own and leaves both repositories
working; the result format stays format 1 (new fields are optional).

---

## 0. Summary

| Question | Answer |
|---|---|
| **Order** | W0 (test set and benchmark) first. W1, W3, W6 after W0, in parallel. W2 and W5 after W1. W4 after W0, best after W3. |
| **Where models run** | In the engine package `ocr` (pure Go around `ort`, no cgo): the desktop app and Moliri's server read with it. The browser (tesseract.js) keeps its own path; the import's heuristics serve it as today. |
| **Model vs heuristic** | Benchmarked per step on W0's material; the model decides above a threshold per step taken from the benchmark, else the heuristic; the result says who decided. |
| **Result format** | Stays format 1. New optional fields (page orientation, regions, table cells, who decided); Moliri's `ocrPlaces/format.js` learns them. |
| **Model files** | Downloaded on first use, pinned by checksum (`internal/setup/ppocr.go`); on the server through `fetch-assets.sh`. Licences in `NOTICE`. |
| **v5** | Stays until v6 has proven itself (W1); then removed in a later package, not before. |
| **PaddleOCR-VL** | Measured only (W6). Integration (a new runtime, 1–2 weeks) is a decision after the numbers. |
| **Test material** | Public-domain scans with their source and licence in a `.license` file each; ground truth proofread from existing transcriptions where there are any. |

---

## 1. Current state

### 1.1 Transcribe's engine `onnx`

- PP-OCRv5 **mobile**: detection `ch_PP-OCRv5_det_mobile.onnx` and Latin recognition
  `latin_PP-OCRv5_rec_mobile.onnx`, 13 MB together, the ONNX files of RapidOCR 3.10 from ModelScope,
  pinned by checksum in `internal/setup/ppocr.go`, downloaded on first use.
- `ocr/ppocr.go` loads them through the `Nets` interface (the app's onnxruntime, on the GPU when the
  app uses it); `ppocr_det.go` finds lines, `ppocr_rec.go` reads each, straightening only that line.
  Nothing turns or unwarps the page.
- Languages: `latinLanguages` maps Tesseract's names of Latin-script languages to the one model.
  Nothing else is read.
- Desktop app only. The engine names itself `onnx:ppocr-v5` in results.

### 1.2 Moliri's server

`transcribed` registers only `ocr.Tesseract` (`cmd/transcribed/main.go`) at engine `v0.5.2`, although
the same container already runs onnxruntime for sherpa (speech). The service runs at the lowest CPU
weight on a fixed number of cores (`ocr-engines-plan.md` §2.5).

### 1.3 Measurements so far

`ocr-engines-plan.md` §3, character errors / words found:

| Engine | Cards typed | Fraktur real | Handwriting real | s/page |
|---|--:|--:|--:|--:|
| Tesseract `deu+frak2021` (server) | 2.8 % / 89 % | 1.6 % | 85 % | 0.7 |
| tesseract.js (browser) | 1.6 % / 94 % | 9.1 % | 73 % | 0.6 |
| Transcribe `onnx` (PP-OCRv5 mobile) | 0.7 % / 94 % | 1.8 % | 50 % | 1.6 (GPU 1.4) |
| AI service `api` (Qwen3-VL 4B) | – | – | 7.5 % | – |

Handwriting is usable only through the AI service, which sends the image away.

On W0's test set (2026-12-13, §5 for every number and the layout scores), character errors / words
found, mean per kind; Tesseract `tessdata_fast`/`frak2021` with the sample's languages, tesseract.js
as Moliri's browser path reads (`deu`/`eng` only), `onnx` = PP-OCRv5 mobile (Latin only):

| Kind (samples) | Tesseract | tesseract.js | `onnx` v5 |
|---|--:|--:|--:|
| card (2) | 8.0 % / 80 % | 15.6 % / 66 % | **0.0 % / 100 %** |
| label (2) | **32.6 % / 100 %** | 39.0 % / 94 % | 38.1 % / 100 % |
| form (1) | 23.3 % / 96 % | 23.1 % / 98 % | 23.0 % / 99 % |
| table (3) | **6.3 %** / 78 % | 7.5 % / 80 % | 7.3 % / **85 %** |
| list (1) | 25.0 % / 53 % | 42.1 % / 52 % | **23.6 % / 56 %** |
| photographed (6) | 67.7 % / 25 % | 71.9 % / 22 % | **50.9 % / 66 %** |
| typescript (2) | 2.6 % / **96 %** | 1.9 % / 94 % | **1.7 %** / 91 % |
| Fraktur (3) | **3.8 % / 91 %** | 12.3 % / 65 % | 22.9 % / 87 % |
| handwriting (3) | 79.8 % / 2 % | 85.1 % / 0 % | **30.1 % / 30 %** |
| Kurrent (2) | 82.5 % / 2 % | 87.1 % / 1 % | 82.1 % / 2 % |
| Cyrillic (3) | **4.5 % / 81 %** | 84.2 % / 2 % | – |
| Greek (2) | **10.8 % / 69 %** | 84.8 % / 0 % | – |
| Japanese (2) | **47.6 % / 62 %** | 100 % / 0 % | – |
| seconds per page (mean of the 25 Latin-script pages) | 2.0 | 4.9 | 12.3 CPU, 3.9 GPU |

### 1.4 Moliri's OCR import

Import › Texterkennung (tab „Text“, „Neu erkennen“) reads in the browser with tesseract.js by
default, or through the desktop app, the AI service or the server. Everything after the lines is
heuristic, in `src/lib/components/ImExport/OcrImport/functions/`:

| File | Job | Says who decided |
|---|---|---|
| `segment.js` | lines → sections, `Label: value` | `how` (`label`, `meaning`, `learned`, `ai`, `order`, `content`, `user`, `zone`, `header` …) |
| `tables.js` | tables on a page: ruled lines, text columns, row bands, header guess | – |
| `table.js` | documents → one import table | – |
| `detect.js` | objects per page and document, logos | – |
| `figures.js`, `pdfFigures.js` | pictures on a page | – |
| `assign.js` | section → field (position, content, aspect) | thresholds `POSITION_TOLERANCE`, `CONTENT_SURE` |

### 1.5 Test set

Before W0: three images in `testdata/ocr` (`karteikarte`, `etikett`, `fraktur`), each with `.gt.txt`,
mirrored in Moliri `server/transcribe/testdata/ocr`; `ocr/ocrtest` reads them with an engine and fails
when it is worse than the bounds in `ocrtest.Cases`; `ocr.Score` gives character errors and words
found. Nothing scored layout, sections or tables.

Since W0 (landed 2026-12): 32 samples, 10 MB, listed with their sources in
[`testdata/ocr/README.md`](../../testdata/ocr/README.md) and described in `testdata/ocr/set.json`
(kind, languages, layout, split): 2 cards, 2 labels, 1 form, 3 tables, 1 list, 6 photographed pages,
2 typescripts, 3 Fraktur pages, 3 handwritten letters, 2 Kurrent pages, 3 Cyrillic, 2 Greek and 2
Japanese pages. 18 have a `.layout.json` (`layout.schema.json`). Cards, labels, the form, two tables
and the photographs are synthetic (exact ground truth, MPL-2.0; the photographs are warped from the
flat pages, so their boxes are exact too); everything else is a public-domain scan with its ground
truth proofread from Wikisource (CC BY-SA 4.0). `TestTestSetFiles` checks the files and the 15 MB
budget; `ocrtest.Cases` keeps its three bounded images.

---

## 2. What PaddleOCR offers (checked 2026-12-12)

| Model | What | Size | Runs on |
|---|---|---|---|
| **PP-OCRv6** tiny / small / medium (June 2026) | detection + one recognition model for 50 languages (Latin, Chinese, Japanese); alphabet with ß, umlauts, ſ | small 10 + 21 MB, medium 62 + 77 MB | official ONNX on Hugging Face, Apache-2.0 |
| **PP-OCRv5 language models** | recognition for Cyrillic (`eslav`) and Greek | a few MB each | ONNX (RapidOCR / PaddleX export) |
| **PaddleOCR-VL-1.8** (0.9B, 3 Dec 2026) | handwriting, historical documents, layout, tables | about 1.8 GB as GGUF | llama.cpp or vLLM |
| **PP-DocLayout / PP-StructureV3** | layout regions, table cells, reading order | small to medium | ONNX |
| **Orientation classifier**, **UVDoc** | page turned by 0/90/180/270°, unwarping | small | ONNX |
| **PaddleOCR.js** | PP-OCRv5 in the browser | – | WebGPU / WASM |

PaddleOCR.js is noted, not planned: the browser path stays tesseract.js here; a card of its own may
compare it later on W0's material.

---

## 3. Design

### 3.1 Benchmark first (W0)

**Material.** `testdata/ocr` grows from 3 to some 25–35 images, a few of each kind:

- typed cards and labels, scanned flat (today's two stay);
- the same kind **photographed**: turned by 90/180°, tilted, curled, in uneven light;
- list and **table** pages (ruled and unruled), forms with `Label: value`;
- **handwriting** (Latin script; one or two Kurrent pages to show the limit);
- **Fraktur** (today's page plus one or two);
- **Cyrillic, Greek, Japanese** printed pages, two or three each.

Sources are public-domain scans: archives, Wikimedia Commons, Wikisource. Scans that already come with
a checked transcription (proofread Wikisource pages, archive transcriptions) come first: the worker
proofreads that text against the image instead of writing it from scratch, which matters most for
handwriting and the other scripts. Each image gets a `.license` next to its ground truth with the
source URL, author or holding institution, and licence, as `fraktur.gt.txt.license` has it today.
Images are scaled to what the test needs (at most about 2000 px on the long side, JPEG) so the set
stays small enough to be copied into Moliri as well; a size budget (about 15 MB for the whole
directory) is written in its README.

**Ground truth**, per image as far as it applies:

- `<name>.gt.txt`: the text, as today;
- `<name>.layout.json`: page orientation, regions (box, kind: `text`, `title`, `table`, `figure`,
  `header`, `footer`), reading order, sections (`label`, `value`, box) and table cells (row, column,
  box, text). The worker marks these by hand, with a small helper page or script that draws the boxes
  over the image for checking (not shipped);
- `<name>.gt.txt.license` (or `<name>.license` when it covers more than the text).

A JSON schema `testdata/ocr/layout.schema.json` fixes the file; `ocrtest` reads it.

**Runner.** `ocr/ocrtest` gets a benchmark beside the pass/fail test: `go test ./ocr -run
TestBenchmark -bench-engines=…` (or a small `cmd/ocrbench`) reads every image with every named engine
and setting and writes one Markdown table: character errors and words found (`ocr.Score`), seconds
per page (CPU and GPU), and, where a `.layout.json` exists, orientation right/wrong, region IoU,
reading-order agreement, section F1 and table-cell F1. The scores for layout live in a new
`ocr/score_layout.go` beside `score.go`, so Moliri's server tests can use them too.

**Baseline.** The heuristics of the import are scored on the same material: a Node script in Moliri
(`scripts/ocr-bench.mjs` or a vitest file under `functions/`) feeds the lines of each engine's result
into `segmentPage`, `segmentLines`, `detectTables`, `findFigures` and `detectSplit` and scores their
output against the same `.layout.json` with the same rules (a JS port of the scoring, checked against
the Go one on one fixture). That gives today's numbers for every later step.

**Two repositories.** The images, ground truth and Go scoring live here; Moliri keeps a copy in
`server/transcribe/testdata/ocr` as it does today, synced by a script, plus the JS baseline.

### 3.2 Model against heuristic

For every job a model may take over (orientation, unwarping, regions, reading order, sections,
tables, figures):

1. **Benchmark**: the model and today's heuristic on W0's material, same scores.
2. **Threshold**: from the benchmark, the confidence above which the model is right more often than
   the heuristic, per step. Written as a constant next to the step, with the benchmark numbers in a
   comment and in this plan.
3. **Fallback**: below the threshold the heuristic runs, exactly as today.
4. **Who decided**: the result names it. In the engine's result a `by` field on the new parts
   (`"model:pp-doclayout-…"` or absent); in the import the existing `how` of `segment.js` gets the
   value `model` (and tables, figures and objects a `how` of their own where they have none yet).

A model step that does not beat the heuristic on the benchmark does not ship, whatever its
reputation.

### 3.3 Result format: still format 1

`ocr.Format` changes only when an old reader would misread; the schema has no
`additionalProperties: false`, so optional fields are safe. New optional fields:

- `Page.Rotation` (0/90/180/270, what the engine turned before reading; boxes are in the coordinates
  of the image as delivered, so viewers need no change) and `Page.Unwarped` (bool; then boxes are
  approximate and say so);
- `Page.Regions []Region` (`kind`, `bbox`, `order`, `p`, `by`, the indices of their lines);
- `Page.Tables []Table` (`bbox`, `rows`, `cols`, `cells` with row, column, spans, `bbox`, line
  indices, `p`, `by`).

`format.schema.json`, `docs/ocr-api.md` and Moliri's `src/lib/ocrPlaces/format.js` are extended in
the same package as the field. tesseract.js and other engines simply leave them out.

### 3.4 Model files and engines

- Each model is a pinned download (URL + SHA-256) in `internal/setup/ppocr.go` for the desktop and in
  Moliri's `server/transcribe/fetch-assets.sh` / `assets.sha256` for the server; never committed.
- The engine stays `onnx`; its version in results names the model: `onnx:ppocr-v6-small`,
  `onnx:ppocr-v5`. Moliri keeps showing and storing whatever the engine says.
- The engine package must keep standing on its own (`TestEngineStandsOnItsOwn`): new model code goes
  into `ocr` behind the existing `Nets` interface and the `Fetch` func; nothing from `internal/`.
- Licences of every new model (Apache-2.0 for PaddleOCR's) go into `NOTICE` here and in
  `server/transcribe/NOTICE`.

### 3.5 Languages and models (W5)

`Options.Languages` keeps Tesseract's names. A table in `ocr` maps each to a recognition model: Latin
languages and `jpn` to v6's multilingual model, `rus`/`ukr`/`bel`/`bul`/`srp` to v5 `eslav`, `ell`
(and `grc` if it reads it acceptably) to v5 Greek. Detection is shared. A request mixing scripts with
different models (`deu+rus`) reads each line with the model whose script dominates the line (a
cheap per-line script guess on the first pass, or reading with both and keeping the more confident).
`Info.Languages` lists what is installed, `Info.Download` what comes on first use.

### 3.6 Photographed pages (W3)

Before detection: the orientation classifier turns the page when it is sure; UVDoc unwarps it when
the page is curled or tilted beyond what per-line straightening handles. Both are skipped below their
threshold and on clean scans (a cheap test first: page fills the image, edges straight). Baseline is
„no correction“, i.e. today. Boxes in the result are mapped back into the delivered image so Moliri's
editor marks the right place; where unwarping makes that approximate, `Page.Unwarped` says so.

### 3.7 Layout and tables in the import (W4)

A layout model (PP-DocLayout for regions and reading order, the table part of PP-StructureV3 for
cells) runs in the engine after detection, when the request asks for it (`Options.Layout:
"structure"` or a new option) so plain readings stay as fast as today. Its regions and cells come in
the result (§3.3). In Moliri:

- `segment.js`: lines of a sure region form a section; the label/value split stays heuristic
  (`splitLabel`); regions below the threshold leave the lines to today's logic.
- `tables.js`: sure table cells replace `detectTables`' guess for that table; the header guess and
  everything after stay; unsure ones run today's detection.
- `figures.js` / `detect.js`: `figure` regions above the threshold feed the figure list; page header
  and footer regions feed `ignored`.
- Results read in the browser carry no regions: everything runs as today.

The thresholds come from W0's benchmark (§3.2); `how` says `model` where the model decided.

### 3.8 PaddleOCR-VL (W6, measure only)

PaddleOCR-VL-1.8 (0.9B, GGUF about 1.8 GB) runs through llama.cpp or vLLM, a runtime the app does not
ship. W6 measures it with the llama.cpp server the app already downloads for its language model
(`internal/setup/llm.go`), if that build supports the model, else a stock llama.cpp build outside the
app: handwriting, Fraktur and typed pages from W0, CPU and GPU time per page, peak memory, download
size, and whether its layout and table output is better than W4's. The outcome is a short report in
`docs/` and a decision for the owner: integrate (a new card, 1–2 weeks), keep the AI service for
handwriting, or wait.

---

## 4. Decisions

- All six aims count; this plan covers them in seven packages over two repositories.
- Measure before building, everywhere: W0 comes first, and every later package reports its numbers
  against W0's baseline in its landing note here.
- Heuristics stay wherever a model could take over (§3.2).
- Local handwriting: measure first (W6), then decide.
- Test material is public domain with source and licence per file; the worker writes or proofreads
  the ground truth itself.
- v5 stays until v6 is proven on W0's material and has run in the app; its removal is a later
  package.
- PaddleOCR.js in the browser is out of this plan.

---

## Workstreams

W0 first. W1, W3 and W6 run after W0, in parallel. W2 and W5 after W1. W4 after W0, best after W3
(photographed tables). The two spikes the idea named, W1 and W6, may start on today's three images
and the §2.5 pages before W0 lands and redo their table on W0's set.

- [x] **W0:** Benchmark harness and test set. Here: `testdata/ocr` grows to some 25–35 public-domain images (typed cards and labels flat and photographed — turned, tilted, curled —, list and table pages, forms, Latin handwriting with one or two Kurrent pages, Fraktur, Cyrillic, Greek, Japanese; a few of each), each with `.gt.txt`, a `.license` (source, author or institution, licence) and, for layout material, a `.layout.json` (orientation, regions, reading order, sections, table cells) under `testdata/ocr/layout.schema.json`; ground truth proofread from existing transcriptions (Wikisource, archives) where there are any; a README for the set with sources and a size budget (about 15 MB). `ocr/score_layout.go` (orientation, region IoU, reading order, section F1, table-cell F1) beside `ocr.Score`; a benchmark in `ocr/ocrtest` (or `cmd/ocrbench`) that reads every image with the named engines and settings and writes a Markdown table with scores and seconds per page on CPU and GPU. Moliri: the copy in `server/transcribe/testdata/ocr` with a sync script, and a JS baseline that scores today's heuristics (`segmentPage`, `segmentLines`, `detectTables`, `findFigures`, `detectSplit`) on each engine's lines against the same ground truth. Today's numbers (Tesseract, tesseract.js through Node, `onnx` v5, heuristics) go into §1.3 and a new §5 here. About 2–3 days including finding and proofreading the samples. **Landed 2026-12-13:** 32 samples (13 synthetic, 19 public-domain scans with Wikisource ground truth, 18 with layout, 10 MB), `ocr.ScoreLayout`, `cmd/ocrbench` (with `-results` and `-rescore`), CJK-aware `ocr.Score`; Moliri: copy with `sync.mjs`, `bench/` with `scoreLayout.js`, `readTesseractJs.mjs` and the heuristics baseline; numbers in §1.3 and §5. Found on the way: results from the desktop app and the server never give a table in the import, because `importLines` drops the words' boxes (§5.3).
- [x] **W1:** PP-OCRv6 in `onnx`. Download pins for v6 tiny, small and medium (official ONNX, Hugging Face); `ppocr_rec.go` handles v6's recognition export (CTC head; check whether the NRTR branch is in the ONNX file and ignore it) and its alphabet file (ß, umlauts, ſ); detection v6 against v5. Benchmark all three sizes against v5 mobile on W0's set, CPU and GPU, and ship the winner as the default model of `onnx` (engine version `onnx:ppocr-v6-<size>`), v5 still selectable by setting until v6 has run in the app; `ocrtest.Cases` gets bounds for the winner; README and `docs/ocr-api.md` name the model and its download size; `NOTICE`. New engine tag. About 1 day. Risk: v6's export and alphabet. **Landed 2026-12-13:** PP-OCRv6 small is the default (`onnx:ppocr-v6-small`, 31 MB), v6 tiny and medium and v5 mobile selectable in the settings (`ocrModel`); against v5 on W0's set handwriting 21 % instead of 30 %, photographed pages 42 % instead of 51 %, cards, labels and tables as before, Fraktur words 73 % instead of 87 %, three times faster on the CPU (§5.4). The export has only the CTC head; its alphabet (Latin, Chinese, Japanese, in `inference.yml`) is read for Latin requests in its Latin part, and a space goes in after punctuation where v6 leaves it out (§5.4.2). v6's detection is as good as v5's (§5.4.1). Bounds per model in `PPOCRCases` (`ocr/ppocr_test.go`); `cmd/ocrbench -engines onnx:<model>`. Engine tag v0.7.0.
- [x] **W2:** PP-OCR on Moliri's server. `transcribed` registers the `onnx` engine next to Tesseract on the container's onnxruntime (`ort`, no cgo), models from `fetch-assets.sh` with checksums in `assets.sha256` (with W3's two correction models, `ocr.StraightenFiles`, and their NOTICE entry); Tesseract stays the default until the benchmark on the server's CPU (4 threads, lowest weight) shows `onnx` within its time budget, then `onnx` becomes the default for typed material; `transcribed ocr -engine onnx` for the CLI; the service's README („OCR test set“, measurements) and Moliri's settings and engine list show it. Moliri raises the engine in `server/transcribe/go.mod` and runs `go mod vendor`. 1–2 days. After W1. Risk: the server's CPU budget per page. **Landed 2026-12-13:** service 1.10.0 registers `onnx` (PP-OCRv6 small, 31 MB in the image, checksums in `assets.sha256`) next to Tesseract on sherpa-onnx's onnxruntime; `TRANSCRIBE_OCR_DEFAULT` (`tesseract` by default; `onnx` sends typed Latin script to PP-OCR, Fraktur models and other scripts to Tesseract), `/health` `ocr.engines` and `ocr.default`, `transcribed ocr -engine onnx`, `ocr-bench.sh` for the test set in the image; a PP-OCR job counts 2 GB in the memory check (1.6 GB peak in the service's process). Moliri's API passes the engines on (`server_ocr.engines`, `default`); the AI overview and the settings page (Text recognition) name them. Measured in the image under the stack's limits on an x86 laptop (§5.6): PP-OCR 4.3 s a page on the Latin pages (Tesseract 1.6–3.7 s), typed pages 3.9 s (at most 5.9 s), cards 0.1 % errors against 6.8 %, handwriting 21 % against 79 %, Fraktur 25 % against 4 %. Found on the way: `ort` handed the addresses of stack variables to onnxruntime as `uintptr` through a wrapper without `go:uintptrescapes`, so a model now and then loaded without inputs or crashed the process (one load in 25 in the container); fixed. Moliri moves to the engine tag after W3 (v0.8.0), with W3's two correction models in the image (`fetch-assets.sh`, `assets.sha256`, NOTICE). Open: the same run on the production host (arm64) decides whether `onnx` becomes the default (budget: a typed page in at most 10 s, not much more than three times Tesseract's time).
- [x] **W3:** Photographed cards. Orientation classifier and UVDoc unwarping in front of detection in `ocr` (pinned downloads, desktop and server), each skipped on clean scans and below its threshold; boxes mapped back into the delivered image; `Page.Rotation` and `Page.Unwarped` in the result (schema, `docs/ocr-api.md`, Moliri's `ocrPlaces/format.js`). Benchmarked on W0's photographed material against „no correction“ (today) and on the flat scans to prove it does no harm; thresholds and numbers noted here. 1–2 days. **Landed 2026-12-13:** PP-LCNet_x1_0_doc_ori (6.8 MB) and UVDoc (32 MB), PaddlePaddle's ONNX exports pinned on Hugging Face, download with the PP-OCR models (`internal/setup`); `ocr.Straighten` (on by default, `cmd/ocrbench` settings `/plain`, `/turn`, `/unwarp`, `/always`). The page is turned when the classifier is at least 0.5 sure (right on 128 of 128 turned samples), on every page because it costs about 10 ms; it is flattened only when it lies on a background and UVDoc moves it by 6 % or more (flat scans 1–6 %, photographs 8–12 %), keeping the paper's proportions. The engine runs UVDoc up to its coarse grid (`ocr/ppocr_onnx.go` cuts the graph) and maps boxes back through it. Photographed pages 41.2 % → 20.5 % character errors, words found 67 % → 97 %, the flat scans read as before (§5.5); a tilted two-column form now reads across its columns (W4). `Page.Rotation` and `Page.Unwarped` in format 1, the schema and `docs/ocr-api.md`; Moliri's OCR import (`ocrPlaces/format.js`, `OcrImport/functions/engine.js`) turns the image and the boxes of a page read turned, so it is shown and segmented upright. The server gets the two files with W2. Needs a new engine tag (v0.8.0).
- [x] **W4:** Layout and tables in the import. Here: a layout model (PP-DocLayout regions and reading order, PP-StructureV3 table cells) after detection when the request asks for structure; `Page.Regions` and `Page.Tables` with `p` and `by` in the result (schema, docs). Moliri: `format.js` accepts them; `segment.js`, `tables.js`, `figures.js` and `detect.js` take a region or table only above the threshold per step from W0's benchmark and otherwise run today's heuristics; `how: 'model'` (and a `how` for tables, figures and objects where they lack one) shows who decided; the import asks the desktop app and the server for structure; vitest cases on W0's fixtures for both branches. Handbuch and Funktionskatalog in Moliri where the import's behaviour changes. Several days in both repositories; may land in two parts (engine first, import second). **Engine part landed 2026-12-14:** `structure=1` (`Options.Structure`) makes `onnx` run PP-DocLayoutV4 (137 MB, regions of 25 classes in six kinds, reading order from its relations as PaddleX decodes it) and SLANet_plus (7.8 MB, table cells), fetched on first use; `Page.Regions` and `Page.Tables` (cells with `words` as `[line, word]`) with `p` and `by` in the result, schema and `docs/ocr-api.md`; the lines are made region by region in reading order, so two columns are read one after the other: label-bilingual, photo-label-dim, both photographed forms and the Gartenlaube page from 23–76 % character errors to 0–5.5 %, nothing more than a point worse; table cells F1 0 % → 84 % on the tables, 100 % on the photographed table; rows SLANet merges on unruled tables are split along the page's lines. Thresholds: regions hold their lines from 0.5; real tables from 0.95 (§5.7). `cmd/ocrbench` takes `/structure` and `/structure@<region>,<table>`. Engine tag after landing. **Import part landed 2026-12-14** (Moliri): Moliri asks Transcribe and the server for `structure=1`; `format.js` reads `regions` and `tables`, and `OcrImport/functions/layout.js` takes them per step only above its threshold, else today's heuristics run: tables from 0.95, figures from 0.9, running heads and page numbers from 0.7, regions keep paragraphs apart from 0.7; `how` on tables, figures and left-out sections says who decided (*Table · layout model*); vitest cases on W0's fixtures for both branches, Handbuch and Funktionskatalog. Sections F1 50 % → 61 %, table cells 22 % → 61 %, figures 83 % → 89 %, 4 of 8 running heads and page numbers left out, 1 wrong (§5.9). **Server part landed 2026-12-15** (Moliri, service 1.11.0 on engine v0.9.0): `transcribed` reads with structure when the import asks, the image brings the two models; about 4.7 s more a page on an x86 laptop, 2.5 GB counted per job (§5.9). Open: the same measurement on the production host.
- [x] **W5:** More scripts. The language → model table in `ocr` (§3.5): Japanese through v6's multilingual model, Cyrillic (`eslav`) and Greek through v5 language models, downloaded on first use; mixed-script requests read each line with the fitting model; `Info.Languages` and `Info.Download` list them; settings page and Moliri's language choice for `onnx` show them; benchmark on W0's Cyrillic, Greek and Japanese pages against Tesseract's `rus`, `ell`, `jpn`; `ocrtest.Cases` bounds. 1–2 days. After W1. **Landed 2026-12-14:** `ocr/ppocr_scripts.go`: Tesseract's language names map to four scripts (`latin`, `cyrillic`, `greek`, `japanese`), each read by its own recognition behind the chosen model's detection: Cyrillic by PP-OCRv5's model for all Cyrillic languages (`cyrillic`, not `eslav`: 5.8 % against 8.1 %, it has Serbian ј, љ, њ and pre-reform ѣ), Greek by PP-OCRv5's `el` (monotonic accents only; `grc` maps to it as well), both RapidOCR 3.10's exports pinned in `internal/setup`, 8 MB each on first use; Japanese by PP-OCRv6 with its whole alphabet (v6 small's with PP-OCRv5 chosen), vertical columns read right to left (`joinColumns`). Mixed requests read each line with every model and keep the reading whose letters belong to its script (`scriptFit`), of those the most confident; Latin and Japanese share v6 and decode its output twice. `Info.Languages`/`Download` list the scripts; the settings page names them; the library's and the image page's language choice offers Russian, Ukrainian, Greek and Japanese where the engine reads them. Japanese 16.3 % character errors (Tesseract 47.6 %), Cyrillic 5.8 % (4.5 %), polytonic Greek 12.9 % (10.8 %, words 30 % against 69 %); mixed requests read every page as its own script alone, all four at once Cyrillic 7.5 % (§5.8). Bounds in `PPOCRCases` (`ocr/ppocr_test.go`), `cmd/ocrbench -also`. Moliri: the OCR tab offers `rus`, `ukr`, `ell`, `jpn` where a place reads them (`OCR_SCRIPT_OF`, `modelsRead` in `ocrModel.js`). Needs a new engine tag.
- [x] **W6:** PaddleOCR-VL-1.8, measured only. **Landed:** [report](../paddleocr-vl-report.md), measured before W0 on the 15 pages of Moliri's §2.5 and this repository's three: on the GPU no errors on typed cards, 0.8 % on real Fraktur (Tesseract `frak2021` 1.6 %), 8.8 % on Latin handwriting (Qwen3-VL 4B through `api` 8.5 %), Kurrent unreadable; 2–15 s a page on the GPU (Qwen3-VL 19–92 s), 1½–4 min on the loaded CPU; runs on the app's own llama.cpp b12110 (CPU, CUDA, Vulkan); 1.38 GB download with Q8_0; page layout needs PP-DocLayoutV4 (W4's side), not measured; W1/W4 not landed yet. Decision: open. Run it (GGUF) through llama.cpp on W0's handwriting, Fraktur, typed and table pages, on CPU and GPU: character errors, words found, layout and table scores, seconds per page, peak memory, download size; compare with Qwen3-VL 4B through `api` and with W1/W4. A short report in `docs/` and a question to the owner: integrate locally (a new card, a new runtime, 1–2 weeks), keep the AI service for handwriting, or wait. 1–2 days.

---

## 5. Benchmark baseline (W0, 2026-12-13)

Measured on a development laptop (Windows, 16 CPUs, NVIDIA RTX A3000 Laptop GPU), 4 threads per
reading, every sample read twice and the faster time kept (`-repeat 2`; the first reading of a page
size on the GPU tunes itself). Settings:

- **tesseract**: the app's Tesseract library (`internal/tesslib`, 5.x) with `tessdata_fast` 4.1.0
  models (`deu`, `eng`, `rus`, `ukr`, `srp`, `ell`, `jpn_vert`) and `frak2021`, the sample's languages
  and layout from `set.json`;
- **onnx**, **onnx-gpu**: PP-OCRv5 mobile (`onnx:ppocr-v5`) on the app's onnxruntime, CPU and CUDA;
  Fraktur pages with the Latin model (it has none for Fraktur); Cyrillic, Greek and Japanese are
  refused (Latin only), shown as „–“;
- **tesseract.js**: tesseract.js 7 through Node (Moliri `bench/readTesseractJs.mjs`) the way the
  import's browser path reads (`4.0.0_best_int` models, small pages scaled up, the layout's PSM, its
  noise filter). The browser path has only `deu` and `eng`, so the other scripts are read with `deu`:
  that is what Moliri does today.

Commands: `go run ./cmd/ocrbench -engines tesseract,onnx,onnx-gpu -repeat 2 -tessdata DIR -results
OUT -json rows.json -out bench.md` here; in Moliri `node …/bench/readTesseractJs.mjs OUT` and
`OCR_BENCH_RESULTS=OUT OCR_BENCH_OUT=heuristics.md pnpm vitest run …/bench/ocrBench.test.js`
(`server/transcribe/README.md` „OCR test set“). The scores are the same in both repositories
(`ocr.Score`/`ocr.ScoreLayout` and `scoreLayout.js`, checked on `scoring.fixture.json`); the text
numbers per kind below agree between the Go and the JS run to the decimal.

### 5.1 Text

Per kind see §1.3. Every sample, character errors / words found / seconds per page:

| Sample | tesseract | onnx | onnx-gpu | tesseract.js |
|---|--:|--:|--:|--:|
| karteikarte (card) | 2.4 % / 88 % / 0.8 s | 0.0 % / 100 % / 5.7 s | 0.0 % / 100 % / 2.1 s | 3.4 % / 85 % / 4.1 s |
| typed-card (card) | 13.6 % / 71 % / 1.1 s | 0.0 % / 100 % / 5.8 s | 0.0 % / 100 % / 1.3 s | 27.8 % / 47 % / 4.0 s |
| etikett (label) | 0.0 % / 100 % / 0.4 s | 0.0 % / 100 % / 3.8 s | 0.0 % / 100 % / 0.3 s | 1.6 % / 88 % / 1.4 s |
| label-bilingual (label) | 65.2 % / 100 % / 0.4 s | 76.3 % / 100 % / 2.1 s | 76.3 % / 100 % / 1.6 s | 76.3 % / 100 % / 2.0 s |
| form-loan (form) | 23.3 % / 96 % / 1.3 s | 23.0 % / 99 % / 10.4 s | 23.0 % / 99 % / 2.5 s | 23.1 % / 98 % / 4.2 s |
| table-ruled (table) | 0.2 % / 99 % / 0.9 s | 0.0 % / 100 % / 7.6 s | 0.0 % / 100 % / 1.2 s | 1.4 % / 92 % / 2.6 s |
| table-unruled (table) | 5.4 % / 89 % / 0.9 s | 0.0 % / 100 % / 11.6 s | 0.0 % / 100 % / 1.6 s | 6.0 % / 84 % / 3.8 s |
| photo-card-turned (photo) | 100.0 % / 0 % / 0.3 s | 74.3 % / 100 % / 6.0 s | 74.3 % / 100 % / 1.8 s | 100.0 % / 0 % / 0.8 s |
| photo-card-curled (photo) | 1.5 % / 98 % / 1.0 s | 0.0 % / 100 % / 10.9 s | 0.0 % / 100 % / 1.4 s | 0.9 % / 98 % / 4.4 s |
| photo-form-upside-down (photo) | 83.2 % / 2 % / 1.1 s | 98.5 % / 0 % / 7.2 s | 98.5 % / 0 % / 2.1 s | 84.3 % / 0 % / 4.2 s |
| photo-form-tilted (photo) | 94.5 % / 1 % / 0.4 s | 18.1 % / 96 % / 6.0 s | 18.1 % / 96 % / 1.9 s | 97.1 % / 1 % / 1.2 s |
| photo-table-curled (photo) | 33.4 % / 49 % / 0.8 s | 14.3 % / 100 % / 7.2 s | 14.3 % / 100 % / 2.0 s | 62.7 % / 31 % / 1.7 s |
| photo-label-dim (photo) | 93.3 % / 0 % / 0.2 s | 100.0 % / 0 % / 2.4 s | 100.0 % / 0 % / 1.2 s | 86.7 % / 0 % / 1.8 s |
| fraktur (fraktur) | 1.6 % / 92 % / 9.1 s | 3.5 % / 86 % / 25.2 s | 3.5 % / 86 % / 12.5 s | 12.3 % / 55 % / 11.9 s |
| typed-memo-energy (typed) | 0.5 % / 99 % / 2.8 s | 0.4 % / 98 % / 13.5 s | 0.4 % / 98 % / 8.4 s | 0.6 % / 99 % / 7.1 s |
| typed-letter-maudson (typed) | 4.7 % / 92 % / 1.1 s | 2.9 % / 85 % / 14.8 s | 3.1 % / 84 % / 5.9 s | 3.2 % / 90 % / 6.0 s |
| fraktur-sagenschatz (fraktur) | 2.1 % / 89 % / 3.9 s | 2.2 % / 87 % / 34.9 s | 2.2 % / 87 % / 5.5 s | 8.7 % / 67 % / 8.6 s |
| fraktur-gartenlaube (fraktur) | 7.6 % / 92 % / 7.9 s | 63.0 % / 88 % / 31.2 s | 62.9 % / 88 % / 11.3 s | 16.0 % / 71 % / 14.6 s |
| handwriting-letter-robinson (handwriting) | 75.8 % / 5 % / 0.7 s | 13.7 % / 58 % / 14.6 s | 13.5 % / 58 % / 7.2 s | 76.4 % / 0 % / 2.8 s |
| handwriting-letter-bullock (handwriting) | 77.8 % / 0 % / 0.9 s | 41.2 % / 13 % / 8.6 s | 41.4 % / 15 % / 4.5 s | 78.9 % / 0 % / 2.4 s |
| handwriting-letter-coates (handwriting) | 85.9 % / 0 % / 1.0 s | 35.3 % / 20 % / 10.7 s | 34.1 % / 20 % / 3.4 s | 100.0 % / 0 % / 1.1 s |
| kurrent-kilian (kurrent) | 86.7 % / 2 % / 3.4 s | 72.5 % / 4 % / 11.0 s | 73.0 % / 4 % / 4.7 s | 89.8 % / 1 % / 5.1 s |
| kurrent-himmelsbrief (kurrent) | 78.3 % / 2 % / 6.1 s | 91.7 % / 1 % / 15.6 s | 91.7 % / 1 % / 5.0 s | 84.4 % / 2 % / 16.1 s |
| cyrillic-taras-bulba (cyrillic) | 2.0 % / 92 % / 3.0 s | – | – | 79.6 % / 4 % / 16.2 s |
| cyrillic-borovykovsky (cyrillic) | 7.4 % / 71 % / 2.4 s | – | – | 86.6 % / 1 % / 10.1 s |
| cyrillic-krestovsky (cyrillic) | 4.1 % / 79 % / 3.1 s | – | – | 86.4 % / 1 % / 13.3 s |
| greek-roidis (greek) | 18.6 % / 55 % / 3.4 s | – | – | 85.2 % / 0 % / 15.6 s |
| greek-vizyinos (greek) | 2.9 % / 83 % / 0.4 s | – | – | 84.3 % / 0 % / 2.5 s |
| japanese-kanpo-1889 (japanese) | 48.5 % / 57 % / 3.5 s | – | – | 100.0 % / 0 % / 10.5 s |
| japanese-kanpo-1946 (japanese) | 46.7 % / 67 % / 3.5 s | – | – | 100.0 % / 0 % / 7.2 s |
| table-victoria-goldfields (table) | 13.4 % / 46 % / 2.3 s | 21.9 % / 56 % / 26.3 s | 21.9 % / 56 % / 4.1 s | 15.1 % / 64 % / 7.3 s |
| list-west-essex-contents (list) | 25.0 % / 53 % / 1.5 s | 23.6 % / 56 % / 13.3 s | 23.6 % / 55 % / 2.8 s | 42.1 % / 52 % / 3.6 s |

What it shows:

- **Typed cards and tables**: PP-OCRv5 reads the synthetic cards and tables without an error where
  Tesseract loses digits and short labels (`typed-card` 13.6 %, tesseract.js 27.8 %); on the scanned
  Victoria tables of 1856 Tesseract is better (13.4 % against 21.9 %). The label `label-bilingual` sets German and
  English side by side; every engine reads it across both columns, so its words are all found but the
  order is wrong (65–76 %).
- **Photographed pages**: nothing turns a page today. Tesseract and tesseract.js read nothing of the
  turned pages (90°, 180°, 270°); PP-OCR finds every word of the card turned by 90° (it turns tall
  lines) but in the wrong order (74 %), and nothing of the upside-down form or the dim label turned
  by 270°. PP-OCR's per-line straightening reads the tilted form (18 % against Tesseract's 95 %) and
  the curled table (14 % against 33 %). This is W3's material.
- **Fraktur**: Tesseract with `frak2021` stays best (1.6–7.6 %). PP-OCR reads single-column Fraktur
  nearly as well (2.2–3.5 %) but reads the two columns of the Gartenlaube across (63 %, words 88 %);
  tesseract.js without a Fraktur model makes 8.7–16 %.
- **Handwriting**: PP-OCRv5 is the only local engine that reads any (13.7–41 % on the three English
  letters, Tesseract 76–86 %). Kurrent is out of reach for all (72–92 %).
- **Other scripts**: Tesseract reads Cyrillic at 2–7 % and Greek at 3–19 % (polytonic prose is
  hard for `ell`); vertical Japanese at 47–49 %. PP-OCRv5 has no model for them yet (W5), Moliri's
  browser path none either.
- **Time**: Tesseract 2.0 s per page on the Latin pages, tesseract.js 4.9 s, PP-OCRv5 12.3 s on the
  CPU and 3.9 s on the GPU. PP-OCR's CPU time is much higher than the 1.6 s of §1.3 (another machine
  and run): here the `karteikarte` takes 5.7 s, large dense pages (Fraktur, tables) 25–35 s. The GPU
  cuts that to a third or less.

### 5.2 Layout from the engines' lines

`ocr.LayoutOf` takes the engine's paragraphs as regions and its lines as the reading. Orientation
right / region IoU / reading order, mean per kind:

| Kind | n | tesseract | onnx | onnx-gpu | tesseract.js |
|---|--:|--:|--:|--:|--:|
| card | 2 | 100 % / 13 % / 100 % | 100 % / 64 % / 100 % | 100 % / 64 % / 100 % | 100 % / 12 % / 100 % |
| label | 2 | 100 % / 14 % / 50 % | 100 % / 56 % / 0 % | 100 % / 56 % / 0 % | 100 % / 13 % / 0 % |
| form | 1 | 100 % / 39 % / 100 % | 100 % / 31 % / 100 % | 100 % / 31 % / 100 % | 100 % / 39 % / 100 % |
| table | 3 | 100 % / 46 % / 100 % | 100 % / 37 % / 100 % | 100 % / 37 % / 100 % | 100 % / 50 % / 100 % |
| photo | 6 | 50 % / 13 % / 44 % | 50 % / 19 % / 50 % | 50 % / 19 % / 50 % | 50 % / 9 % / 32 % |
| fraktur | 2 | 100 % / 46 % / 96 % | 100 % / 12 % / 73 % | 100 % / 12 % / 73 % | 100 % / 43 % / 96 % |
| typed | 1 | 100 % / 41 % / 100 % | 100 % / 26 % / 100 % | 100 % / 26 % / 100 % | 100 % / 41 % / 100 % |
| list | 1 | 100 % / 4 % / 100 % | 100 % / 85 % / 100 % | 100 % / 85 % / 100 % | 100 % / 5 % / 57 % |

No engine reports a page's orientation, so every turned photograph counts as wrong (photo 50 %).
PP-OCR's paragraphs match the marked regions better on cards and lists (64 %, 85 %), Tesseract's on
Fraktur pages; the reading order is right wherever there is a single column, and PP-OCR loses it on
the two-column Gartenlaube page (73 % against 96 % over the two Fraktur pages with a layout).

### 5.3 Import heuristics

Moliri's import heuristics (`segmentPage`/`segmentLines` for sections, `detectTables`, `findFigures`,
`detectSplit`) on each engine's lines as the import gets them: tesseract.js' lines with their words
(the browser path), the others through `importLines` (`ocrPlaces/format.js`), as results of the
desktop app or the server arrive. Sections F1 / table cells F1 / reading order of the segments /
figures F1 (IoU 0.5) / split right, mean per kind (the GPU's lines are the CPU's):

| Kind | onnx | tesseract | tesseract.js |
|---|--:|--:|--:|
| card | 57 % / – / 100 % / 50 % / 50 % | 26 % / – / 100 % / 50 % / 50 % | 15 % / – / 100 % / 50 % / 50 % |
| label | 9 % / – / 0 % / 50 % / 0 % | 40 % / – / 50 % / 50 % / 0 % | 26 % / – / 0 % / 50 % / 0 % |
| form | 18 % / – / 100 % / 100 % / 100 % | 18 % / – / 100 % / 100 % / 100 % | 18 % / – / 100 % / 100 % / 100 % |
| table | 27 % / 0 % / 100 % / 100 % / – | 10 % / 0 % / 100 % / 100 % / – | 44 % / 31 % / 100 % / 100 % / – |
| photo | 25 % / 0 % / 49 % / 83 % / 40 % | 21 % / 0 % / 44 % / 67 % / 20 % | 19 % / 0 % / 32 % / 67 % / 20 % |
| fraktur | – / – / 94 % / 100 % / – | – / – / 86 % / 100 % / – | – / – / 84 % / 100 % / – |
| typed | 75 % / – / 100 % / 100 % / 100 % | 54 % / – / 100 % / 100 % / 100 % | 54 % / – / 100 % / 100 % / 100 % |
| list | 14 % / 0 % / 100 % / 100 % / – | 9 % / 0 % / 100 % / 100 % / – | 8 % / 0 % / 64 % / 100 % / – |

Every sample with a layout:

| Sample | onnx | tesseract | tesseract.js |
|---|--:|--:|--:|
| karteikarte (card) | 13 / – / 100 / 0 / 0 | 10 / – / 100 / 0 / 0 | 10 / – / 100 / 0 / 0 |
| typed-card (card) | 100 / – / 100 / 100 / 100 | 42 / – / 100 / 100 / 100 | 21 / – / 100 / 100 / 100 |
| etikett (label) | 18 / – / – / 0 / 0 | 36 / – / – / 0 / 0 | 36 / – / – / 0 / 0 |
| label-bilingual (label) | 0 / – / 0 / 100 / 0 | 43 / – / 50 / 100 / 0 | 15 / – / 0 / 100 / 0 |
| form-loan (form) | 18 / – / 100 / 100 / 100 | 18 / – / 100 / 100 / 100 | 18 / – / 100 / 100 / 100 |
| table-ruled (table) | 31 / 0 / 100 / 100 / – | 31 / 0 / 100 / 100 / – | 100 / 91 / 100 / 100 / – |
| table-unruled (table) | 22 / 0 / 100 / 100 / – | 0 / 0 / 100 / 100 / – | 0 / 0 / 100 / 100 / – |
| photo-card-turned (photo) | 0 / – / 0 / 100 / 0 | 0 / – / 0 / 100 / 0 | 0 / – / 0 / 100 / 0 |
| photo-card-curled (photo) | 100 / – / 100 / 100 / 100 | 100 / – / 100 / 100 / 100 | 100 / – / 100 / 100 / 100 |
| photo-form-upside-down (photo) | 0 / – / 0 / 100 / 0 | 0 / – / 0 / 100 / 0 | 0 / – / 0 / 100 / 0 |
| photo-form-tilted (photo) | 24 / – / 97 / 100 / 100 | 0 / – / 67 / 100 / 0 | 0 / – / 0 / 100 / 0 |
| photo-table-curled (photo) | 29 / 0 / 100 / 100 / – | 29 / 0 / 100 / 0 / – | 14 / 0 / 91 / 0 / – |
| photo-label-dim (photo) | 0 / – / 0 / 0 / 0 | 0 / – / 0 / 0 / 0 | 0 / – / 0 / 0 / 0 |
| fraktur (fraktur) | – / – / 100 / 100 / – | – / – / 100 / 100 / – | – / – / 100 / 100 / – |
| typed-memo-energy (typed) | 75 / – / 100 / 100 / 100 | 54 / – / 100 / 100 / 100 | 54 / – / 100 / 100 / 100 |
| fraktur-gartenlaube (fraktur) | – / – / 88 / 100 / – | – / – / 71 / 100 / – | – / – / 68 / 100 / – |
| table-victoria-goldfields (table) | 29 / 0 / 100 / 100 / – | 0 / 0 / 100 / 100 / – | 33 / 1 / 100 / 100 / – |
| list-west-essex-contents (list) | 14 / 0 / 100 / 100 / – | 9 / 0 / 100 / 100 / – | 8 / 0 / 64 / 100 / – |

What it shows:

- **Sections** are found well only in a single clean column: `typed-card` with PP-OCR's lines (100 %,
  Tesseract's 42 %, tesseract.js' 21 % because of their reading errors) and the memo (`TO:`, `FROM:`,
  `SUBJECT:`, 54–75 %). The `karteikarte` (labels without a colon, 10–13 %), the form (two columns of
  `Label: value` side by side, read across, 18 %) and the labels fail.
- **Tables** are found only in the lines of tesseract.js (ruled table 91 % of the cells), never in
  those of Tesseract or PP-OCR: `importLines` drops the words' boxes, so `detectTables` cannot split a
  line into cells. Results of the desktop app, the server or the AI service therefore never give a
  table today. Unruled tables and the Victoria tables are not found with any engine.
- **Figures**: the Gartenlaube page's initial and engraving are found with every engine's lines; but
  `findFigures` also finds figures where there are none: on `karteikarte` and `etikett` (both
  photographed on a table), on the dim label and, with the lines of Tesseract and tesseract.js, on
  the curled table.
- **Split** (one document or several): right on `typed-card`, the form, the memo and the curled card,
  wrong on `karteikarte`, the labels and every turned photograph; on the tilted form only with
  PP-OCR's lines.

These are the numbers every later package compares with (§3.2): W3 against the photograph rows, W4
against §5.3, W1 and W5 against §5.1.

### 5.4 PP-OCRv6 (W1, 2026-12-13)

Same machine and settings as §5 (4 threads, `-repeat 2`), the machine busier than for §5, so the
seconds are less exact than the text scores; CPU and GPU read the same text. PP-OCRv6 as
PaddlePaddle's own ONNX export (Hugging Face), with the engine's two additions for Latin script
(§5.4.2). Character errors / words found, mean per kind; seconds per page are the mean over the 25
Latin-script pages:

| Kind (samples) | v5 mobile | v6 tiny | **v6 small** | v6 medium |
|---|--:|--:|--:|--:|
| card (2) | **0.0 % / 100 %** | 1.0 % / 93 % | 0.1 % / 98 % | 0.3 % / 97 % |
| label (2) | 38.1 % / 100 % | 38.5 % / 94 % | 38.1 % / 100 % | 38.1 % / 100 % |
| form (1) | **23.0 % / 99 %** | 23.3 % / 96 % | 23.6 % / 92 % | 23.3 % / 96 % |
| table (3) | 7.3 % / **85 %** | 8.0 % / 81 % | 7.3 % / 83 % | 7.4 % / 83 % |
| list (1) | 23.6 % / 56 % | 24.2 % / 55 % | 23.9 % / 55 % | 24.2 % / 55 % |
| photographed (6) | 50.9 % / 66 % | 46.7 % / 63 % | 42.2 % / 67 % | **41.5 % / 67 %** |
| typescript (2) | 1.7 % / 91 % | 5.3 % / 78 % | 1.3 % / 96 % | **0.9 % / 97 %** |
| Fraktur (3) | **22.9 % / 87 %** | 29.5 % / 58 % | 25.2 % / 73 % | 25.7 % / 70 % |
| handwriting (3) | 30.1 % / 30 % | 32.3 % / 21 % | **21.3 %** / 43 % | 21.7 % / **46 %** |
| Kurrent (2) | 82.1 % / 2 % | 65.7 % / 2 % | **57.5 % / 3 %** | 70.0 % / 4 % |
| seconds per page, CPU | 12.3–14.8 | 1.7–3.2 | 3.9–5.1 | 8.5–10.8 |
| seconds per page, GPU | 3.9–5.9 | 0.7–2.8 | 2.0–5.4 | 6.4 (part) |
| download | 13 MB | 6 MB | 31 MB | 139 MB |

Ranges of seconds: the two runs of this day (and §5 for v5). v6 medium on the GPU ran out of the
laptop GPU's 6 GB on the large typed, Fraktur and handwritten pages; on the CPU it read them all.

**Winner: PP-OCRv6 small**, now the default of `onnx` (`onnx:ppocr-v6-small`). It reads handwriting
a third better than v5 (21 % against 30 %), photographed pages better (42 % against 51 %), typescript
and Kurrent better, typed cards, labels and tables as well (0.1 % against 0.0 % on the cards: a
missing space before „·“), and is about three times faster on the CPU. It misses more words of
Fraktur (73 % against 87 % found; Tesseract with `frak2021` stays the engine for Fraktur). Medium
gains little over small (typescript 0.9 % against 1.3 %), is two to three times slower and does not
fit the GPU on large pages; tiny loses too many words. PP-OCRv5 stays selectable in the settings
until v6 has run in the app.

#### 5.4.1 Detection: v6 against v5

v6 small's recognition behind v5's detection (`-engines onnx-gpu:v5+v6-small`) against behind its
own, both without the space rule of §5.4.2: card 0.1 % / 98 % against 0.3 % / 96 %, form 23.1 % /
93 % against 23.6 % / 87 %, typescript 0.7 % against 1.3 %, handwriting 22.8 % against 21.3 %, Kurrent
77 % against 57 %, everything else within half a point. Neither detection wins; v6 keeps its own (one
model family, its threshold settings from `inference.yml`: 0.2 / 0.45 / unclip 1.4).

#### 5.4.2 What the engine adds for Latin script

v6's export holds only the CTC head (no NRTR branch), with one alphabet of 18,708 characters for
Latin, Chinese and Japanese (tiny 6,904), in `inference.yml` beside the model, not in its metadata.
Read as it is, it puts a full-width comma „，“ for „,“ and a Greek „β“ for „ß“ into German text, and
leaves out the space after a full stop, comma or colon („Dm.24,5“, „Stand:14.03.1989“). So the engine
reads Latin-script requests with the Latin part of the alphabet only (letters with accents, ß, ſ,
digits, European punctuation), and puts a space after a full stop, comma, colon or semicolon that
lies more than 1.2 times the usual distance of neighbouring characters from the next one, never
between two digits. The space rule, against none: label words 94 % → 100 %, form 87 % → 92 %, tables
77 % → 83 %, nothing changed on handwriting, Fraktur and lists; the same rule for gaps between any
characters cost Fraktur, handwriting and lists more than it gained and was dropped.

### 5.5 Photographed pages (W3, 2026-12-13)

PP-OCRv6 small on the CPU (4 threads, `-repeat 2`, the machine busy, so the seconds of whole
readings say little), with the corrections of §3.6 as `cmd/ocrbench` settings: `onnx-plain` none
(today), `onnx-turn` the orientation classifier only, `onnx` both (the default now), `onnx-always`
both on every page without the clean-scan test and the thresholds. Character errors / words found:

| Kind (samples) | plain (today) | turn only | **both (default)** | always |
|---|--:|--:|--:|--:|
| photographed (6) | 41.2 % / 67 % | 21.9 % / 98 % | **20.5 % / 97 %** | 20.5 % / 97 % |
| card (2) | 0.1 % / 98 % | 0.1 % / 98 % | 0.1 % / 98 % | 0.1 % / 98 % |
| label (2) | 38.1 % / 100 % | 38.1 % / 100 % | 38.6 % / 94 % | 38.6 % / 94 % |
| form (1) | 23.6 % / 92 % | 23.6 % / 92 % | 23.6 % / 92 % | 24.5 % / 92 % |
| table (3) | 7.2 % / 83 % | 7.2 % / 83 % | 7.2 % / 83 % | 8.5 % / 78 % |
| list (1) | 23.8 % / 55 % | 23.8 % / 55 % | 23.8 % / 55 % | 27.9 % / 48 % |
| typescript (2) | 1.3 % / 96 % | 1.3 % / 96 % | 1.3 % / 96 % | 1.1 % / 98 % |
| Fraktur (3) | 25.2 % / 73 % | 25.2 % / 73 % | 25.2 % / 73 % | 25.1 % / 73 % |
| handwriting (3) | 21.3 % / 43 % | 21.3 % / 43 % | 21.3 % / 43 % | 20.3 % / 40 % |
| Kurrent (2) | 57.5 % / 3 % | 57.5 % / 3 % | 57.5 % / 3 % | 57.9 % / 3 % |

The photographs one by one:

| Sample | plain (today) | turn only | **both (default)** |
|---|--:|--:|--:|
| photo-card-turned (on its side) | 74.0 % / 96 % | 0.0 % / 100 % | 0.0 % / 100 % |
| photo-card-curled | 0.0 % / 100 % | 0.0 % / 100 % | 0.0 % / 100 % |
| photo-form-upside-down | 80.1 % / 2 % | 26.8 % / 99 % | 23.3 % / 96 % |
| photo-form-tilted | 12.3 % / 97 % | 12.3 % / 97 % | 23.1 % / 98 % |
| photo-table-curled | 12.7 % / 94 % | 12.7 % / 94 % | 0.5 % / 94 % |
| photo-label-dim | 68.1 % / 12 % | 79.3 % / 100 % | 76.3 % / 94 % |

Layout from the engine's lines on the photographs: orientation right 50 % → 100 %, reading order
51 % → 82 %.

- **Orientation** (PP-LCNet_x1_0_doc_ori, 6.8 MB, about 10 ms a page) was right on all 32 samples
  in all four turns (128 of 128), sure between 0.60 and 0.93 when right; the page is turned from 0.5
  on. It runs on every page, clean scans included, because it is cheap, was never wrong on the set
  and also catches a scan fed in sideways; the plan's „skipped on clean scans“ holds for the
  unwarping only.
- **Unwarping** (UVDoc, 32 MB, about 0.15 s for the model and up to 0.2 s for the resampling a page
  on the CPU) runs only on a page that lies on a background (the image's border bands darker than
  the paper on at least two sides), and is applied when UVDoc moves the page by at least 6 % of its
  sides on average: flat scans moved 1.0–5.9 %, the photographs on the table 8.1–11.9 %. Of the flat
  pages only the askew synthetic card (karteikarte) and label (etikett) lie on a background. Run on
  every page (`always`), it costs the table without rules (0.0 % → 3.3 %), the list and the form; with the
  test, the flat scans read exactly as before.
- The flattened page keeps the paper's proportions (its size from the lengths of UVDoc's grid
  edges), not UVDoc's 488×712: squeezed, words ran together („undgraviert“).
- Boxes are mapped back into the delivered image through the grid (the bounding box of a box's
  corners and side middles), so on an askew page they enclose the slanting line and are taller than
  the line itself; on the card the lines then fall into separate paragraphs (region IoU of the card
  73 % → 37 %, its text unchanged).
- What got worse: photo-form-tilted 12.3 % → 23.1 %: flattened, the form's two columns line up and
  are read across, row by row, like the flat form-loan (23.6 %), while the ground truth lists the
  left column first; that is reading order, W4's. photo-label-dim reads the two-column label across
  the same way (as the flat label-bilingual, 76.3 %), but finds 94 % of the words instead of 12 %.
  etikett loses one space („Pewterplate“, 0.0 % → 0.8 %).
- The lost space (2026-12-14): etikett lies askew on a background and is flattened on the CPU and
  the graphics card alike (UVDoc moves it by 11.9 % on both, far above the threshold; the decision
  does not differ). Flattened, the narrow italic space of „Pewter plate“ loses to the blank by
  0.504 to 0.496 in its column (0.181 in the next), and the last digits of the two devices decided
  which way it fell: the CPU dropped it, the graphics card kept it. The greedy reading now puts a
  space between two characters where the blank columns between them more likely hold one than not
  (`spaceWithin`, the chance that none of them is a space below 0.5). PP-OCRv6 small, CPU and
  graphics card the same: etikett 0.8 % / 88 % → 0.0 % / 100 %, typed-letter-maudson
  0.9 % / 94 % → 0.8 % / 95 %, fraktur-sagenschatz 4.2 % / 77 % → 4.1 % / 78 %, the two Kurrent
  letters a few tenths better; the photographs and every other page read exactly as before.
  PP-OCRv5: three handwritten letters within ±0.6 points (robinson 13.7 % → 13.9 %), the rest
  unchanged. The Cyrillic, Greek and Japanese samples (W5) read exactly as before.
- Found on the way: `joinRows` put a label that sits a little lower than its value after the value
  („Zinn teller Titel:“); it now goes in front.

### 5.6 PP-OCR on Moliri's server (W2, 2026-12-13)

The service image (1.10.0) read the 32 samples with each engine under the limits of the stack
(`--cpus 4 --cpu-shares 2 --memory 6g`, 4 threads), each with its languages and layout from `set.json`
(Moliri `server/transcribe/ocr-bench.sh`, scored with `cmd/ocrbench -rescore`), on the development
laptop under podman (WSL), not yet on the production host. The image's Tesseract is Debian's 5.3 with
`tessdata_fast` `deu`, `eng`, `frk`, `Fraktur` and `frak2021` (no Cyrillic, Greek or Japanese);
`onnx` is PP-OCRv6 small on the onnxruntime of sherpa-onnx 1.13.8 for Linux. Character errors / words
found / seconds per page, mean per kind:

| Kind (samples) | Tesseract (server) | `onnx` v6 small (server) |
|---|--:|--:|
| card (2) | 6.8 % / 82 % / 1.5 s | **0.1 % / 98 %** / 4.4 s |
| label (2) | **33.0 %** / 97 % / 1.6 s | 38.1 % / 100 % / 1.6 s |
| form (1) | 23.6 % / 92 % / 3.9 s | 23.6 % / 92 % / 5.8 s |
| table (3) | **6.8 %** / 77 % / 2.9 s | 7.3 % / **83 %** / 4.4 s |
| list (1) | 25.0 % / 52 % / 2.4 s | **23.9 % / 55 %** / 3.3 s |
| photographed (6) | 67.6 % / 25 % / 1.9 s | **42.2 % / 67 %** / 3.0 s |
| typescript (2) | 2.4 % / 96 % / 2.8 s | **1.3 %** / 96 % / 5.2 s |
| Fraktur (3) | **4.0 % / 90 %** / 10.2 s | 25.2 % / 73 % / 7.0 s |
| handwriting (3) | 79.4 % / 1 % / 2.4 s | **21.3 % / 43 %** / 3.7 s |
| Kurrent (2) | 82.4 % / 2 % / 8.6 s | 57.5 % / 3 % / 6.2 s |

The text scores are those of §5.4 (v6 small) and of Tesseract in §5.1 within a few tenths. Seconds
over the 25 Latin-script pages, two runs: Tesseract 1.6 and 3.7 s (a busier machine in the second),
PP-OCR 4.3 s in both, at most 12.5 and 9.1 s; on the twelve typed pages PP-OCR 3.9 s, at most 5.9 s
(Tesseract 2.4 s). PP-OCR runs in the service's process and peaked at 1.6 GB on three large pages;
Tesseract runs as a program of its own. The production host has slower cores (arm64), so its run
decides the default.

### 5.7 Regions and tables (W4, engine part, 2026-12-14)

PP-OCRv6 small on the CPU (4 threads) with the corrections of §5.5, without and with `structure`
(PP-DocLayoutV4 and SLANet_plus, §3.7), the regions holding their lines from 0.5 (the model's own
draw threshold), 0.7 and 0.9. Character errors / words found, mean per kind:

| Kind (samples) | without | **structure, 0.5** | structure, 0.7 | structure, 0.9 |
|---|--:|--:|--:|--:|
| card (2) | 0.1 % / 98 % | 0.1 % / 98 % | 0.1 % / 98 % | 0.1 % / 98 % |
| label (2) | 38.6 % / 94 % | **0.4 %** / 94 % | 0.4 % / 94 % | 38.6 % / 94 % |
| form (1) | 23.6 % / 92 % | 23.6 % / 92 % | 23.6 % / 92 % | 23.6 % / 92 % |
| table (3) | 7.2 % / 83 % | 7.3 % / 83 % | 7.3 % / 83 % | 7.3 % / 83 % |
| photographed (6) | 20.5 % / 97 % | **0.3 %** / 97 % | 18.7 % / 97 % | 20.5 % / 97 % |
| Fraktur (3) | 25.2 % / 73 % | **5.8 %** / 73 % | 5.8 % / 73 % | 5.6 % / 73 % |
| typescript (2) | 1.3 % / 96 % | 1.3 % / 96 % | 2.0 % / 96 % | 2.8 % / 96 % |
| handwriting (3) | 21.3 % / 43 % | 20.6 % / 43 % | 20.6 % / 43 % | 20.6 % / 43 % |
| Kurrent (2) | 57.5 % / 3 % | 58.0 % / 3 % | 57.5 % / 3 % | 57.5 % / 3 % |
| list (1) | 23.8 % / 55 % | 23.8 % / 55 % | 23.8 % / 55 % | 23.8 % / 55 % |

Layout of the result (the engine's regions with structure, its paragraphs without): region IoU /
reading order / table-cell F1, mean per kind:

| Kind | without | **structure, 0.5** |
|---|--:|--:|
| card | 37 % / 100 % / – | 19 % / 100 % / – |
| label | 60 % / 0 % / – | 4 % / 100 % / – |
| form | 32 % / 100 % / – | 14 % / 99 % / – |
| table | 38 % / 100 % / 0 % | 64 % / 100 % / **84 %** |
| photo | 41 % / 82 % / 0 % | 38 % / 100 % / **100 %** |
| fraktur | 12 % / 73 % / – | 57 % / 100 % / – |
| typed | 16 % / 100 % / – | 39 % / 100 % / – |
| list | 86 % / 100 % / 0 % | 79 % / 100 % / 0 % |

- **Reading order**: with the regions every two-column page is read one column after the other:
  label-bilingual and photo-label-dim 76 % → 0.0 % / 0.7 %, photo-form-upside-down and
  photo-form-tilted 23 % → 0.4 % / 0.3 %, fraktur-gartenlaube 64 % → 5.5 %. Nothing reads worse
  than without by more than a point (Kurrent and the Victoria tables +0.4–1.1 points, a line placed
  differently). Above 0.5 these gains go: at 0.7 the
  two photographed forms and the dim label are read across again, at 0.9 the labels too, and the
  memo loses order (1.8 % → 4.7 %). **Regions hold their lines from 0.5** (`regionThreshold`).
- **Form**: form-loan stays at 23.6 %: the model takes its two side-by-side `Label: value` columns
  for one table and reads it row by row, as without structure; the ground truth lists the left
  column first. Its cells pair each label with its value (`Leihgeber:` | `Familie Käßmann`).
- **Tables**: without structure no engine's result gives a table (§5.3). With it, table-ruled,
  table-unruled and the photographed table come out exactly (100 % of the cells), the two Victoria
  tables of 1856 at 53 % (SLANet sees a fifth column in the first and puts the header row and
  January together in the second); the list of contents is not taken for a table (0 %). SLANet
  takes the rows of an unruled table for one row (all months in one cell, 6 % of the cells); the
  engine splits a row whose cells hold several of the page's lines in at least two cells (and in at
  least half of those with words) into a row per line, which brought the Victoria tables from 6 % to
  53 %.
- **Which tables are tables**: every table of the ground truth came as a table region of 0.978–0.994.
  Blocks of `Label: value` came as tables too, of 0.51–0.88: both cards and both photographed cards
  (label | value, 8–14 rows), the forms (4×4, and 4×2 on the photographs). The engine reads their
  cells as well (`tableThreshold` 0.5): they pair labels and values. **A reader that wants real
  tables takes table regions from 0.95 on** — the threshold for the import's table step.
- **Region IoU** falls on cards, labels and forms because the model marks finer regions than the
  ground truth (a region per entry or line where the ground truth has one text block) and nests text
  regions in tables; it rises on tables, Fraktur and the memo, where the ground truth's blocks are the
  model's.
- **Time**: the two models cost about 3 s a page more on the CPU (0.6–6 s on six pages, the machine
  shared with other runs; layout at 800×800 once a page, SLANet once per table). The graphics card was
  busy with another card's run and was not measured.
- Orientation is unchanged (100 %): the layout model reads the page after §5.5's corrections.

### 5.8 Other scripts (W5, 2026-12-14)

PP-OCRv6 small's detection with each script's recognition (§3.5), the sample's languages from
`set.json` (`srp`, `ukr`, `rus`, `ell`, `jpn_vert`), 4 threads, `-repeat 2`, the machine shared with
other work, so the seconds are rough; CPU and GPU read the same text. Character errors / words found;
Tesseract and tesseract.js from §5.1:

| Kind (samples) | Tesseract | tesseract.js | PP-OCR | seconds, CPU / GPU |
|---|--:|--:|--:|--:|
| Cyrillic (3) | **4.5 % / 81 %** | 84.2 % / 2 % | 5.8 % / 71 % | 18.1 / 2.3 |
| Greek (2) | **10.8 % / 69 %** | 84.8 % / 0 % | 12.9 % / 30 % | 9.9 / 1.3 |
| Japanese (2) | 47.6 % / 62 % | 100 % / 0 % | **16.3 % / 85 %** | 7.1 / 2.3 |

Every sample (CPU): `cyrillic-taras-bulba` 4.3 % / 83 %, `cyrillic-borovykovsky` 8.7 % / 57 %,
`cyrillic-krestovsky` 4.5 % / 73 %, `greek-roidis` 14.9 % / 24 %, `greek-vizyinos` 10.9 % / 37 %,
`japanese-kanpo-1889` 24.7 % / 78 %, `japanese-kanpo-1946` 7.8 % / 92 %.

- **Cyrillic**: the model for all Cyrillic languages against the East Slavic one (`eslav`): 5.8 %
  against 8.1 % (Serbian 4.3 % against 8.8 %, Ukrainian 8.7 % against 11.3 %); `eslav` lacks
  Serbian ј, љ, њ and pre-reform ѣ. Both misread the Ukrainian і of the 1900s typeface as и, and ѣ
  as ъ. Tesseract stays a little better.
- **Greek**: both pages are polytonic; the Greek model writes only monotonic accents (ά, not ἀ or ᾶ),
  so most words differ from the ground truth by an accent (30 % found) while the letters are right
  (12.9 %). `grc` maps to it too: the letters come out right, only the old accents are lost;
  for those, Tesseract's `grc` stays the better choice.
- **Japanese**: vertical pages are read column by column from right to left (`joinColumns` when
  most lines were vertical); a third of Tesseract's errors. Left: small katakana beside the kanji
  of the Meiji text (ノ, ヲ) are often dropped, ハ read as 八.

Mixed requests, every page of the set read with its languages plus `-also` (onnx-gpu): with
`rus` or `jpn` added every kind reads as with its own script alone, within 0.1 point (cards
0.3 %, photographed pages 20.5 %, Cyrillic 5.8 %, Japanese 16.3 %, …). With all four scripts
(`rus+ell+jpn` added) too, except Cyrillic: 7.5 % instead of 5.8 %, where the Greek model wins two faint lines
of the Ukrainian page, read as Greek letters with more confidence than the Cyrillic model had. Keeping simply the most
confident reading did not: PP-OCRv6 read Cyrillic lines confidently as Latin letters or as their
digits and punctuation only (Cyrillic with `jpn` added 18.8 %), so a reading whose letters are not
of its script, or that has no letters where another has, loses (`scriptFit`). Each added model costs
one more recognition pass per line.

---

### 5.9 Layout and tables in the import (W4, import part, 2026-12-14)

Moliri's import (`OcrImport/bench/structureBench.test.js`) on the `onnx` results of §5.7, read
without and with `structure=1`, scored as in §5.3. Sections F1 / table cells F1 / reading order /
figures F1 / split right (mean over the samples with a layout), and running heads and page numbers
left out (right / wrong / headers and footers in the ground truth):

| Variant | sections | cells | order | figures | split | margins |
|---|--:|--:|--:|--:|--:|--:|
| onnx, the import's heuristics | 37 % | 22 % | 87 % | 83 % | 64 % | 0 / 0 / 8 |
| structure's lines, heuristics | 50 % | 22 % | 94 % | 83 % | 64 % | 0 / 0 / 8 |
| **structure, the import takes the model's regions and tables** | **61 %** | **61 %** | 94 % | **89 %** | 64 % | **4 / 1 / 8** |
| … tables from 0.5 | 61 % | 61 % | 94 % | 89 % | 64 % | 4 / 1 / 8 |
| … figures from 0.5 | 61 % | 61 % | 94 % | 89 % | 64 % | 4 / 1 / 8 |
| … margins from 0.9 | 61 % | 61 % | 94 % | 89 % | 64 % | 1 / 0 / 8 |

The second row is the engine part alone (lines in reading order); the third is what the import does
with the regions and tables on top. Per sample, sections / cells / figures, heuristics on the
structure's lines → the model's regions: table-unruled cells 0 → 95 %; photo-table-curled sections
31 → 100 %, cells 0 → 97 %; the photographed forms 56 / 62 → 71 / 71 %; karteikarte figures 0 → 100 %
(the grain of the table under the card was a figure); Victoria sections 29 → 67 %; the list of
contents 17 → 67 %. The memo stays at 46 % (the heuristics on `onnx`'s own lines get 56 %); nothing
else got worse.

Thresholds per step (Moliri `OcrImport/functions/layout.js`):

- **Tables from 0.95** (`TABLE_SURE`), as §5.7 found: every real table's region is 0.978–0.994, the
  `Label: value` blocks of cards and forms 0.51–0.88 and stay sections. At 0.5 the score is the same
  on this set only because those blocks score as sections either way; at 0.5 a card would become a
  table in the import, so 0.95 stands. A ruled table the import finds itself is dropped where a model
  table lies over it. Columns and rows lie halfway between the cells, along the gap between their
  words where it is clean. Victoria stays at 11 % of the cells (the engine 53 %): SLANet's cells
  overlap there and it sees a fifth column, and the halfway lines do not undo that.
- **Regions keep paragraphs apart from 0.7** (`REGION_SURE`, kinds text, title, header, footer): an
  unlabelled line joins the open section of its own region, and is not joined to a section of
  another sure region. Only the content checks of the heuristics (kinds, capitals, dating, size, ©)
  may still break a region's lines apart, so a caption's lines split as before. Separation alone at
  0.5 gave 53 %, joining too at 0.5 59 %, at 0.7 61 %: photo-card-curled lost a section at 0.5, where
  the model split one value into two text regions of 0.76 and 0.675. A label alone on its row (the
  memo's `SUBJECT:`) takes the line to its right even when the model put it in another region.
- **Figures from 0.9** (`FIGURE_SURE`): the model's figures replace the image search's where they
  overlap; a figure the search finds half inside a text, table or title region of 0.5 or more is
  dropped. 0.5 scored the same on this set.
- **Running heads and page numbers from 0.7** (`MARGIN_SURE`): a section in a `header` region or one
  labelled `number` is left out (`how: 'model'`); 4 of 8 right, 1 wrong (the memo's `MEMORANDUM`
  heading taken for a running head). 0.9 got 1 right. Footers are not left out: at 0.5 they gave 7
  right and 4 wrong, among them the Gartenlaube engraving's caption (a footer at 0.94).

Every table, figure and left-out section says who decided (`how`: `model`, `lines`, `image`, `pdf`,
`user`), shown in the review view (*Table · layout model*). The live camera does not ask for
structure. The server passes `structure` on to `transcribed`, which reads with it since service
1.11.0 (below).

**Moliri's server (service 1.11.0, engine v0.9.0, 2026-12-15).** `transcribed` maps the job option
`structure` to `Options.Structure` for `onnx` (Tesseract reads without), and the image brings
PP-DocLayoutV4 and SLANet_plus (pinned in `fetch-assets.sh` and `assets.sha256`). Moliri's import
read on the server marks the unruled table *Table · layout model* and makes one object per row, as
with the desktop app. Seconds per page, read by `ocr-bench.sh` (`ENGINES="tesseract onnx
onnx-structure"`) in the service image, 4 threads, on the x86 laptop of §5.6 (podman under WSL,
without the stack's CPU limits, which rootless podman there cannot set; the machine shared with other
work), first reading of each call before the clock:

| Pages | Tesseract | `onnx` | `onnx` with structure |
|---|--:|--:|--:|
| cards, labels, form, tables, photographed (13) | 1.9 s | 3.3 s (max 5.3) | 8.0 s (max 11.3) |
| all 27 pages `onnx` read | 2.2 s (25 pages) | 5.8 s (max 16.3) | 7.5 s (max 11.5) |

On the first 13 pages, read while the machine was otherwise quiet, structure costs about 4.7 s a
page on top (the layout model on every page, SLANet on each table region): 3.6 → 10.4 s on the
unruled table, 3.6 → 10.6 s on the ruled one, 2.1–2.8 → 4.3–8.0 s on labels and cards. The later
pages (typescripts, Fraktur, handwriting, Kurrent, Japanese) ran while other work loaded the machine
and do not compare: some read faster with structure than without. The first reading with structure
after a start loads the two models, about 10 s more. The service's process peaked at 1.95 GB
after structure readings of the largest pages (Gartenlaube, Victoria, the tilted form), against
1.6 GB without; a PP-OCR job with structure therefore counts 2.5 GB in the service's memory check
instead of 2 GB. Still open: the same run on the production host
(arm64, four cores at the lowest weight) once the image is deployed. With structure a page stays
under the 10 s of §5.6's budget on average on this laptop, but at four times Tesseract's time and
with tables just over it; if the host is slower, the import may ask for structure only where it
helps (tables, several columns) or only off the live path.

### 5.10 The automatic choice (2026-12-25)

Which engine reads an image when nobody names one (`ocr/automatic.go`). Measured with `cmd/ocrbench`
on the 32 samples of the test set, Windows, 4 threads on the processor: character errors in percent
/ words found in percent.

| Samples | Tesseract | PP-OCRv6 small | automatic |
| --- | --- | --- | --- |
| Index card | 8.0 / 80 | 0.1 / 98 | 0.1 / 98 |
| Label | 32.6 / 100 | 38.1 / 100 | 38.1 / 100 |
| Form | 23.3 / 96 | 23.6 / 92 | 23.6 / 92 |
| Table | 6.3 / 78 | 7.2 / 83 | 7.2 / 83 |
| List | 25.0 / 53 | 23.8 / 55 | 23.8 / 55 |
| Photograph | 67.7 / 25 | 20.5 / 97 | 20.5 / 97 |
| Typescript | 2.6 / 96 | 1.3 / 97 | 1.3 / 97 |
| Fraktur | 3.8 / 91 | 25.2 / 73 | 3.8 / 91 |
| Handwriting | 79.8 / 2 | 21.3 / 43 | 21.3 / 43 |
| Kurrent | 82.5 / 2 | 56.9 / 3 | 56.9 / 3 |
| Cyrillic | 4.5 / 81 | 5.8 / 71 | 4.5 / 81 |
| Greek | 10.8 / 69 | 12.9 / 30 | 10.8 / 69 |
| Japanese | 47.6 / 62 | 16.3 / 85 | 16.3 / 85 |

- PP-OCR reads everything in Latin script but Fraktur about as well or far better; Tesseract keeps
  Fraktur, Cyrillic and Greek. The script follows from the languages asked for.
- Fraktur is found in the text, as nobody says so of a German page: PP-OCR takes the long s for an f,
  so words such as "ift", "fich" and "diefe" appear. The three Fraktur pages have 12, 5 and 9 of
  them; of the other samples one Kurrent page has one, all others none. Such a page is read again by
  Tesseract with `deu+frak2021`. PP-OCR's confidence does not tell: 0.942 to 0.973 on Fraktur, 0.970
  on the typed card.
- A Fraktur page costs both readings: 16.1 s and 6.7 s on this processor (typescript: 8.1 s with
  PP-OCR, 1.5 s with Tesseract).

## 6. Effort (rough)

| Package | Effort | Repositories |
|---|---|---|
| W0 | 2–3 days | both |
| W1 | 1 day | transcribe-go |
| W2 | 1–2 days | both (engine tag, Moliri service) |
| W3 | 1–2 days | transcribe-go, Moliri `format.js` |
| W4 | 4–6 days | both |
| W5 | 1–2 days | transcribe-go, Moliri language list |
| W6 | 1–2 days | transcribe-go (report) |

Without integrating VL: about 2–3 weeks of agent work. With VL another 1–2 weeks.

---

## 7. Risks

- **v6's ONNX export** may carry a recognition head or alphabet that `ppocr_rec.go` does not decode
  yet; W1 finds out on day one and falls back to small adjustments of the decoder.
- **Server CPU**: PP-OCR at 1.6 s per page on a desktop may be several times that at the server's
  lowest weight; W2 keeps Tesseract as default until the numbers allow otherwise.
- **Ground truth effort**: handwriting and other scripts are slow to transcribe; proofreading
  existing transcriptions keeps it in budget. Layout ground truth is subjective at the edges; the
  scoring tolerates small box differences (IoU threshold) and the schema keeps it simple.
- **Test set size** in two repositories: the budget in W0 and scaled images keep it small.
- **Boxes after unwarping** are approximate; the editor may mark slightly off on curled pages.
- **Model licences**: every model is checked before its download pin lands; only Apache-2.0 or
  similarly permissive models ship.
- **VL runtime**: llama.cpp support for PaddleOCR-VL may lag; W6 then measures with vLLM or
  PaddleOCR's own pipeline outside the app, and integration would need its own runtime.

---

## 8. Open questions

None for now. Order and thresholds are set by this plan and by the benchmark numbers of each
package; W6 ends with a decision for the owner.
