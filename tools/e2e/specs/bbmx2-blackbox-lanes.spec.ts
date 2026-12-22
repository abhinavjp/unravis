// BBMX-2: the buttons of the Blackbox lanes on the Investigation timeline, each pressed by its data hook with what it changes checked
// afterwards: Try again after a failed read, Reset to the starting lanes, a lane's x, Undo, and Done in the Choose lanes picker.
// Path: Home > Open case "Orders API stall, 19 October" > Open the Investigation timeline. The test starts at home.
// The data is REAL: the same one-hour recording as ui-lanes.spec.ts is imported into the demo case through the real import route, so the
// lanes answer from the case's own files. Only the first lanes read is refused by the test (MOCK /series answered 500), to show Try again.
import { test, expect } from '../support/fixtures';
import { goHome, openCase } from '../support/ui';
import { ensureHost, importFile, HOST, type ApiFn } from '../support/api';

test.use({ demoOptions: { cases: true } });

const CASE_TITLE = 'Orders API stall, 19 October';

/** One hour, a sample every 30 s. Minutes 20-30: the recorder was off. Redis down 35-45, MongoDB refused 40-50. */
function recording(): string {
  const t0 = Date.parse('2026-10-20T08:00:00Z');
  const out: string[] = [];
  let seq = 0;
  for (let i = 0; i < 120; i++) {
    const min = i / 2;
    if (min >= 20 && min < 30) continue;
    // The recorder started again after its gap: a second run.
    const run = min < 30 ? 'run-1' : 'run-2';
    seq = min === 30 ? 1 : seq + 1;
    const redisDown = min >= 35 && min < 45;
    const mongoRefused = min >= 40 && min < 50;
    const s: Record<string, unknown> = {
      v: 1, run, seq, t: new Date(t0 + i * 30_000).toISOString().replace('.000Z', 'Z'),
      cpu: 20 + (i % 5) + (min >= 40 && min < 50 ? 45 : 0),
      memAvail: Math.round((3 + (i % 7) * 0.1) * 2 ** 30),
      diskQueue: 0.4, diskMs: 4 + (i % 3), diskFreePct: 61,
      sqlHost: { instances: [{ instance: 'MSSQLSERVER', processesBlocked: 0, userConnections: 30 + (i % 4) }] },
      redis: redisDown
        ? { state: 'down' }
        : { state: 'ok', words: { role: 'master' }, numbers: { used_memory: 1.5e9 + i * 1e6, connected_clients: 40 + (i % 3), instantaneous_ops_per_sec: 900 + (i % 10) * 10, uptime_in_seconds: 86_400 + i * 30 } },
      mongo: mongoRefused
        ? { state: 'denied' }
        : { state: 'ok', status: { uptimeSec: 500_000 + i * 30, connCurrent: 20 + (i % 5), asserts: i }, cache: { cacheUsedPct: 55 + (i % 3), cacheDirtyPct: 2 } }
    };
    out.push(JSON.stringify(s));
  }
  return out.join('\n') + '\n';
}

/** Imports the recording into the demo case. */
async function seed(api: ApiFn): Promise<void> {
  await ensureHost(api);
  const list = await api('GET', '/api/cases');
  const rows: Array<{ id: string; title: string }> = Array.isArray(list.json) ? list.json : (list.json?.cases ?? list.json?.items ?? []);
  const row = rows.find((c) => c.title === CASE_TITLE);
  if (!row) throw new Error('The demo case is missing: ' + list.text.slice(0, 200));
  const res = await importFile(api, row.id, recording(), { name: 'bb-20261020-08.ndjson', importer: 'blackbox-source', host: HOST });
  if (res.status >= 300) throw new Error('The recording was refused: ' + res.status + ' ' + res.text.slice(0, 300));
}

test('BBMX-2by: the lanes read again on Try again, Reset gives the starting lanes, a lane hides on its x and Undo brings it back, and Done closes the picker', async ({ page, api, allow }) => {
  allow(/status of 500/, 'the first lanes read is refused on purpose to show Try again');
  let fail = true;
  await page.route(/\/series\?/, (route) => (fail ? route.fulfill({ status: 500, json: { error: 'The recording could not be read (test).' } }) : route.continue()));
  await seed(api);
  await page.reload();
  await goHome(page);
  await openCase(page, CASE_TITLE);
  await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  const bbl = page.getByTestId('bbl');
  const lanes = bbl.locator('.lane');
  const names = () => lanes.locator('.name b').allInnerTexts();

  const alert = bbl.getByRole('alert');
  await expect(alert).toContainText('The Blackbox recording could not be read.');
  await expect(lanes).toHaveCount(0);
  fail = false;
  await alert.locator('[data-bbl-retry]').click();
  await expect(alert).toHaveCount(0);
  await expect(lanes.first()).toBeVisible();

  await bbl.locator('[data-bbl-reset]').click();
  await expect(lanes).toHaveCount(8);
  await expect(bbl.getByRole('status').filter({ hasText: 'Reset to the starting lanes' })).toBeVisible();

  const before = await names();
  await bbl.locator('[data-bbl-hide]').first().click();
  await expect(lanes).toHaveCount(7);
  await expect(bbl.getByRole('status').filter({ hasText: 'Hid the lane "' + before[0] + '".' })).toBeVisible();
  await bbl.locator('[data-bbl-undo]').click();
  await expect(lanes).toHaveCount(8);
  expect(await names()).toEqual(before);

  await bbl.getByTestId('bbl-choose').click();
  const picker = page.getByRole('dialog', { name: 'Choose lanes' });
  await expect(picker).toBeVisible();
  await picker.locator('[data-bbl-picker-done]').click();
  await expect(picker).toBeHidden();
  await expect(lanes).toHaveCount(8);
});
