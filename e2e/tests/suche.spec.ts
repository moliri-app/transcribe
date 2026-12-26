// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// The one search (Ctrl+K, "Suchen" in the sidebar): what it finds, and that a hit opens the recording
// at that place. What the server finds and how it ranks is tested in internal/server/search_test.go.

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { ROOT } from '../app.mjs';
import { expect, INTERVIEW, KORRIGIERT, names, openEditor, recordingName, sidebar, test, transcript, word } from './fixtures';

type Page = import('@playwright/test').Page;

const NEU = 'Neue Aufnahme';
const TOUR = '20261027-143002-4';
const search = (page: Page) => page.getByRole('dialog', { name: 'Alles durchsuchen' });
const field = (page: Page) => search(page).getByRole('combobox');
const hits = (page: Page) => search(page).getByRole('option');
const chosen = (page: Page) => search(page).getByRole('option', { selected: true });
/** the hits of one recording: itself, if it is called so, and its passages */
const found = (page: Page, name: string) => search(page).getByRole('group', { name, exact: true });

/** opens a page; the keys work once the sidebar stands there */
async function open(page: Page, path = '/') {
  await page.goto(path);
  await expect(sidebar(page).getByRole('button', { name: 'Suchen' })).toBeVisible({ timeout: 20_000 });
}

async function searchFor(page: Page, words: string) {
  if (!(await search(page).isVisible())) await page.keyboard.press('Control+k');
  await field(page).fill(words);
}

