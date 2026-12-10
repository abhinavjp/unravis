import { test as base, expect, type Page, type TestInfo } from '@playwright/test';
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

// The fixture uses the production HTTP server and action routes, with isolated
// local state and injectable observations/authority, not intercepted responses.
const root = path.resolve(__dirname, '../../..');
const importModule = new Function('url', 'return import(url)') as (url: string) => Promise<any>;
const evidence = path.join(root, 'docs/factory/vision/evidence/board-evidence');
const revision = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
const changed = execFileSync('git', ['status', '--porcelain', '--', 'tools/factory/board', 'tools/e2e/specs/factory-board.spec.ts'],
  { cwd: root, encoding: 'utf8' }).trim().length > 0;
let runStarted = 0;
type Board = any;
type Fixtures = { makeBoard: (options?: object) => Promise<Board> };
const test = base.extend<Fixtures>({
  makeBoard: async ({}, use) => {
    const boards: Board[] = [];
    await use(async (options = {}) => {
      const { startBoard } = await importModule(pathToFileURL(path.join(root, 'tools/e2e/fixtures/factory-board/fixture.mjs')).href);
      const board = await startBoard(options);
      boards.push(board);
      return board;
    });
    for (const board of boards.reverse()) await board.close();
  },
});

test.beforeAll(({}, info) => {
  if (process.env.E2E_EVIDENCE !== '1' || info.workerIndex !== 0) return;
  runStarted = Date.now();
  fs.mkdirSync(evidence, { recursive: true });
  fs.writeFileSync(path.join(evidence, 'journeys.md'),
    `# Board journey evidence\n\nRevision: \`${revision}\`${changed ? ' (with uncommitted board/test changes)' : ''}. Fixture observations and isolated action store unless stated otherwise.\n\n| Journey | State | Viewport | Revision | Result | Screenshots |\n|---|---|---|---|---|---|\n`);
});
test.afterAll(({}, info) => {
  if (process.env.E2E_EVIDENCE === '1' && info.workerIndex === 0 && runStarted) {
    fs.appendFileSync(path.join(evidence, 'journeys.md'), `\nRun time: ${((Date.now() - runStarted) / 1000).toFixed(1)} s.\n`);
  }
});

async function shot(page: Page, info: TestInfo, step: string) {
  if (process.env.E2E_EVIDENCE !== '1') return;
  const id = info.title.split(' ')[0].toLowerCase();
  const name = `${id}-${step}.png`;
  await page.screenshot({ path: info.outputPath(name), fullPage: true, animations: 'disabled' });
  info.attachments.push({ name: `board:${name}`, contentType: 'image/png', path: info.outputPath(name) });
}

test.afterEach(async ({ page }, info) => {
  if (process.env.E2E_EVIDENCE !== '1') return;
  const [id, ...state] = info.title.split(' ');
  const result = info.status === 'passed' ? 'pass' : info.status === 'skipped' ? 'skip' : 'fail';
  const screenshots: string[] = [];
  if (result === 'pass') for (const attachment of info.attachments) {
    if (attachment.name.startsWith('board:') && attachment.path) {
      const name = attachment.name.slice(6);
      fs.copyFileSync(attachment.path, path.join(evidence, name));
      screenshots.push(`[${name}](${name})`);
    }
  }
  const viewport = page.viewportSize();
  fs.appendFileSync(path.join(evidence, 'journeys.md'),
    `| ${id} | ${state.join(' ').replaceAll('|', '/')} | ${viewport?.width ?? '?'}x${viewport?.height ?? '?'} | ${revision.slice(0, 12)} | ${result} | ${screenshots.join(', ')} |\n`);
});

async function home(page: Page, board: Board) {
  await page.goto(board.base + '/');
  await expect(page.getByTestId('state-line')).toBeVisible();
}
async function route(page: Page, board: Board, name: string) {
  await page.goto(`${board.base}/#/${name}`);
  await expect(page.locator('#h1')).toBeAttached();
}
async function nav(page: Page, name: string) {
  await page.locator('#menu summary').click();
  await page.locator(`[data-nav="${name}"]`).click();
}
async function openApproval(page: Page) {
  await page.getByRole('link', { name: 'Review and approve' }).click();
  await expect(page.getByTestId('build-hash')).toBeVisible();
}

