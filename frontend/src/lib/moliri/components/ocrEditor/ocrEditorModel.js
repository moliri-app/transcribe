// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ocrEditor/ocrEditorModel.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * The OCR editor shared by the tab „Text“ of the file window and the review of the OCR import
 * (docs/plan/transkription-ocr-plan.md W9), the pure part: what the editor shows and searches.
 *
 * Both callers turn what they have into blocks: the tab one block per OCR line, the import one
 * per section. A block has its text, its box on the image and the places of words read with
 * little confidence. Boxes are normalised to the image, [x, y, width, height] in 0–1, so the
 * image view can place them on whatever it shows (deep-zoom tiles or a page image).
 */

/**
 * @typedef {[number, number, number, number]} Box  normalised to the image
 * @typedef {[number, number]} Range  [start, end) in a block's text
 * @typedef {object} OcrBlock
 * @property {string} key
 * @property {string} text          what the editor shows and edits
 * @property {Box | null} box       on the image; null: shown in the text only
 * @property {string | number} [group]  blocks next to each other with the same group form a paragraph
 * @property {{ box: Box, uncertain: boolean }[]} [words]  word boxes drawn on the image
 * @property {{ uncertain: boolean }} [lineMark]  no word has a box: the block's box is marked
 *                                  on the image instead (engines that locate lines only)
 * @property {Range[]} [uncertain]  words read uncertainly, in `text`
 * @property {boolean} [edited]     corrected by someone; then `original` is what was read
 * @property {string} [original]
 * @property {string} [label]       shown before the text, not edited (`Inventarnr.`)
 * @property {string} [color]       colour of the box and the block (the import's field)
 * @property {string} [chip]        name on the box (the import's field)
 * @property {boolean} [dashed]     drawn dashed (a section without field)
 * @property {boolean} [excluded]   left out (the import's „Auslassen“): dotted, grey, struck through
 * @property {boolean} [faded]      drawn faint on the image (outside the objects drawn on a page)
 */

/** Words read with less confidence than this are marked (as in the transcript, plan §6.1). */
export const UNCERTAIN = 0.5;

/** @param {unknown} text */
function clean(text) {
    return String(text ?? '').replace(/\s+/g, ' ').trim();
}

/**
 * Paragraphs of the text: neighbouring blocks of the same group (each block its own without one).
 * @param {OcrBlock[]} blocks
 * @returns {OcrBlock[][]}
 */
export function blockGroups(blocks) {
    /** @type {OcrBlock[][]} */
    const out = [];
    /** @type {OcrBlock | null} */
    let last = null;
    for (const block of blocks) {
        if (!last || last.group == null || last.group !== block.group) out.push([]);
        out[out.length - 1].push(block);
        last = block;
    }
    return out;
}

/**
 * Where the words of a text are that were read uncertainly, found in order.
 * @param {string} text
 * @param {{ w: string, uncertain: boolean }[]} words  in reading order
 * @returns {Range[]}
 */
export function wordRanges(text, words) {
    /** @type {Range[]} */
    const out = [];
    let at = 0;
    for (const word of words) {
        const w = clean(word.w);
        if (!w) continue;
        const i = text.indexOf(w, at);
        if (i < 0) continue;
        if (word.uncertain) out.push([i, i + w.length]);
        at = i + w.length;
    }
    return out;
}

/**
 * Ranges of a text after it was changed: those before and after the changed part stay (moved by
 * what was typed), those in it go (the word was retyped).
 * @param {string} before @param {string} after @param {Range[] | undefined} ranges
 * @returns {Range[]}
 */
export function shiftRanges(before, after, ranges) {
    if (!ranges?.length || before === after) return ranges ?? [];
    let p = 0;
    while (p < before.length && p < after.length && before[p] === after[p]) p++;
    let s = 0;
    while (s < before.length - p && s < after.length - p && before[before.length - 1 - s] === after[after.length - 1 - s]) s++;
    const end = before.length - s;
    const delta = after.length - before.length;
    return ranges
        .filter(([a, b]) => b <= p || a >= end)
        .map(([a, b]) => /** @type {Range} */ (a >= end ? [a + delta, b + delta] : [a, b]));
}

/**
 * The ranges of the part [from, to) of a text, counted from the start of the part (a word cut by
 * the part's edge keeps what lies inside: `Zirn,` → `Zirn`).
 * @param {Range[] | undefined} ranges @param {number} from @param {number} to
 * @returns {Range[]}
 */
