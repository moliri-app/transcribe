// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/i18n/plural.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

// Plural forms for counted texts: plural(n, ['# object', '# objects']). wuchale recognises the call by its
// name, puts the forms of the current language in and appends the locale; see docs/plan/wuchale-migration-plan.md.
//
// Same as wuchale's generated src/locales/plural.js (overwritten on every extraction), except for the '#':
// the form arrives with its placeholders already filled, so a '#' inside a user's text ("Inv. #12") may come
// before the one that stands for the number. That one is a word of its own ("# objects", "#件"): take the
// first '#' that touches no ASCII letter or digit, and only failing that the first '#' at all.
import { indices } from '../../../locales/plural.js';

const MARKER = /(^|[^A-Za-z0-9#])#(?![A-Za-z0-9#])/;

/**
 * @param {number} n
 * @param {string[]} candidates
 * @param {import('../../../locales/data.js').Locale} locale
 */
export default function plural(n, candidates, locale = 'en') {
	const rule = /** @type {(n: number) => number} */ (indices.get(locale));
	const form = candidates[rule(n)];
	if (form == null) return form;
	return MARKER.test(form) ? form.replace(MARKER, (_, before) => before + n.toString()) : form.replace('#', n.toString());
}
