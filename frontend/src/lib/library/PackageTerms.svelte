<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Before OCRia nano is downloaded: who may use it, in plain words, with the whole license a link
     away. The download starts only once one confirms that one's use is allowed. -->
<script>
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Modal from '$lib/moliri/components/ui/Modal.svelte';
	import { groesse } from '$lib/api.js';

	/** @type {{ p: import('./packages.svelte.js').Package, onagree: () => void, onclose: () => void }} */
	let { p, onagree, onclose } = $props();

	let allowed = $state(false);
</script>

<Modal title="May you use OCRia nano?" size="medium" onClose={onclose}>
	<div class="terms">
		<p>OCRia nano is made by LlamaIndex. It is not open source: its license says who may use it, free of charge.</p>
		<h3>You may use it</h3>
		<ul>
			<li>for research, teaching and study that is not commercial, and to try out how well it reads,</li>
			<li>for yourself, privately,</li>
			<li>in an organization with at most $2 million in revenue last year and at most $2 million raised in funding, loans included.</li>
		</ul>
		<h3>You may not use it</h3>
		<ul>
			<li>in or for a product or service that competes with LlamaIndex, such as one that reads documents for others,</li>
			<li>for what the license rules out for everyone, such as anything against the law.</li>
		</ul>
		<p>
			This is a summary; the license itself is what counts:
			<a href="/api/packages/terms?id={p.id}" target="_blank" rel="noreferrer">read the whole license</a>
			(<a href={p.terms?.url} target="_blank" rel="noreferrer">at its publisher</a>).
		</p>
		<p>
			The download ({groesse(p.download)}) comes straight from LlamaIndex’s page at Hugging Face. Transcribe notes that you
			agreed, with the date and the version of the license, on this computer only.
		</p>
		<label>
			<input type="checkbox" bind:checked={allowed} />
			<span>I have checked this: the license allows my use.</span>
		</label>
	</div>
	{#snippet actions()}
		<Button type="secondary" size="large" onclick={onclose}>Cancel</Button>
		<Button type="primary" size="large" disabled={!allowed} onclick={onagree}>
			{#snippet iconLeft()}<IconMaterialSymbolsDownloadRounded />{/snippet}
			Agree and download
		</Button>
	{/snippet}
</Modal>

<style>
	.terms {
		display: grid;
		gap: 0.75rem;
	}
	p {
		margin: 0;
	}
	h3 {
		font-size: 1rem;
	}
	ul {
		margin: -0.5rem 0 0;
		padding-left: 1.25rem;
		list-style: disc;
	}
	li {
		padding: 0.125rem 0;
	}
	a {
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	label {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-height: var(--hit);
		font-weight: 600;
		cursor: pointer;
	}
	input {
		flex: none;
		width: 1.25rem;
		height: 1.25rem;
	}
</style>
