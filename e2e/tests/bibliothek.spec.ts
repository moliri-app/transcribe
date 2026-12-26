// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { TESTDATA } from '../app.mjs';
import { choose, expect, INTERVIEW, KORRIGIERT, names, notice, queue, row, rows, selection, sidebar, test, transcript } from './fixtures';

type Page = import('@playwright/test').Page;
const NEU = 'Neue Aufnahme';
const recording = (name: string) => ({ name, mimeType: 'audio/mpeg', buffer: readFileSync(join(TESTDATA, 'audio', `${NEU}.mp3`)) });
const addFiles = (page: Page, ...files: string[]) => page.locator('header').getByLabel('Dateien hinzufügen').setInputFiles(files.map(recording));
/** a job waits instead of failing at once (the tests have no real models) */
const pause = async (page: Page) => expect((await page.request.post('/api/queue/pause')).ok()).toBe(true);

test.describe('Bibliothek', () => {
  test('alle Dateien stehen in einer Liste nach Tagen; ein Klick öffnet sie, zurück geht es an dieselbe Stelle', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: 'Alle' })).toBeVisible();
    await expect(rows(page)).toHaveCount(3);
    await expect(page.getByRole('list', { name: 'Aufnahmen und Bilder' }).getByRole('heading').first()).toBeVisible();
    await expect(row(page, KORRIGIERT)).toContainText('0:35');
    await expect(row(page, KORRIGIERT)).toContainText('Guten Tag.');
    await expect(row(page, NEU)).toContainText('Noch nicht transkribiert');
    // no buttons in the row but its "…"
    await expect(row(page, NEU).getByRole('button')).toHaveCount(1);

    await row(page, KORRIGIERT).getByRole('link').click();
    await expect(page).toHaveURL(/\/editor\?stem=Papierfabrik/);
    await expect(transcript(page).getByRole('button', { name: 'Interviewerin', exact: true }).first()).toBeVisible();
    await page.getByRole('link', { name: 'Zurück zur Bibliothek' }).click();
    await expect(row(page, KORRIGIERT).getByRole('link')).toBeFocused();

    // a file without a transcript opens on the page that makes one
    await row(page, NEU).getByRole('link').click();
    await expect(page).toHaveURL(/\/recording\?stem=Neue/);
    await expect(page.getByRole('button', { name: 'Transkribieren', exact: true })).toBeVisible();
  });

  test('gescheitert: die Zeile sagt es in klaren Worten, die Einzelheiten stehen in der Vorschau, „Erneut versuchen“ im Menü', async ({ page }) => {
    await page.goto('/');
    await expect(row(page, INTERVIEW)).toContainText('Beim Transkribieren ist etwas schiefgegangen.');
    await expect(row(page, INTERVIEW)).not.toContainText('Speicher voll');

    await page.getByRole('button', { name: 'Vorschau neben der Liste' }).click();
    await row(page, INTERVIEW).getByRole('link').click();
    const preview = page.getByRole('region', { name: 'Vorschau' });
    await preview.getByText('Einzelheiten').click();
    await expect(preview).toContainText('Speicher voll');

    await pause(page);
    await choose(page, INTERVIEW, 'Erneut versuchen');
    await expect(row(page, INTERVIEW)).toContainText('Wartet');
    await choose(page, INTERVIEW, 'Abbrechen');
    // cancelled, the transcript it had before is there again
    await expect(row(page, INTERVIEW)).toContainText('Guten Tag.');
  });

  test('ein Fehler lässt sich ausblenden, dann steht der Text wieder da', async ({ page }) => {
    await page.goto('/');
    await choose(page, INTERVIEW, 'Fehler ausblenden');
    await expect(row(page, INTERVIEW)).toContainText('Guten Tag.');
  });

  test('eine hinzugefügte Datei steht in der Liste, bevor der Server alle Dateien durchgesehen hat', async ({ page }) => {
    await page.goto('/');
    await expect(rows(page)).toHaveCount(3);
    await pause(page);
    let answer = () => {};
    const held = new Promise<void>(r => { answer = r; });
    await page.route('**/api/index*', async route => { await held; await route.continue(); });
    await addFiles(page, 'Gespräch Kühn.mp3');
    await expect(row(page, 'Gespräch Kühn')).toContainText('Wartet');
    // the server's list takes over, with what it knows of the file
    answer();
    await expect(row(page, 'Gespräch Kühn')).toContainText('0:10');
    await expect(rows(page)).toHaveCount(4);
  });

  test('hinzugefügte Dateien starten sofort; der Hinweis bietet an, die Optionen zu ändern, auch danach noch', async ({ page, app }) => {
    await page.goto('/');
    await pause(page);
    await addFiles(page, 'Gespräch Kühn.mp3');
    await expect(notice(page)).toContainText('„Gespräch Kühn“ wird transkribiert.');
    await expect(row(page, 'Gespräch Kühn')).toContainText('Wartet');
    expect(readFileSync(join(app.dataDir, 'audio', 'Gespräch Kühn.mp3')).length).toBeGreaterThan(1000);
    expect((await queue(page)).at(-1).options.speakers).toBeNull();

    await notice(page).getByRole('button', { name: 'Optionen ändern' }).click();
    const dlg = page.getByRole('dialog', { name: 'Optionen ändern' });
    await dlg.getByRole('combobox', { name: 'Sprecher' }).selectOption('2');
    await dlg.getByRole('button', { name: 'Neu starten' }).click();
    await expect(notice(page)).toContainText('Eine Datei startet neu mit deinen Optionen.');
    const jobs = (await queue(page)).filter(j => j.audio === 'Gespräch Kühn.mp3');
    expect(jobs).toHaveLength(1);
    expect(jobs[0]).toMatchObject({ status: 'queued', options: { speakers: 2 } });

    // the same from the menu of the row, beginning with what was chosen
    await choose(page, 'Gespräch Kühn', 'Optionen ändern');
    await expect(dlg.getByRole('combobox', { name: 'Sprecher' })).toHaveValue('2');
    await dlg.getByRole('button', { name: 'Abbrechen' }).click();

    // the tests have no real models, so it fails in the end, and the row says so
    await page.getByRole('status').filter({ hasText: 'Pausiert' }).getByRole('button', { name: 'Fortsetzen' }).click();
    await expect(row(page, 'Gespräch Kühn')).toContainText('schiefgegangen', { timeout: 15_000 });
  });

  test('mehrere Dateien auf einmal, ins Fenster gezogen; was keine Aufnahme ist, wird übersprungen', async ({ page }) => {
    await page.goto('/settings');
    await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible();
    await pause(page);
    const bytes = [...readFileSync(join(TESTDATA, 'audio', `${NEU}.mp3`))];
    const data = await page.evaluateHandle(b => {
      const d = new DataTransfer();
      for (const n of ['Eins.mp3', 'Zwei.mp3']) d.items.add(new File([new Uint8Array(b)], n, { type: 'audio/mpeg' }));
      d.items.add(new File(['x'], 'Notiz.txt', { type: 'text/plain' }));
      return d;
    }, bytes);
    await page.dispatchEvent('body', 'dragenter', { dataTransfer: data });
    await page.dispatchEvent('body', 'dragover', { dataTransfer: data });
    await page.dispatchEvent('body', 'drop', { dataTransfer: data });
    await expect(notice(page)).toContainText('2 Aufnahmen werden transkribiert.');
    await expect(notice(page)).toContainText('Eine andere Datei wurde übersprungen.');
    await notice(page).getByRole('link', { name: 'Zur Bibliothek' }).click();
    await expect(row(page, 'Eins')).toContainText('Wartet');
    await expect(row(page, 'Zwei')).toContainText('Wartet');
  });

  test('wer in den Einstellungen „erst fragen“ gewählt hat, wählt die Optionen, bevor etwas startet', async ({ page, app }) => {
    app.writeJSON('settings.json', { ...app.json('settings.json'), dropMode: 'ask', dropChosen: true });
    await page.goto('/');
    await addFiles(page, 'Erst fragen.mp3');
    const dlg = page.getByRole('dialog', { name: 'Eine Datei transkribieren' });
    await expect(dlg).toContainText('Erst fragen');
    await dlg.getByRole('button', { name: 'Später' }).click();
    await expect(notice(page)).toContainText('Eine Datei liegt in der Bibliothek, nicht transkribiert.');
    await expect(row(page, 'Erst fragen')).toContainText('Noch nicht transkribiert');
    expect((await queue(page)).map(j => j.audio)).not.toContain('Erst fragen.mp3');
  });

  test('in den Papierkorb und zurück: nichts ist gelöscht, „Rückgängig“ holt es wieder', async ({ page, app }) => {
    await page.goto('/');
    await pause(page);
    await choose(page, NEU, 'Transkribieren');
    await expect(row(page, NEU)).toContainText('Wartet');
    await choose(page, NEU, 'In den Papierkorb');
    await expect(notice(page)).toContainText(`„${NEU}“ liegt im Papierkorb.`);
    await expect(row(page, NEU)).toHaveCount(0);
    expect(existsSync(join(app.dataDir, 'audio', `${NEU}.mp3`))).toBe(true);

    // what waited was cancelled with it; undone, it waits again
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(row(page, NEU)).toContainText('Wartet');

    await choose(page, KORRIGIERT, 'In den Papierkorb');
    await sidebar(page).getByRole('link', { name: 'Papierkorb' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Papierkorb' })).toBeVisible();
    await expect(rows(page)).toHaveCount(1);
    await choose(page, KORRIGIERT, 'Zurücklegen');
    await expect(page.getByText('Der Papierkorb ist leer')).toBeVisible();
    await sidebar(page).getByRole('link', { name: 'Alle', exact: true }).click();
    await expect(row(page, KORRIGIERT)).toBeVisible();
  });

  test('endgültig gelöscht wird nur aus dem Papierkorb, nach einer Rückfrage, die sagt, was mitgeht', async ({ page, app }) => {
    await page.goto('/');
    await choose(page, KORRIGIERT, 'In den Papierkorb');
    await sidebar(page).getByRole('link', { name: 'Papierkorb' }).click();
    await page.getByRole('button', { name: 'Papierkorb leeren' }).click();
    const ask = page.getByRole('dialog', { name: `„${KORRIGIERT}“ endgültig löschen?` });
    await expect(ask).toContainText('von diesem Computer gelöscht');
    await expect(ask).toContainText('1 Korrektur von Hand und 2 Clips');
    await expect(ask).toContainText('nicht rückgängig');

    // Escape closes the question like „Abbrechen“
    await page.keyboard.press('Escape');
    await expect(ask).toBeHidden();
    await expect(rows(page)).toHaveCount(1);

    await choose(page, KORRIGIERT, 'Endgültig löschen');
    await ask.getByRole('button', { name: 'Endgültig löschen' }).click();
    await expect(notice(page)).toContainText(`„${KORRIGIERT}“ ist gelöscht.`);
    await expect(rows(page)).toHaveCount(0);
    expect(existsSync(join(app.dataDir, 'audio', `${KORRIGIERT}.mp3`))).toBe(false);
    expect(existsSync(join(app.dataDir, 'results', KORRIGIERT))).toBe(false);
    // its finished job went from the queue with it
    expect((await queue(page)).map(j => j.audio)).not.toContain(`${KORRIGIERT}.mp3`);
  });

  test('mehrere auswählen: die Leiste unten verschlagwortet sie und legt sie in den Papierkorb, jeweils in einer Anfrage', async ({ page }) => {
    await page.goto('/');
    const changes: string[] = [];
    page.on('request', r => r.method() === 'POST' && r.url().endsWith('/api/recordings') && changes.push(r.url()));
    await expect(selection(page)).toHaveCount(0);
    await rows(page).nth(0).getByRole('checkbox').click();
    await rows(page).nth(2).getByRole('checkbox').click({ modifiers: ['Shift'] });
    await expect(selection(page)).toContainText('3 ausgewählt');

    await selection(page).getByRole('button', { name: 'Schlagworte' }).click();
    const dlg = page.getByRole('dialog', { name: 'Schlagworte für 3 Dateien hinzufügen' });
    await dlg.getByRole('textbox', { name: 'Schlagworte' }).fill('Papierfabrik, 2026');
    await dlg.getByRole('button', { name: 'Schlagworte hinzufügen' }).click();
    await expect(sidebar(page).getByRole('link', { name: 'Papierfabrik', exact: true })).toBeVisible();
    await expect(row(page, NEU)).toContainText('Papierfabrik');
    expect(changes).toHaveLength(1);
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(sidebar(page).getByRole('link', { name: 'Papierfabrik', exact: true })).toHaveCount(0);

    await expect.poll(() => changes.length).toBe(3); // undoing it takes one per tag
    changes.length = 0;
    await page.keyboard.press('Control+a');
    await selection(page).getByRole('button', { name: 'In den Papierkorb' }).click();
    await expect(notice(page)).toContainText('3 Dateien liegen im Papierkorb.');
    await expect(rows(page)).toHaveCount(0);
    expect(changes).toHaveLength(1);
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(rows(page)).toHaveCount(3);
    await expect(selection(page)).toHaveCount(0);
  });

  test('alles geht mit der Tastatur: Pfeile, Leertaste, Menü und Entf', async ({ page }) => {
    await page.goto('/');
    await expect(rows(page)).toHaveCount(3);
    const [first, second] = await names(page);
    await row(page, first!).getByRole('link').focus();
    await page.keyboard.press('ArrowDown');
    await expect(row(page, second!).getByRole('link')).toBeFocused();
    // one stop for the Tab key per control, not one per row
    await expect(rows(page).locator('[tabindex="0"]')).toHaveCount(3);

    await page.keyboard.press('Space');
    await expect(row(page, second!).getByRole('checkbox')).toBeChecked();
    await page.keyboard.press('Escape');
    await expect(selection(page)).toHaveCount(0);

    await row(page, second!).getByRole('button', { name: /^Mehr zu/ }).focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('menuitem').first()).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('menu')).toHaveCount(0);
    await expect(row(page, second!).getByRole('button', { name: /^Mehr zu/ })).toBeFocused();

    // the row is gone, the focus goes to the one in its place
    await page.keyboard.press('Delete');
    await expect(rows(page)).toHaveCount(2);
    await expect(rows(page).getByRole('link').and(page.locator(':focus'))).toHaveCount(1);
  });

  test('die rechte Maustaste öffnet dasselbe Menü wie „…“', async ({ page }) => {
    await page.goto('/');
    await row(page, NEU).getByRole('button', { name: `Mehr zu ${NEU}` }).click();
    const entries = await page.getByRole('menuitem').allTextContents();
    await page.keyboard.press('Escape');
    await row(page, NEU).click({ button: 'right' });
    await expect(page.getByRole('menuitem')).toHaveText(entries);
    expect(entries).toEqual(['Öffnen', 'Anhören', 'Transkribieren', 'Name und Schlagworte', 'Details zur Datei', 'In den Papierkorb']);
  });

  test('eine Aufnahme benennen und verschlagworten; die Schlagworte stehen in der Seitenleiste', async ({ page, app }) => {
    await page.goto('/');
    await choose(page, KORRIGIERT, 'Name und Schlagworte');
    const dlg = page.getByRole('dialog', { name: 'Name und Schlagworte' });
    await expect(dlg).toContainText(`Die Datei heißt weiter „${KORRIGIERT}“`);
    await dlg.getByRole('textbox', { name: 'Name' }).fill('Herr Berger erzählt');
    await dlg.getByRole('textbox', { name: 'Schlagworte' }).fill('Zeitzeugen, Papierfabrik');
    await dlg.getByRole('button', { name: 'Speichern' }).click();
    await expect(dlg).toBeHidden();
    await expect(row(page, 'Herr Berger erzählt')).toContainText('Zeitzeugen');
    expect(app.json('library.json').recordings[KORRIGIERT]).toEqual({ title: 'Herr Berger erzählt', tags: ['Zeitzeugen', 'Papierfabrik'] });

    // a tag is an area of the library, with only its recordings
    await sidebar(page).getByRole('link', { name: 'Zeitzeugen', exact: true }).click();
    await expect(sidebar(page).getByRole('link', { name: 'Zeitzeugen', exact: true })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('heading', { level: 1, name: 'Zeitzeugen' })).toBeVisible();
    await expect(rows(page)).toHaveCount(1);

    // opened, it is named so too, with its tags
    await row(page, 'Herr Berger erzählt').getByRole('link').click();
    await expect(page.getByRole('heading', { level: 1, name: 'Herr Berger erzählt' })).toBeVisible();
    await expect(page.getByRole('list', { name: 'Schlagworte dieser Aufnahme' }).getByRole('link', { name: 'Papierfabrik' })).toBeVisible();
  });

  test('filtern, sortieren und die Liste nach Wörtern eingrenzen', async ({ page }) => {
    await page.goto('/');
    await expect(rows(page)).toHaveCount(3);
    const filter = page.getByRole('navigation', { name: 'Filter' });
    await filter.getByRole('link', { name: 'Offen 1' }).click();
    await expect(page).toHaveURL(/show=todo/);
    await expect(rows(page).getByRole('link')).toHaveAccessibleName(NEU);
    await filter.getByRole('link', { name: 'Bilder' }).click();
    await expect(page.getByText('Keine Bilder hier')).toBeVisible();
    await filter.getByRole('link', { name: 'Alle' }).click();

    await page.getByRole('combobox', { name: 'Sortieren nach' }).selectOption('name');
    await expect.poll(() => names(page)).toEqual([NEU, INTERVIEW, KORRIGIERT]);
    await page.reload();
    await expect.poll(() => names(page)).toEqual([NEU, INTERVIEW, KORRIGIERT]);

    const words = page.getByRole('searchbox', { name: 'Diese Liste filtern' });
    await words.fill('interviewerin');
    await expect(rows(page).getByRole('link')).toHaveAccessibleName(KORRIGIERT);
    // also by what stands far down in the text
    await words.fill('filze waschen');
    await expect.poll(() => names(page)).toEqual([INTERVIEW, KORRIGIERT]);
    await words.fill('gibt es nicht');
    await expect(page.getByText('Nichts gefunden zu „gibt es nicht“.')).toBeVisible();
  });

  test('die Vorschau zeigt den Text neben der Liste und bleibt eingeschaltet; ein Doppelklick öffnet', async ({ page }) => {
    await page.goto('/');
    const preview = page.getByRole('region', { name: 'Vorschau' });
    await expect(preview).toHaveCount(0);
    await page.getByRole('button', { name: 'Vorschau neben der Liste' }).click();
    await row(page, KORRIGIERT).getByRole('link').click();
    await expect(preview.getByRole('heading', { name: KORRIGIERT })).toBeVisible();
    await expect(preview).toContainText('Lehrling an die große Papiermaschine');
    await expect(preview).toContainText('Interviewerin');
    await expect(page).not.toHaveURL(/editor/);
    await page.reload();
    await expect(preview).toBeVisible();

    await row(page, INTERVIEW).getByRole('link').dblclick();
    await expect(page).toHaveURL(/\/editor\?stem=Papierfabrik%20Interview/);

    // no room for it in a narrower window: a click opens at once
    await page.setViewportSize({ width: 1000, height: 800 });
    await page.goto('/');
    await expect(rows(page)).toHaveCount(3);
    await expect(preview).toHaveCount(0);
    await row(page, KORRIGIERT).getByRole('link').click();
    await expect(page).toHaveURL(/\/editor/);
  });

  test('ein langer Name bleibt in jedem Fenster in seiner Zeile, und die Seite wird nie breiter als das Fenster', async ({ page, app }) => {
    app.writeJSON('library.json', { recordings: { [NEU]: { title: 'Zeitzeuge Berger über die Papierfabrik und den langen Winter 1963', tags: ['Zeitzeugen', 'Papierfabrik'] } } });
    await page.goto('/');
    await expect(rows(page)).toHaveCount(3);
    for (const width of [1440, 1200, 1000, 820, 640, 480, 360]) {
      await page.setViewportSize({ width, height: 800 });
      for (const r of await rows(page).all()) expect((await r.boundingBox())!.height, `row at ${width} px`).toBeLessThanOrEqual(72);
      expect((await row(page, 'Zeitzeuge Berger über die Papierfabrik und den langen Winter 1963').getByText(/^Zeitzeuge Berger/).boundingBox())!.width, `name at ${width} px`).toBeGreaterThan(90);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), `${width} px`).toBe(true);
    }
  });

  test('reinhören: unten erscheint die Abspielleiste, eine andere Aufnahme übernimmt sie', async ({ page }) => {
    await page.goto('/');
    await choose(page, NEU, 'Anhören');
    const bar = page.getByRole('region', { name: 'Wiedergabe' });
    await expect(bar).toContainText(NEU);
    await expect.poll(() => bar.locator('audio').evaluate((a: HTMLAudioElement) => a.currentTime)).toBeGreaterThan(0);
    await choose(page, INTERVIEW, 'Anhören');
    await expect(bar).toContainText(INTERVIEW);
    await bar.getByRole('button', { name: 'Wiedergabe schließen' }).click();
    await expect(bar).toHaveCount(0);
  });

  test('die Details einer Aufnahme: Dateiname, Ort, Größe, Datum und Transkript', async ({ page, app }) => {
    await page.goto('/');
    await choose(page, KORRIGIERT, 'Details zur Datei');
    const dlg = page.getByRole('dialog', { name: KORRIGIERT });
    await expect(dlg).toContainText(`${KORRIGIERT}.mp3`);
    await expect(dlg).toContainText(join(app.dataDir, 'audio'));
    await expect(dlg).toContainText('211 KB');
    await expect(dlg).toContainText('0:35');
    await expect(dlg).toContainText('Geändert');
    await expect(dlg).toContainText('1 Korrektur von Hand · 2 Clips');
    await expect(dlg.getByRole('button', { name: 'Abspielen' })).toBeVisible();
    await dlg.getByRole('button', { name: 'Schließen' }).click();
    await expect(dlg).toBeHidden();
  });
});

