import { recorderMore } from '../support/bbStatus';
// BBFLOW-8, BBFLOW-12, BBFLOW-13 and BBWHY-1: the Blackbox pop-ups say why they look as they do, a Blackbox on another server shows
// the same three database cards, and every card has one Change entry.
//   BBFLOW-8   A Blackbox on another server shows SQL Server, Redis and MongoDB. Where Unravis cannot act, the card says "Not known from here"
//              or what is wrong, and "How to set it up" shows the steps, the text to run and "Copy the fix". No button promises an action.
//   BBFLOW-13  Change on a card opens the SQL or Redis step with today's values. Port and address are shown, locked, with the one line that says why.
//   BBFLOW-12  The Place wizard says "MongoDB is set up after the Blackbox exists." and where to find it. It adds no step.
//   BBWHY-1    Every Blackbox pop-up has one "Why you see this" line: this PC or another server, and what that allows. It opens the rule table.
// MOCK: GET /api/blackbox is passed through and changed, because the demo has one Blackbox on another server with no SQL, Redis or MongoDB report,
// and its this-PC Blackbox has no SQL or Redis choices saved. These are fixtures, not a real recorder on another server.
// The apply call of the Change test is answered by the test (a real apply would restart a service), and its body is read to prove what would be sent.
import { test, expect, type Page } from '../support/fixtures';

const pop = (page: Page) => page.locator('dialog.pop[open]');

async function openDrawer(page: Page) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  return dialog;
}

/** Opens the status screen of one Blackbox and skips the tour if it offers itself. */
async function openStatus(page: Page, name: string) {
  return recorderMore(page, name);
}

type Json = any;
/** Passes GET /api/blackbox through and lets the test change the answer. */
async function mockList(page: Page, change: (json: Json) => void) {
  await page.route('**/api/blackbox', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const json = await res.json();
    change(json);
    await route.fulfill({ response: res, json });
  });
  await page.reload();
}

const item = (json: Json, name: string) => json.items.find((i: Json) => i.name === name);

test('BBFLOW-8: a Blackbox on another server shows the three database cards and how to set each one up', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  // web-b is on another server (the demo's own item). Its status page reports nothing about SQL Server, Redis or MongoDB.
  const region = await openStatus(page, 'web-b');
  // The three cards are there, each says what it knows, and none of them has a button that promises an action.
  for (const [id, title] of [['sql', 'SQL Server'], ['redis', 'Redis'], ['mongo', 'MongoDB']] as const) {
    const card = region.locator(`[data-legacy-card="${id}"]`);
    await expect(card).toBeVisible();
    await expect(card.locator('strong')).toHaveText(title);
    await expect(card.locator('.bbs-word')).toHaveText('Not known from here');
    await expect(card.getByRole('button', { name: 'How to set it up' })).toBeVisible();
    await expect(card.locator('[data-card-action], [data-card-change]')).toHaveCount(0);
  }
  await expect(region.locator('[data-legacy-card="redis"]')).toContainText('A Blackbox on another server does not report Redis. Unravis cannot tell if it is set up.');
  await expect(region.locator('[data-legacy-card="mongo"]')).toContainText('A Blackbox on another server does not report MongoDB. Unravis cannot tell if it is set up.');
  await expect(region.getByRole('button', { name: /^(Start|Stop)$|^Apply settings|^Collect SQL data/ })).toHaveCount(0);

  // How to set it up: plain steps for the admin, the text to run, Copy the fix.
  const sql = region.locator('[data-legacy-card="sql"]');
  await sql.getByRole('button', { name: 'How to set it up' }).click();
  const how = sql.locator('[data-help="sql"]');
  await expect(how).toContainText('An admin on that server does these steps');
  await expect(how.getByRole('listitem').first()).toContainText('install-sql');
  const script = how.locator('[data-help-script="sql"]');
  await expect(script).toHaveValue(/CREATE LOGIN \[NT SERVICE\\UnravisBlackboxSql\]/);
  await how.getByRole('button', { name: 'Copy the fix' }).click();
  await expect(how.locator('[data-help-note="sql"]')).toContainText('Copied.');
  const clip = await page.evaluate(() => navigator.clipboard.readText());
  expect(clip.startsWith('1. ')).toBe(true);
  expect(clip).toContain('CREATE LOGIN [NT SERVICE\\UnravisBlackboxSql]');
  expect(clip, 'the clipboard has plain text, no code ticks').not.toContain('`');
  await how.getByRole('button', { name: 'Hide how to set it up' }).click();
  await expect(how.locator('[data-help-script="sql"]')).toHaveCount(0);

  // Redis and MongoDB carry their own text, from the recorder's own words.
  await region.locator('[data-legacy-card="redis"]').getByRole('button', { name: 'How to set it up' }).click();
  await expect(region.locator('[data-help-script="redis"]')).toHaveValue(/ACL SETUSER/);
  await region.locator('[data-legacy-card="mongo"]').getByRole('button', { name: 'How to set it up' }).click();
  await expect(region.locator('[data-help-script="mongo"]')).toHaveValue(/createRole|createUser/);

});

