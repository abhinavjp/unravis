// REACH-8, journey 11 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Give my manager a report of what I found."
// Expected clicks (journeys file): Home > More > Export > preview > confirm.
// Clicks as built (web/src, 2026-12-17): Home > Open case > Open the analysis > Last hour > Run analysis > More > Export > Preview export > Save file.
// Export is in the More menu only while a case is being worked in.
import { test, expect } from '../support/fixtures';
import { startAtHome, openCaseFromHome, fromMore } from '../support/journeys';

// A case with an imported audit file, so the analysis has findings to export (the tracing case holds lanes only, and an export of no findings has no Save file).
const CASE = 'Checkout slowdown, 17 October';

test('REACH-8: journey 11, Export > Preview export shows what the file holds and hides > Save file downloads it', async ({ page }) => {
  test.setTimeout(120_000);
  await startAtHome(page);
  await openCaseFromHome(page, CASE);
  await page.getByRole('button', { name: 'Open the analysis' }).click();
  // The demo's last 15 minutes hold no findings (the first browser run exported an empty file and offered no Save file); its last
  // hour holds three, read from the demo's own export preview.
  await page.getByRole('button', { name: 'Last hour', exact: true }).click();
  const run = page.getByRole('button', { name: 'Run analysis' });
  await expect(run).toBeEnabled();
  const analysed = page.waitForResponse((r) => r.url().includes('/api/analyze'));
  await run.click();
  await analysed;

  await fromMore(page, 'Export');
  const drawer = page.getByRole('dialog', { name: 'Export evidence' });
  await expect(drawer).toBeVisible();
  await drawer.getByRole('button', { name: 'Preview export' }).click();
  // What it contains and what it leaves out, before anything is saved.
  await expect(drawer.getByRole('heading', { name: 'What is hidden' })).toBeVisible({ timeout: 60_000 });
  await expect(drawer.getByRole('heading', { name: 'Manifest' })).toBeVisible();

  const download = page.waitForEvent('download');
  await drawer.getByRole('button', { name: 'Save file', exact: true }).click();
  const file = await download;
  expect(file.suggestedFilename()).not.toBe('');
  await expect(drawer.getByText("Download started. Check your browser's downloads.")).toBeVisible();
  await expect(drawer.getByText('File name')).toBeVisible();
});
