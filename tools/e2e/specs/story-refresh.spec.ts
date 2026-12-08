// BL-162 / BL-164 leftover: "Story so far" on Case home shows what was just added without leaving the screen.
//   STORY-01  A file added through the Add files pop-up shows in "Story so far" behind the pop-up as soon as it is kept (not after the pop-up closes),
//             with one re-read of the case, the page not going back to its loading text, and focus staying inside the pop-up.
//   STORY-02  A file the real server refuses as a duplicate (the same file went in by the API after the pop-up had checked it) adds nothing to the story and makes no re-read.
//   STORY-03  A source added in Add data (Redis by address) makes one re-read of the case, with no loading text and focus not pulled onto the story.
//             A source added this way (Redis, SQL, Mongo, Blackbox) has no line in "Story so far": the story is built from case history, files, health runs
//             and theories, and the server writes no history for a source. Only files and found-on-this-PC logs (which are files) show a new line.
//   STORY-04  A file added while a read of the page is slow (held on the case read) still ends up in the story: the re-read waits for the page read, then runs once.
//   STORY-05  A file added through the real case API while the page is open (another browser tab or client: no signal reaches this page) shows in the story
//             when the person comes back to the page (tab shown, window focused): one read of the case and its files, no loading text, no focus move.
//   STORY-06  A read on return that fails keeps the story as it was, shows nothing about it, and the next return reads again and shows the new file.
//   STORY-08  A case erased elsewhere shows as gone when the person comes back (no loop of reads after that).
//   STORY-09  A theory saved in the drawer while the read on return is slow is still in the list and in the story when that read answers, and a theory another
//             client added meanwhile shows too (the held answer is not put in; the list is read once more).
//   STORY-10  A reload of the page whose health read fails keeps the health checks Story so far already shows (a failed read puts nothing in).
//   STORY-07  No request storm: a return inside the gap, or while the page is hidden, reads nothing; five returns together read once.
import { test, expect, type Page } from '../support/fixtures';
import { goHome, layoutSettled, openCase } from '../support/ui';
import { createCase, ensureHost, importFile, HOST } from '../support/api';

const FIELDS = '#Fields: date time s-sitename s-computername s-ip cs-method cs-uri-stem cs-uri-query s-port cs-username c-ip cs(User-Agent) cs(Cookie) cs(Referer) sc-status sc-substatus sc-win32-status time-taken';
const iisLog = (tag: string) => ({
  name: 'u_ex2610' + tag + '.log',
  mimeType: 'text/plain',
  buffer: Buffer.from(['#Software: Microsoft Internet Information Services 10.0', '#Version: 1.0', '#Date: 2026-10-20 08:00:00', FIELDS,
    ...[1, 2, 3].map((i) => `2026-10-20 08:00:0${i} W3SVC1 ${HOST} 192.0.2.10 GET /api/v1/${tag}/${i} - 443 - 192.0.2.77 Mozilla/5.0 - - 200 0 0 ${100 + i}`), ''].join('\n'))
});

/** Counts the reads of the case record and of its file list from the moment it is called. */
function watchReads(page: Page, id: string) {
  const reads = { story: 0, files: 0 };
  page.on('request', (request) => {
    if (request.method() !== 'GET') return;
    const path = new URL(request.url()).pathname;
    if (path === `/api/cases/${id}`) reads.story += 1;
    else if (path === `/api/cases/${id}/imports`) reads.files += 1;
  });
  return reads;
}

const storyFiles = (page: Page) => page.locator('ol.story li').filter({ hasText: 'File added' });

async function openPopup(page: Page, title: string) {
  await goHome(page);
  await openCase(page, title);
  await expect(page.getByRole('heading', { name: 'Story so far' })).toBeVisible();
  await page.getByRole('button', { name: 'Add files', exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: 'Add files' });
  await expect(dialog).toBeVisible();
  return dialog;
}

