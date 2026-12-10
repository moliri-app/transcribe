// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Mirrored from Moliri (src/lib/components/ocrEditor/ocrEditorState.svelte.js) by frontend/scripts/sync-moliri.mjs.
// Do not change it here: change it in Moliri, then pnpm sync:moliri.

/**
 * What the image and the text of the OCR editor share (ocrEditorModel.js): the blocks, whether
 * their boxes show, the chosen and the hovered block. A block chosen on one side is highlighted
 * on the other.
 */
export class OcrEditorState {
    /** @type {import('./ocrEditorModel.js').OcrBlock[]} */
    blocks = $state.raw([]);
    /** The boxes are shown on the image. */
    visible = $state(true);
    /** @type {string | null} key of the chosen block */
    selected = $state(null);
    /** @type {'text' | 'image' | null} where the block was chosen */
    selectedFrom = $state(null);
    /** @type {string | null} key of the block under the pointer, on either side */
    hovered = $state(null);
    /** Counts the requests of the text to bring the chosen block into view on the image. */
    reveal = $state(0);

    /** @param {import('./ocrEditorModel.js').OcrBlock[]} blocks */
    setBlocks(blocks) {
        this.blocks = blocks;
        if (this.selected && !blocks.some((b) => b.key === this.selected)) this.selected = null;
        if (this.hovered && !blocks.some((b) => b.key === this.hovered)) this.hovered = null;
    }

    /** A block chosen in the text: the boxes show, the image brings it into view. @param {string | null} key */
    chooseInText(key) {
        this.selected = key;
        this.selectedFrom = 'text';
        if (key) {
            this.visible = true;
            this.reveal++;
        }
    }

    /** A box clicked on the image: the text scrolls to its block. @param {string | null} key */
    chooseInImage(key) {
        this.selected = key;
        this.selectedFrom = 'image';
    }
}
