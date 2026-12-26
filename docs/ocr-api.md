# Text recognition (OCR) API

Transcribe reads the text of images for other programs: Moliri, a browser extension, a script.
Recognition runs on this computer and the image does not leave it, except with the engine `api`
(an AI service with the user's own key, below), which reads only when a request names it or the
user made it the default in the settings.

The app listens on `http://localhost:31765` (or the port given with `--port`; Settings › Apps shows the
address in use).

| Request | Answer |
| --- | --- |
| `POST /api/ocr` | the text of one image: a result in format 1 (below) |
| `GET /api/ocr/engines` | the engines, their models and whether they are ready |
| `GET /api/ocr/schema` | the JSON schema of the result (`application/schema+json`) |

## Who may call

The same approval as for live transcription ([live-api.md](live-api.md)): programs that are no web
page (no `Origin` header) and pages on this computer (`localhost`, `127.0.0.1`) always; pages from
other addresses only once the user allowed them. A page that tries is asked about on whatever page
of the app is open (and with a notification at the tray icon while no window is in sight), is listed
under Einstellungen › Programme › Zugriff, and gets `403` with `{"ok": false, "error": "… erlauben: <origin>"}`
it can read and show.

The switch „Im Hintergrund bereit“ does not matter here: it only decides whether programs may have
Transcribe record the microphone. Images are read while it is off too.

Pages call from their own address, so the answers carry CORS headers
(`Access-Control-Allow-Origin` for the calling page; a preflight `OPTIONS` is answered, with
`Access-Control-Allow-Private-Network: true` when a public page asks for `localhost`). Requests
addressed to another host name than `localhost`, `127.0.0.1` or `::1` are refused (DNS rebinding).

## Reading an image

Either as a form (`multipart/form-data`, no preflight):

```js
const form = new FormData();
form.append('image', blob, 'seite.jpg');
form.append('languages', 'deu+frak2021');
form.append('layout', 'lines');
const res = await fetch('http://localhost:31765/api/ocr', { method: 'POST', body: form });
```

or with the image as the body and the options in the query:

```
POST /api/ocr?engine=tesseract&languages=deu+eng&layout=block
Content-Type: image/jpeg

<image>
```

| Field | Default | Meaning |
| --- | --- | --- |
| `image` | – | the image (JPEG, PNG, TIFF, WebP, BMP, GIF), at most 64 MB |
| `engine` | the default | an `id` of `/api/ocr/engines`: `tesseract`, `onnx` (PP-OCR), on Windows also `os`, and `api` (an AI service). Without one: the engine chosen in the settings (Einstellungen › Text in Bildern) when it is usable, else the automatic choice (below), which never takes `api` |
| `languages` | the language of the app's interface, German where it has no model for it | models joined by `+`, as `/api/ocr/engines` names them; case does not matter. `onnx` names scripts (`latin`, `cyrillic`, `greek`, `japanese`) and takes Tesseract's names of the languages written in them too (`deu`, `eng+fra`, `rus`, `ukr`, `srp`, `ell`, `jpn`, `jpn_vert`, …) |
| `layout` | `auto` | `auto` (pages, columns), `lines` (forms, index cards), `block` (a label), `sparse` (writing on objects) |
| `structure` | `0` | `1` (or `true`): also find the page's regions and tables (`regions`, `tables` in the result), from an engine that can (`structure: true` in `/api/ocr/engines`, today `onnx`); the others read without and leave them out |

Every engine takes the same `languages` and `layout`; one that has fewer reads with what it has and
says so in the result (`language`, `layout`): the Windows engine reads `deu+frak2021` as `deu`.

The answer waits for the reading (most images one to twenty seconds; the first reading on Windows
downloads Tesseract and the models it needs first, about 6 MB plus 2–11 MB per model; the first
reading with `onnx` downloads its model, 31 MB for PP-OCRv6 small, the first one of a page to turn
or flatten the two models for that, 38 MB, the first one in Cyrillic or Greek script that script's
model, 8 MB, and the speech recognition runtime if it is not there
yet). Errors are
`{"ok": false, "error": "…"}`:

| Status | When |
| --- | --- |
| `400` | unknown language or layout, no image |
| `403` | the page is not allowed (above) |
| `404` | unknown engine |
| `413` | image larger than 64 MB |
| `422` | not an image the engine can read, or a damaged one |
| `502` | the AI service (`api`) refused or failed: key, model, credit, rate limit, timeout; `error` says which, in German |
| `503` | the engine is not installed and cannot be downloaded (Linux, macOS: install tesseract); `api` without a key; the user removed the package „Text in Bildern“ (Einstellungen › Modelle), or has not answered the first start's page yet: nothing is downloaded then until they ask for it |

## Result, format 1

Every engine and every place (this app, Moliri's server service, the browser, an AI service through
Moliri) gives the same format; the schema is [`ocr/format.schema.json`](../ocr/format.schema.json),
served at `/api/ocr/schema`. Readers refuse a `format` they do not know.

```json
{ "format": 1, "engine": "desktop:tesseract-5.0.0", "language": "deu+eng", "layout": "block",
  "pages": [ { "width": 1300, "height": 780, "lines": [
    { "bbox": [229, 290, 194, 39], "para": 1, "text": "Pewter plate",
      "words": [ { "w": "Pewter", "bbox": [229, 302, 108, 27], "p": 0.926 },
                 { "w": "plate", "bbox": [346, 290, 77, 35], "p": 0.97 } ] } ] } ] }
```

- `engine`: place, engine and version (`desktop:…` from this app, `server:…` from Moliri's service).
- Boxes are `[x, y, width, height]` in pixels of the image that was read; `width` and `height` of the
  page scale them to any size.
- `rotation` (left out when 0): how far the engine turned the image counter-clockwise before reading
  it (90, 180, 270), because the page's text stood turned that far clockwise. Boxes stay in pixels
  of the image as delivered, so a viewer needs no change.
- `unwarped` (left out when false): the engine flattened the page before reading it (photographed
  lying on a table, curled or at a slant) and mapped the boxes back into the image as delivered;
  they are then approximate.
- `para` numbers the paragraphs of a page; lines of one paragraph belong together.
- `p` is the engine's confidence 0–1. An engine without one (Windows) leaves it out of the words;
  readers take such a word as certain.
- An engine without word boxes leaves `bbox` out of the words, or gives no `words`; a line's
  confidence may then stand on the line (`p`). An engine that locates nothing leaves out the line's
  `bbox` too.
- `regions` and `tables` (left out unless the request asked for `structure` and the engine found
  some) are the page's structure:

```json
"regions": [ { "kind": "title", "label": "paragraph_title", "bbox": [84, 69, 695, 51], "order": 1,
               "lines": [0], "p": 0.58, "by": "model:pp-doclayoutv4" },
             { "kind": "table", "label": "table", "bbox": [84, 167, 1531, 907], "order": 2,
               "lines": [1, 2], "p": 0.99, "by": "model:pp-doclayoutv4" } ],
"tables": [ { "bbox": [84, 167, 1531, 907], "region": 1, "rows": 9, "cols": 5, "p": 0.996,
              "by": "model:slanet-plus",
              "cells": [ { "row": 0, "col": 0, "bbox": [86, 170, 92, 60], "text": "Nr.",
                           "words": [[1, 0]], "p": 0.999 }, … ] } ]
```

  - a region's `kind` is `text`, `title`, `table`, `figure`, `header` or `footer`, its `label` the
    model's own finer class (`paragraph_title`, `footnote`, `image`, `number` …); `order` is its
    place in reading order from 1, left out for figures, running heads, page numbers and footers;
    `lines` are the indices of the page's lines in it; `p` the model's confidence, `by` the model
    that decided. Regions come in reading order; the page's `lines` follow it (below).
  - a table names its region (`region`, an index into `regions`), its grid (`rows`, `cols`, and
    `header_rows` when the model sees column names at the top), and its cells from row 0 and column
    0 at the top left; a cell spanning several rows or columns comes once, with `rowspan` and
    `colspan`. A cell's `text` is that of the words whose middle lies in it, `words` are those
    words as `[line, word]` indices into the page. `p` of the table is the model's confidence in
    its structure, `p` of a cell in that cell.
  - Readers decide themselves from which `p` on they trust a region or table (Moliri's import takes
    them above its own thresholds and keeps its heuristics below them).

## Engines

```json
GET /api/ocr/engines
{ "ok": true, "format": 1, "place": "desktop", "accel": "cpu", "default": "onnx", "automatic": true,
  "engines": [ { "id": "tesseract", "name": "Tesseract", "version": "5.0.0",
                 "ready": true, "usable": true,
                 "languages": ["deu", "frak2021"], "download": ["Fraktur", "eng", "frk"],
                 "layouts": ["auto", "lines", "block", "sparse"], "boxes": "words", "gpu": false },
               { "id": "onnx", "name": "PP-OCRv6 small",
                 "ready": true, "usable": true, "languages": ["latin"],
                 "download": ["cyrillic", "greek", "japanese"],
                 "layouts": ["auto"], "boxes": "words", "gpu": true, "structure": true } ] }
```

- `default`: the engine a request without `engine` reads with; "" when none can read. With the
  automatic choice it is the one for an ordinary page.
- `automatic`: no engine is chosen in the settings, so Transcribe picks one for every image:

| Image | Read with |
| --- | --- |
| print, typescript, handwriting, photographs in Latin script; Japanese | PP-OCR (`onnx`) |
| `languages` names a Fraktur model, or Cyrillic or Greek | Tesseract; with `structure` PP-OCR reads Cyrillic and Greek too, as only it finds regions and tables |
| Latin script whose text shows Fraktur (the long s read as f: „ift“, „fich“, „diefe“) | first PP-OCR, then again by Tesseract with `deu+frak2021` |
| the engine for it cannot run here | the next usable one |

  `engine` in the result says which one it was. The measurements behind it are in
  [plan/paddleocr-plan.md](plan/paddleocr-plan.md) §5.10.
- `ready`: reads now; `usable`: reads, perhaps after downloading what it lacks. A connection test
  shows an engine that is usable.
- `languages` are installed, `download` are fetched on first use.
- `structure`: the engine finds regions and tables when a request asks for `structure`.
- `boxes`: what the engine locates, `words`, `lines` or `none`.
- `accel` is the app's GPU choice (settings); `gpu` says whether an engine runs on the graphics card
  with it. Tesseract never does; `onnx` does when the app uses the GPU for speech recognition.

### Windows text recognition (`os`)

On Windows the app also reads with `Windows.Media.Ocr`, the text recognition of Windows itself
(Windows 10 and later), through the Windows Runtime without any download:

```json
{ "id": "os", "name": "Windows-Texterkennung", "version": "10.0.26300", "ready": true, "usable": true,
  "languages": ["deu", "eng"], "layouts": ["auto", "lines"], "boxes": "words", "gpu": false }
```

- `languages` are the recognition languages installed in Windows (Settings › Time & language ›
  Language; German comes with German Windows), named like Tesseract's models (`de-DE` is `deu`), so a
  caller can ask both engines alike; a language without such a name keeps its tag. A request names
  them that way or by tag (`de-DE`, `de`). Windows reads one language at a time: the first of the
  request that is installed; `frak2021` and other models Windows lacks are passed over (Windows has
  no Fraktur). None installed: `usable` is false and `error` says how to add one.
- Windows finds the lines itself and reads a page column by column. `lines` (and `block`) join
  what stands side by side into one line, label and value of an index card; `auto` (and `sparse`)
  keep Windows' order.
- Words have boxes but no confidence (`p` left out); a line's box is the box around its words.
  Paragraphs are guessed from the gaps between lines. Skewed text: Windows reads it straightened,
  the boxes are turned back into the image. Images larger than Windows takes (10,000 pixels a side)
  are read shrunk, the boxes scaled back.
- `engine` in the result is `desktop:windows-ocr-<Windows version>`.
- The image is decoded by Windows (JPEG, PNG, TIFF, BMP, GIF; WebP and HEIF where their codecs are
  installed); of a TIFF with several pages only the first is read.
- The engine is listed only on Windows (macOS Vision may follow).

### AI service (`api`)

With a key of the user's own, an AI model reads the image: through the OpenAI-compatible interface
(OpenAI, Mistral, or a server of one's own such as Ollama, which needs no key), Anthropic's Messages
API or Google's Gemini API. The service, its address, the model and the key are set in the app
(Einstellungen › Text in Bildern › „KI-Dienst“), apart from the speech recognition service, and kept in
`settings.json` in the data folder; they never go to Moliri or any caller. The settings are read at
every request, so a new key counts at once.

```json
{ "id": "api", "name": "KI-Dienst (OpenAI)", "version": "gpt-5-mini", "ready": true, "usable": true,
  "languages": ["deu", "eng", "fra", "ita", "nld", "spa", "frak2021"],
  "layouts": ["auto", "lines", "block", "sparse"], "boxes": "lines", "gpu": false }
```

- It costs money and the image leaves the computer, so it never reads for a request that names no
  engine, unless the user chose it in the settings as the engine for programs (`default` then says
  `api`, and Moliri, which names no engine, reads with it). Without a key (a hosted service) it is
  not `usable`, and `error` says what is missing.
- `version` is the model. The model reads every language and script; `languages` are the ones
  callers usually offer, and any other name of Tesseract's kind is taken too (`lat`, `eng+fra`). The
  prompt names the languages it knows ("probably German or German (Fraktur)"); `lines` adds that a
  label and its value stay on one line (index cards), the other layouts make no difference.
- The image goes as JPEG of quality 90, its longest side at most 1600 pixels. The model answers with
  one entry per line, its text and a box in thousandths of the image; the answer may also be a bare
  list, in a code fence, or plain text, one line per line, and boxes in pixels of the image sent.
  Lines without a box get one between their neighbours, a page without any box equal bands. Words
  have no boxes and no confidence: the editor marks the line. Paragraphs are the model's, or one per
  line.
- Prompt and reading of the answer are the same as Moliri's own AI path on the server
  (`static/api/_func/ai_ocr.php`, tested alike in `tests/php/ai_ocr.test.php` there and
  `internal/ocrapi/parse_test.go` here): a page read by the app or by Moliri's server gives the same
  result. Change both together.
- `engine` in the result is `desktop:api:<model>`, e.g. `desktop:api:gemini-2.5-pro`.
- Errors of the service come back as `502` with what went wrong in German: the key refused, the
  model unknown or reading no images, credit or rate limit used up, the address no such interface,
  no answer within 150 s. GPT-5 and other reasoning models of OpenAI refuse `temperature` and
  `max_tokens`; the app asks them again without (`max_completion_tokens`).

| Service | Default address | Default model |
| --- | --- | --- |
| OpenAI | `https://api.openai.com/v1` | `gpt-5-mini` |
| Anthropic | `https://api.anthropic.com/v1` | `claude-opus-5-5` |
| Google Gemini | `https://generativelanguage.googleapis.com/v1beta` | `gemini-2.5-pro` |
| Mistral | `https://api.mistral.ai/v1` | `mistral-medium-latest` |
| LlamaIndex OCRia 1.7 (LlamaParse) | `https://api.cloud.eu.llamaindex.ai` (EU region) | `ocria-1.7-2b` |
| Own server (OpenAI-compatible, no key) | `http://localhost:11434/v1` (Ollama) | `qwen2.5vl:7b` |

**OCRia 1.7** (`internal/ocrapi/llamaparse.go`) works differently from the others: it takes no prompt.
The image (JPEG, longest side at most 3000 pixels, sent as `image.jpg`, never under its own name) is
uploaded to LlamaParse, a job reads it, and the result has a box for every line and word (`boxes` is
`words`).

- Models: `ocria-1.7-2b` is LlamaParse's tier `cost_effective`, about $3.75 for 1,000 images;
  `ocria-1.7-4b` is `agentic`, about $12.50. The version of the service is fixed (`parseVersion`).
- Nothing is sent before the user agreed in the settings to what it costs and that LlamaIndex keeps
  images for 48 hours; until then `api` is not `usable`. The date and the version of what the user
  agreed to are kept in `settings.json` (`terms`).
- Two regions, the EU and North America, each with accounts and keys of its own. The EU region stores
  and processes in the EU; its interface and versions are the same as North America's (checked against
  the published descriptions on 2026-12-26, not with an account).

### OCRia nano is not offered here

The app's own pages can also read with OCRia nano (`internal/ocria`), an extra the user downloads after
agreeing to its licence. That licence rules out products that compete with LlamaIndex, so the app does
not offer it to other programs: `/api/ocr/engines` does not list it, `/api/ocr` does not know it, and
where the user chose it as the engine in the settings, a request without `engine` gets the automatic
choice.

### Tesseract

Tesseract on Windows comes from the NuGet package „Tesseract“ (Tesseract 5 and Leptonica as DLLs)
into `<data>/tesseract/lib`, the models (`deu`, `eng`, `frk`, `Fraktur` from tessdata_fast 4.1.0,
`frak2021` from UB Mannheim) into `<data>/tesseract/tessdata`, each pinned by its checksum. That
library opens no WebP; what it cannot open the app decodes itself and hands over as PNG. On Linux
and macOS the tesseract program of the system reads with its own models
(`apt install tesseract-ocr tesseract-ocr-deu`, `brew install tesseract tesseract-lang`).

PP-OCR (`onnx`) is PaddleOCR's text detection and recognition. It reads with **PP-OCRv6 small**
(`onnx:ppocr-v6-small` in results), PaddlePaddle's own ONNX export from Hugging Face, a download of
31 MB: detection (9.9 MB), recognition (21 MB) and its alphabet (`inference.yml`, with ß, umlauts and
ſ). The settings (Text recognition › PP-OCR › Model, `ocrModel` in `POST /api/prefs`) choose instead
PP-OCRv6 tiny (6 MB, faster, fewer words found), PP-OCRv6 medium (139 MB, a little better on typed
pages and handwriting, about three times slower) or PP-OCRv5 mobile (13 MB, `onnx:ppocr-v5`, the
models RapidOCR 3.10 publishes in ONNX, Latin script only), which stays until PP-OCRv6 has proven
itself in the app. The files of the chosen model are downloaded on first use into `<data>/ppocr`,
each pinned by checksum. PP-OCRv6's recognition reads Latin, Chinese and Japanese with one alphabet;
for the Latin-script languages the engine takes it reads only the Latin letters, digits and
European punctuation of that alphabet (no full-width comma „，“, no Greek „β“ for „ß“), and puts the
space after a full stop, comma or colon that the model often leaves out where the gap in the line
shows one. Its export holds only the CTC head of the recognition, not NRTR's.

Other scripts are read by recognition models of their own behind the same detection
(`ocr/ppocr_scripts.go`): **Cyrillic** (`rus`, `ukr`, `bel`, `bul`, `srp`, `mkd`) by PP-OCRv5's model
for all Cyrillic languages, **Greek** (`ell`) by PP-OCRv5's Greek model, both as RapidOCR 3.10
publishes them (8 MB each), and **Japanese** (`jpn`, `jpn_vert`) by PP-OCRv6 with its whole alphabet
(with PP-OCRv5 chosen, by PP-OCRv6 small's recognition, 21 MB). Each comes on the first reading that
asks for it; `/api/ocr/engines` lists the scripts whose files are there under `languages`, the
others under `download`. The Greek model knows only the monotonic accents: polytonic text loses its
breathings and circumflexes. Japanese written in columns is read column by column from right to
left. A request naming several scripts (`deu+rus`) reads every line with each of their models and
keeps the reading whose letters belong to its script, of those the most confident; it takes a
little longer than one script. Results name the scripts in `language` (`latin+cyrillic`). They run on the ONNX Runtime that comes with speech recognition (`<data>/lib`, or
`<data>/lib-cuda` on the graphics card), called through its C API with purego (`ort`);
pre- and post-processing are RapidOCR's, in Go (`ocr/ppocr*.go`). Detection finds the
lines, recognition reads them, the columns where its characters fall give the word boxes, each
within its line's box. Pieces of
one row (a label and its value on an index card) become one line; a larger gap between lines starts
a paragraph. The layout option makes no difference to it.

Before detection PP-OCR straightens photographed pages, with two more of PaddlePaddle's ONNX exports
from Hugging Face, downloaded with the reading model and pinned the same way:

- **Orientation** (PP-LCNet_x1_0_doc_ori, 6.8 MB) looks at every page and turns it upright when its
  text stands at 90, 180 or 270° and the classifier is more than half sure (`rotation` in the
  result). It takes about 10 ms a page.
- **Unwarping** (UVDoc, 32 MB) flattens a page photographed lying on something: curled, at a slant,
  in perspective (`unwarped` in the result). A cheap test spares clean scans: only a page whose
  edges show a background much darker than its paper is given to UVDoc, and its flattened image is
  read only when UVDoc moves the page by more than 6 % of its sides on the mean (it moves flat scans
  by up to 6 %). The flattened page keeps the proportions of the paper in the photo. Boxes are mapped
  back through UVDoc's grid into the delivered image. It takes about a quarter of a second a page on
  the CPU.

On the six photographed pages of the OCR test set this halves the character errors (41 % → 21 %)
and finds nearly every word (67 % → 97 %); flat scans read as before (measurements in
[the plan](plan/paddleocr-plan.md) §5.5). Moliri's server gets both models with the reading models
(W2 there); without them the engine reads every page as delivered.

When a request asks for `structure`, PP-OCR finds the page's regions and tables after detection,
with two more of PaddlePaddle's ONNX exports from Hugging Face, downloaded the first time a request
asks for it and pinned the same way (145 MB together):

- **Layout** (PP-DocLayoutV4, 137 MB, the layout model of PaddleOCR-VL-1.8) reads the page at
  800×800 pixels and gives regions of 25 classes with their confidence, and their reading order from
  its pairwise relations (decoded as PaddleX does). Regions from 0.5 on are in the result; overlapping
  ones of one class are reduced to the surer one. The detected pieces of text are then joined into
  lines region by region, in the regions' reading order: two columns or two side-by-side `Label:
  value` blocks are read one after the other instead of across. A piece belongs to the region that
  holds most of it, to a table when one holds more than half of it; pieces in no region of 0.5 or
  more, or in a figure, are joined as without structure and placed before the first region that
  starts below them. Running heads come first, footers and page numbers last.
- **Tables** (SLANet_plus, 7.8 MB, the light table model of PaddleOCR's PP-Structure) read each table
  region of 0.5 or more as HTML tokens with a box per cell; the grid comes from the tokens, a cell's
  text from the words whose middle lies in it.

It costs about three seconds a page more on the CPU (1–6 s on the test set's pages). On the OCR
test set every table of the ground truth came as a table region of 0.978 or more, while blocks of
`Label: value` on cards and forms came as tables of 0.51–0.88 (their cells then pair each label
with its value): a reader that wants real tables only takes table regions from 0.95 on.
Measurements: [the plan](plan/paddleocr-plan.md) §5.7.

## Images in the library

The app's own library takes images (JPEG, PNG, TIFF, WebP, BMP, GIF) as it takes recordings:
added, dropped into the window or found in a connected folder. Their text is read by a job of the
queue, as a recording is transcribed, with the options of `POST /api/ocr` (`ocr: {engine, languages,
layout}` in `POST /api/queue/add`; without them as the image was read last, else the defaults), and
corrected on the page `/image?stem=<stem>` in the OCR editor mirrored from Moliri
(`frontend/src/lib/moliri/components/ocrEditor`, `pnpm sync:moliri --only lib/components/ocrEditor`).
What was read and corrected stays in `results/<stem>/` (`internal/imagetext`):

- `_ocr.json`: `{"options": {…}, "result": <format 1>}`, replaced by every reading.
- `_ocr_annotations.json`: the corrections, `{"lines": [{"page", "bbox", "text"}]}`. Each goes to the
  line of a new reading whose box covers its box best, at least half, as in Moliri's file window
  (`ocrApply` there); so corrections stay when the image is read again.

| Request | Answer |
| --- | --- |
| `GET /api/image?stem=` | the image, its text with the corrections (`result`, a corrected line with `edited` and `machine_text`), the corrections and the options it was read with |
| `POST /api/image/corrections?stem=` | the corrections, all of them; answers with the text |
| `GET /api/image/view?name=` | the image for the page (a TIFF as JPEG, kept in `results/<stem>/_view.jpg`) |

The text of an image in a connected folder stays in Transcribe: it is not written next to the image.

## Tests

`go test ./internal/ocrapi` checks the AI service against fakes of its interfaces (request
shape, headers, image part, answers, errors) and the reading of answers against Moliri's
expectations. `go test ./ocr/...` checks the format, the schema and the engine list; with the tesseract
program installed it also reads the test set (`testdata/ocr`, the same as Moliri's
`server/transcribe/testdata/ocr`). On Windows the library reads it with
`TRANSCRIBE_OCR_DATA=<folder> go test ./internal/tesslib`, which downloads Tesseract and the models into
that folder first, as the app does. Measured on 2026-11-02 (Tesseract 5.0.0 from the package):

| Image | Languages | Layout | Character errors | Words found |
| --- | --- | --- | --: | --: |
| Karteikarte | deu | lines | 2.4 % | 88 % |
| Karteikarte | deu+frak2021 | lines | 2.4 % | 88 % |
| Etikett | deu+frak2021 | block | 0.0 % | 100 % |
| Frakturdruck | deu+frak2021 | auto | 1.6 % | 92 % |

The same as the server's Tesseract 5.3 (2.4 %, 2.4 %, 0.0 %, 1.5 %).

PP-OCR reads the test set with `TRANSCRIBE_ORT_LIB=<data>/lib TRANSCRIBE_OCR_MODELS=<data>/ppocr go
test ./ocr` (with `TRANSCRIBE_ORT_CUDA=1` and `<data>/lib-cuda` on the graphics card), with the default
model or the one `TRANSCRIBE_OCR_MODEL` names (`v5`). The whole test set with every model:
`go run ./cmd/ocrbench -engines onnx:v5,onnx:v6-small,onnx-gpu:v6-small …`
([plan](plan/paddleocr-plan.md) §5.4, §5.8). PP-OCRv6 small, measured on 2026-12-13, the same on CPU
and GPU:

| Image | Character errors | Words found |
| --- | --: | --: |
| Karteikarte | 0.3 % | 96 % |
| Etikett | 0.0 % | 100 % |
| Frakturdruck | 7.6 % | 63 % |
| cyrillic-taras-bulba (`srp`) | 4.3 % | 83 % |
| cyrillic-krestovsky (`rus`) | 4.5 % | 73 % |
| greek-vizyinos (`ell`) | 10.9 % | 37 % |
| japanese-kanpo-1946 (`jpn_vert`) | 7.8 % | 92 % |

PP-OCRv5, measured on 2026-11-03, the same on CPU and GPU:

| Image | Character errors | Words found |
| --- | --: | --: |
| Karteikarte | 0.0 % | 100 % |
| Etikett | 0.0 % | 100 % |
| Frakturdruck | 3.5 % | 86 % |

On Moliri's larger measurement (`docs/ki-einsatz-skizze.md` §2.5 there) it reads typed index cards
with 0.7 % character errors, real Fraktur prints with 1.8 % (Tesseract `deu+frak2021`: 2.8 % and
1.6 %), handwriting no better than the others (50 %). On a laptop under full load a page took a
median 1.6 s on the CPU (4 threads) and 1.4 s on the GPU.

`go test ./internal/osocr` reads the same set with the Windows engine when German is installed in
Windows (otherwise it is skipped). Measured on 2026-11-03 (Windows 10.0.26300, `deu`; Fraktur is read
as German):

| Image | Languages | Layout | Character errors | Words found | Seconds |
| --- | --- | --- | --: | --: | --: |
| Karteikarte | deu | lines | 2.1 % | 90 % | 0.1 |
| Etikett | deu+frak2021 | block | 0.0 % | 100 % | 0.1 |
| Frakturdruck | deu+frak2021 | auto | 38.9 % | 14 % | 0.5 |
