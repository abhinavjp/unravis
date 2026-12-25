// REACH-8, journey 12 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Lock everything while I step away, then open it again."
// Expected clicks (journeys file): Home > Lock; then unlock with the master key.
// Clicks as built (web/src, 2026-12-17): Home > Protect your cases with a master key > set it > Continue > More > Lock >
// Unlock your cases > Master key > Unlock. Lock is in the header only once a master key is set, so the spec sets one first
// in its own demo app (every spec file has its own app and config folder).
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore, openCaseFromHome } from '../support/journeys';

const KEY = 'journey twelve master key';
const CASE = 'Checkout slowdown, 17 October';

test('REACH-8: journey 12, Lock hides the cases, a wrong key says so in words, and the master key brings them back', async ({ page, allow }) => {
  allow(/status of (401|423)/, 'while locked the case routes answer 423, and a wrong master key 401, both on purpose');
  await startAtHome(page);
  await expect(page.getByRole('button', { name: 'Open case ' + CASE, exact: true })).toBeVisible();

  await page.locator('#start-title').locator('xpath=ancestor::main').getByRole('button', { name: 'Protect your cases with a master key' }).first().click();
  await expect(page.getByRole('heading', { name: 'Protect your cases with a master key' })).toBeVisible();
  await page.getByLabel('Master key', { exact: true }).fill(KEY);
  await page.getByLabel('Type the master key again').fill(KEY);
  await page.getByRole('checkbox', { name: 'I understand that if I forget this key, my cases cannot be recovered.' }).check();
  await page.getByRole('button', { name: 'Set master key' }).click();
  await expect(page.getByRole('heading', { name: 'Master key set' })).toBeVisible({ timeout: 30_000 });
  await page.getByRole('button', { name: 'Continue' }).click();
  await expect(page.locator('#start-title')).toBeVisible();

  await fromMore(page, 'Lock');
  await expect(page.getByRole('heading', { name: 'Unlock your cases' })).toBeVisible();
  // The cases are hidden while locked.
  await expect(page.getByRole('button', { name: /^Open case / })).toHaveCount(0);
  await expect(page.getByText(CASE)).toHaveCount(0);

  const field = page.getByLabel('Master key', { exact: true });
  await field.fill('not the right key at all');
  await page.getByRole('button', { name: 'Unlock', exact: true }).click();
  await expect(page.locator('#unlock-problem')).toHaveText('That is not the master key for this PC.');
  await expect(page.getByRole('heading', { name: 'Unlock your cases' })).toBeVisible();

  // The right key: a wrong try can hold the next one back for a few seconds ("Try again in ..."), so press again until it opens.
  await expect(async () => {
    await field.fill(KEY);
    await page.getByRole('button', { name: 'Unlock', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Unlock your cases' })).toBeHidden({ timeout: 3_000 });
  }).toPass({ timeout: 60_000 });
  await expect(page.locator('#start-title')).toBeVisible();
  await openCaseFromHome(page, CASE);
});
