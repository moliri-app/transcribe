<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Mirrored from Moliri (src/lib/components/ui/LiveRegion.svelte) by frontend/scripts/sync-moliri.mjs.
     Do not change it here: change it in Moliri, then pnpm sync:moliri. -->
<!--
@component
Tells screen readers what just happened, without moving the focus: a result, a count, a state
that changed. Polite by default (read when the reader is idle); `assertive` only for errors that
stop the person. Invisible unless `visible`.

Keep the component in the page and change its `message` (or the children): a live region that
comes into the page together with its text is often not read at all.
-->
<script>
	/**
	 * @typedef {object} Props
	 * @property {string} [message] the text to announce; ignored when children are given
	 * @property {'polite' | 'assertive'} [politeness]
	 * @property {boolean} [visible] show the text on screen as well
	 * @property {boolean} [atomic] read the whole region on a change, not only the changed part
	 * @property {string} [class]
	 * @property {import('svelte').Snippet} [children]
	 */

	/** @type {Props & Record<string, any>} */
	let {
		message = '',
		politeness = 'polite',
		visible = false,
		atomic = true,
		class: className = '',
		children,
		...rest
	} = $props();
</script>

<div
	{...rest}
	class={[!visible && 'sr-only', className]}
	role={politeness === 'assertive' ? 'alert' : 'status'}
	aria-live={politeness}
	aria-atomic={atomic}
>
	{#if children}{@render children()}{:else}{message}{/if}
</div>
