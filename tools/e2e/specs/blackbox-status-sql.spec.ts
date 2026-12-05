import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, expectNoDeadEnd, openStatus, stubWorld, wholeDialog, openArea } from '../support/bbStatus';

// BBCK-11, BBCK-10, BBST-4, BBST-8, BBCK-12: SQL Server. A card that needs access -> Change the whole connection -> Save and check ->
// what is recorded -> Done. Answers are stubbed on the demo lane; nothing reaches a real server and the typed value is a stand-in.
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBCK-10 BBST-4 SQL: failed card, whole connection, save and check, what is recorded, Done (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const pop = await openStatus(page, 'web-a');
      const c = await openArea(pop, 'sql');
      await expect(c.getByRole('button', { name: /^Change the whole connection/ })).toBeVisible();
      await c.getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await expect(dlg).toBeVisible();
      await expect(dlg.getByLabel('Use a saved connection')).toBeVisible();
      await dlg.getByLabel('Server name').fill('db1');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.getByLabel('Remember password').check();
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('[id="next-step"]')).toBeVisible();
      await expect(dlg.locator('[data-record-pick="sql"]')).toBeVisible();
      await expect(dlg.locator('[data-key="whole"]')).toBeVisible();
      expect(world.sent.indexOf('testSql')).toBeLessThan(world.sent.indexOf('saveSql'));
      expect(world.sent.indexOf('saveSql')).toBeLessThan(world.sent.indexOf('sqlSetup'));
      await dlg.locator('[data-key="done"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop).toBeVisible();
      await expect(c.getByRole('button', { name: /^Change the whole connection/ })).toHaveCount(0);
    });

    test(`BBCK-11 BBST-4 SQL: a rejected sign-in blocks the save, and Back lands on the card (${size.name})`, async ({ page, allow }) => {
      allow(/status of 400.*sql-connections[/]test/, 'the stubbed refusal the flow is meant to handle');
      const world = await stubWorld(page, 'sql', {});
      await page.route('**/api/sql-connections/test', (route) => route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ error: 'The sign-in was refused.', code: 'login' }) }));
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#res .result.bad')).toContainText('Not saved.');
      expect(world.sent).not.toContain('saveSql');
      await expect(dlg.locator('[data-key="save"]:text("Save (still no access)")')).toHaveCount(0);
      await expectNoDeadEnd(dlg);
      await dlg.locator('[data-key="back"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop.locator("#dt")).toBeVisible();
    });

    test(`BBCK-11 BBST-4 SQL: an unreachable server offers Save anyway, saved but not tested (${size.name})`, async ({ page, allow }) => {
      allow(/status of 502.*sql-connections[/]test/, 'the stubbed unreachable answer the flow is meant to handle');
      const world = await stubWorld(page, 'sql', {});
      await page.route('**/api/sql-connections/test', (route) => route.fulfill({ status: 502, contentType: 'application/json', body: JSON.stringify({ error: 'Nothing answered.', code: 'network' }) }));
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('[data-key="save"]:text("Save (still no access)")')).toBeVisible();
      expect(world.sent).not.toContain('saveSql');
      await dlg.locator('[data-key="save"]:text("Save (still no access)")').click();
      await expect(dlg.locator('[id="next-step"]')).toBeVisible();
      expect(world.sent).toContain('saveSql');
      expect(world.sent).not.toContain('sqlSetup');
    });

    test(`BBCK-10 BBCK-11 SQL: Show reveals only what was typed, and Change on the next step opens the SQL step (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      await dlg.getByLabel('User name').fill('reader');
      const pw = dlg.getByLabel('Password', { exact: true });
      await pw.fill(TYPED);
      await expect(pw).toHaveAttribute('type', 'password');
      await dlg.getByLabel('Show password').check();
      await expect(pw).toHaveAttribute('type', 'text');
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('[data-record-pick="sql"]')).toBeVisible();
      await expect(dlg.locator('[id="next-step"]')).not.toContainText(TYPED);
      await dlg.locator('[data-key="whole"]').click();
      await expect(page.locator('[data-whole-form="sql"]')).toBeVisible();
    });

    test(`BBCK-11 SQL: the shape checks and the saved-connection list (BBST-8) (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('https://db1');
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.getByText('Use the server name, not a link.')).toBeVisible();
      await dlg.getByLabel('Use a saved connection').selectOption({ label: 'Saved db (password saved)' });
      await expect(dlg.getByLabel('Server name')).toHaveValue('saved-db');
      await expect(dlg.getByLabel('User name')).toHaveValue('saved_ro');
      await expect(dlg.getByLabel('Password', { exact: true })).toHaveValue('');
    });
  });
}
