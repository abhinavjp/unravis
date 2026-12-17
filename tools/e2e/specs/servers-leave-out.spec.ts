import { test, expect } from '../support/fixtures';

// BL-830: a log file the plain-text pull cannot read (a UTF-16 SQL Server ERRORLOG) shows the plain reason and a "Leave it out"
// button, and pressing it finishes the copy without asking the server again. The transport is faked with page.route: no server,
// no Salt, no SSH. The job answers the way the backend does (state failed, the file failed with reason not-plain-text).
test('BL-830: Leave it out on an ERRORLOG that is not plain text finishes the copy with the other files', async ({ page }) => {
  const machine = 'sql-1';
  const dir = 'D:\\MSSQL\\Log';
  const server = {
    id: 'sql-server', name: 'SQL server', host: 'salt.example.test', port: 22, user: 'reader',
    os: 'windows', auth: 'password', hasSecret: true, hostKey: 'test-host-key', transports: ['salt'],
    minionIds: [machine], folders: { sql: [dir] }
  };
  const time = '2026-10-20T08:00:00Z';
  const files = [{ name: 'ERRORLOG', size: 4000, mtime: time }, { name: 'SQLAGENT.OUT', size: 2000, mtime: time }];
  const bytes = files.reduce((total, file) => total + file.size, 0);
  const posts: unknown[] = [];
  const job = {
    id: 'job-1', server: server.id, machine, kind: 'sqlserver', dir, state: 'failed', started: time, finished: time,
    result: {
      jobId: 'job-1', server: server.id, kind: 'sqlserver', serverFolder: dir, started: time, finished: time, skipped: [], interrupted: false,
      bytesCopied: 2000,
      files: [
        { name: 'ERRORLOG', outName: 'ERRORLOG', rawBytes: 0, outBytes: 0, status: 'failed', reason: 'not-plain-text' },
        { name: 'SQLAGENT.OUT', outName: 'SQLAGENT.OUT', rawBytes: 2000, outBytes: 2000, status: 'done' }
      ]
    }
  };

  await page.route('**/api/servers', (route) => route.fulfill({ json: { items: [server] } }));
  await page.route('**/api/servers/sql-server', (route) => route.fulfill({ json: server }));
  await page.route('**/api/servers/sql-server/machines', (route) => route.fulfill({
    json: { machines: [{ id: machine, state: 'accepted', online: true, chosen: true }] }
  }));
  await page.route('**/api/servers/sql-server/test', (route) => route.fulfill({
    json: { host: { os: 'windows', description: '', clockOffset: 0 }, folders: [{ kind: 'sql', path: dir, ok: true, files: files.length }] }
  }));
  await page.route('**/api/servers/sql-server/sources', (route) => route.fulfill({ json: { found: false, sources: [] } }));
  await page.route('**/api/servers/sql-server/plan', (route) => route.fulfill({ json: { kind: 'sqlserver', dir, files, bytes, skipped: [] } }));
  await page.route('**/api/servers/sql-server/pulls', (route) => {
    if (route.request().method() !== 'POST') return route.fulfill({ json: { items: [] } });
    posts.push(route.request().postDataJSON());
    return route.fulfill({ status: 202, json: job });
  });
  await page.route(/\/api\/servers\/sql-server\/pulls\/job-1$/, (route) => route.fulfill({ json: job }));

  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  for (const name of ['Use this connection', 'Connect to 1 machine', 'See what they have', 'Copy']) {
    await servers.getByRole('button', { name, exact: true }).click();
  }

  // The copy ends with the unreadable log named, its plain reason, and the one way forward.
  await expect(servers.getByRole('heading', { name: 'Copy finished' })).toBeVisible();
  await expect(servers.getByText('Done, some files not copied')).toBeVisible();
  await expect(servers.getByText('Unravis cannot read this log file yet. Waiting will not fix it, so leave it out. The other files are fine.')).toBeVisible();
  const leaveOut = servers.getByRole('button', { name: 'Leave it out', exact: true });
  await expect(leaveOut).toBeEnabled();
  expect(posts).toHaveLength(1);
  // Every request that is not a read and goes to the servers API after the click is recorded (as in screen-gaps), so a retry,
  // a cancel or any other write is caught, not only a second POST to /pulls.
  const writesAfter: string[] = [];
  page.on('request', (r) => { if (r.method() !== 'GET' && r.url().includes('/api/servers')) writesAfter.push(r.method() + ' ' + r.url()); });
  await leaveOut.click();

  // Leaving it out finishes the copy at once: step 7 lists it under what was left out, and the server was not asked again.
  await expect(servers.getByRole('heading', { name: 'In your timeline' })).toBeVisible();
  const leftOutPanel = servers.locator('.sv-panel').filter({ has: page.getByRole('heading', { name: 'What was left out' }) });
  await expect(leftOutPanel).toBeVisible();
  await expect(leftOutPanel.getByText('ERRORLOG', { exact: true })).toBeVisible();
  await expect(leftOutPanel.getByText('Left out', { exact: true })).toBeVisible();
  await expect(servers.getByRole('button', { name: 'Leave it out', exact: true })).toHaveCount(0);
  expect(posts).toHaveLength(1);
  expect(writesAfter).toEqual([]);
});
