import { test, expect } from '../support/fixtures';
import { TYPED, openArea, openStatus, stubWorld, wholeDialog } from '../support/bbStatus';
import type { Locator, Page } from '@playwright/test';

// HOTFIX-TRUST (BL-1208), the journey the owner hit on a real server: SQL on another computer (not this PC), "My own SQL login", Encrypt Mandatory,
// "Trust server certificate" ticked, Start recording. The app said "Tick Trust server certificate" although it was ticked: the tick is for this PC only
// (BBC-06), so it was never sent, and the fixed sentence of the server asked for it anyway. Answers are stubbed on the demo lane: the SQL test route answers
// a certificate failure with the old fixed sentence and its code, and the requests are recorded to prove what was sent.
const OLD_GO = 'The server\'s certificate is not trusted. Tick "Trust server certificate" for a server you know, or install its certificate.';
const REMOTE = 'bg-srv-ext-30';

interface Sent { server: string; trustServerCertificate: boolean; encrypt: string; savedId?: string }

async function stubCertificateFailure(page: Page): Promise<Sent[]> {
  const sent: Sent[] = [];
  await page.route('**/api/sql-connections/test', async (route) => {
    sent.push(route.request().postDataJSON());
    await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ error: OLD_GO, code: 'certificate' }) });
  });
  return sent;
}


const ASK = '**/api/blackbox/this-pc/sql/this-pc';
/** The server's own answer to "is this typed server this PC?", as the real route gives it: the typed names it knows (own address, alias) are yes. */
async function stubThisPcAnswer(page: Page, yes: string[], opts: { delayMs?: number; status?: number } = {}): Promise<string[]> {
  const asked: string[] = [];
  await page.route(ASK, async (route) => {
    const server = (route.request().postDataJSON() as { server: string }).server;
    asked.push(server);
    if (opts.delayMs) await new Promise((r) => setTimeout(r, opts.delayMs));
    if (opts.status && opts.status >= 400) { await route.fulfill({ status: opts.status, contentType: 'application/json', body: JSON.stringify({ error: 'stand-in failure' }) }); return; }
    await route.fulfill({ json: { thisPc: yes.includes(server) } });
  });
  return asked;
}

async function openSqlForm(page: Page): Promise<Locator> {
  const pop = await openStatus(page, 'web-a');
  await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
  return wholeDialog(page, 'sql');
}

async function fillLogin(dlg: Locator, server: string): Promise<void> {
  await dlg.getByLabel('Server name').fill(server);
  await dlg.getByLabel('Authentication').selectOption('sql');
  await dlg.getByLabel('User name').fill('reader');
  await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
  await dlg.locator('#f-more summary').click();
}

/** The words of a result without its lead (Test only says Failed, Start recording says Not saved) and without the time it was checked. */
const words = (text: string | null): string => (text ?? '').replace(/\s+/g, ' ').replace(/^\s*(Failed|Not saved)\.\s*/, '').replace(/\s*Checked .*$/, '').trim();

/** Test only, then Start recording: what each says, in this order. */
async function bothButtons(dlg: Locator): Promise<[string, string]> {
  // Each button leads its result with its own word (Start recording: Not saved, Test only: Failed), so the result being read is the one just asked for.
  await dlg.locator('[data-key="save"]').click();
  await expect(dlg.locator('#res .result.bad')).toContainText(/Not saved/);
  const start = words(await dlg.locator('#res .result.bad').textContent());
  await dlg.locator('[data-key="test"]').click();
  await expect(dlg.locator('#res .result.bad')).toContainText(/^\s*Failed/);
  const tested = words(await dlg.locator('#res .result.bad').textContent());
  return [tested, start];
}

