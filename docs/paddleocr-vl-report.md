# PaddleOCR-VL-1.8, measured (W6, December 2026)

Workstream W6 of [the PaddleOCR plan](plan/paddleocr-plan.md): can PaddleOCR-VL-1.8 read handwriting
on this computer well enough and cheaply enough to make it part of the app? Measured only; nothing
in the app changed.

**Short answer.** On a graphics card it is the best reader of everything we have measured except
Kurrent, at 2–15 s a page: no errors on typed cards and lists, the fewest errors on real Fraktur
(0.8 % against 1.6 % for Tesseract `deu+frak2021`), and Latin-script handwriting as well as
Qwen3-VL 4B (8.8 % against 8.5 %) at a fifth of the time and less than half the memory. The
llama.cpp build the app already downloads (b12110, for the language model of the filter) runs it
unchanged, on the CPU, CUDA and Vulkan. On the processor it is too slow for live reading on this
machine: 1½–4 minutes a page, almost all of it in the image encoder. Kurrent is still unreadable,
but it fails visibly (garbled words), where Qwen3-VL makes up fluent German.

---

## Setup

- **Model**: `PaddlePaddle/PaddleOCR-VL-1.8-GGUF` on Hugging Face, the official GGUF: the 0.9B
  recognizer's language part `PaddleOCR-VL-1.8-GGUF.gguf` (BF16, 936 MB, SHA-256 `01583c92…14ac`)
  and its vision encoder `PaddleOCR-VL-1.8-GGUF-mmproj.gguf` (F16, 882 MB, `7562bdda…b567`).
  Licence Apache-2.0. The language part quantized here to Q8_0 with `llama-quantize` is 498 MB and
  reads exactly as well (table below).
- **Runtime**: llama.cpp **b12110**, the release `internal/setup/llm.go` and
  `internal/setup/llmdevice.go` pin, its Windows CPU, CUDA 13.4 and Vulkan builds (checksums as
  pinned there), `llama-server` with `--mmproj`, context 16384, one slot, temperature 0. PaddleOCR-VL
  support in llama.cpp is older than that release; nothing newer was needed.
- **Prompts**: the model's task prompts, `OCR:` (text), `Spotting:` (text with a box per line),
  `Table Recognition:` (table cells as OTSL). The image goes in as it is; llama.cpp scales it to
  about a megapixel (1,000–1,300 image tokens a page).
- **Comparison**: Qwen3-VL 4B instruct (Qwen's GGUF, Q4_K_M with its F16 vision encoder) on the
  same GPU and the same llama.cpp, read through the app's own engine `api` (`internal/ocrapi`, the
  provider „Eigener Server“, its prompt and its parsing, images scaled to 1,600 px): what a user gets
  who points the AI service at a server of their own. For the other engines the numbers of Moliri's
  `docs/plan/ki-einsatz-skizze.md` §2.5 on the same pages.
- **Machine**: the developer laptop of §2.5, Intel i9-11950H (8 cores), 32 GB, NVIDIA RTX A3000
  Laptop with 6 GB, Windows 11. **The processor was at 100 % load from other work throughout**
  (other agents, browsers); the GPU was idle. GPU seconds are therefore representative, CPU seconds
  are an upper bound (see „On the processor“).
- **Pages**: W0's test set has not landed yet, so the plan's fallback: the 15 pages of §2.5 (7
  typed index cards, an aged card, an accession list, a synthetic Fraktur page, a handwriting-style
  font, two real Fraktur prints, Kafka's „Brief an den Vater“ p. 3, a Kurrent letter of about 1917,
  all public domain with proofread transcriptions) and this repository's three
  (`testdata/ocr`: `karteikarte`, `etikett`, the Grimm Fraktur page). For tables, two synthetic
  pages (an accession register of 6 columns × 9 rows, once ruled, once without lines). The pages
  are not committed here; they live with §2.5's bench and will go into W0's set.
- **Scoring**: as §2.5 (`score.py`, ported): character errors = edit distance / length of the
  truth over the whole page, words found = share of the truth's words found in any order; long s
  and hyphen signs folded. The port reproduces §2.5's Qwen3-VL scores to the digit.

## Text

Character errors / words found; seconds per page on the GPU (median and range over all 18 pages).

