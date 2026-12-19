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
      await dlg.getByLabel('Authentication').selectOption('sql');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.getByLabel('Also keep the password').check();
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
      await dlg.getByLabel('Authentication').selectOption('sql');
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
      await dlg.getByLabel('Authentication').selectOption('sql');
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
      await dlg.getByLabel('Authentication').selectOption('sql');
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

    // BL-1089 (BBC-01): this PC starts on the recorder's own Windows account; "My own SQL login" is the choice to make.
    test(`BBC-01 SQL on this PC: the form starts on the recorder's Windows account, with the script to copy and no password box (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(['clipboard-read', 'clipboard-write']);
      const world = await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      // The stand-in script has no version lines, so give the status answer a realistic one (the shape sqlScriptFor filters).
      world.patch.sqlGrantScript = [
        '-- Lets the recorder read SQL Server performance counters. Safe to run twice.',
        'GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\\UnravisBlackboxSql];',
        '-- SQL Server 2019 and older: use VIEW SERVER STATE instead.',
        'GRANT VIEW ANY DATABASE TO [NT SERVICE\\UnravisBlackboxSql];'
      ].join('\n');
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      const auth = dlg.getByLabel('Authentication');
      await expect(auth).toHaveValue('windows');
      await expect(auth.locator('option')).toHaveText(['Windows account of the recorder (suggested)', 'My own SQL login']);
      await expect(dlg.locator('#f-acct')).toContainText('Signs in as NT SERVICE\\UnravisBlackboxSql, the recorder’s own Windows account. No password.');
      await expect(dlg.locator('#f-pw')).toHaveCount(0);
      await expect(dlg.locator('#f-usr')).toHaveCount(0);
      await dlg.locator('#f-script summary').click();
      // Prototype sqlWinBlock: the version choice sits above the script, 2022 or newer first and chosen.
      await expect(dlg.locator('.g-ver legend')).toHaveText('Your SQL Server version');
      await expect(dlg.getByRole('radio', { name: 'SQL Server 2022 or newer' })).toBeChecked();
      await expect(dlg.locator('#g-code')).toContainText('VIEW SERVER PERFORMANCE STATE');
      await dlg.getByRole('radio', { name: 'SQL Server 2019 or older' }).check();
      await expect(dlg.locator('#g-code')).toContainText('GRANT VIEW SERVER STATE');
      await expect(dlg.locator('#g-code')).not.toContainText('PERFORMANCE');
      await expect(dlg.getByRole('button', { name: 'Copy script', exact: true })).toBeVisible();
      await expect(dlg.getByRole('button', { name: 'Test again', exact: true })).toBeVisible();
      // The opt-in: My own SQL login brings the login boxes and the sub-option, the Windows block goes.
      await auth.selectOption('sql');
      await expect(dlg.locator('#f-usr')).toBeVisible();
      await expect(dlg.locator('#f-pw')).toBeVisible();
      await expect(dlg.locator('#f-acct')).toHaveCount(0);
      await expect(dlg.getByText('Use this only if you do not want the recorder’s own account.')).toBeVisible();
    });

    test(`BBC-01 SQL: a typed server that is this PC says so while Windows is chosen (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await expect(dlg.locator('#f-own')).toBeHidden();
      await dlg.getByLabel('Server name').fill('.');
      await expect(dlg.getByText('That is this PC, so the recorder’s own Windows account is used.', { exact: true })).toBeVisible();
      await dlg.getByLabel('Server name').fill('sql01');
      await expect(dlg.locator('#f-own')).toBeHidden();
    });

    // BL-1089 (BBC-03): "Save this connection" is ticked when the form opens; "Also keep the password" is a sub-option of a SQL login.
    test(`BBC-03 SQL: the save tick is on at the start, the password sub-option shows only for a SQL login with the tick on (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      const keep = dlg.locator('#f-save-sql');
      await expect(keep).toBeChecked();
      await expect(dlg.getByText('It will be in your saved list next time.', { exact: true })).toBeVisible();
      await expect(dlg.locator('#f-rem')).toHaveCount(0);
      await dlg.getByLabel('Authentication').selectOption('sql');
      const rem = dlg.locator('#f-rem');
      await expect(rem).toBeVisible();
      await expect(rem).not.toBeChecked();
      await expect(dlg.getByText('Kept on this PC, sealed to your Windows account, never shown. Off: you type it each time.', { exact: true })).toBeVisible();
      await keep.uncheck();
      await expect(dlg.getByText('Not ticked: used now, not kept.', { exact: true })).toBeVisible();
      await expect(rem).toBeHidden();
      await keep.check();
      await expect(rem).toBeVisible();
    });

    test(`BBC-03 SQL: with the tick on a passing check saves the connection and says it was kept; with it off nothing is saved and it says so (${size.name})`, async ({ page }) => {
      const on = await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      let pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      let dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      await dlg.getByLabel('Authentication').selectOption('sql');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('[id="next-step"]')).toContainText('Kept in your saved list.');
      expect(on.sent.indexOf('testSql')).toBeLessThan(on.sent.indexOf('saveSql'));
      expect(on.sent.indexOf('saveSql')).toBeLessThan(on.sent.indexOf('sqlSetup'));

      await page.reload();
      const off = await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      await dlg.getByLabel('Authentication').selectOption('sql');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('#f-save-sql').uncheck();
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('[id="next-step"]')).toContainText('Not added to your saved list.');
      expect(off.sent).not.toContain('saveSql');
      expect(off.sent).toContain('sqlSetup');
    });

    // Prototype sqlForm (blackbox-status-charts-PROTOTYPE.html, chk('f-trust', ...)): the tick is drawn in More settings, off at the start. HOTFIX-TRUST (BL-1208): it is drawn while the
    // server is this PC or none is typed; for another computer a note stands in its place. The request carries it only for this PC (trustOf, held by blackbox.status.trustpc.test.cjs), and the server refuses it otherwise (BL-AUD-066).
    test(`BBC-06 SQL: the trust-certificate tick is in More settings, off at the start, and off again when the server changes to another one (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      const trust = dlg.locator('#f-trust');
      await dlg.locator('#f-more summary').click();
      await expect(dlg.getByLabel('Encrypt')).toBeVisible();
      await expect(trust).toBeVisible();
      await expect(trust).toBeEnabled();
      await expect(trust).not.toBeChecked();
      await expect(dlg.getByLabel('Trust server certificate (this PC only)')).toBeVisible();
      await expect(dlg.getByText('Skips the certificate check. Off unless this PC is the server. If ticked, it is written to the audit log.', { exact: true })).toBeVisible();
      await expect(dlg.getByText('Leave empty to use the login’s default database.', { exact: true })).toBeVisible();
      await dlg.getByLabel('Server name').fill('.');
      await trust.check();
      await dlg.getByLabel('Server name').fill('sql01');
      // HOTFIX-TRUST: for another computer there is no box (a note stands in its place) and nothing is ticked.
      await expect(trust).toHaveCount(0);
      await expect(dlg.locator('#f-trust-note')).toBeVisible();
      await dlg.getByLabel('Server name').fill('localhost');
      await expect(trust).not.toBeChecked();
    });

    test(`BBC-06 SQL: when the audit log could not take the entry the audit line is shown (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      await page.route('**/api/blackbox/this-pc/sql/setup', (route) => route.fulfill({ json: { ok: true, installed: true, loginSaved: true, started: true, auditRecorded: false } }));
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('.');
      await dlg.getByLabel('Authentication').selectOption('sql');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('#f-more summary').click();
      await dlg.locator('#f-trust').check();
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg).toContainText('Saved, but the audit entry could not be written.');
    });

    // BL-1089 (BBC-15): the browser is not offered the password.
    test(`BBC-15 SQL: the password box keeps type=password with a neutral name and no password-manager hooks (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Authentication').selectOption('sql');
      const pw = dlg.getByLabel('Password', { exact: true });
      await expect(pw).toHaveAttribute('type', 'password');
      await expect(pw).toHaveAttribute('autocomplete', 'new-password');
      await expect(pw).toHaveAttribute('name', 'db-cred-f-pw');
      const user = dlg.getByLabel('User name');
      await expect(user).toHaveAttribute('autocomplete', 'off');
      await expect(user).toHaveAttribute('name', 'db-account');
      await expect(dlg.locator('form')).toHaveCount(0);
    });
  });
}
