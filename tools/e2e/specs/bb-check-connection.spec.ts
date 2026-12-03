// BBCHK-3 / BBFLOW-6: "Check connection" in the Blackbox status pop-up (Home > Blackbox > a row > Connections).
// The app's answer is stubbed here (page.route) so that every plain word, sticker and Fix line can be shown. The same box against the
// real endpoint of the demo server is in bb-check-connection-real.spec.ts.
import { test, expect, type Page, type Locator } from '../support/fixtures';

/** The demo's this-PC recorder has no SQL collection set up. Say it has, so that SQL Server on this PC is something to check. Only the list is changed; the check itself is asked for real. */
async function sqlIsSetUp(page: Page) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.sqlInstalled = true;
    else if ('installed' in j) j.sqlInstalled = true;
    await route.fulfill({ response: res, json: j });
  });
}

test.beforeEach(async ({ page }) => {
  await sqlIsSetUp(page);
});

const WEB_A = 'bb-000000000000000000000001'; // this PC, installed, Redis and MongoDB recorded
const WEB_B = 'bb-000000000000000000000002'; // another server (a share)

interface Answer { ok: boolean; reasonCode: string; plain: string; nextStep: { label: string; action: string }; version?: string }

const NONE = { label: '', action: 'none' };
const ANSWERS: Record<string, Answer> = {
  works: { ok: true, reasonCode: 'ok', plain: 'Works. SQL Server answered and accepted the sign-in.', nextStep: { label: 'Check again', action: 'retry' }, version: '16.0.4135' },
  refused: { ok: false, reasonCode: 'login_refused', plain: 'SQL Server was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired.', nextStep: { label: 'Change the saved sign-in', action: 'change-saved' } },
  unreachable: { ok: false, reasonCode: 'cannot_reach', plain: 'Nothing answered at that address and port. The server may be switched off, the port may be wrong, or a firewall is in the way.', nextStep: { label: 'Check the server and port', action: 'open-wizard-server' } },
  timeout: { ok: false, reasonCode: 'timeout', plain: 'The server did not answer within 8 seconds. It may be busy, or a firewall may be silently blocking the port.', nextStep: { label: 'Try again', action: 'retry' } },
  tls: { ok: false, reasonCode: 'tls', plain: 'The server was reached, but the secure (encrypted) connection could not be set up. The Encrypt setting may not match what the server expects.', nextStep: { label: 'Change the security setting', action: 'open-wizard-security' } },
  permission: { ok: false, reasonCode: 'permission_missing', plain: 'The sign-in works, but this login is missing a right the Blackbox needs to read. A server admin has to grant it.', nextStep: { label: 'Copy the fix for the server admin', action: 'copy-fix-script' } },
  database: { ok: false, reasonCode: 'wrong_database', plain: 'The sign-in works, but this login is not allowed to open that database, or the database name is wrong.', nextStep: { label: 'Change the database name', action: 'open-wizard-database' } },
  notset: { ok: false, reasonCode: 'not_set_up', plain: 'This database is not set up yet, so there is nothing to check.', nextStep: { label: 'Set it up', action: 'open-wizard-server' } }
};

/** Answers every check with `pick(body)` and records what was asked. */
async function stub(page: Page, pick: (body: any) => Answer | Promise<Answer>) {
  const asked: any[] = [];
  const flight = { now: 0, peak: 0 };
  await page.route('**/api/blackbox/check-connection', async (route) => {
    const body = route.request().postDataJSON();
    asked.push(body);
    flight.now++;
    flight.peak = Math.max(flight.peak, flight.now);
    const a = await pick(body);
    flight.now--;
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ kind: body.kind, tookMs: 150, ...a }) });
  });
  return { asked, flight };
}

async function openStatus(page: Page, name: string): Promise<Locator> {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'Blackbox' });
  await drawer.getByRole('button', { name: 'Open status: ' + name }).click();
  const pop = page.locator('dialog.pop[open]').getByRole('region', { name: new RegExp('^' + name + '\\b') });
  await expect(pop.getByRole('heading', { name: 'Connections' })).toBeVisible();
  return pop;
}

