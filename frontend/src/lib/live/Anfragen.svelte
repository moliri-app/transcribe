<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- What programs had read, asked the language model or searched for by meaning (internal/live:
     calls.go), newest first: the log under "Saved requests" in the settings. A row opens the request
     with its response and times (Anfrage.svelte). Speech that programs send is a recording and stands in
     the library, under Live. -->
<script>
	import plural from '../../locales/plural.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Anfrage from './Anfrage.svelte';
	import { anfrage, DIENSTE, fehler, live, tag, uhrzeit, wer, worum, zwischenstand } from './stand.svelte.js';

	/** @typedef {import('./stand.svelte.js').Notiz} Notiz */

	const FIRST = 8;
	let all = $state(false);
	const calls = $derived((live.notizen ?? []).filter(anfrage).toSorted((a, b) => b.started.localeCompare(a.started)));
	const shown = $derived(all ? calls : calls.slice(0, FIRST));

	let id = $state('');
	/** it stays while it runs on, and goes when it is deleted */
	const n = $derived(calls.find((x) => x.id === id) ?? null);
	/** @type {HTMLDialogElement} */
	let dialog;
	$effect(() => {
		if (n && !dialog.open) dialog.showModal();
		else if (!n) dialog.close();
	});

	/** @param {Notiz} x */
	const about = (x) => worum(x) || fehler(x) || (x.ended ? /* @wc-include */ 'Empty response' : zwischenstand(x) || /* @wc-include */ 'Running…');
</script>

{#if calls.length}
	<ul>
		{#each shown as x (x.id)}
			<li>
				<button type="button" aria-haspopup="dialog" onclick={() => (id = x.id)}>
					{#if x.kind === 'ocr'}<IconMaterialSymbolsDocumentScannerOutlineRounded aria-hidden="true" />{:else if x.kind === 'filter'}<IconMaterialSymbolsAutoAwesomeOutlineRounded
							aria-hidden="true"
						/>{:else}<IconMaterialSymbolsManageSearchRounded aria-hidden="true" />{/if}
					<span class="text">
						<span class="what"><b>{wer(x)}</b> · {DIENSTE[/** @type {import('./stand.svelte.js').Dienst} */ (x.kind)]}</span>
						<span class="about" class:failed={!!x.error}>{about(x)}</span>
					</span>
					<span class="when">{tag(x.started, live.jetzt)}, {uhrzeit(x.started)}</span>
				</button>
			</li>
		{/each}
	</ul>
	{#if calls.length > shown.length}
		<Button type="tertiary" size="large" onclick={() => (all = true)}>{plural(calls.length, ['Show # request', 'Show all # requests'])}</Button>
	{/if}
{:else if live.notizen}
	<p>No app has had an image read or asked the language model yet.</p>
{/if}

<dialog bind:this={dialog} aria-label="Request" onclose={() => (id = '')}>
	{#if n}<Anfrage {n} onclose={() => (id = '')} />{/if}
</dialog>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		border-bottom: 1px solid hsl(var(--color-border-primary));
	}
	li button {
		display: flex;
		align-items: center;
		gap: 0.875rem;
		width: 100%;
		min-height: 3.5rem;
		padding: 0.375rem 0.5rem;
		border-radius: 0.5rem;
		text-align: left;
		cursor: pointer;
	}
	li button:hover {
		background: hsl(var(--color-bg-secondary));
	}
	li button :global(svg) {
		flex: none;
		width: 1.375rem;
		height: 1.375rem;
		color: hsl(var(--color-text-secondary));
	}
	.text {
		flex: 1;
		min-width: 0;
		display: grid;
	}
	.text span {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.about,
	.when,
	p {
		color: hsl(var(--color-text-secondary));
	}
	.about.failed {
		color: hsl(var(--color-text-error));
	}
	.when {
		flex: none;
		font-variant-numeric: tabular-nums;
	}
	dialog {
		width: min(56rem, calc(100vw - 2rem));
		max-height: calc(100dvh - 2rem);
		margin: auto;
		padding: 0;
		border: 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
		overflow: hidden;
	}
	dialog[open] {
		display: grid;
	}
	dialog::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	@media (max-width: 640px) {
		.when {
			display: none;
		}
	}
</style>
