// BBMX-1: the Blackbox click matrix. Every button and link of every Check row and status card is pressed in every state, and the place it leads to is judged.
//
// Why it exists: two shipped bugs were found by the owner, not by a test. Redis "Failed - Port closed" had one button that led to the Servers screen with no way
// to edit the Redis host or port, and SQL Server "Set it up" opened a drawer BEHIND the status pop-up and then only showed a list of saved connections.
//
// THE CONTRACT every "fix / Set it up / change" button is judged against. After the press for database K (sql, redis or mongo):
//   - an element with data-fix-editor="K" is visible, and it is the TOPMOST thing at its own centre (document.elementFromPoint), above the status pop-up;
//   - it holds real fields: at least two inputs, one for the server/host and (Redis) one for the port. SQL Server and MongoDB take the port inside the server name or
//     connection address, so no separate Port box is demanded of them;
//   - it has a visible Close or Cancel, and pressing it (or Escape) returns to the status pop-up with the row's check state kept;
//   - the page does not go to the Servers screen, the URL hash does not change, and no .drawer-scrim / .connections-drawer is opened (a drawer opened under a
//     native <dialog> is in the browser's top layer shadow, so it never shows in elementsFromPoint; its visibility is therefore asserted on its own);
//   - the status pop-up is still open underneath.
// The one exception is the Redis "Enter the password again" step (open-wizard-login): either the editor above, or the password box in the row itself.
// Buttons that are not editors (Check connection, Check again, Try again, Copy the fix, Ask the server admin, the help toggles, Copy the fix in a card) must do their
// own thing in place and must also not navigate. A button that the table below does not know FAILS as "unclassified button", so a new button cannot slip past.
//
// MATRIX (generated from the tables below, sizes printed in the titles):
//   1a  this PC          x 3 databases x 21 states (unchecked + 20 reason codes of internal/dbcheck/result.go)   = 63 cells
//   1b  shared folder / another server x 3 databases x 8 reason codes (one per action class + ok)             = 48 cells
//   1c  "Not set up" as the page shows it (nothing saved / not installed), 3 boxes x 3 databases               = up to 9 cells
//   1d  status cards (Redis, MongoDB, SQL Server cards of the pop-up), per card state                          = 22 cells (a state that shows no card is SKIPPED, never passed)
//   1e  side-panel chips of the Blackbox list: 3 boxes x 3 databases                                           = 9 cells
//   1f  Place wizard (SQL Server figures step, Redis step), 6 reason codes                                     = 12 cells
//   1g  the case screen: there is no Check box (asserted, so that adding one fails this spec until it is covered)
//   1h  LIVE mode only (see below)
//   1i  What to record: 4 areas x 4 states (custom, preset, save refused, load refused) x 2 widths = 32 cells
// "Every button" means: the keys are read from the DOM of the row (button, a[href], [role=button]) and each is pressed on a fresh page, so one press never
// pollutes the next. A cell is one test; the buttons of a cell are soft assertions, so one run names every broken button.
//
// HOW TO RUN
//   Demo exe (default): from tools/e2e, `npx playwright test bb-click-matrix-` with UNRAVIS_EXE=<path of a built unravis-demo.exe> (see run-e2e.ps1).
//   Any built exe, for example the one installed on the owner's PC: set UNRAVIS_EXE to that exe and run the same command. NOTE: support/launcher.ts always starts the
//   exe with --demo, so it is the UI of THAT BUILD that is judged, on the demo's data, with the check answers stubbed here. No live database is reached.
//   BBMX_LIVE=1 turns the stubs off and skips the stubbed cells: only group 1h runs, and the check answers are the exe's own. Under --demo these are the demo's answers.
//   BBMX_THISPC / BBMX_SHARE / BBMX_SERVER name the three Blackboxes (defaults web-a, web-b, web-c, which the demo has).
//   BBMX_FULL=1 runs all 21 states for every box, not only for this PC.
//   BBMX_ONLY=<text> keeps the cells whose title contains the text, for example BBMX_ONLY="redis, cannot_reach".
// WHAT IS VERIFIED ON LIVE DATA: nothing. Every answer here is stubbed (page.route) on the demo exe, so BBMX-1 stays unticked in docs/BACKLOG.md until the owner runs
// it against his installed app and the fix is on live data.
import type { Locator } from '@playwright/test';
import { test, expect, type Page } from './fixtures';