/** Picks the file, runs the check, ticks the box, then (optionally) runs `beforeAdd` and presses Add. */
async function addOne(dialog: ReturnType<Page['getByRole']>, file: ReturnType<typeof iisLog>, beforeAdd?: () => Promise<void>) {
  await dialog.getByLabel('Choose files to import').setInputFiles([file]);
  await dialog.getByRole('button', { name: 'Continue' }).click();
  const ack = dialog.getByRole('checkbox', { name: 'Confirm read-only' });
  await expect(ack).toBeVisible({ timeout: 30_000 });
  await ack.check();
  await beforeAdd?.();
  await dialog.getByRole('button', { name: 'Add 1 file', exact: true }).click();
}

test('STORY-01: a file added in the Add files pop-up shows in Story so far at once, with one re-read and no focus move', async ({ page, api }) => {
  await ensureHost(api);
  const title = 'QA Story Refresh';
  const id = await createCase(api, title);
  const dialog = await openPopup(page, title);
  await expect(storyFiles(page)).toHaveCount(0);

  const reads = watchReads(page, id);
  await addOne(dialog, iisLog('01'));
  // Behind the pop-up, while it is still open on the Result step.
  await expect(dialog.locator('.prog-line')).toContainText('Step 3 of 3 · Result', { timeout: 60_000 });
  await expect(storyFiles(page)).toHaveCount(1);
  await expect(storyFiles(page).first()).toContainText('u_ex261001.log');
  await expect(dialog).toBeVisible();
  // One re-read of the case and of its files for the one kept file. The page never went back to its loading text.
  expect(reads).toEqual({ story: 1, files: 1 });
  await expect(page.locator('.loading-state')).toHaveCount(0);
  // Focus is where the pop-up put it (inside it), not pulled to the page behind.
  expect(await page.evaluate(() => !!document.activeElement?.closest('[role="dialog"]'))).toBe(true);

  // Closing the pop-up reads nothing more.
  await dialog.getByRole('button', { name: /^Close/ }).first().click();
  await expect(dialog).toHaveCount(0);
  await expect(storyFiles(page)).toHaveCount(1);
  expect(reads).toEqual({ story: 1, files: 1 });
});

test('STORY-02: a file the server refuses as a duplicate adds nothing to the story and makes no re-read', async ({ page, api }) => {
  await ensureHost(api);
  const title = 'QA Story No Change';
  const id = await createCase(api, title);
  const dialog = await openPopup(page, title);
  const file = iisLog('02');
  const reads = watchReads(page, id);
  // The check passes; then the same file goes into the case by the API, so the pop-up's own import reaches the real server second and is refused as a duplicate.
  await addOne(dialog, file, async () => {
    const first = await importFile(api, id, file.buffer, { name: file.name, importer: 'iis-w3c', host: HOST });
    expect(first.status).toBeLessThan(300);
  });
  await expect(dialog.locator('.prog-line')).toContainText('Step 3 of 3 · Result', { timeout: 60_000 });
  await expect(dialog.locator('.result-section h4').filter({ hasText: 'Not imported' })).toBeVisible();
  await expect(dialog.locator('.result-section h4').filter({ hasText: /^Imported/ })).toHaveCount(0);
  // The page never read the case again: the file the API added is not in its story (it is only there after a reload).
  await page.waitForTimeout(500);
  await expect(storyFiles(page)).toHaveCount(0);
  expect(reads).toEqual({ story: 0, files: 0 });
});

