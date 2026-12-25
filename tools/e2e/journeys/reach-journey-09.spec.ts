// REACH-8, journey 9 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "I have a slow-checkout complaint from 17 October. Start an investigation."
// Expected clicks (journeys file): Home > Case home > New case > add sources > Run analysis.
// Clicks as built (web/src, 2026-12-17): Home > Create a new case > Case name > Next > Files > Choose files > Add 1 file > Next >
// I confirm > Create case > Open the timeline. "New case" is "Create a new case" on the start screen, and the case's first answer is
// the Investigation timeline with its Sources traced row.
import { test, expect } from '../support/fixtures';
import { startAtHome } from '../support/journeys';
import { filesTile } from '../support/ui';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const TITLE = 'Journey 9, slow checkout 17 October';
const FILE = 'u_ex261020.log';
const RAW = readFileSync(join(__dirname, '..', 'fixtures', 'files', FILE));

test('REACH-8: journey 9, Create a new case with a file > Create case > Open the timeline shows the first answer with the sources used', async ({ page, api }) => {
  test.setTimeout(150_000);
  expect((await api('PUT', '/api/hosts', { version: 1, hosts: [{ label: 'WEB-A', role: 'iis', tz: 'UTC' }] })).status).toBe(200);
  await startAtHome(page);
  await page.getByRole('button', { name: 'Create a new case' }).click();
  await page.getByLabel('Case name').fill(TITLE);
  await page.getByRole('button', { name: 'Next' }).click();
  await expect(page.getByRole('heading', { name: 'Choose what to look at' })).toBeVisible();
  await filesTile(page).click();
  await expect(page.getByRole('heading', { name: 'Add files', level: 5 })).toBeVisible();
  await page.getByLabel('Choose files to import').setInputFiles([{ name: FILE, mimeType: 'text/plain', buffer: RAW }]);
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('checkbox', { name: /I confirm (this file|these files)/ }).check();
  await page.getByRole('button', { name: 'Create case' }).click();

  const table = page.getByRole('table', { name: /result for each file/i });
  await expect(table).toBeVisible({ timeout: 100_000 });
  await expect(table.getByRole('row').filter({ hasText: FILE })).toContainText('Used');

  await page.getByRole('button', { name: 'Open the timeline' }).click();
  await expect(page.getByRole('heading', { name: 'Investigation timeline' })).toBeVisible();
  // The sources used: the file's IIS source is traced.
  const chips = page.locator('[data-testid=trace-sources] .chip');
  await expect(chips.filter({ hasText: /^IIS/ })).not.toHaveCount(0);
  await expect(page.locator('[data-testid=sources-summary]')).toHaveText(/^Tracing /);
});
