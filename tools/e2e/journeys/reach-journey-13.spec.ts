// REACH-8, journey 13 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Put an old case away and bring it back later."
// Expected clicks (journeys file): Home > Case home > Archive; later > Archived cases > Restore.
// Clicks as built (web/src, 2026-12-17): Home > Open case > Save case file > Folder + Passphrase > Save case file; later Home >
// Saved cases > Restore: <case> > Restore this case. "Archive" is "Save case file" and "Archived cases" is "Saved cases".
import { test, expect, type Page } from '../support/fixtures';
import { startAtHome, backHome, openCaseFromHome } from '../support/journeys';
import { createCase } from '../support/api';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

const PASS = 'journey thirteen passphrase';

async function savedCases(page: Page) {
  await page.getByRole('button', { name: /^Saved cases/ }).click();
  await expect(page.getByText('Loading the saved cases')).toHaveCount(0);
  return page.getByRole('region', { name: /^Saved cases/ });
}

async function restoreFromSaved(page: Page, title: string) {
  const list = await savedCases(page);
  await list.getByRole('button', { name: 'Restore: ' + title, exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'Restore this case' });
  await expect(drawer).toBeVisible();
  await drawer.getByRole('button', { name: 'Restore this case', exact: true }).click();
  await expect(drawer.getByText('The case is back in the working list. It is closed. Reopen it to add data.')).toBeVisible({ timeout: 30_000 });
  await drawer.locator('.actions').getByRole('button', { name: 'Close', exact: true }).click();
  await expect(drawer).toBeHidden();
  await list.getByRole('button', { name: 'Back to the working list' }).click();
  await expect(page.getByRole('button', { name: 'Open case ' + title, exact: true })).toBeVisible();
}

test('REACH-8: journey 13, Save case file puts the case away, and Saved cases > Restore puts it back in the list', async ({ page, api, demo }) => {
  test.skip(process.platform !== 'win32', 'REACH-8 runs on the installed Windows build: the server refuses a Linux folder for the case file');
  test.setTimeout(120_000);
  const title = 'Journey 13, a case to put away';
  await createCase(api, title);
  const folder = join(demo.scratch, 'journey-13');
  mkdirSync(folder);

  await startAtHome(page);
  await openCaseFromHome(page, title);
  await page.getByRole('button', { name: 'Save case file' }).click();
  const drawer = page.getByRole('dialog');
  await drawer.getByLabel('Folder for the case file').fill(folder);
  await drawer.getByLabel('Passphrase for this file').fill(PASS);
  await drawer.getByRole('button', { name: 'Save case file', exact: true }).click();
  await expect(drawer.getByText('Case file saved.')).toBeVisible({ timeout: 60_000 });
  await drawer.locator('.actions').getByRole('button', { name: 'Close', exact: true }).click();

  await backHome(page);
  await expect(page.getByRole('button', { name: 'Open case ' + title, exact: true })).toHaveCount(0);
  await restoreFromSaved(page, title);
});

test('REACH-8: journey 13, a case put away earlier comes back from Saved cases > Restore with its data', async ({ page }) => {
  // The demo holds a saved case whose working copy was kept: the "later" half of the journey, on every platform.
  const title = 'Month-end batch stall, 2 October';
  await startAtHome(page);
  await expect(page.getByRole('button', { name: 'Open case ' + title, exact: true })).toHaveCount(0);
  await restoreFromSaved(page, title);
  await openCaseFromHome(page, title);
});
