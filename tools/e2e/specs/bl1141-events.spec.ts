// BL-1141: the Windows events table of Open charts > What happened says the source, the time and the meaning of every row.
// Drawn in docs/prototypes/blackbox-investigate/index.html (screen "What happened"). Every state comes from a demo recording through
// the real routes: web-a (events with sources), web-b (a recording from before the source was kept), web-a's last 15 minutes (no events).
// E2E_SHOTS=<folder> also saves one picture per state, for the build-fidelity review.
import { join } from 'node:path';
import { test, expect, type Locator, type Page } from '../support/fixtures';
import { SIZES, openChartsFromRow } from '../support/bbStatus';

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

/** Home > Blackbox (under More on a phone) > Open charts on the row > What happened > Windows events. */
async function openEvents(page: Page, host: string, range = ''): Promise<Locator> {
  await openChartsFromRow(page, host);
  const charts = page.locator('dialog.bbc[open]');
  await skipTour(page);
  if (range) await charts.getByRole('button', { name: range, exact: true }).click();
  await charts.getByRole('button', { name: 'What happened', exact: true }).click();
  await skipTour(page);
  const fold = charts.locator('details.bbc-extra').filter({ has: page.getByRole('heading', { name: 'Windows events in this range' }) });
  await fold.locator('summary').click();
  await fold.scrollIntoViewIfNeeded();
  return fold;
}

for (const size of SIZES) for (const scheme of THEMES) {
  const at = `at ${size.name}px, ${scheme}`;
  const tag = `${size.name}-${scheme}`;

  test(`BL-1141: events with sources, two rows that differ only in the source, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const fold = await openEvents(page, 'web-a');
    const table = fold.locator('table.bbc-events');
    await expect(table.locator('thead th')).toHaveText(['Level', 'Source', 'Event ID', 'Count', 'When', 'Meaning']);
    await expect(table.locator('tbody tr')).toHaveCount(4);
    await expect(fold.locator('.bbc-ev-note')).toHaveCount(0);
    await shot(page, `events-sources-${tag}`);
    const more = fold.getByTestId('bb-events-more');
    await expect(more).toHaveText(/^Show \d+ more$/);
    await expect(more).toHaveAttribute('aria-expanded', 'false');
    await more.click();
    await expect(more).toHaveText('Show fewer');
    await expect(more).toHaveAttribute('aria-expanded', 'true');
    // Event 129 from the storage driver, from the clock service and from a source that could not be read: three rows.
    const rows129 = table.locator('tbody tr').filter({ has: page.locator('td[data-label="Event ID"]', { hasText: /^129$/ }) });
    await expect(rows129).toHaveCount(3);
    const storage = rows129.filter({ hasText: 'Storage driver' });
    await expect(storage.locator('td[data-label="Source"]')).toHaveText('Storage driver (storvsc)');
    await expect(storage.locator('td[data-label="Source"] span[title]').first()).toHaveAttribute('title', 'storvsc, System log');
    await expect(storage.locator('td[data-label="Count"]')).toHaveText('4');
    await expect(storage.locator('td[data-label="When"] time')).toHaveText(/\d{2}:\d{2}/);
    await expect(storage.locator('td[data-label="Meaning"]')).toHaveText('The storage driver gave up waiting for a disk and reset it: disk reads and writes stalled');
    await expect(rows129.filter({ hasText: 'Windows clock' }).locator('td[data-label="Source"]')).toHaveText('Windows clock (Time-Service)');
    const unread = rows129.filter({ hasText: 'Could not be read' });
    await expect(unread.locator('td[data-label="Meaning"]')).toHaveText('Unravis has no meaning for this event. Look up 129 in Event Viewer.');
    // A row seen at two times says from when to when.
    await expect(table.locator('tbody tr').filter({ hasText: 'A disk read or write timed out' }).locator('td[data-label="When"]')).toHaveText(/\d{2}:\d{2}.* to .*\d{2}:\d{2}/);
    // The table never widens the window.
    expect(await page.locator('dialog.bbc[open]').evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(1);
    await shot(page, `events-sources-all-${tag}`);
  });

  test(`BL-1141: events from an older recording say the source was not recorded and keep the old meaning, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const fold = await openEvents(page, 'web-b', 'Last 6 hours');
    const table = fold.locator('table.bbc-events');
    await expect(fold.locator('.bbc-ev-note')).toHaveText('Some events have no source. An older recorder did not save it.');
    await expect(table.locator('tbody tr')).toHaveCount(3);
    await expect(table.locator('td[data-label="Source"]')).toHaveText(['Not recorded', 'Not recorded', 'Not recorded']);
    await expect(table.locator('tbody tr').filter({ hasText: '1000' }).locator('td[data-label="Meaning"]')).toHaveText('Usually means: A program crashed');
    await expect(table.locator('tbody tr').filter({ hasText: '129' }).locator('td[data-label="Meaning"]')).toHaveText('Unravis has no meaning for this event. Look up 129 in Event Viewer.');
    await expect(table.locator('tbody tr').filter({ hasText: '129' }).locator('td[data-label="Count"]')).toHaveText('3');
    await shot(page, `events-older-${tag}`);
  });

  test(`BL-1141: no events keeps today's sentence, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const fold = await openEvents(page, 'web-a', 'Last 15 min');
    await expect(fold.getByText('No events were recorded in this time range.')).toBeVisible();
    await expect(fold.locator('table.bbc-events')).toHaveCount(0);
    await shot(page, `events-none-${tag}`);
  });
}
