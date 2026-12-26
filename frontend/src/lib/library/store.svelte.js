// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// What the sidebar and the library share: the recordings, the connected folders, the jobs, and
// whether a recording runs. It is kept here so that both ask the server once, and so that it stays
// while one moves from page to page. What the library showed last stands there at once (the server
// keeps it, GET /api/index?last); what it then finds replaces it.

import { goto } from '$app/navigation';
import { BILD, einzeln, erneut, getJSON, post, verbindung } from '$lib/api.js';
import { meldung } from '$lib/meldungen.js';
import { getLocale } from '$lib/moliri/i18n/locale.js';
import plural from '../../locales/plural.js';
import { notice } from './notice.svelte.js';

/** @typedef {{ id: number, name: string }} Speaker */
/** What is known of a transcript; lines: of an image, the lines of its text.
 * @typedef {{ duration: number, speakers: Speaker[], preview: string, edits: number, clips: number, done: number, lines?: number }} Summary */
/** What ffprobe says about the file (the server asks it in the background and remembers): length in seconds,
 * format and sound in words, when it was recorded (RFC 3339, as the file has it).
 * @typedef {{ duration: number, format: string, codec: string, recorded: string }} Media */
/** A live recording as the list shows it (internal/live: Entry): what it is, who had it made, and its first words.
 * running: it goes on right now; transient: it is not saved and goes a few minutes after it ended.
 * @typedef {{ id: string, kind: 'dauer' | 'diktat' | 'audio' | 'mic', client?: string, started: string, duration: number, running?: boolean,
 *   preview?: string, error?: string, errorMsg?: import('../meldungen.js').Meldung, transient?: boolean }} LiveEntry */
/** title: its name in Transcribe (else the file's, or for a live recording what it is: liveTitle), named: someone gave it that name,
 * file: the file's name without its ending ('' for a live recording that has none: its name is its stem then), size: bytes,
 * added: last modified, created: created (seconds); hidden: it is in the trash, hiddenAt since when (missing: since
 * before there was one); when: the day it stands under (whenOf).
 * @typedef {{ name: string, stem: string, title: string, named: boolean, file: string, tags: string[], hidden: boolean, hiddenAt?: number, video: boolean, added: number, created?: number, when: number,
 *   size: number, media?: Media, summary?: Summary, source: 'upload' | 'live' | 'folder', folder?: string, dir?: string, path?: string, sidecar?: boolean, live?: LiveEntry,
 *   image?: boolean, view?: string }} Recording */
/** @typedef {{ id: string, audio: string, stem: string, status: string, progress: number, step: string | null,
 *   log: string[] | null, started: number | null, finished: number | null, error: string | null, note: string | null,
 *   errorMsg?: import('../meldungen.js').Meldung, noteMsg?: import('../meldungen.js').Meldung,
 *   options: { preset: string, speakers: number | null, language?: string, engine?: string, ocr?: import('../api.js').Lesen } }} Job */
/** full: it holds more files than the library takes
 * @typedef {{ path: string, name: string, exists: boolean, full?: boolean }} Folder */
/** sidecar: transcripts are saved next to the recordings; pick: Windows can show its folder dialog; hint: a
 * folder next to the EXE that could be connected.
 * @typedef {{ folders: Folder[], sidecar: boolean, pick: boolean, limit?: number, hint?: { path: string, name: string, count: number } }} Folders */

/** What an action needs to know of a recording.
 * @typedef {Pick<Recording, 'stem' | 'title'> & { name?: string }} Named */

/** The states of a job that is not finished. */
export const ACTIVE = ['queued', 'running', 'paused', 'canceling'];

/** The filters of the list, as they stand in the address (?show=). */
export const FILTERS = /** @type {const} */ (['all', 'todo', 'images', 'active', 'hand', 'dictated', 'apps']);

/** The address of a section of the library: 'all', 'live', 'trash', the path of a folder or 'tag:…', with a filter.
 * @param {string} section @param {string} [show] */
export function sectionUrl(section, show = 'all') {
	const p = new URLSearchParams();
	if (section !== 'all') p.set('in', section);
	if (show !== 'all') p.set('show', show);
	return p.size ? `/?${p}` : '/';
}

/** The page that opens a recording: an image with its text, a transcript in the editor, what was written
 * down live, and a file without a transcript the page that makes one.
 * @param {{ stem: string, image?: boolean, summary?: unknown, live?: { id: string } }} r */