test('STORY-03: a source added in Add data makes one re-read of the case and the page keeps its place', async ({ page, api }) => {
  const title = 'QA Story Add Data';
  const id = await createCase(api, title);
  await goHome(page);
  await openCase(page, title);
  const hub = page.locator('[data-sources-hub]');
  await hub.getByRole('tab', { name: 'Add data', exact: true }).click();
  await hub.getByRole('button', { name: /^Redis/ }).click();
  await hub.getByRole('textbox', { name: 'Server', exact: true }).fill('10.0.0.5');
  await hub.getByRole('textbox', { name: 'Port', exact: true }).fill('6379');
  await hub.getByRole('button', { name: 'Save connection', exact: true }).click();
  await expect(hub.getByRole('status').filter({ hasText: 'Added 10.0.0.5:6379.' })).toBeVisible();
  await hub.getByRole('button', { name: 'Review', exact: true }).click();
  // The wizard looks at the case once before it sends (to be sure it is still open), so only the reads after its first write are the page's re-read.
  const reads = watchReads(page, id);
  let wrote = false;
  let reread = 0;
  page.on('request', (request) => {
    const path = new URL(request.url()).pathname;
    if (!path.startsWith(`/api/cases/${id}`)) return;
    if (request.method() !== 'GET') wrote = true;
    else if (wrote && path === `/api/cases/${id}`) reread += 1;
  });
  await hub.getByRole('button', { name: 'Add 1 source to case' }).click();
  await expect.poll(() => reread, { timeout: 30_000 }).toBe(1);
  await page.waitForTimeout(500);
  // One read of the case after the add (the Sources list that opens after the run reads the file list on its own, so only the case read is counted), no loading text, and the re-read does not pull focus onto the story (the hub itself moves on to the Sources list once the run ends, as before).
  expect(reread).toBe(1);
  expect(reads.story).toBeLessThanOrEqual(2);
  await expect(page.locator('.loading-state')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Story so far' })).toBeVisible();
  expect(await page.evaluate(() => !!document.activeElement?.closest('section[aria-labelledby="home-story"]') || document.activeElement?.id === 'home-story')).toBe(false);
});

test('STORY-04: a file added while a read of the page is slow still ends up in the story', async ({ page, api, allow }) => {
  allow(/423|locked/i, 'the first re-read is answered with "case locked" on purpose, which makes the page read itself again');
  await ensureHost(api);
  const title = 'QA Story Slow Read';
  const id = await createCase(api, title);
  const dialog = await openPopup(page, title);

  // File one is added; its re-read is answered 423 once (the case looks locked), so the page reads itself again. That page read is fetched at once
  // from the real server but its answer is held back, so it carries file one only.
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  let caseReads = 0;
  let held!: () => void;
  const heldSeen = new Promise<void>((resolve) => (held = resolve));
  await page.route(new RegExp(`/api/cases/${id}$`), async (route) => {
    if (route.request().method() !== 'GET') { await route.fallback(); return; }
    caseReads += 1;
    if (caseReads === 1) {
      await route.fulfill({ status: 423, contentType: 'application/json', body: JSON.stringify({ error: 'The case is locked.', reason: 'case-locked' }) });
      return;
    }
    const answer = await route.fetch();
    if (caseReads === 2) { held(); await gate; }
    // A read that is still on its way when the test ends cannot be answered any more: that is not a failure of what is checked here.
    await route.fulfill({ response: answer }).catch(() => undefined);
  });
  await addOne(dialog, iisLog('04'));
  await heldSeen;
  await expect(dialog.locator('.prog-line')).toContainText('Step 3 of 3 · Result', { timeout: 60_000 });

  // File two is added while that page read is still waiting. The story must not take its answer as the last word.
  await dialog.getByRole('button', { name: 'Import more' }).click();
  await addOne(dialog, iisLog('05'));
  await expect(dialog.locator('.prog-line')).toContainText('Step 3 of 3 · Result', { timeout: 60_000 });
  expect(caseReads).toBe(2);
  release();
  await expect(storyFiles(page)).toHaveCount(2);
  expect(caseReads).toBe(3);
  await expect(page.locator('.loading-state')).toHaveCount(0);
});

// ---- coming back to the page (a change this page has no signal for)
const IIS_TEXT = (tag: string) => ['#Software: Microsoft Internet Information Services 10.0', '#Version: 1.0', '#Date: 2026-10-20 08:00:00', FIELDS,
  ...[1, 2, 3].map((i) => `2026-10-20 08:00:0${i} W3SVC1 ${HOST} 192.0.2.10 GET /api/v1/${tag}/${i} - 443 - 192.0.2.77 Mozilla/5.0 - - 200 0 0 ${100 + i}`), ''].join('\n');

/** The real case API adds a file, as another browser tab or another client would: nothing reaches the open page. */
async function addByApi(api: Parameters<typeof importFile>[0], id: string, tag: string) {
  const r = await importFile(api, id, IIS_TEXT(tag), { name: 'u_ex2610' + tag + '.log', importer: 'iis-w3c' });
  expect(r.status, r.text).toBeLessThan(300);
}
/** The page is hidden (the browser tab is left). Only the visibility the page reads is changed; the real handler runs. */
const away = (page: Page) => page.evaluate(() => {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' });
  document.dispatchEvent(new Event('visibilitychange'));
});
/** The person comes back: the tab is shown and the window gets focus (a browser fires both). */
const back = (page: Page) => page.evaluate(() => {
  delete (document as unknown as Record<string, unknown>).visibilityState;
  document.dispatchEvent(new Event('visibilitychange'));
  window.dispatchEvent(new Event('focus'));
});
// The page reads at most once in this long (RETURN_GAP_MS in web/src/lib/storyReturn.ts).
const GAP = 2100;

async function openStory(page: Page, title: string) {
  await goHome(page);
  await openCase(page, title);
  await expect(page.getByRole('heading', { name: 'Story so far' })).toBeVisible();
  await expect(page.locator('.loading-state')).toHaveCount(0);
}

test('STORY-05: a file added through the case API shows in Story so far when the person comes back to the page', async ({ page, api }) => {
  await ensureHost(api);
  const title = 'QA Story Return';
  const id = await createCase(api, title);
  await openStory(page, title);
  await expect(storyFiles(page)).toHaveCount(0);
  // Measure once the page has stopped moving: the same two reads in a row are the place to hold to.
  const panelBox = () => page.locator('section[aria-labelledby="home-story"]').boundingBox();
  let panelBefore = await panelBox();
  await expect.poll(async () => { const now = await panelBox(); const same = JSON.stringify(now) === JSON.stringify(panelBefore); panelBefore = now; return same; }, { intervals: [250] }).toBe(true);
  const headingBefore = await page.getByRole('heading', { name: 'Story so far' }).boundingBox();

  await away(page);
  await addByApi(api, id, '05');
  await page.waitForTimeout(GAP);
  // While the page is hidden nothing shows yet (and nothing was read).
  await expect(storyFiles(page)).toHaveCount(0);
  const reads = watchReads(page, id);
  await back(page);
  await expect(storyFiles(page)).toHaveCount(1);
  await expect(storyFiles(page).first()).toContainText('u_ex261005.log');
  // The visibility change and the focus together made one read of the case and one of its files; the page stayed on screen and focus did not move.
  expect(reads).toEqual({ story: 1, files: 1 });
  await expect(page.locator('.loading-state')).toHaveCount(0);
  expect(await page.evaluate(() => document.activeElement === document.body || !document.activeElement?.closest('section[aria-labelledby="home-story"]'))).toBe(true);
  // Nothing above the story moved: the new line only grows the list.
  const headingAfter = await page.getByRole('heading', { name: 'Story so far' }).boundingBox();
  expect(headingAfter?.y).toBe(headingBefore?.y);
  // The panel keeps its left edge, top and width; only its height grows, by the new line.
  const panelAfter = await page.locator('section[aria-labelledby="home-story"]').boundingBox();
  expect([panelAfter?.x, panelAfter?.y, panelAfter?.width]).toEqual([panelBefore?.x, panelBefore?.y, panelBefore?.width]);
  expect(panelAfter!.height).toBeGreaterThan(panelBefore!.height);
});

test('STORY-06: a failed read on return keeps the story as it was and the next return shows the new file', async ({ page, api, allow }) => {
  allow(/500|Internal Server Error|failed to load resource/i, 'the read on return is answered 500 on purpose');
  await ensureHost(api);
  const title = 'QA Story Return Fails';
  const id = await createCase(api, title);
  await addByApi(api, id, '06a');
  await openStory(page, title);
  await expect(storyFiles(page)).toHaveCount(1);
  const before = await page.locator('ol.story').innerText();

  await addByApi(api, id, '06b');
  let failing = true;
  await page.route(new RegExp(`/api/cases/${id}$`), async (route) => {
    if (failing && route.request().method() === 'GET') { await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'boom' }) }); return; }
    await route.fallback();
  });
  await page.waitForTimeout(GAP);
  await away(page);
  await back(page);
  await page.waitForTimeout(500);
  // The old story, word for word; no error text, no loading text, no alert.
  expect(await page.locator('ol.story').innerText()).toBe(before);
  await expect(page.locator('.loading-state')).toHaveCount(0);
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(storyFiles(page)).toHaveCount(1);

  failing = false;
  await page.waitForTimeout(GAP);
  await away(page);
  await back(page);
  await expect(storyFiles(page)).toHaveCount(2);
});

