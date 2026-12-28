// BL-1178: Server details lists where the logs and settings files are (found, could not be read, not found), or says they were not
// read. Drawn in docs/prototypes/blackbox-investigate/index.html (screen "Server details"). Every state comes from a demo recording
// through the real routes: web-c (paths read), web-d (server facts without paths), web-a (no facts at all).
// E2E_SHOTS=<folder> also saves one picture per state, for the build-fidelity review.
import { join } from 'node:path';
import { test, expect, type Locator, type Page } from '../support/fixtures';
import { DEMO_NOW } from '../support/launcher';
import { SIZES, openStatus, statusDialog } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

const SHOTS = process.env.E2E_SHOTS;
const THEMES = ['dark', 'light'] as const;

/** Sets the theme the way the header button does: the saved setting and data-theme. */
async function theme(page: Page, scheme: 'dark' | 'light') {
  await page.emulateMedia({ colorScheme: scheme });
  await page.evaluate((value) => {
    localStorage.setItem('unravis.theme', value);
    document.documentElement.setAttribute('data-theme', value);
  }, scheme);
}
async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: join(SHOTS, name + '.png') });
}

/** A guided tour opens by itself the first time and takes the pointer: the owner would press Skip tour first. */
async function skipTour(page: Page) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
}

/** Home > Blackbox (under More on a phone) > Open status on the row > Server details. */
async function openDetails(page: Page, host: string): Promise<Locator> {
  await openStatus(page, host);
  // The screen asks for the last 24 hours of the PC's own clock; the demo recording ends at the demo's pinned time.
  await page.clock.setFixedTime(new Date(Date.parse(DEMO_NOW) + 60_000));
  await statusDialog(page).getByRole('button', { name: 'Server details', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Server details' });
  await expect(dialog.locator('.sd-body')).toHaveAttribute('aria-busy', 'false');
  return dialog;
}

for (const size of SIZES) for (const scheme of THEMES) {
  const at = `at ${size.name}px, ${scheme}`;
  const tag = `${size.name}-${scheme}`;

  test(`BL-1178: the files list is folded with its counts, and opens to found, could not be read and not found, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const dialog = await openDetails(page, 'web-c');
    await expect(dialog.getByRole('heading', { name: 'Logs and settings files' })).toBeVisible();
    const files = dialog.locator('details.sd-files');
    await expect(files.locator('> summary')).toHaveText('5 found, 2 could not be read, 3 not found');
    await expect(files).not.toHaveAttribute('open', '');
    await files.locator('> summary').scrollIntoViewIfNeeded();
    await shot(page, `files-folded-${tag}`);
    await files.locator('> summary').click();
    await expect(files.getByText('Unravis never opens these files.')).toBeVisible();
    const found = files.locator('> ul.sd-paths > li');
    await expect(found.locator('strong')).toHaveText(['Web server error log', 'Web server settings', 'SQL Server folder', 'Salt agent log', 'Extra path 1']);
    await expect(found.nth(0).locator('code')).toHaveText('C:\\Windows\\System32\\LogFiles\\HTTPERR');
    await expect(found.nth(0)).toContainText('On the server, open the newest file.');
    await expect(found.nth(1)).toHaveAttribute('title', 'File, 61 KB');
    // A path added in the settings shows no path text.
    await expect(found.nth(4).locator('code')).toHaveCount(0);
    await expect(found.nth(4)).toContainText('Path kept private.');
    await expect(dialog).not.toContainText('orders.log');
    // Paths are text: no link anywhere in the list.
    await expect(files.locator('a')).toHaveCount(0);
    await shot(page, `files-open-${tag}`);
    const unread = files.locator('details.sd-files-in').nth(0), missing = files.locator('details.sd-files-in').nth(1);
    await expect(unread.locator('summary')).toHaveText('2 could not be read');
    await expect(missing.locator('summary')).toHaveText('3 not found');
    await unread.locator('summary').click();
    await expect(unread.locator('li')).toHaveText([/Memurai settings.*A link, not followed/, /Salt agent settings.*Could not be read/]);
    await missing.locator('summary').click();
    await expect(missing.locator('li strong')).toHaveText(['Failed web request traces', 'Redis settings', 'Redis logs']);
    // A link and an unreadable path are never listed as not found.
    await expect(missing).not.toContainText(/Memurai|Salt/);
    await missing.scrollIntoViewIfNeeded();
    expect(await dialog.locator('.sd-body').evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1);
    await shot(page, `files-all-open-${tag}`);
  });

  test(`BL-1178: server facts without a paths reading say Not read and where to switch it on, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const dialog = await openDetails(page, 'web-d');
    const heading = dialog.getByRole('heading', { name: 'Logs and settings files' });
    await expect(heading).toBeVisible();
    await expect(dialog.locator('details.sd-files')).toHaveCount(0);
    const section = heading.locator('..');
    await expect(section).toContainText('Not read');
    await expect(section).toContainText('Tick “Log and config file paths” under What to record.');
    // One hint line, as the approved prototype has it.
    await expect(section).not.toContainText('A recorder from before');
    await heading.scrollIntoViewIfNeeded();
    await shot(page, `files-not-recorded-${tag}`);
  });
}

test('BL-1178: a recording with no server facts at all keeps today\'s sentence and shows no files section', async ({ page }) => {
  const dialog = await openDetails(page, 'web-a');
  await expect(dialog.getByRole('status')).toContainText('No server facts were recorded in the last 24 hours.');
  await expect(dialog.getByRole('heading', { name: 'Logs and settings files' })).toHaveCount(0);
});
