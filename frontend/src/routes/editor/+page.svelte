<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The editor: the transcript editor mirrored from Moliri as a whole page, with the store for the API of
     the EXE ($lib/editor/speicher.js). It opens the recording named in the address (?stem=…), at the
     place that stands there (&t=…&q=…, from the search), without one the recording opened last. A recording without a transcript leads to its own page (/recording).
     Beside the play button stands the head of an opened recording (OpenedHead.svelte); until one is
     open, the place of the editor says why. On the speakers the page offers to remember a voice, and
     suggests the name of a remembered one (Stimmen, StimmeMerken.svelte, StimmeVorschlag.svelte).
     Above the text stands its summary (Summary.svelte). -->
<script>
	import { untrack } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Editor } from '$lib/moliri/components/files/transcript/editor/editor.svelte.js';
	import TranscriptEditor from '$lib/moliri/components/files/transcript/editor/TranscriptEditor.svelte';
	import Summary from '$lib/summary/Summary.svelte';
	import { loadRecording, merken, transcribeStore } from '$lib/editor/speicher.js';
	import { Stimmen } from '$lib/editor/stimmen.svelte.js';
	import StimmeMerken from '$lib/editor/StimmeMerken.svelte';
	import StimmeVorschlag from '$lib/editor/StimmeVorschlag.svelte';
	import JobState from '$lib/library/JobState.svelte';
	import OpenedBack from '$lib/library/OpenedBack.svelte';
	import OpenedHead from '$lib/library/OpenedHead.svelte';
	import { notice } from '$lib/library/notice.svelte.js';
	import { ACTIVE, library, placeOf, placeUrl, recordingUrl } from '$lib/library/store.svelte.js';
	import { meldung } from '$lib/meldungen.js';

	/** @typedef {import('$lib/library/store.svelte.js').Recording} Recording */

	/** the recording that is open @type {string | null} */
	let stem = $state(null);
	/** @type {Editor | null} */ let ed = $state.raw(null);
	/** @type {Stimmen | null} */ let stimmen = $state.raw(null);
	/** counts the savings: a summary may be out of date after one */
	let saved = $state(0);
	/** where the player stands and what is marked: what the search found, or where it stood before the transcript
	 * was loaded anew @type {{ time: number | null, query: string } | null} */
	let start = $state.raw(null);
	/** none: no transcript in the library yet; gone: the recording in the address is not there
	 * @type {'loading' | 'none' | 'gone' | 'error' | 'ready'} */
	let phase = $state('loading');
	let error = $state('');
	/** counts what was asked for: a slow earlier recording must not take the place of a later one */
	let asked = 0;

	const wanted = $derived(page.url.searchParams.get('stem'));
	/** the address without what does not matter here: a change opens the recording at the place in it */
	const target = $derived(['stem', 't', 'q'].map((k) => page.url.searchParams.get(k) ?? '').join('\n'));
	const recording = $derived(library.byStem.get(stem ?? wanted ?? '') ?? null);
	const job = $derived(recording ? library.jobOf.get(recording.name) : undefined);
	const running = $derived(!!job && ACTIVE.includes(job.status));
	const title = $derived(
		recording ? /* @wc-include */ `${recording.title} · Editor · Transcribe by Moliri` : /* @wc-include */ 'Editor · Transcribe by Moliri'
	);

	$effect(() => {
		target;
		library.again;
		untrack(() => (wanted ? show(wanted, placeOf(page.url)) : last()));
	});

	/** Without a recording in the address: the one opened last, else the newest with a transcript. */
	async function last() {
		if (!library.recordings) await library.look();
		const all = (library.recordings ?? []).filter((r) => r.summary && !r.image);
		const r =
			all.find((x) => x.stem === merken.get('stem')) ??
			all.filter((x) => !x.hidden).sort((a, b) => (b.summary?.done ?? 0) - (a.summary?.done ?? 0))[0];
		if (r) goto(recordingUrl(r), { replaceState: true });
		else phase = 'none';
	}

	/** Loads transcript and corrections, then shows them. What was open before is saved by then
	 * (beforeNavigate, or whoever loads it anew).
	 * @param {string} s @param {{ time: number | null, query: string } | null} place where the player stands then, and
	 * what is marked */
	async function show(s, place) {
		const mine = ++asked;
		const known = library.byStem.get(s);
		// what the library showed last may be older than the transcript, or than the file
		if (!known?.summary) await library.loadRecordings();
		if (mine !== asked) return;
		const r = library.byStem.get(s);
		if (r && (r.image || !r.summary)) {
			goto(place ? placeUrl(r, { hit: place.query, time: place.time ?? undefined }) : recordingUrl(r), { replaceState: true });
			return;
		}
		if (!r) {
			const why = /* @wc-include */ 'The list of recordings could not be loaded.';
			close(library.recordingsLoaded ? 'gone' : 'error', why);
			return;
		}
		const next = new Editor(transcribeStore(s, () => saved++));
		try {
			const data = await loadRecording(r);
			if (mine !== asked) return;
			next.load(data);
		} catch {
			const why = /* @wc-include */ `“${r.title}” could not be loaded.`;
			if (mine === asked) close('error', why);
			return;
		}
		ed?.media?.pause();
		stem = s;
		merken.set('stem', s);
		start = place;
		ed = next;
		stimmen = new Stimmen(next, s);
		phase = 'ready';
	}

	/** @param {'gone' | 'error'} why @param {string} text */
	function close(why, text) {
		stem = null;
		ed = null;
		phase = why;
		error = text;
	}

	// ---- transcribed again while it is open ----
	let ran = false;
	$effect(() => {
		if (running) ran = true;
		else if (ran) {
			ran = false;
			const j = job;
			untrack(() => {
				if (j?.status === 'done') {
					// not from under the hands of someone who is typing
					if (!ed?.editing) reload();
					else notice.say(/* @wc-include */ 'The new transcript is ready.', { stay: true, actions: [{ label: /* @wc-include */ 'Show it', run: reload }] });
				} else if (j?.status === 'error')
					notice.say(/* @wc-include */ `Transcribing again failed; this is the earlier transcript. ${meldung(j.errorMsg, j.error ?? '')}`, { error: true });
			});
		}
	});

	async function reload() {
		if (!ed || !stem) return;
		if (!(await ed.saveNow())) {
			notice.say(/* @wc-include */ 'The corrections could not be saved. The earlier transcript stays open.', { error: true });
			return;
		}
		await show(stem, ed.time ? { time: ed.time, query: '' } : null);
		notice.say(/* @wc-include */ 'This is the new transcript. Your corrections are kept.');
	}

	// Leaving the page or going to another recording waits until everything is saved; if that fails, the
	// editor stays open. On a reload or when the window closes the editor saves by itself (TranscriptEditor).
	beforeNavigate((nav) => {
		if (nav.willUnload || !ed) return;
		ed.media?.pause();
		if (!ed.busy && !ed.editing) return;
		nav.cancel();
		leave(ed, nav.to?.url ?? new URL('/', location.href), nav.type === 'popstate' ? nav.delta : 0);
	});

	/** @param {Editor} e @param {URL} url @param {number} steps in the browser's history (back, forward), 0 for a link */
	async function leave(e, url, steps) {
		if (!(await e.saveNow())) {
			notice.say(/* @wc-include */ 'The corrections could not be saved. The editor stays open.', { error: true });
			return;
		}
		if (steps) history.go(steps);
		else goto(url);
	}
