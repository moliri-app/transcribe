# Verhaltensvertrag (Playwright)

Tests gegen die Oberfläche der EXE. Geschrieben gegen die früheren statischen Seiten, laufen sie
unverändert gegen die SvelteKit-Oberfläche, die sie abgelöst hat: Sie greifen nur über Rollen,
zugängliche Namen und sichtbaren Text zu, nie über CSS-Klassen.

## Laufen lassen

Voraussetzungen: Go, Node mit pnpm, `ffmpeg` und `ffprobe` im `PATH`.

```sh
cd e2e
pnpm install
pnpm exec playwright install chromium
pnpm test                      # alle Tests
pnpm test editor-clips         # eine Datei
pnpm start                     # die App mit den Testdaten zum Ausprobieren
pnpm look "/?in=live"          # starts the app, takes a screenshot of that page into _shots/ and stops it again; --dev, --click, --lang …: look.mjs
pnpm start --big [n]           # dasselbe mit einem verbundenen Ordner aus n erfundenen Dateien (5.000, wenn nicht gesagt)
pnpm measure [n]               # misst die Bibliothek damit (Öffnen, Bereich wechseln, alles auswählen, Papierkorb …)
pnpm start --api               # dasselbe, dazu ein Nachbau von Erkennungsdiensten (internal/sttapi/sttapitest)
```

`pnpm test` baut zuerst `cmd/transcribe` nach `e2e/.bin/` (die Oberfläche ist eingebettet, vorher
`pnpm build` in `frontend/`). Mit `TRANSCRIBE_EXE=<pfad>` laufen die Tests stattdessen gegen eine
fertige EXE.

Jeder Test startet seine eigene EXE (`--data <kopie> --no-browser --port <frei>`) auf einer frischen
Kopie von `testdata/`; die Tests laufen parallel und sehen nie die Korrekturen eines anderen. Die App
ist dabei offline (Proxy ins Leere): Laufzeit und Modelle liegen als leere Platzhalter im Datenordner,
damit der erste Start nichts herunterlädt. Eine echte Erkennung läuft in den Tests nie; ein
eingereihter Auftrag endet deshalb mit „Fehler“. Wo ein Download gelingen soll, antwortet
`downloads.mjs` anstelle der echten Server (`TRANSCRIBE_DOWNLOAD_URL`). Tests that record play a file in
place of the microphone (`appOptions: { env: { TRANSCRIBE_LIVE_INPUT } }`) and send it to the stand-in for a
recognition service. Chromium läuft mit `--disable-audio-output`: die
Aufnahme spielt mit der richtigen Geschwindigkeit, aber ohne Soundkarte (mit vielen parallelen
Browsern blieb sie sonst hängen).

## Testdaten

`testdata/` ist ein Datenordner, wie die EXE ihn anlegt:

- `audio/Papierfabrik Interview.mp3` (35 s): ein gestelltes Zeitzeugen-Interview, gesprochen von den
  freien Piper-Stimmen Kerstin (Fragen) und Thorsten (Antworten), dazu
  `results/Papierfabrik Interview/_machine.json` und `_final.json` aus einem echten Lauf von `tx`
  (Preset interview, 2 Sprecher). Die Erkennung hörte „Habaga“ statt „Herr Berger“. Die Ergebnisse
  stammen aus einer früheren Fassung derselben Aufnahme; `make-audio.py` spricht sie neu und legt
  jeden Satz auf die Zeiten der Ergebnisse (Anleitung im Skript).
- `Papierfabrik mit Korrekturen`: dieselbe Aufnahme mit vorbereitetem `_annotations.json` (Sprecher
  Interviewerin und Herr Berger, „Habaga“ ersetzt, Clips „Anfang als Lehrling“ und „Filze waschen“).
- `audio/Neue Aufnahme.mp3`: noch nicht transkribiert.
- `live/` holds seven live recordings (three made by hand, four from programs), and
  `audio/Live 2026-10-27 14-30.mp3` the sound of one of them. `pnpm start` has them; a test gets them with
  `appOptions: { live: true }`, so that the others count only their three files.
- `results/_queue.json`: ein fertiger und ein gescheiterter Auftrag; `settings.json`: Vorgaben, die
  GPU-Frage ist schon beantwortet.

## Was die Oberfläche bieten muss

Die Namen und Rollen, über die die Tests gehen (alle Texte deutsch):

