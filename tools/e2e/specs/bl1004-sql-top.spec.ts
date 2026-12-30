// BL-1004 P-05 to P-07: the Top statements panel and the deadlock marks in Open charts.
// Path: Home > Blackbox > web-a row > Open charts. MOCK: the demo records no SQL statements, so its real series answer (asked as
// JSON) gets the server's own golden SQL part and deadlock markers added.
import { test, expect } from '../support/fixtures';
import { goHome } from '../support/ui';
import { openChartsFromRow } from '../support/bbStatus';

test('BL-1004: the statements are listed by code and figures, and deadlocks are marked and listed', async ({ page }) => {
  await page.route(/\/api\/blackbox\/[^/]+\/series$/, async (route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    const mid = new Date((Date.parse(answer.start) + Date.parse(answer.end)) / 2).toISOString();
    answer.markers = [...(answer.markers ?? []).filter((m: { kind: string }) => !m.kind.startsWith('deadlock')), { t: mid, kind: 'deadlock' }];
    answer.sql = {
      files: 1, samples: 5, missing: 0, dropped: 0, corrupt: 0, torn: 0, truncated: 0,
      topStatements: [{ rank: 1, qHash: '0x1A2B3C4D5E6F7081', cpuUs: 2000, elapsedUs: 3200, reads: 90, execs: 7, plans: [{ qPlanHash: '0xAAAA000000000001' }], planSeen: false }],
      topStatementsState: 'rows', deadlocksState: 'rows', deadlocksCut: 0, deadlocksTotal: 1
    };
    await route.fulfill({ response, json: answer });
  });
  await goHome(page);
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  const panel = charts.getByTestId('bb-sql-top');
  await expect(panel.getByRole('cell', { name: '0x1A2B3C4D5E6F7081' })).toBeVisible();
  await expect(panel.getByTestId('bb-sql-deadlocks')).toContainText('1 with an exact time, 0 counted');
  await charts.getByRole('button', { name: 'What happened', exact: true }).click();
  await expect(charts.getByText('A deadlock happened here: SQL Server stopped one of two sessions that were waiting on each other.').first()).toBeVisible();
  await expect(charts.locator('.bbc-mark.deadlock')).toHaveCount(1);
});
