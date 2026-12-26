// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// What the sidebar and the library share: the recordings, the connected folders, the jobs, and
// whether a recording runs. It is kept here so that both ask the server once, and so that it stays
// while one moves from page to page. What the library showed last stands there at once; what the
// server then says replaces it.

import { goto } from '$app/navigation';
import { einzeln, getJSON, post, verbindung } from '$lib/api.js';
import { getLocale } from '$lib/moliri/i18n/locale.js';
import plural from '../../locales/plural.js';
import { notice } from './notice.svelte.js';

/** @typedef {{ id: number, name: string }} Speaker */
/** What is known of a transcript; lines: of an image, the lines of its text.
 * @typedef {{ duration: number, speakers: Speaker[], preview: string, edits: number, clips: number, done: number, lines?: number }} Summary */
/** What ffprobe says about the file (the server asks it in the background and remembers): length in seconds,
 * format and sound in words, when it was recorded (RFC 3339, as the file has it).
 * @typedef {{ duration: number, format: string, codec: string, recorded: string }} Media */
/** title: its name in Transcribe (else the file's), file: the file's name without its ending, size: bytes,
 * added: last modified, created: created (seconds).
 * @typedef {{ name: string, stem: string, title: string, file: string, tags: string[], hidden: boolean, video: boolean, added: number, created?: number,
 *   size: number, media?: Media, summary?: Summary, source: 'upload' | 'live' | 'folder', folder?: string, dir?: string, path?: string, sidecar?: boolean,
 *   image?: boolean, view?: string }} Recording */
/** @typedef {{ id: string, audio: string, stem: string, status: string, progress: number, step: string | null,
 *   log: string[] | null, started: number | null, finished: number | null, error: string | null, note: string | null,
 *   errorMsg?: import('../meldungen.js').Meldung, noteMsg?: import('../meldungen.js').Meldung,
 *   options: { preset: string, speakers: number | null, language?: string, engine?: string, ocr?: import('../api.js').Lesen } }} Job */
/** @typedef {{ path: string, name: string, exists: boolean }} Folder */
/** sidecar: transcripts are saved next to the recordings; pick: Windows can show its folder dialog; hint: a
 * folder next to the EXE that could be connected.
 * @typedef {{ folders: Folder[], sidecar: boolean, pick: boolean, hint?: { path: string, name: string, count: number } }} Folders */

/** The states of a job that is not finished. */
export const ACTIVE = ['queued', 'running', 'paused', 'canceling'];

/** The address of a section of the library: 'all', 'hidden', the path of a folder or 'tag:…'.
 * @param {string} section */
export const sectionUrl = (section) => (section === 'all' ? '/' : `/?in=${encodeURIComponent(section)}`);

/** The page that opens a recording: an image with its text, a transcript in the editor, and a file
 * without a transcript the page that makes one.
 * @param {Pick<Recording, 'stem' | 'image' | 'summary'>} r */
export const recordingUrl = (r) => `/${r.image ? 'image' : r.summary ? 'editor' : 'recording'}?stem=${encodeURIComponent(r.stem)}`;

/** When a recording was made, in seconds: as the file itself says, else the earlier of created and
 * modified (a copied file is newly created, but not newly modified).
 * @param {Recording} r */
export function madeAt(r) {
	const t = r.media?.recorded ? Date.parse(r.media.recorded) / 1000 : NaN;
	return isNaN(t) ? Math.min(r.created || r.added, r.added) : t;
}

/** Whether a recording belongs to a section; a hidden one only to 'hidden'.
 * @param {Recording} r @param {string} section */
export const inSection = (r, section) =>
	section === 'hidden'
		? r.hidden
		: !r.hidden && (section === 'all' || (r.source === 'folder' && r.folder === section) || (section.startsWith('tag:') && r.tags.includes(section.slice(4))));

/** What the library showed last under k.
 * @param {string} k */
function kept(k) {
	try {
		return JSON.parse(localStorage.getItem('bib:vorrat:' + k) ?? 'null');
	} catch {
		return null;
	}
}

/** @type {Record<string, string>} */
const keptTexts = {};
/** @param {string} k @param {unknown} v */
function keep(k, v) {
	try {
		const t = JSON.stringify(v);
		if (keptTexts[k] === t) return;
		keptTexts[k] = t;
		localStorage.setItem('bib:vorrat:' + k, t);
	} catch {
		// full, or no storage: then the library waits for the server the next time it opens
	}
}

