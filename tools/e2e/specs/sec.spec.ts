// Security promises that can be checked from the demo: no saved key or password in the page,
// none in the demo log or in the case files, the bind address notes, read-only verbs, banned words.
// Fake keys only. The demo's own fake keys are ubk-demo-<x>-NOT-A-REAL-KEY.
import { test, expect, type Page, type Locator } from '../support/fixtures';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const CASE = 'Checkout slowdown, 17 October';
const NINE = ['web-a', 'web-b', 'web-old', 'web-c', 'web-d', 'web-e', 'web-f', 'web-g', 'old-box'];
const PLACE = 'Folder, network share, or address and port';

async function openDrawer(page: Page) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Blackbox', exact: true });
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  return dialog;
}

async function openStatus(page: Page, drawer: Locator, name: string) {
  await drawer.getByRole('button', { name: 'Open status: ' + name, exact: true }).click();
  const status = page.getByRole('dialog', { name: new RegExp('^' + name + ' (This PC|Another server)') });
  await expect(status.getByRole('list', { name: 'Areas', exact: true })).toBeVisible();
  return status;
}

const recorderDisclosure = (row: Locator) => row.getByText('More about this recorder', { exact: true });

async function recorderMore(page: Page, drawer: Locator, name: string) {
  const row = drawer.getByRole('listitem').filter({
    has: page.getByRole('button', { name: 'Open status: ' + name, exact: true })
  });
  const more = recorderDisclosure(row);
  if (!(await more.evaluate((summary) => (summary.parentElement as HTMLDetailsElement).open))) await more.click();
  return row;
}

async function openRecorderTool(page: Page, drawer: Locator, name: string, tool: string) {
  const row = await recorderMore(page, drawer, name);
  await row.getByRole('button', { name: tool, exact: true }).click();
  const popup = page.getByRole('dialog', { name: new RegExp('^' + name + ' ') }).filter({
    has: page.getByRole('heading', { name: tool, exact: true })
  });
  await expect(popup.getByRole('heading', { name: tool, exact: true })).toBeVisible();
  return popup;
}

async function preview(page: Page, name: string) {
  await page.evaluate((x) => {
    location.hash = '#keeper=' + x;
  }, name);
}

/** Everything a key could hide in: the markup, the visible text, field values, the accessibility tree and browser storage. */
async function surfaces(page: Page): Promise<Record<string, string>> {
  const dom = await page.evaluate(() => {
    const values = Array.from(document.querySelectorAll('input,textarea,select')).map((e) => (e as HTMLInputElement).value);
    const store = (s: Storage) => Object.keys(s).map((k) => k + '=' + s.getItem(k));
    return {
      html: document.documentElement.outerHTML,
      text: document.body.innerText,
      values: values.join('\n'),
      storage: store(localStorage).concat(store(sessionStorage)).filter((x) => !x.startsWith('unravis.session=')).join('\n'),
      title: document.title
    };
  });
  return { ...dom, aria: await page.locator('body').ariaSnapshot() };
}

const SECRETS = [/ubk-/i, /NOT-A-REAL-KEY/i, /secret/i];

async function expectClean(page: Page, where: string) {
  const s = await surfaces(page);
  for (const [kind, text] of Object.entries(s)) {
    for (const re of SECRETS) expect(re.test(text), where + ': ' + kind + ' holds ' + re).toBe(false);
  }
}

test('SEC-01: no saved key or secret text on the start screen, the sources, the case home, the list, any status or the forms', async ({ page }) => {
  await preview(page, 'saved');
  await expectClean(page, 'start screen');

  await page.getByRole('button', { name: /^Audit sources:/ }).click();
  await expect(page.getByRole('dialog', { name: /Audit sources/ })).toBeVisible();
  await expectClean(page, 'sources');
  await page.keyboard.press('Escape');

  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case ' + CASE }).click();
  await expect(page.locator('#home-sources')).toBeVisible();
  await expectClean(page, 'case home with the keeper');
  for (const p of ['stopped', 'migrate', 'moved']) {
    await preview(page, p);
    await page.getByRole('button', { name: /^All cases/ }).click();
    await page.getByRole('button', { name: 'Open case ' + CASE }).click();
    await expect(page.locator('#home-sources')).toBeVisible();
    await expectClean(page, 'case home, keeper ' + p);
  }

  const dialog = await openDrawer(page);
  await expectClean(page, 'Blackbox list');
  for (const name of NINE) {
    const status = await openStatus(page, dialog, name);
    await expectClean(page, 'status of ' + name);
    await status.getByRole('button', { name: 'Close', exact: true }).last().click();
    const row = await recorderMore(page, dialog, name);
    await expectClean(page, 'recorder details of ' + name);
    await recorderDisclosure(row).click();
  }
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await dialog.getByLabel('Name', { exact: true }).fill('bb-sec');
  await expectClean(page, 'wizard, name');
  for (let step = 2; step <= 8; step++) {
    await dialog.getByRole('button', { name: 'Next', exact: true }).click();
    if (step === 2) await dialog.getByRole('radio', { name: /On another server/ }).check();
    await expectClean(page, 'wizard step ' + step);
  }
  await dialog.getByRole('button', { name: 'Close set-up' }).click();
  await dialog.getByRole('button', { name: 'Leave', exact: true }).click();
  await dialog.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  await dialog.getByLabel(PLACE).fill('http://web-c:7788');
  await expectClean(page, 'add form');
});

