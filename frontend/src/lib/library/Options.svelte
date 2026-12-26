<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- How files are transcribed and images read: "Change options" in the notice after files were added
     and in the menu of a row that waits or runs; before anything starts, for those who want to be
     asked first (settings). On every page, since files can be dropped on every page (intake.svelte.js). -->
<script>
	import AuftragsOptionen from '$lib/AuftragsOptionen.svelte';
	import Leseoptionen from '$lib/Leseoptionen.svelte';
	import { post } from '$lib/api.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Modal from '$lib/moliri/components/ui/Modal.svelte';
	import plural from '$lib/i18n/plural.js';
	import { intake } from './intake.svelte.js';
	import { library } from './store.svelte.js';

	const a = $derived(intake.asking);
	/** "from now on, start right away" */
	let atOnce = $state(false);

	function apply() {
		if (atOnce) post('/api/prefs', { dropMode: 'auto' }).catch(() => {});
		atOnce = false;
		intake.apply();
	}

	/** @param {string} name */
	const titleOf = (name) => library.byName.get(name)?.title ?? name;
</script>

{#if a}
	<Modal
		title={a.first ? plural(a.names.length, ['Transcribe # file', 'Transcribe # files']) : /* @wc-include */ 'Change options'}
		size="medium"
		onClose={() => intake.later()}
	>
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class="ask"
			onkeydown={(e) => {
				if (e.key === 'Enter' && e.target instanceof HTMLInputElement && e.target.type !== 'checkbox') apply();
			}}
		>
			<ul>
				{#each a.names.slice(0, 8) as n (n)}<li>{titleOf(n)}</li>{/each}
				{#if a.names.length > 8}<li>… and {a.names.length - 8} more</li>{/if}
			</ul>
			{#if a.options}<AuftragsOptionen bind:optionen={a.options} erkennung={a.engines} />{/if}
			{#if a.reading}
				{#if a.options}<h3>Images</h3>{/if}
				<Leseoptionen bind:lesen={a.reading} />
			{/if}
			{#if a.first}
				<label class="once">
					<input type="checkbox" bind:checked={atOnce} />
					From now on, start right away without asking
				</label>
			{:else}
				<p class="hint">What is already running starts again from the beginning. Corrections made by hand are kept.</p>
			{/if}
		</div>
		{#snippet actions()}
			<Button type="secondary" size="large" onclick={() => intake.later()}>{a.first ? /* @wc-include */ 'Later' : /* @wc-include */ 'Cancel'}</Button>
			<Button type="primary" size="large" onclick={apply}>
				{!a.first ? /* @wc-include */ 'Start again' : a.options ? /* @wc-include */ 'Transcribe' : /* @wc-include */ 'Read text'}
			</Button>
		{/snippet}
	</Modal>
{/if}

<style>
	.ask {
		display: grid;
		gap: 1rem;
	}
	ul {
		margin: 0;
		padding: 0.6rem 0.9rem;
		max-height: 7rem;
		overflow: auto;
		list-style: none;
		border-radius: var(--r-control);
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		overflow-wrap: anywhere;
	}
	h3 {
		font-size: 1rem;
	}
	.hint {
		color: hsl(var(--color-text-secondary));
	}
	.once {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-height: var(--hit);
	}
	.once input {
		width: 1.25rem;
		height: 1.25rem;
	}
</style>
