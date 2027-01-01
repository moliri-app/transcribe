# Models for live transcription: evaluation (October 2026)

## What Live used before

Since December 2026 Live runs on TinyASR in every language it knows: last section. What follows is how it
came there, each section as it was written. Whole recordings in the languages Parakeet does not write well are
TinyASR's too (last section).

`pipeline/live.go`: Silero VAD cuts the arriving audio into utterances (at most 15 s). The
open utterance is decoded again from its start every 0.4 s of new audio for the preview, and once
more when it ends for the final text. Both use an offline (non-streaming) model on 4 CPU threads:

- language `de`: NVIDIA FastConformer hybrid large, German (`stt_de_fastconformer_hybrid_large_pc`, int8)
- `auto` or any other language: NVIDIA Parakeet TDT 0.6B v3 (25 European languages, int8)

Both decode greedily; Parakeet with modified beam search once the user has own words (last section).

Whisper is already in the app, but not in Live: turbo transcribes files in languages other than
German and re-recognises marked passages; base identifies the language.

## Measurement

`sherpa/livebench_test.go` (opt-in, see its header). Machine: Intel i9-11950H, CPU only,
4 threads, sherpa-onnx 1.13.8, int8 models, greedy search. WER is case- and punctuation-insensitive;
numbers written as words count as errors against digits in the reference.

- **Conversation**: a 2:47 min German podcast excerpt (two speakers, spontaneous speech, fillers,
  English phrases), recorded once clean and once through a headset, with a hand-made reference
  (484 words). Cut by Silero with the Live settings, every utterance decoded as Live does.
- **Read speech**: the first 65 utterances of FLEURS de_de dev (1353 words).

RTF is compute time per second of audio for the final text. Preview load is the compute time per
second of audio that the 0.4 s re-decoding costs while someone speaks (above 1 the preview falls
behind and refreshes less often); max lag is the longest single decode, i.e. how far the preview
trails at the end of a long utterance. Streaming models have no re-decoding: their load is their RTF.

| Model | Kind | WER conversation (clean / headset) | WER read | RTF | Preview load | Max lag |
| --- | --- | --- | --- | --- | --- | --- |
| German FastConformer (today, `de`) | offline | 22.9 % / 25.6 % | 6.7 % | 0.06 | 0.97 | 1.7 s |
| Parakeet TDT 0.6B v3 (today, `auto`) | offline | 8.9 % / 11.4 % | 7.2 % | 0.19 | 3.5 | 3.5 s |
| Whisper base | offline | 25.8 % / 32.9 % | 21.9 % | 0.42 | 10.9 | 9.8 s |
| Whisper large-v3 turbo | offline | 8.3 % / 10.1 % | 5.1 % | 1.26 | 32 | 24 s |
| Canary 180M flash (en/de/es/fr) | offline | 20.5 % / 28.9 % | 6.4 % | 0.39 | 5.7 | 6.6 s |
| Nemotron 3.5 ASR streaming 0.6B, 560 ms | streaming | 17.4 % / 21.1 % | 9.1 % | 0.51 | 0.51 | 0.7 s |
| Nemotron 3.5 ASR streaming 0.6B, 160 ms | streaming | 18.0 % / 21.1 % | 10.8 % | 1.57 | 1.57 | 2.7 s |
| Kroko streaming Zipformer, German (2025-08-06) | streaming | 9.3 % / 10.7 % | 6.1 % | 0.08 | 0.08 | 0.2 s |
| Kroko for the preview, Parakeet v3 for the final text (Live `de` now) | streaming + offline | 8.9 % / 11.4 % | 7.2 % | 0.08 + 0.19 | 0.08 | 0.2 s |

The last line is Parakeet's text with Kroko's preview, measured again with `BENCH_VAD=1` and
`BENCH_REF` (the reference, for the WER) on `clean.wav` and `headset.wav` of `data/bench/live`:
the same numbers as each model alone above (the read speech was not measured again).

For comparison, an existing Whisper transcript of the same conversation (`whisper.txt` next to the
recording, origin not recorded) has 7.4 % WER.

## Findings

- The German FastConformer that Live uses for `de` is good on read speech but makes almost three
  times the errors of Parakeet on spontaneous speech: it spells numbers out, drops "CCC" to "C",
  mangles names and English phrases.
- Whisper turbo is the most accurate, but on this CPU it needs about 13 s for a 10 s utterance:
  it cannot keep up live, not even for the final text. Whisper base is far behind. Whisper also
  hallucinates on silence and music (see the filters in `pipeline/engine.go`).
- Kroko (German only, 54 MB) matches Parakeet and Whisper turbo on the conversation, at a tenth of
  Parakeet's compute, and as a true streaming model it has no re-decoding: its longest single
  decode takes a fifth of a second. (That is compute, not how far the text trails: the model
  decodes in chunks, and a word shows about 0.9 s after it began; last section.) Licence CC BY-SA
  (Banafo names no version): attribution in NOTICE; share-alike concerns changed models, the
  unchanged model is downloaded at runtime like the others.
- Nemotron 3.5 streaming covers 40 languages with language detection, but makes about twice the
  errors of Parakeet on the conversation.

Limits: one conversation (two speakers, Hochdeutsch), no dialect, CPU only. FLEURS may have been
part of some models' training data.

Using a streaming model needs the sherpa-onnx online recognizer in `sherpa` (the test
holds a working binding for 1.13.8) and a streaming variant of `liveStream`.

## Second pass after a recording (October 2026)

Once a recording has ended, its whole audio can be recognised again, without having to keep up.
Measured with `TestLiveBench` (both excerpts together, WER clean / headset), against the live
stream as it is now:

