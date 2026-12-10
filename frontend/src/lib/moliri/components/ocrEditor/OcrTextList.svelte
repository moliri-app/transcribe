<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ocrEditor/OcrTextList.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<script>
	// The text of the OCR editor: the blocks in paragraphs, uncertain words underlined, hits of the
	// search marked, also while typing (a mirror of the text lies under each field). Who may edit
	// clicks into a block and types: Enter or ↓ at the end goes to the next block, ↑ at the start
	// to the one before, Shift+Enter to the one before as well, or, where blocks hold several
	// lines (`multiline`), breaks the line; Esc takes back what was typed. Leaving a block hands
	// its text to `oncommit`. A corrected block keeps a mark and can go back to what was read.
	// Marking a part of a block reports it to `onmark` (the import's field picker). The block being
	// worked on is the chosen block of the image and the other way round.
	import { tick } from 'svelte';
	import { blockGroups, shiftRanges, textParts } from './ocrEditorModel.js';

	/**
	 * @typedef {import('./ocrEditorModel.js').OcrBlock} OcrBlock
	 * @type {{
	 *   editor: import('./ocrEditorState.svelte.js').OcrEditorState,
	 *   editable: boolean,
	 *   multiline?: boolean,
	 *   query?: string,
	 *   placeholder?: string,
	 *   hint?: string,
	 *   oncommit: (key: string, value: string) => void,
	 *   onmark?: (key: string, start: number, end: number, at: { x: number, y: number }) => void,
	 *   before?: import('svelte').Snippet<[OcrBlock]>,
	 *   head?: import('svelte').Snippet<[OcrBlock]>
	 * }}
	 */
	let {
		editor,
		editable,
		multiline = false,
		query = '',
		placeholder = /* @wc-include */ '(line removed)',
		hint,
		oncommit,
		onmark,
		before,
		head
	} = $props();

	/** @type {{ key: string, value: string, base: string } | null} the block typed in */
	let draft = $state(null);
	/** Texts handed on that the caller has not shown yet (its save is on the way). @type {Record<string, string>} */
	let handed = $state({});
	/** @type {HTMLElement | undefined} */
	let listEl = $state();

	let blocks = $derived(editor.blocks);
	let groups = $derived(blockGroups(blocks));

	// New blocks from the caller: what was handed on is in them (or was refused).
	$effect(() => {
		blocks;
		handed = {};
	});

	// The block typed in is gone (another recognition, a split), or its text changed from outside
	// (the field picker corrected it): the field follows.
	$effect(() => {
		const d = draft;
		if (!d) return;
		const block = blocks.find((b) => b.key === d.key);
		if (!block) draft = null;
		else if (block.text !== d.base) draft = { key: d.key, value: block.text, base: block.text };
	});

	// A block chosen elsewhere (a box on the image, search, the next uncertain block) comes into view.
	$effect(() => {
		const key = editor.selected;
		if (!key || !listEl) return;
		tick().then(() => listEl?.querySelector(`[data-block="${CSS.escape(key)}"]`)?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }));
	});

	/** @param {OcrBlock} block */
	function shown(block) {
		if (draft?.key === block.key) return draft.value;
		return handed[block.key] ?? block.text;
	}

	/** @param {OcrBlock} block */
	function parts(block) {
		const text = shown(block);
		return textParts(text, block.edited ? [] : shiftRanges(block.text, text, block.uncertain), query);
	}

	/** @param {OcrBlock} block */
	function isHit(block) {
		const q = query.trim().toLocaleLowerCase();
		return !!q && shown(block).toLocaleLowerCase().includes(q);
	}

	/** @param {string} key */
	function field(key) {
		return /** @type {HTMLTextAreaElement | null} */ (listEl?.querySelector(`textarea[data-block="${CSS.escape(key)}"]`) ?? null);
	}

	/** Hands the typed text on, if it changed. @param {OcrBlock} block @param {string} value */
	function commit(block, value) {
		draft = null;
		if (value === block.text) return;
		handed = { ...handed, [block.key]: value };
		oncommit(block.key, value);
	}

	/** @param {OcrBlock} block @param {1 | -1} step */
	async function move(block, step) {
		const i = blocks.findIndex((b) => b.key === block.key);
		const next = blocks[i + step];
		await tick();
		const el = next ? field(next.key) : null;
		if (el) {
			el.focus();
			el.setSelectionRange(el.value.length, el.value.length);
		} else {
			field(block.key)?.blur();
		}
	}

	/** @param {FocusEvent} e @param {OcrBlock} block */
	function onFocus(e, block) {
		const value = /** @type {HTMLTextAreaElement} */ (e.currentTarget).value;
		draft = { key: block.key, value, base: block.text };
		if (editor.selected !== block.key) editor.chooseInText(block.key);
	}

	/** @param {Event} e @param {OcrBlock} block */
	function onInput(e, block) {
		const value = /** @type {HTMLTextAreaElement} */ (e.currentTarget).value;
		draft = { key: block.key, value, base: draft?.key === block.key ? draft.base : block.text };
	}

	/** @param {FocusEvent} e @param {OcrBlock} block */
	function onBlur(e, block) {
		if (draft?.key === block.key) commit(block, /** @type {HTMLTextAreaElement} */ (e.currentTarget).value);
	}

	/** @param {KeyboardEvent} e @param {OcrBlock} block */
	function onKey(e, block) {
		const el = /** @type {HTMLTextAreaElement} */ (e.currentTarget);
		const atStart = el.selectionStart === 0 && el.selectionEnd === 0;
		const atEnd = el.selectionStart === el.value.length;
		if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			draft = null;
			el.value = handed[block.key] ?? block.text;
			el.blur();
		} else if (e.key === 'Enter' && !(e.shiftKey && multiline)) {
			e.preventDefault();
			commit(block, el.value);
			void move(block, e.shiftKey ? -1 : 1);
		} else if (e.key === 'ArrowDown' && atEnd && !e.shiftKey) {
			e.preventDefault();
			commit(block, el.value);
			void move(block, 1);
		} else if (e.key === 'ArrowUp' && atStart && !e.shiftKey) {
			e.preventDefault();
			commit(block, el.value);
			void move(block, -1);
		}
	}

	/** A part marked with the mouse or the keyboard. @param {Event} e @param {OcrBlock} block */
	function mark(e, block) {
		if (!onmark) return;
		const el = /** @type {HTMLTextAreaElement} */ (e.currentTarget);
		const start = el.selectionStart;
		const end = el.selectionEnd;
		if (end - start < 1 || !el.value.slice(start, end).trim()) return;
		// The caller works on the block's text: what was typed goes there first.
		if (el.value !== block.text) {
			oncommit(block.key, el.value);
			draft = { key: block.key, value: el.value, base: el.value };
		}
		let at;
		if (e instanceof MouseEvent) {
			at = { x: e.clientX, y: e.clientY + 14 };
		} else {
			const r = el.getBoundingClientRect();
			at = { x: r.left + 16, y: r.bottom + 4 };
		}
		onmark(block.key, start, end, at);
	}

	/** @param {OcrBlock} block */
	function choose(block) {
		editor.chooseInText(block.key);
	}
