<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Whom a speaker sounds like, by the remembered voices: below the speaker in the editor's side
     column. A person decides; the name is never set on its own. -->
<script>
	/** @type {{ stimmen: import('./stimmen.svelte.js').Stimmen, k: number }} */
	let { stimmen, k } = $props();

	const name = $derived(stimmen.suggestion(k));
</script>

{#if name}
	<div class="vorschlag" role="group" aria-label="Suggested name">
		<p>Sounds like <strong>{name}</strong></p>
		<div class="tun">
			<button type="button" onclick={() => stimmen.name(k, name)}>Use this name</button>
			<button type="button" class="leise" onclick={() => stimmen.decline(k)}>Someone else</button>
		</div>
	</div>
{/if}

<style>
	.vorschlag {
		display: grid;
		gap: 0.5rem;
		margin-bottom: 0.625rem;
		padding: 0.625rem 0.75rem 0.75rem;
		border-radius: var(--r-sheet);
		background: var(--desk);
	}
	p {
		margin: 0;
		font-size: 1rem;
		color: var(--ink);
		overflow-wrap: anywhere;
	}
	.tun {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	button {
		min-height: 44px;
		padding: 0 1rem;
		border: 1px solid var(--rule-2);
		border-radius: var(--r-control);
		background: var(--paper);
		color: var(--ink);
		font: inherit;
		font-weight: 600;
		cursor: pointer;
	}
	button:hover {
		border-color: var(--ink-3);
	}
	.leise {
		background: transparent;
	}
</style>