export type Kind = 'sql' | 'redis' | 'mongo';
export const KINDS: Kind[] = ['sql', 'redis', 'mongo'];
export const WORD: Record<Kind, string> = { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' };
export const LIVE = process.env.BBMX_LIVE === '1';
const FULL = process.env.BBMX_FULL === '1';
const ONLY = process.env.BBMX_ONLY || '';
const EDITOR_WAIT = 3000; // short on purpose: on a build without the fix every editor cell waits this long, not 10 s

interface Box { label: string; name: string; thisPc: boolean }
export const BOXES: Box[] = [
  { label: 'this PC', name: process.env.BBMX_THISPC || 'web-a', thisPc: true },
  { label: 'shared folder', name: process.env.BBMX_SHARE || 'web-b', thisPc: false },
  { label: 'another server', name: process.env.BBMX_SERVER || 'web-c', thisPc: false }
];

// ---- the answers the backend can give (internal/dbcheck/result.go): reason code -> [next-step label, next-step action] ----
const STEPS: Record<string, [string, string]> = {
  ok: ['Check again', 'retry'],
  not_set_up: ['Set it up', 'open-wizard-server'],
  host_not_found: ['Fix the server name', 'open-wizard-server'],
  cannot_reach: ['Check the server and port', 'open-wizard-server'],
  timeout: ['Try again', 'retry'],
  blocked_address: ['Fix the server name', 'open-wizard-server'],
  login_refused: ['Change the saved sign-in', 'change-saved'], // Redis: ['Enter the password again', 'open-wizard-login']
  wrong_database: ['Change the database name', 'open-wizard-database'],
  tls: ['Change the security setting', 'open-wizard-security'],
  certificate: ['Review the certificate setting', 'open-wizard-security'],
  permission_missing: ['Copy the fix for the server admin', 'copy-fix-script'],
  too_many_rights: ['Use a read-only login', 'change-saved'],
  driver_too_old: ['Ask the server admin about the version', 'ask-server-admin'],
  windows_auth: ['Use a SQL login instead', 'change-saved'],
  not_redis: ['Check the port', 'open-wizard-server'],
  too_many: ['Wait a minute, then try again', 'retry'],
  keeper_unavailable: ['Restart Unravis, then try again', 'none'],
  busy: ['Try again', 'retry'],
  unavailable: ['Open the saved connections', 'change-saved'],
  failed: ['Open the setup', 'open-wizard-server']
};
const ALL_REASONS = Object.keys(STEPS);
// One reason per action class for the boxes that are not this PC: retry, open-wizard-server, change-saved/login, database, copy, ask, plus ok and not_set_up.
const THIN_REASONS = ['ok', 'not_set_up', 'cannot_reach', 'login_refused', 'wrong_database', 'permission_missing', 'driver_too_old', 'timeout'];

export function answer(code: string, kind: Kind) {
  let [label, action] = STEPS[code];
  if (code === 'login_refused' && kind === 'redis') [label, action] = ['Enter the password again', 'open-wizard-login'];
  const ok = code === 'ok';
  return { ok, kind, reasonCode: code, plain: ok ? 'Works. ' + WORD[kind] + ' answered and accepted the sign-in.' : WORD[kind] + ' check answered "' + code + '" (stubbed).', nextStep: { label, action }, tookMs: 150, ...(ok ? { version: '1.0.0' } : {}) };
}

// ---- what each button is: the table the matrix judges against. Anything not here fails as "unclassified button". ----
type Cls = 'editor' | 'editor-or-password' | 'check' | 'note' | 'toggle' | 'copy-note' | 'focus-pw' | 'whole' | 'card-note';
export const PICK_BUTTONS = {
  'data-picker-all': 'all',
  'data-picker-none': 'none',
  'data-picker-reset': 'reset',
  'data-picker-undo': 'undo',
  'data-record-save': 'save',
  'data-record-discard': 'discard',
  'data-record-anyway': 'anyway',
  'data-record-keep': 'keep',
  'data-record-retry': 'retry'
} as const;

export function classify(key: string): Cls | null {
  if (key === 'set-it') return 'editor';
  if (key === 'step:open-wizard-login') return 'editor-or-password';
  if (['step:edit', 'step:open-wizard-server', 'step:open-wizard-security', 'step:open-wizard-database', 'step:change-saved'].includes(key)) return 'editor';
  if (key.startsWith('card-action:') || key.startsWith('card-change:')) return 'editor';
  if (key === 'check' || key === 'step:retry' || key === 'pw-submit') return 'check';
  if (key === 'step:focus-pw') return 'focus-pw';
  if (key === 'step:copy-fix-script' || key === 'step:ask-server-admin') return 'note';
  if (key === 'help-copy') return 'copy-note';
  if (key.startsWith('card-whole:')) return 'whole';
  if (key.startsWith('card-note:')) return 'card-note';
  if (key.startsWith('toggle:') || key === 'help-how') return 'toggle';
  return null;
}

// ---- arranging the page ----
export async function patchBlackbox(page: Page, patch: (j: any) => void) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    patch(j);
    await route.fulfill({ response: res, json: j });
  });
}
export const savedSql = [{ id: 'sql-saved-1', label: 'Orders SQL', server: 'sql-b.example.com', host: 'sql-b.example.com', port: 1433 }];
export const savedMongo = [{ id: 'mongo-saved-1', label: 'Orders Mongo', uri: 'mongodb://mongo-b.example.com:27017', hasCredentials: true }];

