// UI packet B: the "Connect Redis to the recorder" and "Connect Mongo to the recorder" popups, opened from the Blackbox status cards.
// Every scenario runs at 1440x900 and 390x844, takes a full-page screenshot in the dark and the light theme per width into
// report/ui-shots/<id>-<width>-<theme>.png, and checks: no sideways scroll, focus visible and reachable by Tab, the password never in the page.
//
// The demo has no real Redis or Mongo. What is answered by the test (page.route) is named at the top of each test:
//   MOCK: GET /api/blackbox and GET /api/blackbox/this-pc  the real answer with the Redis/Mongo part of "this PC" replaced (the demo has no Redis card)
//   MOCK: POST /api/blackbox/this-pc/{redis,mongo}/check   the real answer shape (ThisPc) with the state the scenario needs
//   MOCK: POST /api/blackbox/this-pc/{redis,mongo}/credential[/clear]   {ok}, or the real refusal shape {error, reason, what, next}
// The real reasons and sentences come from internal/blackbox/{redis,mongo}password_words.go and internal/server/blackbox_{redis,mongo}access.go.
import { test, expect, type Page, type Locator } from '../support/fixtures';
import type { ApiFn } from '../support/api';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

const SHOTS = join(__dirname, '..', 'report', 'ui-shots');
mkdirSync(SHOTS, { recursive: true });
const VPS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
const SECRET = 'S3cret-Pw-Zq9!';
const MONGO_USER = 'monitor-user-77';
const LAST_OK = '2026-10-20T08:59:00Z';
const PLACEHOLDER = 'PASTE_A_PASSWORD';
const REDIS_SCRIPT = `ACL SETUSER unravis-bb on >${PLACEHOLDER} +ping +info\nACL SAVE\nTo take the user away again:\nACL DELUSER unravis-bb\n`;
const MONGO_SCRIPT = `db.getSiblingDB("admin").createUser({ user: "unravis-bb", pwd: passwordPrompt(), roles: [{ role: "clusterMonitor", db: "admin" }] })\nTo take the user away again:\ndb.getSiblingDB("admin").dropUser("unravis-bb")\n`;
const LONG_TOKEN = 'very-long-host-name-with-no-spaces-' + 'abcdefghij'.repeat(12);

type Kind = 'redis' | 'mongo';
interface Reply { status: number; json: unknown }
const ok = (json: unknown = { ok: true }): Reply => ({ status: 200, json });
/** The refusal shape of bbFailure (internal/server/blackbox.go): error, reason, what, next. */
const refuse = (reason: string, what: string, next: string, status = 422): Reply => ({ status, json: { error: what, reason, what, next } });

const REDIS_NEXT = 'Check the Redis details, then try again.';
const MONGO_NEXT = 'Check the Mongo details, then try again.';
const R = {
  refused: refuse('redis-password-refused', 'Redis did not accept that password. Nothing was saved.', REDIS_NEXT),
  unreachable: refuse('redis-unreachable', 'Redis did not answer on this PC. Check the port in the Blackbox settings and that Redis is running. Nothing was saved.', REDIS_NEXT),
  cannotRead: refuse('redis-user-cannot-read', 'That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.', REDIS_NEXT)
};
const M = {
  refused: refuse('mongo-auth-refused', 'Mongo did not accept that user name and password. Nothing was saved.', MONGO_NEXT),
  unreachable: refuse('mongo-unreachable', 'Mongo did not answer on this PC. Check the address and that Mongo is running. Nothing was saved.', MONGO_NEXT),
  cannotRead: refuse('mongo-cannot-read', 'That Mongo user may not run the commands the recorder needs (serverStatus). Nothing was saved.', MONGO_NEXT)
};

/* ------------------------------------------------------------------ the state of this PC as the recorder reports it */
const REDIS_STATE = {
  recording: { redisState: 'ok', redisHasCredential: true, redisAclPossible: true, redisVersion: 7, redisShowScript: false, redisLastOK: LAST_OK },
  needsAccess: { redisState: 'password-needed', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: true, redisAclScript: REDIS_SCRIPT },
  needsAccessNoScript: { redisState: 'password-needed', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: false },
  denied: { redisState: 'denied', redisHasCredential: true, redisAclPossible: true, redisVersion: 7, redisShowScript: true, redisAclScript: REDIS_SCRIPT },
  down: { redisState: 'down', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: false }
};
const MONGO_STATE = {
  recording: { mongoState: 'ok', mongoHasCredential: true, mongoVersion: 7, mongoShowScript: false, mongoWide: false, mongoLastOK: LAST_OK },
  needsAccess: { mongoState: 'credential-needed', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: true, mongoAclScript: MONGO_SCRIPT, mongoWide: false },
  needsAccessNoScript: { mongoState: 'credential-needed', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: false, mongoWide: false },
  denied: { mongoState: 'denied', mongoHasCredential: true, mongoVersion: 7, mongoShowScript: false, mongoWide: false },
  down: { mongoState: 'down', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: false, mongoWide: false }
};

/* ------------------------------------------------------------------ the mock */
class Mock {
  base: any;
  pc: Record<string, unknown> = {};
  cred: Partial<Record<Kind, Reply>> = {};
  clear: Partial<Record<Kind, Reply>> = {};
  /** Answers to Check, in order; the last one repeats. A Reply is sent as it is, a patch is merged onto this PC. */
  checks: Partial<Record<Kind, Array<Record<string, unknown> | Reply>>> = {};
  sent: Array<{ kind: Kind; path: string; body: any }> = [];
  checkCalls: Record<Kind, number> = { redis: 0, mongo: 0 };
  longName = '';
  hold: Promise<void> | null = null;

  merged(): any {
    const settings = { ...(this.base.settings ?? {}) };
    settings.redis = settings.redis ?? { port: 6379, profile: 'standard', slowlog: true, latency: true, clients: true };
    settings.mongo = settings.mongo ?? { port: 27017, ops: true, slow: true };
    return { ...this.base, settings, ...this.pc };
  }

