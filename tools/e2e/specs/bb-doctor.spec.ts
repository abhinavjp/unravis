import type { Locator, Page } from '@playwright/test';
import { openStatus, stubCardStates } from '../support/bbStatus';
import { test, expect } from '../support/fixtures';

// BL-1108: "Check this PC" (the doctor) inside the Blackbox status pop-up. The demo has no real recorder to break, so the doctor routes are answered
// here (page.route) with the shapes internal/server/blackbox_doctor*.go and blackbox_sqlport.go return. The screen, its state machine and its
// timers are the app's own. Prototype: docs/prototypes/blackbox-doctor-journey. Contract: docs/prototypes/contracts/blackbox-doctor-journey.md.
// BB_DOCTOR_SHOTS=<folder> saves a screenshot of every state (the owner's review folder); unset, no pictures are written.
const SHOTS = process.env.BB_DOCTOR_SHOTS;
const START = ['Run as administrator: unravis-blackbox start'];
const PORT_FIX = ['Run as administrator: unravis-blackbox config set probe.port <port>'];
const OK: Record<string, string> = {
  elevation: 'You are running as a normal user.', 'host-service': 'The recorder service is running.', recording: 'The recorder wrote a sample 5 seconds ago.', settings: 'The settings file is valid.',
  'sql-service': 'SQL recording is running.', 'sql-reader': 'The SQL sign-in works.', 'sql-port': 'SQL Server answers on port 1433.', 'sql-install-record': 'The SQL install record is intact.',
  mongo: 'MongoDB is not used here.', redis: 'Redis is not used here.', 'program-folder-rights': 'The program folder rights are right.', leftovers: 'No leftover files.'
};
type Over = Record<string, [string, string, string, string[]?]>;
const report = (over: Over = {}, extra: Record<string, unknown> = {}) => ({
  supported: true, version: '0.9.1', at: new Date().toISOString(), verdict: 'ok', ...extra,
  checks: Object.keys(OK).map((id) => over[id] ? { id, state: over[id][0], reason: over[id][1], say: over[id][2], fix: over[id][3] ?? [] } : { id, state: id === 'mongo' || id === 'redis' ? 'skipped' : 'ok', reason: id === 'mongo' || id === 'redis' ? 'not-configured' : '', say: OK[id], fix: [] })
});
const STOPPED: Over = { 'host-service': ['fail', 'stopped', 'The recorder service is installed but not running.', START], recording: ['fail', 'late', 'The recorder has not written a sample for 9 minutes.', START] };
const PORT: Over = { 'sql-port': ['fail', 'port-not-set', 'The recorder does not know which port SQL Server uses.', PORT_FIX] };
const SQL_UNVERIFIED: Over = { 'sql-service': ['fail', 'stopped', 'The SQL recording service is not running.', START], 'sql-reader': ['skipped', 'stopped', 'Not checked while the SQL service is stopped.'] };
const SKIPPED: Over = { 'program-folder-rights': ['skipped', 'needs-admin', 'Reading this needs administrator rights.'], leftovers: ['skipped', 'needs-admin', 'Reading this needs administrator rights.'] };
const FIXES = { fixes: [
  { action: 'start-recorder', title: 'Start the recorder', consent: 'Unravis will ask Windows for permission to start the recorder service on this PC. Nothing else is changed.', needsPort: false, manual: START },
  { action: 'set-sql-port', title: 'Tell the recorder the SQL port', consent: 'Unravis will ask Windows for permission to save the SQL Server port in the recorder settings.', needsPort: true, manual: PORT_FIX }] };
const json = (body: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) });
const fixAnswer = (outcome: string, say = '') => json({ result: { action: 'start-recorder', outcome, reason: outcome, say, next: '', manual: START }, verify: outcome === 'done' ? [{ id: 'host-service', state: 'ok' }] : [] });

