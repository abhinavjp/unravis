import { expect, type Locator, type Page, type Route } from '@playwright/test';

// Shared by the blackbox-status-*.spec.ts flow specs (BBCK-12). Everything the recorder would say is stubbed on top of the demo
// lane (web-a is This PC, web-b is another server). No spec reaches a real server, and no real password is ever typed: the
// values below are stand-ins that exist only in these tests.
export const TYPED = 'e2e-typed-secret';
export type Kind = 'sql' | 'redis' | 'mongo';
export const WORDS: Record<Kind, string> = { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' };
export const SIZES = [{ name: '1440', width: 1440, height: 900 }, { name: '390', width: 390, height: 844 }] as const;
export const STATUS_CARDS = ['recorder', 'sql', 'redis', 'mongo', 'disk', 'gaps', 'files', 'tz'] as const;
export const STATUS_DATA = ['ok', 'failed', 'many problems'] as const;

/** What the stubbed recorder says now. A save moves it from failed to fine. */
export interface World { failed: boolean; sent: string[]; checkAnswer: Record<string, unknown>;
  /** Facts laid over what the recorder says, for a spec that needs a different start (for example no saved login). */
  patch: Record<string, unknown> }

const FAILED: Record<Kind, Record<string, unknown>> = {
  sql: { sqlState: 'needs-grant', sqlShowGrant: true, sqlGrantScript: '-- stand-in grant script, safe to run twice' },
  redis: { redisState: 'password-refused', redisHasCredential: true, redisShowScript: true, redisAclScript: 'ACL SETUSER stand_in reset on >PASTE_A_PASSWORD' },
  mongo: { mongoState: 'auth-refused', mongoHasCredential: true, mongoShowScript: true, mongoAclScript: 'use admin // stand-in script' }
};
const FINE: Record<Kind, Record<string, unknown>> = {
  sql: {},
  redis: { redisState: 'ok', redisHasCredential: true, redisLastOK: '2026-11-27T09:00:00Z' },
  mongo: { mongoState: 'ok', mongoHasCredential: true, mongoLastOK: '2026-11-27T09:00:00Z' }
};

export async function stubWorld(page: Page, kind: Kind, answer: Record<string, unknown>): Promise<World> {
  const world: World = { failed: true, sent: [], checkAnswer: answer, patch: {} };
  const state = () => (world.failed ? FAILED[kind] : FINE[kind]);
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    // A refresh still in flight when the test ends is cut off by the closing page; that is not a failure of the flow.
    const res = await route.fetch().catch(() => null);
    const j = await res?.json().catch(() => null);
    if (!res || !j) return;
    if (j.thisPc) { j.thisPc.sqlInstalled = true; j.thisPc.sqlRunning = true; Object.assign(j.thisPc, state(), world.patch); }
    if (kind === 'sql' && Array.isArray(j.items)) {
      for (const it of j.items) if (it.thisPc) it.facts = { ...(it.facts ?? {}), sql: world.failed ? { enabled: true, state: 'denied' } : { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } };
    }
    await route.fulfill({ response: res, json: j });
  });
  const ok = (body: unknown = { ok: true }) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
  await page.route('**/api/blackbox/check-connection', async (route) => {
    const body = route.request().postDataJSON();
    world.sent.push('check:' + body.kind);
    await route.fulfill(ok({ kind: body.kind, tookMs: 5, nextStep: { label: '', action: '' }, ...world.checkAnswer }));
  });
  for (const [path, tag] of [['this-pc/apply', 'apply'], ['this-pc/redis/credential', 'redisCredential'], ['this-pc/redis/credential/clear', 'redisClear'], ['this-pc/mongo/credential', 'mongoCredential'], ['this-pc/mongo/credential/clear', 'mongoClear'], ['this-pc/sql/setup', 'sqlSetup']] as const) {
    await page.route('**/api/blackbox/' + path, async (route) => {
      world.sent.push(tag);
      if (world.checkAnswer.ok === true) world.failed = false;
      await route.fulfill(ok({ ok: true, restarted: false, installed: true, loginSaved: true, started: true }));
    });
  }
  for (const [path, tag, field] of [['this-pc/redis/check', 'redisCheck', 'redis'], ['this-pc/mongo/check', 'mongoCheck', 'mongo']] as const) {
    await page.route('**/api/blackbox/' + path, async (route) => {
      world.sent.push(tag);
      const pc = await thisPcOf(route);
      await route.fulfill(ok({ ...pc, sqlInstalled: true, ...(field === 'redis' ? FINE.redis : FINE.mongo) }));
    });
  }
  await page.route('**/api/sql-connections', async (route) => {
    if (route.request().method() === 'POST') { world.sent.push('saveSql'); return route.fulfill(ok({ id: 'e2e-sql-1', label: 'db1', server: 'db1', host: 'db1', port: 1433, auth: 'sql', username: 'reader', database: '', encrypt: 'optional', trustServerCertificate: true, hasPassword: true, savedAt: '2026-11-27T09:00:00Z' })); }
    return route.fulfill(ok([{ id: 'e2e-sql-0', label: 'Saved db', server: 'saved-db', host: 'saved-db', port: 1433, auth: 'sql', username: 'saved_ro', database: '', encrypt: 'optional', trustServerCertificate: false, hasPassword: true, savedAt: '2026-11-27T09:00:00Z' }]));
  });
  await page.route('**/api/connections/test', (route) => route.fulfill(ok({ ok: true, version: '7.0', databases: [] })));
  await page.route('**/api/sql-connections/test', async (route) => { world.sent.push('testSql'); await route.fulfill(ok({ ok: true, version: '16', edition: 'Standard', databases: [] })); });
  await page.route('**/api/redis-connections', async (route) => {
    await route.fulfill(ok([{ id: 'e2e-redis-0', label: 'Saved Redis', host: '127.0.0.1', port: 6380, username: 'saved_ro', hasPassword: true, savedAt: '2026-11-27T09:00:00Z' }]));
  });
  return world;
}

