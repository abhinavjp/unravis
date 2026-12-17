import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, openArea, openStatus, stubWorld, thisPcOf, type Kind } from '../support/bbStatus';

const KINDS: Kind[] = ['sql', 'redis', 'mongo'];
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    for (const kind of KINDS) {
      test(`BBST-7${kind === 'sql' ? ' BL-1084' : ''} ${kind}: the help walks one step at a time, the script holds no password, and check again clears the card (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true, reasonCode: 'ok', plain: 'It works.' });
        let checks = 0;
        if (kind !== 'sql') {
          await page.route(`**/api/blackbox/this-pc/${kind}/check`, async (route) => {
            checks++;
            const state = checks === 1 ? 'denied' : 'ok';
            world.patch = { [kind + 'State']: state };
            await route.fulfill({ json: { ...await thisPcOf(route), [kind + 'State']: state } });
          });
        }
        const pop = await openStatus(page, 'web-a');
        await openArea(pop, kind);
        const guide = pop.locator('#guide');
        if (kind === 'sql') {
          await pop.getByRole('button', { name: 'Give the login access' }).click();
          await expect(guide).toHaveAttribute('data-step', '1');
          await guide.getByLabel('SQL Server 2019 or older').check();
          await expect(pop.locator('#g-code')).toBeVisible();
          await pop.getByRole('button', { name: 'Copy script' }).click();
          await pop.getByRole('button', { name: 'Next' }).click();
          await expect(guide).toHaveAttribute('data-step', '2');
          await guide.locator('[data-act="help"]').click();
          await expect(guide.locator('#help-g')).toBeVisible();
          await guide.locator('[data-act="help"]').click();
          await expect(guide.locator('#help-g')).toBeHidden();
          await pop.getByRole('button', { name: 'Back', exact: true }).click();
          await expect(guide).toHaveAttribute('data-step', '1');
          await pop.getByRole('button', { name: 'Next' }).click();
        } else {
          await expect(guide).toHaveAttribute('data-step', '1');
          await expect(pop.locator('#g-code')).toHaveCount(0);
          if (kind === 'mongo') await guide.getByLabel('User name', { exact: true }).fill('reader');
          await guide.getByLabel('Password', { exact: true }).fill(TYPED);
          await guide.getByRole('button', { name: 'Save and check' }).click();
          await expect(guide).toHaveAttribute('data-step', '2');
        }
        const fold = guide.getByText('Show the script', { exact: true });
        if (await fold.count() && !(await pop.locator('#g-code').isVisible())) await fold.click();
        const code = pop.locator('#g-code');
        await expect(code).toBeVisible();
        await expect(code).not.toContainText(TYPED);
        await pop.getByRole('button', { name: 'I did it, check again' }).click();
        await expect(pop.locator('#next-step')).toContainText('Fixed.');
        await expect(guide).toHaveCount(0);
        expect(kind === 'sql' ? world.sent.includes('check:sql') : checks === 2).toBe(true);
      });
    }

    test(`BBST-7 a card that works shows no fix help (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', { ok: true });
      world.failed = false;
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await expect(pop.locator('#guide')).toHaveCount(0);
    });
  });
}
