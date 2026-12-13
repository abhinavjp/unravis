// BL-1049 (contract docs/prototypes/contracts/blackbox-status.md, prototype blackbox-status-charts-PROTOTYPE.html, Restart row): while the
// recorder restarts after a change made here, the status screen is calm. The headline says "Applying your change", the other cards keep
// their last reading ("Last known: "), the buttons that act on the recorder are off with a reason, and the page reads the status again every
// 2 s. Red only when the server reports the recorder unreachable after 90 s. After the recovery the headline says "Restarted. Recording again."
// The status answers are staged on the demo Blackbox "web-a" (made the Blackbox of this PC for the test).
import { test, expect, type Page } from '../support/fixtures';
import { blackboxDrawer, openStatus } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

type Stage = 'restart' | 'slow' | 'windows' | 'late' | 'back' | 'normal';

/** Answers GET /api/blackbox with the stage the test sets. `reads` counts the status reads the page made. */
async function stage(page: Page) {
  const state = { now: 'restart' as Stage, reads: 0 };
  await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    state.reads += 1;
    const res = await route.fetch();
    const body = await res.json();
    for (const item of body.items ?? []) {
      if (item.name !== 'web-a') continue;
      item.thisPc = true;
      const s = state.now;
      if (s === 'normal') continue;
      if (s === 'back') { item.restartNote = 'Restarted. Recording again.'; continue; }
      const elapsedSeconds = s === 'slow' ? 70 : s === 'late' ? 95 : 5;
      item.restarting = { since: new Date(Date.now() - elapsedSeconds * 1000).toISOString(), reason: 'apply', waitingForWindows: s === 'windows', elapsedSeconds, graceSeconds: 90 };
      item.state = s === 'late'
        ? { state: 'unreachable', label: 'Unreachable', tone: 'bad', detail: '', readiness: 'Cannot test yet' }
        : { state: 'restarting', label: 'Applying your change', tone: 'idle', detail: '', readiness: 'Partly ready' };
    }
    return route.fulfill({ response: res, json: body });
  });
  return state;
}

test('BL-1049: a restart is calm, polls every 2 s, switches the recorder buttons off and ends with Restarted', async ({ page }) => {
  const staged = await stage(page);
  const pop = await openStatus(page, 'web-a');
  // the headline is neutral and says what is going on
  await expect(pop.locator('#hl')).toHaveText('Applying your change');
  await expect(pop.locator('[data-area-headline]')).not.toHaveClass(/bad/);
  await expect(pop.locator('#hsub')).toContainText('The recorder is restarting. This usually takes under a minute.');
  await expect(pop.locator('#hsub')).toContainText('Started 5 s ago');
  // the Recorder card is neutral, the other cards keep their last reading
  await expect(pop.locator('[data-card="recorder"]')).toContainText('Restarting');
  await expect(pop.locator('[data-card="disk"]')).toContainText('Last known: ');
  await expect(pop.getByText('Last reading before the restart')).toBeVisible();
  await expect(pop.getByText('Unreachable')).toHaveCount(0);
  await expect(pop.getByText('Stopped')).toHaveCount(0);
  // the recorder screen: Stop recorder is off, with its reason, and the strip stays on top
  await pop.locator('button[data-key="card:recorder"]').click();
  await expect(pop.locator('#rst-strip')).toContainText('Applying your change.');
  await expect(pop.locator('[data-key="stop"]')).toBeDisabled();
  await expect(pop.locator('#rst-why-f')).toHaveText('Wait until the restart finishes');
  await pop.locator('[data-key="back"]').click();
  // the status is read again every 2 s while the restart is reported
  const before = staged.reads;
  await expect.poll(() => staged.reads, { timeout: 8000 }).toBeGreaterThan(before + 1);
  // longer than usual (60 s) and the Windows wait follow the server's numbers
  staged.now = 'slow';
  await expect(pop.locator('#hsub')).toContainText('This is taking longer than usual. You do not need to do anything yet.');
  staged.now = 'windows';
  await expect(pop.locator('#hsub')).toContainText('Waiting for your OK in the Windows permission window.');
  await expect(pop.getByRole('button', { name: 'Try again' })).toHaveCount(0);
  // the recorder answers: the line says so, and polling stops
  staged.now = 'back';
  await expect(pop.locator('#hsub')).toHaveText('Restarted. Recording again.');
  staged.now = 'normal';
  await expect(pop.locator('[data-restart]')).toHaveCount(0);
  await expect(pop.locator('#hsub')).toHaveText('Restarted. Recording again.');
  const after = staged.reads;
  await page.waitForTimeout(5000);
  expect(staged.reads - after).toBeLessThanOrEqual(1);
});

test('BL-1049: after 90 s without an answer the red box appears with Check again, and the buttons say why they are off', async ({ page }) => {
  const staged = await stage(page);
  staged.now = 'late';
  const pop = await openStatus(page, 'web-a');
  await expect(pop.locator('#hl')).toHaveText('Recorder unreachable');
  await expect(pop.locator('[data-area-headline]')).toHaveClass(/bad/);
  await expect(pop.locator('#hsub')).toContainText('has not answered for 90 seconds');
  await expect(pop.locator('[data-card="recorder"]')).toContainText('Unreachable');
  await expect(pop.locator('[data-card="recorder"]')).toContainText('No answer for 90 s.');
  await pop.locator('button[data-key="card:recorder"]').click();
  await expect(pop.locator('[data-key="stop"]')).toBeDisabled();
  await expect(pop.locator('#rst-why-f')).toHaveText('The recorder is not answering. Fix that first (see the red box)');
  await pop.locator('[data-key="back"]').click();
  // Check again asks once more; the answer is still late
  await pop.locator('[data-key="rst-check"]').click();
  await expect(pop.locator('#hsub')).toContainText('Checked again. Still no answer.');
  // the recorder is back: Check again finds it and the screen is normal
  staged.now = 'normal';
  await pop.locator('[data-key="rst-check"]').click();
  await expect(pop.locator('[data-restart]')).toHaveCount(0);
  const drawer = await blackboxDrawer(page);
  await expect(drawer).toBeVisible();
});