test('STORY-07: no request storm: a return inside the gap or while hidden reads nothing, five returns together read once', async ({ page, api }) => {
  await ensureHost(api);
  const title = 'QA Story Return Storm';
  const id = await createCase(api, title);
  await openStory(page, title);
  await layoutSettled(page);
  const reads = watchReads(page, id);
  const panel = page.locator('section[aria-labelledby="home-story"]');
  // Measure once the page has stopped moving (fonts, scrollbar, late rows); the same two reads in a row are the place to hold to.
  let rectBefore = await panel.boundingBox();
  await expect.poll(async () => { const now = await panel.boundingBox(); const same = JSON.stringify(now) === JSON.stringify(rectBefore); rectBefore = now; return same; }, { intervals: [250] }).toBe(true);

  // Just read: a return now reads nothing.
  await back(page);
  await page.waitForTimeout(300);
  expect(reads).toEqual({ story: 0, files: 0 });

  // Hidden: even after the gap a focus reads nothing.
  await page.waitForTimeout(GAP);
  await away(page);
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await page.waitForTimeout(300);
  expect(reads).toEqual({ story: 0, files: 0 });

  // Five returns at once: one read.
  await page.evaluate(() => {
    delete (document as unknown as Record<string, unknown>).visibilityState;
    for (let i = 0; i < 5; i++) { document.dispatchEvent(new Event('visibilitychange')); window.dispatchEvent(new Event('focus')); }
  });
  await expect.poll(() => reads.story).toBe(1);
  await page.waitForTimeout(500);
  expect(reads).toEqual({ story: 1, files: 1 });
  // The read found nothing new: the Story so far panel has the same place and size to the pixel (no flicker, no layout shift).
  expect(await panel.boundingBox()).toEqual(rectBefore);
});