test('BBFLOW-8: a Blackbox on another server whose SQL Server is refused says what is wrong and how to set it up', async ({ page }) => {
  await mockList(page, (json) => {
    item(json, 'web-c').facts = { ...(item(json, 'web-c').facts ?? {}), sql: { enabled: true, state: 'denied', failures: 3 } };
  });
  const region = await openStatus(page, 'web-c');
  const sql = region.locator('[data-legacy-card="sql"]');
  await expect(sql.locator('.bbs-word')).not.toHaveText('Not known from here');
  await expect(sql.getByRole('button', { name: 'How to set it up' })).toBeVisible();
  await expect(sql.locator('[data-card-action], [data-card-change]')).toHaveCount(0);
});

test('BBFLOW-8: a Blackbox on this PC shows the same three cards and no How to set it up', async ({ page }) => {
  const region = await openStatus(page, 'web-a');
  for (const id of ['sql', 'redis', 'mongo']) await expect(region.locator(`[data-legacy-card="${id}"]`)).toBeVisible();
  await expect(region.getByRole('button', { name: 'How to set it up' })).toHaveCount(0);
  await expect(region.locator('[data-legacy-card="redis"] .bbs-word')).not.toHaveText('Not known from here');
});

/** web-a with SQL Server and Redis choices saved in the recorder's settings, so Change has values to show. */
const withChoices = (json: Json) => {
  const pc = json.thisPc;
  pc.sqlInstalled = true;
  pc.sqlRunning = true;
  item(json, 'web-a').facts = { ...item(json, 'web-a').facts, sql: { enabled: true, state: 'on', lastOK: '2026-10-20T08:59:55Z' } };
  pc.settings = { ...pc.settings, sql: { profile: 'deep' }, redis: { profile: 'everything', port: 6380 } };
};

test('BBFLOW-13: Change opens the SQL Server step with today\'s values, and says why port and address are locked', async ({ page }) => {
  await mockList(page, withChoices);
  const region = await openStatus(page, 'web-a');
  await region.locator('[data-card-change="sql"]').click();
  const dialog = pop(page);
  await expect(dialog.getByRole('heading', { name: 'Change SQL Server' })).toBeVisible();
  const step = dialog.locator('[data-change-step="sql"]');
  // Today's value is filled in: Deep was saved.
  await expect(step.getByRole('radio', { name: /^Deep/ })).toBeChecked();
  // Nothing is different yet, so Save is off.
  await expect(dialog.locator('[data-change-save]')).toBeDisabled();
  await expect(dialog.locator('[data-change-state]')).toContainText('Nothing is different from what the recorder runs now.');
  // Port and address are shown, locked, with the reason in one plain line.
  await expect(step.locator('[data-locked="port"]')).toHaveText('7788');
  await expect(step.locator('[data-locked="bind"]')).toHaveText('127.0.0.1');
  await expect(step.locator('[data-locked-why]')).toHaveText('The address and port are fixed. Unravis finds the Blackbox by them.');
  // The same Why line as the status screen, for this PC.
  await expect(dialog.locator('[data-why="this-pc"][data-why-surface="change"]')).toBeVisible();

  // Change the starting point, save: the whole settings go up with only that step different. The answer is the test's.
  let sent: Json = null;
  await page.route('**/api/blackbox/this-pc/apply', async (route) => {
    sent = route.request().postDataJSON();
    await route.fulfill({ json: { ok: true, restarted: true } });
  });
  await step.getByRole('radio', { name: /^Standard/ }).check();
  await expect(dialog.locator('[data-change-save]')).toBeEnabled();
  await dialog.locator('[data-change-save]').click();
  // Saved: the pop-up closes and the panel says what happened.
  await expect(page.locator('dialog.pop[open] [data-change-step]')).toHaveCount(0);
  await expect(region).toContainText('Applied. The service restarted with the new settings.');
  expect(sent.port).toBe(7788);
  expect(sent.bind).toBe('127.0.0.1');
  expect(sent.name).toBe('web-a');
  expect(sent.redis).toEqual({ profile: 'everything', port: 6380 });
  expect(sent.sql?.profile ?? 'standard').toBe('standard');
});