test.describe('Suche über alles', () => {
  test.use({ appOptions: { live: true } });

  test('Strg+K und „Suchen“ öffnen sie auf jeder Seite; Esc und ein zweites Strg+K schließen sie', async ({ page }) => {
    await open(page, '/settings');
    await sidebar(page).getByRole('button', { name: 'Suchen' }).click();
    await expect(field(page)).toBeFocused();
    // before anything is typed the newest stand there
    await expect(hits(page).first()).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(search(page)).toBeHidden();
    await expect(sidebar(page).getByRole('button', { name: 'Suchen' })).toBeFocused();

    await page.keyboard.press('Control+k');
    await page.keyboard.type('gibt es nicht');
    await expect(search(page).getByRole('status')).toHaveText('Nichts gefunden zu „gibt es nicht“.');
    await page.keyboard.press('Escape');
    await expect(search(page)).toBeHidden();
    await page.keyboard.press('Control+k');
    await expect(field(page)).toHaveValue('gibt es nicht');
    await page.keyboard.press('Control+k');
    await expect(search(page)).toBeHidden();
  });

  test('Strg+K gleich nach Esc öffnet sie jedes Mal wieder, mit den Wörtern von vorher', async ({ page }) => {
    await open(page);
    await page.keyboard.press('Control+k');
    await field(page).fill('waschen');
    // the browser reports a closed dialog a little later (its close event): the keys come before that
    for (let i = 0; i < 8; i++) {
      await Promise.all([page.keyboard.press('Escape'), page.keyboard.press('Control+k')]);
      // the late event has arrived after two frames
      await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
      await expect(field(page)).toBeFocused({ timeout: 1000 });
      await expect(field(page)).toHaveValue('waschen');
    }
    // closed with Ctrl+K and opened again at once
    await Promise.all([page.keyboard.press('Control+k'), page.keyboard.press('Control+k')]);
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
    await expect(field(page)).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(search(page)).toBeHidden();
  });

  test('ein Treffer im Text öffnet den Editor an der Stelle, das Wort markiert; auch eine Korrektur, ohne Akzente und Großschreibung', async ({ page }) => {
    await open(page);
    await searchFor(page, 'waschen');
    await expect(found(page, INTERVIEW)).toContainText('Ich musste die Filze waschen');
    await expect(found(page, INTERVIEW).locator('mark')).toHaveText('waschen');
    await expect(found(page, KORRIGIERT)).toContainText('Herr Berger: Ich musste die Filze waschen');
    await expect(found(page, KORRIGIERT)).toContainText('0:24');

    // corrected in this one: "Habaga" there is "Herr Berger" here, and "Berger" is who speaks
    await searchFor(page, 'habaga');
    await expect(found(page, INTERVIEW)).toBeVisible();
    await expect(found(page, KORRIGIERT)).toHaveCount(0);
    await searchFor(page, 'GROSSE papiermaschine');
    await expect(found(page, KORRIGIERT).locator('mark')).toHaveText('große Papiermaschine');

    await found(page, KORRIGIERT).getByRole('option').click();
    await expect(search(page)).toBeHidden();
    await expect(recordingName(page, KORRIGIERT)).toBeVisible();
    await expect(page.getByRole('searchbox', { name: 'Im Transkript suchen' })).toHaveValue('große Papiermaschine');
    await expect(word(page, 'Papiermaschine.')).toBeInViewport();
    await expect.poll(() => page.locator('audio, video').first().evaluate((a: HTMLMediaElement) => a.currentTime)).toBeGreaterThan(10);
  });

  test('mit der Tastatur von Treffer zu Treffer, und die Suche steht noch da, wenn man zurückkommt', async ({ page }) => {
    await openEditor(page, KORRIGIERT);
    await searchFor(page, 'berger');
    // the speaker is called so: the recording itself first, then what they say first, then the texts
    await expect(chosen(page)).toContainText(KORRIGIERT);
    await page.keyboard.press('ArrowDown');
    await expect(chosen(page)).toContainText('Herr Berger: Angefangen hat es im Sommer 1960.');
    await page.keyboard.press('Enter');
    await expect(search(page)).toBeHidden();
    await expect.poll(() => page.locator('audio, video').first().evaluate((a: HTMLMediaElement) => a.currentTime)).toBeGreaterThan(10);

    await page.keyboard.press('Control+k');
    await expect(field(page)).toHaveValue('berger');
    await expect(chosen(page)).toContainText('Angefangen hat es');
    await page.keyboard.press('ArrowUp');
    await page.keyboard.press('ArrowUp');
    await expect(hits(page).last()).toHaveAttribute('aria-selected', 'true');
  });

  test('Enter gleich nach dem Tippen öffnet, was zu diesen Wörtern gefunden wird', async ({ page }) => {
    await open(page);
    await page.keyboard.press('Control+k');
    await expect(hits(page).first()).toBeVisible();
    await page.keyboard.type('habaga');
    await page.keyboard.press('Enter');
    await expect(recordingName(page, INTERVIEW)).toBeVisible();
    await expect(transcript(page)).toBeVisible();
    await expect(page.getByRole('searchbox', { name: 'Im Transkript suchen' })).toHaveValue('Habaga');
  });

  test('eine Datei ohne Transkript wird über ihren Namen gefunden; der Papierkorb bleibt draußen', async ({ page }) => {
    await open(page);
    await searchFor(page, 'neue');
    await expect(found(page, NEU)).toContainText('Noch nicht transkribiert');
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/\/recording\?stem=Neue(%20|\+)Aufnahme$/);

    expect((await page.request.post('/api/recordings', { data: { stems: [NEU], hidden: true } })).ok()).toBe(true);
    await open(page);
    await expect.poll(() => names(page)).not.toContain(NEU);
    await searchFor(page, 'neue aufnahme');
    await expect(search(page).getByRole('status')).toContainText('Nichts gefunden');
  });

  test('eine Live-Aufnahme öffnet sich am Satz, auch die nächste Stelle derselben', async ({ page }) => {
    await open(page);
    await searchFor(page, 'hollander brauchen');
    const passage = hits(page).filter({ hasText: 'Beim Holländer brauchen wir eine Absperrung' });
    await expect(passage).toContainText('0:11');
    await passage.click();
    await expect(page).toHaveURL(new RegExp(`/live\\?aufnahme=${TOUR}&`));
    const text = page.getByRole('log', { name: 'Text der Aufnahme' });
    await expect(text.locator('mark')).toHaveText('Holländer brauchen');

    await searchFor(page, 'arbeitsblatt');
    await hits(page).filter({ hasText: 'Arbeitsblatt' }).first().click();
    await expect(text.locator('mark')).toHaveText('Arbeitsblatt');
    await expect(text.locator('mark')).toBeInViewport();
  });

  test('ein Bild öffnet sich an der Zeile, in der es steht', async ({ page, app }) => {
    const line = (text: string, y: number) => ({ bbox: [40, y, 360, 40], para: 0, text });
    writeFileSync(join(app.dataDir, 'audio', 'Etikett.jpg'), readFileSync(join(ROOT, 'testdata', 'ocr', 'etikett.jpg')));
    mkdirSync(join(app.dataDir, 'results', 'Etikett'), { recursive: true });
    app.writeJSON('results/Etikett/_ocr.json', {
      options: {}, result: { format: 1, engine: 'desktop:test', pages: [{ width: 1200, height: 800, lines: [line('Zinnteller, graviert', 40), line('Schenkung Kleinschmidt', 120)] }] },
    });
    await open(page);
    await searchFor(page, 'schenkung klein');
    await found(page, 'Etikett').getByRole('option').click();
    await expect(page).toHaveURL(/\/image\?stem=Etikett&/);
    const editor = page.getByTestId('ocr-editor');
    await expect(editor.getByRole('searchbox', { name: 'Im Text suchen' })).toHaveValue('Schenkung Klein');
    await expect(editor.getByRole('textbox', { name: 'Zeile „Schenkung Kleinschmidt“' })).toBeInViewport();
  });
});
