// REACH-8, journey 7 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Get the recordings and logs from our remote server onto this PC."
// Expected clicks (journeys file): Home > More > Servers > connect > pick the machine > Get recordings > Land.
// Clicks as built (web/src, 2026-12-17): Home > More > Servers ("Get data from a server") > Connect and check the key > Trust the key >
// Choose machines ("Connect to N machines") > See what they have > Copy to your PC > In your timeline. The buttons "Get recordings" and
// "Land" do not exist under those words. The demo has no server to reach (the saved-servers list answers 503), so the spec checks
// the panel and its steps and the live part is skipped.
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';

const STEPS = ['Connect', 'Trust the key', 'Choose machines', 'Reach them', 'See what they have', 'Copy to your PC', 'In your timeline'];

test('REACH-8: journey 7, Servers opens Get data from a server with every step to the timeline and the connect form', async ({ page, allow }) => {
  allow(/503/, 'the demo has no Salt master and answers the saved-servers list with 503 on purpose');
  await startAtHome(page);
  await fromMore(page, 'Servers');
  const panel = page.getByRole('dialog').filter({ hasText: 'Get data from a server' });
  await expect(panel).toBeVisible();
  for (const step of STEPS) await expect(panel).toContainText(step);
  await expect(panel.getByRole('heading', { name: 'Where is the data?' })).toBeVisible();
  for (const label of ['Address', 'Port', 'User name']) await expect(panel.getByLabel(label).first()).toBeVisible();
  await expect(panel.getByRole('button', { name: 'Connect and check the key' })).toBeVisible();
});

test.skip('REACH-8: journey 7, connect to the remote server and copy its recordings into a case, REACH-8 live part: needs a remote server; Servers are off in the demo', async ({ page }) => {
  // On a live install: Connect and check the key > trust it > Connect to 1 machine > See what they have > Copy > the files listed with
  // their sizes, and the case that now holds them.
  await startAtHome(page);
  await fromMore(page, 'Servers');
});