  static async install(page: Page, api: ApiFn): Promise<Mock> {
    const m = new Mock();
    m.base = (await api('GET', '/api/blackbox/this-pc')).json;
    await page.route('**/api/blackbox', async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      const res = await route.fetch();
      const json = await res.json();
      json.thisPc = m.merged();
      if (m.longName) json.items = (json.items ?? []).map((i: any) => (i.name === NAME ? { ...i, name: m.longName } : i));
      await route.fulfill({ response: res, json });
    });
    await page.route('**/api/blackbox/this-pc', async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      await route.fulfill({ json: m.merged() });
    });
    for (const kind of ['redis', 'mongo'] as Kind[]) {
      await page.route(`**/api/blackbox/this-pc/${kind}/check`, async (route) => {
        if (m.hold) await m.hold;
        const list = m.checks[kind] ?? [];
        const next = list[Math.min(m.checkCalls[kind], list.length - 1)];
        m.checkCalls[kind]++;
        if (next && 'status' in next && 'json' in next) return route.fulfill({ status: (next as Reply).status, json: (next as Reply).json });
        if (next) m.pc = { ...m.pc, ...next };
        await route.fulfill({ json: m.merged() });
      });
      await page.route(`**/api/blackbox/this-pc/${kind}/credential`, async (route) => {
        m.sent.push({ kind, path: 'credential', body: route.request().postDataJSON() });
        if (m.hold) await m.hold;
        const r = m.cred[kind] ?? ok(kind === 'mongo' ? { ok: true, databases: 3 } : { ok: true });
        await route.fulfill({ status: r.status, json: r.json });
      });
      await page.route(`**/api/blackbox/this-pc/${kind}/credential/clear`, async (route) => {
        m.sent.push({ kind, path: 'clear', body: route.request().postDataJSON() });
        const r = m.clear[kind] ?? ok();
        await route.fulfill({ status: r.status, json: r.json });
      });
    }
    return m;
  }

  /** A fresh start for the next width: a new state, nothing sent yet, the page loaded again. The demo's own sentences are dropped for a patched part. */
  async reset(page: Page, vp: { width: number; height: number }, pc: Record<string, unknown>): Promise<void> {
    const say: Record<string, unknown> = {};
    if ('redisState' in pc) say.redisSay = '';
    if ('mongoState' in pc) say.mongoSay = '';
    this.pc = { ...say, ...pc };
    this.cred = {}; this.clear = {}; this.checks = {}; this.sent = []; this.checkCalls = { redis: 0, mongo: 0 }; this.hold = null;
    await page.setViewportSize(vp);
    await page.reload();
    await expect(page.getByRole('button', { name: /^(Blackbox|More)$/ }).first()).toBeVisible();
  }
}

/* ------------------------------------------------------------------ page helpers */
const NAME = 'web-a';

async function openStatus(page: Page, name = NAME): Promise<Locator> {
  const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
  if (await direct.isVisible()) await direct.click();
  else {
    await page.getByRole('button', { name: 'More', exact: true }).click();
    await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
  }
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await dialog.getByRole('button', { name: 'Open status: ' + name }).click();
  const region = dialog.getByRole('region', { name });
  await expect(region).toBeVisible();
  // The one-step Connect tour starts by itself on the first visit when a part needs access. These flows test the pop-ups, so it is skipped here (the tour has its own spec).
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  await expect(tour).toHaveCount(0);
  return region;
}

const TITLE: Record<Kind, { flow: string; manage: string }> = {
  redis: { flow: 'Connect Redis to the recorder', manage: 'Redis and the recorder' },
  mongo: { flow: 'Connect MongoDB to the recorder', manage: 'MongoDB and the recorder' }
};
const cardOf = (region: Locator, kind: Kind) => region.locator(`[data-card="${kind}"]`);
const popupOf = (page: Page, kind: Kind, mode: 'flow' | 'manage') => page.getByRole('dialog', { name: TITLE[kind][mode], exact: true });

/** Opens the status of this PC and presses the card's button. Returns the card button (focus must come back to it) and the popup. */
async function openPopup(page: Page, kind: Kind, mode: 'flow' | 'manage', name = NAME) {
  const region = await openStatus(page, name);
  const card = cardOf(region, kind);
  await expect(card).toBeVisible();
  const opener = card.locator(`[data-card-action="${kind}"]`);
  await opener.click();
  const popup = popupOf(page, kind, mode);
  await expect(popup).toBeVisible();
  return { region, card, opener, popup };
}

const result = (popup: Locator) => popup.locator('.result');
const pw = (popup: Locator, kind: Kind) => popup.getByLabel(kind === 'redis' ? 'Password (optional)' : 'Password', { exact: true });

async function noSideways(page: Page, popup?: Locator) {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(wide, 'the page scrolls sideways').toBeLessThanOrEqual(0);
  if (popup) {
    const inner = await popup.evaluate((d) => {
      const bad: string[] = [];
      const box = d.getBoundingClientRect();
      if (box.right > window.innerWidth + 1 || box.left < -1) bad.push('dialog outside the window');
      for (const el of [d, ...Array.from(d.querySelectorAll<HTMLElement>('*'))]) {
        if (el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflowX === 'visible' && el.clientWidth > 0 && el.tagName !== 'CODE') bad.push(el.tagName + '.' + el.className + ' ' + el.scrollWidth + '>' + el.clientWidth);
        if (el.scrollWidth > el.clientWidth + 1 && ['auto', 'scroll'].includes(getComputedStyle(el).overflowX)) bad.push('scrolls sideways: ' + el.tagName + '.' + el.className);
      }
      return bad;
    });
    expect(inner, 'something in the popup overflows sideways').toEqual([]);
  }
}

