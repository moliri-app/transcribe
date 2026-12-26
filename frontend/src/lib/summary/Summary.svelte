<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The summary of a recording, above its text in the editor and in the preview: "Summarise" while
     there is none, how far it is, then the summary itself with what wrote it and when. It is an
     addition made on request and never takes the place of the text; when the text or a name has
     changed since, it says so. What is missing to write one shows only once somebody asks for it. -->
<script>
	import { untrack } from 'svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import { meldung } from '$lib/meldungen.js';
	import { notice } from '$lib/library/notice.svelte.js';
	import PackageOffer from '$lib/library/PackageOffer.svelte';
	import { packages } from '$lib/library/packages.svelte.js';
	import { library } from '$lib/library/store.svelte.js';
	import { RecordingSummary } from './summary.svelte.js';

	/** level: of its heading; changed: counts what may have changed the text; before: what has to happen
	 * first, such as saving; false: it did not work
	 * @type {{ r: import('$lib/library/store.svelte.js').Recording, level?: 2 | 3, changed?: number, before?: () => Promise<boolean> }} */
	let { r, level = 2, changed = 0, before } = $props();

	const id = $props.id();
	const stem = $derived(r.stem);
	const done = $derived(r.summary?.done);
	const pack = $derived(packages.get('summaries')?.state);
	const s = $derived(new RecordingSummary(stem));
	const made = $derived(s.made);
	const job = $derived(s.job);
	const pct = $derived(Math.round((job?.progress || 0) * 100));
	/** somebody asked for one, but something is missing for it */
	let wanted = $state(false);
	let asking = $state(false);
	let copied = $state(false);
	let open = $state(remembered());

	function remembered() {
		try {
			return localStorage.getItem('summary-open') !== 'no';
		} catch {
			return true;
		}
	}
	function fold() {
		open = !open;
		try {
			localStorage.setItem('summary-open', open ? 'yes' : 'no');
		} catch {
			// not remembered
		}
	}

	// asked again after a change of the text, and once the package it needs is there
	$effect(() => {
		changed;
		done;
		pack;
		s.load();
	});
	$effect(() => {
		s;
		untrack(() => (wanted = false));
	});
	$effect(() => {
		if (!s.underWay) return;
		const t = setInterval(s.load, 1000);
		return () => {
			clearInterval(t);
			library.loadJobs(); // the sidebar shows it too
		};
	});

	const doing = $derived(
		job?.status === 'running'
			? /* @wc-include */ 'Writing the summary'
			: job?.status === 'loading'
				? /* @wc-include */ 'Loading the language model'
				: library.liveHolds
					? /* @wc-include */ 'Waiting for the live recording'
					: /* @wc-include */ 'Waiting for its turn'
	);

	/** @param {'make' | 'cancel' | 'remove' | 'restore'} what */
	async function act(what) {
		asking = true;
		try {
			await s.act(what);
			library.loadJobs();
		} catch (e) {
			await s.load();
			if (what === 'make' && s.by && !s.by.ready) wanted = true;
			else notice.fail(e);
		}
		asking = false;
	}
	async function make() {
		if (s.by && !s.by.ready) {
			wanted = true;
			return;
		}
		asking = true;
		const ready = !before || (await before());
		asking = false;
		if (!ready) {
			notice.say(/* @wc-include */ 'The corrections could not be saved, so there is no summary yet.', { error: true });
			return;
		}
		wanted = false;
		open = true;
		await act('make');
	}
	async function remove() {
		await act('remove');
		if (!s.made) notice.say(/* @wc-include */ 'Summary removed.', { actions: [{ label: /* @wc-include */ 'Undo', run: () => act('restore') }] });
	}

	async function copy() {
		if (!made) return;
		const list = (/** @type {string[] | null} */ l) => (l ?? []).map((x) => `- ${x}`).join('\n');
		const parts = [made.overview, list(made.points)];
		if (made.agreed?.length) parts.push(`${/* @wc-include */ 'Decisions and next steps'}:\n${list(made.agreed)}`);
		try {
			await navigator.clipboard.writeText(parts.filter(Boolean).join('\n\n'));
			copied = true;
			setTimeout(() => (copied = false), 2000);
		} catch {
			notice.say(/* @wc-include */ 'Copying didn’t work.', { error: true });
		}
	}

	const when = $derived(made ? new Date(made.made * 1000).toLocaleDateString(getLocale(), { day: 'numeric', month: 'long', year: 'numeric' }) : '');
