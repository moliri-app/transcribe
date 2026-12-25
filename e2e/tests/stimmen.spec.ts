// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { annotationsOf, dialog, expect, INTERVIEW, openEditor, saveState, speakerList, test, transcript, type App } from './fixtures';

// Remembered voices (internal/voices). No model runs in these tests, so what a transcription would
// have found is written into voices.json: in the interview, speaker 2 was recognised as Herr Berger.
const voice = (id: string, name: string) => ({
  id, name, added: '2026-12-12T10:00:00Z',
  samples: [{ stem: 'Andere Aufnahme', model: 'campplus-zh-en', seconds: 60, vector: [0.6, 0.8] }],
});
function remembered(app: App, ...names: string[]) {
  const machine = readFileSync(join(app.dataDir, 'results', INTERVIEW, '_machine.json'));
  const run = createHash('sha256').update(machine).digest('hex').slice(0, 16);
  app.writeJSON('voices.json', {
    version: 1,
    voices: names.map((n, i) => voice(`v${i}`, n)),
    heard: { [INTERVIEW]: { run, speakers: { 1: { voice: 'v0' } } } },
  });
}
const suggestion = (page: import('@playwright/test').Page) => speakerList(page).getByRole('group', { name: 'Vorgeschlagener Name' });

test.describe('Gemerkte Stimmen', () => {
  test('ein erkannter Name wird nur vorgeschlagen und gilt erst nach „Name übernehmen“', async ({ page, app }) => {
    remembered(app, 'Herr Berger');
    await openEditor(page);
    await expect(suggestion(page)).toContainText('Klingt wie Herr Berger');
    await expect(suggestion(page)).toHaveCount(1);
    // the name stands nowhere in the transcript yet
    await expect(transcript(page).getByRole('button', { name: 'Herr Berger', exact: true })).toHaveCount(0);
    expect(existsSync(join(app.dataDir, 'results', INTERVIEW, '_annotations.json'))).toBe(false);

    await suggestion(page).getByRole('button', { name: 'Name übernehmen' }).click();
    await expect(transcript(page).getByRole('button', { name: 'Herr Berger', exact: true })).toHaveCount(2);
    await expect(suggestion(page)).toHaveCount(0);
    await expect(saveState(page)).toHaveText(/^gespeichert/);
    expect(annotationsOf(app, INTERVIEW).speakers).toEqual({ 1: { name: 'Herr Berger' } });
  });

  test('„Jemand anderes“ verwirft den Vorschlag auf Dauer', async ({ page, app }) => {
    remembered(app, 'Herr Berger');
    await openEditor(page);
    await suggestion(page).getByRole('button', { name: 'Jemand anderes' }).click();
    await expect(suggestion(page)).toHaveCount(0);
    await expect.poll(() => app.json('voices.json').heard[INTERVIEW].speakers[1].declined).toBe(true);
    await page.reload();
    await expect(speakerList(page).getByRole('button', { name: 'Sprecher 2', exact: true })).toBeVisible();
    await expect(suggestion(page)).toHaveCount(0);
  });

  test('merken lässt sich eine Stimme erst mit einem Namen; geht es nicht, steht dort warum', async ({ page }) => {
    await openEditor(page);
    await speakerList(page).getByRole('button', { name: 'Sprecher 2', exact: true }).click();
    const merken = dialog(page).getByRole('button', { name: 'Diese Stimme merken' });
    await expect(merken).toBeDisabled();
    await dialog(page).getByLabel('Name').fill('Herr Berger');
    await expect(merken).toBeEnabled();
    await merken.click();
    // the tests have no models
    await expect(dialog(page).getByRole('alert')).toContainText('Die Stimme konnte nicht gemerkt werden');
    await expect(speakerList(page).getByRole('button', { name: 'Herr Berger', exact: true })).toBeVisible();
  });

  test('in den Einstellungen eine oder alle Stimmen löschen', async ({ page, app }) => {
    remembered(app, 'Herr Berger', 'Anna', 'Jan');
    await page.goto('/settings#stimmen');
    const list = page.getByRole('list', { name: 'Gemerkte Stimmen' });
    await expect(list.getByRole('listitem')).toHaveCount(3);
    await expect(list.getByRole('listitem').first()).toContainText('Anna');
    await expect(list.getByRole('listitem').first()).toContainText('12. Dezember 2026');
    await list.getByRole('button', { name: 'Stimme von Anna löschen' }).click();
    await expect(list.getByRole('listitem')).toHaveCount(2);
    expect(app.json('voices.json').voices.map((v: { name: string }) => v.name)).toEqual(['Herr Berger', 'Jan']);

    await page.getByRole('button', { name: 'Alle Stimmen löschen' }).click();
    await page.getByRole('button', { name: 'Ja, alle löschen' }).click();
    await expect(page.getByText('Es ist keine Stimme gemerkt.')).toBeVisible();
    expect(existsSync(join(app.dataDir, 'voices.json'))).toBe(false);
  });
});
