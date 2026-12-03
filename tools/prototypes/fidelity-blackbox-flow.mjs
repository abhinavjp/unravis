// Drive module for tools/prototypes/fidelity.mjs --drive: puts the approved Blackbox flow prototype (web/prototype/blackbox-flow-real.html)
// and the built app (demo exe) into the same named states, one pair at a time.
// Run: node tools/prototypes/fidelity.mjs --proto <blackbox-flow-real.html> --built "<demo url with #t=token>" --drive tools/prototypes/fidelity-blackbox-flow.mjs --out <dir>
// Each state is a pair: `proto` sets the prototype's own choices (sessionStorage 'pcx') and reloads; `built` answers GET /api/blackbox with the same
// made-up database situation (the demo has no failing database) and clicks to the same screen. Nothing is installed or saved; the demo is a demo.
// The prototype's answers are pretend, and so are the built side's stubs of POST /api/blackbox/check-connection. They carry the same sentences.
// BACKLOG: BBCHK-3, BBFLOW-0..18, BBWHY-1 (docs/ui/blackbox-flows.md, "Playwright coverage").

const WEB_A = 'web-a'; // this PC in the demo (the prototype's "web")
const WEB_B = 'web-b'; // another server in the demo (the prototype's "uk01")

const PCX = { scen: 'follow', start: 'fresh', theme: 'light', dbs: 'set', pick: '' };

/** name -> { proto: pcx choices, built: async (page) => void, after?: async (page, side) => void } */
const S = {};
const def = (name, spec) => { S[name] = spec; };

// ---- prototype side ------------------------------------------------------------------------------
async function protoGo(page, url, cfg) {
  await page.goto(url);
  await page.evaluate((c) => sessionStorage.setItem('pcx', JSON.stringify(c)), { ...PCX, ...cfg });
  await page.reload();
  await page.waitForFunction(() => !document.documentElement.classList.contains('pcx-driving'), null, { timeout: 20000 });
  await page.waitForTimeout(900);
}
const protoBarOff = (page) => page.evaluate(() => document.querySelectorAll('.pcx-bar').forEach((e) => e.remove()));

// ---- built side ----------------------------------------------------------------------------------
/** Changes GET /api/blackbox and GET /api/blackbox/this-pc. `mut(json)` gets the list answer (with .thisPc and .items) or the this-PC answer. */
async function mockList(page, mut) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    mut(j);
    await route.fulfill({ response: res, json: j });
  });
}
const pcOf = (j) => j.thisPc ?? ('installed' in j ? j : null);
const itemOf = (j, name) => (j.items ?? []).find((i) => i.name === name);
const sqlFact = (state, extra = {}) => ({ enabled: true, state, failures: 0, ...extra });

/** The prototype's "Databases are" choice (fake.ts), written onto the demo's two Blackboxes. */
function dbsMut(dbs) {
  return (j) => {
    const pc = pcOf(j);
    const a = itemOf(j, WEB_A); const b = itemOf(j, WEB_B);
    const setSql = (v) => { if (a) a.facts = { ...a.facts, sql: v }; if (b) b.facts = { ...b.facts, sql: v }; };
    if (pc) {
      pc.settings = { ...(pc.settings ?? {}) };
      Object.assign(pc, { sqlInstalled: false, sqlRunning: false, sqlState: 'not-installed', redisState: 'not-installed', mongoState: 'not-installed' });
      delete pc.settings.redis; delete pc.settings.mongo; delete pc.settings.sql;
      if (dbs !== 'none') { pc.settings.redis = { profile: 'standard', port: 6379 }; pc.settings.mongo = { port: 27017 }; pc.sqlInstalled = true; pc.sqlRunning = true; pc.settings.sql = { profile: 'standard' }; }
      if (dbs === 'some') { delete pc.settings.redis; delete pc.settings.mongo; pc.sqlState = 'ok'; }
      if (dbs === 'set') Object.assign(pc, { sqlState: 'ok', redisState: 'ok', redisLastOK: '2026-10-20T08:59:50Z', mongoState: 'ok', mongoLastOK: '2026-10-20T08:59:50Z' });
      if (dbs === 'failed') Object.assign(pc, { sqlState: 'needs-grant', sqlShowGrant: true, redisState: 'password-refused', mongoState: 'auth-refused' });
      if (dbs === 'off') { pc.sqlState = 'waiting'; pc.settings.collectors = { 'redis.info': { on: false } }; pc.mongoState = 'not-installed'; delete pc.settings.mongo; }
    }
    if (dbs === 'none') setSql(undefined);
    else if (dbs === 'some' || dbs === 'set') setSql(sqlFact('on', { lastOK: '2026-10-20T08:59:50Z' }));
    else if (dbs === 'failed') setSql(sqlFact('denied', { failures: 3 }));
    else if (dbs === 'off') setSql(sqlFact('auto-off', { enabled: false, failures: 5 }));
  };
}

