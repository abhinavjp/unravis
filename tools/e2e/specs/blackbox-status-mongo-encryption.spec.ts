import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, card, openArea, openStatus, stubWorld, wholeDialog } from '../support/bbStatus';

// BL-1040: MongoDB on this PC, the Encryption choice and the "another server" warning. The routes are stubbed on the demo lane: nothing
// reaches a real server, and the typed password is a stand-in. The warning answers are the server's own shape: reason, what, warning, acceptToken.
const REMOTE = 'uk-01-mongo.example.test:27017';
const WHAT = 'This address is another server. Readings of this PC will not describe that server.';
const SECOND = 'The connection would not be encrypted: the password could be read on the way.';

type Sent = Record<string, unknown>;

async function stubRemote(page: import('@playwright/test').Page, extra: Sent = {}) {
  const sent: { credential: Sent[]; test: Sent[] } = { credential: [], test: [] };
  const answer = (list: Sent[]) => async (route: import('@playwright/test').Route) => {
    const body = route.request().postDataJSON() as Sent;
    list.push(body);
    if (!body.acceptToken) {
      await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ error: WHAT, what: WHAT, reason: 'mongo-remote-warning', warning: body.tlsMode === 'off' ? SECOND : 'The certificate is still checked.', acceptToken: 'tok-' + list.length }) });
      return;
    }
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, databases: 3, ...extra }) });
  };
  await page.route('**/api/blackbox/this-pc/mongo/credential', answer(sent.credential));
  await page.route('**/api/blackbox/this-pc/mongo/test', answer(sent.test));
  return sent;
}

async function openForm(page: import('@playwright/test').Page) {
  const pop = await openStatus(page, 'web-a');
  await (await openArea(pop, 'mongo')).getByRole('button', { name: /^Change the whole connection/ }).click();
  const dlg = wholeDialog(page, 'mongo');
  await expect(dlg).toBeVisible();
  return dlg;
}

