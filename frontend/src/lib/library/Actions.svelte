<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- What can be done with recordings, in one place: the menu of a row or of a selection (open), and
     the dialogs behind it (name and tags, file details, tags for many, deleting for good). The
     library uses it, and the "…" of an opened recording can too. -->
<script>
	import { goto } from '$app/navigation';
	import Beschriften from '$lib/Beschriften.svelte';
	import Dateiinfo from '$lib/Dateiinfo.svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import plural from '../../locales/plural.js';
	import { intake } from './intake.svelte.js';
	import { notice } from './notice.svelte.js';
	import RowMenu from './RowMenu.svelte';
	import { recorder } from './recorder.svelte.js';
	import { ACTIVE, hasFile, library, recordingUrl, titled } from './store.svelte.js';

	/** @typedef {import('./store.svelte.js').Recording} Recording */

	/** opened: the menu belongs to a recording that is open, not to a row (no "Open"); onlisten: plays it (without: no
	 * "Listen"); onagain: transcribes it anew instead (an opened recording
	 * without it has a button of its own for that); ondone: something was done with them, the selection is over; onclose: the menu closed
	 * @type {{ opened?: boolean, onlisten?: (r: Recording) => void, onagain?: (r: Recording) => void, ondone?: () => void, onclose?: () => void }} */
	let { opened = false, onlisten, onagain, ondone, onclose } = $props();

	/** @type {RowMenu} */
	let menu;
	/** @type {Beschriften} */
	let namer;
	/** @type {Dateiinfo} */
	let details;
	let menuLabel = $state('');

	/** Opens the menu for rs where the mouse is, or below the button that was pressed.
	 * @param {MouseEvent} ev @param {Recording[]} rs @param {boolean} [button] */
	export function open(ev, rs, button = false) {
		ev.preventDefault();
		const title = rs[0].title;
		menuLabel = rs.length === 1 ? title : plural(rs.length, ['# file', '# files']);
		// the keyboard's menu key opens it without a place of its own: below what has the focus
		const at = button || (!ev.clientX && !ev.clientY) ? /** @type {HTMLElement} */ (ev.target).closest('button, a, [role=listitem]') : null;
		const r = at?.getBoundingClientRect();
		menu.open(r ? (button ? r.right - 240 : r.left + 16) : ev.clientX, r ? r.bottom + 4 : ev.clientY, items(rs), r ? r.top - 4 : ev.clientY);
	}

	const live = (/** @type {Recording} */ r) => ACTIVE.includes(library.jobOf.get(r.name)?.status ?? '');
	/** only what lies in Transcribe's own folder can be deleted */
	const own = (/** @type {Recording} */ r) => r.source !== 'folder';

	/** @param {Recording[]} rs @returns {import('./RowMenu.svelte').Item[]} */
	function items(rs) {
		const one = rs.length === 1 ? rs[0] : null;
		const job = one ? library.jobOf.get(one.name) : null;
		/** @type {import('./RowMenu.svelte').Item[]} */
		const m = [];
		if (one && !opened) m.push({ label: /* @wc-include */ 'Open', icon: IconMaterialSymbolsOpenInFullRounded, run: () => goto(recordingUrl(one)) });
		if (one?.live?.running) {
			if (one.live.kind === 'dauer') m.push({ label: /* @wc-include */ 'Stop recording', icon: IconMaterialSymbolsStopRounded, run: () => recorder.stop() });
			return m;
		}
		if (one && !one.image && hasFile(one) && onlisten) m.push({ label: /* @wc-include */ 'Listen', icon: IconMaterialSymbolsPlayArrowRounded, run: () => onlisten(one) });
		if (rs.every((r) => r.hidden)) {
			if (one && hasFile(one)) m.push({ label: /* @wc-include */ 'File details', icon: IconMaterialSymbolsInfoOutlineRounded, run: () => details.open(one) });
			m.push({ label: /* @wc-include */ 'Put back', icon: IconMaterialSymbolsRestoreFromTrashOutlineRounded, run: () => restore(rs) });
			if (rs.some(own)) m.push({ label: /* @wc-include */ 'Delete forever', icon: IconMaterialSymbolsDeleteForeverOutlineRounded, danger: true, rule: true, run: () => erase(rs) });
			return m;
		}

		const waiting = rs.filter(live);
		const rest = rs.filter((r) => !live(r) && hasFile(r));
		if (job?.status === 'error') {
			m.push({ label: /* @wc-include */ 'Try again', icon: IconMaterialSymbolsRefreshRounded, run: () => (intake.again([job.audio]), ondone?.()) });
			// an open transcript is saved first, and transcribing it anew asks for the options anyway
			if (one && onagain) m.push({ label: /* @wc-include */ 'Transcribe again', icon: IconMaterialSymbolsGraphicEqRounded, run: () => onagain(one) });
			else m.push({ label: /* @wc-include */ 'Change options', icon: IconMaterialSymbolsTuneRounded, run: () => (intake.change([job.audio]), ondone?.()) });
			m.push({ label: /* @wc-include */ 'Dismiss error', icon: IconMaterialSymbolsCloseRounded, run: () => library.act(job, 'remove') });
		} else if (rest.length && (!opened || onagain)) {
			const read = rest.every((r) => r.image);
			const again = rest.every((r) => r.summary);
			m.push({
				label: read
					? again
						? /* @wc-include */ 'Read text again'
						: /* @wc-include */ 'Read text'
					: again
						? /* @wc-include */ 'Transcribe again'
						: /* @wc-include */ 'Transcribe',
				icon: read ? IconMaterialSymbolsDocumentScannerOutlineRounded : IconMaterialSymbolsGraphicEqRounded,
				run: () => (one && onagain ? onagain(one) : transcribe(rest))
			});
		}
		if (waiting.length) {
			const names = waiting.map((r) => r.name);
			m.push({ label: /* @wc-include */ 'Change options', icon: IconMaterialSymbolsTuneRounded, run: () => (intake.change(names), ondone?.()) });
			m.push({ label: /* @wc-context: library_job */ /* @wc-include */ 'Cancel', icon: IconMaterialSymbolsStopCircleOutlineRounded, run: () => (library.cancel(names), ondone?.()) });
		}
		if (one) {
			m.push({ label: /* @wc-include */ 'Name and tags', icon: IconMaterialSymbolsSellOutline, run: () => namer.open(one) });
			if (hasFile(one)) m.push({ label: /* @wc-include */ 'File details', icon: IconMaterialSymbolsInfoOutlineRounded, run: () => details.open(one) });
		} else m.push({ label: /* @wc-include */ 'Add tags', icon: IconMaterialSymbolsSellOutline, run: () => tag(rs) });
		m.push({ label: /* @wc-include */ 'Move to trash', icon: IconMaterialSymbolsDeleteOutlineRounded, danger: true, rule: true, run: () => trash(rs) });
		return m;
	}

	/** @param {Recording[]} rs */
	export function transcribe(rs) {
		ondone?.();
		intake.start(rs);
	}
	/** @param {Recording[]} rs */
	export async function trash(rs) {
		ondone?.();
		rs = rs.filter((r) => !r.live?.running); // one has to stop that first
		if (!rs.length) return notice.say(/* @wc-include */ 'This recording is still running.');
		if (opened) await goto(library.backUrl);
		library.trash(rs);
	}
	/** @param {Recording[]} rs */
	export function restore(rs) {
		ondone?.();
		library.restore(rs);
	}

	// ---- tags for many ----
	/** @type {HTMLDialogElement} */
	let tagDialog;
	/** @type {Recording[]} */
	let tagging = $state.raw([]);
	let tagText = $state('');
	const tagList = $derived([...new Set(tagText.split(',').map((t) => t.trim()).filter(Boolean))]);
	/** @param {Recording[]} rs */
	export function tag(rs) {
		tagging = rs;
		tagText = '';
		tagDialog.showModal();
	}
	/** @param {string} t */
	function toggle(t) {
		tagText = (tagList.includes(t) ? tagList.filter((k) => k !== t) : [...tagList, t]).join(', ');
	}
	function saveTags() {
		tagDialog.close();
		if (!tagList.length) return;
		ondone?.();
		library.tag(tagging, tagList);
	}

	// ---- deleting for good: asks first ----
	/** @type {HTMLDialogElement} */
	let eraseDialog;
	/** what goes, and how many of those asked for lie in connected folders and stay
	 * @type {{ rs: Recording[], stay: number }} */
	let erasing = $state.raw({ rs: [], stay: 0 });
	/** @param {Recording[]} rs */
	export function erase(rs) {
		const mine = rs.filter(own);
		if (!mine.length) return notice.say(/* @wc-include */ 'Transcribe does not delete files in connected folders.');
		erasing = { rs: mine, stay: rs.length - mine.length };
		eraseDialog.showModal();
	}
	function eraseNow() {
		const { rs } = erasing;
		eraseDialog.close();
		ondone?.();
		if (opened) goto(library.backUrl);
		library.erase(rs);
	}
	/** the work by hand that would go: "2 manual corrections and 1 clip" */
	const work = $derived.by(() => {
		const n = (/** @type {'edits' | 'clips'} */ k) => erasing.rs.reduce((s, r) => s + (r.summary?.[k] ?? 0), 0);
		const e = n('edits');
		const c = n('clips');
		const edits = e ? plural(e, ['# manual correction', '# manual corrections']) : '';
		const clips = c ? plural(c, ['# clip', '# clips']) : '';
		return edits && clips ? /* @wc-include */ `${edits} and ${clips}` : edits || clips;
	});
