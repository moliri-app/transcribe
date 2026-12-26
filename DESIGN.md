---
name: Transcribe by Moliri
description: A broadcast script as a tool of the system. Paper with fine edges on mist, ink for the one filled button, fir green for what runs or is chosen, the red pencil for the human hand.
colors:
  ink: "hsl(210 4% 11%)"
  paper: "hsl(0 0% 98%)"
  mist: "hsl(156 12% 92%)"
  slate: "hsl(190 12% 61%)"
  ink-2: "hsl(195 9% 38%)"
  ink-3: "hsl(195 9% 41%)"
  rule-2: "hsl(190 12% 80%)"
  focus: "hsl(190 100% 35%)"
  signal: "hsl(158 48% 24%)"
  signal-on-ink: "hsl(156 36% 66%)"
  marker: "hsl(156 42% 78%)"
  found: "hsl(48 95% 77%)"
  signal-soft: "hsl(152 32% 91%)"
  signal-text: "hsl(158 55% 24%)"
  chosen: "hsl(156 24% 86%)"
  edge: "hsl(195 8% 52%)"
  line: "hsl(180 9% 84%)"
  red: "hsl(354 76% 40%)"
  red-soft: "hsl(360 76% 95%)"
  red-on-ink: "hsl(358 76% 70%)"
  blue: "hsl(215 91% 45%)"
  blue-soft: "hsl(220 91% 95%)"
  blue-on-ink: "hsl(219 91% 75%)"
  doubt: "hsl(48 95% 35%)"
  doubt-on-ink: "hsl(48 95% 50%)"
  sel: "hsl(190 100% 35% / 0.14)"
  spk0: "#0b6f78"
  spk1: "#6f42c1"
  spk2: "#9a5b00"
  spk3: "#2b7a4b"
  spk4: "#93398a"
  spk5: "#5f7012"
  spk6: "#8a5a3c"
  spk7: "#434b5c"
  lang-en: "#0b6f78"
  lang-fr: "#6f42c1"
  lang-nl: "#b85c00"
  lang-it: "#2b7a4b"
  lang-es: "#8a6d00"
  lang-x: "#5c677d"
typography:
  page-title:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1.625rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  recording-title:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1.375rem"
    fontWeight: 600
    letterSpacing: "-0.01em"
  manuscript:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 400
    lineHeight: 1.75
  body:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.6
  control:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 600
  nav:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 600
  meta:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
  cue:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    letterSpacing: "0.01em"
  label-speaker:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 700
    lineHeight: 1.3
    letterSpacing: "0.08em"
  label-section:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 700
    letterSpacing: "0.08em"
  label-lane:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 600
  time-clock:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "1.0625rem"
    fontWeight: 400
    fontFeature: "tnum"
  time-mark:
    fontFamily: "'Atkinson Hyperlegible Next Variable', 'Segoe UI', system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    fontFeature: "tnum"
rounded:
  word: "3px"
  tag: "4px"
  control: "6px"
  sheet: "8px"
  float: "10px"
  round: "50%"
spacing:
  hit: "44px"
  xs: "0.25rem"
  sm: "0.5rem"
  md: "0.75rem"
  lg: "1.25rem"
  gutter: "1.75rem"
  margin-col: "10.5rem"
  text-col: "42rem"
  sidebar: "21.25rem"
  sheet-max: "1040px"
components:
  sidebar:
    backgroundColor: "{colors.mist}"
    textColor: "{colors.ink}"
    typography: "{typography.nav}"
    width: "15.5rem"
  sidebar-entry:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0 0.75rem"
    height: "{spacing.hit}"
  sidebar-entry-active:
    backgroundColor: "{colors.chosen}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
  sidebar-record:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    height: "3rem"
  notice:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.float}"
    height: "3.5rem"
  badge:
    backgroundColor: "{colors.signal}"
    textColor: "{colors.paper}"
    rounded: "{rounded.tag}"
    height: "1.5rem"
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    typography: "{typography.control}"
    rounded: "{rounded.control}"
    padding: "0.25rem 1rem"
  button-secondary:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    typography: "{typography.control}"
    rounded: "{rounded.control}"
    padding: "0.25rem 1rem"
  button-tertiary:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    typography: "{typography.control}"
    rounded: "{rounded.control}"
  button-positive:
    backgroundColor: "{colors.signal}"
    textColor: "{colors.paper}"
    rounded: "{rounded.control}"
  button-negative:
    backgroundColor: "{colors.red}"
    textColor: "{colors.paper}"
    rounded: "{rounded.control}"
  toggle-button:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    height: "{spacing.hit}"
  field:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0 0.75rem"
    height: "{spacing.hit}"
  sheet:
    backgroundColor: "{colors.paper}"
    rounded: "{rounded.sheet}"
    padding: "1.5rem 1.75rem 1.75rem"
  status-running:
    backgroundColor: "{colors.signal}"
    textColor: "{colors.paper}"
    rounded: "{rounded.tag}"
  editor-head:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    typography: "{typography.recording-title}"
  tool-bar:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
  button-play:
    backgroundColor: "{colors.signal}"
    textColor: "{colors.paper}"
    rounded: "{rounded.round}"
    size: "2.75rem"
  manuscript-sheet:
    backgroundColor: "{colors.paper}"
    rounded: "{rounded.sheet}"
    padding: "1rem 2.75rem 3rem"
    width: "{spacing.sheet-max}"
  speaker-name:
    textColor: "{colors.spk0}"
    typography: "{typography.label-speaker}"
  cue-line:
    textColor: "{colors.blue}"
    typography: "{typography.cue}"
  wordbar:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    rounded: "{rounded.bar}"
    padding: "0.3125rem"
  wordbar-play:
    backgroundColor: "{colors.signal}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    height: "{spacing.hit}"
  timeline-tip:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.paper}"
    rounded: "{rounded.tip}"
    width: "440px"
  speaker-menu:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.pop}"
    padding: "0.875rem"
    width: "19rem"
  sidebar:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    width: "{spacing.sidebar}"
---

# Design System: Transcribe by Moliri

## Overview

**Creative North Star: "The broadcast script as a tool of the system"**

### A tool of the system
Transcribe comes from Moliri and stays recognisable beside it: the same type, the same ink, paper and mist, the same parts. It is an app of its own on somebody's computer, though, and decides a few things for itself:
- **Small corners** instead of pills: 4 px tag, 6 px control, 8 px sheet, 10 px what floats. A circle is only a play button or a dot, a pill only the switch.
- **Fine edges** of 1 px instead of an ink outline of 2 to 4 px, and a hairline around a sheet instead of a wide shadow.
- **Fir green** instead of signal green: the hue of the mist, dark enough to carry paper text and to be a line on paper.
- **Weight 600 at most** (labels in capitals and speaker names aside), no letter-spacing on buttons.

The values and the rules for the mirrored parts are in `frontend/src/system.scss`; own components use its variables (`--r-control`, `--edge`, `--line`, `--chosen`, `--sheet-edge`, `--float-shadow` …). The mirrors under `lib/moliri` stay untouched.

Das Transkript bleibt ein Manuskript, an dem eine Redaktion arbeitet. Es trägt die Farben und die Schrift von Moliri: helles Papier (`paper`) liegt auf Nebelgrau (`mist`), Tinte (`ink`) ist die einzige dunkle Fläche und bleibt dem gefüllten Knopf und den schwebenden Leisten; der Rahmen um die Arbeit (die Seitenleiste) ist selbst Nebelgrau. Was gerade läuft, ist Tannengrün: der Abspielknopf, der Kopf der Zeitleiste, das gesprochene Wort, ein laufender Auftrag. Darunter liegen unverändert die redaktionellen Bedeutungen: Rotstift für die menschliche Hand, Regie-Blau für Musik und Applaus, Zweifel-Gelb für unsichere Wörter, acht Sprecherfarben.

