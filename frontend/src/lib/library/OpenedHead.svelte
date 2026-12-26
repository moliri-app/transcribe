<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The head of an opened recording, the same in the editor, on the page of a file without a transcript
     and on the page of an image (beside it OpenedBack.svelte, the way back to the list): its name, when it was made
     and how long it is, its tags, and under "…" what can be done with it (Actions.svelte). again: offers to
     transcribe again, after the page has saved what is open (it returns false if that failed). -->
<script>
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import { dauer } from '$lib/api.js';
	import Actions from './Actions.svelte';
	import { madeAt, sectionUrl } from './store.svelte.js';
	import TranscribeAgain from './TranscribeAgain.svelte';

	/** @typedef {import('./store.svelte.js').Recording} Recording */

	/** @type {{ recording: Recording | null, again?: () => Promise<boolean> }} */
	let { recording: r, again } = $props();

	/** @type {Actions} */
	let actions;
	/** @type {TranscribeAgain | undefined} */
	let repeat = $state();
	let menuOpen = $state(false);

	const made = $derived(r ? new Date(madeAt(r) * 1000) : null);
	const length = $derived(r?.media?.duration || (!r?.image && r?.summary?.duration) || r?.live?.duration || 0);
</script>

<div class="head">
	{#if r}
		{@const x = r}
		<h1 title={x.title === x.file || !x.file ? undefined : x.file}>{x.title}</h1>
		<p class="facts">
			{#if made}
				<time datetime={made.toISOString()} title={made.toLocaleString(getLocale(), { dateStyle: 'full', timeStyle: 'short' })}
					>{made.toLocaleDateString(getLocale(), { day: 'numeric', month: 'long', year: 'numeric' })}</time
				>{/if}{#if length && !x.summary}<span class="length">{dauer(length)}</span>{/if}
		</p>
		{#if x.tags.length}
			<ul class="tags" aria-label="Tags of this recording">
				{#each x.tags as t (t)}<li><a href={sectionUrl('tag:' + t)} title="All with this tag">{t}</a></li>{/each}
			</ul>
		{/if}
		<button
			class="round"
			type="button"
			title="What can be done with it"
			aria-label="More for {x.title}"
			aria-haspopup="menu"
			aria-expanded={menuOpen}
			onclick={(ev) => {
				menuOpen = true;
				actions.open(ev, [x], true);
			}}
		>
			<IconMaterialSymbolsMoreHoriz aria-hidden="true" />
		</button>
	{/if}
</div>

<Actions bind:this={actions} opened onagain={again && ((r) => repeat?.open(r))} onclose={() => (menuOpen = false)} />
{#if again}<TranscribeAgain bind:this={repeat} before={again} />{/if}

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0 0.625rem;
		min-width: 0;
	}
	.round {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		padding: 0;
		border: 0;
		border-radius: var(--r-control);
		background: transparent;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
	}
	.round:hover,
	.round[aria-expanded='true'] {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.round :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
		margin: 0;
	}
	h1 {
		min-width: 0;
		font-size: var(--t-section);
		font-weight: 600;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.facts {
		display: flex;
		gap: 0.625rem;
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
		white-space: nowrap;
	}
	.length {
		font-variant-numeric: tabular-nums;
	}
	.tags {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	/* the pill is 28 px high like every tag, what can be hit is --hit */
	.tags a {
		display: inline-flex;
		align-items: center;
		min-height: 1.75rem;
		padding: 0 0.75rem;
		border-radius: var(--r-tag);
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		font-size: 1rem;
		font-weight: 600;
		text-decoration: none;
		position: relative;
	}
	.tags a::after {
		content: '';
		position: absolute;
		inset: -0.5rem 0;
	}
	.tags a:hover {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
</style>
