<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- One live recording on its page (routes/live): in the head the way back to the list, its name and
     "…" as for every opened recording, where it came from, and "Transcribe" as long as there is only the
     live text of a saved recording; below it the text sentence by sentence with the time and, when microphone
     and system audio are mixed, the source beside it. While it runs, the text scrolls along. A saved
     recording can be played: the sentence at that point is marked, and a click on the time of a sentence
     plays from there. The search opens it at a sentence (&t=…&q=…), with the words marked; so are those the
     list was narrowed down to. -->
<script>
	import { tick } from 'svelte';
	import { page } from '$app/state';
	import { dauer } from '$lib/api.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Failure from '$lib/library/Failure.svelte';
	import { intake } from '$lib/library/intake.svelte.js';
	import JobState from '$lib/library/JobState.svelte';
	import OpenedBack from '$lib/library/OpenedBack.svelte';
	import OpenedHead from '$lib/library/OpenedHead.svelte';
	import { ACTIVE, hasFile, library, liveTitle, placeOf } from '$lib/library/store.svelte.js';
	import Teilen from '$lib/Teilen.svelte';
	import PackageOffer from '$lib/library/PackageOffer.svelte';
	import Abspielen from './Abspielen.svelte';
	import Platzhalter from './Platzhalter.svelte';
	import { art, fehler, laenge, LINIE, live, QUELLEN, sprachname, text, vonHand, WARTET, wer } from './stand.svelte.js';

	/** r: its entry in the library, null as long as that does not list it
	 * @type {{ n: import('./stand.svelte.js').Notiz, r: import('$lib/library/store.svelte.js').Recording | null }} */
	let { n, r } = $props();

	const hand = $derived(vonHand(n));
	const laeuft = $derived(!n.ended);
	/** the place the search found */
	const place = $derived(placeOf(page.url));
	/** the words that were searched for */
	const words = $derived((place ? place.query : library.query).trim().toLowerCase());
	/** Sprache, die schon gehört, aber noch nicht erkannt ist */
	const gehoert = $derived(laeuft ? live.gehoert[n.id] : undefined);
	const title = $derived(
		r?.title ?? liveTitle({ .../** @type {any} */ (n), running: laeuft, duration: 0, preview: n.lines.map((l) => l.text).join(' ') })
	);

	const job = $derived(r && hasFile(r) ? library.jobOf.get(r.name) : undefined);
	const working = $derived(!!job && ACTIVE.includes(job.status));

	let meldung = $state('');
	let kopiert = $state(false);
	// eine andere Aufnahme: die Meldungen gehören zur vorigen
	$effect.pre(() => {
		n.id;
		meldung = '';
		kopiert = false;
	});

	async function kopieren() {
		try {
			await navigator.clipboard.writeText(text(n));
			kopiert = true;
			setTimeout(() => (kopiert = false), 2000);
		} catch {
			meldung = /* @wc-include */ "Copying didn't work.";
		}
	}

	/** a sentence in pieces, those that were searched for marked
	 * @param {string} t @returns {{ t: string, on: boolean }[]} */
	function pieces(t) {
		if (!place && words.length < 2) return [{ t, on: false }];
		/** @type {{ t: string, on: boolean }[]} */
		const out = [];
		const low = t.toLowerCase();
		let at = 0;
		// in a few languages lower case is longer: then nothing is marked rather than something wrong
		for (let i = words && low.length === t.length ? low.indexOf(words) : -1; i >= 0; i = low.indexOf(words, at)) {
			if (i > at) out.push({ t: t.slice(at, i), on: false });
			at = i + words.length;
			out.push({ t: t.slice(i, at), on: true });
		}
		if (at < t.length) out.push({ t: t.slice(at), on: false });
		return out;
	}

	/** @type {HTMLElement | undefined} */
	let blatt = $state();

	/** Der Text scrollt mit, solange man unten ist; wer zurückscrollt, liest in Ruhe.
	 * @param {HTMLElement} el */
	function mitscrollen(el) {
		let unten = true;
		const merken = () => (unten = el.scrollHeight - el.scrollTop - el.clientHeight < 48);
		el.addEventListener('scroll', merken);
		$effect(() => {
			n.lines.length;
			n.partial;
			gehoert;
			if (unten) tick().then(() => (el.scrollTop = el.scrollHeight));
		});
		// eine andere Aufnahme beginnt oben, eine laufende unten
		$effect(() => {
			n.id;
			tick().then(() => {
				el.scrollTop = laeuft ? el.scrollHeight : 0;
				unten = laeuft;
			});
		});
		return () => el.removeEventListener('scroll', merken);
	}

	// what was searched for stands in sight
	$effect(() => {
		n.id;
		library.again;
		if (!n.ended || (!place && words.length < 2)) return;
		const t = place?.time ?? null;
		const sentence = t === null ? -1 : n.lines.findLastIndex((l) => l.start <= t + 0.05);
		tick().then(() => {
			const at = blatt?.querySelectorAll('.satz')[sentence];
			(at?.querySelector('mark') ?? at ?? blatt?.querySelector('mark'))?.scrollIntoView({ block: 'center', behavior: 'instant' });
		});
	});

	/** die Zeilen mit Quelle beim Wechsel */
	const zeilen = $derived(n.lines.map((l, i) => ({ ...l, wechsel: !!l.source && l.source !== n.lines[i - 1]?.source })));

	/** die gespeicherte Datei lässt sich abspielen, sobald die Aufnahme zu Ende ist */
	const abspielbar = $derived(!!n.ended && !!n.audio);
	/** @type {ReturnType<typeof Abspielen> | undefined} */
	let spieler = $state();
	let zeit = $state(0);
	let gespielt = $state(false);
	/** der Satz an der Stelle, die abgespielt wird; -1 vor dem ersten Abspielen */
	const spielt = $derived(abspielbar && gespielt ? n.lines.findLastIndex((l) => l.start <= zeit + 0.05) : -1);

	// der Satz, der gerade läuft, bleibt im Blick
	$effect(() => {
		if (spielt < 0) return;
		tick().then(() => blatt?.querySelector('.satz.spielt')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }));
	});
