// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// The made-up big library: a connected folder of thousands of mixed files (a downloads folder of
// scans and photos with some recordings among them), to try and to measure the library on. The
// recordings bring made-up transcripts along, as files next to them.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, readdirSync } from 'node:fs';
import { utimes, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const here = import.meta.dirname;
const pages = join(here, '..', 'testdata', 'ocr');
// the small pictures are made once and kept beside the EXE
const pictures = join(here, '.bin', 'big-pictures');
const DAY = 864e5;

function ffmpeg(...args) {
  const r = spawnSync('ffmpeg', ['-v', 'error', '-y', ...args], { stdio: ['ignore', 'ignore', 'inherit'] });
  if (r.status !== 0) throw new Error('ffmpeg ist fehlgeschlagen');
}

// Small pictures: scans of the OCR test pages, and coloured ones that stand for photos.
function makePictures() {
  if (existsSync(join(pictures, 'photo9.jpg'))) return;
  mkdirSync(pictures, { recursive: true });
  readdirSync(pages).filter(f => f.endsWith('.jpg')).forEach((f, i) =>
    ffmpeg('-i', join(pages, f), '-vf', 'scale=320:-2', '-q:v', '8', join(pictures, `scan${i}.jpg`)));
  ['c9b79c', '8aa4a8', 'd98e73', '6b8e6e', '9a8bb0', 'e0c56e', '5d7b93', 'b0736a', 'a3b88c', '7d6b5d'].forEach((h, i) =>
    ffmpeg('-f', 'lavfi', '-i', `gradients=s=320x240:c0=0x${h}:c1=0xf4efe6:x0=0:y0=0:x1=320:y1=240:n=2:d=1`, '-frames:v', '1', '-q:v', '8', join(pictures, `photo${i}.jpg`)));
}

const SAID = [
  'Then we hung the sheets in the loft, and nobody was allowed to open the windows before noon.',
  'My father knew every machine by its sound.',
  'The water had to be soft, otherwise the paper turned yellow.',
  'How many people worked in the hall at that time?',
  'About forty, and in winter a few more.',
  'We kept the pattern books, they are still in the archive.',
  'The strike lasted three weeks, and then everything went on as before.',
  'You could smell the size on your clothes for days.',
];

function transcript(audio, duration, rnd) {
  const segments = [];
  const words = [];
  for (let t = 0.5; t < duration - 4; ) {
    const speaker = segments.length % 2;
    const text = SAID[Math.floor(rnd() * SAID.length)];
    const own = text.split(' ').map((w, i) => ({ w, start: +(t + i * 0.3).toFixed(3), end: +(t + i * 0.3 + 0.28).toFixed(3), p: 1, speaker }));
    segments.push({ start: own[0].start, end: own.at(-1).end, speaker, text, words: own });
    words.push(...own);
    t = own.at(-1).end + 0.5;
  }
  const speakers = { 0: { name: 'Lindner' }, 1: { name: 'Brandt' } };
  const final = { annotated: false, audio, duration, edited_words: 0, engine: '★ Ergebnis', events: [], language: 'en', preset: 'auto', segments, speakers, words };
  return { format: 'transcribe-by-moliri', version: 1, audio, saved: new Date().toISOString(), final, machine: { ...final, events: [] } };
}

/**
 * Fills folder with n files (60 recordings among 5,000), the same ones on every call.
 * recording: an audio file that all recordings are copies of; its length in seconds.
 */
export async function makeBigFolder(folder, n, recording, duration) {
  makePictures();
  mkdirSync(folder, { recursive: true });
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  const pick = a => a[Math.floor(rnd() * a.length)];
  const shots = readdirSync(pictures).map(f => ({ scan: f.startsWith('scan'), bytes: readFileSync(join(pictures, f)) }));
  const sound = readFileSync(recording);
  const names = {
    scan: ['Letter', 'Index card', 'Label', 'Newspaper page', 'Inventory page', 'Scan', 'Receipt', 'Programme'],
    photo: ['IMG', 'DSC', 'Photo', 'Exhibition room', 'Screenshot', 'Banner', 'Header', 'Product'],
  };
  const talks = ['Interview Brandt', 'Interview Okafor', 'Guided tour', 'Voice message', 'Workshop notes', 'Radio feature', 'Oral history, tape', 'Phone call', 'Lecture', 'Panel discussion'];
  const used = new Set();
  const unique = name => {
    let k = name;
    for (let i = 2; used.has(k.toLowerCase()); i++) k = `${name} ${i}`;
    used.add(k.toLowerCase());
    return k;
  };
  const now = Date.now();
  const files = [];
  const talksAt = Math.max(1, Math.round(n / (n >= 60 ? 60 * n / 5000 : 1)));
  for (let i = 0; i < n; i++) {
    const when = now - DAY * (0.1 + 0.4 * rnd() + 1000 * rnd() ** 2.2); // three years, more of them lately
    if (i % talksAt === 1) {
      const name = unique(pick(talks)) + '.mp3';
      files.push([name, sound, when]);
      if (rnd() < 0.75) files.push([name + '.transcribe.json', JSON.stringify(transcript(name, duration, rnd)), when]);
      continue;
    }
    const p = pick(shots);
    const base = pick(names[p.scan ? 'scan' : 'photo']);
    files.push([unique(['IMG', 'DSC'].includes(base) ? `${base}_${1000 + Math.floor(rnd() * 8999)}` : `${base} ${1 + Math.floor(rnd() * 900)}`) + '.jpg', p.bytes, when]);
  }
  let next = 0;
  await Promise.all(Array.from({ length: 32 }, async () => {
    while (next < files.length) {
      const [name, bytes, when] = files[next++];
      const file = join(folder, name);
      await writeFile(file, bytes);
      await utimes(file, when / 1000, when / 1000);
    }
  }));
}
