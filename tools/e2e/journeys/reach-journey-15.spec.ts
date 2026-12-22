// REACH-8, journey 15 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Has anyone changed the remote-server access log?"
// Expected clicks (journeys file): Home > More > Servers > Audit log > Check. NOT REACHED: BL-834 (REACH-12); only the server route exists.
// web/src (2026-12-17) has no Audit log screen in Servers, so the journey is skipped with its id. The clicks up to Servers are kept below.
import { test } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';

test.skip('REACH-8: journey 15, Servers > Audit log > Check says intact or broken at entry N, BL-834 (REACH-12): no Audit log screen in the app yet', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'Servers');
  await page.getByRole('button', { name: 'Audit log' }).click();
});