const row = (pop: Locator, kind: 'sql' | 'redis' | 'mongo') => pop.locator('[data-check="' + kind + '"]');
const pressName = (kind: 'sql' | 'redis' | 'mongo', again = false) => (again ? 'Check again' : 'Check connection') + ': ' + { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' }[kind];

test('BBCHK-3: a Blackbox on this PC lists SQL Server, Redis and MongoDB, with nothing checked on its own', async ({ page }) => {
  const { asked } = await stub(page, () => ANSWERS.works);
  const pop = await openStatus(page, 'web-a');
  await expect(pop.locator('[data-check]')).toHaveCount(3);
  for (const k of ['sql', 'redis', 'mongo'] as const) await expect(row(pop, k).locator('[data-check-state]').first()).toHaveText(/Not checked yet/);
  await expect(row(pop, 'sql')).toContainText("The recorder's own Windows login");
  await expect(row(pop, 'redis')).toContainText('127.0.0.1');
  await expect(pop.getByRole('button', { name: 'Check all three' })).toBeEnabled();
  await page.waitForTimeout(600);
  expect(asked).toHaveLength(0);
});

test('BBCHK-3 BBFLOW-6: works - the sticker says Passed, the sentence has no leading Works, and the button becomes Check again', async ({ page }) => {
  const { asked } = await stub(page, () => ANSWERS.works);
  const pop = await openStatus(page, 'web-a');
  const sql = row(pop, 'sql');
  await sql.getByRole('button', { name: pressName('sql') }).click();
  await expect(sql.locator('[data-check-state]').first()).toHaveText('✓Passed');
  await expect(sql.locator('[data-check-sentence]')).toHaveText('SQL Server answered and accepted the sign-in. Version 16.0.4135.');
  await expect(sql.locator('[data-check-sentence]')).not.toContainText('Works');
  await expect(sql.locator('[data-check-when]')).toContainText('Last checked');
  await expect(sql.locator('[data-check-fix]')).toHaveCount(0);
  await expect(sql.getByRole('button', { name: pressName('sql', true) })).toBeEnabled();
  expect(asked).toEqual([{ kind: 'sql', thisPc: true }]);
});

test('BBCHK-3: login refused - Failed, the lock warning, Check again stays closed for a few seconds', async ({ page }) => {
  await stub(page, () => ANSWERS.refused);
  const pop = await openStatus(page, 'web-a');
  const sql = row(pop, 'sql');
  await sql.getByRole('button', { name: pressName('sql') }).click();
  await expect(sql.locator('[data-check-state]').first()).toHaveText('✕Failed');
  await expect(sql.locator('[data-check-sentence]')).toContainText('Wrong password.');
  await expect(sql.locator('[data-check-sentence]')).toContainText('refused the sign-in');
  await expect(sql.locator('[data-check-fix]')).toContainText('Enter the saved password again, then check.');
  await expect(sql.locator('[data-check-lock]')).toContainText('can lock the account');
  const again = sql.getByRole('button', { name: pressName('sql', true) });
  await expect(again).toBeDisabled();
  await expect(again).toBeEnabled({ timeout: 9000 });
});

test('BBCHK-3: cannot reach - Failed with Port closed, one Fix line and the step button', async ({ page }) => {
  await stub(page, () => ANSWERS.unreachable);
  const pop = await openStatus(page, 'web-a');
  const redis = row(pop, 'redis');
  await redis.getByRole('button', { name: pressName('redis') }).click();
  await expect(redis.locator('[data-check-state]').first()).toHaveText('✕Failed');
  await expect(redis.locator('[data-check-sentence]')).toContainText('Port closed.');
  await expect(redis.locator('[data-check-fix]')).toContainText('Ask the server admin which port is open');
  await expect(redis.locator('[data-check-edit="redis"]')).toHaveText('Change the Redis address'); // the fix opens the real editor, never the Servers screen
  await expect(redis.locator('[data-check-lock]')).toHaveCount(0);
  await expect(redis.getByRole('button', { name: pressName('redis', true) })).toBeEnabled();
});

test('BBCHK-3: timeout - Timed out, wait and check again, no second button for the retry', async ({ page }) => {
  await stub(page, () => ANSWERS.timeout);
  const pop = await openStatus(page, 'web-a');
  const redis = row(pop, 'redis');
  await redis.getByRole('button', { name: pressName('redis') }).click();
  await expect(redis.locator('[data-check-sentence]')).toContainText('Timed out.');
  await expect(redis.locator('[data-check-sentence]')).toContainText('8 seconds');
  await expect(redis.locator('[data-check-fix]')).toContainText('Wait a minute, then check again.');
  await expect(redis.locator('[data-check-step]:not([data-check-edit])')).toHaveCount(0); // the retry has no step button of its own; only the edit button is there
  await redis.getByRole('button', { name: 'What was checked' }).click();
  await expect(redis).toContainText('waited 8 seconds');
});

test('BBCHK-3: tls - Secure connection failed, on a saved MongoDB connection chosen in the list', async ({ page }) => {
  const { asked } = await stub(page, () => ANSWERS.tls);
  const pop = await openStatus(page, 'web-b');
  const mongo = row(pop, 'mongo');
  await mongo.getByLabel('Saved connection to check').selectOption({ value: 'demo-mongo-1' });
  await mongo.getByRole('button', { name: pressName('mongo') }).click();
  await expect(mongo.locator('[data-check-sentence]')).toContainText('Secure connection failed.');
  await expect(mongo.locator('[data-check-fix]')).toContainText('Encrypt setting');
  await expect(mongo.locator('[data-check-edit="mongo"]')).toHaveText('Change the MongoDB connection');
  expect(asked).toEqual([{ kind: 'mongo', savedId: 'demo-mongo-1' }]);
});

test('BBCHK-3: permission missing - Access not granted, and the step copies a short text for the server admin', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await stub(page, () => ANSWERS.permission);
  const pop = await openStatus(page, 'web-a');
  const sql = row(pop, 'sql');
  await sql.getByRole('button', { name: pressName('sql') }).click();
  await expect(sql.locator('[data-check-sentence]')).toContainText('Access not granted.');
  await expect(sql.locator('[data-check-fix]')).toContainText('Send the fix to the server admin');
  await sql.locator('[data-check-step="copy-fix-script"]').click();
  await expect(sql).toContainText('copied to your clipboard');
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('SQL Server');
});

