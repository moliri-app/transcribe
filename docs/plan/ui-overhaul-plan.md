# Transcribe's interface overhaul: one calm list, simple models, good defaults

Status: **planned 2026-12-25**, all landed but W7. One repository, with companion changes in Moliri
(the mirrored transcript editor: W5, W7, W8) and `moliri.app` (handbook and website).

Question: how does Transcribe become calm, quick with thousands of files, and good without setting
anything up? Answer: a sidebar and one list for everything (W1, W2), live recordings in it (W3), one
search over all texts (W4), a clearer transcript page (W5), three model packages and new defaults
(W6), then two additions, summaries (W7) and remembered voices (W8), and OCRia as a choice (W9).

Basis: the app at `bbd755b`, run on the test data and on a synthetic folder of about 4,960 files; a
code survey of the library; two clickable prototypes of the layout (§3.1); Yogurt v0.3.125 and the 21
comments on its article; OCRia's model cards and licences; OCRia nano 1.5 run on this repository's 32
OCR test pages. The quality of transcription and dictation was not tested.

References: who uses the app and what it must respect in [`PRODUCT.md`](../../PRODUCT.md), the look in
[`DESIGN.md`](../../DESIGN.md), the engine's and the texts' rules in [`CLAUDE.md`](../../CLAUDE.md), OCR
measurements in [`paddleocr-plan.md`](paddleocr-plan.md) §5.

---

## Goal

Overhaul Transcribe's interface, user flows, model handling and defaults, so that it is calm, quick
with thousands of files, and good without setting anything up. Take over what is worth having from
Yogurt.

Five flows show whether it worked:

1. **First start:** one screen says what is downloaded and how large it is, with a suggestion for the
   graphics card. Files can be added while it runs.
2. **File to text:** drop it and it starts. A small notice offers "Change options". The row shows
   progress, then the first line of the text. A failure says why in plain words and offers "Try again".
3. **Record:** one button on every page. Afterwards a suggested name, then the full transcript with
   speakers.
4. **Find:** one search over names and full texts that jumps to the passage.
5. **Finish:** correct, name speakers, summarise, export, all from the opened recording.

---

## 0. Summary

| Question | Answer |
|---|---|
| **Order** | W0 and W1 first. After W1: W2, W5, W6 side by side. After W2: W3 and W4's interface. After W6: W9. W7's quality test, W4's server part and W8 can start at any time. |
| **Layout** | One list in a sidebar frame; a preview beside the list as a switch, off at first (§3.1, §3.2). |
| **Editor** | Keeps its structure. It is mirrored from Moliri: changes are made there and synced. |
| **Models** | Three packages: Speech, Text in images, Summaries. Parts and paths under "Details" (§3.6). |
| **Cloud** | Stays off. Services only with the user's own key or server. |
| **Every landing** | Leaves a complete app that could be released (§4). |
| **Not in this round** | Call detection, questions across recordings, dark mode. |

---

## 1. Current state

### 1.1 What works well and stays

- **Editor:** waveform, speakers, language, clips and corrections in one place. Yogurt's transcript is
  read-only.
- **Corrections survive** a new transcription, and transcripts can sit next to the recordings in shared
  folders (`internal/sidecar`).
- **Range:** video, images with OCR, connected folders, queue with pause, dictation, seven interface
  languages, everything local.

### 1.2 Bugs, each reproduced or traced in the code

1. **The sidebar runs into the content.** Its column is 240 px (`Bibliothek.svelte`, `.rahmen`: `15rem`),
   but four-digit counters push the entries to 284 px.
2. **The page is 262,000 px tall** with the big folder, so its scrollbar is useless. The list of files not
   yet transcribed (`.aufnahmen`) scrolls, but is not positioned: the absolutely placed `.sr` texts in
   its rows lie outside it and stretch the page. With the one line of CSS the page is 1,590 px tall.
3. **Big folders freeze the app.** Opening takes 3.6 s, switching section 3 s, "Select all" 9 s. With
   everything selected, switching section did not finish within 30 s. Every row is in the page.
4. **"Search transcripts" covers only the first 240 characters** of each transcript (`previewLen` in
   `internal/server/library.go`). Files not yet transcribed cannot be searched at all.
5. **WebP images are accepted, then fail** with Tesseract, with an error half English, half German
   (`internal/tesslib/tesslib_windows.go`: "Tesseract kennt dieses Bildformat nicht").
6. **Files beyond 5,000 are left out without a word.** `maxLinked` in `internal/media/folders.go` ends
   the walk at 5,000 files over all connected folders together. Found in the code while writing this
   plan.

### 1.3 Design and structure

