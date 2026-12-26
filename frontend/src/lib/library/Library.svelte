<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The library: recordings and images in one list, grouped by day, two lines each and without
     buttons of their own except "…". Only the rows in sight are in the page, so five thousand files
     scroll like fifty; the window scrolls, so the browser finds its place again. What can be done
     with a row is in its menu ("…" or the right mouse button, Actions.svelte) and, once something is
     selected, in the bar at the bottom. A click opens a recording; with the preview beside the list
     (Preview.svelte) it shows it there, and a double-click opens it. -->
<script>
	import { onMount, tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ANNEHMEN, dauer, getJSON } from '$lib/api.js';
	import Abspielen from '$lib/live/Abspielen.svelte';
	import { meldung, schritt } from '$lib/meldungen.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import { HANDBUCH, MIT_MOLIRI, MOLIRI } from '$lib/moliri-links.js';
	import MoliriLogo from '$lib/MoliriLogo.svelte';
	import plural from '../../locales/plural.js';
	import Actions from './Actions.svelte';
	import { intake } from './intake.svelte.js';
	import { notice } from './notice.svelte.js';
	import Preview from './Preview.svelte';
	import RowIcon from './RowIcon.svelte';
	import RowMenu from './RowMenu.svelte';
	import { ACTIVE, FILTERS, hasFile, inSection, library, reason, recordingUrl, sectionOf, sectionUrl } from './store.svelte.js';

	/** @typedef {import('./store.svelte.js').Recording} Recording */

	/** the heights of a row and of the line of a day, in px (as below in the styles) */
	const ROW = 72;
	const DAY = 48;
	/** rows drawn above and below the window, so that quick scrolling does not run into white */
	const SPARE = 12;
	/** from this width on there is room for the preview (the editor's breakpoint) */
	const ROOMY = 1180;

	// ---- what is listed ----
	const section = $derived(sectionOf(page.url));
	const show = $derived(FILTERS.find((f) => f === page.url.searchParams.get('show')) ?? 'all');
	const folder = $derived(library.folders.folders.find((f) => f.path === section) ?? null);
	const heading = $derived(
		section === 'all'
			? /* @wc-context: sidebar_all */ /* @wc-include */ 'All'
			: section === 'trash'
				? /* @wc-include */ 'Trash'
				: section === 'live'
					? /* @wc-include */ 'Live'
					: section.startsWith('tag:')
						? section.slice(4)
						: (folder?.name ?? '')
	);

	const here = $derived((library.recordings ?? []).filter((r) => inSection(r, section)));
	/** what waits or runs, by name; a string, so that a mere progress leaves the list alone */
	const busyKey = $derived(library.active.map((j) => j.audio).join('\n'));
	const busy = $derived(new Set(busyKey ? busyKey.split('\n') : []));
	const todo = $derived(here.filter((r) => !r.summary && !r.image && hasFile(r) && !busy.has(r.name)));
	const working = $derived(here.filter((r) => busy.has(r.name)));
	/** who had a live recording made; one whose note is gone was made by hand @param {Recording} r */
	const maker = (r) => (r.source !== 'live' ? '' : !r.live || r.live.kind === 'dauer' ? 'hand' : r.live.kind === 'diktat' ? 'dictated' : 'apps');
	const filtered = $derived(
		section === 'trash' || show === 'all'
			? here
			: show === 'todo'
				? todo
				: show === 'images'
					? here.filter((r) => r.image)
					: show === 'active'
						? working
						: here.filter((r) => maker(r) === show)
	);

	const words = $derived(library.query.trim().toLowerCase());
	/** the live recordings in whose whole text the words stand: the list has only the beginning of it @type {Set<string>} */
	let inText = $state.raw(new Set());
	$effect(() => {
		const q = words;
		if (q.length < 2) {
			inText = new Set();
			return;
		}
		const t = setTimeout(async () => {
			const r = await getJSON(`/api/live/find?q=${encodeURIComponent(q)}`).catch(() => null);
			if (r && q === words) inText = new Set(r.ids);
		}, 150);
		return () => clearTimeout(t);
	});
	const found = $derived(
		words
			? filtered.filter(
					(r) =>
						(r.live && inText.has(r.live.id)) ||
						[r.title, r.file, r.dir ?? '', r.summary?.preview ?? '', r.live?.preview ?? '', ...r.tags, ...(r.summary?.speakers ?? []).map((s) => s.name)].some((t) => t.toLowerCase().includes(words))
				)
			: filtered
	);
	/** the day something stands under: in the trash, the day it went there @param {Recording} r */
	const when = (r) => (section === 'trash' ? (r.hiddenAt ?? 0) : r.when);
	const length = (/** @type {Recording} */ r) => r.summary?.duration || r.media?.duration || r.live?.duration || 0;
	const collator = new Intl.Collator(getLocale(), { numeric: true });
	const list = $derived(
		found.toSorted(
			library.sort === 'name'
				? (a, b) => collator.compare(a.title, b.title)
				: library.sort === 'length'
					? (a, b) => length(b) - length(a) || b.when - a.when
					: (a, b) => when(b) - when(a) || collator.compare(a.title, b.title)
		)
	);

	/** the filters of the live recordings: who had them made */
	const LIVE_FILTERS = [
		{ show: 'hand', name: /* @wc-include */ 'By hand' },
		{ show: 'dictated', name: /* @wc-include */ 'Dictations' },
		{ show: 'apps', name: /* @wc-include */ 'From apps' }
	];

	// ---- days and rows, with where each one stands ----
	const dayOf = (/** @type {number} */ sec) => {
		if (!sec) return -1;
		const d = new Date(sec * 1000);
		return d.getFullYear() * 10000 + d.getMonth() * 100 + d.getDate();
	};
	const rows = $derived.by(() => {
		/** @type {({ r: Recording, i: number } | { day: number })[]} */
		const out = [];
		/** @type {number[]} */
		const tops = [];
		/** the place of a recording in rows @type {number[]} */
		const at = [];
		let y = 0;
		let day = 0;
		const days = library.sort === 'date';
		list.forEach((r, i) => {
			const d = days ? dayOf(when(r)) : 0;
			if (d !== day) {
				day = d;
				out.push({ day: when(r) });
				tops.push(y);
				y += DAY;
			}
			at.push(out.length);
			out.push({ r, i });
			tops.push(y);
			y += ROW;
		});
		return { out, tops, at, height: y };
	});
	/** the last row that begins at or above y @param {number} y */
	function rowAt(y) {
		let a = 0;
		let b = rows.tops.length - 1;
		while (a < b) {
			const m = (a + b + 1) >> 1;
			if (rows.tops[m] <= y) a = m;
			else b = m - 1;
		}
		return a;
	}

	// ---- the rows in sight ----
	/** the list, whose height is that of all its rows @type {HTMLElement | undefined} */
	let box = $state();
	let headHeight = $state(0);
	/** where the list begins in the page */
	let start = $state(0);
	let scrollY = $state(0);
	let innerHeight = $state(800);
	let innerWidth = $state(1280);
	const measure = () => box && (start = box.getBoundingClientRect().top + window.scrollY);
	// what stands above the list (a hint, a strip) moves it
	$effect(() => {
		if (!box) return;
		measure();
		const o = new ResizeObserver(measure);
		o.observe(/** @type {HTMLElement} */ (box.parentElement));
		o.observe(document.body);
		return () => o.disconnect();
	});

	/** the upper edge of what is to be seen of the list */
	const top = $derived(Math.max(0, scrollY + headHeight - start));
	const first = $derived(Math.max(0, rowAt(top) - SPARE));
	const last = $derived(Math.min(rows.out.length, rowAt(scrollY + innerHeight - start) + SPARE + 1));
	const visible = $derived.by(() => {
		const v = rows.out.slice(first, last).map((r, k) => ({ r, y: rows.tops[first + k] }));
		// the row with the focus stays, however far one scrolls: without it the keyboard would lose its place
		const k = focused ? rows.at[active] : undefined;
		if (k !== undefined && (k < first || k >= last)) v.push({ r: rows.out[k], y: rows.tops[k] });
		return v;
	});
	/** the day of the rows at the upper edge stays readable while they pass */
	const dayAtTop = $derived.by(() => {
		if (library.sort !== 'date' || !rows.out.length || top <= 0) return null;
		const x = rows.out[rowAt(top)];
		return 'day' in x ? x.day : when(x.r);
	});

	const today = (/** @type {number} */ sec) => {
		const d = new Date(sec * 1000);
		const n = new Date();
		return Math.round((new Date(n.getFullYear(), n.getMonth(), n.getDate()).getTime() - new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()) / 864e5);
	};
	/** @param {number} sec */
	function dayName(sec) {
		if (!sec) return /* @wc-include */ 'Earlier'; // hidden before there was a trash
		const ago = today(sec);
		if (ago === 0) return /* @wc-include */ 'Today';
		if (ago === 1) return /* @wc-include */ 'Yesterday';
		const d = new Date(sec * 1000);
		return d.toLocaleDateString(getLocale(), { weekday: 'long', day: 'numeric', month: 'long', ...(d.getFullYear() !== new Date().getFullYear() && { year: 'numeric' }) });
	}
	/** beside the row: the time under its day, else the date @param {Recording} r */
	function whenShort(r) {
		const d = new Date((when(r) || r.when) * 1000);
		if (library.sort === 'date' && when(r)) return d.toLocaleTimeString(getLocale(), { hour: '2-digit', minute: '2-digit' });
		return d.toLocaleDateString(getLocale(), { day: 'numeric', month: 'short', ...(d.getFullYear() !== new Date().getFullYear() && { year: 'numeric' }) });
	}
	const ending = (/** @type {string} */ n) => (n.match(/\.([^.]+)$/)?.[1] ?? '').toUpperCase();
	/** where it lies, as far as the section does not say so @param {Recording} r */
	function where(r) {
		if (r.source === 'live') return section === 'live' ? '' : /* @wc-include */ 'Live';
		if (r.source !== 'folder') return '';
		return section === r.folder ? (r.dir ?? '') : (library.folders.folders.find((f) => f.path === r.folder)?.name ?? '');
	}
	const count = (/** @type {number} */ n) => n.toLocaleString(getLocale());

	// ---- the keyboard: one row at a time is reached with Tab, the arrow keys move ----
	/** the row the Tab key leads to */
	let active = $state(0);
	/** the focus is in the list */
	let focused = $state(false);
	$effect(() => {
		if (active >= list.length) active = Math.max(0, list.length - 1);
	});

	/** @param {number} i @param {'link' | 'none'} [focus] */
	async function toRow(i, focus = 'link') {
		if (!list.length) return;
		active = Math.max(0, Math.min(i, list.length - 1));
		const y = start + rows.tops[rows.at[active]];
		const above = library.sort === 'date' ? headHeight + DAY : headHeight;
		const below = sel.size || playing ? 112 : 16;
		if (y < scrollY + above) window.scrollTo({ top: y - above });
		else if (y + ROW > scrollY + innerHeight - below) window.scrollTo({ top: y + ROW - innerHeight + below });
		if (previewing && focus === 'link') chosen = list[active].name;
		if (focus === 'none') return;
		focused = true;
		await tick();
		/** @type {HTMLElement | null | undefined} */ (box?.querySelector(`[data-row="${active}"] .open`))?.focus({ preventScroll: true });
	}
	// a row that goes (to the trash, say) hands the focus to the one that takes its place
	$effect.pre(() => {
		list;
		if (!untrack(() => focused)) return;
		const had = document.activeElement;
		tick().then(() => {
			if (had && had !== document.body && !had.isConnected && document.activeElement === document.body) toRow(active);
		});
	});

	/** @param {KeyboardEvent} e */
	function key(e) {
		const t = /** @type {HTMLElement} */ (e.target);
		if (t.closest('input, textarea, select, dialog, [role=menu]')) return;
		const inList = !!box?.contains(t);
		const pageful = Math.max(1, Math.floor((innerHeight - headHeight) / ROW) - 1);
		const to = /** @type {Record<string, number>} */ ({
			ArrowDown: active + 1,
			ArrowUp: active - 1,
			PageDown: active + pageful,
			PageUp: active - pageful,
			Home: 0,
			End: list.length - 1
		})[e.key];
		if (inList && to !== undefined && !e.altKey && !e.ctrlKey) {
			e.preventDefault();
			const target = Math.max(0, Math.min(to, list.length - 1));
			if (e.shiftKey) {
				if (anchor < 0) anchor = active;
				range(target);
			}
			toRow(target);
		} else if (inList && e.key === ' ' && t.classList.contains('open')) {
			e.preventDefault();
			pick(active, false);
		} else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a' && list.length) {
			e.preventDefault();
			all();
		} else if (e.key === 'Escape' && sel.size) clear();
		else if (e.key === 'Delete' && section !== 'trash') {
			if (picked.length) actions.trash(picked);
			else if (inList && list[active]) actions.trash([list[active]]);
		}
	}

	// ---- selection ----
	/** @type {Set<string>} */
	let sel = $state.raw(new Set());
	/** where a range begins (Shift) */
	let anchor = -1;
	const picked = $derived(sel.size ? list.filter((r) => sel.has(r.name)) : []);
	const pickedSound = $derived(picked.filter((r) => !r.image && !r.summary && hasFile(r) && !busy.has(r.name)));
	const pickedImages = $derived(picked.filter((r) => r.image && !r.summary && !busy.has(r.name)));
	const pickedBusy = $derived(picked.filter((r) => busy.has(r.name)));
	const pickedOwn = $derived(picked.filter((r) => r.source !== 'folder'));
	function clear() {
		sel = new Set();
		anchor = -1;
	}
	/** @param {number} to */
	function range(to) {
		const next = new Set(sel);
		for (let k = Math.min(anchor, to); k <= Math.max(anchor, to); k++) next.add(list[k].name);
		sel = next;
	}
	/** @param {number} i @param {boolean} shift */
	function pick(i, shift) {
		active = i;
		if (shift && anchor >= 0 && anchor < list.length) return range(i);
		const next = new Set(sel);
		if (!next.delete(list[i].name)) next.add(list[i].name);
		anchor = i;
		sel = next;
	}
	const all = () => (sel = new Set(list.map((r) => r.name)));

	// ---- the preview beside the list ----
	const roomy = $derived(innerWidth >= ROOMY);
	const previewing = $derived(library.preview && roomy && section !== 'trash');
	/** the recording in the preview, by name */
	let chosen = $state('');
	const inPreview = $derived(previewing ? (library.byName.get(chosen) ?? list[0] ?? null) : null);

	/** @param {MouseEvent} e @param {Recording} r @param {number} i */
	function click(e, r, i) {
		if (e.ctrlKey || e.metaKey || e.shiftKey) {
			e.preventDefault();
			pick(i, e.shiftKey);
			return;
		}
		active = i;
		// Enter comes as a click without a mouse (detail 0) and opens, as the double-click does
		if (!previewing || e.detail !== 1) return;
		e.preventDefault();
		chosen = r.name;
	}

	// ---- listening ----
	let playing = $state(/** @type {Recording | null} */ (null));

	// ---- menus ----
	/** @type {Actions} */
	let actions;
	/** the row whose menu is open */
	let menuOn = $state('');
	/** @type {RowMenu} */
	let folderMenu;

	/** @param {MouseEvent} e @param {Recording} r @param {boolean} [button] */
	function openMenu(e, r, button) {
		menuOn = r.name;
		actions.open(e, sel.size > 1 && sel.has(r.name) ? picked : [r], button);
	}

	/** @param {Event & { currentTarget: HTMLInputElement }} e */
	function addFiles(e) {
		const files = [...(e.currentTarget.files ?? [])];
		e.currentTarget.value = '';
		if (files.length) intake.add(files);
	}

	/** Connects the folder next to the EXE as suggested, or turns the suggestion down.
	 * @param {boolean} yes @param {string} path */
	async function suggestion(yes, path) {
		try {
			await (yes ? library.connect(path) : library.changeFolders('decline', path));
		} catch (e) {
			notice.fail(e);
		}
	}

	// ---- moving about ----
	// another section or filter: the selection belongs to the one before
	$effect(() => {
		section;
		show;
		untrack(() => {
			clear();
			active = 0;
		});
	});
	// a search belongs to the section; it stays when one opens a recording and comes back
	let searchedIn = '';
	$effect(() => {
		const s = section;
		untrack(() => {
			if (searchedIn && searchedIn !== s) library.query = '';
			searchedIn = s;
		});
	});
	// a disconnected folder and a tag no recording has any more are no sections any more
	$effect(() => {
		if (!library.exists(section)) goto('/', { replaceState: true });
	});
	// where "back" from an opened recording leads
	$effect(() => library.setBack(sectionUrl(section, show)));

	// "Search" in the sidebar leads into the search field
	/** @type {HTMLInputElement | undefined} */
	let searchField = $state();
	$effect(() => {
		if (!library.searchWanted || !searchField) return;
		library.searchWanted = false;
		searchField.focus();
	});

	// what was just added is shown, wherever its day puts it
	$effect(() => {
		if (!library.added) return;
		const i = list.findIndex((r) => r.name === library.added);
		if (i < 0) return;
		untrack(() => {
			if (previewing) chosen = library.added;
			library.added = '';
			toRow(i, 'none');
		});
	});

	onMount(() => {
		library.watched = true;
		library.look();
		library.loadJobs();
		return () => {
			library.watched = false;
			library.searchWanted = false;
			library.added = '';
		};
	});
