// "Let the AI agent read this" (BL-1007, prototype docs/prototypes/ai-readable-mark). UIT-AIR-*.
// The demo has no key keeper and no Windows, so the states of a real install are answered by the test.
// MOCK: every /api/ai-readable route except in UIT-AIR-01, which reads the demo's own answer. NOT run here: the Windows prompt, the
// elevated helper, the key keeper and a real MongoDB.
import { test, expect, type Page } from '../support/fixtures';

const DBS = Array.from({ length: 36 }, (_, i) => `audit_db_${String(i + 1).padStart(2, '0')}`);
const catalog = { databases: DBS.map((database, i) => ({ database, collections: i === 35 ? [] : ['api_audit'] })) };
const on = { id: 'pay', label: 'Audit cluster (live)', user: 'audit_reader', fingerprint: 'a'.repeat(64), status: 'on', databases: DBS.slice(0, 3), collection: 'api_audit', reads: ['analyze', 'coverage'], markedAt: '2026-11-17T14:02:00Z', change: 3 };
const off = { id: 'ord', label: 'Orders audit (live)', user: 'orders_read', fingerprint: 'b'.repeat(64), status: 'off' };
const stale = { ...on, id: 'bil', label: 'Billing audit (UK)', status: 'stale', databases: ['billing'] };
const orphan = { id: 'gone', label: '', status: 'orphan', databases: ['hr'], collection: 'audit', reads: ['stats'], markedAt: '2026-10-01T10:05:00Z', change: 2 };
const evil = { id: 'x', label: 'Test <img src=x onerror=alert(1)> \u202Egnp.exe', fingerprint: 'c'.repeat(64), status: 'off' };
const many = Array.from({ length: 37 }, (_, i) => ({ id: 'm' + i, label: `Tenant ${String(i + 1).padStart(2, '0')} audit`, fingerprint: 'd'.repeat(64), status: 'off' }));

type List = { state: string; generation: number; limit: number; connections: object[]; notForAi?: string[] };
const list = (connections: object[], state = 'ok', extra: Partial<List> = {}): List => ({ state, generation: 5, limit: 64, connections, ...extra });
const json = (body: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) });

/** Answers the routes; `change` answers a PUT or DELETE and may replace the list read afterwards. */
async function mock(page: Page, box: { list: List; catalog?: number; result?: string; after?: List; sent?: unknown }) {
  await page.route('**/api/ai-readable**', async (route) => {
    const request = route.request();
    if (request.url().endsWith('/databases')) return route.fulfill(box.catalog ? json({ error: 'Could not list the databases. Nothing changed.' }, box.catalog) : json(catalog));
    if (request.method() === 'GET') return route.fulfill(json(box.list));
    box.sent = request.method() === 'PUT' ? request.postDataJSON() : 'DELETE';
    if (box.after) box.list = box.after;
    return route.fulfill(json({ result: box.result ?? 'done' }));
  });
}

async function openPage(page: Page) {
  await page.getByRole('button', { name: 'AI access', exact: true }).click();
  await page.locator('[data-ai-readable-access]').click();
  await expect(page.getByTestId('ai-readable-page')).toBeVisible();
}
const shot = async (page: Page, name: string) => {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
    for (const theme of ['dark', 'light']) {
      await page.evaluate((t) => { document.documentElement.dataset.theme = t; }, theme);
      await page.screenshot({ path: `report/ui-shots/ai-readable-${name}-${theme}-${width}.png` });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `no sideways scroll: ${name} ${width}`).toBe(true);
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.evaluate(() => { delete document.documentElement.dataset.theme; });
};
const dialog = (page: Page) => page.locator('dialog[open]');
const sw = (page: Page, name: string) => page.getByRole('switch', { name: 'Let the AI agent read this: ' + name });

test('UIT-AIR-01: the demo says allowing is off, reached from AI access', async ({ page }) => {
  await openPage(page);
  await expect(page.getByText('Allowing is off in the demo.')).toBeVisible();
  await expect(page.getByRole('switch')).toHaveCount(0);
  await shot(page, 'demo');
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(page.getByTestId('ai-readable-page')).toHaveCount(0);
});

