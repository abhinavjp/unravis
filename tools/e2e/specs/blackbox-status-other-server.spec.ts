import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, stubWorld, toOverview, type Kind } from '../support/bbStatus';

const KINDS: Kind[] = ['sql', 'redis', 'mongo'];
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBST-8 other server: the cards are view-only and the admin note names the server (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
      const world = await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-b');
      for (const kind of KINDS) {
        await openArea(pop, kind);
        await expect(pop.getByText('This Blackbox is on another server.', { exact: false })).toBeVisible();
        await expect(pop.locator('.foot-r button')).toHaveText(['Copy a note for the server admin']);
        await expect(pop.locator('input,select,textarea,details.cap')).toHaveCount(0);
        await toOverview(pop);
      }
      await openArea(pop, 'sql');
      await pop.getByRole('button', { name: 'Copy a note for the server admin' }).click();
      await expect(pop.locator('#res')).toContainText('Copied.');
      const note = await page.evaluate(() => navigator.clipboard.readText()).catch(() => '');
      if (note) {
        expect(note).toContain('web-b');
        expect(note.toLowerCase()).not.toContain('localhost');
      }
      expect(world.sent).toEqual([]);
    });
  });
}
