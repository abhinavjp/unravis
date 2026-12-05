// See ../support/ui-connect-lib.ts for the popup test setup.
// covers: data-card-action=mongo
import { test, expect } from '../support/fixtures';
import {
  VPS, SECRET, MONGO_USER, LONG_TOKEN, ok, refuse, MONGO_NEXT, M, MONGO_STATE, Mock, popupOf, openPopup,
  result, noSideways, shot, noSecretAnywhere, expectMasked, tabOrder, fillMongo, mockNote, BAD, TESTED,
} from '../support/ui-connect-lib';

test.use({ demoOptions: { cases: false } });
test.describe.configure({ timeout: 150_000 });

/* ================================================================== MONGO */

test('UIT-CONN-21: Mongo popup opens from the status card (live demo state), shows the saved sign-in without any secret, and Done returns focus', async ({ page, api }) => {
  mockNote('LIVE-DEMO: the demo reports Mongo recording with a saved login; only GET /api/blackbox is passed through the test unchanged apart from the Redis part');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, {}); // the real demo answer: Mongo recording with a saved login
    const { card, opener, popup } = await openPopup(page, 'mongo', 'manage');
    await expect(card).toContainText('Recording');
    await expect(popup.getByText('A user name and password are saved for the recorder.')).toBeVisible();
    await expect(popup.locator('input')).toHaveCount(0);
    await expect(popup.getByRole('button', { name: 'Replace sign-in' })).toBeEnabled();
    await expect(popup.getByRole('button', { name: 'Remove saved sign-in' })).toBeVisible();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-21-mongo-saved');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(opener).toBeFocused();
    expect(m.sent).toEqual([]);
  }
});

test('UIT-CONN-22: Mongo steps 1 to 4 are each reached (needs access, script, Test, Recording) and the status card stays on Recording', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST mongo/credential {ok, databases:3}; POST mongo/check answers "ok"');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccess);
    m.checks.mongo = [MONGO_STATE.recording];
    const { card, popup } = await openPopup(page, 'mongo', 'flow');
    await expect(card).toContainText('Needs access');
    await expect(popup.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(popup.getByLabel('Address', { exact: true })).toHaveValue('localhost:27017');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-22a-mongo-step1');
    await popup.getByRole('button', { name: 'Make the read-only user' }).click();

    await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
    await expect(popup.getByText('The script asks you for the new password inside the window. Type it there. This screen never sees it.')).toBeVisible();
    await expect(popup.getByLabel('User name', { exact: true }), 'the user name is filled for the person').toHaveValue('unravis-bb');
    await popup.getByRole('button', { name: 'Show the script' }).click();
    await expect(popup.getByRole('textbox', { name: 'Script' })).toHaveValue(/passwordPrompt\(\)/);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-22b-mongo-step2');
    const box = popup.getByLabel('Password', { exact: true });
    await box.fill(SECRET);
    await expectMasked(page, box);
    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('MongoDB: recording')).toBeVisible();
    await expect(popup.getByText('The recorder reads MongoDB every 15 seconds. It only reads.')).toBeVisible();
    expect(m.sent).toEqual([{ kind: 'mongo', path: 'credential', body: { address: 'localhost:27017', user: 'unravis-bb', password: SECRET } }]);
    await noSecretAnywhere(page);
    await shot(page, 'UIT-CONN-22c-mongo-step4');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card).toContainText('Recording');
  }
});

test('UIT-CONN-23: Mongo with empty fields: every missing part is refused on this screen, no request is sent, and the address cannot carry a sign-in', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only. The refusals here are the popup\'s own and send no request');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'mongo', 'flow');
    const test1 = popup.getByRole('button', { name: 'Test and list databases' });
    await test1.click();
    const refusal = 'That user name or password cannot be used. Both are needed. Neither may have line breaks.';
    await expect(result(popup)).toHaveText(refusal);
    await expect(result(popup)).toHaveClass(BAD);
    await expect(result(popup)).toBeFocused();
    await fillMongo(popup, { user: MONGO_USER });          // user but no password
    await test1.click();
    await expect(result(popup)).toHaveText(refusal);
    await fillMongo(popup, { user: '', password: SECRET }); // password but no user
    await test1.click();
    await expect(result(popup)).toHaveText(refusal);
    await expect(popup.getByLabel('Password', { exact: true }), 'the password is emptied after a refusal').toHaveValue('');
    await fillMongo(popup, { address: '', user: MONGO_USER, password: SECRET }); // no address
    await test1.click();
    await expect(result(popup)).toHaveText(refusal);
    await fillMongo(popup, { address: `${MONGO_USER}:${SECRET}@localhost:27017`, user: MONGO_USER, password: SECRET }); // sign-in inside the address
    await test1.click();
    await expect(result(popup)).toHaveText('Type the user name and password in their own boxes, not in the address.');
    expect(m.sent, 'no request was sent').toEqual([]);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-23-mongo-empty');
  }
});