/** Routes for one cell. `set` false is "Not set up as the page shows it"; true is a set-up database whose check answer is `reason`. */
export async function arrange(page: Page, box: Box, o: { reason?: string; set: boolean; asked: any[] }) {
  if (o.reason) {
    await page.route('**/api/blackbox/check-connection', async (route) => {
      const body = route.request().postDataJSON();
      o.asked.push(body);
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(answer(o.reason!, body.kind as Kind)) });
    });
  }
  if (box.thisPc) {
    await patchBlackbox(page, (j) => {
      if (j.thisPc) Object.assign(j.thisPc, o.set ? { sqlInstalled: true } : { sqlInstalled: false, redisState: 'not-installed', mongoState: 'not-installed' });
      else if ('installed' in j) j.sqlInstalled = o.set;
    });
  }
  await page.route('**/api/sql-connections', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(o.set && !box.thisPc ? savedSql : []) }));
  await page.route('**/api/connections/recent', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(o.set && !box.thisPc ? savedMongo : []) }));
}

/** An "other server" row asks which saved connection or which Redis address to use. Pick or type it so that a press of Check can go. */
async function completeRow(row: Locator, box: Box, kind: Kind) {
  if (box.thisPc) return;
  if (kind === 'redis') {
    await row.getByLabel('Server', { exact: true }).fill('redis-b.example.com');
    await row.getByLabel('Port', { exact: true }).fill('6379');
  } else {
    const sel = row.locator('select');
    if (await sel.count()) await sel.selectOption(kind === 'sql' ? 'sql-saved-1' : 'mongo-saved-1');
  }
}

export async function freshStart(page: Page, startUrl: string) {
  await page.goto('about:blank');
  await page.goto(startUrl);
  await expect(page.getByRole('button', { name: 'Blackbox', exact: true })).toBeVisible();
}

export async function openStatus(page: Page, name: string): Promise<Locator> {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'Blackbox' });
  await drawer.getByRole('button', { name: 'Open status: ' + name }).click();
  const pop = page.locator('dialog.pop[open]').getByRole('region', { name: new RegExp('^' + name + '\\b') });
  await expect(pop.getByRole('heading', { name: 'Connections' })).toBeVisible();
  return pop;
}

export const sticker = (scope: Locator) => scope.locator('[data-check-state]').first();

