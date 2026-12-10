<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ocrEditor/OcrBoxes.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<script>
    // The boxes of the OCR editor's blocks over the image (ocrEditorModel.js), drawn in image space
    // through the live viewport transform, so they pan, zoom and rotate with it. Plain blocks show
    // their word boxes (uncertain words dashed), or the line itself where its words have no box
    // (`lineMark`, engines that locate lines only); blocks with a colour (the import's sections) a
    // frame in that colour with its name on a chip beside or above it. The chosen block is
    // highlighted. The layer takes no pointer events: the image view finds the block under a click
    // (blockAt) and lets every drag pan the image.

    /**
     * @type {{
     *   blocks: import('./ocrEditorModel.js').OcrBlock[],
     *   width: number,
     *   height: number,
     *   vt: number[],
     *   selected?: string | null,
     *   hovered?: string | null
     * }}
     */
    let { blocks, width, height, vt, selected = null, hovered = null } = $props();

    /** @param {[number, number, number, number]} b */
    const px = (b) => [b[0] * width, b[1] * height, b[2] * width, b[3] * height];

    let boxes = $derived(blocks.filter((b) => b.box).map((block) => ({
        key: block.key,
        edited: !!block.edited,
        color: block.color ?? '',
        dashed: !!block.dashed,
        excluded: !!block.excluded,
        faded: !!block.faded,
        box: px(/** @type {[number, number, number, number]} */ (block.box)),
        words: (block.words ?? []).map((w) => ({ box: px(w.box), uncertain: w.uncertain })),
        lineMark: block.lineMark ?? null
    })));

    /** On screen: the bounding rectangle of a box, for the chips. @param {[number, number, number, number]} b */
    function screen(b) {
        const [a, bb, c, d, e, f] = vt;
        const xs = [];
        const ys = [];
        for (const [x, y] of [[b[0], b[1]], [b[0] + b[2], b[1]], [b[0], b[1] + b[3]], [b[0] + b[2], b[1] + b[3]]]) {
            xs.push(a * x * width + c * y * height + e);
            ys.push(bb * x * width + d * y * height + f);
        }
        const left = Math.min(...xs);
        const top = Math.min(...ys);
        return `left:${left}px;top:${top}px;width:${Math.max(...xs) - left}px;height:${Math.max(...ys) - top}px`;
    }

    let chips = $derived(blocks.filter((b) => b.box && b.chip));
</script>

<svg class="ocr-boxes" aria-hidden="true" data-testid="ocr-layer">
    <g transform={`matrix(${vt[0]} ${vt[1]} ${vt[2]} ${vt[3]} ${vt[4]} ${vt[5]})`}>
        {#each boxes as block (block.key)}
            <g
                class="block"
                data-block={block.key}
                class:coloured={!!block.color}
                class:dashed={block.dashed}
                class:excluded={block.excluded}
                class:faded={block.faded}
                class:selected={block.key === selected}
                class:hovered={block.key === hovered}
                class:edited={block.edited}
                style={block.color ? `--c:${block.excluded ? 'hsl(0 0% 55%)' : block.color}` : undefined}
            >
                <rect class="block-box" x={block.box[0]} y={block.box[1]} width={block.box[2]} height={block.box[3]} />
                {#if block.lineMark}
                    <rect class="word line" class:uncertain={block.lineMark.uncertain} x={block.box[0]} y={block.box[1]} width={block.box[2]} height={block.box[3]} data-testid="ocr-line-mark" />
                {/if}
                {#each block.words as word, i (i)}
                    <rect class="word" class:uncertain={word.uncertain} x={word.box[0]} y={word.box[1]} width={word.box[2]} height={word.box[3]} />
                {/each}
            </g>
        {/each}
    </g>
</svg>

{#if chips.length}
    <div class="chips" aria-hidden="true">
        {#each chips as block (block.key)}
            {@const box = /** @type {[number, number, number, number]} */ (block.box)}
            <div class="frame" class:selected={block.key === selected} class:hovered={block.key === hovered} class:none={block.dashed} class:excluded={block.excluded} class:faded={block.faded} style="{screen(box)};--c:{block.excluded ? 'hsl(0 0% 55%)' : block.color ?? 'hsl(0 0% 45%)'}">
                <span class="chip" class:side={box[0] + box[2] < 0.72} class:below={box[1] < 0.03}>{block.chip}</span>
            </div>
        {/each}
    </div>
{/if}

<style lang="scss">
    .ocr-boxes,
    .chips {
        position: absolute;
        inset: 0;
        z-index: 4;
        pointer-events: none;
        width: 100%;
        height: 100%;
        overflow: visible;
    }

    .chips {
        overflow: hidden;
    }

    rect {
        vector-effect: non-scaling-stroke;
    }

    .block-box {
        fill: transparent;
        stroke: none;
    }

    .word {
        fill: rgba(14, 165, 233, 0.12);
        stroke: rgba(14, 165, 233, 0.85);
        stroke-width: 1;
    }

    .word.uncertain {
        stroke: rgba(239, 68, 68, 0.9);
        stroke-dasharray: 3 2;
    }

    .block.edited .word {
        fill: rgba(100, 116, 139, 0.12);
        stroke: rgba(100, 116, 139, 0.8);
    }

    .block.hovered .block-box {
        fill: rgba(14, 165, 233, 0.1);
    }

    .block.selected .block-box {
        fill: rgba(245, 158, 11, 0.22);
        stroke: rgb(217, 119, 6);
        stroke-width: 2;
    }

    .block.selected .word {
        fill: rgba(245, 158, 11, 0.18);
        stroke: rgb(217, 119, 6);
    }

    /* A section of the import: a frame in the colour of its field. */
    .block.coloured {
        .block-box {
            fill: color-mix(in srgb, var(--c) 10%, transparent);
            stroke: var(--c);
            stroke-width: 2;
        }
        &.dashed .block-box {
            stroke-dasharray: 5 3;
        }
        &.excluded .block-box {
            stroke-dasharray: 2 3;
            fill: color-mix(in srgb, var(--c) 8%, transparent);
        }
        &.faded {
            opacity: 0.45;
        }
        &.hovered .block-box,
        &.selected .block-box {
            fill: color-mix(in srgb, var(--c) 22%, transparent);
        }
    }

    .frame {
        position: absolute;
        border-radius: 3px;

        &.selected {
            outline: 2px solid hsl(var(--color-text-primary, 210 4% 11%));
            outline-offset: 2px;
            z-index: 2;
        }
    }

    .chip {
        position: absolute;
        left: -2px;
        bottom: 100%;
        max-width: 16rem;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        padding: 0 0.3rem;
        border-radius: 3px 3px 0 0;
        background: var(--c);
        color: #fff;
        font-size: 0.68rem;
        font-weight: 600;
        line-height: 1.35;
        letter-spacing: 0.02em;

        &.below {
            bottom: auto;
            top: 100%;
            border-radius: 0 0 3px 3px;
        }
        /* Beside the line, where forms and cards mostly have room: the line above stays readable. */
        &.side {
            left: calc(100% + 4px);
            bottom: auto;
            top: 50%;
            transform: translateY(-50%);
            border-radius: 3px;
        }
    }

    .frame:not(.hovered):not(.selected) .chip {
        opacity: 0.88;
    }

    .frame.none .chip {
        background: hsl(0 0% 45%);
    }

    .frame.excluded .chip {
        background: hsl(0 0% 55%);
    }

    .frame.faded {
        opacity: 0.45;
    }
</style>
