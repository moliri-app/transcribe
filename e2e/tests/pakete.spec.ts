// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import type { Page } from '@playwright/test';
import { startApp } from '../app.mjs';
import { startDownloads } from '../downloads.mjs';
import { choose, expect, notice, row as recording, sidebar, test } from './fixtures';

// What the app downloads: the first start, which asks for it, and the packages of Einstellungen ›
// Modelle. The app is offline here, so every download fails at once, except where a stand-in for the
// download servers answers (downloads.mjs).

/** the row of a package in the settings */
const row = (page: Page, name: string) => page.getByRole('list', { name: 'Modelle' }).getByRole('listitem', { name, exact: true });

/** a graphics card the app can set up, wherever the tests run */
const CARD = { present: true, supported: true, ready: false, name: 'NVIDIA Testkarte', memoryMB: 8192, driver: '596.08', cudaMajor: 13, missing: ['cudnn64_9.dll'], fetch: 432954318 };
const withCard = (page: Page, offer: boolean) =>
  page.route('**/api/gpu', r => r.fulfill({ json: { gpu: offer ? CARD : { present: false }, installed: false, accel: 'cpu', active: 'cpu', restartNeeded: false, offer } }));

test.describe('erster Start', () => {
  test.use({ appOptions: { missing: ['all'] } });

  test('fragt, was geladen werden soll, mit Größe, Grafikkarte und den Bedingungen von NVIDIA', async ({ page }) => {
    await withCard(page, true);
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: 'Willkommen bei Transcribe' })).toBeVisible();
    const speech = page.getByRole('checkbox', { name: /^Spracherkennung .* GB$/ });
    const images = page.getByRole('checkbox', { name: /^Text in Bildern .* MB$/ });
    const card = page.getByRole('checkbox', { name: /^Grafikkarte .*NVIDIA Testkarte/ });
    for (const box of [speech, images, card]) await expect(box).toBeChecked();
    // nothing is fetched before one says so
    expect((await (await page.request.get('/api/packages')).json()).packages.some((p: any) => ['loading', 'waiting', 'error'].includes(p.state))).toBe(false);

    const terms = page.getByText('stimmst du den Lizenzbedingungen von NVIDIA zu');
    await expect(terms.getByRole('link', { name: 'CUDA Toolkit' })).toBeVisible();
    await expect(terms.getByRole('link', { name: 'cuDNN' })).toBeVisible();
    await card.uncheck();
    await expect(terms).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^1,1 GB herunterladen$/ })).toBeVisible();
    await speech.uncheck();
    await images.uncheck();
    await expect(page.getByRole('button', { name: 'Ohne Download weiter' })).toBeVisible();
  });

  test('danach steht die Bibliothek da; ein gescheiterter Download steht in der Seitenleiste', async ({ page }) => {
    await withCard(page, false);
    await page.goto('/');
    const asked = page.waitForRequest('**/api/packages/first');
    await page.getByRole('button', { name: /GB herunterladen$/ }).click();
    expect((await asked).postDataJSON()).toEqual({ packages: ['speech', 'images'], gpu: false });
    await expect(page.getByRole('heading', { level: 1, name: 'Alle' })).toBeVisible();
    const failed = sidebar(page).getByRole('link', { name: 'Download fehlgeschlagen: Spracherkennung' });
    await expect(failed).toBeVisible({ timeout: 15_000 });
    // it does not ask a second time
    await page.reload();
    await expect(page.getByRole('heading', { level: 1, name: 'Alle' })).toBeVisible();
  });

  test('ohne das Paket bietet ein Auftrag seinen Download an', async ({ page }) => {
    await withCard(page, false);
    await page.goto('/');
    await page.getByRole('checkbox', { name: /^Spracherkennung/ }).uncheck();
    await page.getByRole('checkbox', { name: /^Text in Bildern/ }).uncheck();
    await page.getByRole('button', { name: 'Ohne Download weiter' }).click();
    await choose(page, 'Neue Aufnahme', 'Transkribieren');
    await expect(recording(page, 'Neue Aufnahme')).toContainText('Das Paket „Spracherkennung“ ist nicht heruntergeladen', { timeout: 15_000 });
    // the page of the recording says the same and offers the download
    await recording(page, 'Neue Aufnahme').getByRole('link').click();
    await expect(page.getByRole('alert')).toContainText('Das Paket „Spracherkennung“ ist nicht heruntergeladen');
    const asked = page.waitForRequest('**/api/packages/download');
    await page.getByRole('main').getByRole('button', { name: /^Spracherkennung herunterladen/ }).click();
    expect((await asked).postDataJSON()).toEqual({ id: 'speech' });
  });

  test('was man hinzufügt, bevor alles da ist, wartet und sagt es', async ({ page }) => {
    await withCard(page, false);
    // still downloading: the server holds the jobs, as after the answer to the first start
    await page.route('**/api/queue', async r => {
      const a = await r.fetch();
      await r.fulfill({ response: a, json: { ...(await a.json()), setup: true } });
    });
    await page.goto('/');
    await page.getByRole('checkbox', { name: /^Spracherkennung/ }).uncheck();
    await page.getByRole('checkbox', { name: /^Text in Bildern/ }).uncheck();
    await page.getByRole('button', { name: 'Ohne Download weiter' }).click();
    await choose(page, 'Neue Aufnahme', 'Transkribieren');
    await expect(notice(page)).toContainText('„Neue Aufnahme“ startet, sobald der Download fertig ist.');
  });
});

