// covers: data-far-open-whole
// BL-1205. A recorder that reads a Redis on another computer must never send a typed password without its address, never copy a password into
// the Redis security note, and never open the guided sign-in that has no Encryption choice. A recorder that reads the Redis on this PC is unchanged:
// its small pop-up still sends the password with no address.
//
// MOCK: the recorder's answers (GET this-pc, redis check and credential, check-connection) are stubbed by the test on top of the demo lane (web-a is
// This PC); the demo has no recorder or Redis. What is asserted is what the page SENDS, read from the request bodies, and what it shows.
import { test, expect } from '../support/fixtures';
import { SIZES, openArea, openStatus, recorderMore, stubWorld, wholeDialog } from '../support/bbStatus';
import { Mock, REDIS_STATE, SECRET, openPopup, popupOf, pw, result } from '../support/ui-connect-lib';

test.use({ demoOptions: { cases: false } });
test.describe.configure({ timeout: 150_000 });

const FAR = 'redis.example.test:6380';
const FAR_STATE = { ...REDIS_STATE.needsAccess, redisRemoteAddress: FAR };
const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
const VPS = [SIZES[0], SIZES[1]];

// Every body that carries a password must carry its address, whenever the recorder reads another computer.
const noPasswordWithoutAddress = (sent: Array<{ path: string; body: Record<string, unknown> }>) => {
  for (const s of sent.filter((x) => x.path === 'credential')) {
    if ('password' in s.body) expect(s.body, 'a password with no address: ' + JSON.stringify(Object.keys(s.body))).toHaveProperty('address');
  }
};

test('BL-1205 Redis on this PC: the small pop-up still opens and sends the password with no address', async ({ page, api }) => {
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    m.checks.redis = [REDIS_STATE.recording];
    const { popup } = await openPopup(page, 'redis', 'flow');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect.poll(() => m.sent.filter((s) => s.path === 'credential').length).toBe(1);
    const body = m.sent.find((s) => s.path === 'credential')!.body;
    expect(body).toEqual({ password: SECRET });
    expect(body).not.toHaveProperty('address');
    expect(body).not.toHaveProperty('acceptRemote');
  }
});

test('BL-1205 Redis on another computer: the card button and Change open the whole Redis form, never the small pop-up, and send nothing by themselves', async ({ page, api }) => {
  const m = await Mock.install(page, api);
  await page.route('**/api/blackbox/check-connection', (route) => route.fulfill({ json: { kind: 'redis', tookMs: 5, nextStep: { label: '', action: '' }, ...OK } }));
  for (const vp of VPS) {
    for (const how of ['action', 'change'] as const) {
      // Two states of the card: one that needs a sign-in (the card button) and one that records (the Change button).
      await m.reset(page, vp, how === 'action' ? FAR_STATE : { ...REDIS_STATE.recording, redisRemoteAddress: FAR });
      const region = await recorderMore(page, 'web-a');
      const cardEl = region.locator('[data-legacy-card="redis"]');
      await expect(cardEl).toBeVisible();
      await cardEl.locator(how === 'action' ? '[data-card-action="redis"]' : '[data-card-change="redis"]').click();
      const form = wholeDialog(page, 'redis');
      await expect(form).toBeVisible();
      await expect(form.getByLabel('Server', { exact: true })).toHaveValue('redis.example.test');
      await expect(popupOf(page, 'redis', 'flow')).toHaveCount(0);
      await expect(popupOf(page, 'redis', 'manage')).toHaveCount(0);
      expect(m.sent, 'opening sends nothing').toEqual([]);
      // The password typed there goes with the address, the yes to the warning and the Encryption choice.
      await form.getByLabel(/^Password/).fill(SECRET);
      await form.locator('[data-key="save"]').click();
      await expect.poll(() => m.sent.filter((s) => s.path === 'credential').length).toBeGreaterThan(0);
      expect(m.sent.find((s) => s.path === 'credential')!.body).toMatchObject({ password: SECRET, address: FAR, acceptRemote: true, tlsMode: 'off' });
      noPasswordWithoutAddress(m.sent);
    }
  }
});

