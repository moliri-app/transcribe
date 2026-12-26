// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import type { Page } from '@playwright/test';
import { annotationsOf, dialog, type App, expect, INTERVIEW, KORRIGIERT, names, notice, openEditor, recordingName, rows, selectWord, sidebar, test, word } from './fixtures';

// An opened recording: its head (name, date, tags, what can be done with it), its address, and the
// page of a file without a transcript.
const NEU = 'Neue Aufnahme';
const editorOf = (stem: string) => `/editor?stem=${encodeURIComponent(stem)}`;
const recordingOf = (stem: string) => `/recording?stem=${encodeURIComponent(stem)}`;
const more = (page: Page) => page.getByRole('button', { name: /^Mehr zu/ });
const back = (page: Page) => page.getByRole('link', { name: 'Zurück zur Bibliothek' });
async function choose(page: Page, entry: string) {
  await more(page).click();
  await page.getByRole('menuitem', { name: entry }).click();
}

test.describe('Geöffnete Aufnahme', () => {
  test('die Adresse nennt die Aufnahme; ohne eine öffnet der Editor die zuletzt offene', async ({ page }) => {
    await page.goto(editorOf(INTERVIEW));
    await expect(recordingName(page, INTERVIEW)).toBeVisible();
    await expect(word(page, 'Habaga')).toBeVisible();
    await page.goto(editorOf(KORRIGIERT));
    await expect(recordingName(page, KORRIGIERT)).toBeVisible();
    await expect(word(page, 'Gespräch.')).toBeVisible();
    await page.goto('/live');
    await page.goto('/editor');
    await expect(page).toHaveURL(editorOf(KORRIGIERT));
    await expect(recordingName(page, KORRIGIERT)).toBeVisible();

    await page.goto(editorOf('Gibt es nicht'));
    await expect(page.getByRole('heading', { name: 'Aufnahme nicht gefunden' })).toBeVisible();
    await expect(back(page)).toBeVisible();
  });

  test('Name und Schlagworte ändern, ein Schlagwort öffnet seinen Bereich', async ({ page, app }) => {
    await openEditor(page, KORRIGIERT);
    await expect(page.getByRole('time')).toHaveText(/\d{4}$/);
    await choose(page, 'Name und Schlagworte');
    await dialog(page).getByRole('textbox', { name: 'Name' }).fill('Herr Berger erzählt');
    await dialog(page).getByRole('textbox', { name: 'Schlagworte' }).fill('Zeitzeugen');
    await dialog(page).getByRole('button', { name: 'Speichern' }).click();
    await expect(recordingName(page, 'Herr Berger erzählt')).toBeVisible();
    expect(app.json('library.json').recordings[KORRIGIERT]).toEqual({ title: 'Herr Berger erzählt', tags: ['Zeitzeugen'] });
    await page.getByRole('list', { name: 'Schlagworte dieser Aufnahme' }).getByRole('link', { name: 'Zeitzeugen' }).click();
    await expect(sidebar(page).getByRole('link', { name: 'Zeitzeugen', exact: true })).toHaveAttribute('aria-current', 'page');
  });

  test('das Menü geht mit der Tastatur auf und zu, die Details nennen die Datei', async ({ page }) => {
    await openEditor(page, KORRIGIERT);
    await more(page).focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('menuitem', { name: 'Neu transkribieren' })).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('menuitem')).toHaveCount(0);
    await expect(more(page)).toBeFocused();
    await choose(page, 'Details zur Datei');
    await expect(dialog(page)).toContainText(`${KORRIGIERT}.mp3`);
  });

  test('in den Papierkorb führt zurück in die Bibliothek, mit „Rückgängig“', async ({ page }) => {
    await openEditor(page, KORRIGIERT);
    await choose(page, 'In den Papierkorb');
    await expect(page).toHaveURL('/');
    await expect(notice(page)).toContainText(`„${KORRIGIERT}“ liegt im Papierkorb.`);
    await expect(page.getByRole('link', { name: KORRIGIERT, exact: true })).toHaveCount(0);
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(page.getByRole('link', { name: KORRIGIERT, exact: true })).toBeVisible();
  });

  test('vor dem Wechsel zu einer anderen Aufnahme wird gespeichert', async ({ page, app }) => {
    await page.goto(editorOf(KORRIGIERT));
    await expect(recordingName(page, KORRIGIERT)).toBeVisible();
    await back(page).click();
    await page.getByRole('link', { name: INTERVIEW, exact: true }).click();
    await selectWord(page, 'Gespräch.');
    await page.keyboard.type('Interview.');
    await page.goBack();
    // until the first save there is no file with corrections, which expect.poll would take for a failure
    await expect(() => expect(JSON.stringify(annotationsOf(app, INTERVIEW))).toContain('Interview.')).toPass({ timeout: 8000 });
    await expect(page).toHaveURL('/');
  });
});

