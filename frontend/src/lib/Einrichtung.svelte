<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Was auf jeder Seite mitläuft:
     - einmalig der Hinweis, dass eine erkannte NVIDIA-Karte genutzt werden kann (wer neu anfängt,
       wird auf der Seite des ersten Starts danach gefragt, library/FirstStart.svelte);
     - Dateien und Ordner, die ins Fenster gezogen werden: hochladen und einreihen, je nach
       Einstellung sofort oder nach einer Rückfrage mit den Optionen. -->
<script>
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Modal from '$lib/moliri/components/ui/Modal.svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import AuftragsOptionen from '$lib/AuftragsOptionen.svelte';
	import { library } from '$lib/library/store.svelte.js';
	import { notice } from '$lib/library/notice.svelte.js';
	import { inBibliothek, einreihen, getJSON, post, upload, vorgaben } from '$lib/api.js';
	import plural from '../locales/plural.js';

	// ---- GPU ----
	async function gpuAnbieten() {
		try {
			const [g, p] = await Promise.all([getJSON('/api/gpu'), getJSON('/api/packages')]);
			// beim ersten Start fragt dessen Seite; ein Hinweis, der schon da steht, geht vor
			if (!g.offer || p.first || notice.current) return;
			const beantwortet = () => post('/api/gpu/dismiss').catch((e) => notice.fail(e));
			const name = g.gpu.name;
			notice.say(/* @wc-include */ `Your ${name} can make recognition faster.`, {
				stay: true,
				actions: [
					{
						label: /* @wc-include */ 'Set up',
						run: async () => {
							await beantwortet();
							goto('/settings#gpu');
						}
					},
					{
						label: /* @wc-include */ 'No, thanks',
						run: beantwortet
					}
				]
			});
		} catch {
			// ohne Antwort fragen wir beim nächsten Start
		}
	}

	// ---- Ablegen ----
	let ziehen = $state(false);
	let tiefe = 0;
	const mitDateien = (/** @type {DragEvent} */ e) => [...(e.dataTransfer?.types || [])].includes('Files');
	const aufDateifeld = (/** @type {DragEvent} */ e) => e.target instanceof Element && !!e.target.closest('input[type=file]');

	/** @param {DragEvent} e */
	function dragenter(e) {
		if (!mitDateien(e) || aufDateifeld(e)) return;
		e.preventDefault();
		tiefe++;
		ziehen = true;
	}
	/** @param {DragEvent} e */
	function dragover(e) {
		if (!mitDateien(e) || aufDateifeld(e)) return;
		e.preventDefault();
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy';
	}
	/** @param {DragEvent} e */
	function dragleave(e) {
		if (!mitDateien(e)) return;
		if (--tiefe <= 0) {
			tiefe = 0;
			ziehen = false;
		}
	}
	/** @param {DragEvent} e */
	function drop(e) {
		if (!mitDateien(e) || aufDateifeld(e)) return;
		e.preventDefault();
		tiefe = 0;
		ziehen = false;
		// die Einträge nur jetzt lesen: nach dem ersten await leert der Browser sie
		const wurzeln = [...(e.dataTransfer?.items ?? [])]
			.filter((i) => i.kind === 'file')
			.map((i) => ({ entry: i.webkitGetAsEntry?.() ?? null, file: i.getAsFile() }));
		abgelegt(wurzeln);
	}

	/**
	 * Dateien und Ordner (rekursiv) zu Mediendateien auflösen.
	 * @param {FileSystemEntry} entry
	 * @param {File[]} out
	 * @param {{ skipped: number }} stats
	 */
	async function durchgehen(entry, out, stats) {
		if (entry.isFile) {
			const f = await new Promise((ok, no) => /** @type {FileSystemFileEntry} */ (entry).file(ok, no)).catch(() => null);
			if (!f) return;
			if (inBibliothek(f.name)) out.push(f);
			else stats.skipped++;
		} else if (entry.isDirectory) {
			const reader = /** @type {FileSystemDirectoryEntry} */ (entry).createReader();
			for (;;) {
				/** @type {FileSystemEntry[]} */
				const stapel = await new Promise((ok, no) => reader.readEntries(ok, no)).catch(() => []);
				if (!stapel.length) break;
				for (const c of stapel) await durchgehen(c, out, stats);
			}
		}
	}

	/** the way to the library beside the notice, unless one is there already */
	const zurBibliothek = () => (['/', '/queue'].includes(page.url.pathname) ? [] : [{ label: /* @wc-include */ 'Go to library', href: '/' }]);

	/** @param {{ entry: FileSystemEntry | null, file: File | null }[]} wurzeln */
	async function abgelegt(wurzeln) {
		/** @type {File[]} */
		const dateien = [];
		const stats = { skipped: 0 };
		notice.say(/* @wc-include */ 'Reading files…', { stay: true });
		for (const w of wurzeln) {
			if (w.entry) await durchgehen(w.entry, dateien, stats);
			else if (w.file) {
				if (inBibliothek(w.file.name)) dateien.push(w.file);
				else stats.skipped++;
			}
		}
		if (!dateien.length) return notice.say(/* @wc-include */ 'No audio, video or image file found.');
		/** @type {string[]} */
		const namen = [];
		try {
			for (const [i, f] of dateien.entries()) {
				const nr = i + 1;
				const name = f.name;
				notice.say(/* @wc-include */ `Uploading (${nr}/${dateien.length}): ${name}…`, { stay: true });
				namen.push(await upload(f));
			}
			notice.hush();
			library.refresh();
			const { dropMode, erkennung, ...o } = await vorgaben();
			/** @type {import('$lib/api.js').Optionen | null} */
			let optionen = o;
			if (dropMode !== 'auto') {
				optionen = await nachfragen(namen, o, stats.skipped, erkennung);
				if (!optionen) return notice.say(/* @wc-include */ `${namen.length} file(s) uploaded. You can transcribe them in the library.`, { actions: zurBibliothek() });
			}
			const n = await einreihen(namen, optionen);
			const skipped = stats.skipped;
			notice.say(
				skipped
					? /* @wc-include */ `${n} file(s) are being transcribed (${skipped} skipped).`
					: /* @wc-include */ `${n} file(s) are being transcribed.`,
				{ actions: zurBibliothek() }
			);
			library.refresh();
		} catch (err) {
			notice.fail(err);
		}
	}

	// Rückfrage nach dem Ablegen (außer „sofort starten“ ist eingestellt)
	/** @type {{ namen: string[], optionen: import('$lib/api.js').Optionen, skipped: number, sofort: boolean, erkennung: string,
	 *   fertig: (o: import('$lib/api.js').Optionen | null) => void } | null} */
	let frage = $state(null);

	/**
	 * @param {string[]} namen
	 * @param {import('$lib/api.js').Optionen} optionen
	 * @param {number} skipped
	 * @param {string} erkennung wo erkannt wird (Einstellungen)
	 * @returns {Promise<import('$lib/api.js').Optionen | null>}
	 */
	function nachfragen(namen, optionen, skipped, erkennung) {
		return new Promise((fertig) => (frage = { namen, optionen, skipped, erkennung, sofort: false, fertig }));
	}

	/** @param {boolean} ja */
	function beantworten(ja) {
		if (!frage) return;
		const f = frage;
		frage = null;
		if (ja && f.sofort) post('/api/prefs', { dropMode: 'auto' }).catch(() => {});
		f.fertig(ja ? f.optionen : null);
	}

	onMount(() => {
		const t = setTimeout(gpuAnbieten, 1500);
		return () => clearTimeout(t);
	});
