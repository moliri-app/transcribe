<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<script>
	import '@fontsource-variable/atkinson-hyperlegible-next';
	import '@fontsource-variable/atkinson-hyperlegible-next/wght-italic.css';
	import '@fontsource-variable/atkinson-hyperlegible-mono';
	import '../app.scss';
	import { onMount, tick } from 'svelte';
	import { afterNavigate, beforeNavigate } from '$app/navigation';
	import Einrichtung from '$lib/Einrichtung.svelte';
	import Zugriff from '$lib/Zugriff.svelte';
	import Options from '$lib/library/Options.svelte';
	import ConnectFolder from '$lib/library/ConnectFolder.svelte';
	import Notice from '$lib/library/Notice.svelte';
	import Recorder from '$lib/library/Recorder.svelte';
	import SearchDialog from '$lib/library/SearchDialog.svelte';
	import Sidebar from '$lib/library/Sidebar.svelte';
	import { frame } from '$lib/library/frame.svelte.js';
	import { packages } from '$lib/library/packages.svelte.js';
	import { library, withoutPlace } from '$lib/library/store.svelte.js';
	import { beobachteUpdate } from '$lib/update.svelte.js';
	import { getLocale } from '$lib/moliri/i18n/locale.js';

	let { children } = $props();

	/** @type {HTMLElement} */
	let content;

	// Back from an opened recording, the list stands where it was left, with the focus on the recording:
	// also after the arrow in its head or the sidebar, where the browser itself would begin at the top.
	const OPENED = ['/editor', '/recording', '/image', '/live'];
	/** @type {{ url: string, y: number } | null} */
	let left = null;
	/** the address of the recording opened last */
	let opened = '';
	beforeNavigate(({ from, to }) => {
		if (from?.route.id === '/' && to?.route.id !== '/') left = { url: from.url.pathname + from.url.search, y: scrollY };
	});
	afterNavigate(async ({ from, to }) => {
		// the first page that is opened comes from nowhere
		if (from?.url && from.url.href === to?.url?.href) library.again++;
		if (OPENED.includes(to?.route.id ?? '')) opened = withoutPlace(`${to?.url.pathname}${to?.url.search}`);
		if (to?.route.id !== '/' || !OPENED.includes(from?.route.id ?? '') || left?.url !== to.url.pathname + to.url.search) return;
		await tick();
		scrollTo(0, left.y);
		// a list that draws only the rows in sight has them now
		await tick();
		await new Promise(requestAnimationFrame);
		/** @type {HTMLElement | null} */ (content.querySelector(`a[href="${CSS.escape(opened)}"]`))?.focus({ preventScroll: true });
	});

	onMount(() => library.start());
	onMount(() => packages.start());
	onMount(beobachteUpdate);

	// A heartbeat to the EXE as the old pages send it (web/setup.js): without it, the EXE ends once
	// the window is closed (server.WindowGone). It also says whether the window is in sight: if not,
	// the EXE announces a request with a notification (server.WindowInSight). And it names the
	// interface language, in which the EXE shows its tray menu, its notifications and the dictation
	// window (cmd/transcribe/texts.go).
	onMount(() => {
		const ping = () =>
			fetch(`/api/ping?lang=${getLocale()}${document.visibilityState === 'hidden' ? '&hidden' : ''}`, {
				method: 'POST',
				keepalive: true
			}).catch(() => {});
		ping();
		const t = setInterval(ping, 5000);
		const bye = () => navigator.sendBeacon('/api/bye');
		addEventListener('pagehide', bye);
		document.addEventListener('visibilitychange', ping);
		return () => {
			clearInterval(t);
			removeEventListener('pagehide', bye);
			document.removeEventListener('visibilitychange', ping);
		};
	});
</script>

<!-- the first stop of the Tab key: past the sidebar, however many folders and tags it lists -->
<button class="skip" type="button" onclick={() => content.focus()}>Skip to the page</button>
<div class="app" class:drawer={frame.drawer}>
	<Sidebar />
	<div class="content" bind:this={content} tabindex="-1" inert={frame.open}>
		{@render children()}
	</div>
	<ConnectFolder />
	<Options />
	<Recorder />
	<SearchDialog />
	<Einrichtung />
	<Zugriff />
	<Notice />
</div>

<style>
	/* The frame hands its measures on: --frame-left is what stands to the left of the page (the
	   sidebar), --frame-top what stands above it (the bar of a narrow window), --float-bottom how high
	   what floats over the page stands and --notice-bottom how high the notice does: above the
	   selection bar of the library, if that is there. A page that fills the window is calc(100dvh - var(--frame-top)) high, and one
	   with a bar of its own at the bottom carries data-bottom-bar, so the notice floats above that. */
	.app {
		--frame-left: 15.5rem;
		--frame-top: 0px;
		--float-bottom: 1.25rem;
		--notice-bottom: var(--float-bottom);
		display: grid;
		grid-template-columns: var(--frame-left) minmax(0, 1fr);
	}
	.app.drawer {
		--frame-left: 0px;
		--frame-top: 3.5rem;
		display: block;
	}
	.app:has(:global([data-bottom-bar])) {
		--float-bottom: 5.75rem;
	}
	.app:has(:global([data-selection-bar])) {
		--notice-bottom: calc(var(--float-bottom) + 4.25rem);
	}
	.content {
		min-width: 0;
	}
	.content:focus-visible {
		outline: none;
	}
	.skip {
		position: fixed;
		left: 0.75rem;
		top: 0.5rem;
		z-index: 70;
		min-height: var(--hit);
		padding: 0 1.25rem;
		border-radius: var(--r-control);
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
		font-weight: 600;
		cursor: pointer;
	}
	.skip:not(:focus-visible) {
		opacity: 0;
		pointer-events: none;
		translate: 0 -200%;
	}
</style>
