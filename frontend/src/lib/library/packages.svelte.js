// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// What the app downloads, in packages (internal/setup/packages.go, GET /api/packages): the settings
// list them, the sidebar shows what loads, the first start asks which to download. Kept here so that
// all of them ask the server once.

import { einzeln, getJSON, post } from '$lib/api.js';
import { fehlendesPaket } from '$lib/meldungen.js';

/** state: absent, partial (some parts are there), waiting (behind another download), loading, ready or error;
 * removed: taken off or not wanted, it does not download itself; unneeded: a service recognises speech;
 * size: bytes on disk; download: bytes still to come; whole: bytes of all of it
 * @typedef {{ id: string, state: string, removed?: boolean, unneeded?: boolean, size: number, download: number, whole: number,
 *   done?: number, total?: number, part?: string, error?: string, errorMsg?: import('../meldungen.js').Meldung,
 *   terms?: { version: string, url: string, agreed?: string } }} Package
 * terms: a license one has to agree to before the download; agreed: when that was, left out: not yet */
/** What a job fetches by itself because it needs it now.
 * @typedef {{ name: string, label: string, done: number, total: number }} Fetching */

/** @param {Package | undefined} p */
export const underWay = (p) => p?.state === 'loading' || p?.state === 'waiting';

class Packages {
	/** @type {Package[]} */
	list = $state.raw([]);
	/** @type {Fetching[]} */
	others = $state.raw([]);
	/** bytes free on the disk of the data folder; -1: not known */
	free = $state(-1);
	/** a new installation: the first start's page asks what to download */
	first = $state(false);
	/** the server has answered, or does not */
	known = $state(false);

	/** those under way, the one loading first */
	underWay = $derived(this.list.filter(underWay).sort((a, b) => Number(b.state === 'loading') - Number(a.state === 'loading')));
	failed = $derived(this.list.filter((p) => p.state === 'error'));

	/** @param {string} id */
	get(id) {
		return this.list.find((p) => p.id === id);
	}

	/** @param {{ first: boolean, free: number, packages: Package[], others: Fetching[] }} v */
	#set(v) {
		this.list = v.packages;
		this.others = v.others;
		this.free = v.free;
		this.first = v.first;
		this.known = true;
	}

	/** counts the actions: an answer that was asked for before one no longer counts */
	#acted = 0;
	load = einzeln(async () => {
		const before = this.#acted;
		try {
			const v = await getJSON('/api/packages', { signal: AbortSignal.timeout(8000) });
			if (before === this.#acted) this.#set(v);
		} catch {
			this.known = true; // the pages say themselves when Transcribe does not answer
		}
	});

	/** @param {string} action @param {object} body */
	async #act(action, body) {
		this.#acted++;
		const v = await post(`/api/packages/${action}`, body);
		this.#acted++;
		this.#set(v);
	}
	/** All of them throw with the server's message when it refuses. @param {string} id */
	download = (id) => this.#act('download', { id });
	/** Agrees to the license of a package and downloads it. @param {Package} p */
	agree = (p) => this.#act('download', { id: p.id, agreed: p.terms?.version });
	/** @param {string} id */
	cancel = (id) => this.#act('cancel', { id });
	/** @param {string} id */
	remove = (id) => this.#act('remove', { id });
	/** The answer to the first start's page: what to download, and whether the graphics card is used.
	 * @param {string[]} ids @param {boolean} gpu */
	begin = (ids, gpu) => this.#act('first', { packages: ids, gpu });

	/** Asks regularly while the app is open, every second while something loads; the frame starts it.
	 * Returns the clean-up. */
	start() {
		this.load();
		let n = 0;
		const t = setInterval(() => {
			if (this.underWay.length || this.others.length || ++n % 5 === 0) this.load();
		}, 1000);
		return () => clearInterval(t);
	}
}

export const packages = new Packages();

/** The package an error of a request says is missing. @param {unknown} e */
export const missingIn = (e) => fehlendesPaket(/** @type {{ msg?: import('../meldungen.js').Meldung }} */ (e)?.msg);
