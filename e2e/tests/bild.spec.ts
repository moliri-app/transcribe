// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Images in the library: added like recordings, their text read through the queue, corrected in the
// OCR editor mirrored from Moliri (/image). Reading uses the text recognition of Windows, which
// needs no download; elsewhere the reading part is skipped.

import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ROOT } from '../app.mjs';
import { expect, notice, row, test } from './fixtures';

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
    // "ask first" in the settings: only an image was added, so only the options of reading it stand there
    app.writeJSON('settings.json', { ...app.json('settings.json'), dropMode: 'ask', dropChosen: true });
    await page.goto('/');
    await page.locator('header').getByLabel('Dateien hinzufügen').setInputFiles({ name: 'Etikett.jpg', mimeType: 'image/jpeg', buffer: LABEL });
    const ask = page.getByRole('dialog', { name: 'Eine Datei transkribieren' });
    await expect(ask.getByRole('combobox', { name: 'Anordnung' })).toBeVisible();
    await expect(ask.getByRole('combobox', { name: 'Sprecher' })).toHaveCount(0);

    const engines = await (await page.request.get('/api/ocr/engines')).json();
    test.skip(!engines.engines.some((e: any) => e.id === 'os' && e.ready), 'no Windows text recognition here');
    await ask.getByRole('combobox', { name: 'Texterkennung' }).selectOption('os');
    await ask.getByRole('button', { name: 'Text lesen', exact: true }).click();
    await expect(notice(page)).toContainText('Der Text von „Etikett“ wird gelesen.');

    await expect(row(page, 'Etikett')).toContainText('Zinnteller', { timeout: 20_000 });
    await row(page, 'Etikett').getByRole('link').click();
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
    await expect(row(page, 'Etikett')).toContainText('Zinnteller');
  });

  test('ein beschädigtes Bild sagt in der Sprache der Oberfläche, dass es sich nicht lesen lässt', async ({ page, app }) => {
    app.writeJSON('settings.json', { ...app.json('settings.json'), dropMode: 'ask', dropChosen: true });
    await page.goto('/');
    await page.locator('header').getByLabel('Dateien hinzufügen').setInputFiles({ name: 'Kaputt.webp', mimeType: 'image/webp', buffer: Buffer.from('RIFF cut off') });
    const ask = page.getByRole('dialog', { name: 'Eine Datei transkribieren' });
    await expect(ask).toBeVisible();
    const engines = await (await page.request.get('/api/ocr/engines')).json();
    test.skip(!engines.engines.some((e: any) => e.id === 'os' && e.ready), 'no Windows text recognition here');
    await ask.getByRole('combobox', { name: 'Texterkennung' }).selectOption('os');
    await ask.getByRole('button', { name: 'Text lesen', exact: true }).click();
    await expect(row(page, 'Kaputt').getByText('Das Bild lässt sich nicht lesen.', { exact: true })).toBeVisible({ timeout: 20_000 });
  });
});
