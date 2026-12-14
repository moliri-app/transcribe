// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/files/ocr/ocrModel.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * OCR text of an image (docs/plan/transkription-ocr-plan.md §3, §6.2, W9), the pure part: the lines
 * of the stored result for the tab „Text“ and the blocks they make in the shared OCR editor
 * (ocrEditor/), the plain text, and the corrections a retyped line makes.
 *
 * The stored result (`final` of R/file/texts.php, kind 'ocr'; format 1 of
 * docs/plan/ocr-engines-plan.md §2.1 with the corrections):
 *   { engine, language, layout, pages: [{ width, height, lines: [{ bbox, para, text, p?,
 *     machine_text?, edited?, words: [{ w, bbox?, p? }] }] }], corrections_unmatched? }
 * Boxes are [x, y, width, height] in pixels of the image that was read (a derivative), with its
 * width and height on the page. Engines that locate lines only give words without boxes (or
 * no words, the confidence then on the line): the editor marks the line instead of its words. The server applies the corrections (static/api/_func/
 * text_jobs.php, textJobOcrApply), matching them to a line by its box; the same rule is used
 * here to find the corrections of a line.
 */

import { UNCERTAIN, normaliseBox, wordRanges } from '$lib/moliri/components/ocrEditor/ocrEditorModel.js';

export { UNCERTAIN };
/**
 * Tesseract models of the service (server/transcribe/README.md, "OCR"), as offered; Russian,
 * Ukrainian, Greek and Japanese only where a place reads them (placeReads).
 */
export const OCR_LANGUAGES = ['deu', 'deu+eng', 'eng', 'deu+frak2021', 'rus', 'ukr', 'ell', 'jpn'];
/**
 * The script a language is written in, for engines that name what they read by script, not by
 * language: the desktop app's PP-OCR (engine „onnx“) lists latin, cyrillic, greek and japanese.
 * @type {Record<string, string>}
 */
export const OCR_SCRIPT_OF = {
	deu: 'latin', eng: 'latin', frak2021: 'latin', frk: 'latin',
	rus: 'cyrillic', ukr: 'cyrillic', bel: 'cyrillic', bul: 'cyrillic', srp: 'cyrillic',
	ell: 'greek', jpn: 'japanese', jpn_vert: 'japanese'
};
/**
 * Do these models (an engine's languages, or scripts) read the languages ('deu+rus')?
 * @param {string[]} models @param {string} languages
 */
export function modelsRead(models, languages) {
	return String(languages ?? '').split('+').every((m) => m && (models.includes(m) || models.includes(OCR_SCRIPT_OF[m])));
}
/** The languages in other scripts than Latin, offered only where a place says it reads them. */
export const OTHER_SCRIPTS = OCR_LANGUAGES.filter((code) => OCR_SCRIPT_OF[code] !== 'latin' && !code.includes('+'));
/** Fraktur models offered before frak2021 (`frk`, the script model): read worse and slower. */
const OLD_FRAKTUR = /(^|\+)(frk|fraktur)(\+|$)/i;

/**
 * The offered choice for the languages of an earlier run: an older Fraktur choice becomes
 * „Deutsch + Fraktur“, anything else not offered German.
 * @param {unknown} languages
 */
export function ocrLanguageChoice(languages) {
	const value = String(languages ?? '');
	if (OCR_LANGUAGES.includes(value)) return value;
	return OLD_FRAKTUR.test(value) ? 'deu+frak2021' : 'deu';
}
/** Page layouts of the service: page, index card or form, label, writing on objects. */
export const OCR_LAYOUTS = ['auto', 'lines', 'block', 'sparse'];

/**
 * @typedef {[number, number, number, number]} Box
 * @typedef {{ w: string, bbox: Box | null, p: number, uncertain: boolean }} OcrWord
 * @typedef {object} OcrLine
 * @property {string} key          page and index, stable while the result stays
 * @property {number} page
 * @property {number} index
 * @property {number} para
 * @property {Box} bbox
 * @property {string} text         what people see (the correction, if any)
 * @property {string} machineText  what the machine read
 * @property {boolean} edited
 * @property {OcrWord[]} words     in reading order, with or without a box
 * @property {boolean} uncertain   read with little confidence as a whole (the line's own `p`)
 * @typedef {{ lines: { page: number, bbox: Box, text: string }[] }} OcrAnnotations
 */

/** @param {unknown} value @returns {Box | null} */
function toBox(value) {
    if (!Array.isArray(value) || value.length !== 4) return null;
    const box = value.map(Number);
    if (box.some((n) => !Number.isFinite(n)) || box[2] <= 0 || box[3] <= 0) return null;
    return /** @type {Box} */ (box);
}

/** @param {unknown} text */
function clean(text) {
    return String(text ?? '').replace(/\s+/g, ' ').trim();
}

/**
 * The pages of a result with their size (for scaling the boxes).
 * @param {any} doc
 * @returns {{ width: number, height: number }[]}
 */
