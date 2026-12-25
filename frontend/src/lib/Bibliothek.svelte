<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Bibliothek, die Startseite, im Rahmen aus Seitenleiste und Hinweis (routes/+layout.svelte). Welcher
     Bereich zu sehen ist, steht in der Adresse (?in=…, library/store.svelte.js): alle Aufnahmen, ein
     verbundener Ordner, dessen Aufnahmen bleiben, wo sie sind (ihr Transkript liegt als
     „….transcribe.json“ daneben, internal/sidecar), ein Schlagwort oder die ausgeblendeten. Für den
     Bereich: was gerade transkribiert wird oder gescheitert ist, die Aufnahmen ohne Transkript zum
     Einreihen und die transkribierten als Liste, jede mit dem Anfang ihres Transkripts, wer spricht
     und wie viel schon von Hand korrigiert ist; ein Klick öffnet sie im Editor. Jede Aufnahme lässt
     sich benennen und verschlagworten (Beschriften.svelte). Ausgeblendete verschwinden aus allen
     Bereichen und stehen nur unter „Ausgeblendet“; so lässt sich auch in einem verbundenen Ordner
     aufräumen, in dem Transcribe nichts löscht. Jede Aufnahme, mit Transkript oder ohne, lässt sich
     vorn in ihrer Zeile anhören; dann klebt unten eine Abspielleiste. Das i-Symbol öffnet ihre Details
     (Dateiinfo.svelte). Bilder stehen hier wie Aufnahmen: statt des Anhörens ein kleines Bild, statt
     des Transkripts ihr erkannter Text; eingereiht wird ihr Lesen (Leseoptionen.svelte), und ein Klick
     öffnet sie mit dem OCR-Editor (/image). Steht unter / und, für alte Lesezeichen, unter /queue. -->
