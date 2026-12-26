<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The one search over everything (Ctrl+K, or "Search" in the sidebar): names, tags, who speaks and
     every text, found by the server (GET /api/search). A recording shows the passages in which the words
     stand; choosing one opens the recording there, with the words marked. What is typed and what was
     found stay when it closes, so one can go through the hits one after the other. The focus stays in the
     field; the arrow keys move among the hits. -->
<script>
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { dauer, getJSON } from '$lib/api.js';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import plural from '../../locales/plural.js';
	import RowIcon from './RowIcon.svelte';
	import { library, placeUrl, recordingUrl } from './store.svelte.js';

	/** What the server says (internal/server/search.go).
	 * @typedef {{ t: string, on?: boolean }} Part
	 * @typedef {{ parts: Part[], time?: number, line?: string, who?: string, named?: boolean, hit?: string }} Passage
	 * @typedef {{ in: 'tag' | 'file' | 'dir' | 'app', parts: Part[] }} Field
	 * @typedef {{ stem: string, title?: Part[], fields?: Field[], named?: boolean, passages?: Passage[], places?: number }} Found */
	/** What is shown of a recording: itself, if one can choose it, and its passages; nr: the place among all one can choose.
	 * @typedef {{ r: import('./store.svelte.js').Recording, f: Found | null, nr: number, href: string, passages: { p: Passage, nr: number, href: string }[] }} Shown */

	/** how many of the newest recordings stand there before anything is typed */
	const NEWEST = 6;

	/** @type {HTMLDialogElement} */
	let dialog;
	/** @type {HTMLInputElement} */
	let field;
	/** @type {HTMLElement | undefined} */
	let box = $state();
	let query = $state('');
	const words = $derived(query.trim());
	/** what was found, and for which words @type {{ words: string, results: Found[], found: number } | null} */
	let answer = $state.raw(null);
	let failed = $state(false);
	/** it takes long */
	let slow = $state(false);
	/** there was an answer already; before the first one the server may have to read all texts */
	let read = $state(false);
	/** the place of the chosen hit among all */
	let at = $state(0);
	/** Enter was pressed before the answer was there */
	let go = false;

	$effect(() => {
		if (library.searching && !dialog.open) {
			go = false;
			dialog.showModal();
			field.select();
			// the server reads the texts it does not have yet while one types
			if (!untrack(() => words)) fetch('/api/search').catch(() => {});
		} else if (!library.searching && dialog.open) dialog.close();
	});

	$effect(() => {
		const q = words;
		if (!library.searching) return;
		library.recordings; // something was transcribed, renamed or moved to the trash
		failed = false;
		if (!q) {
			answer = null;
			slow = false;
			return;
		}
		const stop = new AbortController();
		const wait = setTimeout(() => (slow = true), 600);
		const ask = setTimeout(async () => {
			try {
				const a = await getJSON(`/api/search?q=${encodeURIComponent(q)}`, { signal: stop.signal });
				const same = untrack(() => answer)?.words === q;
				answer = { words: q, ...a };
				read = true;
				if (!same) at = 0;
				if (go) enter();
			} catch {
				if (stop.signal.aborted) return;
				failed = true;
			}
			go = false;
			clearTimeout(wait);
			slow = false;
		}, 80);
		return () => {
			clearTimeout(ask);
			clearTimeout(wait);
			stop.abort();
		};
	});

	/** @type {Shown[]} */
	const shown = $derived.by(() => {
		if (!library.searching) return [];
		let nr = 0;
		if (!words)
			return (library.recordings ?? [])
				.filter((r) => !r.hidden)
				.toSorted((a, b) => b.when - a.when)
				.slice(0, NEWEST)
				.map((r) => ({ r, f: null, nr: nr++, href: recordingUrl(r), passages: [] }));
		/** @type {Shown[]} */
		const out = [];
		for (const f of answer?.results ?? []) {
			const r = library.byStem.get(f.stem);
			if (!r || r.hidden) continue;
			const passages = f.passages ?? [];
			// a recording is a hit itself if it is called so; if only its text holds the words, its passages are
			const self = f.named || !passages.length ? nr++ : -1;
			out.push({
				r,
				f,
				nr: self,
				href: self < 0 ? placeUrl(r, passages[0]) : recordingUrl(r),
				passages: passages.map((p) => ({ p, nr: nr++, href: placeUrl(r, p) }))
			});
		}
		return out;
	});
	const hrefs = $derived(shown.flatMap((s) => [...(s.nr < 0 ? [] : [s.href]), ...s.passages.map((p) => p.href)]));
	/** the words changed and the answer still belongs to the ones before */
	const behind = $derived(!!words && answer?.words !== words);
	const more = $derived((answer?.found ?? 0) - (answer?.results.length ?? 0));

	// the server knows of something the list does not have yet
	$effect(() => {
		if (answer?.results.some((f) => !untrack(() => library.byStem).has(f.stem))) library.look();
	});
	$effect(() => {
		// closed it shows nothing, but the choice stays for the next time
		if (library.searching && at >= hrefs.length) at = Math.max(0, hrefs.length - 1);
	});

	/** @param {number} to */
	function move(to) {
		if (!hrefs.length) return;
		at = (to + hrefs.length) % hrefs.length;
		// with the name of the recording above its first passage
		const el = document.getElementById('hit-' + at);
		const group = at === 0 || el?.previousElementSibling?.hasAttribute('data-name') ? el?.parentElement : null;
		(group && group.offsetHeight < (box?.clientHeight ?? 0) ? group : el)?.scrollIntoView({ block: 'nearest' });
	}
	function enter() {
		const href = hrefs[at];
		if (!href) return;
		library.searching = false;
		goto(href);
	}

	/** The close event comes a little after the closing; by then it may be open again. */
	function closed() {
		if (!dialog.open) library.searching = false;
	}

	/** @param {KeyboardEvent} e */
	function key(e) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			move(at + (e.key === 'ArrowDown' ? 1 : -1));
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (behind && !failed) go = true;
			else enter();
		}
	}

	/** Ctrl+K opens it on every page, unless another dialog waits for an answer; pressed again it closes it.
	 * Esc closes it here and not in the browser, which would only tell in the close event, a little later:
	 * a Ctrl+K before that found it still open.
	 * @param {KeyboardEvent} e */
	function shortcut(e) {
		if (e.key === 'Escape' && library.searching && !e.isComposing) {
			e.preventDefault();
			library.searching = false;
			return;
		}
		if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'k') return;
		e.preventDefault();
		if (library.searching || !document.querySelector('dialog[open], [role=dialog][aria-modal=true]')) library.searching = !library.searching;
	}

	/** the day it is from @param {number} sec */
	const day = (sec) => {
		const d = new Date(sec * 1000);
		return d.toLocaleDateString(getLocale(), { day: 'numeric', month: 'short', ...(d.getFullYear() !== new Date().getFullYear() && { year: 'numeric' }) });
	};
	/** @param {Field} f */
	const fieldName = (f) =>
		f.in === 'tag'
			? /* @wc-context: search_field */ /* @wc-include */ 'Tag'
			: f.in === 'file'
				? /* @wc-context: search_field */ /* @wc-include */ 'File'
				: f.in === 'dir'
					? /* @wc-context: search_field */ /* @wc-include */ 'Folder'
					: /* @wc-context: search_field */ /* @wc-include */ 'App';
