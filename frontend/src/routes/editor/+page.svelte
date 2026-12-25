<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Der Editor: der aus Moliri gespiegelte Transkript-Editor als ganze Seite, mit dem Speicher für die
     API der EXE ($lib/editor/speicher.js). Oben links der Weg zurück in die Bibliothek
     und die Wahl der Aufnahme; solange keine offen ist,
     steht an der Stelle des Editors, warum (wird geladen, noch keine, Fehler). Neben der Wahl benennt
     und verschlagwortet man die Aufnahme (Beschriften.svelte); ausgeblendete stehen nicht zur Wahl. An den
     Sprechern bietet die Seite an, sich die Stimme zu merken, und schlägt den Namen einer gemerkten
     vor (Stimmen, StimmeMerken.svelte, StimmeVorschlag.svelte). -->
<script>
	import { onMount } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { Editor } from '$lib/moliri/components/files/transcript/editor/editor.svelte.js';
	import TranscriptEditor from '$lib/moliri/components/files/transcript/editor/TranscriptEditor.svelte';
	import { loadRecording, merken, recordingName, transcribeStore } from '$lib/editor/speicher.js';
	import { Stimmen } from '$lib/editor/stimmen.svelte.js';
	import StimmeMerken from '$lib/editor/StimmeMerken.svelte';
	import StimmeVorschlag from '$lib/editor/StimmeVorschlag.svelte';
	import Beschriften from '$lib/Beschriften.svelte';
	import { notice } from '$lib/library/notice.svelte.js';
	import { library } from '$lib/library/store.svelte.js';

	/** @type {import('$lib/editor/speicher.js').Datei[]} */
	let files = $state.raw([]);
	/** @type {string | null} */ let stem = $state(null);
	/** @type {Editor | null} */ let ed = $state.raw(null);
	/** @type {Stimmen | null} */ let stimmen = $state.raw(null);
	/** 'laden' | 'leer' (noch kein Ergebnis) | 'fehler' | 'bereit' */
	let phase = $state('laden');
	let error = $state('');
	let openSeq = 0;
	/** @type {Beschriften} */
	let beschrifter;

	const file = $derived(files.find((f) => f.stem === stem) ?? null);
	const title = $derived(
		file ? /* @wc-include */ `${recordingName(file)} · Editor · Transcribe by Moliri` : /* @wc-include */ 'Editor · Transcribe by Moliri'
	);

	onMount(async () => {
		try {
			/** @type {typeof files} */
			const idx = await (await fetch('/api/index')).json();
			// eine ausgeblendete nur, wenn sie zuletzt offen war (aus der Bibliothek geöffnet)
			files = idx.filter((f) => f.engines.some((e) => e.final) && (!f.hidden || f.stem === merken.get('stem')));
		} catch {
			phase = 'fehler';
			error = /* @wc-include */ 'The list of recordings could not be loaded.';
			return;
		}
		if (!files.length) {
			phase = 'leer';
			return;
		}
		const saved = files.find((f) => f.stem === merken.get('stem'));
		await open((saved ?? files[0]).stem);
	});

	// Erst Transkript und Korrekturen laden, dann umschalten. Nur die jüngste Wahl schaltet um: eine
	// langsame frühere (lange Aufnahme), die nach einer späteren fertig wird, darf sie nicht ersetzen.
	async function open(/** @type {string} */ next) {
		const f = files.find((x) => x.stem === next);
		if (!f) return;
		// erst speichern, was zur bisherigen Aufnahme gehört; schlägt das fehl, bleibt sie offen
		if (ed && stem !== next && !(await ed.saveNow())) {
			alert(/* @wc-include */ 'The corrections could not be saved. The recording was not switched.');
			return;
		}
		const seq = ++openSeq;
		const next_ = new Editor(transcribeStore(next));
		try {
			const data = await loadRecording(f);
			if (seq !== openSeq) return;
			next_.load(data);
		} catch {
			if (seq !== openSeq) return;
			phase = 'fehler';
			error = /* @wc-include */ `“${recordingName(f)}” could not be loaded.`;
			ed = null;
			return;
		}
		ed?.media?.pause();
		stem = next;
		merken.set('stem', next);
		ed = next_;
		stimmen = new Stimmen(next_, next);
		phase = 'bereit';
	}

	// Wer die Seite verlässt, geht erst, wenn gespeichert ist, was noch aussteht; schlägt das fehl,
	// bleibt der Editor offen. Beim Neuladen und Schließen speichert er selbst (TranscriptEditor).
	beforeNavigate((nav) => {
		if (nav.willUnload || !ed) return;
		ed.media?.pause();
		if (!ed.busy && !ed.editing) return;
		nav.cancel();
		gehen(ed, nav.to?.url ?? new URL('/', location.href), nav.type === 'popstate' ? nav.delta : 0);
	});

	/** @param {Editor} e @param {URL} ziel @param {number} schritte im Verlauf des Browsers (Zurück, Vor), 0 für einen Link */
	async function gehen(e, ziel, schritte) {
		if (!(await e.saveNow())) {
			notice.say(/* @wc-include */ 'The corrections could not be saved. The editor stays open.', { error: true });
			return;
		}
		if (schritte) history.go(schritte);
		else goto(ziel);
	}
