<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Transcribing a recording once more, with other speakers or languages: the options, starting with the
     defaults of the settings. Corrections made by hand are kept. before saves what is open first; if
     that fails, nothing is queued. open(recording) opens. -->
<script>
	import AuftragsOptionen from '$lib/AuftragsOptionen.svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { einreihen, vorgaben } from '$lib/api.js';
	import { library } from './store.svelte.js';

	/** @type {{ before: () => Promise<boolean> }} */
	let { before } = $props();

	/** @type {HTMLDialogElement} */
	let dlg;
	/** @type {import('./store.svelte.js').Recording | null} */
	let r = $state.raw(null);
	/** @type {import('$lib/api.js').Optionen} */
	let options = $state({ speakers: '', language: 'auto' });
	let recognition = $state('local');
	let starting = $state(false);
	let error = $state('');

	/** @param {import('./store.svelte.js').Recording} recording */
	export async function open(recording) {
		r = recording;
		error = '';
		dlg.showModal();
		try {
			const { dropMode: _, erkennung, ...o } = await vorgaben();
			options = o;
			recognition = erkennung;
		} catch (e) {
			error = /** @type {Error} */ (e).message;
		}
	}

	async function start() {
		if (!r) return;
		starting = true;
		error = '';
		try {
			if (!(await before())) error = /* @wc-include */ 'The corrections could not be saved. The recording is not transcribed again.';
			else {
				await einreihen([r.name], options);
				await library.loadJobs();
				dlg.close();
			}
		} catch (e) {
			error = /** @type {Error} */ (e).message;
		} finally {
			starting = false;
		}
	}
</script>

<dialog bind:this={dlg} aria-labelledby="h-again" onclose={() => (r = null)}>
	{#if r}
		<h2 id="h-again">Transcribe “{r.title}” again</h2>
		<p>For example with another number of speakers or other languages. Your corrections are kept.</p>
		<AuftragsOptionen bind:optionen={options} erkennung={recognition} />
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<div class="foot">
			<Button type="secondary" size="large" onclick={() => dlg.close()}>Cancel</Button>
			<Button type="primary" size="large" loading={starting} onclick={start}>Transcribe again</Button>
		</div>
	{/if}
</dialog>

<style>
	dialog {
		width: min(38rem, calc(100vw - 2rem));
		margin: auto;
		padding: 1.5rem 1.75rem;
		border: 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
		/* the suggestions of the language field may stand over the edge */
		overflow: visible;
	}
	dialog[open] {
		display: grid;
		gap: 1rem;
	}
	dialog::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	h2 {
		font-size: 1.375rem;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	p {
		color: hsl(var(--color-text-secondary));
	}
	.error {
		color: hsl(var(--color-text-error));
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.75rem;
		margin-top: 0.5rem;
	}
</style>
