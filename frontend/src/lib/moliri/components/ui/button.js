// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ui/button.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * What ui/Button puts on its native <button> for the states that stop a click.
 *
 * - `disabled`: the native `disabled` attribute, so the button leaves the tab order.
 * - `focusableWhenDisabled`: stays in the tab order with `aria-disabled`, so its title (why it is
 *   unavailable) can still be reached by keyboard and read out.
 * - `loading`: stays focusable with `aria-busy`; a native `disabled` would drop the focus to the
 *   page in the middle of the action. A loading button is busy even when the caller also passes
 *   `disabled` for the same time (`disabled={saving} loading={saving}`).
 *
 * In every one of them the click is swallowed (`swallowClick`), which also stops a submit button
 * from sending its form, and a focusable one says so with `aria-disabled` (screen readers; a
 * Playwright click waits for it to end, as it did for the native attribute).
 *
 * @param {{ disabled?: boolean, loading?: boolean, focusableWhenDisabled?: boolean }} state
 */
export function buttonState({ disabled = false, loading = false, focusableWhenDisabled = false }) {
	const nativeDisabled = disabled && !loading && !focusableWhenDisabled;
	const swallowClick = disabled || loading;
	return {
		swallowClick,
		attrs: {
			disabled: nativeDisabled || undefined,
			'aria-disabled': swallowClick && !nativeDisabled ? 'true' : undefined,
			'aria-busy': loading ? 'true' : undefined
		}
	};
}

/**
 * `aria-pressed` for a toggle button: only when the caller passes `pressed`, so ordinary buttons
 * are not announced as toggles.
 * @param {boolean | undefined} pressed
 * @returns {'true' | 'false' | undefined}
 */
export function pressedAttr(pressed) {
	return pressed === undefined ? undefined : pressed ? 'true' : 'false';
}