| | `de` | `auto` |
| --- | --- | --- |
| Live (German FastConformer for `de`, Parakeet for `auto`) | 19.5 % / 20.5 % | 4.9 % / 5.5 % |
| The full pipeline without speakers (Parakeet on VAD pieces, German check, Whisper turbo for the gaps) | 7.9 % / 11.1 % | 7.9 % / 11.1 % |
| The live stream again with Parakeet | 4.9 % / 5.5 % | 5.2 % (both together) |

The live stream decodes every utterance with the seconds before it, raises quiet input and ends
lines after whole sentences; the text step of the full pipeline does none of that and is now
worse than Live with Parakeet. Running the live stream again with Parakeet gains nothing for
`auto` (that is what Live does already; more context or a longer hold changed it by a few tenths),
but cuts the errors of `de` to a quarter. So only notes in `de` get a second pass
(`pipeline/refine.go`): the live stream with Parakeet over the whole recording, about half
a second of computing per second of audio on this CPU (on a busy machine). The full pipeline's
text step has since learnt from the live stream (next section).

## The full pipeline's text step decodes as Live does (October 2026)

`Engine.Transcribe` (`pipeline/engine.go`) no longer decodes Silero pieces of at most
15 s without context: it runs the whole recording through the live stream with Parakeet
(`decodeStream`, `liveTune`: context, gain, seamless cuts, held sentences), splits its lines at
the speaker turns afterwards and keeps the German check (`deFallback`) and Whisper turbo for the
gaps (`fillGaps`). Measured with `TestFileBench` (`pipeline/file_bench_test.go`) on the
excerpts of `TestLiveBench`, both together, WER clean / headset, with the speakers the full
pipeline finds (DiarizeAHC2, number found), the computing time of the text step per second of
audio (on a busy machine):

| | Before | Now | Computing now |
| --- | --- | --- | --- |
| Live stream with Parakeet (for comparison) | 4.9 % / 5.5 % | 4.9 % / 5.5 % | 0.4 s |
| File, without speakers (one speaker) | 7.2 % / 11.2 % | 4.9 % / 5.5 % | 0.4 s |
| File with speaker cuts | 6.6 % / 11.0 % | 4.9 % / 5.5 % | 0.4 s |
| File with speaker cuts and Whisper turbo for the gaps (the full pipeline) | 6.6 % / 10.2 % | 4.7 % / 5.5 % | 0.5 s |

- Ending the stream's line at each speaker turn (a flush, as at the end of a recording) made it
  worse (5.3 % / 6.7 %): the cut falls in speech now and then, and the VAD starts afresh. The
  stream runs through, and its lines are split at the turns by the start of their words.
- A line starts with its first word, not where its utterance began: Whisper's words for speech
  the stream skipped (a repetition) were otherwise sorted after the line that follows them.
- The German check changed nothing measurable here; Whisper turbo for the gaps brings back a few
  words on clean audio.
- The text step takes about one and a half times as long as before (0.5 instead of 0.3 s per
  second of audio): every line is decoded with the 4 s before it, a line that stops
  mid-sentence once more.


## The user's own words: hotwords (October 2026)

„Meine Stimme“ in the settings keeps a list of the user's own words (names, terms) that live
transcription should write as they are written (`pipeline/voice.go`). sherpa-onnx can
favour words while decoding (hotwords, with modified beam search instead of greedy search). Both
NeMo transducers accept them; what they need is a vocabulary to split a hotword into the model's
tokens, which the model folders do not have (no `bpe.vocab`). It is made from `tokens.txt` when the
recognizer is created: `modeling_unit` `bpe` splits a word into the pieces of highest total score,
and a piece scores as a Zipf distribution gives it by its rank in `tokens.txt` (`-ln rank`); with
the id as score instead, the German model split „Moliri“ into single letters and got worse.

`TestHotwords` (`sherpa/hotwords_test.go`) on six sentences synthesised with Windows'
voices (German Hedda, English Zira) with „Moliri“, „Obeya“ and „sherpa-onnx“:

- Greedy, Parakeet wrote „Moliri“ right but „Ubaya“, „Obaier“ for „Obeya“ and „Chopperons“,
  „Sherpa On X“ for „sherpa onnx“; with the hotwords at sherpa-onnx's default score 1.5 it wrote
  „Obeya“ in both German sentences. The German model needed a score of 4 for „Obeya“.
- Modified beam search with the hotwords took about 20 % (Parakeet) and 60 to 80 % (German) more
  time per decoding.

`TestLiveBench` with ten hotwords that are never said (TRANSCRIBE_LIVE_HOTWORDS, WER clean / headset,
`now`):

| | `de` live (German model) | `auto` live (Parakeet) |
| --- | --- | --- |
| Greedy (before) | 19.5 % / 20.5 % | 4.9 % / 5.5 % |
| Modified beam search, no hotword said | 22.5 % / 22.6 % | 4.2 % / 6.2 % |
| Hotwords, score 1 | 21.3 % / 21.3 % | 4.1 % / 6.1 % |
| Hotwords, score 1.5 (Parakeet only) | | 4.1 % / 6.2 % |
| Hotwords, score 2.5 | 24.9 % / 27.3 % | 4.5 % / 7.3 % |
| Hotwords, score 4 | 42.3 % / 45.6 % | 6.0 % / 10.5 % |

With 2.5 one word of the podcast came out as a hotword („Svelte“), with 4 a dozen („Juri“,
„Silero“); with 1 and 1.5 none. So only Parakeet decodes with the hotwords, at 1.5: as good as
greedy on the podcast. The German model stays greedy; beam search alone made it worse, and its live
text is replaced by Parakeet's after a German recording anyway (second pass, which favours the
words too). What a model writes a little off is put right afterwards when it sounds nearly the
same (`fixWords`: „Molly Ri“, „Mollire“ → „Moliri“, „Obeia“ → „Obeya“, „sherpa on X“ →
„sherpa-onnx“), cautiously: one sound in five may differ, words of fewer than five sounds only get
their spelling.