| Engine | typed cards (7) | aged card | accession list | Fraktur synth. | Fraktur real (2) | Grimm (repo) | card + label (repo) | Kafka (Latin hand) | Kurrent | s/page | memory |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| **PaddleOCR-VL-1.8**, GPU, BF16 | **0.0 % / 100 %** | 0.0 % / 100 % | 0.0 % / 100 % | **0.0 % / 100 %** | **0.8 % / 96 %** | **1.6 % / 98 %** | 0.0 % / 100 % | 8.8 % / 75 % | 43.8 % / 32 % | **3.4** (2.3–15) | 2.3 GB VRAM, 1.9 GB RAM |
| PaddleOCR-VL-1.8, GPU, Q8_0 | 0.0 % / 100 % | 0.0 % / 100 % | 0.0 % / 100 % | 0.0 % / 100 % | 0.8 % / 96 % | 1.5 % / 98 % | 0.0 % / 100 % | 8.7 % / 77 % | 43.1 % / 34 % | 3.7 (2.2–15) | 1.5 GB RAM |
| Qwen3-VL 4B through `api`, same GPU | 0.6 % / 98 % | 0.0 % / 100 % | 0.0 % / 100 % | 1.0 % / 92 % | 3.3 % / 88 % | 2.7 % / 92 % | 0.0 % / 100 % | **8.5 % / 75 %** | 55.5 % / 32 %, made up | 30 (19–92) | 5.4 GB VRAM, 8.9 GB RAM |
| *§2.5:* Qwen3-VL 4B (Ollama, Moliri's path) | – | – | – | – | 3.5 % / 87 % | – | – | 7.5 % / 78 % | 54 % / 32 % | 80–175 | – |
| *§2.5:* Transcribe `onnx` (PP-OCRv5 mobile) | 0.7 % / 94 % | 0.4 % / 96 % | 0.0 % / 100 % | 0.3 % / 98 % | 1.8 % / 91 % | – | – | 50 % / 25 % | 85 % / 0 % | 1.6 (GPU 1.4) | 650 MB |
| *§2.5:* Tesseract `deu+frak2021` | 2.8 % / 89 % | 0.0 % / 100 % | 0.0 % / 100 % | 1.0 % / 92 % | 1.6 % / 93 % | 1.5 % / 92 %¹ | 2.4 %, 0.0 %¹ | 85 % / 2 % | 84 % / 3 % | 0.7 | 85 MB |

¹ from `ocr/ocrtest` (Moliri's README scoring, close to this one).

What the numbers say:

- **Printed text, typed and Fraktur**: PaddleOCR-VL reads every typed page without a single error
  and the real Fraktur prints with half of Tesseract's errors. It is the first engine here that
  beats Tesseract `frak2021` on Fraktur.
- **Latin-script handwriting**: as good as Qwen3-VL 4B (8.8 % / 8.7 % against 8.5 %, within the
  noise of one page). Its errors are those of a recogniser, letter by letter („gefähnlich“,
  „niedertampfen“, „Du“ → „In“), where Qwen's are whole words. Either way, the text needs
  correcting, as with the AI service today.
- **Kurrent**: unreadable for both. PaddleOCR-VL produces garbled near-words („Naleustofund fern.
  ist die fern. Feuern“), which a reader recognises as failed; Qwen3-VL produces fluent sentences
  that are not on the page. That honesty matters for the import.
- **Speed and memory on the GPU**: a typed card in 2–4 s, a dense print page in 11–15 s, the
  Kafka page in 7 s; Qwen3-VL through `api` needs 19–92 s for the same pages (its prompt asks for
  JSON with boxes, so it writes several times as many tokens) and more than twice the memory.
  PP-OCRv5 stays far faster (1.4–1.6 s) and is enough for typed cards.
- **Vulkan** (the build the app takes for graphics cards other than NVIDIA's), Q8_0, six of the
  pages on the same card: the same text (Fraktur 1.1 %, Kafka 8.7 %, Kurrent 40.7 %), 3–14 s a
  page, 1.4 GB RAM; the very first page took 142 s while the driver compiled its shaders (once; later
  pages did not pay it again).
- **Q8_0** of the language part loses nothing and cuts the download from 1.82 to 1.38 GB; the
  vision encoder (882 MB, F16) is now the larger half and was left as published.

## Boxes, layout and tables

- **Line boxes** (`Spotting:`): the model answers with a quadrilateral per line, in 0–1000
  coordinates of the page. On the typed cards they are tight, also on the turned and
  photographed `karteikarte`; on Fraktur they are good. On the tall Kafka page (1550 × 2500) they
  drift upwards, by about 3 % of the page height at the bottom, so the last lines are one line off
  (§2.5 saw the same drift with Qwen3-VL); this looks like a scaling difference in llama.cpp's
  image preprocessing and could be corrected. On Kurrent the boxes are rough. Spotting costs the
  same time as `OCR:` (2–8 s on the GPU). Note: `llama-server`'s chat interface drops the location
  tokens (`<|LOC_n|>`) from the answer; they come only through `/completion` with
  `return_tokens` and `/detokenize`, so an integration has to use that path.
- **Tables** (`Table Recognition:`): on the synthetic accession register, ruled and unruled, all
  54 cells right, the heading as one spanned row; 7–9 s. The accession list of records
  (`Label: value` blocks) comes back as one column of lines, without invented structure. These
  pages are clean and synthetic; a real scanned table with ground truth comes with W0, and the
  comparison with W4's PP-StructureV3 and the import's heuristics (`tables.js`) waits for W4.
- **Page layout** (regions, reading order) is **not** part of what llama.cpp runs: in PaddleOCR's
  pipeline it comes from a separate detector, PP-DocLayoutV4, that crops regions and hands each to
  the 0.9B recognizer with the fitting prompt. That detector belongs to the same family as W4's
  PP-DocLayout and would come into the app through `ort`, as W4 plans, not through llama.cpp.
  Without W0's layout ground truth and W4's scores there is nothing to compare it with yet, so it
  was not measured; whole pages read with `OCR:` came back in the right reading order on every page
  here, including the two-column card labels.

## On the processor

Same pages, Q8_0, llama.cpp's CPU build, the machine at 100 % load from other work:

| Setting | Typed card | Kafka | Fraktur real 1 | Repo card | Accession list |
|---|--:|--:|--:|--:|--:|
| `-t 8`, context 16384 (as on the GPU) | 144 s | – | – | 345 s | 289 s |
| `-t 4 -c 4096 -fa on --top-k 1` | 98 s | 147 s | 238 s | 147 s | 180 s |

Text and errors are practically those of the GPU (Fraktur 1.1 % instead of 0.9 %, Kafka 8.7 %).
Of the 98 s for a card, 69 s go to the image encoder (some 1,100 image patches through the F16
vision encoder) and 29 s to writing 115 tokens; every page pays 70–85 s for the encoder, however
little text it holds. The machine's load inflates both: `llama-bench` writes 9.8 tokens/s with
this model at the same context length where the server reached 3.9. An idle machine is faster; by
how much could not be measured here, and the encoder's fixed cost per page stays. The settings
matter: 4 threads, a 4k context and flash attention took a card from 144 s to 98 s. On the
processor PaddleOCR-VL is a background reader (rules, backfill, a batch overnight), not one for
the import's live reading. Peak memory on the CPU: 1.8 GB.

## What integration would take

Less than the plan assumed („a new runtime, 1–2 weeks“), because the runtime is already there:

- `internal/setup` already downloads llama.cpp b12110 (CPU, and CUDA 13 or Vulkan where a graphics
  card is found and faster), and `internal/llm` runs `llama-server` as a child process with
  fallback from the GPU to the processor and unloading when idle. An OCR engine `vl` would start
  a second server with `--mmproj`, or share the process management.
- New: pinned downloads of the two GGUF files (1.38 GB with Q8_0, which would have to be hosted
  by us or quantized on the user's machine, or 1.82 GB as published); images in `internal/llm`'s
  requests; reading through `/completion` for the line boxes (`Spotting:`) and parsing the
  location tokens into format 1 lines (with the box-drift correction); `Table Recognition:` and
  OTSL parsing into `Page.Tables` (W4's field) when W4 lands. The engine package must stay
  independent of `internal/` (CLAUDE.md), so the engine lives in `internal/` like `ocrapi`, or the
  engine package gets an interface for the model server.
- Moliri's server cannot use it the same way: its CPU-only host would take minutes a page, and
  its `llm` service (Ollama) is shared with the filter. There it is at most an overnight reader.
- Rough effort: 4–6 days for the desktop engine with text and line boxes, plus 1–2 days for
  tables once W4's format exists.

## The decision

Three ways, for the owner:

1. **Integrate locally** (a new card): an engine `vl` in the desktop app, on the GPU where there
   is one; the AI service stays for those without one. Gains: handwriting and Fraktur without
   sending images away, offline, free per page; the best Fraktur of all engines. Costs: 1.4–1.8 GB
   download, 2–2.5 GB of GPU memory while reading, minutes a page without a GPU, 4–6 days.
2. **Keep the AI service for handwriting**: nothing to build; the user's own server or a hosted
   model reads as well (Qwen3-VL 4B: same errors), but sends the image away or needs a server.
3. **Wait**: for W0's set to confirm the numbers on more handwriting and real tables, and for W4
   to show whether its layout model plus PP-OCRv6 makes the tables good enough without VL.

**Recommendation: 1, GPU first.** The numbers are on its side everywhere except Kurrent, and the
expensive part (a runtime with GPU detection and fallback) is already in the app. Without a
graphics card the engine would be offered for background reading only, and the AI service stays the
fast way there. W0's larger set should confirm the handwriting number before the engine becomes
anyone's default.

Reproduce: the scripts (`bench.mjs`, `spot.mjs`, `score.mjs`, `tables.mjs`, `run-server.sh`) and
the outputs of every run lie in `D:\w6bench` on the measuring machine; the pages are §2.5's.
