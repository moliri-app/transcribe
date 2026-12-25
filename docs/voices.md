# Remembered voices

"Remember this voice" on a named speaker keeps what the voice sounds like. After each later
transcription the app compares the speakers with the remembered voices and suggests the name in the
editor ("Sounds like Anna Berger"), to accept or decline. It never sets a name on its own.

## What is kept, and where

A voice profile recognises a person: it is sensitive personal data. All of it is in one file,
`<data>/voices.json` (rights for this user only, where the system knows such rights):

| Field | Content |
|---|---|
| `voices` | per voice an id, the name, when it was first remembered, and up to ten samples |
| `voices[].samples` | one per recording the voice was learnt from: the profile (`vector`), how much speech it was made from, whether it is telephone sound, the model, the recording's name |
| `heard` | per recording transcribed since: which speaker sounds like which voice (its id), and whether the user declined |

- A profile is kept only when the user asks for it. After a transcription the profiles of its
  speakers are compared and thrown away.
- Deleting a voice in the settings (Transcribing › Remembered voices) deletes its profiles and every
  suggestion made with it. The file goes with the last voice.
- Deleting a recording drops its suggestions and its name from the samples; the voice stays.
- No profile reaches a transcript, a sidecar in a shared folder, an export, the log or the API.
  `TestNoProfileLeaves` (`internal/server`) looks for one in all of them, `TestResultHoldsNoProfile`
  (`pipeline`) in what a job returns.

The pages use `GET /api/voices` (names, dates and, with `?stem=`, the suggestions for a recording)
and `POST /api/voices/{remember,decline,forget,forget-all}`. They answer the app's own pages only and
hold no profiles.

## In the engine

`pipeline.Runner.Profiles` returns the profiles of the passages it is given; `SpeakerPassages`
gathers the passages of each speaker from a transcript. `Run` calls neither and its result has no
room for a profile, so nothing changes for a program that imports the engine.

A profile is the mean of the CAM++ embeddings (the model that tells speakers apart anyway) of
windows of about five seconds, the longest passages first, up to 90 seconds of speech. Where others
talk into a passage its embedding is a mix: windows that sound less like the voice than the middle
one by more than 0.15 are left out, and if the rest still agree less than 0.5 on average, there is
no profile.

## When a name is suggested

Rather no suggestion than a wrong one. All of these must hold (`internal/voices/voices.go`):

- at least 10 seconds of clear speech, in both recordings;
- the voices are alike by at least **0.75** (cosine of the profiles), or by **0.85** if both
  recordings have telephone sound (nothing above 5 kHz), where all voices sound more alike;
- the next remembered voice of another name is at least 0.1 less alike.

A voice learnt from several recordings counts with the sample that is most alike.

### Measured

On recordings with known speakers. Ten people are remembered, each from one recording; then the
other recordings are compared, of these ten ("suggested") and of everybody else ("wrong": any name
for a stranger, or another person's name).

| Recordings | People | Recordings | Suggested | Wrong |
|---|---|---|---|---|
| Meetings, headsets | 16 | 63 | 100.0 % | 0 of 7,249 |
| Meetings, one microphone on the table | 16 | 63 | 85.3 % | 0 of 7,249 |
| Audiobooks | 122 | 326 | 88.5 % | 0 of 57,053 |
| Telephone sound | 99 | 272 | 74.1 % | 0 of 46,557 |

These have up to 90 seconds of speech on both sides. If the later recording has only 10 seconds of
it, the shares are 86 %, 72 %, 76 % and 46 %, with none wrong either.

In the app itself: four people were remembered from an excerpt of three minutes of a meeting
(headsets mixed), then an excerpt of the next meeting was transcribed from the table microphone.
Three were suggested, all rightly; for the fourth the app was not sure and suggested nothing.

What the numbers do not say:

- **Another microphone** costs suggestions, not wrong ones: a voice remembered from a headset is
  suggested at the table microphone in about 6 of 10 cases, one remembered from a room and then
  heard on the telephone practically never. Remembering it once more from such a recording helps.
- The meetings are in English, the audiobooks in German. Children, singing, heavy colds and close
  relatives were not measured.
- The recordings of a person are days or months apart, not decades.

Why the rules are as they are: with 0.70 and all windows, the table microphone gave a stranger a
name in 1.8 % of the comparisons, all from one meeting whose participants talk over each other all
the time; leaving out mixed windows removed them. With 0.75, telephone sound gave a stranger a name
in 2 % of the comparisons; with 0.85, in none.

### Measure again

    $env:SHERPA_LIB = "…\lib"; $env:TRANSCRIBE_MODELS = "…\models"; $env:TRANSCRIBE_VOICES = "D:\voices"
    go test -run VoiceBench -v -timeout 1h ./internal/voices

`TRANSCRIBE_VOICES` is a folder with files `<speaker>_<recording>.wav`, each holding one speaker.
Used were:

- **Meetings:** the test set of the [AMI Meeting Corpus](https://groups.inf.ed.ac.uk/ami/corpus/)
  (CC BY 4.0; as parquet files at [edinburghcstr/ami](https://huggingface.co/datasets/edinburghcstr/ami)),
  16 meetings with 16 speakers, once from the headsets and once from the table microphone, up to 150
  seconds per speaker and meeting, passages with others talking in included.
- **Audiobooks:** German [LibriVox](https://librivox.org/) recordings (public domain), 122 readers
  with two to three books each, about 90 seconds each.
- **Telephone:** the same audiobooks, limited to 300–3400 Hz and coded as a telephone call (AMR-NB).