</script>

<article class="aufnahme" aria-label={title}>
	<header class="kopf">
		<div class="opened">
			<OpenedBack />
			{#if r && !laeuft}
				<OpenedHead recording={r} />
			{:else}
				<h1>{title}</h1>
				{#if laeuft}<span class="status live"><span class="punkt" aria-hidden="true"></span>{n.kind === 'dauer' ? /* @wc-include */ 'Recording' : /* @wc-include */ 'running'}</span>{/if}
			{/if}
		</div>
		<p class="meta">
			{#if n.kind === 'diktat'}
				<span class="herkunft"><IconMaterialSymbolsKeyboardOutlineRounded aria-hidden="true" />Dictated with a keyboard shortcut</span>
			{:else if !hand}
				<span class="herkunft"><IconMaterialSymbolsCableRounded aria-hidden="true" /><span>Via API: <b>{wer(n)}</b> {art(n)}</span></span>
			{/if}
			{#if laeuft && n.kind !== 'dauer'}<span>Length <b>{n.loading || n.waiting ? '–' : dauer(laenge(n, live.jetzt))}</b></span>{/if}
			{#if n.source}<span>Source <b>{QUELLEN[n.source]}</b></span>{/if}
			<span>Language <b>{sprachname(n.language)}</b></span>
			{#if n.transient}<span class="fluechtig">Won't be saved</span>{/if}
		</p>
		<div class="tun">
			{#if n.lines.length && !laeuft}
				<button class="pille" type="button" onclick={kopieren}>
					{#if kopiert}<IconMaterialSymbolsCheckRounded aria-hidden="true" />Copied{:else}<IconMaterialSymbolsContentCopyOutlineRounded
							aria-hidden="true"
						/>Copy text{/if}
				</button>
				<span class="teilen"><Teilen text={text(n)} beschreibung={/* @wc-include */ `Share “${title}”`} onmeldung={(m) => (meldung = m)} /></span>
			{/if}
			{#if r && !laeuft && hasFile(r) && !working && job?.status !== 'error'}
				<Button type="primary" size="large" onclick={() => intake.start([r])}>
					{#snippet iconLeft()}<IconMaterialSymbolsGraphicEqRounded />{/snippet}
					Transcribe
				</Button>
			{:else if r && !laeuft && !hasFile(r) && n.error && n.kind === 'dauer'}
				<a class="pille" href="/live"><IconMaterialSymbolsTuneRounded aria-hidden="true" />Set up recording</a>
			{/if}
		</div>
		{#if abspielbar && n.audio}
			<div class="abspielen"><Abspielen bind:this={spieler} datei={n.audio} bind:zeit bind:gespielt /></div>
		{/if}
		{#if meldung}<p class="meldung" role="status">{meldung}</p>{/if}
		{#if job && working}
			<div class="job"><JobState {job} slim /></div>
		{:else if job?.status === 'error' && r}
			<div class="job failed" role="alert">
				<div><Failure {job} /></div>
				<Button type="secondary" size="large" onclick={() => intake.again([r.name])}>Try again</Button>
			</div>
		{/if}
	</header>

	<!-- mit Tab erreichbar, damit es sich mit den Pfeiltasten scrollen lässt -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="tisch" tabindex="0" role="log" aria-live={laeuft ? 'polite' : 'off'} aria-label="Recording text" {@attach mitscrollen}>
		<div class="blatt" bind:this={blatt}>
			{#if n.error}
				<p class="fehler" role="alert"><IconMaterialSymbolsErrorOutlineRounded aria-hidden="true" />{fehler(n)}</p>
				<PackageOffer msg={n.errorMsg} />
			{/if}
			{#each zeilen as z, i (i)}
				<div class="satz" class:wechsel={z.wechsel} class:spielt={i === spielt}>
					<div class="rand">
						{#if z.wechsel && z.source}<span class="quelle {z.source}">{LINIE[z.source]}</span>{/if}
						{#if abspielbar}
							<button class="zeit" type="button" title="Play from here" onclick={() => spieler?.ab(z.start)}
								><IconMaterialSymbolsPlayArrowRounded aria-hidden="true" />{dauer(z.start)}</button
							>
						{:else}
							<span class="zeit">{dauer(z.start)}</span>
						{/if}
					</div>
					<p>
						{#each pieces(z.text) as s, k (k)}{#if s.on}<mark>{s.t}</mark>{:else}{s.t}{/if}{/each}
					</p>
				</div>
			{/each}
			{#if n.partial || gehoert}
				{@const wechsel = !!n.partial && !!n.partialSource && n.partialSource !== n.lines.at(-1)?.source}
				<div class="satz vorlaeufig" class:wechsel aria-hidden="true">
					<div class="rand">
						{#if wechsel && n.partialSource}<span class="quelle {n.partialSource}">{LINIE[n.partialSource]}</span>{/if}
					</div>
					<p>{n.partial}{#if n.partial && gehoert}{' '}{/if}{#if gehoert}<Platzhalter g={gehoert} />{/if}<span class="cursor"></span></p>
				</div>
			{:else if laeuft && !n.lines.length}
				<p class="warten">
					{n.loading
						? /* @wc-include */ 'Loading recognition…'
						: n.waiting
							? WARTET[n.source ?? 'mic']
							: /* @wc-include */ 'Listening… just start speaking.'}
				</p>
			{:else if !n.lines.length && !n.error}
				<p class="warten">Nothing was recognised.</p>
			{/if}
		</div>
	</div>
</article>

<style>
	/* Kopf und Blatt richten sich nach der Breite der Aufnahme, nicht des Fensters: daneben steht
	   die Seitenleiste */
	.aufnahme {
		container-type: inline-size;
		display: grid;
		grid-template-rows: auto minmax(0, 1fr);
		min-height: 0;
		min-width: 0;
	}

	/* Kopf wie im Editor: Papierband mit Haarlinie, Titel und Stand, rechts die Pillen */
	.kopf {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.25rem 1.5rem;
		padding: 0.75rem 1.5rem 0.875rem 0.75rem;
		background: hsl(var(--color-bg-primary));
		border-bottom: 1px solid hsl(var(--color-border-primary));
	}
	.opened {
		grid-column: 1;
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.25rem 0.5rem;
		min-width: 0;
	}
	h1 {
		min-width: 0;
		font-size: 1.375rem;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.job {
		grid-column: 1 / -1;
		margin-top: 0.5rem;
	}
	/* the bar of the job is the page's, not one more band in the head */
	.job :global(.slim) {
		padding-inline: 0;
		border-bottom: 0;
	}
	.job.failed {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.5rem;
	}
	.meta {
		grid-column: 1;
		margin-left: 3.25rem;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.125rem 1.25rem;
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
	}
	.meta b {
		font-weight: 600;
		color: hsl(var(--color-text-primary));
		font-variant-numeric: tabular-nums;
	}
	.herkunft {
		display: inline-flex;
		align-items: center;
		gap: 0.375rem;
		font-weight: 600;
		color: hsl(var(--color-text-primary));
	}
	.herkunft :global(svg) {
		width: 1.125rem;
		height: 1.125rem;
		color: hsl(var(--color-text-secondary));
	}
	.fluechtig {
		color: hsl(var(--color-text-primary));
	}
	.tun {
		grid-column: 2;
		grid-row: 1 / span 2;
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		align-items: center;
		gap: 0.5rem;
	}
	.meldung {
		grid-column: 1 / -1;
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
	}

	/* Pillen wie „Bedienung“ im Editor-Kopf: 2 px Tinte, Hover invertiert */
	.pille {
		display: inline-flex;
		align-items: center;
		gap: 0.375rem;
		min-height: var(--hit);
		padding: 0 1.125rem 0 0.875rem;
		border: 2px solid hsl(var(--color-neutral-100));
		border-radius: 2rem;
		background: hsl(var(--color-bg-primary));
		font-weight: 700;
		white-space: nowrap;
		cursor: pointer;
		transition:
			background-color 0.15s,
			color 0.15s;
	}
	.pille:hover {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.pille :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}
	.teilen {
		display: contents;
	}

	.status {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		padding: 0.1rem 0.7rem;
		border-radius: 2rem;
		font-size: 1rem;
		font-weight: 700;
	}
	.status.live {
		background: hsl(var(--color-green-100));
		color: hsl(var(--color-neutral-100));
	}
	.punkt {
		width: 0.5rem;
		height: 0.5rem;
		border-radius: 50%;
		background: currentColor;
		animation: atmen 1.2s ease-in-out infinite;
	}

	/* Tisch und Blatt wie im Editor: Papier auf Nebelgrau, das Blatt scrollt */
	.tisch {
		overflow-y: auto;
		padding: 1.25rem 1.5rem 2rem;
		scrollbar-color: hsl(var(--color-neutral-50) / 0.6) transparent;
	}
	.tisch:focus-visible {
		outline-offset: -3px;
	}
	.blatt {
		max-width: 1040px;
		margin: 0 auto;
		padding: 1.5rem 2.75rem 2.5rem;
		background: hsl(var(--color-bg-primary));
		border-radius: 0.75rem;
		box-shadow:
			0 1px 2px hsl(var(--color-neutral-100) / 0.05),
			0 12px 32px -20px hsl(var(--color-neutral-100) / 0.2);
	}

	/* Satz für Satz: Randspalte mit Zeit (und Quelle beim Wechsel), daneben der Text */
	.satz {
		display: grid;
		grid-template-columns: 7.5rem minmax(0, 42rem);
		column-gap: 1.75rem;
		padding: 0.1875rem 0;
	}
	/* Platz für die Markierung beim Abspielen, die beim Weitergehen ausblasst */
	.satz {
		margin-inline: -0.75rem;
		padding-inline: 0.75rem;
		border-radius: 0.375rem;
		transition:
			background-color 1.2s,
			box-shadow 1.2s;
	}
	.satz.wechsel {
		margin-top: 0.75rem;
		padding-top: 0.875rem;
		border-top: 1px solid hsl(var(--color-border-primary));
	}
	.satz.wechsel:first-child {
		margin-top: 0;
		padding-top: 0.1875rem;
		border-top: 0;
	}
	.rand {
		display: flex;
		flex-direction: column;
		align-items: flex-end;
		padding-top: 0.375rem;
		text-align: right;
	}
	.zeit {
		font-size: 1rem;
		font-variant-numeric: tabular-nums;
		color: hsl(var(--color-text-secondary));
	}
	/* abspielbar: die Zeit ist ein Knopf, der Pfeil davor erscheint beim Zeigen */
	button.zeit {
		display: inline-flex;
		align-items: center;
		gap: 0.125rem;
		margin: -0.125rem -0.375rem 0 0;
		padding: 0.125rem 0.375rem;
		border-radius: 0.375rem;
		cursor: pointer;
	}
	button.zeit :global(svg) {
		width: 1rem;
		height: 1rem;
		opacity: 0;
		transition: opacity 0.15s;
	}
	button.zeit:hover,
	button.zeit:focus-visible {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	button.zeit:hover :global(svg),
	button.zeit:focus-visible :global(svg),
	.satz.spielt button.zeit :global(svg) {
		opacity: 1;
	}
	/* der Satz, der gerade abgespielt wird: Tintenstrich am Rand */
	.satz.spielt {
		background: hsl(var(--color-bg-secondary));
		box-shadow: inset 3px 0 0 hsl(var(--color-neutral-100));
		transition: none;
	}
	.satz.spielt button.zeit {
		color: hsl(var(--color-text-primary));
	}
	.abspielen {
		grid-column: 1 / -1;
		margin-top: 0.5rem;
	}
	/* Quellen einer gemischten Aufnahme in den ersten Sprecherfarben des Editors */
	.quelle {
		font-size: 1rem;
		font-weight: 700;
		line-height: 1.3;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--spk0);
	}
	.quelle.system {
		color: var(--spk1);
	}
	.satz p {
		font-size: 1.25rem;
		line-height: 1.75;
		text-wrap: pretty;
		white-space: pre-line; /* angesagte Zeilenumbrüche und Absätze */
	}
	.vorlaeufig p {
		color: hsl(var(--color-text-secondary));
	}
	/* was gerade gesprochen wird: ein atmender Signalpunkt am Ende */
	.cursor {
		display: inline-block;
		width: 0.55em;
		height: 0.55em;
		margin-left: 0.35em;
		border-radius: 50%;
		background: hsl(var(--color-green-100));
		animation: atmen 1.2s ease-in-out infinite;
	}
	mark {
		background: hsl(var(--color-green-50));
		color: inherit;
		border-radius: 3px;
	}
	.warten {
		padding: 1rem 0;
		font-size: 1.25rem;
		color: hsl(var(--color-text-tertiary));
		font-style: italic;
		text-align: center;
	}
	.fehler {
		display: flex;
		align-items: flex-start;
		gap: 0.5rem;
		margin-bottom: 1rem;
		padding: 0.75rem 1rem;
		border-radius: 0.5rem;
		background: hsl(var(--color-red-10));
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
	.fehler :global(svg) {
		flex: none;
		width: 1.375rem;
		height: 1.375rem;
	}
	@keyframes atmen {
		50% {
			opacity: 0.25;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.punkt,
		.cursor {
			animation: none;
		}
	}

	/* die Pillen neben Titel und Stand nur, solange der Stand dort Platz hat; sonst darunter */
	@container (max-width: 70rem) {
		.kopf {
			grid-template-columns: minmax(0, 1fr);
		}
		.tun {
			grid-column: 1;
			grid-row: auto;
			justify-content: flex-start;
			margin-top: 0.5rem;
		}
	}
	@container (max-width: 45rem) {
		.kopf {
			padding: 0.75rem 1rem;
		}
		.tisch {
			padding: 0.75rem 0.5rem 1.5rem;
		}
		.blatt {
			padding: 1rem 1.125rem 1.5rem;
		}
		.satz {
			grid-template-columns: minmax(0, 1fr);
		}
		.rand {
			flex-direction: row;
			align-items: baseline;
			gap: 0.75rem;
			padding-top: 0;
		}
		.satz p {
			font-size: 1.1875rem;
		}
		/* schmal steht die Zeit nur beim Wechsel der Quelle, sonst nähme sie jedem Satz eine Zeile */
		.satz:not(.wechsel) .rand {
			display: none;
		}
	}
</style>
