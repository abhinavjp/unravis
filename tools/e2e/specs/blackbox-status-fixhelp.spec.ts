import { test, expect } from '../support/fixtures';
import { SIZES, card, openStatus, stubWorld, type Kind } from '../support/bbStatus';

// BBST-7, BBCK-12: guided help on a failed card of this PC. One step at a time, a script with no password in it, and
// "I ran it, check again". The recorder's answers are stubbed on the demo lane; nothing reaches a real server.
const KINDS: Kind[] = ['sql', 'redis', 'mongo'];
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    for (const kind of KINDS) {
      test(`BBST-7 ${kind}: the help walks one step at a time, the script holds no password, and check again clears the card (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true, reasonCode: 'ok', plain: 'It works.' });
        const pop = await openStatus(page, 'web-a');
        const help = card(pop, kind).locator('[data-fix-help]');
        await expect(help).toBeVisible();
        await help.locator('[data-fix-help-toggle]').click();
        await expect(help.locator('[data-fix-help-step="0"]')).toBeVisible();
        await expect(help.locator('[data-fix-help-script]')).toHaveCount(0);
        await help.locator('[data-fix-help-next]').click();
        const script = help.locator('[data-fix-help-script]');
        await expect(script).toBeVisible();
        await expect(help.locator('[data-fix-help-copy]')).toBeVisible();
        expect(await script.inputValue()).not.toMatch(/e2e-typed-secret/);
        await help.locator('[data-fix-help-next]').click();
        await expect(help.locator('[data-fix-help-check]')).toBeVisible();
        await help.getByRole('button', { name: 'Previous' }).click();
        await expect(help.locator('[data-fix-help-step="1"]')).toBeVisible();
        await help.locator('[data-fix-help-next]').click();
        await help.locator('[data-fix-help-check]').click();
        await expect(help.locator('[data-fix-help-note]')).toContainText('It works now');
        expect(world.sent.some((s) => s === 'check:sql' || s === 'redisCheck' || s === 'mongoCheck')).toBe(true);
      });
    }

    test(`BBST-7 a card that works shows no fix help (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'redis', { ok: true });
      await page.route(/\/api\/blackbox\/this-pc(\?.*)?$/, async (route) => {
        const res = await route.fetch();
        const j = await res.json();
        await route.fulfill({ response: res, json: { ...j, redisState: 'ok', redisShowScript: false, redisHasCredential: true } });
      });
      const pop = await openStatus(page, 'web-a');
      await expect(card(pop, 'redis').locator('[data-fix-help]')).toHaveCount(0);
    });
  });
}