- Three stacked blocks with three row designs; with a big folder, finished transcripts sit far below.
  Headers take up to half the window.
- 3 to 4 icon buttons on every row, several heavy black buttons per screen, and counters saying "4959 to
  do" for website images nobody wants to read.
- Recordings live in two places, Library and Live. Live recordings cannot be named there. "Editor" is a
  main menu entry although it is only an opened recording.
- Deleting is final. Export offers only TXT, VTT and HTML.

### 1.4 Models and defaults

- The settings list some 15 parts by technical name and file path (`internal/setup/info.go`). They can be
  downloaded but not removed.
- For images, people choose between four engines. "Automatic" takes the first usable one
  (`ocr.Registry.Get`), usually Tesseract, although PP-OCR reads cards and photos better.
- Dropped files first ask about speakers and languages (`dropMode: "ask"`). The OCR language starts as
  German, whatever the interface language.

### 1.5 What makes the list slow

- **The program** takes 5 to 6.6 s to list about 5,000 files on a busy computer, because `buildIndex`
  (`internal/server/api.go`) asks Windows about each file, one after the other. Asking for 16 at once
  brought it to 2 to 3 s.
- **The page** draws every row. Drawing only the rows in sight brought "Select all" from 9 s to about
  0.1 s.
- **Saving:** tags, names and trash go one file at a time through `POST /api/recording`, and
  `shelf.Update` rewrites `library.json` for each.

---

## 2. From Yogurt and the comments

- **Taken:** calm rows, selection bar, trash with "Undo", Ctrl+K, "heard as" spellings in the dictionary, a
  consent reminder when recording a call.
- **Not in this round:** call detection, questions across recordings, dark mode.
- **Never:** Yogurt's 13 px text and 28 px buttons. We keep 16 px and 44 px for older volunteers.
- **For the website:** say clearly that no installation is needed.

---

## 3. Design

### 3.1 Layout: "A One calm list", with a preview as a switch

Two prototypes were built in the real app, both from `bbd755b`:

- **"A One calm list"** is the base. A sidebar replaces the top bar; uploads, live recordings and folder
  files share one list grouped by day; actions sit in menus and a selection bar.
- **"B Three columns with preview"** is pleasant for reading through many recordings, but needs a wide
  window. Its preview becomes the switch of §3.2, and its faster listing goes into `api.go`. As the only
  view it is dropped, as is repairing the old page only, because that keeps the clutter.

Their last commits are kept as local tags in the owner's repository, which all workspaces on that
computer share. They are not on GitHub:

| Tag | Commit | Take from it |
|---|---|---|
| `ui-overhaul-a` | `6fb3dd6` | `frontend/src/lib/library/` (`Sidebar`, `Library`, `RowMenu`, `RowIcon`, `Notice`, `Dialogs`, `SearchDialog`, `Packages`, `store.svelte.js`, `intake.svelte.js`), `routes/recording/`, the made-up big library in `e2e/prototype/` |
| `ui-overhaul-b` | `7991d6d` | `frontend/src/lib/neu/Vorschau.svelte` (preview), `buildIndex` in `internal/server/api.go` |

**Keep both tags until W2, W3, W4 and W6 have landed.** Read a file with
`git show ui-overhaul-a:<path>`.

*Not real in them:* the model packages (state, sizes, download, removal) and summaries are mocked; trash
only sets `hidden`; names of live recordings without a file sit in the browser's `localStorage`; new texts
are English only and not marked for translation; no tests were run.

*Not tried:* recording with a microphone, the folder picker, undo from the trash, tagging many files,
"Change options" on a running file, narrow windows.

### 3.2 The list

- **Sidebar:** Record, Search, All, Live, folders (with "Connect folder"), tags, then jobs and downloads
  while they run, an available update, Trash and Settings. No counters except where something is running.
  "Editor" is no longer an entry.
- **Rows:** two lines, no permanent buttons. First line name and length (or progress), second line the
  first words, or what is missing or went wrong. Actions are in the right-click and "…" menu, and in a
  bar once something is selected. The "…" is visible, not only on hover (PRODUCT.md), and every action
  can be reached by keyboard.
- **A click** opens the recording full width in the editor; an image opens its page; a file without a
  transcript opens a page with a player and one button, "Transcribe".
