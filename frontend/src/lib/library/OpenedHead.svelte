<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The head of an opened recording, the same in the editor, on the page of a file without a transcript
     and on the page of an image (beside it OpenedBack.svelte, the way back to the list): its name, when it was made
     and how long it is, its tags, and under "…" what can be done with it. again: offers to transcribe
     again, after the page has saved what is open (it returns false if that failed). -->
<script>
	import { goto } from '$app/navigation';
	import Beschriften from '$lib/Beschriften.svelte';
	import Dateiinfo from '$lib/Dateiinfo.svelte';
	import Dropdown from '$lib/moliri/components/ui/Dropdown.svelte';
	import DropdownItem from '$lib/moliri/components/ui/DropdownItem.svelte';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import { beschriften, dauer } from '$lib/api.js';
	import { notice } from './notice.svelte.js';
	import { library, madeAt, sectionUrl } from './store.svelte.js';
	import TranscribeAgain from './TranscribeAgain.svelte';

	/** @typedef {import('./store.svelte.js').Recording} Recording */

	/** @type {{ recording: Recording | null, again?: () => Promise<boolean> }} */
	let { recording: r, again } = $props();

	/** @type {Beschriften} */
	let labels;
	/** @type {Dateiinfo} */
	let details;
	/** @type {TranscribeAgain | undefined} */
	let repeat = $state();
	let menuOpen = $state(false);

	const allTags = $derived([...new Set((library.recordings ?? []).flatMap((x) => x.tags))]);
	const busy = $derived(!!r && library.active.some((j) => j.audio === r.name));
	const made = $derived(r ? new Date(madeAt(r) * 1000) : null);
	const length = $derived(r?.media?.duration || (!r?.image && r?.summary?.duration) || 0);

	/** @param {{ stem: string }} a @param {{ title: string, tags: string[], hidden: boolean }} now */
	function labelled(a, now) {
		const was = library.byStem.get(a.stem)?.hidden ?? false;
		library.patch(a.stem, now);
		library.loadRecordings();
		if (now.hidden !== was) shown(a.stem, now);
	}

	/** Hides the recording or shows it again; hidden, it leaves the list, and one goes back there.
	 * @param {string} stem @param {boolean} hidden */
	async function hide(stem, hidden) {
		try {
			const now = await beschriften(stem, { hidden });
			library.patch(stem, now);
			library.loadRecordings();
			shown(stem, now);
		} catch (e) {
			notice.fail(e);
		}
	}

	/** @param {string} stem @param {{ title: string, hidden: boolean }} now */
	function shown(stem, { title, hidden }) {
		notice.say(
			hidden
				? /* @wc-include */ `“${title}” is hidden. The file stays where it is; you can show it again under “Hidden” on the left.`
				: /* @wc-include */ `“${title}” is shown again.`,
			{ actions: [{ label: /* @wc-include */ 'Undo', run: () => hide(stem, !hidden) }] }
		);
		if (hidden && r?.stem === stem) goto(library.backUrl);
	}
</script>

<div class="head">
	{#if r}
		{@const x = r}
		<h1 title={x.title === x.file ? undefined : x.file}>{x.title}</h1>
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
		<Dropdown bind:isOpen={menuOpen} plainTrigger placement="bottom-start" minWidth="15rem">
			{#snippet trigger()}
				<button class="round" type="button" title="What can be done with it" aria-label="More for {x.title}" aria-haspopup="menu" aria-expanded={menuOpen}>
					<IconMaterialSymbolsMoreHoriz aria-hidden="true" />
				</button>
			{/snippet}
			{#snippet children()}
				<div class="entries">
					<DropdownItem onselected={() => labels.open(x)}><IconMaterialSymbolsSellOutline aria-hidden="true" />{/* @wc-include */ 'Name and tags'}</DropdownItem>
					<DropdownItem onselected={() => details.open(x)}><IconMaterialSymbolsInfoOutlineRounded aria-hidden="true" />{/* @wc-include */ 'File details'}</DropdownItem>
					{#if again}
						<DropdownItem disabled={busy} onselected={() => repeat?.open(x)}
							><IconMaterialSymbolsRefreshRounded aria-hidden="true" />{/* @wc-include */ 'Transcribe again'}</DropdownItem
						>
					{/if}
					<hr />
					<DropdownItem onselected={() => hide(x.stem, !x.hidden)}>
						{#if x.hidden}<IconMaterialSymbolsVisibilityOutlineRounded aria-hidden="true" />{/* @wc-context: library_hide */ /* @wc-include */ 'Show again'}{:else}<IconMaterialSymbolsVisibilityOffOutlineRounded
								aria-hidden="true"
							/>{/* @wc-context: library_hide */ /* @wc-include */ 'Hide'}{/if}
					</DropdownItem>
				</div>
			{/snippet}
		</Dropdown>
	{/if}
</div>

<Beschriften bind:this={labels} vorhanden={allTags} ondone={labelled} />
<Dateiinfo bind:this={details} />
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
		border-radius: 50%;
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
		font-size: 1.375rem;
		font-weight: 700;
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
		border-radius: 2rem;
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
	.entries {
		padding: 0.375rem;
	}
	.entries :global(.dropdown-item) {
		min-height: var(--hit);
		border-radius: 0.5rem;
		font-size: 1rem;
		white-space: nowrap;
	}
	.entries :global(.dropdown-item svg) {
		width: 1.375rem;
		height: 1.375rem;
		margin-right: 0.375rem;
		color: hsl(var(--color-text-secondary));
	}
	hr {
		height: 1px;
		margin: 0.375rem 0.75rem;
		border: 0;
		background: hsl(var(--color-border-primary));
	}
</style>
