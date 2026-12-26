# Summaries of recordings

“Summarise” above a transcript (in the editor and in the preview beside the list) has a language
model write a summary: a short overview, the main points and, where there are any, decisions and
next steps. It is made only on request, is an addition and never replaces the transcript. Which
model writes it and why is in [summary-models.md](summary-models.md).

## Who writes it

- **The language model on this computer** (package “Language model” in Settings › Models, the one
  that also answers Moliri's filter, [filter-api.md](filter-api.md)). Nothing leaves the computer.
- **A server of one's own** (Settings › Models › Summaries): any server with the OpenAI-compatible
  interface (`POST <address>/chat/completions`), such as Ollama, LM Studio or llama.cpp, with address,
  model and, if it wants one, a key. The text of the recording then goes there. The key stays in the
  settings of this computer (`summaryApi` in `settings.json`), like those of the other services.

Ollama cuts a question that is longer than the model's context (`num_ctx`) without a word. The app
compares how much the server says it has read with what it sent, and asks in smaller parts then.

## How it is made (`internal/summary`)

The model reads the transcript as it stands with its corrections and names, speaker by speaker, and
writes in the language of the recording. Up to about 11,000 tokens (some 7,000 German words, three
quarters of an hour) it reads in one go. A longer recording is cut between two speakers into parts of
about the same length; the model takes notes on each and writes the summary from the notes.

Summaries are made one after the other, beside the queue of transcriptions, and wait while a live
recording runs. The sidebar shows the one at work; it can be cancelled. Those that wait are lost when
the app ends.

## Where it is kept

`results/<stem>/_summary.json`:

```jsonc
{
  "overview": "…",
  "points": ["…"],
  "agreed": ["…"],          // decisions and next steps; missing if there are none
  "model": "…",             // what wrote it
  "made": 1798272000,       // Unix seconds
  "language": "de",
  "of": "…"                 // fingerprint of the text and the names it was made from
}
```

As soon as the text or a name no longer matches the fingerprint, the page says that the summary is
out of date and offers a new one; nothing is rewritten by itself. A removed summary stays as
`_summary.removed.json` for “Undo”. The export brings the summary before the transcript, with what
wrote it and when, in every format but the subtitles. It stays out of the sidecar
([sidecar.md](sidecar.md)) and out of `_final.json`.

## For the app's own pages

`GET /api/summary?stem=…` says what there is, how far one being made has got and what would write
one now; `POST /api/summary/{make,cancel,remove,restore}?stem=…` acts and answers with the same.
`POST /api/summary/try` asks the server in the settings a short question. They answer the app's own
pages only.
