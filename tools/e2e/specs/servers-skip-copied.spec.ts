import { test, expect } from '../support/fixtures';

test('BL-851: a copy shows which files were reused and Get again requests a fresh copy', async ({ page }) => {
  const machine = 'web-1';
  const dir = '/var/blackbox';
  const kind = 'blackbox';
  const server = {
    id: 'copy-server', name: 'Copy server', host: 'copy.example.test', port: 22, user: 'reader',
    os: 'linux', auth: 'password', hasSecret: true, hostKey: 'test-host-key', transports: ['salt'],
    minionIds: [machine], folders: { blackbox: [dir] }
  };
  const time = '2026-10-20T08:00:00Z';
  const files = Array.from({ length: 5 }, (_, index) => ({ name: 'recording-' + (index + 1) + '.ndjson', size: 100, mtime: time }));
  const bytes = files.reduce((total, file) => total + file.size, 0);
  const requests: { fresh?: boolean; resume?: string }[] = [];
  const jobs = new Map<string, unknown>();

  await page.route('**/api/servers', (route) => route.fulfill({ json: { items: [server] } }));
  await page.route('**/api/servers/copy-server', (route) => route.fulfill({ json: server }));
  await page.route('**/api/servers/copy-server/machines', (route) => route.fulfill({
    json: { machines: [{ id: machine, state: 'accepted', online: true, chosen: true }] }
  }));
  await page.route('**/api/servers/copy-server/test', (route) => route.fulfill({
    json: { host: { os: 'linux', description: '', clockOffset: 0 }, folders: [{ kind, path: dir, ok: true, files: files.length }] }
  }));
  await page.route('**/api/servers/copy-server/sources', (route) => route.fulfill({ json: { found: false, sources: [] } }));
  await page.route('**/api/servers/copy-server/plan', (route) => route.fulfill({ json: { kind, dir, files, bytes, skipped: [] } }));
  await page.route('**/api/servers/copy-server/pulls', (route) => {
    if (route.request().method() !== 'POST') return route.fulfill({ json: { items: [] } });
    requests.push(route.request().postDataJSON());
    const first = requests.length === 1;
    const id = 'job-' + requests.length;
    const job = {
        id, server: server.id, machine, kind, dir, state: 'done', started: time, finished: time,
        result: {
          jobId: id, server: server.id, kind, serverFolder: dir, started: time, finished: time,
          skipped: [], interrupted: false, bytesCopied: first ? 200 : bytes,
          ...(first && { reusedFiles: 3, reusedBytes: 300 }),
          files: files.map(({ name, size }, index) => ({
            name, outName: name, rawBytes: size, outBytes: size, status: 'done',
            ...(first && index < 3 && { reused: true, reusedFrom: 'job-earlier' })
          }))
        }
    };
    jobs.set(id, job);
    return route.fulfill({ status: 202, json: job });
  });
  await page.route(/\/api\/servers\/copy-server\/pulls\/job-\d+$/, (route) => {
    const job = jobs.get(route.request().url().split('/').pop() ?? '');
    return job ? route.fulfill({ json: job }) : route.fulfill({ status: 404, json: { error: 'unknown job' } });
  });

  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  for (const name of ['Use this connection', 'Connect to 1 machine', 'See what they have', 'Copy']) {
    await servers.getByRole('button', { name, exact: true }).click();
  }

  await expect(servers.getByRole('heading', { name: 'Copied to your PC' })).toBeVisible();
  await expect(servers.getByText('3 of 5 files were already on this PC with the same size and date. They were not read from the server. 2 copied now.')).toBeVisible();
  await expect(servers.getByText('Already on this PC 300 B, copied now 200 B')).toBeVisible();
  const details = servers.locator('details').filter({ has: page.getByText('Show files', { exact: true }) });
  await details.getByText('Show files', { exact: true }).click();
  await expect(details.getByText('Already on this PC', { exact: true })).toHaveCount(3);
  await expect(details.getByRole('listitem').first()).toContainText('recording-4.ndjson');

  await servers.getByRole('button', { name: 'Review copied files' }).click();
  const review = page.getByRole('dialog', { name: 'Files copied to your PC' });
  await expect(review.getByText('Files copied now are listed first.')).toBeVisible();
  await expect(review.getByText('Already on this PC', { exact: true })).toHaveCount(3);
  await expect(review.getByRole('listitem').first()).toContainText('recording-4.ndjson');
  await review.getByRole('button', { name: 'Close', exact: true }).click();

  await servers.getByRole('button', { name: 'Get again', exact: true }).click();
  await expect(servers.getByText('Every file was read from the server again into a new folder. Your earlier copy is untouched.')).toBeVisible();
  expect(requests).toHaveLength(2);
  expect(requests[0]).not.toHaveProperty('fresh');
  expect(requests[1]).toHaveProperty('fresh', true);
  expect(requests[1]).not.toHaveProperty('resume');
  await expect(details.getByText('Show files', { exact: true })).toBeVisible();
});
