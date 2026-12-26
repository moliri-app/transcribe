// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Starts the app with the test data, opens a page in Chromium, takes a screenshot and stops everything again.
// Works from any folder; prints the path of the screenshot.
//   node e2e/look.mjs                              (the library)
//   node e2e/look.mjs "/?in=live" --lang en        (another page, another interface language; German if not said)
//   node e2e/look.mjs /settings --dev              (through Vite: shows frontend/src as it is, without pnpm build)
//   node e2e/look.mjs / --click "Ordner verbinden" (clicks first; may be repeated, one after the other)
//   node e2e/look.mjs / --url http://localhost:31765   (an app that runs already; starts none, and leaves it running)
//   --size 1440x900   the window;   --out <file>   instead of _shots/look-<time>-<page>.png
//
// --click takes the accessible name of a control (e2e/README.md lists them). If there is none of that name, the
// script prints the roles and names on the page, still takes the screenshot and ends with exit code 1.
//
// For a longer script of your own, in this folder (Playwright is installed here):
//   import { openApp, settled } from './look.mjs';
//   const { browser, page, url, dataDir, stop } = await openApp({ path: '/?in=live', dev: true });
//   try {
//     await page.getByRole('button', { name: 'Aufnehmen' }).click();
//     await settled(page);
//     await page.screenshot({ path: '../_shots/x.png' });
//   } finally { await stop(); }
import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, readdirSync, realpathSync, rmSync, statSync, utimesSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';
import { ROOT, buildExe, freePort, startApp } from './app.mjs';

const FRONTEND = join(ROOT, 'frontend');
const win = process.platform === 'win32';
/** how long an action (a click, a locator) may take: a wrong name should fail soon */
const ACTION_TIMEOUT = 5000;
/** the roles --click looks for, and the ones listed when it finds nothing */
const CONTROLS = ['button', 'link', 'menuitem', 'menuitemradio', 'menuitemcheckbox', 'tab', 'checkbox', 'switch', 'radio', 'combobox', 'option', 'searchbox', 'textbox', 'slider'];
const SIGNALS = ['SIGINT', 'SIGTERM', 'SIGHUP'];

// ---- starting and stopping ----

/**
 * Opens the app in Chromium. Always call stop() at the end (try/finally); if the script dies before
 * that, the processes and the copy of the test data are removed all the same.
 * path: the page to open. lang: the interface language, as the browser asks for it.
 * size: the window. dev: open it through Vite, which serves frontend/src without a build.
 * url: an app that runs already; none is started, dataDir is then undefined.
 * Everything else goes to startApp (app.mjs): missing, api, big, env, live …
 * Returns { browser, page, url, dataDir, stop }; with dev, url is Vite's.
 */
export async function openApp({ path = '/', lang = 'de', size = { width: 1440, height: 900 }, dev = false, url, ...appOptions } = {}) {
  const chromium = await loadChromium();
  let app, vite, browser, stopped, starting, interrupted = false;

  const stop = () => stopped ??= (async () => {
    try { await browser?.close(); } catch {}
    vite?.kill();
    await app?.stop();
    process.off('exit', killNow);
    for (const s of SIGNALS) process.off(s, onSignal);
  })();
  // An 'exit' handler can only do what is synchronous: kill, then remove the copy.
  const killNow = () => {
    vite?.kill();
    if (!app) return;
    app.stop(); // kills at once, but would remove the copy only later
    try { rmSync(app.home ?? app.dataDir, { recursive: true, force: true, maxRetries: 20, retryDelay: 150 }); } catch {}
  };
  const onSignal = async () => {
    interrupted = true;
    await starting?.catch(() => {}); // what is only just starting cannot be stopped yet
    await stop();
    process.exit(130);
  };
  const started = async promise => {
    starting = promise;
    await promise;
    if (interrupted) throw new Error('interrupted');
  };
  process.on('exit', killNow);
  for (const s of SIGNALS) process.on(s, onSignal);

  try {
    let address = url?.replace(/\/+$/, '');
    if (!address) {
      const exe = buildExe();
      if (!dev) warnIfStale();
      await started(startApp({ exe, live: true, ...appOptions }).then(a => { app = a; }));
      address = app.url;
    }
    if (dev) {
      await started(startVite(address).then(v => { vite = v; }));
      address = vite.url;
    }
    browser = await chromium.launch({
      // as in playwright.config.ts; the signals are handled above
      args: ['--autoplay-policy=no-user-gesture-required', '--disable-audio-output'],
      handleSIGINT: false, handleSIGTERM: false, handleSIGHUP: false,
    }).catch(err => {
      throw /Executable doesn't exist/.test(err.message) ? new Error('Chromium is missing: run `pnpm exec playwright install chromium` in e2e/') : err;
    });
    const page = await browser.newPage({ locale: lang, viewport: size, acceptDownloads: true });
    page.setDefaultTimeout(ACTION_TIMEOUT);
    page.setDefaultNavigationTimeout(dev ? 120_000 : 20_000); // Vite compiles the first page while it loads
    page.on('pageerror', err => console.error(`Error in the page: ${err.message}`));
    await watch(page);
    await page.goto(new URL(path, address + '/').href);
    await settled(page, dev ? 60_000 : undefined);
    return { browser, page, url: address, dataDir: app?.dataDir, stop };
  } catch (err) {
    await stop();
    throw err;
  }
}

