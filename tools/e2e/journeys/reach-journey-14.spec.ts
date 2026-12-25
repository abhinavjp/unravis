// REACH-8, journey 14 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "The AI gave me a reference code for a record. Open that record."
// Expected clicks (journeys file): Home > More > AI access > Open evidence > paste. NOT REACHED: BL-349 (REACH-11); only the server route exists.
// web/src (2026-12-17) has no "Open evidence" button, so the journey is skipped with its id. The clicks up to AI access are kept below.
import { test } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';

test.skip('REACH-8: journey 14, AI access > Open evidence > paste a reference code opens its record, BL-349 (REACH-11): no Open evidence screen in the app yet', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'AI access');
  await page.getByRole('button', { name: 'Open evidence' }).click();
});