test('STORY-08: a case erased in another tab shows as gone on return, and nothing is read after that', async ({ page, api, allow }) => {
  allow(/404|Not Found/i, 'the case was erased on purpose, so the read on return is answered 404');
  const title = 'QA Story Return Erased';
  const id = await createCase(api, title);
  await openStory(page, title);
  const erase = await api('DELETE', `/api/cases/${id}`, { confirm: id }, 'open');
  expect(erase.status, erase.text).toBeLessThan(300);
  await page.waitForTimeout(GAP);
  await away(page);
  await back(page);
  await expect(page.getByRole('alert').filter({ hasText: 'This case could not be found' })).toBeVisible();
  const reads = watchReads(page, id);
  await page.waitForTimeout(GAP);
  await away(page);
  await back(page);
  await page.waitForTimeout(500);
  expect(reads).toEqual({ story: 0, files: 0 });
});

test('STORY-09: a theory saved while the read on return is slow is not lost when that read answers', async ({ page, api }) => {
  const title = 'QA Story Return Theory';
  const id = await createCase(api, title);
  await openStory(page, title);
  const theory = 'The pool ran dry at 08:00';
  // The first read of the theories on return is answered by the real server at once, but its answer (the list before the theory) is held back.
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  let held!: () => void;
  const heldSeen = new Promise<void>((resolve) => (held = resolve));
  let reads = 0;
  await page.route(new RegExp(`/api/cases/${id}/ledger$`), async (route) => {
    if (route.request().method() !== 'GET') { await route.fallback(); return; }
    reads += 1;
    if (reads !== 1) { await route.fallback(); return; }
    const answer = await route.fetch();
    held();
    await gate;
    await route.fulfill({ response: answer }).catch(() => undefined);
  });
  await page.waitForTimeout(GAP);
  await away(page);
  await back(page);
  await heldSeen;

  await page.getByRole('button', { name: 'Add a theory' }).click();
  const drawer = page.getByRole('dialog', { name: 'Ledger' }).or(page.getByRole('complementary', { name: 'Ledger' }));
  await drawer.locator('#ledger-new').fill(theory);
  await drawer.locator('#ledger-new').press('Enter');
  // The theory is in the list (its row is in the compare table, which is closed, so it is counted, not looked at).
  const row = drawer.locator('.theory-text').filter({ hasText: theory });
  await expect(row).toHaveCount(1);

  // Another client adds a second theory through the real API while the read is still held: the held answer does not have it either.
  const other = 'A second client saw the lock wait';
  const added = await api('POST', `/api/cases/${id}/ledger`, { text: other }, 'open');
  expect(added.status, added.text).toBeLessThan(300);

  release();
  // The held answer is older than the save made here, so it is not put in; the list is read once more, which has both theories.
  await expect(drawer.locator('.theory-text').filter({ hasText: other })).toHaveCount(1);
  await expect(row).toHaveCount(1);
  await expect(page.locator('ol.story li').filter({ hasText: theory })).toHaveCount(1);
  await expect(page.locator('ol.story li').filter({ hasText: other })).toHaveCount(1);
});

