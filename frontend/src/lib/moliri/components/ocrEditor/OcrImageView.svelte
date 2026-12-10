<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ocrEditor/OcrImageView.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<script>
	// The image of the OCR editor: deep zoom (OpenSeadragon) of DZI tiles, or of a plain image (a
	// page of the OCR import), with the blocks' boxes over it (OcrBoxes, in image space through the
	// live viewport transform). A click on a box chooses its block in the text, a block chosen in
	// the text comes into view here (zoomed in while it is too small to read). Drags pan, double
	// click zooms. While `drawing`, a drag draws a box instead (the import's frames: text to mark,
	// an object, a figure); `drawStyle` gives the frame its look while it is drawn.
	import { onMount, untrack } from 'svelte';
	import OpenSeadragon from 'openseadragon';
	import OcrBoxes from './OcrBoxes.svelte';
	import { blockAt } from './ocrEditorModel.js';

	/**
	 * @typedef {[number, number, number, number]} Box
	 * @type {{
	 *   editor: import('./ocrEditorState.svelte.js').OcrEditorState,
	 *   source: { dzi?: string | Record<string, any>, url: string },
	 *   rotation?: number,
	 *   drawing?: boolean,
	 *   drawStyle?: 'mark' | 'frame' | 'dashed',
	 *   ondraw?: (box: Box, at: { x: number, y: number }) => void,
	 *   overlay?: import('svelte').Snippet<[(box: Box) => string]>
	 * }}
	 */
	let { editor, source, rotation = 0, drawing = false, drawStyle = 'dashed', ondraw = () => {}, overlay } = $props();

	/** A chosen block lower than this on screen is zoomed to READABLE_PX. */
	const SMALL_PX = 12;
	const READABLE_PX = 30;
	/** A drawn box smaller than this (of the image, both sides) is taken as a click. */
	const MIN_DRAW = 0.003;

	/** @type {HTMLDivElement | undefined} */
	let el = $state();
	/** @type {any} */
	let viewer = $state.raw(null);
	/** @type {number[] | null} image px -> container px: [a, b, c, d, e, f] */
	let vt = $state(null);
	/** Image space of the viewer: the content size of what it shows. */
	let size = $state({ w: 0, h: 0 });
	/** @type {{ x0: number, y0: number, x1: number, y1: number } | null} container px */
	let drag = $state(null);

	// dzi: a DZI URL or an IIIF info.json object (filePreview.js resolveDeepZoomSource)
	let sourceKey = $derived(`${typeof source?.dzi === 'object' ? source.dzi?.id ?? '' : source?.dzi ?? ''}|${source?.url ?? ''}`);

	onMount(() => {
		if (!el) return;
		const v = OpenSeadragon({
			element: el,
			showNavigationControl: false,
			showNavigator: false,
			degrees: rotation,
			crossOriginPolicy: 'Anonymous',
			maxZoomPixelRatio: 6,
			visibilityRatio: 0.5,
			gestureSettingsMouse: { clickToZoom: false, dblClickToZoom: true },
			gestureSettingsTouch: { clickToZoom: false, dblClickToZoom: true }
		});
		v.addHandler('open-failed', () => {
			// No tiles (an older file): the plain image instead.
			if (!fellBack && source?.dzi && source.url) {
				fellBack = true;
				v.open({ type: 'image', url: source.url });
			}
		});
		for (const name of ['open', 'animation', 'update-viewport', 'resize', 'rotate']) v.addHandler(name, sync);
		v.addHandler('canvas-click', (/** @type {any} */ e) => {
			if (!e.quick) return;
			const block = blockAtPixel(e.position);
			if (block) editor.chooseInImage(block.key);
		});
		v.canvas?.addEventListener('pointermove', hover);
		v.canvas?.addEventListener('pointerleave', leave);
		viewer = v;
		return () => {
			v.canvas?.removeEventListener('pointermove', hover);
			v.canvas?.removeEventListener('pointerleave', leave);
			v.destroy();
			viewer = null;
		};
	});

	let fellBack = false;
	$effect(() => {
		sourceKey;
		const v = viewer;
		if (!v) return;
		untrack(() => {
			fellBack = false;
			vt = null;
			size = { w: 0, h: 0 };
			if (source?.dzi) v.open(source.dzi);
			else if (source?.url) v.open({ type: 'image', url: source.url });
		});
	});

	$effect(() => {
		const deg = rotation;
		untrack(() => viewer?.viewport?.setRotation?.(deg));
	});

	function item() {
		return viewer?.world?.getItemAt?.(0) ?? null;
	}

	/** Samples the projection of three image points (rotation included). */
	function sync() {
		const it = item();
		if (!it || !viewer?.viewport) return;
		const cs = it.getContentSize();
		const w = Number(cs?.x) || 0;
		const h = Number(cs?.y) || 0;
		if (!w || !h) return;
		const vp = viewer.viewport;
		const o = vp.pixelFromPoint(it.imageToViewportCoordinates(0, 0), true);
		const r = vp.pixelFromPoint(it.imageToViewportCoordinates(w, 0), true);
		const b = vp.pixelFromPoint(it.imageToViewportCoordinates(0, h), true);
		if (![o.x, r.x, b.x].every(Number.isFinite)) return;
		vt = [(r.x - o.x) / w, (r.y - o.y) / w, (b.x - o.x) / h, (b.y - o.y) / h, o.x, o.y];
		if (size.w !== w || size.h !== h) size = { w, h };
	}

	/** A point of the viewer element on the image, normalised. @param {{ x: number, y: number }} position */
	function toImage(position) {
		const it = item();
		if (!it || !size.w) return null;
		const pt = it.viewerElementToImageCoordinates(new OpenSeadragon.Point(position.x, position.y));
		return { x: pt.x / size.w, y: pt.y / size.h };
	}

	/** @param {{ x: number, y: number }} position  pixels in the viewer element */
	function blockAtPixel(position) {
		if (!editor.visible) return null;
		const pt = toImage(position);
		return pt ? blockAt(editor.blocks, pt.x, pt.y) : null;
	}

	/** @param {PointerEvent} e */
	function hover(e) {
		if (e.buttons || !el) return;
		const rect = el.getBoundingClientRect();
		const key = blockAtPixel({ x: e.clientX - rect.left, y: e.clientY - rect.top })?.key ?? null;
		if (viewer?.canvas) viewer.canvas.style.cursor = key ? 'pointer' : '';
		if (key !== editor.hovered) editor.hovered = key;
	}

	function leave() {
		if (viewer?.canvas) viewer.canvas.style.cursor = '';
		editor.hovered = null;
	}

	// A block chosen in the text: into view, and zoomed in while it is too small to read.
	let lastReveal = 0;
	$effect(() => {
		const n = editor.reveal;
		const key = editor.selected;
		if (!n || n === lastReveal || !key || !viewer?.viewport || !size.w) return;
		lastReveal = n;
		const block = editor.blocks.find((b) => b.key === key);
		const it = item();
		if (!block?.box || !it) return;
		const [x, y, w, h] = block.box;
		const rect = it.imageToViewportRectangle(x * size.w, y * size.h, w * size.w, h * size.h);
		const vp = viewer.viewport;
		const blockPx = vp.deltaPixelsFromPoints(new OpenSeadragon.Point(rect.width, rect.height), true);
		const tall = Math.min(Math.abs(blockPx.y), Math.abs(blockPx.x)) || Math.abs(blockPx.y);
		if (tall > 0 && tall < SMALL_PX) {
			vp.zoomTo(vp.getZoom(true) * (READABLE_PX / tall), rect.getCenter(), false);
			vp.panTo(rect.getCenter(), false);
			return;
		}
		const view = vp.getBounds(true);
		const inside = rect.x >= view.x && rect.y >= view.y && rect.x + rect.width <= view.x + view.width && rect.y + rect.height <= view.y + view.height;
		if (!inside) vp.panTo(rect.getCenter(), false);
	});

	/** @param {number} factor */
	function zoom(factor) {
		viewer?.viewport?.zoomBy(factor);
		viewer?.viewport?.applyConstraints();
	}

	/** Where a normalised box is in the container (its bounding rectangle), as CSS. */
	let place = $derived.by(() => {
		const t = vt;
		const { w, h } = size;
		if (!t || !w) return null;
		return (/** @type {Box} */ b) => {
			const xs = [];
			const ys = [];
			for (const [x, y] of [[b[0], b[1]], [b[0] + b[2], b[1]], [b[0], b[1] + b[3]], [b[0] + b[2], b[1] + b[3]]]) {
				xs.push(t[0] * x * w + t[2] * y * h + t[4]);
				ys.push(t[1] * x * w + t[3] * y * h + t[5]);
			}
			const left = Math.min(...xs);
			const top = Math.min(...ys);
			return `left:${left}px;top:${top}px;width:${Math.max(...xs) - left}px;height:${Math.max(...ys) - top}px`;
		};
	});

	/** @param {PointerEvent} e */
	function local(e) {
		const r = /** @type {HTMLDivElement} */ (el).getBoundingClientRect();
		return { x: e.clientX - r.left, y: e.clientY - r.top };
	}

	/** @param {PointerEvent} e */
	function drawStart(e) {
		if (e.button !== 0 || !el) return;
		e.preventDefault();
		const p = local(e);
		drag = { x0: p.x, y0: p.y, x1: p.x, y1: p.y };
		/** @type {HTMLElement} */ (e.currentTarget).setPointerCapture(e.pointerId);
	}

	/** @param {PointerEvent} e */
	function drawMove(e) {
		if (!drag) return;
		const p = local(e);
		drag = { ...drag, x1: p.x, y1: p.y };
	}

	/** @param {PointerEvent} e */
	function drawEnd(e) {
		if (!drag) return;
		const a = toImage({ x: drag.x0, y: drag.y0 });
		const b = toImage({ x: drag.x1, y: drag.y1 });
		drag = null;
		if (!a || !b) return;
		const clamp = (/** @type {number} */ n) => Math.min(1, Math.max(0, n));
		const x0 = clamp(Math.min(a.x, b.x));
		const y0 = clamp(Math.min(a.y, b.y));
		const box = /** @type {Box} */ ([x0, y0, clamp(Math.max(a.x, b.x)) - x0, clamp(Math.max(a.y, b.y)) - y0]);
		if (box[2] > MIN_DRAW || box[3] > MIN_DRAW) ondraw(box, { x: e.clientX, y: e.clientY });
	}