test('SEC-01a: the saved key is a mask until Show, appears only in the Read key block, and is gone after Hide, Back and closing', async ({ page }) => {
  const dialog = await openDrawer(page);
  const popup = await openRecorderTool(page, dialog, 'web-a', 'Read key');
  const block = popup.getByRole('region', { name: 'Read key', exact: true });
  await expect(block.getByText('••••••••••••••••', { exact: true })).toBeVisible();
  await expectClean(page, 'before Show');
  await block.getByRole('button', { name: 'Show', exact: true }).click();
  await expect(block.getByText('ubk-demo-a-NOT-A-REAL-KEY')).toBeVisible();
  // while shown, it is nowhere else on the page
  const outside = await block.evaluate((el) => {
    const body = document.body;
    const copy = body.cloneNode(true) as HTMLElement;
    const index = Array.from(body.querySelectorAll('*')).indexOf(el);
    copy.querySelectorAll('*')[index].remove();
    return copy.innerHTML + copy.textContent;
  });
  expect(outside.includes('NOT-A-REAL-KEY'), 'the key shows only inside the Read key block').toBe(false);
  await block.getByRole('button', { name: 'Hide', exact: true }).click();
  await expectClean(page, 'after Hide');
  await block.getByRole('button', { name: 'Show', exact: true }).click();
  await expect(block.getByText('ubk-demo-a-NOT-A-REAL-KEY')).toBeVisible();
  await popup.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();
  await expectClean(page, 'after Back to the list');
  await openRecorderTool(page, dialog, 'web-a', 'Read key');
  await expect(block.getByRole('button', { name: 'Show', exact: true })).toBeVisible();
  await expectClean(page, 'after opening the Read key tool again');
  await page.keyboard.press('Escape');
  await expect(popup).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expectClean(page, 'after closing the drawer');
});

test('SEC-01b: a key being typed lives only in its field, and is gone after Cancel, Back and closing the drawer', async ({ page, allow }) => {
  allow(/422/, 'the demo refuses a key it does not know');
  const typed = 'ubk-test-TYPED-ONLY-IN-FIELD';
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  await dialog.getByLabel(PLACE).fill('http://web-sec.invalid:7788');
  const key = dialog.getByLabel('Read key (for an address)');
  await expect(key).toHaveAttribute('type', 'password');
  await key.fill(typed);
  const live = await surfaces(page);
  expect(live.html.includes(typed), 'the markup never holds a typed key').toBe(false);
  expect(live.text.includes(typed), 'the visible text never holds a typed key').toBe(false);
  expect(live.storage.includes(typed), 'storage never holds a typed key').toBe(false);
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  const after = await surfaces(page);
  for (const [kind, text] of Object.entries(after)) expect(text.includes(typed), 'after Cancel: ' + kind).toBe(false);
  const popup = await openRecorderTool(page, dialog, 'web-c', 'Type a new read key');
  const newKey = popup.getByLabel('New read key', { exact: true });
  await newKey.fill(typed);
  await expect(newKey).toHaveAttribute('type', 'password');
  await popup.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();
  const back = await surfaces(page);
  for (const [kind, text] of Object.entries(back)) expect(text.includes(typed), 'after returning to the list: ' + kind).toBe(false);
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  const closed = await surfaces(page);
  for (const [kind, text] of Object.entries(closed)) expect(text.includes(typed), 'after closing: ' + kind).toBe(false);
});

