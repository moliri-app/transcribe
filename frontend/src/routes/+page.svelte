<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The home page is the library; at the first start, the question what to download. -->
<script>
	import FirstStart from '$lib/library/FirstStart.svelte';
	import Library from '$lib/library/Library.svelte';
	import { packages } from '$lib/library/packages.svelte.js';
	import { library } from '$lib/library/store.svelte.js';
</script>

{#if packages.first}
	<FirstStart />
{:else if packages.known || library.recordings?.length}
	<Library />
{/if}
