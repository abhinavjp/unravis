// BBMX-2: the buttons of the Blackbox drawer's own pop-ups and tools that no other spec presses by name, each pressed by its data hook with
// what it changes checked afterwards: the tool pop-up (Check, Try again, Close), Snapshot, a new read key, Update, Apply settings with its
// target picker, Diagnostics, the read key, Collect SQL data, the four Reload this page buttons, the Check connection row and the Place
// wizard's footer. Path: Home > Blackbox (header) > a row > More about this recorder > the tool. Each test starts at home.
// The list and the recorder are the demo's own; only what the demo cannot give (a failure, a recorder update, an install) is answered by
// the test with page.route, and each test says which.
import { test, expect, type Page } from '../support/fixtures';
import type { Locator, Route } from '@playwright/test';
import { goHome } from '../support/ui';
import { blackboxDrawer, openRecorderTool, recorderMore } from '../support/bbStatus';

type Json = any; // eslint-disable-line @typescript-eslint/no-explicit-any

/** Changes only the this-PC part of the real list answer. */
async function thisPcIs(page: Page, patch: () => Record<string, unknown>) {
  await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    // A read still in flight when the test ends finds the page closing ("Response has been disposed"): that is the end of the test, not a failure.
    const res = await route.fetch().catch(() => null);
    const j = res && (await res.json().catch(() => null));
    if (!res || !j) return;
    Object.assign(j.thisPc, patch());
    await route.fulfill({ response: res, json: j }).catch(() => {});
  });
}

const clipboard = (page: Page) => page.evaluate(() => navigator.clipboard.readText());
const popOf = (page: Page) => page.locator('dialog.pop[open]').last();

/** Counts the page loads, so a Reload this page button can be seen to reload. */
function loadCounter(page: Page) {
  const seen = { n: 0 };
  page.on('load', () => { seen.n++; });
  return seen;
}

test('BBMX-2bl: the Check tool of another server checks again, Try again reads the list after it failed, and Close closes the tool', async ({ page, allow }) => {
  allow(/status of 500/, 'the Blackbox list fails once on purpose to show Try again');
  const checks: string[] = [];
  page.on('request', (r) => { if (r.method() === 'POST' && /\/api\/blackbox\/[^/]+\/check$/.test(new URL(r.url()).pathname)) checks.push(r.url()); });
  let checksAnswered = 0;
  page.on('response', (r) => { if (r.request().method() === 'POST' && /\/api\/blackbox\/[^/]+\/check$/.test(new URL(r.url()).pathname)) checksAnswered++; });
  let failList = false;
  let failedAfterSecondCheck = false;
  await page.route(/\/api\/blackbox(\?.*)?$/, (route) => {
    if (!failList || route.request().method() !== 'GET') return route.fallback();
    if (checksAnswered === 2) failedAfterSecondCheck = true;
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The list could not be read (test).' }) });
  });
  await goHome(page);
  const more = await recorderMore(page, 'web-b');
  const opener = more.locator('[data-recorder-tool="check"]');
  await opener.click();
  const pop = popOf(page);
  const again = pop.locator('[data-panel-check-again]');
  await expect(again).toHaveText('Check again');
  await expect.poll(() => checks.length).toBe(1); // the tool checks once by itself when it opens
  await expect(again).toBeEnabled();

  failList = true;
  await again.click();
  await expect.poll(() => checks.length).toBe(2);
  // Every check reads the list again when it ends. A read left over from the first check can fail and show the error too, and the second
  // check's own read, let through, would then take Try again away before it is pressed: wait until that last read is the one that failed.
  await expect.poll(() => failedAfterSecondCheck).toBe(true);
  await expect(pop.locator('[data-status-load-error]')).toContainText('The Blackbox list could not be loaded.');
  const retry = pop.locator('[data-panel-load-retry]');
  await expect(retry).toHaveText('Try again');
  failList = false;
  await retry.click();
  await expect(pop.locator('[data-status-load-error]')).toHaveCount(0);
  await expect(retry).toHaveCount(0);

  const close = pop.locator('[data-panel-pop-close]');
  await expect(close).toHaveText('Close');
  await close.click();
  await expect(popOf(page)).toHaveCount(0);
  await expect(opener).toBeFocused();
});

