// BL-1196. Owner approval 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H), prototype web/prototype/blackbox-status-charts-PROTOTYPE.html:
// BBST-17a the Redis server is typed, never locked; another computer gets the security warning, Choose encryption and Copy a Redis security note;
//          the save sends that address with the person's yes (acceptRemote) and the encryption choice.
// BBST-17b a copied note has a close button (and Escape), and focus goes back to the button that copied it.
// BBST-17c What to record for SQL lists Full blocking chain and Trace flags, and Everything says 22 extra checks.
// Every test opens the status screen from the Blackbox panel, as the other status specs do.
// MOCK: the recorder answers (this-pc, check-connection, redis/credential) are stubbed by support/bbStatus stubWorld; the demo has no recorder.
import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, statusDialog, stubCardStates, stubWorld, wholeDialog } from '../support/bbStatus';

const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
const FAKE = 'not-a-real-secret';

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BBST-17a BL-1196 Redis on another computer: warning, encryption, security note and the save that carries the address (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(["clipboard-read", "clipboard-write"]);
      const world = await stubWorld(page, 'redis', OK);
      const bodies: Record<string, unknown>[] = [];
      await page.route('**/api/blackbox/this-pc/redis/credential', async (route) => {
        bodies.push(route.request().postDataJSON());
        world.sent.push('redisCredential');
        await route.fulfill({ json: { ok: true } });
      });
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await pop.getByRole('button', { name: /^Change the whole connection/ }).click();
      const form = wholeDialog(page, 'redis');
      const host = form.getByLabel('Server', { exact: true });
      await expect(host).toBeEditable();
      await expect(host).toHaveValue('127.0.0.1');
      await expect(form.locator('#r-far')).toBeEmpty();

      await host.fill('cache01');
      const warn = form.locator('#r-far [role="note"]');
      await expect(warn).toContainText('This Redis is not on this PC. Your password and the data cross the network.');
      await expect(warn).toContainText('Turn on TLS (encryption).');

      // Choose encryption moves to the Encryption choice.
      await warn.locator('[data-act="far-tls"]').click();
      await expect(form.locator('input[name="r-tls"]:checked')).toBeFocused();

      // Copy a Redis security note: its own heading and result line; the close button takes the note away and gives focus back.
      const copy = warn.locator('[data-key="redis-far"]');
      await copy.click();
      await expect(pop.getByRole('heading', { name: 'Note for whoever runs Redis', exact: true })).toBeVisible();
      await expect(pop.locator('#note')).toContainText('wants to read Redis on cache01, port 6379');
      await expect(pop.getByRole('status').filter({ hasText: 'Copied.' })).toContainText('Send the note below to whoever runs Redis.');
      await pop.locator('[data-act="note-close"]').click();
      await expect(pop.locator('#note')).toHaveCount(0);
      await expect(copy).toBeFocused();

      // A name with a space is refused before anything is sent.
      await host.fill('bad host');
      await form.locator('[data-key="save"]').click();
      await expect(form.getByText('Type the server name, with no spaces.', { exact: true })).toBeVisible();
      expect(bodies).toEqual([]);

      // The save sends the address, the yes to the warning and the encryption choice.
      await host.fill('cache01');
      await form.getByLabel(/^Password/).fill(FAKE);
      await form.locator('[data-key="save"]').click();
      await expect.poll(() => bodies.length).toBeGreaterThan(0);
      expect(bodies[0]).toMatchObject({ address: 'cache01:6379', acceptRemote: true, tlsMode: 'off' });
    });

    test(`BBST-17a Redis on this PC sends no address and no acceptRemote (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(["clipboard-read", "clipboard-write"]);
      await stubWorld(page, 'redis', OK);
      const bodies: Record<string, unknown>[] = [];
      await page.route('**/api/blackbox/this-pc/redis/credential', async (route) => { bodies.push(route.request().postDataJSON()); await route.fulfill({ json: { ok: true } }); });
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await pop.getByRole('button', { name: /^Change the whole connection/ }).click();
      const form = wholeDialog(page, 'redis');
      await form.getByLabel(/^Password/).fill(FAKE);
      await form.locator('[data-key="save"]').click();
      await expect.poll(() => bodies.length).toBeGreaterThan(0);
      expect(bodies[0]).not.toHaveProperty('address');
      expect(bodies[0]).not.toHaveProperty('acceptRemote');
    });

    test(`BBST-17b a copied note closes with its x and with Escape (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(["clipboard-read", "clipboard-write"]);
      await stubCardStates(page, 'web-b', 'failed');
      const pop = await openStatus(page, 'web-b');
      const copy = pop.getByRole('button', { name: 'Copy a note for the server admin', exact: true });
      await copy.click();
      await expect(pop.getByRole('heading', { name: 'Note for the server admin', exact: true })).toBeVisible();
      const close = pop.locator('[data-act="note-close"]');
      await expect(close).toHaveAccessibleName('Close note');
      await close.click();
      await expect(pop.locator('#note')).toHaveCount(0);
      await expect(copy).toBeFocused();
      await copy.click();
      await expect(pop.locator('#note')).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(pop.locator('#note')).toHaveCount(0);
      await expect(statusDialog(page)).toBeVisible();
    });

    test(`BBST-17c SQL What to record lists Full blocking chain, Trace flags and 22 extra checks (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(["clipboard-read", "clipboard-write"]);
      await stubCardStates(page, 'web-a', 'ok');
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'sql');
      await pop.locator('[data-cap="sql"] > summary').click();
      await expect(pop.getByText('Adds 22 extra checks, all read only.', { exact: true })).toBeVisible();
      await expect(pop.getByText('Full blocking chain', { exact: true }).first()).toBeAttached();
      await expect(pop.getByText('Trace flags', { exact: true }).first()).toBeAttached();
    });
  });
}
