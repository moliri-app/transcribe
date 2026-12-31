# CLAUDE.md

## After landing

As soon as a piece of work has landed on main, update the main checkout at `C:\GIT\anderes\transcribe-go` to the current main and rebuild `transcribe.exe` there with `.\build.ps1`, so the owner can try every finished step right away. If the app is running, the EXE cannot be overwritten: then tell the owner instead.

## Looking at the app: `node e2e/look.mjs`

To look at the app, use `node e2e/look.mjs [path] [--dev] [--click "<name>"]`, never a start script of
your own (`openApp()` from the same file for longer ones); roles and names are in `e2e/README.md`.

## Plans: `docs/plan/<topic>-plan.md`

A plan for work across several packages goes into `docs/plan/` as `<topic>-plan.md`, directly there,
not in a subfolder: Obeya reads the `*.md` directly in `docs/plan/` and shows a plan with a
`## Goal` paragraph and a `## Workstreams` checklist (`- [ ] **W1:** Title. Details`) as a project.
A workstream that lands ticks its box and adds a short landing note to its line. API descriptions
and other notes stay in `docs/`. Current plans: [OCR with PaddleOCR](docs/plan/paddleocr-plan.md),
[interface overhaul](docs/plan/ui-overhaul-plan.md).

## The engine is a module of its own

The top-level packages (`pipeline`, `annotate`, `export`, `model`, `models`, `sherpa`, `tinyasr`, `audio`,
`ocr`, `ort`, `embed`, `jobs`, `stream`, `fileutil`, `proc`) are the engine that Moliri's
`server/transcribe` imports at a tagged version. They must not import anything from `internal/` and
must build with `CGO_ENABLED=0` for Linux (`TestEngineStandsOnItsOwn` in `pipeline` checks both).
What only the desktop app has (settings, GPU download, window, microphone) reaches the engine as an
option or interface (`pipeline.Runner.Runtime`, `Voice`), wired up in `internal/runner`. A change
to the engine that Moliri should get needs a new tag; Moliri then raises its version in
`server/transcribe/go.mod` and runs `go mod vendor`.

## Interface texts: English in the code, translations in the catalogues

The frontend speaks Moliri's languages (en, de, es, fr, ja, uk, el) with wuchale, set up as in
Moliri (`frontend/wuchale.config.js`). Interface texts are written in **English** in the code;
text nodes and text attributes (`title`, `aria-label`, `placeholder`, `label` …) are picked up on
their own, every string in script or inside `{…}` only with `/* @wc-include */` in front of it, and
counts with `plural(n, ['# file', '# files'])` (`$lib/i18n/plural.js`; wuchale rewrites its own
`src/locales/plural.js`). In plain `.js` modules only texts inside functions are translated. Dates
and numbers are formatted with `getLocale()` from `$lib/moliri/i18n/locale.js`, never a hard-wired
`'de-DE'`. A new or changed text needs its translation in every `frontend/src/locales/<locale>.po`
(run `pnpm i18n:extract` in `frontend/`, then fill the empty `msgstr`); a missing one shows English.
The mirrored Moliri components get their translations from Moliri through `pnpm sync:moliri`. The
language is chosen in the settings (System › Language) and otherwise follows the browser's, i.e.
Windows', language.

Texts the Go side makes for the interface (error messages, what a call on the Live page is doing,
its facts) are messages of `internal/msg`: a stable key with arguments, sent beside the German text
that programs calling the API (Moliri, curl) keep getting (`msg`, `errorMsg`, `partialMsg` …). The
frontend turns the key into text in `frontend/src/lib/meldungen.js` (names of components, steps of a
job and dictation shortcuts too); a new message needs its entry there, which
`TestFrontendKnowsEveryMessage` in `internal/msg` checks. Engine packages cannot import
`internal/msg`: they return errors of their own (`pipeline.ErrEmpty`, `*pipeline.ShortError`) that
`internal/` turns into messages.

## What the EXE draws itself

The tray menu, Windows notifications, the dictation window and message boxes are drawn by Go, not
by the pages. Their texts are written in English as `tx("…")` in `cmd/transcribe` and translated in
the catalogue in `cmd/transcribe/texts.go`; a new or changed text needs its line there for every
language (`TestEveryTextTranslated` checks). The language is the one the pages last reported with
their heartbeat (`/api/ping?lang=`, kept as `uiLocale` in the settings), else Windows' display
language, else English.

When a dictation fails, the window shows the reason, an `internal/msg` message of the recording
(`internal/live`) or of a speech recognition service (`internal/sttapi`). The EXE cannot run
`meldungen.js`, so those messages have their texts in `cmd/transcribe/messages.go`, copied from the
frontend: `TestMessagesAgreeWithTheFrontend` compares them with `meldungen.js` and the `.po`
catalogues, and `TestDictationErrorsTranslated` fails for a new message in those two packages that
has no texts there. A changed frontend text or translation therefore needs the same change in
`messages.go`.
