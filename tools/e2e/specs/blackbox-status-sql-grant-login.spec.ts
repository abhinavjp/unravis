import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, stubWorld } from '../support/bbStatus';

// FID-24: a recorder that signs in with a SQL login and cannot read SQL Server gets a grant to that login, reached from home
// (Blackbox list, Open status, the SQL Server card, Give the login access). A name that cannot be one SQL identifier is never written.
const SQL_LOGIN = { sqlSignInFacts: true, sqlSignIn: 'sql', sqlSignInFrom: 'app', sqlServer: 'db1' };

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`FID-24 the No access grant names the recorder's SQL login (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', { ok: false, reasonCode: 'permission_missing', plain: 'Still needs read access.' });
      world.patch = { ...SQL_LOGIN, sqlLogin: 'blackbox_reader' };
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'sql');
      await pop.getByRole('button', { name: 'Give the login access' }).click();
      const code = pop.locator('#g-code');
      await expect(code).toBeVisible();
      await expect(code).toContainText('GRANT VIEW SERVER PERFORMANCE STATE TO [blackbox_reader];');
      await expect(code).toContainText('GRANT VIEW ANY DATABASE TO [blackbox_reader];');
      await expect(code).not.toContainText('UnravisBlackboxSql');
      await expect(code).not.toContainText('CREATE LOGIN');
      await expect(pop.locator('#guide')).not.toContainText('give these same rights to that login');
      await pop.locator('#guide').getByLabel('SQL Server 2019 or older').check();
      await expect(code).toContainText('GRANT VIEW SERVER STATE TO [blackbox_reader];');
    });

    test(`FID-24 a login name that is not one SQL name is never written into the grant (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', { ok: false, reasonCode: 'permission_missing', plain: 'Still needs read access.' });
      world.patch = { ...SQL_LOGIN, sqlLogin: 'x]; DROP LOGIN sa; --' };
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'sql');
      await pop.getByRole('button', { name: 'Give the login access' }).click();
      const code = pop.locator('#g-code');
      await expect(code).toBeVisible();
      await expect(code).not.toContainText('DROP LOGIN');
      await expect(code).not.toContainText('[x]]');
      await expect(pop.locator('#guide')).toContainText('give these same rights to that login');
    });

    test(`BL-1216 a separator in a non-ASCII login name shows as a replacement mark and cannot end the isolate (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', { ok: false, reasonCode: 'permission_missing', plain: 'Still needs read access.' });
      // sqlReason rights: the login signed in and the read was refused, the one case where the card names the login (sqlNoAccessLine).
      world.patch = { ...SQL_LOGIN, sqlLogin: 'l\u00e9cteur\u2029reader', sqlReason: 'rights' };
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'sql');
      // The SQL card's note names the login (DETAIL.sqlDenied); read the whole page so the check does not depend on which part shows it.
      const body = page.locator('body');
      await expect(body).toContainText('\u2068l\u00e9cteur\ufffdreader\u2069 can sign in but cannot read the health numbers');
      expect(await body.textContent()).not.toContain('\u2029');
    });
  });
}
