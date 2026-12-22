// BBMX-2: the source cards of the create-a-case wizard (Find on this PC, MongoDB, SQL Server, Redis), the names of a chosen source, and two
// Blackbox controls those cards share with the recorder pages, for the buttons no other spec presses by their data-* hook. Each test starts
// from the start screen, reaches the control the way a person does, clicks it by its hook and checks what the click did.
// The demo has no real scan, MongoDB, SQL Server or Redis, so the calls that need one are answered here (page.route); the rest is the demo.
import { test, expect, type Page } from '../support/fixtures';
import { goHome } from '../support/ui';
import { blackboxDrawer, statusDialog, stubCardStates } from '../support/bbStatus';
import { Mock, MONGO_STATE, openPopup } from '../support/ui-connect-lib';

async function newCaseSources(page: Page, title: string, envs = '') {
  await goHome(page);
  await page.getByRole('button', { name: 'Create a new case' }).click();
  await expect(page.getByText('Nothing is saved until the last step.')).toBeVisible();
  await page.getByLabel('Case name').fill(title);
  if (envs !== '') await page.getByLabel('Environments (optional)').fill(envs);
  await page.getByRole('button', { name: 'Next' }).click();
  await expect(page.getByRole('heading', { name: 'Choose what to look at' })).toBeVisible();
}

const tilesHeading = (page: Page) => page.getByRole('heading', { name: 'What do you want to add?' });

/** Back from an open card to the kinds. A card that still holds typed input asks first; the answer is to leave, since what it held was added. */
async function backToList(page: Page) {
  await page.getByRole('button', { name: 'Back to the list', exact: true }).click();
  const leave = page.getByRole('button', { name: 'Leave and lose it' });
  await expect(tilesHeading(page).or(leave)).toBeVisible();
  if (await leave.isVisible()) await leave.click();
  await expect(tilesHeading(page)).toBeVisible();
}

// ---------------------------------------------------------------- Find on this PC: "Where is it?"

const SCAN = '0123456789abcdef0123456789abcdef';
const finding = (id: string, over: Record<string, unknown>) => ({
  id, detector: 'iis', kind: 'log-set', importer: 'iis-w3c', host: 'WEB01', display: 'Source ' + id, confidence: 90, shows: 'discover.iis.shows', how: '',
  sizeBytes: 2048, files: 3, oldest: '2026-10-01T00:00:00Z', newest: '2026-10-20T00:00:00Z', needsAdmin: false, cost: 'small', verified: true, unreadable: '', suggest: null, ...over
});

/** A scan of this PC that found one source it could not read yet, and the answer of "Where is it?" for it. Answers what was asked. */
async function mockScan(page: Page) {
  const located: unknown[] = [];
  await page.route('**/api/discover/capabilities', (route) => route.fulfill({ json: { supported: true, elevated: false, os: 'windows' } }));
  await page.route(/\/api\/discover\/scans$/, (route) => route.fulfill({ status: 202, json: { scanId: SCAN } }));
  await page.route(new RegExp('/api/discover/scans/' + SCAN + '$'), (route) => route.fulfill({
    json: {
      state: 'done', startedAt: new Date().toISOString(), gaps: [], progress: [],
      host: { label: 'WEB01', proposed: false, tz: 'UTC', cores: 4, aliases: [] },
      findings: [finding('unverif1', { display: 'App log not read yet', verified: false, importer: '', unreadable: 'discover.wrongformat.shows', detector: 'applog', kind: 'log-file' })]
    }
  }));
  await page.route(new RegExp('/api/discover/scans/' + SCAN + '/findings/unverif1/locate$'), (route) => {
    located.push(route.request().postDataJSON());
    return route.fulfill({ json: { verified: true, files: 2, finding: finding('unverif1', { display: 'App log not read yet', detector: 'applog', kind: 'log-file', importer: 'log4net-text' }) } });
  });
  return located;
}

test('BBMX-2aa: Where is it? opens the path form, Cancel closes it, and Check this place makes the source readable', async ({ page }) => {
  const located = await mockScan(page);
  await newCaseSources(page, 'QA BBMX2 Locate');
  await page.getByRole('button', { name: /^Find on this PC/ }).click();
  await page.getByRole('button', { name: 'Look on this PC' }).click();
  const row = page.locator('[data-finding="unverif1"]');
  await expect(row.locator('.status')).toHaveText('Not readable yet');

  const open = row.locator('[data-locate-open]');
  await expect(open).toHaveText('Where is it?');
  await open.click();
  const path = row.getByLabel('Path on this computer');
  await expect(path).toBeVisible();
  await row.locator('[data-locate-cancel]').click();
  await expect(path).toHaveCount(0);
  await expect(open).toBeVisible();
  expect(located).toEqual([]);

  await open.click();
  await path.fill('C:/Logs/App');
  const check = row.locator('[data-locate-check]');
  await expect(check).toHaveText('Check this place');
  await check.click();
  await expect.poll(() => located).toEqual([{ path: 'C:/Logs/App' }]);
  await expect(row.locator('.status')).toHaveText('Works');
  await expect(row.getByRole('checkbox')).toBeEnabled();
  await expect(row.locator('[data-locate-open]')).toHaveCount(0);
});

