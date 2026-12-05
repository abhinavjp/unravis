import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, card, expectNoDeadEnd, openStatus, stubWorld, thisPcOf, wholeDialog } from '../support/bbStatus';

// BBCK-11, BBCK-10, BBST-4, BBST-8, BBCK-12: MongoDB on this PC. A refused card -> Change the whole connection -> Save and check ->
// what is recorded -> Done. Answers are stubbed on the demo lane; nothing reaches a real server and the typed value is a stand-in.
const ADDRESS = 'mongodb://localhost:27017';
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBCK-10 BBST-4 Mongo: refused card, whole connection, save and check, what is recorded, Done (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const pop = await openStatus(page, 'web-a');
      await card(pop, 'mongo').getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      await expect(dlg).toBeVisible();
      await expect(dlg.getByText('This could also be the wrong address or port')).toBeVisible();
      await dlg.getByLabel('Connection address').fill(ADDRESS);
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-whole-save]').click();
      await expect(dlg.locator('[data-whole-banner="fixed"]')).toContainText('Fixed.');
      await expect(dlg.locator('[data-collect-seam="mongo"]')).toBeVisible();
      expect(world.sent.indexOf('mongoCredential')).toBeLessThan(world.sent.indexOf('mongoCheck'));
      expect(world.sent).not.toContain('mongoClear');
      await dlg.locator('[data-whole-done]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop).toBeVisible();
    });

    test(`BBST-4 BBCK-12 Mongo: a refused sign-in is taken back out, and Back lands on the card (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true });
      // The recorder still says the sign-in is refused after the typed login was sealed.
      await page.route('**/api/blackbox/this-pc/mongo/check', async (route) => {
        world.sent.push('mongoCheck');
        const pc = await thisPcOf(route);
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ...pc, mongoState: 'auth-refused', mongoHasCredential: true }) });
      });
      const pop = await openStatus(page, 'web-a');
      await card(pop, 'mongo').getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      await dlg.getByLabel('Connection address').fill(ADDRESS);
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-whole-save]').click();
      await expect(dlg.locator('[data-whole-result]')).toContainText('Not saved');
      expect(world.sent).toContain('mongoClear');
      await expectNoDeadEnd(dlg);
      await dlg.locator('[data-whole-back]').click();
      await expect(dlg).toHaveCount(0);
      await expect(card(pop, 'mongo')).toBeVisible();
    });

    test(`BBST-4 Mongo: the form warns that a failed check removes the saved login, only when one is saved (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true });
      let pop = await openStatus(page, 'web-a');
      await card(pop, 'mongo').getByRole('button', { name: /^Change the whole connection/ }).click();
      await expect(wholeDialog(page, 'mongo').getByText('If this check fails, the MongoDB login saved now is removed.')).toBeVisible();
      await page.reload();
      world.patch = { mongoHasCredential: false };
      pop = await openStatus(page, 'web-a');
      await card(pop, 'mongo').getByRole('button', { name: /^Change the whole connection/ }).click();
      await expect(wholeDialog(page, 'mongo').getByLabel('Connection address')).toBeVisible();
      await expect(wholeDialog(page, 'mongo').locator('[data-whole-saved-warning]')).toHaveCount(0);
    });

    test(`BBCK-11 Mongo: the address shape check and the user-without-password rule (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true });
      const pop = await openStatus(page, 'web-a');
      await card(pop, 'mongo').getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      await dlg.getByLabel('Connection address').fill('db 1 !');
      await dlg.locator('[data-whole-save]').click();
      await expect(dlg.getByText('The address looks like mongodb://host:27017.')).toBeVisible();
      await dlg.getByLabel('Connection address').fill(ADDRESS);
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.locator('[data-whole-save]').click();
      await expect(dlg.getByText('You gave a user name but no password.')).toBeVisible();
      expect(world.sent).toEqual([]);
    });
  });
}