</script>

<svelte:window onkeydown={shortcut} />

{#snippet marked(/** @type {Part[]} */ parts)}{#each parts as p, i (i)}{#if p.on}<mark>{p.t}</mark>{:else}{p.t}{/if}{/each}{/snippet}

<!-- a click beside it closes it, as Esc and the button do -->
<dialog bind:this={dialog} aria-label="Search everything" onclose={closed} onclick={(e) => e.target === dialog && (library.searching = false)}>
	<!-- no type="search": there Esc would first empty the field -->
	<div class="field">
		<IconMaterialSymbolsSearchRounded aria-hidden="true" />
		<input
			bind:this={field}
			bind:value={query}
			type="text"
			enterkeyhint="search"
			role="combobox"
			aria-label="Search everything"
			aria-expanded={hrefs.length > 0}
			aria-controls="hits"
			aria-autocomplete="list"
			aria-activedescendant={hrefs.length ? `hit-${at}` : undefined}
			placeholder="Search names, speakers and everything that was said"
			autocomplete="off"
			spellcheck="false"
			onkeydown={key}
		/>
		<button type="button" class="x" title="Close" aria-label="Close" onclick={() => (library.searching = false)}>
			<IconMaterialSymbolsCloseRounded aria-hidden="true" />
		</button>
	</div>

	<div class="body" class:behind bind:this={box}>
		{#if !words && shown.length}<h2 id="h-newest">Newest</h2>{/if}
		<div id="hits" role="listbox" aria-label="Hits">
			{#each shown as s (s.r.stem)}
				<div class="recording" role="group" aria-label={s.r.title}>
					<!-- a click on the name of a recording whose text was found opens it at the first passage -->
					<a
						class="head"
						data-name
						id={s.nr < 0 ? undefined : `hit-${s.nr}`}
						role={s.nr < 0 ? 'presentation' : 'option'}
						aria-selected={s.nr < 0 ? undefined : at === s.nr}
						class:at={at === s.nr}
						href={s.href}
						tabindex="-1"
						draggable="false"
						onpointermove={() => s.nr >= 0 && (at = s.nr)}
						onclick={(e) => !(e.ctrlKey || e.metaKey || e.shiftKey) && (library.searching = false)}
					>
						<RowIcon r={s.r} />
						<span class="text">
							<strong>{#if s.f?.title}{@render marked(s.f.title)}{:else}{s.r.title}{/if}</strong>
							{#if s.f?.fields}
								<span class="fields">{#each s.f.fields as f, i (i)}<span>{fieldName(f)}: {@render marked(f.parts)}</span>{/each}</span>
							{:else if s.f && !s.passages.length && !s.r.summary && !s.r.live}
								<span class="fields">{#if s.r.image}Text not read yet{:else}Not transcribed yet{/if}</span>
							{/if}
						</span>
						<span class="day">{day(s.r.when)}</span>
					</a>
					{#each s.passages as x (x.nr)}
						<a
							class="passage"
							class:at={at === x.nr}
							id="hit-{x.nr}"
							role="option"
							aria-selected={at === x.nr}
							href={x.href}
							tabindex="-1"
							draggable="false"
							onpointermove={() => (at = x.nr)}
							onclick={(e) => !(e.ctrlKey || e.metaKey || e.shiftKey) && (library.searching = false)}
						>
							<span class="time">{#if x.p.time !== undefined}{dauer(x.p.time)}{/if}</span>
							<span class="said"
								>{#if x.p.who}<b>{#if x.p.named}<mark>{x.p.who}</mark>{:else}{x.p.who}{/if}:</b>{' '}{/if}{@render marked(x.p.parts)}</span
							>
						</a>
					{/each}
					{#if (s.f?.places ?? 0) > s.passages.length && s.passages.length}
						<p class="rest">{plural(s.f?.places ?? 0, ['Found in one place in this text', 'Found in # places in this text'])}</p>
					{/if}
				</div>
			{/each}
		</div>
		<div role="status">
			{#if failed}
				<p class="none">Search does not work right now. Is Transcribe still running?</p>
			{:else if words && behind && slow}
				<p class="none">{#if read}Searching…{:else}Reading the texts for the first time. This takes a moment…{/if}</p>
			{:else if words && !behind && !shown.length}
				<p class="none"><strong>{/* @wc-context: library_search */ /* @wc-include */ `Nothing found for “${words}”.`}</strong></p>
			{:else if words && more > 0}
				<p class="none">{plural(more, ['One more recording has these words. Type more to narrow it down.', '# more recordings have these words. Type more to narrow it down.'])}</p>
			{/if}
		</div>
	</div>
</dialog>

<style>
	dialog {
		width: min(48rem, calc(100vw - 2rem));
		max-height: min(46rem, 80dvh);
		margin: 10dvh auto auto;
		padding: 0;
		border: 0;
		border-radius: 1rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
		overflow: hidden;
	}
	dialog[open] {
		display: grid;
		grid-template-rows: auto minmax(0, 1fr);
	}
	dialog::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	.field {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0 0.5rem 0 1.25rem;
		border-bottom: 1px solid hsl(var(--color-border-primary));
	}
	.field > :global(svg) {
		flex: none;
		width: 1.5rem;
		height: 1.5rem;
		color: hsl(var(--color-text-secondary));
	}
	input {
		flex: 1;
		min-width: 0;
		height: 3.75rem;
		font: inherit;
		font-size: 1.125rem;
		outline: none;
	}
	input::placeholder {
		color: hsl(var(--color-text-tertiary));
	}
	.x {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		border-radius: 50%;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
	}
	.x:hover {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.x :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}

	.body {
		padding: 0.5rem;
		overflow-y: auto;
		scroll-padding: 0.5rem;
		transition: opacity 0.15s;
	}
	/* only when the answer takes a while */
	.behind {
		opacity: 0.6;
		transition-delay: 0.3s;
	}
	h2 {
		padding: 0.5rem 0.75rem;
		font-size: 1rem;
		font-weight: 600;
		color: hsl(var(--color-text-secondary));
	}
	.recording + .recording {
		margin-top: 0.25rem;
	}
	.head,
	.passage {
		display: flex;
		gap: 0.875rem;
		padding: 0.5rem 0.75rem;
		border-radius: 0.625rem;
		text-decoration: none;
	}
	.head {
		align-items: center;
		min-height: 3.75rem;
	}
	.passage {
		min-height: var(--hit);
	}
	.at {
		background: hsl(var(--color-bg-secondary));
	}
	.text {
		flex: 1;
		min-width: 0;
	}
	.text > * {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	strong {
		font-weight: 600;
	}
	.fields,
	.day,
	.time,
	.rest {
		color: hsl(var(--color-text-secondary));
	}
	.fields > span + span {
		margin-left: 1rem;
	}
	.day {
		flex: none;
		white-space: nowrap;
	}
	/* the times stand under the symbol, the passages under the name */
	.time {
		flex: none;
		width: 2.75rem;
		text-align: right;
		white-space: nowrap;
		font-variant-numeric: tabular-nums;
	}
	.said {
		min-width: 0;
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		overflow-wrap: anywhere;
	}
	.said b {
		font-weight: 600;
	}
	mark {
		background: hsl(var(--color-green-50));
		color: hsl(var(--color-neutral-100));
		border-radius: 3px;
	}
	.rest {
		padding: 0.25rem 0.75rem 0.5rem 4.375rem;
	}
	.none {
		padding: 1rem 0.75rem;
		color: hsl(var(--color-text-secondary));
	}
	.none strong {
		color: hsl(var(--color-text-primary));
	}
	@media (max-width: 720px) {
		dialog {
			margin-top: 1rem;
			max-height: calc(100dvh - 2rem);
		}
		.day {
			display: none;
		}
	}
</style>