test('J1 first look and sources (BL-1080)', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await shot(page, info, 'overview');
  await expect(page.getByTestId('state-line')).toContainText('Stuck');
  await expect(page.getByTestId('state-sentence')).toContainText('failed check');
  await expect(page.locator('#banner')).toContainText('Live, read');
  await expect(page.locator('body')).not.toContainText('Frozen copy');
  await page.getByTestId('three-verified').click();
  await expect(page.getByRole('heading', { name: 'Evidence', exact: true })).toBeVisible();
  await shot(page, info, 'evidence');
});

test('J2 needs you and answer', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await expect(page.getByTestId('inbox-card')).toHaveCount(2);
  await shot(page, info, 'desk');
  await page.getByTestId('inbox-card').filter({ hasText: 'Finished factory' }).getByRole('link', { name: 'Answer' }).click();
  await expect(page.getByTestId('pane')).toContainText('May Claude run live checks itself?');
  await page.getByRole('button', { name: 'Answer', exact: true }).click();
  await expect(page.getByTestId('action-status')).toHaveText('The decision page is ready.');
  await shot(page, info, 'answer-link');
});

test('J3 stuck item to reason', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await shot(page, info, 'stuck');
  await page.getByTestId('ci').filter({ hasText: 'Repair the failed check' }).click();
  await expect(page.getByTestId('panel')).toContainText('Tests failed: expected 200, got 500');
  await expect(page.getByTestId('panel')).toContainText('Waiting for the failed test');
  await shot(page, info, 'reason');
});

test('J4 failed check and ask Claude', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await page.getByTestId('ci').filter({ hasText: 'Repair the failed check' }).click();
  await shot(page, info, 'check');
  await page.getByTestId('panel').getByRole('button', { name: 'Ask Claude' }).click();
  await expect(page.locator('#dr-prompt')).toHaveValue(/alpha/);
  await shot(page, info, 'preview');
  await page.getByRole('button', { name: 'Send to Claude' }).click();
  await expect(page.getByTestId('action-status')).toContainText('Queued');
  expect((await board.store.listRequests()).some((r: any) => r.actionKey === 'judge-key')).toBe(true);
  await shot(page, info, 'queued');
});

test('J5 tell the factory', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await page.locator('#ask').click();
  await page.locator('#cp-type').selectOption('feedback');
  await page.locator('#cp-text').fill('Please inspect the failing test.');
  await shot(page, info, 'compose');
  await page.getByRole('button', { name: 'Tell', exact: true }).click();
  await expect(page.getByTestId('action-status')).toContainText('recorded');
  const touches = fs.readFileSync(path.join(board.root, 'Unravis/factory/touches.jsonl'), 'utf8');
  expect(JSON.parse(touches.trim()).reason).toBe('feedback');
  await shot(page, info, 'recorded');
});

test('J6 efficiency and targets', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await shot(page, info, 'speed');
  await page.getByTestId('three-speed').click();
  await expect(page.getByRole('heading', { name: 'Efficiency' })).toBeVisible();
  await expect(page.locator('main')).toContainText('4 min');
  await expect(page.locator('main')).toContainText('14 min');
  await shot(page, info, 'efficiency');
  await expect(page.locator('main')).toContainText(/5 min|five minutes/);
  await expect(page.locator('main')).toContainText(/15 min|fifteen minutes/);
});

test('J7 hub down and what to do', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'hub' });
  await home(page, board);
  await shot(page, info, 'overview');
  await nav(page, 'health');
  await expect(page.getByTestId('hub-load')).toContainText('not your Claude quota');
  await expect(page.locator('main')).toContainText(/hub.*(unreachable|does not answer|down)/i);
  await expect(page.locator('main')).toContainText(/check|restart|reload/i);
  await shot(page, info, 'health');
});

test('J8 delegated job outcome', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'jobs' });
  await home(page, board);
  await shot(page, info, 'overview');
  await nav(page, 'jobs');
  await shot(page, info, 'jobs');
  await expect(page.locator('main')).toContainText('job-42');
  await expect(page.locator('main')).toContainText('accepted');
  await expect(page.locator('main')).toContainText('Fixed the failed test');
});

