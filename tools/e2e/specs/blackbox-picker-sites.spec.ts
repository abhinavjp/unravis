import { blackboxDrawer } from '../support/bbStatus';
import { test, expect, type Page } from '../support/fixtures';

const VIEWPORTS = [
  { name: '1440', width: 1440, height: 900 },
  { name: '390', width: 390, height: 800 }
] as const;

const TARGETS_STUB = {
  detected: true,
  appPoolsState: 'detected',
  servicesState: 'detected',
  appPools: [
    {
      name: 'ShopPool',
      state: 'unknown',
      sites: [
        { name: 'Shop', id: '12' },
        { name: 'API', id: '2' },
        { name: 'Blog', id: '7' }
      ],
      sitesMore: 3
    },
    { name: 'OldPool', state: 'unknown', sites: [], sitesMore: 0 },
    { name: 'NamelessPool', state: 'unknown', sites: [{ name: '', id: '5' }], sitesMore: 0 }
  ],
  services: [{ name: 'W3SVC', state: 'running' }]
};

const pop = (page: Page) => page.locator('dialog.pop[open]');
const stepTitle = (page: Page) => pop(page).locator('h2').first();

async function openDrawer(page: Page) {
  const dialog = await blackboxDrawer(page);
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  return dialog;
}

/** Opens Place, types the name and goes on to Where. */
async function placeTo(page: Page, name: string, where: 'pack' | 'pc' = 'pack') {
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await expect(stepTitle(page)).toHaveText('What do you call this Blackbox?');
  await pop(page).getByLabel('Name', { exact: true }).fill(name);
  await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  await expect(stepTitle(page)).toHaveText('Where should it run?');
  await page.getByText(where === 'pack' ? 'On another server' : 'On this PC', { exact: true }).click();
  return dialog;
}

/** Presses Next until the Watch step is shown. */
async function nextToWatch(page: Page) {
  const someRadio = pop(page).locator('input[type="radio"][value="some"]');
  for (let i = 0; i < 9 && !(await someRadio.isVisible()); i++) {
    await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  }
  await expect(someRadio).toBeVisible();
}

for (const vp of VIEWPORTS) {
  test.describe(`BL-1088 (${vp.name})`, () => {
    test.use({ viewport: { width: vp.width, height: vp.height } });

    test(`BL-1088: app pool Used by line shows sites, toggles on click, and fits at ${vp.name}px`, async ({ page }) => {
      await page.route(
        (url) => url.pathname === '/api/blackbox',
        async (route) => {
          if (route.request().method() !== 'GET') {
            await route.continue();
            return;
          }
          const res = await route.fetch();
          const body = await res.json();
          body.thisPc = {
            ...(body.thisPc ?? {}),
            available: true,
            scanned: true,
            installed: false,
            running: false
          };
          await route.fulfill({ response: res, json: body });
        }
      );
      await page.route('**/api/blackbox/this-pc/targets', (route) =>
        route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(TARGETS_STUB)
        })
      );

      await placeTo(page, 'bb-sites-test', 'pc');
      await nextToWatch(page);

      // Choose watching specific targets so BlackboxTargetPicker mounts and fetches targets.
      await pop(page).locator('input[type="radio"][value="some"]').click();

      const appPoolsGroup = pop(page).locator('div.bb-scroll[aria-label="App pools"]');
      await expect(appPoolsGroup).toBeVisible();

      const shopRow = appPoolsGroup.locator('label.bb-check', { hasText: 'ShopPool' });
      await expect(shopRow.locator('.bb-sites')).toHaveText('Used by Shop (W3SVC12), API (W3SVC2), Blog (W3SVC7) and 3 more');

      const namelessRow = appPoolsGroup.locator('label.bb-check', { hasText: 'NamelessPool' });
      await expect(namelessRow.locator('.bb-sites')).toHaveText('Used by W3SVC5');

      const oldRow = appPoolsGroup.locator('label.bb-check', { hasText: 'OldPool' });
      await expect(oldRow).toBeVisible();
      await expect(oldRow.locator('.bb-sites')).toHaveCount(0);

      const servicesGroup = pop(page).locator('div.bb-scroll[aria-label="Services"]');
      const w3svcRow = servicesGroup.locator('label.bb-check', { hasText: 'W3SVC' });
      await expect(w3svcRow).toBeVisible();
      await expect(w3svcRow.locator('.bb-sites')).toHaveCount(0);

      const shopBox = shopRow.getByRole('checkbox');
      const shopSites = shopRow.locator('.bb-sites');
      await expect(shopBox).not.toBeChecked();
      await shopSites.click();
      await expect(shopBox).toBeChecked();
      await expect(pop(page).locator('.bb-sr')).toHaveText('ShopPool added to the targets.');

      await shopSites.click();
      await expect(shopBox).not.toBeChecked();
      await expect(pop(page).locator('.bb-sr')).toHaveText('ShopPool removed from the targets.');

      if (vp.width === 390) {
        const noOverflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1);
        expect(noOverflow).toBe(true);
      }
    });
  });
}
