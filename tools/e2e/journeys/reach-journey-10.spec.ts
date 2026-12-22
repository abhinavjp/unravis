// REACH-8, journey 10 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Find the slowest call in that window and see what it was waiting for."
// Expected clicks (journeys file): Home > Case home > Run analysis > Slowest > the call > Slow call screen.
// Clicks as built (web/src, 2026-12-17): Home > Open case > Open the Investigation timeline > a red diamond (the slowest call of its slot)
// in the API lane > Slow call screen.
import { test, expect } from '../support/fixtures';
import { startAtHome, openCaseFromHome } from '../support/journeys';

const CASE = 'Orders API stall, 19 October';

test('REACH-8: journey 10, Investigation timeline > a red diamond opens the Slow call screen with the call split into its parts', async ({ page }) => {
  await startAtHome(page);
  await openCaseFromHome(page, CASE);
  await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  await expect(page.getByRole('heading', { name: 'Investigation timeline' })).toBeVisible();

  const diamond = page.locator('.panel[data-lane=audit] .mark.flagged').first();
  await expect(diamond).toBeVisible();
  await diamond.scrollIntoViewIfNeeded();
  const box = await diamond.boundingBox();
  if (!box) throw new Error('the diamond has no box');
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);

  const screen = page.getByTestId('slow-call-screen');
  await expect(screen).toBeVisible();
  await expect(screen.getByTestId('scall-thiscall')).toBeVisible();
  // Where the time went, or (for a call saved before the server recorded timings) a line that says so.
  await expect(screen.getByText('Where the time went').or(screen.getByTestId('drill-no-timings')).first()).toBeVisible();
  await expect(screen.getByTestId('scall-thiscall')).toHaveText(/\S/);
});
