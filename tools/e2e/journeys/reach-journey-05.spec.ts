// REACH-8, journey 5 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "My Redis server log has no year and no time zone. Read it in the right zone."
// Expected clicks (journeys file): Home > More > Add files > the file > Check card "does not say which computer wrote it" > pick the zone > Import.
// Clicks as built (web/src, 2026-12-17): Home > Open case > Add files (the case page's button) > Choose files > Continue (the check) >
// the card "1 Redis server log file does not say which computer wrote it." > Name of the computer + Time zone of its clock >
// "Add <computer> with zone <zone> and accept 1 file" > Confirm read-only > Add 1 file. Built under IMPZ-2 and IMPZ-3.
import { test, expect } from '../support/fixtures';
import { startAtHome, backHome, openCaseFromHome } from '../support/journeys';
import { createCase } from '../support/api';

const TITLE = 'Journey 5, a Redis server log';
const COMPUTER = 'REDIS-UK-01';
const ZONE = 'Europe/London';
const FILE = 'redis-server.log';
const REDIS_LOG = [
  '1234:M 25 Oct 2026 14:02:30.120 * Background saving started by pid 1240',
  '1240:C 25 Oct 2026 14:02:31.900 * DB saved on disk',
  '1234:M 25 Oct 2026 14:02:32.004 * Background saving terminated with success',
  '1234:M 25 Oct 2026 14:05:00.000 # User requested shutdown...',
  ''
].join('\n');

test.beforeEach(async ({ api }) => {
  expect((await api('PUT', '/api/hosts', { version: 1, hosts: [{ label: 'WEB-A', role: 'iis', tz: 'UTC' }] })).status).toBe(200);
  await createCase(api, TITLE);
});

test('REACH-8: journey 5, Add files > the Redis card asks for the computer and its zone > Add > the file is read in that zone', async ({ page, api }) => {
  test.setTimeout(150_000);
  await startAtHome(page);
  await openCaseFromHome(page, TITLE);
  await page.getByRole('button', { name: 'Add files', exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: 'Add files' });
  await expect(dialog).toBeVisible();
  await dialog.getByLabel('Choose files to import').setInputFiles([{ name: FILE, mimeType: 'text/plain', buffer: Buffer.from(REDIS_LOG) }]);
  await dialog.getByRole('button', { name: 'Continue' }).click();
  const ack = dialog.getByRole('checkbox', { name: 'Confirm read-only' });
  await expect(ack).toBeVisible({ timeout: 30_000 });

  await expect(dialog.getByText('1 Redis server log file does not say which computer wrote it.')).toBeVisible();
  // Until the card is answered the file is not taken.
  await expect(dialog.getByRole('button', { name: 'Add 1 file', exact: true })).toBeDisabled();
  await dialog.getByLabel('Name of the computer').fill(COMPUTER);
  await dialog.getByLabel('Time zone of its clock').selectOption(ZONE);
  await dialog.getByRole('button', { name: 'Add ' + COMPUTER + ' with zone ' + ZONE + ' and accept 1 file' }).click();
  await expect(dialog.getByText('Added ' + COMPUTER + ', 1 file accepted')).toBeVisible();
  // The zone is named on the computer the rows are read with.
  const hosts = (await api('GET', '/api/hosts')).json.hosts as Array<{ label: string; tz?: string }>;
  expect(hosts.find((h) => h.label === COMPUTER)?.tz).toBe(ZONE);

  await ack.check();
  await dialog.getByRole('button', { name: 'Add 1 file', exact: true }).click();
  await expect(dialog.locator('.prog-line')).toContainText('Step 3 of 3 · Result', { timeout: 100_000 });
  await expect(dialog.locator('.result-hero')).toContainText('1 file imported');
  await dialog.locator('[data-focus="close"]').click();
  await expect(dialog).toBeHidden();

  await backHome(page);
  await openCaseFromHome(page, TITLE);
  await expect(page.getByRole('listitem').filter({ hasText: FILE }).first()).toContainText(/\d+ rows/);
});

test.skip("REACH-8: journey 5, the owner's live run with their own Redis log and the left-out file's Read again, IMPZ-5: needs the owner's installed app and files", async ({ page }) => {
  // IMPZ-5: the same clicks on the owner's files; a file left out shows its fix inline with Read again.
  await startAtHome(page);
});
