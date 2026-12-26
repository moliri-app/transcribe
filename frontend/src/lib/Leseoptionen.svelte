<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Wie der Text eines Bildes gelesen wird, wie in Moliris Reiter „Text“: womit (automatisch, was jedes
     Bild am besten liest, oder eine der Texterkennungen der App, GET /api/image/engines; nur wenn es mehr
     als eine gibt), welche Sprache und welcher Aufbau der Seite. Für die Bibliothek (Bilder einreihen) und die Seite eines Bildes (neu erkennen). -->
<script>
	import { onMount } from 'svelte';
	import { getJSON, lesesprache } from '$lib/api.js';
	import { leserName } from '$lib/meldungen.js';
	import { OCR_LANGUAGES, OCR_LAYOUTS, OTHER_SCRIPTS, modelsRead } from '$lib/moliri/components/files/ocr/ocrModel.js';

	/** @typedef {{ id: string, name: string, usable: boolean, languages: string[], download?: string[] }} Leser */

	/** @type {{ lesen: import('$lib/api.js').Lesen }} */
	let { lesen = $bindable() } = $props();

	/** @type {Leser[]} */
	let leser = $state([]);
	/** die Einstellungen legen keine fest: engine '' heißt dann „Automatisch“ */
	let automatisch = $state(false);

	onMount(async () => {
		try {
			const r = await getJSON('/api/image/engines');
			leser = (r.engines ?? []).filter((/** @type {Leser} */ e) => e.usable);
			automatisch = !!r.automatic;
			if (!leser.some((e) => e.id === lesen.engine)) lesen.engine = automatisch ? '' : r.default || leser[0]?.id || '';
		} catch {
			// ohne Liste liest die Vorgabe der App
		}
	});

	const gewaehlt = $derived(leser.find((e) => e.id === lesen.engine));
	/** Moliris Auswahl und die übrigen Sprachen der Oberfläche */
	const ANGEBOT = [...OCR_LANGUAGES, 'spa', 'fra'];
	/** Tesseract liest, welche Modelle es hat oder holt, PP-OCR die Schriften, die es nennt; die anderen lesen die
	 * lateinischen Sprachen (Windows ohne Fraktur so gut es kann), andere Schriften nur, wo sie sie nennen
	 * @param {Leser | undefined} l @param {string} code */
	const kann = (l, code) => {
		const modelle = l ? [...l.languages, ...(l.download ?? [])] : [];
		const da = modelsRead(modelle, code) || (['spa', 'fra'].includes(code) && modelle.includes('latin'));
		return l && (l.id === 'tesseract' || l.id === 'onnx') ? da : !OTHER_SCRIPTS.includes(code) || da;
	};
	/** automatisch liest, was eine der beiden Erkennungen der App liest */
	const sprachen = $derived.by(() => {
		const hier = leser.filter((l) => l.id === 'tesseract' || l.id === 'onnx');
		return ANGEBOT.filter((code) => (!gewaehlt && hier.length ? hier.some((l) => kann(l, code)) : kann(gewaehlt, code)));
	});

	$effect(() => {
		if (!leser.length || sprachen.includes(lesen.languages ?? '')) return;
		lesen.languages = sprachen.includes(lesesprache()) ? lesesprache() : sprachen[0];
	});
	$effect(() => {
		if (!OCR_LAYOUTS.includes(lesen.layout ?? '')) lesen.layout = 'auto';
	});

	/** @param {string} code */
	function sprachname(code) {
		switch (code) {
			case 'deu+eng':
				return /* @wc-include */ 'German and English';
			case 'eng':
				return /* @wc-include */ 'English';
			case 'deu+frak2021':
				return /* @wc-include */ 'German + Fraktur';
			case 'frk':
				return /* @wc-include */ 'Fraktur';
			case 'rus':
				return /* @wc-include */ 'Russian';
			case 'ukr':
				return /* @wc-include */ 'Ukrainian';
			case 'ell':
				return /* @wc-include */ 'Greek';
			case 'spa':
				return /* @wc-include */ 'Spanish';
			case 'fra':
				return /* @wc-include */ 'French';
			case 'jpn':
				return /* @wc-include */ 'Japanese';
			default:
				return /* @wc-include */ 'German';
		}
	}

	/** @param {string} layout */
	function aufbau(layout) {
		switch (layout) {
			case 'lines':
				return /* @wc-include */ 'Lines (index card, form)';
			case 'block':
				return /* @wc-include */ 'One block (label)';
			case 'sparse':
				return /* @wc-include */ 'Scattered (writing on objects)';
			default:
				return /* @wc-include */ 'Page (automatic)';
		}
	}
</script>

<div class="leseoptionen">
	{#if leser.length > 1}
		<label class="feldname">
			Text recognition
			<select class="feld" bind:value={lesen.engine} data-testid="ocr-engine">
				{#if automatisch}<option value="">{/* @wc-include */ 'Automatic'}</option>{/if}
				{#each leser as e (e.id)}<option value={e.id}>{leserName(e.name)}</option>{/each}
			</select>
		</label>
	{/if}
	{#if lesen.engine === 'ocria'}
		<p class="hinweis">OCRia nano tells the script and the layout of the page by itself.</p>
	{:else}
		<label class="feldname">
			Language
			<select class="feld" bind:value={lesen.languages} data-testid="ocr-languages">
				{#each sprachen as code (code)}<option value={code}>{sprachname(code)}</option>{/each}
			</select>
		</label>
		<label class="feldname">
			<!-- @wc-context: file_ocr_layout -->Layout
			<select class="feld" bind:value={lesen.layout} data-testid="ocr-layout">
				{#each OCR_LAYOUTS as l (l)}<option value={l}>{aufbau(l)}</option>{/each}
			</select>
		</label>
	{/if}
</div>

<style>
	.leseoptionen {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		gap: 1rem 1.25rem;
	}
	.hinweis {
		align-self: center;
		margin: 0;
		color: hsl(var(--color-text-secondary));
	}
</style>
