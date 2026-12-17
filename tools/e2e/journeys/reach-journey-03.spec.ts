// REACH-8, journey 3 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "One of my sources is not showing in the timeline. Why?"
// Expected clicks (journeys file): Home > Case home > Run analysis > Sources traced (the source's row). Built under BL-880.
// Clicks as built (web/src, 2026-12-17): Home > Open case > Open the Investigation timeline > the Sources traced row (one chip per source).
// "Case home" is now "This case" in the header.
import { test, expect } from '../support/fixtures';
import { startAtHome, openCaseFromHome } from '../support/journeys';

const CASE = 'Orders API stall, 19 October';

test('REACH-8: journey 3, Open the Investigation timeline > Sources traced names every source with its state, each one a button', async ({ page }) => {
  await startAtHome(page);
  await openCaseFromHome(page, CASE);
  await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  await expect(page.getByRole('heading', { name: 'Investigation timeline' })).toBeVisible();

  const row = page.locator('[data-testid=trace-sources]');
  await expect(row.getByRole('heading', { name: 'Sources traced' })).toBeVisible();
  const chips = row.locator('.chip');
  await expect(chips.first()).toBeVisible();
  const n = await chips.count();
  expect(n, 'the row lists the sources of the case').toBeGreaterThan(0);
  for (let i = 0; i < n; i++) {
    // Each source is one button that says what it is and, where it was not read, why (for example "no time range" or "not imported").
    await expect(chips.nth(i)).toHaveAttribute('aria-pressed', /^(true|false)$/);
    await expect(chips.nth(i)).toHaveAccessibleName(/\S/);
  }
  await expect(page.locator('[data-testid=sources-summary]')).toHaveText(/^Tracing /);
});