</script>

<RowMenu bind:this={menu} label={menuLabel} {onclose} />
<Beschriften
	bind:this={namer}
	vorhanden={library.tags}
	ondone={(a, s) => {
		const shown = titled(library.byStem.get(a.stem) ?? a, s.title);
		library.patch([a.stem], { ...shown, tags: s.tags });
		notice.say(/* @wc-include */ `“${shown.title}” is saved.`);
		library.loadRecordings();
	}}
/>
<Dateiinfo bind:this={details} />

<dialog bind:this={tagDialog} aria-labelledby="h-tagging">
	<form
		method="dialog"
		onsubmit={(e) => {
			e.preventDefault();
			saveTags();
		}}
	>
		<h2 id="h-tagging">{plural(tagging.length, ['Add tags to # file', 'Add tags to # files'])}</h2>
		<label class="feldname">
			Tags
			<!-- svelte-ignore a11y_autofocus -->
			<input class="feld" autofocus bind:value={tagText} placeholder="Separate with commas, e.g. interview, paper mill" autocomplete="off" />
		</label>
		{#if library.tags.length}
			<div class="tags" role="group" aria-label="Tags in use">
				{#each library.tags.toSorted((a, b) => a.localeCompare(b, getLocale())) as t (t)}
					<button type="button" aria-pressed={tagList.includes(t)} onclick={() => toggle(t)}>{t}</button>
				{/each}
			</div>
		{/if}
		<div class="foot">
			<Button type="secondary" size="large" onclick={() => tagDialog.close()}>Cancel</Button>
			<Button type="primary" size="large" nativeType="submit" disabled={!tagList.length}>Add tags</Button>
		</div>
	</form>
</dialog>

<dialog bind:this={eraseDialog} aria-labelledby="h-erase">
	{#if erasing.rs.length}
		{@const one = erasing.rs.length === 1 ? erasing.rs[0] : null}
		<h2 id="h-erase">
			{#if one}Delete “{one.title}” forever?{:else}{plural(erasing.rs.length, ['Delete # file forever?', 'Delete # files forever?'])}{/if}
		</h2>
		<p>
			{#if one && !hasFile(one)}What was written down will be deleted from this computer.{:else if one}The file will be deleted from this computer, and with it its text, all corrections, speaker names and clips.{:else}The
				files will be deleted from this computer, and with them their texts, all corrections, speaker names and clips.{/if}
		</p>
		{#if work}<p>This includes {work}.</p>{/if}
		{#if erasing.stay}
			<p>{plural(erasing.stay, ['# file in a connected folder stays: Transcribe deletes nothing there.', '# files in connected folders stay: Transcribe deletes nothing there.'])}</p>
		{/if}
		<p><strong>This cannot be undone.</strong></p>
		<div class="foot">
			<Button type="secondary" size="large" autofocus onclick={() => eraseDialog.close()}>Cancel</Button>
			<button class="danger" type="button" onclick={eraseNow}>
				<IconMaterialSymbolsDeleteForeverOutlineRounded aria-hidden="true" />Delete forever
			</button>
		</div>
	{/if}
</dialog>

<style>
	dialog {
		width: min(34rem, calc(100vw - 2rem));
		margin: auto;
		padding: 1.5rem 1.75rem;
		border: 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
	}
	dialog[open],
	form {
		display: grid;
		gap: 0.875rem;
	}
	dialog::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	h2 {
		font-size: 1.375rem;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.feldname {
		display: grid;
		gap: 0.375rem;
	}
	.feld {
		width: 100%;
	}
	.tags {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
		max-height: 12rem;
		overflow-y: auto;
	}
	.tags button {
		min-height: var(--hit);
		padding: 0 1rem;
		border: 1px solid hsl(var(--color-border-secondary));
		border-radius: 2rem;
		font-size: 1rem;
		cursor: pointer;
	}
	.tags button:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.tags button[aria-pressed='true'] {
		background: hsl(var(--color-neutral-100));
		border-color: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.75rem;
		margin-top: 0.75rem;
	}
	.danger {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 3rem;
		padding: 0 1.4rem 0 1.1rem;
		border-radius: 2rem;
		background: hsl(var(--color-red-200));
		color: hsl(var(--color-neutral-0));
		font-weight: 600;
		cursor: pointer;
	}
	.danger:hover {
		background: color-mix(in oklab, hsl(var(--color-red-200)) 85%, hsl(var(--color-neutral-100)));
	}
	.danger :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}
</style>