/** Waits until no CSS transition or animation is running, so a screenshot never catches the colours half way between the two themes. */
async function settle(page: Page) {
  await page.evaluate(async () => {
    for (let i = 0; i < 120; i++) {
      await new Promise((r) => requestAnimationFrame(() => r(0)));
      if (document.getAnimations().length === 0) { await new Promise((r) => requestAnimationFrame(() => r(0))); return; }
    }
  });
}

/** A full-page screenshot per theme. The password boxes must be masked at this moment (checked by the caller before the call). */
async function shot(page: Page, id: string) {
  const width = page.viewportSize()!.width;
  const before = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  for (const theme of ['dark', 'light']) {
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
    await settle(page);
    await page.screenshot({ path: join(SHOTS, `${id}-${width}-${theme}.png`), fullPage: true });
  }
  await page.evaluate((t) => (t === null ? document.documentElement.removeAttribute('data-theme') : document.documentElement.setAttribute('data-theme', t)), before);
}

async function noSecretAnywhere(page: Page, secret = SECRET) {
  const hits = await page.evaluate((s) => {
    const out: string[] = [];
    if (document.documentElement.outerHTML.includes(s)) out.push('html');
    if (document.body.innerText.includes(s)) out.push('text');
    if (location.href.includes(s)) out.push('url');
    for (const st of [localStorage, sessionStorage]) for (let i = 0; i < st.length; i++) { const k = st.key(i) ?? ''; if (k.includes(s) || (st.getItem(k) ?? '').includes(s)) out.push('storage'); }
    if (document.cookie.includes(s)) out.push('cookie');
    return out;
  }, secret);
  expect(hits, 'the password is somewhere in the page').toEqual([]);
}

/** Everything that must be true of a password box while the secret is typed in it. */
async function expectMasked(page: Page, box: Locator, secret = SECRET) {
  await expect(box).toHaveAttribute('type', 'password');
  await expect(box).toHaveAttribute('autocomplete', /^(off|new-password)$/);
  await noSecretAnywhere(page, secret);
}

interface Stop { name: string; ring: boolean; inside: boolean }
async function focusStop(page: Page, popup: Locator): Promise<Stop> {
  const handle = await popup.elementHandle();
  return page.evaluate((dlg) => {
    const e = document.activeElement as HTMLElement | null;
    if (!e) return { name: '(none)', ring: false, inside: false };
    const cs = getComputedStyle(e);
    const label = (e as HTMLInputElement).labels?.[0]?.textContent ?? '';
    const name = (e.getAttribute('aria-label') || label || e.textContent || (e as HTMLInputElement).placeholder || e.tagName).replace(/\s+/g, ' ').trim().slice(0, 80);
    const ring = e.matches(':focus-visible') && ((cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0) || cs.boxShadow !== 'none');
    return { name, ring, inside: dlg!.contains(e) };
  }, handle);
}

/** Tab through the popup: every stop is inside it and shows a focus ring, and the named controls come in this order. */
async function tabOrder(page: Page, popup: Locator, expected: Array<string | RegExp>, max = 16) {
  const seen: string[] = [];
  for (let i = 0; i < max; i++) {
    await page.keyboard.press('Tab');
    const stop = await focusStop(page, popup);
    expect(stop.inside, `Tab ${i + 1} left the popup (on "${stop.name}")`).toBe(true);
    expect(stop.ring, `no visible focus ring on "${stop.name}"`).toBe(true);
    seen.push(stop.name);
    if (seen.length > 1 && seen[0] === stop.name) break; // wrapped around
  }
  let at = 0;
  for (const want of expected) {
    const i = seen.findIndex((s, j) => j >= at && (typeof want === 'string' ? s === want : want.test(s)));
    expect(i, `"${String(want)}" is not reached by Tab in this order. Seen: ${seen.join(' | ')}`).toBeGreaterThanOrEqual(0);
    at = i + 1;
  }
}

async function fillMongo(popup: Locator, v: { address?: string; user?: string; password?: string }) {
  if (v.address !== undefined) await popup.getByLabel('Address', { exact: true }).fill(v.address);
  if (v.user !== undefined) await popup.getByLabel('User name', { exact: true }).fill(v.user);
  if (v.password !== undefined) await popup.getByLabel('Password', { exact: true }).fill(v.password);
}

const mockNote = (what: string) => what; // a visible marker in the test body of what the test answers itself
const BAD = /\bbad\b/;
const TESTED = /Tested at \d\d:\d\d\./;

test.use({ demoOptions: { cases: false } });
test.describe.configure({ timeout: 150_000 });

/* ================================================================== REDIS */

test('UIT-CONN-01: Redis popup opens from the status card, shows the saved connection without any secret, and Done returns focus to the card button', async ({ page, api }) => {
  mockNote('MOCK: GET /api/blackbox and /this-pc answered by the test (Redis recording with a saved password); nothing else');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.recording);
    const { card, opener, popup } = await openPopup(page, 'redis', 'manage');
    await expect(card).toContainText('Recording');
    await expect(popup.getByText('Redis and the recorder', { exact: true })).toBeVisible();
    await expect(popup.getByText('A password is saved for the recorder.')).toBeVisible();
    await expect(popup.getByText('web-a (this PC)', { exact: true })).toBeVisible();
    // saved connection: the pop-up has no field of its own, so no value and no secret (the Check box below has its own typed-for-one-call fields)
    await expect(popup.locator('input:not(.chk input)')).toHaveCount(0);
    await expect(popup.getByRole('button', { name: 'Replace password' })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Remove saved password' })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Check again' })).toBeEnabled();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-01-redis');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(opener).toBeFocused();
    expect(m.sent, 'opening and closing sends nothing').toEqual([]);
  }
});

