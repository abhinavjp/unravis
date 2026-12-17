// BL-AUD-078: the words of the approved prototype web/prototype/blackbox-check.html in the real Blackbox drawer.
// Path: Home > Blackbox (header) > a recorder's More > Connections. Every test starts at the home screen.
// The check answers are stubbed (page.route) so every state can be shown; the list itself is the demo server's real answer.
import { test, expect, type Page } from '../support/fixtures';
import { goHome } from '../support/ui';
import { blackboxDrawer, recorderMore } from '../support/bbStatus';

const ANSWERED: Record<string, string> = { sql: 'SQL Server answered and accepted the sign-in.', redis: 'Redis answered.', mongo: 'MongoDB answered and accepted the sign-in.' };

async function stubChecks(page: Page) {
  await page.route('**/api/blackbox/check-connection', async (route) => {
    const body = route.request().postDataJSON();
    const works = { ok: true, reasonCode: 'ok', plain: ANSWERED[body.kind] ?? ANSWERED.sql, nextStep: { label: 'Check again', action: 'retry' } };
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ kind: body.kind, tookMs: 120, ...works }) });
  });
}

/** Changes only the this-PC part of the real list answer. */
async function thisPcIs(page: Page, patch: Record<string, unknown>) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) Object.assign(j.thisPc, patch);
    else if ('installed' in j) Object.assign(j, patch);
    await route.fulfill({ response: res, json: j });
  });
}

test('BL-AUD-078: the drawer says what a recorder is, and its close button closes it', async ({ page }) => {
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await expect(drawer.locator('[data-recorders-note]')).toHaveText("A recorder is the small program that watches a server's databases.");
  await drawer.getByRole('button', { name: 'Close the Blackbox panel', exact: true }).last().click();
  await expect(page.locator('.blackbox-drawer')).toHaveCount(0);
  await expect(page.locator('#start-title')).toBeVisible();
});

test('BL-AUD-078: when this PC was asked and has no recorder, the drawer says the databases can still be checked', async ({ page }) => {
  await thisPcIs(page, { scanned: true, installed: false, running: false });
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await expect(drawer.locator('[data-no-recorder-here]')).toHaveText('No recorder is installed here. You can still check each database.');
});

test('BL-AUD-078: after Scan this PC finds no recorder, the drawer says so once', async ({ page }) => {
  await thisPcIs(page, { scanned: true, installed: false, running: false });
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await drawer.getByRole('button', { name: 'Scan this PC', exact: true }).click();
  await expect(drawer.getByText('This PC has no Blackbox. Place one here, or scan again after you install one.')).toBeVisible();
  await expect(drawer.locator('[data-no-recorder-here]')).toHaveCount(0);
});

test('BL-AUD-078: a recorder on this PC is not called missing', async ({ page }) => {
  await thisPcIs(page, { scanned: true, installed: true });
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await expect(drawer.locator('[data-recorders-note]')).toBeVisible();
  await expect(drawer.locator('[data-no-recorder-here]')).toHaveCount(0);
});

test('BL-AUD-078: a database with nothing saved explains What was checked: nothing was tried', async ({ page }) => {
  await stubChecks(page);
  await page.route('**/api/sql-connections', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
  await goHome(page);
  const more = await recorderMore(page, 'web-b');
  const sql = more.locator('[data-check="sql"]');
  await expect(sql.locator('[data-check-state]').first()).toHaveText('–Not set up');
  await sql.locator('[data-check-help="notset"]').click();
  const list = sql.locator('[data-check-help-list="notset"]');
  await expect(list).toContainText('No connection details are saved for this source.');
  await expect(list).toContainText('Nothing was tried.');
  await expect(sql.locator('[data-check-help="notset"]')).toHaveAttribute('aria-expanded', 'true');
  await sql.locator('[data-check-help="notset"]').click();
  await expect(list).toHaveCount(0);
});

test('BL-AUD-078: all three set up and passed says All three work. Nothing to fix.', async ({ page }) => {
  await stubChecks(page);
  // The demo recorder on this PC reports SQL Server only, so the this-PC answer is told that Redis and MongoDB are recorded too.
  // SQL Server is running too: the first browser run left it stopped, so the line under the status said SQL Server needed a fix
  // right above "All three work".
  await thisPcIs(page, { sqlInstalled: true, sqlRunning: true, redisState: 'ok', mongoState: 'ok' });
  await goHome(page);
  const more = await recorderMore(page, 'web-a');
  await more.getByRole('button', { name: 'Check all three' }).click();
  await expect(more.locator('[data-check-summary]')).toHaveText('All three work. Nothing to fix.');
  await expect(page.locator('.blackbox-drawer').getByText(/needs? a fix/), 'no line on the same screen says a database needs a fix').toHaveCount(0);
});