</script>

<div class="lines" bind:this={listEl} data-testid="ocr-text">
	{#each groups as group, p (p)}
		<div class="para">
			{#each group as block (block.key)}
				{@render before?.(block)}
				<!-- svelte-ignore a11y_no_static_element_interactions -->
				<div
					class="row"
					class:section={!!block.color}
					class:none={block.dashed}
					class:excluded={block.excluded}
					class:selected={editor.selected === block.key}
					class:hovered={editor.hovered === block.key}
					class:edited={block.edited}
					class:hit={isHit(block)}
					style={block.color ? `--c:${block.excluded ? 'hsl(0 0% 60%)' : block.color}` : undefined}
					data-block={block.key}
					onpointerenter={() => (editor.hovered = block.key)}
					onpointerleave={() => {
						if (editor.hovered === block.key) editor.hovered = null;
					}}
				>
					{@render head?.(block)}
					<div class="body">
						{#if block.label}<span class="label">{block.label}:</span>{/if}
						<div class="cell" class:readonly={!editable}>
							{#if editable}
								<div class="mirror" aria-hidden="true">{#each parts(block) as part, i (i)}<span class:uncertain={part.uncertain} class:mark={part.hit}>{part.text}</span>{/each}{'​'}</div>
								<textarea
									class="field"
									rows="1"
									spellcheck="false"
									data-block={block.key}
									value={shown(block)}
									{placeholder}
									title={hint}
									aria-label="Line “{block.original ?? block.text}”"
									onfocus={(e) => onFocus(e, block)}
									oninput={(e) => onInput(e, block)}
									onblur={(e) => onBlur(e, block)}
									onkeydown={(e) => onKey(e, block)}
									onmouseup={(e) => mark(e, block)}
									onkeyup={(e) => {
										if (e.shiftKey) mark(e, block);
									}}
								></textarea>
							{:else}
								<button
									type="button"
									class="mirror shown"
									class:removed={!block.text}
									title={block.edited && block.original != null ? /* @wc-include */ `Recognised: “${block.original}”` : undefined}
									onclick={() => choose(block)}
								>
									{#if !block.text}{placeholder}{:else}{#each parts(block) as part, i (i)}<span class:uncertain={part.uncertain} class:mark={part.hit}>{part.text}</span>{/each}{/if}
								</button>
							{/if}
						</div>
						{#if block.edited && editable && block.original != null}
							<button
								type="button"
								class="revert"
								title="Back to “{block.original}”"
								aria-label="Back to “{block.original}”"
								onmousedown={(e) => e.preventDefault()}
								onclick={() => oncommit(block.key, /** @type {string} */ (block.original))}
							>
								<IconMaterialSymbolsUndoRounded />
							</button>
						{/if}
					</div>
				</div>
			{/each}
		</div>
	{/each}
</div>

<style lang="scss">
	.lines {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
		font-size: 0.95rem;
		line-height: 1.45;
	}

	.para {
		display: flex;
		flex-direction: column;
	}

	.row {
		position: relative;
		border-radius: 0.3rem;

		/* a corrected block: a small dot in the gutter */
		&.edited::before {
			content: '';
			position: absolute;
			left: -0.5rem;
			top: 0.75rem;
			width: 0.3rem;
			height: 0.3rem;
			border-radius: 50%;
			background: hsl(var(--color-text-secondary));
		}
		&.selected {
			background: hsla(38, 95%, 55%, 0.2);
		}
		&.hit:not(.selected) {
			background: hsla(48, 100%, 60%, 0.12);
		}

		.revert {
			visibility: hidden;
		}
		&:hover .revert,
		&.selected .revert {
			visibility: visible;
		}
	}

	/* A section of the import: marked in the colour of its field. */
	.row.section {
		padding: 0.3rem 0.5rem 0.35rem 0.75rem;
		border-left: 4px solid var(--c);
		border-radius: 0 4px 4px 0;
		background: color-mix(in srgb, var(--c) 6%, hsl(var(--color-bg-primary, 0 0% 100%)));

		&.none {
			border-left-style: dashed;
		}
		&.excluded {
			border-left-style: dotted;
			background: transparent;

			.field,
			.mirror.shown {
				color: hsl(var(--color-text-secondary));
				text-decoration: line-through;
			}
		}
		&.hovered {
			background: color-mix(in srgb, var(--c) 14%, hsl(var(--color-bg-primary, 0 0% 100%)));
		}
		&.selected {
			outline: 2px solid hsl(var(--color-text-primary, 210 4% 11%));
			outline-offset: 1px;
		}
		&.hit:not(.selected) {
			background: color-mix(in srgb, hsl(48 100% 60%) 18%, hsl(var(--color-bg-primary, 0 0% 100%)));
		}
		.cell {
			font-size: 0.92rem;
		}
	}

	.lines:has(.section) {
		gap: 0.4rem;
	}

	.body {
		display: flex;
		align-items: baseline;
		gap: 0.3rem;
	}

	.label {
		flex: none;
		max-width: 40%;
		font-size: 0.82rem;
		color: hsl(var(--color-text-secondary));
	}

	/* The field over its mirror: both in one grid cell, the mirror gives the height. */
	.cell {
		flex: 1;
		min-width: 0;
		display: grid;
	}

	.mirror,
	.field {
		grid-area: 1 / 1;
		box-sizing: border-box;
		width: 100%;
		margin: 0;
		padding: 0.15rem 0.5rem;
		border: 1px solid transparent;
		border-radius: 0.3rem;
		font: inherit;
		letter-spacing: inherit;
		text-align: left;
		white-space: pre-wrap;
		overflow-wrap: break-word;
		word-break: normal;
	}

	.mirror {
		color: transparent;
		pointer-events: none;
		user-select: none;

		.uncertain {
			text-decoration: underline dotted hsl(var(--color-red-200));
			text-decoration-thickness: 2px;
			text-underline-offset: 0.22em;
		}

		.mark {
			background: hsla(48, 100%, 55%, 0.55);
			border-radius: 0.15rem;
		}
	}

	.field {
		height: 100%;
		resize: none;
		overflow: hidden;
		background: transparent;
		color: inherit;
		cursor: text;
		outline: none;

		&::placeholder {
			color: hsl(var(--color-text-secondary));
			font-style: italic;
		}
		&:hover {
			border-color: hsl(var(--color-border-secondary, var(--color-border-primary)));
		}
		&:focus {
			border-color: hsl(38, 95%, 45%);
		}
		&::selection {
			background: hsl(var(--color-text-primary, 210 4% 11%) / 0.22);
		}
	}

	/* Read only: the mirror is the text. */
	.mirror.shown {
		color: inherit;
		pointer-events: auto;
		user-select: text;
		background: transparent;
		cursor: pointer;

		&:hover {
			background: hsl(var(--color-bg-secondary));
		}
		&.removed {
			color: hsl(var(--color-text-secondary));
			font-style: italic;
		}
		&:focus-visible {
			outline: 2px solid hsl(var(--color-border-focus));
			outline-offset: -2px;
		}
	}

	.revert {
		flex: none;
		align-self: flex-start;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 1.6rem;
		height: 1.6rem;
		margin-top: 0.1rem;
		border: none;
		border-radius: 0.3rem;
		background: transparent;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;

		&:hover {
			background: hsl(var(--color-bg-secondary));
			color: hsl(var(--color-text-primary));
		}
	}
</style>