test.describe('1440 px', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('BL-1208 HOTFIX-TRUST another computer, SQL login, Encrypt Mandatory: no tick to make, the failure says to install the certificate, never to tick (Test only and Start recording agree)', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, REMOTE);
    await expect(dlg.getByLabel('Encrypt')).toHaveValue('mandatory');
    // The tick is not offered for another computer: a note stands in its place.
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
    await expect(dlg.locator('#f-trust-note')).toContainText('works only for SQL Server on this PC');
    await expect(dlg.locator('#f-trust-note')).toContainText('install');
    const [tested, started] = await bothButtons(dlg);
    expect(tested).toBe(started);
    expect(tested).not.toMatch(/\btick\b/i);
    expect(tested).toMatch(/install/i);
    expect(tested).toMatch(/this PC/);
    expect(tested).not.toContain(OLD_GO);
    expect(sent.length).toBeGreaterThanOrEqual(2);
    for (const s of sent) { expect(s.server).toBe(REMOTE); expect(s.trustServerCertificate).toBe(false); expect(s.encrypt).toBe('mandatory'); }
  });

  test('BL-1208 HOTFIX-TRUST a tick made while the server was this PC is put back off, and not shown, when the server becomes another computer', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, '.');
    await dlg.locator('#f-trust').check();
    await expect(dlg.locator('#f-trust')).toBeChecked();
    await dlg.getByLabel('Server name').fill(REMOTE);
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
    await expect(dlg.locator('#f-trust-note')).toBeVisible();
    // Back to this PC: the box is back, and off (the tick is the person's choice each time).
    await dlg.getByLabel('Server name').fill('localhost');
    await expect(dlg.locator('#f-trust')).not.toBeChecked();
    await dlg.getByLabel('Server name').fill(REMOTE);
    const [tested, started] = await bothButtons(dlg);
    expect(tested).toBe(started);
    expect(tested).not.toMatch(/\btick\b/i);
    expect(sent.every((s) => s.trustServerCertificate === false)).toBe(true);
  });

  test('BL-1208 HOTFIX-TRUST a saved connection that holds the tick for another computer comes up with no tick, no box, and is worded for another computer', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    // The stand-in saved connection is "saved-db" with the tick stored (the Sources screen can save one; the app refuses to use it as it is).
    await page.route('**/api/sql-connections', (route) => route.request().method() !== 'GET' ? route.fallback() : route.fulfill({ json: [{ id: 'e2e-sql-0', label: 'Saved db', server: 'saved-db', host: 'saved-db', port: 1433, auth: 'sql', username: 'saved_ro', database: '', encrypt: 'mandatory', trustServerCertificate: true, hasPassword: true, savedAt: '2026-11-27T09:00:00Z' }] }));
    const dlg = await openSqlForm(page);
    await dlg.getByLabel('Use a saved connection').selectOption({ label: 'Saved db (password saved)' });
    await expect(dlg.getByLabel('Server name')).toHaveValue('saved-db');
    // It is a new connection on the same server (the saved one cannot be used as it is), and the note says the saved password is not used.
    await expect(dlg.getByLabel('Use a saved connection')).toHaveValue('');
    await expect(dlg.locator('#h-f-pick')).toContainText('This is now a new connection.');
    await expect(dlg.locator('#h-f-pw')).toContainText('The saved password is not used.');
    await dlg.locator('#f-more summary').click();
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
    await expect(dlg.locator('#f-trust-note')).toBeVisible();
    await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
    const [tested, started] = await bothButtons(dlg);
    expect(tested).toBe(started);
    expect(tested).not.toMatch(/\btick\b/i);
    expect(tested).toMatch(/install/i);
    expect(sent.every((s) => s.trustServerCertificate === false)).toBe(true);
  });

  test('BL-1208 HOTFIX-TRUST this PC: with the box off the failure says to tick it, with the box on it never asks for the tick again, and the tick is sent', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, 'localhost');
    await expect(dlg.locator('#f-trust')).toBeVisible();
    await expect(dlg.locator('#f-trust')).not.toBeChecked();
    await expect(dlg.locator('#f-trust-note')).toHaveCount(0);
    const [offTested, offStarted] = await bothButtons(dlg);
    expect(offTested).toBe(offStarted);
    expect(offTested).toMatch(/Tick "Trust server certificate"/);
    await dlg.locator('#f-trust').check();
    sent.length = 0;
    const [onTested, onStarted] = await bothButtons(dlg);
    expect(onTested).toBe(onStarted);
    expect(onTested).not.toMatch(/\btick\b/i);
    expect(onTested).toMatch(/still failed/);
    expect(sent.length).toBeGreaterThanOrEqual(2);
    expect(sent.every((s) => s.trustServerCertificate === true)).toBe(true);
  });
  test('BL-1208 HOTFIX-TRUST (real server) this PC reached by its own IP address: the box shows once the server says so, the tick sticks and is sent, and the failure never asks for it again', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    const asked = await stubThisPcAnswer(page, ['192.168.4.2,1655', 'sql-alias'], { delayMs: 2200 });
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, '192.168.4.2,1655');
    // While the server has not answered the form is never blank: it shows what the page rule says right now (another computer: the note, no box).
    await expect(dlg.locator('#f-trust-note')).toBeVisible({ timeout: 300 });
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
    // The answer says this PC: the box takes the note's place and what was typed stays.
    await expect(dlg.locator('#f-trust')).toBeVisible();
    await expect(dlg.locator('#f-trust-note')).toHaveCount(0);
    await expect(dlg.getByLabel('Server name')).toHaveValue('192.168.4.2,1655');
    expect(asked).toEqual(['192.168.4.2,1655']);
    await dlg.locator('#f-trust').check();
    await expect(dlg.locator('#f-trust')).toBeChecked();
    const [tested, started] = await bothButtons(dlg);
    expect(tested).toBe(started);
    expect(tested).not.toMatch(/\btick\b/i);
    expect(tested).toMatch(/still failed/);
    expect(sent.length).toBeGreaterThanOrEqual(2);
    for (const x of sent) { expect(x.server).toBe('192.168.4.2,1655'); expect(x.trustServerCertificate).toBe(true); expect(x.encrypt).toBe('mandatory'); }
    // A name that points only here (an alias) is the same: asked once, answered yes.
    await dlg.getByLabel('Server name').fill('sql-alias');
    await expect(dlg.locator('#f-trust')).toBeVisible();
    await expect(dlg.locator('#f-trust')).not.toBeChecked();
    await dlg.locator('#f-trust').check();
    sent.length = 0;
    const [aTested, aStarted] = await bothButtons(dlg);
    expect(aTested).toBe(aStarted);
    expect(aTested).not.toMatch(/\btick\b/i);
    expect(sent.every((x) => x.server === 'sql-alias' && x.trustServerCertificate === true)).toBe(true);
  });

  test('BL-1208 HOTFIX-TRUST (real server) a slow answer never blanks the form: the note shows at once, stays when the answer is no or fails, and the box never appears by itself', async ({ page, allow }) => {
    allow(/status of (4|5)\d\d.*this-pc/, 'the stubbed failing this-PC answer');
    await stubWorld(page, 'sql', {});
    const asked = await stubThisPcAnswer(page, [], { delayMs: 2200 });
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, '192.168.4.9');
    await expect(dlg.locator('#f-trust-note')).toBeVisible({ timeout: 300 });
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
    await expect.poll(() => asked.length, { timeout: 4000 }).toBe(1);
    // The answer comes back no: the same note, still no box, no flicker through an empty state.
    await page.waitForTimeout(2800);
    await expect(dlg.locator('#f-trust-note')).toBeVisible();
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
  });

  test('BL-1208 HOTFIX-TRUST (real server) a Test only pressed before the server has answered runs at once, and the certificate failure that follows is worded from the answer', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    await stubThisPcAnswer(page, ['192.168.4.2'], { delayMs: 500 });
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, '192.168.4.2');
    await dlg.locator('[data-key="test"]').click();
    // The press shows its busy state at once while the answer is awaited (a check that waited silently looked like a press that did nothing), and a second press starts no second check.
    await expect(dlg.locator('[data-key="test"]')).toHaveText(/Checking/, { timeout: 300 });
    await expect(dlg.locator('#res .result.bad')).toBeVisible();
    const said = words(await dlg.locator('#res .result.bad').textContent());
    // The box is there and not ticked, so the failure may ask for it: the server said this PC before the failure was worded, not another computer.
    expect(said).toMatch(/Tick "Trust server certificate"/);
    expect(said).not.toMatch(/another computer|only for SQL Server on this PC/);
    expect(sent.every((x) => x.trustServerCertificate === false)).toBe(true);
  });

  for (const status of [200, 500]) test(`HOTFIX-TRUST (real server) the server ${status === 200 ? 'answers no' : 'does not answer (500)'}: another computer, never this PC, and never the words of a tick that cannot be made`, async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    allow(/status of 500.*this-pc[/]sql[/]this-pc/, 'the stubbed failure of the this-PC question the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    const sent = await stubCertificateFailure(page);
    await stubThisPcAnswer(page, [], { status });
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, '192.168.4.2');
    await expect(dlg.locator('#f-trust-note')).toBeVisible();
    await expect(dlg.locator('#f-trust')).toHaveCount(0);
    const [tested, started] = await bothButtons(dlg);
    expect(tested).toBe(started);
    expect(tested).not.toMatch(/\btick\b/i);
    expect(tested).toMatch(/install/i);
    expect(sent.length).toBeGreaterThanOrEqual(2);
    expect(sent.every((x) => x.trustServerCertificate === false)).toBe(true);
  });
  test('BL-1208 HOTFIX-TRUST (real server) a name the server is slow to look up never holds a check: Test only answers at once, and a certificate failure waits at most about 1.5 s for the this-PC answer', async ({ page, allow }) => {
    allow(/status of 400.*sql-connections[/]test/, 'the stubbed certificate failure the flow is meant to handle');
    await stubWorld(page, 'sql', {});
    // The question takes 4 s (an unknown name can take that long to look up); the check itself answers at once.
    await stubThisPcAnswer(page, [], { delayMs: 4000 });
    const sent = await stubCertificateFailure(page);
    const dlg = await openSqlForm(page);
    await fillLogin(dlg, 'sql01');
    let t0 = Date.now();
    await dlg.locator('[data-key="test"]').click();
    await expect(dlg.locator('#res .result.bad')).toBeVisible({ timeout: 6000 });
    const certMs = Date.now() - t0;
    // The certificate failure is the one that needs the answer: it waits for the cap (1.5 s), not for the 4 s, and says the careful thing (another computer).
    expect(certMs).toBeLessThan(3000);
    expect(certMs).toBeGreaterThan(300);
    expect(words(await dlg.locator('#res .result.bad').textContent())).toMatch(/install/i);
    expect(sent.length).toBeGreaterThanOrEqual(1);
    t0 = Date.now();
    await dlg.locator('[data-key="test"]').click();
    await expect(dlg.locator('#res .result.bad')).toContainText(/^\s*Failed/);
    expect(Date.now() - t0).toBeLessThan(1000);
  });
});
