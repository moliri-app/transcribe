// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Remembered voices for the open recording (/api/voices, internal/voices): whom its speakers sound
// like, and remembering one of them. The page only ever sees names, never what a voice sounds like.

import { getJSON, post } from '$lib/api.js';

/** @typedef {{ id: string, name: string, added: string, recordings: number, here?: boolean }} Voice */

const same = (/** @type {string} */ a, /** @type {string} */ b) => a.trim().toLocaleLowerCase() === b.trim().toLocaleLowerCase();

export class Stimmen {
	/** @type {Voice[]} */ voices = $state.raw([]);
	/** the name to suggest, by speaker @type {Record<string, string>} */ suggestions = $state.raw({});
	/** the speaker whose voice is being listened to @type {number | null} */ busy = $state(null);
	/** why remembering failed, and for whom @type {{ k: number, text: string } | null} */ error = $state.raw(null);

	/** @param {import('$lib/moliri/components/files/transcript/editor/editor.svelte.js').Editor} ed @param {string} stem */
	constructor(ed, stem) {
		this.ed = ed;
		this.stem = stem;
		this.load();
	}

	async load() {
		try {
			const r = await getJSON(`/api/voices?stem=${encodeURIComponent(this.stem)}`);
			this.voices = r.voices;
			this.suggestions = r.suggestions;
		} catch {
			// no suggestions then; the editor works without
		}
	}

	/** has a speaker a name of its own, not just “Speaker 2”? */
	named(/** @type {number} */ k) {
		const given = String(this.ed.final?.speakers?.[k]?.name ?? '');
		return !!this.ed.ann.speakers[k]?.name || (!!given && given !== `S${k + 1}`);
	}

	/** the name to suggest for a speaker: none once the speaker has one, or another speaker has that */
	suggestion(/** @type {number} */ k) {
		const name = this.suggestions[k];
		if (!name || this.named(k)) return '';
		return this.ed.speakers.some((o) => o !== k && this.named(o) && same(this.ed.spkName(o), name)) ? '' : name;
	}

	/** the remembered voice of that name */
	remembered(/** @type {string} */ name) {
		return this.voices.find((v) => same(v.name, name)) ?? null;
	}

	/** gives a speaker a name; language and merging stay */
	name(/** @type {number} */ k, /** @type {string} */ name) {
		const cur = this.ed.ann.speakers[k] ?? {};
		this.ed.setSpeaker(k, { name, language: cur.language ?? '', merge_into: String(cur.merge_into ?? '') });
	}

	async decline(/** @type {number} */ k) {
		const { [k]: _, ...rest } = this.suggestions;
		this.suggestions = rest;
		await post('/api/voices/decline', { stem: this.stem, speaker: k }).catch(() => {});
	}

	/** remembers the voice of speaker k as name, from the passages as they are corrected now */
	async remember(/** @type {number} */ k, /** @type {string} */ name) {
		this.busy = k;
		this.error = null;
		try {
			this.name(k, name);
			await this.ed.saveNow();
			await post('/api/voices/remember', { stem: this.stem, speaker: k, name });
			await this.load();
		} catch (e) {
			this.error = { k, text: /** @type {Error} */ (e).message };
		} finally {
			this.busy = null;
		}
	}
}