</script>

<svelte:head><title>{title}</title></svelte:head>

{#snippet back()}<OpenedBack />{/snippet}
{#snippet head()}
	<OpenedHead {recording} again={async () => !ed || (await ed.saveNow())} />
{/snippet}

{#snippet speakerExtra(/** @type {number} */ k, /** @type {string} */ name)}
	{#if stimmen}<StimmeMerken {stimmen} {k} {name} />{/if}
{/snippet}
{#snippet speakerNote(/** @type {number} */ k)}
	{#if stimmen}<StimmeVorschlag {stimmen} {k} />{/if}
{/snippet}

{#snippet summary()}
	{#if recording}<Summary r={recording} changed={saved} before={async () => !ed || (await ed.saveNow())} />{/if}
{/snippet}

<div class="seite" data-bottom-bar>
	{#if ed && phase === 'ready'}
		{#if running && job}<JobState {job} slim />{/if}
		{#key ed}
			<TranscriptEditor {ed} {start} compact={false} title={head} lead={back} intro={summary} {speakerExtra} {speakerNote} />
		{/key}
	{:else}
		<header class="kopf">{@render back()}{@render head()}</header>
		<div class="leer" role="region" aria-label="Transcript">
			<div class="blatt">
				{#if phase === 'loading'}
					<p class="lade">Loading the transcript…</p>
				{:else if phase === 'none'}
					<h2>No transcript yet</h2>
					<p>
						As soon as a recording is transcribed, it is ready here to read and play. You add recordings in the
						<a href="/">library</a>.
					</p>
				{:else if phase === 'gone'}
					<h2>Recording not found</h2>
					<p>This recording is not (or no longer) in the library. <a href="/">Go to library</a></p>
				{:else}
					<h2>That did not work</h2>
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

	.kopf {
		display: flex;
		align-items: center;
		min-height: 3.75rem;
		gap: 0.5rem;
		padding: 0.5rem 1rem 0.5rem 0.75rem;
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
		border-radius: var(--r-sheet);
		padding: 1.75rem 2.25rem 2rem;
	}
	.blatt h2 {
		font-size: var(--t-section);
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
