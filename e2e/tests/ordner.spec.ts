// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { TESTDATA } from '../app.mjs';
import { choose, expect, KORRIGIERT, notice, row, rows, sidebar, test, transcript } from './fixtures';

type Page = import('@playwright/test').Page;

// A folder as a team shares it: „Berger.mp3“ in a subfolder, with the transcript a colleague made
// next to it, and „Rundgang.mp3“ that nobody has transcribed yet.
function teamFolder() {
  const folder = join(mkdtempSync(join(tmpdir(), 'tx-ordner-')), 'Team-Ordner');
  mkdirSync(join(folder, 'Interviews'), { recursive: true });
  const berger = join(folder, 'Interviews', 'Berger.mp3');
  copyFileSync(join(TESTDATA, 'audio', `${KORRIGIERT}.mp3`), berger);
  copyFileSync(join(TESTDATA, 'audio', 'Neue Aufnahme.mp3'), join(folder, 'Rundgang.mp3'));
  const results = join(TESTDATA, 'results', KORRIGIERT);
  const part = (name: string) => JSON.parse(readFileSync(join(results, name), 'utf8'));
  writeFileSync(`${berger}.transcribe.json`, JSON.stringify({
    format: 'transcribe-by-moliri', version: 1, audio: 'Berger.mp3', saved: '2026-11-01T10:00:00Z',
    final: part('_final.json'), machine: part('_machine.json'), annotations: part('_annotations.json'),
  }));
  return { folder, berger, sidecar: `${berger}.transcribe.json` };
}

async function connect(page: Page, folder: string) {
  await page.goto('/');
  await sidebar(page).getByRole('button', { name: 'Ordner verbinden' }).click();
  await page.getByLabel('Pfad des Ordners').fill(folder);
  await page.getByRole('button', { name: 'Verbinden', exact: true }).click();
  await expect(notice(page)).toContainText('„Team-Ordner“ ist verbunden: 2 Dateien.');
}

test.describe('Verbundene Ordner', () => {
  test('ein Ordner bringt seine Aufnahmen mit, ohne Kopie; ein Transkript daneben ist sofort da', async ({ page, app }) => {
    const { folder } = teamFolder();
    await connect(page, folder);

    await expect(sidebar(page).getByRole('link', { name: 'Team-Ordner' })).toHaveAttribute('aria-current', 'page');
    await expect(row(page, 'Berger')).toContainText('Interviews');
    await expect(row(page, 'Berger')).toContainText('Guten Tag.');
    await expect(row(page, 'Rundgang')).toContainText('Noch nicht transkribiert');
    // the transcripts of the data folder are not in the folder's area
    await expect(row(page, KORRIGIERT)).toHaveCount(0);
    expect(readdirSync(join(app.dataDir, 'audio'))).not.toContain('Berger.mp3');

    await row(page, 'Berger').getByRole('link').click();
    await expect(page).toHaveURL(/\/editor\?stem=/);
    await expect(page.getByRole('heading', { level: 1, name: 'Berger' })).toBeVisible();
    await expect(transcript(page).getByRole('button', { name: 'Interviewerin', exact: true }).first()).toBeVisible();
  });

  test('in den Papierkorb gelegt, bleibt die Datei im Ordner liegen, und Transcribe löscht sie auch dort nicht', async ({ page }) => {
    const { folder, berger, sidecar } = teamFolder();
    await connect(page, folder);
    await choose(page, 'Berger', 'In den Papierkorb');
    await expect(rows(page)).toHaveCount(1);
    await sidebar(page).getByRole('link', { name: 'Papierkorb' }).click();
    await expect(rows(page)).toHaveCount(1);
    await expect(page.getByRole('button', { name: 'Papierkorb leeren' })).toHaveCount(0);
    await row(page, 'Berger').getByRole('button', { name: 'Mehr zu Berger' }).click();
    await expect(page.getByRole('menuitem')).toHaveText(['Öffnen', 'Anhören', 'Details zur Datei', 'Zurücklegen']);
    await page.getByRole('menuitem', { name: 'Zurücklegen' }).click();
    await expect(rows(page)).toHaveCount(0);
    expect(existsSync(berger) && existsSync(sidecar)).toBeTruthy();
  });

  test('Korrekturen gehen ins Transkript neben der Aufnahme', async ({ page }) => {
    const { folder, sidecar } = teamFolder();
    await connect(page, folder);
    const index = await (await page.request.get('/api/index')).json();
    const stem = index.find((a: { title: string }) => a.title === 'Berger').stem;
    const ann = JSON.parse(readFileSync(sidecar, 'utf8')).annotations;
    ann.speakers['0'] = { ...ann.speakers['0'], name: 'Frau Kühn' };
    const r = await page.request.post(`/api/annotations?stem=${encodeURIComponent(stem)}`, { data: ann });
    expect(r.ok()).toBeTruthy();
    await expect.poll(() => JSON.parse(readFileSync(sidecar, 'utf8')).annotations.speakers['0'].name, { timeout: 10_000 })
      .toBe('Frau Kühn');
  });

  test('trennen nimmt den Ordner aus der Bibliothek und lässt alles darin liegen', async ({ page }) => {
    const { folder, berger, sidecar } = teamFolder();
    await connect(page, folder);
    await page.getByRole('button', { name: 'Menü des Ordners Team-Ordner' }).click();
    await page.getByRole('menuitem', { name: 'Ordner trennen' }).click();
    await expect(notice(page)).toContainText('ist getrennt');
    await expect(sidebar(page).getByRole('link', { name: 'Team-Ordner' })).toHaveCount(0);
    await expect(row(page, 'Berger')).toHaveCount(0);
    expect(existsSync(berger) && existsSync(sidecar)).toBeTruthy();
  });

  test('ein Pfad, den es nicht gibt, wird nicht verbunden', async ({ page }) => {
    await page.goto('/');
    await sidebar(page).getByRole('button', { name: 'Ordner verbinden' }).click();
    await page.getByLabel('Pfad des Ordners').fill(join(tmpdir(), 'gibt-es-nicht-4711'));
    await page.getByRole('button', { name: 'Verbinden', exact: true }).click();
    await expect(page.getByRole('dialog', { name: 'Ordner verbinden' }).getByRole('alert')).toContainText('Diesen Ordner gibt es nicht');
  });

  test('„Ordner verbinden“ öffnet sich auf jeder Seite als Dialog und schließt sich mit dem verbundenen Ordner', async ({ page }) => {
    const { folder } = teamFolder();
    await page.goto('/live');
    await sidebar(page).getByRole('button', { name: 'Ordner verbinden' }).click();
    const dialog = page.getByRole('dialog', { name: 'Ordner verbinden' });
    await expect(dialog).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expect(sidebar(page).getByRole('link', { name: 'Live', exact: true })).toHaveAttribute('aria-current', 'page');

    await sidebar(page).getByRole('button', { name: 'Ordner verbinden' }).click();
    await dialog.getByLabel('Pfad des Ordners').fill(folder);
    await dialog.getByRole('button', { name: 'Verbinden', exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(sidebar(page).getByRole('link', { name: 'Team-Ordner' })).toHaveAttribute('aria-current', 'page');
    await expect(page).toHaveURL(/\/\?in=/);
    await expect(sidebar(page).getByRole('link', { name: 'Live', exact: true })).not.toHaveAttribute('aria-current', 'page');
  });
});