export function sliceRanges(ranges, from, to) {
    return (ranges ?? [])
        .filter(([a, b]) => a < to && b > from)
        .map(([a, b]) => /** @type {Range} */ ([Math.max(a, from) - from, Math.min(b, to) - from]));
}

/**
 * A block's text cut into pieces, search hits and uncertain words marked.
 * @param {string} text @param {Range[] | undefined} uncertain @param {string} query
 * @returns {{ text: string, hit: boolean, uncertain: boolean }[]}
 */
export function textParts(text, uncertain, query) {
    const q = clean(query).toLocaleLowerCase();
    /** @type {Set<number>} */
    const cuts = new Set([0, text.length]);
    /** @type {Range[]} */
    const hits = [];
    if (q) {
        const lower = text.toLocaleLowerCase();
        for (let i = lower.indexOf(q); i >= 0; i = lower.indexOf(q, i + q.length)) hits.push([i, i + q.length]);
    }
    const marks = (uncertain ?? []).filter(([a, b]) => a >= 0 && b <= text.length && a < b);
    for (const [a, b] of [...hits, ...marks]) {
        cuts.add(a);
        cuts.add(b);
    }
    const sorted = [...cuts].sort((a, b) => a - b);
    /** @type {{ text: string, hit: boolean, uncertain: boolean }[]} */
    const out = [];
    for (let i = 0; i < sorted.length - 1; i++) {
        const a = sorted[i];
        const b = sorted[i + 1];
        if (a === b) continue;
        const piece = {
            text: text.slice(a, b),
            hit: hits.some(([x, y]) => a >= x && b <= y),
            uncertain: marks.some(([x, y]) => a >= x && b <= y)
        };
        const prev = out[out.length - 1];
        if (prev && prev.hit === piece.hit && prev.uncertain === piece.uncertain) prev.text += piece.text;
        else out.push(piece);
    }
    return out.length ? out : [{ text, hit: false, uncertain: false }];
}

/**
 * The blocks whose text holds the search term (without case), in text order.
 * @param {OcrBlock[]} blocks @param {string} query
 * @returns {string[]} keys
 */
export function searchBlocks(blocks, query) {
    const q = clean(query).toLocaleLowerCase();
    if (!q) return [];
    return blocks.filter((b) => b.text.toLocaleLowerCase().includes(q)).map((b) => b.key);
}

/**
 * The blocks still to check: not corrected, with a word read uncertainly.
 * @param {OcrBlock[]} blocks
 * @returns {string[]} keys
 */
export function uncertainBlocks(blocks) {
    return blocks.filter((b) => !b.edited && b.uncertain?.length).map((b) => b.key);
}

/**
 * The next key of a list after the current one (in text order), from the start after the end.
 * @param {OcrBlock[]} blocks @param {string[]} keys @param {string | null} current @param {1 | -1} [step]
 */
export function nextKey(blocks, keys, current, step = 1) {
    if (!keys.length) return null;
    const order = new Map(blocks.map((b, i) => [b.key, i]));
    const at = current != null ? order.get(current) ?? -1 : -1;
    const sorted = [...keys].sort((a, b) => (order.get(a) ?? 0) - (order.get(b) ?? 0));
    if (step > 0) return sorted.find((k) => (order.get(k) ?? 0) > at) ?? sorted[0];
    return [...sorted].reverse().find((k) => (order.get(k) ?? 0) < (at < 0 ? Infinity : at)) ?? sorted[sorted.length - 1];
}

/**
 * The block at a point of the image (normalised), if any: the smallest box that holds it.
 * @param {OcrBlock[]} blocks @param {number} x @param {number} y
 */
export function blockAt(blocks, x, y) {
    /** @type {OcrBlock | null} */
    let best = null;
    let bestArea = Infinity;
    for (const block of blocks) {
        if (!block.box) continue;
        const [bx, by, bw, bh] = block.box;
        if (x < bx || y < by || x > bx + bw || y > by + bh) continue;
        if (bw * bh < bestArea) {
            best = block;
            bestArea = bw * bh;
        }
    }
    return best;
}

/**
 * A box in pixels of a page normalised to it (null without a page size).
 * @param {[number, number, number, number]} box @param {{ width: number, height: number } | undefined} page
 * @returns {Box | null}
 */
export function normaliseBox(box, page) {
    if (!(page?.width > 0) || !(page?.height > 0)) return null;
    return [box[0] / page.width, box[1] / page.height, box[2] / page.width, box[3] / page.height];
}
