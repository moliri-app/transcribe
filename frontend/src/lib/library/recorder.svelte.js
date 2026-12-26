// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Recording by hand, from every page: "Record" starts it (after a reminder to ask for consent when
// it takes in the system audio) and leads to its page, "Stop" ends it where one is and asks for its
// name. The server has it transcribed in full as soon as it ends, if its sound was saved. The dialogs
// are Recorder.svelte.

import { goto } from '$app/navigation';
import { page } from '$app/state';
import { beschriften, getJSON, post } from '$lib/api.js';
import { live } from '$lib/live/stand.svelte.js';
import { intake } from './intake.svelte.js';
import { notice } from './notice.svelte.js';
import { hasFile, library, titled } from './store.svelte.js';

/** @typedef {import('./store.svelte.js').Recording} Recording */

class Recorder {
	/** the reminder to ask for consent is open */
	reminding = $state(false);
	/** the recording that has just ended and wants a name @type {Recording | null} */
	naming = $state.raw(null);
	/** the recording that is being ended: its page waits for the name */
	ending = $state('');

	/** Starts recording, or reminds first. */
	async start() {
		if (live.startet || live.current) return;
		let mixed = live.quelle !== 'mic';
		let remind = live.consent;
		if (!live.offen) {
			// no page follows what is set
			try {
				const p = await getJSON('/api/prefs');
				mixed = (p.liveSource || 'mic') !== 'mic';
				remind = !p.liveNoConsent;
			} catch {
				// starting says what is wrong
			}
		}
		if (mixed && remind) this.reminding = true;
		else await this.#start();
	}

	/** Starts after the reminder; again: it is to come the next time too.
	 * @param {boolean} again */
	async agreed(again) {
		this.reminding = false;
		if (!again) {
			live.consent = false;
			await post('/api/live/consent', { on: false }).catch(() => {});
		}
		await this.#start();
	}

	async #start() {
		if (page.url.pathname !== '/live' || page.url.search) await goto('/live');
		const failed = await live.starten();
		library.loadJobs();
		if (failed) notice.say(failed, { error: true });
	}

	/** Ends the recording that runs and asks for its name. */
	async stop() {
		const id = live.offen ? live.current?.id : library.recording?.id;
		this.ending = id ?? '';
		await live.beenden();
		library.recording = null;
		if (live.meldung) {
			notice.say(live.meldung, { error: true });
			live.meldung = '';
		}
		await Promise.all([library.loadRecordings(), library.loadJobs()]);
		const r = library.recordings?.find((x) => x.live?.id === id);
		this.ending = '';
		if (!r || r.live?.running) return;
		// without a word and a sound there is nothing to name; its page says why
		if (!hasFile(r) && !r.live?.preview) return notice.say(/* @wc-include */ 'Nothing was recorded.');
		this.naming = r;
	}

	/** Keeps the name, also when it is the suggestion as it was. Throws with the server's reason.
	 * @param {string} title */
	async name(title) {
		const r = this.naming;
		if (!r) return;
		const s = await beschriften(r.stem, { title });
		library.patch([r.stem], titled(r, s.title));
		this.naming = null;
		intake.recorded({ ...r, ...titled(r, s.title) });
		library.loadRecordings();
	}

	/** Closes the dialog; the list calls the recording as suggested then. */
	later() {
		const r = this.naming;
		this.naming = null;
		if (r) intake.recorded(r);
	}
}

export const recorder = new Recorder();