Die Oberfläche ist dicht, aber nicht eng. Im Editor gehört jede Zeile Höhe dem Text: Titel und Stand stehen auf einer Zeile, leere Spuren der Zeitleiste entfallen, auf niedrigen Bildschirmen rücken die Spuren zusammen, das Abspielen sitzt oben im Kopf, gleich über der Zeitleiste, die es bewegt, und die seltener gebrauchten Werkzeuge (Suche, Rückgängig, Neu berechnen, Export, Bedienung) liegen in einer Leiste am unteren Rand. Der Lesetext ist groß (20 px, Zeilenhöhe 1,75), denn die Nutzer sind oft ältere Ehrenamtliche und arbeiten lange am Stück. Moliri-Komponenten werden übernommen, wo sie passen; wo Moliri kleiner oder kontrastärmer ist als PRODUCT.md verlangt (Klickziele ab 44 px, Bedienschrift ab 16 px, deutlicher Fokus), gewinnen diese Pflichten.

Abgelehnt bleibt der Standard-Editor mit grauer Fläche, blauem Allzweck-Akzent und Wellenform-Kasten als Mittelpunkt. Die Welle ist eine Spur unter mehreren.

**Wo die Werte stehen:**
- Moliri-Tokens in `frontend/src/lib/moliri/scss/colors.scss`, gespiegelt aus Moliri (nicht hier ändern, sondern in Moliri und dann `pnpm sync:moliri`). Alle Werte sind HSL-Tripel und werden als `hsl(var(--color-…))` benutzt.
- What Transcribe decides for itself (corners, edges, fir green, sizes) in `frontend/src/system.scss`; it sets Moliri's green steps anew and adapts the mirrored parts, loaded after them.
- Grundstile, die Schriften (`--font-ui`, `--font-mono`), `--hit`, die Felder und die Anpassungen an Moliri-Komponenten in `frontend/src/app.scss`; die Schriftdateien bindet `frontend/src/routes/+layout.svelte` über Fontsource ein.
- Die redaktionellen Rollen des Editors als Variablen auf `.editor` in `TranscriptEditor.svelte` (gespiegelt aus Moliri nach `frontend/src/lib/moliri/components/files/transcript/editor/`), jede auf eine Moliri-Stufe gelegt. Die Bausteine daneben lesen nur diese Rollen (`var(--red)`, `var(--signal)` …), die Zeitleiste liest sie für den Canvas mit `getComputedStyle`.

**Die früheren Seiten:** Die statischen Seiten unter `web/` mit tintenblauem Kopf und eigenen Farbwerten sind entfernt; ihre Adressen (`/editor.html` …) leiten auf die neuen Seiten weiter. Neue Arbeit richtet sich nur nach dieser Datei.

**Key Characteristics:**
- Papier auf Nebelgrau; Tinte nur für den einen gefüllten Knopf und für schwebende Leisten (Wortleiste, Laufband).
- Small corners and fine edges: what one presses has 6 px and a 1 px edge; play buttons are circles, only the switch is a pill.
- Tannengrün heißt „läuft“ oder „gewählt“: Abspielen, aktiver Auftrag, Fortschritt, wo man ist.
- Redaktionsrot im Editor ausschließlich für die menschliche Hand, in Text und Zeitleiste.
- Mitlesen: Gesprochenes wird von Grau zu Tinte, das aktuelle Wort wird mit einem hellen Grün überstrichen.
- Eine Schrift für alles: Atkinson Hyperlegible Next wie in Moliri, mitgeliefert. Zeiten mit Tabellenziffern; die Mono-Schwester nur für Code.
- Sprechernamen in Versalien mit Sperrung als Randspalte, wie in einem Rundfunkmanuskript.
- Nur ein helles Thema. Moliris `.theme-dark` ist gespiegelt, wird aber nirgends gesetzt.

## Colors

Moliris ruhige Papier-Tinte-Nebel-Palette mit einem Tannengrün, darauf vier redaktionelle Farben, die je genau eine Bedeutung tragen. Die Editor-Rollen heißen wie in der Tabelle unten und liegen auf Moliri-Stufen; nur Sprecher- und Sprachfarben sind eigene Hex-Werte.

### Primary
- **Fir green** (`signal`, step `green-100`, set in `system.scss`): what runs, is on or is chosen. The play button in the head of the editor, the dot at the playhead, the running recording in the sidebar, the dot at a waiting update, a running job, progress bars, the dot before the saved state, a switch that is on, the edge of a chosen option. With paper text on it (`--color-on-green`); on paper it is also a line or an icon.
- **Fir on ink** (`signal-on-ink`): the light step for the word bar, the timeline tip and the recording bar, where fir would be too dark: dots, level, the word in the strip, the focus ring on ink.
- **Chosen** (`chosen`): the tint behind where one is (sidebar, settings menu, filters) and behind selected rows.
- **Textmarker** (`marker`, `green-50`): das gerade gesprochene Wort im Manuskript.
- **Found** (`found`): the words a search has found, in the yellow of a real marker, so that they are never taken for the word that is being spoken.
- **Signal-Hauch** (`signal-soft`, `green-10`): Fläche hinter „fertig“ und „neu“.
- **Signal als Schrift** (`signal-text`, `green-300`, als `--color-text-success`): „fertig“ und andere Erfolgsmeldungen in Schrift auf Papier.

### Secondary
- **Redaktionsrot** (`red`, `red-200`): im Editor die menschliche Hand und nichts sonst. Von Hand korrigierte Wörter (Farbe plus 2 px Unterstreichung), von Hand gesetzte Zeitanker, die Rotstift-Spur und die Korrekturmarken der Übersicht, die rote Umrandung einer von Hand festgelegten Sprache, „von Hand“ in der Wortleiste. Außerhalb des Editors ist dieselbe Stufe Moliris Fehlerfarbe (`--color-text-error`, negativer Knopf, gescheiterter Download).
- **Rotstift-Hauch** (`red-soft`, `red-10`): Fläche der von Hand gesetzten Bereiche in der Rotstift-Spur; außerhalb des Editors die Fehler-Marke.
- **Rot auf Tinte** (`red-on-ink`, `red-50`): Rotstift in Wortleiste und Laufband.

### Clips
- **Clip-Tinte** (`--clip`, Tinte, mit `--clip-ink` in Papier): Clips sind Schnitte, die eine Redaktion über eine Passage zieht, und tragen deshalb keine eigene Farbe, sondern Tinte: die Klammer über den Wörtern, die Titelmarke im Text, die Balken der Clip-Spur und ihr Streifen in der Übersicht, „Clip anlegen“, gewählte Schlagworte, „Zusammenschnitt exportieren“. Ein Clip, der gerade läuft, zeigt Tannengrün (Schere in der Titelmarke, dort die helle Stufe, Abspielknopf in der Seitenspalte, Umrandung in der Clip-Spur); der zuletzt gezeigte ist in der Spur in Archivcyan umrandet.

### Tertiary
- **Regie-Blau** (`blue`, `blue-200`): Musik, Applaus, Gesang. Regiezeilen, Geräuschwörter im Text, Balken der Regie-Spur, Unterstreichung „neu erkannt“ und deren Balken in der Zweifel-Spur. Kein Bedienakzent.
- **Regie-Hauch** (`blue-soft`, `blue-10`): Hover einer Regiezeile.
- **Blau auf Tinte** (`blue-on-ink`, `blue-50`): Regie und „neu erkannt“ in der Wortleiste.
- **Zweifel-Gelb** (`doubt`, `yellow-200`): ein dunkles Ocker-Gelb, nur für Wörter, bei denen die Maschine unsicher ist: gepunktete Unterstreichung (3,1:1 auf Papier), Balken der Zweifel-Spur mit Deckkraft nach Konfidenz. Nie Schrift auf Papier.
- **Zweifel auf Tinte** (`doubt-on-ink`, `yellow-100`): Sicherheit unter 50 % in der Wortleiste.
- **Sprecherfarben** (`spk0` bis `spk7`): Name in der Randspalte, Balken der Sprecher-Spur, Streifen in der Übersicht, Punkt in Seitenspalte, Player, Wortleiste und Sprechermenü. Kräftig, als Schrift auf Papier und unter weißer Schrift lesbar, fern von Rot und Blau. Bewusst eigene Werte, nicht Moliris Farbkreis. Einmal für alle Seiten in `app.scss` angelegt; die Blätter der Bibliothek nutzen dieselben.
- **Sprachfarben** (`lang-en`, `lang-fr`, `lang-nl`, `lang-it`, `lang-es`, `lang-x`): Balken der Sprache-Spur für Fremdsprachen. Deutsch erscheint neutral (`mist` als Standard, `ink-3` wenn erkannt oder festgelegt).