export function ocrPages(doc) {
    const pages = Array.isArray(doc?.pages) ? doc.pages : [];
    return pages.map((/** @type {any} */ page) => ({ width: Number(page?.width) || 0, height: Number(page?.height) || 0 }));
}

/**
 * All lines of a result, page by page, without lines that have no box.
 * @param {any} doc
 * @returns {OcrLine[]}
 */
export function ocrLines(doc) {
    /** @type {OcrLine[]} */
    const out = [];
    const pages = Array.isArray(doc?.pages) ? doc.pages : [];
    pages.forEach((/** @type {any} */ page, pageIndex) => {
        const lines = Array.isArray(page?.lines) ? page.lines : [];
        lines.forEach((/** @type {any} */ line, index) => {
            const bbox = toBox(line?.bbox);
            if (!bbox) return;
            const words = (Array.isArray(line.words) ? line.words : [])
                .map((/** @type {any} */ w) => {
                    if (!String(w?.w ?? '').trim()) return null;
                    const p = Number(w.p);
                    return { w: String(w.w), bbox: toBox(w.bbox), p: Number.isFinite(p) ? p : 1, uncertain: Number.isFinite(p) && p < UNCERTAIN };
                })
                .filter(Boolean);
            const p = Number(line.p);
            const read = clean(line.text ?? words.map((/** @type {OcrWord} */ w) => w.w).join(' '));
            const edited = line.edited === true;
            out.push({
                key: `${pageIndex}:${index}`,
                page: pageIndex,
                index,
                para: Number(line.para) || 0,
                bbox,
                text: read,
                machineText: edited ? clean(line.machine_text) : read,
                edited,
                words: /** @type {OcrWord[]} */ (words),
                uncertain: Number.isFinite(p) && p < UNCERTAIN
            });
        });
    });
    return out;
}

/**
 * The text to copy: one line per line, an empty line between paragraphs and pages; removed lines
 * (empty text) left out.
 * @param {OcrLine[]} lines
 */
export function ocrPlainText(lines) {
    let out = '';
    /** @type {OcrLine | null} */
    let last = null;
    for (const line of lines) {
        if (!line.text) continue;
        if (last) out += last.page !== line.page || last.para !== line.para ? '\n\n' : '\n';
        out += line.text;
        last = line;
    }
    return out;
}

/**
 * How much two boxes cover each other (intersection over union), as the server matches.
 * @param {Box} a @param {Box} b
 */
export function boxOverlap(a, b) {
    const w = Math.min(a[0] + a[2], b[0] + b[2]) - Math.max(a[0], b[0]);
    const h = Math.min(a[1] + a[3], b[1] + b[3]) - Math.max(a[1], b[1]);
    if (w <= 0 || h <= 0) return 0;
    const inter = w * h;
    return inter / (a[2] * a[3] + b[2] * b[3] - inter);
}

/**
 * The lines as blocks of the OCR editor (ocrEditor/ocrEditorModel.js): a paragraph per page and
 * paragraph of the result, boxes normalised to the page that was read, uncertain words marked
 * as long as the line is what the machine read. Where no word of a line has a box, the line's
 * box is marked instead (`lineMark`), and a line read uncertainly as a whole is uncertain all
 * along its text.
 * @param {OcrLine[]} lines @param {{ width: number, height: number }[]} pages
 * @returns {import('$lib/moliri/components/ocrEditor/ocrEditorModel.js').OcrBlock[]}
 */
export function ocrBlocks(lines, pages) {
    return lines.map((line) => {
        const page = pages[line.page];
        const words = line.words.flatMap((w) => {
            const box = w.bbox ? normaliseBox(w.bbox, page) : null;
            return box ? [{ box, uncertain: w.uncertain }] : [];
        });
        const lineUncertain = !line.edited && (line.uncertain || (!words.length && line.words.some((w) => w.uncertain)));
        const ranges = line.edited ? [] : wordRanges(line.text, line.words);
        return {
            key: line.key,
            group: `${line.page}:${line.para}`,
            text: line.text,
            box: normaliseBox(line.bbox, page),
            words,
            ...(words.length ? {} : { lineMark: { uncertain: lineUncertain } }),
            uncertain: !ranges.length && lineUncertain && line.text ? [[0, line.text.length]] : ranges,
            edited: line.edited,
            original: line.machineText
        };
    });
}

/**
 * The corrections after retyping a line: its earlier corrections go (those on its page whose box
 * covers it at least half), the new text comes in unless it is what the machine read.
 * @param {OcrAnnotations | null | undefined} annotations @param {OcrLine} line @param {string} text
 * @returns {OcrAnnotations}
 */
export function correctLine(annotations, line, text) {
    const kept = (Array.isArray(annotations?.lines) ? annotations.lines : []).filter((c) => {
        const box = toBox(c?.bbox);
        return !(box && Number(c.page) === line.page && boxOverlap(box, line.bbox) >= 0.5);
    });
    const value = clean(text);
    if (value !== line.machineText) kept.push({ page: line.page, bbox: line.bbox, text: value });
    return { lines: kept };
}
