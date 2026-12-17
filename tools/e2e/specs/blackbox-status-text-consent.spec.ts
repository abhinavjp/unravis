import { test, expect } from '../support/fixtures';
import { openArea, openStatus, stubWorld } from '../support/bbStatus';
import { stubRecord, openGroupHolding } from '../support/bbPicker';

// BBCK-2 and FID-16: the query text of SQL Server is recorded only after the person has said they want it kept. The picker shows the question under the
// text size; "Keep it" settles it, "Cancel" switches the option off. The record route is a stand-in (see ../support/bbPicker.ts).
async function openWithText(page: import('@playwright/test').Page) {
  const world = await stubWorld(page, 'sql', {});
  world.failed = false;
  const rec = await stubRecord(page);
  // Start with the query text on (and its parent, the heaviest queries), as a recorder that already records it would say.
  rec.saved.sql = [...new Set([...rec.saved.sql, 'qhash', 'qtext'])];
  const pop = await openStatus(page, 'web-a');
  await openArea(pop, 'sql');
  const panel = pop.locator('[data-record-pick="sql"]');
  await expect(panel).toBeVisible();
  await panel.locator(':scope > summary').click();
  const picker = panel.locator('[data-record-picker="sql"]');
  await expect(picker).toBeVisible();
  const consent = picker.locator('[data-text-consent]');
  // When the saved choice already counts as agreed, ticking the Everything starting point brings the question up instead.
  // The question sits in its theme group (details.cap-grp) inside the list, both closed until opened, as in the prototype (line 1005 inside 1064).
  if ((await consent.count()) === 0) await picker.locator('input[type="radio"][value="everything"]').check();
  await openGroupHolding(picker, '[data-text-consent]');
  await expect(consent).toBeVisible();
  return { picker, consent };
}

test.describe('Query text consent', () => {
  test('FID-16 BBTXT-1 Keep it settles the question: the consent block goes and the kept line shows', async ({ page }) => {
    const { picker, consent } = await openWithText(page);
    await expect(picker.locator('[data-text-kept]')).toHaveCount(0);
    await consent.locator('[data-act="text-keep"]').click();
    await expect(picker.locator('[data-text-consent]')).toHaveCount(0);
    await expect(picker.locator('[data-text-kept]')).toBeVisible();
    // The option stays on, with its size choice.
    await expect(picker.locator('[data-text-size]')).toBeVisible();
  });

  test('FID-16 BBTXT-2 Cancel switches the query text option off: the question and the size choice go', async ({ page }) => {
    const { picker, consent } = await openWithText(page);
    await consent.locator('[data-act="text-cancel"]').click();
    await expect(picker.locator('[data-text-consent]')).toHaveCount(0);
    await expect(picker.locator('[data-text-kept]')).toHaveCount(0);
    await expect(picker.locator('[data-text-size]')).toHaveCount(0);
    await expect(picker.locator('[data-tick="qtext"]')).not.toBeChecked();
  });
});