</script>

{#snippet missing()}
	{#if wanted && s.by && !s.by.ready}
		<div class="note" role="status">
			<p>{meldung(s.by.whyMsg, s.by.why)}</p>
			<PackageOffer msg={s.by.whyMsg} />
			<p><a href="/settings#zusammenfassung">{s.by.server ? /* @wc-include */ 'Open the settings' : /* @wc-include */ 'Use a server of your own instead'}</a></p>
		</div>
	{/if}
{/snippet}

{#snippet state()}
	{#if job && s.underWay}
		<div class="doing">
			<div class="line">
				<p role="status">{doing}</p>
				{#if pct}<span class="pct">{pct} %</span>{/if}
			</div>
			<!-- how far a server of one's own has got with a question, nobody knows -->
			<div class="bar" class:unknown={!pct} role="progressbar" aria-label="Progress of the summary" aria-valuenow={pct || undefined} aria-valuemin="0" aria-valuemax="100">
				<i style:width="{pct || 30}%"></i>
			</div>
			<div class="line">
				<p class="quiet">
					{#if s.by?.slow}This takes several minutes on the processor. You can go on working meanwhile.{:else}You can go on working meanwhile.{/if}
				</p>
				<button type="button" class="act" disabled={asking} onclick={() => act('cancel')}>Cancel</button>
			</div>
		</div>
	{:else if job?.status === 'failed'}
		<div class="note failed" role="alert">
			<p>{meldung(job.errorMsg, job.error)}</p>
			<PackageOffer msg={job.errorMsg} />
			<div class="acts">
				<button type="button" class="act" disabled={asking} onclick={make}>Try again</button>
				{#if s.by?.server}<a class="act" href="/settings#zusammenfassung">Open the settings</a>{/if}
			</div>
		</div>
	{/if}
{/snippet}

{#if s.known}
	{#if made}
		<section class="card" aria-labelledby="{id}-h">
			<svelte:element this={level === 2 ? 'h2' : 'h3'} id="{id}-h" class="head">
				<button type="button" aria-expanded={open} aria-controls="{id}-text" onclick={fold}>
					<IconMaterialSymbolsKeyboardArrowDownRounded class="chevron{open ? '' : ' shut'}" aria-hidden="true" />
					Summary
				</button>
			</svelte:element>
			{#if made.stale && !s.underWay}
				<div class="note stale">
					<p>The text or a name has changed since this summary was made.</p>
					<button type="button" class="act" disabled={asking} onclick={make}>Summarise again</button>
				</div>
			{/if}
			{@render state()}
			{@render missing()}
			{#if open}
				<div id="{id}-text">
					<div class="content" lang={made.language || undefined}>
						<p>{made.overview}</p>
						{#if made.points?.length}
							<ul>
								{#each made.points as p, i (i)}<li>{p}</li>{/each}
							</ul>
						{/if}
					</div>
					{#if made.agreed?.length}
						<svelte:element this={level === 2 ? 'h3' : 'h4'} class="agreed">Decisions and next steps</svelte:element>
						<ul class="content" lang={made.language || undefined}>
							{#each made.agreed as p, i (i)}<li>{p}</li>{/each}
						</ul>
					{/if}
					<p class="quiet">Written by {made.model} on {when}. A language model can get things wrong: what counts is the text below.</p>
					<div class="acts">
						<button type="button" class="act" onclick={copy}>{copied ? /* @wc-include */ 'Copied' : /* @wc-include */ 'Copy'}</button>
						{#if !made.stale && !s.underWay}<button type="button" class="act" disabled={asking} onclick={make}>Summarise again</button>{/if}
						{#if !s.underWay}<button type="button" class="act" disabled={asking} onclick={remove}>Remove</button>{/if}
					</div>
				</div>
			{/if}
		</section>
	{:else if s.underWay || job?.status === 'failed'}
		<section class="card" aria-label="Summary">{@render state()}{@render missing()}</section>
	{:else}
		<div class="none">
			<Button type="secondary" size="large" loading={asking} onclick={make}>
				{#snippet iconLeft()}<IconMaterialSymbolsSummarizeOutlineRounded />{/snippet}
				Summarise
			</Button>
			{#if s.by?.slow}<p class="quiet">Takes several minutes on the processor.</p>{/if}
			{@render missing()}
		</div>
	{/if}
{/if}

<style>
	.card {
		display: grid;
		gap: 0.75rem;
		padding: 0.5rem 1.25rem 1rem;
		border-radius: var(--r-sheet);
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
		font-size: 1.0625rem;
		line-height: 1.55;
	}
	section[aria-label] {
		padding-top: 1rem;
	}
	.none {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	.none .note {
		flex-basis: 100%;
	}
	p {
		margin: 0;
		overflow-wrap: anywhere;
	}
	.head {
		margin: 0;
		font-size: 1.125rem;
	}
	.head button {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		width: 100%;
		min-height: 44px;
		margin-left: -0.375rem;
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-weight: 600;
		text-align: left;
		cursor: pointer;
	}
	.head :global(.chevron) {
		width: 1.5rem;
		height: 1.5rem;
		flex: none;
		transition: rotate 0.15s;
	}
	.head :global(.shut) {
		rotate: -90deg;
	}
	.content {
		max-width: 44rem;
	}
	ul {
		margin: 0.625rem 0 0;
		padding-left: 1.25rem;
		list-style: disc;
	}
	li {
		margin: 0.25rem 0;
		overflow-wrap: anywhere;
	}
	.agreed {
		margin: 1rem 0 0;
		font-size: 1.0625rem;
		font-weight: 600;
	}
	.quiet {
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
	}
	.content + .quiet {
		margin-top: 1rem;
	}
	.acts {
		display: flex;
		flex-wrap: wrap;
		gap: 0 0.25rem;
		margin: 0.25rem 0 0 -0.75rem;
	}
	.act {
		display: inline-flex;
		align-items: center;
		min-height: 44px;
		padding: 0 0.75rem;
		border: 0;
		border-radius: var(--r-control);
		background: none;
		color: inherit;
		font: inherit;
		font-size: 1rem;
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}
	.act:hover {
		background: hsl(var(--color-neutral-100) / 0.07);
	}
	.act:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.note {
		display: grid;
		justify-items: start;
		gap: 0.25rem;
		padding: 0.625rem 0.875rem;
		border-radius: var(--r-control);
		background: hsl(var(--color-bg-primary));
		font-size: 1rem;
	}
	.none .note {
		background: hsl(var(--color-bg-secondary));
	}
	.note a:not(.act) {
		display: inline-flex;
		align-items: center;
		min-height: 44px;
		color: inherit;
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	.stale {
		grid-template-columns: 1fr auto;
		align-items: center;
	}
	.stale .act {
		margin-right: -0.5rem;
	}
	.failed {
		color: hsl(var(--color-text-error));
	}
	.doing {
		display: grid;
		gap: 0.25rem;
	}
	.line {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0 1rem;
	}
	.pct {
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.bar {
		height: 0.375rem;
		border-radius: 3px;
		overflow: hidden;
		background: hsl(var(--color-neutral-100) / 0.12);
	}
	.bar i {
		display: block;
		height: 100%;
		background: hsl(var(--color-green-200));
		transition: width 0.4s linear;
	}
	.unknown i {
		animation: along 1.8s ease-in-out infinite alternate;
	}
	@keyframes along {
		to {
			translate: 233%;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.unknown i {
			width: 100% !important;
			opacity: 0.35;
			animation: none;
		}
	}
	@media (max-width: 720px) {
		.stale {
			grid-template-columns: 1fr;
		}
		.stale .act {
			margin-left: -0.75rem;
		}
	}
</style>