test('UIT-CONN-24: Mongo wrong password: the recorder\'s refusal is shown, both boxes are emptied and the secret is not in the page', async ({ page, api, allow }) => {
  mockNote('MOCK: POST mongo/credential answered 422 reason mongo-auth-refused (real shape)');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.cred.mongo = M.refused;
    const { popup } = await openPopup(page, 'mongo', 'flow');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await expectMasked(page, popup.getByLabel('Password', { exact: true }));
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('Mongo did not accept that user name and password. Nothing was saved. Check the Mongo details, then try again.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await expect(popup.getByLabel('User name', { exact: true })).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeDisabled();
    expect(m.sent).toEqual([{ kind: 'mongo', path: 'credential', body: { address: 'localhost:27017', user: MONGO_USER, password: SECRET } }]);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-24-mongo-wrong-password');
  }
});

test('UIT-CONN-25: Mongo no access: a user that cannot read is refused in the recorder\'s words, and a read-only answer of "denied" says what to ask for', async ({ page, api, allow }) => {
  mockNote('MOCK: POST mongo/credential answered 422 mongo-cannot-read; then a later credential {ok} followed by POST mongo/check state "denied"');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.cred.mongo = M.cannotRead;
    const { popup } = await openPopup(page, 'mongo', 'flow');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('That Mongo user may not run the commands the recorder needs (serverStatus). Nothing was saved.');
    await expect(result(popup)).toHaveClass(BAD);
    await shot(page, 'UIT-CONN-25a-mongo-cannot-read');
    m.cred.mongo = ok({ ok: true, databases: 2 });
    m.checks.mongo = [MONGO_STATE.denied];
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('MongoDB would not let it read.');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toHaveClass(BAD);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-25b-mongo-denied');
  }
});

test('UIT-CONN-26: Mongo server unreachable: the refusal says Mongo did not answer, the boxes are emptied and the test can be pressed again', async ({ page, api, allow }) => {
  mockNote('MOCK: POST mongo/credential answered 422 reason mongo-unreachable; POST mongo/check answers state "down"');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.cred.mongo = M.unreachable;
    const { popup } = await openPopup(page, 'mongo', 'flow');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('Mongo did not answer on this PC. Check the address and that Mongo is running. Nothing was saved.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Test and list databases' })).toBeEnabled();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-26-mongo-unreachable');
  }
});

test('UIT-CONN-27: Mongo changing a saved sign-in: Remove asks first, Keep it changes nothing, Replace starts at step 1, and a real removal updates the card', async ({ page, api }) => {
  mockNote('MOCK: POST mongo/credential/clear {ok}; POST mongo/check answers "credential-needed" after the removal');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.recording);
    const { card, opener, popup } = await openPopup(page, 'mongo', 'manage');
    await popup.getByRole('button', { name: 'Remove saved sign-in' }).click();
    await expect(popup.getByText('Remove the saved sign-in?')).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Keep it' })).toBeFocused();
    await shot(page, 'UIT-CONN-27a-mongo-remove-ask');
    await popup.getByRole('button', { name: 'Keep it' }).click();
    expect(m.sent).toEqual([]);

    await popup.getByRole('button', { name: 'Replace sign-in' }).click();
    const flow = popupOf(page, 'mongo', 'flow'); // the title changes with the mode
    await expect(flow.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(flow.getByLabel('User name', { exact: true })).toHaveValue('');
    await expect(flow.getByLabel('Password', { exact: true })).toHaveValue('');
    await expect(flow.getByLabel('Address', { exact: true })).toHaveValue('localhost:27017');
    await noSideways(page, flow);
    await shot(page, 'UIT-CONN-27b-mongo-replace');
    await flow.getByRole('button', { name: 'Close' }).click();
    await expect(flow).toBeHidden();

    await opener.click(); // the status pop-up is still open behind: the same card button opens the popup again, in manage mode
    const again = { popup: popupOf(page, 'mongo', 'manage'), card };
    await expect(again.popup).toBeVisible();
    m.checks.mongo = [MONGO_STATE.needsAccess];
    await again.popup.getByRole('button', { name: 'Remove saved sign-in' }).click();
    await again.popup.getByRole('button', { name: 'Remove saved sign-in' }).last().click();
    await expect(result(again.popup)).toContainText('Removed. The recorder has no saved sign-in now.');
    expect(m.sent).toEqual([{ kind: 'mongo', path: 'clear', body: {} }]);
    await expect(card).toContainText('Needs access');
    await shot(page, 'UIT-CONN-27c-mongo-removed');
  }
});

test('UIT-CONN-28: Mongo success path: fill the login, Test and list databases, Next, Done, and the card says Recording', async ({ page, api }) => {
  mockNote('MOCK: POST mongo/credential {ok, databases:3}; POST mongo/check answers "ok"');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    m.checks.mongo = [MONGO_STATE.recording];
    const { card, opener, popup } = await openPopup(page, 'mongo', 'flow');
    await expect(card).toContainText('Needs access');
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText('Connected to: localhost:27017 (3 databases)');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toContainText('Last read 2026-10-20 08:59 UTC');
    await expect(result(popup)).not.toHaveClass(BAD);
    await expect(popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-28a-mongo-connected');
    await popup.getByRole('button', { name: 'Next' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('First reading 2026-10-20 08:59 UTC')).toBeVisible();
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card).toContainText('Recording');
    await expect(opener).toBeFocused();
    await shot(page, 'UIT-CONN-28b-mongo-card-recording');
  }
});