</script>

<svelte:head><title>{title}</title></svelte:head>

{#snippet wahl()}
	<div class="wahlzeile">
	<a class="zurueck" href={library.backUrl} title="Back to the library" aria-label="Back to the library">
		<IconMaterialSymbolsArrowBackRounded aria-hidden="true" />
	</a>
	<select
		class="datei"
		aria-label="Choose recording"
		value={stem ?? ''}
		disabled={!files.length}
		onchange={async (e) => {
			const el = e.currentTarget;
			// dieselbe Aufnahme noch einmal gewählt: nicht neu laden, das würde Korrekturen der letzten
			// Augenblicke mit dem älteren Stand vom Server überschreiben
			if (el.value !== stem) await open(el.value);
			el.value = stem ?? ''; // die Liste nennt immer, was zu sehen ist
		}}
	>
		{#each files as f (f.stem)}<option value={f.stem}>{recordingName(f)}</option>{/each}
	</select>
	{#if file}
		{@const f = file}
		<button type="button" class="beschriften" title="Name and tags" aria-label="Name and tags" onclick={() => beschrifter.open(f)}>
			<IconMaterialSymbolsSellOutline aria-hidden="true" />
			{#if !f.tags.length}<span>Tags</span>{/if}
		</button>
		{#each f.tags as t (t)}<button type="button" class="marke" title="Name and tags" onclick={() => beschrifter.open(f)}>{t}</button>{/each}
	{/if}
	</div>
{/snippet}

{#snippet speakerExtra(/** @type {number} */ k, /** @type {string} */ name)}
	{#if stimmen}<StimmeMerken {stimmen} {k} {name} />{/if}
{/snippet}
{#snippet speakerNote(/** @type {number} */ k)}
	{#if stimmen}<StimmeVorschlag {stimmen} {k} />{/if}
{/snippet}

<Beschriften
	bind:this={beschrifter}
	vorhanden={[...new Set(files.flatMap((f) => f.tags))]}
	ondone={(a, stand) => {
		files = files.map((f) => (f.stem === a.stem ? { ...f, ...stand } : f));
	}}
/>

<div class="seite" data-bottom-bar>
	{#if ed && phase === 'bereit'}
		{#key ed}
			<TranscriptEditor {ed} compact={false} title={wahl} {speakerExtra} {speakerNote} />
		{/key}
	{:else}
		<header class="kopf">{@render wahl()}</header>
		<div class="leer" role="region" aria-label="Transcript">
			<div class="blatt">
				{#if phase === 'laden'}
					<p class="lade">Loading the transcript…</p>
				{:else if phase === 'leer'}
					<h1>No transcript yet</h1>
					<p>
						As soon as a recording is transcribed, it is ready here to read and play. You add recordings in the
						<a href="/">library</a>.
					</p>
				{:else}
					<h1>That did not work</h1>
					<p>{error} Is Transcribe still running? Then reload the page.</p>
				{/if}
			</div>
		</div>
	{/if}
</div>

<style>
	.seite {
		height: calc(100dvh - var(--frame-top));
		display: flex;
		flex-direction: column;
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}

	/* die Wahl der Aufnahme ist der Titel des Editors */
	.datei {
		appearance: none;
		max-width: 100%;
		border: 0;
		border-radius: 0.5rem;
		padding: 0.125rem 2rem 0.125rem 0.25rem;
		margin-left: -0.25rem;
		background: transparent
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%231b1c1d' stroke-width='2' stroke-linecap='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")
			no-repeat right 0.25rem center / 1.25rem;
		color: hsl(var(--color-text-primary));
		font: inherit;
		font-size: 1.375rem;
		font-weight: 700;
		letter-spacing: -0.01em;
		text-overflow: ellipsis;
		field-sizing: content;
		cursor: pointer;
	}
	.datei:hover {
		background-color: hsl(var(--color-bg-secondary));
	}
	.zurueck {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		margin-left: -0.5rem;
		border-radius: 50%;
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
	/* Name und Schlagworte: leise neben dem Titel, bis man darauf zeigt */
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
		cursor: pointer;
	}
	.marke:hover {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.datei option {
		font-size: 1rem;
		font-weight: 400;
	}

	.kopf {
		display: flex;
		align-items: center;
		min-height: 3.75rem;
		padding: 0.5rem 1rem 0.5rem 1.25rem;
		background: hsl(var(--color-bg-primary));
		border-bottom: 1px solid hsl(var(--color-neutral-10));
	}
	.leer {
		flex: 1;
		min-height: 0;
		padding: 1.25rem 2rem;
		overflow-y: auto;
	}
	.blatt {
		max-width: 46rem;
		margin: 0 auto;
		background: hsl(var(--color-bg-primary));
		border-radius: 0.75rem;
		padding: 1.75rem 2.25rem 2rem;
	}
	.blatt h1 {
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
		text-underline-offset: 0.15em;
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
