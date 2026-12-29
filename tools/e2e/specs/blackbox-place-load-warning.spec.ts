// BL-1195: the Place a Blackbox pop-up shows the server's load warning under a ticked Heaviest queries row. Nothing is stubbed: the
// demo's own validate route words it.
import { blackboxDrawer } from '../support/bbStatus';
import { test, expect } from '../support/fixtures';

for (const vp of [{ width: 1440, height: 900 }, { width: 390, height: 800 }] as const) {
  test.describe(`BL-1195 Place (${vp.width})`, () => {
    test.use({ viewport: vp });

    test(`BL-1195: Heaviest queries outside Deep warns in the SQL step at ${vp.width}px`, async ({ page }) => {
      const dialog = await blackboxDrawer(page);
      await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
      const pop = page.locator('dialog.pop[open]');
      const title = pop.locator('h2').first();
      const next = pop.getByRole('button', { name: 'Next', exact: true });
      await pop.getByLabel('Name', { exact: true }).fill('bb-load');
      await next.click();
      await page.getByText('On another server', { exact: true }).click();
      await next.click();
      await expect(title).not.toHaveText('Where should it run?');
      const sql = pop.locator('[data-record-picker="sql"]');
      for (let i = 0; i < 4 && !(await sql.isVisible()); i++) await next.click();
      await expect(sql).toBeVisible();

      const box = sql.locator('input[data-tick="qhash"]');
      const line = sql.locator('[data-load-warning]');
      await expect(line).toHaveCount(0);
      await box.evaluate((el: HTMLElement) => { for (let p = el.parentElement; p; p = p.parentElement) if (p instanceof HTMLDetailsElement) p.open = true; });
      await box.check();
      await expect(line).toContainText('Load warning: Heaviest queries is on outside the Deep level.');
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)).toBe(true);
      await box.uncheck();
      await expect(line).toHaveCount(0);
      await sql.locator('input[type="radio"][value="deep"]').check();
      await expect(box).toBeChecked();
      await expect(line).toHaveCount(0);
    });
  });
}
