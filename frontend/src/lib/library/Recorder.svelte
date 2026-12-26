<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The two dialogs around a recording made by hand (recorder.svelte.js), on every page: the reminder
     to ask for consent before the system audio is recorded, and the name once it has ended. -->
<script>
	import { tick } from 'svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { recorder } from './recorder.svelte.js';
	import { hasFile } from './store.svelte.js';

	/** @type {HTMLDialogElement} */
	let reminder;
	let never = $state(false);
	$effect(() => {
		if (recorder.reminding && !reminder.open) {
			never = false;
			reminder.showModal();
		} else if (!recorder.reminding) reminder.close();
	});

	/** @type {HTMLDialogElement} */
	let namer;
	/** @type {HTMLInputElement | undefined} */
	let field = $state();
	let name = $state('');
	let saving = $state(false);
	let failed = $state('');
	$effect(() => {
		const r = recorder.naming;
		if (r && !namer.open) {
			name = r.title;
			failed = '';
			namer.showModal();
			// selected, so that typing replaces the suggestion; the field has it only after the update
			tick().then(() => {
				field?.focus();
				field?.select();
			});
		} else if (!r) namer.close();
	});

	async function save() {
		saving = true;
		failed = '';
		try {
			await recorder.name(name);
		} catch (e) {
			failed = /* @wc-include */ `That could not be saved: ${/** @type {Error} */ (e).message}`;
		} finally {
			saving = false;
		}
	}
</script>

<dialog bind:this={reminder} aria-labelledby="h-consent" onclose={() => (recorder.reminding = false)}>
	<form
		method="dialog"
		onsubmit={(e) => {
			e.preventDefault();
			recorder.agreed(!never);
		}}
	>
		<h2 id="h-consent">Does everyone agree to be recorded?</h2>
		<p>
			This recording takes in what the computer plays, so also the others in a call. Tell them before you start: in
			many countries, recording someone without their consent is an offence.
		</p>
		<label class="never"><input type="checkbox" bind:checked={never} />Don’t remind me again</label>
		<div class="foot">
			<Button type="secondary" size="large" onclick={() => reminder.close()}>Cancel</Button>
			<Button type="primary" size="large" nativeType="submit" autofocus>Start recording</Button>
		</div>
	</form>
</dialog>

<dialog bind:this={namer} aria-labelledby="h-naming" onclose={() => recorder.naming && recorder.later()}>
	<form
		method="dialog"
		onsubmit={(e) => {
			e.preventDefault();
			save();
		}}
	>
		<h2 id="h-naming">Name the recording</h2>
		<label class="feldname">
			Name
			<input class="feld" bind:this={field} bind:value={name} autocomplete="off" maxlength="200" />
		</label>
		{#if recorder.naming && hasFile(recorder.naming)}
			<p>The full transcription with speakers starts by itself.</p>
		{/if}
		{#if failed}<p class="failed" role="alert">{failed}</p>{/if}
		<div class="foot">
			<Button type="primary" size="large" nativeType="submit" loading={saving}>Save</Button>
		</div>
	</form>
</dialog>

<style>
	dialog {
		width: min(34rem, calc(100vw - 2rem));
		margin: auto;
		padding: 1.5rem 1.75rem;
		border: 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
	}
	dialog::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	form {
		display: grid;
		gap: 0.875rem;
	}
	h2 {
		font-size: 1.375rem;
		letter-spacing: -0.01em;
	}
	p {
		color: hsl(var(--color-text-secondary));
		text-wrap: pretty;
	}
	.failed {
		color: hsl(var(--color-text-error));
	}
	.never {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-height: var(--hit);
		cursor: pointer;
	}
	.feldname {
		display: grid;
		gap: 0.375rem;
	}
	.feld {
		width: 100%;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.75rem;
		margin-top: 0.5rem;
	}
</style>
