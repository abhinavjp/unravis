// Server details (BL-1325): opened from a Blackbox's status window, current setup first and what changed below it.
// The demo records no server facts, so the filled states answer the facts route with a fixed body.
import { statusDialog, openStatus } from '../support/bbStatus';
import { test, expect, type Page } from '../support/fixtures';

const latest = {
  t: '2026-10-20T09:00:00Z', os: 'Windows Server 2019 Standard', iis: '10.0', zone: 'GMT Standard Time', dotNetRelease: 528049, pendingReboot: true,
  sql: [{ instance: 'MSSQLSERVER', version: '16.0.4155' }], services: [{ name: 'W3SVC', state: 'running', start: 'manual' }],
  certificates: [{ id: 'b7d40e5a', notAfter: '2026-11-02T00:00:00Z', daysLeft: 13, state: 'ends-soon' }], unread: []
};
const changes = Array.from({ length: 24 }, (_, i) => ({ t: '2026-10-20T08:00:00Z', what: 'service-state', name: 'svc' + i, from: 'running', to: 'stopped' }));

async function openDetails(page: Page) {
  await openStatus(page, 'web-a');
  await statusDialog(page).getByRole('button', { name: 'Server details', exact: true }).click();
  return page.getByRole('dialog', { name: 'Server details' });
}

test('SD-01: a window with no facts says so and Escape closes only this pop-up', async ({ page }) => {
  const dialog = await openDetails(page);
  await expect(dialog.getByRole('status')).toContainText('No server facts were recorded in the last 24 hours.');
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(statusDialog(page)).toBeVisible();
});

test('SD-02 BL-1325: current setup comes first, changes below it page through', async ({ page }) => {
  await page.route('**/api/blackbox/*/facts', (route) => route.fulfill({ json: { missing: false, facts: { readings: 24, latest, changes, changesMore: 0 } } }));
  const dialog = await openDetails(page);
  await expect(dialog.getByRole('heading', { level: 3 })).toHaveText(['Current setup', 'What changed']);
  // BL-1378: every time on this pop-up says which zone it is in.
  await expect(dialog.getByRole('heading', { name: 'Server details' }).locator('..')).toContainText(/\d{2}:\d{2} ?(UTC|GMT|[A-Z]{2,5})/);
  await expect(dialog.getByText('Windows is waiting for a restart.')).toBeVisible();
  await expect(dialog.getByRole('listitem')).toHaveCount(20);
  await dialog.getByRole('button', { name: 'Show 4 more' }).click();
  await expect(dialog.getByRole('listitem')).toHaveCount(24);
  await expect(dialog.getByRole('button', { name: 'Close', exact: true })).toBeInViewport();
});

test('SD-03: the 7 days button asks for a week', async ({ page }) => {
  const spans: number[] = [];
  await page.route('**/api/blackbox/*/facts', (route) => {
    const body = route.request().postDataJSON() as { start: string; end: string };
    spans.push(Math.round((Date.parse(body.end) - Date.parse(body.start)) / 3_600_000));
    return route.fulfill({ json: { missing: false, facts: { readings: 24, latest, changes: [], changesMore: 0 } } });
  });
  const dialog = await openDetails(page);
  await expect(dialog.getByText('Nothing changed in the last 24 hours.')).toBeVisible();
  await dialog.getByRole('button', { name: 'Last 7 days' }).click();
  await expect(dialog.getByText('Nothing changed in the last 7 days.')).toBeVisible();
  expect(spans).toEqual([24, 168]);
});