test('BBFLOW-13: Change on the Redis card opens the Redis step with the saved profile', async ({ page }) => {
  await mockList(page, withChoices);
  const region = await openStatus(page, 'web-a');
  await region.locator('[data-card-change="redis"]').click();
  const dialog = pop(page);
  await expect(dialog.getByRole('heading', { name: 'Change Redis' })).toBeVisible();
  const step = dialog.locator('[data-change-step="redis"]');
  await expect(step.getByRole('radio', { name: /^Everything/ })).toBeChecked();
  await expect(step.locator('[data-locked-why]')).toBeVisible();
  // Closing without a change asks nothing.
  await dialog.locator('[data-change-close]').click();
  await expect(page.locator('dialog.pop[open] [data-change-step]')).toHaveCount(0);
});

test('BBFLOW-13: a database card with a different entry does not get a second one, and MongoDB Change opens its Connect pop-up', async ({ page }) => {
  await mockList(page, (json) => {
    withChoices(json);
    // Set up in the settings, and the recorder gave no MongoDB state at all (not 'unknown', which is the silent card, see the next test).
    // That is the card the product still gives a Change button: no action button on it, so Change is its one entry (blackboxStatus.ts mongoCard).
    delete json.thisPc.mongoState;
    json.thisPc.mongoSay = '';
    json.thisPc.settings.mongo = { port: 27018 };
  });
  const region = await openStatus(page, 'web-a');
  // The SQL and Redis cards offer Change; no card offers two entries.
  for (const id of ['sql', 'redis', 'mongo']) {
    const card = region.locator(`[data-legacy-card="${id}"]`);
    await expect(card.locator('[data-card-change]')).toHaveCount(1);
  }
  await region.locator('[data-card-change="mongo"]').click();
  await expect(pop(page).locator('[data-why-surface="connect"]')).toBeVisible();
});

test('BBFLOW-13: a set-up MongoDB that stays silent shows No report with one Check again button and no Change', async ({ page }) => {
  await mockList(page, (json) => {
    withChoices(json);
    json.thisPc.mongoState = 'unknown';
    json.thisPc.mongoSay = '';
    json.thisPc.settings.mongo = { port: 27018 };
  });
  const region = await openStatus(page, 'web-a');
  const card = region.locator('[data-legacy-card="mongo"]');
  // STATE-WORD A (approved by nachi 13 Dec 2026 18:39 UTC): a set-up database that says nothing shows the word No report (amber)
  // with a Check again button, and no Change entry.
  await expect(card).toContainText('No report');
  await expect(card.getByRole('button', { name: 'Check again', exact: true })).toHaveCount(1);
  await expect(card.locator('[data-card-action="mongo"]')).toHaveCount(1);
  await expect(card.locator('[data-card-change]')).toHaveCount(0);
  await expect(card.getByRole('button', { name: /^Change/ })).toHaveCount(0);
});

test('BBWHY-1: every Blackbox pop-up says whether the Blackbox is on this PC or another server, and opens the rule table', async ({ page }) => {
  // This PC.
  let region = await openStatus(page, 'web-a');
  const pcLine = region.locator('[data-why="this-pc"][data-why-surface="status"]');
  await expect(pcLine).toContainText('Why you see this');
  await expect(pcLine).toContainText('This Blackbox runs on this PC, so Unravis can control it.');
  await expect(pcLine.locator('[data-why-rules]')).toHaveCount(0);
  await pcLine.locator('[data-why-toggle]').click();
  const table = pcLine.locator('[data-why-rules]');
  await expect(table).toContainText('This PC or another server');
  await expect(table).toContainText('Redis card');
  await expect(table).toContainText('Not known from here, with How to set it up');
  await pcLine.locator('[data-why-toggle]').click();
  await expect(pcLine.locator('[data-why-rules]')).toHaveCount(0);

  // The Redis Connect pop-up (a card action on this PC) carries the same line, worded for its surface.
  await region.locator('[data-card-action="redis"]').click();
  await expect(pop(page).locator('[data-why="this-pc"][data-why-surface="connect"]')).toContainText('This Blackbox runs on this PC');
  await page.keyboard.press('Escape');
  await expect(page.locator('dialog.pop[open] [data-why-surface="connect"]')).toHaveCount(0);

  // Another server.
  await page.reload();
  region = await openStatus(page, 'web-b');
  const other = region.locator('[data-why="another-server"][data-why-surface="status"]');
  await expect(other).toContainText('This Blackbox runs on another server, so Unravis can only read what it wrote.');
  await expect(other).not.toContainText('can control it');
  // The How to set it up on a card repeats the line for the Connect surface, with the other-server wording.
  await region.locator('[data-legacy-card="sql"]').getByRole('button', { name: 'How to set it up' }).click();
  await expect(region.locator('[data-help="sql"] [data-why="another-server"][data-why-surface="connect"]')).toContainText('cannot save a sign-in');
});

