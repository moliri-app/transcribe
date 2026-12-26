<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Settings: which language model writes the summaries. The one on this computer, or a server of
     one's own with the OpenAI-compatible interface (address, model, key) and "Try it", so that a wrong
     address shows here and not at the first recording. -->
<script>
	import { onMount } from 'svelte';
	import { getJSON, post } from '$lib/api.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Toggle from '$lib/moliri/components/ui/Toggle.svelte';

	/** @typedef {{ summaryServer: boolean, summaryUrl: string, summaryApi: { url: string, model: string, keySet: boolean, keyHint?: string } }} Prefs */

	/** @type {Prefs | null} */
	let p = $state.raw(null);
	let key = $state('');
	let saving = $state(false);
	let trying = $state(false);
	let said = $state('');
	let wrong = $state('');

	onMount(async () => {
		try {
			p = await getJSON('/api/prefs');
		} catch {
			wrong = /* @wc-include */ 'The settings could not be loaded.';
		}
	});

	/** @param {object} patch */
	async function set(patch) {
		said = wrong = '';
		try {
			p = await post('/api/prefs', patch);
			return true;
		} catch (e) {
			wrong = /* @wc-include */ `Not saved: ${/** @type {Error} */ (e).message}`;
			return false;
		}
	}
	const api = (/** @type {Record<string, string>} */ patch) => set({ summaryApi: patch });

	function toggle() {
		if (!p) return;
		const on = !p.summaryServer;
		// the suggested address is only grey text until something is saved
		set(on && !p.summaryApi.url ? { summaryServer: on, summaryApi: { url: p.summaryUrl } } : { summaryServer: on });
	}

	/** @param {string} value empty: take the key away */
	async function saveKey(value) {
		saving = true;
		if (await api({ key: value })) {
			key = '';
			said = value ? /* @wc-include */ 'Key saved.' : /* @wc-include */ 'Key removed.';
		}
		saving = false;
	}

	async function attempt() {
		said = wrong = '';
		trying = true;
		try {
			await post('/api/summary/try');
			said = /* @wc-include */ 'It works: the server answered as expected.';
		} catch (e) {
			wrong = /** @type {Error} */ (e).message;
		}
		trying = false;
	}
</script>

{#if p}
	{@const a = p.summaryApi}
	<div class="switch">
		<Toggle
			checked={p.summaryServer}
			title="Use a server of my own"
			description={p.summaryServer
				? /* @wc-include */ 'The text of a recording goes to this server when you summarise it.'
				: /* @wc-include */ 'Off: the language model on this computer writes them, and nothing leaves it.'}
			onclick={toggle}
		/>
	</div>
	{#if p.summaryServer}
		<div class="fields">
			<label class="address">
				Address
				<input class="feld" spellcheck="false" placeholder={p.summaryUrl} value={a.url} onchange={(e) => api({ url: e.currentTarget.value })} />
			</label>
			<label>
				Model
				<input class="feld" spellcheck="false" placeholder="gemma4" value={a.model} onchange={(e) => api({ model: e.currentTarget.value })} />
			</label>
		</div>
		<p class="note">
			Any server with the OpenAI-compatible interface works, such as Ollama, LM Studio or llama.cpp. With Ollama, give the model a
			context of 16,000 tokens or more; with less, long recordings take longer and the summary gets coarser.
		</p>
		<form
			class="key"
			onsubmit={(e) => {
				e.preventDefault();
				if (key.trim()) saveKey(key.trim());
			}}
		>
			<label>
				API key (if the server requires one)
				<input
					class="feld"
					type="password"
					autocomplete="off"
					spellcheck="false"
					placeholder={a.keySet ? (a.keyHint ? /* @wc-include */ `stored (ends in ${a.keyHint})` : /* @wc-include */ 'stored') : /* @wc-include */ 'Key'}
					bind:value={key}
				/>
			</label>
			<Button type="secondary" size="large" nativeType="submit" disabled={!key.trim()} loading={saving}>{a.keySet ? /* @wc-include */ 'Replace' : /* @wc-include */ 'Save'}</Button>
			{#if a.keySet}<Button type="secondary" size="large" onclick={() => saveKey('')}>Remove</Button>{/if}
		</form>
		<div><Button type="secondary" size="large" loading={trying} onclick={attempt}>Try it</Button></div>
	{/if}
{/if}
{#if said}<p class="good" role="status">{said}</p>{/if}
{#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}

<style>
	.switch {
		max-width: 36rem;
	}
	.fields,
	.key {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: 0.75rem 1.25rem;
		max-width: 44rem;
	}
	label {
		display: grid;
		gap: 0.375rem;
		flex: 1 1 14rem;
		font-weight: 600;
	}
	.address {
		flex: 2 1 18rem;
	}
	.key {
		gap: 0.75rem;
	}
	input {
		width: 100%;
	}
	.note {
		max-width: 44rem;
		color: hsl(var(--color-text-secondary));
	}
	.good {
		font-weight: 600;
		color: hsl(var(--color-text-success));
	}
	.wrong {
		font-weight: 600;
		color: hsl(var(--color-text-error));
	}
</style>
