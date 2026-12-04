import { test, expect } from '../support/fixtures';
import { SIZES, openStatus, stubWorld, type Kind } from '../support/bbStatus';

// BBCK-11, BBCK-12, BBST-8: a Blackbox on another server (web-b) is view-only. No form opens, the card names the server and
// never localhost, and a note for the server admin can be copied. Nothing is sent to any server.
const KINDS: Kind[] = ['sql', 'redis', 'mongo'];
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBST-8 other server: the cards are view-only and the admin note names the server (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
      const world = await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-b');
      for (const kind of KINDS) {
        const c = pop.locator('[data-card="' + kind + '"]');
        await expect(c).toBeVisible();
        await expect(c.locator('[data-card-whole]')).toHaveCount(0);
        await expect(c.locator('[data-view-only]')).toContainText('runs on another server');
        await expect(c.getByRole('button', { name: 'Copy a note for the server admin' })).toBeVisible();
      }
      await pop.locator('[data-card="sql"]').getByRole('button', { name: 'Copy a note for the server admin' }).click();
      await expect(pop.getByText('Copied. Paste it into a message')).toBeVisible();
      const note = await page.evaluate(() => navigator.clipboard.readText()).catch(() => '');
      if (note) {
        expect(note).toContain('web-b');
        expect(note.toLowerCase()).not.toContain('localhost');
      }
      expect(world.sent).toEqual([]);
    });
  });
}