test('J9 approve exact build and evidence', async ({ page, context, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await shot(page, info, 'desk');
  await openApproval(page);
  await expect(page.getByTestId('build-hash')).toHaveText(board.build);
  await shot(page, info, 'approval');
  // Continue through the write even if the revision/evidence display is absent.
  await expect.soft(page.locator('main')).toContainText('docs/prototypes/example.html', { timeout: 1000 });
  await expect.soft(page.locator('main')).toContainText('Review evidence', { timeout: 1000 });
  await expect(page.locator('main')).toContainText('Review evidence was not observed');
  const opened = context.waitForEvent('page');
  await page.getByRole('link', { name: 'Open this exact build' }).click();
  const buildPage = await opened;
  await expect(buildPage.locator('body')).toHaveText('the shown build');
  await buildPage.close();
  await page.locator('#live-confirm').fill(board.build.slice(0, 8));
  const response = page.waitForResponse('**/api/actions/approve');
  await page.getByRole('button', { name: 'Approve', exact: true }).click();
  expect((await response).status()).toBe(200);
  await expect(page.getByTestId('action-status')).toHaveText('Approval recorded.');
  expect((await board.store.getRequest((await board.store.listRequests()).find((r: any) => r.actionKey === 'owner-approval').id)).consumed).toBe(true);
  await shot(page, info, 'recorded');
  await page.getByRole('button', { name: 'Close this panel' }).click();
  await page.locator('#brand').click();
  await expect(page.getByTestId('desk-count')).toHaveText('1');
  await expect(page.getByTestId('inbox-card')).toHaveCount(1);
});

test('J9 opens recorded review evidence without a GitHub remote', async ({ page, context, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'review' });
  await home(page, board);
  await openApproval(page);
  await shot(page, info, 'review-evidence');
  const opened = context.waitForEvent('page');
  await page.getByRole('link', { name: 'docs/prototypes/reviews/report.md' }).click();
  const evidencePage = await opened;
  await expect(evidencePage.locator('body')).toContainText('Review report');
  await shot(evidencePage, info, 'review-document');
  await evidencePage.close();
});

test('J10 decision page and earlier answer', async ({ page, context, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await page.getByTestId('inbox-card').filter({ hasText: 'Finished factory' }).getByRole('link', { name: 'Answer' }).click();
  await shot(page, info, 'round');
  await page.getByRole('button', { name: 'Answer', exact: true }).click();
  const popup = context.waitForEvent('page');
  await page.getByRole('link', { name: 'Open decision page' }).click();
  const decision = await popup;
  await decision.waitForLoadState();
  await expect(decision.locator('body')).toContainText('Finished factory');
  await shot(decision, info, 'decision');
  await decision.getByTestId('start').click();
  for (const choice of ['ro', 'both', 'l3', 'min', 'r10']) {
    await decision.getByTestId(`choice-${choice}`).click();
    await decision.getByTestId('next').click();
  }
  await decision.getByTestId('to-final').click();
  await decision.getByTestId('save').click();
  await expect(decision.getByTestId('saved')).toContainText('Saved to');
  expect(fs.existsSync(path.join(board.root, '.forge/factory-complete/decisions/R1.answers.json'))).toBe(true);
  board.expire();
  await page.reload();
  await expect(page.getByTestId('pane')).toContainText('Answered');
  await shot(page, info, 'answered');
});

test('J11 job to work item', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'jobs' });
  await home(page, board);
  await nav(page, 'jobs');
  await shot(page, info, 'jobs');
  await expect(page.getByRole('link', { name: /alpha/i })).toBeVisible();
  await shot(page, info, 'link');
  await page.getByRole('link', { name: /alpha/i }).click();
  await expect(page.getByTestId('pane')).toContainText('Repair the failed check');
});

test('J12 conductor stale and recovery', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'stale' });
  await home(page, board);
  await shot(page, info, 'overview');
  await expect(page.getByTestId('state-line')).toContainText(/conductor|automatic mover/i);
  await expect(page.getByTestId('state-line')).toContainText(/stale|silent|hours| h /i);
  await expect(page.getByTestId('desk-count')).toHaveText(/unknown/i);
  await nav(page, 'health');
  await expect(page.locator('main')).toContainText(/restart|recovery/i);
  await shot(page, info, 'recovery');
});

test('empty desk with no pending work', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'empty' });
  await home(page, board);
  await expect(page.getByTestId('desk-count')).toHaveText('0');
  await expect(page.locator('main')).toContainText('Nothing needs you.');
  await shot(page, info, 'desk');
  await nav(page, 'health');
  await shot(page, info, 'health');
});