test('UIT-CONN-02: Redis steps 1 to 4 are each reached (needs access, script, Test, Recording) and the status card turns to Recording', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST redis/credential {ok}; POST redis/check first answers "password-needed" (still no user) then "ok"');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    m.checks.redis = [REDIS_STATE.recording];
    const { card, popup } = await openPopup(page, 'redis', 'flow');
    await expect(card).toContainText('Needs access');
    await expect(popup.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(popup.getByLabel('User name (optional)')).toBeVisible();
    await expect(pw(popup, 'redis')).toBeVisible();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-02a-redis-step1');
    await popup.getByRole('button', { name: 'Make the read-only user' }).click();

    await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
    await expect(popup.getByText('The new user is called unravis-bb.')).toBeVisible();
    const np = popup.getByLabel('Choose a password for the new user', { exact: true });
    await np.fill(SECRET);
    await expectMasked(page, np);
    await popup.getByRole('button', { name: 'Show the script' }).click();
    const script = popup.getByRole('textbox', { name: 'Script' });
    await expect(script).toHaveValue(new RegExp(PLACEHOLDER)); // masked: the script keeps the stand-in until Show password is on
    await expect(script).not.toHaveValue(new RegExp(SECRET.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
    await expect(popup.getByText('Undo later')).toBeVisible();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-02b-redis-step2');

    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('Redis: recording')).toBeVisible();
    await expect(popup.getByText('The recorder reads Redis every 15 seconds. It only reads.')).toBeVisible();
    await expect(popup.getByText('Already set').first()).toBeVisible();
    expect(m.sent.filter((s) => s.kind === 'redis' && s.path === 'credential')).toEqual([{ kind: 'redis', path: 'credential', body: { user: 'unravis-bb', password: SECRET } }]);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-02c-redis-step4');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card, 'the status card shows the new state').toContainText('Recording');
    await expect(card).not.toContainText('Needs access');
  }
});

test('UIT-CONN-03: Redis with nothing typed: Test it asks for a password and sends nothing; a bad user name is refused on this screen', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only. The refusals here are the popup\'s own and send no request');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    const { popup } = await openPopup(page, 'redis', 'flow');
    await popup.getByRole('button', { name: 'Check', exact: true }).click(); // step 1, nothing typed: a plain read, no credential
    await expect(result(popup)).toContainText(TESTED);
    await popup.getByLabel('User name (optional)').fill('has space');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('That user name or password cannot be used.');
    await expect(pw(popup, 'redis'), 'the password box is emptied after a refusal').toHaveValue('');
    await popup.getByRole('button', { name: 'Make the read-only user' }).click();
    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(result(popup)).toHaveText('Choose a password above first. Use the same one in the script, then test again.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(result(popup)).toBeFocused();
    expect(m.sent.filter((s) => s.path === 'credential'), 'no credential request was sent').toEqual([]);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-03-redis-empty');
  }
});

test('UIT-CONN-04: Redis wrong password: the recorder\'s refusal is shown in its own words, the password box is emptied and nothing is kept', async ({ page, api, allow }) => {
  mockNote('MOCK: POST redis/credential answered 422 reason redis-password-refused (real shape)');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    m.cred.redis = R.refused;
    const { popup } = await openPopup(page, 'redis', 'flow');
    const box = pw(popup, 'redis');
    await box.fill(SECRET);
    await expectMasked(page, box);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Redis did not accept that password. Nothing was saved. Check the Redis details, then try again.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(result(popup)).toBeFocused();
    await expect(box).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeDisabled();
    await expect(popup.getByText('Next unlocks after a successful check. Press “Check” first.')).toBeVisible();
    expect(m.sent).toEqual([{ kind: 'redis', path: 'credential', body: { password: SECRET } }]);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-04-redis-wrong-password');
  }
});

test('UIT-CONN-05: Redis no access: the recorder signs in but Redis will not let it read, and a user that cannot read is refused in the recorder\'s words', async ({ page, api, allow }) => {
  mockNote('MOCK: POST redis/check answers state "denied"; POST redis/credential answers 422 redis-user-cannot-read');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    m.checks.redis = [{ ...REDIS_STATE.denied, redisSay: 'The recorder signed in, but Redis would not let it read. Make the read-only user below, then press Check again.' }];
    const { card, popup } = await openPopup(page, 'redis', 'flow');
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Redis would not let it read.');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByRole('button', { name: 'Make the read-only user' })).toBeEnabled();
    await expect(card, 'the card follows the new answer').toContainText('Needs read rights');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-05a-redis-denied');

    await popup.getByRole('button', { name: 'Make the read-only user' }).click();
    m.cred.redis = R.cannotRead;
    await popup.getByLabel('Choose a password for the new user', { exact: true }).fill(SECRET);
    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(result(popup)).toContainText('That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
    await expect(popup.getByLabel('Choose a password for the new user', { exact: true })).toHaveValue('');
    await noSecretAnywhere(page);
    await shot(page, 'UIT-CONN-05b-redis-cannot-read');
  }
});

test('UIT-CONN-06: Redis server unreachable: the refusal names the port and Redis, the box is emptied, and a later Check can still be pressed', async ({ page, api, allow }) => {
  mockNote('MOCK: POST redis/credential answered 422 reason redis-unreachable; POST redis/check answers state "down"');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    m.cred.redis = R.unreachable;
    m.checks.redis = [{ ...REDIS_STATE.down, redisSay: 'Cannot reach Redis at that address. Start it on the server (Windows: Services; Linux: its service) or fix the address, then test again.' }];
    const { popup } = await openPopup(page, 'redis', 'flow');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Redis did not answer on this PC. Check the port in the Blackbox settings and that Redis is running.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(pw(popup, 'redis')).toHaveValue('');
    await shot(page, 'UIT-CONN-06a-redis-unreachable');
    await popup.getByRole('button', { name: 'Check', exact: true }).click(); // no password typed now: a plain read of the state
    await expect(result(popup)).toContainText('Cannot reach Redis at that address.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByRole('button', { name: 'Check', exact: true })).toBeEnabled();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-06b-redis-down');
  }
});

