import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, statusClose, stubWorld, thisPcOf, type Kind } from '../support/bbStatus';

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
        // A Mongo that was never set up has no saved login and no accepted remote; wasSetUp() (web/src/lib/blackboxStatus.ts) counts either as set up, and the shared stub world defaults mongoHasCredential to true.
        world.patch = { [kind + 'State']: 'unknown', settings: { name: 'web-a', targets: [] }, ...(kind === 'mongo' ? { mongoHasCredential: false, mongoAcceptedRemote: null } : {}) };
        const pop = await openStatus(page, 'web-a');
        const card = pop.locator(`[data-card="${kind}"]`);
        await expect(card).toContainText('Not set up');
        await expect(card).toContainText('Not set up on this PC. Set it up only if you use it.');
        await expect(card).not.toContainText('Not read');
        await expect(card).not.toContainText('Nothing was read yet');
        // BL1089-PROTO A (build the prototype as shown): the overview card is one collapsed list button; its action lives in the opened card, so open it first.
        const area = await openArea(pop, kind);
        // BL1089-PROTO A: the opened card's button is "Set up Redis recording" / "Set up MongoDB recording" (T.dbSetup in blackboxDetailCopy.ts), not bare "Set up".
        await area.getByRole('button', { name: new RegExp('^Set up ' + name) }).click();
        await expect(page.getByRole('dialog').filter({ hasText: name }).first()).toBeVisible();
      });

      test(`BL-1125 rc.90 ${kind}: set up but the recorder sent nothing shows No report and Check again (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: true });
        world.patch = { [kind + 'State']: 'unknown', settings: SET_UP_SETTINGS };
        let checks = 0;
        await page.route(`**/api/blackbox/this-pc/${kind}/check`, async (route) => {
          // Answer with the same settings the stub world serves, or the app re-reads settings without Redis/Mongo and shows Not set up.
          await route.fulfill({ json: { ...await thisPcOf(route), [kind + 'State']: 'unknown', settings: SET_UP_SETTINGS } });
          // Count only after the answer is sent, so the test cannot end (and close the page) while this handler is still fetching.
          checks++;
        });
        const pop = await openStatus(page, 'web-a');
        const card = pop.locator(`[data-card="${kind}"]`);
        await expect(card).toContainText('No report');
        await expect(card).toContainText(`Unravis is set to record ${name}, but the recorder has sent nothing about it lately. Press Check again. If it stays like this, restart the recorder.`);
        await expect(card).not.toContainText('Not read');
        // BL1089-PROTO A: the headline is [data-area-headline] (BlackboxStatusOverview.svelte:18); the old [data-headline] hook no longer exists. Same assertion: it names the database.
        await expect(pop.locator('[data-area-headline]')).toContainText(name);
        // BL1089-PROTO A / STATE-WORD A (nachi 13 Dec 2026 18:39 UTC: the word No report (amber) with a Check again button): Check again is a primary button (detailButtons key 'check') inside the opened card, not on the collapsed list button.
        const area = await openArea(pop, kind);
        await area.getByRole('button', { name: 'Check again', exact: true }).click();
        await expect.poll(() => checks).toBeGreaterThan(0);
        // The check answered unknown again, so the card still says No report. The opened card replaces the overview, so read its chip (BlackboxStatusLead.svelte) in the same pop-up.
        await expect(area.locator('.d-title')).toContainText('No report');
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
        // BL1089-PROTO A: opening a card replaces the overview inside the same pop-up, and the pop-up is modal, so close it before reopening from the drawer.
        await statusClose(page).click();
        // 'no-password-needed' is a Redis state; Mongo's valid recording state is 'ok' (KIND_OF_STATE in web/src/lib/blackboxMongo.ts maps it to 'recording').
        world.patch = { [kind + 'State']: kind === 'redis' ? 'no-password-needed' : 'ok', settings: SET_UP_SETTINGS };
        const again = await openStatus(page, 'web-a');
        await expect(again.locator(`[data-card="${kind}"]`)).toContainText('Recording');
        await expect(again.locator(`[data-card="${kind}"]`)).not.toContainText('Not read');
      });
    }
  });
}