/** Tags every button, link and role=button inside `scope` with data-bbmx and returns its key. Keys come from stable attributes. */
export async function tagKeys(scope: Locator, picker = false): Promise<string[]> {
  return scope.evaluate((el, { picker, pickButtons }) => {
    const selector = 'button, a[href], [role="button"]' + (picker ? ', summary' : '');
    const keys: string[] = [];
    let i = 0;
    for (const b of Array.from(el.querySelectorAll<HTMLElement>(selector))) {
      if (!b.checkVisibility({ checkVisibilityCSS: true }) || b.getClientRects().length === 0) continue;
      const d = b.dataset;
      const text = (b.textContent || '').trim().replace(/\s+/g, ' ');
      const hook = picker ? Object.keys(pickButtons).find((attr) => b.hasAttribute(attr)) : undefined;
      const fold = picker && b.matches('summary') ? b.parentElement : null;
      const key = hook ? pickButtons[hook as keyof typeof pickButtons]
        : fold === el ? 'record-fold'
        : fold?.matches('details[data-figures]') ? 'figures'
        : d.checkBtn !== undefined ? 'check'
        : d.checkEdit ? 'step:edit'
        : d.checkStep ? 'step:' + d.checkStep
        : d.setIt !== undefined ? 'set-it'
        : d.helpToggle ? 'help-how'
        : d.helpCopy ? 'help-copy'
        : d.cardAction ? 'card-action:' + d.cardAction
        : d.cardChange ? 'card-change:' + d.cardChange
        : d.cardWhole ? 'card-whole:' + d.cardWhole
        : d.cardNote ? 'card-note:' + d.cardNote
        : b.closest('form.pwd') ? 'pw-submit'
        : b.getAttribute('aria-expanded') !== null ? 'toggle:' + text
        : 'text:' + text;
      b.setAttribute('data-bbmx', String(i++));
      keys.push(key);
    }
    return keys;
  }, { picker, pickButtons: PICK_BUTTONS });
}

interface Snap { editor: boolean; top: boolean; covered: string[]; inputs: string[]; closeBtn: boolean; popUp: boolean; drawers: number; servers: boolean; hash: string; others: string[]; passwordBox: boolean }
export function snapshot(page: Page, kind: Kind, row?: Locator): Promise<Snap> {
  void row;
  return page.evaluate((k) => {
    const vis = (e: Element | null): boolean => !!e && e.getClientRects().length > 0 && getComputedStyle(e).visibility !== 'hidden' && (e as HTMLElement).offsetWidth > 0;
    const all = Array.from(document.querySelectorAll('[data-fix-editor]')).filter(vis);
    const ed = all.find((e) => e.getAttribute('data-fix-editor') === k) ?? null;
    const name = (e: Element) => e.tagName.toLowerCase() + (e.className && typeof e.className === 'string' ? '.' + e.className.trim().split(/\s+/).join('.') : '');
    let top = false;
    let covered: string[] = [];
    let inputs: string[] = [];
    let closeBtn = false;
    if (ed) {
      const r = ed.getBoundingClientRect();
      const stack = document.elementsFromPoint(r.left + r.width / 2, r.top + r.height / 2);
      const at = stack.findIndex((e) => ed.contains(e));
      top = at === 0;
      covered = (at === -1 ? stack : stack.slice(0, at)).slice(0, 4).map(name);
      inputs = Array.from(ed.querySelectorAll<HTMLInputElement>('input:not([type=hidden]), select, textarea')).filter(vis).map((i) => (i.labels?.[0]?.textContent || i.getAttribute('aria-label') || i.placeholder || i.name || i.type).trim());
      closeBtn = Array.from(ed.querySelectorAll<HTMLElement>('button')).filter(vis).some((b) => /^(close|cancel)\b/i.test(((b.getAttribute('aria-label') || '') + ' ' + (b.textContent || '')).trim()));
    }
    return {
      editor: !!ed, top, covered, inputs, closeBtn,
      popUp: vis(document.querySelector('[data-connections]')),
      drawers: Array.from(document.querySelectorAll('.drawer-scrim, .connections-drawer')).filter(vis).length,
      servers: vis(document.querySelector('.servers-page')),
      hash: location.hash,
      others: all.map((e) => e.getAttribute('data-fix-editor') || '').filter((a) => a !== k),
      passwordBox: Array.from(document.querySelectorAll('input[type=password]')).some(vis)
    };
  }, kind);
}

/** Waits (up to `ms`) until the editor shows, then reads the page. */
async function afterPress(page: Page, kind: Kind, ms: number): Promise<Snap> {
  await page.waitForFunction((k) => {
    const e = document.querySelector('[data-fix-editor="' + k + '"]');
    return !!e && e.getClientRects().length > 0;
  }, kind, { timeout: ms }).catch(() => undefined);
  return snapshot(page, kind);
}

interface Ctx { editors0: string[]; page: Page; label: string; kind: Kind; hash0: string; drawers0: number; popWasUp: boolean; asked: any[]; startUrl: string }

