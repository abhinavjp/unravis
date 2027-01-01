import { test, expect } from '../support/fixtures';
import { SIZES, WORDS, openArea, openStatus, stubCardStates, stubWorld, toOverview, wholeDialog } from '../support/bbStatus';

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBCK-11 BBST-8 other server: the cards are view-only and the admin note names the server (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(['clipboard-read', 'clipboard-write']);
      const world = await stubCardStates(page, 'web-b', 'failed');
      await openStatus(page, 'web-b');
      const pop = page.getByRole('dialog', { name: 'web-b Another server View only', exact: true });
      const actions = pop.locator('.foot-r').getByRole('button');

      // A card whose state is not known from here is drawn with the dashed off border, as the prototype draws it.
      await expect(pop.locator('button.card', { hasText: 'Redis' })).toHaveCSS('border-top-style', 'dashed');
      await expect(pop.locator('button.card', { hasText: 'MongoDB' })).toHaveCSS('border-top-style', 'dashed');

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
      // The owner's choice, 25 Dec 2026 (BL-AUD-086): the note also says how the admin finds out what is wrong on that server.
      await expect(note).toContainText('To find out what is wrong, open PowerShell as administrator on web-b and run:');
      await expect(note).toContainText('unravis-blackbox doctor');
      await expect(note).toContainText('It only reads and changes nothing. Please send me what it prints.');
      await expect(note).not.toContainText(/localhost/i);
      const copied = await page.evaluate(() => navigator.clipboard.readText());
      expect(copied.replace(/\r\n/g, '\n')).toBe(await note.textContent());
      expect(world.sent).toEqual([]);
    });

    // BL-1089 (BBC-01): a Blackbox on another server is view-only, so it offers no SQL form at all: nothing to start on Windows or on a login.
    // The "login first on another server" default is held by the node test blackbox.sql.signin (connectionDraft(pc, 'sql', false)).
    test(`BBC-01 other server: no SQL form is offered, so no sign-in default can show (${size.name})`, async ({ page }) => {
      const world = await stubCardStates(page, 'web-b', 'failed');
      await openStatus(page, 'web-b');
      const pop = page.getByRole('dialog', { name: 'web-b Another server View only', exact: true });
      await openArea(pop, 'sql');
      await expect(pop.getByLabel('Authentication')).toHaveCount(0);
      await expect(pop.locator('#f-save-sql, #f-save-mongo, #f-save-redis, #f-trust')).toHaveCount(0);
      expect(world.sent).toEqual([]);
    });

    // BL-1089 (BBC-01, BBC-06): on this PC, a typed server that is another server: the Windows account stays available, there is no this-PC note,
    // and the trust-certificate tick is not offered (a note stands in its place, HOTFIX-TRUST): the request never carries it for another server.
    test(`BBC-01 BBC-06 a SQL server typed as another server: no this-PC note, trust tick off, the Windows account still chosen from the list (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', {});
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('sql01,1433');
      await expect(dlg.locator('#f-own')).toBeHidden();
      await dlg.locator('#f-more summary').click();
      await expect(dlg.locator('#f-trust')).toHaveCount(0);
      await expect(dlg.locator('#f-trust-note')).toBeVisible();
      const auth = dlg.getByLabel('Authentication');
      await auth.selectOption('sql');
      await expect(dlg.locator('#f-usr')).toBeVisible();
      await auth.selectOption('windows');
      await expect(dlg.locator('#f-acct')).toContainText('NT SERVICE\\UnravisBlackboxSql');
      await expect(dlg.locator('#f-trust')).toHaveCount(0);
    });
  });
}