test('BBFLOW-12: the Place wizard says MongoDB is set up after the Blackbox exists and adds no step', async ({ page }) => {
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await pop(page).getByLabel('Name', { exact: true }).fill('bb-mongo-later');
  await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  await page.getByText('On another server', { exact: true }).click();
  const title = () => pop(page).locator('h2').first();
  const titles: string[] = [];
  for (let i = 0; i < 9; i++) {
    const t = (await title().innerText()).trim();
    titles.push(t);
    if (t === 'SQL Server figures' || t === 'Redis') {
      const line = pop(page).locator('[data-mongo-later="step"]');
      await expect(line).toContainText('MongoDB is set up after the Blackbox exists.');
      await expect(line).toContainText("Open the Blackbox's status screen and use its MongoDB card.");
    }
    if (titles.includes('Redis')) break;
    await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  }
  expect(titles).toContain('SQL Server figures');
  // No step of its own for MongoDB.
  expect(titles.join('|')).not.toMatch(/Mongo/i);
});

test('BBFLOW-12: after Place on this PC, "Open the MongoDB card" opens the new Blackbox on its MongoDB card', async ({ page }) => {
  // MOCK: a real install would put a service on the machine, so the drives, the settings check and the install answer are the test's.
  await page.route('**/api/blackbox/this-pc/drives', (r) => r.fulfill({ json: { drives: [
    { letter: 'D', label: 'Data', type: 'fixed', system: false, freeBytes: 300e9, totalBytes: 500e9 }
  ] } }));
  await page.route('**/api/blackbox/validate', (r) => r.fulfill({ json: { ok: true } }));
  let entry: Json = null;
  const freePc = async (r: import('@playwright/test').Route) => {
    const res = await r.fetch();
    const body = await res.json();
    Object.assign(body.thisPc ?? body, { installed: false, listed: false, running: false });
    if (body.items) entry = body.items.find((i: Json) => i.name === 'web-a');
    await r.fulfill({ response: res, json: body });
  };
  await page.route(/\/api\/blackbox(\?.*)?$/, freePc);
  await page.route('**/api/blackbox/this-pc', freePc);
  await page.route('**/api/blackbox/this-pc/install', (r) => r.fulfill({ json: { installed: true, name: 'web-a', folder: 'D:\UnravisBlackbox', port: 7788, entry } }));
  await page.reload();
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await page.getByLabel('Name', { exact: true }).fill('web-z');
  const next = pop(page).getByRole('button', { name: 'Next', exact: true });
  await next.click();
  await page.getByText('On this PC', { exact: true }).click();
  const folder = page.getByRole('dialog', { name: 'Where should recordings be saved?' });
  for (let i = 0; i < 6 && !(await folder.isVisible()); i++) await next.click();
  await expect(folder).toBeVisible();
  await next.click();
  await expect(page.getByRole('dialog', { name: 'Check it, then finish' })).toBeVisible();
  await pop(page).getByRole('button', { name: 'Place on this PC' }).click();
  const after = pop(page).locator('[data-mongo-later="after"]');
  await expect(after).toContainText('MongoDB is set up after the Blackbox exists.');
  await after.locator('[data-mongo-open]').click();
  const status = page.locator('dialog.bb-status-pop[open]');
  await expect(status.locator('#pt')).toContainText('web-a');
  const mongo = status.locator('[data-card="mongo"] button');
  await expect(mongo).toBeVisible();
  await expect(mongo).toContainText('MongoDB');
  await expect(mongo).toBeFocused();
});

test('BBWHY-1: Apply settings carries the Why line too', async ({ page }) => {
  const region = await openStatus(page, 'web-a');
  const apply = region.getByRole('button', { name: /^Apply settings/ });
  await apply.click();
  await expect(page.locator('dialog.pop[open] [data-why="this-pc"][data-why-surface="apply"]')).toContainText('you can apply settings here');
});
