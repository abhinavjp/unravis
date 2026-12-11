import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, toOverview } from '../support/bbStatus';

// W4 (rc.89): the Save buttons whose save restarts the recorder say so, and the Encryption block matches the approved prototype.
for (const size of SIZES) {
  test.describe(`Blackbox status: Save and restart (${size.name})`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`Files has a Save and restart button (${size.name})`, async ({ page }) => {
      const pop = await openStatus(page, 'web-a');
      await toOverview(pop);
      await openArea(pop, 'files');
      const files = pop.locator('details[data-cap="files"]');
      await files.locator(':scope > summary').click();
      await expect(files.getByRole('button', { name: 'Save and restart', exact: true })).toBeVisible();
      await expect(files.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
    });
  });
}