async function fillRemote(dlg: import('@playwright/test').Locator) {
  await dlg.getByLabel('Connection address').fill('mongodb://' + REMOTE);
  await dlg.getByLabel('User name (optional)').fill('reader');
  await dlg.getByLabel(/^Password/).fill(TYPED);
}

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test(`BL-1040 Mongo: Encryption starts Off, another server asks first, the answer sends the same request with the token (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'mongo', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      // BL-1089 BBC-03 (approved: "Save this connection for next time is ticked at the start"): a pass now posts the connection to the saved list.
      // The demo server has no saved-connection store (503), so the answer is stubbed with the shape of the real one.
      const remembered: any[] = [];
      await page.route('**/api/connections/remember', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        remembered.push(route.request().postDataJSON());
        await route.fulfill({ status: 201, json: { id: 'e2e-mongo-new', label: 'localhost:27017', uri: 'mongodb://' + REMOTE, username: 'reader', authSource: '', tlsMode: 'off', collection: 'ApiAuditLog', hasCredentials: true, lastUsedAt: '2026-12-13T09:00:00Z' } });
      });
      const sent = await stubRemote(page);
      const dlg = await openForm(page);
      const group = dlg.getByRole('group', { name: 'Encryption' });
      await expect(group.getByRole('radio')).toHaveCount(4);
      await expect(group.getByRole('radio', { name: /^Off/ })).toBeChecked();
      await fillRemote(dlg);
      await dlg.locator('[data-key="save"]').click();

      const box = dlg.getByRole('group', { name: 'Another server' });
      await expect(box).toContainText(WHAT);
      await expect(box).toContainText(SECOND);
      await expect(box.getByRole('button')).toHaveText(['Save without encryption', 'Choose Encryption', 'Cancel']);
      // The box is inside the scrolled form, under Encryption. Prototype ~line 2022 (rf): a form's result sits in the footer under its buttons, so the footer's #res is there but empty.
      await expect(dlg.locator('.pop-body #warn')).toBeVisible();
      await expect(dlg.locator('.pop-foot #res')).toBeEmpty();
      expect(sent.credential).toHaveLength(1);
      expect(sent.credential[0]).toMatchObject({ address: expect.stringContaining(REMOTE), tlsMode: 'off' });
      expect(sent.credential[0].acceptRemote).toBeUndefined();

      await box.getByRole('button', { name: 'Save without encryption' }).click();
      await expect(dlg.locator('#next-step')).toContainText('Saved.');
      await expect(dlg.locator('#next-step')).toContainText('This PC now reads ' + REMOTE + ' with Encryption off.');
      expect(sent.credential).toHaveLength(2);
      expect(sent.credential[1]).toMatchObject({ tlsMode: 'off', acceptRemote: true, acceptToken: 'tok-1', password: TYPED });
      await expect.poll(() => remembered.length).toBe(1);
      expect(remembered[0]).toMatchObject({ connection: { uri: expect.stringContaining(REMOTE), username: 'reader' }, rememberPassword: true });
    });

    test(`BL-1040 Mongo: Choose Encryption and Cancel only close the box; a checked On choice offers Save anyway (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'mongo', { ok: true });
      const sent = await stubRemote(page);
      const dlg = await openForm(page);
      await fillRemote(dlg);
      await dlg.locator('[data-key="save"]').click();
      const box = dlg.getByRole('group', { name: 'Another server' });
      await box.getByRole('button', { name: 'Choose Encryption' }).click();
      await expect(box).toHaveCount(0);
      await expect(dlg.getByRole('radio', { name: /^Off/ })).toBeFocused();

      await dlg.getByTestId('bb-enc-m-system').click();
      await dlg.locator('[data-key="save"]').click();
      await expect(box.getByRole('button')).toHaveText(['Save anyway', 'Cancel']);
      await expect(box).toContainText('The certificate is still checked.');
      expect(sent.credential.at(-1)).toMatchObject({ tlsMode: 'system' });
      await box.getByRole('button', { name: 'Cancel' }).click();
      await expect(box).toHaveCount(0);
      await expect(dlg.locator('[data-key="save"]')).toBeFocused();

      // A changed address asks again from the start.
      await dlg.locator('[data-key="save"]').click();
      await expect(box).toBeVisible();
      await dlg.getByLabel('Connection address').fill('mongodb://uk-02-mongo.example.test:27017');
      await expect(box).toHaveCount(0);
    });

    test(`BL-1040 Mongo: Test only asks on its own, and the pass says where it connected and with which Encryption (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'mongo', { ok: true });
      const sent = await stubRemote(page);
      const dlg = await openForm(page);
      await fillRemote(dlg);
      await dlg.locator('[data-key="test"]').click();
      const box = dlg.getByRole('group', { name: 'Another server' });
      await expect(box.getByRole('button')).toHaveText(['Test without encryption', 'Choose Encryption', 'Cancel']);
      expect(sent.test).toHaveLength(1);
      expect(sent.credential).toHaveLength(0);
      await box.getByRole('button', { name: 'Test without encryption' }).click();
      await expect(dlg.locator('#res')).toContainText('Connected to ' + REMOTE + ' with Encryption off. Nothing was saved.');
      await expect(dlg.locator('.pop-foot #res')).toBeVisible();
      expect(sent.test[1]).toMatchObject({ acceptRemote: true, acceptToken: 'tok-1' });
    });

    test(`BL-1040 Mongo: the CA file choice asks for the path, and the audit failure is its own amber line (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'mongo', { ok: true });
      const sent = await stubRemote(page, { auditWarning: 'The audit entry could not be written.' });
      const dlg = await openForm(page);
      await fillRemote(dlg);
      await dlg.getByRole('radio', { name: /^On, with my company/ }).click();
      await dlg.locator('[data-key="save"]').click();
      await expect(dlg.locator('#m-ca')).toBeFocused();
      await dlg.locator('#m-ca').fill('C:\\certs\\ca.pem');
      await dlg.locator('[data-key="save"]').click();
      await dlg.getByRole('group', { name: 'Another server' }).getByRole('button', { name: 'Save anyway' }).click();
      expect(sent.credential.at(-1)).toMatchObject({ tlsMode: 'custom', caCertificatePath: 'C:\\certs\\ca.pem', acceptRemote: true });
      await expect(dlg.locator('#next-step')).toContainText('Saved.');
      await expect(dlg.getByTestId('bb-audit-line')).toContainText('The audit entry could not be written.');
    });

    test(`BL-1040 Mongo: an accepted other server is marked on the card and explained in the detail (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      const world = await stubWorld(page, 'mongo', { ok: true });
      world.patch = { mongoAcceptedRemote: { address: REMOTE, tlsMode: 'system', acceptedAt: '2026-12-03T16:14:00Z' } };
      const pop = await openStatus(page, 'web-a');
      await expect(card(pop, 'mongo')).toContainText('Another server (accepted)');
      await expect(card(pop, 'redis')).not.toContainText('Another server (accepted)');
      const area = await openArea(pop, 'mongo');
      await expect(area.getByTestId('bb-mongo-remote')).toContainText('This PC reads ' + REMOTE + ' over the network.');
      await expect(area.getByTestId('bb-mongo-remote')).toContainText('Encryption on, checked with this PC');
      await expect(area.getByTestId('bb-mongo-remote')).toContainText('Processor and disk figures are still this PC\u2019s.');
      await expect(area.getByTestId('bb-mongo-remote')).toContainText('Accepted on 3 Dec.');
    });

    test(`BL-1040 Mongo: a failed Encryption stage shows the server's own sentence and says nothing was saved (${size.name})`, async ({ page, allow }) => {
      allow(/(400|422).*\/api\/blackbox\/this-pc\//, 'the refusals are stubbed on purpose');
      await stubWorld(page, 'mongo', { ok: true });
      const sentence = 'The certificate does not match the name you typed. Nothing was saved.';
      await page.route('**/api/blackbox/this-pc/mongo/credential', async (route) => {
        await route.fulfill({ status: 422, contentType: 'application/json', body: JSON.stringify({ error: sentence, what: sentence, reason: 'mongo-tls-name' }) });
      });
      const dlg = await openForm(page);
      await dlg.getByLabel('Connection address').fill('mongodb://localhost:27017');
      await dlg.getByLabel('User name (optional)').fill('reader');
      await dlg.getByLabel(/^Password/).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      const res = dlg.locator('.pop-foot #res .result.bad');
      await expect(res).toContainText('Not saved.');
      await expect(res).toContainText(sentence);
      await expect(res).not.toContainText('Nothing was saved. Nothing was saved.');
    });
  });
}