A recording transcribed in full follows the same words since December 2026, so that a name right in the
live text is not wrong again in the transcript: Parakeet favours them (`Engine.Words`), and
`Voice.WriteSegment` puts right what any recogniser wrote, Parakeet, the German model, Whisper or a
service, also in a passage recognised again in another language. Spoken punctuation stays out of it.
`TestFileBench` with ten hotwords (`file+speakers+fill`; two of them, „Juri“ and „Silero“, are the ones
higher scores made up), WER clean / headset: 4.7 % / 5.5 % without, 4.5 % / 6.4 % with them, much as
live, and none of the ten in the text.


## German live: Kroko for the preview, Parakeet for the final text (October to December 2026)

Replaced by TinyASR (last section); the code and the model are gone.

With the language set to German, Live no longer uses the German FastConformer
(`pipeline/livekroko.go`): Kroko's streaming Zipformer hears the speech as it comes, and
its running result is the preview; Parakeet's live stream (`liveStream`, as for any other
language, without its preview) runs beside it on the same audio in a goroutine of its own and gives
the final text, which replaces Kroko's words of that utterance. Its doubtful utterances (a cough, a
word or two it is unsure of, what sounds English) are checked with Kroko, as the German model
checked them before. Without Parakeet (not downloaded, or it fails to load), each stretch of speech
Kroko heard is a final of its own. Both models are downloaded on demand; Kroko is 54 MB.

`TestLiveBench` (`pipeline/live_bench_test.go`, both excerpts together, WER clean /
headset, on a machine kept busy by other programs):

| | WER | Lines (ending a sentence) | Computing per second of audio |
| --- | --- | --- | --- |
| Before: the German FastConformer live | 19.5 % / 20.5 % | | |
| Kroko for the preview, Parakeet's live stream for the finals (now) | 4.9 % / 5.5 % | 42 (29) / 40 (25) | 0.6 s (both models) |
| Kroko alone (without Parakeet) | 10.0 % / 10.9 % | 29 (1) / 27 (3) | 0.2 s |
| The second pass after the recording (before) | 4.9 % / 5.5 % | | 0.45 s |

- The finals have the same words as the second pass, which ran Parakeet's live stream over the
  whole recording once it had ended: German notes no longer get it, and since every language now
  gets Parakeet's finals live, no note does. The second pass and its code have since been removed.
- The preview shows a word about 0.9 s after it began (90 % within 1.4 s), however long the
  utterance: the model decodes in chunks, and that is how long one takes to come. The 0.2 s in the
  table above is the longest compute of one decode, not this delay. The German FastConformer took
  0.4 s plus its decode (up to 1.7 s at the end of a long utterance), Parakeet up to 3.5 s.
- A first version cut the utterances itself, where the VAD ended speech and after Kroko's
  sentences, and gave each to Parakeet. Kroko trails the speech, so at the VAD's end it has not given
  its last words yet and cannot tell whether a sentence ended; its lines broke mid-sentence (6 of
  38 ended a sentence) and it reached 4.9 % / 6.1 % only once Parakeet heard a second after each cut
  (before: 6.2 % / 10.1 %, words at a cut came twice). Kroko's own endpoint ended utterances where
  the audio after them was not there yet; it is not used.
- The final text of a sentence comes a few seconds after it ended: the VAD's half second, up to a
  second's wait whether the speaker goes on, and Parakeet's decoding of the sentence with the 4 s
  before it (2 to 4 s on this busy machine). The preview shows Kroko's words meanwhile.
- Handing Parakeet's stream what had piled up at once (up to 2 s) when it fell behind made the
  headset recording worse (7.3 % instead of 5.5 %); it gets the audio in the recording's pieces.
- On this machine, kept at full load by other programs, a call of the stream (Kroko's decoding of
  100 ms) took a few seconds now and then, with Parakeet beside it and with Kroko alone; with the
  machine idle that was not measured.


## TinyASR: evaluation (December 2026)

[TinyASR](https://github.com/dkaraush/tinyasr) (Telegram; measured at commit `c2e03f2` of 29 December
2026) is a Rust library with its own int4 Zipformer models: 37 packs of 30 to 40 MB for 75 languages,
each a true streaming pass for the preview and a second pass over each sentence for the final text, with
Silero VAD, an end-of-sentence head, word times, punctuation and the user's own words built in. It
does not run on sherpa-onnx or ONNX Runtime. `cargo rustc --release --features c-api --crate-type cdylib`
gives a DLL (or `.so`) of 1.6 MB that Go loads through purego without cgo; the test holds a binding.
The packs and codes are listed at <https://tinyasr.org/languages> (a community page, not Telegram's) and
in the model card.

**Result:** Live runs on it in all languages, German too: nearly as good, at well under half the computing (next
section). Whole recordings stay with Parakeet where it knows the language, and TinyASR helps it with doubtful
words and the language; the other languages are TinyASR's (last two sections). For Moliri's browser engine it is worth having instead of Whisper.

### In the app

`TestTinyASR` (`pipeline/tinyasr_windows_test.go`), Intel i9-11950H, kept at full load by other
programs throughout: the errors do not depend on that, times do, so processor time is given too.
"Live now" is Kroko with Parakeet for German, Parakeet alone for the others. The German conversation
is that of `TestLiveBench` (921 words):

| German conversation | WER clean / headset | Processor time per second of audio | A word shows after |
| --- | --- | --- | --- |
| Live now | 4.9 % / 5.6 % | 1.6 s / 1.4 s | 0.9 s |
| TinyASR live | 5.2 % / 6.2 % | 0.5 s | 0.7 s |
| TinyASR live, greedy (`beam` 1) | 6.1 % / 8.6 % | 0.5 s | 0.6 s |
| TinyASR, whole recording (`tinyasr_file_*`) | 5.6 % / 6.9 % | 0.1 s | |

