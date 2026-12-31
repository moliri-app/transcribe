// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

import type { Page } from '@playwright/test';
import { annotationsOf, type App, corrections, expect, INTERVIEW, recordingName, saveState, test, transcript, word } from './fixtures';

// Japanese and Chinese are written without spaces: what the recogniser gives as a "word" is a phrase
// between two pauses. The recording of the test data gets such a transcript.
const JAPANESE = ['お母と二人で、', 'ここで', '暮らしました。', 'これは', 'iPhone', 'です。', 'そうですか？', 'はい。'];
const CHINESE = ['我和妈妈，', '住在', '一起。', '这是', 'iPhone', '吧？', '我们走吧！', '好。'];

async function open(page: Page, app: App, phrases: string[]) {
  const file = `results/${INTERVIEW}/_final.json`;
  const final = app.json(file);
  // the last phrase comes after a pause
  const words = phrases.map((w, i) => ({ w, start: i * 2 + (i === phrases.length - 1 ? 4 : 0), end: i * 2 + 2 + (i === phrases.length - 1 ? 4 : 0), p: 1, speaker: 0 }));
  final.segments = [{ start: 0, end: words[words.length - 1].end, speaker: 0, text: phrases.join(' '), words }];
  app.writeJSON(file, final);
  await page.goto(`/editor?stem=${encodeURIComponent(INTERVIEW)}`);
  await expect(recordingName(page, INTERVIEW)).toBeVisible();
  await expect(word(page, phrases[0])).toBeVisible();
}

const paragraphs = (page: Page) => transcript(page).getByRole('paragraph').allInnerTexts().then(all => all.map(t => t.trim()));

for (const [language, phrases, first, last] of [
  ['Japanisch', JAPANESE, 'お母と二人で、ここで暮らしました。これは iPhone です。そうですか？', 'はい。'],
  ['Chinesisch', CHINESE, '我和妈妈，住在一起。这是 iPhone 吧？我们走吧！', '好。'],
] as const)
  test(`${language}: ohne Leerzeichen zwischen den Phrasen, mit Zeitankern und Absätzen an Satzenden, auch im Export`, async ({ page, app }) => {
    await open(page, app, [...phrases]);
    expect(await paragraphs(page)).toEqual([first, last]);
    // the first word and those after a sentence end
    await expect(transcript(page).getByTitle(/^Zeitanker/)).toHaveCount(4);
    for (const format of ['txt', 'md', 'srt', 'vtt', 'html']) {
      const file = await page.request.get(`/api/export?stem=${encodeURIComponent(INTERVIEW)}&format=${format}`);
      const text = (await file.text()).replace(/<[^>]*>/g, '');
      // a subtitle holds eight seconds at most: there only the first sentence
      expect(text, format).toContain(format === 'srt' || format === 'vtt' ? first.slice(0, first.indexOf('。') + 1) : first);
    }
  });

test('Japanisch korrigieren: nur die geänderte Phrase wird ersetzt, die Tipppause übernimmt auch mitten im Satz', async ({ page, app }) => {
  await open(page, app, JAPANESE);
  await word(page, 'ここで').dblclick();
  await page.keyboard.type('町で');
  await expect(saveState(page)).toHaveText(/^gespeichert/, { timeout: 10_000 });
  expect(annotationsOf(app, INTERVIEW).edits).toEqual([{ start: 2, end: 4, text: '町で' }]);
  expect((await paragraphs(page))[0]).toBe('お母と二人で、町で暮らしました。これは iPhone です。そうですか？');

  // typing goes on at the same place and grows the same correction
  await page.keyboard.type('、二人で');
  await page.keyboard.press('Enter');
  await expect(corrections(page)).toContainText('ersetzt: 町で、二人で');
  await expect(corrections(page).getByRole('listitem')).toHaveCount(1);
  expect((await paragraphs(page))[0]).toBe('お母と二人で、町で、二人で暮らしました。これは iPhone です。そうですか？');
});

test('eine Stelle finden, wie sie im japanischen Text steht', async ({ page, app }) => {
  await open(page, app, JAPANESE);
  await page.getByRole('searchbox', { name: 'Im Transkript suchen' }).fill('二人で、ここで暮らし');
  await expect(page.getByText('1 von 1', { exact: true })).toBeVisible();
});