- **Preview:** a button in the list header shows player, summary (from W7) and transcript beside the
  list. A click then selects; a double-click or "Open editor" opens the editor. Off at first; the app
  remembers the choice. On windows too narrow for it (start with the editor's breakpoint, 1,180 px) the
  preview hides and the sidebar keeps its folder names.
- **Filters:** All, To do, Images. "To do" counts recordings only; images in connected folders are read
  only on request and never counted as open.
- **Sorting** by date (the default, grouped by day), name or length; the latter two without day groups.
- **Must not get lost:** disconnecting a folder (in the folder's menu), sorting, pausing the queue by
  hand, what live recording holds back, file details, name and tags, the hint to connect the folder next
  to the EXE, and that the transcripts of a folder lie next to its files.

### 3.3 Trash

`hidden` in `library.json` becomes the trash, with the date it happened. What is hidden today appears
there.

- "Move to trash" works at once, with "Undo" in the notice; "Put back" is in the trash.
- "Delete forever" and "Empty trash" exist only for what lies in Transcribe's own data folder, and ask
  first. Files in connected folders are never deleted; the trash says so.
- The trash does not empty itself: human work is never lost without someone asking for it.

### 3.4 Speed

Measured with the made-up library of 5,000 files, on the owner's laptop. Targets:

| Step | Today | Target |
|---|--:|--:|
| Open the library, list visible | 3.6 s | under 0.5 s, from the last known list |
| Switch section | 3 s | under 0.3 s |
| Select all | 9 s | under 0.3 s |
| `GET /api/index`, busy computer | 5–6.6 s | under 3 s |
| Tag or trash all 5,000 | one by one | one request, under 2 s |

- The server lists in parallel **and** the page shows the last known list first. The browser's
  `localStorage` holds only a few MB, so the last list is better kept by the server.
- Many changes go in one request that saves `library.json` once (`shelf`: one update for many stems). The
  same for queueing and for undo.
- `maxLinked` stays as protection against connecting a whole drive, but goes up to what the list carries
  smoothly (measure with 20,000), and the folder says so when files are left out.

### 3.5 Live and search

- **One list, two stores.** Live recordings are notes in `<data>/live/`, some with a file in `audio/`.
  Name, tags and trash of a note without a file need a place on the server. Only the newest 200 notes
  reach the page (`keepNotes` in `internal/live/notes.go`); the list needs all of them, without a flood
  of them slowing it.
- **Requests from programs** (`calls.go`: texts read for Moliri and so on) are a log, not recordings.
  They move to Settings › Apps, beside "Saved requests". Dictations and speech sent by programs stay in
  the list under Live.
- **Search** runs on the server: names, tags, speaker names, the corrected full text of transcripts, the
  text of images and live notes. It ignores case and accents, and returns the passage with its time, so
  that a hit opens the recording at that point. Texts are read once and kept by file stamp
  (`internal/memo`).

### 3.6 Model packages

| Package | Parts (`internal/setup`) |
|---|---|
| **Speech** | `runtime`, `ffmpeg`, `parakeet`, `german`, `tinyasr` (a model per language when needed), `whisper-base` (only for languages TinyASR cannot tell apart), `whisper-turbo` (when needed), `ced`, `segmentation`, `campplus`, `silero` |
| **Text in images** | `ppocr`, `tesseract`; OCRia nano as an extra (W9) |
| **Summaries** | `llm` |

- Each package shows its state and size, with "Download" or "Remove". Parts, paths and choosing a model
  yourself sit under "Details".
- `runtime-cuda` and `nvidia` belong to the graphics card setting. `embed` serves only Moliri's field
  search and is listed under Apps. `runtime` is shared: removing one package leaves what another needs.
- "Remove" says what stops working, also for Moliri (`llm` answers its filter in plain words), and is
  refused while a job uses the part. A removed package does not download itself again without being
  asked; the flow that needs it offers the download.
- Free disk space is checked before a download. Downloads show in the sidebar, where jobs show.

### 3.7 Automatic choice for images

- PP-OCR for print and photos; Tesseract for Fraktur, Cyrillic and Greek. Japanese stays with PP-OCR.
- The requested language decides where it names the script (`frk`, `deu+frak2021`, `rus`, `ell` …). Where
  it does not, PP-OCR reads first; if its result looks like Fraktur (long s, low certainty), Tesseract
  reads the page again. Take the threshold from the test set (`cmd/ocrbench`); if it costs typed pages
  anything, leave the second reading out and offer "Read as Fraktur" on the image's page.
- The rule belongs to the default of `ocr.Registry`, so programs that name no engine get it too. An
  engine chosen in the settings still wins. `docs/ocr-api.md` says so.

### 3.8 Default settings

| Setting | Today | New | In |
|---|---|---|---|
| Dropped files | Ask first | Start at once, options in the notice | W2 |
| Images in connected folders | All listed as "to do" | Only on request | W2 |
| Preview beside the list | – | Off, remembered once switched on | W2 |
| Speakers, languages | Automatic | Stays | – |
| Reading images | First usable engine | §3.7 | W6 |
| OCR language | German | Follows the interface language | W6 |
| NVIDIA card | Processor until set up | Offered at first start, preselected | W6 |
| Summaries | – | On request | W7 |
| Remembering voices | – | Off until chosen for a person | W8 |
| OCRia nano 1.5 | – | Optional download, never chosen automatically | W9 |
| Anything in the cloud | Off | Stays off | – |

`dropMode: "ask"` is written out in existing `settings.json` files without anyone having chosen it, so the
new default needs its own way to reach people who already use the app. An engine or language someone did
choose stays.

### 3.9 Summaries

- The app already ships a local language model (Qwen 2.5 7B on llama.cpp, `internal/llm`), used only for
  Moliri's filter so far. Estimate for a one-hour recording: under a minute on an NVIDIA card, about ten
  minutes without.
- German quality is tested first, against a newer model such as Gemma 4. If another model wins, check it
  on Moliri's filter too, so that people do not keep two models of several GB.
- A summary is made on request, kept beside the transcript with the model and date, and marked as out of
  date once the text has changed. It never replaces the transcript.
- People can connect their own server instead (an address, a model and a key, as for the AI service).

### 3.10 Remembered voices

- The app already computes voice profiles to tell speakers apart (`pipeline/speakers.go`, CAM++), and
  throws them away. New: "Remember this voice" on a named speaker; later recordings then suggest the
  name, which a person confirms. A name is never set on its own.
- Voice profiles are sensitive personal data. They stay on this computer, are saved only on request, and
  can be deleted one by one or all at once.
- They live in a file of their own in the data folder. They must **not** get into `_machine.json`,
  `_annotations.json`, a sidecar in a shared folder, an export, a log or the API for programs.

### 3.11 OCRia

**Nano 1.5** runs on this computer: 55 MB (28 MB without the table model, which Transcribe leaves out), no
graphics card needed. Character errors / words found:

| Pages | OCRia nano 1.5 | PP-OCRv6 (used today) | Tesseract |
|---|--:|--:|--:|
| Typed cards (2) | 0.3 % / 98 % | 0.1 % / 98 % | 8 % / 80 % |
| Typescript (2) | 0.5 % / 98 % | 1.3 % / 96 % | 2.6 % / 96 % |
| Photographed (6) | 23 % / 100 % | 21 % / 97 % | 68 % / 25 % |
| Fraktur (3) | 22 % / 96 % | 25 % / 73 % | 3.8 % / 91 % |
| Handwriting (3) | 25 % / 49 % | 21 % / 43 % | 80 % / 2 % |

It took 2 to 5 s a page on a busy processor. The other columns come from
[`paddleocr-plan.md`](paddleocr-plan.md) §5. Its Fraktur errors come from one two-column page read in the
wrong order; the other two had 1.4 % and 0.9 %, better than Tesseract. It fails on Greek and Japanese.

- **Where:** an entry under Text in images › Details, not installed and never picked by "Automatic", with a
  note on what it reads well and what it cannot read.
- **Licence dialog:** "Download" first opens the terms in plain words with a link to the full licence: free
  for research, personal use, and organisations under $2 million in both yearly revenue and funding; not
  for use in software that competes with LlamaIndex. The download starts only after the user confirms that
  the terms allow their use. The app keeps the date and the licence version.
- **Files:** straight from LlamaIndex's page on Hugging Face, at a fixed version with checksums. Transcribe
  does not ship or host them.
- **Credit** and licence text go into the app's licence page and `NOTICE`, marked as not open source.
- **Only in Transcribe itself,** not for Moliri or other programs, and not part of the engine package: it
  lives under `internal/`, and `/api/ocr` and `/api/ocr/engines` do not offer it to programs.
- **Removable** without touching anything else, because the licence also excludes software that competes
  with LlamaIndex, whatever the user confirms.

**OCRia 1.7** appears to exist only as LlamaIndex's cloud service (LlamaParse); no downloadable model was
found. It becomes another choice under "AI service", with the user's own key and off by default.

- **Cost:** about $3.75 (2B) or $12.50 (4B) per 1,000 pages. The free monthly credits cover about 3,300 or
  1,000 pages.
- **Data:** files are kept for 48 hours. LlamaParse has an EU region
  (`https://api.cloud.eu.llamaindex.ai`) that stores and processes in the EU, with accounts and keys of its
  own. On 2026-12-26 its published interface and versions were the same as North America's, so 1.7 should
  run there; seeing it read there needs an account.
- **Quality on our pages is untested**, because that needs an account.

---

## 4. Rules for every workstream

- **It lands on its own** and leaves a complete app: no dead entries, nothing mocked, nothing half English.
- **Sizes:** text from 16 px, click targets from 44 px, nothing only on hover or only by shortcut. Colours,
  shapes and buttons as in `DESIGN.md`, which W1 brings up to date and later workstreams extend.
- **Texts** in all seven languages (`pnpm i18n:extract`, then fill the empty `msgstr`); messages of the Go
  side through `internal/msg`; what the EXE draws itself through `cmd/transcribe/texts.go`. When two
  workstreams meet in the `.po` files, take both sides and extract again.
- **Interface tests** (`e2e/tests/`) reach the pages through roles and names. W1 and W2 change most of
  them; each workstream updates the ones it touches, and adds cases for its flow.
- **The transcript editor** (`frontend/src/lib/moliri/`) is changed in Moliri and synced with
  `pnpm sync:moliri`. A change there must also make sense in Moliri, or be a slot the page fills.
- **The engine packages** import nothing from `internal/`. A change Moliri should get needs a new tag.
- **Handbook and README** follow what people see: README here, the handbook in `moliri.app`.
- **Landing:** tick the box, add a short landing note with the numbers measured.

---

## 5. Decisions

- Layout: A with B's preview as a switch.
- Larger additions: summaries, and recognising voices again.
- User flows, model handling, defaults and the OCRia models are part of the overhaul.
- OCRia nano 1.5 is offered now as an optional download that shows the licence terms.
- The editor keeps its structure.
- Set by this plan: the trash takes over what "Hide" did and never empties itself (§3.3); requests from
  programs move to Settings › Apps (§3.5); starting dropped files at once and the calmer "to do" land with
  the list in W2, the other defaults in W6 (§3.8).

---

## Workstreams

W0 and W1 first. W2, W5 and W6 after W1, side by side. W3 and W4's interface after W2, W9 after W6. W7's
quality test, W4's server part and W8 need nothing before them.

- [x] **W0:** Bug fixes in today's library. Bugs 1, 2 and 5 of §1.2 as small fixes for the current version: the sidebar column holds four-digit counters; the list of files not yet transcribed is positioned, so the page is as tall as what it shows; images Tesseract cannot open (WebP) are decoded and handed over in a format it reads, and an unreadable image gives a message of `internal/msg` in the interface language. A test for WebP. Bugs 3 and 6 are solved by W2, bug 4 by W4. Depends on nothing. **Landed 2026-12-25:** with a folder of 4,960 images the page is 1,454 px tall instead of 218,809 (English, 1440 px window); the column of sections grows from 15 to at most 22rem and shows names and counters in full in all seven languages; the Tesseract library gets what it cannot open as PNG (`ocr/tesseract.go`), checked with the real library; an unreadable image is `image.unreadable`, also in `/api/ocr`.
- [x] **W1:** Frame and rules. Builds on the prototype "A One calm list" and lands only its frame: the sidebar in place of the top bar (Record, Search, sections, folders, tags, jobs with pause, update, Settings), the one notice at the bottom with up to two actions, the page heights without the 60 px bar, a way back from every opened page. Today's library page stands in the frame and takes its section from the address, without its own column of sections; Search leads to its search field; Live and the image page stay as they are, and "Editor" is no longer an entry. The rest of the branch (list, search dialog, packages, `recording` page, demo data) does not land here; W2, W3, W4 and W6 take it from the tag (§3.1). One button hierarchy with at most one filled button per screen, sizes, narrow windows (the sidebar opens over the page), keyboard and screen reader. `DESIGN.md` gets the sidebar, rows, menus, selection bar and notice; `PRODUCT.md` the new structure. Depends on nothing; best after W0. **Landed 2026-12-25:** the frame is `frontend/src/lib/library/` (`Sidebar`, `Notice`, `ConnectFolder`, `store.svelte.js` with recordings, folders and jobs for sidebar and library, `frame.svelte.js`) in `routes/+layout.svelte`, which hands pages `--frame-left`, `--frame-top` and `--notice-bottom`. The sidebar is 248 px wide and opens over the page below 1148 px, in the editor below 1360 px, because the editor's own column stands beside its text (so also in the app's first window of 1280 px; W5 may win the room back). Moving between pages no longer loads them anew: settings stand after 26 ms and Live after 56 ms, against about 180 ms for a full load on the same computer with the test data; the editor therefore saves before it lets one leave. `GET /api/queue` also says which recording started by hand runs, so the sidebar needs no event stream of its own on every page. The sections "Uploaded" and "Live recordings" are gone, as are all counters and the memory of the last section across starts; "Hidden" stays at the foot of the sidebar until W2's trash. The interface tests cover the frame in `e2e/tests/start.spec.ts` (13 cases, among them at most one filled button on six pages).
- [x] **W2:** Library: one fast list. §3.2 to §3.4: one list grouped by day that draws only the rows in sight, right-click and "…" menus, selection bar, the page of a file without a transcript, filters, sorting, pausing, disconnecting a folder. Trash with undo, on the server (`internal/shelf`), taking over what is hidden today. The switchable preview (from tag `ui-overhaul-b`, `Vorschau.svelte`), with a place for the summary that stays away until W7. The flow from file to text: dropped files start at once, the notice offers "Change options" (also on a file already running), the row shows progress and then the first words, a failure says why in plain words with "Try again". Server: listing in parallel and the last known list first, one request for many changes, a higher `maxLinked` that says when files are left out. The made-up library of 5,000 files becomes a start option of `e2e/`, with the numbers of §3.4 measured on it. `Bibliothek.svelte` goes. Depends on W1. **Landed 2026-12-26:** the list is `frontend/src/lib/library/Library.svelte` with `Row`, `RowMenu`, `Actions` (menus and their dialogs, shared with the head of an opened recording), `Options`, `Preview` and `intake.svelte.js` (from file to text); the page of a file without a transcript came with W5. The trash is `internal/shelf` (`library.json` with the time, taken over from what was hidden), nothing goes from it on its own, and Transcribe deletes no file of a connected folder. The server lists folders in parallel, answers with the last known list and an ETag, and takes many changes in one request; `maxLinked` is 20,000, and a folder with more says so. "Ask first" for dropped files is to be chosen anew in the settings, because it had been the default. `cd e2e && node start.mjs --big [n]` starts with a made-up library, `pnpm measure` measures it. With 5,000 files (headless, on a laptop at work with other things): the library opens in 362 ms, a section changes in 66 ms, selecting all takes 44 ms, trashing all shows after 36 ms and is kept on the server after 215 ms; `GET /api/index` takes 1.4 s the first time after a start and 0.13 s after that; 37 rows are in the page. With 20,000 files: 788, 171, 96, 115 and 538 ms, the first list 9.7 s.
- [x] **W3:** Recording. Live recordings are entries of the one list with name, tags and trash kept on the server, also those without a file, and also those beyond the newest 200 (§3.5). Record in the sidebar starts and stops from every page; the running recording has its own page with microphone, system audio, language and own words as today. Afterwards a suggested name (date and first words) to accept or change, then the full transcription with speakers starts by itself when the sound was saved. A reminder to ask for consent when system audio is recorded, since that is how calls are recorded; it can be switched off. "Heard as" spellings for the own words ("My voice"). Requests from programs move to Settings › Apps. `Liste.svelte` goes; dictation, `docs/live-api.md` and the background mode keep working. Depends on W2. **Landed 2026-12-26:** `/api/index` merges the notes of `<data>/live/` into the list (`internal/live/entries.go`): one with a file belongs to its item, one without has the stem `live:<id>`, under which name, tags and trash are kept in `library.json`. The list gets the beginning of each text, the whole text is searched on the server (`/api/live/find`, until W4). Live in the sidebar is a section with filters (by hand, dictations, from apps); `/live` is the page of one recording, or of the one that is about to start. `recorder.svelte.js` with `Recorder.svelte` starts and stops from every page, reminds of consent (`liveNoConsent`) and asks for the name; the server queues the full transcription by itself with the defaults, without waiting for the name. "Heard as" (`liveHeard`) holds for live text, letter for letter, before the own words' likeness in sound; both now hold for a service's live text too. Requests (text recognition, language model, search by meaning) are listed under Settings › Apps › Saved requests; speech from programs stays under Live.
- [x] **W4:** Search over everything. Server part: `GET /api/search` over names, tags, speakers and full texts as in §3.5, with passage and time, under 0.3 s on 5,000 files and 200 long transcripts once warm; tests with corrections, accents and live notes. Interface: one dialog (Ctrl+K and the sidebar) with hits as passages; Enter opens the recording at that point, in the editor, the image page or the live recording, with the word marked. Files not yet transcribed are found by name. Trash is left out. Server part depends on nothing, interface on W2. **Landed 2026-12-26:** `internal/search` folds texts (case, accents, punctuation, also Japanese and Chinese without spaces) and cuts the passages, `internal/server/search.go` answers `GET /api/search`: first what is called so, then whose text has the words, then files without a text (15 places are kept for these), 50 at most, three passages each. The words are looked for one after the other, and apart from each other only where that finds nothing. A speaker's name leads to what they say first. The texts stay in memory and in `<data>/cache/search.json`. `SearchDialog.svelte` is the dialog; it keeps words and hits when it closes, so one goes from hit to hit. The place stands in the address (`&t=`, `&line=`, `&q=`). For the image page the search field of the mirrored `OcrEditor` can be set from outside (changed in Moliri). The library's own field stays as "Filter this list", over the same texts (`/api/search?list`), and `/api/live/find` is gone. Measured with 5,000 files and 200 transcripts of one hour (`BenchmarkSearch`, on a laptop with every core busy): 0.10 to 0.26 s once warm. `e2e/tests/suche.spec.ts` covers the flow.
- [x] **W5:** Transcript page. The header of an opened recording: back to the same place in the list, name, tags, date, what can be done with it. The editor opens the recording named in the address, saves before one leaves, and a recording without a transcript leads to its page. Export as SRT, Word (.docx) and Markdown beside TXT, VTT and HTML, with speakers and corrections, in the engine package `export` in pure Go (new engine tag), offered in the editor's export menu (changed in Moliri, then synced, so Moliri's server needs the new formats too or the menu shows what the store offers). Depends on W1. **Landed 2026-12-26:** editor, image page and the new page `/recording` of a file without a transcript share one head (`frontend/src/lib/library/OpenedHead.svelte`, `OpenedBack.svelte`): the way back to the same scroll position with the focus on the row one had opened, name, date, tags as links, and under "…" name and tags, file details, transcribing again, hiding. The address names the recording (`?stem=`), so the select in the head is gone. `export` has six formats (`docx`, `txt`, `md`, `srt`, `vtt`, `html`), the .docx written with the standard library only and opened with Word and LibreOffice; the menu shows what the store names in `formats`, so Moliri keeps its three until its transcribe service runs engine v0.10.0. `e2e/tests/aufnahme.spec.ts` covers the flow (ten cases). The room for the sidebar at 1280 px (W1) is not won back: the editor's own column still needs it.
- [x] **W6:** Models, defaults, first start. The three packages of §3.6 with real states, sizes, "Download", "Remove" and free disk space; "Details" with parts, paths and choosing a model. Downloads in the sidebar. The automatic choice for images of §3.7, measured on the OCR test set. The defaults of §3.8 marked W6, for new and existing installations. First start as one screen: what is downloaded and how large it is, the graphics card preselected with NVIDIA's two agreements named beside the button as today, files can be added meanwhile. Settings shortened: every entry people do not need goes under "Details" or away. Companion change in `moliri.app`: the website says clearly that no installation is needed. Depends on W1. **Landed 2026-12-26:** `internal/setup/packages.go` with `/api/packages` (list, first, download, cancel, remove; replaces `/api/setup`), in the interface `Packages`, `FirstStart` and `PackageOffer` in `frontend/src/lib/library/`. Sizes: speech 1.14 GB to download (1.72 GB on disk), text in images 104 MB, language model 4.7 GB, graphics card up to 911 MB. The third package is called "Language model" and answers Moliri's searches in plain words until W7 makes summaries of it. A new installation downloads nothing before the first start is answered; an existing one keeps what it has and is told of the graphics card once. A removed package stays away, and what needs it offers the download on the spot. Automatic reading (`ocr/automatic.go`, measured in `paddleocr-plan.md` §5.10): PP-OCR for print, typescript, handwriting and photographs, Tesseract for Fraktur, Cyrillic and Greek, Fraktur recognised by its long s; it is the engine's, so Moliri gets it with the next tag. Settings: six categories, what few need closed under "Details".
- [x] **W7:** Summaries. First the quality test (§3.9): Qwen 2.5 7B against at least one newer model on German recordings of different kinds and lengths, on the processor and an NVIDIA card, with time, memory and download size; a short report in `docs/` with the summaries side by side, for the owner to choose the model. Then: "Summarise" in the editor and the preview, progress and cancel as a job, recordings longer than the model's context, the summary kept in `results/<stem>/` and in the export, marked when the text has changed since; the user's own server as an alternative. The place in the editor is a slot made in Moliri. Test depends on nothing, interface on W2 and W6. **Landed 2026-12-26:** test in [summary-models.md](../summary-models.md): of four models the owner chose Gemma 4 E4B (5.2 GB, 3.1 GB on the graphics card; 12 of 12 points of a meeting against 6 with Qwen 2.5 7B; the filter 13 of 18 questions against 14), which takes the place of Qwen 2.5 for the filter too and removes it once downloaded. A 53-minute talk takes 37 s on an RTX A3000 and about 20 minutes on a laptop's processor, several times that when other programs take the processor up. How it works: [summaries.md](../summaries.md) (`internal/summary`, `/api/summary`, `frontend/src/lib/summary/`); long recordings are read in parts, kept in `_summary.json`, not in the sidecar. Found on the way: one in forty questions to the language model was lost on a connection the server was closing; Moliri's filter had that too. The slot in the editor is the prop `intro` of Moliri's `TranscriptEditor`. Moliri gets the summary in the export with the next engine tag.
- [x] **W8:** Remembered voices. §3.10: "Remember this voice" on a named speaker, computed from their passages in the recording; later transcriptions compare and suggest the name, to accept or decline; a list in the settings to delete one or all. When to suggest is measured on recordings with known speakers, and rather no suggestion than a wrong one. The engine hands out profiles only when asked, as an option, so nothing changes for Moliri's server. A test that no profile reaches a sidecar, an export or the API. The entry in the speaker menu is made in Moliri. Depends on nothing. *Landed 2026-12-25: `internal/voices`, `pipeline.Runner.Profiles`, [`docs/voices.md`](../voices.md). Measured with ten remembered people on 138 known speakers: suggested in 100 % (meetings, headset), 85 % (table microphone), 89 % (audiobooks) and 74 % (telephone sound) of the cases, no wrong name in 118,000 comparisons; another microphone than the remembered one costs suggestions (about 6 of 10 left). In Moliri only slots in the speaker dialog and list; the texts are Transcribe's.*
- [x] **W9:** OCRia. Nano 1.5 as in §3.11: first check its files, licence text and version on Hugging Face (LlamaIndex's own tool runs it on ONNX Runtime, so `ort` should carry it); then the engine under `internal/`, reading for Transcribe's own pages only, the entry under Text in images › Details, the licence dialog with date and version kept, download at a fixed version with checksums, "Remove", licence page and `NOTICE`. Check that its numbers match §3.11 with `cmd/ocrbench`. OCRia 1.7 as a service under "AI service" with the user's own key, off by default, saying before the first use what it costs and that files are kept for 48 hours; check the EU region first. Depends on W6 for the place in the settings. **Landed 2026-12-26:** `internal/ocria` reads with release 1.5.2 on ONNX Runtime (`ort`), its steps ported from LlamaIndex's LiteParse (Apache 2.0); files and licence (its text of 2026-12-10, it has no version number) are pinned in `files.go`. The model for tables is left out: 28 MB instead of 55, and the numbers hold without it. Measured with `cmd/ocrbench -engines ocria` on the processor with 4 threads (character errors / words found / s a page): typed cards 0.1 % / 99 % / 1.7, typescript 0.4 % / 98 % / 3.3, photographed 25 % / 99 % / 2.9, Fraktur 22 % / 96 % / 4.5 (1.7 % and 0.8 % without the two-column page), handwriting 24 % / 48 % / 3.9; Greek 23 % / 16 % and Japanese 98 % / 13 %, so it cannot read those. The app's own pages have a registry of their own (`/api/image/engines`, `/api/image/read`), programs get neither the engine nor a job with it. Licence dialog `PackageTerms.svelte`, agreement in `settings.json` under `terms`. OCRia 1.7 is the provider `llamaparse` (`internal/ocrapi/llamaparse.go`) with both sizes, the EU region preselected, and a dialog before the first use (`ParseTerms.svelte`); tested against a stand-in, not with an account.

---

## 6. Effort (rough)

Agent work, without the owner's reviews.

| Package | Effort | Repositories |
|---|---|---|
| W0 | about 20 minutes | transcribe-go |
| W1 to W6 | about 5 to 7 hours in total | transcribe-go, Moliri (W5), `moliri.app` (W6) |
| W7, W8, W9 | about 1 to 2 hours each | transcribe-go, Moliri (W7, W8) |

---

## 7. Risks

- **W2 is large.** If it grows too big to review, its server part (parallel listing, many changes in one
  request, trash) lands first; today's page can use it.
- **Between W2 and W3** live recordings are listed in two places. The list shows those with a saved file,
  as the library does today; Live keeps its own list until W3.
- **Files in shared folders:** other people's older versions read the same sidecars. New fields (summary)
  must be optional there and survive a save by an older version, or stay out of the sidecar.
- **Undo and running jobs:** changing the options of a running file stops and restarts it; a file moved
  to the trash while it is transcribed needs a defined end.
- **Automatic Fraktur:** §3.7's second reading may misjudge. The test set has only three Fraktur pages.
- **German summaries** may not be good enough with a model that fits. Then W7 stops after its report.
- **Wrong voice suggestions** cost trust; telephone and room sound differ. W8 suggests only when sure.
- **OCRia's licence** (§3.11): nano must stay removable without touching anything else.

---

## 8. Open questions

None. One thing comes back to the owner on the way: the model for summaries after W7's test. What W9 found
about OCRia 1.7's EU region is in §3.11.