// Loaded only here: importing this file starts nothing and needs no installed Playwright.
async function loadChromium() {
  try { return (await import('@playwright/test')).chromium; }
  catch (err) {
    if (err.code === 'ERR_MODULE_NOT_FOUND') throw new Error('Playwright is missing: run `pnpm install` in e2e/');
    throw err;
  }
}

/** Starts Vite in frontend/ in front of the app at that address; resolves once Vite has named its own. */
async function startVite(appUrl) {
  const bin = join(FRONTEND, 'node_modules', 'vite', 'bin', 'vite.js');
  if (!existsSync(bin)) throw new Error('Vite is missing: run `pnpm install` in frontend/');
  // what `pnpm dev` does first (predev)
  const licenses = spawnSync(process.execPath, ['scripts/generate-licenses.mjs'], { cwd: FRONTEND, encoding: 'utf8', windowsHide: true });
  if (licenses.status !== 0) throw new Error(`frontend/scripts/generate-licenses.mjs failed:\n${licenses.stdout}${licenses.stderr}`);
  // A port of its own on 127.0.0.1: on the usual 5173 the Vite of another checkout may answer.
  const child = spawn(process.execPath, [bin, 'dev', '--host', '127.0.0.1', '--port', String(await freePort()), '--strictPort'], {
    cwd: FRONTEND, windowsHide: true, detached: !win, stdio: ['ignore', 'pipe', 'pipe'],
    env: { ...process.env, TRANSCRIBE_URL: appUrl, NO_COLOR: '1', FORCE_COLOR: undefined },
  });
  // with its children (esbuild)
  const kill = () => {
    if (child.exitCode !== null || child.signalCode !== null) return;
    if (win) spawnSync('taskkill', ['/pid', String(child.pid), '/T', '/F'], { stdio: 'ignore' });
    else try { process.kill(-child.pid, 'SIGKILL'); } catch {}
  };
  let output = '';
  const putBack = keepFiles(join(FRONTEND, 'src', 'locales'), /\.js$/);
  try {
    const url = await new Promise((done, reject) => {
      // long: with every core busy Vite takes over a minute; if it fails, it ends at once (exit, below)
      const timer = setTimeout(() => reject(new Error('Vite named no address within 3 min:\n' + output)), 180_000);
      const read = chunk => {
        output += chunk;
        const m = /http:\/\/127\.0\.0\.1:\d+/.exec(output.replace(/\x1b\[[0-9;]*m/g, ''));
        if (m) { clearTimeout(timer); done(m[0]); }
      };
      child.stdout.setEncoding('utf8').on('data', read);
      child.stderr.setEncoding('utf8').on('data', read);
      child.once('error', err => { clearTimeout(timer); reject(err); });
      child.once('exit', code => { clearTimeout(timer); reject(new Error(`Vite ended (${code}):\n${output}`)); });
    });
    return { url, kill };
  } catch (err) {
    kill();
    throw err;
  } finally {
    putBack();
  }
}

// wuchale writes its loaders and plural.js anew whenever Vite starts, over the committed ones (plural.js is
// changed by hand). Looking must not change the checkout: returns a function that puts back what was rewritten.
function keepFiles(dir, which) {
  const before = readdirSync(dir).filter(f => which.test(f)).map(f => join(dir, f))
    .map(file => ({ file, content: readFileSync(file), mtimeMs: statSync(file).mtimeMs }));
  return () => {
    for (const { file, content, mtimeMs } of before) {
      if (statSync(file, { throwIfNoEntry: false })?.mtimeMs === mtimeMs) continue;
      writeFileSync(file, content);
      utimesSync(file, mtimeMs / 1000, mtimeMs / 1000); // or warnIfStale would take it for a change
    }
  };
}

/** The EXE shows web/dist as it was at the last `pnpm build`: says so if frontend/src has changed since. */
function warnIfStale() {
  if (process.env.TRANSCRIBE_EXE) return; // brings its own pages
  const built = join(ROOT, 'web', 'dist', 'index.html');
  const how = 'run `pnpm build` in frontend/ first, or use --dev';
  if (!existsSync(built)) return console.error(`The interface has not been built (web/dist): ${how}.`);
  const since = statSync(built).mtimeMs;
  const src = join(FRONTEND, 'src');
  // not what the build and Vite write there themselves (frontend/.gitignore)
  const generated = /^lib\/generated\/|^locales\/(\.wuchale\/|.*\.po\.)/;
  let last = { mtimeMs: since };
  for (const f of readdirSync(src, { recursive: true }).map(f => f.replaceAll('\\', '/'))) {
    if (generated.test(f)) continue;
    const s = statSync(join(src, f), { throwIfNoEntry: false });
    if (s?.isFile() && s.mtimeMs > last.mtimeMs) last = { file: f, mtimeMs: s.mtimeMs };
  }
  if (last.file) console.error(`This shows an older interface: frontend/src/${last.file} is newer than web/dist; ${how}.`);
}

// ---- the page ----

const requests = new WeakMap();

// Notes what settled() needs: the requests under way and the last change of the page.
async function watch(page) {
  const open = new Set();
  requests.set(page, open);
  let leaving = false;
  page.on('request', r => {
    if (r.isNavigationRequest() && r.frame() === page.mainFrame()) leaving = true;
    // sounds and event streams stay open for as long as the page does
    if (!['eventsource', 'media', 'websocket'].includes(r.resourceType())) open.add(r);
  });
  page.on('requestfinished', r => open.delete(r));
  page.on('requestfailed', r => open.delete(r));
  // a new document (Vite reloads the first page once) drops the requests of the old one without a word;
  // the app's own navigation comes without a request and keeps them
  page.on('framenavigated', f => { if (leaving && f === page.mainFrame()) { leaving = false; open.clear(); } });
  await page.addInitScript(() => {
    window.__changed = performance.now();
    new MutationObserver(() => { window.__changed = performance.now(); })
      .observe(document, { subtree: true, childList: true, characterData: true, attributes: true });
  });
}

/** Waits until the page of openApp shows something and has stopped loading and changing for half a second. */
export async function settled(page, timeout = 10_000) {
  const open = requests.get(page);
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    const quiet = await page.evaluate(() => !!document.body?.innerText.trim() && performance.now() - window.__changed > 500)
      .catch(() => false); // it was just navigating
    if (quiet && !open?.size) return true;
    await new Promise(r => setTimeout(r, 100));
  }
  console.error(`The page was still loading or changing after ${timeout / 1000} s.`);
  return false;
}

