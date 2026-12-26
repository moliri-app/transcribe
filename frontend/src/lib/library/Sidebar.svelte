<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The sidebar, on every page: Record, Search, the sections of the library (all recordings, the
     live ones, the connected folders, the tags); at its foot what is downloaded, the summary being made,
     what is at work with "Pause", an update that waits, the trash and the settings. In a narrow window it opens over the page from a bar at
     the top (frame.svelte.js). It stays while one moves from page to page. -->
<script>
	import { tick } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { BILD, dauer, groesse } from '$lib/api.js';
	import { live } from '$lib/live/stand.svelte.js';
	import { komponente, paketName } from '$lib/meldungen.js';
	import { MOLIRI } from '$lib/moliri-links.js';
	import MoliriLogo from '$lib/MoliriLogo.svelte';
	import { update, versionText } from '$lib/update.svelte.js';
	import plural from '../../locales/plural.js';
	import { frame } from './frame.svelte.js';
	import { packages } from './packages.svelte.js';
	import { recorder } from './recorder.svelte.js';
	import { library, sectionOf, sectionUrl } from './store.svelte.js';

	/** the keys that open the search */
	const SEARCH_KEYS = /Mac/.test(navigator.platform) ? /* @wc-ignore */ '⌘K' : /* @wc-include */ 'Ctrl+K';

	const path = $derived(page.url.pathname.replace(/\/+$/, '') || '/');
	/** the section of the library one is in; '' on other pages. The page of a live recording belongs to those. */
	const section = $derived(['/', '/queue'].includes(path) ? sectionOf(page.url) : path === '/live' ? 'live' : '');

	// ---- what is at work ----
	const job = $derived(library.offline ? null : library.current);
	const waiting = $derived(library.active.length - 1);
	const pct = $derived(Math.round((job?.progress || 0) * 100));
	const doing = $derived(
		library.paused
			? /* @wc-include */ 'Paused'
			: library.liveHolds
				? /* @wc-include */ 'Waiting for the live recording'
				: library.settingUp
					? /* @wc-include */ 'Waiting for the download'
					: job?.status === 'queued'
						? /* @wc-include */ 'Starting soon'
						: BILD.test(job?.audio ?? '')
							? /* @wc-include */ 'Reading text'
							: /* @wc-include */ 'Transcribing'
	);
	/** the summary being made, or the next one */
	const summary = $derived(library.offline ? undefined : library.summaries[0]);
	let switching = $state(false);
	async function pause() {
		switching = true;
		await library.pause();
		switching = false;
	}

	// ---- what is downloaded: the packages, then what a job fetches by itself ----
	const download = $derived.by(() => {
		if (library.offline) return null;
		const p = packages.underWay[0];
		if (p) return { name: paketName(p.id), done: p.done ?? 0, total: p.total ?? 0, more: packages.underWay.length - 1, href: `/settings#paket-${p.id}` };
		const o = packages.others[0];
		return o ? { name: komponente(o.name, o.label), done: o.done, total: o.total, more: packages.others.length - 1, href: '/settings#modelle' } : null;
	});
	const loaded = $derived(download?.total ? Math.min(100, Math.round((download.done * 100) / download.total)) : 0);
	const failed = $derived(library.offline ? undefined : packages.failed[0]);

	/** a newer version waits for the click that installs it (settings, About Transcribe) */
	const newer = $derived(['available', 'failed'].includes(update.stand?.state ?? '') ? update.stand?.latest : '');

	// ---- recording ----
	// the Live page and the settings hear at once what runs; elsewhere the regular question for the jobs says it
	const recording = $derived(live.offen ? live.laufend && { id: live.laufend.id, started: live.laufend.started } : library.recording);
	const starting = $derived(!!live.offen && !!(live.laufend?.loading || live.laufend?.waiting));
	/** it ends: the last words are still being recognised, then its name is asked for */
	const stopping = $derived(live.beendet || !!recorder.ending);
	let now = $state(Date.now());
	$effect(() => {
		if (!recording) return;
		now = Date.now();
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});
	const trashName = $derived(/* @wc-include */ 'Trash');
	const clock = $derived(recording ? dauer(Math.max(0, (now - new Date(recording.started).getTime()) / 1000)) : '');

	function record() {
		frame.open = false;
		recorder.start();
	}
	function stop() {
		frame.open = false;
		recorder.stop();
	}

	// ---- narrow: over the page ----
	/** the folders and tags, which scroll @type {HTMLElement} */
	let sections;
	/** @type {HTMLButtonElement | undefined} */
	let menu = $state();
	/** @type {HTMLButtonElement | undefined} */
	let closer = $state();

	async function open() {
		frame.open = true;
		await tick();
		closer?.focus();
	}
	async function close() {
		frame.open = false;
		await tick();
		menu?.focus();
	}
	afterNavigate(() => (frame.open = false));
	$effect(() => {
		if (!frame.drawer) frame.open = false;
	});
	// the section one is in stays in sight among many folders and tags
	$effect(() => {
		section;
		library.folders;
		library.tags;
		const at = sections.querySelector('[aria-current="page"]');
		if (!at) return;
		// not scrollIntoView: the Tab key would then start here instead of at the top of the page
		const box = sections.getBoundingClientRect();
		const r = at.getBoundingClientRect();
		if (r.top < box.top) sections.scrollTop -= box.top - r.top;
		else if (r.bottom > box.bottom) sections.scrollTop += r.bottom - box.bottom;
	});
