// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import { choose, expect, INTERVIEW, notice, queue, row, test, word } from './fixtures';

// exact: „Texterkennung“ (OCR) is a region of its own, with its own AI service, address and key
const erkennung = (page: import('@playwright/test').Page) => page.getByRole('region', { name: 'Erkennung', exact: true });

// The API is the stand-in from internal/sttapi/sttapitest: it answers every recording with the
// interview's transcript, in which it hears "Herr Berger" where the local models heard "Habaga".
test.use({ appOptions: { api: true } });

test.describe('Erkennung', () => {
  // settings, queue, a job and the editor in one go
  test.setTimeout(120_000);

  test('beides hinterlegt: ein eigener Server als API, und je Auftrag lässt sich wählen, was erkennt', async ({ page, app }) => {
    await page.goto('/settings');
    await expect(page.getByRole('radio', { name: /Nur auf diesem Rechner/ })).toBeChecked();
    await expect(erkennung(page).getByRole('combobox', { name: 'Dienst' })).toHaveCount(0);

    await page.getByRole('radio', { name: /^Beides/ }).check();
    const dienst = erkennung(page).getByRole('combobox', { name: 'Dienst' });
    await expect(dienst).toHaveValue('openai');
    await expect(erkennung(page).getByRole('textbox', { name: 'Adresse' })).toHaveValue('https://api.openai.com/v1');
    await expect(erkennung(page).getByText('Ohne Schlüssel kann die App OpenAI nicht nutzen.')).toBeVisible();
    // ElevenLabs is one service among others
    await expect(dienst.getByRole('option')).toHaveText(['OpenAI', 'Groq', 'Mistral (Voxtral)', 'ElevenLabs', 'Eigener Server (OpenAI-kompatibel)']);
    await dienst.selectOption({ label: 'Eigener Server (OpenAI-kompatibel)' });
    await expect(erkennung(page).getByText('Ohne Schlüssel kann die App')).toHaveCount(0);
    const adresse = erkennung(page).getByRole('textbox', { name: 'Adresse' });
    await expect(adresse).toHaveValue('http://localhost:8000/v1');
    await adresse.fill(`${app.apiUrl}/v1`);
    await adresse.press('Enter');
    await page.getByRole('combobox', { name: 'Live und Diktieren' }).selectOption({ label: 'Über die API' });
    await page.getByRole('combobox', { name: 'Ganze Aufnahmen' }).selectOption({ label: 'Auf diesem Rechner' });
    await expect.poll(() => app.json('settings.json')).toMatchObject({
      recognition: 'both', liveEngine: 'api', fileEngine: 'local', api: { provider: 'custom', url: `${app.apiUrl}/v1` },
    });
    await page.reload();
    await expect(page.getByRole('radio', { name: /^Beides/ })).toBeChecked();
    await expect(erkennung(page).getByRole('combobox', { name: 'Dienst' })).toHaveValue('custom');
    await expect(erkennung(page).getByRole('textbox', { name: 'Adresse' })).toHaveValue(`${app.apiUrl}/v1`);

    // the interview is transcribed already, and starts anew with the defaults; "change options" while it waits
    await page.goto('/');
    expect((await page.request.post('/api/queue/pause')).ok()).toBe(true);
    await choose(page, INTERVIEW, 'Fehler ausblenden');
    await expect(row(page, INTERVIEW)).toContainText('Guten Tag.');
    await choose(page, INTERVIEW, 'Neu transkribieren');
    await notice(page).getByRole('button', { name: 'Optionen ändern' }).click();
    const dlg = page.getByRole('dialog', { name: 'Optionen ändern' });
    const engine = dlg.getByRole('combobox', { name: 'Erkennung' });
    await expect(engine).toHaveValue('local');
    // there is no quality, preset or thread count to choose
    await expect(dlg.getByRole('combobox', { name: 'Qualität' })).toHaveCount(0);
    await expect(dlg.getByRole('spinbutton', { name: 'Threads' })).toHaveCount(0);
    await engine.selectOption({ label: 'Über die API' });
    await dlg.getByRole('combobox', { name: 'Sprecher' }).selectOption('2');
    await dlg.getByRole('button', { name: 'Neu starten' }).click();
    await expect(notice(page)).toContainText('startet neu');
    expect((await queue(page)).find(j => j.audio.startsWith(INTERVIEW)).options).toMatchObject({ speakers: 2, engine: 'api' });
    expect((await page.request.post('/api/queue/resume')).ok()).toBe(true);
    // once done, the row holds the new transcript
    await expect(row(page, INTERVIEW)).toContainText('Berger', { timeout: 20_000 });
    expect(app.json(`results/${INTERVIEW}/_machine.json`)).toMatchObject({ engine_used: 'api-custom~whisper-1' });
    await row(page, INTERVIEW).getByRole('link').click();
    await expect(word(page, 'Berger.')).toBeVisible();
    await expect(word(page, 'Habaga')).toHaveCount(0);
  });

  test('nur über die API: mit ElevenLabs, ohne Schlüssel geht nichts, mit Schlüssel gehen die Aufträge dorthin', async ({ page, app }) => {
    await page.goto('/settings');
    await page.getByRole('radio', { name: /Nur über eine API/ }).check();
    await expect(page.getByRole('combobox', { name: 'Ganze Aufnahmen' })).toHaveCount(0);
    // then the app needs no models for it
    await page.getByRole('link', { name: 'Modelle' }).click();
    await expect(page.getByText('Nicht nötig: ein Dienst erkennt deine Aufnahmen')).toBeVisible();
    await page.getByRole('link', { name: 'Transkribieren' }).click();
    await erkennung(page).getByRole('combobox', { name: 'Dienst' }).selectOption({ label: 'ElevenLabs' });
    const adresse = erkennung(page).getByRole('textbox', { name: 'Adresse' });
    await expect(adresse).toHaveValue('https://api.elevenlabs.io');
    await adresse.fill(app.apiUrl!);
    await adresse.press('Enter');
    await expect.poll(() => app.json('settings.json').api).toMatchObject({ provider: 'elevenlabs', url: app.apiUrl });

    // without a key, nothing can be transcribed
    await page.goto('/');
    await choose(page, 'Neue Aufnahme', 'Transkribieren');
    await expect(notice(page)).toContainText('noch kein Schlüssel');

    await page.goto('/settings');
    const schluessel = erkennung(page).getByLabel('API-Schlüssel');
    await schluessel.fill('sk_test_0123456789wxyz');
    await schluessel.press('Enter');
    await expect(erkennung(page).getByRole('status').filter({ hasText: 'Schlüssel gespeichert.' })).toBeVisible();
    await expect(schluessel).toHaveAttribute('placeholder', 'hinterlegt (endet auf wxyz)');
    expect(await page.content()).not.toContain('sk_test');
    await page.goto('/');
    await choose(page, 'Neue Aufnahme', 'Transkribieren');
    await expect(notice(page)).toContainText('„Neue Aufnahme“ wird transkribiert.');
    // done: its first words stand in the row
    await expect(row(page, 'Neue Aufnahme')).toContainText('Berger', { timeout: 20_000 });
  });
});
