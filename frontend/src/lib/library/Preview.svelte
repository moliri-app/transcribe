<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The preview beside the list: one recording to listen to and read, and the way into the editor.
     Nothing is edited here. `summary` is the place of its summary, above the text; without one
     (nothing makes summaries yet) nothing stands there. -->
<script>
	import Abspielen from '$lib/live/Abspielen.svelte';
	import { dauer, getJSON } from '$lib/api.js';
	import { schritt } from '$lib/meldungen.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import Failure from './Failure.svelte';
	import { intake } from './intake.svelte.js';
	import { text as liveText } from '$lib/live/stand.svelte.js';
	import { ACTIVE, hasFile, library, recordingUrl } from './store.svelte.js';

	/** onmenu: the "…"; ontranscribe: the button of a recording without a text
	 * @type {{ r: import('./store.svelte.js').Recording, onmenu: (e: MouseEvent) => void, ontranscribe: () => void, summary?: import('svelte').Snippet<[import('./store.svelte.js').Recording]> }} */
	let { r, onmenu, ontranscribe, summary } = $props();

	/** @typedef {{ start: number, end: number, speaker?: number | null, text: string }} Sentence */
	/** @type {Sentence[] | null} */
	let sentences = $state.raw(null);
	/** the text of an image, a line each @type {string[]} */
	let lines = $state.raw([]);
	let failed = $state(false);
	let time = $state(0);
	let played = $state(false);
	/** @type {Abspielen | undefined} */
	let player = $state();

	const job = $derived(library.jobOf.get(r.name));
	const active = $derived(!!job && ACTIVE.includes(job.status));
	const pct = $derived(Math.round((job?.progress || 0) * 100));
	/** a speaker nobody has named yet is called as in the editor */
	const names = $derived(
		new Map(
			(r.summary?.speakers ?? []).map((s) => {
				const n = s.id + 1;
				return [s.id, s.name === `S${n}` ? /* @wc-include */ `Speaker ${n}` : s.name];
			})
		)
	);
	const stem = $derived(r.stem);
	const image = $derived(!!r.image);
	/** when its text was last written: read again after that */
	const done = $derived(r.summary?.done);
	/** what was written down live, as long as there is no transcript */
	const note = $derived(done || r.live?.running ? '' : (r.live?.id ?? ''));

	$effect(() => {
		done;
		stem;
		sentences = null;
		lines = [];
		failed = false;
		if (!done && !note) return;
		let current = true;
		if (note) {
			getJSON(`/api/live/recording?id=${encodeURIComponent(note)}`)
				.then((n) => current && (lines = [liveText(n)]))
				.catch(() => current && (failed = true));
			return () => (current = false);
		}
		const at = encodeURIComponent(stem);
		getJSON(image ? `/api/image?stem=${at}` : `/results/${at}/_final.json`)
			.then((d) => {
				if (!current) return;
				if (image) lines = (d.result?.pages ?? []).flatMap((/** @type {any} */ p) => p.lines.map((/** @type {any} */ l) => l.text));
				else sentences = d.segments ?? [];
			})
			.catch(() => current && (failed = true));
		return () => (current = false);
	});

	/** a paragraph per turn, so a name stands once above what somebody says */
	const turns = $derived.by(() => {
		/** @type {{ who?: number | null, start: number, sentences: Sentence[] }[]} */
		const out = [];
		for (const s of sentences ?? []) {
			const last = out.at(-1);
			if (last && last.who === s.speaker && last.sentences.length < 8) last.sentences.push(s);
			else out.push({ who: s.speaker, start: s.start, sentences: [s] });
		}
		return out;
	});

	const about = $derived(
		[
			new Date(r.when * 1000).toLocaleString(getLocale(), { day: 'numeric', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit' }),
			r.image ? '' : dauer(r.summary?.duration || r.media?.duration || r.live?.duration || 0),
			library.folders.folders.find((f) => f.path === r.folder)?.name ?? '',
			...r.tags
		].filter(Boolean)
	);
	const from = (/** @type {number} */ s) => {
		const at = dauer(s);
		return /* @wc-include */ `Play from ${at}`;
	};
</script>

<section aria-label="Preview">
	<header>
		<div class="top">
			<h2>{r.title}</h2>
			<button type="button" class="more" title="More" aria-label="More for {r.title}" aria-haspopup="menu" onclick={onmenu}>
				<IconMaterialSymbolsMoreHoriz aria-hidden="true" />
			</button>
		</div>
		<p class="about">{about.join(' · ')}</p>
		{#if !r.image && hasFile(r)}
			{#key r.name}<Abspielen bind:this={player} bind:zeit={time} bind:gespielt={played} datei={r.name} titel={r.title} />{/key}
		{/if}
		{#if r.summary}
			<Button type="secondary" size="large" href={recordingUrl(r)}>{r.image ? /* @wc-include */ 'Open text' : /* @wc-include */ 'Open editor'}</Button>
		{:else if !hasFile(r)}
			<Button type="secondary" size="large" href={recordingUrl(r)}>Open</Button>
		{:else if !active && job?.status !== 'error'}
			<Button type="secondary" size="large" onclick={ontranscribe}>{r.image ? /* @wc-include */ 'Read text' : /* @wc-include */ 'Transcribe'}</Button>
		{/if}
	</header>

	<div class="read">
		{#if job && active}
			<div class="state">
				<p>
					{#if job.status === 'queued'}Waiting{:else if job.status === 'paused'}Paused{:else}{job.step ? schritt(job.step) : /* @wc-include */ 'Starting…'}{/if}
					{#if job.status !== 'queued'}<span class="pct">{pct} %</span>{/if}
				</p>
				<div class="bar" role="progressbar" aria-label="Progress of {r.title}" aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100"><i style:width="{pct}%"></i></div>
			</div>
		{:else if job?.status === 'error'}
			<div class="state failed">
				<div><Failure {job} /></div>
				<Button type="secondary" size="large" onclick={() => intake.again([r.name])}>Try again</Button>
			</div>
		{/if}

		{#if r.image}<img src={r.view} alt="" />{/if}
		{#if summary && r.summary}{@render summary(r)}{/if}

		{#if failed}
			<p class="quiet">The text could not be loaded.</p>
		{:else if r.image}
			{#if lines.length}<p class="text lines">{lines.join('\n')}</p>{:else if !r.summary && !active}<p class="quiet">Its text has not been read yet.</p>{/if}
		{:else if r.summary}
			{#each turns as t, i (i)}
				<div class="turn" style:--c="var(--spk{(t.who ?? 0) % 8})">
					<button type="button" class="from" title={from(t.start)} aria-label={from(t.start)} onclick={() => player?.ab(t.start)}>
						{#if t.who !== undefined && t.who !== null && names.get(t.who)}<strong>{names.get(t.who)}</strong>{/if}
						<span>{dauer(t.start)}</span>
					</button>
					<!-- a click on a sentence plays it; the keyboard has the time above -->
					<p class="text">
						{#each t.sentences as s (s.start)}
							<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
							<span class="sentence" class:now={played && time >= s.start - 0.15 && time < s.end + 0.4} onclick={() => player?.ab(s.start)}>{s.text}</span>{' '}
						{/each}
					</p>
				</div>
			{/each}
		{:else if lines[0]}
			<p class="text lines">{lines[0]}</p>
		{:else if r.live?.running}
			<p class="quiet">This recording is still running.</p>
		{:else if !active}
			<p class="quiet">There is no text yet.</p>
		{/if}
	</div>
</section>

<style>
	section {
		display: flex;
		flex-direction: column;
		height: 100%;
		min-width: 0;
		background: hsl(var(--color-bg-primary));
		border-left: 1px solid hsl(var(--color-border-secondary) / 0.4);
	}
	header {
		display: grid;
		justify-items: start;
		gap: 0.5rem;
		padding: 1rem 1.5rem 1rem;
		border-bottom: 1px solid hsl(var(--color-border-primary));
	}
	.top {
		display: flex;
		align-items: flex-start;
		gap: 0.5rem;
		width: 100%;
	}
	h2 {
		flex: 1;
		min-width: 0;
		padding-top: 0.375rem;
		font-size: var(--t-section);
		overflow-wrap: anywhere;
	}
	.about {
		color: hsl(var(--color-text-secondary));
	}
	header :global(.spieler),
	header :global(.fehlt) {
		width: 100%;
	}
	.more {
		flex: none;
		display: grid;
		place-items: center;
		width: var(--hit);
		height: var(--hit);
		border-radius: var(--r-control);
		cursor: pointer;
	}
	.more:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.more :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	.read {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		padding: 1rem 1.5rem 6rem;
	}
	.read > * {
		max-width: 44rem;
	}
	.turn {
		margin-bottom: 0.75rem;
		content-visibility: auto;
		contain-intrinsic-size: auto 8rem;
	}
	.from {
		display: inline-flex;
		align-items: center;
		gap: 0.625rem;
		min-height: var(--hit);
		margin-left: -0.625rem;
		padding: 0 0.625rem;
		border-radius: var(--r-tag);
		cursor: pointer;
	}
	.from:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.from strong {
		color: var(--c);
	}
	.from span {
		color: hsl(var(--color-text-secondary));
		font-variant-numeric: tabular-nums;
	}
	.text {
		font-size: 1.0625rem;
		line-height: 1.6;
	}
	.lines {
		white-space: pre-line;
	}
	.sentence {
		border-radius: 3px;
		cursor: pointer;
	}
	.sentence:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.sentence.now {
		background: hsl(var(--color-green-50) / 0.7);
	}
	.state {
		display: grid;
		gap: 0.625rem;
		margin-bottom: 1rem;
		padding: 1rem 1.25rem;
		border-radius: var(--r-sheet);
		background: hsl(var(--color-bg-secondary));
	}
	.state p {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
	}
	.pct {
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.state.failed {
		justify-items: start;
		background: hsl(var(--color-red-10));
		color: hsl(var(--color-text-error));
	}
	.bar {
		height: 0.375rem;
		border-radius: 3px;
		overflow: hidden;
		background: hsl(var(--color-neutral-100) / 0.12);
	}
	.bar i {
		display: block;
		height: 100%;
		background: hsl(var(--color-green-200));
		transition: width 0.4s linear;
	}
	img {
		display: block;
		max-width: 100%;
		max-height: 55vh;
		margin-bottom: 1rem;
		border-radius: var(--r-control);
	}
	.quiet {
		color: hsl(var(--color-text-secondary));
	}
</style>