test.describe('Einstellungen › Modelle', () => {
  test('ein Paket entfernen: sagt, was dann nicht mehr geht, und lädt es nicht von selbst wieder', async ({ page, app }) => {
    const model = join(app.dataDir, 'models', 'silero_vad.onnx');
    writeFileSync(model, Buffer.alloc(3_000_000));
    await page.goto('/settings#modelle');
    await expect(page.getByText(/frei auf diesem Datenträger$/)).toBeVisible();
    const speech = row(page, 'Spracherkennung');
    await expect(speech).toContainText('Bereit');
    await expect(speech).toContainText('3 MB');

    await speech.getByRole('button', { name: 'Spracherkennung entfernen' }).click();
    const ask = page.getByRole('dialog');
    await expect(ask).toContainText('lassen sich dann nicht mehr transkribieren');
    await ask.getByRole('button', { name: 'Behalten' }).click();
    expect(existsSync(model)).toBe(true);

    await speech.getByRole('button', { name: 'Spracherkennung entfernen' }).click();
    await ask.getByRole('button', { name: 'Entfernen', exact: true }).click();
    await expect(speech).toContainText('Nicht heruntergeladen');
    expect(existsSync(model)).toBe(false);
    expect(app.json('settings.json').packagesOff).toEqual(['speech']);
    // the transcripts stay
    expect(app.json('results/_queue.json').jobs.length).toBeGreaterThan(0);
    expect(existsSync(join(app.dataDir, 'results', 'Papierfabrik Interview', '_final.json'))).toBe(true);
    await expect(speech.getByRole('button', { name: 'Spracherkennung herunterladen' })).toBeVisible();
  });

  test('Teile, Pfade und die Wahl des Modells stehen unter „Details“', async ({ page, app }) => {
    await page.goto('/settings#modelle');
    const speech = row(page, 'Spracherkennung');
    const parakeet = speech.getByText('Spracherkennung (Parakeet v3)', { exact: true });
    await expect(speech).toContainText('Bereit');
    await expect(parakeet).toBeHidden();
    await speech.getByText(/^Details/).click();
    const parts = speech.getByRole('list', { name: 'Teile von Spracherkennung' });
    for (const label of ['Erkennungs-Laufzeit (sherpa-onnx)', 'Spracherkennung (Parakeet v3)', 'Sprechertrennung (pyannote)']) {
      await expect(parts.getByText(label, { exact: true })).toBeVisible();
    }
    await expect(parts.getByText(join(app.dataDir, 'models', 'silero_vad.onnx'), { exact: true })).toBeVisible();
    // Whisper turbo only comes when a recording needs it, or when one asks for it here
    const turbo = parts.getByRole('listitem').filter({ hasText: 'Fremdsprachen (Whisper turbo)' });
    await expect(turbo).toContainText('nicht heruntergeladen');
    await expect(turbo.getByRole('button', { name: 'Fremdsprachen (Whisper turbo) herunterladen' })).toBeVisible();

    const images = row(page, 'Text in Bildern');
    await images.getByText(/^Details/).click();
    const model = images.getByRole('combobox', { name: 'Modell für Druck und Fotos' });
    await model.selectOption({ index: 1 });
    await expect.poll(() => app.json('settings.json').ocrModel).toBeTruthy();
  });

  test('gelesen wird automatisch, eine andere Erkennung lässt sich wählen', async ({ page, app }) => {
    await page.goto('/settings#ocr');
    const engine = page.getByRole('combobox', { name: 'Lesen mit' });
    await expect(engine).toHaveValue('');
    await expect(page.getByText('Transcribe nimmt für jedes Bild, was es am besten liest')).toBeVisible();
    await engine.selectOption('onnx');
    await expect.poll(() => app.json('settings.json').ocrEngine).toBe('onnx');
    await expect(page.getByText('Transcribe nimmt für jedes Bild, was es am besten liest')).toHaveCount(0);
  });

  test('OCRia nano: erst die Lizenz, dann der Download, und nur für die eigenen Seiten', async ({ page, app }) => {
    await page.goto('/settings#ocr');
    await page.getByText('Details: was jede Erkennung liest').click();
    await page.getByRole('link', { name: 'Unter „Modelle“ ansehen' }).click();
    const nano = page.getByRole('list', { name: 'Extra für Text in Bildern' }).getByRole('listitem', { name: 'OCRia nano' });
    await expect(nano).toBeInViewport();
    await expect(nano).toContainText('Kein Open Source');
    const download = nano.getByRole('button', { name: 'OCRia nano herunterladen' });

    // closing the question downloads nothing
    await download.click();
    const ask = page.getByRole('dialog', { name: 'Darfst du OCRia nano nutzen?' });
    await expect(ask).toContainText('höchstens 2 Millionen $');
    await ask.getByRole('button', { name: 'Abbrechen' }).click();
    expect(app.json('settings.json').terms).toBeUndefined();

    // the whole license is a link away
    await download.click();
    const text = await page.request.get((await ask.getByRole('link', { name: 'ganze Lizenz lesen' }).getAttribute('href'))!);
    expect(await text.text()).toContain('OCRia-nano MODEL LICENSE');
    const agree = ask.getByRole('button', { name: 'Zustimmen und herunterladen' });
    await expect(agree).toBeDisabled();
    await ask.getByRole('checkbox').check();
    const asked = page.waitForRequest('**/api/packages/download');
    await agree.click();
    expect((await asked).postDataJSON()).toEqual({ id: 'ocria', agreed: '2026-12-10' });
    await expect(ask).toHaveCount(0);
    await expect(nano).toContainText('zugestimmt am', { timeout: 15_000 });
    const kept = app.json('settings.json').terms.ocria;
    expect(kept.version).toBe('2026-12-10');
    expect(Date.now() - Date.parse(kept.at)).toBeLessThan(60_000);

    // a program neither sees it nor gets it
    const ids = async (path: string) => (await (await page.request.get(path)).json()).engines.map((e: any) => e.id);
    expect(await ids('/api/image/engines')).toContain('ocria');
    expect(await ids('/api/ocr/engines')).not.toContain('ocria');
  });

  test('OCRia 1.7: sagt vorher, was es kostet und wie lange Bilder dort bleiben', async ({ page, app }) => {
    await page.goto('/settings#ocr-ki');
    const service = page.locator('#ocr-ki');
    await service.getByText('Dienst einrichten').click();
    const provider = service.getByRole('combobox', { name: 'Dienst' });
    const before = await provider.inputValue();
    await provider.selectOption('llamaparse');
    const ask = page.getByRole('dialog', { name: 'Bevor du OCRia 1.7 nutzt' });
    await expect(ask).toContainText('3,75 $');
    await expect(ask).toContainText('48 Stunden');
    await ask.getByRole('button', { name: 'Abbrechen' }).click();
    await expect(provider).toHaveValue(before);
    expect(app.json('settings.json').ocrApi?.provider ?? '').not.toBe('llamaparse');

    await provider.selectOption('llamaparse');
    await ask.getByRole('button', { name: 'Zustimmen und einrichten' }).click();
    await expect(service.getByText(/^Jedes Bild geht an LlamaIndex/)).toContainText('Zugestimmt am');
    await expect(service.getByRole('combobox', { name: 'Region' })).toHaveValue('https://api.cloud.eu.llamaindex.ai');
    expect(app.json('settings.json').terms.llamaparse.version).toBeTruthy();
    // another region has keys of its own: the old key is gone
    await service.getByLabel('API-Schlüssel').fill('llx-0123456789abcd');
    await service.getByRole('button', { name: 'Speichern' }).click();
    await expect.poll(() => app.json('settings.json').ocrApi.key).toBe('llx-0123456789abcd');
    await service.getByRole('combobox', { name: 'Region' }).selectOption({ label: 'Nordamerika' });
    await expect.poll(() => app.json('settings.json').ocrApi.key ?? '').toBe('');
    // it does not read by itself
    await expect(page.getByRole('combobox', { name: 'Lesen mit' })).toHaveValue('');
  });

  test('wer schon arbeitet, erfährt einmal von der Grafikkarte', async ({ page }) => {
    await withCard(page, true);
    let dismissed = 0;
    await page.route('**/api/gpu/dismiss', r => (dismissed++, r.fulfill({ json: { ok: true } })));
    await page.goto('/');
    const offer = page.getByRole('group', { name: 'Hinweis' });
    await expect(offer).toContainText('NVIDIA Testkarte');
    await offer.getByRole('button', { name: 'Einrichten' }).click();
    await expect(page).toHaveURL(/\/settings#gpu$/);
    await expect(page.getByRole('heading', { name: 'Grafikkarte' })).toBeInViewport();
    expect(dismissed).toBe(1);
  });
});

/** all files of „Text in Bildern“ but the runtime, which it shares with „Spracherkennung“ */
const IMAGE_FILES = [
  ...['PP-OCRv6_small_det.onnx', 'PP-OCRv6_small_rec.onnx', 'PP-OCRv6_small_rec.yml', 'PP-LCNet_x1_0_doc_ori.onnx', 'UVDoc.onnx'].map(f => join('ppocr', f)),
  ...['leptonica-1.82.0.dll', 'tesseract50.dll'].map(f => join('tesseract', 'lib', f)),
  ...['deu', 'eng', 'frak2021'].map(m => join('tesseract', 'tessdata', `${m}.traineddata`)),
];

const CAMPPLUS = '3dspeaker_speech_campplus_sv_zh_en_16k-common_advanced.onnx';

test('nach einem gescheiterten Download lädt ein neuer Versuch auch alles Übrige', async ({ browser }) => {
  test.slow(); // four downloads one after the other
  const net = await startDownloads();
  net.refuse(503);
  const app = await startApp({ missing: ['runtime', 'silero', 'campplus'], env: { TRANSCRIBE_DOWNLOAD_URL: net.url } });
  const page = await browser.newPage({ baseURL: app.url, locale: 'de-DE' });
  try {
    for (const f of IMAGE_FILES) {
      mkdirSync(dirname(join(app.dataDir, f)), { recursive: true });
      writeFileSync(join(app.dataDir, f), 'x');
    }
    await page.goto('/settings#modelle');
    const speech = row(page, 'Spracherkennung');
    const images = row(page, 'Text in Bildern');
    const failed = sidebar(page).getByRole('link', { name: /^Download fehlgeschlagen/ });
    const loading = sidebar(page).getByRole('group', { name: 'Herunterladen' });

    // the missing parts of an installation come by themselves, here in vain; then the other package fails too
    await expect(failed).toHaveAccessibleName('Download fehlgeschlagen: Spracherkennung', { timeout: 15_000 });
    await images.getByRole('button', { name: 'Text in Bildern herunterladen' }).click();
    await expect(images).toContainText('Download fehlgeschlagen');

    // a retry that fails shows the error of now, not the first one
    await expect(speech).toContainText('503');
    net.refuse(429);
    await speech.getByRole('button', { name: 'Spracherkennung herunterladen' }).click();
    await expect(speech).toContainText('429', { timeout: 15_000 });
    await expect(speech).not.toContainText('503');
    await expect(failed).toBeVisible();

    // now one package comes, and the other goes on without another click, part after part
    net.refuse(0);
    const campplus = net.hold(CAMPPLUS);
    const silero = net.hold('silero_vad.onnx');
    await images.getByRole('button', { name: 'Text in Bildern herunterladen' }).click();
    await expect(images).toContainText('Bereit', { timeout: 15_000 });
    await expect(loading).toContainText('Spracherkennung');
    await expect(failed).toHaveCount(0);
    await expect(speech.getByRole('progressbar')).toBeVisible();
    campplus();
    await expect.poll(() => existsSync(join(app.dataDir, 'models', CAMPPLUS))).toBe(true);
    await expect(loading).toBeVisible();
    silero();
    await expect(speech).toContainText('Bereit', { timeout: 15_000 });
    await expect(loading).toHaveCount(0);
    await expect(failed).toHaveCount(0);
  } finally {
    await page.close();
    await app.stop();
    net.stop();
  }
});

test.describe('Bilder ohne eigene Wahl', () => {
  test.use({ locale: 'fr-FR' });

  test('werden automatisch und in der Sprache der Oberfläche gelesen', async ({ page }) => {
    await page.goto('/');
    const asked = page.waitForRequest('**/api/queue/add');
    await page.locator('header input[type=file]').setInputFiles({ name: 'Page.png', mimeType: 'image/png', buffer: Buffer.from('not a picture') });
    expect((await asked).postDataJSON().ocr).toEqual({ engine: '', languages: 'fra', layout: 'auto' });
  });
});