test('STORY-10: a reload of the page whose health read fails keeps the health checks already in the story', async ({ page, api, allow }) => {
  allow(/500|Internal Server Error|failed to load resource/i, 'the health read of the reload is answered 500 on purpose');
  allow(/409|Conflict/i, 'the case was closed in another tab on purpose, so the page\'s own move is refused');
  const title = 'QA Story Health Fail';
  const id = await createCase(api, title);
  // One saved health check, as the case would hold after a run (the real read is answered with it), so the story has a health line.
  const run = { id: 1, at: '2026-10-20T08:30:00Z', kind: 'sql', label: 'Orders database', status: 'warn', report: null };
  let failing = false;
  await page.route(new RegExp(`/api/cases/${id}/health$`), async (route) => {
    if (route.request().method() !== 'GET') { await route.fallback(); return; }
    if (failing) await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'boom' }) });
    else await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ runs: [run] }) });
  });
  await openStory(page, title);
  const health = page.locator('ol.story li').filter({ hasText: 'Health check on SQL Server' });
  await expect(health).toHaveCount(1);

  // Another tab closes the case; the page's own Close is refused (409) and offers a Reload, which reads the page again.
  const closed = await api('POST', `/api/cases/${id}/close`, undefined, 'open');
  expect(closed.status, closed.text).toBeLessThan(300);
  await page.getByRole('button', { name: 'Close this case' }).click();
  failing = true;
  await page.getByRole('button', { name: 'Reload', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Story so far' })).toBeVisible();
  await expect(page.locator('.loading-state')).toHaveCount(0);
  // The health read of the reload failed: the check stays in the story (it did not become "none").
  await expect(health).toHaveCount(1);
});