</script>

<svelte:window ondragenter={dragenter} ondragover={dragover} ondragleave={dragleave} ondrop={drop} />

{#if ziehen}
	<div class="ablage" aria-hidden="true">
		<div class="rahmen">
			<IconMaterialSymbolsUploadFileOutlineRounded class="symbol" />
			<strong>Drop files or folders here</strong>
			<span>Recordings, videos and images; they go into the library and become text</span>
		</div>
	</div>
{/if}

{#if frage}
	<Modal
		title={plural(frage.namen.length, ['Process # file', 'Process # files'])}
		size="medium"
		onClose={() => beantworten(false)}
	>
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class="dialog"
			onkeydown={(e) => {
				if (e.key === 'Enter' && e.target instanceof HTMLInputElement && e.target.type !== 'checkbox') beantworten(true);
			}}
		>
			<p>
				{#if frage.skipped}
					The files have been uploaded. {frage.skipped} other file(s) were skipped.
				{:else}
					The files have been uploaded.
				{/if}
			</p>
			<ul class="dateien">
				{#each frage.namen.slice(0, 8) as n (n)}<li>{n}</li>{/each}
				{#if frage.namen.length > 8}<li>… and {frage.namen.length - 8} more</li>{/if}
			</ul>
			<AuftragsOptionen bind:optionen={frage.optionen} erkennung={frage.erkennung} />
			<label class="sofort">
				<input type="checkbox" bind:checked={frage.sofort} />
				From now on, start right away without asking
			</label>
		</div>
		{#snippet actions()}
			<Button type="secondary" size="large" onclick={() => beantworten(false)}>Later</Button>
			<Button type="primary" size="large" onclick={() => beantworten(true)}>Transcribe</Button>
		{/snippet}
	</Modal>
{/if}

<style>
	.ablage {
		position: fixed;
		inset: 0;
		z-index: 10001;
		display: flex;
		align-items: center;
		justify-content: center;
		background: hsl(var(--color-neutral-100) / 0.72);
		color: hsl(var(--color-text-inverse));
		pointer-events: none;
	}
	.rahmen {
		display: grid;
		justify-items: center;
		gap: 0.5rem;
		padding: 3rem 4rem;
		border: 3px dashed hsl(var(--color-green-100));
		border-radius: 1.25rem;
		text-align: center;
	}
	.rahmen strong {
		font-size: 1.5rem;
	}
	.rahmen :global(.symbol) {
		width: 3rem;
		height: 3rem;
		color: hsl(var(--color-green-100));
	}

	.dialog {
		display: grid;
		gap: 1rem;
	}
	.dateien {
		margin: 0;
		padding: 0.6rem 0.9rem;
		max-height: 7rem;
		overflow: auto;
		list-style: none;
		border-radius: 0.5rem;
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		overflow-wrap: anywhere;
	}
	.sofort {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-height: var(--hit);
	}
	.sofort input {
		width: 1.25rem;
		height: 1.25rem;
	}
</style>
