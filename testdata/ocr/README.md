# OCR test set

Images with their ground truth, for measuring text recognition in Transcribe's engine (`ocr`) and in
Moliri's OCR import. Moliri keeps a copy in `server/transcribe/testdata/ocr`, brought up to date with
its `sync.mjs`; the set is made and proofread here.

## Files

Per sample `<name>`, listed in [`set.json`](set.json) with its kind, the Tesseract languages to read
it with, Tesseract's page layout and (for Moliri's import) how the page falls into objects:

- `<name>.jpg`: the image, at most 2000 px on its long side;
- `<name>.gt.txt`: the text, line by line in reading order as on the page; tables row by row, the
  cells of a row separated by a tab;
- `<name>.layout.json` (where the layout is marked): page orientation, regions in reading order,
  sections (`Label: value`) and table cells, boxes in pixels of the image as delivered. Schema:
  [`layout.schema.json`](layout.schema.json);
- `<name>.license` (or `<name>.gt.txt.license`): source, author or holding institution, licence,
  and what was changed.

[`scoring.fixture.json`](scoring.fixture.json) holds cases both implementations of the layout
scores must agree on (Go `ocr.ScoreLayout`, Moliri's `scoreLayout.js`).

## Size budget

The whole directory stays under **15 MB** (`TestTestSetFiles` fails above it), so the copy in Moliri
stays small: images scaled to at most 2000 px, JPEG quality 80–85, a page cropped to its text where
the margins are wide.

## Samples

32 samples, about 10 MB. Scans are public domain; their ground truth is proofread against the image
from a Wikisource transcription (CC BY-SA 4.0, each `.license` names the page, its history and every
correction). Synthetic samples have invented text and exact ground truth (MPL-2.0 like this
repository). Layout = a `.layout.json` exists.

| Sample | Kind | What | Source | Layout |
|---|---|---|---|:-:|
| `karteikarte` | card | inventory card, printed form, typed entries, photographed slightly askew | synthetic (Moliri's `make_samples.py`) | ✓ |
| `typed-card` | card | index card typed all through, labels too | synthetic | ✓ |
| `etikett` | label | object label German/English, photographed at 4.5° | synthetic (Moliri's `make_samples.py`) | ✓ |
| `label-bilingual` | label | museum label, German and English side by side | synthetic | ✓ |
| `form-loan` | form | loan agreement: two columns of `Label: value`, a clause, signatures | synthetic | ✓ |
| `typed-memo-energy` | typed | White House memo 1977, TO/FROM/SUBJECT | NARA (US government work), en.wikisource | ✓ |
| `typed-letter-maudson` | typed | Roosevelt to Churchill 1941, smudged file copy | NARA, en.wikisource | |
| `table-ruled` | table | ruled loan list, bold header row | synthetic | ✓ |
| `table-unruled` | table | typed store list, columns by alignment only | synthetic | ✓ |
| `table-victoria-goldfields` | table | two ruled statistical tables with spanned headers, Victoria 1856 | Google Books scan via Commons, en.wikisource | ✓ |
| `list-west-essex-contents` | list | table of contents, unruled, ditto marks and braces, London 1844 | Google Books scan via Commons, en.wikisource | ✓ |
| `photo-card-turned` | photo | `typed-card` photographed, turned 90° clockwise | synthetic | ✓ |
| `photo-card-curled` | photo | `typed-card` photographed curled | synthetic | ✓ |
| `photo-form-upside-down` | photo | `form-loan` photographed upside down | synthetic | ✓ |
| `photo-form-tilted` | photo | `form-loan` at 9° with strong perspective | synthetic | ✓ |
| `photo-table-curled` | photo | `table-ruled` curled, uneven light | synthetic | ✓ |
| `photo-label-dim` | photo | `label-bilingual` in dim light, turned 270° | synthetic | ✓ |
| `fraktur` | fraktur | Grimm, Kinder- und Haus-Märchen 1857, preface p. XV | Google Books via Commons, de.wikisource | ✓ |
| `fraktur-sagenschatz` | fraktur | Grässe, Sagenschatz Sachsens 1874, p. 118: headings, footnotes | Google Books via Commons, de.wikisource | |
| `fraktur-gartenlaube` | fraktur | Die Gartenlaube 1899, p. 373: two columns, initial, engraving, caption | Google Books via Commons, de.wikisource | ✓ |
| `handwriting-letter-robinson` | handwriting | Gov. G. D. Robinson 1886, clerk's hand on a letterhead | NARA, en.wikisource | |
| `handwriting-letter-bullock` | handwriting | Gov. A. H. Bullock 1866, hurried hand | NARA, en.wikisource | |
| `handwriting-letter-coates` | handwriting | F. E. Coates 1913, decorative personal hand | Commons, en.wikisource | |
| `kurrent-kilian` | kurrent | letter of J. Kilian, Texas 1858 | SLUB Dresden via Commons, de.wikisource | |
| `kurrent-himmelsbrief` | kurrent | Himmelsbrief 1864, damaged paper, low resolution | Commons, de.wikisource | |
| `cyrillic-taras-bulba` | cyrillic | Gogol, Taras Bulba, Serbian, Belgrade 1902 | Internet Archive via Commons, sr.wikisource | |
| `cyrillic-borovykovsky` | cyrillic | Ukrainian anthology, Kyiv 1922, worn type, footnote | Commons, uk.wikisource | |
| `cyrillic-krestovsky` | cyrillic | Krestovsky 1879, pre-reform Russian (ѣ, і, ъ) | Russian State Library via Commons, ru.wikisource | |
| `greek-roidis` | greek | Roidis, Syriana Aphegemata, polytonic prose with heading | Internet Archive via Commons, el.wikisource | |
| `greek-vizyinos` | greek | Vizyinos 1884, polytonic italic verse | University of Crete via Commons, el.wikisource | |
| `japanese-kanpo-1889` | japanese | Official Gazette 1889, Meiji Constitution, vertical | National Diet Library via Commons, ja.wikisource | |
| `japanese-kanpo-1946` | japanese | Official Gazette 1946, Constitution art. 9, vertical, show-through | National Diet Library via Commons, ja.wikisource | |

The synthetic photographs are made from the flat pages by warping them (tilt, perspective, curl,
turn, uneven light, noise), so their boxes are exact; no real photographs of paper with a known
ground truth were at hand. Greek is read with Tesseract's `ell` (polytonic text would read better
with `grc`); Japanese with `jpn_vert`.

## Scores

- **Character errors**: edit distance between the text read and the ground truth over the length of
  the ground truth, after joining hyphenated line ends, long s as s, quotes unified and whitespace
  collapsed (`ocr.Score`); in Chinese and Japanese, spaces next to their characters are dropped
  (Tesseract puts one between every character). Text read in another order (two columns read
  across) counts as errors.
- **Words found**: share of the ground truth's words that occur in the text read, in any order (what
  the search sees); in Chinese and Japanese every character counts as a word.
- **Layout** (`ocr.ScoreLayout`, [`ocr/score_layout.go`](../../ocr/score_layout.go)): orientation right
  or wrong; region IoU (regions paired one to one by overlap, the pairs' IoU over the larger count of
  regions); reading order (the share of pairs of read lines or sections, in different regions of the
  ground truth, that come in the regions' order); section F1 (same label, value within 20 %
  character errors); table-cell F1 (same row and column, text within 20 % character errors).

## Marking the layout

- A region is a block a reader sees as one: a title, a paragraph, a column of a form, a table, a
  figure, a page header or footer. Headers, footers and figures stand outside the reading order.
- A section is what Moliri's import gives a field: a `Label: value` entry (label without the colon,
  value over all its lines), else a title, a paragraph or, on labels, each line of its own.