test.describe('Zurück in eine lange Liste', () => {
  test.use({ appOptions: { big: 200 } });

  test('der Weg zurück führt an dieselbe Stelle der Liste, auch mit der Zurück-Taste', async ({ page }) => {
    await page.goto('/');
    await expect(rows(page).first()).toHaveAttribute('aria-setsize', '203', { timeout: 30_000 });
    await page.mouse.move(700, 500);
    await page.mouse.wheel(0, 5000);
    await expect(page.locator('[aria-posinset="1"]')).toHaveCount(0);
    // a row in the middle of the window, by its name: only the rows in sight are in the page
    const seen = await names(page);
    const name = seen[Math.floor(seen.length / 2)]!;
    const link = page.getByRole('link', { name, exact: true });
    const at = await page.evaluate(() => scrollY);
    expect(at).toBeGreaterThan(1000);
    for (const goBack of [() => back(page).click(), () => page.goBack()]) {
      await link.click();
      await expect(recordingName(page, name)).toBeVisible();
      await goBack();
      await expect(link).toBeFocused();
      expect(Math.abs((await page.evaluate(() => scrollY)) - at)).toBeLessThan(3);
    }
  });
});

test.describe('Aufnahme ohne Transkript', () => {
  // whole recordings go to the stand-in for a recognition service, which answers with the interview's transcript
  test.use({ appOptions: { api: true } });
  const viaApi = async (page: Page, app: App) => {
    const r = await page.request.post('/api/prefs', {
      headers: { Origin: app.url },
      data: { recognition: 'api', fileEngine: 'api', api: { provider: 'custom', url: `${app.apiUrl}/v1` } },
    });
    expect(r.ok(), await r.text()).toBe(true);
  };

  test('hat eine eigene Seite: anhören, transkribieren, danach steht dort das Transkript', async ({ page, app }) => {
    await viaApi(page, app);
    await page.goto('/');
    await page.getByRole('link', { name: NEU, exact: true }).click();
    await expect(page).toHaveURL(recordingOf(NEU));
    await expect(recordingName(page, NEU)).toBeVisible();
    await expect(page.getByRole('group', { name: 'Aufnahme abspielen' })).toBeVisible();
    await page.getByRole('button', { name: 'Transkribieren', exact: true }).click();
    await expect(page).toHaveURL(editorOf(NEU), { timeout: 20_000 });
    await expect(word(page, 'Tag.')).toBeVisible();
    // the page before it is the library, not the page the transcript has replaced
    await page.goBack();
    await expect(page).toHaveURL('/');
  });

  test('der Editor führt dorthin, und eine Aufnahme mit Transkript von dort in den Editor', async ({ page }) => {
    await page.goto(editorOf(NEU));
    await expect(page).toHaveURL(recordingOf(NEU));
    await expect(page.getByText('Es gibt noch kein Transkript.')).toBeVisible();
    await page.goto(recordingOf(KORRIGIERT));
    await expect(page).toHaveURL(editorOf(KORRIGIERT));
  });

  test('scheitert es, steht der Grund da und „Erneut versuchen“', async ({ page }) => {
    await page.goto(recordingOf(NEU)); // the test data has no real models
    await page.getByRole('button', { name: 'Transkribieren', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Einzelheiten', { timeout: 20_000 });
    await expect(page.getByRole('alert')).toContainText(/Es fehlt noch ein Modell|Beim Transkribieren ist etwas schiefgegangen/);
    await expect(page.getByRole('button', { name: 'Erneut versuchen' })).toBeEnabled();
  });

  test('neu transkribieren aus dem Editor: das neue Transkript erscheint, Korrekturen bleiben', async ({ page, app }) => {
    await viaApi(page, app);
    await openEditor(page, INTERVIEW);
    await selectWord(page, 'Gespräch.');
    await page.keyboard.type('Interview.');
    await page.keyboard.press('Enter');
    await choose(page, 'Neu transkribieren');
    await dialog(page).getByRole('button', { name: 'Neu transkribieren' }).click();
    await expect(dialog(page)).toHaveCount(0);
    await expect(notice(page)).toContainText('Das ist das neue Transkript.', { timeout: 20_000 });
    await expect(word(page, 'Habaga')).toHaveCount(0);
    await expect(word(page, 'Interview.')).toBeVisible();
  });
});
