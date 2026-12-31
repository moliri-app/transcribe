# Transcribe by Moliri

Transcribe by Moliri macht aus Audioaufnahmen ein lesbares, zeitgenaues Transkript mit Sprechern,
Sprachen und Geräusch-Markern und hilft dabei, es dort zu korrigieren, wo die Maschine scheitert:
Mundart, Plattdeutsch, Namen, Fremdsprache, Gesang. Gedacht ist es für Archiv- und Sammlungsteams,
Ehrenamtliche und Forschende in Museen, die Zeitzeugen-Interviews, Rundgänge oder Mitschnitte
erschließen.

- **Läuft lokal.** Eine portable Windows-EXE mit eingebauter Oberfläche; die Aufnahmen verlassen den
  Rechner nicht.
- **Korrekturen bleiben erhalten.** Menschliche Korrekturen liegen getrennt vom Maschinenergebnis.
  Neu berechnen überschreibt sie nie.
- **Hören und Mitlesen.** Der Editor spielt die Aufnahme ab und markiert die gesprochene Stelle; Sprecher
  benennen und zusammenlegen, Text ersetzen, Clips markieren und exportieren.
- **Wiederfinden.** Eine Suche (Strg+K) über Namen, Schlagworte, Sprecher und alles Gesagte, auch in
  Live-Aufnahmen und im Text von Bildern; ein Treffer öffnet die Aufnahme an der Stelle.
- **Weiterverwenden.** Das Transkript geht mit Sprechern und Korrekturen als Word-Datei, Text, Markdown,
  Untertitel (SRT, VTT) oder HTML hinaus.

Die Oberfläche spricht die Sprachen von Moliri: Deutsch, Englisch, Spanisch, Französisch, Japanisch,
Ukrainisch und Griechisch (Einstellungen › System › Sprache; ohne Wahl die Sprache von Windows).

## Download