test('BBMX-2bm: Snapshot: Copy the path puts the folder on the clipboard and Done goes back to the list', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const DIR = String.raw`D:\Snapshots\bbmx2-test`;
  // MOCK: a snapshot copies the recording to disk; the test answers it.
  await page.route('**/api/blackbox/this-pc/snapshot', (route) => route.fulfill({ json: { dir: DIR, bytes: 2048, recordings: 1, logs: 0 } }));
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'snapshot');
  await expect(pop.getByRole('heading', { name: 'Snapshot taken: web-a' })).toBeVisible();
  await pop.locator('[data-panel-snapshot-copy]').click();
  await expect(pop.getByText('Path copied.', { exact: true })).toBeVisible();
  await expect.poll(() => clipboard(page)).toBe(DIR);
  const done = pop.locator('[data-panel-snapshot-done]');
  await expect(done).toHaveText('Done');
  await done.click();
  await expect(popOf(page)).toHaveCount(0);
  await expect((await blackboxDrawer(page)).getByRole('button', { name: 'Open status: web-a', exact: true })).toBeVisible();
});

test('BBMX-2bn: a new read key for another server is sent and the screen says it was saved', async ({ page, api }) => {
  const list = (await api('GET', '/api/blackbox')).json as Json;
  const webC = list.items.find((i: Json) => i.name === 'web-c');
  expect(webC, 'the demo lists web-c').toBeTruthy();
  const sent: unknown[] = [];
  // MOCK: the key is tried on a server the demo cannot reach; the test answers with the same entry.
  await page.route(/\/api\/blackbox\/[^/]+\/key$/, (route) => {
    if (route.request().method() !== 'PUT') return route.fallback();
    sent.push(route.request().postDataJSON());
    return route.fulfill({ json: webC });
  });
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-c', 'key');
  const box = pop.getByLabel('New read key');
  await box.fill('ubk-bbmx2-test-key');
  const save = pop.locator('[data-panel-save-key]');
  await expect(save).toHaveText('Save the new key');
  await save.click();
  await expect(pop.getByText('The new key was tried and saved.', { exact: true })).toBeVisible();
  expect(sent).toEqual([{ key: 'ubk-bbmx2-test-key' }]);
  await expect(box).toHaveValue('');
});

test('BBMX-2bo: Update the recorder sends the update and says the recorder started again', async ({ page }) => {
  await thisPcIs(page, () => ({ updateAvailable: true }));
  let updates = 0;
  // MOCK: an update swaps the recorder program on the machine; the test answers it.
  await page.route('**/api/blackbox/this-pc/update', (route) => {
    updates++;
    return route.fulfill({ json: { ok: true, updated: true, wasRunning: true, restarted: true } });
  });
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'update');
  await expect(pop.getByText('A newer recorder is ready', { exact: true })).toBeVisible();
  const update = pop.locator('[data-panel-update]');
  await expect(update).toHaveText('Update the recorder');
  await update.click();
  await expect(pop.getByText('Updated. The recorder started again with the new program. Your recordings and settings were kept.')).toBeVisible();
  expect(updates).toBe(1);
});

test('BBMX-2bp: Apply settings: a typed target is added and removed, Cancel closes with nothing sent, and Apply sends the settings and says so', async ({ page }) => {
  const applied: unknown[] = [];
  // MOCK: applying restarts the recorder service on the machine; the test answers it.
  await page.route('**/api/blackbox/this-pc/apply', (route) => {
    applied.push(route.request().postDataJSON());
    return route.fulfill({ json: { ok: true, restarted: true } });
  });
  await goHome(page);
  let pop = await openRecorderTool(page, 'web-a', 'apply');
  await expect(pop.getByRole('heading', { name: 'Apply settings' })).toBeVisible();
  await pop.getByLabel('Target name', { exact: true }).fill('QaPool7');
  const add = pop.locator('[data-target-add]');
  await expect(add).toHaveText('Add target');
  await add.click();
  const chip = pop.locator('li.bb-chip', { hasText: 'App pool: QaPool7' });
  await expect(chip).toBeVisible();
  await expect(pop.getByText('QaPool7 added to the targets.', { exact: true })).toBeAttached();
  await chip.locator('[data-target-remove]').click();
  await expect(chip).toHaveCount(0);
  await expect(pop.getByText('QaPool7 removed from the targets.', { exact: true })).toBeAttached();

  const cancel = pop.locator('[data-panel-apply-cancel]');
  await expect(cancel).toHaveText('Cancel');
  await cancel.click();
  await expect(popOf(page)).toHaveCount(0);
  expect(applied).toEqual([]);

  pop = await openRecorderTool(page, 'web-a', 'apply');
  const apply = pop.locator('[data-panel-apply]');
  await expect(apply).toBeEnabled();
  await apply.click();
  await expect.poll(() => applied.length).toBe(1);
  await expect(popOf(page)).toHaveCount(0);
  await expect((await recorderMore(page, 'web-a')).getByText('Applied. The service restarted with the new settings.')).toBeVisible();
});

