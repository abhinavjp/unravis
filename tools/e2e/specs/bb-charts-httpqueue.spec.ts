// BL-AUD-077 (BL-1003): the "Waiting requests per pool" cards on the Blackbox charts, built from
// web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html. Starts at home: the Blackbox drawer, the web-a row (this PC, the demo
// recording with three pools; OrdersPool queues from minute 20 to 35 with a turned-away burst), its charts.
// More than five pools, and an unread group, are made by editing the real series answer.
// covers: data-httpq-copy
import type { Page, Route } from '@playwright/test';
import { test, expect } from '../support/fixtures';
import { openChartsFromRow } from '../support/bbStatus';
import { goHome, openCase } from '../support/ui';
import { ensureHost, importFile, HOST, type ApiFn } from '../support/api';

test.use({ demoOptions: { cases: false } });

type Line = { key: string; group: string; label: string; unit: string; points: number[][] };
type Answer = { truncated?: boolean; lines: Line[]; groups: Array<{ group: string; read: number; missing: number; slow: number; busy: number }> };

async function editSeries(page: Page, edit: (a: Answer) => void) {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route: Route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = (await response.json()) as Answer;
    edit(answer);
    await route.fulfill({ response, json: answer });
  });
}

async function openPoolCards(page: Page) {
  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await charts.getByRole('button', { name: 'Last 24 hours' }).click();
  const cards = charts.getByTestId('bb-httpq');
  await expect(cards).toBeVisible();
  return { charts, cards };
}

test('BL-AUD-077 Waiting requests per pool: status, legend, strips, numbers, help and the machine-wide card', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const { cards } = await openPoolCards(page);

  await expect(cards.getByRole('heading', { name: 'Waiting requests per pool' })).toBeVisible();
  const status = cards.getByTestId('bb-httpq-status');
  await expect(status).toHaveAttribute('data-tone', 'bad');
  await expect(status).toContainText('OrdersPool');
  await expect(status).toContainText('Turned away: count not confirmed yet.');
  // Hedged until the live read proves whether RejectedRequests is per reading or a running total (BL-1003 P-03).
  await expect(status).toContainText('OrdersPool shows requests turned away, first seen at');
  await expect(cards.getByTestId('bb-httpq-cut')).toHaveCount(0);

  // The legend: busiest first; pressing a pool marks it, pressing again unmarks.
  const marks = cards.getByTestId('bb-httpq-mark');
  await expect(marks.first()).toHaveAttribute('data-pool', 'OrdersPool');
  await marks.first().click();
  await expect(marks.first()).toHaveAttribute('aria-pressed', 'true');
  await marks.first().click();
  await expect(marks.first()).toHaveAttribute('aria-pressed', 'false');

  // The four strips are drawn; Numbers opens the table with the counter name.
  await expect(cards.locator('[data-testid="bb-httpq-plot"][data-strip="p0"]')).toBeVisible();
  const numbers = cards.locator('[data-testid="bb-httpq-numbers"][data-strip="p0"]');
  await numbers.locator('summary').click();
  await expect(numbers).toContainText('Counter name: CurrentQueueSize');
  await expect(numbers.getByRole('row', { name: /OrdersPool/ })).toBeVisible();

  // Help opens and closes.
  const help = cards.getByTestId('bb-httpq-help');
  await help.click();
  await expect(help).toHaveAttribute('aria-expanded', 'true');
  await cards.getByTestId('bb-httpq-help-close').click();
  await expect(help).toHaveAttribute('aria-expanded', 'false');

  // The machine-wide card stayed at 0 in the demo: its strips fold behind Show chart.
  const machine = cards.getByTestId('bb-httpq-machine');
  await expect(machine).toContainText('All three lines stayed at 0.');
  const expand = machine.locator('[data-testid="bb-httpq-expand"][data-strip="m0"]');
  await expand.click();
  await expect(machine.locator('[data-testid="bb-httpq-plot"][data-strip="m0"]')).toBeVisible();
  await machine.locator('[data-testid="bb-httpq-expand"][data-strip="m0"]').click();
  await expect(machine.locator('[data-testid="bb-httpq-plot"][data-strip="m0"]')).toHaveCount(0);

  // Show only queueing pools: OrdersPool alone, with the answer and Show all pools.
  const only = cards.getByTestId('bb-httpq-only');
  await only.click();
  await expect(only).toHaveAttribute('aria-pressed', 'true');
  await expect(cards.getByTestId('bb-httpq-answer')).toContainText('Showing 1 queueing pool: OrdersPool');
  await expect(marks).toHaveCount(1);
  await cards.getByTestId('bb-httpq-showall').click();
  await expect(marks).toHaveCount(3);

  // The doors.
  const doors = cards.getByTestId('bb-httpq-doors');
  await doors.locator('summary').click();
  for (const which of ['cli', 'mcp', 'code']) {
    const btn = doors.locator(`[data-httpq-copy="${which}"]`);
    await btn.click();
    await expect(btn).toHaveText('Copied');
  }
});

test('BL-AUD-077 Waiting requests per pool: arriving requests read per second, and a cut answer says lines may be missing', async ({ page }) => {
  await editSeries(page, (a) => {
    a.truncated = true;
    for (const l of a.lines) if (/^http\.[^.]+\.arrivalRate$/.test(l.key)) l.points = l.points.map((p) => [p[0], 5, 5, 5]);
  });
  const { cards } = await openPoolCards(page);
  await expect(cards.getByTestId('bb-httpq-cut')).toHaveText('There are more counters than one answer can carry. Some are not listed.');
  // The strip of the fourth pool field, found by the heading it is labelled by (a has: locator chained from cards looks for cards inside it).
  const arriving = cards.locator('section.strip[aria-labelledby="hpc-h-p3"]');
  await expect(arriving.locator('h4')).toHaveText('Requests arriving');
  await expect(arriving.locator('.unit')).toHaveText('requests/sec');
});

