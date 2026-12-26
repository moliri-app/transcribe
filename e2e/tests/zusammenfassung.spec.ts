// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import type { Page } from '@playwright/test';
import { downloadText, expect, KORRIGIERT, notice, openEditor, saveState, selectWord, sidebar, test } from './fixtures';

// The user's own server with a language model: answers every question with the same summary, once
// `open` lets it.
class Model {
  server: Server;
  questions: string[] = [];
  key = '';
  open = Promise.resolve();
  let = () => {};
  answer: object = {
    overview: 'Herr Berger erzählt von seiner Lehre in der Papierfabrik.',
    points: ['Die Lehre begann im Sommer 1960.', 'Die Filze wurden jede Woche gewaschen.'],
    agreed: ['Die Fotos werden bis März nachgereicht.'],
  };
  constructor() {
    this.server = createServer((req, res) => {
      let body = '';
      req.on('data', d => (body += d));
      req.on('end', async () => {
        this.key = req.headers.authorization ?? '';
        this.questions.push(body);
        await this.open;
        res.setHeader('Content-Type', 'application/json');
        res.end(JSON.stringify({ choices: [{ message: { content: JSON.stringify(this.answer) } }] }));
      });
    });
  }
  hold() { this.open = new Promise(r => (this.let = r)); }
  async start() {
    await new Promise<void>(r => this.server.listen(0, '127.0.0.1', r));
    return `http://127.0.0.1:${(this.server.address() as AddressInfo).port}/v1`;
  }
  stop() { this.let(); this.server.closeAllConnections(); this.server.close(); }
}

const summary = (page: Page) => page.getByRole('region', { name: 'Zusammenfassung', exact: true });
const summarise = (page: Page) => page.getByRole('button', { name: 'Zusammenfassen', exact: true });

test.describe('Zusammenfassung', () => {
  let model: Model;
  let address = '';
  test.beforeEach(async () => { model = new Model(); address = await model.start(); });
  test.afterEach(() => model.stop());

  const useServer = (page: Page) =>
    page.request.post('/api/prefs', { data: { summaryServer: true, summaryApi: { url: address, model: 'testmodell' } } });

  test('entsteht auf Wunsch, steht über dem Text und im Export, und sagt, wenn sie veraltet ist', async ({ page }) => {
    await useServer(page);
    await openEditor(page, KORRIGIERT);
    await summarise(page).click();
    const s = summary(page);
    await expect(s).toContainText('Herr Berger erzählt von seiner Lehre');
    await expect(s).toContainText('Die Lehre begann im Sommer 1960.');
    await expect(s).toContainText('Entscheidungen und nächste Schritte');
    await expect(s).toContainText('Geschrieben von testmodell am');
    expect(model.questions[0]).toContain('Interviewerin'); // reads the corrected transcript, with its names

    const file = async () => {
      await page.getByRole('button', { name: 'Transkript mit allen Korrekturen herunterladen' }).click();
      const wait = page.waitForEvent('download');
      await page.getByRole('button', { name: 'Markdown (.md)' }).click();
      return downloadText(await wait);
    };
    expect(await file()).toContain('- Die Fotos werden bis März nachgereicht.');

    await expect(s).not.toContainText('hat sich geändert');
    await selectWord(page, 'Sommer');
    await page.keyboard.type('Herbst');
    await page.keyboard.press('Enter');
    await expect(saveState(page)).toHaveText(/^gespeichert/);
    await expect(s).toContainText('Der Text oder ein Name hat sich geändert');
    await s.getByRole('button', { name: 'Neu zusammenfassen' }).click();
    await expect(s).not.toContainText('hat sich geändert');
    expect(model.questions.at(-1)).toContain('Herbst');

    // folded away it stays so on the next page
    await s.getByRole('button', { name: 'Zusammenfassung', exact: true }).click();
    await expect(s).not.toContainText('Die Lehre begann');
    await page.reload();
    await expect(s).toBeVisible();
    await expect(s).not.toContainText('Die Lehre begann');
    await s.getByRole('button', { name: 'Zusammenfassung', exact: true }).click();

    await s.getByRole('button', { name: 'Entfernen' }).click();
    await expect(summarise(page)).toBeVisible();
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(s).toContainText('Die Lehre begann im Sommer 1960.');
  });

  test('lässt sich abbrechen, und die Seitenleiste zeigt sie überall', async ({ page }) => {
    await useServer(page);
    model.hold();
    await openEditor(page, KORRIGIERT);
    await summarise(page).click();
    await expect(summary(page)).toContainText('Schreibt die Zusammenfassung');
    const beside = sidebar(page).getByRole('group', { name: 'Zusammenfassung' });
    await expect(beside).toContainText(KORRIGIERT);
    await page.goto('/live');
    await beside.getByRole('link').click();
    await summary(page).getByRole('button', { name: 'Abbrechen' }).click();
    await expect(summarise(page)).toBeVisible();
    await expect(beside).toHaveCount(0);
  });

  test('ohne Sprachmodell sagt die Seite, was fehlt, und bietet den Download an', async ({ page }) => {
    await openEditor(page, KORRIGIERT);
    await summarise(page).click();
    await expect(page.getByText('Das Paket „Sprachmodell“ ist nicht heruntergeladen')).toBeVisible();
    await expect(page.getByRole('button', { name: /^Sprachmodell herunterladen/ })).toBeVisible();
    await page.getByRole('link', { name: 'Stattdessen einen eigenen Server verwenden' }).click();

    const card = page.getByRole('region', { name: 'Zusammenfassungen' });
    await card.getByRole('switch', { name: 'Eigenen Server verwenden' }).click();
    await card.getByRole('textbox', { name: 'Adresse' }).fill(address);
    await card.getByRole('textbox', { name: 'Modell' }).fill('testmodell');
    await card.getByRole('textbox', { name: /^API-Schlüssel/ }).fill('geheim');
    await card.getByRole('button', { name: 'Speichern' }).click();
    await expect(card.getByRole('status')).toHaveText('Schlüssel gespeichert.');
    await card.getByRole('button', { name: 'Ausprobieren' }).click();
    await expect(card.getByRole('status')).toHaveText(/^Es klappt/);
    expect(model.key).toBe('Bearer geheim');

    model.stop();
    await card.getByRole('button', { name: 'Ausprobieren' }).click();
    await expect(card.getByRole('alert')).toContainText('Der eigene Server ist nicht erreichbar');
  });
});
