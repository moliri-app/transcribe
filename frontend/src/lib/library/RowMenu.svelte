<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The menu of a row, on "…" and with the right mouse button; open(x, y, items) shows it there,
     inside the window. Arrow keys move, Esc closes and gives the focus back. -->
<script module>
	/** rule: a hairline before it; danger: it removes something
	 * @typedef {{ label: string, icon: any, run: () => void, danger?: boolean, rule?: boolean }} Item */
</script>

<script>
	import { tick } from 'svelte';

	/** @type {{ label?: string, onclose?: () => void }} */
	let { label = '', onclose } = $props();
	/** @type {Item[] | null} */
	let items = $state.raw(null);
	let pos = $state({ x: 0, y: 0 });
	/** @type {HTMLElement | undefined} */
	let el = $state();
	/** where the focus goes back to @type {HTMLElement | null} */
	let from = null;

	/** above: the lower edge of the menu when there is no room below y
	 * @param {number} x @param {number} y @param {Item[]} list @param {number} [above] */
	export async function open(x, y, list, above = y) {
		if (!items) from = /** @type {HTMLElement | null} */ (document.activeElement);
		items = list;
		pos = { x, y };
		await tick();
		if (!el) return;
		const r = el.getBoundingClientRect();
		pos = {
			x: Math.max(8, Math.min(x, innerWidth - r.width - 8)),
			y: y + r.height > innerHeight - 8 ? Math.max(8, above - r.height) : y
		};
		el.querySelector('button')?.focus({ preventScroll: true });
	}

	/** @param {boolean} [back] whether the focus goes back to where it was */
	export function close(back = true) {
		if (!items) return;
		items = null;
		if (back) from?.focus?.({ preventScroll: true });
		onclose?.();
	}

	/** @param {KeyboardEvent} e */
	function key(e) {
		const all = [...(el?.querySelectorAll('button') ?? [])];
		const i = all.indexOf(/** @type {HTMLButtonElement} */ (document.activeElement));
		const next = /** @type {Record<string, number>} */ ({ ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: all.length - 1 })[e.key];
		if (next !== undefined) {
			e.preventDefault();
			all[(next + all.length) % all.length]?.focus();
		} else if (e.key === 'Escape' || e.key === 'Tab') {
			e.preventDefault();
			close();
		}
		e.stopPropagation();
	}
</script>

<svelte:window
	onpointerdown={(e) => items && !el?.contains(/** @type {Node} */ (e.target)) && close(false)}
	onblur={() => close(false)}
	onresize={() => close(false)}
	onscroll={() => close(false)}
/>

{#if items}
	<div
		class="menu"
		role="menu"
		tabindex="-1"
		aria-label={label || undefined}
		bind:this={el}
		style:left="{pos.x}px"
		style:top="{pos.y}px"
		onkeydown={key}
		oncontextmenu={(e) => e.preventDefault()}
	>
		{#each items as it (it.label)}
			{#if it.rule}<hr />{/if}
			<button
				type="button"
				role="menuitem"
				tabindex="-1"
				class:danger={it.danger}
				onclick={() => {
					close();
					it.run();
				}}><it.icon aria-hidden="true" />{it.label}</button
			>
		{/each}
	</div>
{/if}

<style>
	.menu {
		position: fixed;
		z-index: 60;
		min-width: 15rem;
		max-height: calc(100dvh - 1rem);
		overflow-y: auto;
		padding: 0.375rem;
		border-radius: 0.875rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 0 0 1px hsl(var(--color-neutral-100) / 0.08), 0 16px 40px -8px hsl(var(--color-neutral-100) / 0.35);
	}
	.menu:focus {
		outline: none;
	}
	button {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		width: 100%;
		min-height: var(--hit);
		padding: 0 1rem 0 0.75rem;
		border-radius: 0.5rem;
		font-size: 1rem;
		text-align: left;
		white-space: nowrap;
		cursor: pointer;
	}
	button:hover,
	button:focus-visible {
		background: hsl(var(--color-bg-secondary));
	}
	button.danger {
		color: hsl(var(--color-red-200));
	}
	button :global(svg) {
		flex: none;
		width: 1.375rem;
		height: 1.375rem;
	}
	hr {
		height: 1px;
		margin: 0.375rem 0.75rem;
		border: 0;
		background: hsl(var(--color-border-primary));
	}
</style>
