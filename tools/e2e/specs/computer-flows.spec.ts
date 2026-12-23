// One "computer" (a host: name, time zone, role) is created, picked or changed in several places. This file walks each place with names that
// real servers use (a hyphen, a dot, a leading digit, capitals) and with a name that is already taken, and says what each place does.
// The map of places and every difference is in docs/ui/computer-flows-audit.md. All of this runs against the demo app only (the demo has the
// real routes and importers; what the live data path adds is listed in the audit). Each test starts from the same one-computer list.
//   HOSTFLOW-01  The server's rules for a computer list (what it accepts, what it refuses, the reason it gives, and what a save from an older list does).
//   HOSTFLOW-10  Two tabs: the second saved in between, so the first is refused with the reload/review/save words and keeps what was typed.
//   HOSTFLOW-11  A wizard save and a page save that interleave both land: the refused one re-reads the list and adds its own computer.
//   HOSTFLOW-02  New-case wizard, last step: "Add a computer..." saves names with a hyphen, a dot, a leading digit and capitals.
//   HOSTFLOW-03  The same place: a taken name (any letter case) is refused in words, and a second computer added later keeps the first.
//   HOSTFLOW-04  New-case wizard, result table: "Add {name} and try again" adds the computer the file names, the file is then read.
//   HOSTFLOW-05  Add files popup, Check step: the fix card adds a computer with each kind of name.
//   HOSTFLOW-06  Add files popup: "Add all N servers", and a computer added from a card is then known to the next file.
//   HOSTFLOW-12  Wizard "Add all": a computer that cannot be saved is named (BL-CF-06).
//   HOSTFLOW-13  One computer name rule: another name of a listed computer is the same computer (BL-CF-08).
//   HOSTFLOW-07  A Redis server log asks for a computer and its time zone, in the Add files popup and in the New case wizard (BL-CF-02).
//   HOSTFLOW-08  Sources list: the time zone of a computer is changed later, twice, and a bad zone is refused in words.
//   HOSTFLOW-09  A failed save explains why in the popup and in the wizard.
import { test, expect, type Locator, type Page } from '../support/fixtures';
import { goHome, openCase, filesTile } from '../support/ui';
import { createCase, ensureHost, importFile, putHostList, HOST, type ApiFn } from '../support/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const FILES = join(__dirname, '..', 'fixtures', 'files');
const HTTPERR = join(FILES, 'httperr1.log');
const W3C_TEXT = readFileSync(join(FILES, 'u_ex261020.log'), 'utf8');

/** Names real servers carry: a hyphen, a dot, a leading digit, capitals. Synthetic. */
const NAMES = {
  hyphen: 'WEB-02',
  dot: 'app.prod.example',
  digit: '01-web',
  upper: 'BG-SRV-UK-01'
} as const;

type Host = { label: string; tz?: string; role?: string };
const hostsOf = async (api: ApiFn) => (await api('GET', '/api/hosts')).json.hosts as Host[];
const labelsOf = async (api: ApiFn) => (await hostsOf(api)).map((h) => h.label);
// A save carries the revision of the list it read, as the route now requires.
const putHosts = (api: ApiFn, hosts: Host[]) => putHostList(api, hosts as unknown as Array<Record<string, unknown>>);
/** A save with no precondition, or with one that is not the exact strong tag of the list that was read. */
const putHostsRaw = (api: ApiFn, hosts: Host[], ifMatch?: string) => api('PUT', '/api/hosts', { version: 1, hosts }, undefined, ifMatch === undefined ? {} : { headers: { 'If-Match': ifMatch } });

/** A second tab, signed in like any other, that saves the computer list through the app's own route. */
async function openTab(page: Page, demo: { base: string; token: string }): Promise<Page> {
  const tab = await page.context().newPage();
  await tab.goto(demo.base + '/#t=' + demo.token);
  // The tab is up and the start screen is reachable by clicking, as in the first tab.
  await goHome(tab);
  return tab;
}