test('BL-1205 Redis on another computer: the fix button of the Check box opens the whole Redis form too', async ({ page, api }) => {
  const m = await Mock.install(page, api);
  await page.route('**/api/blackbox/check-connection', (route) => route.fulfill({ json: { kind: 'redis', ok: false, reasonCode: 'login_refused', plain: 'Redis refused the password.', tookMs: 5, nextStep: { label: '', action: '' } } }));
  for (const vp of VPS) {
    await m.reset(page, vp, FAR_STATE);
    const region = await recorderMore(page, 'web-a');
    const row = region.locator('[data-connections] [data-check="redis"]');
    await row.locator('[data-check-btn]').click();
    await row.locator('[data-check-edit="redis"]').click();
    await expect(wholeDialog(page, 'redis')).toBeVisible();
    await expect(wholeDialog(page, 'redis').getByLabel('Server', { exact: true })).toHaveValue('redis.example.test');
    await expect(popupOf(page, 'redis', 'flow')).toHaveCount(0);
    await expect(popupOf(page, 'redis', 'manage')).toHaveCount(0);
    expect(m.sent, 'opening sends nothing').toEqual([]);
  }
});

test('BL-1205 defence: the small pop-up refuses a typed password once the recorder reads another computer, says why, and links to the whole form', async ({ page, api }) => {
  const m = await Mock.install(page, api);
  await page.route('**/api/blackbox/check-connection', (route) => route.fulfill({ json: { kind: 'redis', tookMs: 5, nextStep: { label: '', action: '' }, ...OK } }));
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    // The pop-up opened while the recorder read this PC; its first read finds that the recorder now reads another computer.
    m.checks.redis = [{ ...REDIS_STATE.needsAccess, redisRemoteAddress: FAR }];
    const { popup } = await openPopup(page, 'redis', 'flow');
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect.poll(() => m.checkCalls.redis).toBe(1);
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('reads the Redis on another computer (' + FAR + ')');
    await expect(result(popup)).toContainText('the password was not sent anywhere');
    await expect(pw(popup, 'redis')).toHaveValue('');
    expect(m.sent.filter((s) => s.path === 'credential' || s.path === 'clear'), 'no password and no removal was sent').toEqual([]);
    // The stuck state links to its fix.
    await popup.getByRole('button', { name: 'Open the full Redis form', exact: true }).click();
    await expect(wholeDialog(page, 'redis')).toBeVisible();
    await expect(popupOf(page, 'redis', 'flow')).toBeHidden();
    expect(m.sent).toEqual([]);
  }
});

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BL-1205 the Redis security note keeps a pasted password out (${size.name})`, async ({ page, context }) => {
      await context.grantPermissions(['clipboard-read', 'clipboard-write']);
      await stubWorld(page, 'redis', OK);
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await pop.getByRole('button', { name: /^Change the whole connection/ }).click();
      const form = wholeDialog(page, 'redis');
      const host = form.getByLabel('Server', { exact: true });
      await host.fill('redis://:' + SECRET + '@cache01.example.test:6380/0');
      const warn = form.locator('#r-far [role="note"]');
      await warn.locator('[data-key="redis-far"]').click();
      const note = pop.locator('#note');
      await expect(note).toContainText('wants to read Redis on cache01.example.test, port 6379');
      const shown = (await note.textContent()) ?? '';
      const copied = await page.evaluate(() => navigator.clipboard.readText());
      for (const text of [shown, copied]) {
        expect(text).not.toContain(SECRET);
        expect(text.split('\n').filter((l) => !l.startsWith('ACL SETUSER')).join('\n')).not.toMatch(/@|:\/\//);
      }
    });

    test(`BL-1205 a Redis on another computer that refuses its password is signed in on the whole form, not the guided sign-in (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      // Control: the Redis on this PC keeps its guided sign-in (the password box of the guide).
      world.patch = { redisAclPossible: true, redisVersion: 7 };
      let pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await expect(pop.locator('#g-pw')).toBeVisible();
      // Another computer, same refusal and a known version (so the guide would be offered): no guided password box, the sign-in button opens the whole form.
      world.patch = { redisAclPossible: true, redisVersion: 7, redisRemoteAddress: FAR };
      await page.reload();
      pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await expect(pop.locator('#g-pw')).toHaveCount(0);
      await pop.getByRole('button', { name: 'Change the sign-in', exact: true }).click();
      const form = wholeDialog(page, 'redis');
      await expect(form.getByLabel('Server', { exact: true })).toHaveValue('redis.example.test');
      await expect(form.locator('input[name="r-tls"]').first()).toBeVisible();
    });
  });
}
