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
      // Owner 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H): the server is a normal field, no dead-end hint.
      await expect(dlg.getByText('The name or address of the computer that runs Redis.', { exact: true })).toBeVisible();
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

      // The credential route tests the saved login itself before it seals it, so no separate test call is made first.
      const [credentialRequest] = await Promise.all([
        page.waitForRequest('**/api/blackbox/this-pc/mongo/credential'),
        dlg.getByRole('button', { name: 'Save and check', exact: true }).click()
      ]);
      expect(credentialRequest.postDataJSON()).toEqual({ savedId });
      await expect(dlg.getByText('Saved.', { exact: true })).toBeVisible();
      expect(world.sent).toEqual(['mongoCredential', 'mongoCheck']);
    });

    // BL-1089 (BBC-03): "Save this connection" is on at the start; a pass adds it to the saved list and the line says so.
    test(`BBC-03 Redis: the save tick is on at the start; a pass saves the connection and says so, an unticked one saves nothing and says so (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      const posted: unknown[] = [];
      await page.route('**/api/redis-connections', async (route) => {
        if (route.request().method() !== 'POST') { await route.fallback(); return; }
        posted.push(route.request().postDataJSON());
        await route.fulfill({ json: { id: 'e2e-redis-new', label: 'Redis on 127.0.0.1:6379', host: '127.0.0.1', port: 6379, username: 'reader', hasPassword: true } });
      });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      const keep = dlg.locator('#f-save-redis');
      await expect(keep).toBeChecked();
      await expect(dlg.getByText('It will be in your saved list next time.', { exact: true })).toBeVisible();
      await expect(dlg.locator('#f-rem')).toHaveCount(0);
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#next-step')).toContainText('Kept in your saved list.');
      // The check runs first, the login is sealed, and only then is the connection added to the list.
      expect(world.sent.indexOf('redisCredential')).toBeLessThan(world.sent.indexOf('redisCheck'));
      expect(posted).toHaveLength(1);
      expect(posted[0]).toMatchObject({ host: '127.0.0.1', port: 6379, username: 'reader' });
    });

    test(`BBC-03 Redis: with the tick off the connection is used and not kept (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'redis', OK);
      let posts = 0;
      await page.route('**/api/redis-connections', async (route) => {
        if (route.request().method() !== 'POST') { await route.fallback(); return; }
        posts++;
        await route.fulfill({ json: { id: 'x' } });
      });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await dlg.locator('#f-save-redis').uncheck();
      await expect(dlg.getByText('Not ticked: used now, not kept.', { exact: true })).toBeVisible();
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#next-step')).toContainText('Not added to your saved list.');
      expect(posts).toBe(0);
    });

    test(`BBC-03 BBC-12 Redis: a saved connection in use shows the tick ticked and locked; a host that is not this PC is marked (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'redis', OK);
      await page.route('**/api/redis-connections', async (route) => {
        if (route.request().method() !== 'GET') { await route.fallback(); return; }
        await route.fulfill({ json: [
          { id: 'e2e-r-0', label: 'Local Redis', host: 'localhost', port: 6380, username: 'saved_ro', hasPassword: true },
          { id: 'e2e-r-1', label: 'Far Redis', host: 'redis.example.test', port: 6379, username: '', hasPassword: false }
        ] });
      });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      const saved = dlg.getByRole('combobox', { name: 'Use a saved connection', exact: true });
      // Owner 17 Dec 2026: a saved Redis on another computer is marked, and it can be picked.
      await expect(saved.getByRole('option', { name: 'Far Redis (not this PC)' })).toBeEnabled();
      await expect(saved.getByRole('option', { name: 'Local Redis (password saved)' })).toBeEnabled();
      await saved.selectOption({ label: 'Local Redis (password saved)' });
      await expect(dlg.locator('#f-save-redis')).toBeChecked();
      await expect(dlg.locator('#f-save-redis')).toBeDisabled();
      await expect(dlg.getByText('Already saved.', { exact: true })).toBeVisible();
      // Typing over the saved connection makes a new one: the tick is free again.
      await dlg.getByLabel('User name (optional)').fill('someone_else');
      await expect(dlg.locator('#f-save-redis')).toBeEnabled();
    });

    // BL-1089 (BBC-06): the Encryption choice that skips the certificate check warns. Prototype line ~1783 (encHtml, p.enc-warn) has exactly this sentence and no audit suffix; the audit entry itself stays in the backend.
    test(`BBC-06 Redis: the "certificate not checked" choice says the connection is encrypted but the server is not verified (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      await expect(dlg.locator('.enc-warn')).toHaveCount(0);
      await dlg.locator('#r-tls-insecure').check();
      await expect(dlg.locator('.enc-warn')).toHaveText('The connection is still encrypted but Unravis cannot tell whether it reached the right server.');
    });

    // BL-1089 (BBC-15): the browser is not offered the password.
    test(`BBC-15 Redis: the password box is type=password with a neutral name, the user box is off (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'redis');
      const pw = dlg.getByLabel(/^Password/);
      await expect(pw).toHaveAttribute('type', 'password');
      await expect(pw).toHaveAttribute('autocomplete', 'new-password');
      await expect(pw).toHaveAttribute('name', 'db-cred-r-pw');
      await expect(dlg.getByLabel('User name (optional)')).toHaveAttribute('name', 'db-account');
      await expect(dlg.locator('form')).toHaveCount(0);
    });
  });
}
