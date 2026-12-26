<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ocrEditor/OcrEditor.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<script>
	// The OCR editor, shared by the tab „Text“ of the file window and the review of the OCR import
	// (docs/plan/transkription-ocr-plan.md W9): the image with zoom and the boxes of the blocks on one
	// side, the text on the other, with search and stepping through the uncertain blocks above it.
	// What the text means stays with the caller: it turns its lines or sections into blocks
	// (ocrEditorModel.js), takes the typed text through `oncommit` and adds its own tools, notes
	// and controls through the snippets (the tab: saving, undo, download; the import: fields).
	import OcrImageView from './OcrImageView.svelte';
	import OcrTextList from './OcrTextList.svelte';
	import { nextKey, searchBlocks, uncertainBlocks } from './ocrEditorModel.js';

	/**
	 * @typedef {import('./ocrEditorModel.js').OcrBlock} OcrBlock
	 * @typedef {[number, number, number, number]} Box
	 * @typedef {import('svelte').Snippet} Snippet
	 * @type {{
	 *   editor: import('./ocrEditorState.svelte.js').OcrEditorState,
	 *   source: { dzi?: string | Record<string, any>, url: string },
	 *   rotation?: number,
	 *   editable: boolean,
	 *   multiline?: boolean,
	 *   placeholder?: string,
	 *   hint?: string,
	 *   uncertainLabel?: string,
	 *   query?: string,
	 *   drawing?: boolean,
	 *   drawStyle?: 'mark' | 'frame' | 'dashed',
	 *   ondraw?: (box: Box, at: { x: number, y: number }) => void,
	 *   oncommit: (key: string, value: string) => void,
	 *   onmark?: (key: string, start: number, end: number, at: { x: number, y: number }) => void,
	 *   tools?: Snippet,
	 *   above?: Snippet,
	 *   empty?: Snippet,
	 *   after?: Snippet,
	 *   foot?: Snippet,
	 *   overlay?: import('svelte').Snippet<[(box: Box) => string]>,
	 *   before?: import('svelte').Snippet<[OcrBlock]>,
	 *   head?: import('svelte').Snippet<[OcrBlock]>
	 * }}
	 */
	let {
		editor,
		source,
		rotation = 0,
		editable,
		multiline = false,
		placeholder,
		hint,
		uncertainLabel = /* @wc-include */ 'To the next uncertain line',
		// what is searched for: the caller can open the editor at a hit (with editor.chooseInText)
		query = $bindable(''),
		drawing = false,
		drawStyle,
		ondraw,
		oncommit,
		onmark,
		tools,
		above,
		empty,
		after,
		foot,
		overlay,
		before,
		head
	} = $props();

	let blocks = $derived(editor.blocks);
	let hits = $derived(searchBlocks(blocks, query));
	let hitIndex = $derived(editor.selected ? hits.indexOf(editor.selected) : -1);
	let uncertain = $derived(uncertainBlocks(blocks));

	/** @param {1 | -1} step */
	function nextHit(step) {
		const key = nextKey(blocks, hits, editor.selected, step);
		if (key) editor.chooseInText(key);
	}

	function nextUncertain() {
		const key = nextKey(blocks, uncertain, editor.selected);
		if (key) editor.chooseInText(key);
	}
</script>