</script>

<div class="viewer" data-testid="ocr-viewer">
	<div class="osd" bind:this={el}></div>
	{#if vt && editor.visible && editor.blocks.length}
		<OcrBoxes blocks={editor.blocks} width={size.w} height={size.h} {vt} selected={editor.selected} hovered={editor.hovered} />
	{/if}
	{#if place && overlay}
		<div class="overlay">{@render overlay(place)}</div>
	{/if}
	{#if drawing}
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div class="draw" onpointerdown={drawStart} onpointermove={drawMove} onpointerup={drawEnd} onpointercancel={() => (drag = null)}>
			{#if drag}
				<div class="drag" data-style={drawStyle} style="left:{Math.min(drag.x0, drag.x1)}px;top:{Math.min(drag.y0, drag.y1)}px;width:{Math.abs(drag.x1 - drag.x0)}px;height:{Math.abs(drag.y1 - drag.y0)}px"></div>
			{/if}
		</div>
	{/if}
	<div class="tools">
		<button type="button" title="Zoom in" aria-label="Zoom in" onclick={() => zoom(1.4)}>
			<IconMaterialSymbolsZoomIn />
		</button>
		<button type="button" title="Zoom out" aria-label="Zoom out" onclick={() => zoom(1 / 1.4)}>
			<IconMaterialSymbolsZoomOut />
		</button>
		<button type="button" title="Home" aria-label="Home" onclick={() => viewer?.viewport?.goHome()}>
			<IconMaterialSymbolsHome />
		</button>
		{#if editor.blocks.length}
			<span class="sep"></span>
			<button
				type="button"
				class:active={editor.visible}
				aria-pressed={editor.visible}
				title={editor.visible ? /* @wc-include */ 'Hide word boxes in the image' : /* @wc-include */ 'Show word boxes in the image'}
				aria-label={editor.visible ? /* @wc-include */ 'Hide word boxes in the image' : /* @wc-include */ 'Show word boxes in the image'}
				onclick={() => (editor.visible = !editor.visible)}
				data-testid="ocr-boxes"
			>
				<IconMaterialSymbolsDocumentScannerOutlineRounded />
			</button>
		{/if}
	</div>
</div>

<style lang="scss">
	.viewer {
		position: relative;
		width: 100%;
		height: 100%;
		min-height: 0;
		overflow: hidden;
		background: hsl(var(--color-bg-secondary));
	}

	.osd {
		position: absolute;
		inset: 0;
	}

	.overlay {
		position: absolute;
		inset: 0;
		z-index: 5;
		overflow: hidden;
		pointer-events: none;
	}

	.draw {
		position: absolute;
		inset: 0;
		z-index: 6;
		cursor: crosshair;
		touch-action: none;
	}

	.drag {
		position: absolute;
		border: 2px dashed hsl(var(--color-text-primary, 210 4% 11%));
		background: hsl(0 0% 0% / 0.06);

		&[data-style='frame'] {
			border: 3px solid hsl(var(--color-text-primary, 210 4% 11%));
			background: none;
		}
		&[data-style='mark'] {
			border-color: hsl(217 78% 50%);
			background: hsl(217 78% 50% / 0.12);
		}
	}

	.tools {
		position: absolute;
		top: 0;
		right: 0;
		z-index: 10;
		display: flex;
		align-items: stretch;
		background: black;
		color: white;

		button {
			display: inline-flex;
			align-items: center;
			justify-content: center;
			padding: 0.3rem 0.4rem;
			border: none;
			background: transparent;
			color: inherit;
			font-size: 1.1rem;
			cursor: pointer;

			&:hover,
			&.active {
				background: rgba(255, 255, 255, 0.16);
			}
			&:focus-visible {
				outline: 2px solid white;
				outline-offset: -2px;
			}
		}

		.sep {
			width: 1px;
			margin: 4px 2px;
			background: rgba(255, 255, 255, 0.25);
		}
	}
</style>
