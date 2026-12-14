<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Wie der Text eines Bildes gelesen wird, wie in Moliris Reiter „Text“: womit (die Texterkennungen
     der App, GET /api/ocr/engines; nur wenn es mehr als eine gibt), welche Sprache und welcher Aufbau
     der Seite. Für die Bibliothek (Bilder einreihen) und die Seite eines Bildes (neu erkennen). -->
<script>
	import { onMount } from 'svelte';
	import { getJSON } from '$lib/api.js';
	import { leserName } from '$lib/meldungen.js';
	import { OCR_LANGUAGES, OCR_LAYOUTS, OTHER_SCRIPTS, modelsRead } from '$lib/moliri/components/files/ocr/ocrModel.js';

	/** @typedef {{ id: string, name: string, usable: boolean, languages: string[], download?: string[] }} Leser */

	/** @type {{ lesen: import('$lib/api.js').Lesen }} */
	let { lesen = $bindable() } = $props();

	/** @type {Leser[]} */
	let leser = $state([]);
	let vorgabe = $state('');

	onMount(async () => {
		try {
			const r = await getJSON('/api/ocr/engines');
			leser = (r.engines ?? []).filter((/** @type {Leser} */ e) => e.usable);
			vorgabe = r.default ?? '';
			if (!lesen.engine || !leser.some((e) => e.id === lesen.engine)) lesen.engine = vorgabe || leser[0]?.id || '';
		} catch {
			// ohne Liste liest die Vorgabe der App
		}
	});

	const gewaehlt = $derived(leser.find((e) => e.id === lesen.engine));
	/** Tesseract liest, welche Modelle es hat oder holt, PP-OCR die Schriften, die es nennt; die anderen lesen die
	 * lateinischen Sprachen (Windows ohne Fraktur so gut es kann), andere Schriften nur, wo sie sie nennen */
	const sprachen = $derived(
		OCR_LANGUAGES.filter((code) => {
			const modelle = gewaehlt ? [...gewaehlt.languages, ...(gewaehlt.download ?? [])] : [];
			if (gewaehlt && (gewaehlt.id === 'tesseract' || gewaehlt.id === 'onnx')) return modelsRead(modelle, code);
			return !OTHER_SCRIPTS.includes(code) || modelsRead(modelle, code);
		})
	);

	$effect(() => {
		if (sprachen.length && !sprachen.includes(lesen.languages ?? '')) lesen.languages = sprachen[0];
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
				{#each leser as e (e.id)}<option value={e.id}>{leserName(e.name)}</option>{/each}
			</select>
		</label>
	{/if}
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
</div>

<style>
	.leseoptionen {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		gap: 1rem 1.25rem;
	}
</style>
