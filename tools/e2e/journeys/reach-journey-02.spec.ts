// REACH-8, journey 2 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Add this PC's log files from the other computer, and make sure one file is accepted."
// Expected clicks (journeys file): Home > More > Add files > add a computer > pick the file > Check > Import > Result.
// Clicks as built (web/src, 2026-12-17): Home > Open case > Add files (the case page's button; the header entry is there only on the
// analysis screen) > Choose files > Continue (the check) > "Add <computer> as a computer and accept 1 file" > Confirm read-only > Add 1 file > Result.
// The row count is on the case page (Files), not on the Result step.
import { test, expect } from '../support/fixtures';
import { startAtHome, backHome, openCaseFromHome } from '../support/journeys';
import { createCase } from '../support/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const TITLE = 'Journey 2, files from another computer';
const COMPUTER = 'BG-SRV-UK-01';
const FILE = 'u_ex261020.log';
// The fixture log is written by WEB-A; here it comes from a computer that is not on the list yet.
const LOG = readFileSync(join(__dirname, '..', 'fixtures', 'files', FILE), 'utf8').replace(/\bWEB-A\b/g, COMPUTER);

test.beforeEach(async ({ api }) => {
  // The computer list knows only WEB-A, so the file's computer has to be added on the Check step.
  expect((await api('PUT', '/api/hosts', { version: 1, hosts: [{ label: 'WEB-A', role: 'iis', tz: 'UTC' }] })).status).toBe(200);
  await createCase(api, TITLE);
});

test('REACH-8: journey 2, Add files > add the computer the file names > Add > the Result lists the file as read with its computer, and the case its rows', async ({ page }) => {
  test.setTimeout(150_000);
  await startAtHome(page);
  await openCaseFromHome(page, TITLE);
  await page.getByRole('button', { name: 'Add files', exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: 'Add files' });
  await expect(dialog).toBeVisible();
  await dialog.getByLabel('Choose files to import').setInputFiles([{ name: FILE, mimeType: 'text/plain', buffer: Buffer.from(LOG) }]);
  await dialog.getByRole('button', { name: 'Continue' }).click();
  const ack = dialog.getByRole('checkbox', { name: 'Confirm read-only' });
  await expect(ack).toBeVisible({ timeout: 30_000 });

  await expect(dialog.getByText('1 IIS file comes from ' + COMPUTER + ', which is not on your computer list.')).toBeVisible();
  await dialog.getByRole('button', { name: 'Add ' + COMPUTER + ' as a computer and accept 1 file' }).click();
  await expect(dialog.getByText('Added ' + COMPUTER + ', 1 file accepted')).toBeVisible();
  await ack.check();
  await dialog.getByRole('button', { name: 'Add 1 file', exact: true }).click();

  await expect(dialog.locator('.prog-line')).toContainText('Step 3 of 3 · Result', { timeout: 100_000 });
  await expect(dialog.locator('.result-hero')).toContainText('1 file imported');
  await expect(dialog.locator('.computers-line')).toContainText('Added 1 computer: ' + COMPUTER + '.');
  await dialog.locator('[data-focus="close"]').click();
  await expect(dialog).toBeHidden();

  // The case lists the file with the rows it read.
  await backHome(page);
  await openCaseFromHome(page, TITLE);
  await expect(page.getByRole('listitem').filter({ hasText: FILE }).first()).toContainText(/\d+ rows/);
});

test.skip("REACH-8: journey 2, the owner's live run with a log from another computer of the owner's, IMPZ-5: needs the owner's installed app and files", async ({ page }) => {
  // IMPZ-5: Add files with server_log.txt in the owner's installed app; the same clicks as above on real files.
  await startAtHome(page);
});
