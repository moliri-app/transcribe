<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- „Meine Wörter“ unter „Meine Stimme“: Namen und Fachbegriffe, die jede Transkription so schreibt, wie sie
     hier stehen, im Live-Text, beim Diktieren und vollständig. Als Pillen in einem Feld wie die Sprachenwahl; Eingabe oder Verlassen des Felds nimmt das
     getippte Wort auf, das Kreuz an der Pille nimmt es wieder heraus. Below it "heard as": what the
     text says again and again in place of one of these words, and the word it is to be. -->
<script>
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { live } from './stand.svelte.js';

	const id = 'meine-woerter';
	let text = $state('');
	/** @type {HTMLInputElement | undefined} */
	let feld = $state();

	function dazu() {
		if (text.trim()) live.wortDazu(text);
		text = '';
	}

	// ---- heard as ----
	let spelling = $state('');
	let word = $state('');
	/** @type {HTMLInputElement | undefined} */
	let spellingField = $state();
	/** every spelling with its word, in the order of the words */
	const heard = $derived(live.woerter.flatMap((w) => (live.heard[w] ?? []).map((s) => ({ s, w }))));
	function hear() {
		live.hear(spelling, word);
		spelling = word = '';
		spellingField?.focus();
	}

	/** @param {KeyboardEvent} e */
	function taste(e) {
		if (e.key === 'Enter') {
			e.preventDefault();
			dazu();
		}
	}
</script>

<div class="woerter">
	<label class="feldname" for={id}>My words</label>
	<!-- ein Klick ins Feld, auch neben die Pillen, geht in die Eingabe -->
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="rahmen" onclick={() => feld?.focus()}>
		{#each live.woerter as w (w)}
			<span class="wort">
				{w}
				<button
					type="button"
					class="weg"
					aria-label="Remove {w}"
					onpointerdown={(e) => e.preventDefault()}
					onclick={(e) => {
						e.stopPropagation();
						live.wortWeg(w);
					}}><IconMaterialSymbolsCloseRounded aria-hidden="true" /></button
				>
			</span>
		{/each}
		<input
			{id}
			bind:this={feld}
			bind:value={text}
			placeholder={/* @wc-include */ '+ Word'}
			maxlength="60"
			spellcheck="false"
			autocomplete="off"
			onkeydown={taste}
			onblur={dazu}
		/>
	</div>
	<span class="satz">
		Names and technical terms, such as “Moliri”: they are written like this in every new text, even when they sound a little different.
	</span>
</div>

<div class="woerter" role="group" aria-labelledby="h-heard">
	<h3 class="feldname" id="h-heard">Heard as</h3>
	<span class="satz">When one of your words keeps coming out wrong: what the text says, and the word it should be.</span>
	{#if heard.length}
		<ul>
			{#each heard as { s, w } (`${w}\n${s}`)}
				<li>
					<span class="spelling">{s}</span><IconMaterialSymbolsArrowForwardRounded aria-hidden="true" /><span class="sr">becomes</span><b>{w}</b>
					<button type="button" class="off" title="Remove" aria-label="Remove {s}" onclick={() => live.unhear(s, w)}><IconMaterialSymbolsCloseRounded aria-hidden="true" /></button>
				</li>
			{/each}
		</ul>
	{/if}
	<form
		onsubmit={(e) => {
			e.preventDefault();
			hear();
		}}
	>
		<label><span>The text says</span><input class="feld" bind:this={spellingField} bind:value={spelling} maxlength="60" placeholder={/* @wc-include */ 'e.g. Molly Riley'} spellcheck="false" autocomplete="off" /></label>
		<label><span>My word</span><input class="feld" bind:value={word} maxlength="60" placeholder={/* @wc-include */ 'e.g. Moliri'} list="own-words" spellcheck="false" autocomplete="off" /></label>
		<datalist id="own-words">{#each live.woerter as w (w)}<option value={w}></option>{/each}</datalist>
		<Button type="secondary" size="large" nativeType="submit" disabled={!spelling.trim() || !word.trim()}>Add</Button>
	</form>
</div>

<style>
	.woerter {
		display: grid;
		gap: 0.3rem;
	}
	/* wie die Sprachenwahl: ein Feld mit den Wörtern als Pillen */
	.rahmen {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.375rem;
		min-height: var(--hit);
		padding: 0.3rem 0.5rem;
		border: 1px solid hsl(var(--color-border-secondary));
		border-radius: var(--r-control);
		background-color: hsl(var(--color-bg-primary));
		cursor: text;
		transition: border-color 0.15s;
	}
	.rahmen:hover {
		border-color: hsl(var(--color-text-secondary));
	}
	.rahmen:focus-within {
		outline: 2px solid hsl(var(--color-border-focus));
		outline-offset: 2px;
	}
	.wort {
		display: inline-flex;
		align-items: center;
		gap: 0.125rem;
		height: 2rem;
		max-width: 100%;
		padding: 0 0.25rem 0 0.75rem;
		border-radius: var(--r-tag);
		background: hsl(var(--color-bg-inverse));
		color: hsl(var(--color-text-inverse));
		font-size: 0.9375rem;
		font-weight: 600;
		white-space: nowrap;
	}
	.weg {
		flex: none;
		display: grid;
		place-items: center;
		width: 1.5rem;
		height: 1.5rem;
		border: 0;
		border-radius: var(--r-tag);
		background: transparent;
		color: inherit;
		cursor: pointer;
	}
	.weg:hover {
		background: hsl(var(--color-text-inverse) / 0.2);
	}
	.weg :global(svg) {
		width: 1rem;
		height: 1rem;
		margin: 0;
	}
	.rahmen input {
		flex: 1 1 6rem;
		min-width: 6rem;
		height: 2rem;
		border: 0;
		outline: 0;
		background: transparent;
		color: hsl(var(--color-text-primary));
		font: inherit;
		font-size: 1rem;
		font-weight: 400;
	}
	.rahmen input::placeholder {
		color: hsl(var(--color-text-tertiary));
	}
	h3 {
		margin: 0;
		font-size: 1rem;
	}
	ul {
		list-style: none;
		margin: 0.25rem 0 0;
		padding: 0;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		min-height: var(--hit);
		border-bottom: 1px solid hsl(var(--color-border-primary));
		overflow-wrap: anywhere;
	}
	li > :global(svg) {
		flex: none;
		width: 1.125rem;
		height: 1.125rem;
		color: hsl(var(--color-text-secondary));
	}
	.spelling {
		color: hsl(var(--color-text-secondary));
	}
	.off {
		flex: none;
		display: grid;
		place-items: center;
		width: var(--hit);
		height: var(--hit);
		margin-left: auto;
		border-radius: var(--r-control);
		cursor: pointer;
	}
	.off:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.off :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}
	form {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: 0.75rem;
		margin-top: 0.375rem;
	}
	form label {
		flex: 1 1 10rem;
		display: grid;
		gap: 0.25rem;
	}
	form .feld {
		width: 100%;
		min-width: 0;
	}
	.satz {
		font-size: 0.9375rem;
		font-weight: 400;
		color: hsl(var(--color-text-secondary));
	}
</style>