const ANSWERS = {
  ok: (w) => ({ ok: true, reasonCode: 'ok', plain: `Works. ${w} answered and accepted the sign-in.`, nextStep: { label: 'Check again', action: 'retry' } }),
  login_refused: (w, k) => ({ ok: false, reasonCode: 'login_refused', plain: `${w} was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired.`, nextStep: k === 'redis' ? { label: 'Enter the password again', action: 'open-wizard-login' } : { label: 'Change the saved sign-in', action: 'change-saved' } }),
  cannot_reach: () => ({ ok: false, reasonCode: 'cannot_reach', plain: 'Nothing answered at that address and port. The server may be switched off, the port may be wrong, or a firewall is in the way. If this server is only reachable over the company network, connect the VPN first.', nextStep: { label: 'Check the server and port', action: 'open-wizard-server' } }),
  permission_missing: () => ({ ok: false, reasonCode: 'permission_missing', plain: 'The sign-in works, but this login is missing a right the Blackbox needs to read. A server admin has to grant it.', nextStep: { label: 'Copy the fix for the server admin', action: 'copy-fix-script' } })
};
const KIND_WORD = { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' };
const SCEN = { ok: () => 'ok', wrongpw: () => 'login_refused', closed: () => 'cannot_reach', noaccess: () => 'permission_missing' };
async function stubChecks(page, scen) {
  await page.route('**/api/blackbox/check-connection', async (route) => {
    const body = route.request().postDataJSON();
    const code = (SCEN[scen] ?? SCEN.ok)();
    const a = ANSWERS[code](KIND_WORD[body.kind], body.kind);
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ kind: body.kind, tookMs: 400, ...a }) });
  });
}

async function builtGo(page, url) {
  await page.goto('about:blank'); // a hash-only change would keep the page (and its check results) alive
  await page.goto(url);
  await page.getByRole('button', { name: 'Blackbox', exact: true }).waitFor({ timeout: 20000 });
  await page.waitForTimeout(500);
}
async function openDrawer(page) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await dialog.getByRole('button', { name: /^Open status: / }).first().waitFor();
  return dialog;
}
async function skipTour(page) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1200 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
}
async function openStatus(page, name) {
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Open status: ' + name }).click();
  const region = dialog.getByRole('region', { name });
  await region.waitFor();
  await skipTour(page);
  return region;
}
const popOf = (page) => page.locator('dialog.pop[open]');
/** The Place wizard, from the drawer, to the step whose first heading is `title`. `where` is "On this PC" or "On another server". */
async function wizardTo(page, where, name, title) {
  await page.route('**/api/blackbox/this-pc/drives', (r) => r.fulfill({ json: { drives: [{ letter: 'D', label: 'Data', type: 'fixed', system: false, freeBytes: 300e9, totalBytes: 500e9 }] } }));
  // the PC path adds the SQL and Redis steps only when the scan lists those services
  await page.route('**/api/blackbox/this-pc/targets', (r) => r.fulfill({ json: { appPools: [], services: [{ name: 'MSSQLSERVER', state: 'running' }, { name: 'Redis', state: 'running' }], detected: true, appPoolsState: 'ok', servicesState: 'ok' } }));
  await page.route('**/api/blackbox/validate', (r) => r.fulfill({ json: { ok: true } }));
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await popOf(page).getByLabel('Name', { exact: true }).fill(name);
  const next = popOf(page).getByRole('button', { name: 'Next', exact: true });
  await next.click();
  await page.getByText(where, { exact: true }).click();
  for (let i = 0; i < 9; i++) {
    const t = ((await popOf(page).locator('h2').first().innerText()) || '').trim();
    if (t === title) return;
    if (!(await next.isEnabled())) return;
    await next.click();
    await page.waitForTimeout(250);
  }
}
const freePc = (extra = {}) => (j) => {
  const pc = pcOf(j);
  if (pc) Object.assign(pc, { installed: false, listed: false, running: false, ...extra });
};