/** What the recorder says about this PC right now, fetched with the page's own headers so the app's sign-in header is kept. */
export async function thisPcOf(route: Route): Promise<Record<string, unknown>> {
  return (await route.fetch({ url: new URL('/api/blackbox/this-pc', route.request().url()).href, method: 'GET', postData: undefined })).json();
}

/** Fill in all eight area facts for the sweep. A remote recorder reports SQL, but has no Redis/Mongo status in the API response. */
/** `noFree`: the recorder's status arrives without its free-space reading, as just after it starts (strike D-2026-12-05-1). */
export async function stubCardStates(page: Page, name: string, data: typeof STATUS_DATA[number], options: { noFree?: boolean } = {}): Promise<World> {
  const world = await stubWorld(page, 'sql', { ok: false, reasonCode: 'permission_missing', plain: 'Still needs read access.' });
  const many = data === 'many problems';
  world.failed = data !== 'ok';
  world.patch = { ...FINE.redis, ...FINE.mongo, ...(many ? { redisState: 'down', mongoState: 'denied' } : {}) };
  await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
    const response = await route.fetch().catch(() => null);
    if (!response) return;
    const list = await response.json().catch(() => null);
    if (!list) return;
    if (list.thisPc) Object.assign(list.thisPc, { sqlInstalled: true, sqlRunning: true, ...(world.failed ? FAILED.sql : FINE.sql), ...world.patch });
    for (const item of list.items ?? []) {
      if (item.name !== name) continue;
      item.state = { ...item.state, state: many ? 'disk-low' : 'running', tone: many ? 'bad' : 'good' };
      item.facts = {
        ...item.facts, freePercent: many ? 8 : 50, gaps: many ? 3 : 0, unread: many ? 1 : 0,
        sql: { enabled: true, state: world.failed ? 'denied' : 'on', lastOK: '2026-11-27T09:00:00Z' }
      };
      if (options.noFree) delete item.facts.freePercent;
    }
    await route.fulfill({ response, json: list });
  });
  return world;
}