| Wo | Rolle und Name |
|---|---|
| Sidebar (every page) | `navigation` „Hauptnavigation“: `button` „Aufnehmen“ („Beenden“ with the clock while a recording runs), `button` „Suchen“, `link`s „Alle“, „Live“, one per connected folder and tag, „Papierkorb“, „Update“ (if one waits), „Einstellungen“; `button` „Ordner verbinden“; `group` „In Arbeit“ with `progressbar` and `button` „Pausieren“ / „Fortsetzen“; where one is carries `aria-current="page"`. In a narrow window `button` „Menü“ (`aria-expanded`) opens it, „Menü schließen“ and Esc close it |
| Notice (every page) | `group` „Hinweis“ with its text, up to two actions such as „Rückgängig“, and `button` „Schließen“ |
| Opened recording (`/editor`, `/image`, `/recording`, each `?stem=<name>`) | `link` „Zurück zur Bibliothek“, to the same place in the section one came from; `heading` with the name, `time`, `list` „Schlagworte dieser Aufnahme“ with `link`s; `button` „Mehr zu <Name>“ with `menuitem`s „Name und Schlagworte“, „Details zur Datei“, „Neu transkribieren“, „In den Papierkorb“ |
| File without a transcript (`/recording`) | `group` „Aufnahme abspielen“, `button` „Transkribieren“, while it runs `progressbar` and `button` „Abbrechen“; a failure is an `alert` with `button` „Erneut versuchen“ |
| Editor | `region` „Transkript“, Wörter als Text, Sprechernamen als `button` |
| Abspielen | `button` „Abspielen …“ / „Anhalten …“, `combobox` „Geschwindigkeit“ (Option „2×“); das gerade gesprochene Wort trägt `aria-current="true"`; Strg+Klick auf ein Wort spielt ab dort |
| Stelle im Text | Klick auf ein Wort zeigt `toolbar` „Stelle im Text“ mit Sprecher, Sprache, „von Hand korrigiert“ und `button` „Ab hier“ / „Anhalten“ |
| Korrigieren | direkt in den Text tippen, Enter übernimmt, Esc verwirft; `status` mit „noch keine Korrekturen“, „Eingabe offen …“, „gespeichert …“, „Eingabe verworfen“; `button` „Rückgängig“ und Strg+Z |
| Seitenspalte | `list` „Sprecher“, „Clips“, „Korrekturen“ mit `listitem`s; Knöpfe „S2 ausblenden“, „alle zeigen“, „Korrektur entfernen“, „<Titel> bearbeiten“, „<Titel> exportieren“, „nur diesen Clip abspielen“ / „anhalten“, Checkboxen „<Titel> auswählen“, „alle auswählen“, „Nacheinander abspielen“, „Zusammenschnitt exportieren“, Schlagworte als `button` |
| Dialoge | `dialog` mit „Name“, `combobox` „Sprache“ (Suchfeld, dessen Vorschläge `option`s mit dem Namen vorn sind, siehe `chooseLanguage`) und „Zusammenlegen“, „Übernehmen“, „Abbrechen“; `button` „Neu berechnen“ (gesperrt, bis Sprache oder Zusammenlegen vorgemerkt ist oder eine Stelle aus einer früheren Version neu zu erkennen ist); für eine Auswahl „Abspielen“, „Als Clip“, `combobox` „Sprecher“ und „Sprache“, „Schließen“; für Clips „Titel“, „Schlagworte“, „Ende“, „Clip anlegen“, „Löschen“, „Audio (MP3)“, „Text mit Titel und Schlagworten (.txt)“ |
| Export | `button` „Transkript exportieren“, dann `link` „Word (.docx)“, „Text (.txt)“, „Markdown (.md)“, „Untertitel (.srt)“, „Untertitel (.vtt)“, „HTML (.html)“ |
| Library | section and filter in the address (`/`, `/?in=<folder>`, `/?in=tag:<tag>`, `/?in=trash`; `show=todo`, `images`, `active`); `list` „Aufnahmen und Bilder“ with a `listitem` per row in sight (`aria-setsize` says how many there are), in it a `link` with the name, `checkbox` „<name> auswählen“ and `button` „Mehr zu <name>“, which like the right mouse button opens a `menu` with `menuitem`s; `searchbox`, `navigation` „Filter“, `combobox` „Sortieren nach“, „Dateien hinzufügen“; `toolbar` „Auswahl“ while something is selected; `region` „Vorschau“ |
| Live in the library (`/?in=live`) | rows like all others; filters „Alle“, „Von Hand“, „Diktate“, „Aus Programmen“ (`show=hand`, `dictated`, `apps`); `link` „Aufnahme einrichten“ |
| New recording (`/live`) | `heading` „Neue Aufnahme“, `button` „Aufnahme starten“, `radio`s „Mikrofon“, „Systemaudio“, „Beides gemischt“, `combobox` „Mikrofon“, `switch`es „An das Einverständnis erinnern“ (with system audio), „Aufnahme speichern“; `group` „Gehört als“ with „Im Text steht“, „Mein Wort“, „Hinzufügen“ |
| Live recording (`/live?aufnahme=<id>`) | head of an opened recording, `log` „Text der Aufnahme“; while it runs `group` „Aufnahme“ with `button` „Beenden“. Once its full transcript is there, the editor takes over |
| Recording (every page) | `dialog` „Sind alle mit der Aufnahme einverstanden?“ before system audio is recorded, `dialog` „Aufnahme benennen“ with „Name“ after the end |
| Options | `dialog` „Optionen ändern“ or „# Dateien transkribieren“ with `combobox` „Sprecher“, „Sprachen“, „Erkennung“, for images „Texterkennung“ |
| Einstellungen | „Voreinstellung“, „Threads“, `switch` „Sofort mit diesen Vorgaben starten“, `status` „Gespeichert.“, `region` „Datenordner“ und „Über Transcribe“, was man selten braucht unter „Details“; `region` „Gespeicherte Anfragen“ with a `listitem` per request of a program, which opens a `dialog` with `region` „Anfrage und Antwort“ |
| Modelle | `list` „Modelle“ mit einem `listitem` je Paket („Spracherkennung“, „Text in Bildern“, „Sprachmodell“): Zustand und Größe, `button` „<Paket> herunterladen“, „Download von <Paket> abbrechen“, „<Paket> entfernen“ (dann ein `dialog` mit „Behalten“ und „Entfernen“), „Details“ mit `list` „Teile von <Paket>“; ein gescheiterter Download als `link` „Download fehlgeschlagen: <Paket>“ in der Seitenleiste |
| Erster Start | anstelle der Bibliothek „Willkommen bei Transcribe“, `checkbox`en „Spracherkennung …“, „Text in Bildern …“, „Grafikkarte …“, `button` „<Größe> herunterladen“ oder „Ohne Download weiter“ |

Gespeichertes prüfen die Tests in den Dateien des Datenordners (`_annotations.json`, `_final.json`,
`settings.json`); deren Format gehört zur unveränderten API.
