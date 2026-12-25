// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ui/menuKeys.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * Keyboard model of a `role="menu"` popup in `Dropdown.svelte` (WAI-ARIA menu button pattern):
 * ArrowDown/ArrowUp move the focus through the items and wrap around, Home/End jump to the first
 * and last item, a typed letter (or a few typed quickly) moves to the next item starting with
 * them, Space activates an item that is a link. Disabled items are skipped. The index logic is
 * kept apart from the DOM so it can be tested without one.
 */

export const MENU_ITEM_SELECTOR = '[role="menuitem"], [role="menuitemradio"], [role="menuitemcheckbox"]';

/** Keys typed within this many milliseconds add to the same typeahead search. */
export const TYPEAHEAD_PAUSE_MS = 500;

/**
 * The index the key moves the focus to, or null when the key is not one of ours or the menu has
 * no items. `current` is -1 while no item has the focus (the menu itself has it).
 * @param {number} count number of enabled items
 * @param {number} current index of the focused item, -1 for none
 * @param {string} key KeyboardEvent.key
 * @returns {number | null}
 */
export function menuIndexForKey(count, current, key) {
	if (count < 1) return null;
	if (key === 'Home') return 0;
	if (key === 'End') return count - 1;
	if (key === 'ArrowDown') return current < 0 ? 0 : (current + 1) % count;
	if (key === 'ArrowUp') return current < 0 ? count - 1 : (current - 1 + count) % count;
	return null;
}

/**
 * The item a typeahead search lands on, or -1. One letter (or the same letter typed again and
 * again) cycles through the items starting with it, beginning after the current one; a longer
 * search keeps the current item while it still matches.
 * @param {string[]} labels the items' visible names, in order
 * @param {number} current index of the focused item, -1 for none
 * @param {string} query what was typed so far
 * @returns {number}
 */
export function typeaheadIndex(labels, current, query) {
	const q = query.toLocaleLowerCase();
	if (!q || !labels.length) return -1;
	const repeated = [...q].every((c) => c === q[0]);
	const search = repeated ? q[0] : q;
	const start = repeated ? current + 1 : Math.max(current, 0);
	for (let i = 0; i < labels.length; i++) {
		const at = (start + i) % labels.length;
		if (labels[at].trim().toLocaleLowerCase().startsWith(search)) return at;
	}
	return -1;
}

/**
 * Collects quickly typed letters into one search; a pause starts a new one.
 * @param {() => number} [now]
 * @returns {(char: string) => string} adds a letter and returns the search so far
 */
export function createTypeahead(now = () => Date.now()) {
	let buffer = '';
	let last = -Infinity;
	return (char) => {
		const t = now();
		if (t - last > TYPEAHEAD_PAUSE_MS) buffer = '';
		last = t;
		buffer += char;
		return buffer;
	};
}

/**
 * The enabled, visible items of a menu, without those of a menu nested inside it.
 * @param {Element} menu
 * @returns {HTMLElement[]}
 */
export function menuItemsIn(menu) {
	return /** @type {HTMLElement[]} */ ([...menu.querySelectorAll(MENU_ITEM_SELECTOR)]).filter(
		(el) =>
			!el.hasAttribute('disabled') &&
			el.getAttribute('aria-disabled') !== 'true' &&
			el.getClientRects().length > 0 &&
			(el.parentElement?.closest('[role="menu"]') ?? menu) === menu
	);
}

/** @param {HTMLElement} el */
function itemLabel(el) {
	return el.getAttribute('aria-label') || el.textContent || '';
}

/** @param {EventTarget | null} target */
function isTextEntry(target) {
	const el = /** @type {HTMLElement | null} */ (target);
	return !!el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || el.isContentEditable);
}

/**
 * Handles a key pressed inside an open menu. Returns true when the key was the menu's (the
 * event's default is then prevented). Keys typed into a field inside the menu stay the field's.
 * @param {KeyboardEvent} event
 * @param {HTMLElement} menu
 * @param {(char: string) => string} typeahead from createTypeahead()
 * @returns {boolean}
 */
export function handleMenuKeydown(event, menu, typeahead) {
	if (isTextEntry(event.target) || event.ctrlKey || event.metaKey || event.altKey) return false;
	const items = menuItemsIn(menu);
	const current = items.indexOf(/** @type {HTMLElement} */ (event.target));

	if (event.key === ' ' && current >= 0 && items[current].tagName !== 'BUTTON') {
		event.preventDefault();
		items[current].click();
		return true;
	}

	let next = menuIndexForKey(items.length, current, event.key);
	if (next === null && event.key.length === 1 && event.key !== ' ') {
		next = typeaheadIndex(items.map(itemLabel), current, typeahead(event.key));
		if (next < 0) next = null;
		else if (next === current) {
			event.preventDefault();
			return true;
		}
	}
	if (next === null) return false;
	event.preventDefault();
	items[next].focus();
	return true;
}
