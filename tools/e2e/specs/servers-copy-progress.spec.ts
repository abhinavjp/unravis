import type { Page } from '@playwright/test';
import { test, expect } from '../support/fixtures';

// BL-AUD-083: the copy step shows what the approved copy-progress prototype shows while a copy runs: "Estimating time" before a
// speed is known, the help behind "?" on a slow link, and the help beside "Resume the copy" when the copy looks stuck.
// The transport is faked with page.route: no server, no Salt, no SSH.
type Phase = { now: 'starting' | 'slow' | 'quiet' | 'stuck' };

/** Fakes one saved Salt master with one machine and a running copy whose progress follows `phase.now`. */
async function fakeCopyServer(page: Page, phase: Phase) {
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
  const job = () => ({
    id: 'job-1', server: server.id, machine, kind, dir, state: 'running', started: time,
    progress: {
      file: files[1].name, fileBytes: 200_000, jobBytes: 1_200_000, filesTotal: files.length, filesDone: 1, planBytes: bytes,
      bytesDone: 1_200_000, quietSeconds: phase.now === 'stuck' ? 200 : phase.now === 'quiet' ? 45 : 1, ...(phase.now === 'slow' && { bytesPerSec: 50_000 })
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
}

test('BL-AUD-083: a running copy estimates its time and explains a slow or stuck link', async ({ page }) => {
  const phase: Phase = { now: 'starting' };
  await fakeCopyServer(page, phase);
  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  for (const name of ['Use this connection', 'Connect to 1 machine', 'See what they have', 'Copy']) {
    await servers.getByRole('button', { name, exact: true }).click();
  }

  // Running, no speed measured yet: the time chip says it is estimating.
  await expect(servers.getByRole('heading', { name: 'Copying to your PC' })).toBeVisible();
  await expect(servers.getByText('Estimating time', { exact: true })).toBeVisible();

  // A slow link: a real estimate replaces it, and the "?" beside the slow note explains that waiting keeps the files.
  phase.now = 'slow';
  await expect(servers.getByText('Slow connection, still working')).toBeVisible();
  await expect(servers.getByText(/^about \d+ min left$/)).toBeVisible();
  await expect(servers.getByText('Estimating time', { exact: true })).toHaveCount(0);
  const slowHelp = servers.getByRole('button', { name: 'Help about the slow connection' });
  await expect(slowHelp).toHaveAttribute('aria-expanded', 'false');
  await slowHelp.click();
  await expect(slowHelp).toHaveAttribute('aria-expanded', 'true');
  await expect(servers.getByText('Files come through a slow connection to the server. Your files are kept; waiting does not restart anything.')).toBeVisible();

  // Nothing for 3 minutes: the copy may be stuck; the help beside Resume says what a restart keeps.
  phase.now = 'stuck';
  // The notice and the source's row both carry the status tag, so each is checked in its own place (strict mode).
  await expect(servers.locator('.copy-notice').getByText('Copy may be stuck')).toBeVisible();
  await expect(servers.locator('tbody.copy-source').getByText('Copy may be stuck')).toBeVisible();
  // A stuck copy is not estimating: the time chip says nothing beside "Copy may be stuck" (review of BL-AUD-083).
  await expect(servers.getByText('Estimating time', { exact: true })).toHaveCount(0);
  await expect(servers.getByRole('button', { name: 'Resume the copy' })).toBeVisible();
  // Asked to press Resume, it is not also told that Unravis starts again by itself (that line is for a dropped link only).
  await expect(servers.getByText('Unravis can start again on its own.', { exact: false })).toHaveCount(0);
  const resumeHelp = servers.getByRole('button', { name: 'Help about trying again' });
  await resumeHelp.click();
  await expect(servers.getByText('Files already copied are kept. Only the unfinished file starts again.')).toBeVisible();

  // The same help is reachable with the keyboard: it closes again with Enter.
  await resumeHelp.focus();
  await page.keyboard.press('Enter');
  await expect(servers.getByText('Files already copied are kept. Only the unfinished file starts again.')).toBeHidden();
});

// BL-AUD-084: the words of the approved wizard prototype on real screens: the host field, the commands and admin note on the machine
// step, the quiet note and the name of the bar of the file copying now.
test('BL-AUD-084: the Servers wizard uses the approved prototype words for the address, the commands and a quiet copy', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const phase: Phase = { now: 'quiet' };
  await fakeCopyServer(page, phase);
  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  await expect(servers.getByLabel('Salt master address', { exact: true })).toBeVisible();

  await servers.getByRole('button', { name: 'Use this connection', exact: true }).click();
  await servers.getByText('Not sure you have access? Check first.').click();
  await servers.getByText('Commands to check the list yourself').click();
  await expect(servers.getByLabel('Commands to run', { exact: true })).toBeVisible();
  await servers.getByText('Message for your server admin').click();
  const adminBlock = servers.locator('details.sv-cmd').filter({ has: page.locator('summary', { hasText: 'Message for your server admin' }) });
  await adminBlock.getByRole('button', { name: 'Copy a note for your IT admin' }).click();
  // The first browser run found the block folding shut as Copy was pressed (its button then reads Copied): it stays open.
  await expect(adminBlock, 'pressing Copy keeps the note open').toHaveAttribute('open', '');
  // The clipboard is granted to the page (as in bb-wave2), so the check reads what was copied instead of a "Copied" label that
  // goes away after 2.5 s.
  // Line ends are compared as \n: Chromium on Windows puts \r\n on the clipboard.
  const lf = (t: string) => t.replace(/\r\n/g, '\n').trim();
  const note = lf(await adminBlock.locator('pre').innerText());
  await expect.poll(async () => lf(await page.evaluate(() => navigator.clipboard.readText()))).toBe(note);

  for (const name of ['Connect to 1 machine', 'See what they have', 'Copy']) {
    await servers.getByRole('button', { name, exact: true }).click();
  }
  await expect(servers.locator('.copy-notice').getByText('Still waiting for data')).toBeVisible();
  await expect(servers.locator('tbody.copy-source').getByText('Still waiting for data')).toBeVisible();
  await expect(servers.getByText('The link is slow, not broken. Wait up to 3 minutes. If nothing arrives, press Resume the copy.')).toBeVisible();
  await expect(servers.getByRole('progressbar', { name: 'Current file progress: recording-2.ndjson' })).toBeVisible();
});