export async function blackboxDrawer(page: Page): Promise<Locator> {
  // On a narrow header the Blackbox button lives in the More menu.
  const drawer = page.locator('.blackbox-drawer');
  const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
  const more = page.getByRole('button', { name: 'More', exact: true });
  if (!(await drawer.isVisible())) {
    await expect.poll(async () => (await direct.isVisible()) || (await more.isVisible())).toBe(true);
    if (await direct.isVisible()) {
      if (await direct.getAttribute('aria-expanded') !== 'true') await direct.click();
    } else {
      await more.click();
      await page.getByRole('menuitem', { name: 'Blackbox' }).click();
    }
  }
  await expect(drawer).toBeVisible();
  return drawer;
}

export async function recorderMore(page: Page, name: string): Promise<Locator> {
  const drawer = await blackboxDrawer(page);
  const host = drawer.getByRole('listitem').filter({
    has: page.getByRole('button', { name: 'Open status: ' + name, exact: true })
  });
  const disclosure = host.locator('details.bb-more');
  await expect(disclosure).toBeVisible();
  if ((await disclosure.getAttribute('open')) === null) await disclosure.locator(':scope > summary').click();
  return disclosure;
}

/** The Open charts button of a recorder's row (no expander): charts are one click from the list. */
export async function openChartsFromRow(page: Page, name: string): Promise<void> {
  const drawer = await blackboxDrawer(page);
  const host = drawer.getByRole('listitem').filter({
    has: page.getByRole('button', { name: 'Open status: ' + name, exact: true })
  });
  await host.locator('[data-act="open-charts"][data-where="row"]').click();
}

export async function openStatus(page: Page, name: string): Promise<Locator> {
  const drawer = await blackboxDrawer(page);
  await drawer.getByRole('button', { name: 'Open status: ' + name, exact: true }).click();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  const pop = statusDialog(page);
  await expect(pop.locator('[data-area-headline]')).toBeVisible();
  return pop;
}

export const statusClose = (page: Page) => statusDialog(page).locator('.pop-head [data-act="close"]');

export const card = (pop: Locator, kind: string) => pop.locator('[data-card="' + kind + '"]');
export const statusDialog = (page: Page) => page.locator('dialog.bb-status-pop[open]');
export const wholeDialog = (page: Page, kind: Kind) => statusDialog(page).filter({
  has: page.locator(`[data-whole-form="${kind}"], [data-next-kind="${kind}"]`)
});
export const toOverview = (pop: Locator) => pop.getByRole('button', { name: 'Back', exact: true }).click();
export async function openArea(pop: Locator, id: string): Promise<Locator> {
  await card(pop, id).getByRole('button').click();
  await expect(pop.locator('#dt')).toBeVisible();
  return pop;
}

/** No dead end: the pop-up that is open always has a control that leaves it (a button, not only Esc). */
export async function expectNoDeadEnd(dialog: Locator): Promise<void> {
  await expect(dialog.getByRole('button', { name: /^(Back|Done|Close)$/ }).first()).toBeVisible();
}

export async function openRecorderTool(page: Page, name: string, tool: string): Promise<Locator> {
  const more = await recorderMore(page, name);
  await more.locator('[data-recorder-tool="' + tool + '"]').click();
  const pop = page.locator('dialog.pop[open]').last();
  await expect(pop).toBeVisible();
  return pop;
}

/**
 * "Check this PC" answered as a healthy PC, for a spec that only needs the screen to open (a click matrix). The check ids are the recorder's own
 * (internal/server/blackbox_doctor*.go); the doctor's own flows are in bb-doctor.spec.ts, which answers them one by one.
 */
export async function stubDoctorHealthy(page: Page): Promise<void> {
  const ids = ['elevation', 'host-service', 'recording', 'settings', 'sql-service', 'sql-reader', 'sql-port', 'sql-install-record', 'mongo', 'redis', 'program-folder-rights', 'leftovers'];
  await page.route('**/api/blackbox/this-pc/doctor**', async (route) => {
    const path = new URL(route.request().url()).pathname.replace(/^.*\/doctor/, '') || '/';
    const body = path === '/fixes' ? { fixes: [] }
      : { supported: true, version: '0.9.1', at: new Date().toISOString(), verdict: 'ok', checks: ids.map((id) => ({ id, state: 'ok', reason: '', say: 'Fine.', fix: [] })) };
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
  });
}
