<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Live recordings, one at a time: /live?aufnahme=<id> is one recording, by hand, dictated or sent by a
     program, whether it runs (the text appears as people speak, the bar at the bottom ends it) or has
     ended; once its full transcript is there, the editor takes over. Without an id it is the recording
     that runs, and if none does, the page to set up a new one: what is recorded, the languages, the own
     words. The list of them all is the section "Live" of the library. The server says over
     /api/live/events what happens (internal/live). -->
<script>
	import { onMount } from 'svelte';
	import { afterNavigate, goto, replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { getJSON } from '$lib/api.js';
	import OpenedBack from '$lib/library/OpenedBack.svelte';
	import { recorder } from '$lib/library/recorder.svelte.js';
	import { ACTIVE, library, recordingUrl } from '$lib/library/store.svelte.js';
	import Aufnahme from '$lib/live/Aufnahme.svelte';
	import AufnahmeWahl from '$lib/live/AufnahmeWahl.svelte';
	import Aufnahmeleiste from '$lib/live/Aufnahmeleiste.svelte';
	import StimmeWahl from '$lib/live/StimmeWahl.svelte';
	import { anfrage, live } from '$lib/live/stand.svelte.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';

	/** @typedef {import('$lib/live/stand.svelte.js').Notiz} Notiz */

	/** the recording in the address; replaceState below does not change page.url */
	let id = $state(page.url.searchParams.get('aufnahme') ?? '');
	// replaceState works only once the router is ready; before, it would stop the page from mounting
	let ready = $state(false);
	afterNavigate(() => {
		ready = true;
		id = page.url.searchParams.get('aufnahme') ?? '';
	});

	/** one older than the newest that live follows, read on its own @type {Notiz | null} */
	let older = $state.raw(null);
	let gone = $state(false);
	const n = $derived((id && (live.notizen?.find((x) => x.id === id) ?? (older?.id === id ? older : null))) || null);
	const r = $derived(n ? (library.recordings?.find((x) => x.live?.id === n.id) ?? null) : null);
	/** made by hand, it runs: the bar at the bottom belongs to it */
	const mine = $derived(!!n && !n.ended && n.id === live.current?.id);

	$effect(() => {
		gone = false;
		if (!id || !live.notizen || n) return;
		const wanted = id;
		getJSON(`/api/live/recording?id=${encodeURIComponent(wanted)}`)
			.then((x) => (older = x))
			.catch(() => wanted === id && (gone = true));
	});

	// without an id: the recording that runs or begins. It stands in the address, so that loading the page
	// anew shows the same one; what else is there (such as "?neu") stays.
	$effect(() => {
		if (!ready || id || !live.current) return;
		id = live.current.id;
		const others = location.search.slice(1).split('&').filter((p) => p && !/^aufnahme(=|$)/.test(p));
		replaceState(`${location.pathname}?${[...others, `aufnahme=${encodeURIComponent(id)}`].join('&')}`, {});
	});

	// the transcript is there: the editor shows it. Not while the name is still being asked for, nor
	// before the job is known to be over: the editor would take its end for a new transcript.
	const working = $derived(!!r && ACTIVE.includes(library.jobOf.get(r.name)?.status ?? ''));
	$effect(() => {
		if (r?.summary && n?.ended && !working && !recorder.naming && recorder.ending !== n.id) goto(recordingUrl(r), { replaceState: true });
	});
	// what programs had read or asked is a log in the settings
	$effect(() => {
		if (n && anfrage(n)) goto('/settings#anfragen', { replaceState: true });
	});

	onMount(() => {
		// „Programme verbinden“ war hier eine eigene Ansicht; alte Verweise führen in die Einstellungen
		if (page.url.searchParams.has('verbinden')) location.replace('/settings#programme');
		library.look();
		return live.verbinden();
	});
</script>

<svelte:head><title>{r?.title ?? /* @wc-include */ 'Live'} · Transcribe by Moliri</title></svelte:head>

<main class="live" class:opened={!!n}>
	{#if !live.verbunden}
		<p class="getrennt" role="alert">
			<IconMaterialSymbolsErrorOutlineRounded aria-hidden="true" />No connection to the app. Is it still running?
		</p>
	{/if}

	{#if n && !anfrage(n)}
		<Aufnahme {n} {r} />
		{#if mine}<div class="unten" data-bottom-bar><Aufnahmeleiste /></div>{/if}
	{:else if gone}
		<header><OpenedBack /></header>
		<section class="sheet" aria-labelledby="h-gone">
			<h1 id="h-gone">Recording not found</h1>
			<p>This recording is not (or no longer) in the library. <a href="/?in=live">Go to the live recordings</a></p>
		</section>
	{:else if !id && live.notizen}
		<header><OpenedBack /><h1>New recording</h1></header>
		<section class="sheet" aria-label="Set up recording">
			<p>
				The text appears while people speak, through the microphone and, if you like, with the sound your computer
				plays, such as the others in an online meeting.
			</p>
			<div class="start">
				<Button type="primary" size="large" loading={live.startet} onclick={() => recorder.start()}>
					{#snippet iconLeft()}<IconMaterialSymbolsMicRounded />{/snippet}
					{live.startet ? /* @wc-include */ 'Starting…' : /* @wc-include */ 'Start recording'}
				</Button>
				{#if live.meldung}<p role="status">{live.meldung}</p>{/if}
			</div>
			<AufnahmeWahl />
			<h2>My voice</h2>
			<StimmeWahl />
			<p><a href="/settings#diktieren">Dictate into any app</a></p>
		</section>
	{/if}
</main>

<style>
	.live {
		min-height: calc(100dvh - var(--frame-top));
		background: hsl(var(--color-bg-secondary));
	}
	/* an opened recording fills the height like the editor: its text scrolls, head and bar stay */
	.opened {
		height: calc(100dvh - var(--frame-top));
		display: flex;
		flex-direction: column;
	}
	.opened > :global(.aufnahme) {
		flex: 1;
	}
	.getrennt {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.625rem 1.5rem;
		background: hsl(var(--color-red-10));
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
	.getrennt :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}

	/* as on the page of a file without a transcript */
	header {
		display: flex;
		align-items: center;
		min-height: 4.5rem;
		gap: 0.5rem;
		padding: 0.5rem 1rem 0.5rem 0.75rem;
		background: hsl(var(--color-bg-primary));
		border-bottom: 1px solid hsl(var(--color-neutral-10));
	}
	h1 {
		font-size: var(--t-section);
		letter-spacing: -0.01em;
	}
	h2 {
		margin-top: 0.5rem;
		font-size: var(--t-section);
	}
	.sheet {
		display: grid;
		gap: 1.25rem;
		max-width: 48rem;
		margin: 1.5rem auto;
		padding: 1.75rem 2.25rem 2rem;
		border-radius: var(--r-sheet);
		background: hsl(var(--color-bg-primary));
	}
	.sheet p {
		color: hsl(var(--color-text-secondary));
		text-wrap: pretty;
	}
	.sheet a {
		font-weight: 600;
		color: hsl(var(--color-text-primary));
		text-decoration: underline;
		text-underline-offset: 0.15em;
	}
	.start {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.25rem;
	}
	@media (max-width: 720px) {
		.sheet {
			margin: 0.75rem;
			padding: 1.25rem;
		}
	}
</style>
