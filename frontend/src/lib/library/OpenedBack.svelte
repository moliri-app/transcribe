<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The way back from an opened recording to where one was in the list, at the front of its head. -->
<script>
	import { library } from './store.svelte.js';
</script>

<a href={library.backUrl} title="Back to the library" aria-label="Back to the library">
	<IconMaterialSymbolsArrowBackRounded aria-hidden="true" />
</a>

<style>
	a {
		display: grid;
		place-items: center;
		width: var(--hit);
		height: var(--hit);
		border-radius: var(--r-control);
		color: hsl(var(--color-text-secondary));
	}
	a:hover {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	a :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
		margin: 0;
	}
</style>
