<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Was auf jeder Seite mitläuft:
     - einmalig der Hinweis, dass eine erkannte NVIDIA-Karte genutzt werden kann (wer neu anfängt,
       wird auf der Seite des ersten Starts danach gefragt, library/FirstStart.svelte);
     - Dateien und Ordner, die ins Fenster gezogen werden; was mit ihnen geschieht, macht
       library/intake.svelte.js. -->
<script>
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { intake } from '$lib/library/intake.svelte.js';
	import { notice } from '$lib/library/notice.svelte.js';
	import { inBibliothek, getJSON, post } from '$lib/api.js';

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
		intake.add(dateien, stats.skipped);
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
			<span>Audio, video or images; they start right away</span>
		</div>
	</div>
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
		border: 2px dashed hsl(var(--signal-on-ink));
		border-radius: var(--r-sheet);
		text-align: center;
	}
	.rahmen strong {
		font-size: 1.5rem;
	}
	.rahmen :global(.symbol) {
		width: 3rem;
		height: 3rem;
		color: hsl(var(--signal-on-ink));
	}
</style>
