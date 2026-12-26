<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Why a transcription failed: in plain words, the download of a package that is missing for it, and
     what the program said for those who look for it. -->
<script>
	import PackageOffer from './PackageOffer.svelte';
	import { reason } from './store.svelte.js';

	/** @type {{ job: import('./store.svelte.js').Job }} */
	let { job } = $props();
	const said = $derived([...new Set([...(job.log ?? []), job.error ?? ''])].filter(Boolean).join('\n'));
</script>

<p>{reason(job)}</p>
<PackageOffer msg={job.errorMsg} />
{#if said}
	<details>
		<summary>Technical details</summary>
		<pre>{said}</pre>
	</details>
{/if}

<style>
	p {
		color: hsl(var(--color-text-error));
	}
	summary {
		display: inline-flex;
		align-items: center;
		min-height: var(--hit);
		color: hsl(var(--color-text-secondary));
		text-decoration: underline;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}
	pre {
		max-height: 12rem;
		overflow: auto;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
	}
</style>
