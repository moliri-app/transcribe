// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ui/tabs.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * Keyboard model of `Tabs.svelte`: a horizontal tab list with one tab stop (WAI-ARIA tabs pattern,
 * automatic activation). Left and right select the neighbouring tab and wrap around, Home/End jump
 * to the first/last one; disabled tabs are skipped. Up and down stay with the page, unlike in the
 * segmented control. Kept apart from the component so it can be tested without a DOM.
 *
 * @typedef {{ id: string, disabled?: boolean }} TabItem
 */
import { segmentForKey } from './segmentedControl.js';

const KEYS = new Set(['ArrowLeft', 'ArrowRight', 'Home', 'End']);

/**
 * The id of the tab the key moves to, or null when the key is not one of ours or no tab is enabled.
 * @param {TabItem[]} tabs
 * @param {string | null | undefined} current
 * @param {string} key KeyboardEvent.key
 * @returns {string | null}
 */
export function tabForKey(tabs, current, key) {
	if (!KEYS.has(key)) return null;
	return segmentForKey(
		tabs.map((t) => ({ value: t.id, disabled: t.disabled })),
		current,
		key
	);
}
