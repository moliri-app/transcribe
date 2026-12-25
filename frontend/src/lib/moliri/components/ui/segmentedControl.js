// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ui/segmentedControl.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * Keyboard model of `SegmentedControl.svelte`: a radiogroup with one tab stop. Arrow keys move
 * the focus and select (WAI-ARIA radio group pattern), Home/End jump to the first/last option;
 * disabled options are skipped, and the arrows wrap around. Kept apart from the component so it
 * can be tested without a DOM.
 *
 * @typedef {{ value: string, disabled?: boolean }} SegmentOption
 */

const NEXT = new Set(['ArrowRight', 'ArrowDown']);
const PREV = new Set(['ArrowLeft', 'ArrowUp']);

/**
 * The value the key moves to, or null when the key is not one of ours or nothing can be chosen.
 * @param {SegmentOption[]} options
 * @param {string | null | undefined} current
 * @param {string} key KeyboardEvent.key
 * @returns {string | null}
 */
export function segmentForKey(options, current, key) {
	const enabled = options.filter((o) => !o.disabled);
	if (!enabled.length) return null;
	if (key === 'Home') return enabled[0].value;
	if (key === 'End') return enabled[enabled.length - 1].value;
	const step = NEXT.has(key) ? 1 : PREV.has(key) ? -1 : 0;
	if (!step) return null;
	const at = enabled.findIndex((o) => o.value === current);
	if (at === -1) return step > 0 ? enabled[0].value : enabled[enabled.length - 1].value;
	return enabled[(at + step + enabled.length) % enabled.length].value;
}

/**
 * The option that takes the group's one tab stop: the chosen one, or the first enabled one when
 * nothing (or a disabled option) is chosen.
 * @param {SegmentOption[]} options
 * @param {string | null | undefined} current
 * @returns {string | null}
 */
export function tabStopValue(options, current) {
	const chosen = options.find((o) => o.value === current && !o.disabled);
	return chosen ? chosen.value : (options.find((o) => !o.disabled)?.value ?? null);
}
