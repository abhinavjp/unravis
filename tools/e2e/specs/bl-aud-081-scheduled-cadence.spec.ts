// BL-AUD-081: words of the approved prototype web/prototype/scheduled-cadence.html (its "What happened" step) in the real app.
// Every test starts at the home screen. Path: Home > Blackbox > web-a row > Open charts > What happened.
// Reads the demo Blackbox "web-a" (a restart after a crash, two crash dumps and some Windows events).
import { test, expect } from '../support/fixtures';
import { goHome } from '../support/ui';
import { openChartsFromRow } from '../support/bbStatus';
import type { Page } from '@playwright/test';

/** The first-time tour may open over the charts: Skip tour closes only the tour. Escape with no tour up would close the charts. */
async function skipTourIfUp(page: Page) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
}

// The demo runs with its cases on: without them there is no start screen to begin from (no case store, the demo opens one case).

test('BL-AUD-081: What happened shows Recording health, the Event Viewer hint and a restart mark that starts with Restart at', async ({ page }) => {
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  await charts.getByRole('button', { name: 'What happened', exact: true }).click();
  await expect(charts.getByRole('heading', { name: 'Timeline of this time range' })).toBeVisible();
  await skipTourIfUp(page);
  await expect(charts.getByRole('heading', { name: 'Recording health' })).toBeVisible();
  // The Event Viewer hint is in the Windows events section, which starts folded.
  await charts.getByText('Windows events in this range', { exact: true }).click();
  await expect(charts.getByText(/Look up event IDs in Event Viewer\.$/)).toBeVisible();
  const mark = charts.locator('.bbc-mark.restart').first();
  await expect(mark).toHaveAttribute('aria-label', /^Restart at \S.*\. The recorder (was stopped and )?started again/);
  await expect(charts.getByText('Clean stop and restart')).toHaveCount(0); // web-a restarted after a crash, not after a clean stop
});

test('BL-AUD-081: the network series names say Network data in and Network data out', async ({ page }) => {
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  await skipTourIfUp(page);
  await charts.getByRole('button', { name: 'Is the network struggling?' }).click();
  await expect(charts.getByText('Network data in (Bytes Received/sec)').first()).toBeVisible();
  await expect(charts.getByText('Network data out (Bytes Sent/sec)').first()).toBeVisible();
});