test('BL-AUD-077 Waiting requests per pool: past five pools, a chooser and thin lines', async ({ page }) => {
  await editSeries(page, (a) => {
    const src = a.lines.filter((l) => l.key.startsWith('http.DefaultAppPool.'));
    for (let i = 1; i <= 5; i++) {
      for (const l of src) a.lines.push({ ...l, key: l.key.replace('DefaultAppPool', 'Tenant' + i + 'Pool'), label: l.label.replace('DefaultAppPool', 'Tenant' + i + 'Pool') });
    }
  });
  const { cards } = await openPoolCards(page);
  const marks = cards.getByTestId('bb-httpq-mark');
  await expect(marks).toHaveCount(5);
  const choose = cards.getByTestId('bb-httpq-choose');
  await expect(choose).toHaveText('Choose pools (5 of 8)');
  await choose.click();
  const dialog = page.locator('dialog.chooser[open]');
  await expect(dialog).toBeVisible();
  await dialog.locator('[data-testid="bb-httpq-pick"][data-pool="Tenant5Pool"]').check();
  await dialog.getByTestId('bb-httpq-chooser-done').click();
  await expect(marks).toHaveCount(6);
  await choose.click();
  await dialog.getByTestId('bb-httpq-busiest5').click();
  await expect(dialog.locator('[data-testid="bb-httpq-pick"]:checked')).toHaveCount(5);
  await dialog.getByTestId('bb-httpq-chooser-close').click();
  await expect(page.locator('dialog.chooser[open]')).toHaveCount(0);
  await expect(marks).toHaveCount(6);
  const thin = cards.getByTestId('bb-httpq-thin');
  await thin.click();
  await expect(thin).toHaveAttribute('aria-pressed', 'true');
});

test('BL-AUD-077 Waiting requests per pool: an unread group says so, no IIS says nothing to do', async ({ page }) => {
  let mode: 'unread' | 'none' = 'unread';
  await editSeries(page, (a) => {
    a.lines = a.lines.filter((l) => l.group !== 'http');
    a.groups = a.groups.filter((g) => g.group !== 'http');
    a.groups.push(mode === 'unread' ? { group: 'http', read: 0, missing: 5, slow: 0, busy: 0 } : { group: 'http', read: 5, missing: 0, slow: 0, busy: 0 });
  });
  const { charts, cards } = await openPoolCards(page);
  await expect(cards.getByTestId('bb-httpq-unread')).toContainText('Not read: waiting requests.');
  mode = 'none';
  await charts.getByRole('button', { name: 'Last 6 hours' }).click();
  await expect(cards.getByTestId('bb-httpq-noiis')).toContainText('No web server queues here.');
});

// BL-AUD-077 (D-4 A): the queued-requests lane shows the busiest app pool and names it by the case's label, never by its name.
// The data is synthetic but the path is real: a recording is imported into the demo case through the real import route.
// Path: Home > Open case "Orders API stall, 19 October" > Open the Investigation timeline.
test.describe('BL-AUD-077 the queued lane on the Investigation timeline', () => {
  test.use({ demoOptions: { cases: true } });

  const CASE_TITLE = 'Orders API stall, 19 October';

  /** Ten minutes, a sample every 15 s, two app pools; the second queues more. */
  function recording(): string {
    const t0 = Date.parse('2026-10-20T08:00:00Z');
    const out: string[] = [];
    for (let i = 0; i < 40; i++) {
      out.push(JSON.stringify({
        v: 1, run: 'run-1', seq: i + 1, t: new Date(t0 + i * 15_000).toISOString().replace('.000Z', 'Z'), cpu: 20,
        http: { queues: [{ pool: 'QuietPool', currentQueueSize: 1 }, { pool: 'BusyPool', currentQueueSize: i }] }
      }));
    }
    return out.join('\n') + '\n';
  }

  async function seed(api: ApiFn): Promise<void> {
    await ensureHost(api);
    const list = await api('GET', '/api/cases');
    const rows: Array<{ id: string; title: string }> = Array.isArray(list.json) ? list.json : (list.json?.cases ?? list.json?.items ?? []);
    const row = rows.find((c) => c.title === CASE_TITLE);
    if (!row) throw new Error('The demo case is missing: ' + list.text.slice(0, 200));
    const res = await importFile(api, row.id, recording(), { name: 'bb-20261020-08.ndjson', importer: 'blackbox-source', host: HOST });
    if (res.status >= 300) throw new Error('The recording was refused: ' + res.status + ' ' + res.text.slice(0, 300));
  }

  test('BL-AUD-077: the queued lane names the busiest pool by its label only', async ({ page, api }) => {
    await seed(api);
    await page.reload();
    await goHome(page);
    await openCase(page, CASE_TITLE);
    await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
    const bbl = page.getByTestId('bbl');
    const lane = bbl.locator('.lane').filter({ hasText: 'Web requests queued' });
    await expect(lane.locator('[data-bbl-pool]')).toHaveText(/^Pool pool-[0-9a-f]+ \(a label of this case, never the pool name\)$/);
    await expect(lane).toContainText('39');
    await expect(bbl).not.toContainText('BusyPool');
  });
});
