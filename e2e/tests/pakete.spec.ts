// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { existsSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Page } from '@playwright/test';
import { choose, expect, notice, row as recording, sidebar, test } from './fixtures';

// What the app downloads: the first start, which asks for it, and the packages of Einstellungen ›
// Modelle. The app is offline here, so every download fails at once; that a download arrives is
// tested in Go (internal/setup, TestPackages…).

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

test.describe('Bilder ohne eigene Wahl', () => {
  test.use({ locale: 'fr-FR' });

  test('werden automatisch und in der Sprache der Oberfläche gelesen', async ({ page }) => {
    await page.goto('/');
    const asked = page.waitForRequest('**/api/queue/add');
    await page.locator('header input[type=file]').setInputFiles({ name: 'Page.png', mimeType: 'image/png', buffer: Buffer.from('not a picture') });
    expect((await asked).postDataJSON().ocr).toEqual({ engine: '', languages: 'fra', layout: 'auto' });
  });
});
