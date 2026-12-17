// REACH-8, journey 6 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Start recording this PC (SQL, Redis, Mongo, the machine itself)."
// Expected clicks (journeys file): Home > More > Blackbox > Place a Blackbox > This computer > Install and Start.
// Clicks as built (web/src, 2026-12-17): Home > More > Blackbox > Place a Blackbox > Name > Next > "On this PC" > ... > Check it, then finish >
// "Place on this PC" (the words "Install and Start" are no longer on the button). The demo's PC already has the recorder web-a, so this spec
// opens the wizard as far as the choice of this PC, then checks the running recorder's status; the install itself is skipped below.
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';
import { openStatus, statusClose, card } from '../support/bbStatus';

test('REACH-8: journey 6, Blackbox > Place a Blackbox offers this PC, and the recorder on this PC shows as running with what it records', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
  const drawer = page.locator('.blackbox-drawer');
  await expect(drawer).toBeVisible();

  // The recorder already on this PC: its status names what it records.
  const pop = await openStatus(page, 'web-a');
  await expect(pop.locator('[data-area-headline]')).toHaveText(/\S/);
  await expect(card(pop, 'recorder')).toBeVisible();
  for (const kind of ['sql', 'redis', 'mongo']) await expect(card(pop, kind)).toBeVisible();
  await statusClose(page).click();
  await expect(drawer).toBeVisible();

  await drawer.getByRole('button', { name: 'Place a Blackbox' }).click();
  const named = page.getByRole('dialog', { name: 'What do you call this Blackbox?' });
  await named.getByLabel('Name', { exact: true }).fill('journey-6');
  await named.getByRole('button', { name: 'Next', exact: true }).click();
  await expect(page.getByRole('dialog', { name: 'Where should it run?' })).toBeVisible();
  await expect(page.getByText('On this PC', { exact: true })).toBeVisible();
  // The install itself (Place on this PC, with its Windows elevation) is the skipped live part below.
});

test.skip('REACH-8: journey 6, Place on this PC installs and starts the recorder, REACH-8 live part: the elevated install needs a live Windows run', async ({ page }) => {
  // On a Windows PC with no recorder: Place a Blackbox > Name > Next > On this PC > ... > Check it, then finish > Place on this PC,
  // answer the Windows elevation prompt, then the row shows the recorder running with what it records and what it will not.
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
});
