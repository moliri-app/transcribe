<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- The bar of a recording made by hand while it runs: an ink bar at the bottom edge like the player of
     the editor. On the left "Stop" with the time, in the middle what is wrong with the microphone and the
     levels, on the right "Set up": source, microphone, saving, languages and own words in a window of its
     own above the bar, for the next recording. -->
<script>
	import { tick } from 'svelte';
	import { dauer } from '$lib/api.js';
	import { recorder } from '$lib/library/recorder.svelte.js';
	import AufnahmeWahl from './AufnahmeWahl.svelte';
	import StimmeWahl from './StimmeWahl.svelte';
	import { EINGANG, laenge, live, QUELLEN } from './stand.svelte.js';
	import plural from '../../locales/plural.js';

	let offen = $state(false);
	/** @type {HTMLElement | undefined} */
	let fenster = $state();
	/** @type {HTMLButtonElement | undefined} */
	let knopf = $state();

	const quelle = $derived(live.mic.source || live.quelle);
	/** die Pegel, die zur laufenden Aufnahme gehören */
	const pegelQuellen = $derived(/** @type {const} */ ({ mic: ['mic'], system: ['system'], both: ['mic', 'system'] })[quelle]);

	/** so lange wartet die Aufnahme schon auf den ersten Ton, in Sekunden */
	const wartet = $derived(
		live.laufend?.waiting ? (live.jetzt - new Date(live.laufend.started).getTime()) / 1000 : 0
	);
	/** wie das Mikrofon heißt, auf das gewartet wird */
	const mikrofon = $derived(live.geraet || live.standard || /* @wc-include */ 'the microphone');

	$effect(() => {
		if (offen) tick().then(() => fenster?.querySelector('input, select')?.focus?.());
	});

	function schliessen() {
		offen = false;
		knopf?.focus();
	}

	/** Klick neben das Fenster schließt es
	 * @param {PointerEvent} e */
	function daneben(e) {
		const t = /** @type {Node} */ (e.target);
		if (offen && !fenster?.contains(t) && !knopf?.contains(t)) offen = false;
	}
</script>

<svelte:window onpointerdown={daneben} />

