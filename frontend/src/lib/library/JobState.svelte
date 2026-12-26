<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- How far the job of an opened recording is: what is done right now, with a bar, and "Cancel". It asks
     for the jobs more often while it is on screen. -->
<script>
	import { onMount } from 'svelte';
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import { post } from '$lib/api.js';
	import { schritt } from '$lib/meldungen.js';
	import { notice } from './notice.svelte.js';
	import { library } from './store.svelte.js';

	/** slim: one line above the editor
	 * @type {{ job: import('./store.svelte.js').Job, slim?: boolean }} */
	let { job, slim = false } = $props();

	const pct = $derived(Math.round((job.progress || 0) * 100));
	const text = $derived.by(() => {
		if (job.status === 'canceling') return /* @wc-include */ 'Cancelling…';
		if (library.paused) return /* @wc-include */ 'Paused, like all transcriptions in the library.';
		if (library.liveHolds) return /* @wc-include */ 'Waiting for the live recording';
		if (library.settingUp) return /* @wc-include */ 'Waiting for the download';
		if (job.status === 'queued')
			return library.current?.id === job.id ? /* @wc-include */ 'Starting soon' : /* @wc-include */ 'Waiting for the recordings before it';
		const step = schritt(job.step || 'Start');
		return step.charAt(0).toUpperCase() + step.slice(1);
	});

	onMount(() => {
		library.loadJobs();
		const t = setInterval(() => library.loadJobs(), 1000);
		return () => clearInterval(t);
	});

	async function cancel() {
		try {
			await post(`/api/queue/${job.id}/cancel`);
		} catch (e) {
			notice.fail(e);
		}
		library.loadJobs();
	}
</script>

<div class="job" class:slim role="group" aria-label="In progress">
	<p><span role="status">{text}</span>{#if pct && job.status !== 'queued'}<span class="pct">{pct} %</span>{/if}</p>
	<div class="track" class:rests={library.paused || library.liveHolds || library.settingUp} role="progressbar" aria-label={text} aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100">
		<i style:width="{pct}%"></i>
	</div>
	<Button type={slim ? 'tertiary' : 'secondary'} size="large" disabled={job.status === 'canceling'} onclick={cancel}>Cancel</Button>
</div>

<style>
	.job {
		display: grid;
		gap: 1rem;
		justify-items: start;
	}
	p {
		display: flex;
		gap: 0.75rem;
		font-size: 1.125rem;
	}
	.pct {
		color: hsl(var(--color-text-secondary));
		font-variant-numeric: tabular-nums;
	}
	/* as in the sidebar */
	.track {
		width: 100%;
		height: 0.375rem;
		border-radius: 1rem;
		background: hsl(var(--color-neutral-100) / 0.12);
		overflow: hidden;
	}
	.track i {
		display: block;
		height: 100%;
		border-radius: 1rem;
		background: hsl(var(--color-green-100));
		transition: width 0.4s linear;
	}
	.track.rests i {
		background: hsl(var(--color-neutral-50));
	}
	.slim {
		grid-template-columns: auto minmax(4rem, 1fr) auto;
		align-items: center;
		padding: 0.25rem 1rem 0.25rem 1.25rem;
		background: hsl(var(--color-bg-primary));
		border-bottom: 1px solid hsl(var(--color-neutral-10));
	}
	.slim p {
		font-size: 1rem;
	}
</style>
