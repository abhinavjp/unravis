// BL-1073: the Settings changes tab of this PC. The list and the undo are answered by the test: the real ones raise a
// Windows prompt, which no test may do.
import { test, expect } from '../support/fixtures';
import { openStatus, SIZES } from '../support/bbStatus';
import { BOXES } from '../support/bb-click-matrix-lib';

// covers: tab-status, tab-changes, changes-read, changes-undo, changes-yes, changes-no

for (const size of SIZES) {
  test.describe(`Settings changes at ${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });
    test(`BL-1073: read, keep and undo the newest change (${size.name})`, async ({ page }) => {
      const undone: unknown[] = [];
      await page.route(/\/api\/blackbox\/this-pc\/config-history$/, (r) => r.fulfill({ json: {
        verified: true, pending: false, undo: 2, changes: [
          { seq: 2, at: '2026-11-27T09:00:00Z', who: 'admin', detail: 'retentionDays 7 -> 14', result: 'applied' },
          { seq: 1, at: '2026-11-26T09:00:00Z', who: 'admin', detail: 'intervalSeconds 15 -> 5', result: 'applied' },
        ] } }));
      await page.route(/\/api\/blackbox\/this-pc\/config-rollback$/, (r) => {
        undone.push(r.request().postDataJSON());
        return r.fulfill({ json: { ok: true, restarted: true } });
      });
      const pop = await openStatus(page, BOXES[0].name);
      await pop.getByRole('tab', { name: 'Settings changes' }).click();
      await expect(pop.locator('[data-area-headline]')).toHaveCount(0);
      await pop.locator('[data-act="changes-read"]').click();
      await expect(pop.locator('[data-act="changes-undo"]')).toHaveCount(1);
      await pop.locator('[data-act="changes-undo"]').click();
      await pop.locator('[data-act="changes-no"]').click();
      expect(undone).toHaveLength(0);
      await pop.locator('[data-act="changes-undo"]').click();
      await pop.locator('[data-act="changes-yes"]').click();
      await expect(pop.getByText('The previous settings are back.')).toBeVisible();
      expect(undone).toEqual([{ seq: 2, confirmQueryText: false }]);
      await pop.getByRole('tab', { name: 'Status', exact: true }).click();
      await expect(pop.locator('[data-area-headline]')).toBeVisible();
    });
  });
}
