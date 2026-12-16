import { test, expect, type Locator, type Page } from '../support/fixtures';
import { SIZES, stubCardStates } from '../support/bbStatus';

async function drawerFor(page: Page) {
  const launcher = page.getByRole('button', { name: 'Blackbox', exact: true });
  const more = page.getByRole('button', { name: 'More', exact: true });
  await expect.poll(async () => await launcher.isVisible() || await more.isVisible()).toBe(true);
  if (await launcher.isVisible()) await launcher.click();
  else {
    await more.click();
    await page.getByRole('menuitem', { name: 'Blackbox' }).click();
  }
  return page.getByRole('dialog', { name: 'Blackbox', exact: true });
}

const row = (drawer: Locator, name: string) => drawer.getByRole('listitem').filter({ has: drawer.page().getByRole('button', { name: `Open status: ${name}`, exact: true }) });
const status = (page: Page) => page.locator('dialog[aria-labelledby="pt"][open]');
const tool = (host: Locator, name: string) => host.locator(`[data-recorder-tool="${name}"]`);

for (const size of SIZES) {
  test(`BBST-1 FID-4 overview, drawer row and card navigation at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await stubCardStates(page, 'web-a', 'ok');
    const drawer = await drawerFor(page);
    const host = row(drawer, 'web-a');
    const opener = host.getByRole('button', { name: 'Open status: web-a', exact: true });
    const more = host.locator('details.bb-more');
    await expect(host.locator('.row-top')).toHaveText(/web-a.*this PC.*Nothing needs you.*Recording/);
    await expect(more).toHaveJSProperty('open', false);
    await opener.click();
    const pop = status(page);
    await expect(pop.locator('#pt')).toHaveText('web-a This PC');
    await expect(pop.locator('#hl')).toHaveText('Nothing needs you now');
    await expect(pop.locator('#hl')).toBeFocused();
    await expect(pop.locator('.pop-body > *')).toHaveCount(2);
    await expect(pop.locator('.card-top')).toHaveText(['Recorder', 'SQL Server', 'Redis', 'MongoDB', 'Disk space', 'Gaps', 'Files', 'Time zone']);
    await expect(pop.locator('.grid')).toHaveCSS('grid-template-columns', size.width > 859 ? /^([^ ]+ ){3}[^ ]+$/ : /^[^ ]+ [^ ]+$/);
    // The prototype's card chip has no min-height (blackbox-status-charts-PROTOTYPE.html:111,182: computed `auto`), so it is not stretched to a touch-target height.
    await expect(pop.locator('.card .chip').first()).toHaveCSS('min-height', 'auto');
    expect((await pop.locator('.card .chip').first().boundingBox())!.height).toBeLessThan(30);
    // covers: data-act=goto, data-act, data-act=close
    for (const button of await pop.locator('button.card').all()) {
      const name = await button.locator('.card-top').innerText();
      await button.click();
      await expect(pop.locator('#dt')).toHaveText(name);
      await pop.getByRole('button', { name: 'Back', exact: true }).click();
      await expect(button).toBeFocused();
    }
    await pop.locator('.x').click();
    await expect(opener).toBeFocused();
    await opener.click();
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
  });
}

test('BBST-5 a remote failure offers the admin note, with legacy checks and services in the drawer', async ({ page }) => {
  await stubCardStates(page, 'web-b', 'failed');
  const drawer = await drawerFor(page);
  const host = row(drawer, 'web-b');
  await host.getByRole('button', { name: 'Open status: web-b', exact: true }).click();
  const pop = status(page);
  await expect(pop.locator('#pt')).toHaveText(/web-b.*Another server.*View only/);
  await expect(pop.locator('#hl')).toHaveText('1 thing needs you: SQL Server');
  await pop.locator('[data-act="admin"]').click();
  await expect(pop.locator('.notebox')).toContainText('SQL Server');
  await expect(pop.locator('.notebox')).toContainText('web-b');
  await pop.locator('.pop-foot').getByRole('button', { name: 'Close', exact: true }).click();
  await expect(pop).toHaveCount(0);
  await host.getByText('More about this recorder', { exact: true }).click();
  // covers: data-recorder-tool=services, data-recorder-tool=check, data-recorder-tool=remove, data-recorder-tool=key
  for (const [name, text] of [['services', 'Steps for the server'], ['check', 'Reached by'], ['remove', 'Remove web-b']]) {
    await tool(host, name).click();
    const popup = page.locator('dialog.pop[open]');
    await expect(popup).toContainText(text);
    if (name === 'check') await expect(popup.locator('.shell-body button', { hasText: 'Check again' })).toBeEnabled();
    await popup.locator('.x').click();
    await expect(tool(host, name)).toBeFocused();
  }
  const address = row(drawer, 'web-c');
  await address.getByText('More about this recorder', { exact: true }).click();
  await tool(address, 'key').click();
  await expect(page.getByLabel('New read key')).toBeFocused();
});

test('BBST-1 drawer tools open their own screens and recorder actions stay reachable', async ({ page }) => {
  let state = 'running';
  await page.route(/\/api\/blackbox$/, async (route) => {
    const response = await route.fetch();
    const list = await response.json();
    Object.assign(list.thisPc, { updateAvailable: true, running: state === 'running' });
    const local = list.items.find((item: { thisPc: boolean }) => item.thisPc);
    local.state = { ...local.state, state };
    await route.fulfill({ response, json: list });
  });
  for (const [action, next] of [['start', 'running'], ['stop', 'stopped']]) {
    await page.route(`**/api/blackbox/this-pc/${action}`, (route) => {
      state = next;
      return route.fulfill({ json: { ok: true } });
    });
  }
  await page.route('**/api/blackbox/this-pc/snapshot', (route) => route.fulfill({ json: {
    dir: 'D:\\Snapshots\\test', bytes: 2048, recordings: 1, logs: 0
  } }));
  const drawer = await drawerFor(page);
  const host = row(drawer, 'web-a');
  await host.getByText('More about this recorder', { exact: true }).click();
  await expect(host.locator('[data-connections]')).toBeVisible();
  const popup = page.locator('dialog.pop[open]');

  // covers: data-recorder-tool=apply, data-recorder-tool=snapshot, data-recorder-tool=update, data-recorder-tool=sql, data-recorder-tool=read-key, data-recorder-tool=case, data-recorder-tool=host, data-recorder-tool=diagnostics
  const tools = [
    ['apply', 'Apply settings'], ['snapshot', 'Snapshot taken: web-a'], ['update', 'A newer recorder is ready'],
    ['sql', 'Collect SQL data'], ['read-key', 'Read key'], ['case', 'Use in a case'],
    ['host', 'Step 9: Host and network'], ['diagnostics', 'Diagnostics']
  ];
  for (const [name, text] of tools) {
    await tool(host, name).click();
    await expect(popup).toContainText(text);
    await popup.locator('.x').click();
    await expect(tool(host, name)).toBeFocused();
  }
  // covers: data-recorder-tool=check-local, data-act=open-charts, data-recorder-tool=tutorial
  const reply = page.waitForResponse((response) => /\/api\/blackbox\/[^/]+\/check$/.test(response.url()));
  await tool(host, 'check-local').click();
  expect((await reply).ok()).toBe(true);
  await host.locator('[data-act="open-charts"][data-where="row"]').click();
  const charts = page.getByRole('dialog', { name: 'Charts: web-a' });
  await expect(charts).toBeVisible();
  if (await page.getByRole('button', { name: 'Skip tour' }).isVisible()) await page.getByRole('button', { name: 'Skip tour' }).click();
  await page.keyboard.press('Escape');
  await expect(charts).toHaveCount(0);
  await tool(host, 'tutorial').click();
  const tour = page.getByRole('button', { name: 'Skip tour' });
  await expect(tour).toBeVisible();
  await tour.click();

  await host.getByRole('button', { name: 'Open status: web-a', exact: true }).click();
  const pop = status(page);
  await pop.locator('li[data-card="recorder"] button').click();
  await pop.locator('[data-act="stop"]').click();
  await expect(pop.locator('.foot-r')).toContainText('Stop recording on this PC? Nothing is deleted.');
  await pop.locator('[data-act="stop-no"]').click();
  await expect(pop.locator('[data-act="stop"]')).toBeVisible();
  await pop.locator('[data-act="stop"]').click();
  await pop.locator('[data-act="stop-yes"]').click();
  await expect(pop.locator('[data-act="rec-start"]')).toBeEnabled();
  await pop.locator('[data-act="rec-start"]').click();
  await expect(pop.locator('[data-act="stop"]')).toBeEnabled();
  await pop.locator('[data-act="snap"]').click();
  await expect(pop.locator('#res')).toContainText('Snapshot saved to');
  await expect(pop.locator('#res').getByRole('button', { name: 'Copy the path' })).toBeVisible();
  await expect(status(page).locator('#dt')).toHaveText('Recorder');
});

test('BBST-1 a recorder missing from this PC can still be placed from its drawer row', async ({ page }) => {
  await page.route(/\/api\/blackbox$/, async (route) => {
    const response = await route.fetch();
    const list = await response.json();
    list.items.find((item: { thisPc: boolean }) => item.thisPc).state.state = 'not-placed';
    await route.fulfill({ response, json: list });
  });
  const drawer = await drawerFor(page);
  const host = row(drawer, 'web-a');
  await host.getByText('More about this recorder', { exact: true }).click();
  await tool(host, 'place').click(); // covers: data-recorder-tool=place
  await expect(page.locator('dialog.pop[open]')).toBeVisible();
});
