<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The one notice at the bottom, over every page (notice.svelte.js). It goes by itself after a
     while, but not under the mouse or the keyboard focus; an error stays until it is closed. -->
<script>
	import { notice } from './notice.svelte.js';

	const n = $derived(notice.current);
	let hovered = $state(false);
	let focused = $state(false);

	$effect(() => {
		if (!n || n.stay || hovered || focused) return;
		// longer with an action: one has to read it and get there
		const t = setTimeout(() => notice.hush(), n.actions.length ? 12000 : 8000);
		return () => clearTimeout(t);
	});
	// gone from under the mouse, it cannot say that the mouse has left
	$effect(() => {
		if (!n) hovered = focused = false;
	});
</script>

<!-- always there, so that screen readers read out what appears in it -->
<div class="place" aria-live="polite">
	{#if n}
		<div
			class="notice"
			class:error={n.error}
			role="group"
			aria-label="Notice"
			onmouseenter={() => (hovered = true)}
			onmouseleave={() => (hovered = false)}
			onfocusin={() => (focused = true)}
			onfocusout={() => (focused = false)}
		>
			{#if n.error}<IconMaterialSymbolsErrorOutlineRounded aria-hidden="true" />{/if}
			<span class="text">{n.text}</span>
			{#each n.actions as a (a.label)}
				{#if a.href}
					<a class="action" href={a.href} onclick={() => notice.hush()}>{a.label}</a>
				{:else}
					<button
						class="action"
						type="button"
						onclick={() => {
							notice.hush();
							a.run?.();
						}}>{a.label}</button
					>
				{/if}
			{/each}
			<button class="x" type="button" title="Close" aria-label="Close" onclick={() => notice.hush()}>
				<IconMaterialSymbolsCloseRounded aria-hidden="true" />
			</button>
		</div>
	{/if}
</div>

<style>
	/* centred over the page beside the sidebar; the frame says how high (routes/+layout.svelte) */
	.place {
		position: fixed;
		left: var(--frame-left);
		right: 0;
		bottom: var(--notice-bottom);
		z-index: 55;
		display: grid;
		justify-items: center;
		padding: 0 1rem;
		pointer-events: none;
	}
	.notice {
		pointer-events: auto;
		display: flex;
		align-items: center;
		gap: 0.25rem;
		max-width: min(44rem, 100%);
		min-height: 3.5rem;
		padding: 0.375rem 0.375rem 0.375rem 1.25rem;
		border-radius: 1rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow:
			0 0 0 1px hsl(var(--color-neutral-100) / 0.1),
			0 14px 30px -10px hsl(var(--color-neutral-100) / 0.3);
		animation: rise 0.2s cubic-bezier(0.16, 1, 0.3, 1);
	}
	@keyframes rise {
		from {
			opacity: 0;
			translate: 0 0.5rem;
		}
	}
	.error {
		color: hsl(var(--color-text-error));
	}
	.error > :global(svg) {
		flex: none;
		width: 1.375rem;
		height: 1.375rem;
	}
	.text {
		flex: 1;
		min-width: 0;
		padding: 0.25rem 0;
		margin-right: 0.5rem;
		line-height: 1.4;
		overflow-wrap: anywhere;
	}
	.action {
		flex: none;
		display: inline-flex;
		align-items: center;
		min-height: var(--hit);
		padding: 0 0.875rem;
		border-radius: 2rem;
		color: hsl(var(--color-text-primary));
		font-weight: 700;
		text-decoration: underline;
		text-decoration-color: hsl(var(--color-green-100));
		text-decoration-thickness: 2px;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}
	.action:hover,
	.x:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.x {
		flex: none;
		display: grid;
		place-items: center;
		width: var(--hit);
		height: var(--hit);
		border-radius: 50%;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
	}
	.x :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}
	@media (max-width: 560px) {
		.notice {
			flex-wrap: wrap;
		}
		.text {
			flex-basis: calc(100% - 4rem);
		}
	}
</style>
