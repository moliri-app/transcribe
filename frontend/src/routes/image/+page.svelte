<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Ein Bild der Bibliothek mit seinem Text (/image?stem=…), wie Moliris Reiter „Text“ im Fenster einer
     Datei: links das Bild mit den Kästen des Erkannten, rechts der Text zum Korrigieren, beides im aus
     Moliri gespiegelten OCR-Editor ($lib/moliri/components/ocrEditor). Gespeichert werden nur die
     Korrekturen, sofort nach jeder Zeile (POST /api/image/corrections); rückgängig und wiederholen
     speichern auch. Erkannt wird wie eine Transkription über die Warteschlange (der Auftrag eines
     Bildes liest seinen Text): ohne Text gleich hier, mit Text über „Neu erkennen“, und die
     Korrekturen bleiben, wo die Zeile wiedergefunden wird. -->
<script>
	import { onMount, untrack } from 'svelte';
	import { page } from '$app/state';
	import { library } from '$lib/library/store.svelte.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import OcrEditor from '$lib/moliri/components/ocrEditor/OcrEditor.svelte';
	import { OcrEditorState } from '$lib/moliri/components/ocrEditor/ocrEditorState.svelte.js';
	import { correctLine, ocrBlocks, ocrLines, ocrPages, ocrPlainText } from '$lib/moliri/components/files/ocr/ocrModel.js';
	import Beschriften from '$lib/Beschriften.svelte';
	import Leseoptionen from '$lib/Leseoptionen.svelte';
	import PackageOffer from '$lib/library/PackageOffer.svelte';
	import { getJSON, lesen as einreihen, lesesprache, post, serverFehler } from '$lib/api.js';
	import { meldung as serverText, schritt, leserName } from '$lib/meldungen.js';

	/** @typedef {{ ok: boolean, name: string, stem: string, file: string, title: string, view: string, ocr: boolean,
	 *   result?: any, corrections?: any, options?: import('$lib/api.js').Lesen, done?: number, tags?: string[] }} Bild */
	/** @typedef {{ id: string, audio: string, status: string, progress: number, step: string | null, error: string | null,
	 *   errorMsg?: any }} Auftrag */

	const LAUFEND = ['queued', 'running', 'paused', 'canceling'];
	const editor = new OcrEditorState();

	const stem = $derived(page.url.searchParams.get('stem') ?? '');
	/** @type {Bild | null} */
	let bild = $state(null);
	/** 'laden' | 'fehlt' | 'fehler' | 'bereit' */
	let phase = $state('laden');
	let fehler = $state('');
	/** der jüngste Auftrag dieses Bildes */
	/** @type {Auftrag | null} */
	let auftrag = $state(null);
	let reiht = $state(false);
	let neuOffen = $state(false);
	/** @type {import('$lib/api.js').Lesen} */
	let lesen = $state({ engine: '', languages: lesesprache(), layout: 'auto' });
	let meldung = $state('');
	/** Korrekturen vor jeder Änderung, zum Zurücknehmen; und die zurückgenommenen, zum Wiederholen */
	/** @type {any[]} */
	let zurueck = $state.raw([]);
	/** @type {any[]} */
	let vor = $state.raw([]);
	/** die Korrekturen, wie die letzte Änderung sie ließ (Speichern kann noch unterwegs sein) */
	/** @type {any} */
	let stand = null;
	let speichern = Promise.resolve();
	/** @type {Beschriften} */
	let beschrifter;
	/** @type {string[]} */
	let alleSchlagworte = $state([]);

	const zeilen = $derived(ocrLines(bild?.result));
	const hatText = $derived(zeilen.some((l) => l.text));
	const korrigiert = $derived(zeilen.filter((l) => l.edited).length);
	const ohneZeile = $derived(Number(bild?.result?.corrections_unmatched) || 0);
	const liest = $derived(!!auftrag && LAUFEND.includes(auftrag.status));
	const gelesen = $derived(!!bild?.result);
	const titel = $derived(bild ? /* @wc-include */ `${bild.title} · Text · Transcribe by Moliri` : /* @wc-include */ 'Text · Transcribe by Moliri');

	$effect(() => {
		const next = ocrBlocks(zeilen, ocrPages(bild?.result));
		untrack(() => editor.setBlocks(next));
	});

	/** @param {boolean} [ganz] auch, was die Bibliothek über das Bild weiß (Name, Schlagworte) */
	async function laden(ganz = false) {
		const s = stem;
		try {
			const r = await fetch(`/api/image?stem=${encodeURIComponent(s)}`);
			const j = await r.json().catch(() => ({}));
			if (s !== stem) return;
			if (r.status === 404) {
				phase = 'fehlt';
				return;
			}
			if (!r.ok) throw serverFehler(j, r);
			/** @type {Bild} */
			const b = j;
			if (ganz || !bild) {
				try {
					const idx = await getJSON('/api/index');
					b.tags = idx.find((/** @type {any} */ a) => a.stem === s)?.tags ?? [];
					alleSchlagworte = [...new Set(idx.flatMap((/** @type {any} */ a) => a.tags))];
				} catch {
					b.tags = [];
				}
			} else b.tags = bild.tags;
			bild = b;
			stand = b.corrections ?? null;
			if (b.options) lesen = { engine: b.options.engine || lesen.engine, languages: b.options.languages || lesesprache(), layout: b.options.layout || 'auto' };
			phase = 'bereit';
		} catch (e) {
			phase = 'fehler';
			fehler = /** @type {Error} */ (e).message;
		}
	}

	/** Wie weit der jüngste Auftrag des Bildes ist; ist er eben fertig geworden, steht sein Text jetzt da. */
	async function nachsehen() {
		if (!bild) return;
		try {
			const q = await getJSON('/api/queue', { signal: AbortSignal.timeout(8000) });
			const neu = /** @type {Auftrag[]} */ (q.jobs).filter((j) => j.audio === bild?.name).at(-1) ?? null;
			const war = auftrag;
			auftrag = neu;
			if (war && LAUFEND.includes(war.status) && neu && !LAUFEND.includes(neu.status)) {
				if (neu.status === 'done') {
					zurueck = [];
					vor = [];
					neuOffen = false;
				}
				await laden();
			}
		} catch {
			// beim nächsten Mal
		}
	}

	onMount(() => {
		laden(true).then(nachsehen);
		const t = setInterval(nachsehen, 1500);
		return () => clearInterval(t);
	});

	async function erkennen() {
		if (!bild || reiht) return;
		reiht = true;
		meldung = '';
		try {
			await einreihen([bild.name], { ...lesen });
			await nachsehen();
		} catch (e) {
			meldung = /** @type {Error} */ (e).message;
		} finally {
			reiht = false;
		}
	}

	async function abbrechen() {
		if (!auftrag) return;
		try {
			await post(`/api/queue/${auftrag.id}/cancel`);
		} catch (e) {
			meldung = /** @type {Error} */ (e).message;
		}
		nachsehen();
	}

	/** Eine Zeile neu getippt (oder auf das Erkannte zurückgesetzt). @param {string} key @param {string} wert */
	function zeileFertig(key, wert) {
		const zeile = zeilen.find((l) => l.key === key);
		if (!zeile) return;
		const neu = correctLine(stand, zeile, wert);
		if (JSON.stringify(neu) === JSON.stringify(stand ?? { lines: [] })) return;
		zurueck = [...zurueck, stand ?? { lines: [] }];
		vor = [];
		sichern(neu);
	}

	function rueckgaengig() {
		if (!zurueck.length) return;
		const vorher = zurueck[zurueck.length - 1];
		zurueck = zurueck.slice(0, -1);
		vor = [...vor, stand ?? { lines: [] }];
		sichern(vorher);
	}

	function wiederholen() {
		if (!vor.length) return;
		const nachher = vor[vor.length - 1];
		vor = vor.slice(0, -1);
		zurueck = [...zurueck, stand ?? { lines: [] }];
		sichern(nachher);
	}

	/** Speichern geht eins nach dem anderen, jedes mit dem Stand, den das vorige ließ. @param {any} korrekturen */
	function sichern(korrekturen) {
		stand = korrekturen;
		speichern = speichern.then(async () => {
			const s = stem;
			try {
				const r = await post(`/api/image/corrections?stem=${encodeURIComponent(s)}`, korrekturen);
				if (s === stem && bild && stand === korrekturen) bild = { ...bild, result: r.result, corrections: r.corrections };
			} catch (e) {
				meldung = /* @wc-include */ `The correction could not be saved: ${/** @type {Error} */ (e).message}`;
				zurueck = [];
				vor = [];
				await laden();
			}
		});
	}

	async function kopieren() {
		try {
			await navigator.clipboard.writeText(ocrPlainText(zeilen));
			meldung = /* @wc-include */ 'Copied';
		} catch {
			meldung = /* @wc-include */ 'Copying to the clipboard did not work.';
		}
	}

	function herunterladen() {
		const name = (bild?.title || 'Text').replace(/[\\/:*?"<>|]+/g, '_');
		const url = URL.createObjectURL(new Blob([ocrPlainText(zeilen) + '\n'], { type: 'text/plain;charset=utf-8' }));
		const a = document.createElement('a');
		a.href = url;
		a.download = `${name}.txt`;
		a.click();
		setTimeout(() => URL.revokeObjectURL(url), 1000);
	}

	/** Rückgängig und wiederholen über die Tastatur, außer ein Feld nimmt die Tasten selbst. @param {KeyboardEvent} e */
	function taste(e) {
		const ziel = /** @type {HTMLElement} */ (e.target);
		if (ziel?.closest?.('textarea, input, select')) return;
		if (!(e.ctrlKey || e.metaKey)) return;
		const k = e.key.toLowerCase();
		if (k === 'z' && !e.shiftKey) {
			e.preventDefault();
			rueckgaengig();
		} else if ((k === 'z' && e.shiftKey) || k === 'y') {
			e.preventDefault();
			wiederholen();
		}
	}

	// eine Meldung geht nach einer Weile von selbst
	$effect(() => {
		if (!meldung) return;
		const t = setTimeout(() => (meldung = ''), 8000);
		return () => clearTimeout(t);
	});
</script>

<svelte:head><title>{titel}</title></svelte:head>
<svelte:window onkeydown={taste} />

<Beschriften
	bind:this={beschrifter}
	vorhanden={alleSchlagworte}
	ondone={(_, s) => {
		if (bild) bild = { ...bild, ...s };
	}}
/>

<div class="seite">
	<header class="kopf">
		<a class="zurueck" href={library.backUrl} title="Back to the library" aria-label="Back to the library">
			<IconMaterialSymbolsArrowBackRounded aria-hidden="true" />
		</a>
		<div class="wahlzeile">
			<h1>{bild?.title ?? ''}</h1>
			{#if bild}
				{@const b = bild}
				<button type="button" class="beschriften" title="Name and tags" aria-label="Name and tags" onclick={() => beschrifter.open({ stem: b.stem, title: b.title, file: b.file, tags: b.tags ?? [], hidden: false })}>
					<IconMaterialSymbolsSellOutline aria-hidden="true" />
					{#if !b.tags?.length}<span>Tags</span>{/if}
				</button>
				{#each b.tags ?? [] as t (t)}<span class="marke">{t}</span>{/each}
			{/if}
		</div>
		<span class="platz"></span>
		{#if gelesen && !liest}
			<Button type="secondary" size="large" onclick={() => (neuOffen = !neuOffen)} data-testid="ocr-rerun">
				{#snippet iconLeft()}<IconMaterialSymbolsRefreshRounded />{/snippet}
				Recognise again
			</Button>
		{/if}
	</header>

	{#if meldung}<p class="meldung" role="status">{meldung}</p>{/if}

	{#if phase === 'bereit' && bild}
		<div class="editor">
			<OcrEditor
				{editor}
				source={{ url: bild.view }}
				editable={gelesen && !liest}
				hint="Click into a line and type. Enter: next line, Esc: take back what was typed."
				oncommit={zeileFertig}
				{tools}
				{above}
				{foot}
			/>
		</div>
	{:else}
		<div class="leer">
			<div class="blatt">
				{#if phase === 'laden'}
					<p class="lade">Loading the image…</p>
				{:else if phase === 'fehlt'}
					<h2>Image not found</h2>
					<p>This image is not (or no longer) in the library. <a href="/">Go to library</a></p>
				{:else}
					<h2>That did not work</h2>
					<p>{fehler} Is Transcribe still running? Then reload the page.</p>
				{/if}
			</div>
		</div>
	{/if}
</div>

{#snippet tools()}
	<span class="sep"></span>
	<button type="button" title={/* @wc-context: file_ocr_undo */ /* @wc-include */ 'Undo (Ctrl+Z)'} aria-label={/* @wc-context: file_ocr_undo */ /* @wc-include */ 'Undo (Ctrl+Z)'} disabled={!zurueck.length} onclick={rueckgaengig} data-testid="ocr-undo">
		<IconMaterialSymbolsUndoRounded />
	</button>
	<button type="button" title="Redo (Ctrl+Y)" aria-label="Redo (Ctrl+Y)" disabled={!vor.length} onclick={wiederholen} data-testid="ocr-redo">
		<IconMaterialSymbolsRedoRounded />
	</button>
	<span class="sep"></span>
	<button type="button" title="Copy" aria-label="Copy" disabled={!hatText} onclick={kopieren} data-testid="ocr-copy">
		<IconMaterialSymbolsContentCopyOutlineRounded />
	</button>
	<button type="button" title="Download as a text file" aria-label="Download as a text file" disabled={!hatText} onclick={herunterladen} data-testid="ocr-download">
		<IconMaterialSymbolsDownloadRounded />
	</button>
{/snippet}

<!-- über dem Text: was gerade gelesen wird, was schiefging, und das Erkennen selbst -->
{#snippet above()}
	{#if liest && auftrag}
		{@const pct = Math.round((auftrag.progress || 0) * 100)}
		<div class="auftrag" role="status" data-testid="ocr-reading">
			<IconEosIconsLoading aria-hidden="true" />
			<span>
				{auftrag.status === 'queued'
					? /* @wc-include */ 'Waiting in the queue…'
					: auftrag.status === 'paused'
						? /* @wc-include */ 'Paused, like all transcriptions in the library.'
						: `${auftrag.step ? schritt(auftrag.step) : /* @wc-include */ 'starting…'}${pct ? ` (${pct} %)` : ''}`}
			</span>
			<span class="platz"></span>
			<Button type="tertiary" size="small" disabled={auftrag.status === 'canceling'} onclick={abbrechen}>Cancel</Button>
		</div>
	{:else if auftrag?.status === 'error'}
		<p class="fehlschlag" role="alert">
			<IconMaterialSymbolsErrorOutlineRounded aria-hidden="true" />
			<span>
				{gelesen ? /* @wc-include */ 'Recognising again failed; this is the earlier text.' : /* @wc-include */ 'Text recognition failed.'}
				{serverText(auftrag.errorMsg, auftrag.error ?? '')}
			</span>
		</p>
		<PackageOffer msg={auftrag.errorMsg} />
	{/if}
	{#if !liest && (!gelesen || neuOffen)}
		<div class="erkennen" class:leer-erkennen={!gelesen}>
			{#if !gelesen}
				<h2>Recognised text</h2>
				<p class="hinweis">No text recognised yet. Choose how the image is to be read, then start.</p>
			{:else}
				<p class="hinweis">
					Recognises the text once more, for example with another language or layout. Your corrections stay wherever the line is
					found again.
				</p>
			{/if}
			{#if bild?.ocr === false}
				<p class="hinweis warnung">Text recognition is not available in this app.</p>
			{:else}
				<Leseoptionen bind:lesen />
				<div class="los">
					<Button type={gelesen ? 'secondary' : 'primary'} size="large" loading={reiht} onclick={erkennen} data-testid="ocr-start">
						{#snippet iconLeft()}<IconMaterialSymbolsDocumentScannerOutlineRounded />{/snippet}
						{gelesen || auftrag?.status === 'error' ? /* @wc-include */ 'Recognise again' : /* @wc-include */ 'Recognise text'}
					</Button>
				</div>
			{/if}
		</div>
	{/if}
	{#if gelesen && !hatText && !neuOffen && !liest}
		<p class="hinweis rand">Text recognition found no text in this image.</p>
	{/if}
{/snippet}

{#snippet foot()}
	{#if gelesen && zeilen.length}
		<p class="fuss">
			{#if ohneZeile > 0}<span class="warnung">Corrections without a matching line after recognising again: {ohneZeile}. They stay saved.</span>{/if}
			<span>Click into a line and type. Enter: next line, Esc: take back what was typed.</span>
			<span class="meta">
				{leserName(String(bild?.result?.engine ?? '').replace(/^desktop:/, ''))}{bild?.result?.language ? ` · ${bild.result.language}` : ''}{korrigiert
					? ` · ${/* @wc-include */ `${korrigiert} corrected`}`
					: ''}
			</span>
		</p>
	{/if}
{/snippet}

<style>
	.seite {
		height: calc(100dvh - var(--frame-top));
		display: flex;
		flex-direction: column;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
	}

	.kopf {
		display: flex;
		align-items: center;
		gap: 0.5rem 0.75rem;
		min-height: 3.75rem;
		padding: 0.5rem 1rem 0.5rem 0.75rem;
		border-bottom: 1px solid hsl(var(--color-neutral-10));
	}
	.kopf h1 {
		font-size: 1.375rem;
		font-weight: 700;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.zurueck {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 2.75rem;
		height: 2.75rem;
		border-radius: 2rem;
		color: hsl(var(--color-text-secondary));
	}
	.zurueck:hover {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.zurueck :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	.wahlzeile {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.5rem;
		min-width: 0;
	}
	.platz {
		flex: 1;
	}
	.beschriften {
		display: inline-flex;
		align-items: center;
		gap: 0.375rem;
		min-height: 2.25rem;
		min-width: 2.25rem;
		justify-content: center;
		padding: 0 0.5rem;
		border-radius: 2rem;
		color: hsl(var(--color-text-secondary));
		font-size: 0.9375rem;
		font-weight: 600;
		cursor: pointer;
	}
	.beschriften:hover {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.beschriften :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}
	.marke {
		display: inline-flex;
		align-items: center;
		min-height: 1.75rem;
		padding: 0 0.75rem;
		border-radius: 2rem;
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		font-size: 0.875rem;
		font-weight: 600;
	}

	.meldung {
		padding: 0.5rem 1.25rem;
		background: hsl(var(--color-bg-secondary));
		font-size: 1rem;
	}

	.editor {
		flex: 1;
		min-height: 0;
		display: flex;
	}

	.auftrag,
	.fehlschlag {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0.75rem 0.75rem 0;
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
	}
	.fehlschlag {
		color: hsl(var(--color-red-200));
	}

	.erkennen {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
		margin: 0.75rem 0.75rem 0;
		padding: 1rem;
		border: 1px solid hsl(var(--color-border-primary));
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-secondary));
	}
	.erkennen.leer-erkennen {
		margin: 1.5rem 1rem;
		padding: 1.25rem;
		background: transparent;
	}
	.erkennen h2 {
		font-size: 1.25rem;
	}
	.los {
		display: flex;
	}
	.hinweis {
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
	}
	.hinweis.rand {
		padding: 1.5rem 1rem;
	}
	.warnung {
		color: hsl(var(--color-text-warning));
	}

	.fuss {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem 1rem;
		padding: 0.5rem 0.75rem;
		border-top: 1px solid hsl(var(--color-border-primary));
		font-size: 0.875rem;
		color: hsl(var(--color-text-secondary));
	}
	.fuss .meta {
		margin-left: auto;
	}

	.leer {
		flex: 1;
		min-height: 0;
		padding: 1.25rem 2rem;
		overflow-y: auto;
		background: hsl(var(--color-bg-secondary));
	}
	.blatt {
		max-width: 46rem;
		margin: 0 auto;
		background: hsl(var(--color-bg-primary));
		border-radius: 0.75rem;
		padding: 1.75rem 2.25rem 2rem;
	}
	.blatt h2 {
		font-size: 1.5rem;
		margin-bottom: 0.5rem;
	}
	.blatt p {
		font-size: 1.125rem;
		color: hsl(var(--color-text-secondary));
	}
	.blatt a {
		font-weight: 600;
		color: hsl(var(--color-text-primary));
		text-decoration: underline;
	}
	.lade {
		animation: atmen 1.6s ease-in-out infinite;
	}
	@keyframes atmen {
		50% {
			opacity: 0.5;
		}
	}
</style>