test('BBMX-2bq: Diagnostics reads the timing log, copies what it found, and reads it again', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  let reads = 0;
  // MOCK: the demo recorder keeps no timing log; the test answers with a short one.
  await page.route(/\/api\/blackbox\/[^/]+\/diagnostics$/, (route) => {
    reads++;
    return route.fulfill({ json: {
      state: 'running', label: 'Running', detail: '', headline: 'Readings are on time (test).',
      findings: [{ code: 'on-time', cause: false, title: 'On time.', detail: 'Nothing ran late (test).' }],
      lines: 2, log: 'line one\nline two', text: 'Diagnostics for web-a (test).'
    } });
  });
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'diagnostics');
  const read = pop.locator('[data-diag-read]');
  await expect(read).toHaveText('Read the timing log');
  expect(reads).toBe(0); // nothing is read until the button is pressed
  await read.click();
  await expect(pop.getByText('Readings are on time (test).', { exact: true })).toBeVisible();
  await expect(read).toHaveText('Read again');
  expect(reads).toBe(1);

  await pop.locator('[data-diag-copy]').click();
  await expect(pop.getByText('Copied. Paste it where you need it.', { exact: true })).toBeVisible();
  await expect.poll(() => clipboard(page)).toBe('Diagnostics for web-a (test).');

  await read.click();
  await expect.poll(() => reads).toBe(2);
  await expect(pop.getByText('Readings are on time (test).', { exact: true })).toBeVisible();
});

test('BBMX-2br: the read key shows on Show, hides on Hide, and Copy puts it on the clipboard', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'read-key');
  await expect(pop).not.toContainText('ubk-');
  await pop.locator('[data-readkey-show]').click();
  await expect(pop.locator('.bb-key-value')).toContainText('ubk-demo-a');
  await pop.locator('[data-readkey-hide]').click();
  await expect(pop).not.toContainText('ubk-');
  await expect(pop.locator('[data-readkey-show]')).toBeVisible();

  await pop.locator('[data-readkey-copy]').click();
  await expect(pop.getByText('Copied. Paste it where it is needed. Unravis does not keep a copy of it on this page.', { exact: true })).toBeVisible();
  await expect.poll(() => clipboard(page)).toBe('ubk-demo-a-NOT-A-REAL-KEY');
  await expect(pop).not.toContainText('ubk-');
});

test('BBMX-2bs: Collect SQL data refused: Copy script copies the grant and Check again reads this PC again', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const GRANT = 'GRANT VIEW SERVER STATE TO [NT SERVICE\\UnravisBlackboxSql]; -- bbmx2 test';
  await thisPcIs(page, () => ({ sqlInstalled: true, sqlRunning: true, sqlState: 'needs-grant', sqlReason: 'login', sqlShowGrant: true, sqlGrantScript: GRANT }));
  const scans: string[] = [];
  page.on('request', (r) => { if (r.method() === 'GET' && new URL(r.url()).pathname === '/api/blackbox/this-pc') scans.push(r.url()); });
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'sql');
  await expect(pop.getByRole('heading', { name: 'Collect SQL data' })).toBeVisible();
  await pop.locator('[data-sqlc-copy-refused]').click();
  await expect(pop.getByText('Copied.', { exact: true })).toBeVisible();
  await expect.poll(() => clipboard(page)).toBe(GRANT);

  const again = pop.locator('[data-sqlc-check-again]');
  await expect(again).toHaveText('Check again');
  const before = scans.length;
  await again.click();
  await expect(pop.getByText('Checked just now.', { exact: true })).toBeVisible();
  expect(scans.length).toBeGreaterThan(before);
});