test('UIT-CONN-29: Mongo Escape, Close and busy: leaving is immediate, typed values are gone on the next open, and Escape while the recorder answers only says so', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST mongo/credential is held open by the test for the busy part');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    const o = await openPopup(page, 'mongo', 'flow');
    await fillMongo(o.popup, { address: 'otherhost:1', user: MONGO_USER, password: SECRET });
    await page.keyboard.press('Escape');
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
    await o.opener.click();
    await expect(o.popup.getByLabel('Address', { exact: true }), 'the address is back to its default').toHaveValue('localhost:27017');
    await expect(o.popup.getByLabel('User name', { exact: true })).toHaveValue('');
    await expect(o.popup.getByLabel('Password', { exact: true })).toHaveValue('');
    await o.popup.getByRole('button', { name: 'Close' }).click();
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
    await o.opener.click();

    let release!: () => void;
    m.hold = new Promise<void>((r) => { release = r; });
    await fillMongo(o.popup, { user: MONGO_USER, password: SECRET });
    await o.popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(o.popup.getByRole('button', { name: 'Checking…' })).toBeDisabled();
    await page.keyboard.press('Escape');
    await expect(o.popup).toBeVisible();
    await expect(o.popup.getByText('One moment. The recorder is still answering.')).toBeVisible();
    await shot(page, 'UIT-CONN-29-mongo-busy');
    release();
    m.hold = null;
    await expect(result(o.popup)).toContainText(TESTED);
  }
});

test('UIT-CONN-30: Mongo password box: masked, Show password flips it and back, and the secret is never in the page text, address, storage or the screenshot', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'mongo', 'flow');
    const box = popup.getByLabel('Password', { exact: true });
    await fillMongo(popup, { user: MONGO_USER, password: SECRET });
    await expectMasked(page, box);
    const toggle = popup.getByRole('button', { name: 'Show password' });
    await toggle.click();
    await expect(box).toHaveAttribute('type', 'text');
    await popup.getByRole('button', { name: 'Hide password' }).click();
    await expect(box).toHaveAttribute('type', 'password');
    await expectMasked(page, box);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-30-mongo-masked');
    expect(await box.evaluate((el) => (el as HTMLInputElement).value)).toBe(SECRET);
  }
});

test('UIT-CONN-31: Mongo keyboard: Tab reaches every control in order with a visible ring and stays in the popup; focus returns to the card button', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, MONGO_STATE.needsAccess);
    let o = await openPopup(page, 'mongo', 'flow');
    await expect(o.popup.getByRole('heading', { name: 'Connect MongoDB to the recorder' })).toBeFocused();
    await tabOrder(page, o.popup, ['Start the tutorial', 'Address', 'User name', 'Password', /^Show password$/, 'Test and list databases', 'Close', 'Make the read-only user']);
    await page.keyboard.press('Escape');
    await expect(o.opener).toBeFocused();

    m.pc = MONGO_STATE.recording;
    await page.reload();
    o = await openPopup(page, 'mongo', 'manage');
    await tabOrder(page, o.popup, ['Start the tutorial', 'Replace sign-in', 'Check again', 'Remove saved sign-in', 'Close', 'Done']);
    await o.popup.getByRole('button', { name: 'Done' }).press('Enter');
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
  }
});

test('UIT-CONN-32: Mongo long text: a very long computer name, a very long host and a very long recorder sentence wrap and never push the popup sideways', async ({ page, api, allow }) => {
  mockNote('MOCK: this-pc state with a very long sentence; the list answer with a very long name; POST mongo/credential answers 422 with a long text');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  m.longName = LONG_TOKEN;
  const longSay = 'The recorder could not use Mongo. ' + 'Nothing about this was saved or sent anywhere else. '.repeat(8) + LONG_TOKEN;
  const longHost = 'h'.repeat(200) + '.example.com:27017';
  for (const vp of VPS) {
    await m.reset(page, vp, { ...MONGO_STATE.needsAccessNoScript, mongoState: 'down', mongoSay: longSay });
    m.cred.mongo = refuse('mongo-unreachable', longSay, MONGO_NEXT + ' ' + LONG_TOKEN);
    const { card, popup } = await openPopup(page, 'mongo', 'flow', LONG_TOKEN);
    await expect(popup.getByText(LONG_TOKEN + ' (this PC)')).toBeVisible();
    await expect(card).toContainText('Cannot reach');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-32a-mongo-long-name');
    await fillMongo(popup, { address: longHost, user: MONGO_USER, password: SECRET });
    await noSideways(page, popup);
    await popup.getByRole('button', { name: 'Test and list databases' }).click();
    await expect(result(popup)).toContainText(LONG_TOKEN);
    await expect(result(popup)).toBeInViewport();
    expect(m.sent[0]?.body.address).toBe(longHost);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-32b-mongo-long-error');
    await expect(popup.getByLabel('Address', { exact: true }), 'the long host is kept for another try').toHaveValue(longHost);
  }
});