</script>

<svelte:head><title>{heading} · Transcribe by Moliri</title></svelte:head>
<svelte:window bind:scrollY bind:innerHeight bind:innerWidth onkeydown={key} />

{#snippet add(/** @type {boolean} */ filled)}
	<label class="add" class:filled>
		<IconMaterialSymbolsAddRounded aria-hidden="true" />Add files
		<input class="sr" type="file" accept={ANNEHMEN} multiple onchange={addFiles} />
	</label>
{/snippet}

<div class="page" class:beside={!!inPreview}>
	<main>
		<header bind:offsetHeight={headHeight}>
			<div class="line">
				<h1 title={folder?.path}>{heading}</h1>
				{#if folder}
					<button
						type="button"
						class="round"
						title="Folder"
						aria-label="Menu of the folder {folder.name}"
						aria-haspopup="menu"
						onclick={(e) => {
							const r = e.currentTarget.getBoundingClientRect();
							folderMenu.open(r.left, r.bottom + 4, [{ label: /* @wc-include */ 'Disconnect folder', icon: IconMaterialSymbolsLinkOffRounded, run: () => library.disconnect(folder) }]);
						}}><IconMaterialSymbolsMoreHoriz aria-hidden="true" /></button
					>
				{/if}
				<span class="space"></span>
				{#if library.recordings?.length}
					<label class="search">
						<IconMaterialSymbolsSearchRounded aria-hidden="true" />
						<span class="sr">Search the library</span>
						<input
							class="feld"
							type="search"
							placeholder="Name, speaker or text"
							bind:value={library.query}
							bind:this={searchField}
							onkeydown={(e) => {
								if (e.key === 'ArrowDown') {
									e.preventDefault();
									toRow(0);
								} else if (e.key === 'Escape') library.query = '';
							}}
						/>
					</label>
				{/if}
				{#if section === 'trash'}
					{@const mine = here.filter((r) => r.source !== 'folder')}
					{#if mine.length}
						<button type="button" class="add" onclick={() => actions.erase(here)}><IconMaterialSymbolsDeleteForeverOutlineRounded aria-hidden="true" />Empty trash</button>
					{/if}
				{:else if section === 'live'}
					<a class="add" href="/live"><IconMaterialSymbolsTuneRounded aria-hidden="true" />Set up recording</a>
				{:else}{@render add(!library.folders.hint && !!library.recordings?.length)}{/if}
			</div>
			<div class="line tools">
				{#if section === 'trash'}
					<p class="about">Nothing here is deleted on its own. Transcribe never deletes files in connected folders.</p>
				{:else}
					<nav class="filters" aria-label="Filter">
						<a href={sectionUrl(section)} aria-current={show === 'all' ? 'true' : undefined} data-sveltekit-replacestate data-sveltekit-keepfocus
							>{/* @wc-context: library_filter */ /* @wc-include */ 'All'}</a
						>
						{#if section === 'live'}
							{#each LIVE_FILTERS as f (f.show)}
								<a href={sectionUrl(section, f.show)} aria-current={show === f.show ? 'true' : undefined} data-sveltekit-replacestate data-sveltekit-keepfocus>{f.name}</a>
							{/each}
						{:else}
							<a href={sectionUrl(section, 'todo')} aria-current={show === 'todo' ? 'true' : undefined} data-sveltekit-replacestate data-sveltekit-keepfocus
								>To do{#if todo.length}<span>{count(todo.length)}</span>{/if}</a
							>
							<a href={sectionUrl(section, 'images')} aria-current={show === 'images' ? 'true' : undefined} data-sveltekit-replacestate data-sveltekit-keepfocus>Images</a>
						{/if}
						{#if working.length || show === 'active'}
							<a href={sectionUrl(section, 'active')} aria-current={show === 'active' ? 'true' : undefined} data-sveltekit-replacestate data-sveltekit-keepfocus
								>In progress{#if working.length}<span>{count(working.length)}</span>{/if}</a
							>
						{/if}
					</nav>
				{/if}
				<span class="space"></span>
				{#if show === 'active' && working.length > 1}
					<button type="button" class="quiet" onclick={() => library.cancel(section === 'all' ? undefined : working.map((r) => r.name))}>Cancel all</button>
				{/if}
				<label class="sort">
					<span class="sr">Sort by</span>
					<select class="feld" value={library.sort} onchange={(e) => library.sortBy(/** @type {any} */ (e.currentTarget.value))}>
						<option value="date">Date</option>
						<option value="name">Name</option>
						<option value="length">Length</option>
					</select>
				</label>
				{#if roomy && section !== 'trash'}
					<button type="button" class="round" class:on={library.preview} title="Preview beside the list" aria-label="Preview beside the list" aria-pressed={library.preview} onclick={() => library.togglePreview()}>
						<IconMaterialSymbolsRightPanelOpenOutlineRounded aria-hidden="true" />
					</button>
				{/if}
			</div>
			<!-- the day whose rows pass under the head -->
			{#if dayAtTop !== null}<div class="day at-top" aria-hidden="true">{dayName(dayAtTop)}</div>{/if}
		</header>

		{#if library.offline}
			<p class="strip error" role="alert">
				No connection to Transcribe. Is the app still running?
				{#if library.active.length}If it was closed, the transcription has stopped too: after a restart you can start it again with “Try
					again”.{/if}
			</p>
		{:else if library.active.length && (library.paused || library.liveHolds || library.settingUp)}
			<div class="strip" role="status">
				<IconMaterialSymbolsPauseCircleOutlineRounded aria-hidden="true" />
				<p>
					{#if library.paused}
						Paused until you resume, even across a restart. The running transcription stays where it is.
					{:else if library.settingUp}
						Transcribe is still downloading. What waits here starts by itself as soon as that is done.
					{:else}
						Paused while a live recording is running. Afterwards it continues on its own from the same point.
					{/if}
				</p>
				{#if library.paused}<button type="button" class="quiet" onclick={() => library.pause()}>Resume</button>{/if}
			</div>
		{/if}

		{#if library.folders.hint}
			{@const h = library.folders.hint}
			<aside class="hint" aria-labelledby="h-hint">
				<IconMaterialSymbolsCreateNewFolderOutlineRounded aria-hidden="true" />
				<div>
					<h2 id="h-hint">
						{h.count >= 1000
							? /* @wc-include */ 'There are many recordings next to Transcribe'
							: plural(h.count, ['There is one recording next to Transcribe', 'There are # recordings next to Transcribe'])}
					</h2>
					<p>
						{#if h.count === 1}In the folder “{h.name}”. Once connected, it shows up here without being copied, and the transcripts
							are saved right next to it.{:else}In the folder “{h.name}” and its subfolders. Once connected, everything shows up here
							without being copied, and the transcripts are saved right next to it.{/if}
					</p>
				</div>
				<div class="both">
					<Button type="primary" size="large" onclick={() => suggestion(true, h.path)}>Connect folder</Button>
					<Button type="tertiary" size="large" onclick={() => suggestion(false, h.path)}>No, thanks</Button>
				</div>
			</aside>
		{/if}

		{#if folder}
			<p class="about folder">
				{#if !folder.exists}
					<span class="error">The folder can’t be reached right now.</span>
				{:else if folder.full}
					<span class="error">This folder holds more files than fit into the library ({count(library.folders.limit ?? 0)} from all connected folders). The others are left out: connect a subfolder instead.</span>
				{:else if library.folders.sidecar}
					Transcripts are saved as files next to the recordings, for everyone who shares the folder.
				{:else}
					Transcripts stay in Transcribe only (Settings, Folders).
				{/if}
			</p>
		{/if}

		{#if library.recordings === null}
			<p class="empty">Loading the library…</p>
		{:else if list.length}
			<!-- the heading of the day stands in the list as a row of its own; the keyboard moves among the recordings -->
			<div
				class="rows"
				class:selecting={sel.size}
				role="list"
				aria-label="Recordings and images"
				bind:this={box}
				style:height="{rows.height}px"
				onfocusin={() => (focused = true)}
				onfocusout={(e) => (focused = !!box?.contains(/** @type {Node | null} */ (e.relatedTarget)))}
			>
				{#each visible as { r: x, y } ('day' in x ? 'd' + x.day : x.r.name)}
					{#if 'day' in x}
						<h2 class="day" style:top="{y}px">{dayName(x.day)}</h2>
					{:else}
						{@const { r, i } = x}
						{@const job = library.jobOf.get(r.name)}
						{@const works = !!job && ACTIVE.includes(job.status)}
						{@const pct = Math.round((job?.progress || 0) * 100)}
						{@const on = sel.has(r.name)}
						{@const reach = i === active ? 0 : -1}
						<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
						<div
							class="row"
							class:on
							class:menued={menuOn === r.name}
							class:shown={inPreview?.name === r.name}
							role="listitem"
							aria-setsize={list.length}
							aria-posinset={i + 1}
							data-row={i}
							style:top="{y}px"
							oncontextmenu={(e) => openMenu(e, r)}
						>
							<a
								class="open"
								href={recordingUrl(r)}
								tabindex={reach}
								aria-label={r.title}
								aria-describedby="s{i}"
								aria-current={inPreview?.name === r.name ? 'true' : undefined}
								draggable="false"
								onclick={(e) => click(e, r, i)}
								ondblclick={() => previewing && goto(recordingUrl(r))}
								onfocus={() => (active = i)}
							></a>
							<button class="check" type="button" role="checkbox" tabindex={reach} aria-checked={on} aria-label="Select {r.title}" onclick={(e) => pick(i, e.shiftKey)}>
								<span class="pic"><RowIcon {r} /></span>
								<span class="tick">{#if on}<IconMaterialSymbolsCheckRounded aria-hidden="true" />{/if}</span>
							</button>
							<div class="text">
								<p class="title">
									<span>{r.title}</span>{#each r.tags.slice(0, 3) as t (t)}<em>{t}</em>{/each}{#if r.tags.length > 3}<em>+{r.tags.length - 3}</em>{/if}
								</p>
								<p class="second" id="s{i}" class:failed={job?.status === 'error' || (r.live?.error && !r.summary && !works)} class:quiet={!r.summary && !r.live?.preview}>
									{#if job && works}
										{#if library.offline}
											unknown
										{:else if job.status === 'queued'}
											Waiting
										{:else}
											<span class="bar" class:rests={job.status === 'paused'}><i style:width="{pct}%"></i></span>
											{job.status === 'canceling' ? /* @wc-include */ 'Cancelling…' : job.status === 'paused' ? /* @wc-include */ 'Paused' : job.step ? schritt(job.step) : /* @wc-include */ 'Starting…'}
										{/if}
									{:else if job?.status === 'error'}
										{reason(job)}
									{:else if r.summary}
										{r.summary.preview || /* @wc-include */ 'No text recognised.'}
									{:else if r.live?.running}
										<span class="runs" aria-hidden="true"></span>Recording…
									{:else if r.live?.error}
										{meldung(r.live.errorMsg, r.live.error)}
									{:else if r.live}
										{r.live.preview || /* @wc-include */ 'Nothing was recognised.'}
									{:else if r.image}
										Text not read yet
									{:else}
										Not transcribed yet
									{/if}
								</p>
							</div>
							<div class="meta">
								<span class="len" class:now={works}>
									{#if works && job?.status !== 'queued'}{pct} %{:else if r.image}{ending(r.name)}{:else}{length(r) ? dauer(length(r)) : ''}{/if}
								</span>
								<span class="from">{#if where(r)}<span class="where">{where(r)} ·&nbsp;</span>{/if}{whenShort(r)}</span>
							</div>
							<button class="round more" type="button" tabindex={reach} title="More" aria-label="More for {r.title}" aria-haspopup="menu" onclick={(e) => openMenu(e, r, true)}>
								<IconMaterialSymbolsMoreHoriz aria-hidden="true" />
							</button>
						</div>
					{/if}
				{/each}
			</div>
		{:else if words}
			<div class="empty"><strong>{/* @wc-context: library_search */ /* @wc-include */ `Nothing found for “${library.query}”.`}</strong></div>
		{:else if section === 'trash'}
			<div class="empty">
				<IconMaterialSymbolsDeleteOutlineRounded aria-hidden="true" />
				<strong>The trash is empty</strong>
			</div>
		{:else if !library.recordings.length}
			<div class="empty welcome">
				<IconMaterialSymbolsLibraryMusicOutlineRounded aria-hidden="true" />
				<strong>Drop a recording here</strong>
				<span>Audio, video or images. Transcribe starts right away and writes down who says what.</span>
				<div class="both">
					<label class="add" class:filled={!library.folders.hint}>
						Choose files
						<input class="sr" type="file" accept={ANNEHMEN} multiple onchange={addFiles} />
					</label>
					<Button type="secondary" size="large" onclick={() => (library.connecting = true)}>Connect folder</Button>
				</div>
			</div>
			<!-- for those new to Transcribe: where it comes from, and that it is whole without Moliri -->
			<aside class="moliri" aria-labelledby="h-moliri">
				<MoliriLogo class="moliri-sign" />
				<div>
					<h3 id="h-moliri">Transcribe by Moliri</h3>
					<p>
						Transcribe runs on its own on your computer, without an account, and your recordings stay here. It is
						also the companion app to the museum database Moliri: once connected, you dictate into Moliri’s text
						fields, and Transcribe reads the text from scans.
					</p>
					<ul>
						<li><a href={HANDBUCH} target="_blank" rel="noopener">Read the manual</a></li>
						<li><a href={MIT_MOLIRI} target="_blank" rel="noopener">Connect to Moliri</a></li>
						<li><a href={MOLIRI} target="_blank" rel="noopener">Get to know Moliri</a></li>
					</ul>
				</div>
			</aside>
		{:else}
			<div class="empty">
				{#if show === 'todo' && here.length}
					<strong>Nothing to do</strong>
					<span>Every recording here is transcribed.</span>
				{:else if show === 'images'}
					<strong>No images here</strong>
				{:else if section === 'live' && show === 'all'}
					<strong>No live recordings yet</strong>
					<span>“Record” in the sidebar writes down what is said while people speak. Dictations and what apps send are kept here too.</span>
				{:else if show === 'active'}
					<strong>Nothing in progress</strong>
				{:else}
					<strong>Nothing here yet</strong>
				{/if}
			</div>
		{/if}
	</main>

	{#if inPreview}
		<div class="aside">
			<Preview r={inPreview} onmenu={(e) => actions.open(e, [inPreview], true)} ontranscribe={() => actions.transcribe([inPreview])} />
		</div>
	{/if}
</div>

{#if playing}
	<div class="player" role="region" data-bottom-bar aria-label="Playback">
		<div class="what">
			<strong>{playing.title}</strong>
			{#if playing.title !== playing.file && playing.file}<span>{playing.file}</span>{/if}
		</div>
		{#key playing.name}<Abspielen datei={playing.name} titel={playing.title} sofort />{/key}
		<button type="button" class="round" aria-label="Close playback" title="Close" onclick={() => (playing = null)}>
			<IconMaterialSymbolsCloseRounded aria-hidden="true" />
		</button>
	</div>
{/if}

{#if sel.size}
	<div class="bar-place" data-selection-bar>
		<div class="selection" role="toolbar" aria-label="Selection">
			<strong aria-live="polite">{count(sel.size)} selected</strong>
			{#if sel.size < list.length}<button type="button" onclick={all}>Select all {count(list.length)}</button>{/if}
			<span class="rule"></span>
			{#if section === 'trash'}
				<button type="button" onclick={() => actions.restore(picked)}><IconMaterialSymbolsRestoreFromTrashOutlineRounded aria-hidden="true" />Put back</button>
				{#if pickedOwn.length}
					<button type="button" onclick={() => actions.erase(picked)}><IconMaterialSymbolsDeleteForeverOutlineRounded aria-hidden="true" />Delete forever</button>
				{/if}
			{:else}
				{#if pickedSound.length}
					<button type="button" onclick={() => actions.transcribe(pickedSound)}
						><IconMaterialSymbolsGraphicEqRounded aria-hidden="true" />Transcribe{#if pickedSound.length < picked.length}&nbsp;{count(pickedSound.length)}{/if}</button
					>
				{/if}
				{#if pickedImages.length}
					<button type="button" onclick={() => actions.transcribe(pickedImages)}
						><IconMaterialSymbolsDocumentScannerOutlineRounded aria-hidden="true" />Read text{#if pickedImages.length < picked.length}&nbsp;{count(pickedImages.length)}{/if}</button
					>
				{/if}
				{#if pickedBusy.length}
					<button type="button" onclick={() => (library.cancel(pickedBusy.map((r) => r.name)), clear())}
						><IconMaterialSymbolsStopCircleOutlineRounded aria-hidden="true" />{/* @wc-context: library_job */ /* @wc-include */ 'Cancel'}</button
					>
				{/if}
				<button type="button" onclick={() => actions.tag(picked)}><IconMaterialSymbolsSellOutline aria-hidden="true" />Add tags</button>
				<button type="button" onclick={() => actions.trash(picked)}><IconMaterialSymbolsDeleteOutlineRounded aria-hidden="true" />Move to trash</button>
			{/if}
			<button class="x" type="button" aria-label="Clear selection" title="Clear selection (Esc)" onclick={clear}><IconMaterialSymbolsCloseRounded aria-hidden="true" /></button>
		</div>
	</div>
{/if}

<Actions
	bind:this={actions}
	ondone={clear}
	onclose={() => (menuOn = '')}
	onlisten={(r) => {
		playing = r;
	}}
/>
<RowMenu bind:this={folderMenu} />

<style>
	.page.beside {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(24rem, 0.85fr);
	}
	.aside {
		position: sticky;
		top: var(--frame-top);
		height: calc(100dvh - var(--frame-top));
		min-width: 0;
	}
	main {
		min-width: 0;
		min-height: calc(100dvh - var(--frame-top));
		padding-bottom: 7rem;
		background: hsl(var(--color-bg-primary));
	}

	/* ---- the head: it stays while the list passes ---- */
	header {
		position: sticky;
		top: var(--frame-top);
		z-index: 5;
		padding: 0.75rem 1.5rem 0.5rem 2rem;
		background: hsl(var(--color-bg-primary));
	}
	.line {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 3rem;
	}
	.tools {
		margin-top: 0.25rem;
	}
	h1 {
		min-width: 0;
		font-size: 1.625rem;
		letter-spacing: -0.01em;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.space {
		flex: 1;
	}
	.round {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--hit);
		height: var(--hit);
		border-radius: 50%;
		cursor: pointer;
	}
	.round:hover,
	.round.on {
		background: hsl(var(--color-bg-secondary));
	}
	.round.on {
		box-shadow: inset 0 0 0 1px hsl(var(--color-neutral-100));
	}
	.round :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	.search {
		position: relative;
		/* where it is tight, the search field gives way before the name of the section */
		flex: 0 20 20rem;
		min-width: 9rem;
	}
	.search :global(svg) {
		position: absolute;
		left: 0.75rem;
		top: 50%;
		translate: 0 -50%;
		width: 1.375rem;
		height: 1.375rem;
		color: hsl(var(--color-text-secondary));
		pointer-events: none;
	}
	.search .feld {
		width: 100%;
		padding-left: 2.625rem;
		border-radius: 2rem;
	}
	/* Add files: outlined like Moliri's secondary button, filled when nothing else is next */
	.add {
		position: relative;
		display: inline-flex;
		align-items: center;
		gap: 0.375rem;
		min-height: 3rem;
		padding: 0 1.4rem 0 1.1rem;
		border-radius: 2rem;
		box-shadow: inset 0 0 0 2px hsl(var(--color-neutral-100));
		font-weight: 600;
		white-space: nowrap;
		cursor: pointer;
	}
	.add:hover,
	.add.filled {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.add.filled:hover {
		background: color-mix(in oklab, hsl(var(--color-neutral-100)) 80%, hsl(var(--color-neutral-0)));
	}
	.add:focus-within {
		outline: 2px solid hsl(var(--color-border-focus));
		outline-offset: 2px;
	}
	.add :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}
	.filters {
		display: flex;
		gap: 0.25rem;
		margin-left: -0.5rem;
	}
	.filters a,
	.quiet[type='button'] {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		min-height: var(--hit);
		padding: 0 1rem;
		border-radius: 2rem;
		font-weight: 600;
		color: hsl(var(--color-text-secondary));
		text-decoration: none;
		white-space: nowrap;
		cursor: pointer;
	}
	.filters a:hover,
	.quiet[type='button']:hover {
		color: hsl(var(--color-text-primary));
		background: hsl(var(--color-bg-secondary) / 0.6);
	}
	.filters a[aria-current] {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.filters span {
		font-variant-numeric: tabular-nums;
		font-weight: 500;
	}
	.about {
		color: hsl(var(--color-text-secondary));
	}
	.about.folder {
		padding: 0 2rem 0.5rem;
	}
	.error {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}

	/* ---- what stands above the list ---- */
	.strip {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		margin: 0 1.25rem 0.5rem;
		padding: 0.5rem 0.75rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-secondary));
	}
	.strip.error {
		padding: 0.75rem;
		background: hsl(var(--color-red-10));
	}
	.strip :global(svg) {
		flex: none;
		width: 1.5rem;
		height: 1.5rem;
	}
	.strip p {
		flex: 1;
	}
	.hint {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem 1.25rem;
		margin: 0 1.25rem 0.75rem;
		padding: 1.25rem 1.5rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-green-10));
		box-shadow: inset 0 0 0 1px hsl(var(--color-green-100) / 0.5);
	}
	.hint > :global(svg) {
		flex: none;
		width: 2rem;
		height: 2rem;
	}
	.hint > div:first-of-type {
		flex: 1 1 24rem;
	}
	.hint h2 {
		font-size: 1.125rem;
	}
	.hint p {
		color: hsl(var(--color-text-secondary));
	}
	.both {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}

	/* ---- days and rows (ROW, DAY) ---- */
	.rows {
		position: relative;
		overflow-anchor: none;
	}
	.day {
		position: absolute;
		left: 0;
		right: 0;
		height: 48px;
		display: flex;
		align-items: flex-end;
		padding: 0 2rem 0.5rem;
		font-size: 1rem;
		font-weight: 600;
		line-height: 1.4;
		color: hsl(var(--color-text-secondary));
	}
	.day.at-top {
		top: 100%;
		background: hsl(var(--color-bg-primary));
		height: 40px;
	}
	.row {
		position: absolute;
		left: 1.25rem;
		right: 1.25rem;
		height: 72px;
		display: flex;
		align-items: center;
		gap: 0.875rem;
		padding: 0 0.25rem 0 0.75rem;
		border-radius: 0.75rem;
	}
	.row:hover,
	.row.menued,
	.row:focus-within {
		background: hsl(var(--color-bg-secondary) / 0.55);
	}
	.row.shown {
		background: hsl(var(--color-bg-secondary));
	}
	.row.on {
		background: hsl(var(--color-green-10));
	}
	.open {
		position: absolute;
		inset: 0;
		border-radius: inherit;
		-webkit-user-drag: none;
	}
	.open:focus-visible {
		outline: 2px solid hsl(var(--color-border-focus));
		outline-offset: -2px;
	}
	.check {
		position: relative;
		display: grid;
		flex: none;
		width: 2.75rem;
		height: 2.75rem;
		border-radius: 0.625rem;
		cursor: pointer;
	}
	.check > * {
		grid-area: 1 / 1;
	}
	.tick {
		place-self: center;
		display: grid;
		place-items: center;
		width: 1.625rem;
		height: 1.625rem;
		border-radius: 0.5rem;
		border: 2px solid hsl(var(--color-text-secondary));
		background: hsl(var(--color-bg-primary));
		opacity: 0;
	}
	.tick :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}
	.row:hover .tick,
	.check:focus-visible .tick,
	.selecting .tick {
		opacity: 1;
	}
	.row:hover .pic,
	.check:focus-visible .pic,
	.selecting .pic {
		opacity: 0.25;
	}
	.row.on .tick {
		background: hsl(var(--color-neutral-100));
		border-color: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.text {
		flex: 1;
		min-width: 0;
		pointer-events: none;
	}
	.title {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 600;
		font-size: 1.0625rem;
		line-height: 1.5;
	}
	.title span,
	.second {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.title em {
		flex: 0 1 auto;
		min-width: 2.5rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		padding: 0 0.625rem;
		border-radius: 2rem;
		background: hsl(var(--color-bg-secondary));
		font-size: 1rem;
		font-style: normal;
		font-weight: 500;
		line-height: 1.5;
		color: hsl(var(--color-text-secondary));
	}
	.title span {
		flex: 0 1 auto;
		min-width: 6rem;
	}
	.row:is(.shown, :hover) .title em {
		background: hsl(var(--color-bg-primary));
	}
	.second {
		line-height: 1.5;
		color: hsl(var(--color-text-secondary));
	}
	.second.failed {
		color: hsl(var(--color-text-error));
	}
	/* a recording that runs: breathing like on its page */
	.runs {
		display: inline-block;
		width: 0.625rem;
		height: 0.625rem;
		margin-right: 0.5rem;
		border-radius: 50%;
		background: hsl(var(--color-green-100));
		box-shadow: 0 0 0 1px hsl(var(--color-neutral-100) / 0.25);
		animation: breathe 1.2s ease-in-out infinite;
	}
	@keyframes breathe {
		50% {
			opacity: 0.3;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.runs {
			animation: none;
		}
	}
	.bar {
		display: inline-block;
		width: min(12rem, 40%);
		height: 5px;
		margin-right: 0.75rem;
		border-radius: 5px;
		background: hsl(var(--color-neutral-100) / 0.12);
		overflow: hidden;
		vertical-align: middle;
	}
	.bar i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: hsl(var(--color-green-200));
		transition: width 0.4s linear;
	}
	.bar.rests i {
		background: hsl(var(--color-text-secondary));
	}
	.meta {
		flex: none;
		display: grid;
		justify-items: end;
		max-width: 14rem;
		line-height: 1.5;
		color: hsl(var(--color-text-secondary));
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		pointer-events: none;
	}
	.from {
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.len {
		min-height: 1.5em;
	}
	.len.now {
		font-weight: 700;
		color: hsl(var(--color-text-success));
	}
	.more {
		position: relative;
		color: hsl(var(--color-text-secondary));
	}
	.row .more:hover {
		background: hsl(var(--color-neutral-100) / 0.08);
		color: hsl(var(--color-text-primary));
	}

	/* ---- the bar of the selection, in the place of the notice ---- */
	.bar-place {
		position: fixed;
		left: var(--frame-left);
		right: 0;
		bottom: var(--float-bottom);
		z-index: 40;
		display: flex;
		justify-content: center;
		padding: 0 1rem;
		pointer-events: none;
	}
	.selection {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.125rem;
		padding: 0.375rem 0.375rem 0.375rem 1.375rem;
		border-radius: 1.75rem;
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
		box-shadow: 0 16px 32px -12px hsl(var(--color-neutral-100) / 0.6);
		white-space: nowrap;
		pointer-events: auto;
	}
	.selection strong {
		margin-right: 0.5rem;
		font-variant-numeric: tabular-nums;
	}
	.selection button {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		min-height: var(--hit);
		padding: 0 0.875rem;
		border-radius: 2rem;
		font-weight: 600;
		cursor: pointer;
	}
	.selection button:hover {
		background: hsl(var(--color-neutral-0) / 0.16);
	}
	.selection button:focus-visible {
		outline-color: hsl(var(--color-green-100));
	}
	.selection :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}
	.selection .x {
		width: var(--hit);
		padding: 0;
		justify-content: center;
	}
	.rule {
		width: 1px;
		height: 1.5rem;
		margin: 0 0.375rem;
		background: hsl(var(--color-neutral-0) / 0.3);
	}
	/* no room for one line: what is selected and the way out on top, the actions as a list below */
	@media (max-width: 640px) {
		.selection {
			position: relative;
			width: 100%;
			padding: 0.375rem;
			border-radius: 1.25rem;
		}
		.selection strong {
			min-height: var(--hit);
			margin: 0;
			padding-left: 0.875rem;
			align-content: center;
		}
		.selection .rule {
			width: 100%;
			height: 1px;
			margin: 0.25rem 0;
		}
		.selection .rule ~ button:not(.x) {
			width: 100%;
		}
		.selection .x {
			position: absolute;
			top: 0.375rem;
			right: 0.375rem;
		}
	}

	/* ---- playback ---- */
	.player {
		position: fixed;
		left: var(--frame-left);
		right: 0;
		bottom: 0;
		z-index: 30;
		display: flex;
		align-items: center;
		gap: 0.5rem 1.25rem;
		min-height: 4.5rem;
		padding: 0.5rem 1.5rem 0.5rem 2rem;
		background: hsl(var(--color-bg-primary));
		border-top: 1px solid hsl(var(--color-border-primary));
		box-shadow: 0 -8px 24px -16px hsl(var(--color-neutral-100) / 0.4);
	}
	.what {
		display: grid;
		flex: 0 1 18rem;
		min-width: 0;
	}
	.what > * {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.what span {
		color: hsl(var(--color-text-secondary));
	}
	.player > :global(.spieler),
	.player > :global(.fehlt) {
		flex: 1;
	}

	/* ---- nothing to list ---- */
	.empty {
		display: grid;
		justify-items: center;
		gap: 0.5rem;
		padding: 6rem 2rem 3rem;
		text-align: center;
		color: hsl(var(--color-text-secondary));
	}
	.empty > :global(svg) {
		width: 3rem;
		height: 3rem;
	}
	.empty strong {
		font-size: 1.375rem;
		color: hsl(var(--color-text-primary));
	}
	.welcome {
		padding-top: 4rem;
	}
	.welcome .both {
		margin-top: 1rem;
		justify-content: center;
	}
	.moliri {
		display: flex;
		gap: 1.25rem;
		max-width: 46rem;
		margin: 1rem auto 0;
		padding: 1.5rem;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-secondary));
	}
	.moliri :global(.moliri-sign) {
		flex: none;
		width: 2rem;
		height: 2rem;
	}
	.moliri h3 {
		font-size: 1.0625rem;
	}
	.moliri p {
		margin-top: 0.25rem;
		color: hsl(var(--color-text-secondary));
	}
	.moliri ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1.5rem;
		margin: 0.5rem 0 0;
		padding: 0;
		list-style: none;
	}
	.moliri a {
		display: inline-flex;
		align-items: center;
		min-height: var(--hit);
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}

	@media (max-width: 820px) {
		header {
			padding-inline: 1rem;
		}
		.line {
			flex-wrap: wrap;
		}
		.search {
			flex: 1 1 100%;
			order: 1;
		}
		.day,
		.about.folder {
			padding-inline: 1rem;
		}
		.row {
			left: 0.25rem;
			right: 0.25rem;
			gap: 0.625rem;
			padding-left: 0.5rem;
		}
		/* the name needs the room more than the folder does */
		.where {
			display: none;
		}
		.meta {
			max-width: 7.5rem;
		}
		.title em {
			display: none;
		}
		.filters {
			flex-wrap: wrap;
		}
		.player {
			flex-wrap: wrap;
			padding-inline: 1rem;
		}
	}
</style>