/** What one tab adds: it reads the list, then sends that revision back with its own computer on the end. Answers the status. */
async function addFromTab(tab: Page, label: string): Promise<number> {
  return tab.evaluate(async (name) => {
    const headers: Record<string, string> = { 'X-Audit-Token': sessionStorage.getItem('unravis.session') ?? '', 'Content-Type': 'application/json' };
    const read = await fetch('/api/hosts', { headers });
    const list = (await read.json()).hosts as Array<Record<string, unknown>>;
    const saved = await fetch('/api/hosts', { method: 'PUT', headers: { ...headers, 'If-Match': read.headers.get('ETag') ?? '' }, body: JSON.stringify({ version: 1, hosts: [...list, { label: name, role: 'iis', tz: 'UTC' }] }) });
    return saved.status;
  }, label);
}

/** A W3C log written by `server`. Different `tag` gives different bytes, so two files are never the same file. */
const w3c = (server: string, tag = '') => W3C_TEXT.replace(/\bWEB-A\b/g, server).replace(/\/api\//g, '/api/' + tag);
const iisFile = (name: string, server: string) => ({ name, mimeType: 'text/plain', buffer: Buffer.from(w3c(server, name.replace(/\W/g, ''))) });

// Every test begins with the same list: one computer, WEB-A (the demo's import host), with a zone.
test.beforeEach(async ({ api }) => {
  expect((await putHosts(api, [{ label: 'WEB-A', role: 'iis', tz: 'UTC' }])).status).toBe(200);
});

// ---------------------------------------------------------------- the server's rules

test('HOSTFLOW-01: the server takes names with a hyphen, a dot, a digit first and capitals, says why it refuses the rest, and refuses a save made from an older list', async ({ api, allow }) => {
  allow(/400/, 'a list the server refuses on purpose');
  // Accepted: each shape of name, with and without a zone and a role.
  const good: Host[] = [
    { label: NAMES.hyphen, role: 'iis', tz: 'UTC' },
    { label: NAMES.dot, tz: 'Asia/Dubai' },
    { label: NAMES.digit },
    { label: NAMES.upper, role: 'sql', tz: 'Europe/London' }
  ];
  const saved = await putHosts(api, good);
  expect(saved.status, saved.text).toBe(200);
  expect(await labelsOf(api)).toEqual(good.map((h) => h.label));

  // The server accepts Windows zone IDs too (the page is covered by HOSTFLOW-08b).
  expect((await putHosts(api, [{ label: 'WEB-W', tz: 'Arabian Standard Time' }])).status).toBe(200);

  // Refused: the answer names the field and the rule, never the value.
  const refusals: Array<[string, Host[], RegExp]> = [
    ['a space in the name', [{ label: 'WEB 02' }], /label/i],
    ['a name that starts with a dash', [{ label: '-web' }], /label/i],
    ['a name with a slash', [{ label: 'a/b' }], /label/i],
    ['the same name in another letter case', [{ label: 'WEB-02' }, { label: 'web-02' }], /label|duplicate|already/i],
    ['a zone that is not a zone', [{ label: 'WEB-02', tz: 'Not/AZone' }], /tz|zone/i],
    ['the word local as a zone', [{ label: 'WEB-02', tz: 'local' }], /tz|zone/i]
  ];
  for (const [what, hosts, reason] of refusals) {
    const refused = await putHosts(api, hosts);
    expect(refused.status, what).toBe(400);
    expect(refused.json?.error ?? refused.text, what + ': the answer has a reason').toMatch(reason);
  }
  // A refused list changes nothing.
  expect(await labelsOf(api)).toEqual(['WEB-W']);

  // The list is saved whole, and a save has to say which list it came from. An unchanged list keeps its revision.
  const read = await api('GET', '/api/hosts');
  const tag = read.headers.get('ETag') ?? '';
  expect(tag, 'the list is answered with a strong revision').toMatch(/^"[0-9a-f]{64}"$/);
  expect((await api('GET', '/api/hosts')).headers.get('ETag')).toBe(tag);

  // No revision at all: the server will not guess which list the save came from.
  const blind = await putHostsRaw(api, [{ label: 'WEB-W' }, { label: 'ADDED-FIRST' }]);
  expect(blind.status).toBe(428);
  expect(blind.json?.reason).toBe('hosts-precondition-required');

  // Anything but the one exact strong revision is refused, so no wildcard, weak or repeated tag gets through. The last one has the
  // length and the quotes of a real tag and only its bytes differ, so a check that compared lengths alone would pass it.
  for (const wrong of ['*', 'W/' + tag, 'tag', tag + ', ' + tag, '"' + 'f'.repeat(64) + '"']) {
    const refused = await putHostsRaw(api, [{ label: 'WEB-W' }, { label: 'ADDED-FIRST' }], wrong);
    expect(refused.status, wrong).toBe(412);
    expect(refused.json?.reason, wrong).toBe('hosts-stale');
  }
  expect(await labelsOf(api)).toEqual(['WEB-W']);

  // Two tabs: the second saved in between, so the first is refused and the newer list is kept.
  const second = await putHostsRaw(api, [{ label: 'WEB-W' }, { label: 'ADDED-SECOND' }], tag);
  expect(second.status, second.text).toBe(200);
  expect(second.headers.get('ETag')).toMatch(/^"[0-9a-f]{64}"$/);
  const stale = await putHostsRaw(api, [{ label: 'WEB-W' }, { label: 'ADDED-FIRST' }], tag);
  expect(stale.status).toBe(412);
  expect(stale.json?.reason).toBe('hosts-stale');
  expect(await labelsOf(api)).toEqual(['WEB-W', 'ADDED-SECOND']);
});

// ---------------------------------------------------------------- two tabs, and two writers at once

test("HOSTFLOW-10: a second tab that saved in between makes the first tab's save refused with the reload/review/save words, and the first tab keeps what was typed", async ({ page, api, demo, allow }) => {
  allow(/412/, 'a save the server refuses because another tab saved first');
  await openWizardFiles(page, 'QA Flow Two Tabs', [HTTPERR]);
  const pick = await toComputerPick(page);
  await pick.selectOption({ label: 'Add a computer…' });
  await page.getByLabel('Name of the computer').fill('TAB-ONE');

  // The second tab saves before each of the first tab's attempts, so every attempt is refused and the first tab stops.
  const second = await openTab(page, demo);
  const saved: number[] = [];
  await page.route('**/api/hosts', async (route) => {
    if (route.request().method() !== 'PUT') return route.continue();
    saved.push(await addFromTab(second, 'TAB-TWO-' + (saved.length + 1)));
    await route.continue();
  });

  await page.getByRole('button', { name: 'Save this computer' }).click();
  // The whole sentence, exactly: a screen that wrapped it in a "refused this, change it" frame would still contain the words.
  await expect(page.getByText('The computer list changed. Reload the page, review the computers, then save again. Your changes were not saved.', { exact: true })).toBeVisible();
  // The first tab keeps what was typed; nothing of its own reached the list.
  await expect(page.getByLabel('Name of the computer')).toHaveValue('TAB-ONE');
  expect(saved, 'the second tab saved before each attempt').toEqual([200, 200, 200]);
  expect(await labelsOf(api)).toEqual(['WEB-A', 'TAB-TWO-1', 'TAB-TWO-2', 'TAB-TWO-3']);
  // The second tab still starts a new case from the start screen by clicking.
  await second.getByRole('button', { name: 'Create a new case' }).click();
  await expect(second.getByText('Nothing is saved until the last step.')).toBeVisible();
});

test('HOSTFLOW-11: a wizard save and a page save that interleave both land, and the refused one re-reads the list instead of replaying an old one', async ({ page, api, demo, allow }) => {
  allow(/412/, 'a save the server refuses because another writer saved first');
  await openWizardFiles(page, 'QA Flow Interleave', [HTTPERR]);
  const pick = await toComputerPick(page);
  await pick.selectOption({ label: 'Add a computer…' });
  await page.getByLabel('Name of the computer').fill('WIZARD-ONE');

  // The page writer saves once, between the wizard's read and its save; only the first attempt is held.
  const second = await openTab(page, demo);
  let pageSave = 0;
  await page.route('**/api/hosts', async (route) => {
    if (route.request().method() !== 'PUT' || pageSave > 0) return route.continue();
    pageSave = await addFromTab(second, 'PAGE-ONE');
    await route.continue();
  });

  await page.getByRole('button', { name: 'Save this computer' }).click();
  await expect(pick).toHaveValue('WIZARD-ONE');
  expect(pageSave).toBe(200);
  // Both computers are in the list: the wizard added its own to what the page writer saved, it did not replace it.
  expect(await labelsOf(api)).toEqual(['WEB-A', 'PAGE-ONE', 'WIZARD-ONE']);
  await goHome(second);
});

// ---------------------------------------------------------------- the new-case wizard

async function openWizardFiles(page: Page, title: string, files: Array<string | { name: string; mimeType: string; buffer: Buffer }>) {
  await goHome(page);
  await page.getByRole('button', { name: 'Create a new case' }).click();
  await expect(page.getByText('Nothing is saved until the last step.')).toBeVisible();
  await page.getByLabel('Case name').fill(title);
  await page.getByRole('button', { name: 'Next' }).click();
  await expect(page.getByRole('heading', { name: 'Choose what to look at' })).toBeVisible();
  await filesTile(page).click();
  await expect(page.getByRole('heading', { name: 'Add files', level: 5 })).toBeVisible();
  await page.getByLabel('Choose files to import').setInputFiles(files as never);
}

/** Goes to the last step and opens "Change" so the pick of the computer for httperr1.log is on screen. */
async function toComputerPick(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.locator('section.hosts').getByRole('button', { name: 'Change' }).click();
  return page.getByLabel('Which computer wrote httperr1.log');
}

async function addComputer(page: Page, pick: Locator, name: string, zone = '') {
  await pick.selectOption({ label: 'Add a computer…' });
  await page.getByLabel('Name of the computer').fill(name);
  if (zone !== '') await page.getByLabel(/^Time zone of its clock/).fill(zone);
  await page.getByRole('button', { name: 'Save this computer' }).click();
}

for (const [index, [shape, name]] of Object.entries(NAMES).entries()) {
  test(`HOSTFLOW-02${'abcd'[index]}: the last step of the wizard saves the computer "${name}" (${shape}) and picks it`, async ({ page, api }) => {
    await openWizardFiles(page, 'QA Flow Wizard ' + shape, [HTTPERR]);
    const pick = await toComputerPick(page);
    await addComputer(page, pick, name);
    await expect(pick).toHaveValue(name);
    expect(await labelsOf(api)).toEqual(['WEB-A', name]);
    // The row the person sees says where the file goes now.
    await page.locator('section.hosts').getByRole('button', { name: 'Done' }).click();
    await expect(page.locator('[data-hosts-summary]')).toHaveText('1 file under ' + name + '.');
  });
}

test('HOSTFLOW-03: a name that is taken (in any letter case) is refused in words, and a computer added later keeps the one added before', async ({ page, api }) => {
  await openWizardFiles(page, 'QA Flow Wizard Taken', [HTTPERR]);
  const pick = await toComputerPick(page);

  // The list holds WEB-A. The same name in capitals or small letters is the same computer.
  for (const taken of ['WEB-A', 'web-a', 'Web-A']) {
    await pick.selectOption({ label: 'Add a computer…' });
    await page.getByLabel('Name of the computer').fill(taken);
    await page.getByRole('button', { name: 'Save this computer' }).click();
    await expect(page.getByText('A computer with that name is already in the list. Pick it from the list instead.')).toBeVisible();
    expect(await labelsOf(api)).toEqual(['WEB-A']);
  }

  // Two computers added one after the other, in the same open panel: both stay.
  await page.getByRole('button', { name: 'Cancel' }).click();
  await addComputer(page, pick, NAMES.upper, 'Europe/London');
  await expect(pick).toHaveValue(NAMES.upper);
  await addComputer(page, pick, NAMES.dot);
  await expect(pick).toHaveValue(NAMES.dot);
  const hosts = await hostsOf(api);
  expect(hosts.map((h) => h.label)).toEqual(['WEB-A', NAMES.upper, NAMES.dot]);
  expect(hosts.find((h) => h.label === NAMES.upper)?.tz).toBe('Europe/London');

  // A name the server would refuse is stopped on the page, with the reason in words, before any call.
  await pick.selectOption({ label: 'Add a computer…' });
  for (const [bad, reason] of [['', 'Give the computer a name.'], ['web 03', 'Use letters, digits, dot, dash or underscore, and start with a letter or digit.'], ['-web', 'Use letters, digits, dot, dash or underscore, and start with a letter or digit.'], ['x'.repeat(254), 'That name is too long.']] as const) {
    await page.getByLabel('Name of the computer').fill(bad);
    await page.getByRole('button', { name: 'Save this computer' }).click();
    await expect(page.getByText(reason).first()).toBeVisible();
  }
  expect((await labelsOf(api)).length).toBe(3);
});

test('HOSTFLOW-04: the result table adds the computer the file names with one button, then reads the file', async ({ page, api, allow }) => {
  allow(/500/, 'a host list that cannot be saved, on purpose');
  let block = true;
  await page.route('**/api/hosts', (route) => (block && route.request().method() === 'PUT' ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"blocked for the test"}' }) : route.continue()));
  await openWizardFiles(page, 'QA Flow Fix Button', [iisFile('u_ex261091.log', NAMES.upper)]);
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('checkbox', { name: /I confirm (this file|these files)/ }).check();
  await page.getByRole('button', { name: 'Create case' }).click();

  const line = page.getByRole('table', { name: /result for each file/i }).getByRole('row').filter({ hasText: 'u_ex261091.log' });
  await expect(line).toContainText('Rejected');
  await expect(page.getByText(NAMES.upper + ' is not on your computer list.')).toBeVisible();
  // The list could not be saved before, now it can.
  block = false;
  await page.getByRole('button', { name: 'Add ' + NAMES.upper + ' as a computer, then read u_ex261091.log again' }).click();
  await expect(line).toContainText('Used');
  expect(await labelsOf(api)).toEqual(['WEB-A', NAMES.upper]);
});

// ---------------------------------------------------------------- the Add files popup

async function openPopup(page: Page, api: ApiFn, title: string): Promise<Locator> {
  await createCase(api, title);
  await goHome(page);
  await openCase(page, title);
  await page.getByRole('button', { name: 'Add files', exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: 'Add files' });
  await expect(dialog).toBeVisible();
  return dialog;
}
const picker = (dialog: Locator) => dialog.getByLabel('Choose files to import');
const ack = (dialog: Locator) => dialog.getByRole('checkbox', { name: 'Confirm read-only' });
const importButton = (dialog: Locator, n: number) => dialog.getByRole('button', { name: `Add ${n} ${n === 1 ? 'file' : 'files'}`, exact: true });
async function runCheck(dialog: Locator) {
  await dialog.getByRole('button', { name: 'Continue' }).click();
  await expect(ack(dialog)).toBeVisible({ timeout: 30_000 });
}

for (const [index, [shape, name]] of Object.entries(NAMES).entries()) {
  test(`HOSTFLOW-05${'abcd'[index]}: the popup's fix card adds the computer "${name}" (${shape}) and accepts its file`, async ({ page, api }) => {
    const dialog = await openPopup(page, api, 'QA Flow Popup ' + shape);
    await picker(dialog).setInputFiles([iisFile('u_ex2610' + index + '1.log', name)]);
    await runCheck(dialog);
    await expect(dialog.getByText('1 IIS file comes from ' + name + ', which is not on your computer list.')).toBeVisible();
    await dialog.getByRole('button', { name: 'Add ' + name + ' as a computer and accept 1 file' }).click();
    await expect(dialog.getByText('Added ' + name + ', 1 file accepted')).toBeVisible();
    expect(await labelsOf(api)).toEqual(['WEB-A', name]);
    await ack(dialog).check();
    await expect(importButton(dialog, 1)).toBeEnabled();
  });
}

test('HOSTFLOW-06: "Add all 2 servers" adds both names, and the Undo of one card leaves the other computer in the list', async ({ page, api }) => {
  const dialog = await openPopup(page, api, 'QA Flow Popup All');
  await picker(dialog).setInputFiles([iisFile('u_ex261061.log', NAMES.upper), iisFile('u_ex261062.log', NAMES.dot)]);
  await runCheck(dialog);
  await expect(dialog.getByRole('button', { name: 'Add all 2 servers' })).toHaveCount(2);
  await dialog.getByRole('button', { name: 'Add all 2 servers' }).first().click();
  await expect(dialog.getByText('Added ' + NAMES.upper + ', 1 file accepted')).toBeVisible();
  await expect(dialog.getByText('Added ' + NAMES.dot + ', 1 file accepted')).toBeVisible();
  expect(await labelsOf(api)).toEqual(['WEB-A', NAMES.upper, NAMES.dot]);
  await dialog.getByRole('button', { name: 'Undo' }).first().click();
  // Undo puts the card back for the file; the list on the server keeps the other computer.
  expect(await labelsOf(api)).toContain(NAMES.dot);
});

// A Redis server log writes the clock of the computer that wrote it and names no computer, so the page has to ask which computer and which zone.
const REDIS_LOG = [
  '1234:M 25 Oct 2026 14:02:30.120 * Background saving started by pid 1240',
  '1240:C 25 Oct 2026 14:02:31.900 * DB saved on disk',
  '1234:M 25 Oct 2026 14:02:32.004 * Background saving terminated with success',
  '1234:M 25 Oct 2026 14:05:00.000 # User requested shutdown...',
  ''
].join('\n');
const redisFile = { name: 'redis-server.log', mimeType: 'text/plain', buffer: Buffer.from(REDIS_LOG) };

test('HOSTFLOW-07a: a Redis server log is not taken without a computer: the Check step asks for a name and keeps Add disabled', async ({ page, api }) => {
  const dialog = await openPopup(page, api, 'QA Flow Redis Name');
  await picker(dialog).setInputFiles([redisFile]);
  await runCheck(dialog);
  await expect(dialog.getByText('1 Redis server log file does not say which computer wrote it.')).toBeVisible();
  await expect(dialog.getByLabel('Name of the computer')).toBeVisible();
  await expect(dialog.getByText('1 fix needed before you can add')).toBeVisible();
  await expect(importButton(dialog, 1)).toBeDisabled();
});

test('HOSTFLOW-07b: a Redis server log asks for the computer AND its time zone (it writes that computer\'s own clock), and the file is then read', async ({ page, api }) => {
  const dialog = await openPopup(page, api, 'QA Flow Redis Zone');
  await picker(dialog).setInputFiles([redisFile]);
  await runCheck(dialog);
  await expect(dialog.getByLabel('Time zone of its clock')).toBeVisible();
  await dialog.getByLabel('Name of the computer').fill(NAMES.upper);
  await dialog.getByLabel('Time zone of its clock').selectOption('Europe/London');
  await dialog.getByRole('button', { name: 'Add ' + NAMES.upper + ' with zone Europe/London and accept 1 file' }).click();
  await expect(dialog.getByText('Added ' + NAMES.upper + ', 1 file accepted')).toBeVisible();
  expect((await hostsOf(api)).find((h) => h.label === NAMES.upper)?.tz).toBe('Europe/London');
  await ack(dialog).check();
  await importButton(dialog, 1).click();
  await expect(dialog.locator('.result-hero')).toContainText('1 file imported', { timeout: 60_000 });
});

test('HOSTFLOW-07c (BL-CF-02): a Redis server log in the New case wizard asks for the computer and its time zone before the case is made', async ({ page, api }) => {
  await openWizardFiles(page, 'QA Flow Redis Wizard', [redisFile]);
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.locator('section.hosts').getByRole('button', { name: 'Change' }).click();
  const pick = page.getByLabel('Which computer wrote redis-server.log');
  await addComputer(page, pick, 'CACHE-01', 'Europe/London');
  await expect(pick).toHaveValue('CACHE-01');
  await page.locator('section.hosts').getByRole('button', { name: 'Done' }).click();
  await page.getByRole('checkbox', { name: /I confirm (this file|these files)/ }).check();
  await page.getByRole('button', { name: 'Create case' }).click();
  await expect(page.getByRole('table', { name: /result for each file/i }).getByRole('row').filter({ hasText: 'redis-server.log' })).toContainText('Used', { timeout: 30_000 });
  expect((await hostsOf(api)).find((h) => h.label === 'CACHE-01')?.tz).toBe('Europe/London');
});

test('HOSTFLOW-12 (BL-CF-06): "Add all" on the wizard result says which computer could not be saved and still reads the file of the one that was', async ({ page, api, allow }) => {
  allow(/500/, 'a computer that cannot be saved, on purpose');
  let block: (body: string) => boolean = () => true;
  await page.route('**/api/hosts', (route) => (route.request().method() === 'PUT' && block(route.request().postData() ?? '') ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"blocked for the test"}' }) : route.continue()));
  await openWizardFiles(page, 'QA Flow Add All', [iisFile('u_ex261092.log', NAMES.upper), iisFile('u_ex261093.log', NAMES.dot)]);
  await page.getByRole('button', { name: 'Add 2 files' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('checkbox', { name: /I confirm (this file|these files)/ }).check();
  await page.getByRole('button', { name: 'Create case' }).click();

  const table = page.getByRole('table', { name: /result for each file/i });
  const first = table.getByRole('row').filter({ hasText: 'u_ex261092.log' });
  const second = table.getByRole('row').filter({ hasText: 'u_ex261093.log' });
  await expect(second).toContainText('Rejected');
  // From now on only the second computer cannot be saved.
  block = (body) => body.includes(NAMES.dot);
  await page.getByRole('button', { name: 'Add all 2 computers and try again' }).click();
  await expect(page.getByText(NAMES.dot + ' could not be added.')).toBeVisible();
  await expect(first).toContainText('Used');
  await expect(second).toContainText('Rejected');
  expect(await labelsOf(api)).toEqual(['WEB-A', NAMES.upper]);
});

test("HOSTFLOW-13 (BL-CF-08): a listed computer typed by another of its names gets the zone on its own entry, never a second one", async ({ page, api }) => {
  const dialog = await openPopup(page, api, 'QA Flow One Case');
  // A second listed computer that has no time zone yet.
  const tag = (await api('GET', '/api/hosts')).headers.get('ETag') ?? '';
  const seeded = await putHostsRaw(api, [{ label: 'WEB-A', tz: 'UTC' }, { label: 'DB-NOZONE', aliases: ['db-other'] }], tag);
  expect(seeded.status, seeded.text).toBe(200);
  await picker(dialog).setInputFiles([redisFile]);
  await runCheck(dialog);
  await dialog.getByLabel('Name of the computer').fill('db-other');
  await dialog.getByLabel('Time zone of its clock').selectOption('Europe/London');
  await dialog.getByRole('button', { name: 'Add db-other with zone Europe/London and accept 1 file' }).click();
  await expect.poll(async () => (await hostsOf(api)).map((h) => [h.label, h.tz])).toEqual([['WEB-A', 'UTC'], ['DB-NOZONE', 'Europe/London']]);
  await expect(dialog.getByText('Added DB-NOZONE, 1 file accepted')).toBeVisible();
});

// ---------------------------------------------------------------- the Sources list

const APPLOG = [
  '2026-10-20 08:00:06,123 [1] INFO Orders.Api - order 1 placed',
  '2026-10-20 08:00:07,456 [1] WARN Orders.Api - order 2 slow',
  '2026-10-20 08:00:09,789 [1] ERROR Orders.Api - order 3 failed',
  ''
].join('\n');

async function openZoneEditor(page: Page, api: ApiFn, title: string): Promise<Locator> {
  await ensureHost(api);
  const id = await createCase(api, title);
  const made = await importFile(api, id, APPLOG, { name: 'orders-app.log', importer: 'log4net-text', host: HOST });
  expect(made.status, made.text).toBeLessThan(300);
  const importId = (await api('GET', `/api/cases/${id}/imports`)).json.imports[0].id as number;
  await goHome(page);
  await openCase(page, title);
  await page.getByRole('tab', { name: 'Sources', exact: true }).click();
  const list = page.locator('[data-sources-list]');
  await expect(list.getByTestId('srclist-rows')).toBeVisible();
  const row = list.locator('[data-source-row="f' + importId + '"]');
  await row.locator('button[aria-expanded]').click();
  return row;
}

test('HOSTFLOW-08: the Sources list changes the zone of a computer later, twice, and refuses a zone the page cannot place with a reason in words', async ({ page, api }) => {
  const row = await openZoneEditor(page, api, 'QA Flow Zone Edit');
  const save = row.locator('[data-edit-zone-save]');
  const note = row.getByTestId('srclist-zone-note');
  await row.locator('[data-edit-zone]').fill('Asia/Dubai');
  await save.click();
  await expect(note).toHaveText('Saved.');
  expect((await hostsOf(api)).find((h) => h.label === HOST)?.tz).toBe('Asia/Dubai');
  // A second save changes it again (the zone is not stuck at its first value), and the other fields of the entry stay.
  await row.locator('[data-edit-zone]').fill('Europe/London');
  await save.click();
  await expect(note).toHaveText('Saved.');
  const after = (await hostsOf(api)).find((h) => h.label === HOST);
  expect(after?.tz).toBe('Europe/London');
  expect(after?.role).toBe('iis');
  // A bad zone says what is wrong, in words, and the saved zone stays.
  await row.locator('[data-edit-zone]').fill('Not/AZone');
  await save.click();
  await expect(note).not.toHaveText('Saved.');
  await expect(note).toContainText(/time zone/i);
  expect((await hostsOf(api)).find((h) => h.label === HOST)?.tz).toBe('Europe/London');
});

test('HOSTFLOW-08b: a Windows zone name (the kind a server reports) is judged the same by the page and by the server', async ({ page, api }) => {
  const row = await openZoneEditor(page, api, 'QA Flow Zone Windows');
  await row.locator('[data-edit-zone]').fill('Arabian Standard Time');
  await row.locator('[data-edit-zone-save]').click();
  await expect(row.getByTestId('srclist-zone-note')).toHaveText('Saved.');
});

// ---------------------------------------------------------------- a failed save says why

const REFUSALS = [
  ['400 with the rule', 400, { reason: 'invalid-hosts', error: 'invalid hosts file: host 2: tz is not a known IANA name or Windows zone ID' }, /tz is not a known IANA name or Windows zone ID/],
  ['500 with the cause', 500, { reason: 'hosts-not-saved', error: 'The host map could not be saved. The previous map is unchanged.' }, /could not be written to disk\. Your list is unchanged\./]
] as const;

for (const [what, status, body, reason] of REFUSALS) {
  test(`HOSTFLOW-09a (${what}): the popup's fix card shows the reason the server gave, not only "could not be saved"`, async ({ page, api, allow }) => {
    allow(/400|500/, 'a host list that is refused on purpose');
    await page.route('**/api/hosts', (route) => (route.request().method() === 'PUT' ? route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) }) : route.continue()));
    const dialog = await openPopup(page, api, 'QA Flow Reason Popup ' + status);
    await picker(dialog).setInputFiles([iisFile('u_ex261071.log', NAMES.upper)]);
    await runCheck(dialog);
    await dialog.getByRole('button', { name: 'Add ' + NAMES.upper + ' as a computer and accept 1 file' }).click();
    await expect(dialog.getByText(reason)).toBeVisible();
  });

  test(`HOSTFLOW-09b (${what}): the wizard's "Add a computer..." shows the reason the server gave`, async ({ page, api, allow }) => {
    allow(/400|500/, 'a host list that is refused on purpose');
    await page.route('**/api/hosts', (route) => (route.request().method() === 'PUT' ? route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) }) : route.continue()));
    await openWizardFiles(page, 'QA Flow Reason Wizard', [HTTPERR]);
    const pick = await toComputerPick(page);
    await addComputer(page, pick, NAMES.upper);
    await expect(page.getByText(reason)).toBeVisible();
  });
}