for (const [scenario, text] of [
  ['usage', /usage limit/i], ['watchdog', /watchdog.*stale/i],
  ['cloud', /cloud threads.*not visible/i], ['recovery', /recovery underway/i],
  ['advisory', /advisory workflow.*red/i],
] as const) {
  test(`state-${scenario} health finding`, async ({ page, makeBoard }, info) => {
    const board = await makeBoard({ scenario });
    await home(page, board);
    await expect(page.getByTestId('state-line')).not.toContainText('Healthy');
    await shot(page, info, 'overview');
    await nav(page, 'health');
    await expect(page.locator('main')).toContainText(text);
    await shot(page, info, 'health');
  });
}

test('state-healthy idle', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'healthy' });
  await home(page, board);
  await expect(page.getByTestId('state-line')).toContainText('Healthy');
  await expect(page.locator('main')).toContainText('Nothing needs you.');
  await shot(page, info, 'overview');
  await nav(page, 'health');
  await shot(page, info, 'health');
});

test('state-loading waits without numbers or actions', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'loading' });
  await page.goto(board.base);
  await expect(page.locator('main')).toContainText('Reading the factory');
  await expect(page.locator('main')).not.toContainText(/\d/);
  await expect(page.locator('#ask')).toBeDisabled();
  await shot(page, info, 'loading');
  await expect(page.getByTestId('state-line')).toBeVisible();
  await shot(page, info, 'loaded');
});

test('state-disconnected refuses actions', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'unavailable' });
  await page.goto(board.base);
  await expect(page.locator('main')).toContainText('Disconnected');
  await expect(page.locator('main')).toContainText('snapshot is unavailable');
  await expect(page.locator('#ask')).toBeDisabled();
  await shot(page, info, 'disconnected');
});

test('state-connection-lost disables stale actions', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await shot(page, info, 'connected');
  await board.shutdown();
  await expect(page.locator('#ask')).toBeDisabled({ timeout: 2500 });
  await expect(page.locator('body')).toContainText(/disconnected/i);
  await shot(page, info, 'disconnected');
});

test('state-connection-lost on approval disables confirmation', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await openApproval(page);
  await page.locator('#live-confirm').fill(board.build.slice(0, 8));
  await board.shutdown();
  await expect(page.getByRole('button', { name: 'Approve', exact: true })).toBeDisabled({ timeout: 2500 });
  await expect(page.locator('body')).toContainText(/disconnected/i);
  expect((await board.store.listRequests()).find((r: any) => r.actionKey === 'owner-approval').consumed).toBe(false);
  await shot(page, info, 'approval');
});

test('unknown values never become numbers', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ scenario: 'unknown' });
  await home(page, board);
  for (const id of ['desk-count', 'col-n-plan', 'col-n-build', 'col-n-check', 'col-n-done']) {
    await expect(page.getByTestId(id)).toHaveText(/unknown/i);
    await expect(page.getByTestId(id)).not.toContainText(/\d/);
  }
  for (const id of ['three-verified', 'three-speed', 'three-hands']) {
    await expect(page.getByTestId(id).locator('.big')).toHaveText(/unknown/i);
    await expect(page.getByTestId(id).locator('.big')).not.toContainText(/\d/);
  }
  await shot(page, info, 'overview');
  await page.getByTestId('three-speed').click();
  await shot(page, info, 'efficiency');
  // Partial timing rows cannot be shown as current when speed is unknown.
  await expect(page.locator('main')).not.toContainText('4 min');
  await expect(page.locator('main')).not.toContainText('14 min');
});

for (const mode of ['paused', 'below-level']) {
  test(`${mode} approval refusal`, async ({ page, makeBoard }, info) => {
    const board = await makeBoard({ level: mode === 'below-level' ? 0 : 2 });
    if (mode === 'paused') board.pause();
    await home(page, board);
    await openApproval(page);
    await page.locator('#live-confirm').fill(board.build.slice(0, 8));
    await shot(page, info, 'approval');
    await page.getByRole('button', { name: 'Approve', exact: true }).click();
    await expect(page.getByTestId('action-status')).toHaveText(mode === 'paused'
      ? 'The factory is paused.' : 'This action needs autonomy level 1 or higher.');
    expect(board.runCalls.some(([cmd, args]: [string, string[]]) => cmd === 'gh' && args.includes('POST'))).toBe(false);
    await shot(page, info, 'refused');
  });
}

