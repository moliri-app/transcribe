<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- What the app downloads, one row for each package (settings): what it is for, its state and size,
     "Download", "Cancel" or "Remove". Its parts with their paths, and what the page adds (extra: the
     choice of a model), are only under "Details". -->
<script>
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Modal from '$lib/moliri/components/ui/Modal.svelte';
	import { groesse } from '$lib/api.js';
	import { komponente, meldung, paketName } from '$lib/meldungen.js';
	import { getLocale } from '$lib/moliri/i18n/locale.js';
	import PackageTerms from './PackageTerms.svelte';
	import { packages, underWay } from './packages.svelte.js';

	/** @typedef {import('./packages.svelte.js').Package} Package */
	/** A component as GET /api/settings lists it (internal/setup.Info).
	 * @typedef {{ name: string, label: string, path: string, installed: boolean, size: number, state: string, onDemand: boolean,
	 *   device?: string, package: string, weight?: number }} Part */

	/** ids: which packages; parts: the components of all; extra: more for "Details", called with the id;
	 * flat: the list stands under "Details" itself, so its parts need none
	 * @type {{ ids: string[], parts?: Part[], label: string, extra?: import('svelte').Snippet<[string]>, flat?: boolean }} */
	let { ids, parts = [], label, extra, flat = false } = $props();

	const list = $derived(ids.map((id) => packages.get(id)).filter((p) => !!p));

	const ICON = {
		speech: IconMaterialSymbolsGraphicEqRounded,
		images: IconMaterialSymbolsDocumentScannerOutlineRounded,
		summaries: IconMaterialSymbolsForumOutlineRounded,
		gpu: IconMaterialSymbolsMemoryOutlineRounded,
		embed: IconMaterialSymbolsSearchRounded,
		ocria: IconMaterialSymbolsDocumentScannerOutlineRounded
	};

	/** @param {string} id */
	function what(id) {
		switch (id) {
			case 'speech':
				return /* @wc-include */ 'Turns recordings into text and tells speakers apart. Live, dictation and apps such as Moliri use it too.';
			case 'images':
				return /* @wc-include */ 'Reads the text in photos and scans, such as index cards, letters and Fraktur print.';
			case 'summaries':
				return /* @wc-include */ 'Writes summaries of recordings, and answers searches in plain words in Moliri, such as “photos from before 1950”.';
			case 'gpu':
				return /* @wc-include */ 'What recognition needs to run on your NVIDIA card.';
			case 'embed':
				return /* @wc-include */ 'Finds objects in Moliri by what is meant, not only by the exact word.';
			case 'ocria':
				return /* @wc-include */ 'An extra from LlamaIndex. Reads typewriting and Fraktur print very well, handwriting poorly, and not Greek or Japanese. Transcribe never picks it by itself: you choose it for an image or in the settings under “Text in images”. Other apps cannot use it.';
		}
		return '';
	}

	/** what stops working without it @param {string} id */
	function without(id) {
		switch (id) {
			case 'speech':
				return /* @wc-include */ 'Recordings can then no longer be transcribed, and live transcription and dictation stop working, also for apps such as Moliri.';
			case 'images':
				return /* @wc-include */ 'Text in images can then no longer be read, also for apps such as Moliri, unless you have chosen Windows or an AI service to read it.';
			case 'summaries':
				return /* @wc-include */ 'Summaries can then no longer be written on this computer, and Moliri can no longer search in plain words.';
			case 'gpu':
				return /* @wc-include */ 'Recognition then runs on the processor, which takes longer.';
			case 'embed':
				return /* @wc-include */ 'Moliri can then no longer search by meaning.';
			case 'ocria':
				return /* @wc-include */ 'Transcribe then reads images with its other text recognition again. Nothing else changes.';
		}
		return '';
	}

	/** what the server refused, per package */
	let refused = $state(/** @type {Record<string, string>} */ ({}));
	let busy = $state('');
	/** @type {Package | null} */
	let removing = $state(null);
	/** the package whose license is being asked about
	 * @type {Package | null} */
	let asking = $state(null);
	const day = (/** @type {string} */ d) => new Date(d).toLocaleDateString(getLocale(), { dateStyle: 'long', timeZone: /^\d{4}-\d\d-\d\d$/.test(d) ? 'UTC' : undefined });

	/** @param {Package} p */
	function download(p) {
		// a download that was cut short goes on without asking again
		if (p.terms && (!p.terms.agreed || p.state === 'absent')) asking = p;
		else act(p.id, packages.download);
	}

	/** @param {string} id @param {(id: string) => Promise<void>} what */
	async function act(id, what) {
		delete refused[id];
		busy = id;
		try {
			await what(id);
		} catch (e) {
			refused[id] = /** @type {Error} */ (e).message;
		}
		busy = '';
	}
</script>