export function commonProblems(s: Snap, c: Ctx): string[] {
  const p: string[] = [];
  if (s.servers) p.push('went to the Servers screen');
  if (s.hash !== c.hash0) p.push('the URL hash changed from "' + c.hash0 + '" to "' + s.hash + '"');
  // A drawer that holds the editor, with the editor on top at its own centre, is the editor's frame; a drawer without a top editor is the bug (a list behind the pop-up).
  if (s.drawers > c.drawers0 && !(s.editor && s.top)) p.push('a drawer opened (' + (s.drawers - c.drawers0) + ' more .drawer-scrim/.connections-drawer visible) - it sits behind the status pop-up');
  if (c.popWasUp && !s.popUp) p.push('the status pop-up is gone (it was replaced, not kept underneath)');
  return p;
}

export function editorProblems(s: Snap, c: Ctx): string[] {
  const p = commonProblems(s, c);
  if (!s.editor) { p.push('no [data-fix-editor="' + c.kind + '"] opened within ' + EDITOR_WAIT + ' ms'); return p; }
  // A form that was already on the row before the press (the inline Redis Server/Port of another server) has nothing to close; the press must leave it in view.
  const inline = c.editors0.includes(c.kind);
  if (!s.top) p.push('the editor is not on top at its own centre; covered by ' + s.covered.join(' > '));
  // SQL Server on this PC is checked with the recorder's own Windows login: there is no server or port to type, so only a real input (the probe level) is asked for.
  const noHost = c.kind === 'sql' && new RegExp('^(this PC/|card/sql/)').test(c.label);
  if (noHost) { if (s.inputs.length < 1) p.push('the editor has no input at all'); }
  else if (s.inputs.length < 2) p.push('the editor has ' + s.inputs.length + ' input(s) (' + s.inputs.join(', ') + '), needs host/server and port at least');
  else {
    if (!s.inputs.some((l) => /server|host|address|string|uri/i.test(l))) p.push('no server/host field among: ' + s.inputs.join(', '));
    // Redis has its own Port box. SQL Server and MongoDB take the port inside the server name or connection address, so only Redis is held to a separate Port box.
    if (c.kind === 'redis' && !s.inputs.some((l) => /port/i.test(l))) p.push('no port field among: ' + s.inputs.join(', '));
  }
  if (!s.closeBtn && !inline) p.push('the editor has no visible Close or Cancel button');
  const newOthers = s.others.filter((o) => !c.editors0.includes(o));
  if (newOthers.length) p.push('other editors are open too: ' + newOthers.join(', '));
  return p;
}