/** Clicks the control with that accessible name: the exact one if there is one, else one that contains it. */
async function clickByName(page, name) {
  const named = exact => CONTROLS.map(role => page.getByRole(role, { name, exact })).reduce((a, b) => a.or(b)).filter({ visible: true });
  await named(false).first().waitFor();
  const target = await named(true).count() ? named(true) : named(false);
  const n = await target.count();
  if (n > 1) console.error(`"${name}" fits ${n} controls; clicked the first.`);
  await target.first().click();
}

/** The roles and names of the controls on the page, one per line, taken from Playwright's ariaSnapshot(). */
async function controls(page) {
  // lines such as: - button "Name" [disabled]   - 'link "a: b"':   - textbox "Name": text
  const line = /^\s*- '?([a-z]+) ("(?:[^"\\]|\\.)*"(?: \[[^\]]*\])*)/;
  const found = (await page.locator('body').ariaSnapshot()).split('\n')
    .map(l => line.exec(l))
    .filter(m => m && CONTROLS.includes(m[1]))
    .map(m => `  ${m[1]} ${m[2]}`);
  return [...new Set(found)].join('\n') || '  (none)';
}

// ---- the command ----

const USAGE = 'node e2e/look.mjs [path] [--dev] [--url <address>] [--lang de] [--size 1440x900] [--click "<name>"]… [--out <file>]';