export const recordingUrl = (r) =>
	r.live && !r.summary ? liveUrl(r.live.id) : `/${r.image ? 'image' : r.summary ? 'editor' : 'recording'}?stem=${encodeURIComponent(r.stem)}`;

/** The same page, opened at a place the search found (internal/server: passage): the word is marked and in sight.
 * @param {Parameters<typeof recordingUrl>[0]} r @param {{ hit?: string, time?: number, line?: string }} place */
export function placeUrl(r, { hit, time, line }) {
	let url = recordingUrl(r);
	if (hit) url += `&q=${encodeURIComponent(hit)}`;
	if (time !== undefined) url += `&t=${time}`;
	if (line) url += `&line=${encodeURIComponent(line)}`;
	return url;
}

/** The place in the address of an opened recording; null if it names none.
 * @param {URL} url @returns {{ query: string, time: number | null, line: string } | null} */
export function placeOf(url) {
	const p = url.searchParams;
	if (!['q', 't', 'line'].some((k) => p.has(k))) return null;
	const time = parseFloat(p.get('t') ?? '');
	return { query: p.get('q') ?? '', time: isNaN(time) ? null : time, line: p.get('line') ?? '' };
}

/** The address of an opened recording without the place in it. @param {string} url */
export const withoutPlace = (url) => url.replace(/&(q|t|line)=[^&]*/g, '');

/** The page of a live recording. @param {string} id */
export const liveUrl = (id) => `/live?aufnahme=${encodeURIComponent(id)}`;

/** Whether there is a file to listen to and to transcribe; a live recording may be text only, and one that runs is not
 * finished.
 * @param {{ name: string, live?: { running?: boolean } }} r */
export const hasFile = (r) => !r.name.startsWith('live:') && !r.live?.running;

/** What a live recording is called that nobody has named: one made by hand by its date and first words, one by
 * the keyboard shortcut or a program by that.
 * @param {LiveEntry} e @returns {string} */