// ---------------------------------------------------------------- MongoDB

const AUDIT_DB = 'Sandbox_ApiAuditLogs';

test('BBMX-2ab: the MongoDB card tests and lists databases, Test again asks again, Change the choices reopens them, and Remove drops the connection', async ({ page }) => {
  const tests: unknown[] = [];
  await page.route('**/api/connections/test', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    tests.push(route.request().postDataJSON());
    await route.fulfill({ json: { databases: [AUDIT_DB, 'orders', 'admin'] } });
  });
  await newCaseSources(page, 'QA BBMX2 Mongo');
  await page.getByRole('button', { name: /^MongoDB/ }).click();
  await page.getByLabel('Use a saved connection').selectOption({ index: 1 });

  const testButton = page.locator('[data-mongo-test]');
  await expect(testButton).toHaveText('Test and list databases');
  await testButton.click();
  const auditDb = page.getByRole('group', { name: AUDIT_DB });
  await expect(auditDb).toBeVisible();
  expect(tests).toHaveLength(1);

  const again = page.locator('[data-mongo-test-again]');
  await expect(again).toHaveText('Test again');
  await again.click();
  await expect.poll(() => tests.length).toBe(2);
  await expect(page.locator('section.conn p.line')).toHaveText('Connected. Found 3 databases.');

  // A database switched on is a source. Back at the kinds and in the card again, the list is folded to one line until Change the choices.
  await auditDb.getByRole('switch', { name: /API audit logs/ }).check();
  await expect(page.locator('[data-added-note]')).toContainText(/^Added /);
  await backToList(page);
  await page.getByRole('button', { name: /^MongoDB/ }).click();
  await expect(auditDb).toHaveCount(0);
  const change = page.locator('[data-mongo-change]');
  await expect(change).toHaveText('Change the choices');
  await change.click();
  await expect(auditDb.getByRole('switch', { name: /API audit logs/ })).toBeChecked();

  // Remove this connection takes its databases off the list and goes back to the kinds.
  const remove = page.locator('[data-mongo-remove]');
  await expect(remove).toHaveText('Remove this connection');
  await remove.click();
  await expect(tilesHeading(page)).toBeVisible();
  await expect(page.getByText('Nothing added yet. Pick a kind above.')).toBeVisible();
});

// ---------------------------------------------------------------- SQL Server

const KEPT = { id: 'qa-sql-0', label: 'QA kept SQL', server: 'qa-kept.example.invalid', host: 'qa-kept.example.invalid', port: 1433, auth: 'sql', username: 'qa_ro', database: '', encrypt: 'optional', trustServerCertificate: false, hasPassword: true, savedAt: '2026-10-20T08:00:00Z' };

test('BBMX-2ac: the SQL Server card uses a kept connection, tests it, lets the database be typed, and Add and keep details adds the server', async ({ page }) => {
  const tests: Array<Record<string, unknown>> = [];
  const saves: Array<Record<string, unknown>> = [];
  await page.route('**/api/sql-connections', async (route) => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      saves.push(body);
      return route.fulfill({ json: { ...KEPT, id: 'qa-sql-1', label: String(body.label || body.server), database: String(body.database ?? '') } });
    }
    return route.fulfill({ json: [KEPT] });
  });
  await page.route('**/api/sql-connections/test', async (route) => {
    tests.push(route.request().postDataJSON());
    await route.fulfill({ json: { version: '16.0', edition: 'Standard', databases: ['orders', 'audit_log'] } });
  });
  await page.route('**/api/probe/reachable', (route) => route.fulfill({ json: { reachable: true } }));
  await newCaseSources(page, 'QA BBMX2 SQL');
  await page.getByRole('button', { name: /^SQL Server/ }).click();

  const use = page.locator('[data-sql-use]');
  await expect(use).toHaveAttribute('aria-label', 'Use: QA kept SQL');
  await use.click();
  await expect(page.locator('input[id$="-server"]')).toHaveValue('qa-kept.example.invalid');
  await expect(page.locator('input[id$="-user"]')).toHaveValue('qa_ro');

  const testButton = page.locator('[data-sql-test]');
  await expect(testButton).toHaveText('Test and list databases');
  await testButton.click();
  await expect.poll(() => tests.length).toBe(1);
  expect(tests[0]).toMatchObject({ server: 'qa-kept.example.invalid', username: 'qa_ro', savedId: 'qa-sql-0' });
  await expect(page.locator('.sql p.line')).toContainText('SQL Server 16.0 Standard');
  await expect(page.locator('select[id$="-db"] option', { hasText: 'orders' })).toHaveCount(1);

  const typed = page.locator('[data-sql-type-db]');
  await expect(typed).toHaveText('Type the database name');
  await typed.click();
  await expect(page.locator('select[id$="-db"]')).toHaveCount(0);
  await page.locator('input[id$="-db"]').fill('orders');

  const add = page.locator('[data-sql-add]');
  await expect(add).toHaveText('Add and keep details');
  await add.click();
  await expect.poll(() => saves.length).toBe(1);
  expect(saves[0]).toMatchObject({ server: 'qa-kept.example.invalid' });
  await expect(tilesHeading(page)).toBeVisible();
  await expect(page.locator('[data-added-note]')).toContainText(/^Added /);
});