Read speech, the first 20 sentences of FLEURS dev that were downloaded per language (370 to 470 words;
Japanese per character), so differences of a few points say little:

| | Live now | TinyASR | |
| --- | --- | --- | --- |
| German | 5.4 % | 5.4 % | |
| Spanish | 5.1 % | 5.9 % | |
| French | 12.6 % | 10.1 % | |
| Ukrainian | 7.8 % | 5.9 % | |
| English | 15.9 % | 8.1 % | part of the gap is spelling: Parakeet writes numbers as words |
| Greek | 36.2 % | 7.9 % | Parakeet's vocabulary has no final ς; without counting it 25.4 % |
| Japanese | 103 % | 7.8 % | Parakeet does not know Japanese and writes invented Latin words |

- German: no gain in accuracy (the difference is three to five words), a word 0.2 s earlier and a third of
  the processor time. By itself that was no reason for a second runtime; saving computing time was
  the owner's.
- Other languages: Live has no streaming preview for them. Parakeet decodes the utterance again and
  again, 3.7 s of computing per second of audio here (English), so the preview falls behind; TinyASR
  shows a word after 0.5 to 0.6 s. The language picker also offers languages Parakeet does not
  know (Japanese, Chinese, Korean, Arabic, Turkish …), whose live text is unusable today.
- After the last sentence the Japanese model often adds „はい。“ in the silence (counted as errors above).

### In the browser (Moliri)

Moliri's in-browser engine is Whisper base through transformers.js, which recognises after the
recording. Both in Chromium, one thread (Moliri's pages are not cross-origin isolated, so WebAssembly
has no threads), the first 12 sentences per language, 107 to 155 s; TinyASR's published
`tinyasr-relaxed.wasm` with the library's default search (`beam` 4) and, in brackets, greedy as its own
page runs it (the conversation and the times are greedy; the default search was run in Node):

| | Whisper base, processor | TinyASR |
| --- | --- | --- |
| German, error rate | 15.9 % (WebGPU 16.3 %) | 5.3 % (6.1 %) |
| English | 8.3 % | 8.8 % (10.5 %) |
| Japanese | 31.1 % | 9.7 % (9.5 %) |
| German conversation clean / headset | 21.1 % / 27.7 % | 6.8 % / 7.6 % |
| Text after the end of a sentence of 9 to 13 s | 7 to 12 s (WebGPU 2.9 s) | 0.7 to 2 s, and live text before |
| Download | 80 MB (WebGPU 150 to 210 MB) | 32 to 39 MB per pack, 0.9 MB program, 2 MB VAD |

- Early on two runs of TinyASR crashed the browser tab; none of the later ones did. Not explained.

- **Long speech without a break is a limit in WebAssembly.** The live session puts off its second pass when
  the machine is slow, and then has it all to do at the end: after 167 s of conversation it took 27 to
  49 s to finish and up to 1.4 GB of memory, on this busy machine; the slow-device mode (`low_cpu`)
  did not help (75 to 87 s, up to 1.5 GB, with other checks running beside it). The DLL kept up on the
  same recording (longest call 3.4 s). Dictation of a few sentences is fine; longer ones need sessions cut
  at pauses by the caller.

### Language and own words

- A session takes exactly one language; there is no automatic detection in it. TinyLID (3.7 MB, same
  library, `tinylid_detect`) finds it: among Moliri's seven languages right for 130 of 140 FLEURS
  sentences from their first 3 s, 137 from 5 s, all 140 from the whole (0.2 to 1 s of computing in
  WebAssembly). How Live tells the language with it: next section.