test('UIT-CONN-07: Redis changing a saved connection: Replace password starts at step 1 with empty boxes; Remove asks first and Keep it changes nothing', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST redis/credential/clear {ok}; POST redis/check answers "password-needed" after the removal');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.recording);
    const { card, opener, popup } = await openPopup(page, 'redis', 'manage');
    await popup.getByRole('button', { name: 'Remove saved password' }).click();
    await expect(popup.getByRole('group', { name: 'Remove the saved password' })).toBeVisible();
    await expect(popup.getByText('Remove the saved password?')).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Keep it' }), 'the safe answer has focus').toBeFocused();
    await shot(page, 'UIT-CONN-07a-redis-remove-ask');
    await popup.getByRole('button', { name: 'Keep it' }).click();
    expect(m.sent).toEqual([]);
    await expect(popup.getByText('A password is saved for the recorder.')).toBeVisible();

    await popup.getByRole('button', { name: 'Replace password' }).click();
    const flow = popupOf(page, 'redis', 'flow'); // the title changes with the mode
    await expect(flow.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(pw(flow, 'redis')).toHaveValue('');
    await expect(flow.getByLabel('User name (optional)')).toHaveValue('');
    await noSideways(page, flow);
    await shot(page, 'UIT-CONN-07b-redis-replace');
    await flow.getByRole('button', { name: 'Close' }).click();
    await expect(flow).toBeHidden();

    // remove for real
    await opener.click(); // the status pop-up is still open behind: the same card button opens the popup again, in manage mode
    const again = { popup: popupOf(page, 'redis', 'manage'), card };
    await expect(again.popup).toBeVisible();
    m.checks.redis = [REDIS_STATE.needsAccess];
    await again.popup.getByRole('button', { name: 'Remove saved password' }).click();
    await again.popup.getByRole('button', { name: 'Remove saved password' }).last().click();
    await expect(result(again.popup)).toContainText('Removed. The recorder has no saved password now.');
    await expect(result(again.popup)).toBeFocused();
    expect(m.sent).toEqual([{ kind: 'redis', path: 'clear', body: {} }]);
    await expect(card).toContainText('Needs access');
    await shot(page, 'UIT-CONN-07c-redis-removed');
  }
});

test('UIT-CONN-08: Redis success path: type the password, Check, Next, Done, and the card says Recording', async ({ page, api }) => {
  mockNote('MOCK: POST redis/credential {ok}; POST redis/check answers "ok" (the demo has no Redis)');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    m.checks.redis = [REDIS_STATE.recording];
    const { card, opener, popup } = await openPopup(page, 'redis', 'flow');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeDisabled();
    const box = pw(popup, 'redis');
    await box.fill(SECRET);
    await expectMasked(page, box);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Connected to Redis on this PC.');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toContainText('Last read 2026-10-20 08:59 UTC'); // the page's zone with its name, like the status cards, not a bare HH:MM
    await expect(result(popup)).not.toHaveClass(BAD);
    await expect(box).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeEnabled();
    expect(m.sent).toEqual([{ kind: 'redis', path: 'credential', body: { password: SECRET } }]);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-08a-redis-connected');
    await popup.getByRole('button', { name: 'Next' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('First reading 2026-10-20 08:59 UTC')).toBeVisible();
    await expect(popup.getByText('Already set', { exact: true })).toHaveCount(2); // steps 2 and 3 are done; the skipped step 2 is told
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card).toContainText('Recording');
    await expect(opener).toBeFocused();
    await noSecretAnywhere(page);
    await shot(page, 'UIT-CONN-08b-redis-card-recording');
  }
});

test('UIT-CONN-09: Redis Escape, Close and busy: Escape and Close leave at once, typed values are gone on the next open, and Escape while the recorder answers only says so', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST redis/credential is held open by the test for the busy part');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    let first = await openPopup(page, 'redis', 'flow');
    await pw(first.popup, 'redis').fill(SECRET);
    await page.keyboard.press('Escape');
    await expect(first.popup).toBeHidden();
    await expect(first.opener, 'focus goes back to the card button').toBeFocused();
    await first.opener.click();
    await expect(pw(first.popup, 'redis'), 'what was typed did not survive').toHaveValue('');
    await first.popup.getByLabel('User name (optional)').fill('someone');
    await first.popup.getByRole('button', { name: 'Close' }).click();
    await expect(first.popup).toBeHidden();
    await expect(first.opener).toBeFocused();
    await first.opener.click();
    await expect(first.popup.getByLabel('User name (optional)')).toHaveValue('');

    // busy: the credential call is held
    let release!: () => void;
    m.hold = new Promise<void>((r) => { release = r; });
    await pw(first.popup, 'redis').fill(SECRET);
    await first.popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(first.popup.getByRole('button', { name: 'Saving…' })).toBeDisabled();
    await page.keyboard.press('Escape');
    await expect(first.popup, 'Escape does not leave while the recorder is answering').toBeVisible();
    await expect(first.popup.getByText('One moment. The recorder is still answering.')).toBeVisible();
    await shot(page, 'UIT-CONN-09-redis-busy');
    release();
    m.hold = null;
    await expect(result(first.popup)).toContainText(TESTED);
    first = null as never;
  }
});

test('UIT-CONN-10: Redis password box: masked, Show password flips it and back, and the secret is never in the page text, address, storage or the screenshot', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'redis', 'flow');
    const box = pw(popup, 'redis');
    await box.fill(SECRET);
    await expectMasked(page, box);
    await expect(box).toHaveAttribute('spellcheck', 'false');
    const toggle = popup.getByRole('button', { name: 'Show password' });
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await toggle.click();
    await expect(box).toHaveAttribute('type', 'text');
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await toggle.click();
    await expect(box).toHaveAttribute('type', 'password');
    await expectMasked(page, box);
    expect(await page.evaluate(() => document.activeElement?.tagName)).toBe('BUTTON');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-10-redis-masked'); // taken while the secret is typed and masked
    expect(await box.evaluate((el) => (el as HTMLInputElement).value)).toBe(SECRET);
  }
});

