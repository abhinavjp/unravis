// Open charts doorway (contract docs/prototypes/contracts/blackbox-status-charts.md): one click from the drawer row, one from the
// Open status headline. The charts open over the status pop-up and closing them leaves it as it was. With no reading yet both
// buttons are disabled with a one-line reason. Reads the demo Blackbox "web-a" (it has a recording).
import { test, expect, type Page } from '../support/fixtures';
import { SIZES, blackboxDrawer, openStatus, statusDialog } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

const rowFor = async (page: Page, name: string) => {
  const drawer = await blackboxDrawer(page);
  return drawer.getByRole('listitem').filter({ has: page.getByRole('button', { name: 'Open status: ' + name, exact: true }) });
};

/** The recorder has not written a first reading: the row and the status carry no lastSample. */
async function noReading(page: Page, name: string) {
  await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const body = await res.json();
    for (const item of body.items ?? []) if (item.name === name && item.facts) delete item.facts.lastSample;
    return route.fulfill({ response: res, json: body });
  });
}

for (const size of SIZES) {
  test(`Open charts (BL-145): row and headline open the charts over the status pop-up at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    const host = await rowFor(page, 'web-a');
    const rowButton = host.locator('[data-act="open-charts"][data-where="row"]');
    await expect(rowButton).toBeEnabled();
    await expect(rowButton).toHaveText('Open charts');
    await expect(rowButton).toHaveAccessibleName('Open charts: web-a');
    // the row: one click, and Esc closes only the charts
    await rowButton.click();
    await expect(page.locator('dialog.bbc[open]').locator('canvas').first()).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('dialog.bbc')).toHaveCount(0);
    await expect(rowButton).toBeFocused();
    // the headline: charts open over the status pop-up, which stays on its screen
    const pop = await openStatus(page, 'web-a');
    const banner = pop.locator('[data-act="open-charts"][data-where="banner"]');
    await expect(banner).toBeEnabled();
    await expect(pop.locator('.pop-body > *')).toHaveCount(2);
    await banner.click();
    await expect(page.locator('dialog.bbc[open]').locator('canvas').first()).toBeVisible();
    await expect(statusDialog(page)).toHaveCount(1);
    await page.keyboard.press('Escape');
    await expect(page.locator('dialog.bbc')).toHaveCount(0);
    await expect(statusDialog(page)).toHaveCount(1);
    await expect(banner).toBeFocused();
    // the card grid is still on the overview, and the headline is the only addition to the body
    await expect(pop.locator('#hl')).toBeVisible();
    await expect(pop.locator('.grid > li')).toHaveCount(8);
    // never on a card or a detail screen
    await expect(pop.locator('[data-act="open-charts"]')).toHaveCount(1);
    await pop.locator('[data-card="recorder"] button, button[data-key="card:recorder"]').first().click();
    await expect(pop.locator('[data-act="open-charts"]')).toHaveCount(0);
  });

  test(`Open charts (BL-145): with no reading yet both buttons are disabled and say why at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await noReading(page, 'web-a');
    const host = await rowFor(page, 'web-a');
    const rowButton = host.locator('[data-act="open-charts"][data-where="row"]');
    await expect(rowButton).toBeDisabled();
    await expect(host.locator('p.cc-note')).toHaveText(/^Charts appear after the first reading/);
    await expect(rowButton).toHaveAttribute('title', /first reading/);
    const pop = await openStatus(page, 'web-a');
    const banner = pop.locator('[data-act="open-charts"][data-where="banner"]');
    await expect(banner).toBeDisabled();
    await expect(pop.locator('#cc-banner')).toHaveText(/^Charts appear after the first reading/);
    await expect(banner).toHaveAttribute('aria-describedby', 'cc-banner');
    // the headline does not change height between the two states (the card grid never moves)
    const top = (await pop.locator('.grid').boundingBox())!.y;
    expect(top).toBeGreaterThan((await pop.locator('.headline').boundingBox())!.y);
  });
}

for (const size of SIZES) {
  test(`Open charts (BL-1082): a stopped recorder with no reading says it is stopped and what to do at ${size.name}px`, async ({ page }) => {
    await page.setViewportSize(size);
    await page.route(/\/api\/blackbox(\?.*)?$/, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      const res = await route.fetch();
      const body = await res.json();
      for (const item of body.items ?? []) if (item.name === 'web-a') {
        delete item.facts?.lastSample;
        item.state = { ...item.state, state: 'stopped', tone: 'bad' };
      }
      return route.fulfill({ response: res, json: body });
    });
    const words = 'Recording is stopped, so there are no new readings. Start recording to see charts.';
    const host = await rowFor(page, 'web-a');
    await expect(host.locator('p.cc-note')).toHaveText(words);
    const pop = await openStatus(page, 'web-a');
    await expect(pop.locator('#cc-banner')).toHaveText(words);
  });
}

test('Open charts (BL-145): the old tool in "More about this recorder" is gone', async ({ page }) => {
  const host = await rowFor(page, 'web-a');
  await host.locator('details.bb-more > summary').click();
  await expect(host.locator('[data-recorder-tool="charts"]')).toHaveCount(0);
  await expect(host.locator('#bb-charts-hint')).toHaveCount(0);
});