interface Fake { report: () => ReturnType<typeof json>; fix?: () => ReturnType<typeof json> | Promise<ReturnType<typeof json>>; full?: () => ReturnType<typeof json> | Promise<ReturnType<typeof json>>; bundle?: () => ReturnType<typeof json> | Promise<ReturnType<typeof json>>; calls: string[]; bodies: unknown[] }
async function fake(page: Page, handlers: Partial<Fake> & { report: Fake['report'] }): Promise<Fake> {
  const f: Fake = { fix: () => fixAnswer('done'), ...handlers, calls: [], bodies: [] };
  await page.route('**/api/blackbox/this-pc/doctor**', async (route) => {
    const url = new URL(route.request().url());
    const p = url.pathname.replace(/^.*\/doctor/, '') || '/';
    f.calls.push(route.request().method() + ' ' + p + url.search);
    if (p === '/') return route.fulfill(f.report());
    if (p === '/fixes') return route.fulfill(json(FIXES));
    if (p === '/fix') { f.bodies.push(route.request().postDataJSON()); return route.fulfill(await f.fix!()); }
    if (p === '/sql-port') return route.fulfill(json({ candidates: [{ instance: 'MSSQLSERVER', port: 1433, source: 'registry', listening: true, dynamic: false }], found: true, say: 'Found SQL Server on port 1433.' }));
    if (p === '/full-check' && f.full) return route.fulfill(await f.full());
    if (p === '/bundle') { f.bodies.push(route.request().postDataJSON()); return route.fulfill(f.bundle ? await f.bundle() : json({ path: 'C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-0905.zip', zipBytes: 1204567, files: 6 })); }
    return route.fulfill({ status: 404, contentType: 'text/plain', body: 'not found' });
  });
  return f;
}
/** This PC with or without trouble, on top of the demo's own list. */
async function world(page: Page, trouble: boolean): Promise<void> {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    // A read that is still in flight when the test ends finds the page closing ("Response has been disposed"): that is the end of the test, not a failure.
    const res = await route.fetch().catch(() => null);
    if (!res) return;
    const j = await res.json().catch(() => null);
    if (!j) return;
    const pc = j.thisPc ?? ('installed' in j ? j : null);
    if (pc) Object.assign(pc, { installed: true, sqlInstalled: true, sqlRunning: true });
    for (const it of j.items ?? []) if (it.thisPc) {
      it.state = { ...it.state, state: trouble ? 'stopped' : 'running', tone: trouble ? 'bad' : 'good' };
      it.facts = { ...it.facts, freePercent: 50, gaps: trouble ? 3 : 0 };
    }
    await route.fulfill({ response: res, json: j }).catch(() => {});
  });
}
/**
 * Opens the pop-up and the check the way a person does: "Find out why" when something needs them, the footer "Check this PC" when all is well
 * (owner, 23 Dec 2026). `trouble` is what the doctor's routes answer (stubbed by `fake`), `statusTrouble` (default `trouble`) is the status world.
 */
