// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { annotationsOf, expect, INTERVIEW, KORRIGIERT, notice, openEditor, selectWord, sidebar, test } from './fixtures';

type Page = import('@playwright/test').Page;
const entry = (page: Page, name: string) => sidebar(page).getByRole('link', { name, exact: true });
const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });

test.describe('Rahmen: Seitenleiste und Hinweis', () => {
  test('die Seitenleiste führt zu allen Seiten und zeigt, wo man ist', async ({ page }) => {
    await page.goto('/');
    await expect(entry(page, 'Alle Aufnahmen')).toHaveAttribute('aria-current', 'page');
    // Live has no fixed heading: it shows its newest recording, so check what it always shows
    for (const [link, shown] of [
      ['Live', page.getByRole('searchbox', { name: 'In allen Aufnahmen suchen' })],
      ['Einstellungen', heading(page, 'Einstellungen')],
      ['Alle Aufnahmen', heading(page, 'Bibliothek')],
    ] as const) {
      await entry(page, link).click();
      await expect(shown).toBeVisible();
      await expect(entry(page, link)).toHaveAttribute('aria-current', 'page');
      await expect(sidebar(page).locator('[aria-current="page"]')).toHaveCount(1);
    }
    // the editor is opened from a recording, it is no place of its own
    await expect(entry(page, 'Editor')).toHaveCount(0);
  });

  test('„Suchen“ führt von jeder Seite ins Suchfeld der Bibliothek', async ({ page }) => {
    await page.goto('/settings');
    await sidebar(page).getByRole('button', { name: 'Suchen' }).click();
    await expect(heading(page, 'Bibliothek')).toBeVisible();
    await expect(page.getByRole('searchbox')).toBeFocused();
    await page.keyboard.type('Interviewerin');
    await expect(page.getByRole('list', { name: 'Transkribierte Aufnahmen' }).getByRole('heading')).toHaveText([KORRIGIERT]);
    // chosen in the library itself it leads there as well
    await sidebar(page).getByRole('button', { name: 'Suchen' }).click();
    await expect(page.getByRole('searchbox')).toBeFocused();
  });

  test('der Bereich steht in der Adresse; aus dem Editor geht es dorthin zurück', async ({ page, app }) => {
    app.writeJSON('library.json', { recordings: { [KORRIGIERT]: { tags: ['Zeitzeugen'] } } });
    await page.goto('/?in=tag%3AZeitzeugen');
    const shelf = page.getByRole('list', { name: 'Transkribierte Aufnahmen' });
    await expect(entry(page, 'Zeitzeugen')).toHaveAttribute('aria-current', 'page');
    await expect(shelf.getByRole('heading')).toHaveText([KORRIGIERT]);

    await shelf.getByRole('link', { name: KORRIGIERT, exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: KORRIGIERT })).toBeVisible();
    await page.getByRole('link', { name: 'Zurück zur Bibliothek' }).click();
    await expect(page).toHaveURL(/\/\?in=tag/);
    await expect(shelf.getByRole('heading')).toHaveText([KORRIGIERT]);

    // the browser's own back works between the sections too
    await entry(page, 'Alle Aufnahmen').click();
    await expect(shelf.getByRole('heading')).toHaveCount(2);
    await page.goBack();
    await expect(shelf.getByRole('heading')).toHaveCount(1);
  });

  test('ein Bereich, den es nicht mehr gibt, zeigt alle Aufnahmen', async ({ page }) => {
    await page.goto('/?in=tag%3AWeg');
    await expect(entry(page, 'Alle Aufnahmen')).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('list', { name: 'Transkribierte Aufnahmen' }).getByRole('heading')).toHaveCount(2);
  });

  test('was in Arbeit ist, steht auf jeder Seite unten in der Leiste und lässt sich dort anhalten', async ({ page }) => {
    await page.goto('/');
    const work = sidebar(page).getByRole('group', { name: 'In Arbeit' });
    await expect(entry(page, 'Einstellungen')).toBeVisible();
    await expect(work).toHaveCount(0);

    expect((await page.request.post('/api/queue/pause')).ok()).toBe(true);
    await page.getByRole('checkbox', { name: /^Neue Aufnahme\.mp3/ }).check();
    await page.getByRole('button', { name: 'Transkribieren', exact: true }).click();
    await expect(work).toContainText('Pausiert');
    await entry(page, 'Einstellungen').click();
    await expect(heading(page, 'Einstellungen')).toBeVisible();
    await expect(work.getByRole('progressbar')).toBeAttached();
    await work.getByRole('button', { name: 'Fortsetzen' }).click();
    // the test data has no real recognition models, so the job ends at once, and nothing is left at work
    await expect(work).toHaveCount(0, { timeout: 15_000 });
  });

  test('während einer Aufnahme steht auf jeder Seite „Beenden“ mit der Uhr', async ({ page }) => {
    const started = new Date(Date.now() - 65_000).toISOString();
    await page.route('**/api/queue', async route => {
      const r = await route.fetch();
      await route.fulfill({ response: r, json: { ...(await r.json()), recording: { id: 'x', started } } });
    });
    await page.goto('/');
    await expect(sidebar(page).getByRole('button', { name: /^Beenden 1:\d\d$/ })).toBeVisible();
    await expect(sidebar(page).getByRole('button', { name: 'Aufnehmen' })).toHaveCount(0);
  });

  test('im schmalen Fenster öffnet sich die Leiste über der Seite, auch mit der Tastatur', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/');
    const menu = page.getByRole('button', { name: 'Menü', exact: true });
    await expect(menu).toHaveAttribute('aria-expanded', 'false');
    await expect(sidebar(page)).toHaveCount(0); // closed, neither the keyboard nor a screen reader gets there
    for (const path of ['/', '/live', '/editor', '/recording?stem=Neue%20Aufnahme', '/settings']) {
      await page.goto(path);
      await expect(menu).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(390);
    }

    await menu.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('button', { name: 'Menü schließen' })).toBeFocused();
    // what lies below is out of reach: the Tab key stays in the menu
    for (let i = 0; i < 25; i++) {
      await page.keyboard.press('Tab');
      expect(await page.evaluate(() => !!document.activeElement?.closest('main'))).toBe(false);
    }
    await page.keyboard.press('Escape');
    await expect(sidebar(page)).toHaveCount(0);
    await expect(menu).toBeFocused();

    await menu.click();
    await entry(page, 'Live').click();
    await expect(page.getByRole('searchbox', { name: 'In allen Aufnahmen suchen' })).toBeVisible();
    await expect(sidebar(page)).toHaveCount(0);
  });

  test('der erste Tabstopp überspringt die Leiste', async ({ page }) => {
    await page.goto('/settings');
    await expect(heading(page, 'Einstellungen')).toBeVisible();
    await page.keyboard.press('Tab');
    const skip = page.getByRole('button', { name: 'Zum Inhalt der Seite' });
    await expect(skip).toBeFocused();
    await page.keyboard.press('Enter');
    await page.keyboard.press('Tab');
    expect(await page.evaluate(() => !!document.activeElement?.closest('nav[aria-label="Hauptnavigation"]'))).toBe(false);
    expect(await page.evaluate(() => document.activeElement !== document.body)).toBe(true);
  });

  test('der Hinweis unten lässt sich schließen und bleibt beim Wechsel der Seite stehen', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'Transkribieren', exact: true }).click();
    await expect(notice(page)).toContainText('Bitte mindestens eine Aufnahme wählen.');
    await entry(page, 'Einstellungen').click();
    await expect(heading(page, 'Einstellungen')).toBeVisible();
    await expect(notice(page)).toBeVisible();
    await notice(page).getByRole('button', { name: 'Schließen' }).click();
    await expect(notice(page)).toHaveCount(0);
  });

  test('wer den Editor über die Leiste verlässt, behält die offene Eingabe', async ({ page, app }) => {
    await openEditor(page);
    await selectWord(page, 'Gespräch.');
    await page.keyboard.type('Interview.');
    await entry(page, 'Alle Aufnahmen').click();
    await expect(heading(page, 'Bibliothek')).toBeVisible();
    await expect.poll(() => JSON.stringify(annotationsOf(app, INTERVIEW))).toContain('Interview.');
  });

  test('höchstens ein gefüllter Knopf je Seite', async ({ page }) => {
    for (const path of ['/', '/live', '/editor', '/recording?stem=Neue%20Aufnahme', '/settings#transkribieren', '/settings#programme', '/settings#modelle', '/settings#ocr', '/settings#system']) {
      await page.goto(path);
      await expect(entry(page, 'Einstellungen')).toBeVisible();
      await page.waitForTimeout(800); // until the page has what it asked the server for
      // the look is the point here: a button filled with ink or with the signal green
      const filled = await page.evaluate(() => {
        const probe = document.body.appendChild(document.createElement('i'));
        const fills = ['--color-green-100', '--color-neutral-100'].map(c => {
          probe.style.background = `hsl(var(${c}))`;
          return getComputedStyle(probe).backgroundColor;
        });
        probe.remove();
        return [...document.querySelectorAll('button, a, label')]
          .filter(e => e.checkVisibility() && e.getClientRects().length && getComputedStyle(e).opacity !== '0' && fills.includes(getComputedStyle(e).backgroundColor) && (e.textContent ?? '').trim())
          .map(e => e.textContent!.trim());
      });
      expect(filled.length, `${path}: ${filled.join(', ')}`).toBeLessThanOrEqual(1);
    }
  });

  test('ist alles da, steht nichts von Downloads auf der Seite', async ({ page }) => {
    await page.goto('/editor');
    await expect(page.getByRole('heading', { level: 1, name: /^Papierfabrik/ })).toBeVisible();
    await page.waitForTimeout(1500);
    await expect(page.getByText(/Download/)).toHaveCount(0);
  });
});

