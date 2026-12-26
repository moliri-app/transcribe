// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// The summary of one recording as the editor and the preview show it (Summary.svelte), over
// /api/summary (internal/server/summary.go): what there is, how far one being made has got.

import { einzeln, getJSON, post } from '$lib/api.js';

/** made: Unix seconds; language: code, "" when not known; stale: the transcript or a name has changed since
 * @typedef {{ overview: string, points: string[] | null, agreed: string[] | null, model: string, made: number, language: string, stale: boolean }} Made */
/** @typedef {{ stem: string, status: 'waiting' | 'loading' | 'running' | 'failed', progress: number, error?: string,
 *   errorMsg?: import('$lib/meldungen.js').Meldung }} SummaryJob */
/** What writes it: the language model here or the user's own server. ready: it can start; why: what is missing;
 * slow: on the processor
 * @typedef {{ server: boolean, model: string, ready: boolean, why?: string, whyMsg?: import('$lib/meldungen.js').Meldung, slow?: boolean }} By */

export class RecordingSummary {
	/** @type {Made | null} */
	made = $state.raw(null);
	/** @type {SummaryJob | null} */
	job = $state.raw(null);
	/** @type {By | null} */
	by = $state.raw(null);
	/** the server has said what there is */
	known = $state(false);

	underWay = $derived(!!this.job && this.job.status !== 'failed');

	/** @param {string} stem */
	constructor(stem) {
		this.at = `?stem=${encodeURIComponent(stem)}`;
	}

	/** counts the actions: an answer that was asked for before one no longer counts */
	#acted = 0;
	/** @param {{ summary: Made | null, job: SummaryJob | null, by: By }} v */
	#set(v) {
		this.made = v.summary;
		this.job = v.job;
		this.by = v.by;
		this.known = true;
	}

	load = einzeln(async () => {
		const before = this.#acted;
		try {
			const v = await getJSON(`/api/summary${this.at}`, { signal: AbortSignal.timeout(8000) });
			if (before === this.#acted) this.#set(v);
		} catch {
			// the page says itself when Transcribe does not answer
		}
	});

	/** All of them throw with the server's message when it refuses. @param {'make' | 'cancel' | 'remove' | 'restore'} what */
	async act(what) {
		this.#acted++;
		const v = await post(`/api/summary/${what}${this.at}`);
		this.#acted++;
		this.#set(v);
	}
}
