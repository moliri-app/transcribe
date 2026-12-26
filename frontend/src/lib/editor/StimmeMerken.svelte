<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- “Remember this voice” in the editor's speaker dialog, for a speaker with a name (the one typed
     there counts). Remembering is a decision of its own: it happens at once, not with “Apply”. -->
<script>
	/** @type {{ stimmen: import('./stimmen.svelte.js').Stimmen, k: number, name: string }} */
	let { stimmen, k, name } = $props();

	const suggestion = $derived(stimmen.suggestion(k));
	const named = $derived(!!name && (stimmen.named(k) || name !== stimmen.ed.spkName(k)));
	const voice = $derived(named ? stimmen.remembered(name) : null);
	const busy = $derived(stimmen.busy === k);
</script>

{#if suggestion && !named}
	<p class="hinweis">Sounds like <strong>{suggestion}</strong>.</p>
{/if}
<div class="merken">
	{#if voice?.here}
		<p class="da" aria-live="polite">
			<IconMaterialSymbolsCheckRounded aria-hidden="true" />
			<span>Voice remembered. New transcripts will suggest “{voice.name}”. <a href="/settings#stimmen">Manage voices</a></span>
		</p>
	{:else}
		<button type="button" disabled={!named || stimmen.busy !== null} aria-describedby="stimme-hinweis" onclick={() => stimmen.remember(k, name)}>
			<IconMaterialSymbolsRecordVoiceOverOutlineRounded aria-hidden="true" />
			{#if busy}Listening…{:else if voice}Learn the voice from this recording too{:else}Remember this voice{/if}
		</button>
		<p class="hinweis" id="stimme-hinweis">
			{#if !named}
				Enter a name first.
			{:else if voice}
				“{voice.name}” is already remembered.
			{:else}
				New transcripts will suggest “{name}”. The voice profile stays on this computer.
			{/if}
		</p>
		{#if stimmen.error?.k === k}<p class="fehler" role="alert">{stimmen.error.text}</p>{/if}
	{/if}
</div>

<style>
	.merken {
		display: grid;
		gap: 0.375rem;
		justify-items: start;
		padding-top: 0.75rem;
		border-top: 1px solid var(--rule);
	}
	button {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 44px;
		padding: 0 1rem 0 0.75rem;
		border: 1px solid var(--rule-2);
		border-radius: var(--r-control);
		background: var(--paper);
		color: var(--ink);
		font: inherit;
		font-weight: 600;
		text-align: left;
		cursor: pointer;
	}
	button:hover:not(:disabled) {
		background: var(--desk);
		border-color: var(--ink-3);
	}
	button:disabled {
		opacity: 0.4;
		cursor: default;
	}
	.merken :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
		margin: 0;
		flex: none;
	}
	p {
		margin: 0;
		line-height: 1.45;
		overflow-wrap: anywhere;
	}
	.hinweis {
		font-size: 1rem;
		color: var(--ink-2);
	}
	.da {
		display: flex;
		gap: 0.5rem;
		align-items: flex-start;
	}
	.da a {
		color: inherit;
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.15em;
	}
	.fehler {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
</style>
