<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- "Connect folder", from the sidebar or the empty library: choose the folder in Windows' dialog or
     paste its path. The page behind it stays as it is until the folder is connected. -->
<script>
	import { post } from '$lib/api.js';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { library } from './store.svelte.js';

	/** @type {HTMLDialogElement} */
	let dialog;
	let path = $state('');
	let error = $state('');
	let busy = $state(false);
	let choosing = $state(false);

	$effect(() => {
		if (library.connecting && !dialog.open) {
			error = '';
			dialog.showModal();
		} else if (!library.connecting && dialog.open) dialog.close();
	});

	/** @param {string} p */
	async function connect(p) {
		error = '';
		if (!p.trim()) {
			error = /* @wc-include */ 'Please choose a folder or paste its path.';
			return;
		}
		busy = true;
		try {
			await library.connect(p);
			path = '';
			library.connecting = false;
		} catch (e) {
			error = /** @type {Error} */ (e).message;
		} finally {
			busy = false;
		}
	}

	/** Chooses the folder in Windows' dialog and connects it right away. */
	async function choose() {
		choosing = true;
		try {
			const r = await post('/api/folders/pick', { title: /* @wc-include */ 'Connect a folder with recordings' });
			if (r.path) await connect(r.path);
		} catch (e) {
			error = /** @type {Error} */ (e).message;
		} finally {
			choosing = false;
		}
	}
</script>

<dialog bind:this={dialog} aria-labelledby="h-verbinden" onclose={() => (library.connecting = false)}>
	<div class="head">
		<h2 id="h-verbinden">Connect folder</h2>
		<button type="button" class="x" title="Close" aria-label="Close" onclick={() => (library.connecting = false)}>
			<IconMaterialSymbolsCloseRounded aria-hidden="true" />
		</button>
	</div>
	<p class="about">
		All recordings in the folder and its subfolders then show up here, without being copied. New ones are added on
		their own. {#if library.folders.sidecar}Transcribe saves each transcript as a file next to its recording (“Interview.mp3.transcribe.json”):
			anyone who shares the folder with you, for example via Nextcloud, sees the same transcripts and corrections.{:else}Transcripts
			stay in Transcribe only; you can have them saved next to the recordings in the settings.{/if}
	</p>
	<div class="ways">
		{#if library.folders.pick}
			<Button type="primary" size="large" loading={choosing} onclick={choose}>
				{#snippet iconLeft()}<IconMaterialSymbolsFolderOpenOutlineRounded />{/snippet}
				Choose folder…
			</Button>
			<span class="or">or</span>
		{/if}
		<div class="path">
			<label class="sr" for="pfad">Folder path</label>
			<input
				id="pfad"
				class="feld"
				type="text"
				placeholder="Paste a path, e.g. C:\Nextcloud\Interviews"
				bind:value={path}
				onkeydown={(e) => e.key === 'Enter' && connect(path)}
			/>
			<Button type={library.folders.pick ? 'secondary' : 'primary'} size="large" loading={busy && !choosing} onclick={() => connect(path)}>Connect</Button>
		</div>
	</div>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
</dialog>

<style>
	dialog {
		width: min(44rem, calc(100vw - 2rem));
		margin: auto;
		padding: 1.5rem 1.75rem 1.75rem;
		border: 0;
		border-radius: 0.75rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow: 0 24px 64px -24px hsl(var(--color-neutral-100) / 0.5);
	}
	dialog[open] {
		display: grid;
		gap: 1.25rem;
	}
	dialog::backdrop {
		background: hsl(var(--color-neutral-100) / 0.3);
		backdrop-filter: blur(4px);
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	h2 {
		font-size: 1.25rem;
	}
	.x {
		display: grid;
		place-items: center;
		width: var(--hit);
		height: var(--hit);
		margin: -0.5rem -0.75rem -0.5rem 0;
		border-radius: 50%;
		color: hsl(var(--color-text-secondary));
		cursor: pointer;
	}
	.x:hover {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-primary));
	}
	.x :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	.about {
		max-width: 64ch;
		color: hsl(var(--color-text-secondary));
	}
	.ways {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1rem;
	}
	.or {
		color: hsl(var(--color-text-tertiary));
	}
	.path {
		flex: 1 1 20rem;
		display: flex;
		gap: 0.75rem;
	}
	.path .feld {
		flex: 1;
		min-width: 0;
		height: 3rem;
	}
	.error {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
</style>
