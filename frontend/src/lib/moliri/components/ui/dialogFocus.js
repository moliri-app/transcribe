// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ui/dialogFocus.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

// Focus and layering shared by the app's dialogs (ui/Modal, ui/Sheet): one stack of open
// overlays (Escape and Tab act only on the top one), the focus trap, the first focus on open and
// the inert page behind a modal (docs/plan/ui-komponenten-plan.md W4).

/** Open overlays (Modal and Sheet), newest last. @type {symbol[]} */
const overlays = [];

/** @param {symbol} id */
export function pushOverlay(id) {
	overlays.push(id);
}

/** @param {symbol} id */
export function removeOverlay(id) {
	const i = overlays.indexOf(id);
	if (i !== -1) overlays.splice(i, 1);
}

/** @param {symbol} id */
export function isTopOverlay(id) {
	return overlays.at(-1) === id;
}

const FOCUSABLE = [
	'a[href]',
	'button:not([disabled])',
	'textarea:not([disabled])',
	'input:not([disabled]):not([type="hidden"])',
	'select:not([disabled])',
	'[contenteditable="true"]',
	'[tabindex]:not([tabindex="-1"])'
].join(', ');

const FIELD = [
	'input:not([disabled]):not([readonly]):not([type="hidden"]):not([type="button"]):not([type="submit"]):not([type="reset"]):not([type="image"])',
	'select:not([disabled])',
	'textarea:not([disabled]):not([readonly])',
	'[contenteditable="true"]'
].join(', ');

/** @param {Element} el */
function usable(el) {
	return el.getClientRects().length > 0 && !el.closest('[inert]');
}

/**
 * The elements Tab reaches inside a container, in document order.
 * @param {Element} container
 * @returns {HTMLElement[]}
 */
export function focusablesIn(container) {
	return [...container.querySelectorAll(FOCUSABLE)].filter(
		(el) => el instanceof HTMLElement && usable(el)
	);
}

/**
 * Where Tab goes when it would leave the dialog: from the last stop (or from outside) to the
 * first, with Shift from the first (or from outside) to the last. `null` = the browser's own step
 * stays inside.
 * @template T
 * @param {T[]} stops     the focusable elements in order
 * @param {T | null} active  the focused element
 * @param {boolean} inside   whether `active` lies in the dialog
 * @param {boolean} shift
 * @returns {T | null}
 */
export function wrapTarget(stops, active, inside, shift) {
	if (stops.length === 0) return null;
	const first = stops[0];
	const last = stops[stops.length - 1];
	if (shift) return !inside || active === first ? last : null;
	return !inside || active === last ? first : null;
}

/**
 * Keeps Tab inside `container`. A Tab in another modal dialog (the confirm dialog over a Modal)
 * is left to that one.
 * @param {HTMLElement} container
 * @param {KeyboardEvent} event
 */
export function trapTab(container, event) {
	const active = document.activeElement;
	const inside = active instanceof Node && container.contains(active);
	if (!inside && active instanceof Element && active.closest('[aria-modal="true"]')) return;
	const target = wrapTarget(focusablesIn(container), active, inside, event.shiftKey);
	if (target) {
		event.preventDefault();
		target.focus();
	}
}

/**
 * The field a dialog opens with: the one marked `autofocus`, otherwise the first field. `null`
 * when there is none, or on a touch screen, where focusing a text field would pull up the
 * keyboard on every dialog.
 * @param {Element | null | undefined} container
 * @returns {HTMLElement | null}
 */
export function firstField(container) {
	if (!container) return null;
	if (typeof matchMedia === 'function' && matchMedia('(pointer: coarse)').matches) return null;
	const marked = container.querySelector('[autofocus]');
	if (marked instanceof HTMLElement && usable(marked)) return marked;
	const field = [...container.querySelectorAll(FIELD)].find(usable);
	return field instanceof HTMLElement ? field : null;
}

/** Modal layers (their outermost element), newest last: all but the top one are inert. @type {HTMLElement[]} */
const modalLayers = [];

/** The page behind every portalled overlay: the SvelteKit root (app.html), in Storybook its root. */
function appRoot() {
	return /** @type {HTMLElement | null} */ (
		document.querySelector('[data-app-root]') ?? document.getElementById('storybook-root')
	);
}

function syncInert() {
	const root = appRoot();
	if (root) root.inert = modalLayers.length > 0;
	modalLayers.forEach((el, i) => {
		el.inert = i < modalLayers.length - 1;
	});
}

/**
 * Makes the page and the modal dialogs underneath inert while `layer` is open, so neither the
 * mouse nor a screen reader reaches them. Call the returned function on close, before the focus
 * goes back to the opener (an inert element takes no focus). Overlays portalled to <body> from
 * outside the page (the confirm dialog, the toasts, dropdowns) stay usable.
 * @param {HTMLElement} layer
 * @returns {() => void}
 */
export function holdBackground(layer) {
	modalLayers.push(layer);
	syncInert();
	return () => {
		const i = modalLayers.indexOf(layer);
		if (i !== -1) modalLayers.splice(i, 1);
		layer.inert = false;
		syncInert();
	};
}