test('STORY-11: an older held case, file and health answer cannot replace a newer successful re-read', async ({ page, api }) => {
  const title = 'QA Story Newest Re-read';
  const id = await createCase(api, title);
  await ensureHost(api);
  expect((await importFile(api, id, IIS_TEXT('11a'), { name: 'u_ex261011a.log', importer: 'iis-w3c' })).status).toBeLessThan(300);
  const oldRun = { id: 1, at: '2026-10-20T08:30:00Z', kind: 'sql', label: 'Orders database', status: 'warn', report: null };
  const newRun = { id: 2, at: '2026-10-20T08:45:00Z', kind: 'mongo', label: 'Events database', status: 'ok', report: null };
  await page.route(new RegExp(`/api/cases/${id}/health$`), async (route) => {
    if (route.request().method() !== 'GET') { await route.fallback(); return; }
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ runs: [oldRun] }) });
  });
  await openStory(page, title);
  await expect(storyFiles(page)).toHaveCount(1);
  const oldCase = (await api('GET', `/api/cases/${id}`)).json;
  const oldFiles = (await api('GET', `/api/cases/${id}/imports`)).json;
  expect((await importFile(api, id, IIS_TEXT('11b'), { name: 'u_ex261011b.log', importer: 'iis-w3c' })).status).toBeLessThan(300);
  const newFiles = (await api('GET', `/api/cases/${id}/imports`)).json;

  let armed = false;
  let caseReads = 0, fileReads = 0, healthReads = 0;
  let releaseOldCase!: () => void, releaseNewFiles!: () => void, releaseNewHealth!: () => void;
  let oldCaseSeen!: () => void, newFilesSeen!: () => void, newHealthSeen!: () => void;
  let oldFilesSeen!: () => void, oldHealthSeen!: () => void;
  const held = () => { let release!: () => void; const gate = new Promise<void>((resolve) => (release = resolve)); return { gate, release }; };
  const noticed = () => { let seen!: () => void; const promise = new Promise<void>((resolve) => (seen = resolve)); return { promise, seen }; };
  const oldCaseGate = held(), newFilesGate = held(), newHealthGate = held();
  const oldCaseNotice = noticed(), newFilesNotice = noticed(), newHealthNotice = noticed(), oldFilesNotice = noticed(), oldHealthNotice = noticed();
  releaseOldCase = oldCaseGate.release; releaseNewFiles = newFilesGate.release; releaseNewHealth = newHealthGate.release;
  oldCaseSeen = oldCaseNotice.seen; newFilesSeen = newFilesNotice.seen; newHealthSeen = newHealthNotice.seen; oldFilesSeen = oldFilesNotice.seen; oldHealthSeen = oldHealthNotice.seen;
  const answer = (body: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });

  await page.route(new RegExp(`/api/cases/${id}$`), async (route) => {
    if (!armed || route.request().method() !== 'GET') { await route.fallback(); return; }
    caseReads += 1;
    if (caseReads === 1) { oldCaseSeen(); await oldCaseGate.gate; await route.fulfill(answer(oldCase)); }
    else await route.fulfill({ response: await route.fetch() });
  });
  await page.route(new RegExp(`/api/cases/${id}/imports$`), async (route) => {
    if (!armed || route.request().method() !== 'GET') { await route.fallback(); return; }
    fileReads += 1;
    if (fileReads === 1) { newFilesSeen(); await newFilesGate.gate; await route.fulfill(answer(newFiles)); }
    else { oldFilesSeen(); await route.fulfill(answer(oldFiles)); }
  });
  await page.route(new RegExp(`/api/cases/${id}/health$`), async (route) => {
    if (!armed || route.request().method() !== 'GET') { await route.fallback(); return; }
    healthReads += 1;
    if (healthReads === 1) { newHealthSeen(); await newHealthGate.gate; await route.fulfill(answer({ runs: [oldRun, newRun] })); }
    else { oldHealthSeen(); await route.fulfill(answer({ runs: [oldRun] })); }
  });
  armed = true;
  await page.waitForTimeout(GAP);
  await away(page);
  await back(page);
  await oldCaseNotice.promise;

  // Close starts the newer re-read while the return read is still held. Its case answer arrives first; its file and health answers wait.
  await page.getByRole('button', { name: 'Close this case' }).click();
  await Promise.all([newFilesNotice.promise, newHealthNotice.promise]);
  releaseOldCase();
  await Promise.all([oldFilesNotice.promise, oldHealthNotice.promise]);
  releaseNewFiles();
  releaseNewHealth();

  await expect(page.getByText(/^This case is closed\./)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Reopen this case' })).toBeVisible();
  const count = (label: string) => page.locator('dl.counts dt').filter({ hasText: label }).locator('..').locator('dd');
  await expect(count('Files')).toHaveText('2');
  await expect(count('Health checks')).toHaveText('2');
  await expect(storyFiles(page)).toHaveCount(2);
  await page.waitForTimeout(300);
  await expect(page.getByText(/^This case is closed\./)).toBeVisible();
  await expect(count('Files')).toHaveText('2');
  await expect(count('Health checks')).toHaveText('2');
});
