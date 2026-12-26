<!-- This Source Code Form is subject to the terms of the Mozilla Public
     License, v. 2.0. If a copy of the MPL was not distributed with this
     file, You can obtain one at https://mozilla.org/MPL/2.0/. -->
<!-- Before OCRia 1.7 (LlamaParse) gets the first image: what it costs, where the image goes and how
     long it stays there. When this changes, raise parseTerms in internal/ocrapi/llamaparse.go: then
     everyone is asked again. -->
<script>
	import Button from '$lib/moliri/components/ui/Button.svelte';
	import Modal from '$lib/moliri/components/ui/Modal.svelte';

	/** @type {{ onagree: () => void, onclose: () => void }} */
	let { onagree, onclose } = $props();
</script>

<Modal title="Before you use OCRia 1.7" size="medium" onClose={onclose}>
	<div class="terms">
		<p>OCRia 1.7 is LlamaIndex’s large reading model. It runs only as a paid service on the internet, LlamaParse.</p>
		<dl>
			<dt>It costs money</dt>
			<dd>
				LlamaIndex charges your account there for every image: about $3.75 for 1,000 images with the small model (2B), about
				$12.50 with the large one (4B). The free credits of each month cover about 3,300 images with the small model or 1,000
				with the large one. (As of December 2026.)
			</dd>
			<dt>The images leave your computer</dt>
			<dd>
				Every image you have it read goes to LlamaIndex. In the EU region, which is preselected, it is stored and processed in
				the EU; LlamaIndex itself is a company in the USA.
			</dd>
			<dt>They stay there for 48 hours</dt>
			<dd>LlamaIndex keeps the image and its text for 48 hours and then deletes them.</dd>
		</dl>
		<p>
			It reads only once your key is entered and you choose “AI service” for reading. How well it reads old print and
			handwriting is not tested in Transcribe yet: try it with a few images first.
		</p>
	</div>
	{#snippet actions()}
		<Button type="secondary" size="large" onclick={onclose}>Cancel</Button>
		<Button type="primary" size="large" onclick={onagree}>Agree and set up</Button>
	{/snippet}
</Modal>

<style>
	.terms {
		display: grid;
		gap: 1rem;
	}
	p,
	dl,
	dd {
		margin: 0;
	}
	dt {
		font-weight: 600;
	}
	dd + dt {
		margin-top: 0.75rem;
	}
</style>