### Neutral
- **Tinte** (`ink`, `neutral-100`, als `--color-text-primary` und `--color-bg-inverse`): Text, gesprochene Wörter, Wortleiste, Laufband, primärer Knopf, Abspielkopf.
- **Papier** (`paper`, `neutral-0`): Blätter, Kopf des Editors, Zeitleiste, Seitenspalte, Menüs; Schrift auf Tinte.
- **Nebelgrau** (`mist`, `neutral-10`): Seitenfläche (`--page-bg`), Hover-Fläche, Haarlinien (`--rule`), ausgeblendete Stellen im Manuskript, Grund der Übersicht. Auf Tinte gedämpfte Schrift (`--head-ink-2`, 14,6:1).
- **Schiefer** (`slate`, `neutral-50`): noch nicht gespielte Welle. Nie als Schrift auf Papier (2,9:1).
- **Tinte 2** (`ink-2`, `--color-text-secondary`): Sekundärtext, Spur- und Abschnittsbeschriftungen; im Editor zugleich die noch nicht gesprochenen Wörter (`--future`) und „ergänzt“ (`--fill`).
- **Tinte 3** (`ink-3`, `--color-text-tertiary`): Zeitmarken, Sprechdauern, Sprachkürzel, Maschinenanker, Hinweise.
- **Linie 2** (`rule-2`): gestrichelter Rand eingeklappter Stellen, Bildlaufleisten.
- **Edge** (`edge`, `--edge`): the 1 px edge of buttons and fields, 3:1 on paper and mist.
- **Line** (`line`, `--line`): the hairline around sheets, below heads, between rows.
- **Archivcyan** (`focus`, `cyan-100`, als `--color-border-focus`): Fokusring auf Papier; in der Zeitleiste der Rahmen des überfahrenen Bereichs. Auswahl-Hauch (`sel`, 14 %) für überfahrene Bereiche und markierte Wörter.

### Named Rules
**The Rotstift Rule.** Im Editor bedeutet Rot „ein Mensch hat das getan“. Kein Fehlerzustand, keine Warnung, keine Hervorhebung, keine Dekoration; Fehlermeldungen des Editors stehen in Tinte. Jedes Wort wird einzeln eingefärbt, nicht der ganze Absatz. Die menschliche Änderung erscheint in Text und Zeitleiste zugleich.

**The Signal Rule.** Fir green means "runs", "is on" or "is chosen", never merely "important": the button for the next step is ink. A surface in fir carries paper text; on ink stands `signal-on-ink`.

**The Gewissheit-gegen-Zweifel Rule.** Rotstift und Zweifel sind Gegenteile: Rot heißt „ein Mensch hat es festgelegt“, Gelb heißt „die Maschine ist unsicher“. Sie liegen deshalb weit auseinander im Farbkreis (Rot 354°, Gelb 48°) und unterscheiden sich zusätzlich in der Linie (durchgezogen gegen gepunktet). Kein Orange, Braun oder anderer Ton dazwischen trägt eine der beiden Bedeutungen.