const BACK = 'library:back';
function lastUrl() {
	try {
		return sessionStorage.getItem(BACK) ?? '/';
	} catch {
		return '/';
	}
}

class Library {
	/** null: not known yet @type {Recording[] | null} */
	recordings = $state.raw(kept('aufnahmen'));
	/** @type {Job[]} */
	jobs = $state.raw(kept('auftraege') ?? []);
	/** @type {Folders} */
	folders = $state.raw(kept('ordner') ?? { folders: [], sidecar: true, pick: false });
	/** the server has said what there is, it is not only what was kept from last time */
	recordingsLoaded = $state(false);
	foldersLoaded = $state(false);

	/** transcribing rests: paused by hand (until "Resume"), or for as long as a live transcription runs */
	paused = $state(false);
	liveHolds = $state(false);
	/** the jobs wait for the packages chosen at the first start (packages.svelte.js) */
	settingUp = $state(false);
	/** the recording started by hand that runs now @type {{ id: string, started: string } | null} */
	recording = $state.raw(null);
	/** Transcribe does not answer any more */
	offline = $state(false);

	/** the library is on screen: it is asked more often then */
	watched = false;
	/** the address of the section one was in last, where "back" leads */
	backUrl = $state(lastUrl());
	/** "Search" was chosen: the library puts the cursor into its search field and takes this back */
	searchWanted = $state(false);
	/** the "Connect folder" dialog is open (ConnectFolder.svelte) */
	connecting = $state(false);

	/** @type {Map<string, Recording>} */
	byStem = $derived(new Map((this.recordings ?? []).map((r) => [r.stem, r])));
	/** @type {Map<string, Recording>} */
	byName = $derived(new Map((this.recordings ?? []).map((r) => [r.name, r])));
	/** per recording its latest job (the queue has them in the order they were added)
	 * @type {Map<string, Job>} */
	jobOf = $derived(new Map(this.jobs.map((j) => [j.audio, j])));
	active = $derived([...this.jobOf.values()].filter((j) => ACTIVE.includes(j.status)));
	/** the job at work, else the next one */
	current = $derived(this.active.find((j) => j.status !== 'queued') ?? this.active[0] ?? null);
	/** the tags of the recordings that are not hidden, in alphabetical order */
	tags = $derived([...new Set((this.recordings ?? []).filter((r) => !r.hidden).flatMap((r) => r.tags))].sort((a, b) => a.localeCompare(b, getLocale())));
	anyHidden = $derived((this.recordings ?? []).some((r) => r.hidden));

	/** Whether the section still exists; true for as long as the server has not said.
	 * @param {string} section */
	exists(section) {
		if (section === 'all') return true;
		if (section === 'hidden' || section.startsWith('tag:'))
			return !this.recordingsLoaded || (section === 'hidden' ? this.anyHidden : this.tags.includes(section.slice(4)));
		return !this.foldersLoaded || this.folders.folders.some((f) => f.path === section);
	}

	/** @param {string} url */
	setBack(url) {
		this.backUrl = url;
		try {
			sessionStorage.setItem(BACK, url);
		} catch {
			// without storage, "back" leads to all recordings after a reload
		}
	}

	/** Leads to the search field of the library, over all recordings. */
	async search() {
		await goto('/');
		this.searchWanted = true;
	}

	#probing = /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined);
	/** counts the requests for the list: an older one that arrives after a newer one no longer counts */
	#asked = 0;

	#latest = /** @type {Promise<void> | undefined} */ (undefined);