test.describe('wenn ein Modell fehlt', () => {
  test.use({ appOptions: { missing: ['whisper-base'] } });

  test('ein gescheiterter Download steht in der Seitenleiste und kann in den Einstellungen wiederholt werden', async ({ page }) => {
    await page.goto('/');
    const failed = sidebar(page).getByRole('link', { name: 'Download fehlgeschlagen: Spracherkennung' });
    const again = page.getByRole('button', { name: 'Spracherkennung herunterladen' });

    // it leads to the package that is missing, not just to the settings
    await failed.click();
    await expect(again).toBeInViewport();
    const row = page.getByRole('listitem', { name: 'Spracherkennung', exact: true });
    await expect(row).toContainText('Download fehlgeschlagen. Ist der Rechner mit dem Internet verbunden?');
    await row.getByText('Einzelheiten').click();
    await expect(row.getByText(/^Spracherkennung \(Whisper base\): /)).toBeVisible();

    // also from another category of the settings, which is where the navigation leads
    await page.getByRole('navigation', { name: 'Kategorien der Einstellungen' }).getByRole('link', { name: 'Transkribieren' }).click();
    await expect(again).toHaveCount(0);
    await failed.click();
    await expect(again).toBeInViewport();

    // it asks for the download again; offline it fails again and can be repeated once more
    const asked = page.waitForResponse(r => r.url().endsWith('/api/packages/download'));
    await again.click();
    const answer = await asked;
    expect(answer.request().postDataJSON()).toEqual({ id: 'speech' });
    expect(answer.status()).toBe(200);
    await expect(again).toBeEnabled();
  });
});
