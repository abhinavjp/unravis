// BL-AUD-077 (D-4 A): the queued-requests lane shows the busiest app pool and names it by the case's label, never by its name.
// The data is synthetic but the path is real: a recording is imported into the demo case through the real import route.
// Path: Home > Open case "Orders API stall, 19 October" > Open the Investigation timeline.
import { test, expect } from '../support/fixtures';
import { goHome, openCase } from '../support/ui';
import { ensureHost, importFile, HOST, type ApiFn } from '../support/api';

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

test('BL-AUD-077 BL-1003: the queued lane names the busiest pool by its label only', async ({ page, api }) => {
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