// ---- the states ----------------------------------------------------------------------------------
// Place wizard: SQL Server step and Redis step, on this PC and on another server (BBFLOW-8/12/13/17, BBCHK-3)
def('wizard-sql-pc', { proto: { show: 'create-pc' }, built: async (p, url) => { await mockList(p, freePc({ sqlInstalled: true })); await builtGo(p, url); await wizardTo(p, 'On this PC', 'web-pc', 'SQL Server figures'); } });
def('wizard-sql-remote', { proto: { show: 'create-remote' }, built: async (p, url) => { await builtGo(p, url); await wizardTo(p, 'On another server', 'uk-test', 'SQL Server figures'); } });
def('wizard-redis-pc', { proto: { show: 'create-pc-redis' }, built: async (p, url) => { await mockList(p, freePc({ sqlInstalled: true })); await builtGo(p, url); await wizardTo(p, 'On this PC', 'web-pc', 'Redis'); } });
def('wizard-redis-remote', { proto: { show: 'setup-redis' }, built: async (p, url) => { await builtGo(p, url); await wizardTo(p, 'On another server', 'uk-test', 'Redis'); } });

// Status pop-up: three database cards, on this PC and on another server, in each database situation
for (const dbs of ['set', 'none', 'failed', 'off', 'some']) {
  def(`status-pc-${dbs}`, { proto: { show: 'status-web', dbs }, built: async (p, url) => { await mockList(p, dbsMut(dbs)); await builtGo(p, url); await openStatus(p, WEB_A); } });
  def(`status-other-${dbs}`, { proto: { show: 'status-uk01', dbs }, built: async (p, url) => { await mockList(p, dbsMut(dbs)); await builtGo(p, url); await openStatus(p, WEB_B); } });
}

// Check connection / Check again
const builtCheck = (kind, scen, region, p) => region.locator(`[data-check="${kind}"]`).getByRole('button', { name: /^Check (connection|again)/ }).click();
for (const scen of ['ok', 'wrongpw', 'closed', 'noaccess']) {
  def(`check-pc-sql-${scen}`, {
    proto: { show: 'status-web', scen },
    protoAfter: async (p) => { await p.locator('.pcx-src[data-key="web.sql"]').getByRole('button', { name: /^Check (connection|again)/ }).click(); await p.waitForTimeout(1500); },
    built: async (p, url) => { await mockList(p, dbsMut('set')); await stubChecks(p, scen); await builtGo(p, url); const r = await openStatus(p, WEB_A); await builtCheck('sql', scen, r, p); await p.waitForTimeout(1500); }
  });
}
def('check-other-redis-wrongpw', {
  proto: { show: 'status-uk01', scen: 'wrongpw' },
  protoAfter: async (p) => { await p.locator('.pcx-src[data-key="uk01.redis"]').getByRole('button', { name: /^Check (connection|again)/ }).click(); await p.waitForTimeout(1500); },
  built: async (p, url) => { await mockList(p, dbsMut('set')); await stubChecks(p, 'wrongpw'); await builtGo(p, url); const r = await openStatus(p, WEB_B); await builtCheck('redis', 'wrongpw', r, p); await p.waitForTimeout(1500); }
});
def('check-earlier-failed', { proto: { show: 'status-web', dbs: 'failed', start: 'earlier' }, built: async (p, url) => { await mockList(p, dbsMut('failed')); await builtGo(p, url); await openStatus(p, WEB_A); } });
def('check-what-was-checked', {
  proto: { show: 'status-web', scen: 'closed' },
  protoAfter: async (p) => { const r = p.locator('.pcx-src[data-key="web.redis"]'); await r.getByRole('button', { name: /^Check (connection|again)/ }).click(); await p.waitForTimeout(1500); await r.getByRole('button', { name: 'What was checked' }).click(); },
  built: async (p, url) => { await mockList(p, dbsMut('set')); await stubChecks(p, 'closed'); await builtGo(p, url); const r = await openStatus(p, WEB_A); await builtCheck('redis', 'closed', r, p); await p.waitForTimeout(1500); await r.locator('[data-check="redis"]').getByRole('button', { name: 'What was checked' }).click(); }
});
def('check-all', {
  proto: { show: 'status-web', scen: 'ok' },
  protoAfter: async (p) => { await p.getByRole('button', { name: 'Check all set up' }).click(); await p.waitForTimeout(2500); },
  built: async (p, url) => { await mockList(p, dbsMut('set')); await stubChecks(p, 'ok'); await builtGo(p, url); const r = await openStatus(p, WEB_A); await r.getByRole('button', { name: /^Check all/ }).click(); await p.waitForTimeout(2500); }
});