/** Presses the key (a tagged element) and returns the problems found in the place it led to. */
async function pressAndJudge(page: Page, scope: Locator, row: Locator, key: string, idx: number, c: Ctx): Promise<string[]> {
  const cls = classify(key);
  if (!cls) return ['unclassified button "' + key + '" - add it to classify() in bb-click-matrix-lib.ts with what it must do'];
  const before = row === scope ? '' : '';
  void before;
  const stateWord = (await sticker(row).count()) ? ((await sticker(row).textContent()) || '').trim() : '';
  const asked0 = c.asked.length;
  // A guided tour opens by itself over a card that needs a fix and takes the pointer; the owner would press Skip tour first, so the matrix does too.
  const skipTour = page.getByRole('button', { name: 'Skip tour' });
  if (await skipTour.isVisible().catch(() => false)) await skipTour.click({ timeout: 2000 }).catch(() => undefined);
  const target = scope.locator('[data-bbmx="' + idx + '"]');
  if (await target.isDisabled()) {
    // The check button waits out a short lock after a check ([data-check-lock]); a disabled button is fine when the row says why, and nothing may be pressed.
    const why = (await row.locator('[data-check-lock]').count()) > 0 || !!(await target.getAttribute('aria-describedby')) || !!(await target.getAttribute('title'));
    return why ? [] : ['the button is disabled and the row does not say why'];
  }
  // The tour can open a moment after the card renders, so it may appear between the first look and the press: if the press is blocked, skip it and press again.
  await target.click({ timeout: 2500 }).catch(async (e) => {
    if (!(await skipTour.isVisible().catch(() => false))) throw e;
    await skipTour.click({ timeout: 2000 }).catch(() => undefined);
    await target.click({ timeout: 5000 });
  });

  if (cls === 'editor' || cls === 'editor-or-password') {
    let s = await afterPress(page, c.kind, EDITOR_WAIT);
    if (cls === 'editor-or-password' && !s.editor) {
      const p = commonProblems(s, c);
      if (!s.passwordBox) p.push('neither the editor nor a password box opened');
      return p;
    }
    const problems = editorProblems(s, c);
    if (s.editor && s.closeBtn && !c.editors0.includes(c.kind)) {
      // Close returns to the pop-up with the check state kept.
      const ed = page.locator('[data-fix-editor="' + c.kind + '"]:visible');
      await ed.getByRole('button', { name: /^(close|cancel)/i }).first().click().catch(() => undefined);
      s = await snapshot(page, c.kind);
      if (s.editor) problems.push('Close did not close the editor');
      else if (!s.popUp) problems.push('after Close the status pop-up is not showing');
      else if (stateWord && ((await sticker(row).textContent().catch(() => '')) || '').trim() !== stateWord) problems.push('after Close the check state changed from "' + stateWord + '"');
      // Escape returns too: press the same key again, then Escape.
      if (!s.editor && s.popUp) {
        await scope.locator('[data-bbmx="' + idx + '"]').click({ timeout: 3000 }).catch(() => undefined);
        await afterPress(page, c.kind, EDITOR_WAIT);
        await page.keyboard.press('Escape');
        s = await snapshot(page, c.kind);
        if (s.editor) problems.push('Escape did not close the editor');
        else if (!s.popUp) problems.push('after Escape the status pop-up is not showing (Escape closed more than the editor)');
      }
    }
    return problems;
  }

  // Change the whole connection (BBCK-11): opens its own form over the pop-up; Back and Escape both return to the card with the check state kept.
  if (cls === 'whole') {
    const form = page.locator('[data-whole-form="' + c.kind + '"]:visible');
    const problems: string[] = [];
    if (!(await form.first().waitFor({ state: 'visible', timeout: EDITOR_WAIT }).then(() => true, () => false))) return ['the whole-connection form [data-whole-form="' + c.kind + '"] did not open'];
    if (!(await page.locator('[data-whole-back]:visible').count())) problems.push('the whole-connection form has no visible Back button');
    await page.locator('[data-whole-back]:visible').first().click().catch(() => undefined);
    let s = await snapshot(page, c.kind);
    if (await form.count()) problems.push('Back did not close the whole-connection form');
    else if (!s.popUp) problems.push('after Back the status pop-up is not showing');
    else if (stateWord && ((await sticker(row).textContent().catch(() => '')) || '').trim() !== stateWord) problems.push('after Back the check state changed from "' + stateWord + '"');
    if (!(await form.count()) && s.popUp) {
      await scope.locator('[data-bbmx="' + idx + '"]').click({ timeout: 3000 }).catch(() => undefined);
      await form.first().waitFor({ state: 'visible', timeout: EDITOR_WAIT }).catch(() => undefined);
      await page.keyboard.press('Escape');
      s = await snapshot(page, c.kind);
      if (await form.count()) problems.push('Escape did not close the whole-connection form');
      else if (!s.popUp) problems.push('after Escape the status pop-up is not showing (Escape closed more than the form)');
    }
    return problems;
  }

  // In-place buttons.
  await page.waitForTimeout(250);
  const s = await snapshot(page, c.kind);
  const problems = commonProblems(s, c);
  if (s.editor && !c.editors0.includes(c.kind)) problems.push('an editor opened for a button that should act in place');
  if (cls === 'check') {
    // A row that still asks for an address (Redis of another server) answers an empty Server with an alert and sends nothing: that is the right answer.
    await expect.poll(async () => c.asked.length > asked0 || (await row.locator('[role="alert"]').filter({ hasText: /\S/ }).count()) > 0, { timeout: 3000 }).toBe(true)
      .catch(() => problems.push('no check request was sent and the row said nothing'));
  } else if (cls === 'focus-pw') {
    if (!(await page.evaluate(() => document.activeElement instanceof HTMLInputElement && document.activeElement.type === 'password'))) problems.push('the password box did not take the focus');
  } else if (cls === 'note') {
    const note = row.locator('.dest, [role="status"]').filter({ hasText: /\S/ });
    if (!(await note.first().isVisible().catch(() => false))) problems.push('no note appeared in the row');
  } else if (cls === 'toggle') {
    const el = scope.locator('[data-bbmx="' + idx + '"]');
    if ((await el.getAttribute('aria-expanded')) !== 'true') problems.push('the toggle did not open (aria-expanded is not true)');
  } else if (cls === 'card-note') {
    // Copy a note for the server admin: a status line says it was copied, or says plainly that the copy failed.
    const said = page.locator('dialog.pop[open] [role="status"]').filter({ hasText: /^(Copied.|Could not copy)/ });
    if (!(await said.first().waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false))) problems.push('no "Copied" or "Could not copy" line after Copy a note for the server admin');
  } else if (cls === 'copy-note') {
    const note = scope.locator('[data-help-note]').first();
    await expect.poll(async () => ((await note.textContent().catch(() => '')) || '').trim(), { timeout: 3000 }).not.toBe('').catch(() => problems.push('no note after Copy the fix'));
  }
  return problems;
}