const BANNERS: [string, List, string][] = [
  ['down', list([], 'down'), 'The key keeper is not running'],
  ['unreadable', list([{ ...off, status: 'unk' }], 'unreadable'), 'The stored choices cannot be read'],
  ['old', list([{ ...off, status: 'unk' }], 'old'), 'Update Unravis to use this'],
  ['nokeeper', list([{ ...off, status: 'unk' }], 'nokeeper'), 'Needs the install for everyone'],
  ['busy', list([{ ...off, status: 'unk' }], 'busy'), 'Wait a few seconds'],
  ['none', list([]), 'No MongoDB connections saved'],
  ['full', list([on, off], 'ok', { limit: 1 }), '1 connections are allowed, the most possible'],
];
for (const [name, answer, words] of BANNERS) {
  test(`UIT-AIR-02 ${name}: the banner says what is wrong and no switch can be flipped`, async ({ page }) => {
    await mock(page, { list: answer });
    await openPage(page);
    await expect(page.getByText(words)).toBeVisible();
    if (name === 'full') await expect(sw(page, off.label)).toBeDisabled();
    else await expect(page.getByRole('switch')).toHaveCount(0);
    await shot(page, name);
  });
}

test('UIT-AIR-03: on, off, blocked and removed connections; details; names are plain text', async ({ page }) => {
  await mock(page, { list: list([on, off, stale, orphan, evil], 'ok', { notForAi: ['Reports SQL'] }) });
  await openPage(page);
  await expect(sw(page, on.label)).toHaveAttribute('aria-checked', 'true');
  await expect(sw(page, off.label)).toHaveAttribute('aria-checked', 'false');
  await expect(page.getByText('AI blocked: allow again')).toBeVisible();
  await expect(page.getByText('SQL Server · not for AI yet')).toBeVisible();
  await expect(page.locator('[data-testid="ai-readable-page"] img')).toHaveCount(0);
  await expect(page.getByText('Test <img src=x onerror=alert(1)>')).toBeVisible();
  await page.locator('[data-row="pay"]').getByRole('button', { name: 'Details' }).click();
  await expect(page.getByText('Allowed 17 Nov 2026, 14:02 UTC.')).toBeVisible();
  await page.getByRole('button', { name: 'What can the agent read?' }).click();
  await page.getByRole('button', { name: 'Who can change this?' }).click();
  await shot(page, 'mixed');
});

test('UIT-AIR-04: BL-1007 allow: nothing ticked, choose, ask Windows, read back', async ({ page }) => {
  const box: { list: List; after?: List; sent?: unknown } = { list: list([off]) };
  box.after = list([{ ...off, status: 'on', databases: [DBS[0], DBS[1]], collection: 'api_audit', reads: ['analyze'], markedAt: new Date().toISOString(), change: 6 }]);
  await mock(page, box);
  await openPage(page);
  await sw(page, off.label).focus();
  await page.keyboard.press('Enter');
  await expect(dialog(page).getByText('0 of 36 ticked')).toBeVisible();
  await expect(dialog(page).locator('.list input:checked')).toHaveCount(0);
  await dialog(page).getByRole('button', { name: 'Next: questions' }).click();
  await expect(dialog(page).getByText('Tick at least one database')).toBeVisible();
  const boxes = dialog(page).locator('.list input');
  await expect(boxes.nth(35)).toBeDisabled();
  await boxes.nth(0).check();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Space');
  await expect(dialog(page).getByText('2 of 36 ticked')).toBeVisible();
  await dialog(page).getByRole('button', { name: 'Paste names' }).click();
  await dialog(page).getByLabel('Database names, one per line or comma').fill('nowhere');
  await dialog(page).getByRole('button', { name: 'Tick these' }).click();
  await expect(dialog(page).getByText('Not found: nowhere.')).toBeVisible();
  await shot(page, 'pick');
  await dialog(page).getByRole('button', { name: 'Next: questions' }).click();
  await expect(dialog(page).locator('.read input:checked')).toHaveCount(0);
  await dialog(page).getByRole('button', { name: /Allow \(Windows will ask\)/ }).click();
  await expect(dialog(page).getByText('Tick at least one question')).toBeVisible();
  await dialog(page).getByText('Totals and speed, compared with before').click();
  await dialog(page).getByRole('button', { name: 'Check the names' }).click();
  await shot(page, 'ask');
  await dialog(page).getByRole('button', { name: /Allow \(Windows will ask\)/ }).click();
  await expect(dialog(page).getByRole('heading', { name: 'The AI agent can read it' })).toBeVisible();
  await expect(dialog(page).getByText('Change 6 · just now. Read back from the key keeper.')).toBeVisible();
  expect(box.sent).toEqual({ databases: [DBS[0], DBS[1]], collection: 'api_audit', reads: ['analyze'], fingerprint: 'b'.repeat(64), generation: 5 });
  await shot(page, 'done');
  await dialog(page).getByRole('button', { name: 'Done' }).click();
  await expect(sw(page, off.label)).toBeFocused();
  await expect(sw(page, off.label)).toHaveAttribute('aria-checked', 'true');
});