	/** Asks for the list; done once the newest request is, also when others were made meanwhile. */
	async loadRecordings() {
		this.#latest = this.#loadRecordings();
		let p;
		do {
			p = this.#latest;
			await p;
		} while (p !== this.#latest);
	}
	async #loadRecordings() {
		const mine = ++this.#asked;
		let probing = 0;
		try {
			const r = await fetch('/api/index');
			if (!r.ok) throw new Error(r.statusText);
			probing = Number(r.headers.get('X-Probing')) || 0;
			/** @type {(Recording & Record<string, unknown>)[]} */
			const list = await r.json();
			if (mine !== this.#asked) return;
			this.recordings = list.map(({ engines: _e, speakers: _s, events: _v, url: _u, ...a }) => /** @type {Recording} */ (a));
			this.recordingsLoaded = true;
		} catch {
			this.recordings ??= [];
			return;
		}
		keep('aufnahmen', this.recordings);
		// the server is still reading length and format of new files: ask again soon
		clearTimeout(this.#probing);
		if (probing) this.#probing = setTimeout(() => this.loadRecordings(), 1500);
	}
	/** Looks for changes; joins a request that is still open. */
	look = einzeln(() => this.loadRecordings());

	async loadFolders() {
		try {
			this.#setFolders(await getJSON('/api/folders'));
		} catch {
			// stays as it was
		}
	}
	/** @param {Folders} f */
	#setFolders(f) {
		this.folders = f;
		this.foldersLoaded = true;
		keep('ordner', f);
	}

	#server = verbindung();
	/** a slow server is not asked a second time while the first question is open */
	loadJobs = einzeln(async () => {
		const before = this.active.length;
		try {
			const q = await getJSON('/api/queue', { signal: AbortSignal.timeout(8000) });
			this.jobs = q.jobs;
			keep('auftraege', q.jobs.map((/** @type {Job} */ j) => ({ ...j, log: null })));
			this.paused = !!q.paused;
			this.liveHolds = !!q.live;
			this.settingUp = !!q.setup;
			this.recording = q.recording ?? null;
			this.#server.ok();
			this.offline = false;
		} catch (e) {
			this.offline = this.#server.fehler(e);
			return;
		}
		// a job has finished: its transcript is in the list now
		if (this.active.length < before) this.loadRecordings();
	});

	/** Something was added, queued or removed: look at once instead of the next time round. */
	refresh() {
		this.loadRecordings();
		this.loadJobs();
	}

	/** Shows a change to a recording's name, tags or hidden state before the server lists it.
	 * @param {string} stem @param {Partial<Recording>} change */
	patch(stem, change) {
		this.recordings = (this.recordings ?? []).map((r) => (r.stem === stem ? { ...r, ...change } : r));
	}

	/** Asks regularly while the app is open; the frame starts it. Returns the clean-up. */
	start() {
		this.loadFolders();
		this.loadJobs();
		// away from the library, what was kept is enough for the tags in the sidebar: with a big
		// folder the server takes seconds to list everything
		if (!this.recordings) this.look();
		let n = 0;
		const jobs = setInterval(() => {
			if (this.watched || n++ % 2 === 0) this.loadJobs();
		}, 2000);
		// new recordings in the folders, and what others have transcribed or corrected there
		const files = setInterval(() => {
			if (this.watched && this.folders.folders.length && !document.hidden) this.look();
		}, 10000);
		return () => {
			clearInterval(jobs);
			clearInterval(files);
			clearTimeout(this.#probing);
		};
	}

	/** Pauses or resumes by hand; the running transcription keeps its place. */
	async pause() {
		try {
			await post(this.paused ? '/api/queue/resume' : '/api/queue/pause');
			this.paused = !this.paused;
		} catch (e) {
			notice.fail(e);
		}
		this.loadJobs();
	}

	/** Connects a folder (add) or disconnects it (remove), or turns the suggestion down (decline).
	 * @param {'add' | 'remove' | 'decline'} action @param {string} path */
	async changeFolders(action, path) {
		this.#setFolders(await post('/api/folders', { action, path }));
		await this.loadRecordings();
	}

	/** Connects a folder and shows it. Throws with the server's reason.
	 * @param {string} path */
	async connect(path) {
		await this.changeFolders('add', path);
		const folder = this.folders.folders.at(-1);
		if (!folder) return;
		await goto(sectionUrl(folder.path));
		const n = (this.recordings ?? []).filter((r) => inSection(r, folder.path)).length;
		const count = plural(n, ['one recording', '# recordings']);
		notice.say(/* @wc-include */ `“${folder.name}” is connected: ${count}.`);
	}

	/** @param {Folder} f */
	async disconnect(f) {
		try {
			await this.changeFolders('remove', f.path);
		} catch (e) {
			notice.fail(e);
			return;
		}
		await goto('/');
		notice.say(/* @wc-include */ `“${f.name}” is disconnected. The recordings and transcripts in it stay where they are.`);
	}
}

export const library = new Library();
