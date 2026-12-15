import { test, expect } from '../support/fixtures';
import { SIZES, openStatus, stubWorld, openArea } from '../support/bbStatus';
import { SECRET_WORDS, countBeyond, stubRecord, openList } from '../support/bbPicker';

// BBCK-1, BBCK-2, BBCK-6: the What to record panel on the MongoDB card. The record route is a stand-in; no real recorder setting is written.
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    async function openMongo(page: import('@playwright/test').Page) {
      const world = await stubWorld(page, 'mongo', {});
      world.failed = false;
      const rec = await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      const panel = (await openArea(pop, 'mongo')).locator('[data-record-pick="mongo"]');
      await expect(panel).toBeVisible();
      await panel.locator(':scope > summary').click();
      const picker = panel.locator('[data-record-picker="mongo"]');
      await expect(picker).toBeVisible();
      await openList(picker);
      return { rec, panel, picker };
    }

    test(`BBCK-1 BBCK-6 MongoDB: Standard has no extras, Everything adds running operations and slow counts (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openMongo(page);
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Standard');
      await expect(picker.locator('[data-tick="ops"]')).not.toBeChecked();
      await picker.locator('input[type="radio"][value="everything"]').check();
      await expect(picker.locator('[data-tick="ops"]')).toBeChecked();
      await expect(picker.locator('[data-tick="slow"]')).toBeChecked();
      expect(countBeyond('mongo', 'everything', 'standard')).toBe(2);
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Everything');
      expect(rec.saves[0]).toMatchObject({ area: 'mongo', startingPoint: 'everything', tick: [], untick: [] });
      expect(JSON.stringify(rec.saves)).not.toMatch(SECRET_WORDS);
    });

    test(`BBCK-2 MongoDB: one tick makes Custom, and Discard drops it without saving (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openMongo(page);
      await picker.locator('[data-tick="slow"]').check();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '1');
      await expect(picker.locator('input[type="radio"][value="custom"]')).toBeChecked();
      await panel.locator('[data-record-discard]').click();
      await expect(picker.locator('[data-tick="slow"]')).not.toBeChecked();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      expect(rec.saves).toHaveLength(0);
    });
  });
}
