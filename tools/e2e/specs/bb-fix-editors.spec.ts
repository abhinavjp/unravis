import { test, expect, type Page, type Locator } from '../support/fixtures';

// The fix buttons of the Check box: every failed state of SQL Server, Redis and MongoDB opens the real editor on top of the pop-up,
// never the Servers screen or the saved list. Answers of the check are stubbed; the editors are the app's own.
const ANSWERS: Record<string, any> = {
  unreachable: { ok: false, reasonCode: 'cannot_reach', plain: 'Nothing answered at that address and port.', nextStep: { label: 'Check the server and port', action: 'open-wizard-server' } },
  refused: { ok: false, reasonCode: 'login_refused', plain: 'The sign-in was refused.', nextStep: { label: 'Change the saved sign-in', action: 'change-saved' } },
  timeout: { ok: false, reasonCode: 'timeout', plain: 'It timed out.', nextStep: { label: 'Try again', action: 'retry' } }
};
const NAMES = { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' } as const;

async function stub(page: Page, answer: () => string) {
  const asked: any[] = [];
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.sqlInstalled = true;
    await route.fulfill({ response: res, json: j });
  });
  await page.route('**/api/blackbox/check-connection', async (route) => {
    const body = route.request().postDataJSON();
    asked.push(body);
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ kind: body.kind, tookMs: 5, ...ANSWERS[answer()] }) });
  });
  return asked;
}
async function openStatus(page: Page, name: string): Promise<Locator> {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  await page.getByRole('dialog', { name: 'Blackbox' }).getByRole('button', { name: 'Open status: ' + name }).click();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  const pop = page.locator('dialog.pop[open]').getByRole('region', { name: new RegExp('^' + name + '\\b') });
  await expect(pop.getByRole('heading', { name: 'Connections' })).toBeVisible();
  return pop;
}
const row = (pop: Locator, kind: string) => pop.locator('[data-check="' + kind + '"]');

async function fillSource(r: Locator, kind: string, who: string) {
  if (who === 'thisPc') return;
  if (kind === 'redis') await r.locator('input[name="redis-host"]').fill('10.0.0.5');
  else await r.locator('select').selectOption({ index: 1 });
}

for (const who of ['thisPc', 'other'] as const) {
  for (const kind of ['sql', 'redis', 'mongo'] as const) {
    for (const reason of ['unreachable', 'refused', 'timeout'] as const) {
      test(`FIX-1: ${who} ${kind} ${reason} - the fix button opens the editor on top, Esc closes only it and gives focus back`, async ({ page }) => {
        await stub(page, () => reason);
        const pop = await openStatus(page, who === 'thisPc' ? 'web-a' : 'web-b');
        const r = row(pop, kind);
        await fillSource(r, kind, who);
        await r.getByRole('button', { name: new RegExp('^Check connection: ' + NAMES[kind]) }).click();
        const btn = r.locator('[data-check-edit="' + kind + '"]');
        await expect(btn).toBeVisible();
        await btn.click();
        const ed = page.locator('[data-fix-editor="' + kind + '"]').first();
        await expect(ed).toBeVisible();
        const top = await ed.evaluate((el) => {
          const b = el.getBoundingClientRect();
          const hit = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2);
          return { centre: !!hit && (el === hit || el.contains(hit)), inputs: el.querySelectorAll('input,select,textarea').length };
        });
        expect(top.centre, 'the editor is topmost at its centre').toBe(true);
        expect(top.inputs).toBeGreaterThan(0);
        await expect(page.getByRole('heading', { name: 'Saved connections' })).toHaveCount(0);
        if (kind === 'redis' && who === 'other') {
          await expect(r.locator('input[name="redis-host"]')).toBeFocused();
          return;
        }
        await page.keyboard.press('Escape');
        await expect(page.locator('[data-fix-editor="' + kind + '"]:visible')).toHaveCount(0);
        await expect(pop).toBeVisible();
        await expect(btn).toBeFocused();
      });
    }
  }
}