<script>
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import AuftragsOptionen from '$lib/AuftragsOptionen.svelte';
	import Beschriften from '$lib/Beschriften.svelte';
	import Dateiinfo from '$lib/Dateiinfo.svelte';
	import Leseoptionen from '$lib/Leseoptionen.svelte';
	import Abspielen from '$lib/live/Abspielen.svelte';
	import { notice } from '$lib/library/notice.svelte.js';
	import PackageOffer from '$lib/library/PackageOffer.svelte';
	import { ACTIVE as LAUFEND, inSection, library, sectionUrl } from '$lib/library/store.svelte.js';
	import { ANNEHMEN, BILD, beschriften, dauer, einreihen, groesse, lesesprache, post, upload, vorgaben } from '$lib/api.js';
	import { sprachname } from '$lib/live/stand.svelte.js';
	import { meldung as serverText, schritt } from '$lib/meldungen.js';
	import MoliriLogo from '$lib/MoliriLogo.svelte';
	import { HANDBUCH, MIT_MOLIRI, MOLIRI } from '$lib/moliri-links.js';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import plural from '../locales/plural.js';

	/** @typedef {import('$lib/library/store.svelte.js').Recording} Aufnahme */
	/** @typedef {import('$lib/library/store.svelte.js').Summary} Inhalt */
	/** @typedef {import('$lib/library/store.svelte.js').Job} Auftrag */

	const STATUS = /** @type {Record<string, string>} */ ({
		queued: /* @wc-include */ 'waiting',
		running: /* @wc-include */ 'running',
		paused: /* @wc-include */ 'paused',
		canceling: /* @wc-include */ 'cancelling',
		error: /* @wc-include */ 'Error'
	});

	const SORTEN = /** @type {const} */ ([
		{ wert: 'zuletzt', name: /* @wc-include */ 'Last edited' },
		{ wert: 'name', name: /* @wc-include */ 'Name' },
		{ wert: 'laenge', name: /* @wc-include */ 'Length' }
	]);

	const aufnahmen = $derived(library.recordings);
	const ordner = $derived(library.folders);
	const offline = $derived(library.offline);
	const angehalten = $derived(library.paused);
	const liveHaelt = $derived(library.liveHolds);
	const richtetEin = $derived(library.settingUp);
	/** the section from the address: 'all', 'hidden', the path of a folder or 'tag:…' */
	const bereich = $derived(page.url.searchParams.get('in') ?? 'all');
	let schaltet = $state(false);
	/** Namen der angekreuzten Aufnahmen */
	let gewaehlt = $state(/** @type {string[]} */ ([]));
	/** @type {import('$lib/api.js').Optionen} */
	let optionen = $state({ speakers: '', language: 'auto' });
	/** wie Bilder gelesen werden, die eingereiht werden */
	/** @type {import('$lib/api.js').Lesen} */
	let lesen = $state({ engine: '', languages: lesesprache(), layout: 'auto' });
	/** wo erkannt wird (Einstellungen): local, api oder both */
	let erkennung = $state('local');
	let laedtHoch = $state(false);
	let reiht = $state(false);
	let suche = $state('');
	let sorte = $state(/** @type {'zuletzt' | 'name' | 'laenge'} */ ('zuletzt'));
	/** Uhr für die Laufzeit laufender Aufträge, in Sekunden */
	let jetzt = $state(Date.now() / 1000);
	/** die Aufnahme, nach deren Löschen gerade gefragt wird */
	let loeschen = $state(/** @type {Aufnahme | null} */ (null));
	let loescht = $state(false);
	/** @type {HTMLDialogElement} */
	let rueckfrage;
	/** @type {Beschriften} */
	let beschrifter;
	/** die Aufnahme in der Abspielleiste, und ob sie gerade steht */
	let spielt = $state(/** @type {Aufnahme | null} */ (null));
	let pausiert = $state(true);
	/** @type {Abspielen | undefined} */
	let spieler = $state();
	/** @type {Dateiinfo} */
	let details;

	/** the search field */
	let suchfeld = $state(/** @type {HTMLInputElement | undefined} */ (undefined));

	const nachName = $derived(library.byName);
	const letzter = $derived(library.jobOf);
	/** all tags in use, on hidden recordings too, to pick from when tagging */
	const alleSchlagworte = $derived([...new Set((aufnahmen ?? []).flatMap((a) => a.tags))]);
	/** der gewählte Ordner, wenn einer gewählt ist */
	const imOrdner = $derived(ordner.folders.find((o) => o.path === bereich) ?? null);
	/** was gerade transkribiert wird oder zuletzt gescheitert ist, im Bereich */
	const inArbeit = $derived(
		[...letzter.values()].filter((j) => {
			if (!LAUFEND.includes(j.status) && j.status !== 'error') return false;
			const a = nachName.get(j.audio);
			return a ? inSection(a, bereich) : bereich === 'all';
		})
	);
	const laufend = $derived(inArbeit.filter((j) => LAUFEND.includes(j.status)));
	const imBereich = $derived((aufnahmen ?? []).filter((a) => inSection(a, bereich)));
	/** Aufnahmen ohne Transkript, die auch nicht gerade in Arbeit sind */
	const neu = $derived(imBereich.filter((a) => !a.summary && !inArbeit.some((j) => j.audio === a.name)));
	const fertig = $derived(imBereich.filter((a) => a.summary));
	/** the one filled button of the page: the step most likely next (DESIGN.md, Buttons) */
	const gefuellt = $derived(ordner.hint ? 'verbinden' : neu.length ? 'transkribieren' : aufnahmen?.length ? 'hinzufuegen' : 'waehlen');
	/** was unter den angekreuzten (sonst unter den neuen) ist: Aufnahmen, Bilder; danach richten sich die Optionen und der Knopf */
	const wahl = $derived(gewaehlt.length ? gewaehlt.map((n) => nachName.get(n)).filter((a) => !!a) : neu);
	const mitAufnahmen = $derived(wahl.some((a) => !a.image));
	const mitBildern = $derived(wahl.some((a) => a.image));

	const regal = $derived.by(() => {
		const q = suche.trim().toLowerCase();
		const treffer = q
			? fertig.filter((a) =>
					[a.title, a.file, a.dir ?? '', a.summary?.preview ?? '', ...a.tags, ...(a.summary?.speakers ?? []).map((s) => s.name)].some((t) =>
						t.toLowerCase().includes(q)
					)
				)
			: fertig;
		const nach = {
			zuletzt: (/** @type {Aufnahme} */ a, /** @type {Aufnahme} */ b) => (b.summary?.done ?? 0) - (a.summary?.done ?? 0),
			name: (/** @type {Aufnahme} */ a, /** @type {Aufnahme} */ b) => a.title.localeCompare(b.title, getLocale()),
			laenge: (/** @type {Aufnahme} */ a, /** @type {Aufnahme} */ b) => (b.summary?.duration ?? 0) - (a.summary?.duration ?? 0)
		}[sorte];
		return treffer.toSorted(nach);
	});

	/** wie ein Auftrag seine Aufnahme nennt: wie die Bibliothek, sonst der Name ohne Endung
	 * @param {string} name */
	const titel = (name) => nachName.get(name)?.title ?? name.replace(/^~[0-9a-f]{10}~/, '').replace(/\.[^.]+$/, '');

	/** wo eine Aufnahme liegt, wenn das neben ihrem Namen etwas sagt: ihr Unterordner und, unter
	 * allen Aufnahmen, ihr Ordner
	 * @param {Aufnahme} a */
	function ort(a) {
		if (a.source !== 'folder') return bereich === 'all' && a.source === 'live' ? /* @wc-include */ 'Live' : '';
		const name = ordner.folders.find((o) => o.path === a.folder)?.name ?? '';
		return [bereich === 'all' ? name : '', a.dir ?? ''].filter(Boolean).join(' / ');
	}

	/** wann, so kurz wie möglich: heute um 14:05, gestern, 12. Okt. oder 12. Okt. 2025
	 * @param {number} sek */
	function wann(sek) {
		const d = new Date(sek * 1000);
		const h = new Date();
		const tage = Math.round(
			(new Date(h.getFullYear(), h.getMonth(), h.getDate()).getTime() -
				new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()) /
				864e5
		);
		if (tage === 0) {
			const uhrzeit = d.toLocaleTimeString(getLocale(), { hour: '2-digit', minute: '2-digit' });
			return /* @wc-include */ `today, ${uhrzeit}`;
		}
		if (tage === 1) return /* @wc-include */ 'yesterday';
		return d.toLocaleDateString(getLocale(), {
			day: 'numeric',
			month: 'short',
			...(d.getFullYear() !== h.getFullYear() && { year: 'numeric' })
		});
	}

	/** wann die Aufnahme entstand: wie die Datei selbst es sagt, sonst das Frühere von angelegt und geändert (eine kopierte
	 * Datei ist neu angelegt, aber nicht neu geändert)
	 * @param {Aufnahme} a @returns {[number, 'aufgenommen' | 'angelegt' | 'geaendert']} Sekunden und was das ist */
	function entstanden(a) {
		const t = a.media?.recorded ? Date.parse(a.media.recorded) / 1000 : NaN;
		if (!isNaN(t)) return [t, 'aufgenommen'];
		return a.created && a.created < a.added ? [a.created, 'angelegt'] : [a.added, 'geaendert'];
	}

	/** @param {number} sek */
	const datum = (sek) =>
		new Date(sek * 1000).toLocaleString(getLocale(), { day: 'numeric', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit' });

	/** what entstanden() says, as a sentence for a tooltip
	 * @param {string} was @param {number} sek */
	function entstandenAm(was, sek) {
		const am = datum(sek);
		if (was === 'aufgenommen') return /* @wc-include */ `Recorded on ${am}`;
		if (was === 'angelegt') return /* @wc-include */ `Created on ${am}`;
		return /* @wc-include */ `Modified on ${am}`;
	}

	/** when it was transcribed, and what entstanden() says, for the tooltip on a transcript's date
	 * @param {number} fertigSek @param {string} was @param {number} sek */
	function transkribiertAm(fertigSek, was, sek) {
		const fertigAm = datum(fertigSek);
		const am = datum(sek);
		if (was === 'aufgenommen') return /* @wc-include */ `Transcribed on ${fertigAm}, recorded on ${am}`;
		if (was === 'angelegt') return /* @wc-include */ `Transcribed on ${fertigAm}, created on ${am}`;
		return /* @wc-include */ `Transcribed on ${fertigAm}, modified on ${am}`;
	}

	/** when the text of an image was recognised, for the tooltip on its date
	 * @param {number} sek */
	function erkanntAm(sek) {
		const am = datum(sek);
		return /* @wc-include */ `Text recognised on ${am}`;
	}

	/** das Format, wie die Endung es nennt: MP3, WAV, MP4
	 * @param {string} name */
	const endung = (name) => (name.match(/\.([^.]+)$/)?.[1] ?? '').toUpperCase();

	/** Format und Ton in Worten, für den Hinweis über dem Format
	 * @param {Aufnahme} a */
	const formatInWorten = (a) => [a.media?.format, a.media?.codec].filter(Boolean).join(' · ') || undefined;

	/** die Optionen eines Auftrags in Worten
	 * @param {Auftrag} j */
	function wie(j) {
		if (BILD.test(j.audio)) return /* @wc-include */ 'Text recognition';
		const o = j.options;
		const sprecher = o.speakers || ({ interview: 2, vortrag: 1 })[o.preset];
		return [
			sprecher ? plural(sprecher, ['# speaker', '# speakers']) : /* @wc-include */ 'Speakers: automatic',
			o.language && o.language !== 'auto' ? sprachname(o.language) : '',
			o.engine === 'api' ? /* @wc-include */ 'via the API' : ''
		]
			.filter(Boolean)
			.join(' · ');
	}

	/** gerade fertig geworden: in den letzten 24 Stunden von einem Auftrag transkribiert
	 * @param {Aufnahme} a */
	function frisch(a) {
		const j = letzter.get(a.name);
		return j?.status === 'done' && !!j.finished && jetzt - j.finished < 86400;
	}

	/** Connects the folder next to the EXE as suggested, or turns the suggestion down.
	 * @param {boolean} ja @param {string} path */
	async function vorschlag(ja, path) {
		try {
			await (ja ? library.connect(path) : library.changeFolders('decline', path));
		} catch (e) {
			notice.fail(e);
		}
	}

	async function transkribieren() {
		if (!gewaehlt.length) {
			notice.say(/* @wc-include */ 'Please choose at least one recording.');
			return;
		}
		reiht = true;
		try {
			const nurBilder = gewaehlt.every((g) => nachName.get(g)?.image);
			const n = await einreihen(gewaehlt, optionen, mitBildern ? { ...lesen } : undefined);
			notice.say(
				!n
					? /* @wc-include */ 'Already in progress.'
					: nurBilder
						? plural(n, ['The text of one image is being recognised.', 'The text of # images is being recognised.'])
						: plural(n, ['One recording is being transcribed.', '# recordings are being transcribed.'])
			);
			gewaehlt = [];
			library.refresh();
		} catch (e) {
			notice.fail(e);
		} finally {
			reiht = false;
		}
	}

	/** Ein Transkript neu berechnen: Korrekturen von Hand bleiben dabei erhalten.
	 * @param {Aufnahme} a */
	async function neuTranskribieren(a) {
		try {
			const n = await einreihen([a.name], optionen);
			notice.say(
				!n
					? /* @wc-include */ 'Already in progress.'
					: a.image
						? /* @wc-include */ `The text of “${a.title}” is being recognised again. Your corrections are kept.`
						: /* @wc-include */ `“${a.title}” is being transcribed again. Your corrections are kept.`
			);
			library.refresh();
		} catch (e) {
			notice.fail(e);
		}
	}

	/** @param {Auftrag} j @param {'cancel' | 'retry' | 'remove'} was */
	async function aktion(j, was) {
		try {
			await post(`/api/queue/${j.id}/${was}`);
		} catch (e) {
			notice.fail(e);
		}
		library.refresh();
	}

	/** Von Hand pausieren oder fortsetzen; die laufende Transkription bleibt dabei an ihrer Stelle. */
	async function pause() {
		schaltet = true;
		await library.pause();
		schaltet = false;
	}

	async function alleAbbrechen() {
		try {
			await post('/api/queue/cancel-all');
		} catch (e) {
			notice.fail(e);
		}
		library.refresh();
	}

	/** @param {Event & { currentTarget: HTMLInputElement }} e */
	async function hochladen(e) {
		const input = e.currentTarget;
		laedtHoch = true;
		try {
			const namen = [];
			for (const f of input.files ?? []) {
				notice.say(/* @wc-include */ `Uploading ${f.name}…`, { stay: true });
				try {
					namen.push(await upload(f));
				} catch (err) {
					notice.say(`${f.name}: ${/** @type {Error} */ (err).message}`, { error: true });
					return;
				}
			}
			input.value = '';
			notice.say(
				namen.length === 1
					? /* @wc-include */ 'Uploaded. It is now under “Not transcribed yet”.'
					: /* @wc-include */ 'Uploaded.'
			);
			// Hochgeladenes gehört zu keinem Ordner: es steht unter allen Aufnahmen und ist gleich angekreuzt, ein
			// Klick auf „Transkribieren“ genügt
			if (bereich !== 'all') {
				await goto('/');
				await tick();
			}
			gewaehlt = [...new Set([...gewaehlt, ...namen])];
			library.loadRecordings();
		} finally {
			laedtHoch = false;
		}
	}

	/** Wird die Aufnahme gerade transkribiert? Dann lässt sie sich nicht löschen; wartet sie nur, wird der Auftrag mit ihr abgebrochen.
	 * @param {Aufnahme} a */
	function inBearbeitung(a) {
		const s = letzter.get(a.name)?.status;
		return s === 'running' || s === 'canceling';
	}

	/** Löschen lässt sich, was in Transcribe liegt; in einem verbundenen Ordner löscht es nie etwas.
	 * @param {Aufnahme} a */
	function fragLoeschen(a) {
		loeschen = a;
		rueckfrage.showModal();
	}

	async function loeschenBestaetigt() {
		const a = loeschen;
		if (!a) return;
		loescht = true;
		try {
			await post(`/api/delete?name=${encodeURIComponent(a.name)}`);
			notice.say(/* @wc-include */ `“${a.title}” has been deleted.`);
			gewaehlt = gewaehlt.filter((n) => n !== a.name);
			if (spielt?.name === a.name) spielt = null;
		} catch (e) {
			notice.fail(e);
		} finally {
			loescht = false;
			rueckfrage.close();
		}
		library.refresh();
	}

	/** @param {Aufnahme} a */
	function fragBeschriften(a) {
		beschrifter.open(a);
	}

	/** Die Aufnahme anhören, oder anhalten und weiterspielen, wenn sie schon in der Leiste ist.
	 * @param {Aufnahme} a */
	function anhoeren(a) {
		if (spielt?.name === a.name && spieler) spieler.umschalten();
		else spielt = a;
	}

	/** Die Details spielen selbst ab; die Leiste geht dafür zu.
	 * @param {Aufnahme} a */
	function zeigeDetails(a) {
		spielt = null;
		details.open(a);
	}

	/** Gespeichert im Dialog: gleich zeigen, dann vom Server holen.
	 * @param {{ stem: string }} a @param {{ title: string, tags: string[], hidden: boolean }} stand */
	function beschriftet(a, stand) {
		const warVersteckt = aufnahmen?.find((x) => x.stem === a.stem)?.hidden;
		library.patch(a.stem, stand);
		if (warVersteckt !== undefined && stand.hidden !== warVersteckt) sichtbarGemacht(a.stem, stand.title, stand.hidden);
		else notice.say(/* @wc-include */ `“${stand.title}” is saved.`);
		library.loadRecordings();
	}

	/** Ausblenden oder wieder einblenden, ohne Dialog, mit „Rückgängig“.
	 * @param {Aufnahme} a @param {boolean} hidden */
	async function ausblenden(a, hidden) {
		try {
			const stand = await beschriften(a.stem, { hidden });
			library.patch(a.stem, stand);
			sichtbarGemacht(a.stem, stand.title, hidden);
		} catch (e) {
			notice.fail(e);
		}
		gewaehlt = gewaehlt.filter((n) => n !== a.name);
		library.loadRecordings();
	}

	/** @param {string} stem @param {string} title @param {boolean} hidden */
	function sichtbarGemacht(stem, title, hidden) {
		const a = aufnahmen?.find((x) => x.stem === stem);
		notice.say(
			hidden
				? /* @wc-include */ `“${title}” is hidden. The file stays where it is; you can show it again under “Hidden” on the left.`
				: /* @wc-include */ `“${title}” is shown again.`,
			{ actions: a ? [{ label: /* @wc-include */ 'Undo', run: () => ausblenden(a, !hidden) }] : [] }
		);
	}

	/** was von Hand am Transkript getan wurde: „2 Korrekturen von Hand und 1 Clip“
	 * @param {Inhalt} s */
	function arbeitInWorten(s) {
		const korrekturen = s.edits ? plural(s.edits, ['# manual correction', '# manual corrections']) : '';
		const clips = s.clips ? plural(s.clips, ['# clip', '# clips']) : '';
		return korrekturen && clips ? /* @wc-include */ `${korrekturen} and ${clips}` : korrekturen || clips;
	}

	/** Der Editor öffnet die Aufnahme, die hier zuletzt gewählt wurde. */
	function imEditor(/** @type {string} */ stem) {
		try {
			localStorage.setItem('ed:stem', stem);
		} catch {
			// ohne Speicher öffnet der Editor die zuletzt dort gewählte Aufnahme
		}
	}

	/** @param {Auftrag} j */
	function laufzeit(j) {
		if (!j.started) return '';
		return dauer((j.finished || jetzt) - j.started);
	}

	// another section: selection and search belong to the one before
	$effect(() => {
		bereich;
		gewaehlt = [];
		suche = '';
	});

	// a disconnected folder, a tag no recording has any more, and "Hidden" without a recording are no
	// sections any more
	$effect(() => {
		if (!library.exists(bereich)) goto('/', { replaceState: true });
	});

	// where "back" from an opened recording leads
	$effect(() => library.setBack(sectionUrl(bereich)));

	// "Search" in the sidebar leads into the search field
	$effect(() => {
		if (!library.searchWanted || !suchfeld) return;
		library.searchWanted = false;
		suchfeld.scrollIntoView({ block: 'center' });
		suchfeld.focus({ preventScroll: true });
	});

	onMount(() => {
		library.watched = true;
		library.look();
		library.loadJobs();
		vorgaben()
			.then(({ dropMode: _, erkennung: e, ...o }) => {
				optionen = o;
				erkennung = e;
			})
			.catch(() => {});
		const t = setInterval(() => (jetzt = Date.now() / 1000), 2000);
		return () => {
			clearInterval(t);
			library.watched = false;
			library.searchWanted = false;
		};
	});
</script>

<svelte:head><title>Library · Transcribe by Moliri</title></svelte:head>

<!-- vorn in jeder Zeile: anhören, in Signalgrün, solange sie spielt -->
{#snippet abspielknopf(/** @type {Aufnahme} */ a)}
	{#if a.image}
		{@render vorschau(a)}
	{:else}
		{@render anhoerknopf(a)}
	{/if}
{/snippet}

<!-- ein Bild statt des Anhörens: klein, wie es ist; ein Klick öffnet seinen Text -->
{#snippet vorschau(/** @type {Aufnahme} */ a)}
	<a class="vorschau" href="/image?stem={encodeURIComponent(a.stem)}" title="Open {a.title}" aria-label="Open {a.title}">
		<img src={a.view} alt="" loading="lazy" />
	</a>
{/snippet}

{#snippet anhoerknopf(/** @type {Aufnahme} */ a)}
	{@const laeuft = spielt?.name === a.name && !pausiert}
	<button
		class="anhoeren"
		class:laeuft
		type="button"
		title={laeuft ? /* @wc-context: te_pause_short */ /* @wc-include */ 'Pause' : /* @wc-include */ 'Listen'}
		aria-label={laeuft ? /* @wc-include */ `Pause ${a.title}` : /* @wc-include */ `Listen to ${a.title}`}
		onclick={() => anhoeren(a)}
	>
		{#if laeuft}<IconMaterialSymbolsPauseRounded aria-hidden="true" />{:else}<IconMaterialSymbolsPlayArrowRounded aria-hidden="true" />{/if}
	</button>
{/snippet}

<!-- je Aufnahme: Details, Name und Schlagworte, dann Löschen oder, wo Transcribe nichts löscht
     (verbundene Ordner), Ausblenden; unter „Ausgeblendet“ statt beidem Einblenden -->
{#snippet knoepfe(/** @type {Aufnahme} */ a)}
	<button class="neu-tx" type="button" title="File details" aria-label="Details for {a.title}" onclick={() => zeigeDetails(a)}>
		<IconMaterialSymbolsInfoOutlineRounded aria-hidden="true" />
	</button>
	<button class="neu-tx" type="button" title="Name and tags" aria-label="Name and tags of {a.title}" onclick={() => fragBeschriften(a)}>
		<IconMaterialSymbolsSellOutline aria-hidden="true" />
	</button>
	{#if a.hidden}
		<button class="neu-tx" type="button" title="Show again" aria-label={/* @wc-context: library_hide */ /* @wc-include */ `Show ${a.title} again`} onclick={() => ausblenden(a, false)}>
			<IconMaterialSymbolsVisibilityOutlineRounded aria-hidden="true" />
		</button>
	{:else if a.source === 'folder'}
		<button
			class="neu-tx"
			type="button"
			title="Hide; the file stays in the folder"
			aria-label="Hide {a.title}"
			onclick={() => ausblenden(a, true)}
		>
			<IconMaterialSymbolsVisibilityOffOutlineRounded aria-hidden="true" />
		</button>
	{:else}
		<button
			class="weg"
			type="button"
			disabled={inBearbeitung(a)}
			title={inBearbeitung(a) ? /* @wc-include */ 'Being transcribed right now; cancel first, then delete' : /* @wc-include */ 'Delete'}
			aria-label="Delete {a.title}"
			onclick={() => fragLoeschen(a)}
		>
			<IconMaterialSymbolsDeleteOutlineRounded aria-hidden="true" />
		</button>
	{/if}
{/snippet}

<main>
	<header class="kopf">
		<div class="kopftext">
			<h1>Library</h1>
			<p>Your recordings and images with their transcripts and texts. You can also simply drag new files and whole folders into the window.</p>
		</div>
		<label class="hinzufuegen" class:gefuellt={gefuellt === 'hinzufuegen'} class:laedt={laedtHoch}>
			{#if laedtHoch}<IconEosIconsLoading aria-hidden="true" />{:else}<IconMaterialSymbolsUploadRounded aria-hidden="true" />{/if}
			Add files
			<input class="sr" type="file" accept={ANNEHMEN} multiple onchange={hochladen} />
		</label>
	</header>

	{#if offline}
		<p class="leer fehler" role="alert">
			No connection to Transcribe. Is the app still running?
			{#if laufend.length}If it was closed, the transcription has stopped too: after a restart you can start it again with
				“Retry”.{/if}
		</p>
	{/if}

	{#if ordner.hint}
		{@const h = ordner.hint}
		<aside class="vorschlag" aria-labelledby="h-vorschlag">
			<IconMaterialSymbolsCreateNewFolderOutlineRounded aria-hidden="true" />
			<div class="vtext">
				<h2 id="h-vorschlag">
					{h.count >= 1000
						? /* @wc-include */ 'There are many recordings next to Transcribe'
						: plural(h.count, ['There is one recording next to Transcribe', 'There are # recordings next to Transcribe'])}
				</h2>
				<p>
					{#if h.count === 1}In the folder “{h.name}”. Once connected, it shows up here without being copied, and the transcripts
						are saved right next to it.{:else}In the folder “{h.name}” and its subfolders. Once connected, everything shows up here
						without being copied, and the transcripts are saved right next to it.{/if}
				</p>
			</div>
			<div class="vtun">
				<Button type="primary" size="large" onclick={() => vorschlag(true, h.path)}>Connect folder</Button>
				<Button type="tertiary" size="large" onclick={() => vorschlag(false, h.path)}>No, thanks</Button>
			</div>
		</aside>
	{/if}

	<div class="inhalt">
		{#if imOrdner}
			<div class="ordnerkopf">
				<div>
					<h2>{imOrdner.name}</h2>
					<p class="ordnerpfad">{imOrdner.path}</p>
					<p class="ordnerinfo">
						{#if !imOrdner.exists}
							<span class="fehler">The folder can’t be reached right now.</span>
						{:else if ordner.sidecar}
							<IconMaterialSymbolsDescriptionOutlineRounded aria-hidden="true" />
							Transcripts are saved as files next to the recordings, for everyone who shares the folder.
						{:else}
							Transcripts stay in Transcribe only (Settings, Folders).
						{/if}
					</p>
				</div>
				<Button type="tertiary" size="large" onclick={() => library.disconnect(imOrdner)}>
					{#snippet iconLeft()}<IconMaterialSymbolsLinkOffRounded />{/snippet}
					Disconnect folder
				</Button>
			</div>
		{/if}

		{#if bereich === 'hidden'}
			<div class="ordnerkopf">
				<div>
					<h2>Hidden</h2>
					<p class="ordnerinfo">These recordings don’t appear in any other section. Nothing has been deleted, not even their transcripts.</p>
				</div>
			</div>
		{:else if bereich.startsWith('tag:')}
			<div class="ordnerkopf">
				<div>
					<h2><IconMaterialSymbolsSellOutline aria-hidden="true" />{bereich.slice(4)}</h2>
					<p class="ordnerinfo">All recordings with this tag.</p>
				</div>
			</div>
		{/if}

		{#if inArbeit.length}
			<section class="blatt" aria-labelledby="h-arbeit">
				<div class="zeile">
					<h2 id="h-arbeit">In progress</h2>
					{#if laufend.length}<span class="zaehler">{laufend.length}</span>{/if}
					<span class="platz"></span>
					{#if laufend.length && !offline}
						<Button type="secondary" size="large" disabled={schaltet} onclick={pause}>
							{#snippet iconLeft()}{#if angehalten}<IconMaterialSymbolsPlayArrowRounded />{:else}<IconMaterialSymbolsPauseRounded />{/if}{/snippet}
							{angehalten ? /* @wc-include */ 'Resume' : /* @wc-include */ 'Pause'}
						</Button>
					{/if}
					{#if laufend.length > 1}
						<Button type="secondary" size="large" onclick={alleAbbrechen}>Cancel all</Button>
					{/if}
				</div>
				{#if laufend.length && !offline && (angehalten || liveHaelt || richtetEin)}
					<p class="pausenhinweis" role="status">
						<IconMaterialSymbolsPauseCircleOutlineRounded aria-hidden="true" />
						{#if angehalten && liveHaelt}
							Paused until you resume, even across a restart. The running transcription stays where it is; a live transcription is
							also running right now.
						{:else if angehalten}
							Paused until you resume, even across a restart. The running transcription stays where it is.
						{:else if richtetEin}
							Transcribe is still downloading. The jobs start by themselves as soon as that is done.
						{:else}
							Paused while a live transcription is running. Afterwards it continues on its own from the same point.
						{/if}
					</p>
				{/if}
				<ul class="auftraege" aria-label="Jobs">
					{#each inArbeit as j (j.id)}
						{@const pct = Math.round((j.progress || 0) * 100)}
						{@const laeuft = LAUFEND.includes(j.status)}
						<li class="auftrag">
							<div class="kopfzeile">
								<div class="was">
									<span class="name">{titel(j.audio)}</span>
									{#if offline && laeuft}
										<span class="status unbekannt">unknown</span>
									{:else}
										<span class="status {j.status}">{STATUS[j.status] || j.status}</span>
									{/if}
									<span class="meta">{wie(j)}{#if j.started && !(offline && laeuft)}&nbsp;· <span class="zeit">{laufzeit(j)}</span>{/if}</span>
								</div>
								<div class="tun">
									{#if laeuft}
										<Button type="secondary" size="large" disabled={offline || j.status === 'canceling'} onclick={() => aktion(j, 'cancel')}>Cancel</Button>
									{:else}
										<Button type="secondary" size="large" onclick={() => aktion(j, 'retry')}>
											{#snippet iconLeft()}<IconMaterialSymbolsRefreshRounded />{/snippet}
											Retry
										</Button>
										<Button type="tertiary" size="large" onclick={() => aktion(j, 'remove')}>Remove</Button>
									{/if}
								</div>
							</div>
							{#if (j.status === 'running' || j.status === 'paused') && !offline}
								<div class="balken" class:ruht={j.status === 'paused'} role="progressbar" aria-label="Progress of {titel(j.audio)}" aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
									<i style:width="{pct}%"></i>
								</div>
								<p class="schritt">{j.step ? schritt(j.step) : /* @wc-include */ 'starting…'} ({pct} %)</p>
							{/if}
							{#if j.note}<p class="schritt">{serverText(j.noteMsg, j.note)}</p>{/if}
							{#if j.error}<p class="fehler">{serverText(j.errorMsg, j.error)}</p><PackageOffer msg={j.errorMsg} />{/if}
							{#if j.log?.length && j.status === 'error'}
								<details>
									<summary>Log</summary>
									<pre>{j.log.join('\n')}</pre>
								</details>
							{/if}
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		{#if neu.length}
			<section class="blatt" aria-labelledby="h-neu">
				<div class="zeile">
					<h2 id="h-neu">Not transcribed yet</h2>
					<span class="anzahl">{neu.length}</span>
				</div>
				<div class="aufnahmen" role="group" aria-label="Recordings without a transcript">
					{#each neu as a (a.name)}
						{@const wo = ort(a)}
						{@const [wannEntstanden, wasEntstanden] = entstanden(a)}
						<div class="aufnahme" class:gewaehlt={gewaehlt.includes(a.name)}>
							{@render abspielknopf(a)}
							<label title={a.path}>
								<input type="checkbox" value={a.name} bind:group={gewaehlt} />
								<span class="name">{a.title !== a.file ? a.title : a.source === 'folder' ? a.name.replace(/^~[0-9a-f]{10}~/, '') : a.name}</span>
								{#if wo}<span class="wo">{wo}</span>{/if}
								{#each a.tags as t (t)}<span class="marke">{t}</span>{/each}
								{#if a.video}
									<span class="art" title="Video"><IconMaterialSymbolsMovieOutlineRounded aria-hidden="true" /><span class="sr">Video</span></span>
								{:else if a.image}
									<span class="art" title="Image"><IconMaterialSymbolsImageOutlineRounded aria-hidden="true" /><span class="sr">Image</span></span>
								{/if}
								<span class="eckdaten">
									<span class="laenge">{a.media ? dauer(a.media.duration) : ''}</span>
									<span class="format" title={formatInWorten(a)}>{endung(a.name)}</span>
									<span class="groesse">{a.size ? groesse(a.size) : ''}</span>
									<span class="datum" title={entstandenAm(wasEntstanden, wannEntstanden)}>{wann(wannEntstanden)}</span>
								</span>
							</label>
							{@render knoepfe(a)}
						</div>
					{/each}
				</div>
				{#if mitAufnahmen}<AuftragsOptionen bind:optionen {erkennung} />{/if}
				{#if mitBildern}
					<div class="lesen">
						{#if mitAufnahmen}<h3>Images</h3>{/if}
						<Leseoptionen bind:lesen />
					</div>
				{/if}
				<div class="handeln">
					<Button type={gefuellt === 'transkribieren' ? 'primary' : 'secondary'} size="large" loading={reiht} onclick={transkribieren}>
						{#snippet iconLeft()}{#if mitAufnahmen}<IconMaterialSymbolsGraphicEqRounded />{:else}<IconMaterialSymbolsDocumentScannerOutlineRounded />{/if}{/snippet}
						{#if !mitAufnahmen}
							{gewaehlt.length > 1
								? plural(gewaehlt.length, ['Recognise the text of # image', 'Recognise the text of # images'])
								: /* @wc-include */ 'Recognise text'}
						{:else if mitBildern}
							{gewaehlt.length > 1
								? plural(gewaehlt.length, ['Transcribe and recognise # file', 'Transcribe and recognise # files'])
								: /* @wc-include */ 'Transcribe and recognise'}
						{:else}
							{gewaehlt.length > 1
								? plural(gewaehlt.length, ['Transcribe # recording', 'Transcribe # recordings'])
								: /* @wc-include */ 'Transcribe'}
						{/if}
					</Button>
					{#if neu.length > 1}
						<button
							class="alle"
							type="button"
							onclick={() => (gewaehlt = gewaehlt.length === neu.length ? [] : neu.map((a) => a.name))}
						>
							{gewaehlt.length === neu.length ? /* @wc-include */ 'Select none' : /* @wc-include */ 'Select all'}
						</button>
					{/if}
				</div>
			</section>
		{/if}

		<section class="regal" aria-labelledby="h-fertig">
			<div class="regalkopf">
				<h2 id="h-fertig">Transcribed</h2>
				{#if fertig.length}<span class="anzahl">{fertig.length}</span>{/if}
				<span class="platz"></span>
				{#if aufnahmen?.length}
					<label class="suche">
						<IconMaterialSymbolsSearchRounded aria-hidden="true" />
						<span class="sr">Search transcripts</span>
						<input class="feld" type="search" placeholder="Name, speaker or text" bind:value={suche} bind:this={suchfeld} />
					</label>
				{/if}
				{#if fertig.length > 1}
					<label class="sortieren">
						<span class="sr">Sort by</span>
						<select class="feld" bind:value={sorte}>
							{#each SORTEN as s (s.wert)}<option value={s.wert}>{s.name}</option>{/each}
						</select>
					</label>
				{/if}
			</div>

			{#if aufnahmen === null}
				<p class="leer">Loading the library…</p>
			{:else if !aufnahmen.length}
				<div class="willkommen">
					<IconMaterialSymbolsLibraryMusicOutlineRounded aria-hidden="true" />
					<strong>No recordings yet</strong>
					<span>
						Drag audio or video files into this window, choose them, or connect a folder they are in. Transcribe writes down
						who says what.
					</span>
					<div class="wkn">
						<label class="knopf" class:hell={gefuellt !== 'waehlen'}>
							Choose files
							<input class="sr" type="file" accept={ANNEHMEN} multiple onchange={hochladen} />
						</label>
						<button type="button" class="knopf hell" onclick={() => (library.connecting = true)}>Connect folder</button>
					</div>
				</div>
				<!-- wer Transcribe neu hat: woher es kommt und dass es auch ohne Moliri ganz da ist -->
				<aside class="moliri" aria-labelledby="h-moliri">
					<MoliriLogo class="moliri-zeichen" />
					<div>
						<h3 id="h-moliri">Transcribe by Moliri</h3>
						<p>
							Transcribe runs on its own on your computer, without an account, and your recordings stay here. It is
							also the companion app to the museum database Moliri: once connected, you dictate into Moliri’s text
							fields, and Transcribe reads the text from scans.
						</p>
						<ul class="moliri-wege">
							<li><a href={HANDBUCH} target="_blank" rel="noopener">Read the manual</a></li>
							<li><a href={MIT_MOLIRI} target="_blank" rel="noopener">Connect to Moliri</a></li>
							<li><a href={MOLIRI} target="_blank" rel="noopener">Get to know Moliri</a></li>
						</ul>
					</div>
				</aside>
			{:else if !fertig.length}
				<p class="leer">
					{imBereich.length
						? /* @wc-include */ 'No transcript is ready here yet. What you transcribe above will show up here afterwards.'
						: /* @wc-include */ 'There are no recordings here.'}
				</p>
			{:else if !regal.length}
				<p class="leer">{/* @wc-context: library_search */ /* @wc-include */ `Nothing found for “${suche}”.`}</p>
			{:else}
				<ul class="liste" aria-label="Transcribed recordings">
					{#each regal as a (a.name)}
						{@const s = /** @type {Inhalt} */ (a.summary)}
						{@const j = letzter.get(a.name)}
						{@const arbeitet = !!j && LAUFEND.includes(j.status)}
						{@const erster = s.speakers[0]}
						{@const wo = ort(a)}
						{@const [wannEntstanden, wasEntstanden] = entstanden(a)}
						<li class="eintrag" class:arbeitet>
							{@render abspielknopf(a)}
							<div class="haupt">
								<h3 class="titel">
									{#if a.image}
										<a href="/image?stem={encodeURIComponent(a.stem)}" title="Open {a.title}">{a.title}</a>
									{:else}
										<a href="/editor" onclick={() => imEditor(a.stem)} title="Open {a.title} in the editor">{a.title}</a>
									{/if}
								</h3>
								{#if wo}<span class="wo">{wo}</span>{/if}
								{#each a.tags as t (t)}
									<a class="marke" href={sectionUrl('tag:' + t)} title="All with this tag">{t}</a>
								{/each}
								{#if a.sidecar}
									<span class="neben" title="The transcript is saved as a file next to the recording">
										<IconMaterialSymbolsDescriptionOutlineRounded aria-hidden="true" /><span class="sr">Transcript next to the recording</span>
									</span>
								{/if}
								{#if arbeitet}
									<span class="status running">{a.image ? /* @wc-include */ 'being recognised again' : /* @wc-include */ 'being transcribed again'}</span>
								{:else if frisch(a)}
									<span class="status done">new</span>
								{/if}
								<p class="auszug">
									{#if erster}<span class="wer" style:--c="var(--spk{erster.id % 8})">{erster.name}</span>{/if}
									{s.preview || /* @wc-include */ 'No text recognised.'}
								</p>
							</div>
							<ul class="stimmen" aria-label="Speakers">
								{#each s.speakers.slice(0, 3) as p (p.id)}
									<li><span class="punkt" style:--c="var(--spk{p.id % 8})" aria-hidden="true"></span>{p.name}</li>
								{/each}
								{#if s.speakers.length > 3}<li class="mehr">+{s.speakers.length - 3}</li>{/if}
							</ul>
							<p class="stand">
								{#if a.image}
									<span class="zeit"><IconMaterialSymbolsImageOutlineRounded aria-label="Image" /> <span class="format">{endung(a.name)}</span></span>
									<span class="sr">,</span>
									<span class="leise">{plural(s.lines ?? 0, ['# line', '# lines'])}</span>
								{:else}
									{#if a.video}<IconMaterialSymbolsMovieOutlineRounded aria-label="Video" />{/if}
									<span class="zeit">{dauer(s.duration)} <span class="format" title={formatInWorten(a)}>{endung(a.name)}</span></span>
									<span class="sr">,</span>
									<span class="leise">{plural(s.speakers.length, ['# speaker', '# speakers'])}</span>
								{/if}
							</p>
							<p class="arbeit">
								{#if s.edits}<span title="Corrected by hand"><IconMaterialSymbolsEditOutlineRounded aria-hidden="true" />{plural(s.edits, ['# correction', '# corrections'])}</span>{/if}
								{#if s.clips}<span title="Clips"><IconMaterialSymbolsContentCutRounded aria-hidden="true" />{plural(s.clips, ['# clip', '# clips'])}</span>{/if}
							</p>
							<p class="wann" title={a.image ? erkanntAm(s.done) : transkribiertAm(s.done, wasEntstanden, wannEntstanden)}>{wann(s.done)}</p>
							<div class="knoepfe-zeile">
								<button
									class="neu-tx"
									type="button"
									disabled={arbeitet}
									title={a.image
										? /* @wc-include */ 'Recognise the text again; corrections made by hand are kept'
										: /* @wc-include */ 'Transcribe again; corrections made by hand are kept'}
									aria-label={a.image ? /* @wc-include */ `Recognise the text of ${a.title} again` : /* @wc-include */ `Transcribe ${a.title} again`}
									onclick={() => neuTranskribieren(a)}
								>
									<IconMaterialSymbolsRefreshRounded aria-hidden="true" />
								</button>
								{@render knoepfe(a)}
							</div>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	</div>

	{#if spielt}
		<div class="leiste" role="region" data-bottom-bar aria-label="Playback">
			<div class="spielt">
				<strong>{spielt.title}</strong>
				{#if spielt.title !== spielt.file}<span class="leise">{spielt.file}</span>{/if}
			</div>
			<Abspielen bind:this={spieler} bind:pause={pausiert} datei={spielt.name} titel={spielt.title} sofort />
			<button type="button" class="zu" aria-label="Close playback" title="Close" onclick={() => (spielt = null)}>
				<IconMaterialSymbolsCloseRounded aria-hidden="true" />
			</button>
		</div>
	{/if}

	<Beschriften bind:this={beschrifter} vorhanden={alleSchlagworte} ondone={beschriftet} />
	<Dateiinfo bind:this={details} oneditor={(a) => imEditor(a.stem)} />

	<dialog class="rueckfrage" bind:this={rueckfrage} aria-labelledby="h-loeschen" onclose={() => (loeschen = null)}>
		{#if loeschen}
			{@const s = loeschen.summary}
			<h2 id="h-loeschen">Delete “{loeschen.title}”?</h2>
			{#if s && loeschen.image}
				<p>The image will be deleted from this computer, and with it its recognised text including all corrections.</p>
			{:else if s}
				<p>
					The recording will be deleted from this computer, and with it the transcript including all corrections, speaker names
					and clips.
				</p>
				{#if s.edits || s.clips}
					<p>It contains {arbeitInWorten(s)}.</p>
				{/if}
			{:else}
				<p>The file will be deleted from the library and from this computer.</p>
			{/if}
			{#if letzter.get(loeschen.name)?.status === 'queued'}
				<p>It is currently waiting to be transcribed; the job will be cancelled.</p>
			{/if}
			<p><strong>This cannot be undone.</strong></p>
			<div class="knoepfe">
				<Button type="secondary" size="large" autofocus onclick={() => rueckfrage.close()}>Cancel</Button>
				<button class="endgueltig" type="button" disabled={loescht} onclick={loeschenBestaetigt}>
					<IconMaterialSymbolsDeleteOutlineRounded aria-hidden="true" />
					{loeschen.image
						? s
							? /* @wc-include */ 'Delete image and text'
							: /* @wc-include */ 'Delete image'
						: s
							? /* @wc-include */ 'Delete recording and transcript'
							: /* @wc-include */ 'Delete recording'}
				</button>
			</div>
		{/if}
	</dialog>
</main>

<style>
	main {
		max-width: 84rem;
		margin: 0 auto;
		padding: 2rem 1.5rem 4rem;
		display: grid;
		gap: 1.5rem;
	}

	.kopf {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		justify-content: space-between;
		gap: 1rem 2rem;
	}
	.kopf h1 {
		font-size: 2rem;
		letter-spacing: -0.01em;
		margin-bottom: 0.4rem;
	}
	.kopf p {
		color: hsl(var(--color-text-secondary));
		max-width: 60ch;
	}

	/* Add files: outlined like Moliri's secondary button, filled when nothing else is next */
	.hinzufuegen {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 3rem;
		padding: 0 1.4rem 0 1.1rem;
		border-radius: 2rem;
		box-shadow: inset 0 0 0 3px hsl(var(--color-neutral-100));
		font-weight: 600;
		letter-spacing: 0.05em;
		cursor: pointer;
		transition: background-color 0.2s, color 0.2s;
	}
	.hinzufuegen:hover,
	.hinzufuegen.gefuellt {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.hinzufuegen.gefuellt:hover {
		background: color-mix(in oklab, hsl(var(--color-neutral-100)) 80%, hsl(var(--color-neutral-0)));
	}
	.hinzufuegen:focus-within {
		outline: 2px solid hsl(var(--color-border-focus));
		outline-offset: 2px;
	}
	.hinzufuegen :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}
	.hinzufuegen.laedt {
		pointer-events: none;
		opacity: 0.7;
	}

	.blatt {
		background: hsl(var(--color-bg-primary));
		border-radius: 0.75rem;
		padding: 1.5rem 1.75rem 1.75rem;
		box-shadow: 0 1px 2px hsl(var(--color-shadow)), 0 12px 32px -20px hsl(var(--color-neutral-100) / 0.25);
		display: grid;
		gap: 1.25rem;
	}
	h2 {
		font-size: 1.25rem;
	}
	.zeile,
	.regalkopf {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.75rem;
	}
	.platz {
		flex: 1;
	}
	.zaehler {
		min-width: 1.5rem;
		padding: 0.1rem 0.5rem;
		border-radius: 999px;
		background: hsl(var(--color-green-100));
		font-size: 0.875rem;
		font-weight: 700;
		text-align: center;
		font-variant-numeric: tabular-nums;
	}
	.anzahl {
		color: hsl(var(--color-text-tertiary));
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.leer {
		color: hsl(var(--color-text-secondary));
		padding: 0.5rem 0;
	}
	.fehler {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}

	.inhalt {
		display: grid;
		gap: 1.5rem;
		min-width: 0;
	}
	.zu {
		width: var(--hit);
		height: var(--hit);
		display: grid;
		place-items: center;
		margin: -0.5rem -0.75rem -0.5rem 0;
		border-radius: 50%;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
	}
	.zu:hover {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.ordnerkopf {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		justify-content: space-between;
		gap: 0.5rem 1.5rem;
	}
	.ordnerkopf h2 {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-size: 1.5rem;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.ordnerkopf h2 :global(svg) {
		flex: none;
		width: 1.5rem;
		height: 1.5rem;
		color: hsl(var(--color-text-secondary));
	}
	.ordnerpfad {
		font-size: 0.9375rem;
		color: hsl(var(--color-text-tertiary));
		overflow-wrap: anywhere;
	}
	.ordnerinfo {
		display: flex;
		align-items: center;
		gap: 0.35rem;
		margin-top: 0.35rem;
		font-size: 0.9375rem;
		color: hsl(var(--color-text-secondary));
	}
	.ordnerinfo :global(svg) {
		width: 1.125rem;
		height: 1.125rem;
		margin: 0;
	}

	/* ---- Vorschlag: der Ordner neben der EXE ---- */
	.vorschlag {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem 1.25rem;
		padding: 1.25rem 1.5rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-green-10));
		box-shadow: inset 0 0 0 1px hsl(var(--color-green-100) / 0.5);
	}
	.vorschlag > :global(svg) {
		flex: none;
		width: 2rem;
		height: 2rem;
		margin: 0;
	}
	.vtext {
		flex: 1 1 24rem;
	}
	.vtext h2 {
		font-size: 1.125rem;
	}
	.vtext p {
		color: hsl(var(--color-text-secondary));
	}
	.vtun {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}

	/* ---- In Arbeit ---- */
	.auftraege {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.auftrag {
		display: grid;
		gap: 0.6rem;
		padding: 1rem 0;
		border-top: 1px solid hsl(var(--color-border-primary));
	}
	.auftrag:first-child {
		border-top: 0;
		padding-top: 0;
	}
	.auftrag:last-child {
		padding-bottom: 0;
	}
	.kopfzeile {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	.was {
		flex: 1 1 18rem;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.75rem;
	}
	.tun {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	.auftrag .name {
		font-weight: 700;
		overflow-wrap: anywhere;
	}
	.meta,
	.schritt {
		color: hsl(var(--color-text-secondary));
		font-size: 0.9375rem;
	}
	.zeit {
		font-variant-numeric: tabular-nums;
	}

	/* Zustand als Pille: läuft in Signalgrün wie „online“ in Moliri */
	.status {
		padding: 0.1rem 0.65rem;
		border-radius: 999px;
		font-size: 0.875rem;
		font-weight: 700;
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		white-space: nowrap;
	}
	.status.running {
		background: hsl(var(--color-green-100));
		color: hsl(var(--color-neutral-100));
	}
	.status.done {
		background: hsl(var(--color-green-10));
		color: hsl(var(--color-text-success));
	}
	.status.error {
		background: hsl(var(--color-red-10));
		color: hsl(var(--color-text-error));
	}
	.status.paused {
		background: hsl(var(--color-orange-10));
		color: hsl(var(--color-text-warning));
	}
	.status.canceling {
		background: hsl(var(--color-orange-10));
		color: hsl(var(--color-text-warning));
	}

	.balken {
		height: 0.5rem;
		border-radius: 999px;
		background: hsl(var(--color-bg-secondary));
		overflow: hidden;
	}
	.balken i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: hsl(var(--color-green-100));
		transition: width 0.4s ease-out;
	}
	/* pausiert: der Balken steht in Moliris Pausen-Orange */
	.balken.ruht i {
		background: hsl(var(--color-orange-100));
	}
	.pausenhinweis {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0;
		color: hsl(var(--color-text-warning));
	}
	.pausenhinweis :global(svg) {
		flex: none;
		font-size: 1.25rem;
	}
	details summary {
		display: inline-flex;
		align-items: center;
		min-height: 2rem;
		font-size: 0.9375rem;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
	}
	details pre {
		margin-top: 0.4rem;
		padding: 0.75rem 1rem;
		max-height: 14rem;
		overflow: auto;
		border-radius: 0.5rem;
		background: hsl(var(--color-bg-secondary));
		font-size: 0.875rem;
		white-space: pre-wrap;
	}

	/* ---- Noch nicht transkribiert: eine Zeile je Datei, die ganze Zeile ist das Klickziel ---- */
	/* relative: the absolutely placed .sr labels in the rows belong to the list and scroll with it;
	   otherwise they hang off the page and make it as tall as the whole list */
	.aufnahmen {
		position: relative;
		display: grid;
		max-height: 18rem;
		overflow: auto;
		border: 1px solid hsl(var(--color-border-primary));
		border-radius: 0.5rem;
		padding: 0.25rem;
	}
	.aufnahme {
		display: flex;
		align-items: center;
		gap: 0.25rem;
		border-radius: 0.375rem;
		transition: background-color 0.15s;
	}
	/* in a narrow window size and date go to a line of their own, rather than squeezing the name */
	.aufnahme label {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.75rem;
		min-height: var(--hit);
		padding: 0.25rem 0.75rem;
		cursor: pointer;
	}
	.aufnahme:hover {
		background: hsl(var(--color-interactive-hover));
	}
	.aufnahme.gewaehlt {
		background: hsl(var(--color-green-10));
	}
	.aufnahme input {
		width: 1.25rem;
		height: 1.25rem;
		flex: none;
		cursor: pointer;
	}
	.aufnahme .name {
		flex: 1 1 8rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	/* where it lies gives way first, so that length, format, size and date stay on the name's line */
	.aufnahme .wo {
		flex: 0 1 auto;
		max-width: 11rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.art {
		display: inline-flex;
		color: hsl(var(--color-text-secondary));
	}
	/* Länge, Format, Größe und Datum in festen Spalten, damit sie untereinander stehen */
	.eckdaten {
		margin-left: auto;
		padding-left: 1rem;
		display: grid;
		grid-template-columns: 3.5rem 3rem 4.25rem 6.5rem;
		gap: 0.6rem;
		font-size: 0.9375rem;
		color: hsl(var(--color-text-tertiary));
		white-space: nowrap;
		font-variant-numeric: tabular-nums;
	}
	.eckdaten > span {
		text-align: right;
	}
	.laenge {
		color: hsl(var(--color-text-secondary));
	}
	.format {
		font-size: 0.8125rem;
		letter-spacing: 0.04em;
		color: hsl(var(--color-text-tertiary));
	}
	.aufnahme .anhoeren {
		margin-left: 0.25rem;
	}
	.handeln {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.25rem;
	}
	.alle {
		min-height: var(--hit);
		padding: 0 0.25rem;
		font-weight: 600;
		color: hsl(var(--color-text-secondary));
		text-decoration: underline;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}
	.alle:hover {
		color: hsl(var(--color-text-primary));
	}

	/* ---- Transkribiert: das Regal ---- */
	.regal {
		display: grid;
		gap: 1rem;
		margin-top: 0.5rem;
	}
	.regalkopf h2 {
		font-size: 1.5rem;
		letter-spacing: -0.01em;
	}
	.suche {
		position: relative;
		display: flex;
		align-items: center;
		flex: 0 1 20rem;
	}
	.suche :global(svg) {
		position: absolute;
		left: 0.75rem;
		width: 1.25rem;
		height: 1.25rem;
		color: hsl(var(--color-text-secondary));
		pointer-events: none;
	}
	.suche .feld {
		width: 100%;
		padding-left: 2.5rem;
	}

	/* Eine Zeile je Aufnahme: Titel mit dem Anfang des Transkripts, wer spricht, wie lang, wie viel
	   von Hand getan ist, wann zuletzt. Der Titel ist der Link; er deckt die ganze Zeile ab, nur
	   „Neu transkribieren“ liegt darüber. */
	.liste {
		list-style: none;
		margin: 0;
		padding: 0.25rem 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		box-shadow: 0 1px 2px hsl(var(--color-shadow)), 0 12px 32px -20px hsl(var(--color-neutral-100) / 0.25);
		/* the columns follow the list's own width, not the window's: beside the areas on the left
		   the list is far narrower than the window */
		container: regal / inline-size;
	}
	.eintrag {
		position: relative;
		display: grid;
		grid-template-columns: var(--hit) minmax(0, 1fr) 11rem 6.5rem 8.5rem 6.5rem calc(4 * var(--hit));
		align-items: center;
		gap: 0.25rem 1rem;
		padding: 0.75rem 0.75rem 0.75rem 0.875rem;
		border-top: 1px solid hsl(var(--color-border-primary));
		transition: background-color 0.15s;
	}
	.eintrag:first-child {
		border-top: 0;
	}
	.eintrag:hover {
		background: hsl(var(--color-interactive-hover));
	}
	.eintrag:has(.titel a:focus-visible) {
		outline: 2px solid hsl(var(--color-border-focus));
		outline-offset: -2px;
	}
	.eintrag.arbeitet {
		box-shadow: inset 3px 0 0 hsl(var(--color-green-100));
	}
	.haupt {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.15rem 0.6rem;
		min-width: 0;
	}
	.titel {
		font-size: 1.0625rem;
		overflow-wrap: anywhere;
	}
	.titel a {
		text-decoration: none;
	}
	.titel a:focus-visible {
		outline: none;
	}
	.titel a::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	.eintrag:hover .titel a {
		text-decoration: underline;
		text-decoration-color: hsl(var(--color-green-100));
		text-decoration-thickness: 2px;
		text-underline-offset: 0.2em;
	}
	.wo {
		font-size: 0.875rem;
		color: hsl(var(--color-text-tertiary));
		overflow-wrap: anywhere;
	}
	/* über dem Link der Zeile, damit sein Hinweis zu sehen ist */
	.neben {
		position: relative;
		z-index: 1;
		display: inline-flex;
		align-self: center;
		color: hsl(var(--color-text-tertiary));
	}
	.neben :global(svg) {
		width: 1.0625rem;
		height: 1.0625rem;
		margin: 0;
	}
	.auszug {
		flex: 1 1 100%;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-size: 0.9375rem;
		color: hsl(var(--color-text-secondary));
	}
	.wer {
		margin-right: 0.4rem;
		color: var(--c);
		font-size: 0.75rem;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.stimmen {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 0.1rem;
		font-size: 0.875rem;
		font-weight: 600;
		min-width: 0;
	}
	.stimmen li {
		display: flex;
		align-items: center;
		gap: 0.35rem;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.punkt {
		flex: none;
		width: 0.625rem;
		height: 0.625rem;
		border-radius: 50%;
		background: var(--c);
	}
	.mehr {
		color: hsl(var(--color-text-tertiary));
	}
	.stand {
		display: grid;
		font-size: 0.9375rem;
	}
	.stand :global(svg) {
		width: 1.125rem;
		height: 1.125rem;
		margin: 0;
		color: hsl(var(--color-text-secondary));
	}
	.leise,
	.wann {
		font-size: 0.875rem;
		color: hsl(var(--color-text-secondary));
	}
	.arbeit {
		display: grid;
		gap: 0.1rem;
		font-size: 0.875rem;
		color: hsl(var(--color-text-secondary));
	}
	.arbeit span {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
		white-space: nowrap;
	}
	.arbeit :global(svg) {
		width: 1.0625rem;
		height: 1.0625rem;
		margin: 0;
	}
	/* über dem Link der Zeile */
	.neu-tx {
		position: relative;
		z-index: 1;
		width: var(--hit);
		height: var(--hit);
		display: grid;
		place-items: center;
		border-radius: 50%;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
		transition: background-color 0.15s, color 0.15s;
	}
	.neu-tx:hover:not(:disabled) {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.neu-tx:disabled {
		opacity: 0.4;
		cursor: default;
	}
	.neu-tx :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}
	.knoepfe-zeile {
		display: flex;
		justify-content: flex-end;
	}

	/* Anhören: ein Kreis mit Tintenrand vorn in der Zeile, über ihrem Link; spielt sie, Signalgrün
	   wie der Abspielknopf im Editor */
	.anhoeren {
		position: relative;
		z-index: 1;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		display: grid;
		place-items: center;
		border-radius: 50%;
		box-shadow: inset 0 0 0 1.5px hsl(var(--color-neutral-100) / 0.35);
		color: hsl(var(--color-text-primary));
		cursor: pointer;
		transition: background-color 0.15s, box-shadow 0.15s, transform 0.15s;
	}
	.anhoeren:hover {
		box-shadow: inset 0 0 0 1.5px hsl(var(--color-neutral-100));
		transform: scale(1.05);
	}
	.anhoeren.laeuft {
		background: hsl(var(--color-green-100));
		box-shadow: inset 0 0 0 1px hsl(var(--color-neutral-100) / 0.25);
		color: hsl(var(--color-neutral-100));
	}
	.anhoeren :global(svg) {
		width: 1.625rem;
		height: 1.625rem;
	}

	/* ein Bild statt des Anhörens: so groß wie der Knopf, ganz zu sehen */
	.vorschau {
		position: relative;
		z-index: 1;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		display: grid;
		place-items: center;
		border-radius: 0.375rem;
		background: hsl(var(--color-bg-secondary));
		box-shadow: inset 0 0 0 1px hsl(var(--color-neutral-100) / 0.15);
		overflow: hidden;
		transition: transform 0.15s;
	}
	.vorschau:hover {
		transform: scale(1.05);
	}
	.vorschau img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.aufnahme .vorschau {
		margin-left: 0.25rem;
	}
	.lesen {
		display: grid;
		gap: 0.5rem;
	}
	.lesen h3 {
		font-size: 1rem;
		font-weight: 600;
		color: hsl(var(--color-text-secondary));
	}

	/* die Abspielleiste: klebt unten, ein Papierband über der Liste wie die Meldung oben */
	.leiste {
		position: sticky;
		bottom: 1rem;
		z-index: 20;
		display: flex;
		align-items: center;
		gap: 0.5rem 1.25rem;
		width: min(56rem, 100%);
		justify-self: center;
		padding: 0.5rem 0.75rem 0.5rem 1.5rem;
		border-radius: 2rem;
		background: hsl(var(--color-bg-primary));
		box-shadow:
			0 1px 2px hsl(var(--color-neutral-100) / 0.08),
			0 18px 40px -12px hsl(var(--color-neutral-100) / 0.35);
	}
	.spielt {
		flex: 0 1 16rem;
		min-width: 0;
		display: grid;
	}
	.spielt > * {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.spielt .leise {
		font-size: 0.875rem;
	}
	.leiste :global(.spieler) {
		flex: 1;
		max-width: none;
	}
	.leiste :global(.fehlt) {
		flex: 1;
	}
	.leiste .zu {
		flex: none;
		margin: 0;
	}

	/* Schlagworte einer Aufnahme: Nebel-Marken wie die der Clips; in der Liste führt eine zu allen mit ihr */
	.marke {
		display: inline-flex;
		align-items: center;
		align-self: center;
		min-height: 1.625rem;
		padding: 0 0.625rem;
		border-radius: 2rem;
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		font-size: 0.875rem;
		font-weight: 600;
		white-space: nowrap;
	}
	a.marke {
		position: relative;
		z-index: 1;
		cursor: pointer;
		transition: background-color 0.15s, color 0.15s;
	}
	a.marke:hover {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}

	/* Löschen: leise, bis man darauf zeigt; in der Zeile am Ende, über ihrem Link */
	.weg {
		position: relative;
		z-index: 1;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		display: grid;
		place-items: center;
		border-radius: 50%;
		color: hsl(var(--color-text-tertiary));
		cursor: pointer;
		transition: background-color 0.15s, color 0.15s;
	}
	.weg:hover:not(:disabled) {
		background: hsl(var(--color-red-10));
		color: hsl(var(--color-text-error));
	}
	.weg:disabled {
		opacity: 0.4;
		cursor: default;
	}
	.weg :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}

	.rueckfrage {
		width: min(36rem, calc(100vw - 2rem));
		margin: auto;
		padding: 1.5rem 1.75rem;
		border: 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
	}
	.rueckfrage::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	.rueckfrage h2 {
		margin-bottom: 0.75rem;
		overflow-wrap: anywhere;
	}
	.rueckfrage p {
		margin-bottom: 0.6rem;
		color: hsl(var(--color-text-secondary));
		line-height: 1.5;
	}
	.rueckfrage strong {
		color: hsl(var(--color-text-primary));
	}
	.knoepfe {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.75rem;
		margin-top: 1.25rem;
	}
	.endgueltig {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		min-height: 3rem;
		padding: 0 1.25rem 0 1rem;
		border-radius: 2rem;
		background: hsl(var(--color-text-error));
		color: hsl(var(--color-neutral-0));
		font-weight: 600;
		letter-spacing: 0.05em;
		cursor: pointer;
	}
	.endgueltig:hover:not(:disabled) {
		filter: brightness(0.9);
	}
	.endgueltig:disabled {
		opacity: 0.6;
		cursor: default;
	}
	.endgueltig :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}

	/* Leer: das Blatt lädt zum ersten Ablegen ein */
	.willkommen {
		display: grid;
		justify-items: center;
		gap: 0.6rem;
		padding: 3rem 1.5rem;
		border: 2px dashed hsl(var(--color-border-secondary));
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		text-align: center;
	}
	.willkommen :global(svg) {
		width: 2.75rem;
		height: 2.75rem;
		color: hsl(var(--color-text-secondary));
	}
	.willkommen strong {
		font-size: 1.25rem;
	}
	.willkommen > span {
		max-width: 44ch;
		color: hsl(var(--color-text-secondary));
	}
	.knopf {
		margin-top: 0.5rem;
		display: inline-flex;
		align-items: center;
		min-height: var(--hit);
		padding: 0 1.25rem;
		border-radius: 2rem;
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
		font-weight: 600;
		letter-spacing: 0.05em;
	}

	/* unter dem leeren Blatt: Transcribe für sich und als Begleiter von Moliri */
	.moliri {
		display: flex;
		align-items: flex-start;
		gap: 1.25rem;
		margin-top: 1.25rem;
		padding: 1.25rem 1.5rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		box-shadow: inset 0 0 0 1px hsl(var(--color-border-secondary));
	}
	.moliri :global(.moliri-zeichen) {
		width: 2.5rem;
		height: 2.5rem;
		margin-top: 0.125rem;
		color: hsl(var(--color-text-primary));
	}
	.moliri h3 {
		margin: 0 0 0.375rem;
		font-size: 1.0625rem;
	}
	.moliri p {
		max-width: 62ch;
		margin: 0;
		color: hsl(var(--color-text-secondary));
	}
	.moliri-wege {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1.5rem;
		margin: 0.5rem 0 0;
		padding: 0;
		list-style: none;
	}
	.moliri-wege a {
		display: inline-flex;
		align-items: center;
		min-height: var(--hit);
		color: hsl(var(--color-text-primary));
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	.moliri-wege a:hover {
		text-decoration-thickness: 2px;
	}

	.wkn {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 0.75rem;
		margin-top: 0.5rem;
	}
	.knopf.hell {
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: inset 0 0 0 2px hsl(var(--color-neutral-100));
	}
	.knopf {
		cursor: pointer;
	}
	.knopf:focus-within,
	.knopf:focus-visible {
		outline: 2px solid hsl(var(--color-border-focus));
		outline-offset: 2px;
	}

	/* narrower: first the speakers go, then the remaining columns move beside the title, and in a
	   very narrow list below it; the title always keeps room for a few words per line */
	@container regal (width < 64rem) {
		.eintrag {
			grid-template-columns: var(--hit) minmax(0, 1fr) 6.5rem 8.5rem 6.5rem calc(4 * var(--hit));
		}
		.stimmen {
			display: none;
		}
	}
	@container regal (width < 52rem) {
		.eintrag {
			grid-template-columns: var(--hit) minmax(0, 1fr) auto calc(4 * var(--hit));
		}
		.arbeit,
		.wann {
			display: none;
		}
		.stand {
			text-align: right;
		}
	}
	@container regal (width < 36rem) {
		.eintrag {
			grid-template-columns: var(--hit) minmax(0, 1fr) auto;
			align-items: start;
		}
		.haupt {
			grid-column: 2 / -1;
			align-self: center;
		}
		.stand {
			grid-column: 2;
			align-self: center;
			display: flex;
			align-items: center;
			gap: 0.5rem;
			text-align: left;
			white-space: nowrap;
		}
	}

	@media (max-width: 640px) {
		main {
			padding: 1.25rem 0.75rem 3rem;
		}
		.blatt {
			padding: 1.25rem 1rem;
		}
		.suche {
			flex: 1 1 100%;
			order: 3;
		}
		.leiste {
			flex-wrap: wrap;
			padding: 0.5rem 0.75rem 0.5rem 1.25rem;
			border-radius: 1.25rem;
		}
		.spielt {
			flex: 1 1 0;
		}
		.leiste :global(.spieler) {
			order: 3;
			flex: 1 1 100%;
		}
	}
</style>

