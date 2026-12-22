// REACH-8, journey 17 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Set up SQL for the first time on this PC and choose what to collect."
// Expected clicks (journeys file): Home > More > Blackbox > Open status > SQL > Set up > Save > (collector choice opens by itself) > Done.
// State: Prototype only (BBCK-10). The spec clicks as far as the built app goes (the SQL card's detail); the set-up with the collector
// choice that opens by itself, and the click count, are skipped with BBCK-10.
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';
import { openStatus, openArea } from '../support/bbStatus';

test('REACH-8: journey 17, Blackbox > Open status > SQL opens the SQL card with what is recorded now', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
  // The drawer opened from More; wait for it so the status helper does not look for the header button (folded into More at this width).
  await expect(page.locator('.blackbox-drawer')).toBeVisible();
  const pop = await openStatus(page, 'web-a');
  await openArea(pop, 'sql');
  await expect(pop.locator('#dt')).toBeVisible();
  await expect(pop.locator('#dt')).toHaveText(/\S/);
});

test.skip('REACH-8: journey 17, SQL > Set up > Save opens the collector choice by itself, at most 5 clicks after SQL, BBCK-10: prototype only', async ({ page }) => {
  // Count the clicks on the real build and write them in the result row of the journeys file.
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
  const pop = await openStatus(page, 'web-a');
  await openArea(pop, 'sql');
  await pop.getByRole('button', { name: 'Set up' }).click();
});