test('UIT-CONN-11: Redis keyboard: Tab reaches every control in order with a visible ring and stays in the popup; focus returns to the card button', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    let o = await openPopup(page, 'redis', 'flow');
    await expect(o.popup.getByRole('heading', { name: 'Connect Redis to the recorder' }), 'focus starts on the title').toBeFocused();
    await tabOrder(page, o.popup, ['Start the tutorial', 'User name (optional)', 'Password (optional)', 'Show password', 'Check', 'Close', 'Make the read-only user']);
    await page.keyboard.press('Escape');
    await expect(o.opener).toBeFocused();

    m.pc = REDIS_STATE.recording;
    await page.reload();
    o = await openPopup(page, 'redis', 'manage');
    await tabOrder(page, o.popup, ['Start the tutorial', 'Replace password', 'Check again', 'Remove saved password', 'Close', 'Done']);
    await o.popup.getByRole('button', { name: 'Done' }).press('Enter');
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
  }
});

test('UIT-CONN-12: Redis long text: a very long computer name and a very long recorder sentence wrap and never push the popup sideways', async ({ page, api, allow }) => {
  mockNote('MOCK: this-pc state with a very long sentence; the list answer with a very long name for this PC; POST redis/credential answers 422 with a long text');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  m.longName = LONG_TOKEN;
  const longSay = 'The recorder could not use Redis. ' + 'Nothing about this was saved or sent anywhere else. '.repeat(8) + LONG_TOKEN;
  for (const vp of VPS) {
    await m.reset(page, vp, { ...REDIS_STATE.needsAccessNoScript, redisState: 'down', redisSay: longSay });
    m.cred.redis = refuse('redis-unreachable', longSay, REDIS_NEXT + ' ' + LONG_TOKEN);
    const { card, popup } = await openPopup(page, 'redis', 'flow', LONG_TOKEN);
    await expect(popup.getByText(LONG_TOKEN + ' (this PC)')).toBeVisible();
    await expect(card).toContainText('Cannot reach');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-12a-redis-long-name');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText(LONG_TOKEN);
    await expect(result(popup)).toBeFocused();
    // FINDING (recorded, not failed): the Redis popup focuses the result with preventScroll, so on a phone the answer can sit below the fold.
    // The Mongo popup scrolls it into view (UIT-CONN-32 asserts that). At 1440 the answer must be in view.
    if (vp.width >= 1000) await expect(result(popup)).toBeInViewport();
    else if (!(await result(popup).evaluate((el) => { const r = el.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; }))) {
      test.info().annotations.push({ type: 'finding', description: 'Redis popup at ' + vp.width + 'px: the error after Check is below the fold (UIT-CONN-12b-redis-long-error-' + vp.width + '-dark.png)' });
    }
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-12b-redis-long-error');
  }
});

/* ================================================================== MONGO */

test('UIT-CONN-21: Mongo popup opens from the status card (live demo state), shows the saved sign-in without any secret, and Done returns focus', async ({ page, api }) => {
  mockNote('LIVE-DEMO: the demo reports Mongo recording with a saved login; only GET /api/blackbox is passed through the test unchanged apart from the Redis part');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, {}); // the real demo answer: Mongo recording with a saved login
    const { card, opener, popup } = await openPopup(page, 'mongo', 'manage');
    await expect(card).toContainText('Recording');
    await expect(popup.getByText('A user name and password are saved for the recorder.')).toBeVisible();
    await expect(popup.locator('input')).toHaveCount(0);
    await expect(popup.getByRole('button', { name: 'Replace sign-in' })).toBeEnabled();
    await expect(popup.getByRole('button', { name: 'Remove saved sign-in' })).toBeVisible();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-21-mongo-saved');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(opener).toBeFocused();
    expect(m.sent).toEqual([]);
  }
});

test('UIT-CONN-22: Mongo steps 1 to 4 are each reached (needs access, script, Test, Recording) and the status card stays on Recording', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST mongo/credential {ok, databases:3}; POST mongo/check answers "ok"');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccess);
    m.checks.mongo = [MONGO_STATE.recording];
    const { card, popup } = await openPopup(page, 'mongo', 'flow');
    await expect(card).toContainText('Needs access');
    await expect(popup.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(popup.getByLabel('Address', { exact: true })).toHaveValue('localhost:27017');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-22a-mongo-step1');
    await popup.getByRole('button', { name: 'Make the read-only user' }).click();

    await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
    await expect(popup.getByText('The script asks you for the new password inside the window. Type it there. This screen never sees it.')).toBeVisible();
    await expect(popup.getByLabel('User name', { exact: true }), 'the user name is filled for the person').toHaveValue('unravis-bb');
    await popup.getByRole('button', { name: 'Show the script' }).click();
    await expect(popup.getByRole('textbox', { name: 'Script' })).toHaveValue(/passwordPrompt\(\)/);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-22b-mongo-step2');
    const box = popup.getByLabel('Password', { exact: true });
    await box.fill(SECRET);
    await expectMasked(page, box);
    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('MongoDB: recording')).toBeVisible();
    await expect(popup.getByText('The recorder reads MongoDB every 15 seconds. It only reads.')).toBeVisible();
    expect(m.sent).toEqual([{ kind: 'mongo', path: 'credential', body: { address: 'localhost:27017', user: 'unravis-bb', password: SECRET } }]);
    await noSecretAnywhere(page);
    await shot(page, 'UIT-CONN-22c-mongo-step4');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card).toContainText('Recording');
  }
});