<div class="leiste" role="group" aria-label="Recording">
	<div class="links">
		<button class="beenden" type="button" disabled={live.beendet || !live.laufend} aria-busy={live.beendet} onclick={() => recorder.stop()}>
			{#if live.beendet}<IconEosIconsLoading aria-hidden="true" />Stopping…{:else}<IconMaterialSymbolsStopRounded aria-hidden="true" />Stop{/if}
		</button>
		<div class="jetzt">
			{#if !live.laufend || live.laufend.loading || live.laufend.waiting}
				<span class="uhr wartet">starting…</span>
			{:else}
				<span class="uhr"><span class="punkt" aria-hidden="true"></span>{dauer(laenge(live.laufend, live.jetzt))}</span>
			{/if}
			<span class="unter">
				{QUELLEN[quelle]}{'\u00a0· '}{live.laufend?.audio || (!live.laufend && live.speichern) ? /* @wc-include */ 'saving audio' : /* @wc-include */ 'text only'}
			</span>
		</div>
	</div>

	<p class="meldung" role="status">
		{#if live.meldung}{live.meldung}{:else if wartet > 6 && live.quelle !== 'system'}<span class="eingang"
				><IconMaterialSymbolsInfoOutlineRounded aria-hidden="true" /><span
					>No sound is coming from {mikrofon} yet. Is it switched on and connected?
					<button class="link" type="button" onclick={() => (offen = true)}>Choose a different microphone?</button></span
				></span
			>{:else if live.mic.running && live.mic.input}<span class="eingang"
				><IconMaterialSymbolsInfoOutlineRounded aria-hidden="true" /><span
					>{EINGANG[live.mic.input]}
					<button class="link" type="button" onclick={() => (offen = true)}>Choose a different microphone?</button></span
				></span
			>{:else if live.mic.listeners}{plural(live.mic.listeners, ['One app is listening in.', '# apps are listening in.'])}{/if}
	</p>

	<div class="pegel" aria-hidden="true">
		{#each pegelQuellen as q (q)}
			<div class="balken">
				<span>{q === 'mic' ? /* @wc-include */ 'Microphone' : /* @wc-include */ 'System'}</span>
				<i><b style:width="{Math.round((live.pegel[q] ?? 0) * 100)}%"></b></i>
			</div>
		{/each}
	</div>

	<button
		bind:this={knopf}
		class="einrichten"
		type="button"
		aria-expanded={offen}
		aria-controls="einrichten"
		onclick={() => (offen = !offen)}
	>
		<IconMaterialSymbolsTuneRounded aria-hidden="true" /><span class="lbl">Set up</span>
	</button>

	{#if offen}
		<div
			id="einrichten"
			class="fenster"
			bind:this={fenster}
			aria-labelledby="h-einrichten"
			role="dialog"
			tabindex="-1"
			onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), schliessen())}
		>
			<div class="fkopf">
				<h2 id="h-einrichten">Set up recording</h2>
				<button class="zu" type="button" onclick={schliessen}>
					<IconMaterialSymbolsCloseRounded aria-hidden="true" /><span class="sr">Close</span>
				</button>
			</div>
			<p class="hinweis">Changes apply from the next recording on.</p>

			<AufnahmeWahl />
			<StimmeWahl />
			<a class="mehr" href="/settings#live">
				All settings for Live and dictation
				<IconMaterialSymbolsArrowForwardRounded aria-hidden="true" />
			</a>
		</div>
	{/if}
</div>

<style>
	/* Tinte wie die Player-Leiste des Editors. */
	/* eine Zeile: Aufnehmen, Meldung, Pegel, Einrichten; die Spalte der Meldung nimmt, was
	   übrig ist */
	.leiste {
		position: relative;
		z-index: 5;
		display: grid;
		grid-template-columns: minmax(0, auto) minmax(0, 1fr) minmax(8rem, 15rem) auto;
		align-items: center;
		gap: 0 1.5rem;
		min-height: 4.5rem;
		padding: 0.625rem 1rem 0.625rem 1.25rem;
		background: hsl(var(--color-neutral-100));
		color: hsl(var(--color-neutral-0));
	}
	.leiste :global(:focus-visible) {
		outline-color: hsl(var(--color-green-100));
	}
	.links {
		grid-column: 1;
		display: flex;
		align-items: center;
		gap: 1rem;
		min-width: 0;
	}

	.jetzt {
		display: flex;
		flex-direction: column;
		gap: 0.0625rem;
		min-width: 0;
	}
	.unter {
		font-size: 1rem;
		color: hsl(var(--color-neutral-10));
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	/* Beenden: Papierpille, daneben die Laufzeit mit atmendem Signalpunkt */
	.beenden {
		display: inline-flex;
		align-items: center;
		gap: 0.375rem;
		min-height: 3.25rem;
		padding: 0 1.375rem 0 1rem;
		border-radius: 2rem;
		background: hsl(var(--color-neutral-0));
		color: hsl(var(--color-neutral-100));
		font-weight: 700;
		font-size: 1.0625rem;
		cursor: pointer;
		transition: background-color 0.15s;
	}
	.beenden:hover:not(:disabled) {
		background: hsl(var(--color-neutral-10));
	}
	.beenden:disabled {
		cursor: progress;
	}
	.beenden :global(svg) {
		width: 1.625rem;
		height: 1.625rem;
	}
	.uhr {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		font-size: 1.375rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.uhr.wartet {
		font-size: 1.0625rem;
		color: hsl(var(--color-neutral-10));
	}
	.punkt {
		width: 0.625rem;
		height: 0.625rem;
		border-radius: 50%;
		background: hsl(var(--color-green-100));
		animation: atmen 1.2s ease-in-out infinite;
	}
	@keyframes atmen {
		50% {
			opacity: 0.3;
		}
	}

	.meldung {
		grid-area: 1 / 2;
		font-size: 1rem;
		color: hsl(var(--color-neutral-10));
	}
	.meldung:empty {
		display: none;
	}
	/* Wo Aufnahme und Pegel die Mitte schon fast füllen, stünde eine Meldung dort in einer
	   schmalen Spalte, Wort für Wort: dann bekommt sie eine eigene Zeile über ihnen, und ihre Spalte
	   bleibt leer. */
	@media (max-width: 1400px) {
		.meldung {
			grid-area: 1 / 1 / 2 / -1;
			padding: 0.25rem 0 0.75rem;
		}
		.links,
		.pegel,
		.einrichten {
			grid-row: 2;
		}
	}

	/* was mit dem Mikrofon nicht stimmt: ruhig, ohne Alarmfarbe */
	.eingang {
		display: inline-flex;
		align-items: flex-start;
		gap: 0.5rem;
		line-height: 1.4;
	}
	.eingang :global(svg) {
		flex: none;
		width: 1.25rem;
		height: 1.25rem;
		margin-top: 0.0625rem;
	}
	.link {
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}

	/* Pegel: wie laut Mikrofon und Systemaudio gerade sind, in Signalgrün */
	.pegel {
		grid-column: 3;
		display: grid;
		gap: 0.375rem;
	}
	.balken {
		display: grid;
		grid-template-columns: auto 1fr;
		align-items: center;
		gap: 0.5rem;
		font-size: 1rem;
		font-weight: 600;
		color: hsl(var(--color-neutral-10));
	}
	.balken i {
		display: block;
		height: 0.5rem;
		border-radius: 2rem;
		background: hsl(var(--color-neutral-0) / 0.16);
		overflow: hidden;
	}
	.balken b {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: hsl(var(--color-green-100));
		transition: width 0.18s linear;
	}

	/* Einrichten: wie die Tempo-Pille der Player-Leiste */
	.einrichten {
		grid-column: 4;
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		min-height: var(--hit);
		padding: 0 1.125rem 0 0.875rem;
		border: 1px solid hsl(var(--color-neutral-0) / 0.22);
		border-radius: 2rem;
		font-weight: 600;
		cursor: pointer;
		transition: background-color 0.15s;
	}
	.einrichten:hover {
		background: hsl(var(--color-neutral-0) / 0.1);
	}
	.einrichten[aria-expanded='true'] {
		background: hsl(var(--color-neutral-0));
		color: hsl(var(--color-neutral-100));
	}
	.einrichten :global(svg) {
		width: 1.375rem;
		height: 1.375rem;
	}

	/* Das Fenster: Papier über der Leiste, rechts, wie Hilfe und Sprechermenü im Editor */
	.fenster {
		position: absolute;
		right: 0.75rem;
		bottom: calc(100% + 0.625rem);
		width: min(27rem, calc(100vw - 1.5rem));
		max-height: calc(100dvh - var(--frame-top) - 6rem);
		overflow-y: auto;
		display: grid;
		gap: 1.125rem;
		padding: 1.125rem 1.25rem 1.25rem;
		border-radius: 1rem;
		background: hsl(var(--color-bg-primary));
		color: hsl(var(--color-text-primary));
		box-shadow:
			0 1px 2px hsl(var(--color-neutral-100) / 0.08),
			0 14px 30px -10px hsl(var(--color-neutral-100) / 0.3);
		animation: auf 0.18s cubic-bezier(0.16, 1, 0.3, 1);
	}
	.fenster :global(:focus-visible) {
		outline-color: hsl(var(--color-border-focus));
	}
	@keyframes auf {
		from {
			opacity: 0;
			translate: 0 0.5rem;
		}
	}
	.fkopf {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: -0.375rem;
	}
	h2 {
		font-size: 1.25rem;
	}
	.zu {
		width: var(--hit);
		height: var(--hit);
		margin: -0.5rem -0.5rem -0.5rem 0;
		display: grid;
		place-items: center;
		border-radius: 50%;
		cursor: pointer;
	}
	.zu:hover {
		background: hsl(var(--color-bg-secondary));
	}
	.zu :global(svg) {
		width: 1.5rem;
		height: 1.5rem;
	}
	.hinweis {
		padding: 0.5rem 0.75rem;
		border-radius: 0.5rem;
		background: hsl(var(--color-green-10));
		font-size: 1rem;
	}
	.mehr {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		min-height: var(--hit);
		padding-top: 0.75rem;
		border-top: 1px solid hsl(var(--color-border-primary));
		font-weight: 700;
		text-decoration: underline;
		text-underline-offset: 0.2em;
		text-decoration-thickness: 2px;
		text-decoration-color: hsl(var(--color-green-100));
	}
	.mehr:hover {
		text-decoration-color: currentColor;
	}
	.mehr :global(svg) {
		flex: none;
		width: 1.25rem;
		height: 1.25rem;
	}

	@media (prefers-reduced-motion: reduce) {
		.punkt {
			animation: none;
		}
	}

	/* schmaler gibt die Leiste nach und nach ab, damit Beenden und die Laufzeit Platz behalten: erst
	   die Beschriftung von Einrichten, dann Pegel und Stand */
	@media (max-width: 900px) {
		.leiste {
			grid-template-columns: minmax(0, auto) 0 minmax(6rem, 10rem) auto;
			column-gap: 1rem;
		}
		.einrichten .lbl {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip: rect(0 0 0 0);
		}
		.einrichten {
			padding: 0;
			width: var(--hit);
			justify-content: center;
		}
	}
	@media (max-width: 560px) {
		.leiste {
			grid-template-columns: minmax(0, 1fr) 0 0 auto;
			column-gap: 0.75rem;
			padding-inline: 0.5rem 0.75rem;
		}
		.unter,
		.pegel {
			display: none;
		}
	}
</style>
