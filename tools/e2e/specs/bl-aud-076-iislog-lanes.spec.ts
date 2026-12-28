// BL-AUD-076: the IIS request log lanes of the Investigation timeline. The data is synthetic but the path is real: a recording is
// imported into the demo case through the real import route, and the lanes and the Site list answer from the case's own files.
// Path: Home > Open case "Orders API stall, 19 October" > Open the Investigation timeline > Choose lanes.
import { test, expect } from '../support/fixtures';
import { goHome, openCase } from '../support/ui';
import { ensureHost, importFile, HOST, type ApiFn } from '../support/api';

test.use({ demoOptions: { cases: true } });

const CASE_TITLE = 'Orders API stall, 19 October';

/** Ten minutes, a sample every 15 s, two websites. */
function recording(): string {
  const t0 = Date.parse('2026-10-20T08:00:00Z');
  const out: string[] = [];
  for (let i = 0; i < 40; i++) {
    out.push(JSON.stringify({
      v: 1, run: 'run-1', seq: i + 1, t: new Date(t0 + i * 15_000).toISOString().replace('.000Z', 'Z'), cpu: 20,
      iisLog: { coverSec: 15, sites: [
        { name: 'W3SVC1', requests: 100 + i, status5xx: i % 3, p95Ms: 400, over5s: 0, timed: 100 },
        { name: 'W3SVC2', requests: 7, status5xx: 2, p95Ms: 9000, over5s: 1, timed: 7 }
      ] }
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

test('BL-AUD-076: an IIS log lane is added from the picker and the Site list changes which site it reads', async ({ page, api }) => {
  await seed(api);
  await page.reload();
  await goHome(page);
  await openCase(page, CASE_TITLE);
  await page.getByRole('button', { name: 'Open the Investigation timeline' }).click();
  const bbl = page.getByTestId('bbl');
  await bbl.getByTestId('bbl-choose').click();
  const picker = page.getByRole('dialog', { name: 'Choose lanes' });
  await picker.getByRole('checkbox', { name: /IIS log: requests/ }).check();
  await expect(picker.locator('[data-bbl-site] option')).toHaveText(['W3SVC1', 'W3SVC2']);
  await picker.locator('[data-bbl-site]').selectOption('W3SVC2');
  await picker.locator('[data-bbl-picker-done]').click();
  const lane = bbl.locator('.lane').filter({ hasText: 'IIS log: requests (W3SVC2)' });
  await expect(lane).toBeVisible();
  await expect(lane.locator('svg path').first()).toBeAttached();
});