test('double-click sends one request', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await page.locator('#ask').click();
  await page.locator('#cp-text').fill('Inspect the test');
  let requests = 0;
  page.on('request', (req) => { if (req.url().endsWith('/api/actions/tell')) requests++; });
  await shot(page, info, 'ready');
  await page.getByRole('button', { name: 'Tell', exact: true }).dblclick({ delay: 10 });
  await expect(page.getByTestId('action-status')).toContainText('recorded');
  expect(requests).toBe(1);
  expect(fs.readFileSync(path.join(board.root, 'Unravis/factory/touches.jsonl'), 'utf8').trim().split('\n')).toHaveLength(1);
  await shot(page, info, 'recorded');
});

test('stale-tab warns and does not replay', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await page.locator('#ask').click();
  await page.locator('#cp-text').fill('Inspect the test');
  await shot(page, info, 'before');
  board.change();
  let requests = 0;
  page.on('request', (req) => { if (req.url().endsWith('/api/actions/tell')) requests++; });
  await page.getByRole('button', { name: 'Tell', exact: true }).click();
  await expect(page.getByTestId('action-status')).toHaveText('The board changed; look again');
  expect(requests).toBe(1);
  expect(fs.existsSync(path.join(board.root, 'Unravis/factory/touches.jsonl'))).toBe(false);
  await shot(page, info, 'warning');
});

test('reload-mid-approval does not approve', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  await openApproval(page);
  await page.locator('#live-confirm').fill(board.build.slice(0, 8));
  await shot(page, info, 'typed');
  await page.reload();
  await expect(page.locator('#live-confirm')).toBeVisible();
  await expect(page.locator('#live-confirm')).toHaveValue('');
  expect(board.runCalls.some(([cmd, args]: [string, string[]]) => cmd === 'gh' && args.includes('POST'))).toBe(false);
  await shot(page, info, 'reloaded');
});

test('bad-URL is explained', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await route(page, board, 'not-a-page');
  await expect(page.locator('main')).toContainText('There is no page called');
  await shot(page, info, 'bad-page');
  await route(page, board, 'work/%ZZ');
  await expect(page.locator('main')).toContainText('That address could not be read');
  await shot(page, info, 'bad-encoding');
});

for (const color of ['light', 'dark'] as const) {
  test(`narrow-${color} viewport and controls`, async ({ page, makeBoard }, info) => {
    const board = await makeBoard();
    await page.emulateMedia({ colorScheme: color });
    await page.setViewportSize({ width: 390, height: 844 });
    await home(page, board);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    await shot(page, info, 'overview');
    await page.locator('#ask').click();
    await expect(page.locator('#cp-text')).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    await shot(page, info, 'composer');
  });
}

test('keyboard-only and mouse reach every visible control', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  for (const name of ['overview', 'work', 'decisions', 'evidence', 'jobs', 'health', 'efficiency', 'activity', 'approve/factory-complete']) {
    await route(page, board, name);
    await expect(page.locator('#banner')).toContainText('Live, read');
    // The skip link is deliberately off-screen until focused.
    await page.locator('.skip').focus();
    await page.locator('.skip').click({ trial: true });
    await page.locator('#menu summary').click();
    const candidates = page.locator('a[href]:visible, button:visible:not([disabled]), summary:visible');
    const count = await candidates.count();
    expect(count).toBeGreaterThan(0);
    for (let i = 0; i < count; i++) {
      await candidates.nth(i).evaluate((el, index) => el.setAttribute('data-e2e-reach', String(index)), i);
      if (await candidates.nth(i).getAttribute('class') !== 'skip') await candidates.nth(i).click({ trial: true, timeout: 3000 });
    }
    await page.evaluate(() => (document.activeElement as HTMLElement)?.blur());
    const reached = new Set<string>();
    for (let i = 0; i < count * 3 + 12 && reached.size < count; i++) {
      await page.keyboard.press('Tab');
      const key = await page.evaluate(() => document.activeElement?.getAttribute('data-e2e-reach'));
      if (key !== null) reached.add(key);
      if (await page.evaluate(() => document.activeElement?.matches('#menu summary') && !(document.querySelector('#menu') as HTMLDetailsElement).open)) {
        await page.keyboard.press('Enter');
      }
    }
    expect([...Array(count)].map((_, i) => String(i)).filter((i) => !reached.has(i)),
      `unreachable by keyboard on ${name}`).toEqual([]);
    if (name === 'overview') await shot(page, info, 'overview');
    if (name === 'health') await shot(page, info, 'health');
  }
});