test('UIT-CONN-23: Mongo with empty fields: every missing part is refused on this screen, no request is sent, and the address cannot carry a sign-in', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only. The refusals here are the popup\'s own and send no request');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'mongo', 'flow');
    const test1 = popup.getByRole('button', { name: 'Test and list databases' });
    await test1.click();
    const refusal = 'That user name or password cannot be used. Both are needed. Neither may have line breaks.';
    await expect(result(popup)).toHaveText(refusal);
    await expect(result(popup)).toHaveClass(BAD);
    await expect(result(popup)).toBeFocused();
    await fillMongo(popup, { user: MONGO_USER });          // user but no password
    await test1.click();
    await expect(result(popup)).toHaveText(refusal);
    await fillMongo(popup, { user: '', password: SECRET }); // password but no user
    await test1.click();
    await expect(result(popup)).toHaveText(refusal);
    await expect(popup.getByLabel('Password', { exact: true }), 'the password is emptied after a refusal').toHaveValue('');
    await fillMongo(popup, { address: '', user: MONGO_USER, password: SECRET }); // no address
    await test1.click();
    await expect(result(popup)).toHaveText(refusal);
    await fillMongo(popup, { address: `${MONGO_USER}:${SECRET}@localhost:27017`, user: MONGO_USER, password: SECRET }); // sign-in inside the address
    await test1.click();
    await expect(result(popup)).toHaveText('Type the user name and password in their own boxes, not in the address.');
    expect(m.sent, 'no request was sent').toEqual([]);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-23-mongo-empty');
  }
});

test('UIT-CONN-24: Mongo wrong password: the recorder\'s refusal is shown, both boxes are emptied and the secret is not in the page', async ({ page, api, allow }) => {
  mockNote('MOCK: POST mongo/credential answered 422 reason mongo-auth-refused (real shape)');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.cred.mongo = M.refused;
    const { popup } = await openPopup(page, 'mongo', 'flow');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await expectMasked(page, popup.getByLabel('Password', { exact: true }));
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('Mongo did not accept that user name and password. Nothing was saved. Check the Mongo details, then try again.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await expect(popup.getByLabel('User name', { exact: true })).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeDisabled();
    expect(m.sent).toEqual([{ kind: 'mongo', path: 'credential', body: { address: 'localhost:27017', user: MONGO_USER, password: SECRET } }]);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-24-mongo-wrong-password');
  }
});

test('UIT-CONN-25: Mongo no access: a user that cannot read is refused in the recorder\'s words, and a read-only answer of "denied" says what to ask for', async ({ page, api, allow }) => {
  mockNote('MOCK: POST mongo/credential answered 422 mongo-cannot-read; then a later credential {ok} followed by POST mongo/check state "denied"');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.cred.mongo = M.cannotRead;
    const { popup } = await openPopup(page, 'mongo', 'flow');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('That Mongo user may not run the commands the recorder needs (serverStatus). Nothing was saved.');
    await expect(result(popup)).toHaveClass(BAD);
    await shot(page, 'UIT-CONN-25a-mongo-cannot-read');
    m.cred.mongo = ok({ ok: true, databases: 2 });
    m.checks.mongo = [MONGO_STATE.denied];
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('MongoDB would not let it read.');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toHaveClass(BAD);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-25b-mongo-denied');
  }
});

test('UIT-CONN-26: Mongo server unreachable: the refusal says Mongo did not answer, the boxes are emptied and the test can be pressed again', async ({ page, api, allow }) => {
  mockNote('MOCK: POST mongo/credential answered 422 reason mongo-unreachable; POST mongo/check answers state "down"');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.cred.mongo = M.unreachable;
    const { popup } = await openPopup(page, 'mongo', 'flow');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('Mongo did not answer on this PC. Check the address and that Mongo is running. Nothing was saved.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Test and list databases' })).toBeEnabled();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-26-mongo-unreachable');
  }
});

test('UIT-CONN-27: Mongo changing a saved sign-in: Remove asks first, Keep it changes nothing, Replace starts at step 1, and a real removal updates the card', async ({ page, api }) => {
  mockNote('MOCK: POST mongo/credential/clear {ok}; POST mongo/check answers "credential-needed" after the removal');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.recording);
    const { card, opener, popup } = await openPopup(page, 'mongo', 'manage');
    await popup.getByRole('button', { name: 'Remove saved sign-in' }).click();
    await expect(popup.getByText('Remove the saved sign-in?')).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Keep it' })).toBeFocused();
    await shot(page, 'UIT-CONN-27a-mongo-remove-ask');
    await popup.getByRole('button', { name: 'Keep it' }).click();
    expect(m.sent).toEqual([]);

    await popup.getByRole('button', { name: 'Replace sign-in' }).click();
    const flow = popupOf(page, 'mongo', 'flow'); // the title changes with the mode
    await expect(flow.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(flow.getByLabel('User name', { exact: true })).toHaveValue('');
    await expect(flow.getByLabel('Password', { exact: true })).toHaveValue('');
    await expect(flow.getByLabel('Address', { exact: true })).toHaveValue('localhost:27017');
    await noSideways(page, flow);
    await shot(page, 'UIT-CONN-27b-mongo-replace');
    await flow.getByRole('button', { name: 'Close' }).click();
    await expect(flow).toBeHidden();

    await opener.click(); // the status pop-up is still open behind: the same card button opens the popup again, in manage mode
    const again = { popup: popupOf(page, 'mongo', 'manage'), card };
    await expect(again.popup).toBeVisible();
    m.checks.mongo = [MONGO_STATE.needsAccess];
    await again.popup.getByRole('button', { name: 'Remove saved sign-in' }).click();
    await again.popup.getByRole('button', { name: 'Remove saved sign-in' }).last().click();
    await expect(result(again.popup)).toContainText('Removed. The recorder has no saved sign-in now.');
    expect(m.sent).toEqual([{ kind: 'mongo', path: 'clear', body: {} }]);
    await expect(card).toContainText('Needs access');
    await shot(page, 'UIT-CONN-27c-mongo-removed');
  }
});

