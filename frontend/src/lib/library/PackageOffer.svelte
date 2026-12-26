<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Beside the message that a package is missing (msg: package.missing.…): the button that downloads
     it, then how far it is. Shows nothing for any other message. -->
<script>
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { groesse } from '$lib/api.js';
	import { fehlendesPaket, paketName } from '$lib/meldungen.js';
	import { notice } from './notice.svelte.js';
	import { packages, underWay } from './packages.svelte.js';

	/** @type {{ msg?: import('$lib/meldungen.js').Meldung | null }} */
	let { msg } = $props();

	const id = $derived(fehlendesPaket(msg));
	const p = $derived(id ? packages.get(id) : undefined);
	let asked = $state(false);

	async function download() {
		asked = true;
		try {
			await packages.download(id);
		} catch (e) {
			notice.fail(e);
		}
		asked = false;
	}
</script>

{#if p}
	<div class="offer">
		{#if underWay(p)}
			<p role="status">
				{#if p.state === 'waiting'}
					{paketName(id)}: waiting for the download before it
				{:else}
					Downloading {paketName(id)}: {groesse(p.done ?? 0)} of {groesse(p.total ?? 0)}
				{/if}
			</p>
		{:else if p.state === 'ready'}
			<p role="status">“{paketName(id)}” is here now. You can try again.</p>
		{:else if p.terms}
			<p><a href="/settings#paket-{id}">Download {paketName(id)} in the settings</a></p>
		{:else}
			<Button type="secondary" size="large" loading={asked} onclick={download}>
				{#snippet iconLeft()}<IconMaterialSymbolsDownloadRounded />{/snippet}
				Download {paketName(id)} ({groesse(p.download)})
			</Button>
		{/if}
	</div>
{/if}

<style>
	.offer {
		margin-top: 0.5rem;
	}
	a {
		display: inline-flex;
		align-items: center;
		min-height: var(--hit);
		color: hsl(var(--color-text-primary));
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	p {
		margin: 0;
		color: hsl(var(--color-text-secondary));
		font-variant-numeric: tabular-nums;
	}
</style>
