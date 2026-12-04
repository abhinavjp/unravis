import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, card, expectNoDeadEnd, openStatus, stubWorld, wholeDialog } from '../support/bbStatus';

// BBCK-11, BBCK-10, BBST-4, BBST-8, BBCK-12: Redis on this PC. A refused card -> Change the whole connection -> Save and check ->
// what is recorded -> Done. Answers are stubbed on the demo lane; nothing reaches a real server and the typed value is a stand-in.
const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBCK-10 BBST-4 Redis: refused card, whole connection, save and check, what is recorded, Done (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      const c = card(pop, 'redis');
      await c.getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await expect(dlg).toBeVisible();
      await expect(dlg.getByText('If your Redis runs on another server, install Unravis on that server')).toBeVisible();
      await expect(dlg.getByText('This could also be the wrong port')).toBeVisible();
      await expect(dlg.getByText('Redis refused the saved login. Type the new password.')).toBeVisible();
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.getByRole('button', { name: 'Save and check' }).click();
      await expect(dlg.locator('[data-whole-banner="fixed"]')).toContainText('Fixed.');
      await expect(dlg.locator('[data-collect-seam="redis"]')).toBeVisible();
      await expect(dlg.getByRole('button', { name: 'Change', exact: true })).toBeVisible();
      // The check runs first; the login is sealed only after it passed.
      expect(world.sent.indexOf('check:redis')).toBeLessThan(world.sent.indexOf('redisCredential'));
      expect(world.sent.indexOf('redisCredential')).toBeLessThan(world.sent.indexOf('redisCheck'));
      await dlg.getByRole('button', { name: 'Done' }).click();
      await expect(dlg).toHaveCount(0);
      await expect(pop).toBeVisible();
    });

    test(`BBST-4 BBCK-12 Redis: a refused sign-in saves nothing, and Back lands on the card (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', { ok: false, reasonCode: 'login_refused', plain: 'Redis refused that sign-in.' });
      const pop = await openStatus(page, 'web-a');
      await card(pop, 'redis').getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.getByRole('button', { name: 'Save and check' }).click();
      await expect(dlg.locator('[data-whole-result]')).toContainText('Not saved');
      expect(world.sent).not.toContain('redisCredential');
      expect(world.sent).not.toContain('apply');
      await expectNoDeadEnd(dlg);
      await dlg.getByRole('button', { name: 'Back' }).click();
      await expect(dlg).toHaveCount(0);
      await expect(card(pop, 'redis')).toBeVisible();
    });

    test(`BBCK-11 Redis: the port shape check, and the saved-connection list shows names only (BBST-8) (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      await card(pop, 'redis').getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await dlg.getByLabel('Port').fill('70000');
      await dlg.getByRole('button', { name: 'Save and check' }).click();
      await expect(dlg.getByText('The port is a number from 1 to 65535.')).toBeVisible();
      expect(world.sent).toEqual([]);
      await dlg.getByLabel('Use a saved connection').selectOption({ label: 'Saved Redis (127.0.0.1:6380, saved_ro)' });
      await expect(dlg.getByLabel('Port')).toHaveValue('6380');
      await expect(dlg.getByLabel('User name (optional)')).toHaveValue('saved_ro');
      await expect(dlg.getByLabel(/^Password/)).toHaveValue('');
      await expect(dlg.getByText('never shown or sent to this page')).toBeVisible();
    });
  });
}
