import { test, expect } from '../support/fixtures';

// BL-AUD-083: the copy step shows what the approved copy-progress prototype shows while a copy runs: "Estimating time" before a
// speed is known, the help behind "?" on a slow link, and the help beside "Resume the copy" when the copy looks stuck.
// The transport is faked with page.route: no server, no Salt, no SSH.
test('BL-AUD-083: a running copy estimates its time and explains a slow or stuck link', async ({ page }) => {
  const machine = 'web-1';
  const dir = '/var/blackbox';
  const kind = 'blackbox';
  const server = {
    id: 'copy-server', name: 'Copy server', host: 'copy.example.test', port: 22, user: 'reader',
    os: 'linux', auth: 'password', hasSecret: true, hostKey: 'test-host-key', transports: ['salt'],
    minionIds: [machine], folders: { blackbox: [dir] }
  };
  const time = '2026-10-20T08:00:00Z';
  const files = Array.from({ length: 4 }, (_, index) => ({ name: 'recording-' + (index + 1) + '.ndjson', size: 1_000_000, mtime: time }));
  const bytes = files.reduce((total, file) => total + file.size, 0);
  let phase: 'starting' | 'slow' | 'stuck' = 'starting';
  const job = () => ({
    id: 'job-1', server: server.id, machine, kind, dir, state: 'running', started: time,
    progress: {
      file: files[1].name, fileBytes: 200_000, jobBytes: 1_200_000, filesTotal: files.length, filesDone: 1, planBytes: bytes,
      bytesDone: 1_200_000, quietSeconds: phase === 'stuck' ? 200 : 1, ...(phase === 'slow' && { bytesPerSec: 50_000 })
    }
  });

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
  await page.route('**/api/servers/copy-server/pulls', (route) => route.request().method() === 'POST'
    ? route.fulfill({ status: 202, json: job() }) : route.fulfill({ json: { items: [] } }));
  await page.route(/\/api\/servers\/copy-server\/pulls\/job-1$/, (route) => route.fulfill({ json: job() }));

  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  for (const name of ['Use this connection', 'Connect to 1 machine', 'See what they have', 'Copy']) {
    await servers.getByRole('button', { name, exact: true }).click();
  }

  // Running, no speed measured yet: the time chip says it is estimating.
  await expect(servers.getByRole('heading', { name: 'Copying to your PC' })).toBeVisible();
  await expect(servers.getByText('Estimating time', { exact: true })).toBeVisible();

  // A slow link: a real estimate replaces it, and the "?" beside the slow note explains that waiting keeps the files.
  phase = 'slow';
  await expect(servers.getByText('Slow connection, still working')).toBeVisible();
  await expect(servers.getByText(/^about \d+ min left$/)).toBeVisible();
  await expect(servers.getByText('Estimating time', { exact: true })).toHaveCount(0);
  const slowHelp = servers.getByRole('button', { name: 'Help about the slow connection' });
  await expect(slowHelp).toHaveAttribute('aria-expanded', 'false');
  await slowHelp.click();
  await expect(slowHelp).toHaveAttribute('aria-expanded', 'true');
  await expect(servers.getByText('Files come through a slow connection to the server. Your files are kept; waiting does not restart anything.')).toBeVisible();

  // Nothing for 3 minutes: the copy may be stuck; the help beside Resume says what a restart keeps.
  phase = 'stuck';
  // The notice and the source's row both carry the status tag, so each is checked in its own place (strict mode).
  await expect(servers.locator('.copy-notice').getByText('Copy may be stuck')).toBeVisible();
  await expect(servers.locator('tbody.copy-source').getByText('Copy may be stuck')).toBeVisible();
  await expect(servers.getByRole('button', { name: 'Resume the copy' })).toBeVisible();
  const resumeHelp = servers.getByRole('button', { name: 'Help about trying again' });
  await resumeHelp.click();
  await expect(servers.getByText('Files already copied are kept. Only the unfinished file starts again.')).toBeVisible();

  // The same help is reachable with the keyboard: it closes again with Enter.
  await resumeHelp.focus();
  await page.keyboard.press('Enter');
  await expect(servers.getByText('Files already copied are kept. Only the unfinished file starts again.')).toBeHidden();
});