export function liveTitle(e) {
	if (e.kind === 'diktat') return /* @wc-context: live_who */ /* @wc-include */ 'Dictation';
	if (e.kind !== 'dauer') return e.client?.replace(/^https?:\/\//, '') || /* @wc-include */ 'App';
	const at = new Date(e.started);
	const day = at.toLocaleDateString(getLocale(), { day: 'numeric', month: 'short', year: 'numeric' });
	const words = e.running ? '' : firstWords(e.preview ?? '');
	return `${day}, ${words || at.toLocaleTimeString(getLocale(), { hour: '2-digit', minute: '2-digit' })}`;
}

/** The beginning of a text as part of a name: up to the end of its first sentence, about 40 letters at most.
 * @param {string} s */
function firstWords(s) {
	const MOST = 40;
	const sentence = s.match(/^.{12,}?[.!?…](?=\s|$)/)?.[0] ?? s;
	let out = '';
	for (const w of sentence.split(/\s+/)) {
		if (out && out.length + w.length >= MOST) break;
		out += (out ? ' ' : '') + w;
	}
	return out.slice(0, MOST + 20).replace(/[\s.,;:!?…–-]+$/, '');
}

/** The name the list shows, from the one the server knows: a live recording has none, or that of its file, as long as nobody
 * gave it one.
 * @param {{ file: string, live?: LiveEntry }} r @param {string} title @returns {{ title: string, named: boolean }} */
export function titled(r, title) {
	const named = !!title && title !== r.file;
	return { title: named || !r.live ? title : liveTitle(r.live), named };
}

/** When a recording was made, in seconds: as the file itself says, else the earlier of created and
 * modified (a copied file is newly created, but not newly modified).
 * @param {Pick<Recording, 'media' | 'created' | 'added' | 'live'>} r */
export function madeAt(r) {
	if (r.live) return Date.parse(r.live.started) / 1000;
	const t = r.media?.recorded ? Date.parse(r.media.recorded) / 1000 : NaN;
	return isNaN(t) ? Math.min(r.created || r.added, r.added) : t;
}

/** The time a recording stands under in the list: one in a folder when it was made, one in Transcribe when it came
 * there, so that what was just added is on top; a live recording when it began.
 * @param {Omit<Recording, 'when'>} r */
const whenOf = (r) => (r.source === 'folder' || r.live ? madeAt(r) : Math.min(r.created || r.added, r.added));

/** Whether a recording belongs to a section; one in the trash only to 'trash'.
 * @param {Recording} r @param {string} section */
export const inSection = (r, section) =>
	section === 'trash'
		? r.hidden
		: !r.hidden && (section === 'all' || (section === 'live' && r.source === 'live') || (r.source === 'folder' && r.folder === section) || (section.startsWith('tag:') && r.tags.includes(section.slice(4))));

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

/** Why a job failed, in plain words: what the server could name; else a sentence that says as much as is known. What
 * the program itself said is in the job's log.
 * @param {Job} j */
export function reason(j) {
	if (j.errorMsg) return meldung(j.errorMsg, j.error ?? '');
	return BILD.test(j.audio) ? /* @wc-include */ 'Something went wrong while reading the text.' : /* @wc-include */ 'Something went wrong while transcribing.';
}

/** The section in the address of the library: 'all', 'live', 'trash', the path of a folder or 'tag:…'.
 * @param {URL} url */
export function sectionOf(url) {
	const s = url.searchParams.get('in') ?? 'all';
	return s === 'hidden' ? 'trash' : s; // what the trash was called before, in old bookmarks
}

/** @param {string} k @param {string} otherwise */
function choice(k, otherwise) {
	try {
		return localStorage.getItem('library:' + k) ?? otherwise;
	} catch {
		return otherwise;
	}
}
/** @param {string} k @param {string} v */
function choose(k, v) {
	try {
		localStorage.setItem('library:' + k, v);
	} catch {
		// without storage the choice lasts until the app closes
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
	recordings = $state.raw(null);
	/** @type {Job[]} */
	jobs = $state.raw(kept('auftraege') ?? []);
	/** the summaries being made or waiting @type {import('$lib/summary/summary.svelte.js').SummaryJob[]} */
	summaries = $state.raw([]);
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
	/** what the list is narrowed down to; it stays when one opens a recording and comes back */
	query = $state('');
	/** how the list is sorted @type {'date' | 'name' | 'length'} */
	sort = $state(/** @type {any} */ (choice('sort', 'date')));
	/** the preview beside the list is wanted; whether there is room for it, the list knows */
	preview = $state(choice('preview', 'off') === 'on');
	/** the file that was just added: the list goes there */
	added = $state('');
	/** the search over everything is open (SearchDialog.svelte) */
	searching = $state(false);
	/** counts how often the page one is on was opened again at the same place: it goes there once more */
	again = $state(0);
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
	/** the tags of the recordings that are not in the trash, in alphabetical order */
	tags = $derived([...new Set((this.recordings ?? []).filter((r) => !r.hidden).flatMap((r) => r.tags))].sort((a, b) => a.localeCompare(b, getLocale())));

	/** Whether the section still exists; true for as long as the server has not said.
	 * @param {string} section */
	exists(section) {
		if (['all', 'live', 'trash'].includes(section)) return true;
		if (section.startsWith('tag:')) return !this.recordingsLoaded || this.tags.includes(section.slice(4));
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

	/** @param {'date' | 'name' | 'length'} by */
	sortBy(by) {
		this.sort = by;
		choose('sort', by);
	}
	togglePreview() {
		this.preview = !this.preview;
		choose('preview', this.preview ? 'on' : 'off');
	}

	#probing = /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined);
	/** counts the requests for the list: an older one that arrives after a newer one no longer counts */
	#asked = 0;
	/** the list as the server gave it (its ETag); '' once something here differs from it */
	#tag = '';

	/** @param {Response} r */
	async #read(r) {
		/** @type {(Recording & Record<string, unknown>)[]} */
		const list = await r.json();
		return list.map(({ engines: _e, speakers: _s, events: _v, url: _u, ...a }) => /** @type {Recording} */ ({ ...a, ...titled(a, a.title), when: whenOf(a) }));
	}

	/** Shows the list as it was last, until the server has looked at every file. */
	async #loadLast() {
		try {
			const r = await fetch('/api/index?last');
			if (r.status !== 200) return;
			const list = await this.#read(r);
			if (this.recordings !== null) return;
			this.recordings = list;
			this.#tag = r.headers.get('ETag') ?? '';
		} catch {
			// then the list comes with the answer to the other question
		}
	}

	/** files that were just added, and until when they stand in the list without the server's word for it */
	#arrived = /** @type {Map<string, number>} */ (new Map());

	/** A file is in the library: it stands in the list at once, not only when the server has looked at
	 * every file again, which takes seconds in a big library while something is transcribed.
	 * @param {string} name @param {File} f */
	arrived(name, f) {
		if (!this.recordings || this.byName.has(name)) return;
		const stem = name.replace(/\.[^.]*$/, '');
		const now = Math.floor(Date.now() / 1000); // as the server says it, so that the order stays
		this.#arrived.set(name, now + 60);
		this.#tag = '';
		const image = BILD.test(name);
		this.recordings = [
			{ name, stem, title: stem, named: false, file: stem, tags: [], hidden: false, image, video: f.type.startsWith('video/'), added: now, created: now, when: now, size: f.size, source: 'upload' },
			...this.recordings
		];
	}
	/** The server's list, with what was added since it looked.
	 * @param {Recording[]} list */
	#withArrived(list) {
		if (!this.#arrived.size) return list;
		const there = new Set(list.map((r) => r.name));
		for (const [name, until] of this.#arrived) if (there.has(name) || until < Date.now() / 1000) this.#arrived.delete(name);
		const missing = (this.recordings ?? []).filter((r) => this.#arrived.has(r.name));
		return missing.length ? [...missing, ...list] : list;
	}

	/** the latest request for the list */
	#latest = { nr: 0, done: Promise.resolve() };

	/** Asks for the list. Resolves once there is one, also when a later request overtakes this one. */
	loadRecordings() {
		const nr = ++this.#asked;
		const done = this.#load(nr);
		this.#latest = { nr, done };
		return done;
	}
	/** @param {number} mine @returns {Promise<void>} */
	async #load(mine) {
		let probing = 0;
		try {
			const r = await fetch('/api/index', { headers: this.#tag ? { 'If-None-Match': this.#tag } : {} });
			if (!r.ok && r.status !== 304) throw new Error(r.statusText);
			probing = Number(r.headers.get('X-Probing')) || 0;
			const list = r.status === 304 ? null : await this.#read(r);
			if (mine !== this.#asked) return this.#latest.nr === mine ? undefined : this.#latest.done;
			if (list) {
				this.recordings = this.#withArrived(list);
				this.#tag = this.#arrived.size ? '' : (r.headers.get('ETag') ?? '');
			}
			this.recordingsLoaded = true;
		} catch {
			this.recordings ??= [];
			return;
		}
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

	/** how often the live recordings had changed when the server was asked last (internal/live: Changes) @type {number | undefined} */
	#live;
	#server = verbindung();
	/** a slow server is not asked a second time while the first question is open */
	loadJobs = einzeln(async () => {
		const before = this.active.length;
		try {
			const q = await getJSON('/api/queue', { signal: AbortSignal.timeout(8000) });
			this.jobs = q.jobs;
			this.summaries = q.summaries ?? [];
			keep('auftraege', q.jobs.map((/** @type {Job} */ j) => ({ ...j, log: null })));
			this.paused = !!q.paused;
			this.liveHolds = !!q.live;
			this.settingUp = !!q.setup;
			this.recording = q.recording ?? null;
			this.#server.ok();
			this.offline = false;
			// a live recording has begun, ended or gone, here or by the keyboard shortcut or a program
			if (this.#live !== undefined && this.#live !== q.liveChanges) this.loadRecordings();
			this.#live = q.liveChanges;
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

	/** Shows a change to recordings before the server lists it.
	 * @param {string[]} stems @param {Partial<Recording> | ((r: Recording) => Partial<Recording>)} change */
	patch(stems, change) {
		const of = new Set(stems);
		this.#tag = '';
		this.#asked++; // an answer that is on its way does not know of it yet
		this.recordings = (this.recordings ?? []).map((r) => (of.has(r.stem) ? { ...r, ...(typeof change === 'function' ? change(r) : change) } : r));
	}

	/** Changes many recordings in one request, shown at once.
	 * @param {Named[]} rs @param {Record<string, unknown>} change what POST /api/recordings takes
	 * @param {Partial<Recording> | ((r: Recording) => Partial<Recording>)} shown
	 * @returns {Promise<{ cancelled: string[] } | null>} null: it did not work, and the notice says why */
	async #change(rs, change, shown) {
		const stems = rs.map((r) => r.stem);
		this.patch(stems, shown);
		try {
			return await post('/api/recordings', { stems, ...change });
		} catch (e) {
			notice.fail(e);
			return null;
		} finally {
			this.refresh();
		}
	}

	/** Moves recordings to the trash; what is transcribed or waits among them is cancelled.
	 * @param {Named[]} rs */
	async trash(rs) {
		const now = Math.floor(Date.now() / 1000);
		const r = await this.#change(rs, { hidden: true }, { hidden: true, hiddenAt: now });
		if (!r) return;
		const title = rs[0].title;
		notice.say(
			rs.length === 1 ? /* @wc-include */ `“${title}” is in the trash.` : plural(rs.length, ['# file is in the trash.', '# files are in the trash.']),
			{ actions: [{ label: /* @wc-include */ 'Undo', run: () => this.restore(rs, r.cancelled) }] }
		);
	}

	/** Takes recordings out of the trash; again: those to transcribe again, because moving them there ended it.
	 * @param {Named[]} rs @param {string[]} [again] */
	async restore(rs, again = []) {
		if (!(await this.#change(rs, { hidden: false }, { hidden: false, hiddenAt: undefined }))) return;
		try {
			if (again.length) await erneut(again);
		} catch (e) {
			notice.fail(e);
			return;
		}
		if (again.length) this.loadJobs();
		const title = rs[0].title;
		notice.say(rs.length === 1 ? /* @wc-include */ `“${title}” is back in the library.` : plural(rs.length, ['# file is back in the library.', '# files are back in the library.']));
	}

	/** Deletes files of Transcribe's own data folder for good, with all there is of them.
	 * @param {Named[]} rs */
	async erase(rs) {
		try {
			/** @type {{ deleted: string[], busy: string[] }} */
			const r = await post('/api/delete', { names: rs.map((x) => x.name) });
			const title = rs[0].title;
			const n = r.deleted.length;
			if (r.busy.length) notice.say(plural(r.busy.length, ['# file is still being transcribed. Try again in a moment.', '# files are still being transcribed. Try again in a moment.']), { error: true });
			else notice.say(rs.length === 1 ? /* @wc-include */ `“${title}” has been deleted.` : plural(n, ['# file has been deleted.', '# files have been deleted.']));
			const gone = new Set(r.deleted);
			this.#tag = '';
			this.#asked++;
			this.recordings = (this.recordings ?? []).filter((x) => !gone.has(x.name));
		} catch (e) {
			notice.fail(e);
		}
		this.refresh();
	}

	/** Gives recordings more tags. Undo takes them away from those that did not have them before.
	 * @param {Recording[]} rs @param {string[]} tags */
	async tag(rs, tags) {
		const has = (/** @type {Recording} */ r, /** @type {string} */ t) => r.tags.some((o) => o.toLowerCase() === t.toLowerCase());
		const ok = await this.#change(rs, { addTags: tags }, (r) => ({ tags: [...r.tags, ...tags.filter((t) => !has(r, t))] }));
		if (!ok) return;
		const names = tags.join(', ');
		notice.say(/* @wc-include */ `${plural(rs.length, ['# file', '# files'])}: tagged ${names}.`, {
			actions: [
				{
					label: /* @wc-include */ 'Undo',
					run: async () => {
						for (const t of tags) {
							const without = rs.filter((r) => !has(r, t));
							if (without.length) await this.#change(without, { removeTags: [t] }, (r) => ({ tags: r.tags.filter((o) => o.toLowerCase() !== t.toLowerCase()) }));
						}
					}
				}
			]
		});
	}

	/** Whether a recording waits for someone to have it transcribed: images are only read on request, and of a live
	 * recording without a file there is nothing to transcribe.
	 * @param {Recording} r */
	todo(r) {
		return !r.summary && !r.image && hasFile(r) && !ACTIVE.includes(this.jobOf.get(r.name)?.status ?? '');
	}

	/** @param {Job} j @param {'cancel' | 'retry' | 'remove'} what */
	async act(j, what) {
		try {
			await post(`/api/queue/${j.id}/${what}`);
		} catch (e) {
			notice.fail(e);
		}
		this.loadJobs();
	}

	/** Cancels the transcription of files, or all of them.
	 * @param {string[]} [names] */
	async cancel(names) {
		try {
			await (names ? post('/api/queue/cancel', { audio: names }) : post('/api/queue/cancel-all'));
		} catch (e) {
			notice.fail(e);
		}
		this.loadJobs();
	}

	/** Asks regularly while the app is open; the frame starts it. Returns the clean-up. */
	start() {
		this.loadFolders();
		this.loadJobs();
		// away from the library the last list is enough, for the tags in the sidebar
		this.#loadLast().then(() => {
			if (!this.recordings) this.look();
		});
		try {
			localStorage.removeItem('bib:vorrat:aufnahmen'); // where the list was kept before the server did
		} catch {
			// no storage
		}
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
		const count = plural(n, ['one file', '# files']);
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
		notice.say(/* @wc-include */ `“${f.name}” is disconnected. Its files and their transcripts stay where they are.`);
	}
}

export const library = new Library();