test.describe('Große Bibliothek', () => {
  test.use({ appOptions: { big: 2000 } });
  // writing the files counts too
  test.describe.configure({ timeout: 120_000 });

  test('2.000 Dateien: nur die Zeilen im Blick sind in der Seite, alles auswählen und in den Papierkorb geht auf einmal', async ({ page }) => {
    await page.goto('/');
    await expect(rows(page).first()).toHaveAttribute('aria-setsize', '2003', { timeout: 30_000 });
    expect(await rows(page).count()).toBeLessThan(60);

    // the last one is there, and the way back to the top
    await rows(page).first().getByRole('link').focus();
    await page.keyboard.press('End');
    await expect(page.locator('[aria-posinset="2003"]')).toBeInViewport();
    expect(await rows(page).count()).toBeLessThan(60);
    await page.keyboard.press('Home');
    await expect(page.locator('[aria-posinset="1"]')).toBeInViewport();

    await page.keyboard.press('Control+a');
    await expect(selection(page)).toContainText('2.003 ausgewählt');
    await selection(page).getByRole('button', { name: 'In den Papierkorb' }).click();
    await expect(notice(page)).toContainText('2.003 Dateien liegen im Papierkorb.');
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(rows(page).first()).toHaveAttribute('aria-setsize', '2003');
  });
});
