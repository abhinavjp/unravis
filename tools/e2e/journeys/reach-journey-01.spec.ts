// REACH-8, journey 1 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Is my SQL, Redis and Mongo connection working, for the Blackbox on this server?"
// Expected clicks (journeys file): Home > More > Blackbox > Check connection (one per saved source, and Check all three).
// Clicks as built (web/src, 2026-12-17): Home > More > Blackbox > the recorder's row > More about this recorder > Connections >
// Check all three (each box also has its own "Check connection: <database>"). The journeys file still says NOT REACHED: BBCHK-3 (REACH-10);
// the Connections section is built (BlackboxPanel.svelte, blackboxCheck/), BBCHK-3 is not ticked yet.
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';
import { recorderMore } from '../support/bbStatus';

const KINDS = ['sql', 'redis', 'mongo'] as const;

test('REACH-8: journey 1, Blackbox > the recorder row > Connections > Check all three gives every database a state and one next step', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
  await expect(page.locator('.blackbox-drawer')).toBeVisible();
  // web-a is the demo's Blackbox on this PC.
  const more = await recorderMore(page, 'web-a');
  await expect(more.getByRole('heading', { name: 'Connections' })).toBeVisible();
  for (const kind of KINDS) await expect(more.locator(`[data-check="${kind}"]`)).toBeVisible();

  await more.getByRole('button', { name: 'Check all three', exact: true }).click();
  for (const kind of KINDS) {
    const box = more.locator(`[data-check="${kind}"]`);
    // Works, Failed (login refused, cannot reach) or Not set up: never left at "not checked" or "checking".
    await expect(box.locator('[data-check-state]').first()).toHaveAttribute('data-check-state', /^(ok|fail|notset)$/, { timeout: 30_000 });
    // One next step: a Fix line, the step the answer offers or Set it up; after a pass the main button itself says Check again.
    if ((await box.locator('[data-check-state]').first().getAttribute('data-check-state')) === 'ok') await expect(box.locator('[data-check-btn]')).toHaveText('Check again');
    else await expect(box.locator('[data-check-fix], [data-check-step], [data-set-it]').first()).toBeVisible();
  }
  await expect(more.locator('[data-check-summary]')).toHaveText(/\S/);
});

test.skip('REACH-8: journey 1, a real SQL Server, Redis and MongoDB answer with works, login refused or cannot reach, BBCHK-3 (REACH-10): the demo answers every check itself and BBCHK-3 is still open', async ({ page }) => {
  // On a live install with saved sources: the same clicks as above, then each box shows the real answer of that database.
  await startAtHome(page);
  await fromMore(page, 'Blackbox');
});
