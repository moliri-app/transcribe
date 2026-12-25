// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Images in the library: added like recordings, their text read through the queue, corrected in the
// OCR editor mirrored from Moliri (/image). Reading uses the text recognition of Windows, which
// needs no download; elsewhere the reading part is skipped.

import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ROOT } from '../app.mjs';
import { expect, test } from './fixtures';

/** the corrections saved of the image, none before the first */
const corrections = (app: { json: (rel: string) => any }) => {
  try {
    return app.json('results/Etikett/_ocr_annotations.json').lines;
  } catch {
    return [];
  }
};

const LABEL = readFileSync(join(ROOT, 'testdata', 'ocr', 'etikett.jpg'));

test.describe('Bilder', () => {
  test('ein Bild hinzufügen, seinen Text erkennen und korrigieren', async ({ page, app }) => {
    await page.goto('/');
    await page.getByLabel('Dateien hinzufügen').setInputFiles({ name: 'Etikett.jpg', mimeType: 'image/jpeg', buffer: LABEL });
    const row = page.getByRole('checkbox', { name: /^Etikett\.jpg/ });
    await expect(row).toBeChecked();
    // only the image is chosen: the options of reading it, and the button says so
    await expect(page.getByRole('combobox', { name: 'Anordnung' })).toBeVisible();
    const start = page.getByRole('button', { name: 'Text erkennen', exact: true });
    await expect(start).toBeVisible();

    const engines = await (await page.request.get('/api/ocr/engines')).json();
    test.skip(!engines.engines.some((e: any) => e.id === 'os' && e.ready), 'no Windows text recognition here');
    await page.getByRole('combobox', { name: 'Texterkennung' }).selectOption('os');
    await start.click();
    await expect(page.getByRole('status')).toHaveText('Der Text eines Bildes wird erkannt.');

    const shelf = page.getByRole('list', { name: 'Transkribierte Aufnahmen' });
    const card = shelf.locator(':scope > li').filter({ has: page.getByRole('heading', { name: 'Etikett', exact: true }) });
    await expect(card).toContainText('Zinnteller', { timeout: 20_000 });
    await expect(card).toContainText('Zeilen');

    await card.getByRole('link', { name: 'Etikett', exact: true }).click();
    await expect(page).toHaveURL(/\/image\?stem=Etikett$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Etikett' })).toBeVisible();
    const editor = page.getByTestId('ocr-editor');
    await expect(editor.getByText('Pewter plate', { exact: true })).toBeVisible();

    await editor.getByRole('textbox', { name: 'Zeile „Pewter plate“' }).click();
    await page.keyboard.press('End');
    await page.keyboard.type(' (English)');
    await page.keyboard.press('Enter');
    await expect(page.getByText('1 korrigiert')).toBeVisible();
    await expect.poll(() => corrections(app).map((l: any) => l.text))
      .toEqual(['Pewter plate (English)']);

    await page.getByTestId('ocr-undo').click();
    await expect.poll(() => corrections(app).length).toBe(0);

    await page.goto('/');
    await expect(card).toContainText('Zinnteller');
  });

  test('ein beschädigtes Bild sagt in der Sprache der Oberfläche, dass es sich nicht lesen lässt', async ({ page }) => {
    await page.goto('/');
    await page.getByLabel('Dateien hinzufügen').setInputFiles({ name: 'Kaputt.webp', mimeType: 'image/webp', buffer: Buffer.from('RIFF cut off') });
    await expect(page.getByRole('checkbox', { name: /^Kaputt\.webp/ })).toBeChecked();
    const engines = await (await page.request.get('/api/ocr/engines')).json();
    test.skip(!engines.engines.some((e: any) => e.id === 'os' && e.ready), 'no Windows text recognition here');
    await page.getByRole('combobox', { name: 'Texterkennung' }).selectOption('os');
    await page.getByRole('button', { name: 'Text erkennen', exact: true }).click();
    await expect(page.getByText('Das Bild lässt sich nicht lesen.', { exact: true })).toBeVisible({ timeout: 20_000 });
  });
});
