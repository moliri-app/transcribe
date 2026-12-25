<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The remembered voices in the settings: whom, since when, delete one or all (/api/voices). -->
<script>
	import { onMount } from 'svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { getJSON, post } from '$lib/api.js';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import plural from '../locales/plural.js';

	/** @type {import('$lib/editor/stimmen.svelte.js').Voice[] | null} */
	let voices = $state.raw(null);
	let error = $state('');
	/** deleting all asks once more, in place */
	let asking = $state(false);

	const day = (/** @type {string} */ d) => new Date(d).toLocaleDateString(getLocale(), { day: 'numeric', month: 'long', year: 'numeric' });

	async function load() {
		try {
			voices = (await getJSON('/api/voices')).voices;
			error = '';
		} catch (e) {
			error = /* @wc-include */ `The remembered voices could not be read: ${/** @type {Error} */ (e).message}`;
		}
	}
	async function forget(/** @type {string} */ url) {
		try {
			await post(url);
			await load();
		} catch (e) {
			error = /* @wc-include */ `Not deleted: ${/** @type {Error} */ (e).message}`;
		}
		asking = false;
	}
	onMount(load);
</script>

<p class="hinweis">
	Name a speaker in a transcript and choose “Remember this voice”. New transcripts then suggest the name where the voice is
	recognized; you decide. Voice profiles stay on this computer and are never part of a transcript or an export.
</p>
{#if voices?.length}
	<ul aria-label="Remembered voices">
		{#each voices as v (v.id)}
			<li>
				<div class="wer">
					<span class="name">{v.name}</span>
					<span class="seit">since {day(v.added)} · {plural(v.recordings, ['# recording', '# recordings'])}</span>
				</div>
				<Button type="secondary" size="large" aria-label="Delete the voice of {v.name}" onclick={() => forget(`/api/voices/forget?id=${v.id}`)}>
					{#snippet iconLeft()}<IconMaterialSymbolsDeleteOutlineRounded />{/snippet}
					Delete
				</Button>
			</li>
		{/each}
	</ul>
{:else if voices}
	<p class="leer">No voice is remembered.</p>
{/if}
{#if error}<p class="warnung" role="alert">{error}</p>{/if}
{#if (voices && voices.length > 1) || (error && !voices)}
	<div class="alle">
		{#if asking}
			<p>Delete all remembered voices? This cannot be undone.</p>
			<Button type="secondary" size="large" onclick={() => forget('/api/voices/forget-all')}>Yes, delete all</Button>
			<Button type="secondary" size="large" onclick={() => (asking = false)}>Cancel</Button>
		{:else}
			<Button type="secondary" size="large" onclick={() => (asking = true)}>Delete all voices</Button>
		{/if}
	</div>
{/if}

<style>
	.hinweis,
	.leer,
	.seit {
		color: hsl(var(--color-text-secondary));
	}
	.hinweis {
		max-width: 68ch;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.4rem 1.25rem;
		padding: 0.75rem 0;
		border-top: 1px solid hsl(var(--color-border-primary));
	}
	.wer {
		display: grid;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.name {
		font-weight: 600;
	}
	.alle {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.75rem;
	}
	.warnung {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
</style>