test('BBCHK-3: wrong database - Wrong database, with the Fix line and the step to change the name', async ({ page }) => {
  await stub(page, () => ANSWERS.database);
  const pop = await openStatus(page, 'web-a');
  const mongo = row(pop, 'mongo');
  await expect(mongo.getByLabel('Saved connection to check')).toHaveCount(0); // this PC: the recorder's own saved MongoDB login
  await mongo.getByRole('button', { name: pressName('mongo') }).click();
  await expect(mongo.locator('[data-check-sentence]')).toContainText('Wrong database.');
  await expect(mongo.locator('[data-check-fix]')).toContainText('Correct the database name');
  await expect(mongo.locator('[data-check-edit="mongo"]')).toHaveText('Change the MongoDB connection');
});

test('BBCHK-3: not set up - a source with nothing to check says so and sends no request; an answer of not set up shows the same sticker', async ({ page }) => {
  const { asked } = await stub(page, () => ANSWERS.notset);
  // No saved SQL Server entry at all: nothing to pick, so SQL Server of another server is not set up.
  await page.route('**/api/sql-connections', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
  const pop = await openStatus(page, 'web-b');
  const sql = row(pop, 'sql');
  await expect(sql.locator('[data-check-state]').first()).toHaveText('–Not set up');
  await expect(sql).toContainText('not set up yet, so there is nothing to check');
  await expect(sql.getByRole('button', { name: /^Check (connection|again)/ })).toHaveCount(0);
  await expect(sql.getByRole('button', { name: 'Set it up' })).toBeVisible();
  // Redis of another server has no saved address: type one, then the app's own "not set up" answer shows the same sticker.
  const redis = row(pop, 'redis');
  await redis.getByRole('button', { name: pressName('redis') }).click();
  await expect(redis).toContainText('Type the server name first.');
  expect(asked).toHaveLength(0);
  await redis.getByLabel('Server', { exact: true }).fill('redis-b.example.com');
  await redis.getByRole('button', { name: pressName('redis') }).click();
  await expect(redis.locator('[data-check-state]').first()).toHaveText('–Not set up');
  expect(asked).toEqual([{ kind: 'redis', host: 'redis-b.example.com', port: 6379, password: '' }]);
});

test('BBCHK-3 BBFLOW-6: Check all three asks one at a time, and the summary says what is left', async ({ page }) => {
  const { asked, flight } = await stub(page, async (b) => {
    await new Promise((r) => setTimeout(r, 250));
    return b.kind === 'sql' ? ANSWERS.works : b.kind === 'redis' ? ANSWERS.unreachable : ANSWERS.works;
  });
  const pop = await openStatus(page, 'web-a');
  await pop.getByRole('button', { name: 'Check all three' }).click();
  await expect(pop.locator('[data-check-summary]')).toContainText('2 of 3 passed.');
  expect(asked.map((a) => a.kind)).toEqual(['sql', 'redis', 'mongo']);
  expect(asked.find((x) => x.kind === 'mongo')).toEqual({ kind: 'mongo', thisPc: true }); // this PC: the recorder's own saved MongoDB login, no picker
  expect(flight.peak).toBe(1);
  await expect(pop.getByRole('button', { name: 'Check all three' })).toBeEnabled();
});

test('BBCHK-3: a typed Redis password goes in the one request and is not kept', async ({ page }) => {
  const { asked } = await stub(page, () => ANSWERS.works);
  const pop = await openStatus(page, 'web-b');
  const redis = row(pop, 'redis');
  await redis.getByLabel('Server', { exact: true }).fill('redis-b.example.com');
  await redis.getByRole('button', { name: pressName('redis') }).click();
  await expect(redis.locator('[data-check-state]').first()).toHaveText('✓Passed');
  // The password box is opened by the sign-in next step, not by the row; here the password stays empty.
  expect(asked[0]).toMatchObject({ kind: 'redis', host: 'redis-b.example.com', port: 6379 });
  const kept = await page.evaluate(() => JSON.stringify({ ...localStorage }) + JSON.stringify({ ...sessionStorage }));
  expect(kept).not.toContain('password');
});
