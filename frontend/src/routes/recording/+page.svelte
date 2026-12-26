<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- A recording without a transcript (/recording?stem=…): listen to it, and the one thing to do next.
     While it is transcribed the progress stands here, a failure says why; once the transcript is there,
     the editor takes over. An image or a recording with a transcript goes to its own page at once. -->
<script>
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import AuftragsOptionen from '$lib/AuftragsOptionen.svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Abspielen from '$lib/live/Abspielen.svelte';
	import JobState from '$lib/library/JobState.svelte';
	import OpenedBack from '$lib/library/OpenedBack.svelte';
	import OpenedHead from '$lib/library/OpenedHead.svelte';
	import PackageOffer from '$lib/library/PackageOffer.svelte';
	import { ACTIVE, library, recordingUrl } from '$lib/library/store.svelte.js';
	import { einreihen, vorgaben } from '$lib/api.js';
	import { meldung } from '$lib/meldungen.js';

	const stem = $derived(page.url.searchParams.get('stem') ?? '');
	const r = $derived(library.byStem.get(stem) ?? null);
	const job = $derived(r ? library.jobOf.get(r.name) : undefined);
	const running = $derived(!!job && ACTIVE.includes(job.status));

	// why it failed, in words of the interface; what only a program says goes under "Technical details"
	const reason = $derived(job?.errorMsg ? meldung(job.errorMsg, '') : '');
	const technical = $derived([...(reason || !job?.error ? [] : [job.error]), ...(job?.log ?? [])].join('\n'));

	/** @type {import('$lib/api.js').Optionen} */
	let options = $state({ speakers: '', language: 'auto' });
	let recognition = $state('local');
	let starting = $state(false);
	let error = $state('');

	onMount(() => {
		library.look();
		vorgaben()
			.then(({ dropMode: _, erkennung, ...o }) => {
				options = o;
				recognition = erkennung;
			})
			.catch(() => {});
	});

	$effect(() => {
		if (r && (r.image || r.summary)) goto(recordingUrl(r), { replaceState: true });
	});

	async function start() {
		if (!r) return;
		starting = true;
		error = '';
		try {
			await einreihen([r.name], options);
			await library.loadJobs();
		} catch (e) {
			error = /** @type {Error} */ (e).message;
		} finally {
			starting = false;
		}
	}
</script>

<svelte:head><title>{r ? `${r.title} · Transcribe by Moliri` : 'Transcribe by Moliri'}</title></svelte:head>

<main>
	<header><OpenedBack /><OpenedHead recording={r} /></header>
	{#if r}
		<section class="sheet" aria-label="Recording">
			<Abspielen datei={r.name} titel={r.title} quiet={job?.status === 'error'} />
			{#if running && job}
				<JobState {job} />
			{:else}
				{#if job?.status === 'error'}
					{#if reason}<p class="failed" role="alert">This recording could not be transcribed: {reason}</p>
					{:else}<p class="failed" role="alert">This recording could not be transcribed. The file may be damaged or hold no sound.</p>{/if}
					<PackageOffer msg={job.errorMsg} />
					{#if technical}
						<details>
							<summary>Technical details</summary>
							<pre>{technical}</pre>
						</details>
					{/if}
				{:else}
					<p>There is no transcript yet. “Transcribe” writes down what is said and who says it.</p>
				{/if}
				<AuftragsOptionen bind:optionen={options} erkennung={recognition} />
				{#if error}<p class="failed" role="alert">{error}</p>{/if}
				<Button type="primary" size="large" loading={starting} onclick={start}>
					{#snippet iconLeft()}<IconMaterialSymbolsGraphicEqRounded />{/snippet}
					{job?.status === 'error' ? /* @wc-include */ 'Try again' : /* @wc-include */ 'Transcribe'}
				</Button>
			{/if}
		</section>
	{:else if library.recordingsLoaded}
		<section class="sheet" aria-labelledby="h-gone">
			<h2 id="h-gone">Recording not found</h2>
			<p>This recording is not (or no longer) in the library. <a href="/">Go to library</a></p>
		</section>
	{/if}
</main>

<style>
	main {
		min-height: calc(100dvh - var(--frame-top));
		background: hsl(var(--color-bg-secondary));
	}
	header {
		display: flex;
		align-items: center;
		min-height: 4.5rem;
		gap: 0.5rem;
		padding: 0.5rem 1rem 0.5rem 0.75rem;
		background: hsl(var(--color-bg-primary));
		border-bottom: 1px solid hsl(var(--color-neutral-10));
	}
	.sheet {
		display: grid;
		gap: 1.25rem;
		justify-items: start;
		max-width: 48rem;
		margin: 1.5rem auto;
		padding: 1.75rem 2.25rem 2rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
	}
	.sheet > :global(.spieler),
	.sheet > :global(.job),
	.sheet > :global(.optionen) {
		width: 100%;
	}
	p {
		font-size: 1.125rem;
		color: hsl(var(--color-text-secondary));
	}
	.failed {
		color: hsl(var(--color-text-error));
	}
	.sheet a {
		font-weight: 600;
		color: hsl(var(--color-text-primary));
		text-underline-offset: 0.15em;
	}
	summary {
		min-height: var(--hit);
	}
	pre {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		font-family: var(--font-mono);
		font-size: 1rem;
	}
	@media (max-width: 720px) {
		.sheet {
			margin: 0.75rem;
			padding: 1.25rem;
		}
	}
</style>