- Own words (`tinyasr_session_set_context`), eight sentences of Windows' voices: without them „Moliere“,
  „Ubaya“, „Mullery“; with them at the default strength 1.5 German got „Moliri“ and „Obeya“ right in all
  three sentences, English „Obeya“ in one of two and „Moliri“ in none of two; at 3 „Moliri“ was right everywhere and
  „Obeya“ but for once. Ten words that are never said cost next to
  nothing on the German conversation and none of them was made up (whole recording, WER clean / headset,
  counted without `toDigits`): 5.4 % / 7.1 % without, 5.4 % / 7.3 % at 1.5, 5.5 % / 7.6 % at 3. A user of
  the library reports that they do nothing in Italian
  ([134](https://github.com/dkaraush/tinyasr/issues/134)).

### What speaks against it today

- It is young: public since 9 November 2026, one main author, no releases (the version on crates.io is
  older and GPL). The licence changed from GPL-3.0 to Apache-2.0 on 29 December 2026; whether
  the other three contributors agreed is an open question
  ([issue 143](https://github.com/dkaraush/tinyasr/issues/143)).
- Open reports of lost speech: long fast stretches with the default beam
  ([91](https://github.com/dkaraush/tinyasr/issues/91)), speech after a pause in whole recordings
  ([107](https://github.com/dkaraush/tinyasr/issues/107)), and a live session that grows without limit on
  sound that is no speech ([127](https://github.com/dkaraush/tinyasr/issues/127)). So it cannot be given a
  whole recording as it is; how the app cuts one: last section.
- It is trained on YouTube audio (YODAS); that the German podcast was among it cannot be ruled out.
- One conversation, in German only; the other languages are read speech.

## Live runs on TinyASR (December 2026)

`pipeline/livetiny.go`, binding and library in `tinyasr/` (built by `tinyasr/build.sh` for Windows,
Linux and macOS, 0.5 to 0.7 MB each, inside the program). One model of 30 to 40 MB per language or two
gives the preview and the final text; Parakeet and Kroko no longer run beside it. Parakeet's live
stream stays for whole recordings, and for Live where there is no library or TinyASR has none of the
languages chosen (Catalan).

`TestTinyASR`, the stream as the app runs it (921 words; machine at full load from other programs):

| | WER before | WER now | Processor time per second of audio, before → now | A word shows after, now |
| --- | --- | --- | --- | --- |
| German conversation, clean | 4.9 % | 5.3 % | 1.6 → 0.6 s | 0.75 s |
| German conversation, headset | 5.6 % | 7.1 % | 1.4 → 0.55 s | 0.77 s |
| Greek, 8 sentences | 36 % (20 sentences) | 7.4 % | 3.7 s with the preview (English) → 0.9 s | 0.63 s |
| Japanese, 8 sentences, per character | unusable | 7.2 % | 0.7 s | 0.56 s |

Runs differ by about a point, as the second pass is paced by the clock: other runs gave 5.5 % clean and 6.2 %
headset. So German live is slightly less accurate than with Parakeet, mostly by words left out
(28 and 35 of 921), at well under half the computing; a recording transcribed in full afterwards does not
depend on it. The longest call took 3 to 4 s on this overloaded machine.

- **What a session does not do itself, the stream does:** it raises quiet input as before, drops words where
  the VAD heard nobody (the Japanese model's „はい。“ in the silence), takes off the full stop the library
  adds after „。“ (the Japanese model's file does not say that this ends a sentence), and starts a new
  session after 30 s of speech without a word, as one would grow without limit on sound that is no speech
  (issue 127). TinyASR hears a word up to 0.3 s before the VAD is sure of the speech, so the newest half
  second always counts as spoken.
- **Automatic language** (24 European languages, as before with Parakeet). A session hears one language: the
  stream begins in the one heard last, else in that of the interface. TinyLID checks each utterance after
  1.5 s and every 1.5 s more until it is sure (0.8); up to then its sentences are only shown as preview. If
  it was another language, the utterance is heard again in that one; its model is downloaded on first use.
  What is said while that model is loaded is checked on its own afterwards: before that, on a computer
  at full load, the next sentence was written in the language just loaded (`TestTinySlowLoad`).
  Seven languages in turn, a sentence each (514 words): 7.2 %, the language right each time.
- **Own words** are favoured at 3, twice the library's default, at which English names went wrong.

### Telling the language: TinyLID instead of Whisper base

84 FLEURS sentences in 7 languages, right among 24 (`spokenLanguage` uses it for whole recordings too):

| Heard | TinyLID | Whisper base |
| --- | --- | --- |
| 1.5 s | 64 | 59 |
| 3 s | 74 | 68 |
| 6 s | 83 | 80 |
| whole | 84 | 82 |
| Processor time each | 0.02 to 0.22 s | 0.7 to 1.3 s |

Where it was at least 0.8 sure it was never wrong (232 cases). So Whisper base (207 MB) is only
downloaded for languages TinyLID does not know (Galician) and where there is no library.

A whole recording with automatic language whose passages are all beyond doubt in a language Parakeet does
not know (Japanese, Turkish …) is recognised as if that language had been chosen (last section); Parakeet
wrote invented words. `TestForeign`: right for each of
up to 20 sentences in seven languages, for all of a language together, and for the German conversation.

## Whole recordings: TinyASR's second opinion on doubtful words (December 2026)

`pipeline/doubt.go`: TinyASR hears each line in which Parakeet is unsure of a word (confidence below 0.6).
`TestSecondOpinion`, German conversation (921 words) and 10 sentences each of FLEURS, the language found,
not given:

| | Parakeet alone | With the second opinion | Words marked as unsure |
| --- | --- | --- | --- |
| German conversation, clean | 4.9 % | 4.1 % | 49 → 21 |
| German conversation, headset | 5.5 % | 4.2 % | 76 → 35 |
| German | 7.2 % | 6.7 % | 6 → 5 |
| English | 15.7 % | 15.7 % | 7 → 4 |
| Spanish | 3.4 % | 3.4 % | 5 → 0 |
| French | 7.4 % | 6.1 % | 4 → 5 |
| Ukrainian | 8.8 % | 7.8 % | 11 → 9 |
| Greek (now 7.7 %: next section) | 37.8 % | 31.1 % | 21 → 21 |

It costs about a tenth of Parakeet's computing (0.1 s of processor time per second of audio).

- Where both heard the same, the unsure word was right 64 of 69 times: it is no longer marked. Where they
  differ, Parakeet was right 12 of 51 times: TinyASR's word replaces it if it sounds alike (half the
  letters in common, at most three words), and stays marked („Bitz“ → „Bits“, „freilich“ →
  „freiheitlich“, „Risikofrudig“ → „risikofreudig“).
- Taking TinyASR's word everywhere is worse than Parakeet alone (7.7 instead of 7.2 % on the headset
  recording, counted without `toDigits`); asking the German model as a third voice kept most
  errors. The threshold matters little between 0.5 and 0.7. Hearing the line alone was as good as
  hearing it in the whole recording. 0.3 s more on either side cost two words on each conversation
  (3.9 / 4.0 % without them) but keep the first words of short lines, which were lost without.
- It comes before the German check (`deFallback`), whose model makes four times its errors. That
  check goes by what Parakeet was sure of, not by what TinyASR has confirmed (next section). In the test data's interview (a synthetic voice)
  „Herr Berger“ was „Herr Werbe“ and is „Perdeve“ now: none of the three models hears it.
- The language of a line under 6 s that TinyLID is unsure of is told with the seconds around it.
- Numbers and the user's own words stay as Parakeet wrote them.
- The rule was found on the German conversation; the other languages were measured afterwards.
- Measured again in January 2027 on German it was not found on, as Moliri's server transcribes (quality
  `best`): 341 → 357 wrong words of 5,303 in 240 sentences of FLEURS, 58 → 56 of 1,754 in a reading; in a
  blind listening test on two conversations the second opinion was better at 11 places and worse at 5 of 30.
  Correct words marked as unsure went from 181 to 50. Some German sentences became half English with it; that is
  mended since (next section).

### German sentences in half English (January 2027)

With TinyASR, whole recordings had lines like „I had me nie trümpers. I was poor.“ (said: „Ich hätte mir nie
träumen lassen, jeweils Bundesrat zu werden“) or „had auf unabhängige studion verwiesen den nailigen that the
Nepaleshi“ („hatte auf unabhängige Studien verwiesen, die nahelegen, dass das nepalesische …“).
The second opinion did not write them: **Parakeet does**, where it hears German badly, and the German check after it
(`deFallback`) has the German model write such lines anew. With TinyASR it no longer got to, for two reasons:

- TinyLID told it the language instead of Whisper, and its answer counted however unsure it was: that line was
  Norwegian by 0.35, others Albanian by 0.09, Uzbek by 0.15, Polish by 0.18. Only an answer of 0.8
  or more counts now (`suspectLangs`); below, a line is in the language of
  the other suspicious ones, else of the recording's beginning, else German. In 192 recordings in English, Spanish,
  French and Ukrainian nothing changed: what the check looks at there is English by 0.8 and more nearly always.
- Words TinyASR had heard too raised the confidence of the line, so that the check passed it over although its other
  words were still wrong („but I find keine gründlich. Ich gucke in jedem Winkel.“). It goes by Parakeet's own
  confidence now. On 35 such lines the German model's took away 141 errors, TinyASR's whole line 122, the second
  opinion on single words 34.

Where TinyLID is not sure, the line may be English after all („a man comes into a bar“ in a radio programme, 0.77):
then the German model's is taken only if that model is surer of it than Parakeet, also of a line that looks English.
For the gaps Whisper turbo fills, TinyLID's guess goes on counting: what Parakeet had no words for is often in another
language, and taken for German an Italian sentence of that programme became German.

Wrong words, automatic language; the first two rows were only measured, the rule was made on the others (`TestSecondOpinion`
with the German check; the columns are `GermanWithoutTiny`, before, now):

| | Words | Without TinyASR | With it, before | With it, now |
| --- | --- | --- | --- | --- |
| FLEURS dev, 147 sentences | 3,083 | 215 | 244 | 220 |
| VoxPopuli, 300 pieces of speeches by 96 members of the European Parliament | 6,060 | 762 | 761 | 759 |
| FLEURS test, 347 sentences | 7,608 | 602 | 625 | 604 |
| the same sentences, 515 recordings by others | 11,031 | 755 | 771 | 735 |
| the conversation, clean and headset | 1,842 | 96 | 76 | 76 |
| English, Spanish, French, Ukrainian | 4,164 | | 381 | 381 |

In a radio programme of 55 min the German check had lost 13 lines; it has them all again, and a line of an English song
it used to spoil is left alone.

So German is about as good with TinyASR as without, in read and prepared speech no better: of the single words it
replaces there, about as many get worse as better (FLEURS test: 22 better, 23 worse). What it gains is the
conversation, and fewer correct words marked as unsure (FLEURS dev: 80 → 28, the
speeches: 169 → 78). Moliri keeps it out of German
(`Runner.GermanWithoutTiny`); nothing speaks against switching it on there any more, but the gain in words is shown
only on the conversation the rule was found on.

## Whole recordings in the languages Parakeet does not write well: TinyASR instead of Whisper turbo (December 2026)

`pipeline/tinyfile.go` (`TranscribeTiny`): recordings in a language Parakeet does not know, or with languages
chosen without German, are TinyASR's. Whisper turbo stays for the languages TinyASR has no model for, for
speech it finds no words in, for passages recognised again by hand, and where TinyASR's models cannot be had
(a server without them).

`TestLongRecordings`. Each language is 12 sentences of FLEURS put together into one recording, with noise of 0.1 to
20 s between them (170 to 570 words or characters each, so a few points say little); the long ones are LibriVox
readings of books in the public domain, against the text of the book. Errors per word, Japanese and Chinese per
character:

| | Whisper turbo (before) | TinyASR (now) | Speech without words, before → now |
| --- | --- | --- | --- |
| Japanese | 25.0 % | 7.7 % | 11.1 → 3.1 s of 89 s |
| Greek | 38.1 % | 7.5 % | 0 → 0 s of 81 s |
| Ukrainian | 27.2 % | 7.4 % | 20.4 → 0 s of 116 s |
| Chinese | 28.5 % | 7.1 % | 0 → 0 s of 79 s |
| Korean | 46.6 % | 12.6 % | 0.5 → 0 s of 98 s |
| Arabic | 27.0 % | 8.6 % | 7.1 → 0 s of 110 s |
| Turkish | 15.5 % | 7.7 % | 9.0 → 0 s of 93 s |
| English | 25.9 % | 8.3 % | 13.4 → 0 s of 78 s |
| French | 20.8 % | 5.7 % | 11.6 → 0 s of 89 s |
| Spanish | 6.4 % | 3.5 % | 0 → 0 s of 102 s |
| Vietnamese | 21.9 % | 6.3 % | 7.7 → 0 s of 93 s |
| Hindi | | 10.3 % | 0.5 s of 99 s |
| Greek novel, 3:25 min | 37.0 % | 18.9 % | 2.6 → 1.1 s of 162 s |
| Greek novel, 12:45 min | | 21.5 % | 3.7 s of 631 s |
| Japanese tale, 4:37 min, by sound | 25.6 % | 12.6 % | 0.5 → 1.5 s of 202 s |
| Japanese tale, 12:06 min, by sound | | 10.9 % | 0.7 s of 578 s |

- The long ones look worse than they are: the reader's introduction and end are not in the book (about 40 words
  too many in the short Greek one), and the books have an old spelling. So the Japanese ones are compared by sound
  (kana, made with pykakasi outside the test); by character the short one has 36.2 % now, 35.7 % with Whisper.
- Part of Whisper turbo's errors here were not Whisper's: characters were lost and sentences cut short on the way
  through sherpa-onnx. Since then it does better: next section.
- What is left of speech without words are stretches under 0.9 s: mostly the reverberation after a sentence and
  words drawn out.
- Processor time per second of audio: 0.1 to 0.4 s, Whisper turbo 2.2 to 6.4 s, on a computer at full load.
- **Word times** fit better than before: against Parakeet's, a word of the Greek novel begins 0.05 s off in the
  middle case and 0.14 s in nine of ten (Whisper turbo 0.27 and 0.52 s, mostly late), in Ukrainian 0.06 and 0.18 s
  (0.19 and 0.66 s). Japanese has no word times: a „word“ is a phrase between two pauses or up to the end of a
  sentence, whose times come from the VAD.

### Why the recording is cut before TinyASR hears it

Given the recording as it is, TinyASR lost 65 of 538 s of speech in the long Japanese tale (32.9 % errors by
character, 25.8 % now), 47 of 202 s in the short one and 15 of 631 s in the long Greek one, though hardly anything in the
sentences put together (Japanese 7.6 %, Greek 7.5 %, Ukrainian 6.0 %): the open reports
([91](https://github.com/dkaraush/tinyasr/issues/91), [107](https://github.com/dkaraush/tinyasr/issues/107)) are right.
It cuts what goes on for 20 s, and seconds before such a cut are gone; without a quiet start it misses the first
words; and the default search sometimes gives up on fast speech where the greedy one does not. So:

- The VAD cuts the recording at its pauses into pieces of up to 8 s (18 s where nobody pauses), each heard with
  0.4 s of silence before and after. 18 and 25 s pieces were no better anywhere and worse in Japanese.
- The VAD is Silero v5, which comes with TinyASR: sherpa-onnx's v4 missed 3 of 20 quiet Japanese sentences. It
  hears the recording as it is and with quiet stretches raised, and what it finds in either is speech: on the
  raised one alone it passed over „during the First World War“.
- **Speech that got no words is looked for** and heard again on its own, greedily too, then by Whisper turbo from
  1.2 s on, whose words are marked as unsure. In all the recordings here Whisper turbo was never needed.
- In Japanese a missing sentence leaves no gap, as TinyASR gives a whole piece one time. There each stretch of
  speech is heard on its own as well, and that text taken if it has 8 % more characters: 1586 of 1574 sounds
  instead of 1421, errors by sound 12.6 instead of 18.8 %.
- The Japanese model adds words in the silence („そうです。“): what begins after the speech, or in less time than
  anybody could say it, is dropped.

### Greek is TinyASR's too

Parakeet's vocabulary has no final ς, and it makes three to five times TinyASR's errors: 44.4 against 7.5 % here,
42.2 against 18.9 % on the novel. With automatic language a recording that is Greek beyond doubt goes to TinyASR; one
where the language is less certain, or where Greek is only a part, still goes through Parakeet, and its Greek lines
are written anew (`greekLines` in `pipeline/doubt.go`; `TestSecondOpinion`: 37.8 → 7.7 %, with the second opinion on doubtful
words alone 31.1 %). The other languages Parakeet knows stay with it. TinyASR read sentences better here
(Ukrainian 7.4 against 12.0 %, English 8.3 against 19.7 %, part of it the spelling of numbers), but in the only conversation
there is, a German one, Parakeet is the better one.

Not measured: conversations in these languages, only read speech. Phrases of Chinese and Japanese stand
without spaces between them, told by the characters beside the gap (`model/text.go`), so in older transcripts too.

## Whisper turbo writes whole words in every script (December 2026)

Whisper turbo is left with passages recognised again by hand, languages TinyASR has no model for, and gaps. In
scripts other than Latin its words lacked characters („ραδιάζει“ for „Βραδιάζει“, „ところでをといで“ for
„ところで麦を研いで“) and sentences ended in the middle of a word. Both come from sherpa-onnx 1.13.8:

- **Characters lost.** A token of Whisper is a few bytes, and a character can be spread over two or three of them.
  sherpa-onnx removes from every token on its own what is no whole character (`ApplyInverseTextNormalization` in
  `Convert`, `offline-recognizer-whisper-impl.h`); the tokens arrive through the C API without these bytes too, so
  nothing is left to be joined. `sherpa.NewRecognizer` therefore gives it a copy of `tokens.txt` in which every byte
  is spelled as a character of its own, and puts the bytes together itself (`spelledTokens`, `unspell`).
- **Sentences cut short.** It stops after six tokens per second of audio. English takes three or four, Greek,
  Ukrainian, Japanese or Hindi more. A decode that ended for this (`Result.Cut`) is repeated with silence after it,
  which allows more tokens; a passage that has too many even so is heard in two parts, cut at a pause
  (`whisperSnippet`). In Greek this was the larger part: with whole characters alone it stayed at 36.9 %, where
  Japanese went from 17.0 to 12.0 %.

sherpa-onnx 2.0 joins the tokens first ([#3965](https://github.com/k2-fsa/sherpa-onnx/pull/3965)) and lets the
limit be set from 2.0.2 on ([#4211](https://github.com/k2-fsa/sherpa-onnx/pull/4211)). It is no way out for now: its
structs are others than those of `sherpa.go`, and an app keeps the library it once downloaded (`EnsureLib`), so an
update would have to replace it everywhere at once. Going by its source, the spelled tokens give the same text
there.

`TestLongRecordings`, 12 sentences of FLEURS per language as above, but other ones than there, as that part of the
set was no longer at hand; errors per word, Japanese and Chinese per character:

| | Whisper turbo before | Whisper turbo now | TinyASR | Speech without words, Whisper now |
| --- | --- | --- | --- | --- |
| Greek | 36.9 % | 10.0 % | 7.5 % | 0.0 of 82 s |
| Japanese | 17.0 % | 9.9 % | 5.1 % | 6.2 of 100 s |
| Ukrainian | 26.0 % | 25.5 % | 8.3 % | 19.8 of 104 s |
| Chinese | 27.3 % | 10.9 % | 7.5 % | 0.0 of 77 s |
| Korean | 50.0 % | 22.8 % | 20.0 % | 0.0 of 93 s |
| Hindi | 85.3 % | 27.9 % | 11.7 % | 8.3 of 101 s |
| Turkish | 44.8 % | 14.3 % | 9.0 % | 9.0 of 102 s |
| Vietnamese | 28.0 % | 12.3 % | 4.4 % | 8.3 of 87 s |
| Arabic | 32.9 % | 30.3 % | 9.2 % | 14.9 of 119 s |
| Spanish | 6.9 % | 5.0 % | 7.3 % | 0.0 of 93 s |
| French | 17.1 % | 16.7 % | 7.5 % | 8.5 of 93 s |
| English | 31.1 % | 31.1 % | 8.1 % | 14.9 of 75 s |
| Greek novel, 3:25 min | 36.5 % | 26.8 % | 19.6 % | 3.9 of 161 s |
| Japanese tale, 4:37 min | 35.9 % | 32.9 % | 36.3 % | 1.1 of 201 s |

- Turkish and Vietnamese are written in Latin letters, but ş, ğ or ạ are two or three bytes: they suffered as well.
- What is left in Ukrainian is mostly not Whisper's: 34 of its 35 missing words are two quiet sentences that were never
  given to it, as Silero v4 takes them for silence. English and Arabic have such gaps too („Speech without words“); closed since
  (next section). A passage chosen by hand does not go through the VAD: the longer of the two sentences is then written
  to its end.
- The Japanese tale is compared by character here, against its old spelling; by sound was not measured again.
- A passage that is decoded twice or in parts takes longer, about two to three times the processor time where most are,
  as in Greek and Hindi (measured roughly, on a computer in use). One that is not cut short is decoded once, as before.
- `TestWhisperWholeWords` recognises a passage each in Greek, Ukrainian and Japanese again;
  `TestWhisperCharactersAcrossTokens` in `sherpa` needs no model.

## Whisper turbo hears quiet sentences too (January 2027)

`Engine.TranscribeWhisper` (`pipeline/run.go`) cut a recording with Silero v4, which takes quiet speech for silence:
whole sentences never reached Whisper. It now finds speech as TinyASR's part does (`speechIn` in
`pipeline/tinyfile.go`): with Silero v5, in the recording as it is and with quiet stretches raised. Where v5 cannot
be had (a server with fixed models) v4 does the same.

`TestLongRecordings`, the sentences of the section above; errors per word:

| | Errors, before → now | Speech without words, before → now |
| --- | --- | --- |
| Ukrainian | 26.0 → 9.8 % | 19.8 → 0.0 s of 104 s |
| English | 31.1 → 5.9 % | 14.9 → 0.0 s of 75 s |
| Arabic | 31.1 → 18.4 % | 14.9 → 0.0 s of 119 s |
| Hindi | 27.9 → 18.5 % | 8.3 → 0.0 s of 101 s |
| Turkish | 14.3 → 4.8 % | 9.0 → 0.0 s of 102 s |
| French | 16.7 → 6.5 % | 8.5 → 0.0 s of 93 s |

More audio for Whisper can mean more invented words, so the same recordings were measured with noises in the pauses
(`LONG_NOISE`: twelve recordings of ESC-50, among them breathing, coughing, laughter, typing, rain and wind, half as loud as the
speech). In the pauses without them (0.1 to 20 s of faint hiss) Whisper invented nothing, before or now. With them:

| | Errors, before → now | Invented in the pauses, before | Now |
| --- | --- | --- | --- |
| Ukrainian | 27.9 → 7.8 % | „Дякую за перегляд!“, „Хух!“ | nothing |
| English | 38.7 → 6.3 % | „\*Sigh\*“, „\*laughter\*“ | „Yeah.“ (laughter) |
| Arabic | 32.5 → 19.7 % | „ها ها ها“ | nothing |

- **Silero v5 at v4's settings** (threshold 0.5, at least 0.25 s): in the recordings with noises it took a noise for
  speech in 6 places, v4 in 9, though it found 104 instead of 80 s of speech in Ukrainian. At the settings TinyASR has (0.35, 0.1 s)
  it found no more speech, but more breaths, coughs and sneezes, and Whisper wrote „Дякую за перегляд!“, „you“ and the name of an Arabic subtitler.
- **A stretch under a second, alone in a pause**, that the VAD hears only in the recording or only in its raised copy
  is left out. That was a breath, a cough and a sneeze here, for which Whisper wrote „اشتركوا في القناة“ („subscribe to the channel“).
- What Whisper writes for a noise („\*cough\*“, „[laughter]“) is no word. Its known inventions („Untertitel …“, now
  Arabic, Ukrainian and English ones too) delete a text of up to 80 characters only: in a longer one somebody says „copyright“.
- **Pieces of up to 25 s, cut at pauses from 1.5 s on**, instead of at every pause of 0.3 s: Whisper guessed at the end of half a
  sentence („Поліція заявила, що вона не вирішилася.“). In Ukrainian 11.3 instead of 13.2 % errors, in English 6.8
  instead of 6.3 %. The words have their times by their length as before, but only where somebody speaks.
- **No search for speech that got no words**, unlike TinyASR's part: given the speech, Whisper left none of it out. The pieces
  with the fewest letters for their time (0.56 of the usual) were slow speakers, heard whole.
- Without v5 (`LONG_ENGINES=turbo4`): Ukrainian 22.1 % and 15.7 s without words, English 16.2 % and 6.9 s,
  Arabic 20.6 % and 0.6 s. Better than before, but quiet sentences are still missing: a server needs the file.
- Measured on a graphics card (`LONG_GPU`), „before“ for Hindi, Turkish and French taken from the section above. Only read speech, no
  conversation.