function readArgs(argv) {
  const { values, positionals } = parseArgs({
    args: argv, allowPositionals: true,
    options: {
      dev: { type: 'boolean' }, url: { type: 'string' }, lang: { type: 'string', default: 'de' },
      size: { type: 'string', default: '1440x900' }, click: { type: 'string', multiple: true, default: [] },
      out: { type: 'string' }, help: { type: 'boolean', short: 'h' },
    },
  });
  if (positionals.length > 1) throw new Error(`One page at a time, not ${positionals.length}: ${positionals.join(' ')}`);
  const size = /^(\d+)x(\d+)$/.exec(values.size);
  if (!size) throw new Error(`--size takes <width>x<height>, not ${values.size}`);
  const langs = readdirSync(join(FRONTEND, 'src', 'locales')).filter(f => f.endsWith('.po')).map(f => f.slice(0, -3));
  if (!langs.includes(values.lang)) throw new Error(`--lang takes one of ${langs.join(', ')}, not ${values.lang}`);
  if (values.url !== undefined && !/^https?:\/\//.test(values.url)) throw new Error(`--url takes an address such as http://localhost:31765, not ${values.url}`);
  return { ...values, path: pagePath(positionals[0] ?? '/'), size: { width: Number(size[1]), height: Number(size[2]) } };
}

// Git Bash turns an argument like /settings into C:/Program Files/Git/settings before node sees it.
function pagePath(arg) {
  if (win && process.env.MSYSTEM && /^[a-z]:[\\/]/i.test(arg)) {
    const root = spawnSync('cygpath', ['-m', '/'], { encoding: 'utf8' }).stdout?.trim().replace(/\/$/, '');
    if (root && arg.toLowerCase().startsWith(root.toLowerCase())) arg = arg.slice(root.length);
  }
  return arg.startsWith('/') ? arg : '/' + arg;
}

function defaultOut(path) {
  const now = new Date();
  const time = new Date(now - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 19).replace('T', '-').replaceAll(':', '');
  const name = path.replace(/[^\p{L}\p{N}]+/gu, '-').replace(/^-|-$/g, '').slice(0, 60) || 'library';
  return join(ROOT, '_shots', `look-${time}-${name}.png`);
}

async function main() {
  let args;
  try { args = readArgs(process.argv.slice(2)); }
  catch (err) { console.error(`${err.message}\n${USAGE}`); return 2; }
  if (args.help) { console.log(USAGE); return 0; }

  const { path, lang, size, dev, url } = args;
  const { page, stop } = await openApp({ path, lang, size, dev, url });
  try {
    let failed = false;
    for (const name of args.click) {
      try {
        await clickByName(page, name);
        await settled(page);
      } catch (err) {
        const why = err.name === 'TimeoutError' ? `within ${ACTION_TIMEOUT / 1000} s` : `(${err.message.split('\n')[0]})`;
        console.error(`Could not click "${name}" ${why}. On the page are:\n${await controls(page)}`);
        failed = true;
        break;
      }
    }
    const out = args.out ? resolve(args.out) : defaultOut(path);
    mkdirSync(dirname(out), { recursive: true });
    await page.screenshot({ path: out, animations: 'disabled' });
    console.log(out);
    return failed ? 1 : 0;
  } finally {
    await stop();
  }
}

// run as a command, not imported
if (process.argv[1] && existsSync(process.argv[1]) && realpathSync(process.argv[1]) === realpathSync(fileURLToPath(import.meta.url))) {
  try { process.exitCode = await main(); }
  catch (err) { console.error(err.message); process.exitCode = 1; }
}
