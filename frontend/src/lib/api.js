// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Zugriff auf die HTTP-API der EXE (internal/server) und was mehrere Seiten daran brauchen.

import { getLocale } from '$lib/moliri/i18n/locale.js';
import plural from '../locales/plural.js';
import { meldung } from './meldungen.js';

/** @param {string} url @param {RequestInit} [init] */
export async function getJSON(url, init) {
	const r = await fetch(url, init);
	if (!r.ok) {
		// not inside `throw`: wuchale does not look there
		const msg = r.statusText || /* @wc-include */ `Error ${r.status}`;
		throw new Error(msg);
	}
	return r.json();
}

/**
 * Für eine Abfrage, die eine Seite regelmäßig stellt: nie zweimal zugleich. Solange eine offen ist,
 * bekommt, wer sie wieder stellt, die offene. Sonst stauen sich bei einem beschäftigten Server die
 * Fragen, bis der Browser keine Verbindung mehr frei hat (er öffnet je Adresse nur sechs) und selbst
 * die kleinste nicht mehr durchkommt. Nach einer Änderung fragt die Seite f selbst, damit die Antwort
 * sie schon kennt.
 * @template {unknown[]} A @template R
 * @param {(...a: A) => Promise<R>} f
 * @returns {(...a: A) => Promise<R>}
 */
export function einzeln(f) {
	/** @type {Promise<R> | null} */
	let offen = null;
	return (...a) => (offen ??= f(...a).finally(() => (offen = null)));
}

/**
 * Ob Transcribe noch läuft, nach den Abfragen einer Seite. Nur was den Server gar nicht erreicht
 * (er läuft nicht mehr: der Browser bekommt keine Verbindung), zählt, und erst zweimal in Folge.
 * Eine Antwort, die nur lange braucht, zählt nicht: Ein Server, der gerade viel zu tun hat, läuft
 * noch. Erst wenn eine Minute lang gar keine kam, gilt er als fort.
 */
export function verbindung() {
	let fehlschlaege = 0;
	let antwort = Date.now();
	return {
		/** eine Antwort kam */
		ok() {
			fehlschlaege = 0;
			antwort = Date.now();
		},
		/** eine Abfrage ging schief; gibt zurück, ob die Seite „Keine Verbindung“ zeigen soll
		 * @param {unknown} e */
		fehler(e) {
			if (e instanceof TypeError) fehlschlaege++; // fetch: keine Verbindung zum Server
			else if (!(e instanceof DOMException)) this.ok(); // er antwortete, nur mit einem Fehler (nicht: abgebrochen)
			return fehlschlaege >= 2 || Date.now() - antwort > 60_000;
		}
	};
}

/**
 * Der Fehler, mit dem der Server ablehnt, in der Sprache der Oberfläche: msg ist seine Meldung
 * (internal/msg), error derselbe Text auf Deutsch (meldungen.js). Der Fehler trägt msg weiter, etwa
 * damit der Hinweis zu einem fehlenden Paket führen kann (notice.svelte.js).
 * @param {{ error?: string, msg?: import('./meldungen.js').Meldung }} j @param {Response} r
 */
export function serverFehler(j, r) {
	return Object.assign(new Error(meldung(j.msg, j.error || r.statusText)), { msg: j.msg });
}

/**
 * POST mit JSON; wirft mit der Meldung des Servers, wenn er ablehnt.
 * @param {string} url
 * @param {unknown} [body]
 * @param {RequestInit} [init] what else fetch is to know
 */
export async function post(url, body, init) {
	const r = await fetch(url, {
		...init,
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: body === undefined ? undefined : JSON.stringify(body)
	});
	const j = await r.json().catch(() => ({}));
	if (!r.ok || j.ok === false) throw serverFehler(j, r);
	return j;
}

/**
 * Lädt eine Datei nach audio/ hoch; gibt den Namen zurück, unter dem sie dort liegt.
 * @param {File} f
 * @returns {Promise<string>}
 */
