<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ui/LoadingWrapper.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<!--
@component
Lays a spinner over its content while `loading` (a setting being saved, a list being fetched).
Meanwhile the content is `inert` (neither clickable nor reachable by keyboard) and the wrapper
`aria-busy`; a given `message` is shown and announced.

Had the keyboard focus been inside, it waits on the wrapper and goes back to the same control once
loading ends, so a switch toggled with the space bar keeps the focus.
-->
<script>
	import Spinner from './Spinner.svelte';
	import LiveRegion from './LiveRegion.svelte';

	/**
	 * @typedef {object} Props
	 * @property {boolean} [loading]
	 * @property {string} [message] shown under the spinner and announced while loading
	 * @property {number | string} [size] of the spinner; a number is pixels
	 * @property {import('svelte').Snippet} [children]
	 */

	/** @type {Props} */
	let { loading = false, message = '', size = 32, children } = $props();

	/** @type {HTMLDivElement | undefined} */
	let root = $state();
	/** @type {HTMLElement | undefined} */
	let content = $state();
	/** @type {HTMLElement | null} */
	let focusBefore = null;

	// Before the DOM update makes the content inert: an inert element loses the focus to the page.
	$effect.pre(() => {
		if (!loading || !content || !root) return;
		const active = /** @type {HTMLElement | null} */ (document.activeElement);
		if (active && content.contains(active)) {
			focusBefore = active;
			root.setAttribute('tabindex', '-1');
			root.focus({ preventScroll: true });
		}
	});

	$effect(() => {
		if (loading || !focusBefore) return;
		const back = focusBefore;
		focusBefore = null;
		const active = document.activeElement;
		root?.removeAttribute('tabindex');
		if ((active === root || active === document.body) && back.isConnected) back.focus({ preventScroll: true });
	});
</script>

<div bind:this={root} class={['loading-state', loading && 'is-loading']} aria-busy={loading}>
	{#if loading}
		<div class="loading-overlay" aria-hidden="true">
			<Spinner {size} />
			{#if message}
				<span class="loading-message">{message}</span>
			{/if}
		</div>
	{/if}
	<span class="content" bind:this={content} inert={loading}>
		{@render children?.()}
	</span>
	<LiveRegion message={loading ? message : ''} />
</div>

<style>
	.loading-state {
		position: relative;
	}

	.is-loading {
		cursor: wait;
	}

	.loading-overlay {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		z-index: 10;
		color: hsl(var(--color-text-primary));
	}

	.content {
		opacity: 1;
		transition: opacity 0.3s ease;
	}

	.is-loading .content {
		opacity: 0.5;
	}

	.loading-message {
		font-size: 1rem;
		color: hsl(var(--color-text-secondary));
		text-align: center;
		margin-top: 0.5rem;
	}
</style>