test('UIT-AIR-05: turning off asks Windows too, and says so', async ({ page }) => {
  const box: { list: List; after?: List; sent?: unknown } = { list: list([on]), after: list([{ ...on, status: 'off', databases: undefined }]) };
  await mock(page, box);
  await openPage(page);
  await sw(page, on.label).click();
  await expect(dialog(page).getByText('3 databases closed from its next question.')).toBeVisible();
  await shot(page, 'take');
  await dialog(page).getByRole('button', { name: /Turn off \(Windows will ask\)/ }).click();
  await expect(dialog(page).getByRole('heading', { name: 'The AI agent cannot read it' })).toBeVisible();
  expect(box.sent).toBe('DELETE');
  await dialog(page).getByRole('button', { name: 'Done' }).click();
  await expect(page.getByText('Turned off just now · change 5')).toBeVisible();
});

for (const [result, heading] of [['cancelled', 'Nothing changed'], ['failed', 'Not saved'], ['changed', 'Not saved'], ['unknown', 'Not sure it was saved'], ['done', 'Not sure it was saved']]) {
  test(`UIT-AIR-06 ${result}: nothing is shown as saved that the key keeper does not hold`, async ({ page }) => {
    await mock(page, { list: list([on]), result });
    await openPage(page);
    await sw(page, on.label).click();
    await dialog(page).getByRole('button', { name: /Turn off/ }).click();
    await expect(dialog(page).getByRole('heading', { name: heading })).toBeVisible();
    await shot(page, 'result-' + result);
    await page.keyboard.press('Escape');
    await expect(sw(page, on.label)).toBeFocused();
    await expect(sw(page, on.label)).toHaveAttribute('aria-checked', 'true');
  });
}

test('UIT-AIR-07: refused says the account cannot change it; a list that fails can be tried again', async ({ page }) => {
  const box: { list: List; result?: string; catalog?: number } = { list: list([on, off]), result: 'refused', catalog: 502 };
  test.info().annotations.push({ type: 'expected', description: 'the 502 of the failed database list' });
  (test.info() as unknown as { _allowed: RegExp[] })._allowed = [/502 \(Bad Gateway\)/];
  await mock(page, box);
  await openPage(page);
  await sw(page, off.label).click();
  await expect(dialog(page).getByText('Could not list the databases.')).toBeVisible();
  await shot(page, 'list-failed');
  box.catalog = undefined;
  await dialog(page).getByRole('button', { name: 'Try again' }).click();
  await expect(dialog(page).getByText('0 of 36 ticked')).toBeVisible();
  await page.keyboard.press('Escape');
  await sw(page, on.label).click();
  await dialog(page).getByRole('button', { name: /Turn off/ }).click();
  await expect(dialog(page).getByRole('heading', { name: 'Not saved' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByText('Your account cannot change this')).toBeVisible();
  await expect(sw(page, on.label)).toBeDisabled();
  await shot(page, 'denied');
});

test('UIT-AIR-08: forty connections can be searched and filtered', async ({ page }) => {
  await mock(page, { list: list([on, off, stale, ...many]) });
  await openPage(page);
  await page.getByRole('searchbox', { name: 'Find a connection' }).fill('Tenant 07');
  await expect(page.getByRole('switch')).toHaveCount(1);
  await page.getByRole('searchbox', { name: 'Find a connection' }).fill('');
  await page.getByRole('button', { name: 'Needs you 1' }).click();
  await expect(page.locator('.row')).toHaveCount(1);
  await shot(page, 'many');
});

test('UIT-AIR-09: when this copy can be changed without an administrator, turning off names the command that does it', async ({ page }) => {
  await mock(page, { list: list([on]), result: 'unsafe' });
  await openPage(page);
  await sw(page, on.label).click();
  await dialog(page).getByRole('button', { name: /Turn off/ }).click();
  await expect(dialog(page).getByRole('heading', { name: 'Not saved' })).toBeVisible();
  await expect(dialog(page).getByText('Run as administrator and run: unravis sources ai-readable unmark --source pay')).toBeVisible();
  await expect(dialog(page).getByText('Access is unchanged.')).toBeVisible();
});

test('UIT-AIR-10: BL-1007 the saved list of Connections marks what the AI agent can read or is blocked from', async ({ page }) => {
  // The demo asks for no marks and keeps no saved connections, so it is told to be a real install with three of them.
  await page.route('**/api/info', async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: { ...(await answer.json()), demo: false } });
  });
  await page.route('**/api/connections/recent', (route) => route.fulfill(json([on, off, stale].map((c) => ({ id: c.id, label: c.label, uri: 'mongodb://example.test', username: c.user, hasCredentials: true, databases: [], lastUsedAt: '2026-10-01T10:00:00Z' })))));
  await mock(page, { list: list([on, off, stale]) });
  await page.reload();
  await page.getByRole('button', { name: 'Go to the analysis' }).click();
  await page.getByRole('button', { name: /^Audit sources: / }).click();
  await page.getByRole('button', { name: /Manage connections/ }).click();
  const card = (label: string) => page.locator('.recent-card', { hasText: label });
  await expect(card(on.label).locator('[data-ai-mark="on"]')).toHaveText('AI can read');
  await expect(card(stale.label).locator('[data-ai-mark="stale"]')).toHaveText('AI blocked: allow again');
  await expect(card(off.label).locator('[data-ai-mark]')).toHaveCount(0);
  await shot(page, 'saved-list');
});

