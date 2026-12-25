<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ui/Tabs.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<script>
	/**
	 * Lightweight tab strip. The body is a snippet that receives the active tab id,
	 * so the parent decides what each tab renders.
	 *
	 * Form nach DESIGN.md („Reiter"): Wörter in Label-Typo auf dem Grund der Fläche, der
	 * aktive Reiter ist eine Tintenfläche mit 6px Radius. Viele Reiter (/layouts) scrollen
	 * waagerecht statt übers Blatt zu laufen. Ohne `children` schaltet die Leiste nur
	 * etwas darunter um — dann gibt es keinen (leeren) Inhaltsbereich.
	 *
	 * Keyboard: one tab stop; left/right select and focus the neighbouring tab, Home/End the first
	 * and last (`tabs.js`). Each tab names the panel it shows in `aria-controls`: the built-in one
	 * with `children`, otherwise the caller's panels through `panelId`. The tab elements' ids are
	 * `<id>-tab-<tab id>`, so a caller's panel can point back at its tab with `aria-labelledby`.
	 *
	 * @typedef {{ id: string, label: string, disabled?: boolean }} Tab
	 */
	import { tabForKey } from './tabs.js';

	const uid = $props.id();

	/** @type {{ tabs?: Tab[], activeTab?: string, id?: string, panelId?: (tabId: string) => string, children?: import('svelte').Snippet<[string]>, onChange?: (id: string) => void }} */
	let {
		/** base for the tab and panel ids; unique per instance by default */
		id = uid,
		/** id of the caller's own panel for a tab, when the strip has no `children` */
		panelId = undefined,
		/** @type {Tab[]} */
		tabs = [],
		/** the currently active tab id (bindable) @type {string} */
		activeTab = $bindable(''),
		/** @type {import('svelte').Snippet<[string]> | undefined} */
		children,
		/** @type {((id: string) => void) | undefined} */
		onChange = undefined,
	} = $props();

	// Fall back to the first tab if the bound value doesn't match any tab.
	const current = $derived(tabs.some((t) => t.id === activeTab) ? activeTab : tabs[0]?.id ?? '');

	function select(/** @type {string} */ id) {
		const tab = tabs.find((t) => t.id === id);
		if (!tab || tab.disabled || id === activeTab) return;
		activeTab = id;
		onChange?.(id);
	}

	/** @type {HTMLDivElement | undefined} */
	let list = $state();

	const tabElementId = (/** @type {string} */ tabId) => `${id}-tab-${tabId}`;
	const ownPanelId = $derived(`${id}-panel`);

	/** @param {string} tabId */
	function controls(tabId) {
		if (children) return ownPanelId;
		return panelId?.(tabId);
	}

	function onKeydown(/** @type {KeyboardEvent} */ e) {
		if (e.altKey || e.ctrlKey || e.metaKey) return;
		const next = tabForKey(tabs, current, e.key);
		if (next == null) return;
		e.preventDefault();
		select(next);
		// The focus goes with the selection; before, it stayed on the tab that was left, so the
		// next Tab key jumped from there and arrows moved on from a tab no longer selected.
		/** @type {HTMLElement | null | undefined} */ (list?.querySelector(`#${CSS.escape(tabElementId(next))}`))?.focus();
	}
</script>

<div class="tabs">
	<div class="tablist" role="tablist" bind:this={list}>
		{#each tabs as tab (tab.id)}
			<button
				type="button"
				role="tab"
				id={tabElementId(tab.id)}
				class="tab"
				class:active={tab.id === current}
				aria-selected={tab.id === current}
				aria-controls={controls(tab.id)}
				tabindex={tab.id === current ? 0 : -1}
				disabled={tab.disabled}
				onclick={() => select(tab.id)}
				onkeydown={onKeydown}
			>
				{tab.label}
			</button>
		{/each}
	</div>
	{#if children}
		<div class="tabpanel" role="tabpanel" id={ownPanelId} aria-labelledby={tabElementId(current)}>
			{@render children(current)}
		</div>
	{/if}
</div>

<style>
	.tabs {
		display: flex;
		flex-direction: column;
		min-height: 0;
		height: 100%;
	}

	.tablist {
		display: flex;
		gap: 2px;
		flex: 0 0 auto;
		overflow-x: auto;
		scrollbar-width: thin;
	}

	.tab {
		appearance: none;
		flex: 0 0 auto;
		display: inline-flex;
		align-items: center;
		min-height: 32px;
		padding: 0.25rem 0.75rem;
		background: none;
		border: none;
		border-radius: 6px;
		font: inherit;
		font-size: 0.85rem;
		font-weight: 600;
		letter-spacing: 0.05em;
		white-space: nowrap;
		color: hsl(var(--color-text-primary));
		cursor: pointer;
	}

	.tab:hover:not(:disabled):not(.active) {
		background: hsl(var(--color-interactive-hover));
	}

	.tab.active {
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}

	.tab:disabled {
		color: hsl(var(--color-text-secondary));
		cursor: not-allowed;
	}

	.tab:focus-visible {
		outline: 2px solid hsl(var(--color-border-focus));
		/* Innen: die scrollende Leiste würde einen Ring außen abschneiden. */
		outline-offset: -2px;
	}

	/* The arrows move the focus onto the chosen, ink-filled tab: a paper line inside the ring
	   keeps it visible there. */
	.tab.active:focus-visible {
		box-shadow: inset 0 0 0 4px hsl(var(--color-neutral-0));
	}

	@media (pointer: coarse) {
		.tab { min-height: 44px; }
	}

	.tabpanel {
		flex: 1 1 auto;
		min-height: 0;
		padding-top: 0.5rem;
	}
</style>
