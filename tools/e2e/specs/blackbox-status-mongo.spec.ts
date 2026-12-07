import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, expectNoDeadEnd, openStatus, stubWorld, thisPcOf, wholeDialog, openArea } from '../support/bbStatus';

// BBCK-11, BBCK-10, BBST-4, BBST-8, BBCK-12: MongoDB on this PC. A refused card -> Change the whole connection -> Save and check ->
// what is recorded -> Done. Answers are stubbed on the demo lane; nothing reaches a real server and the typed value is a stand-in.
const ADDRESS = 'mongodb://localhost:27017';
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBCK-10 BBST-4 Mongo: refused card, whole connection, save and check, what is recorded, Done (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      await expect(dlg).toBeVisible();
      await dlg.getByLabel('Connection address').fill(ADDRESS);
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#next-step')).toContainText('Saved.');
      await expect(dlg.locator('[data-record-pick="mongo"]')).toBeVisible();
      expect(world.sent.indexOf('mongoCredential')).toBeLessThan(world.sent.indexOf('mongoCheck'));
      expect(world.sent).not.toContain('mongoClear');
      await dlg.locator('[data-key="done"]').click();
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
      await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      await dlg.getByLabel('Connection address').fill(ADDRESS);
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#res .result.bad')).toContainText('Not saved.');
      expect(world.sent).toContain('mongoClear');
      await expectNoDeadEnd(dlg);
      await dlg.locator('[data-key="back"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop.locator("#dt")).toBeVisible();
    });

    test(`BBST-4 Mongo: the form warns that a failed check removes the saved login, only when one is saved (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true });
      let pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
      await expect(wholeDialog(page, 'mongo').getByText('MongoDB refused the saved login. Type the new password.')).toBeVisible();
      await page.reload();
      world.patch = { mongoHasCredential: false };
      pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
      await expect(wholeDialog(page, 'mongo').getByLabel('Connection address')).toBeVisible();
      await expect(wholeDialog(page, 'mongo').getByLabel('Show password')).not.toBeChecked();
    });

    test(`BBCK-11 Mongo: the address shape check and the user-without-password rule (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', { ok: true });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      const address = dlg.getByRole('textbox', { name: 'Connection address', exact: true });
      const password = dlg.getByLabel(/^Password(?: \(optional\))?$/);
      const save = dlg.getByRole('button', { name: 'Save and check', exact: true });
      await address.fill('db 1 !');
      await save.click();
      const addressError = 'The address looks like mongodb://host:27017.';
      await expect(dlg.getByText(addressError, { exact: true })).toBeVisible();
      await expect(address).toHaveAttribute('aria-invalid', 'true');

      await address.fill(ADDRESS);
      await dlg.getByRole('textbox', { name: 'User name (optional)', exact: true }).fill('reader');
      await save.click();
      const passwordError = 'You gave a user name but no password. Add the password or clear the user name.';
      await expect(dlg.getByText(passwordError, { exact: true })).toBeVisible();
      await expect(password).toHaveAttribute('aria-invalid', 'true');
      expect(world.sent).toEqual([]);
    });
  });
}