- A table has its header rows counted in `header_rows`; cells are numbered from row 0 and column 0.
- Synthetic samples get their layout from the generator; the others are marked by hand from the
  line boxes an engine read and checked with `tools/draw.py`.

## Tools (not part of the set)

- [`tools/make_synthetic.py`](tools/make_synthetic.py) makes the synthetic samples (typed cards, the
  loan form, the label, the tables and their photographs) with exact ground truth:
  `uv run --with pillow --with numpy python -I testdata/ocr/tools/make_synthetic.py testdata/ocr`.
- [`tools/prep.py`](tools/prep.py) scales and crops a downloaded scan for the set.
- [`tools/draw.py`](tools/draw.py) draws a layout over its image to check it.

## Benchmark

`go run ./cmd/ocrbench` reads every sample with the desktop app's engines (Tesseract, PP-OCR on CPU
and GPU) from the app's data folder and writes the tables of character errors, words found, seconds
per page and layout scores; see its package comment. Moliri's baseline of the import heuristics
reads the results it writes with `-results` (`src/lib/components/ImExport/OcrImport/bench/`).
After a correction of a ground truth or of the scoring, `-rescore rows.json -results DIR` scores an
earlier run (its `-json` rows and kept results) again without reading anything.

A full run on a development laptop (16 CPUs, RTX A3000, `-repeat 2`) takes about 20 minutes, most of
it PP-OCR on the CPU. The numbers of the run of 2026-12-13 are in §1.3 and §5 of
[`docs/plan/paddleocr-plan.md`](../../docs/plan/paddleocr-plan.md).