**The Freihalte Rule.** Sprecher- und Sprachfarben halten Abstand zu Rot, Regie-Blau, Tannengrün und Zweifel-Gelb. Heute liegt `lang-es` (#8a6d00) nah am Zweifel-Gelb; es steht nur als Balken in der Sprache-Spur. „Ergänzt“ ist neutrale Tinte und wird an Kursive und Klammern erkannt, nie an einer Farbe, die als Sprecher gelesen werden könnte.

**The Moliri-Stufen Rule.** Neue Farben im Editor werden als Rolle auf `.editor` angelegt und auf eine Moliri-Stufe gelegt (`hsl(var(--color-…))`). Ein Hex-Wert in einer Komponente ist ein Fehler; Ausnahme sind nur Sprecher- und Sprachfarben.

## Typography

**Display Font:** Atkinson Hyperlegible Next (`--font-ui`, mit Segoe UI, system-ui)
**Body Font:** Atkinson Hyperlegible Next (`--font-ui`)
**Label/Mono Font:** Atkinson Hyperlegible Mono (`--font-mono`), nur für Code; Zeiten in Atkinson Next mit Tabellenziffern

**Character:** Moliris Bedienschrift, gebaut für Lesbarkeit bei schwacher Sehkraft: I, l und 1 sowie O und 0 (mit Schrägstrich) sind klar unterscheidbar. Sie trägt Lesetext und Bedienung gleichermaßen und kommt als variable Schrift mit (`@fontsource-variable/atkinson-hyperlegible-next`, aufrecht und kursiv; die Mono aus `@fontsource-variable/atkinson-hyperlegible-mono`). Die CSS-Familien heißen „… Variable“. Hierarchie entsteht aus Größe und Gewicht, Benennung aus Versalien mit Sperrung.

### Hierarchy
- **Seitentitel** (600, 1,625rem, 1,2, Sperrung −0,01em): Überschrift einfacher Seiten (Einstellungen).
- **Aufnahmetitel** (600, 1,375rem, −0,01em; unter 720 px 1,125rem): `h1` in the head of an opened recording (editor, image, file without a transcript).
- **Manuskript** (400, 1,25rem, Zeilenhöhe 1,75; unter 720 px 1,1875rem): der Transkripttext, Spalte höchstens 42rem, `text-wrap: pretty`.
- **Body** (400, 1rem, 1,6): Grundschrift der Oberfläche. Abschnittsüberschriften `h2` 600, 1,1875rem.
- **Bedienung** (600, 1rem, ohne Sperrung): Knöpfe, auch die des Editors.
- **Navigation** (400, 1rem, where one is 600): entries of the sidebar. Its headings „Ordner“ and „Schlagworte“ 500 in `ink-2`; the wordmark 600, 1.0625rem; „by Moliri“ 500, 1rem in `ink-2`.
- **Meta** (400, 0,9375rem, `ink-2`, Werte 600 in Tinte mit Tabellenziffern): Stand unter dem Titel, Wortleiste, Hinweise.
- **Regie** (400 kursiv, 1rem, Sperrung 0,01em, Regie-Blau): Regiezeilen; die Gattung davor 700, 0,8125rem, Versalien, Sperrung 0,1em, aufrecht.
- **Sprecher-Label** (700, 0,875rem, 1,3, Sperrung 0,08em, Versalien): Sprechername in der Randspalte in Sprecherfarbe, Sprecher im Player. Das Sprachkürzel daneben 500, Sperrung 0,02em, in `ink-3`, nicht versal.
- **Abschnitts-Label** (700, 0,8125rem, Sperrung 0,08em, Versalien, `ink-2`): Abschnitte der Seitenspalte (Sprecher, Zeichen im Text), aufklappbarer Kopf der Seitenspalte.
- **Spur-Label** (600, 13 px, Versalien, `ink-2`, auf Canvas): Spurnamen der Zeitleiste und „ÜBERSICHT“; Zeitlineal 500, 13 px; Namen auf Balken 600, 12,5 px in Weiß.
- **Uhr** (400, 1,0625rem, Tabellenziffern): Abspielzeit im Player, die laufende Zeit 600 in Papier, die Länge in Nebelgrau.
- **Zeitmarke** (400, 0,875rem, Tabellenziffern, `ink-3`): Zeit unter dem Sprechernamen, Sprechdauern, Dauer im Sprechermenü.

### Named Rules
**The Versalien Rule.** Versalien mit Sperrung benennen Dinge: Sprecher, Spuren, Abschnitte, Regie-Gattungen. Sie stehen nie als Vorspann über einer Überschrift.

**The Ziffern-Heißt-Zeit Rule.** Zeiten, Dauern und Zähler stehen mit `font-variant-numeric: tabular-nums`, damit sie beim Abspielen nicht springen. Atkinson Next hat Tabellenziffern; die Mono steht nicht bei Zeiten, sondern nur bei Code (Lizenztexte, Codebeispiele).

**The Ein-Name Rule.** Schriften kommen nur über `var(--font-ui)` und `var(--font-mono)`, nie über einen Familiennamen in einer Komponente. So wechselt die Schrift an einer Stelle, wie in Moliri.

**The 16-px Rule.** Lesetext und Bedienung sind mindestens 16 px groß. Darunter stehen nur Beschriftungen: Versalien-Labels, Zeitmarken, Spurnamen (13 bis 15 px).

## Layout

Every page stands beside the sidebar (15.5rem, sticky, as high as the window). In a narrow window there is a bar above the page instead (3.5rem) and the sidebar opens over it. The frame (`routes/+layout.svelte`) hands its measures on as variables: `--frame-left` what stands to the left of the page, `--frame-top` what stands above it, `--notice-bottom` how high the notice floats. A page never writes 248 or 56 px itself; one that fills the window is `calc(100dvh - var(--frame-top))` high, one with a bar of its own at the bottom carries `data-bottom-bar`.

Narrow begins at 1148 px, so a page beside the sidebar always has at least 900 px and its own narrow layout only ever comes together with the bar. The editor has a column of its own beside the text and gives up the sidebar at 1360 px already (`frame.svelte.js`).

Editor und Live füllen die Höhe des Fensters (siehe Komponenten). Die Bibliothek nimmt die ganze Breite neben der Seitenleiste und scrollt mit dem Fenster. Einfache Seiten (Einstellungen, Lizenzen) sind eine zentrierte Spalte von höchstens 76rem mit 2rem/1,5rem Innenabstand, darin Blätter im Abstand von 1,5rem. Die Einstellungen teilen sie in ein Menü (14rem, klebt beim Scrollen) und die Abschnitte der offenen Kategorie (höchstens 56rem); unter 900 px wird das Menü eine seitlich scrollende Leiste der Kategorien oben.

Der Editor füllt die Höhe darunter (`100dvh − var(--frame-top)`) als Raster in vier Zeilen: Kopf (mit dem Abspielen), Zeitleiste, Arbeitsfläche, Werkzeugleiste. Die Arbeitsfläche teilt sich in Manuskript (flexibel, scrollt) und Seitenspalte (21,25rem). Die Zeitleiste besteht aus Übersicht (34 px, mit Video-Vorschau 58 px) und Spuren mit einer Beschriftungsspalte von 108 px, in deren Zeitlineal-Zeile (26 px) die Zoomtasten sitzen. Spurreihenfolge und Grundhöhen: Welle 70, Text 26, Sprecher 30, Sprache 24, Regie 22, Zweifel 12, Rotstift 18, Clips 22, Abstand 6 px. Regie, Zweifel, Rotstift und Clips entfallen, solange sie leer sind. Bis 920 px Fensterhöhe schrumpfen die Spuren auf 85 %, bis 820 px Höhe oder 720 px Breite auf 70 %, jede aber nicht unter 16 px.

Das Manuskriptblatt ist höchstens 1040 px breit und zentriert (Innenabstand 1rem/2,75rem/3rem, auf dem Tisch 0,75rem/2rem). Jeder Absatz ist ein Zweispalter: Randspalte 10,5rem rechtsbündig (Name, Zeitmarke, gegebenenfalls Video-Bildchen), Abstand 1,75rem, Text bis 42rem. Ein Sprecherwechsel trennt eine Haarlinie in Nebelgrau mit 0,75rem Luft darüber und darunter; Fortsetzungen desselben Sprechers rücken auf 0,5rem heran, Regiezeilen stehen eng. Unter dem Text liegt ein Abstandhalter von 40vh (unter 1180 px 30vh), damit die letzten Zeilen auf Lesehöhe scrollen.

Responsiv: Unter 1180 px wird die Seitenspalte ein aufklappbarer Block unter dem Manuskript (höchstens 42vh). Unter 720 px steht die Randspalte als Zeile über dem Text, das Blatt hat 1,125rem/1rem Innenabstand, Video-Bildchen entfallen, der Kopf bricht um, Mitlaufen und die Knöpfe der Werkzeugleiste zeigen nur ihr Symbol.

## Elevation & Depth

Weitgehend flach; Tiefe kommt aus dem Papierbild und aus den schwebenden Tintenleisten. Blätter liegen mit einer Haarlinie auf Nebelgrau, ebenso trennt eine Haarlinie die Zeitleiste vom Manuskript darunter. Einen Schatten hat nur, was schwebt. Schwebende Teile heben sich deutlich ab, auf Papier hell (Menü, Hilfe), als Tinte dunkel (Wortleiste, Laufband).

### Shadow Vocabulary
- **Sheet** (`--sheet-edge`): `0 0 0 1px` in `--line`, no shadow.
- **Floating** (`--float-shadow`): the same hairline and `0 12px 32px -10px` of ink at 30 %. Menus, help, notice, selection bar, dialogs of the editor.
- **Floating ink** (`0 10px 28px -8px` of ink at 45 %): word bar and timeline tip.
- **Moliri-Dialog** (`box-shadow: 0 25px 50px rgba(27, 28, 29, 0.25)`): Modal der gespiegelten Komponente, über einer Tinten-Ablage.

### Named Rules
**The Blatt-auf-Nebel Rule.** Ruhende Flächen sind flach und haben eine Haarlinie; Schatten hat nur, was schwebt, weich und nie hart versetzt.

## Shapes

Small corners in four steps, Moliri's own for field, control and surface: `--r-tag` 4 px (tags, chips, marks in the text), `--r-control` 6 px (everything one presses or writes in: buttons, tabs, filters, fields, rows of a menu), `--r-sheet` 8 px (sheets, rows, word bar, timeline tip), `--r-float` 10 px (menus, dialogs, notice). What lies inside another has the smaller step. Circles are play buttons and dots; the switch alone is a pill, since that is what one knows a switch by. The word bar keeps its 12 px tip towards the word. Words have 3 px. Bars in the timeline are slightly rounded, narrow marks (red pencil, anchors) by 1 to 2 px.

Linien tragen Bedeutung: durchgezogen (Mensch, neu erkannt), gepunktet (Zweifel), gestrichelt (eingeklappt, also da, aber verborgen).

**The Zeitanker Rule.** Ein Zeitanker ist überall dasselbe Fähnchen (Mast 1,6 px, Wimpel nach rechts, 8×13 px): im Text als CSS-Maske, die keinen Platz nimmt, in der Text-Spur der Zeitleiste als Canvas-Zeichnung, in der Legende der Seitenspalte. Grau (`ink-3`, 40 %) für Maschinenanker, rot für von Hand gesetzte. Andere senkrechte Striche im Text dürfen nicht wie das Fähnchen aussehen.

## Components

### Buttons
Moliris Knopf (`$lib/moliri/components/ui/Button.svelte`): 600, 1 px Rahmen, 6 px Ecken, ohne Sperrung (`system.scss` overrides Moliri's pill). Seiten nutzen Größe `large`, 44 px hoch.
- **Shape:** `{rounded.control}`.
- **Primary:** Tinte mit Papierschrift; Hover Tinte um ein Fünftel zum Papier gemischt.
- **Secondary:** paper with a 1 px `--edge`; hover a tint of mist and the edge in ink. Never filled on hover: it would look like a second main button.
- **Tertiary:** ohne Rahmen; Hover Nebelgrau.
- **Positive:** Tannengrün mit Papierschrift. **Negative:** `red-200` mit Papierschrift (Löschen, Abbrechen außerhalb des Editors). **Inverse:** für Tintengrund.
- **One filled button (The One Button Rule).** A screen has at most one filled button: the step most people take next. Everything else has a fine edge or none. The page decides which one it is and changes it with its state (library: connect the suggested folder, else „Dateien hinzufügen“); in the settings the first step of a category that waits has it. „Aufnehmen“ in the sidebar is on every page and therefore outlined. A dialog, a menu and the request of a website lie over the page and count for themselves; play buttons are circles and do not count.
- **Disabled:** Deckkraft 0,5. **Loading:** Spinner über dem Knopf, Beschriftung behält ihren Platz.
- **Focus:** 2 px Ring in Archivcyan mit 2 px Abstand; auf Tinte in `signal-on-ink`.
- **Eigene Knöpfe:** wo der Moliri-Knopf nicht passt (Datei-Eingabe zum Hochladen, Bedienung im Editor-Kopf), ahmen sie ihn nach: `--hit` hoch, 1 px `--edge`, `--r-control`, Hover als Tönung.

### Chips
- **Badge:** Tannengrün mit Papierschrift, 4 px, 1,5rem hoch, Tabellenziffern.
- **Filter-Chip** (Editor-Kopf): Signal-Hauch mit Tinte, mit „alle zeigen“ als Knopf darin. Erklärt, warum das Abspielen springt.
- **Toggle buttons:** `aria-pressed`; pressed they lie on the `chosen` tint (Mitlaufen, filters) or show their symbol in the light green on ink (eye and target of the side column).

### Cards / Containers
- **Blatt:** Papier, 8 px, Haarlinie, Innenabstand 1,5rem/1,75rem; trägt Formulare, Listen und das Manuskript.
- **Sprechermenü:** Papier, 10 px, 19rem breit, Schwebend-hell-Schatten. Kopf mit Punkt, Name 1,0625rem in Sprecherfarbe und Sprechdauer; darunter Knöpfe mit 1 px Rahmen („Nur diesen zeigen“, „Ausblenden“), Hover Nebelgrau. Öffnet sich an einem Sprechernamen in Text oder Seitenspalte, schließt mit Esc, Klick daneben oder nach der Wahl.
- **Hilfe:** Papier, 10 px, 26rem breit, rechts oben fest über dem Editor, Begriffe in einem 7,5rem-Raster.
- **Moliri-Modal:** Papier, 10 px, über einer Tinten-Ablage; für Rückfragen der Einrichtung.

### Inputs / Fields
- **Feld** (`.feld` in `app.scss`): echtes `<input>` oder `<select>`, Papier, 1 px `--edge`, 6 px, 44 px hoch; Hover Rahmen in `ink-2`; Auswahlfelder mit Tintenpfeil.
- **Beschriftung** (`.feldname`): 600, 0,9375rem, `ink-2`, über dem Feld.
- **Schalter:** Moliris Toggle als ganze Zeile auf Nebelgrau, in `app.scss` auf mindestens 3rem Höhe, Titel 1rem und Beschreibung 0,9375rem gebracht (Moliri hat 14 und 12 px). Aus: Schiefer, beim Überfahren Tinte; an: Tannengrün mit Papierknopf.
- **Kontrollkästchen, Optionsfelder, Schieber:** Browserdarstellung in Tinte (`accent-color`), 1,25rem.

### Navigation
- **Sidebar** (`$lib/library/Sidebar.svelte`, on every page): mist with a hairline on the right, 0.75rem inside. From top to bottom: the brand (four wave bars, the second in green; „Transcribe“, „by Moliri“), „Aufnehmen“, „Suchen“ (with its keys, „Strg+K“, at the end in `ink-2`), then the sections, which scroll on their own when there are many: „Alle“, „Live“, under „Ordner“ the connected folders (a plus connects one), under „Schlagworte“ the tags. At the foot, always in sight: what is downloaded (name, how much of how much, progress bar; it leads to the package in the settings; a failed download as one entry in red), what is at work, what is being summarised, an update that waits (signal dot), „Papierkorb“, „Einstellungen“. No counters, except for what is running.
- **Entry:** 6 px, `--hit` high, symbol 1.375rem in `ink-2`, name on one line (cut off with an ellipsis, in full in the title). Hover ink at 6 %. Where one is: the `chosen` tint, 600, symbol in fir, `aria-current="page"`; exactly one entry has it, or none while a recording is open, which leads back with an arrow at the front of its head to the section one came from.
- **Aufnehmen:** paper with a 1 px `--edge`, `--hit` high; hover a tint. While a recording runs it is fir green with paper text on every page, „Beenden“ with the clock in tabular figures.
- **In Arbeit:** what happens in one or two words (600), below how many more wait, on the right pause or resume as a square button; under it a bar of 0.375rem in fir green, slate while it rests.
- **Narrow:** a bar in mist (3.5rem) with „Menü“, the brand and, while recording, „Beenden“. „Menü“ opens the sidebar over the page (18rem at most, a veil of ink at 30 %); the focus goes to „Menü schließen“, Esc, the veil or choosing an entry closes it, and the focus returns to „Menü“. The page below is `inert` meanwhile.
- **Keyboard:** the first Tab stop on every page is „Zum Inhalt der Seite“ and jumps past the sidebar.

### Notice
One notice at a time, at the bottom over every page (`notice.say`, `$lib/library/notice.svelte.js`): what just happened, in one sentence. Paper, 10 px round, at least 3.5rem high and at most 44rem wide, floating light, centred beside the sidebar and above a bar at the bottom of the page. Behind the sentence at most two actions (600, fir underline), then „Schließen“ as a square button. It goes by itself after 8 seconds, after 12 with an action, but not under the mouse or while it has the focus; an error (`red-200`, with a symbol) stays until it is closed. It survives moving to another page. Screen readers read it out politely. A state that lasts (saved, paused) is not a notice and stands where it belongs.

### Rows, menus and selection bar
Rules for lists of recordings; the library is one (`RowMenu.svelte`, `Actions.svelte`).
- **Row:** 72 px high, 6 px round, two lines: name (600) and length at the end, below in `ink-2` the first words, the progress, or what is missing or went wrong. In front a picture or symbol of 2.75rem on mist that becomes the checkbox. The whole row opens the recording. Hover mist at 55 %, selected on the `chosen` tint with the checkbox in ink. At the end, below the length, where it lies and the time in `ink-2` (in a narrow window only the time). No buttons of its own except „…“, a button of `--hit` that is always visible, not only on hover. The rows of a day follow its heading (48 px, 600, `ink-2`). One row at a time is reached with Tab; the arrow keys, Page Up/Down, Home and End move, Space selects, Enter opens, Delete moves to the trash.
- **Menu:** opens from „…“ and with the right mouse button, with the same entries. Paper, 10 px round, floating, 0.375rem inside, at least 15rem wide. Entries `--hit` high, 1rem, symbol 1.375rem, hover and focus mist; a hairline before what removes something, which is in `red-200` and comes last. Arrow keys move, Esc closes and returns the focus. It stays inside the window. It holds only what fits the state of the recording; the „…“ of an opened recording has the same entries without „Öffnen“ and „Anhören“.
- **Selection bar:** appears at the bottom once something is selected, in the place of the notice, as floating paper: the number selected, the actions as buttons without an edge, at the end „Auswahl aufheben“. In a narrow window it wraps onto a second line. Esc clears the selection. Shift selects a range, Ctrl+A everything that is listed.

### Search
`SearchDialog.svelte`, on every page: Ctrl+K (⌘K) or „Suchen“ in the sidebar.
- **Dialog:** paper, 10 px round, at most 48rem wide, a tenth of the window below its top edge, over the veil of every dialog. The field stands on top (3.75rem, 1.125rem type, magnifier, „Schließen“ as a square button), a hairline below it, then the hits, which scroll on their own. Before anything is typed the newest six recordings stand there.
- **Hit:** a recording like a row of the library (symbol, name in 600, the day at the end in `ink-2`; below the name the tag, file or folder that was found, or that there is no text yet). Below it up to three passages of two lines, the time in tabular figures under the symbol, the speaker in 600 before what they say. What was found is marked in `found`, as in the editor. More places are only counted.
- **Keyboard:** the focus stays in the field; the arrow keys move the mist from hit to hit, Enter opens, Esc closes. Words and hits stay for the next time, so one goes through them one after the other. The recording opens at the place, with the words marked there.

### Opened recording
Editor, image page (`/image`) and the page of a file without a transcript (`/recording`) carry the same head, built from `$lib/library/OpenedBack.svelte` and `OpenedHead.svelte`. Which recording is open stands in the address (`?stem=`), so it can be bookmarked and survives a reload; the list is where one chooses another.
- **Back:** an arrow as a square button of `--hit` at the far left. It leads to the section one came from, at the same place in the list, with the focus on the row one had opened.
- **Name:** the recording title as `h1`, on one line with an ellipsis, in full in the title. It is not a control; next to it the date and, where it is not in the playback line, the length in `ink-2`.
- **Tags:** mist chips, each a link to the section of the tag.
- **„…“:** the menu of „Rows, menus and selection bar“ with what can be done with the recording: „Neu transkribieren“, „Name und Schlagworte“, details of the file, „In den Papierkorb“, which leads back to the list. Nothing of it is a button of its own in the head.
- **Without a transcript:** playback, speakers and languages and one ink-filled „Transkribieren“ on a sheet. While it runs, the sheet shows step, percentage and bar (`JobState.svelte`) with „Abbrechen“; when it is done, the page becomes the editor. A failure says why in plain words, with „Erneut versuchen“. When a recording is transcribed anew, the editor keeps the old text readable below a slim line with the same progress.
- **Narrow (below 720 px):** the name gets a line of its own beside the arrow and „…“; the playback buttons follow below.

### Editor-Kopf mit Abspielen (Signatur)
Papierband mit Haarlinie darunter, eine Zeile, gleich über der Zeitleiste, die es bewegt.
- **Vorn das Abspielen:** 5 Sekunden zurück und vor als 44-px-Knöpfe (`ink-2`, Hover Nebel), dazwischen der Abspielknopf: 2,75rem-Kreis in Tannengrün mit Papiersymbol, Hover heller.
- **Ganz vorn der Weg zurück:** the back arrow of the opened recording (see „Opened recording“), before the playback buttons.
- **Daneben der Titel:** name, date, tags and „…“ of the opened recording (see there). Darunter die Zeit (gespielt 600 in Tinte, die ganze Länge in `ink-2`), wer gerade spricht (Punkt und Sprecher-Label in seiner Farbe, wie in der Randspalte), Schleife und Sprecherfilter als Marken auf Signal-Hauch.
- **Rechts:** Tempo als Feld mit 1 px Rahmen und eingebetteter Auswahl (0,75× bis 2×), Mitlaufen als Schaltknopf (gedrückt auf der Tönung `chosen`).
- **Keine eigene Spur für die Stelle:** die Übersicht der Zeitleiste direkt darunter ist sie. Länge, Sprecherzahl und Erkennung stehen nicht im Kopf (die Länge steht in der Zeit, die Sprecher in der Seitenspalte).
- **Tasten:** Leertaste spielt und hält an, Pfeile springen 5 s, jede Funktion hat auch einen Knopf.

**Warum oben.** Die Aufnahme ist die Wahrheit (PRODUCT.md): Abspielen ist, womit jede Sitzung beginnt, und gehört dahin, wo das Auge beginnt, vor den Titel und über die Zeitleiste. Suche, Rückgängig, Neu berechnen, Export, Vollbild und Bedienung braucht man seltener; sie liegen unten. So in transcribe-go wie im Dateifenster von Moliri (dort ohne Titel, etwas kleiner).

### Werkzeugleiste
Papier mit Haarlinie darüber am unteren Rand des Editors. Vorn die Suche (Feld, bis 26rem), dann „Rückgängig“ und „Neu berechnen“, daneben „alle Korrekturen gespeichert“ mit einem grünen Punkt (nimmt den freien Platz); rechts „Exportieren“, Vollbild und die Hilfe als Knöpfe mit 1 px Rahmen (Hover als Tönung, offen in Tinte). Die Liste der Formate (Word, text, Markdown, SRT, VTT, HTML; it shows what the store of the editor offers) und die Hilfe gehen nach oben auf, über der Leiste. Unter 1180 px zeigen die Knöpfe nur ihr Symbol.

### Summary
`$lib/summary/Summary.svelte`, above the text in the editor (the slot `intro` of the mirrored manuscript, on the same sheet) and in the preview. An addition that never takes the place of the text.
- **None yet:** one outlined button „Zusammenfassen“; where the processor would write it, a line in `ink-2` says that it takes minutes. What is missing (the package, a server) shows only once somebody asks for one.
- **At work:** a mist card with the step in words, percentage, bar and „Abbrechen“. A server of one's own does not say how far it is: the bar then wanders. The sidebar shows it too.
- **There:** the same card (`--r-sheet`), 1.0625rem, folds at its heading and remembers that. Overview, points, „Entscheidungen und nächste Schritte“ where there are any, then in `ink-2` what wrote it and when and that it can be wrong. Copy, make anew, remove (with undo in the notice).
- **Out of date:** text or a name changed since: a sentence at the top of the card with „Neu zusammenfassen“. The old summary stays readable; nothing is rewritten by itself.

### Manuskript (Signatur)
Absätze auf dem Blatt, Randspalte mit Sprechername (Sprecher-Label in Sprecherfarbe, daneben gegebenenfalls die Sprache) und Zeitmarke, die den Absatz abspielt; rechts der Text.
- **Mitlesen:** Wörter stehen ungesprochen in `ink-2` und werden beim Abspielen zu Tinte. Das aktuelle Wort bekommt den Textmarker: ein hellgrünes Band (`marker`, 56 bis 94 % der Zeilenhöhe), das in der Dauer des Worts linear von links darüber läuft. Bei `prefers-reduced-motion` ohne Übergang.
- **Wortzustände:** unsicher gepunktet in Zweifel-Gelb (2 px), neu erkannt durchgezogen in Regie-Blau (1,5 px), ergänzt kursiv in `ink-2` in Klammern, von Hand korrigiert rot mit 2 px Unterstreichung, markiert mit Auswahl-Hauch, Hover Nebelgrau.
- **Regiezeile:** eigene, eng angeschlossene Zeile: Gattung in Versalien, danach Zeitspanne kursiv in Regie-Blau; Hover Regie-Hauch, Klick spielt ab. Geräusche im Fließtext als kleinere blaue Kursive.
- **Ausgeblendete Sprecher:** ihre Stellen klappen zu einer Zeile zusammen (Name, gestrichelte Marke auf Nebelgrau mit Zeitspanne und Anzahl); aufgeklappt liegen die Absätze auf Nebelgrau statt auf dem Blatt, ohne Transparenz.
- **Klicks:** Ein Klick auf ein Wort öffnet die Wortleiste, Strg+Klick spielt sofort, eine Textauswahl zum Kopieren bleibt in Ruhe.

### Clips
Eine Stelle mit Titel und Schlagworten, gespeichert mit den Korrekturen, ohne den Text zu ändern.
- **Im Text:** über den Wörtern des Clips eine 2-px-Klammer in Tinte, durch ein Polster von 0,3em über die Buchstaben gehoben (verschiebt keine Zeile); vor dem ersten Wort der Titel als Tintenmarke (1,625rem, 600, 0,875rem, Schere davor), die den Clip öffnet. Die Marke gehört nicht zum Text: Tippen und Korrekturen gehen an ihr vorbei.
- **Anlegen:** „Als Clip“ im Dialog eines markierten Bereichs. Der Clip-Dialog (Papier, 10 px, 23rem, Schwebend-hell) zeigt Zeit und Dauer, den Wortlaut mit derselben Klammer, Titel (sonst die ersten sechs Wörter), Schlagworte mit den vorhandenen als Schaltknöpfen, Anfang und Ende als Zeit (1:02,5). Falsche Zeiten melden sich in Tinte. „Clip anlegen“ und „Übernehmen“ sind Tintenknöpfe; bei einem bestehenden Clip stehen oben „Abspielen“ und „Exportieren“, unten links „Löschen“.
- **Export:** derselbe Dialog mit den Formaten als 3rem hohen Zeilen (Audio, bei Videos Video, Text mit Titel und Schlagworten).
- **Transkript-Export:** „Exportieren“ in der Werkzeugleiste, öffnet eine Liste in Papier (Text, Untertitel, HTML, je mit einer Zeile, wofür).

### Wortleiste (Signatur)
Tintenleiste (8 px) über dem angeklickten Wort (darunter, wenn oben kein Platz ist), in den Grenzen des Manuskripts, mit Zipfel zum Wort. Vorn „Ab hier“ als Papierknopf (spielt ab dem Wort, beim eigenen Abspielen „Anhalten“), dann Abschnitte mit 1 px Trennlinie in Papier 14 %: Zeit, Sprecher mit Punkt, Sprache, Sicherheit, „von Hand korrigiert“, „ergänzt“, „neu erkannt“, Hintergrundmusik, Zeitanker. Werte 600 in Papier, Bedeutungen in den Farben auf Tinte (Rot, Gelb, Blau); ein Clip an der Stelle ist ein Abschnitt mit Schere, der ihn öffnet. Schließt mit Esc oder Klick daneben; bleibt beim Scrollen über dem Wort.

### Zeitleiste (Signatur)
Canvas auf Papier, Spurnamen links in der Beschriftungsspalte. Welle in Schiefer, gespielt in Tinte. Text-Spur: nah herangezoomt der Text zwischen den Ankern, jedes Wort einzeln gefärbt (ungesprochen `ink-2`, gesprochen Tinte, korrigiert rot), mit Ausblendung am Überlauf. Sprecher als Balken in Sprecherfarbe mit weißem Namen (ausgeblendet 20 % mit `ink-3`). Sprache: Deutsch als Standard in Nebelgrau, erkannt oder festgelegt in `ink-3`, Fremdsprachen in Sprachfarbe, von Hand festgelegt rot umrandet. Regie in Blau (Musik und Gesang 85 %). Zweifel als gelbe Balken nach Konfidenz, „neu erkannt“ blau, „ergänzt“ als umrandeter Balken in `ink-2`. Rotstift als Rotstift-Hauch-Bereiche mit roter Umrandung und Beschriftung, Korrekturen als rote Marken.
- **Abspielkopf:** 2-px-Tintenlinie mit Tintenpunkt, darin Tannengrün.
- **Überfahrener Bereich:** Auswahl-Hauch mit 2 px Archivcyan-Rahmen.
- **Übersicht:** die ganze Aufnahme auf Nebelgrau (mit Video als Bildstreifen unter Tinte 28 %), Welle, 4-px-Sprecherstreifen unten, rote Korrekturmarken oben, der sichtbare Ausschnitt als Fenster. Ziehen verschiebt, Doppelklick springt.
- **Zoom:** Tasten 32×26 px im Zeitlineal (Hover Nebelgrau), dazu Mausrad, Umschalt+Rad verschiebt, `+`/`−`.
- **Laufband:** Tintenschild (440 px, 8 px Ecken) unter der Maus, Kopfzeile mit Zeit, Sprecher, Sprache, Regie in Nebelgrau; darunter ein durchlaufender Wortstreifen (1rem) mit weichen Rändern, Mittellinie und aktuellem Wort in `signal-on-ink`, korrigierte Wörter in Rot auf Tinte.

### Seitenspalte
Papier mit Haarlinie links, 1,375rem Innenabstand. Oben das Video (klebt beim Scrollen, bei Audio unsichtbar). Darunter „Sprecher“ als Objektschilder (siehe unten), dann „Clips“: Schlagworte als Filter (gewählt in Tinte), je Clip ein Häkchen, der Titel mit der Klammer darüber (springt zum Clip), Zeit und Dauer, Schlagworte als Nebel-Marken und drei 44-px-Knöpfe (nur ihn abspielen, exportieren, bearbeiten); ab zwei Clips eine Nebel-Fläche mit „alle auswählen“, „Nacheinander abspielen“ und „Zusammenschnitt exportieren“ als Tintenknopf. Danach die Korrekturen. „Sprecher“ als Objektschilder: 0,75rem-Punkt in Sprecherfarbe, Name 600 / 1rem (öffnet das Sprechermenü), Sprechdauer als Zeitmarke, zwei 44-px-Schaltknöpfe (Zielscheibe: nur diesen zeigen, Auge: ausblenden), Haarlinie darunter. Ausgeblendet: Punkt hohl, Name durchgestrichen in `ink-3`. Am Ende „Zeichen im Text“ als Legende der Linienarten, des Ankers und des Textmarkers.

### Live
Live recordings are rows of the library like all others (a microphone for one made by hand, a keyboard for a dictation, a cable for a program); under „Live“ in the sidebar they stand alone, with the filters Von Hand, Diktate, Aus Programmen and „Aufnahme einrichten“ in the head. One that runs says „Nimmt auf …“ with the breathing green dot.
- **Recording** (`Recorder.svelte`, on every page): „Aufnehmen“ in the sidebar turns into the fir green „Beenden“ with the clock, then „Wird beendet …“ until the last words are there. Two paper dialogs belong to it: the reminder to ask for consent before system audio is recorded (with „Nicht mehr erinnern“), and the name once it has ended, the suggestion selected so that typing replaces it. Closing the second keeps the suggestion. The notice then says that it is being transcribed.
- **New recording** (`/live` while nothing runs): one sheet of at most 48rem with „Aufnahme starten“, the source as three rows to choose from, microphone, switches, and „Meine Stimme“. The same parts stand in the settings under „Live und Diktieren“.
- **Opened recording** (`Aufnahme.svelte`): the head of every opened recording, below the name source and language, „Text kopieren“ and „Teilen“. Darunter das Blatt auf Nebel: Satz für Satz im Zweispalter, Randspalte 7,5rem mit Zeitmarke und beim Quellenwechsel der Quelle als Sprecher-Label (Mikrofon `spk0`, Systemaudio `spk1`), Text in Manuskriptgröße. Der Satz, der gerade gesprochen wird, steht in `ink-2` mit atmendem grünem Punkt; der Text scrollt mit, solange man unten ist. Once the full transcription is done, the page gives way to the editor.
- **Aufnahmeleiste (Signatur):** Tintenleiste unten, only while the recording runs: Papierknopf „Beenden“, die Laufzeit mit grünem Punkt, der eingestellte Stand. Pegel als 0,5rem-Balken in `signal-on-ink` auf Papier 16 %. Rechts „Einrichten“ mit feinem Rand; es öffnet über der Leiste ein Papierfenster (10 px, Schwebend hell) mit denselben Bausteinen wie „Neue Aufnahme“.
- **Requests from programs** (`Anfragen.svelte`, Einstellungen › Programme): rows with service, program and what it asked for, the newest eight and the rest on demand; a row opens request, response and times in a paper dialog.

### Einfache Seiten
Einstellungen und Lizenzen: Seitentitel mit Einleitung in `ink-2` (höchstens 60ch), darunter Blätter. Listen als Zeilen mit Haarlinien in Nebelgrau, jede Zeile ein ganzes Klickziel; Fortschritt als 0,5rem-Balken in Tannengrün auf Nebelgrau.

- **Library** (`$lib/library/Library.svelte`): one list of everything, recordings and images, grouped by day (see *Rows, menus and selection bar*). It takes the whole width beside the sidebar and has no sheets. The section comes from the address (`/` all, `/?in=…` a folder, a tag or the trash; `?show=` the filter) and is chosen in the sidebar. The window scrolls; only the rows in sight are in the page, and the day at the top edge stays readable under the head. **Head** (sticky): page title 1.625rem with the name of the section, behind a folder „…“ to disconnect it; on the right the field that narrows this list down („Diese Liste filtern“, with the filter symbol, since the magnifier belongs to the search over everything; gives way first where it is tight) and „Dateien hinzufügen“ (filled unless a folder is suggested). Below, the filters as tabs (Alle, Offen, Bilder, and „In Arbeit“ only while something is), on the right the order (Datum, Name, Länge) and the switch for the preview. No counters but on „Offen“ and „In Arbeit“. **Preview** (`Preview.svelte`, off by default, remembered, from 1180 px): beside the list, one recording to listen to and read, with „Editor öffnen“; nothing is edited there; a click then shows it, a double-click opens it. Above the text stands the summary (see *Summary*). **States:** a failure says why in plain words in `red-200` in the row; what the program itself said is behind „Einzelheiten“, and the download of a package that is missing is offered, in the preview and on the recording's own page. An empty library invites to drop a recording. **Trash:** its own section at the foot of the sidebar, grouped by the day something went there; „Papierkorb leeren“ and „Endgültig löschen“ ask first and name the corrections and clips that go with it. Nothing leaves it by itself, and files in connected folders are never deleted.
- **From file to text:** files dropped anywhere or added start at once with the defaults of the settings. The notice says so and offers „Optionen ändern“ (`Options.svelte`), also on what already runs, which then starts again; the same entry is in the menu of a row that waits, runs or failed. Whoever switched that off in the settings chooses the options first.
- **Name and tags:** a paper dialog: the name with the file name as placeholder, tags separated by commas, those in use as toggle buttons. Tags stand behind the name in the row as mist marks (three at most) and in the sidebar under „Schlagworte“.
- **File details:** a paper dialog: listening at the top, below a hairline the facts in two columns (name `ink-2`, value ink): file name, place, size, length, recorded, created, modified, format, sound, picture, transcript.
- **First start:** in place of the library until it is answered (`FirstStart.svelte`), a column of at most 48rem: page title and one sentence, then one sheet with what can be downloaded. Each row is a click target of 4.5rem: checkbox, name (600) with one line in `ink-2` below, size at the right in tabular figures. The graphics card is a row only where there is one the app can use, and is checked. Below, the one filled button names the sum ("Download 1.1 GB", or "Continue without a download"); beside it, only while the card is checked, NVIDIA's two agreements as links. No steps, no second page.
- **Packages** (Settings › Models, `Packages.svelte`): rows with hairlines. Left a 3rem square with the package's symbol, on `green-10` once it is there, on mist otherwise; name (h3, 1.125rem), what it is for, then its state in words with the size: "Ready" with a tick in `signal-text`, the progress bar, "Not downloaded", or what failed in red with the technical part closed below it. Right "Download" with an outline, "Remove" without one. "Details" holds the parts with sizes and paths and the choice of a model. Removing asks in a dialog that says what stops working and that recordings and texts stay. Where a package is missing, the message offers its download at that place (`PackageOffer.svelte`) instead of sending one to the settings.
- **Einstellungen:** sechs Kategorien (Transkribieren, Live und Diktieren, Text in Bildern, Modelle, Programme, System), zu sehen ist immer eine. Das Menü zeigt die Kategorien als Zeilen (500, `ink-2`), die offene auf der Tönung `chosen` (600) wie der aktive Eintrag der Seitenleiste; darunter ihre Abschnitte eingerückt an einer Haarlinie (500), der Abschnitt im Blick kräftig in Tinte mit einer Marke in Tannengrün links. Schmal bleibt nur die Leiste der Kategorien. A section shows what people change; what few need (threads, paths, the AI service for images, trying out a reader) stands closed under a "Details" at its end. A link to something inside opens it (`#paket-speech`, `#teil-kroko`). Unter Programme › Zugriff stehen Webseiten, die fragen, zuoberst auf Signal-Hauch.
- **Anfrage einer Webseite:** auf jeder Seite oben rechts ein schwebendes Papierfenster (10 px) mit grünem Rand: „Darf <Adresse> Transcribe nutzen?“, ein Satz, was sie dann darf, Erlauben als Tintenknopf, Ablehnen mit Rand. Startet Transcribe nicht mit Windows, folgt nach einer Haarlinie der Vorschlag, das und das Weiterlaufen im Hintergrund einzuschalten (Einschalten, „Nein, danke“ ohne Rand); ohne Anfrage steht der Vorschlag allein, sobald ein Programm Transcribe genutzt hat.

## Do's and Don'ts

### Do:
- **Do** jede menschliche Änderung im Editor in Redaktionsrot zeigen, in Text und Zeitleiste zugleich (The Rotstift Rule).
- **Do** neue Editorfarben als Rolle auf `.editor` anlegen und auf eine Moliri-Stufe legen (The Moliri-Stufen Rule); neue Bedeutungsfarben vorher gegen Rot, Regie-Blau, Tannengrün und die Sprecherfarben prüfen (The Freihalte Rule).
- **Do** use fir green for what runs, is on or is chosen, with paper text on it, and `signal-on-ink` on ink (The Signal Rule).
- **Do** gemischte Töne mit `color-mix(in oklab, …)` aus Moliri-Stufen bilden, wie Moliris Knopf-Hover.
- **Do** Klickziele mindestens `--hit` (44 px) hoch halten und jede Funktion auch ohne Tastenkürzel und ohne Hover erreichbar machen.
- **Do** Moliri-Komponenten aus `$lib/moliri` nehmen, wo es sie gibt, und Abweichungen in `system.scss` vornehmen, nicht in der gespiegelten Datei.
- **Do** Zeiten mit Tabellenziffern setzen (The Ziffern-Heißt-Zeit Rule).
- **Do** Zustände durch Linienart unterscheiden: durchgezogen für Feststehendes, gepunktet für Zweifel, gestrichelt für Eingeklapptes.
- **Do** für neue Seiten denselben Rahmen (Seitenleiste, Hinweis), Papier auf Nebelgrau und die Ecken und Kanten aus `system.scss` verwenden; Editor-Seiten tragen Tinte nur als schwebende Leisten.

### Don't:
- **Don't** Redaktionsrot im Editor für Fehler, Warnungen, Löschen ohne menschlichen Bezug oder Hervorhebung einsetzen.
- **Don't** Schiefer (`neutral-50`) als Schrift auf Papier setzen.
- **Don't** build pills (fully rounded buttons, tabs, bars), ink outlines of 2 px and more, or write a radius as a number: the four `--r-…` steps are all there is.
- **Don't** bring back the bright signal green, also not as a small dot.
- **Don't** Hex-Werte in Komponenten schreiben oder `frontend/src/lib/moliri/` von Hand ändern.
- **Don't** Blau als Bedienakzent nutzen; im Editor ist Blau Regie.
- **Don't** den Standard-Editor bauen: graue Fläche, blauer Allzweck-Akzent, Wellenform-Kasten als Mittelpunkt.
- **Don't** „ergänzt“ oder andere Maschinenzustände mit einer Farbe kennzeichnen, die als Sprecher lesbar ist.
- **Don't** Versalien mit Sperrung als Vorspann über Überschriften setzen.
- **Don't** Werte der früheren statischen Seiten übernehmen (`#1c2b45` als Clipfarbe, eigene Schriftdateien).
- **Don't** Schriftfamilien beim Namen nennen; nur `var(--font-ui)` und `var(--font-mono)` (The Ein-Name Rule).
- **Don't** Zweifel und Rotstift in benachbarten Tönen zeigen (The Gewissheit-gegen-Zweifel Rule).
- **Don't** harte, versetzte Schatten verwenden.