Die fertige Windows-EXE gibt es unter
[Releases](https://github.com/moliri-app/transcribe/releases). Sie braucht keine Installation: in einen
Ordner legen und starten. Die Daten, also Aufnahmen (`audio/`), Ergebnisse (`results/`), Modelle
(`models/`) und Einstellungen, liegen im Benutzerprofil unter `%LOCALAPPDATA%\Transcribe by Moliri`,
nicht neben der EXE: Die EXE lässt sich verschieben oder ersetzen, ohne dass etwas verloren geht oder
die Modelle neu geladen werden. In den Einstellungen (System › Datenordner) lässt sich ein anderer
Ort wählen, etwa ein Laufwerk mit mehr Platz; die App zieht die Daten dann dorthin um und startet neu.
Hatte eine frühere Version die Daten noch in `data/` neben der EXE, bleiben sie dort, bis man sie in
den Einstellungen umzieht.

Beim ersten Start fragt die App auf einer Seite, was sie aus dem Internet laden soll, und nennt die
Größe: die **Spracherkennung** (etwa 1,1 GB) und **Text in Bildern** (etwa 100 MB), mit einer
NVIDIA-Karte dazu, was sie dafür braucht (bis 1 GB). Vorher lädt sie nichts. Aufnahmen kann man schon
hinzufügen, während es lädt; wie weit der Download ist, steht in der Seitenleiste. Danach arbeitet
die App ohne Internet.

Unter **Einstellungen › Modelle** stehen die drei Pakete Spracherkennung, Text in Bildern und
Sprachmodell (4,7 GB, nur für die Suche in eigenen Worten in Moliri) mit Zustand, Größe und dem
freien Platz auf dem Datenträger. Jedes lässt sich herunterladen und wieder entfernen; ein entferntes
Paket kommt nicht von selbst zurück. Aufnahmen und Texte bleiben dabei erhalten. Unter „Details“
stehen die Teile eines Pakets mit ihren Pfaden und die Wahl des Modells. Was selten gebraucht wird,
lädt die App erst bei Bedarf, etwa das größere Modell für Fremdsprachen (560 MB).

Bei „Text in Bildern“ steht unter „Details“ ein Extra: **OCRia nano** von LlamaIndex (28 MB), das
Schreibmaschine und Frakturdruck sehr gut liest, Handschrift schlecht, Griechisch und Japanisch nicht.
Es ist kein Open Source: Seine Lizenz erlaubt es kostenlos für Forschung, privat und in Organisationen
mit höchstens 2 Millionen Dollar Einnahmen im Jahr und höchstens 2 Millionen Dollar Kapital, nicht in
Produkten, die mit LlamaIndex konkurrieren. Vor dem Download zeigt die App diese Bedingungen und merkt
sich die Zustimmung mit Datum und Fassung der Lizenz. „Automatisch“ nimmt es nie, und andere Programme
bekommen es nicht. Entfernen lässt es sich, ohne dass sich sonst etwas ändert.

Beim Start und danach einmal am Tag fragt die App bei GitHub nach, ob es ein neueres Release gibt.
Wenn ja, zeigt sie es in der Seitenleiste, in den Einstellungen („Über Transcribe“) und im Menü des
Symbols im Infobereich. Erst ein Klick auf „Jetzt aktualisieren“ lädt die neue EXE, legt sie an die
Stelle der alten (die bis zum nächsten Start als `transcribe.old.exe` daneben liegt) und startet die
App neu, sobald keine Aufträge und Aufnahmen mehr laufen. Die Daten bleiben dabei unberührt. Selbst
gebaute EXEs (`build.ps1`) fragen nie nach.

### Linux und macOS

Für Linux und macOS liegt jedem Release ein Archiv mit dem Programm `transcribe` bei:
`transcribe-linux-x64.tar.gz`, `transcribe-linux-arm64.tar.gz`, `transcribe-macos-arm64.tar.gz`
(Apple Silicon) und `transcribe-macos-x64.tar.gz` (Intel). Entpacken und im Terminal starten:

```sh
tar -xzf transcribe-linux-x64.tar.gz
./transcribe
```

Die App öffnet sich in Chrome, Edge, Chromium oder Brave als eigenes Fenster, sonst im
Standardbrowser. Die Daten liegen unter Linux in `~/.local/share/transcribe`, unter macOS in
`~/Library/Application Support/Transcribe by Moliri`. Die Erkennung und unter Linux auch FFmpeg lädt
die App nach der Frage beim ersten Start wie unter Windows; unter macOS braucht sie ein installiertes FFmpeg (`brew
install ffmpeg`). Das Entpacken der Downloads braucht `tar` mit bzip2 und xz, was Desktop-Systeme
mitbringen. Das macOS-Programm ist nicht von Apple beglaubigt: Aus dem Browser geladen, startet es
erst nach `xattr -d com.apple.quarantine transcribe`. Symbol im Infobereich, Diktat per Tastenkürzel
und die Aktualisierung aus der App gibt es nur unter Windows; ein neues Release lädt man hier selbst.

### Erkennung über eine API

In den **Einstellungen** unter „Erkennung“ lässt sich statt der Modelle auf dem Rechner ein Dienst
über seine API nutzen:

- **Nur auf diesem Rechner**: wie bisher, keine Aufnahme verlässt den Rechner.
- **Nur über eine API**: Aufnahmen gehen zur Erkennung an den Dienst. Die App lädt dann keine
  Modelle, nur FFmpeg.
- **Beides**: je eine Vorgabe für Live und Diktieren und für ganze Aufnahmen; mit „Optionen
  ändern“ lässt sich je Aufnahme etwas anderes wählen.

Zur Wahl stehen Dienste mit der OpenAI-kompatiblen Schnittstelle (`/v1/audio/transcriptions`:
OpenAI, Groq, Mistral oder ein eigener Server wie Speaches oder LocalAI, auch im eigenen Netz) und
ElevenLabs (Scribe). Adresse, Modell und Schlüssel lassen sich anpassen. Die OpenAI-kompatible
Schnittstelle unterscheidet keine Sprecher und bekommt lange Aufnahmen in Stücken von höchstens zehn
Minuten; live geht jede Äußerung nach einer Sprechpause einzeln hin. ElevenLabs unterscheidet
Sprecher, erkennt Geräusche wie Lachen und zeigt live den Text schon beim Sprechen.

Der Schlüssel liegt in `settings.json` im Datenordner. Für Tests gibt es einen Nachbau beider
Schnittstellen in `internal/sttapi/sttapitest` (`pnpm start --api` in `e2e/`).

## Starten

```powershell
.\transcribe.exe
```

Die App startet einen lokalen Server auf `http://localhost:31765` (ist der Port belegt, auf einem
freien) und öffnet die Oberfläche in einem eigenen Fenster (Edge, Chrome oder Brave im App-Modus, sonst der Standardbrowser).

| Option | Bedeutung |
| --- | --- |
| `--data <ordner>` | Datenordner statt des in den Einstellungen gewählten (auch über `TRANSCRIBE_DATA`); er lässt sich dann nicht in der App umziehen |
| `--port <zahl>` | anderer Port als 31765 |
| `--no-browser` | kein Fenster öffnen, nur den Server starten |
| `--background` | ohne Fenster starten, nur mit dem Symbol im Infobereich (so startet der Autostart) |
| `--threads <zahl>` | Threads für Aufträge ohne eigene Zahl (sonst etwa einer je Prozessorkern) |

Die Startseite ist die **Bibliothek**: eine Liste aller Aufnahmen und Bilder, nach Tagen geordnet, mit
den ersten Worten jedes Textes; ein Klick öffnet die Aufnahme. Dateien, die du irgendwo ins Fenster
ziehst, transkribiert die App sofort. **Optionen ändern** im Hinweis danach (oder im Menü der Zeile)
wählt Sprecher und Sprachen anders, auch während es schon läuft; wer lieber vorher gefragt wird, stellt
das in den Einstellungen unter „Neue Aufnahmen“ ein. Scheitert etwas, steht in der Zeile, warum.

Was sich mit einer Aufnahme tun lässt, steht im Menü hinter „…“ und an der rechten Maustaste. Ein Klick
auf das Symbol vorn wählt sie aus, mit Umschalt einen ganzen Bereich, mit Strg+A alles; unten steht dann,
was mit allen zugleich geht. Neben der Liste lässt sich eine **Vorschau** einschalten. Der
**Papierkorb** löscht nichts von selbst: Von dort kommt alles zurück, bis du ihn leerst.

**Pausieren** hält die Transkriptionen an, damit der Rechner frei für anderes ist: Die laufende bleibt
an ihrer Stelle stehen, mit ihren Modellen im Arbeitsspeicher, die wartenden beginnen nicht.
**Fortsetzen** macht dort weiter. Die Pause hält auch über einen Neustart, die unterbrochene
Transkription beginnt dann von vorn. Während einer Live-Transkription (Aufnehmen, Diktieren oder ein
anderes Programm über die Live-API) pausieren die Transkriptionen von selbst und gehen danach weiter,
damit die Live-Anfrage den Rechner zuerst hat.

Unter Windows zeigt die App ein Symbol im Infobereich der Taskleiste: Ein Klick öffnet das Fenster,
ein Rechtsklick zeigt „Einstellungen“ und „Beenden“, das mit der App auch ihre Fenster schließt.
Läuft die App schon, holt ein zweiter Start ihr offenes Fenster nach vorn (auch ein minimiertes) und
öffnet nur dann eins, wenn keins offen ist.

### Ordner verbinden

Die Seitenleiste links steht auf jeder Seite. Sie führt zu allen Aufnahmen, zu Live, zu den
verbundenen Ordnern, zu den Schlagworten und zum Papierkorb; in einem schmalen Fenster öffnet sie sich über „Menü“.
Ins Fenster gezogene oder hinzugefügte Aufnahmen kopiert die App in ihren Datenordner. Das Plus neben
„Ordner“ verbindet dagegen einen Ordner (auswählen oder seinen Pfad einfügen); alle Aufnahmen darin und in seinen Unterordnern stehen dann in der Bibliothek, ohne kopiert zu werden, und neue
kommen von selbst dazu. Liegen neben der EXE Aufnahmen, schlägt die Bibliothek vor, diesen Ordner zu
verbinden. Trennen (im Menü neben dem Namen des Ordners) nimmt einen Ordner nur aus der Bibliothek;
Transcribe löscht darin nie etwas. Bis zu 20.000 Dateien aus verbundenen Ordnern nimmt die Bibliothek
auf; liegen in einem mehr, steht das dort.

Das Transkript einer Aufnahme aus einem verbundenen Ordner legt die App außerdem als Datei daneben
(`Interview.mp3.transcribe.json`, mit Korrekturen und Clips), und liest beim Laden, was dort liegt.
So arbeiten mehrere Menschen über einen geteilten Ordner (etwa Nextcloud) an denselben Transkripten.
Abschalten lässt sich das in den **Einstellungen** unter „Transkribieren › Verbundene Ordner“. Das Format steht in
[docs/sidecar.md](docs/sidecar.md).

### Stimmen wiedererkennen

Hat ein Sprecher im Editor einen Namen, merkt sich die App mit **Diese Stimme merken** (im Dialog am
Sprechernamen), wie er klingt. In neuen Transkripten vergleicht sie die Stimmen und schlägt den Namen
vor („Klingt wie Anna Berger“); von selbst setzt sie nie einen. Sie schlägt nur vor, wenn sie sich
sicher ist, und braucht dafür mindestens zehn Sekunden Sprache. Klingt jemand am Telefon anders als
im Raum, lernt sie die Stimme aus einer zweiten Aufnahme dazu. Die Stimmprofile sind persönliche
Daten: Sie liegen nur in `voices.json` im Datenordner, nie in einem Transkript, neben einer Aufnahme
im geteilten Ordner, in einem Export oder in der API für Programme. In den **Einstellungen** unter
„Transkribieren › Gemerkte Stimmen“ lassen sie sich einzeln oder alle löschen. Wie sicher der
Vergleich ist, steht in [docs/voices.md](docs/voices.md).

### Zusammenfassen

**Zusammenfassen** über einem Transkript, im Editor und in der Vorschau neben der Liste, lässt ein
Sprachmodell eine Zusammenfassung schreiben: worum es ging, die wichtigsten Punkte und, wo es welche
gibt, Entscheidungen und nächste Schritte. Sie entsteht nur auf Wunsch, auch bei stundenlangen
Aufnahmen, und ersetzt das Transkript nie. Ändert sich danach der Text oder ein Name, sagt die Seite,
dass die Zusammenfassung nicht mehr aktuell ist. Im Export steht sie vor dem Transkript, mit Modell
und Datum. Ein Sprachmodell kann sich irren, gerade darin, wer was übernimmt; es gilt der Text
darunter.

Das Modell läuft auf dem Rechner und kommt mit dem Paket „Sprachmodell“ (**Einstellungen ›
Modelle**), das auch Moliris Filter beantwortet; der Text verlässt den Rechner nicht. Mit einer
NVIDIA-Grafikkarte dauert eine Zusammenfassung etwa eine Minute, auf dem Prozessor eines Laptops
einige Minuten, bei einer Stunde Gespräch rund eine halbe Stunde. Wer einen eigenen Server mit
OpenAI-kompatibler Schnittstelle hat (Ollama, LM Studio, llama.cpp), trägt ihn dort unter
„Zusammenfassungen“ ein; der Text geht dann an ihn. Wie es gemacht ist, steht in
[docs/summaries.md](docs/summaries.md), der Vergleich der Modelle in
[docs/summary-models.md](docs/summary-models.md).

### Mit Windows starten, im Hintergrund weiterlaufen

In den **Einstellungen** unter „Programme › Im Hintergrund“:

- **Im Hintergrund bereit** (anfangs an): Andere Programme dürfen die Live-API nutzen, und die
  Erkennung bleibt geladen, damit alles sofort startet (etwa 1 GB Arbeitsspeicher). Aus werden
  Programme abgewiesen, und nichts bleibt geladen; von Hand aufnehmen und diktieren geht trotzdem,
  es lädt die Erkennung dann beim Start.

- **Mit Windows starten** trägt die App für den angemeldeten Benutzer in den Autostart ein
  (`HKCU\…\CurrentVersion\Run`, ohne Administratorrechte; im Task-Manager unter „Autostart-Apps“).
  Sie startet dann beim Anmelden ohne Fenster, mit `--background`.
- **Nach dem Schließen weiterlaufen**: Schließt man das Fenster, bleibt die App im
  Infobereich und nimmt weiter Aufträge und Live-Anfragen an. Sonst beendet sie sich, sobald kein
  Auftrag und keine Live-Transkription mehr läuft.

Ein Windows-Dienst ist das bewusst nicht: Dienste laufen ohne angemeldeten Benutzer, ohne Symbol in
der Taskleiste, ohne Fenster und ohne Zugriff aufs Mikrofon.

## Live-Transkription

**Aufnehmen** in der Seitenleiste macht auf jeder Seite aus Sprache sofort Text: übers Mikrofon, den
Systemton (was der Rechner abspielt, etwa die anderen in einem Online-Meeting) oder beides gemischt.
Was aufgenommen wird, steht unter **Live** bei „Aufnahme einrichten“. Ist der Systemton dabei,
erinnert die App vorher daran, alle um ihr Einverständnis zu bitten; das lässt sich abschalten. Nach
dem Beenden schlägt sie einen Namen aus Datum und ersten Worten vor, und wurde der Ton gespeichert,
startet die vollständige Transkription mit Sprechern von selbst. Alle Live-Aufnahmen und Diktate
stehen in der Bibliothek, mit Namen, Schlagworten und Papierkorb wie jede andere Aufnahme.

Am besten ist die gesprochene Sprache dort eingestellt; sonst erkennt die App sie nach den ersten
Sekunden selbst, auch wenn sie zwischendurch wechselt. Das Modell einer Sprache (rund 35 MB) lädt sie
beim ersten Mal.

Schreibt der Live-Text einen Namen oder Fachbegriff immer wieder falsch, hilft „Meine Stimme“ in den
**Einstellungen**: Unter „Meine Wörter“ steht, wie er geschrieben wird, unter „Gehört als“, was
stattdessen ankommt.

Auch andere Programme können Transcribe zuhören lassen. Sie öffnen `ws://localhost:31765/api/live` (Moliri trägt dafür nur
`http://localhost:31765` ein) und schicken entweder selbst Ton, oder lassen Transcribe mithören und
bekommen den Text laufend zurück. Gesprochenes aus Programmen steht unter Live. Adresse, Erlaubnisse und alle anderen Anfragen (gelesene Bilder, das Sprachmodell)
stehen in den **Einstellungen** unter „Programme“. Das Protokoll steht in
[docs/live-api.md](docs/live-api.md).

Programme auf diesem Rechner dürfen Transcribe immer nutzen, Webseiten von anderen Adressen erst,
wenn man sie erlaubt. Versucht es eine, fragt Transcribe auf der Seite, die gerade offen ist; ist
kein Fenster zu sehen, meldet es sich mit einer Benachrichtigung am Symbol im Infobereich, ein Klick
darauf zeigt die Anfrage. Startet Transcribe nicht mit Windows, schlägt es dabei vor, das und das
Weiterlaufen im Hintergrund einzuschalten, damit Programme es immer erreichen.

Der Schalter **Im Hintergrund bereit** in den Einstellungen unter „Programme“ hält
die Erkennung geladen und lässt Programme zu, solange er an ist (so ist es anfangs): Eine Aufnahme
beginnt dann sofort, ohne Ladezeit, und belegt dafür etwa 1 GB Arbeitsspeicher. Aus werden Programme
abgewiesen, und nichts bleibt geladen; von Hand aufnehmen geht immer. Ein gewähltes Mikrofon nimmt
die App unter Windows über WASAPI auf, auch ein Bluetooth-Headset liefert so nach etwa einer Sekunde
Ton. Eine gespeicherte Aufnahme lässt sich neben ihrem Text abspielen; ein Klick auf die Zeit eines
Satzes spielt ab dort.

### Texterkennung für andere Programme

Programme wie Moliri lassen Transcribe auch den Text von Bildern lesen (OCR): `POST
http://localhost:31765/api/ocr` mit dem Bild, zurück kommen Zeilen und Wörter mit ihrer Lage im Bild.
Webseiten brauchen dieselbe Erlaubnis wie für die Live-Transkription. Ohne eine andere Wahl nimmt
Transcribe für jedes Bild die Erkennung, die es am besten liest: PP-OCR für Druck, Schreibmaschine,
Handschrift und Fotos, Tesseract für Fraktur, Kyrillisch und Griechisch. Dass eine Seite in Fraktur
gesetzt ist, merkt es selbst und liest sie dann noch einmal. Tesseract wird nicht mitgeliefert: Unter Windows lädt die App es beim ersten Lesen
herunter (etwa 6 MB, dazu je Sprache 2–11 MB), unter Linux und macOS liest das installierte
`tesseract`. Als zweite Erkennung liest PP-OCR (PP-OCRv6 small) gedruckte lateinische Schrift genauer,
auch Handschrift und fotografierte Seiten besser, auf der Grafikkarte noch schneller; seine Modelle
(31 MB) kommen ebenfalls erst beim ersten Lesen. Fotografierte Seiten dreht es vorher aufrecht und
entzerrt sie, wenn sie gewölbt, schräg oder auf einem Tisch liegend aufgenommen sind (zwei weitere
Modelle, 38 MB); saubere Scans liest es, wie sie sind. Fragt ein Programm nach der Struktur der Seite
(`structure=1`), findet PP-OCR mit zwei weiteren Modellen (145 MB, beim ersten Mal geladen) ihre
Regionen (Text, Überschrift, Tabelle, Bild, Kopf- und Fußzeile) samt Lesereihenfolge und die Zellen
ihrer Tabellen; zwei Spalten nebeneinander liest es dann nacheinander statt quer. Kyrillische,
griechische und japanische Schrift (auch senkrecht) liest es mit eigenen Modellen, die beim ersten
Lesen einer solchen Seite kommen (je 8 MB); Japanisch deutlich besser als Tesseract. In den
Einstellungen lässt sich stattdessen
PP-OCRv5 (13 MB) oder PP-OCRv6 tiny oder medium wählen. Unter Windows liest auf
Wunsch auch die Texterkennung von Windows selbst, mit den dort installierten Sprachen: sofort da und
sehr schnell, aber ohne Fraktur und Handschrift. Mit einem eigenen Schlüssel liest außerdem ein
KI-Dienst (OpenAI, Anthropic, Google Gemini, Mistral, OCRia 1.7 von LlamaIndex oder ein eigener
Server wie Ollama), auch Handschrift; das Bild geht dann an den Dienst. Bei OCRia 1.7 sagt die App vor
dem Einrichten, was es kostet und dass Bilder dort 48 Stunden bleiben; voreingestellt ist die Region EU. Er liest nur, wenn ein Programm ihn nennt oder er in
den Einstellungen als Vorgabe für Programme gewählt ist, nie von selbst; sein Schlüssel ist ein
anderer als der für die Sprache und liegt ebenfalls nur in `settings.json`. Ausprobieren und
einrichten lässt sich alles unter **Einstellungen › Text in Bildern**. Das Protokoll steht in
[docs/ocr-api.md](docs/ocr-api.md).

### Suche nach Bedeutung für Moliri

Moliris Feldauswahl findet Felder auch nach ihrer Bedeutung („Künstler“ findet *Urheber*), mit dem
Sprachmodell EmbeddingGemma. Statt es in jeden Browser zu laden, kann Moliri Transcribe rechnen
lassen: `POST http://localhost:31765/api/embed` mit Texten, zurück kommen ihre Vektoren, dieselben
wie im Browser. Das Modell (295 MB) kommt erst, wenn Moliri oder die Einstellungen danach fragen,
und rechnet auf dem Prozessor, etwa eine Zehntelsekunde je Suchwort; geladen belegt es rund 1,4 GB
Arbeitsspeicher und gibt sie nach einer Viertelstunde ohne Anfrage wieder frei. Webseiten brauchen
dieselbe Erlaubnis wie für die Texterkennung. Das Protokoll steht in
[docs/embed-api.md](docs/embed-api.md).

### Filter in eigenen Worten für Moliri

Moliris Detailsuche macht aus einem Satz wie „Gemälde nach 1900 ohne Standort“ die Bedingungen
eines Filters. Statt das KI-Konto der Instanz zu fragen, kann Moliri Transcribe fragen: Ein
Sprachmodell auf dem Rechner (Gemma 4 E4B auf dem Server-Programm von llama.cpp, dasselbe, das
Aufnahmen zusammenfasst) liest den Satz und
den Feldkatalog des Projekts, beides verlässt den Rechner nicht. Modell und Programm (zusammen
5,2 GB) kommen erst, wenn Moliri oder die Einstellungen danach fragen. Auf dem Prozessor eines
Laptops dauert die erste Frage zu einem Projekt zwei bis fünf Minuten, jede weitere etwa eine halbe bis
eine Minute, weil das Modell den gelesenen Feldkatalog behält, auch über einen Neustart. Mit einer
NVIDIA-Grafikkarte läuft das Modell auf ihr (llama.cpp für CUDA, gut 0,6 GB dazu): auf einer RTX
A3000 im Laptop 10 bis 25 s für die erste Frage, 2 bis 3 s für jede weitere. Andere Grafikkarten, auch die
in Intel- und AMD-Prozessoren eingebauten, nutzt das Modell über Vulkan, wenn eine Messung beim
ersten Start zeigt, dass sie schneller sind als der Prozessor. Die Frage
läuft im Hintergrund, Moliri zeigt, wie weit sie ist. Geladen belegt das Modell rund 4 bis 7 GB
Arbeitsspeicher und gibt sie nach einer Viertelstunde ohne Frage wieder frei. Webseiten brauchen
dieselbe Erlaubnis wie für die Texterkennung. Das Protokoll steht in
[docs/filter-api.md](docs/filter-api.md).

### Diktieren in jedem Programm

Unter Windows diktiert man mit einem Tastenkürzel in jedes Programm: **Strg + Alt + Leertaste**
drücken und sprechen, dann noch einmal drücken. Transcribe schreibt das Gesagte dorthin, wo der
Cursor steht, und legt es außerdem in die Zwischenablage. **Esc** bricht ab. Ein kleines Fenster
über der Taskleiste zeigt wie ein Untertitel, dass Transcribe zuhört und was es schon verstanden
hat; ein Klick darauf öffnet das Diktat auf der Seite Live. Diktiert wird mit dem Mikrofon und der
Sprache der Seite Live; jedes Diktat steht danach auch dort.

In den **Einstellungen** unter „Diktieren in jedem Programm“ lässt sich ein anderes Kürzel wählen
(Strg + Umschalt + Leertaste, Strg + Alt + D) oder es ausschalten. Zwei Schalter bestimmen, wohin
der Text geht: „Am Cursor einfügen“ und „In die Zwischenablage“. Mit beiden wird über Strg + V
eingefügt; nur mit dem ersten tippt Transcribe den Text ein und lässt die Zwischenablage, wie sie
war; sind beide aus, bleibt das Diktat nur im Fenster und auf der Seite Live, als Notiz oder zum
Kopieren von Hand. Das Kürzel wirkt, solange Transcribe mit seinem Symbol im Infobereich
läuft, also auch im Hintergrund oder nach dem Autostart. In Programme, die als Administrator laufen,
kann Windows nicht einfügen lassen; dort liegt der Text in der Zwischenablage.

`cmd/tx` ist ein Kommandozeilenprogramm, das die Erkennung einmal auf einer Datei laufen lässt, ohne
Server: `go run ./cmd/tx -data <ordner> <datei in ordner/audio>`.

## Bauen

Voraussetzungen sind [Go](https://go.dev/dl/) 1.25 oder neuer und [Node](https://nodejs.org/) mit
[pnpm](https://pnpm.io/) für die Oberfläche. Es braucht keinen C-Compiler; die Erkennungsbibliothek
wird zur Laufzeit geladen.

```powershell
.uild.ps1                     # baut die Oberfläche (frontend/ -> web/dist), dann transcribe.exe
go test ./...                   # Tests
go run ./cmd/transcribe         # direkt starten, mit Konsolenausgabe
```

Auf Linux und macOS baut `go build ./cmd/transcribe` ein Programm für die jeweilige Plattform (vorher
`pnpm build` in `frontend/`).

Ein Tag `v*` baut über die GitHub-Action `.github/workflows/release.yml` Oberfläche, Windows-EXE und
die Programme für Linux und macOS und hängt sie an den Release des Tags. Von Hand gestartet (Actions →
Release → Run workflow, mit einem vorhandenen Tag) baut sie nur die Linux- und macOS-Programme dieses
Tags und legt sie seinem Release bei.

### Die Erkennung als Go-Modul

Die Erkennung selbst (die Engine) liegt in Paketen des Moduls `github.com/moliri-app/transcribe`, die
andere Programme importieren können. Moliris Server-Dienst nimmt sie so, fest auf eine Version
(`go get github.com/moliri-app/transcribe@vX.Y.Z`, dann `go mod vendor`).

| Paket | Inhalt |
|---|---|
| `pipeline` | eine Aufnahme erkennen: Geräusche, Sprecher, Text, Korrekturen (`Runner.Run`); Stellen neu erkennen (`Retranscribe`); Live-Streams (`OpenLive`); Stimmprofile, nur auf Anfrage (`Profiles`) |
| `annotate` | die Korrekturen auf das Maschinenergebnis legen (`Apply`) |
| `export` | Word (`.docx`), TXT, Markdown, SRT, VTT, HTML und der Text von Clips |
| `model` | die JSON-Formen (`_machine.json`, `_final.json`, `model.Result`) |
| `models` | Modelle und Laufzeit finden und laden; `Set.Offline` lädt nie nach |
| `sherpa` | sherpa-onnx über purego |
| `tinyasr` | TinyASR über purego: Live-Text, Aufnahmen in Sprachen, die Parakeet nicht kann, und welche Sprache gesprochen wird; die Bibliothek dafür liegt fertig gebaut in `tinyasr/lib` (`tinyasr/build.sh`) |
| `audio` | Dekodieren mit ffmpeg |
| `ocr`, `ort` | Texterkennung im Format 1: Tesseract als Programm, PP-OCRv6 und PP-OCRv5 über onnxruntime; Testsatz in `ocr/ocrtest` |
| `embed` | Vektoren für die Suche nach Bedeutung: EmbeddingGemma über onnxruntime, mit Gemmas Tokenizer in Go |
| `jobs` | Optionen und Fortschritt eines Auftrags |
| `stream` | was ein Live-Stream liefert, gesprochene Satzzeichen |
| `fileutil`, `proc` | Hilfen |

Diese Pakete hängen von nichts aus `internal/` ab und bauen ohne C-Compiler auch für Linux
(`CGO_ENABLED=0 GOOS=linux go build ./pipeline ./ocr/...`); `TestEngineStandsOnItsOwn` in
`pipeline` prüft beides. Was nur die App braucht (Fenster, Einstellungen, Download von GPU-Laufzeit
und ffmpeg, Mikrofon, Warteschlange, Ablage im Datenordner und dessen Ort, `internal/datadir`), liegt in `internal/`;
`internal/runner` bindet die Engine an den Datenordner und die Einstellungen.

### Oberfläche

Die Oberfläche ist eine SvelteKit-App in `frontend/`. `pnpm build` schreibt sie nach `web/dist`, das
per `go:embed` in die EXE kommt (eingecheckt ist dort nur ein Platzhalter, damit `go build` auch ohne
Frontend-Build geht).

- **Seiten:** Welche Adressen die App ausliefert, steht in `internal/server/pages.go`; die Adressen
  der früheren statischen Seiten (`/editor.html` …) leiten dorthin weiter.
- **Entwickeln:** die EXE oder `go run ./cmd/transcribe` starten, dann in `frontend/` `pnpm dev`;
  Vite reicht `/api`, `/audio` und `/results` an `http://localhost:31765` weiter (anderer Port:
  `TRANSCRIBE_URL`).
- **Moliri-Komponenten** (Knöpfe, Schalter, Reiter, Dialoge, Stile und der Transkript-Editor) liegen
  gespiegelt unter `frontend/src/lib/moliri/` und werden nur in Moliri geändert. `pnpm sync:moliri`
  gleicht sie an, `pnpm sync:check` meldet Abweichungen; beides braucht einen Moliri-Checkout
  (`MOLIRI_SRC`). Woher der Editor seine Daten hat und wohin er speichert, sagt sein Speicher in
  `frontend/src/lib/editor/speicher.js` (die API der EXE); die Seite `/editor` verbindet beides.
- **Geöffnete Aufnahme:** Welche offen ist, steht in der Adresse: `/editor?stem=…` mit Transkript,
  `/image?stem=…` für ein Bild, `/recording?stem=…` ohne Transkript; `recordingUrl` in
  `frontend/src/lib/library/store.svelte.js` wählt die richtige.
- **Lizenzen** der mitgelieferten Pakete, Icons und Schriften zeigt die Seite `/lizenzen`; die
  Liste entsteht bei jedem Build (`pnpm licenses:generate`).

Die Oberfläche prüfen Playwright-Tests in `e2e/` (Node mit pnpm und `ffmpeg` im `PATH`):
`cd e2e; pnpm install; pnpm exec playwright install chromium; pnpm test`. `pnpm start` startet die
App mit den Testdaten zum Ausprobieren. Mehr dazu in [e2e/README.md](e2e/README.md).

## Lizenz

Der Quelltext steht unter der [Mozilla Public License 2.0](LICENSE). Drittkomponenten, Modelle und
Schriften stehen unter eigenen Lizenzen; welche das sind und welche Namensnennungen dazugehören, steht
in [NOTICE](NOTICE).

„Moliri“ und „Transcribe by Moliri“ sind Namen von Moliri. Die MPL gibt keine Rechte an ihnen: Wer
den Code weitergibt oder verändert, darf das gern tun, aber unter eigenem Namen.