test('UIT-CONN-28: Mongo success path: fill the login, Test and list databases, Next, Done, and the card says Recording', async ({ page, api }) => {
  mockNote('MOCK: POST mongo/credential {ok, databases:3}; POST mongo/check answers "ok"');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.checks.mongo = [MONGO_STATE.recording];
    const { card, opener, popup } = await openPopup(page, 'mongo', 'flow');
    await expect(card).toContainText('Needs access');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('Connected to: localhost:27017 (3 databases)');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toContainText('Last read 2026-10-20 08:59 UTC');
    await expect(result(popup)).not.toHaveClass(BAD);
    await expect(popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-28a-mongo-connected');
    await popup.getByRole('button', { name: 'Next' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('First reading 2026-10-20 08:59 UTC')).toBeVisible();
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card).toContainText('Recording');
    await expect(opener).toBeFocused();
    await shot(page, 'UIT-CONN-28b-mongo-card-recording');
  }
});

test('UIT-CONN-29: Mongo Escape, Close and busy: leaving is immediate, typed values are gone on the next open, and Escape while the recorder answers only says so', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST mongo/credential is held open by the test for the busy part');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    const o = await openPopup(page, 'mongo', 'flow');
    await fillMongo(o.popup, { address: 'otherhost:1', user: MONGO_USER, password: SECRET });
    await page.keyboard.press('Escape');
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
    await o.opener.click();
    await expect(o.popup.getByLabel('Address', { exact: true }), 'the address is back to its default').toHaveValue('localhost:27017');
    await expect(o.popup.getByLabel('User name', { exact: true })).toHaveValue('');
    await expect(o.popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await o.popup.getByRole('button', { name: 'Close' }).click();
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
    await o.opener.click();

    let release!: () => void;
    m.hold = new Promise<void>((r) => { release = r; });
    await fillMongo(o.popup, { user: MONGO_USER, password: SECRET });
    await o.popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(o.popup.getByRole('button', { name: 'Checking…' })).toBeDisabled();
    await page.keyboard.press('Escape');
    await expect(o.popup).toBeVisible();
    await expect(o.popup.getByText('One moment. The recorder is still answering.')).toBeVisible();
    await shot(page, 'UIT-CONN-29-mongo-busy');
    release();
    m.hold = null;
    await expect(result(o.popup)).toContainText(TESTED);
  }
});

test('UIT-CONN-30: Mongo password box: masked, Show password flips it and back, and the secret is never in the page text, address, storage or the screenshot', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'mongo', 'flow');
    const box = popup.getByLabel('Password', { exact: true });
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await expectMasked(page, box);
    const toggle = popup.getByRole('button', { name: 'Show password' });
    await toggle.click();
    await expect(box).toHaveAttribute('type', 'text');
    await popup.getByRole('button', { name: 'Hide password' }).click();
    await expect(box).toHaveAttribute('type', 'password');
    await expectMasked(page, box);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-30-mongo-masked');
    expect(await box.evaluate((el) => (el as HTMLInputElement).value)).toBe(SECRET);
  }
});

test('UIT-CONN-31: Mongo keyboard: Tab reaches every control in order with a visible ring and stays in the popup; focus returns to the card button', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccess);
    let o = await openPopup(page, 'mongo', 'flow');
    await expect(o.popup.getByRole('heading', { name: 'Connect MongoDB to the recorder' })).toBeFocused();
    await tabOrder(page, o.popup, ['Start the tutorial', 'Address', 'User name', 'Password', /^Show password$/, 'Test and list databases', 'Close', 'Make the read-only user']);
    await page.keyboard.press('Escape');
    await expect(o.opener).toBeFocused();

    m.pc = MONGO_STATE.recording;
    await page.reload();
    o = await openPopup(page, 'mongo', 'manage');
    await tabOrder(page, o.popup, ['Start the tutorial', 'Replace sign-in', 'Check again', 'Remove saved sign-in', 'Close', 'Done']);
    await o.popup.getByRole('button', { name: 'Done' }).press('Enter');
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
  }
});

test('UIT-CONN-32: Mongo long text: a very long computer name, a very long host and a very long recorder sentence wrap and never push the popup sideways', async ({ page, api, allow }) => {
  mockNote('MOCK: this-pc state with a very long sentence; the list answer with a very long name; POST mongo/credential answers 422 with a long text');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  m.longName = LONG_TOKEN;
  const longSay = 'The recorder could not use Mongo. ' + 'Nothing about this was saved or sent anywhere else. '.repeat(8) + LONG_TOKEN;
  const longHost = 'h'.repeat(200) + '.example.com:27017';
  for (const vp of VPS) {
    await m.reset(page, vp, { ...MONGO_STATE.needsAccessNoScript, mongoState: 'down', mongoSay: longSay });
    m.cred.mongo = refuse('mongo-unreachable', longSay, MONGO_NEXT + ' ' + LONG_TOKEN);
    const { card, popup } = await openPopup(page, 'mongo', 'flow', LONG_TOKEN);
    await expect(popup.getByText(LONG_TOKEN + ' (this PC)')).toBeVisible();
    await expect(card).toContainText('Cannot reach');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-32a-mongo-long-name');
    await fillMongo(popup, { address: longHost, user: MONGO_USER, password: SECRET });
    await noSideways(page, popup);
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText(LONG_TOKEN);
    await expect(result(popup)).toBeInViewport();
    expect(m.sent[0]?.body.address).toBe(longHost);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-32b-mongo-long-error');
    await expect(popup.getByLabel('Address', { exact: true }), 'the long host is kept for another try').toHaveValue(longHost);
  }
});