test('SEC-03: a typed read key, a refused one and one for an unreachable address never reach the demo log', async ({ page, demo, allow }) => {
  allow(/409|422/, 'a duplicate and a refusal are deliberate');
  const key = 'ubk-test-LOGSEARCH';
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  await dialog.getByLabel(PLACE).fill('http://web-c:7788');
  await dialog.getByLabel('Read key (for an address)').fill(key);
  await dialog.getByRole('button', { name: 'Add to the list' }).click();
  await expect(dialog.getByText('That Blackbox is already in the list')).toBeVisible();
  await dialog.getByRole('button', { name: 'Cancel' }).click();

  const popup = await openRecorderTool(page, dialog, 'web-c', 'Type a new read key');
  await popup.getByLabel('New read key', { exact: true }).fill(key);
  await popup.getByRole('button', { name: 'Save the new key', exact: true }).click();
  await expect(popup.getByRole('alert')).toContainText('did not accept the read key');
  await popup.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();

  await dialog.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  await dialog.getByLabel(PLACE).fill('http://web-new.invalid:7788');
  await dialog.getByLabel('Read key (for an address)').fill(key);
  await dialog.getByRole('button', { name: /^(Check|Look) again$/ }).click();
  await expect(dialog.getByText('Nothing could be read there')).toBeVisible();

  const log = demo.log();
  expect(log.length, 'the demo prints at least its link line').toBeGreaterThan(0);
  const forms = [key, 'LOGSEARCH', 'ubk-test', encodeURIComponent(key), Buffer.from(key).toString('base64'), Buffer.from(key).toString('base64').replace(/=+$/, ''), Buffer.from(key).toString('hex'), 'NOT-A-REAL-KEY'];
  for (const f of forms) expect(log.includes(f), 'the log holds "' + f + '"').toBe(false);
});

/** The ways a key can sit in a file: plain, two bytes per letter, base64 (any alignment) and hex. */
function keyForms(key: string): { label: string; bytes: Buffer }[] {
  const forms = [
    { label: 'plain', bytes: Buffer.from(key, 'utf8') },
    { label: 'utf16', bytes: Buffer.from(key, 'utf16le') },
    { label: 'hex', bytes: Buffer.from(Buffer.from(key).toString('hex')) },
    { label: 'prefix', bytes: Buffer.from('ubk-') },
    { label: 'fragment', bytes: Buffer.from('NOT-A-REAL-KEY') }
  ];
  for (const k of [0, 1, 2]) {
    const enc = Buffer.from('xxx'.slice(0, k) + key).toString('base64');
    forms.push({ label: 'base64+' + k, bytes: Buffer.from(enc.slice([0, 2, 3][k], enc.length - 4)) });
  }
  return forms;
}

function allFiles(dir: string): string[] {
  const out: string[] = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...allFiles(p));
    else out.push(p);
  }
  return out;
}

test('SEC-04: using a Blackbox in a case and saving a typed key leave no key in any file of the config folder', async ({ page, demo }) => {
  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case ' + CASE }).click();
  await expect(page.locator('#home-sources')).toBeVisible();
  const drawer = await openDrawer(page);
  const read = await openRecorderTool(page, drawer, 'web-a', 'Read key');
  await read.getByRole('region', { name: 'Read key', exact: true }).getByRole('button', { name: 'Show', exact: true }).click();
  await expect(read.getByText('ubk-demo-a-NOT-A-REAL-KEY', { exact: true })).toBeVisible();
  await read.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();

  const use = await openRecorderTool(page, drawer, 'web-a', 'Use in a case');
  const add = use.getByRole('button', { name: 'Use in this case', exact: true });
  const stop = use.getByRole('button', { name: 'Stop using it in this case', exact: true });
  await add.click();
  await expect(stop).toBeVisible();
  await stop.click();
  await expect(add).toBeEnabled();
  await add.click();
  await expect(stop).toBeVisible();
  await use.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();

  const typed = 'ubk-demo-c-NOT-A-REAL-KEY';
  const c = await openRecorderTool(page, drawer, 'web-c', 'Type a new read key');
  await c.getByLabel('New read key', { exact: true }).fill(typed);
  await c.getByRole('button', { name: 'Save the new key', exact: true }).click();
  await expect(c.getByText('The new key was tried and saved.')).toBeVisible();

  const files = allFiles(demo.configDir);
  expect(files.length, 'the config folder holds the case files').toBeGreaterThan(0);
  for (const key of ['ubk-demo-a-NOT-A-REAL-KEY', typed]) {
    for (const f of files) {
      const data = readFileSync(f);
      for (const form of keyForms(key)) expect(data.includes(form.bytes), f + ' holds the key as ' + form.label).toBe(false);
    }
  }
});

