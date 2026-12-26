// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// From a file to its text: files that are dropped or added are uploaded and start at once with the
// defaults of the settings, and the notice offers to change the options, also while they run. Who
// chose "ask first" in the settings chooses the options before anything starts. The library sends
// what is transcribed from a row or a selection the same way. The dialog is Options.svelte.

import { goto } from '$app/navigation';
import { page } from '$app/state';
import { BILD, einreihen, erneut, leseweise, upload, vorgaben } from '$lib/api.js';
import plural from '../../locales/plural.js';
import { ACTIVE, hasFile, library, liveUrl } from './store.svelte.js';
import { notice } from './notice.svelte.js';

/** @typedef {import('$lib/api.js').Optionen} Options */
/** @typedef {import('$lib/api.js').Lesen} Reading */
/** What the dialog asks: the options of recordings (null: there are none) and how images are read (null: none).
 * first: nothing has started yet; else the files start again with what is chosen. engines: where speech is
 * recognised (settings).
 * @typedef {{ names: string[], first: boolean, options: Options | null, reading: Reading | null, engines: string }} Asking */

const onLibrary = () => ['/', '/queue'].includes(page.url.pathname);
/** the way to the library beside the notice, unless one is there already */
const toLibrary = () => (onLibrary() ? [] : [{ label: /* @wc-include */ 'Go to library', href: '/' }]);

/** What a file is called in a notice, before the library lists it.
 * @param {string} name */
const titleOf = (name) => library.byName.get(name)?.title ?? name.replace(/^~[0-9a-f]{10}~/, '').replace(/\.[^.]+$/, '');

class Intake {
	/** the files whose options are being chosen @type {Asking | null} */
	asking = $state(null);
	/** one drop after the other */
	#before = Promise.resolve();

	/** Takes files into the library and starts them. skipped: others that came along, but are no recordings or images.
	 * @param {File[]} files @param {number} [skipped] */
	add(files, skipped = 0) {
		return (this.#before = this.#before.then(() => this.#add(files, skipped)));
	}

	/** @param {File[]} files @param {number} skipped */
	async #add(files, skipped) {
		if (!files.length) return notice.say(/* @wc-include */ 'No audio, video or image file found.');
		/** @type {string[]} */
		const names = [];
		try {
			const { dropMode, erkennung, ...options } = await vorgaben();
			const ask = dropMode === 'ask';
			// what was added belongs to no folder and may not match the filter: it stands under "All"
			if (onLibrary() && page.url.search) await goto('/');
			for (const [i, f] of files.entries()) {
				const nr = i + 1;
				const name = f.name;
				notice.say(files.length > 1 ? /* @wc-include */ `Adding ${nr} of ${files.length}: ${name}…` : /* @wc-include */ `Adding ${name}…`, { stay: true });
				names.push(await upload(f));
				library.arrived(names[i], f);
				if (!ask) await einreihen(names.slice(-1), options);
				if (i === 0) library.added = names[0];
				if (i % 20 === 0) library.refresh();
			}
			library.refresh();
			if (ask) {
				notice.hush();
				this.#ask(names, true, options, erkennung);
			} else this.#started(names, options, erkennung, skipped);
		} catch (e) {
			notice.fail(e);
			library.refresh();
		}
	}

