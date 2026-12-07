import { test, expect } from '../support/fixtures';
import { SIZES, WORDS, openArea, openStatus, stubCardStates, toOverview } from '../support/bbStatus';

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBST-8 other server: the cards are view-only and the admin note names the server (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(['clipboard-read', 'clipboard-write']);
      const world = await stubCardStates(page, 'web-b', 'failed');
      await openStatus(page, 'web-b');
      const pop = page.getByRole('dialog', { name: 'web-b Another server View only', exact: true });
      const actions = pop.locator('.foot-r').getByRole('button');

      for (const kind of ['redis', 'mongo', 'sql'] as const) {
        await openArea(pop, kind);
        await expect(pop.getByRole('heading', { name: WORDS[kind], exact: true })).toBeVisible();
        await expect(pop.getByText('This Blackbox is on another server. Unravis only reads it, so only the server admin can change it.', { exact: true })).toBeVisible();
        await expect(pop.locator('input,select,textarea,details.cap')).toHaveCount(0);
        if (kind === 'sql') break;

        await expect(pop.getByRole('definition')).toHaveText('Not known from here');
        await expect(pop.getByText('A Blackbox on another server does not report ' + WORDS[kind] + '. Unravis cannot tell if it is set up.', { exact: true })).toBeVisible();
        await expect(actions).toHaveCount(0);
        await toOverview(pop);
      }

      await expect(actions).toHaveCount(1);
      const copyNote = pop.getByRole('button', { name: 'Copy a note for the server admin', exact: true });
      await copyNote.click();
      await expect(pop.getByRole('status').filter({ hasText: 'Copied.' })).toContainText('Send the note below to the server admin.');
      await expect(pop.getByRole('heading', { name: 'Note for the server admin', exact: true })).toBeVisible();
      const note = pop.locator('#note');
      await expect(note).toContainText('Unravis Blackbox on the server "web-b" needs help with:');
      await expect(note).toContainText('- SQL Server:');
      await expect(note).not.toContainText(/localhost/i);
      const copied = await page.evaluate(() => navigator.clipboard.readText());
      expect(copied.replace(/\r\n/g, '\n')).toBe(await note.textContent());
      expect(world.sent).toEqual([]);
    });
  });
}
