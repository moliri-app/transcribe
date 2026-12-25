// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// The one notice at the bottom of every page (Notice.svelte): what just happened, with at most two
// actions such as "Undo". A new one takes the place of the one before, and it stays while one moves
// from page to page.

/** An action runs something or leads to a page.
 * @typedef {{ label: string, run?: () => void, href?: string }} Action */
/** stay: until the next one or until it is closed; error: likewise, as an error
 * @typedef {{ text: string, actions: Action[], stay: boolean, error: boolean }} Note */

class Notice {
	/** @type {Note | null} */
	current = $state.raw(null);

	/** @param {string} text
	 * @param {{ actions?: Action[], stay?: boolean, error?: boolean }} [o] */
	say(text, { actions = [], stay = false, error = false } = {}) {
		this.current = { text, actions: actions.slice(0, 2), stay: stay || error, error };
	}

	/** @param {unknown} e */
	fail(e) {
		this.say(/** @type {Error} */ (e).message, { error: true });
	}

	hush() {
		this.current = null;
	}
}

export const notice = new Notice();