// Another server: How to set it up, then Copy the fix
def('other-how-to-setup', {
  proto: { show: 'status-uk01', dbs: 'none' },
  protoAfter: async (p) => { await p.getByRole('button', { name: 'How to set it up' }).first().click(); },
  built: async (p, url) => { await mockList(p, dbsMut('none')); await builtGo(p, url); const r = await openStatus(p, WEB_B); await r.locator('[data-card="sql"]').getByRole('button', { name: 'How to set it up' }).click(); }
});
def('other-copy-fix', {
  proto: { show: 'status-uk01', dbs: 'failed', scen: 'noaccess' },
  protoAfter: async (p) => { const r = p.locator('.pcx-src[data-key="uk01.sql"]'); await r.getByRole('button', { name: /^Check (connection|again)/ }).click(); await p.waitForTimeout(1500); const c = r.getByRole('button', { name: 'Copy the fix for the server admin' }); if (await c.count()) await c.click(); },
  built: async (p, url) => {
    await p.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await mockList(p, dbsMut('failed')); await builtGo(p, url); const r = await openStatus(p, WEB_B);
    const sql = r.locator('[data-card="sql"]'); await sql.getByRole('button', { name: 'How to set it up' }).click();
    await sql.getByRole('button', { name: /Copy the fix/ }).first().click(); await p.waitForTimeout(400);
  }
});

// Change (BBFLOW-13)
for (const kind of ['sql', 'redis', 'mongo']) {
  def(`change-${kind}`, {
    proto: { show: 'status-web' },
    protoAfter: async (p) => { await p.locator(`.pcx-src[data-key="web.${kind}"]`).getByRole('button', { name: 'Change', exact: true }).click(); await p.waitForTimeout(400); },
    built: async (p, url) => { await mockList(p, dbsMut('set')); await builtGo(p, url); const r = await openStatus(p, WEB_A); await r.locator(`[data-card-change="${kind}"], [data-card-action="${kind}"]`).first().click(); await p.waitForTimeout(500); }
  });
}
// Connect pop-ups (BBFLOW-8/13: Redis and MongoDB cards of a Blackbox on this PC that has none set up)
for (const kind of ['redis', 'mongo']) {
  def(`connect-${kind}`, {
    proto: { show: 'status-web', dbs: 'none' },
    protoAfter: async (p) => { await p.locator(`.pcx-src[data-key="web.${kind}"]`).getByRole('button', { name: /^Set it up$/ }).click(); await p.waitForTimeout(400); },
    built: async (p, url) => { await mockList(p, dbsMut('failed')); await builtGo(p, url); const r = await openStatus(p, WEB_A); await r.locator(`[data-card-action="${kind}"]`).click(); await p.waitForTimeout(500); }
  });
}

// Name rule (BBFLOW-1): the same message in the wizard, the Add form and the case card
const BAD = 'bad name';
def('name-rule-wizard', {
  proto: { show: 'status-web' },
  protoAfter: async (p) => { await p.evaluate(() => [...document.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Place a Blackbox')?.click()); await p.locator('dialog[open] input[type="text"]').first().fill(BAD); await p.waitForTimeout(300); },
  built: async (p, url) => { await builtGo(p, url); const d = await openDrawer(p); await d.getByRole('button', { name: 'Place a Blackbox' }).click(); await popOf(p).getByLabel('Name', { exact: true }).fill(BAD); await p.waitForTimeout(300); }
});
def('name-rule-add', {
  proto: { show: 'add-existing' },
  protoAfter: async (p) => { await p.locator('input[aria-describedby="bb-add-name-help"]').fill(BAD); await p.waitForTimeout(300); },
  built: async (p, url) => { await builtGo(p, url); const d = await openDrawer(p); await d.getByRole('button', { name: 'Add one by folder, share or address' }).click(); await d.getByLabel(/^Name/).fill(BAD); await p.waitForTimeout(300); }
});

// FID_STATES=a,b runs only those states (a quick re-run while fixing one screen).
export const states = process.env.FID_STATES ? process.env.FID_STATES.split(',').filter((n) => S[n]) : Object.keys(S);

export default async function drive(page, side, name, url) {
  const st = S[name];
  if (!st) throw new Error(`unknown state ${name}`);
  if (side === 'proto') {
    await protoGo(page, url, st.proto);
    if (st.protoAfter) await st.protoAfter(page);
    await protoBarOff(page);
  } else {
    await st.built(page, url);
  }
  await page.waitForTimeout(400);
}
