// UI packet B: the "Connect Redis to the recorder" and "Connect Mongo to the recorder" popups, opened from the Blackbox status cards.
// Every scenario runs at 1440x900 and 390x844, takes a full-page screenshot in the dark and the light theme per width into
// report/ui-shots/<id>-<width>-<theme>.png, and checks: no sideways scroll, focus visible and reachable by Tab, the password never in the page.
//
// The demo has no real Redis or Mongo. What is answered by the test (page.route) is named at the top of each test:
//   MOCK: GET /api/blackbox and GET /api/blackbox/this-pc  the real answer with the Redis/Mongo part of "this PC" replaced (the demo has no Redis card)
//   MOCK: POST /api/blackbox/this-pc/{redis,mongo}/check   the real answer shape (ThisPc) with the state the scenario needs
//   MOCK: POST /api/blackbox/this-pc/{redis,mongo}/credential[/clear]   {ok}, or the real refusal shape {error, reason, what, next}
// The real reasons and sentences come from internal/blackbox/{redis,mongo}password_words.go and internal/server/blackbox_{redis,mongo}access.go.
import type { Locator } from '@playwright/test';
import { expect, type Page } from './fixtures';
import type { ApiFn } from './api';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

const SHOTS = join(__dirname, '..', 'report', 'ui-shots');
mkdirSync(SHOTS, { recursive: true });
export const VPS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
export const SECRET = 'S3cret-Pw-Zq9!';
export const MONGO_USER = 'monitor-user-77';
const LAST_OK = '2026-10-20T08:59:00Z';
export const PLACEHOLDER = 'PASTE_A_PASSWORD';
const REDIS_SCRIPT = `ACL SETUSER unravis-bb on >${PLACEHOLDER} +ping +info\nACL SAVE\nTo take the user away again:\nACL DELUSER unravis-bb\n`;
const MONGO_SCRIPT = `db.getSiblingDB("admin").createUser({ user: "unravis-bb", pwd: passwordPrompt(), roles: [{ role: "clusterMonitor", db: "admin" }] })\nTo take the user away again:\ndb.getSiblingDB("admin").dropUser("unravis-bb")\n`;
export const LONG_TOKEN = 'very-long-host-name-with-no-spaces-' + 'abcdefghij'.repeat(12);

type Kind = 'redis' | 'mongo';
interface Reply { status: number; json: unknown }
export const ok = (json: unknown = { ok: true }): Reply => ({ status: 200, json });
/** The refusal shape of bbFailure (internal/server/blackbox.go): error, reason, what, next. */
export const refuse = (reason: string, what: string, next: string, status = 422): Reply => ({ status, json: { error: what, reason, what, next } });

export const REDIS_NEXT = 'Check the Redis details, then try again.';
export const MONGO_NEXT = 'Check the Mongo details, then try again.';
export const R = {
  refused: refuse('redis-password-refused', 'Redis did not accept that password. Nothing was saved.', REDIS_NEXT),
  unreachable: refuse('redis-unreachable', 'Redis did not answer on this PC. Check the port in the Blackbox settings and that Redis is running. Nothing was saved.', REDIS_NEXT),
  cannotRead: refuse('redis-user-cannot-read', 'That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.', REDIS_NEXT)
};
export const M = {
  refused: refuse('mongo-auth-refused', 'Mongo did not accept that user name and password. Nothing was saved.', MONGO_NEXT),
  unreachable: refuse('mongo-unreachable', 'Mongo did not answer on this PC. Check the address and that Mongo is running. Nothing was saved.', MONGO_NEXT),
  cannotRead: refuse('mongo-cannot-read', 'That Mongo user may not run the commands the recorder needs (serverStatus). Nothing was saved.', MONGO_NEXT)
};

/* ------------------------------------------------------------------ the state of this PC as the recorder reports it */
export const REDIS_STATE = {
  recording: { redisState: 'ok', redisHasCredential: true, redisAclPossible: true, redisVersion: 7, redisShowScript: false, redisLastOK: LAST_OK },
  needsAccess: { redisState: 'password-needed', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: true, redisAclScript: REDIS_SCRIPT },
  needsAccessNoScript: { redisState: 'password-needed', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: false },
  denied: { redisState: 'denied', redisHasCredential: true, redisAclPossible: true, redisVersion: 7, redisShowScript: true, redisAclScript: REDIS_SCRIPT },
  down: { redisState: 'down', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: false }
};
export const MONGO_STATE = {
  recording: { mongoState: 'ok', mongoHasCredential: true, mongoVersion: 7, mongoShowScript: false, mongoWide: false, mongoLastOK: LAST_OK },
  needsAccess: { mongoState: 'credential-needed', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: true, mongoAclScript: MONGO_SCRIPT, mongoWide: false },
  needsAccessNoScript: { mongoState: 'credential-needed', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: false, mongoWide: false },
  denied: { mongoState: 'denied', mongoHasCredential: true, mongoVersion: 7, mongoShowScript: false, mongoWide: false },
  down: { mongoState: 'down', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: false, mongoWide: false }
};

/* ------------------------------------------------------------------ the mock */
export class Mock {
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
export const popupOf = (page: Page, kind: Kind, mode: 'flow' | 'manage') => page.getByRole('dialog', { name: TITLE[kind][mode], exact: true });

/** Opens the status of this PC and presses the card's button. Returns the card button (focus must come back to it) and the popup. */
export async function openPopup(page: Page, kind: Kind, mode: 'flow' | 'manage', name = NAME) {
  const region = await openStatus(page, name);
  const card = cardOf(region, kind);
  await expect(card).toBeVisible();
  const opener = card.locator(`[data-card-action="${kind}"]`);
  await opener.click();
  const popup = popupOf(page, kind, mode);
  await expect(popup).toBeVisible();
  return { region, card, opener, popup };
}

export const result = (popup: Locator) => popup.locator('.result');
export const pw = (popup: Locator, kind: Kind) => popup.getByLabel(kind === 'redis' ? 'Password (optional)' : 'Password', { exact: true });

export async function noSideways(page: Page, popup?: Locator) {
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
export async function shot(page: Page, id: string) {
  const width = page.viewportSize()!.width;
  const before = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  for (const theme of ['dark', 'light']) {
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
    await settle(page);
    await page.screenshot({ path: join(SHOTS, `${id}-${width}-${theme}.png`), fullPage: true });
  }
  await page.evaluate((t) => (t === null ? document.documentElement.removeAttribute('data-theme') : document.documentElement.setAttribute('data-theme', t)), before);
}

export async function noSecretAnywhere(page: Page, secret = SECRET) {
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
export async function expectMasked(page: Page, box: Locator, secret = SECRET) {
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
export async function tabOrder(page: Page, popup: Locator, expected: Array<string | RegExp>, max = 16) {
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

export async function fillMongo(popup: Locator, v: { address?: string; user?: string; password?: string }) {
  if (v.address !== undefined) await popup.getByLabel('Address', { exact: true }).fill(v.address);
  if (v.user !== undefined) await popup.getByLabel('User name', { exact: true }).fill(v.user);
  if (v.password !== undefined) await popup.getByLabel('Password', { exact: true }).fill(v.password);
}

export const mockNote = (what: string) => what; // a visible marker in the test body of what the test answers itself
export const BAD = /\bbad\b/;
export const TESTED = /Tested at \d\d:\d\d\./;