	/** @param {string[]} names @param {Options} options @param {string} engines @param {number} [skipped] */
	#started(names, options, engines, skipped = 0) {
		const sound = names.filter((n) => !BILD.test(n)).length;
		const images = names.length - sound;
		const title = titleOf(names[0]);
		const text = library.settingUp
			? names.length === 1
				? /* @wc-include */ `“${title}” starts as soon as the download is done.`
				: plural(names.length, ['# file starts as soon as the download is done.', '# files start as soon as the download is done.'])
			: names.length === 1
				? sound
					? /* @wc-include */ `“${title}” is being transcribed.`
					: /* @wc-include */ `The text of “${title}” is being read.`
				: !images
					? plural(sound, ['# recording is being transcribed.', '# recordings are being transcribed.'])
					: !sound
						? plural(images, ['The text of # image is being read.', 'The text of # images is being read.'])
						: plural(names.length, ['# file is being transcribed or read.', '# files are being transcribed or read.']);
		const more = skipped ? ' ' + plural(skipped, ['# other file was skipped.', '# other files were skipped.']) : '';
		notice.say(text + more, {
			actions: [{ label: /* @wc-include */ 'Change options', run: () => this.#ask(names, false, options, engines) }, ...toLibrary()]
		});
	}

	/** Transcribes recordings of the library and reads images, as the settings say.
	 * @param {import('./store.svelte.js').Recording[]} rs */
	async start(rs) {
		const names = rs.map((r) => r.name);
		try {
			const { dropMode, erkennung, ...options } = await vorgaben();
			if (dropMode === 'ask') return this.#ask(names, true, options, erkennung);
			await einreihen(names, options);
			library.loadJobs();
			this.#started(names, options, erkennung);
		} catch (e) {
			notice.fail(e);
		}
	}

	/** Says that a recording made live is transcribed in full now: the server began that when it ended.
	 * @param {import('./store.svelte.js').Recording} r */
	recorded(r) {
		const title = r.title;
		const open = { label: /* @wc-include */ 'Open', href: liveUrl(/** @type {import('./store.svelte.js').LiveEntry} */ (r.live).id) };
		// on its own page there is nothing to open
		const there = page.url.pathname === '/live' ? [] : [open];
		if (hasFile(r) && ACTIVE.includes(library.jobOf.get(r.name)?.status ?? ''))
			notice.say(/* @wc-include */ `“${title}” is being transcribed.`, {
				actions: [{ label: /* @wc-include */ 'Change options', run: () => this.change([r.name]) }, ...there]
			});
		else notice.say(/* @wc-include */ `“${title}” is saved.`, { actions: there });
	}

	/** "Try again": with the options each had.
	 * @param {string[]} names */
	async again(names) {
		try {
			await erneut(names);
		} catch (e) {
			notice.fail(e);
		}
		library.loadJobs();
	}

	/** Changes the options of files that wait or run, beginning with those of the first.
	 * @param {string[]} names */
	async change(names) {
		try {
			const { dropMode: _, erkennung, ...options } = await vorgaben();
			const jobs = names.map((n) => library.jobOf.get(n));
			const o = jobs.find((j) => j && !BILD.test(j.audio))?.options;
			this.#ask(
				names,
				false,
				o ? { ...options, speakers: o.speakers ?? '', language: o.language || 'auto', engine: o.engine || options.engine } : options,
				erkennung,
				jobs.find((j) => j?.options.ocr)?.options.ocr
			);
		} catch (e) {
			notice.fail(e);
		}
	}

	/** @param {string[]} names @param {boolean} first @param {Options} options @param {string} engines @param {Reading} [had] how they were read before */
	#ask(names, first, options, engines, had) {
		this.asking = {
			names,
			first,
			options: names.some((n) => !BILD.test(n)) ? options : null,
			reading: names.some((n) => BILD.test(n)) ? { ...leseweise(), ...had } : null,
			engines
		};
	}

	/** Starts the files with what was chosen. */
	async apply() {
		const a = this.asking;
		if (!a) return;
		this.asking = null;
		const options = $state.snapshot(a.options) ?? { speakers: '', language: 'auto' };
		const reading = $state.snapshot(a.reading) ?? undefined;
		try {
			// what has finished meanwhile starts again too: that is what was asked for
			const n = await (a.first ? einreihen(a.names, options, reading) : erneut(a.names, options, reading));
			if (a.first && n) this.#started(a.names, options, a.engines);
			else if (n) notice.say(plural(n, ['# file starts again with your options.', '# files start again with your options.']), { actions: toLibrary() });
			else notice.say(/* @wc-include */ 'It already runs with these options.');
		} catch (e) {
			notice.fail(e);
		}
		library.loadJobs();
	}

	/** Closes the dialog; what has not started stays in the library. */
	later() {
		const a = this.asking;
		this.asking = null;
		if (a?.first && a.names.some((n) => !ACTIVE.includes(library.jobOf.get(n)?.status ?? '')))
			notice.say(plural(a.names.length, ['# file is in the library, not transcribed.', '# files are in the library, not transcribed.']), { actions: toLibrary() });
	}
}

export const intake = new Intake();
