// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

/**
 * Asks before input the user has not saved is thrown away. The mirrored Modal calls this instead of
 * Moliri's confirm dialog, which is not mirrored (scripts/sync-moliri.mjs, REWRITES).
 * @returns {Promise<boolean>} true: discard
 */
export async function confirmDiscard() {
	return confirm(/* @wc-include */ 'Discard unsaved changes?');
}