</script>

<svelte:window
	onkeydown={(e) => {
		if (e.key === 'Escape' && frame.open) close();
	}}
/>

{#snippet logo()}
	<svg viewBox="0 0 24 24" aria-hidden="true">
		<rect x="2.5" y="8" width="3.2" height="8" rx="1.6" fill="currentColor" />
		<rect x="7.9" y="3.5" width="3.2" height="17" rx="1.6" class="signal" />
		<rect x="13.3" y="6.5" width="3.2" height="11" rx="1.6" fill="currentColor" />
		<rect x="18.7" y="9.5" width="2.8" height="5" rx="1.4" fill="currentColor" />
	</svg>
{/snippet}

{#snippet recordButton()}
	{#if recording || stopping}
		<button class="record on" type="button" disabled={stopping} aria-busy={stopping} onclick={stop}>
			<IconMaterialSymbolsStopRounded aria-hidden="true" />
			{#if stopping}Stopping…{:else}Stop <span class="clock">{starting ? /* @wc-include */ 'starting…' : clock}</span>{/if}
		</button>
	{:else}
		<button class="record" type="button" disabled={live.startet} aria-busy={live.startet} onclick={record}>
			<IconMaterialSymbolsMicRounded aria-hidden="true" />{live.startet ? /* @wc-include */ 'Starting…' : /* @wc-context: sidebar_record */ /* @wc-include */ 'Record'}
		</button>
	{/if}
{/snippet}

{#snippet entry(/** @type {string} */ s, /** @type {string} */ name, /** @type {any} */ Icon, /** @type {string} */ hint = '')}
	<li>
		<a class="entry" href={sectionUrl(s)} aria-current={section === s ? 'page' : undefined} title={hint || undefined}>
			<Icon aria-hidden="true" /><span class="name">{name}</span>
		</a>
	</li>
{/snippet}

{#if frame.drawer}
	<div class="bar" inert={frame.open}>
		<button bind:this={menu} class="round" type="button" title="Menu" aria-label="Menu" aria-expanded={frame.open} aria-controls="sidebar" onclick={open}>
			<IconMaterialSymbolsMenuRounded aria-hidden="true" />
			{#if job || newer || download || failed}<span class="mark" aria-hidden="true"></span>{/if}
		</button>
		<a class="home" href="/" aria-label="Transcribe, home page">
			{@render logo()}
			<!-- @wc-ignore -->
			<span class="word">Transcribe</span>
		</a>
		{#if recording || stopping}<div class="right">{@render recordButton()}</div>{/if}
	</div>
{/if}

<nav
	id="sidebar"
	class="sidebar"
	class:drawer={frame.drawer}
	class:open={frame.open}
	inert={frame.drawer && !frame.open}
	aria-label="Main navigation"
	data-sveltekit-keepfocus={frame.drawer ? undefined : ''}
>
	<div class="brand">
		<a class="home" href="/" aria-label="Transcribe, home page">
			{@render logo()}
			<!-- the brand name stays as it is; "Transcribe" as a message is the verb (Transkribieren) -->
			<!-- @wc-ignore -->
			<span class="word">Transcribe</span>
		</a>
		<a class="by" href={MOLIRI} target="_blank" rel="noopener" title="Moliri, the museum database: open website">
			by <MoliriLogo class="moliri" /> Moliri<span class="sr"> (opens Moliri’s website)</span>
		</a>
		{#if frame.drawer}
			<button bind:this={closer} class="round" type="button" title="Close menu" aria-label="Close menu" onclick={close}>
				<IconMaterialSymbolsCloseRounded aria-hidden="true" />
			</button>
		{/if}
	</div>

	{@render recordButton()}
	<button class="entry" type="button" aria-haspopup="dialog" aria-keyshortcuts="Control+K Meta+K" onclick={() => ((frame.open = false), (library.searching = true))}>
		<IconMaterialSymbolsSearchRounded aria-hidden="true" /><span class="name"><!-- @wc-context: sidebar_search -->Search</span>
		<kbd aria-hidden="true">{SEARCH_KEYS}</kbd>
	</button>

	<div class="sections" bind:this={sections}>
		<ul>
			{@render entry(
				'all',
				/* @wc-context: sidebar_all */ /* @wc-include */ 'All',
				IconMaterialSymbolsLibraryMusicOutlineRounded
			)}
			{@render entry('live', /* @wc-include */ 'Live', IconMaterialSymbolsMicOutlineRounded)}
		</ul>

		<div class="head">
			<h2 id="h-folders">Folders</h2>
			<button class="round" type="button" title="Connect folder" aria-label="Connect folder" aria-haspopup="dialog" onclick={() => ((frame.open = false), (library.connecting = true))}>
				<IconMaterialSymbolsAddRounded aria-hidden="true" />
			</button>
		</div>
		{#if library.folders.folders.length}
			<ul aria-labelledby="h-folders">
				{#each library.folders.folders as f (f.path)}
					{@render entry(
						f.path,
						f.name,
						f.exists ? IconMaterialSymbolsFolderOutlineRounded : IconMaterialSymbolsFolderOffOutlineRounded,
						f.exists ? f.path : /* @wc-include */ `${f.path} (not reachable)`
					)}
				{/each}
			</ul>
		{/if}

		{#if library.tags.length}
			<div class="head"><h2 id="h-tags">Tags</h2></div>
			<ul aria-labelledby="h-tags">
				{#each library.tags as t (t)}{@render entry('tag:' + t, t, IconMaterialSymbolsSellOutline)}{/each}
			</ul>
		{/if}
	</div>

	<div class="foot">
		{#if download}
			<div class="work" role="group" aria-label="Download">
				<div class="line">
					<a href={download.href}>
						<span class="state">Downloading {download.name}</span>
						<span class="more">
							{#if download.total}{groesse(download.done)} of {groesse(download.total)}{:else}starting…{/if}{#if download.more > 0}, {plural(download.more, ['one more waiting', '# more waiting'])}{/if}
						</span>
					</a>
				</div>
				<div class="track" role="progressbar" aria-label="Downloading {download.name}" aria-valuenow={loaded} aria-valuemin="0" aria-valuemax="100">
					<i style:width="{loaded}%"></i>
				</div>
			</div>
		{:else if failed}
			<a class="entry failed" href="/settings#paket-{failed.id}">
				<IconMaterialSymbolsErrorOutlineRounded aria-hidden="true" /><span class="name">Download failed: {paketName(failed.id)}</span>
			</a>
		{/if}
		{#if summary}
			{@const at = Math.round((summary.progress || 0) * 100)}
			<div class="work" role="group" aria-label="Summary">
				<div class="line">
					<a href={`/editor?stem=${encodeURIComponent(summary.stem)}`}>
						<span class="state">Summarising</span>
						<span class="more">
							{library.byStem.get(summary.stem)?.title ?? summary.stem}{#if library.summaries.length > 1}, {plural(library.summaries.length - 1, ['one more waiting', '# more waiting'])}{/if}
						</span>
					</a>
				</div>
				<div class="track" class:rests={library.liveHolds} role="progressbar" aria-label="Summarising" aria-valuenow={at} aria-valuemin="0" aria-valuemax="100"><i style:width="{at}%"></i></div>
			</div>
		{/if}
		{#if job}
			<div class="work" role="group" aria-label="In progress">
				<div class="line">
					<a href={sectionUrl('all', 'active')}>
						<span class="state">{doing}</span>
						{#if waiting > 0}<span class="more">{plural(waiting, ['one more waiting', '# more waiting'])}</span>{/if}
					</a>
					<button
						class="round"
						type="button"
						disabled={switching}
						title={library.paused ? /* @wc-include */ 'Resume' : /* @wc-include */ 'Pause'}
						aria-label={library.paused ? /* @wc-include */ 'Resume' : /* @wc-include */ 'Pause'}
						onclick={pause}
					>
						{#if library.paused}<IconMaterialSymbolsPlayArrowRounded aria-hidden="true" />{:else}<IconMaterialSymbolsPauseRounded aria-hidden="true" />{/if}
					</button>
				</div>
				<div class="track" class:rests={library.paused || library.liveHolds || library.settingUp} role="progressbar" aria-label={doing} aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
					<i style:width="{pct}%"></i>
				</div>
			</div>
		{/if}
		<ul>
			{#if newer}
				<li>
					<a class="entry" href="/settings#programm" title="Version {versionText(newer)} is available: install it in Settings">
						<IconMaterialSymbolsUpgradeRounded aria-hidden="true" /><span class="name">Update</span><span class="dot" aria-hidden="true"></span>
					</a>
				</li>
			{/if}
			{@render entry('trash', trashName, IconMaterialSymbolsDeleteOutlineRounded)}
			<li>
				<a class="entry" href="/settings" aria-current={['/settings', '/einstellungen'].includes(path) ? 'page' : undefined}>
					<IconMaterialSymbolsSettingsOutlineRounded aria-hidden="true" /><span class="name">Settings</span>
				</a>
			</li>
		</ul>
	</div>
</nav>
<!-- beside the open sidebar a click closes it; the keyboard has Esc and "Close menu" -->
{#if frame.open}<div class="veil" role="presentation" onclick={close}></div>{/if}

<style>
	.sidebar {
		position: sticky;
		top: 0;
		/* below what floats over a page: a dialog of the editor may reach over the sidebar */
		z-index: 1;
		height: 100dvh;
		min-width: 0;
		display: flex;
		flex-direction: column;
		padding: 0.5rem 0.75rem 0.75rem;
		background: hsl(var(--color-bg-secondary));
		border-right: 1px solid hsl(var(--color-border-secondary) / 0.4);
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.125rem;
	}

	/* ---- the brand ---- */
	.brand {
		display: flex;
		align-items: center;
		margin-bottom: 0.5rem;
		white-space: nowrap;
	}
	.home,
	.by {
		display: flex;
		align-items: center;
		min-height: var(--hit);
		border-radius: 0.5rem;
		text-decoration: none;
	}
	.home {
		gap: 0.5rem;
		padding-left: 0.625rem;
		font-size: 1.0625rem;
		font-weight: 700;
		letter-spacing: -0.005em;
	}
	.home svg {
		flex: none;
		width: 24px;
		height: 24px;
	}
	.signal {
		fill: hsl(var(--color-green-100));
	}
	.by {
		gap: 0.25em;
		padding: 0 0.25rem;
		font-weight: 500;
		color: hsl(var(--color-text-secondary));
	}
	.by:hover {
		color: hsl(var(--color-text-primary));
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	/* Moliri's sign turns under the mouse, as in the head of www.moliri.app */
	.by :global(.moliri) {
		width: 0.95em;
		height: 0.95em;
		transition: transform 500ms cubic-bezier(0.34, 1.56, 0.64, 1);
	}
	.by:hover :global(.moliri) {
		transform: rotate(160deg);
	}
	.brand .round {
		margin-left: auto;
	}

	/* ---- Record: an outlined pill, so the page keeps the one filled button; green while it runs ---- */
	.record {
		flex: none;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 0.5rem;
		min-height: 3rem;
		padding: 0 1.25rem 0 1rem;
		border-radius: 2rem;
		background: hsl(var(--color-bg-primary));
		box-shadow: inset 0 0 0 2px hsl(var(--color-neutral-100));
		font-weight: 700;
		white-space: nowrap;
		cursor: pointer;
		transition: background-color 0.15s, color 0.15s;
	}
	.record:hover:not(:disabled) {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.record.on,
	.record.on:hover:not(:disabled) {
		background: hsl(var(--color-green-100));
		color: hsl(var(--color-neutral-100));
	}
	.record:disabled {
		cursor: progress;
		opacity: 0.7;
	}
	.record :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	.sidebar > .record {
		margin-bottom: 0.5rem;
	}
	.clock {
		font-variant-numeric: tabular-nums;
	}

	/* ---- entries ---- */
	kbd {
		margin-left: auto;
		font: inherit;
		color: hsl(var(--color-text-secondary));
		white-space: nowrap;
	}
	.entry {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		width: 100%;
		min-height: var(--hit);
		padding: 0 0.75rem;
		border-radius: 2rem;
		font-weight: 500;
		text-align: left;
		text-decoration: none;
		cursor: pointer;
		transition: background-color 0.15s;
	}
	.entry .name {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.entry :global(svg) {
		flex: none;
		width: 1.375rem;
		height: 1.375rem;
		margin: 0;
		color: hsl(var(--color-text-secondary));
	}
	.entry:hover {
		background: hsl(var(--color-neutral-100) / 0.06);
	}
	/* where one is: paper on the mist, bold */
	.entry[aria-current='page'] {
		background: hsl(var(--color-bg-primary));
		font-weight: 700;
	}
	.entry[aria-current='page'] :global(svg) {
		color: hsl(var(--color-text-primary));
	}
	.entry:focus-visible,
	.line a:focus-visible,
	.sections .round:focus-visible {
		outline-offset: -2px;
	}
	.sections {
		flex: 1;
		min-height: 6rem;
		overflow-y: auto;
		scrollbar-width: thin;
		overscroll-behavior: contain;
		margin: 0.125rem -0.25rem 0;
		padding: 0 0.25rem;
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		min-height: var(--hit);
		margin-top: 0.5rem;
		padding-left: 0.75rem;
	}
	.head h2 {
		font-size: 1rem;
		font-weight: 600;
		color: hsl(var(--color-text-secondary));
	}
	.round {
		position: relative;
		flex: none;
		display: grid;
		place-items: center;
		width: var(--hit);
		height: var(--hit);
		border-radius: 50%;
		cursor: pointer;
		transition: background-color 0.15s;
	}
	.round:hover:not(:disabled) {
		background: hsl(var(--color-neutral-100) / 0.08);
	}
	.round:disabled {
		opacity: 0.5;
	}
	.round :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}

	/* ---- the foot: what is at work, then what one needs rarely ---- */
	.foot {
		flex: none;
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.25rem;
		padding-top: 0.5rem;
	}
	.work {
		padding: 0 0 0.625rem 0.75rem;
	}
	.line {
		display: flex;
		align-items: center;
		gap: 0.25rem;
	}
	.line a {
		flex: 1;
		min-width: 0;
		min-height: var(--hit);
		display: grid;
		align-content: center;
		border-radius: 0.5rem;
		line-height: 1.3;
		text-decoration: none;
	}
	.line a:hover .state {
		text-decoration: underline;
		text-decoration-color: hsl(var(--color-green-100));
		text-decoration-thickness: 2px;
		text-underline-offset: 0.2em;
	}
	.state {
		font-weight: 600;
	}
	.more {
		color: hsl(var(--color-text-secondary));
		font-variant-numeric: tabular-nums;
	}
	.failed,
	.failed :global(svg) {
		color: hsl(var(--color-text-error));
	}
	.entry.failed .name {
		padding: 0.375rem 0;
		line-height: 1.3;
		white-space: normal;
	}
	.track {
		height: 0.375rem;
		margin: 0.25rem 0.75rem 0 0;
		border-radius: 999px;
		background: hsl(var(--color-neutral-100) / 0.12);
		overflow: hidden;
	}
	.track i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: hsl(var(--color-green-100));
		transition: width 0.4s ease-out;
	}
	.track.rests i {
		background: hsl(var(--color-neutral-50));
	}
	/* something waits for a click, or is at work */
	.dot,
	.mark {
		width: 0.625rem;
		height: 0.625rem;
		border-radius: 50%;
		background: hsl(var(--color-green-100));
		box-shadow: 0 0 0 1px hsl(var(--color-neutral-100) / 0.25);
	}
	.mark {
		position: absolute;
		top: 0.5rem;
		right: 0.5rem;
	}

	/* ---- narrow: a bar at the top, the sidebar over the page ---- */
	.bar {
		position: sticky;
		top: 0;
		z-index: 50;
		display: flex;
		align-items: center;
		gap: 0.125rem;
		height: var(--frame-top);
		padding: 0 0.75rem 0 0.5rem;
		background: hsl(var(--color-bg-secondary));
		border-bottom: 1px solid hsl(var(--color-border-secondary) / 0.4);
	}
	.right {
		margin-left: auto;
	}
	.bar .record {
		min-height: var(--hit);
	}
	.sidebar.drawer {
		position: fixed;
		left: 0;
		z-index: 60;
		width: min(18rem, calc(100vw - 3rem));
		border-right: 0;
		visibility: hidden;
		transform: translateX(-100%);
		/* seen at once when it opens, so it can take the focus; hidden once it has slid away */
		transition: transform 0.2s ease-out, visibility 0s 0.2s;
	}
	.sidebar.drawer.open {
		visibility: visible;
		transform: none;
		transition-delay: 0s;
		box-shadow: 0 25px 50px hsl(var(--color-neutral-100) / 0.25);
	}
	.veil {
		position: fixed;
		inset: 0;
		z-index: 58;
		background: hsl(var(--color-neutral-100) / 0.3);
	}
	:global(html:has(#sidebar.open)) {
		overflow: hidden;
	}

	/* a low window: everything scrolls together, so the foot does not squeeze out the sections */
	@media (max-height: 560px) {
		.sidebar {
			overflow-y: auto;
		}
		.sections {
			flex: none;
			overflow: visible;
		}
	}
</style>