test('FIX-2: saving the SQL Server editor of another server asks that one check again, with the saved connection', async ({ page }) => {
  let saved = false;
  const asked = await stub(page, () => (saved ? 'unreachable' : 'refused'));
  const conn = { id: 'sql-fixed-1', label: 'Fixed SQL', server: 'fixed-sql.example.invalid', host: 'fixed-sql.example.invalid' };
  await page.route('**/api/sql-connections', async (route) => {
    const m = route.request().method();
    if (m === 'POST') { saved = true; return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(conn) }); }
    if (m === 'GET' && saved) return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([conn]) });
    return route.fallback();
  });
  const pop = await openStatus(page, 'web-b');
  const r = row(pop, 'sql');
  await r.locator('select').selectOption({ index: 1 });
  await r.getByRole('button', { name: /^Check connection: SQL Server/ }).click();
  await expect(r.locator('[data-check-sentence]')).toContainText('refused');
  const before = asked.length;
  await r.locator('[data-check-edit="sql"]').click();
  const ed = page.locator('[data-fix-editor="sql"]');
  const inputs = ed.locator('input[type="text"]');
  await inputs.nth(0).fill('Fixed SQL');
  await inputs.nth(1).fill('fixed-sql.example.invalid');
  const user = ed.locator('input[type="text"]').nth(2);
  if (await user.count()) await user.fill('sa');
  const pw = ed.locator('input[type="password"]');
  if (await pw.count()) await pw.first().fill('x');
  await ed.getByRole('button', { name: /^Save/ }).first().click();
  await expect(ed).toHaveCount(0);
  await expect.poll(() => asked.length).toBeGreaterThan(before);
  expect(asked[asked.length - 1]).toEqual({ kind: 'sql', savedId: 'sql-fixed-1' });
  await expect(r.locator('[data-check-sentence]')).toContainText('Nothing answered');
  // focus stays inside the row (its Check button, or the row itself while a refused sign-in keeps that button off for a moment)
  await expect.poll(() => r.evaluate((el) => el.contains(document.activeElement))).toBe(true);
});

test('FIX-3: this PC without the recorder - the fix button shows a plain note, and its Close button closes only the note', async ({ page }) => {
  await stub(page, () => 'unreachable');
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.installed = false;
    else if ('installed' in j) j.installed = false;
    await route.fulfill({ response: res, json: j });
  });
  const pop = await openStatus(page, 'web-a');
  const r = row(pop, 'redis');
  await r.getByRole('button', { name: new RegExp('^Check connection: Redis') }).click();
  const btn = r.locator('[data-check-edit="redis"]');
  await expect(btn).toBeVisible();
  await btn.click();
  const note = page.locator('[data-fix-note]');
  await expect(note).toBeVisible();
  await page.locator('[data-fix-note-close]').click();
  await expect(page.locator('[data-fix-note]')).toHaveCount(0);
  await expect(pop).toBeVisible();
});

test('FIX-4: this PC Redis - the fix button opens the address box, Save the port sends the new port and says it was saved', async ({ page }) => {
  await stub(page, () => 'unreachable');
  const applied: any[] = [];
  await page.route('**/api/blackbox/this-pc/apply', async (route) => {
    applied.push(route.request().postDataJSON());
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, restarted: true }) });
  });
  const pop = await openStatus(page, 'web-a');
  const r = row(pop, 'redis');
  await r.getByRole('button', { name: new RegExp('^Check connection: Redis') }).click();
  const btn = r.locator('[data-check-edit="redis"]');
  await expect(btn).toBeVisible();
  await btn.click();
  const ed = page.locator('[data-fix-editor="redis"]').first();
  await expect(ed).toBeVisible();
  const port = ed.locator('input[name="redis-port"]');
  await expect(port).toBeVisible();
  await port.fill('6390');
  await ed.locator('[data-fix-save-port]').click();
  await expect(ed.locator('[data-fix-port-note]')).toContainText('6390');
  expect(applied.length).toBe(1);
  expect(applied[0]?.redis?.port).toBe(6390);
});

test.afterEach(async ({ page }) => { await page.unrouteAll({ behavior: 'ignoreErrors' }); });