<div class="ocr-editor" data-testid="ocr-editor">
	<div class="image">
		<OcrImageView {editor} {source} {rotation} {drawing} {drawStyle} {ondraw} {overlay} />
	</div>

	<div class="text">
		{#if blocks.length}
			<div class="bar" role="toolbar" aria-label="Text">
				<label class="search">
					<IconMaterialSymbolsSearchRounded aria-hidden="true" />
					<input
						type="search"
						bind:value={query}
						placeholder="Search the text"
						aria-label="Search the text"
						onkeydown={(e) => {
							if (e.key === 'Enter') {
								e.preventDefault();
								nextHit(e.shiftKey ? -1 : 1);
							}
						}}
						data-testid="ocr-search"
					/>
					{#if query.trim()}
						<span class="count">{hits.length ? /* @wc-context: file_ocr_search_count */ /* @wc-include */ `${/* @wc-ignore */ hitIndex + 1 || '–'} of ${hits.length}` : /* @wc-context: file_ocr_search_none */ /* @wc-include */ 'no match'}</span>
						<button type="button" title={/* @wc-context: file_ocr_search_prev */ /* @wc-include */ 'Previous match'} aria-label={/* @wc-context: file_ocr_search_prev */ /* @wc-include */ 'Previous match'} disabled={!hits.length} onclick={() => nextHit(-1)}>
							<IconMaterialSymbolsKeyboardArrowUpRounded />
						</button>
						<button type="button" title="Next match" aria-label="Next match" disabled={!hits.length} onclick={() => nextHit(1)}>
							<IconMaterialSymbolsKeyboardArrowDownRounded />
						</button>
					{/if}
				</label>
				<div class="tools">
					<button
						type="button"
						class="labelled"
						title={uncertainLabel}
						disabled={!uncertain.length}
						onclick={nextUncertain}
						data-testid="ocr-next-uncertain"
					>
						<IconMaterialSymbolsSpellcheckRounded aria-hidden="true" />
						<span>{uncertain.length} uncertain</span>
					</button>
					{@render tools?.()}
				</div>
			</div>
		{/if}

		{@render above?.()}

		{#if blocks.length || after}
			<div class="scroll">
				{#if blocks.length}
					<OcrTextList {editor} {editable} {multiline} {query} {placeholder} {hint} {oncommit} {onmark} {before} {head} />
				{:else}
					{@render empty?.()}
				{/if}
				{@render after?.()}
			</div>
		{:else}
			{@render empty?.()}
		{/if}

		{@render foot?.()}
	</div>
</div>

<style lang="scss">
	.ocr-editor {
		flex: 1;
		min-height: 0;
		height: 100%;
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(24rem, 1fr);
	}

	.image {
		min-width: 0;
		min-height: 0;
		border-right: 1px solid hsl(var(--color-border-primary));
	}

	.text {
		min-width: 0;
		min-height: 0;
		display: flex;
		flex-direction: column;
	}

	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem 0.6rem;
		padding: 0.5rem 0.75rem;
		border-bottom: 1px solid hsl(var(--color-border-primary));
	}

	.search {
		flex: 1 1 14rem;
		display: flex;
		align-items: center;
		gap: 0.3rem;
		min-width: 10rem;
		padding: 0 0.4rem;
		border: 1px solid hsl(var(--color-border-primary));
		border-radius: 0.4rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-secondary));

		&:focus-within {
			outline: 2px solid hsl(var(--color-border-focus));
			outline-offset: 1px;
		}

		input {
			flex: 1;
			min-width: 0;
			height: 2rem;
			border: none;
			background: transparent;
			color: hsl(var(--color-text-primary));
			font-size: 0.85rem;
			outline: none;
		}

		.count {
			font-size: 0.75rem;
			white-space: nowrap;
			font-variant-numeric: tabular-nums;
		}

		button {
			display: inline-flex;
			padding: 0.1rem;
			border: none;
			border-radius: 0.25rem;
			background: transparent;
			color: inherit;
			cursor: pointer;

			&:hover:not(:disabled) {
				background: hsl(var(--color-bg-secondary));
			}
			&:disabled {
				opacity: 0.4;
			}
		}
	}

	/* The tools here and those of the caller (rendered into this box) look alike. */
	.tools {
		display: flex;
		align-items: center;
		gap: 0.1rem;

		:global(button) {
			display: inline-flex;
			align-items: center;
			justify-content: center;
			gap: 0.3rem;
			min-width: 2rem;
			height: 2rem;
			padding: 0 0.35rem;
			border: none;
			border-radius: 0.35rem;
			background: transparent;
			color: hsl(var(--color-text-secondary));
			font-size: 1.1rem;
			cursor: pointer;
		}
		:global(button.labelled span) {
			font-size: 0.8rem;
			white-space: nowrap;
		}
		:global(button:hover:not(:disabled)),
		:global(button.active) {
			background: hsl(var(--color-bg-secondary));
			color: hsl(var(--color-text-primary));
		}
		:global(button:disabled) {
			opacity: 0.4;
			cursor: not-allowed;
		}
		:global(button:focus-visible) {
			outline: 2px solid hsl(var(--color-border-focus));
			outline-offset: 1px;
		}
		:global(.sep) {
			width: 1px;
			height: 1.2rem;
			margin: 0 0.25rem;
			background: hsl(var(--color-border-primary));
		}
	}

	.scroll {
		flex: 1;
		min-height: 0;
		overflow: auto;
		padding: 0.75rem 0.75rem 1.5rem;
	}

	@media (max-width: 900px) {
		.ocr-editor {
			grid-template-columns: 1fr;
			grid-template-rows: minmax(14rem, 40%) 1fr;
		}
		.image {
			border-right: none;
			border-bottom: 1px solid hsl(var(--color-border-primary));
		}
	}
</style>
