// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { existsSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { MIKROFONE, TESTDATA } from '../app.mjs';
import { choose, dialog, expect, INTERVIEW, names, notice, queue, recordingName, row, rows, sidebar, test, transcript, type App } from './fixtures';

// testdata/live holds seven recordings: three started by hand (a meeting mixing microphone and system
// audio, notes on a school tour, an English webinar) and four that programs asked for over the API
// (Moliri sent audio or had the app listen, one of them broke off; a web page sent a test). The notes
// on the school tour saved their sound.
type Page = import('@playwright/test').Page;
const text = (page: Page) => page.getByRole('log', { name: 'Text der Aufnahme' });
const TOUR = '20261027-143002-4';
const TOUR_NAME = '27. Okt. 2026, Notizen zur Führung mit der Grundschule';
const MEETING_NAME = '28. Okt. 2026, Guten Morgen zusammen, ich teile mal';
const filter = (page: Page, name: string) => page.getByRole('navigation', { name: 'Filter' }).getByRole('link', { name });

test.describe('Live recordings in the library', () => {
  test.use({ appOptions: { live: true } });

  test('they stand among all others, and in a section of their own by where they came from', async ({ page }) => {
    await page.goto('/');
    await expect(rows(page)).toHaveCount(10);
    await expect(row(page, MEETING_NAME)).toContainText('Live');
    await sidebar(page).getByRole('link', { name: 'Live', exact: true }).click();
    await expect(rows(page)).toHaveCount(7);
    await expect(row(page, MEETING_NAME)).toContainText('Die Papierfabrik bekommt');
    await filter(page, 'Aus Programmen').click();
    await expect(rows(page)).toHaveCount(4);
    await expect(rows(page).filter({ hasText: 'Das Mikrofon ließ sich nicht öffnen' })).toHaveCount(1);
    await filter(page, 'Von Hand').click();
    await expect(rows(page)).toHaveCount(3);
    await filter(page, 'Diktate').click();
    await expect(rows(page)).toHaveCount(0);
  });

  test('a recording opens on its page, also from an old address, and leads back to its row', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await page.goto('/?in=live');
    await row(page, MEETING_NAME).getByRole('link').click();
    await expect(recordingName(page, MEETING_NAME)).toBeVisible();
    await expect(text(page)).toContainText('Die Papierfabrik bekommt den großen Raum im Erdgeschoss');
    await page.getByRole('link', { name: 'Zurück zur Bibliothek' }).click();
    await expect(row(page, MEETING_NAME).getByRole('link')).toBeFocused();

    // what else the address says stays
    await page.goto(`/live?neu&x=1&aufnahme=${TOUR}`);
    await expect(text(page)).toContainText('Notizen zur Führung mit der Grundschule');
    await expect(page).toHaveURL(new RegExp(`/live\\?neu&x=1&aufnahme=${TOUR}$`));
    await page.goto('/live?aufnahme=20200101-000000-1');
    await expect(page.getByRole('heading', { name: 'Aufnahme nicht gefunden' })).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('the list is narrowed down to what was said, and the page of the recording marks it', async ({ page }) => {
    await page.goto('/?in=live');
    await page.getByRole('searchbox', { name: 'Diese Liste filtern' }).fill('eine Absperrung');
    await expect.poll(() => names(page)).toEqual([TOUR_NAME]);
    await row(page, TOUR_NAME).getByRole('link').click();
    await expect(text(page).locator('mark').first()).toHaveText('eine Absperrung');
  });

  test('plays the saved file of a recording, marking the sentence that plays', async ({ page }) => {
    await page.goto(`/live?aufnahme=${TOUR}`);
    await expect(page.getByRole('button', { name: 'Abspielen' })).toBeVisible();
    // a sentence's time plays from there
    await page.getByRole('button', { name: '0:11' }).click();
    await expect(page.getByRole('button', { name: 'Anhalten' })).toBeVisible();
    await expect(text(page).locator('.satz.spielt')).toContainText('Beim Holländer brauchen wir eine Absperrung');
    await page.getByRole('button', { name: 'Anhalten' }).click();
    expect(await page.locator('audio').evaluate((a: HTMLAudioElement) => a.currentTime)).toBeGreaterThan(10.5);
  });

  test('name and tags are kept on the server, also for one without a file', async ({ page }) => {
    await page.goto('/?in=live');
    await choose(page, MEETING_NAME, 'Name und Schlagworte');
    await dialog(page).getByRole('textbox', { name: 'Name' }).fill('Ausstellung, Besprechung 3');
    await dialog(page).getByRole('textbox', { name: 'Schlagworte' }).fill('Ausstellung');
    await dialog(page).getByRole('button', { name: 'Speichern' }).click();
    await expect(row(page, 'Ausstellung, Besprechung 3')).toBeVisible();
    await page.reload();
    await sidebar(page).getByRole('link', { name: 'Ausstellung', exact: true }).click();
    await expect.poll(() => names(page)).toEqual(['Ausstellung, Besprechung 3']);
  });

  test('the trash takes one without a file too, and gives it back', async ({ page, app }) => {
    const file = join(app.dataDir, 'live', '20261028-091204-7.json');
    await page.goto('/?in=live');
    await choose(page, MEETING_NAME, 'In den Papierkorb');
    await expect(rows(page)).toHaveCount(6);
    await notice(page).getByRole('button', { name: 'Rückgängig' }).click();
    await expect(rows(page)).toHaveCount(7);

    await choose(page, MEETING_NAME, 'In den Papierkorb');
    await expect(rows(page)).toHaveCount(6);
    await sidebar(page).getByRole('link', { name: 'Papierkorb' }).click();
    await expect.poll(() => names(page)).toEqual([MEETING_NAME]);
    expect(existsSync(file)).toBe(true);
    await choose(page, MEETING_NAME, 'Endgültig löschen');
    await dialog(page).getByRole('button', { name: /löschen/ }).click();
    await expect(rows(page)).toHaveCount(0);
    await expect.poll(() => existsSync(file)).toBe(false);
  });
});

test.describe('Setting up a recording', () => {
  test('the microphones follow what is plugged in; the system default is a choice of its own', async ({ page, app }) => {
    const plug = (...names: string[]) => writeFileSync(join(app.dataDir, MIKROFONE), names.join('\n'));
    plug('* Mikrofonarray (Realtek Audio)');
    await page.goto('/live');
    const mic = page.getByRole('combobox', { name: 'Mikrofon' });
    const options = mic.getByRole('option');
    await expect(options).toHaveText(['Systemstandard: Mikrofonarray (Realtek Audio)', 'Mikrofonarray (Realtek Audio)']);
    await expect(mic).toHaveValue('');

    // a headset is plugged in and Windows makes it the default: the list changes without reloading
    plug('Mikrofonarray (Realtek Audio)', '* Headset (Jabra Evolve2)');
    await expect(options).toHaveText(['Systemstandard: Headset (Jabra Evolve2)', 'Mikrofonarray (Realtek Audio)', 'Headset (Jabra Evolve2)']);

    // chosen by name, it stays chosen while unplugged
    await mic.selectOption('Headset (Jabra Evolve2)');
    plug('* Mikrofonarray (Realtek Audio)');
    await expect(options).toHaveText(['Systemstandard: Mikrofonarray (Realtek Audio)', 'Headset (Jabra Evolve2) (nicht angeschlossen)', 'Mikrofonarray (Realtek Audio)']);
    await expect(mic).toHaveValue('Headset (Jabra Evolve2)');
    await mic.selectOption('');
    await expect(options).toHaveCount(2);
  });

  test('system audio needs no microphone and brings the reminder to ask for consent; old links to connect programs lead to the settings', async ({ page, app }) => {
    await page.goto('/?in=live');
    await page.getByRole('link', { name: 'Aufnahme einrichten' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Neue Aufnahme' })).toBeVisible();
    const remind = page.getByRole('switch', { name: /An das Einverständnis erinnern/ });
    await expect(page.getByRole('combobox', { name: 'Mikrofon' })).toBeVisible();
    await expect(remind).toHaveCount(0);
    await page.getByRole('radio', { name: /^Systemaudio/ }).check();
    await expect(page.getByRole('combobox', { name: 'Mikrofon' })).toHaveCount(0);
    await expect(remind).toBeChecked();
    await expect.poll(() => app.json('settings.json').liveSource).toBe('system');

    await page.goto('/live?verbinden');
    await expect(page).toHaveURL(/\/settings#programme$/);
    await expect(page.getByRole('heading', { name: 'Zugriff' })).toBeVisible();
  });

  test('my voice: own words, what they are heard as, and spoken punctuation, kept in the settings', async ({ page, app }) => {
    test.slow(); // many steps, each of which takes seconds on a busy computer
    await page.goto('/settings#stimme');
    const stimme = page.getByRole('region', { name: 'Meine Stimme' });
    await expect(stimme.getByRole('combobox', { name: 'Sprachen' })).toBeVisible();
    const feld = stimme.getByRole('textbox', { name: 'Meine Wörter' });
    await feld.fill('Moliri');
    await feld.press('Enter');
    await feld.fill('Obeya');
    await feld.press('Enter');
    await feld.fill('moliri'); // there already
    await feld.press('Enter');
    await expect(stimme.getByRole('button', { name: /entfernen$/ })).toHaveCount(2);
    await stimme.getByRole('button', { name: 'Moliri entfernen' }).click();

    // a word that is not among the own ones yet becomes one
    const heard = stimme.getByRole('group', { name: 'Gehört als' });
    const hear = async (spelling: string, own: string) => {
      await heard.getByRole('textbox', { name: 'Live-Text schreibt' }).fill(spelling);
      await heard.getByLabel('Mein Wort').fill(own);
      await heard.getByRole('button', { name: 'Hinzufügen' }).click();
    };
    await hear('O Bayer', 'Obeya');
    await hear('Kiesel Berg', 'Kieselberg');
    await expect(heard.getByRole('listitem')).toHaveCount(2);
    await expect(stimme.getByRole('button', { name: 'Kieselberg entfernen' })).toBeVisible();
    await expect.poll(() => app.json('settings.json').liveHeard).toEqual({ Obeya: ['O Bayer'], Kieselberg: ['Kiesel Berg'] });
    await heard.getByRole('button', { name: 'O Bayer entfernen' }).click();
    // without the word, what it was heard as goes too
    await stimme.getByRole('button', { name: 'Kieselberg entfernen' }).click();
    await expect(heard.getByRole('listitem')).toHaveCount(0);
    await expect.poll(() => app.json('settings.json').liveHeard).toBeUndefined();

    const ansagen = stimme.getByRole('switch', { name: /Satzzeichen ansagen/ });
    await expect(ansagen).toBeChecked();
    await ansagen.click();
    await page.reload();
    await expect(stimme.getByRole('button', { name: /entfernen$/ })).toHaveCount(1);
    await expect(ansagen).not.toBeChecked();
  });

  test('own words entered and removed in quick succession are all kept, whichever request arrives first', async ({ page, app }) => {
    test.slow();
    // every request to save them waits until the test lets it through
    const held: (() => Promise<void>)[] = [];
    await page.route('**/api/live/words', (route) => {
      held.push(async () => {
        const answered = page.waitForResponse((r) => r.request() === route.request());
        await route.continue();
        await answered;
      });
    });
    await page.goto('/settings#stimme');
    const stimme = page.getByRole('region', { name: 'Meine Stimme' });
    const words = stimme.getByRole('button', { name: /entfernen$/ });
    const feld = stimme.getByRole('textbox', { name: 'Meine Wörter' });
    const add = async (word: string) => {
      await feld.fill(word);
      await feld.press('Enter');
    };
    const saved = () => app.json('settings.json').liveWords;

    // the first one is answered while the second is on its way, and a third is typed after that
    await add('Moliri');
    await add('Obeya');
    await expect.poll(() => held.length).toBe(2);
    await held[0]();
    await expect.poll(saved).toEqual(['Moliri']);
    await add('Kieselberg');
    await expect(words).toHaveCount(3);
    await stimme.getByRole('button', { name: 'Obeya entfernen' }).click();
    await expect(words).toHaveCount(2);

    // the last one overtakes the two before it
    await expect.poll(() => held.length).toBe(4);
    await held[3]();
    await held[2]();
    await held[1]();
    await expect(words).toHaveCount(2);
    expect(saved()).toEqual(['Moliri', 'Kieselberg']);
    await page.reload();
    await expect(words).toHaveCount(2);
    await expect(stimme.getByRole('button', { name: 'Kieselberg entfernen' })).toBeVisible();
  });

  test('own words entered right before the page is reloaded are kept', async ({ page, app }) => {
    await page.goto('/settings#stimme');
    const feld = page.getByRole('region', { name: 'Meine Stimme' }).getByRole('textbox', { name: 'Meine Wörter' });
    await expect(feld).toBeVisible();
    const words = Array.from({ length: 12 }, (_, i) => `Wort ${i + 1}`);
    await feld.evaluate((el: HTMLInputElement, words) => {
      for (const w of words) {
        el.value = w;
        el.dispatchEvent(new Event('input', { bubbles: true }));
        el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
      }
      location.reload();
    }, words);
    // they are on their way while the page loads anew, on a busy computer for longer than usual
    await expect.poll(() => app.json('settings.json').liveWords, { timeout: 25_000 }).toEqual(words);
    await expect(page.getByRole('button', { name: /^Wort \d+ entfernen$/ })).toHaveCount(12);
  });
});

test.describe('Recording', () => {
  // the interview stands in for the microphone and the system audio, the service for the models
  const sound = join(TESTDATA, 'audio', `${INTERVIEW}.mp3`);
  test.use({ appOptions: { api: true, env: { TRANSCRIBE_LIVE_INPUT: sound, TRANSCRIBE_LIVE_SYSTEM_INPUT: sound } } });
  const service = async (page: Page, app: App) =>
    expect((await page.request.post('/api/prefs', { data: { recognition: 'api', api: { provider: 'custom', url: `${app.apiUrl}/v1` } } })).ok()).toBe(true);
  const record = (page: Page) => sidebar(page).getByRole('button', { name: 'Aufnehmen' });
  const stop = (page: Page) => sidebar(page).getByRole('button', { name: /^Beenden/ });
  const naming = (page: Page) => page.getByRole('dialog', { name: 'Aufnahme benennen' });

  test('starts and stops from any page, asks for the name and is transcribed in full by itself', async ({ page, app }) => {
    await service(page, app);
    await page.goto('/settings');
    await record(page).click();
    await expect(page).toHaveURL(/\/live\?aufnahme=/);
    await expect(text(page)).toContainText('Berger', { timeout: 20_000 });

    // it runs on elsewhere, and the list says so
    await sidebar(page).getByRole('link', { name: 'Alle', exact: true }).click();
    await expect(rows(page).filter({ hasText: 'Nimmt auf' })).toHaveCount(1);
    await stop(page).click();
    const name = naming(page).getByRole('textbox', { name: 'Name' });
    await expect(name).toHaveValue(/\d{4}, Guten Tag/, { timeout: 15_000 });
    await expect(name).toBeFocused();
    await page.keyboard.type('Besuch bei Herrn Berger'); // selected, so it is replaced
    await page.keyboard.press('Enter');
    await expect(naming(page)).toHaveCount(0);
    await expect(notice(page)).toContainText('„Besuch bei Herrn Berger“');

    const jobs = await queue(page);
    expect(jobs.at(-1).audio).toMatch(/^Live /);
    expect(jobs.at(-1).options.speakers).toBeNull(); // found by itself
    await expect.poll(async () => (await queue(page)).at(-1).status, { timeout: 20_000 }).toBe('done');
    await row(page, 'Besuch bei Herrn Berger').getByRole('link').click();
    await expect(page).toHaveURL(/\/editor\?stem=Live/);
    await expect(recordingName(page, 'Besuch bei Herrn Berger')).toBeVisible();
  });

  test('on its own page it ends in the transcript; the suggested name stays when nobody chooses one', async ({ page, app }) => {
    await service(page, app);
    await page.goto('/live');
    await page.getByRole('main').getByRole('button', { name: 'Aufnahme starten' }).click();
    await expect(text(page)).toContainText('Berger', { timeout: 20_000 });
    await page.getByRole('group', { name: 'Aufnahme', exact: true }).getByRole('button', { name: 'Beenden' }).click();
    await expect(naming(page)).toBeVisible({ timeout: 15_000 });
    await page.keyboard.press('Escape');
    await expect(page).toHaveURL(/\/editor\?stem=Live/, { timeout: 20_000 });
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Guten Tag');
    await expect(transcript(page).getByRole('button', { name: 'Sprecher 1', exact: true })).toBeVisible();
    await expect(notice(page).filter({ hasText: 'Korrekturen' })).toHaveCount(0); // it is the first transcript
  });

  test('with system audio it asks for consent first, until told not to', async ({ page, app }) => {
    await service(page, app);
    expect((await page.request.post('/api/live/source', { data: { source: 'both' } })).ok()).toBe(true);
    await page.goto('/');
    const consent = page.getByRole('dialog', { name: 'Sind alle mit der Aufnahme einverstanden?' });
    await record(page).click();
    await consent.getByRole('button', { name: 'Abbrechen' }).click();
    await expect(consent).toHaveCount(0);
    await expect(record(page)).toBeVisible();
    await expect(page).toHaveURL(/\/$/);

    await record(page).click();
    await consent.getByRole('checkbox', { name: 'Nicht mehr erinnern' }).check();
    await consent.getByRole('button', { name: 'Aufnahme starten' }).click();
    await expect(stop(page)).toBeVisible();
    expect(app.json('settings.json').liveNoConsent).toBe(true);
    await stop(page).click();
    // too short for a word, but its sound was saved
    await expect(record(page).or(naming(page))).toBeVisible({ timeout: 15_000 });
    await page.keyboard.press('Escape');
    await record(page).click();
    await expect(stop(page)).toBeVisible();
    await expect(consent).toHaveCount(0);
  });
});

test.describe('Programs', () => {
  test('while "Im Hintergrund bereit" is off, programs may not have it record', async ({ page, app }) => {
    await page.goto('/settings#programme');
    await page.getByRole('switch', { name: 'Im Hintergrund bereit' }).uncheck();
    await expect.poll(() => app.json('settings.json').liveOff).toBe(true);
    const refused = await page.evaluate(
      () =>
        new Promise<string>((resolve) => {
          const ws = new WebSocket(`ws://${location.host}/api/live?mode=mic&name=Test`);
          ws.onmessage = (e) => resolve(JSON.parse(e.data).message);
        })
    );
    expect(refused).toContain('„Im Hintergrund bereit“ ist aus');
  });

  test('a page that may not use Transcribe is asked about wherever one is; allowed, it may', async ({ page, app }) => {
    await page.goto('/');
    const refused = await page.request.get('/api/ocr/engines', { headers: { Origin: 'https://moliri.example.org' } });
    expect(refused.status()).toBe(403);
    const frage = page.getByRole('region', { name: 'Darf moliri.example.org Transcribe nutzen?' });
    await expect(frage).toBeVisible();
    await frage.getByRole('button', { name: 'Erlauben' }).click();
    await expect(page.getByRole('heading', { name: 'moliri.example.org darf Transcribe nutzen' })).toBeVisible();
    await expect.poll(() => app.json('settings.json').liveOrigins).toEqual(['https://moliri.example.org']);
    expect((await page.request.get('/api/ocr/engines', { headers: { Origin: 'https://moliri.example.org' } })).status()).toBe(200);

    // turned down, it is asked about again the next time, and stays out
    await page.request.get('/api/ocr/engines', { headers: { Origin: 'https://other.example.org' } });
    await page.goto('/settings#zugriff');
    const andere = page.getByRole('region', { name: 'Darf other.example.org Transcribe nutzen?' });
    await expect(page.getByRole('list', { name: 'Möchten Transcribe nutzen' })).toContainText('https://other.example.org');
    await andere.getByRole('button', { name: 'Ablehnen' }).click();
    await expect(andere).toHaveCount(0);
    await expect(page.getByRole('list', { name: 'Möchten Transcribe nutzen' })).toHaveCount(0);
    await expect(page.getByRole('list', { name: 'Erlaubte Webseiten' })).toContainText('https://moliri.example.org');
  });

  test('what programs ask of the language model and search by meaning is listed in the settings with request, answer and model', async ({ page }) => {
    // the test data has neither model: both requests are refused, and listed with why
    const frage = await page.request.post('/api/filter?name=Moliri', {
      data: { text: 'Gemälde aus dem 19. Jahrhundert', catalog: 'titel: Titel (Text)\njahr: Datierung (Zahl)', fields: ['titel', 'jahr'] },
    });
    expect(frage.status()).toBe(503);
    const suche = await page.request.post('/api/embed?name=Moliri', { data: { texts: ['Zinnteller', 'Gravur'], kind: 'document' } });
    expect(suche.status()).toBe(503);

    await page.goto('/settings#anfragen');
    const list = page.getByRole('region', { name: 'Gespeicherte Anfragen' }).getByRole('listitem');
    await expect(list).toHaveCount(2);
    await list.filter({ hasText: 'Gemälde aus dem 19. Jahrhundert' }).getByRole('button').click();
    const anfrage = dialog(page).getByRole('region', { name: 'Anfrage und Antwort' });
    await expect(dialog(page).getByRole('heading', { level: 2 })).toContainText('Filter in eigenen Worten');
    await expect(dialog(page).getByText('Qwen 2.5 7B Instruct').first()).toBeVisible();
    await expect(anfrage.getByRole('alert')).toHaveText('Das Sprachmodell ist noch nicht heruntergeladen');
    // the request holds the question and the prompt the model would have read
    await expect(anfrage).toContainText('Frage: Gemälde aus dem 19. Jahrhundert');
    await expect(anfrage).toContainText('jahr: Datierung (Zahl)');
    await page.keyboard.press('Escape');

    await list.filter({ hasText: 'Zinnteller' }).getByRole('button').click();
    await expect(dialog(page).getByRole('heading', { level: 2 })).toContainText('Suche nach Bedeutung');
    await expect(anfrage).toContainText('2. Gravur');
    await expect(anfrage.getByText('2, zusammen 16 Zeichen')).toBeVisible();
    await dialog(page).getByRole('button', { name: 'Löschen' }).click();
    await expect(list).toHaveCount(1);

    // they are no recordings
    await page.goto('/?in=live');
    await expect(rows(page)).toHaveCount(0);
  });
});