{#snippet components(/** @type {Package} */ p, /** @type {Part[]} */ mine)}
	<ul class="parts" aria-label="Parts of {paketName(p.id)}">
		{#each mine as x (x.name)}
			{@const part = komponente(x.name, x.label)}
			<li id="teil-{x.name}">
				<div>
					<strong>{part}</strong>
					{#if x.device}<span>runs on the graphics card: {x.device}</span>{/if}
					{#if x.name === 'whisper-turbo'}<span>for languages the other models do not know; comes by itself when a recording needs it</span>{/if}
					{#if x.installed}<span class="path">{x.path}</span>{/if}
				</div>
				<span class="size">
					{#if x.installed}{x.size ? groesse(x.size) : ''}{:else if x.weight}{groesse(x.weight)}, not downloaded{:else}not downloaded{/if}
				</span>
				{#if x.name === 'whisper-turbo' && !x.installed && p.state === 'ready' && !p.unneeded}
					{@const turbo = packages.get('whisper-turbo')}
					{#if underWay(turbo)}
						<button type="button" onclick={() => act('whisper-turbo', packages.cancel)}>Cancel</button>
					{:else}
						<button type="button" aria-label="Download {part}" onclick={() => act('whisper-turbo', packages.download)}>Download</button>
					{/if}
				{/if}
				{#if refused[x.name]}<p class="wrong" role="alert">{refused[x.name]}</p>{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<ul class="packages" aria-label={label}>
	{#each list as p (p.id)}
		{@const Icon = ICON[/** @type {keyof typeof ICON} */ (p.id)]}
		{@const name = paketName(p.id)}
		{@const pct = p.total ? Math.round(((p.done ?? 0) * 100) / p.total) : 0}
		{@const mine = parts.filter((x) => x.package === p.id)}
		<li id="paket-{p.id}" aria-labelledby="h-paket-{p.id}">
			<span class="icon" class:off={p.state !== 'ready'}><Icon aria-hidden="true" /></span>
			<div class="text">
				<h3 id="h-paket-{p.id}">{name}</h3>
				<p>{what(p.id)}</p>
				{#if p.state === 'loading'}
					<div class="track" role="progressbar" aria-label="Downloading {name}" aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100"><i style:width="{pct}%"></i></div>
					<p class="state">{groesse(p.done ?? 0)} of {groesse(p.total ?? 0)}</p>
				{:else if p.state === 'waiting'}
					<p class="state">Waiting for the download before it <span>{groesse(p.total ?? 0)}</span></p>
				{:else if p.unneeded}
					<p class="state">Not needed: a service recognizes your recordings{#if p.size}<span>{groesse(p.size)}</span>{/if}</p>
				{:else if p.state === 'ready'}
					<p class="state">
						<span class="ready"><IconMaterialSymbolsCheckRounded aria-hidden="true" />Ready</span>
						{#if p.size}<span>{groesse(p.size)}</span>{/if}
					</p>
				{:else if p.state === 'error'}
					<p class="state wrong">Download failed. Is the computer connected to the internet?</p>
					<details>
						<summary>Technical details</summary>
						<p class="technical">{p.part ? `${komponente(p.part)}: ` : ''}{meldung(p.errorMsg, p.error)}</p>
					</details>
				{:else if p.state === 'partial'}
					<p class="state">Partly downloaded, {groesse(p.download)} missing</p>
				{:else}
					<p class="state">
						{p.id === 'images' && !p.removed ? /* @wc-include */ 'Not downloaded yet, comes with the first image' : /* @wc-include */ 'Not downloaded'}
						<span>{groesse(p.download)}</span>
					</p>
				{/if}
				{#if p.terms}
					<p>
						Not open source: free for research, private use and smaller organizations.
						<a href="/api/packages/terms?id={p.id}" target="_blank" rel="noreferrer">License of {day(p.terms.version)}</a>{#if p.terms.agreed && p.state !== 'absent'}, agreed to on {day(p.terms.agreed)}{/if}
					</p>
				{/if}
				{#if refused[p.id]}<p class="wrong" role="alert">{refused[p.id]}</p>{/if}
			</div>
			<div class="act">
				{#if underWay(p)}
					<Button type="secondary" size="large" loading={busy === p.id} aria-label="Cancel the download of {name}" onclick={() => act(p.id, packages.cancel)}>Cancel</Button>
				{:else}
					{#if p.state !== 'ready' && !p.unneeded}
						<Button type="secondary" size="large" loading={busy === p.id} aria-label="Download {name}" onclick={() => download(p)}>
							{#snippet iconLeft()}<IconMaterialSymbolsDownloadRounded />{/snippet}
							{p.state === 'error' ? /* @wc-include */ 'Try again' : /* @wc-include */ 'Download'}
						</Button>
					{/if}
					{#if p.size}
						<Button type="tertiary" size="large" loading={busy === p.id && p.state === 'ready'} aria-label="Remove {name}" onclick={() => (removing = p)}>Remove</Button>
					{/if}
				{/if}
			</div>
			{#if flat}
				<div class="more">{@render components(p, mine)}</div>
			{:else if mine.length || extra}
				<details class="more">
					<summary>Details<span class="sr">: {name}</span></summary>
					{@render extra?.(p.id)}
					{@render components(p, mine)}
				</details>
			{/if}
		</li>
	{/each}
</ul>

{#if asking}
	{@const p = asking}
	<PackageTerms
		{p}
		onclose={() => (asking = null)}
		onagree={() => {
			const agreed = p; // p is gone with asking
			asking = null;
			act(agreed.id, () => packages.agree(agreed));
		}}
	/>
{/if}

{#if removing}
	{@const p = removing}
	<Modal title="Remove “{paketName(p.id)}”?" size="medium" onClose={() => (removing = null)}>
		<div class="ask">
			<p>{without(p.id)}</p>
			<p>This frees {groesse(p.size)}. Your recordings and texts stay, and you can download it again at any time.</p>
		</div>
		{#snippet actions()}
			<Button type="secondary" size="large" onclick={() => (removing = null)}>Keep</Button>
			<Button
				type="primary"
				size="large"
				onclick={() => {
					const { id } = p; // p is gone once the dialog closes
					removing = null;
					act(id, packages.remove);
				}}>Remove</Button
			>
		{/snippet}
	</Modal>
{/if}

<style>
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.packages > li {
		display: grid;
		grid-template-columns: 3rem minmax(0, 1fr) auto;
		gap: 0 1.25rem;
		padding: 1.5rem 0;
		border-top: 1px solid hsl(var(--color-border-primary));
		scroll-margin-top: calc(var(--frame-top) + 1.5rem);
	}
	.packages > li:first-child {
		border-top: 0;
		padding-top: 0.5rem;
	}
	.packages > li:last-child {
		padding-bottom: 0;
	}
	.icon {
		display: grid;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: var(--r-control);
		background: hsl(var(--color-green-10));
		color: hsl(var(--color-text-success));
	}
	.icon.off {
		background: hsl(var(--color-bg-secondary));
		color: hsl(var(--color-text-secondary));
	}
	.icon :global(svg) {
		width: 1.625rem;
		height: 1.625rem;
	}
	.text {
		min-width: 0;
		display: grid;
		align-content: start;
		gap: 0.25rem;
	}
	h3 {
		font-size: 1.125rem;
	}
	p {
		margin: 0;
		max-width: 60ch;
		color: hsl(var(--color-text-secondary));
	}
	.state {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1rem;
		margin-top: 0.25rem;
		color: hsl(var(--color-text-primary));
		font-variant-numeric: tabular-nums;
	}
	.ready {
		display: inline-flex;
		align-items: center;
		font-weight: 600;
		margin-left: -0.25em; /* the symbol brings its own */
		color: hsl(var(--color-text-success));
	}
	.ready :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}
	.text a {
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	.wrong,
	.state.wrong {
		color: hsl(var(--color-text-error));
		font-weight: 600;
	}
	.track {
		height: 0.5rem;
		margin-top: 0.75rem;
		border-radius: 3px;
		background: hsl(var(--color-bg-secondary));
		overflow: hidden;
	}
	.track i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: hsl(var(--color-green-100));
		transition: width 0.4s ease-out;
	}
	.act {
		display: flex;
		flex-direction: column;
		align-items: flex-end;
		gap: 0.25rem;
	}
	summary {
		min-height: var(--hit);
		color: hsl(var(--color-text-secondary));
		font-weight: 600;
	}
	.more {
		grid-column: 2 / -1;
		min-width: 0;
	}
	.technical {
		overflow-wrap: anywhere;
	}
	.parts {
		margin-top: 0.75rem;
	}
	.parts li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.125rem 1rem;
		padding: 0.625rem 0;
		border-top: 1px solid hsl(var(--color-border-primary));
	}
	.parts div {
		flex: 1 1 16rem;
		min-width: 0;
		display: grid;
	}
	.parts strong {
		font-weight: 600;
	}
	.parts span {
		color: hsl(var(--color-text-secondary));
	}
	.path {
		overflow-wrap: anywhere;
	}
	.size {
		font-variant-numeric: tabular-nums;
	}
	.parts button {
		min-height: var(--hit);
		padding: 0 0.5rem;
		border-radius: var(--r-control);
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}
	.ask {
		display: grid;
		gap: 0.75rem;
	}
	@media (max-width: 640px) {
		.packages > li {
			grid-template-columns: minmax(0, 1fr);
			gap: 0.75rem;
		}
		.more {
			grid-column: 1;
		}
		.act {
			flex-direction: row;
		}
	}
</style>