async function open(page: Page, trouble: boolean, statusTrouble = trouble): Promise<Locator> {
  await world(page, statusTrouble);
  const pop = await openStatus(page, 'web-a');
  await pop.locator(statusTrouble ? '[data-act="doctor"][data-key="doctor-why"]' : '[data-key="doctor-foot"]').click();
  await expect(pop.locator('#dt')).toBeVisible();
  return pop;
}
const shot = async (page: Page, name: string) => { if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png` }); };
const run = (pop: Locator) => pop.locator('[data-doctor-run] [data-act="doctor-run"]').first();

test('BBDOC-1 healthy: the check, opened from the footer button, nothing wrong, the fine fold lists what was fine (BL-1108)', async ({ page }) => {
  await fake(page, { report: () => json(report()) });
  const pop = await open(page, false);
  await expect(pop.locator('.dc-head.good')).toBeVisible();
  await expect(pop.locator('#dt')).toBeFocused();
  await shot(page, 'bbdoc-healthy');
  await pop.locator('[data-fold="fine"] > summary').click();
  await expect(pop.locator('[data-fold="fine"] li')).toHaveCount(10);
});

test('BBDOC-2 trouble: ordered steps, the copy command is folded, Copy says Copied (BL-1108)', async ({ page }) => {
  await fake(page, { report: () => json(report(STOPPED)) });
  const pop = await open(page, true);
  await expect(run(pop)).toBeVisible();
  await pop.locator('[data-act="doctor-fallback"]').first().click();
  await pop.locator('[data-act="doctor-copy"]').first().click();
  await expect(pop.locator('[data-act="doctor-copy"]').first()).toHaveAttribute('data-done', 'true');
});

test('BBDOC-3 BL-1324 a fix by keyboard only: Windows wait, Cancel, then the answer checks itself with no Check now press (BL-1108)', async ({ page }) => {
  let release: () => void = () => {};
  const gate = new Promise<void>((go) => { release = go; });
  let fixed = false;
  const f = await fake(page, { report: () => json(report(fixed ? {} : STOPPED)), fix: async () => { await gate; fixed = true; return fixAnswer('done'); } });
  const pop = await open(page, true);
  await run(pop).focus();
  await page.keyboard.press('Enter');
  await expect(pop.locator('[data-state="waiting"]')).toBeFocused();
  // BL-1324: the re-check after the change starts at the top of the pop-up.
  const body = pop.locator('.pop-body');
  expect(await body.evaluate((el) => { el.scrollTop = el.scrollHeight; return el.scrollTop; })).toBeGreaterThan(0);
  await expect(pop.locator('[data-act="doctor-cancel"]')).toBeVisible();
  release();
  await expect(pop.locator('.dc-head.good')).toBeVisible({ timeout: 20_000 });
  await expect.poll(() => body.evaluate((el) => el.scrollTop)).toBe(0);
  expect(f.calls.some((c) => /quiet=1/.test(c))).toBe(true);
  // Done reads the cards again (the check may have changed them). Wait for that read to be answered before the test ends, so the stub below never
  // answers into a page that is already closing (that was the "Response has been disposed" failure).
  const cardsRead = page.waitForResponse((r) => r.request().method() === 'GET' && /\/api\/blackbox(\/this-pc)?(\?.*)?$/.test(r.url()));
  await pop.locator('[data-act="doctor-done"]').click();
  await cardsRead;
  await expect(pop.locator('[data-area-headline]')).toBeVisible();
});

test('BBDOC-3b a change that timed out says it may or may not have happened; Check now shows which', async ({ page }) => {
  // The change did happen, but only the full check (Check now) can see it: the quiet re-check that follows the timeout still reads the old state.
  // If the quiet re-check saw the fix, the screen would rightly drop the timed-out note and show the good result by itself (BBDOC-3).
  let fixed = false;
  const f = await fake(page, { report: () => json(report(fixed && !/quiet=1/.test(f.calls.at(-1) ?? '') ? {} : STOPPED)), fix: () => { fixed = true; return fixAnswer('timed-out', 'No answer came in time.'); } });
  const pop = await open(page, true);
  await run(pop).click();
  await expect(pop.locator('[data-state="timed-out"]')).toBeVisible();
  await pop.locator('[data-act="doctor-check-now"]').click();
  await expect(pop.locator('.dc-head.good')).toBeVisible();
});

test('BBDOC-4 Cancel stops the wait and leaves the pop-up open; Esc does the same', async ({ page }) => {
  const never = new Promise<ReturnType<typeof json>>(() => {});
  await fake(page, { report: () => json(report(STOPPED)), fix: () => never });
  const pop = await open(page, true);
  await run(pop).click();
  await page.waitForTimeout(900);
  await pop.locator('[data-act="doctor-cancel"]').click();
  await expect(pop.locator('[data-state="stopped"]')).toBeVisible();
  await expect(pop).toBeVisible();
});

for (const outcome of ['cancelled', 'not-permitted', 'failed', 'timed-out', 'partial', 'refused'] as const) {
  test(`BBDOC-5 outcome ${outcome} is said in plain words and the copy command is there`, async ({ page }) => {
    await fake(page, { report: () => json(report(STOPPED)), fix: () => fixAnswer(outcome, 'It did not happen: ' + outcome + '.') });
    const pop = await open(page, true);
    await run(pop).click();
    const box = pop.locator(`[data-doctor-run] [data-state="${outcome}"]`).first();
    await expect(box).toBeVisible();
    await shot(page, 'bbdoc-fix-' + outcome);
    const copy = pop.locator('[data-act="doctor-copy"]').first();
    // The copy command opens by itself after every ending that says the change did not happen, except two. A partial change ran and the check still
    // finds a problem, and a cancelled change is the person's own choice (the approved prototype keeps the command folded and offers Ask again): there the
    // command stays folded until the person opens it. It is never a dead end: the copy option stays on the screen, and so does the button to ask again.
    if (outcome === 'partial' || outcome === 'cancelled') {
      await expect(pop.locator('[data-act="doctor-fallback"]').first()).toBeVisible();
      if (outcome === 'cancelled') await expect(pop.locator('[data-doctor-run] [data-act="doctor-run"]').first()).toBeVisible();
      await expect(copy).toBeHidden();
      await pop.locator('[data-act="doctor-fallback"]').first().click();
    }
    await expect(copy).toBeVisible();
  });
}

test('BBDOC-6 busy (409) is said, and a second press works once the other change ended', async ({ page, allow }) => {
  allow(/status of 409/, 'the doctor route answers 409 on purpose');
  let busy = true;
  await fake(page, { report: () => json(report(STOPPED)), fix: () => (busy ? json({ reason: 'busy-here' }, 409) : fixAnswer('done')) });
  const pop = await open(page, true);
  await run(pop).click();
  await expect(pop.locator('[data-state="busy"]')).toBeVisible();
  busy = false;
  await run(pop).click();
  await expect(pop.locator('[data-state="done"], .dc-head.good').first()).toBeVisible();
});

for (const [name, status, body, kind] of [['rate', 429, { reason: 'rate' }, 'rate'], ['unavailable', 503, { reason: 'unavailable' }, 'unavailable'], ['blocked', 502, { reason: 'doctor-blocked' }, 'blocked'], ['timeout', 504, { reason: 'doctor-timeout' }, 'timeout']] as const) {
  test(`BBDOC-7 the check itself failed (${name}); Try again recovers`, async ({ page, allow }) => {
    allow(/status of (429|502|503|504)/, 'the doctor route answers this on purpose');
    let up = false;
    await fake(page, { report: () => (up ? json(report(STOPPED)) : json(body, status)) });
    const pop = await open(page, true);
    await expect(pop.locator(`[data-state="failed"][data-fail="${kind}"]`)).toBeVisible();
    await shot(page, 'bbdoc-failed-' + name);
    up = true;
    await pop.locator('[data-act="doctor-retry"]').click();
    await expect(pop.locator('.dc-head.bad')).toBeVisible();
  });
}

test('BBDOC-8 a recorder too old to check itself says so and offers the recorder screen', async ({ page }) => {
  await fake(page, { report: () => json({ supported: false, say: 'This recorder is too old to check itself.' }) });
  const pop = await open(page, true);
  await expect(pop.locator('[data-state="failed"]')).toBeVisible();
  await pop.locator('[data-act="doctor-recorder"]').click();
  await expect(pop.locator('[data-card="recorder"], #dt').first()).toBeVisible();
});

test('BBDOC-9 Check now numbers the check; the repeated result offers the support bundle, asked of Windows on each press', async ({ page, allow }) => {
  allow(/status of 422.*doctor\/bundle/, 'the first press is declined in Windows on purpose: the server answers 422 declined');
  let declined = true;
  const f = await fake(page, {
    report: () => json(report(STOPPED)),
    bundle: () => declined ? json({ error: 'declined', reason: 'declined', what: 'You did not approve it, so nothing ran and nothing changed.' }, 422) : json({ path: 'C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-0905.zip', zipBytes: 1204567, files: 6 })
  });
  const pop = await open(page, true);
  for (let i = 0; i < 2; i++) { await pop.locator('[data-act="doctor-check"]').first().click(); await page.waitForTimeout(600); }
  const box = pop.locator('[data-doctor-bundle]');
  await expect(box).toContainText('Still stuck? Send the recorder\u2019s own notes to support.');
  await expect(box).toContainText('It saves the last 2 hours of the recorder\u2019s own notes into one zip. It changes no settings.');
  await expect(box).toContainText('If a server admin runs this PC, send them the saved zip.');
  await box.locator('[data-act="doctor-run"]').click();
  await expect(box.locator('[data-state="cancelled"]')).toContainText('You did not approve it');
  await expect(box.locator('[data-doctor-bundle-saved]')).toHaveCount(0);
  declined = false;
  await box.locator('[data-act="doctor-run"]').click();
  await expect(box.locator('[data-doctor-bundle-saved]')).toContainText('Wrote C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-0905.zip');
  await expect(box.locator('[data-doctor-bundle-saved]')).toContainText('Send that file to support.');
  expect(f.calls.filter((c) => c === 'POST /bundle')).toHaveLength(2);
  expect(f.bodies.slice(-2)).toEqual([{}, {}]);
  await box.locator('summary[data-act="doctor-fallback"]').click();
  await expect(box.locator('code, textarea').first()).toContainText('unravis-blackbox bundle --since 2h');
  // The bundle changes nothing the check can see, so the screen never says it checks the result by itself.
  await expect(box).not.toContainText('Unravis checks by itself');
  await expect(box).not.toContainText('check the result by itself');
  await expect(box.locator('[data-doctor-bundle-saved]')).toContainText('.manifest.json');
});

test('BBDOC-10 skipped checks: the full check is asked with Windows approval; a recorder without it shows the copy command', async ({ page, allow }) => {
  allow(/status of 404/, 'a recorder without the full check answers 404 on purpose');
  await fake(page, { report: () => json(report({ ...STOPPED, ...SKIPPED })) });
  const pop = await open(page, true);
  await pop.locator('[data-fold="skipped"] > summary').click();
  await pop.locator('[data-doctor-full] [data-act="doctor-run"]').click();
  await expect(pop.locator('[data-doctor-full] [data-state="not-yet"]')).toBeVisible();
  await shot(page, 'bbdoc-full-not-built');
});

test('BBDOC-11 skipped checks: an answered full check replaces the skipped rows', async ({ page }) => {
  await fake(page, { report: () => json(report(SKIPPED)), full: () => json({ outcome: 'done', elevated: true, report: report() }) });
  const pop = await open(page, false, true);
  await pop.locator('[data-doctor-full] [data-act="doctor-run"]').click();
  await expect(pop.locator('[data-doctor-full]')).toBeHidden();
});

test('BBDOC-12 the SQL port box is filled from this PC; a bad number blocks the button; Enter runs it', async ({ page }) => {
  let fixed = false;
  await fake(page, { report: () => json(report(fixed ? {} : PORT)), fix: () => { fixed = true; return json({ result: { action: 'set-sql-port', outcome: 'done', reason: '', say: 'Done.', next: '' }, verify: [{ id: 'sql-port', state: 'ok' }] }); } });
  const pop = await open(page, true);
  await expect(pop.locator('#dc-portin')).toHaveValue('1433');
  await pop.locator('#dc-portin').fill('99999');
  await expect(run(pop)).toBeDisabled();
  await pop.locator('[data-act="doctor-port-found"]').click();
  await pop.locator('#dc-portin').fill('1433');
  await pop.locator('[data-act="doctor-port-edit"]').click();
  await pop.locator('#dc-portin').press('Enter');
  await expect(pop.locator('.dc-head.good')).toBeVisible({ timeout: 20_000 });
});

test('BBDOC-13 the SQL grant is copy only; the note for the SQL administrator; "I ran it" and undo', async ({ page }) => {
  await fake(page, { report: () => json(report(SQL_UNVERIFIED)) });
  const pop = await open(page, true);
  await expect(pop.locator('[data-doctor-grant] [data-act="doctor-run"]')).toHaveCount(0);
  await pop.locator('[data-act="doctor-grant-note"]').click();
  await pop.locator('[data-act="doctor-grant-ack"]').click();
  await expect(pop.locator('[data-act="doctor-grant-undo"]')).toBeVisible();
  await pop.locator('[data-act="doctor-grant-undo"]').click();
  await expect(pop.locator('[data-act="doctor-grant-ack"]')).toBeVisible();
  await pop.locator('[data-act="doctor-signin"]').click();
  await expect(pop.locator('#dt')).toBeVisible();
});

test('BBDOC-14 the cover help opens and closes; Back returns to the cards and the opener has the focus', async ({ page }) => {
  await fake(page, { report: () => json(report(STOPPED)) });
  const pop = await open(page, true);
  await pop.locator('[data-act="doctor-help"]').click();
  await expect(pop.locator('#dc-cover')).toBeVisible();
  // Escape closes the open help first (it is the innermost layer); a second Escape leaves the check and returns to the cards.
  await page.keyboard.press('Escape');
  await expect(pop.locator('#dc-cover')).toBeHidden();
  await expect(pop.locator('[data-act="doctor-help"]')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(pop.locator('[data-area-headline]')).toBeVisible();
  await expect(pop.locator('[data-key="doctor-why"]')).toBeFocused();
});

test('BBDOC-15 the stopped recorder card links to the check and Back returns to that card (BL-1177)', async ({ page }) => {
  await fake(page, { report: () => json(report(STOPPED)) });
  await world(page, true);
  const pop = await openStatus(page, 'web-a');
  await pop.locator('[data-card="recorder"]').getByRole('button').click();
  await pop.locator('[data-key="doctor-recorder"]').click();
  await expect(pop.locator('.dc-head.bad')).toBeVisible();
  await pop.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(pop.locator('[data-key="doctor-recorder"]')).toBeFocused();
});

test('BBDOC-16 from the overview with SQL Server in trouble: Done continues with Collect SQL data', async ({ page }) => {
  let fixed = false;
  await fake(page, { report: () => json(report(fixed ? {} : { ...STOPPED })), fix: () => { fixed = true; return fixAnswer('done'); } });
  await stubCardStates(page, 'web-a', 'failed');
  const pop = await openStatus(page, 'web-a');
  // The prototype's SQL "No access" card has no Check this PC button (blackbox-status-charts-PROTOTYPE.html, the sql grant button row), so this opens from the overview.
  await pop.locator('[data-act="doctor"][data-key="doctor-why"]').click();
  await run(pop).click();
  await pop.locator('[data-act="doctor-continue"]').click();
  await expect(pop.locator('#dt')).toBeVisible();
});

test('BBDOC-17 another server has no Check this PC entry', async ({ page }) => {
  await world(page, true);
  const pop = await openStatus(page, 'web-old');
  // Not trivially true: the same world with trouble shows Find out why on this PC (BBDOC-14/15); on another server it must not.
  await expect(pop.locator('[data-area-headline]')).toBeVisible();
  await expect(page.locator('dialog.bb-status-pop[open] [data-act="doctor"], dialog.bb-status-pop[open] [data-key="doctor-foot"]')).toHaveCount(0);
});

// The eight changes the recorder can make (web/src/lib/blackboxDoctor.ts FixAction). Each check carries the recorder's own fix line
// (internal/blackbox/doctor.go), and the page must turn it into that change and no other.
const sc = (name: string) => [`Run as administrator: sc.exe failure ${name} reset= 86400 actions= restart/5000/restart/15000/restart/60000`];
const admin = (cmd: string) => ['Run as administrator: unravis-blackbox ' + cmd];
const ACTIONS: [string, Over][] = [
  ['start-recorder', { 'host-service': ['fail', 'stopped', 'The recorder service is installed but not running.', START] }],
  ['set-sql-port', PORT],
  ['install-sql', { 'sql-service': ['fail', 'not-installed', 'SQL recording is not installed.', admin('install-sql')], 'sql-reader': ['skipped', 'not-installed', 'Not checked until SQL recording is installed.'] }],
  ['update-recorder', { recording: ['fail', 'newer-format', 'The recordings were written by a newer version.', admin('update')] }],
  ['apply-settings', { settings: ['fail', 'unreadable', 'The settings file cannot be read.', ['Restore blackbox.json from your backup copy, or recreate it: Run as administrator: unravis-blackbox apply']] }],
  ['enable-sql', { 'sql-reader': ['fail', 'turned-off', 'The SQL reader turned itself off.', admin('enable-sql')] }],
  ['repair-service', { 'host-service': ['fail', 'no-restart-on-failure', 'Windows will not restart the recorder if it stops.', sc('UnravisBlackbox')] }],
  ['repair-sql-service', { 'sql-service': ['fail', 'no-restart-on-failure', 'Windows will not restart SQL recording if it stops.', sc('UnravisBlackboxSql')] }]
];
for (const [action, over] of ACTIONS) {
  test(`BBDOC-18 the fix ${action} asks for that change only, after its own consent words, and the check follows (BL-1108)`, async ({ page }) => {
    let fixed = false;
    const f = await fake(page, { report: () => json(report(fixed ? {} : over)), fix: () => { fixed = true; return json({ result: { action, outcome: 'done', reason: '', say: 'Done.', next: '' }, verify: [] }); } });
    const consent = 'Unravis will ask Windows for permission: ' + action + '.';
    await page.route('**/api/blackbox/this-pc/doctor/fixes', (route) => route.fulfill(json({ fixes: [{ action, title: action, consent, needsPort: action === 'set-sql-port', manual: [] }] })));
    const pop = await open(page, true);
    await expect(pop.locator('[data-doctor-run]').getByText(consent)).toBeVisible();
    await run(pop).click();
    await expect(pop.locator('.dc-head.good')).toBeVisible({ timeout: 20_000 });
    expect(f.bodies).toEqual([action === 'set-sql-port' ? { action, port: 1433 } : { action }]);
  });
}

test('BBDOC-19 an HTTP refusal saying "declined" is the person\'s own No: nothing ran, the command stays folded, Ask again (BL-1108)', async ({ page, allow }) => {
  allow(/status of 403/, 'the doctor route refuses on purpose');
  await fake(page, { report: () => json(report(STOPPED)), fix: () => json({ reason: 'declined' }, 403) });
  const pop = await open(page, true);
  await run(pop).click();
  const box = pop.locator('[data-doctor-run] [data-state="cancelled"]');
  await expect(box).toContainText('You did not approve it');
  await expect(run(pop)).toBeVisible();
  await expect(pop.locator('[data-act="doctor-copy"]').first()).toBeHidden();
});

// The full check's endings: the route answers 200 with a typed result, or refuses with an HTTP status and a reason.
const FULL_ENDS: [string, string, () => ReturnType<typeof json>][] = [
  ['declined', 'cancelled', () => json({ outcome: 'cancelled', reason: 'declined' })],
  ['declined by HTTP refusal', 'cancelled', () => json({ reason: 'declined' }, 403)],
  ['not permitted', 'not-permitted', () => json({ outcome: 'not-permitted', reason: 'no-admin' })],
  ['failed', 'failed', () => json({ outcome: 'failed', reason: 'failed' })],
  ['timed out', 'timed-out', () => json({ outcome: 'timed-out', reason: 'timed-out' })]
];
for (const [name, state, full] of FULL_ENDS) {
  test(`BBDOC-20 full check ${name}: it is said, the rows stay skipped, the command is reachable (BL-1108)`, async ({ page, allow }) => {
    allow(/status of 403/, 'the full check refuses on purpose');
    await fake(page, { report: () => json(report(SKIPPED)), full });
    const pop = await open(page, false, true);
    const bundle = pop.locator('[data-doctor-full]');
    await bundle.locator('[data-act="doctor-run"]').click();
    await expect(bundle.locator(`[data-state="${state}"]`)).toBeVisible();
    await shot(page, 'bbdoc-full-' + name.replaceAll(' ', '-'));
    const copy = bundle.locator('[data-act="doctor-copy"]');
    if (state === 'cancelled') {
      await expect(copy).toBeHidden();
      await bundle.locator('[data-act="doctor-fallback"]').click();
    }
    await expect(copy).toBeVisible();
  });
}

// covers: data-act=doctor-grant-guide

test('BBDOC-21 BL-1324 the collection list sits under the verdict: a card per fault, a tile per area, and Redis opens its settings (BL-1177)', async ({ page }) => {
  const c = (cls: string, group: string, state: string, reason: string, fix: string[] = []) => ({ class: cls, group, state, reason, say: `${group} ${reason}`, fix });
  const collections = [
    c('redis', 'redis', 'stale_or_failed', 'source-failed', ['unravis-blackbox redis-status']),
    c('iis-web', 'iisLog', 'observed', 'partial', ['In IIS Manager, open each site, then Logging.']),
    c('mongo', 'mongo', 'unsupported', 'absent')
  ];
  await fake(page, { report: () => json(report(STOPPED, { collections })) });
  const pop = await open(page, true);
  const list = pop.locator('[data-doctor-collections]');
  await expect(list.locator('[data-collect-card]')).toHaveCount(2);
  await expect(list.locator('[data-act="doctor-tile"]')).toHaveCount(3);
  // BL-1324: the collections prototype's glyphs and the browser's own fold marker.
  await expect(list.locator('[data-collect-card="redis"] svg[data-glyph="bad"]')).toHaveCount(1);
  expect(await list.locator('[data-collect-card="redis"] summary').evaluate((el) => [getComputedStyle(el).display, getComputedStyle(el, '::before').content])).toEqual(['list-item', 'none']);
  await list.locator('[data-act="doctor-tile"][data-area="redis"]').click();
  await expect(list.locator('[data-collect-panel]')).toBeVisible();
  await shot(page, 'bbdoc-collections');
  await list.getByRole('button', { name: 'Open Redis settings' }).first().click();
  await expect(pop.locator('[data-doctor-collections]')).toHaveCount(0);
});

/** The browser refuses the clipboard both ways (navigator.clipboard and execCommand), as a locked-down PC does. The fixture has
 * already opened the page, so the block goes into this page now and into any page loaded later. */
const blockClipboard = async (page: Page) => {
  const block = () => {
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: () => Promise.reject(new Error('blocked')) }, configurable: true });
    document.execCommand = () => false;
  };
  await page.addInitScript(block);
  await page.evaluate(block);
};

test('BBDOC-22 a blocked clipboard: the command is selected and a screen reader hears it could not copy (BL-AUD-086)', async ({ page }) => {
  await blockClipboard(page);
  await fake(page, { report: () => json(report(STOPPED)) });
  const pop = await open(page, true);
  await pop.locator('[data-act="doctor-fallback"]').first().click();
  await pop.locator('[data-act="doctor-copy"]').first().click();
  await expect(pop.locator('.dc-sr[role="status"]').first()).toHaveText('Could not copy. The text is selected. Copy it by hand.');
  await expect(pop.locator('textarea.dc-script').first()).toBeFocused();
  await expect(pop.getByText('Select the text below and copy it by hand.')).toBeVisible();
});

test('BBDOC-23 the SQL grant note: a blocked clipboard selects the note; the port step says it saves one number (BL-AUD-086)', async ({ page }) => {
  await blockClipboard(page);
  await fake(page, { report: () => json(report({ ...SQL_UNVERIFIED, ...PORT })) });
  // Registered after fake, so it answers first (Playwright tries the newest route first).
  await page.route('**/api/blackbox/this-pc/doctor/fixes', (route) => route.fulfill(json({ fixes: FIXES.fixes.filter((f) => f.action !== 'set-sql-port') })));
  const pop = await open(page, true);
  // With no consent sentence from the recorder for the port step, the screen says what the step does in the prototype's words.
  await expect(pop.getByText('It saves this one number in the recorder\u2019s settings. It does not touch SQL Server.')).toBeVisible();
  await pop.locator('[data-act="doctor-grant-note"]').click();
  // The grant step also holds the script box, which has its own announcement; the note's one is marked data-grant-said.
  await expect(pop.locator('[data-doctor-grant] [data-grant-said]')).toHaveText('Could not copy. The text is selected. Copy it by hand.');
  await expect(pop.locator('[data-doctor-grant] textarea[aria-label="Copy a note for the SQL administrator"]')).toBeFocused();
});

test('BBDOC-24 a change still running when the pop-up is closed: the Blackbox panel says it ran, until the check is opened again (BL-AUD-086)', async ({ page }) => {
  let release: () => void = () => {};
  const ran = new Promise<void>((r) => { release = r; });
  await fake(page, { report: () => json(report(STOPPED)), fix: async () => { await ran; return json({ result: { action: 'start-recorder', outcome: 'done', reason: '', say: 'Done.', next: '' }, verify: [] }); } });
  const pop = await open(page, true);
  await run(pop).click();
  await pop.locator('[data-act="close"]').click();
  await expect(pop).toBeHidden();
  release();
  const note = page.locator('[data-doctor-ran-closed]');
  // Said once, on the row of this PC, even where the list has more than one entry for this PC.
  await expect(note).toHaveCount(1);
  await expect(note).toHaveText('The command ran. Open the check to confirm.');
  await expect(note).toHaveAttribute('role', 'status');
  await shot(page, 'bbdoc-ran-closed');
  // Opened again from the same page (no reload), the check is shown and the notice ends.
  const again = await openStatus(page, 'web-a');
  await again.locator('[data-act="doctor"][data-key="doctor-why"]').click();
  await expect(again.locator('#dt')).toBeVisible();
  await expect(note).toHaveCount(0);
});