// ---------------------------------------------------------------- the names of a chosen source

test('BBMX-2ad: a chosen Redis address takes an environment from its chip, Check again reaches it, and Remove takes it off the list', async ({ page }) => {
  const probes: unknown[] = [];
  await page.route('**/api/probe/reachable', (route) => {
    probes.push(route.request().postDataJSON());
    return route.fulfill({ json: probes.length === 1 ? { reachable: false, reason: 'refused' } : { reachable: true } });
  });
  await page.route('**/api/redis-connections', async (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: [] });
    const body = route.request().postDataJSON() as { label: string; host: string; port: number; username: string };
    await route.fulfill({ json: { id: 'qa-redis-1', label: body.label, host: body.host, port: body.port, username: body.username, hasPassword: false } });
  });
  await newCaseSources(page, 'QA BBMX2 Names', 'Production, UAT');
  await page.getByRole('button', { name: /^Redis\b/ }).click();
  await page.locator('#cw-host').fill('127.0.0.1');
  await page.locator('#cw-port').fill('6380');
  await page.locator('#cw-name').fill('QA redis names');
  await page.locator('[data-key="cw-save"]').click();
  await expect(page.locator('[data-added-note]')).toContainText(/^Added /);
  // The card either offers the recorder (a Blackbox is on this PC) or goes back to the kinds by itself.
  await expect(page.locator('[data-act="cw-use"]').or(tilesHeading(page))).toBeVisible();
  if (!(await tilesHeading(page).isVisible())) await backToList(page);

  await page.getByText('Names (optional)').click();
  const source = page.getByRole('group', { name: /127\.0\.0\.1:6380/ });
  await expect(source.locator('p.reach')).toContainText('Could not reach 127.0.0.1:6380.');

  // The environments typed on the first step are offered as chips; one press names the source.
  const chip = source.locator('[data-tag-chip]').filter({ hasText: 'Production' });
  await expect(chip).toHaveAttribute('aria-label', 'Use Production as the environment');
  await chip.click();
  await expect(source.getByLabel('Environment', { exact: true })).toHaveValue('Production');
  await expect(source.locator('[data-tag-chip]').filter({ hasText: 'Production' })).toHaveCount(0);
  await expect(source.locator('[data-tag-chip]').filter({ hasText: 'UAT' })).toHaveCount(1);

  const checkAgain = source.locator('[data-reach-again]');
  await expect(checkAgain).toHaveText('Check again');
  await checkAgain.click();
  await expect.poll(() => probes.length).toBe(2);
  await expect(source.locator('p.reach')).toHaveText('Reached 127.0.0.1:6380.');
  await expect(checkAgain).toHaveCount(0);

  const remove = source.locator('[data-source-remove]');
  await expect(remove).toHaveText('Remove');
  await remove.click();
  await expect(source).toHaveCount(0);
  await expect(page.getByText('Nothing added yet. Pick a kind above.')).toBeVisible();
});

// ---------------------------------------------------------------- Blackbox controls the cards share

test('BBMX-2ae: Open status on a row of the Blackbox list opens the status of that recorder', async ({ page }) => {
  await stubCardStates(page, 'web-a', 'ok');
  const drawer = await blackboxDrawer(page);
  const open = drawer.locator('[data-open-for][aria-label="Open status: web-a"]');
  await expect(open).toHaveText('Open status');
  await open.click();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  const pop = statusDialog(page);
  await expect(pop.locator('[data-area-headline]')).toBeVisible();
  await expect(pop.locator('#pt')).toHaveText('web-a This PC');
});

test.describe('the MongoDB recorder pop-up (no demo cases)', () => {
  test.use({ demoOptions: { cases: false } });

  test('BBMX-2af: Show password shows the typed password and Hide password masks it again', async ({ page, api }) => {
    const m = await Mock.install(page, api);
    await m.reset(page, { width: 1440, height: 900 }, MONGO_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'mongo', 'flow');
    const box = popup.getByLabel('Password', { exact: true });
    await box.fill('not-a-real-password');
    await expect(box).toHaveAttribute('type', 'password');
    const reveal = popup.locator('[data-reveal-password]');
    await expect(reveal).toHaveText('Show password');
    await reveal.click();
    await expect(box).toHaveAttribute('type', 'text');
    await expect(reveal).toHaveText('Hide password');
    await expect(reveal).toHaveAttribute('aria-pressed', 'true');
    await reveal.click();
    await expect(box).toHaveAttribute('type', 'password');
    expect(m.sent).toEqual([]);
  });
});