/**
 * One cell: opens the pop-up fresh for every button, so a press never starts from what the last press left. `setup` brings the pop-up to the state under test and
 * returns the scope (the row or card) whose buttons are enumerated.
 */
export async function runCell(page: Page, label: string, kind: Kind, asked: any[], setup: () => Promise<{ scope: Locator; row: Locator }>) {
  const startUrl = page.url();
  let { scope, row } = await setup();
  let keys = await tagKeys(scope);
  expect.soft(keys.length, label + ': the cell has no buttons at all').toBeGreaterThan(0);
  for (let n = 0; n < keys.length; n++) {
    if (n > 0) {
      await freshStart(page, startUrl);
      ({ scope, row } = await setup());
      keys = await tagKeys(scope);
    }
    const key = keys[n];
    const snap0 = await snapshot(page, kind);
    const ctx: Ctx = { editors0: snap0.editor ? [kind, ...snap0.others] : snap0.others, page, label, kind, hash0: snap0.hash, drawers0: snap0.drawers, popWasUp: snap0.popUp, asked, startUrl };
    const problems = await pressAndJudge(page, scope, row, key, n, ctx).catch((e) => ['the press itself failed: ' + String(e.message).split('\n').map((l: string) => l.trim()).filter((l: string) => /Timeout|intercepts|not visible|not enabled|outside|detached/.test(l)).slice(0, 4).join(' | ')]);
    expect.soft(problems, label + ' -> button "' + key + '"').toEqual([]);
  }
}

async function pressedState(row: Locator, press: boolean, kind: Kind) {
  if (!press) return;
  await row.getByRole('button', { name: /^Check (connection|again): / }).first().click();
  await expect(sticker(row)).not.toHaveText(/Not checked yet|Checking/, { timeout: 8000 });
  void kind;
}

export const keep = (title: string) => !ONLY || title.includes(ONLY);
/** A button that wrongly opens the Servers screen makes the demo answer 503 for /api/servers. The cell already reports the wrong screen, so the console line is not a second finding. */
export function matrixCell(fn: (a: { page: Page }) => Promise<void>) {
  return async ({ page, allow }: { page: Page; allow: (m: RegExp, why: string) => void }) => {
    allow(/503.*\/api\/servers/,'the demo has no saved servers; only reached when a button wrongly opens the Servers screen, which the cell reports itself');
    await fn({ page });
  };
}

export const matrixTest = LIVE ? test.skip : test;

export function* statusRows(boxes: Box[]) {
  for (const box of boxes) {
    const reasons = box.thisPc || FULL ? ['unchecked', ...ALL_REASONS] : THIN_REASONS;
    const id = box.thisPc ? 'BBMX-1a' : 'BBMX-1b';
    for (const kind of KINDS) {
      for (const reason of reasons) {
        const title = id + ': ' + box.label + ' (' + box.name + '), ' + WORD[kind] + ', ' + (reason === 'unchecked' ? 'not checked yet' : reason) + ': every button of the row';
        if (!keep(title)) continue;
        yield [title, matrixCell(async ({ page }) => {
          const asked: any[] = [];
          await arrange(page, box, { reason: reason === 'unchecked' ? 'ok' : reason, set: true, asked });
          const startUrl = page.url();
          await runCell(page, box.label + '/' + kind + '/' + reason, kind, asked, async () => {
            const pop = await openStatus(page, box.name);
            const row = pop.locator('[data-check="' + kind + '"]');
            await completeRow(row, box, kind);
            await pressedState(row, reason !== 'unchecked', kind);
            return { scope: row, row };
          });
          void startUrl;
        })] as const;
      }
    }
  }
}