export async function upload(f) {
	const r = await fetch(`/api/upload?name=${encodeURIComponent(f.name)}`, { method: 'POST', body: f });
	const j = await r.json().catch(() => ({}));
	if (!r.ok) throw serverFehler(j, r);
	return j.name;
}

/** Aufnahmen, die die App verarbeiten kann (wie internal/media.IsMedia) */
export const MEDIA = /\.(mp3|wav|m4a|ogg|opus|flac|aac|wma|mp4|m4v|mov|webm|mkv|avi)$/i;

/** Bilder, deren Text die App liest (wie internal/media.IsImage) */
export const BILD = /\.(jpe?g|png|tiff?|webp|bmp|gif)$/i;

/** Was die Bibliothek aufnimmt: Aufnahmen und Bilder (internal/media.InLibrary) */
export const inBibliothek = (/** @type {string} */ name) => MEDIA.test(name) || BILD.test(name);

/** Was der Dateidialog der Bibliothek anbietet */
export const ANNEHMEN = 'audio/*,video/*,image/*,.tif,.tiff';

/**
 * Wie ein Bild gelesen wird (jobs.OCROptions): engine eine id aus /api/image/engines, languages Modelle
 * mit + verbunden, layout auto, lines, block oder sparse; leer heißt die Vorgabe.
 * @typedef {{ engine?: string, languages?: string, layout?: string }} Lesen
 */

/**
 * Die Sprache, in der Bilder gelesen werden, solange niemand eine wählt: die der Oberfläche
 * (wie ocrLanguage in cmd/transcribe/ocr.go).
 */
export const lesesprache = () =>
	({ de: 'deu', en: 'eng', es: 'spa', fr: 'fra', ja: 'jpn', uk: 'ukr', el: 'ell' })[/** @type {string} */ (getLocale())] ?? 'eng';

/**
 * Reiht Bilder zum Lesen ihres Textes ein; ohne Optionen so, wie sie zuletzt gelesen wurden, sonst
 * mit den Vorgaben. Gibt die Zahl der neuen Aufträge zurück.
 * @param {string[]} namen
 * @param {Lesen} [lesen]
 * @returns {Promise<number>}
 */
export async function lesen(namen, lesen) {
	const r = await post('/api/queue/add', { audio: namen, ...(lesen ? { ocr: lesen } : {}) });
	return r.added;
}

/**
 * Die Optionen eines Auftrags, wie die Seiten sie zeigen: wie viele Sprecher ('' erkennt die App
 * selbst), welche Sprachen und, wenn beides eingerichtet ist, was erkennt. threads kommt aus den
 * Einstellungen und wird nicht gezeigt. engine: 'local' (die Modelle auf diesem Rechner) oder 'api'
 * (der Dienst aus den Einstellungen); fehlt es, gilt die Vorgabe aus den Einstellungen.
 * @typedef {{ speakers: string | number, language: string, threads?: string | number, engine?: string }} Optionen
 */

/**
 * Die frühere Voreinstellung legte nur die Zahl der Sprecher fest (pipeline/run.go: presets);
 * gespeicherte Vorgaben ohne Sprecherzahl bekommen sie daraus.
 * @param {string} preset @param {number} speakers
 */
export function sprecherAus(preset, speakers) {
	return speakers || ({ interview: 2, vortrag: 1 })[preset] || '';
}

/** Wo erkannt wird (Einstellungen, Erkennung): nur hier, nur extern oder beides */
export const ERKENNUNG = /** @type {const} */ (['local', 'api', 'both']);

/** Die beiden Wege zu erkennen, wie die Seiten sie nennen (getters: read in the interface language) */
export const ENGINES = /** @type {Record<string, string>} */ ({
	get local() {
		return /* @wc-include */ 'On this computer';
	},
	get api() {
		return /* @wc-include */ 'Via the API';
	}
});

