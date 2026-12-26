<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- What stands in front of a row: the kind of recording, or the image itself, small. -->
<script>
	/** @type {{ r: import('./store.svelte.js').Recording }} */
	let { r } = $props();
</script>

<span class="icon">
	{#if r.view}
		<img src={r.view} alt="" loading="lazy" decoding="async" />
	{:else if r.image}
		<IconMaterialSymbolsImageOutlineRounded aria-hidden="true" />
	{:else if r.live?.kind === 'diktat'}
		<IconMaterialSymbolsKeyboardOutlineRounded aria-hidden="true" />
	{:else if r.live && r.live.kind !== 'dauer'}
		<IconMaterialSymbolsCableRounded aria-hidden="true" />
	{:else if r.source === 'live'}
		<IconMaterialSymbolsMicOutlineRounded aria-hidden="true" />
	{:else if r.video}
		<IconMaterialSymbolsMovieOutlineRounded aria-hidden="true" />
	{:else}
		<IconMaterialSymbolsGraphicEqRounded aria-hidden="true" />
	{/if}
</span>

<style>
	.icon {
		display: grid;
		place-items: center;
		flex: none;
		width: 2.75rem;
		height: 2.75rem;
		border-radius: var(--r-control);
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
		overflow: hidden;
	}
	.icon :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
</style>