test('BBMX-2bt: Collect SQL data not set up: Turn on asks for the grant script, Copy script copies it, and I ran the script turns it on', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const GRANT = 'CREATE LOGIN [NT SERVICE\\UnravisBlackboxSql] FROM WINDOWS; -- bbmx2 test';
  await thisPcIs(page, () => ({ sqlInstalled: false, sqlRunning: false }));
  const asked: Json[] = [];
  // MOCK: turning SQL collection on installs a Windows service; the test answers it.
  await page.route('**/api/blackbox/this-pc/sql/setup', (route) => {
    const body = route.request().postDataJSON();
    asked.push(body);
    return route.fulfill({ json: body.enable
      ? { ok: true, installed: true, loginSaved: true, started: true }
      : { ok: true, installed: true, loginSaved: false, started: false, grantScript: GRANT } });
  });
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'sql');
  const turnOn = pop.locator('[data-sqlc-turn-on]');
  await expect(turnOn).toHaveText("Turn on with the recorder's Windows login");
  await turnOn.click();
  await expect(pop.getByText('The SQL service is installed. SQL collection is set up and not started yet.', { exact: true })).toBeVisible();
  await expect(pop.locator('textarea.script')).toHaveValue(GRANT);
  expect(asked).toEqual([{ mode: 'windows', enable: false }]);

  await pop.locator('[data-sqlc-copy-grant]').click();
  await expect(pop.getByText('Copied.', { exact: true })).toBeVisible();
  await expect.poll(() => clipboard(page)).toBe(GRANT);

  const ran = pop.locator('[data-sqlc-ran-it]');
  await expect(ran).toHaveText('I ran the script. Turn it on');
  await ran.click();
  await expect(pop.getByText('The SQL service is installed. SQL collection is on. The first samples show in a minute.', { exact: true })).toBeVisible();
  expect(asked).toEqual([{ mode: 'windows', enable: false }, { mode: 'windows', enable: true }]);
  await expect(pop.locator('textarea.script')).toHaveCount(0);
});