test('keyboard-dialog and panel controls', async ({ page, makeBoard }, info) => {
  const board = await makeBoard();
  await home(page, board);
  // Reach the composer without a mouse, then inspect its modal controls.
  for (let i = 0; i < 30; i++) {
    await page.keyboard.press('Tab');
    if (await page.locator('#ask').evaluate((el) => document.activeElement === el)) break;
  }
  await expect(page.locator('#ask')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.locator('#dlg')).toHaveAttribute('open', '');
  await shot(page, info, 'composer');
  async function reachWithin(selector: string) {
    const controls = page.locator(`${selector} a[href]:visible, ${selector} button:visible:not([disabled])`);
    const count = await controls.count();
    expect(count).toBeGreaterThan(0);
    for (let i = 0; i < count; i++) {
      await controls.nth(i).evaluate((el, n) => el.setAttribute('data-e2e-modal', String(n)), i);
      await controls.nth(i).click({ trial: true, timeout: 3000 });
    }
    const reached = new Set<string>();
    for (let i = 0; i < count * 3 + 12 && reached.size < count; i++) {
      await page.keyboard.press('Tab');
      const value = await page.evaluate(() => document.activeElement?.getAttribute('data-e2e-modal'));
      if (value !== null) reached.add(value);
    }
    expect([...Array(count)].map((_, i) => String(i)).filter((n) => !reached.has(n))).toEqual([]);
  }
  await reachWithin('#dlg');
  await page.getByRole('button', { name: 'Close this panel' }).click();
  await page.getByTestId('ci').filter({ hasText: 'Repair the failed check' }).click();
  await shot(page, info, 'panel');
  await reachWithin('#panel');
  await page.getByTestId('panel-back').click();
  await nav(page, 'health');
  await page.getByRole('button', { name: 'Run', exact: true }).click();
  await shot(page, info, 'run-confirmation');
  await reachWithin('#dlg');
  await page.getByRole('button', { name: 'Run now' }).click();
  await expect(page.getByTestId('action-status')).toContainText(/written|done/i);
  expect(board.runCalls.some(([cmd]: [string]) => cmd === 'schtasks')).toBe(true);
});

test('ask-below-level is refused without queuing', async ({ page, makeBoard }, info) => {
  const board = await makeBoard({ level: 1 });
  await home(page, board);
  await page.getByTestId('ci').filter({ hasText: 'Repair the failed check' }).click();
  await shot(page, info, 'panel');
  await page.getByTestId('panel').getByRole('button', { name: 'Ask Claude' }).click();
  await expect(page.getByTestId('action-status')).toHaveText('This action needs autonomy level 2 or higher.');
  expect((await board.store.listRequests()).some((r: any) => r.actionKey === 'judge-key')).toBe(false);
  await shot(page, info, 'refused');
});

test('real-collector CLI smoke', async ({ page }, info) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'board-real-smoke-'));
  const child = spawn(process.execPath, ['tools/factory/factory.mjs', 'board', 'serve', '--port', '0'], {
    cwd: root, env: { ...process.env, HOME: dir, LOCALAPPDATA: dir, GH_CONFIG_DIR: dir,
      HUB_TOKEN_FILE: path.join(dir, 'no-token'), HUB_ENV: path.join(dir, 'no-hub') },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  try {
    const url = await new Promise<string>((resolve, reject) => {
      let output = '';
      const timer = setTimeout(() => reject(new Error('Board server did not start in 10 seconds')), 10000);
      child.stdout.on('data', (chunk) => {
        output += chunk;
        const match = /http:\/\/127\.0\.0\.1:\d+\//.exec(output);
        if (match) { clearTimeout(timer); resolve(match[0]); }
      });
      child.once('exit', (code) => { clearTimeout(timer); reject(new Error(`Board server exited ${code}`)); });
    });
    await page.goto(url);
    await expect(page.getByTestId('state-line')).toBeVisible({ timeout: 45000 });
    await expect(page.locator('#banner')).toContainText('Live, read');
    // Live observations are intentionally not copied into the evidence directory.
  } finally {
    child.kill();
    await new Promise<void>((resolve) => child.exitCode !== null ? resolve() : child.once('exit', () => resolve()));
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
