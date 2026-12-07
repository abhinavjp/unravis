import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, expectNoDeadEnd, openStatus, stubWorld, wholeDialog, openArea } from '../support/bbStatus';

// BBCK-11, BBCK-10, BBST-4, BBST-8, BBCK-12: Redis on this PC. A refused card -> Change the whole connection -> Save and check ->
// what is recorded -> Done. Answers are stubbed on the demo lane; nothing reaches a real server and the typed value is a stand-in.
const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBCK-10 BBST-4 Redis: refused card, whole connection, save and check, what is recorded, Done (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      const c = await openArea(pop, 'redis');
      await c.getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await expect(dlg).toBeVisible();
      await expect(dlg.getByText('To read Redis on another server, install Unravis on that server.')).toBeVisible();
      await expect(dlg.getByText('Redis refused the saved password. Type the new password. Ask whoever runs Redis if you are not sure.')).toBeVisible();
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#next-step')).toContainText('Saved.');
      await expect(dlg.locator('[data-record-pick="redis"]')).toBeVisible();
      await expect(dlg.locator('[data-key="whole"]')).toBeVisible();
      // The check runs first; the login is sealed only after it passed.
      expect(world.sent.indexOf('check:redis')).toBeLessThan(world.sent.indexOf('redisCredential'));
      expect(world.sent.indexOf('redisCredential')).toBeLessThan(world.sent.indexOf('redisCheck'));
      await dlg.locator('[data-key="done"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop).toBeVisible();
    });

    test(`BBST-4 BBCK-12 Redis: a refused sign-in saves nothing, and Back lands on the card (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', { ok: false, reasonCode: 'login_refused', plain: 'Redis refused that sign-in.' });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#res .result.bad')).toContainText('Not saved.');
      expect(world.sent).not.toContain('redisCredential');
      expect(world.sent).not.toContain('apply');
      await expectNoDeadEnd(dlg);
      await dlg.locator('[data-key="back"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop.locator("#dt")).toBeVisible();
    });

    test(`BBCK-11 Redis: the port shape check, and the saved-connection list shows names only (BBST-8) (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      const port = dlg.getByRole('textbox', { name: 'Port', exact: true });
      await port.fill('70000');
      await dlg.getByRole('button', { name: 'Save and check', exact: true }).click();
      await expect(dlg.getByText('The port is a number from 1 to 65535.', { exact: true })).toBeVisible();
      await expect(port).toHaveAttribute('aria-invalid', 'true');
      expect(world.sent).toEqual([]);

      const saved = dlg.getByRole('combobox', { name: 'Use a saved connection', exact: true });
      await expect(saved.getByRole('option')).toHaveText(['Type a new connection', 'Saved Redis (password saved)']);
      await saved.selectOption({ label: 'Saved Redis (password saved)' });
      await expect(port).toHaveValue('6380');
      await expect(dlg.getByLabel('User name (optional)')).toHaveValue('saved_ro');
      await expect(dlg.getByLabel(/^Password/)).toHaveValue('');
      await expect(dlg.getByText('The saved password is used. It is never shown.')).toBeVisible();
    });

    test(`Mongo twin: a saved connection with a saved password says so and sends no password (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', OK);
      const savedId = 'e2e-mongo-0';
      await page.route('**/api/connections/recent', (route) => route.fulfill({ json: [{
        id: savedId, label: 'Saved MongoDB', uri: 'mongodb://localhost:27017', username: 'saved_ro', authSource: 'admin',
        tlsMode: 'system', caCertificate: '', collection: '', hasCredentials: true, lastUsedAt: '2026-11-27T09:00:00Z'
      }] }));
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'mongo');
      await dlg.getByRole('combobox', { name: 'Use a saved connection', exact: true })
        .selectOption({ label: 'Saved MongoDB (password saved)' });
      await expect(dlg.getByLabel('Password (optional)', { exact: true })).toHaveValue('');
      await expect(dlg.getByText('The saved password is used. It is never shown.', { exact: true })).toBeVisible();

      const [testRequest, credentialRequest] = await Promise.all([
        page.waitForRequest('**/api/connections/test'),
        page.waitForRequest('**/api/blackbox/this-pc/mongo/credential'),
        dlg.getByRole('button', { name: 'Save and check', exact: true }).click()
      ]);
      expect(testRequest.postDataJSON()).toMatchObject({ savedConnectionId: savedId, password: '' });
      expect(credentialRequest.postDataJSON()).toEqual({ savedId });
      await expect(dlg.getByText('Saved.', { exact: true })).toBeVisible();
      expect(world.sent).toEqual(['mongoCredential', 'mongoCheck']);
    });
  });
}
