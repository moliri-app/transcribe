// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

/**
 * Mirror selected Moliri components, styles and its i18n setup into `src/lib/moliri/`, and carry
 * Moliri's translations of their texts into Transcribe's catalogues.
 *
 * WHY MIRROR. Transcribe is to look and work like Moliri without a shared package: Moliri stays
 * closed, this repository is open. So copies live here and this script keeps them equal. Changes
 * are made in Moliri, never here.
 *
 * THE COPY IS VERBATIM. Same relative layout as under Moliri's `src/` (so
 * `lib/components/ui/Button.svelte` → `src/lib/moliri/components/ui/Button.svelte`), with these
 * changes only:
 *   - a header with the MPL notice and the origin,
 *   - `#lib/components/…`, `#lib/i18n/…` and `#lib/history/…` point at the mirrors under
 *     `$lib/moliri/…`, Moliri's confirm dialog at our own `$lib/verwerfen.js`, and wuchale's files at
 *     our `src/locales/` (REWRITES),
 *   - line endings become LF.
 *
 * TEXTS. Transcribe uses wuchale like Moliri (wuchale.config.js): the mirrors keep Moliri's English
 * source texts, wuchale extracts them into `src/locales/<locale>.po` with everything else, and this
 * script then sets the translation of every entry a mirrored file uses to Moliri's translation of
 * the same text (same msgid and context, from Moliri's `src/locales/<locale>.po`). A text Moliri has
 * not translated keeps whatever Transcribe's catalogue has (English if nothing).
 *
 * WHERE MOLIRI LIVES. `MOLIRI_SRC` (path to a checkout of moliri_sveltekit), otherwise
 * `../MOLIRI-DB/moliri_sveltekit` next to the folder this repository sits in (also from a git
 * worktree). Mirroring and checking need a Moliri checkout; the build needs neither, the mirrors and
 * catalogues are checked in.
 *
 *   node scripts/sync-moliri.mjs          mirror, extract, carry translations over (pnpm sync:moliri)
 *   node scripts/sync-moliri.mjs --check  check only (pnpm sync:check, exit 1 on a difference)
 *   --verbose                             also list the mirrors' texts Moliri has not translated
 *   --only <path>                         mirror (or check) only the files of FILES below <path>,
 *                                         e.g. lib/components/ocrEditor, and carry only their
 *                                         translations over: takes in one more component without
 *                                         taking along what changed in Moliri's others meanwhile
 */

import { execFileSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdir, readdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';
import PO from 'pofile';

const onlyAt = process.argv.indexOf('--only');
/** Below which path of FILES to mirror (--only), or "" for all. */
const only = onlyAt > 0 ? (process.argv[onlyAt + 1] ?? '').replaceAll('\\', '/').replace(/\/$/, '') : '';
const chosen = (/** @type {string} */ file) => !only || file === only || file.startsWith(only + '/');

const frontend = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const TARGET = path.join(frontend, 'src', 'lib', 'moliri');
const LOCALES_DIR = path.join(frontend, 'src', 'locales');

/** Mirrored files, relative to Moliri's `src/`. One more line takes in one more file. */
const FILES = [
	// The interface language (stored choice, browser languages, English) and which strings wuchale
	// takes as text; wuchale.config.js reads both.
	'lib/i18n/locale.js',
	'lib/i18n/reactiveLocale.js',
	'lib/i18n/heuristic.js',
	// counted texts; reads wuchale's plural rules from src/locales/ (see REWRITES)
	'lib/i18n/plural.js',
	'lib/components/ui/Button.svelte',
	'lib/components/ui/button.js',
	'lib/components/ui/Tabs.svelte',
	'lib/components/ui/tabs.js',
	'lib/components/ui/segmentedControl.js', // imported by tabs.js
	'lib/components/ui/Modal.svelte',
	// imported by Modal (focus and stacking; paging between entries; the back button closes it)
	'lib/components/ui/dialogFocus.js',
	'lib/components/ui/Pager.svelte',
	'lib/history/closeOnBack.svelte.js',
	'lib/history/overlayHistory.js',
	'lib/components/ui/Dropdown.svelte',
	'lib/components/ui/menuKeys.js',
	'lib/components/ui/DropdownItem.svelte',
	'lib/components/ui/Toggle.svelte',
	'lib/components/ui/KeyboardTooltip.svelte',
	'lib/components/ui/LoadingWrapper.svelte',
	'lib/components/ui/Spinner.svelte',
	'lib/components/ui/LiveRegion.svelte', // imported by LoadingWrapper
	// The transcript editor (Moliri took it over from transcribe-go and built on it). Without
	// moliriStore.js: transcribe-go brings a store of its own (src/lib/editor/speicher.js).
	...[
		'TranscriptEditor.svelte',
		'Zeitleiste.svelte',
		'Manuskript.svelte',
		'Seitenspalte.svelte',
		'Player.svelte',
		'SprecherMenue.svelte',
		'Sprachwahl.svelte',
		'Bereich.svelte',
		'Clip.svelte',
		'editor.svelte.js',
		'model.js',
		'sprachen.js'
	].map((f) => `lib/components/files/transcript/editor/${f}`),
	// Not mirrored: confirm/ConfirmDialog (pulls in ComboInput with Svelecte from a GitHub fork), whose
	// question before unsaved input is lost is asked by src/lib/verwerfen.js here (see REWRITES), and
	// VidstackPlayer (video player; the editor plays audio with its own follow-along).
	// The OCR editor (Moliri's tab "Text" of the file window and the review of its OCR import share
	// it): the image with the boxes of what was read, the text to correct beside it. The page /image
	// shows an image of the library with it; files/ocr/ocrModel.js turns a result in format 1 with
	// its corrections into the editor's blocks, as Moliri's tab does.
	...['OcrEditor.svelte', 'OcrImageView.svelte', 'OcrBoxes.svelte', 'OcrTextList.svelte', 'ocrEditorModel.js', 'ocrEditorState.svelte.js'].map(
		(f) => `lib/components/ocrEditor/${f}`
	),
	'lib/components/files/ocr/ocrModel.js',
	'scss/colors.scss',
	'scss/reset.scss',
	'scss/components.scss'
];

const MPL = [
	'This Source Code Form is subject to the terms of the Mozilla Public',
	'License, v. 2.0. If a copy of the MPL was not distributed with this',
	'file, You can obtain one at https://mozilla.org/MPL/2.0/.'
];

function header(file) {
	const origin = [
		`Mirrored from Moliri (src/${file}) by frontend/scripts/sync-moliri.mjs.`,
		'Do not change it here: change it in Moliri, then pnpm sync:moliri.'
	];
	if (file.endsWith('.svelte')) {
		const block = (lines) => `<!-- ${lines.join('\n     ')} -->`;
		return `${block(MPL)}\n${block(origin)}\n`;
	}
	return [...MPL, '', ...origin].map((l) => (l ? `// ${l}` : '//')).join('\n') + '\n\n';
}

/** The import paths that change (besides the header and the line endings); Moliri writes `#lib/` now. */
const REWRITES = [
	// First: Moliri's confirm dialog is not mirrored, a module of our own asks (src/lib/verwerfen.js).
	[/(['"])[$#]lib\/components\/confirm\/dialogStore\.js\1/g, '$1$lib/verwerfen.js$1'],
	[/(['"])[$#]lib\/(components|i18n|history)\//g, '$1$lib/moliri/$2/'],
	// i18n/plural.js: wuchale's files lie in src/locales/ here too, but the mirror one folder deeper.
	[/(['"])((?:\.\.\/)+locales\/)/g, '$1../$2']
];

const lf = (s) => s.replace(/\r\n/g, '\n');

/** Where a mirrored file sits, relative to the frontend (as wuchale writes it into `#:` references). */
const mirrorRef = (/** @type {string} */ file) => `src/lib/moliri/${file.replace(/^lib\//, '')}`;

function moliriSource() {
	const candidates = [];
	if (process.env.MOLIRI_SRC) candidates.push(path.resolve(process.env.MOLIRI_SRC));
	else {
		// The main checkout of this repository, also when running in a worktree.
		let repo = path.resolve(frontend, '..');
		try {
			const common = execFileSync('git', ['rev-parse', '--path-format=absolute', '--git-common-dir'], {
				cwd: frontend,
				encoding: 'utf8'
			}).trim();
			repo = path.dirname(common);
		} catch {
			// no git: then from the working directory
		}
		candidates.push(path.resolve(repo, '..', '..', 'MOLIRI-DB', 'moliri_sveltekit'));
		candidates.push(path.resolve(frontend, '..', '..', '..', 'MOLIRI-DB', 'moliri_sveltekit'));
	}
	const found = candidates.find((c) => existsSync(path.join(c, 'src', 'lib', 'components', 'ui')));
	if (!found) {
		console.error(`Moliri checkout not found (looked in: ${candidates.join(', ')}).`);
		console.error('Set MOLIRI_SRC to the moliri_sveltekit folder.');
		process.exit(2);
	}
	return found;
}

/** What is to be under src/lib/moliri/: path → content. */
async function expected(source) {
	const out = new Map();
	for (const file of FILES.filter(chosen)) {
		let text = lf(await readFile(path.join(source, 'src', file), 'utf8'));
		for (const [from, to] of REWRITES) text = text.replace(from, to);
		const rest = [...text.matchAll(/(['"])[$#]lib\/(?!moliri\/|verwerfen\.js)([^'"]+)\1/g)].map((x) => x[2]);
		if (rest.length) throw new Error(`${file} imports ${rest.join(', ')} from Moliri; mirror it too or rewrite it here.`);
		out.set(file.replace(/^lib\//, ''), header(file) + text);
	}
	return out;
}

async function present(dir = TARGET, prefix = '') {
	const out = [];
	for (const e of await readdir(dir, { withFileTypes: true }).catch(() => [])) {
		const rel = prefix ? `${prefix}/${e.name}` : e.name;
		if (e.isDirectory()) out.push(...(await present(path.join(dir, e.name), rel)));
		else out.push(rel);
	}
	return out;
}

// ---------------------------------------------------------------------------------------------
// Translations: Moliri's for every text a mirrored file uses

const key = (/** @type {any} */ item) => `${item.msgctxt ?? ''}\x04${item.msgid}\x04${item.msgid_plural ?? ''}`;
const translated = (/** @type {string[]} */ msgstr) => msgstr.length > 0 && msgstr.every((s) => s);

/** @returns {Promise<PO | null>} */
async function loadPo(/** @type {string} */ file) {
	return existsSync(file) ? PO.parse(lf(await readFile(file, 'utf8'))) : null;
}

/**
 * Sets the translations of the mirrored files' texts in Transcribe's catalogues to Moliri's.
 * Returns the differences found (in check mode nothing is written).
 */
async function carryTranslations(/** @type {string} */ source, /** @type {boolean} */ check) {
	const mirrored = new Set(FILES.filter(chosen).map(mirrorRef));
	const own = await loadPo(path.join(LOCALES_DIR, 'en.po'));
	if (!own) return ['src/locales/en.po missing: run pnpm exec wuchale first'];
	const locales = (await readdir(LOCALES_DIR)).filter((f) => /^[a-z]{2}\.po$/.test(f)).map((f) => f.slice(0, 2));
	const problems = [];
	const untranslated = new Set();
	for (const locale of locales) {
		if (locale === 'en') continue;
		const file = path.join(LOCALES_DIR, `${locale}.po`);
		const po = await loadPo(file);
		const moliri = await loadPo(path.join(source, 'src', 'locales', `${locale}.po`));
		if (!po || !moliri) continue;
		const theirs = new Map(moliri.items.filter((i) => !i.obsolete && translated(i.msgstr)).map((i) => [key(i), i.msgstr]));
		let changed = 0;
		for (const item of po.items) {
			if (item.obsolete || !item.references.some((r) => mirrored.has(r.replace(/:\d+$/, '')))) continue;
			const str = theirs.get(key(item));
			if (!str) {
				untranslated.add(`${locale}: ${JSON.stringify(item.msgid)}`);
				continue;
			}
			if (JSON.stringify(str) === JSON.stringify(item.msgstr)) continue;
			changed++;
			if (check) problems.push(`src/locales/${locale}.po: ${JSON.stringify(item.msgid)} differs from Moliri`);
			else item.msgstr = [...str];
		}
		if (changed && !check) {
			await writeFile(file, po.toString() + '\n', 'utf8');
			console.log(`${changed} translations from Moliri: src/locales/${locale}.po`);
		}
	}
	if (untranslated.size) {
		const by = Object.groupBy([...untranslated], (u) => u.slice(0, 2));
		const counts = Object.entries(by).map(([l, list]) => `${l} ${list.length}`).join(', ');
		console.warn(`Texts of the mirrors Moliri has not translated, left as in Transcribe's catalogue: ${counts}.`);
		if (process.argv.includes('--verbose')) for (const u of untranslated) console.warn(`  ${u}`);
	}
	return problems;
}

// ---------------------------------------------------------------------------------------------

const check = process.argv.includes('--check');
const source = moliriSource();
const want = await expected(source);
const problems = [];

for (const [rel, text] of want) {
	const file = path.join(TARGET, rel);
	const have = existsSync(file) ? lf(await readFile(file, 'utf8')) : null;
	if (have === text) continue;
	if (check) problems.push(`${have === null ? 'missing' : 'differs'}: src/lib/moliri/${rel}`);
	else {
		await mkdir(path.dirname(file), { recursive: true });
		await writeFile(file, text, 'utf8');
		console.log(`${have === null ? 'new' : 'updated'}: src/lib/moliri/${rel}`);
	}
}
for (const rel of only ? [] : await present()) {
	if (!want.has(rel)) problems.push(`not in the list (delete it or add it to FILES): src/lib/moliri/${rel}`);
}

// The mirrors' texts into the catalogues (wuchale's extraction), then Moliri's translations.
if (!check && !problems.length) {
	execFileSync(process.execPath, [path.join(frontend, 'node_modules', 'wuchale', 'dist', 'cli', 'index.js')], {
		cwd: frontend,
		stdio: 'inherit'
	});
}
if (!problems.length) problems.push(...(await carryTranslations(source, check)));

if (problems.length) {
	console.error(problems.join('\n'));
	if (check) console.error(`\nDiffers from Moliri (${source}). pnpm sync:moliri brings it in line.`);
	process.exit(1);
}
console.log(check ? `Mirrors match Moliri (${source}).` : `Mirrored from ${source}.`);
