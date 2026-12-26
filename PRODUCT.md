# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Archiv- und Sammlungsteams** in Museen: korrigieren regelmäßig und lange am Stück Transkripte von Audioaufnahmen (Zeitzeugen-Interviews, Rundgänge, Gespräche, Bühnenmitschnitte).
- **Ehrenamtliche**: korrigieren gelegentlich, ohne technisches Vorwissen, oft ältere Menschen.
- **Forschende und Kurator:innen**: lesen, hören, suchen Stellen, zitieren und markieren; korrigieren eher wenig.

Alle arbeiten am Schreibtisch, hören dabei die Aufnahme und lesen mit.

## Product Purpose

Aus Audioaufnahmen im Museumskontext automatisch ein lesbares, zeitgenaues Transkript mit Sprechern, Sprachen und Geräusch-Markern erzeugen und es Menschen leicht machen, es dort zu korrigieren, wo die Maschine scheitert (Mundart, Plattdeutsch, Namen, Fremdsprache, Gesang). Erfolg heißt: Das Ergebnis liest sich für einen Menschen richtig, und jede menschliche Korrektur bleibt erhalten und wird zur Referenz.

## Positioning

Starke Automatik ohne Zutun, gekoppelt an eine Korrekturschicht, die von der Maschine getrennt bleibt: Neu berechnen überschreibt nie menschliche Arbeit, und korrigierte Passagen werden zu echten Referenztranskripten für Bewertung und späteres Training.

## Operating Context

- Go-App „Transcribe by Moliri“ (`cmd/transcribe`, portable Windows-EXE mit eingebetteter Oberfläche); läuft lokal bzw. auf einem CPU-vServer, Oberfläche im Browser bzw. App-Fenster als SvelteKit-Oberfläche aus `frontend/`.
- Structure: a sidebar stands beside every page and is the only navigation: Record, Search, the sections of the library (everything, Live, connected folders, tags, the trash), what is at work, Settings. The library is the start page. The library is one list by day of recordings, images and what was recorded or dictated live. Search (Ctrl+K) finds names, tags, speakers and everything said or written in any recording or image, and opens it at that place. Record starts and stops on every page; afterwards the recording gets its name and is transcribed in full by itself. The editor (a transcript), the page of an image, that of a recording without a transcript and that of a live recording are no places of their own: they are an opened recording, named in the address, and lead back to the same place in the section one came from. In a narrow window the sidebar opens over the page. What just happened is said by one notice at the bottom.
- Pipeline in Go (`pipeline`, einmalig per `cmd/tx`) mit `--speakers`, `--language`, `--quality` und Presets (auto, interview, gespraech, vortrag, musik), die nur die Sprecherzahl festlegen; die Oberfläche bietet deshalb nur Sprecher und Sprachen an.
- Ergebnisse je Aufnahme in `results/<datei>/`: `_machine.json` (Maschine), `_annotations.json` (Menschen), `_final.json` (zusammengeführt), Versionen in `_annotations_history/`.
- Material: lange Aufnahmen (bis über 75 Minuten), Mundart, Plattdeutsch, mehrsprachige Passagen, Musik und Applaus.

## Capabilities and Constraints

- Öffentlich als freie Software unter der Mozilla Public License 2.0 (Repo `github.com/moliri-app/transcribe`); Drittkomponenten und Modelle mit Lizenz und Namensnennung in `NOTICE`.
- Oberflächensprachen wie in Moliri: Deutsch, Englisch, Spanisch, Französisch, Japanisch, Ukrainisch, Griechisch (Einstellungen › System › Sprache; sonst die Sprache von Windows).
- Models come as three packages (speech, text in images, language model), each with its size, downloaded and removed on its own; the first start asks what to download before anything is loaded. Nothing needs to be installed.
- Images are read automatically by whichever engine reads them best (print and photographs PP-OCR; Fraktur, Cyrillic and Greek Tesseract); the choice is open in the settings.
- Library: name and tag recordings and move them to the trash, one or many in one request, without touching the file (`library.json` in the data folder); so also in connected folders, where Transcribe deletes nothing. Only what lies in the data folder can be deleted, from the trash and after a question. It holds up to 20,000 files of connected folders and says when there are more.
- Files that are added are transcribed at once with the defaults of the settings; the options can be changed afterwards, also while it runs. Asking first is a choice in the settings.
- Bibliothek: jede Aufnahme, mit Transkript oder ohne, aus der Liste anhören, in der Vorschau daneben lesen; ihre Details (Dateiname, Ort, Größe, Länge, Aufnahme-, Erstellungs- und Änderungsdatum, Format, Ton, Bild) in einem Dialog (GET /api/fileinfo).
- Korrekturen: Sprecher benennen, zusammenlegen, Sprache pro Sprecher oder Stelle, Text ersetzen und einfügen, automatisch gespeichert, rückgängig machbar.
- Clips: Stellen mit Titel und Schlagworten markieren, einzeln oder nacheinander abspielen, einzeln oder als Zusammenschnitt exportieren (Audio, Video, Text). Das Transkript geht als Text, Untertitel (VTT) oder HTML hinaus.
- Oberfläche mit Build-Schritt: SvelteKit (Svelte 5, `adapter-static`) in `frontend/`, `pnpm build` schreibt nach `web/dist`, das per `go:embed` in die Binärdatei kommt; `build.ps1` baut erst das Frontend, dann Go. Die HTTP-API ist dieselbe wie zur Zeit der statischen Seiten.

## Brand Commitments

Moliri-Look: Name „Transcribe by Moliri“ in Seitenleiste und Fenstertitel, Moliri-Tokens (Schrift, Grautöne, Radien; das Grün als dunkle Tanne, siehe DESIGN.md) und, wo sinnvoll, dieselben Komponenten wie Moliri. Kein Haus-Design eines Museums: Das Werkzeug soll für viele Häuser taugen. Wo Moliris Gestaltung kleiner oder kontrastärmer ist als die Pflichten unter „Accessibility & Inclusion“, gewinnen diese.

## Evidence on Hand

Testaufnahmen im lokalen Datenordner, nicht im Repo (Radiobeitrag mit schwäbischen O-Tönen, Kabarett-Mitschnitt, KI-Diskussion, Podcast, Zeitzeugen-Rundgänge Papierfabrik, gelesener Artikel). Im Repo liegt nur das gestellte, synthetisch gesprochene Interview in `e2e/testdata/` für die Oberflächentests. Keine Nutzerstudien, keine echten Referenztranskripte bisher.

## Product Principles

1. Die Aufnahme ist die Wahrheit: Hören und Mitlesen stehen im Zentrum, alles andere unterstützt das.
2. Menschliche Arbeit geht nie verloren und gewinnt immer gegen die Maschine.
3. Unsicherheit zeigen statt verstecken: wo die Maschine zweifelt, soll man es sehen und schnell hinkommen.
4. Für Gelegenheitsnutzer verständlich, für Vielnutzer schnell.

## Accessibility & Inclusion

Ehrenamtliche, oft ältere Nutzer: gut lesbare Schriftgrößen, ausreichender Kontrast, große Klickziele, keine Funktionen nur per Tastenkürzel oder nur per Hover.