/**
 * Die Vorgaben aus den Einstellungen als Startwerte für neue Aufträge, dazu, wo erkannt wird.
 * @returns {Promise<Optionen & { dropMode: string, erkennung: string }>}
 */
export async function vorgaben() {
	const p = await getJSON('/api/prefs');
	return {
		speakers: sprecherAus(p.preset, p.speakers),
		language: p.language,
		threads: p.threads,
		engine: p.fileEngine,
		dropMode: p.dropMode,
		erkennung: p.recognition
	};
}

/**
 * Reiht Aufnahmen ein, mit den Werten so, wie die alten Seiten sie schickten (Zahlen als Text,
 * leer heißt automatisch), und Bilder, deren Text mit ocr gelesen wird (ohne: wie zuletzt, sonst mit
 * den Vorgaben). Gibt die Zahl der neuen Aufträge zurück.
 * @param {string[]} audio
 * @param {Optionen} o
 * @param {Lesen} [ocr]
 * @returns {Promise<number>}
 */
export async function einreihen(audio, o, ocr) {
	const r = await post('/api/queue/add', auftrag(audio, o, ocr));
	return r.added;
}

/**
 * Transcribes (or reads) files again: with o and ocr, also when they wait or run already; without
 * either, with the options each had last. Returns how many wait now because of it.
 * @param {string[]} audio @param {Optionen} [o] @param {Lesen} [ocr]
 * @returns {Promise<number>}
 */
export async function erneut(audio, o, ocr) {
	const r = await post('/api/queue/again', o ? auftrag(audio, o, ocr) : { audio });
	return r.queued;
}

/** How images are read unless something else is chosen: by the engine that suits each, in the language
 * of the interface.
 * @returns {Lesen} */
export const leseweise = () => ({ engine: '', languages: lesesprache(), layout: 'auto' });

/** @param {string[]} audio @param {Optionen} o @param {Lesen} [ocr] */
function auftrag(audio, o, ocr) {
	ocr ??= audio.some((n) => BILD.test(n)) ? leseweise() : undefined;
	const text = (/** @type {unknown} */ v) => (v === null || v === undefined ? '' : String(v));
	return {
		audio,
		preset: 'auto',
		speakers: text(o.speakers),
		language: text(o.language).trim() || 'auto',
		threads: text(o.threads),
		engine: o.engine,
		// Bilder unter den Dateien werden damit gelesen; Aufnahmen achten nicht darauf
		...(ocr ? { ocr } : {})
	};
}

/**
 * Dauer als m:ss oder h:mm:ss.
 * @param {number} s Sekunden
 */
export function dauer(s) {
	s = Math.max(0, Math.round(s || 0));
	const mm = String(Math.floor(s / 60) % 60).padStart(2, '0');
	const ss = String(s % 60).padStart(2, '0');
	return s >= 3600 ? `${Math.floor(s / 3600)}:${mm}:${ss}` : `${Math.floor(s / 60)}:${ss}`;
}

/**
 * Größe einer Datei: 12,4 MB.
 * @param {number} b Bytes
 */
export function groesse(b) {
	if (b < 1000) return plural(b, ['# byte', '# bytes']);
	const [n, e] = b < 1e6 ? [b / 1e3, 'KB'] : b < 1e9 ? [b / 1e6, 'MB'] : [b / 1e9, 'GB'];
	return `${n.toLocaleString(getLocale(), { maximumFractionDigits: n < 10 ? 1 : 0 })} ${e}`;
}

/**
 * Name und Schlagworte einer Aufnahme (library.json); nur was angegeben ist, ändert sich. Ein leerer Name gibt ihr den Namen ihrer Datei zurück. Gibt den gespeicherten Stand zurück.
 * @param {string} stem
 * @param {{ title?: string, tags?: string[] }} was
 * @returns {Promise<{ title: string, tags: string[] }>}
 */
export async function beschriften(stem, was) {
	const { title, tags } = await post(`/api/recording?stem=${encodeURIComponent(stem)}`, was);
	return { title, tags };
}
