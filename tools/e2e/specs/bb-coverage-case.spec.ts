// BL-AUD-058: Coverage opened with a case that has an investigation starts from the case's windows (BL-1005).
import { test, expect } from '../support/fixtures';
import { openStatus } from '../support/bbStatus';

test.use({ demoOptions: { cases: true } });

test('BBCOV-3 BL-AUD-058 Coverage opened with a case starts from the case windows and can go back to them', async ({ page, api }) => {
  const made = await api('POST', '/api/cases', { title: 'Coverage windows', requestId: 'bbcov-req-0001' });
  const id = made.json.id as string;
  // The demo keeps no workspace, so the case's saved windows are answered here, in the shape the server stores.
  await page.route(`**/api/cases/${id}/workspace`, (route) => route.fulfill({ json: {
    v: 1, windows: { incidentStart: '2026-12-01T02:00', incidentEnd: '2026-12-01T02:30', referenceStart: '2026-11-30T02:00', referenceEnd: '2026-11-30T02:30' }
  } }));
  await page.evaluate((caseId) => sessionStorage.setItem('unravis.activeCase', caseId), id);
  await page.reload();
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  await expect(screen).toContainText('Taken from the case "Coverage windows"');
  await expect(screen).toContainText('1 Dec 2026 02:00');
  await expect(screen.getByRole('columnheader', { name: 'Comparison period' })).toBeVisible();
  await screen.getByRole('button', { name: 'Remove comparison period' }).click();
  await screen.getByRole('button', { name: "Use the case's windows again" }).click();
  await expect(screen.getByRole('columnheader', { name: 'Comparison period' })).toBeVisible();
  await screen.getByRole('button', { name: 'Open the investigation' }).click();
  await expect(page.locator('dialog.cov')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Investigation timeline' })).toBeVisible();
});

test('BBCOV-4 a case window over 30 days says so and never stays on "Reading the recording" (BL-1005)', async ({ page, api }) => {
  const made = await api('POST', '/api/cases', { title: 'Coverage long', requestId: 'bbcov-req-0004' });
  const id = made.json.id as string;
  await page.route(`**/api/cases/${id}/workspace`, (route) => route.fulfill({ json: { v: 1, windows: { incidentStart: '2026-10-01T00:00', incidentEnd: '2026-12-01T00:00' } } }));
  await page.evaluate((caseId) => sessionStorage.setItem('unravis.activeCase', caseId), id);
  await page.reload();
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-act="open-coverage"]').click();
  const screen = page.locator('dialog.cov[open]');
  await expect(screen.getByRole('alert')).toContainText('no window may be longer than 30 days');
  await expect(screen).not.toContainText('Reading the recording');
});
