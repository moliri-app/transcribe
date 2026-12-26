// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Measures the library with a made-up folder of n files (big.mjs) in a headless browser: the numbers
// of docs/plan/ui-overhaul-plan.md, §3.4. About a minute for 5,000 files.
//   node measure.mjs [n]      (or: pnpm measure [n])
import { spawn } from 'node:child_process';
import { cpus } from 'node:os';
import { chromium } from '@playwright/test';
import { buildExe, startApp } from './app.mjs';

const n = Number(process.argv[2]) || 5000;
const app = await startApp({ exe: buildExe(), big: n });
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, locale: 'en-US' });
  page.setDefaultTimeout(60_000);
  const median = a => a.toSorted((x, y) => x - y)[a.length >> 1];
  const line = (what, ms) => console.log(`${what.padEnd(48)}${Math.round(ms).toString().padStart(7)} ms`);
  /** from the click until the page has painted what it waits for */
  const until = (act, ready) => page.evaluate(([a, r]) => new Promise(done => {
    const t = performance.now();
    const look = () => (new Function('return ' + r)() ? requestAnimationFrame(() => setTimeout(() => done(performance.now() - t))) : requestAnimationFrame(look));
    new Function(a)();
    look();
  }), [act, ready]);
  const index = async () => {
    const t = performance.now();
    await (await fetch(app.url + '/api/index')).arrayBuffer();
    return performance.now() - t;
  };

  line('GET /api/index, for the first time', await index());
  line('GET /api/index, again', median([await index(), await index(), await index()]));

  const search = async q => {
    const t = performance.now();
    await (await fetch(`${app.url}/api/search?q=${encodeURIComponent(q)}`)).arrayBuffer();
    return performance.now() - t;
  };
  line('GET /api/search, texts read for the first time', await search(''));
  const typed = [];
  for (const q of ['paper turned yellow', 'brandt', 'scan 6', 'e', 'nothing has this']) typed.push(await search(q), await search(q));
  line('GET /api/search, once warm', median(typed));
  line('GET /api/search, slowest', Math.max(...typed));

  await page.goto(app.url);
  await page.waitForSelector('[role=listitem]');
  await page.waitForTimeout(3000);
  const opened = [];
  for (let i = 0; i < 5; i++) {
    await page.goto('about:blank');
    await page.goto(app.url, { waitUntil: 'commit' });
    await page.waitForSelector('[role=listitem]');
    opened.push(await page.evaluate(() => new Promise(r => requestAnimationFrame(() => setTimeout(() => r(performance.now()))))));
  }
  line('Open the library, list visible', median(opened));
  await page.waitForTimeout(1500);

  const link = name => `[...document.querySelectorAll('nav a')].find(a => a.textContent.trim() === '${name}')`;
  const sizes = `document.querySelector('[role=listitem]')?.getAttribute('aria-setsize')`;
  const total = await page.evaluate(`Number(${sizes})`);
  const switched = [];
  for (let i = 0; i < 3; i++) {
    switched.push(await until(`${link('Downloads')}.click()`, `${sizes} === '${n}'`));
    switched.push(await until(`${link('All')}.click()`, `${sizes} === '${total}'`));
  }
  line('Switch section', median(switched));
  line('Switch section, slowest', Math.max(...switched));

  // scrolling: the longest a frame took while the list passes by
  line('Scroll through, longest frame', await page.evaluate(() => new Promise(done => {
    let last = performance.now(), worst = 0, k = 0;
    const step = () => {
      const now = performance.now();
      worst = Math.max(worst, now - last);
      last = now;
      if (++k > 120) return scrollTo(0, 0), done(worst);
      scrollBy(0, 1500);
      requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  })));
  console.log(`Rows in the page: ${await page.getByRole('listitem').count()} of ${total}`);

  const bar = `document.querySelector('[role=toolbar]')`;
  const button = name => `[...document.querySelectorAll('button')].find(b => b.textContent.trim() === '${name}')`;
  const selected = [], gone = [], back = [], server = [];
  for (let i = 0; i < 3; i++) {
    selected.push(await until(`document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', ctrlKey: true, bubbles: true }))`, bar));
    for (const [name, ready, into] of [['Move to trash', `!document.querySelector('[role=listitem]')`, gone], ['Undo', sizes, back]]) {
      await page.waitForFunction(`!!${button(name)}`);
      const answered = page.waitForResponse(r => r.url().endsWith('/api/recordings'));
      const t = performance.now();
      into.push(await until(`${button(name)}.click()`, ready));
      await answered;
      server.push(performance.now() - t);
    }
    await page.waitForTimeout(1000);
  }
  line('Select all', median(selected));
  line('Move all to the trash, shown', median(gone));
  line('Undo, shown', median(back));
  line('Trash and undo, done on the server', median(server));
  line('Trash and undo, slowest', Math.max(...server));

  // the computer busy with something else: a program per core that counts, for 20 s at most
  const busy = cpus().map(() => spawn(process.execPath, ['-e', 'const t = Date.now(); while (Date.now() - t < 20000);'], { windowsHide: true }));
  await new Promise(r => setTimeout(r, 1500));
  const slow = [];
  for (let i = 0; i < 5; i++) slow.push(await index());
  busy.forEach(b => b.kill());
  line('GET /api/index, every core busy', median(slow));
  line('GET /api/index, every core busy, slowest', Math.max(...slow));
} finally {
  await browser.close();
  await app.stop();
}