// BL-1007 "Turn on for this PC" (TURN-ON-DESIGN.md). NOT run here: the download, the Windows prompt and the setup program.
const justForMe = () => ({ ...list([{ ...off, status: 'unk' }], 'nokeeper'), turnOn: true });
async function turnOn(page: Page, answer: { result?: string; lost?: boolean; error?: string; never?: boolean }) {
  await mock(page, { list: justForMe() });
  let sent = 0;
  await page.route('**/api/ai-readable/turn-on', (route) => {
    sent++;
    if (answer.never) return;
    if (answer.lost) return route.abort('connectionreset');
    return route.fulfill(answer.error ? json({ error: answer.error }, 409) : json({ result: answer.result }));
  });
  await openPage(page);
  await expect(page.getByText('Not turned on for this PC')).toBeVisible();
  await expect(page.getByRole('switch')).toHaveCount(0);
  await page.getByRole('button', { name: 'Turn on for this PC' }).click();
  await expect(dialog(page).getByRole('heading', { name: 'Turn on for this PC' })).toBeVisible();
  expect(sent, 'nothing is started before the second press').toBe(0);
  return () => dialog(page).getByRole('button', { name: 'Turn on (Windows will ask)' }).click();
}

test('UIT-AIR-11: BL-1007 a just-for-me install says what turning on does, and Cancel starts nothing', async ({ page }) => {
  await turnOn(page, { result: 'done' });
  await expect(dialog(page).getByText('Cases and saved connections stay.')).toBeVisible();
  await expect(dialog(page).getByText('Everyone who signs in to this PC can use moved connections')).toBeVisible();
  await expect(dialog(page).getByText('but not read passwords')).toBeVisible();
  await expect(dialog(page).getByText('Updates will ask Windows too.')).toBeVisible();
  await expect(dialog(page).getByText('"Unknown publisher"')).toBeVisible();
  await shot(page, 'turn-ask');
  await dialog(page).getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('button', { name: 'Turn on for this PC' })).toBeFocused();
  await shot(page, 'turn-banner');
});

test('UIT-AIR-12: waiting for Windows, then Unravis goes away to open again', async ({ page }) => {
  const go = await turnOn(page, { never: true });
  await go();
  await expect(dialog(page).getByRole('heading', { name: 'Answer the Windows box' })).toBeVisible();
  await shot(page, 'turn-waiting');
});

test('UIT-AIR-13: a lost connection while turning on means it is opening again', async ({ page }) => {
  (test.info() as unknown as { _allowed: RegExp[] })._allowed = [/ERR_CONNECTION_RESET/];
  const go = await turnOn(page, { lost: true });
  await go();
  await expect(dialog(page).getByRole('heading', { name: 'Unravis is opening again' })).toBeVisible();
  await shot(page, 'turn-moving');
});

for (const [result, heading, again] of [['cancelled', 'Nothing changed', 'Ask Windows again'], ['update', 'Update Unravis first', ''], ['offline', 'Download failed', 'Try again'],
  ['nosetup', 'Not possible from this version', ''], ['blocked', 'Something needs fixing first', 'Try again'], ['failed', 'Not turned on', 'Try again'], ['partly', 'Setup stopped halfway', 'Try again']]) {
  test(`UIT-AIR-14 ${result}: says how turning on ended and what to do`, async ({ page }) => {
    const go = await turnOn(page, { result });
    await go();
    await expect(dialog(page).getByRole('heading', { name: heading })).toBeVisible();
    if (again) await expect(dialog(page).getByRole('button', { name: again })).toBeVisible();
    else await expect(dialog(page).getByRole('button')).toHaveCount(1);
    await shot(page, 'turn-' + result);
  });
}

test('UIT-AIR-15: a person\'s own copy beside the installed one locks the switches and offers the move', async ({ page }) => {
  await mock(page, { list: { ...list([on, off]), turnOn: true } });
  await openPage(page);
  await expect(page.getByText('This is your own copy of Unravis')).toBeVisible();
  await expect(sw(page, on.label)).toBeDisabled();
  await expect(page.getByRole('button', { name: 'Turn on for this PC' })).toBeVisible();
  await shot(page, 'turn-own-copy');
});