test('BBMX-2bu: Reload this page shows when the list or the scan cannot reach Unravis, and it reloads the page', async ({ page, allow }) => {
  allow(/ERR_FAILED/, 'the list and the scan are cut off on purpose, as when Unravis stopped');
  const loads = loadCounter(page);
  let cut: '' | 'list' | 'scan' = '';
  const cutOff = (what: 'list' | 'scan') => (route: Route) => (cut === what && route.request().method() === 'GET' ? route.abort('failed') : route.fallback());
  await page.route(/\/api\/blackbox(\?.*)?$/, cutOff('list'));
  await page.route(/\/api\/blackbox\/this-pc(\?.*)?$/, cutOff('scan'));

  await goHome(page);
  cut = 'list';
  let drawer = await blackboxDrawer(page);
  const reloadList = drawer.locator('[data-panel-reload-list]');
  await expect(reloadList).toHaveText('Reload this page');
  cut = '';
  let before = loads.n;
  await reloadList.click();
  await expect.poll(() => loads.n).toBe(before + 1);
  await expect(reloadList).toHaveCount(0);

  await goHome(page);
  drawer = await blackboxDrawer(page);
  await expect(drawer.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  cut = 'scan';
  await drawer.locator('[data-panel-scan]').click();
  const reloadScan = drawer.locator('[data-panel-reload-scan]');
  await expect(reloadScan).toHaveText('Reload this page');
  cut = '';
  before = loads.n;
  await reloadScan.click();
  await expect.poll(() => loads.n).toBe(before + 1);
  await expect(reloadScan).toHaveCount(0);
});

test('BBMX-2bv: Reload this page shows when a snapshot or Apply settings cannot reach Unravis, and it reloads the page', async ({ page, allow }) => {
  allow(/ERR_FAILED/, 'the snapshot and the apply are cut off on purpose, as when Unravis stopped');
  const loads = loadCounter(page);
  let cut = true;
  const cutOff = (route: Route) => (cut ? route.abort('failed') : route.fallback());
  await page.route('**/api/blackbox/this-pc/snapshot', cutOff);
  await page.route('**/api/blackbox/this-pc/apply', cutOff);

  await goHome(page);
  let more: Locator = await recorderMore(page, 'web-a');
  await more.locator('[data-recorder-tool="snapshot"]').click();
  const reloadAction = more.locator('[data-panel-reload-action]');
  await expect(reloadAction).toHaveText('Reload this page');
  cut = false;
  let before = loads.n;
  await reloadAction.click();
  await expect.poll(() => loads.n).toBe(before + 1);
  await expect(reloadAction).toHaveCount(0);

  cut = true;
  await goHome(page);
  const pop = await openRecorderTool(page, 'web-a', 'apply');
  await pop.locator('[data-panel-apply]').click();
  const reloadApply = pop.locator('[data-panel-reload-apply]');
  await expect(reloadApply).toHaveText('Reload this page');
  cut = false;
  before = loads.n;
  await reloadApply.click();
  await expect.poll(() => loads.n).toBe(before + 1);
  await expect(reloadApply).toHaveCount(0);
  more = await recorderMore(page, 'web-a');
  await expect(more.locator('[data-recorder-tool="apply"]')).toBeVisible();
});

test('BBMX-2bw: a refused Redis check on this PC explains What was checked, and the password box sends the typed password once', async ({ page }) => {
  const asked: Json[] = [];
  // MOCK: the demo has no Redis; the test answers the check as a refused sign-in that asks for the password.
  await page.route('**/api/blackbox/check-connection', (route) => {
    const body = route.request().postDataJSON();
    asked.push(body);
    return route.fulfill({ json: { kind: body.kind, tookMs: 120, ok: false, reasonCode: 'login_refused',
      plain: 'Redis was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired.',
      nextStep: { label: 'Enter the password again', action: 'open-wizard-login' } } });
  });
  await goHome(page);
  const more = await recorderMore(page, 'web-a');
  const redis = more.locator('[data-check="redis"]');
  await redis.locator('[data-check-btn]').click();
  await expect(redis.locator('[data-check-sentence]')).toContainText('Wrong password.');
  expect(asked).toHaveLength(1);

  const what = redis.locator('[data-check-what]');
  await expect(what).toHaveText('What was checked');
  await expect(what).toHaveAttribute('aria-expanded', 'false');
  await what.click();
  await expect(what).toHaveAttribute('aria-expanded', 'true');
  await expect(redis.locator('.help')).toBeVisible();

  await redis.locator('[data-check-step="open-wizard-login"]').click();
  const box = redis.locator('input[name="db-cred-check"]');
  await expect(box).toBeFocused();
  await box.fill('typed-for-one-check');
  const go = redis.locator('[data-check-pw-go]');
  await expect(go).toHaveText('Check with this password');
  await go.click();
  await expect.poll(() => asked.length).toBe(2);
  expect(asked[1]).toMatchObject({ kind: 'redis', password: 'typed-for-one-check' });
  await expect(go).toHaveCount(0);
  expect(await page.content()).not.toContain('typed-for-one-check');
});

test('BBMX-2bx: the Place wizard: Next and Back move between steps, Skip to review uses the recommended settings, and a refused setting offers the step that owns it', async ({ page, allow }) => {
  allow(/status of 422/, 'the settings check refuses once on purpose to show the step that owns the setting');
  // MOCK: a real place would install a service on the machine: the drives, this PC as free, and the settings check are the test's.
  await page.route('**/api/blackbox/this-pc/drives', (r) => r.fulfill({ json: { drives: [
    { letter: 'D', label: 'Data', type: 'fixed', system: false, freeBytes: 300e9, totalBytes: 500e9 }
  ] } }));
  let validations = 0;
  await page.route('**/api/blackbox/validate', (r) => {
    validations++;
    if (validations > 1) return r.fulfill({ json: { ok: true } });
    return r.fulfill({ status: 422, json: { error: 'blackbox.json is not valid: "keepDays" must be from 1 to 365 (test)', reason: 'invalid-config' } });
  });
  const freePc = async (r: Route) => {
    if (r.request().method() !== 'GET') return r.fallback();
    const res = await r.fetch();
    const body = await res.json();
    Object.assign(body.thisPc ?? body, { installed: false, listed: false, running: false });
    await r.fulfill({ response: res, json: body });
  };
  await page.route(/\/api\/blackbox(\?.*)?$/, freePc);
  await page.route('**/api/blackbox/this-pc', freePc);
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await drawer.locator('[data-panel-place]').click();

  const named = page.getByRole('dialog', { name: 'What do you call this Blackbox?' });
  await named.getByLabel('Name', { exact: true }).fill('web-z');
  await named.locator('[data-place-primary]').click();
  const where = page.getByRole('dialog', { name: 'Where should it run?' });
  await expect(where).toBeVisible();
  await where.locator('[data-place-back]').click();
  await expect(named).toBeVisible();
  await expect(named.getByLabel('Name', { exact: true })).toHaveValue('web-z');
  await named.locator('[data-place-primary]').click();
  await expect(where).toBeVisible();
  await where.getByText('On this PC', { exact: true }).click();
  await where.locator('[data-place-primary]').click();

  const record = page.getByRole('dialog', { name: 'What should it record?' });
  await expect(record).toBeVisible();
  const skip = record.locator('[data-place-defaults]');
  await expect(skip).toHaveText('Skip to review with recommended settings');
  await skip.click();
  const review = page.getByRole('dialog', { name: 'Check it, then finish' });
  await expect(review).toBeVisible();
  await expect(review.getByRole('alert')).toContainText('The server did not accept this. Keep for 1 to 365 days. Nothing was saved.');
  const fix = review.locator('[data-place-fix]');
  await expect(fix).toHaveText('Change keep');
  await fix.click();
  await expect(page.getByRole('dialog', { name: 'How long should it keep recordings?' })).toBeVisible();
  expect(validations).toBe(1);
});
