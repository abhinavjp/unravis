// REACH-8, journey 16 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "What settings were changed on that remote Blackbox, and when?"
// Expected clicks (journeys file): Home > More > Blackbox > (the remote Blackbox) > Settings changes. NOT REACHED: BL-698 (REACH-13).
// web/src (2026-12-17) has no Settings changes view, so the journey is skipped with its id. The clicks up to Blackbox are kept below.
import { test } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';

test.skip('REACH-8: journey 16, Blackbox > the remote Blackbox > Settings changes lists who changed what and when, BL-698 (REACH-13): no Settings changes view in the app yet', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
  await page.getByRole('button', { name: 'Settings changes' }).click();
});