test('SEC-05: a read route refuses a write verb with 405, and the Blackbox routes toward another server only ask it to report', async ({ api }) => {
  const reads: [string, string][] = [
    ['PUT', '/api/sources'],
    ['DELETE', '/api/sources'],
    ['POST', '/api/version'],
    ['PUT', '/api/blackbox'],
    ['DELETE', '/api/blackbox'],
    ['POST', '/api/keeper/status']
  ];
  for (const [verb, path] of reads) {
    const r = await api(verb, path);
    expect(r.status, verb + ' ' + path).toBe(405);
    expect(r.headers.get('allow'), verb + ' ' + path + ' names the verbs it takes').toBeTruthy();
  }
  const list = await api('GET', '/api/blackbox');
  expect(list.status).toBe(200);
  const web = (list.json.items ?? list.json).find((x: any) => x.name === 'web-b');
  expect(web, 'web-b is in the demo list').toBeTruthy();
  const wrong = await api('PUT', '/api/blackbox/' + web.id);
  expect(wrong.status, 'a Blackbox entry is not rewritten with PUT').toBe(405);
  expect(wrong.headers.get('allow')).toContain('DELETE');
});

test('SEC-09: the wizard says 127.0.0.1 is only this PC, and a wide bind is refused or called out', async ({ page, allow }) => {
  allow(/422/, 'a wide listen address is refused on purpose');
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await dialog.getByLabel('Name', { exact: true }).fill('bb-fw');
  const next = dialog.getByRole('button', { name: 'Next', exact: true });
  await next.click();
  await dialog.getByRole('radio', { name: /On another server/ }).check();
  for (let i = 0; i < 6; i++) await next.click();
  await dialog.getByText('Advanced · port and who can connect').click();
  await expect(dialog.getByLabel('Listens on')).toHaveValue('127.0.0.1');
  await expect(dialog.getByText(/127\.0\.0\.1 means only this PC can connect/)).toBeVisible();
  for (const wide of ['*', '0.0.0.0/0']) {
    await dialog.getByLabel('Listens on').fill(wide);
    await next.click();
    await expect(dialog.getByText('Listens on needs an address such as 127.0.0.1, or a server name. Spaces and other symbols are not allowed.')).toBeVisible();
  }
  await dialog.getByLabel('Listens on').fill('0.0.0.0');
  await next.click();
  await expect(dialog.getByText('This Blackbox listens on every address, so other computers can reach it. The read key is the only protection.')).toBeVisible();
});

const BANNED = /\b(cause[sd]?|causing|because|due to|waiting on|blocked by|led to|results? in|proof|prove[sn]?)\b/i;

test('SEC-11: the words on the Blackbox screens and the key keeper cards avoid the banned overclaiming words', async ({ page, allow }) => {
  // Review asks the server to check the settings; a demo run off Windows cannot read a Windows drive path, so that answer may be 422.
  allow(/\/api\/blackbox\/validate/, 'Review check of a Windows path on a non-Windows demo');
  const seen: string[] = [];
  const check = async (where: string, scope: Locator) => {
    const text = await scope.first().innerText();
    const hit = BANNED.exec(text);
    if (hit) seen.push(where + ': "' + hit[0] + '"');
  };
  await preview(page, 'saved');
  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case ' + CASE }).click();
  await expect(page.locator('#home-sources')).toBeVisible();
  await check('case home', page.locator('#home-sources'));
  for (const p of ['stopped', 'migrate', 'moved']) {
    await preview(page, p);
    await page.getByRole('button', { name: /^All cases/ }).click();
    await page.getByRole('button', { name: 'Open case ' + CASE }).click();
    await expect(page.locator('#home-sources')).toBeVisible();
    await check('keeper ' + p, page.locator('#home-sources'));
  }
  const dialog = await openDrawer(page);
  await check('Blackbox list', dialog);
  for (const name of NINE) {
    const status = await openStatus(page, dialog, name);
    await check('status of ' + name, status);
    await status.getByRole('button', { name: 'Close', exact: true }).last().click();
    const row = await recorderMore(page, dialog, name);
    await check('recorder details of ' + name, row);
    await recorderDisclosure(row).click();
  }
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await dialog.getByLabel('Name', { exact: true }).fill('bb-lint');
  await check('wizard 1', dialog);
  for (let step = 2; step <= 9; step++) {
    await dialog.getByRole('button', { name: 'Next', exact: true }).click();
    // Next stays on Where until a place is chosen; the pack path is the one with all nine steps (SQL and Redis included).
    if (step === 2) await dialog.getByRole('radio', { name: /On another server/ }).check();
    await check('wizard step ' + step, dialog);
  }
  expect(seen, 'banned words on screen').toEqual([]);
});
