<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ui/Spinner.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<!--
@component
A ring that turns while something loads. Plain CSS, so it stands still for people who asked their
system for reduced motion (app.scss stops animations then); the animated loading icons it replaces
(`IconEosIconsLoading`, SMIL) kept turning. Takes the text colour.

Decorative by default: say what loads in text next to it. Without such text, give it a `label`.
-->
<script>
	/**
	 * @typedef {object} Props
	 * @property {number | string} [size] a number is pixels; any CSS length (default: like an icon)
	 * @property {string} [label] its name for screen readers when no text next to it says what loads
	 * @property {string} [class]
	 */

	/** @type {Props} */
	let { size = '1.2em', label = '', class: className = '' } = $props();

	const length = $derived(typeof size === 'number' ? `${size}px` : size);
</script>

{#if label}
	<span class={['spinner', className]} style:--spinner-size={length} role="img" aria-label={label}></span>
{:else}
	<span class={['spinner', className]} style:--spinner-size={length} aria-hidden="true"></span>
{/if}

<style>
	.spinner {
		display: inline-block;
		flex: none;
		box-sizing: border-box;
		width: var(--spinner-size);
		height: var(--spinner-size);
		margin: 0 0.25em;
		vertical-align: -0.2em;
		border: max(2px, calc(var(--spinner-size) / 9)) solid color-mix(in srgb, currentColor 22%, transparent);
		border-top-color: currentColor;
		border-radius: 50%;
		animation: spinner-turn 0.8s linear infinite;
	}

	@keyframes spinner-turn {
		to {
			transform: rotate(360deg);
		}
	}
</style>
