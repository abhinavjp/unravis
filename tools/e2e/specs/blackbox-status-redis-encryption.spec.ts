import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, openArea, openStatus, stubWorld, wholeDialog } from '../support/bbStatus';

// BL-1114 (part of BL-1040), Redis half: the Encryption choice and the name on the certificate. Redis stays on this PC (127.0.0.1), so there is no
// other-server warning. The routes are stubbed on the demo lane: nothing reaches a real server and the typed password is a stand-in.
type Sent = Record<string, unknown>;

async function openForm(page: import('@playwright/test').Page) {
  const pop = await openStatus(page, 'web-a');
  await (await openArea(pop, 'redis')).getByRole('button', { name: /^Change the whole connection/ }).click();
  const dlg = wholeDialog(page, 'redis');
  await expect(dlg).toBeVisible();
  return dlg;
}

async function stubCredential(page: import('@playwright/test').Page, status = 200, body: Sent = { ok: true }) {
  const sent: Sent[] = [];
  await page.route('**/api/blackbox/this-pc/redis/credential', async (route) => {
    sent.push(route.request().postDataJSON() as Sent);
    await route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
  });
  return sent;
}

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BL-1114 Redis: four radios start Off, the CA box and the server name follow the choice, the save sends them (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'redis', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const sent = await stubCredential(page);
      const dlg = await openForm(page);
      const group = dlg.getByRole('group', { name: 'Encryption' });
      await expect(group.getByRole('radio')).toHaveCount(4);
      await expect(group.getByRole('radio', { name: /^Off/ })).toBeChecked();
      await expect(dlg.getByLabel('Server name on its certificate')).toHaveCount(0);
      await expect(dlg.getByRole('group', { name: 'Another server' })).toHaveCount(0);

      await group.getByRole('radio', { name: /^On, with my company/ }).check();
      await expect(dlg.getByLabel('Path of ca.pem on this PC')).toBeVisible();
      await expect(dlg.getByLabel('Server name on its certificate')).toBeVisible();
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      // The CA file is needed first: nothing is sent without it.
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('.pop-foot #res .result.bad')).toContainText('Type the path of the CA file (ca.pem) on this PC.');
      expect(sent).toHaveLength(0);

      await dlg.getByLabel('Path of ca.pem on this PC').fill('C:\\certs\\ca.pem');
      await dlg.getByLabel('Server name on its certificate').fill('redis.example.test');
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#next-step')).toContainText('This PC now reads 127.0.0.1:6379 with Encryption on, with my company\u2019s certificate file (CA file).');
      expect(sent).toHaveLength(1);
      expect(sent[0]).toMatchObject({ user: 'reader', tlsMode: 'custom', caCertificatePath: 'C:\\certs\\ca.pem', serverName: 'redis.example.test' });
    });

    test(`BL-1114 Redis: Off is sent as "off" with no path and no name, and the saved line says Encryption off (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'redis', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const sent = await stubCredential(page);
      const dlg = await openForm(page);
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#next-step')).toContainText('with Encryption off.');
      expect(sent[0]).toMatchObject({ tlsMode: 'off' });
      expect(sent[0]).not.toHaveProperty('caCertificatePath');
      expect(sent[0]).not.toHaveProperty('serverName');
    });

    test(`BL-1114 Redis: a refused Encryption choice shows the server's own sentence, inside the form, and says nothing was saved (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'redis', { ok: true });
      const sentence = 'Redis did not accept the Encryption choice.';
      await stubCredential(page, 400, { error: sentence, what: sentence, reason: 'redis-tls-mode' });
      const dlg = await openForm(page);
      await dlg.getByRole('group', { name: 'Encryption' }).getByRole('radio', { name: /^On, checked with this PC/ }).check();
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      const res = dlg.locator('.pop-foot #res .result.bad');
      await expect(res).toContainText('Not saved.');
      await expect(res).toContainText(sentence);
      await expect(res).toContainText('Recording continues with the connection you had (127.0.0.1:6379).');
    });

    test(`BL-1114 Redis: Test only with Encryption Off says where it connected and with which Encryption (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'redis', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const dlg = await openForm(page);
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="test"]').click();
      await expect(dlg.locator('#res')).toContainText('Connected to 127.0.0.1:6379 with Encryption off. Nothing was saved.');
    });
  });
}
