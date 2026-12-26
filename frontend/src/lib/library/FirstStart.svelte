<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The first start, in place of the library: what is downloaded and how large it is, the graphics
     card if there is one it can use, and one button. Nothing is downloaded before it is pressed.
     After it the library stands here; files added meanwhile wait until the download is done
     (internal/server/packages.go). -->
<script>
	import { onMount } from 'svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { getJSON, groesse } from '$lib/api.js';
	import { paketName } from '$lib/meldungen.js';
	import { packages } from './packages.svelte.js';

	/** the card the app can set up by itself; undefined: still looking; null: none
	 * @type {{ name: string, ready: boolean, fetch?: number } | null | undefined} */
	let card = $state();
	let speech = $state(true);
	let images = $state(true);
	let gpu = $state(true);
	let starts = $state(false);
	let wrong = $state('');

	onMount(async () => {
		try {
			const g = await getJSON('/api/gpu');
			card = g.offer ? g.gpu : null;
			packages.load(); // the download of its parts is known only now
		} catch {
			card = null;
		}
	});

	const withCard = $derived(gpu && !!card);
	const chosen = $derived([
		...(speech ? ['speech'] : []),
		...(images ? ['images'] : []),
		...(withCard ? ['gpu'] : [])
	]);
	const size = (/** @type {string} */ id) => packages.get(id)?.download ?? 0;
	const total = $derived(chosen.reduce((n, id) => n + size(id), 0));

	async function begin() {
		starts = true;
		wrong = '';
		try {
			await packages.begin(
				chosen.filter((id) => id !== 'gpu'),
				withCard
			);
		} catch (e) {
			wrong = /** @type {Error} */ (e).message;
		}
		starts = false;
	}
</script>

{#snippet row(/** @type {string} */ id, /** @type {string} */ what, /** @type {() => boolean} */ get, /** @type {(v: boolean) => void} */ set)}
	<li>
		<label>
			<input type="checkbox" bind:checked={get, set} />
			<span class="what"><strong>{paketName(id)}</strong><span>{what}</span></span>
			<span class="size">{groesse(size(id))}</span>
		</label>
	</li>
{/snippet}

<svelte:head><title>Transcribe by Moliri</title></svelte:head>

<main>
	<header>
		<h1>Welcome to Transcribe</h1>
		<p>
			Transcribe turns speech and images into text, on this computer. For that it downloads its models once; after that it also
			works without the internet.
		</p>
	</header>

	<section aria-labelledby="h-download">
		<h2 id="h-download">What should Transcribe download?</h2>
		<ul>
			{@render row(
				'speech',
				packages.get('speech')?.unneeded
					? /* @wc-include */ 'A service recognizes your recordings. This is only what plays and exports them.'
					: /* @wc-include */ 'For recordings, live transcription and dictation',
				() => speech,
				(v) => (speech = v)
			)}
			{@render row(
				'images',
				/* @wc-include */ 'For photos and scans, such as index cards and letters',
				() => images,
				(v) => (images = v)
			)}
			{#if card}
				{@render row(
					'gpu',
					/* @wc-include */ `Makes recognition faster on your ${card.name}`,
					() => gpu,
					(v) => (gpu = v)
				)}
			{:else if card === undefined}
				<li class="looking" role="status">Looking for a graphics card…</li>
			{/if}
		</ul>

		<div class="go">
			<Button type="primary" size="large" loading={starts} disabled={card === undefined} onclick={begin}>
				{#if chosen.length}Download {groesse(total)}{:else}Continue without a download{/if}
			</Button>
			{#if withCard && card && !card.ready}
				<p>
					By downloading, you accept NVIDIA’s license terms for the
					<a href="https://docs.nvidia.com/cuda/eula/" target="_blank" rel="noreferrer">CUDA Toolkit</a> and for
					<a href="https://docs.nvidia.com/deeplearning/cudnn/latest/reference/eula.html" target="_blank" rel="noreferrer">cuDNN</a>.
				</p>
			{/if}
		</div>
		{#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
		<p class="hint">
			You can add recordings while it downloads; they are transcribed as soon as it is done. Everything can be downloaded or
			removed later in the <a href="/settings#modelle">settings</a>.
			{#if packages.free >= 0}{groesse(packages.free)} are free on this disk.{/if}
		</p>
	</section>
</main>

<style>
	main {
		max-width: 48rem;
		margin: 0 auto;
		padding: clamp(1.5rem, 8vh, 5rem) 1.5rem 4rem;
		display: grid;
		gap: 1.75rem;
	}
	h1 {
		font-size: 2rem;
		letter-spacing: -0.01em;
		margin-bottom: 0.5rem;
	}
	h2 {
		font-size: 1.25rem;
	}
	p {
		margin: 0;
		max-width: 62ch;
	}
	header p,
	.hint,
	.go p {
		color: hsl(var(--color-text-secondary));
	}
	section {
		display: grid;
		gap: 1.25rem;
		padding: 1.5rem 1.75rem 1.75rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		box-shadow: 0 1px 2px hsl(var(--color-shadow)), 0 12px 32px -20px hsl(var(--color-neutral-100) / 0.25);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		border-top: 1px solid hsl(var(--color-border-primary));
	}
	li:first-child {
		border-top: 0;
	}
	label {
		display: flex;
		align-items: center;
		gap: 1rem;
		min-height: 4.5rem;
		padding: 0.5rem 0;
		cursor: pointer;
	}
	.what {
		flex: 1;
		min-width: 0;
		display: grid;
		line-height: 1.4;
	}
	.what strong {
		font-weight: 600;
	}
	.what span,
	.looking {
		color: hsl(var(--color-text-secondary));
	}
	.looking {
		display: flex;
		align-items: center;
		min-height: 4.5rem;
	}
	.size {
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.go {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.25rem;
	}
	.go p {
		flex: 1 1 18rem;
	}
	a {
		color: hsl(var(--color-text-primary));
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	.wrong {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
	@media (max-width: 640px) {
		main {
			padding: 1.25rem 0.75rem 3rem;
		}
		section {
			padding: 1.25rem 1rem;
		}
	}
</style>
