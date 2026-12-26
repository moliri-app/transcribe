// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Plural forms for counted texts: plural(n, ['# file', '# files']). wuchale recognises the call by its
// name, puts the forms of the current language in and appends the locale.
//
// Same as wuchale's generated src/locales/plural.js, except that the number is written as the language
// writes it (5.000 in German). It lives here because wuchale writes that file anew on every start of
// Vite and every extraction; only the plural rules come from there.
import { indices } from '../../locales/plural.js';

/**
 * @param {number} n
 * @param {string[]} candidates
 * @param {import('../../locales/data.js').Locale} locale
 */
export default function plural(n, candidates, locale = 'en') {
	const rule = /** @type {(n: number) => number} */ (indices.get(locale));
	return candidates[rule(n)]?.replace('#', n.toLocaleString(locale));
}
