import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, stubWorld, thisPcOf, type Kind } from '../support/bbStatus';

// BL-1125 rc.90: Redis and MongoDB on THIS PC never say "Not read". They say Not set up (with Set up) or No report (with Check again).
const KINDS: Exclude<Kind, 'sql'>[] = ['redis', 'mongo'];
const NAME: Record<string, string> = { redis: 'Redis', mongo: 'MongoDB' };
const SET_UP_SETTINGS = { name: 'web-a', targets: [], redis: { port: 6379 }, mongo: { port: 27017 } };

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    for (const kind of KINDS) {
      const name = NAME[kind];

      test(`BL-1125 rc.90 ${kind}: never set up shows Not set up, and Set up opens the ${kind === 'redis' ? 'Redis wizard' : 'Connect pop-up'} (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true });
        world.patch = { [kind + 'State']: 'unknown', settings: { name: 'web-a', targets: [] } };
        const pop = await openStatus(page, 'web-a');
        const card = pop.locator(`[data-card="${kind}"]`);
        await expect(card).toContainText('Not set up');
        await expect(card).toContainText('Not set up on this PC. Set it up only if you use it.');
        await expect(card).not.toContainText('Not read');
        await expect(card).not.toContainText('Nothing was read yet');
        await card.getByRole('button', { name: 'Set up', exact: true }).click();
        await expect(page.getByRole('dialog').filter({ hasText: name }).first()).toBeVisible();
      });

      test(`BL-1125 rc.90 ${kind}: set up but the recorder sent nothing shows No report and Check again (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true });
        world.patch = { [kind + 'State']: 'unknown', settings: SET_UP_SETTINGS };
        let checks = 0;
        await page.route(`**/api/blackbox/this-pc/${kind}/check`, async (route) => {
          checks++;
          await route.fulfill({ json: { ...await thisPcOf(route), [kind + 'State']: 'unknown' } });
        });
        const pop = await openStatus(page, 'web-a');
        const card = pop.locator(`[data-card="${kind}"]`);
        await expect(card).toContainText('No report');
        await expect(card).toContainText(`Unravis is set to record ${name}, but the recorder has sent nothing about it lately. Press Check again. If it stays like this, restart the recorder.`);
        await expect(card).not.toContainText('Not read');
        await expect(pop.locator('[data-headline]')).toContainText(name);
        await card.getByRole('button', { name: 'Check again', exact: true }).click();
        await expect.poll(() => checks).toBeGreaterThan(0);
      });

      test(`BL-1125 rc.90 ${kind}: a saved login but state unknown shows No report (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true });
        world.patch = { [kind + 'State']: 'unknown', settings: { name: 'web-a', targets: [] }, ...(kind === 'mongo' ? { mongoHasCredential: true } : { settings: SET_UP_SETTINGS }) };
        const pop = await openStatus(page, 'web-a');
        await expect(pop.locator(`[data-card="${kind}"]`)).toContainText('No report');
      });

      test(`BL-1125 rc.90 ${kind}: a recorder that reports down still shows No answer, and recording still shows Recording (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true });
        world.patch = { [kind + 'State']: 'down', settings: SET_UP_SETTINGS };
        const pop = await openStatus(page, 'web-a');
        await expect(pop.locator(`[data-card="${kind}"]`)).toContainText('No answer');
        await openArea(pop, kind);
        world.patch = { [kind + 'State']: 'no-password-needed', settings: SET_UP_SETTINGS };
        const again = await openStatus(page, 'web-a');
        await expect(again.locator(`[data-card="${kind}"]`)).toContainText('Recording');
        await expect(again.locator(`[data-card="${kind}"]`)).not.toContainText('Not read');
      });
    }
  });
}
