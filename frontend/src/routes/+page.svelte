<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Die Startseite ist die Bibliothek, beim ersten Start die Frage, was geladen werden soll. -->
<script>
	import Bibliothek from '$lib/Bibliothek.svelte';
	import FirstStart from '$lib/library/FirstStart.svelte';
	import { packages } from '$lib/library/packages.svelte.js';
	import { library } from '$lib/library/store.svelte.js';
</script>

{#if packages.first}
	<FirstStart />
{:else if packages.known || library.recordings?.length}
	<Bibliothek />
{/if}
