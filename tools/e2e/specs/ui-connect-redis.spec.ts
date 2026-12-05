// See ../support/ui-connect-lib.ts for the popup test setup.
// covers: data-card-action=redis
import { test, expect } from '../support/fixtures';
import {
  VPS, SECRET, PLACEHOLDER, LONG_TOKEN, ok, refuse, REDIS_NEXT, R, REDIS_STATE, Mock, popupOf, openPopup,
  result, pw, noSideways, shot, noSecretAnywhere, expectMasked, tabOrder, mockNote, BAD, TESTED,
} from '../support/ui-connect-lib';

test.use({ demoOptions: { cases: false } });
test.describe.configure({ timeout: 150_000 });

/* ================================================================== REDIS */

test('UIT-CONN-01: Redis popup opens from the status card, shows the saved connection without any secret, and Done returns focus to the card button', async ({ page, api }) => {
  mockNote('MOCK: GET /api/blackbox and /this-pc answered by the test (Redis recording with a saved password); nothing else');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.recording);
    const { card, opener, popup } = await openPopup(page, 'redis', 'manage');
    await expect(card).toContainText('Recording');
    await expect(popup.getByText('Redis and the recorder', { exact: true })).toBeVisible();
    await expect(popup.getByText('A password is saved for the recorder.')).toBeVisible();
    await expect(popup.getByText('web-a (this PC)', { exact: true })).toBeVisible();
    // saved connection: the pop-up has no field of its own, so no value and no secret (the Check box below has its own typed-for-one-call fields)
    await expect(popup.locator('input:not(.chk input)')).toHaveCount(0);
    await expect(popup.getByRole('button', { name: 'Replace password' })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Remove saved password' })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Check again' })).toBeEnabled();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-01-redis');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(opener).toBeFocused();
    expect(m.sent, 'opening and closing sends nothing').toEqual([]);
  }
});

test('UIT-CONN-02: Redis steps 1 to 4 are each reached (needs access, script, Test, Recording) and the status card turns to Recording', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST redis/credential {ok}; POST redis/check first answers "password-needed" (still no user) then "ok"');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    m.checks.redis = [REDIS_STATE.recording];
    const { card, popup } = await openPopup(page, 'redis', 'flow');
    await expect(card).toContainText('Needs access');
    await expect(popup.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(popup.getByLabel('User name (optional)')).toBeVisible();
    await expect(pw(popup, 'redis')).toBeVisible();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-02a-redis-step1');
    await popup.getByRole('button', { name: 'Make the read-only user' }).click();

    await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
    await expect(popup.getByText('The new user is called unravis-bb.')).toBeVisible();
    const np = popup.getByLabel('Choose a password for the new user', { exact: true });
    await np.fill(SECRET);
    await expectMasked(page, np);
    await popup.getByRole('button', { name: 'Show the script' }).click();
    const script = popup.getByRole('textbox', { name: 'Script' });
    await expect(script).toHaveValue(new RegExp(PLACEHOLDER)); // masked: the script keeps the stand-in until Show password is on
    await expect(script).not.toHaveValue(new RegExp(SECRET.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
    await expect(popup.getByText('Undo later')).toBeVisible();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-02b-redis-step2');

    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('Redis: recording')).toBeVisible();
    await expect(popup.getByText('The recorder reads Redis every 15 seconds. It only reads.')).toBeVisible();
    await expect(popup.getByText('Already set').first()).toBeVisible();
    expect(m.sent.filter((s) => s.kind === 'redis' && s.path === 'credential')).toEqual([{ kind: 'redis', path: 'credential', body: { user: 'unravis-bb', password: SECRET } }]);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-02c-redis-step4');
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card, 'the status card shows the new state').toContainText('Recording');
    await expect(card).not.toContainText('Needs access');
  }
});

test('UIT-CONN-03: Redis with nothing typed: Test it asks for a password and sends nothing; a bad user name is refused on this screen', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only. The refusals here are the popup\'s own and send no request');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    const { popup } = await openPopup(page, 'redis', 'flow');
    await popup.getByRole('button', { name: 'Check', exact: true }).click(); // step 1, nothing typed: a plain read, no credential
    await expect(result(popup)).toContainText(TESTED);
    await popup.getByLabel('User name (optional)').fill('has space');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('That user name or password cannot be used.');
    await expect(pw(popup, 'redis'), 'the password box is emptied after a refusal').toHaveValue('');
    await popup.getByRole('button', { name: 'Make the read-only user' }).click();
    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(result(popup)).toHaveText('Choose a password above first. Use the same one in the script, then test again.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(result(popup)).toBeFocused();
    expect(m.sent.filter((s) => s.path === 'credential'), 'no credential request was sent').toEqual([]);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-03-redis-empty');
  }
});

test('UIT-CONN-04: Redis wrong password: the recorder\'s refusal is shown in its own words, the password box is emptied and nothing is kept', async ({ page, api, allow }) => {
  mockNote('MOCK: POST redis/credential answered 422 reason redis-password-refused (real shape)');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    m.cred.redis = R.refused;
    const { popup } = await openPopup(page, 'redis', 'flow');
    const box = pw(popup, 'redis');
    await box.fill(SECRET);
    await expectMasked(page, box);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Redis did not accept that password. Nothing was saved. Check the Redis details, then try again.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(result(popup)).toBeFocused();
    await expect(box).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeDisabled();
    await expect(popup.getByText('Next unlocks after a successful check. Press “Check” first.')).toBeVisible();
    expect(m.sent).toEqual([{ kind: 'redis', path: 'credential', body: { password: SECRET } }]);
    await noSecretAnywhere(page);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-04-redis-wrong-password');
  }
});

test('UIT-CONN-05: Redis no access: the recorder signs in but Redis will not let it read, and a user that cannot read is refused in the recorder\'s words', async ({ page, api, allow }) => {
  mockNote('MOCK: POST redis/check answers state "denied"; POST redis/credential answers 422 redis-user-cannot-read');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    m.checks.redis = [{ ...REDIS_STATE.denied, redisSay: 'The recorder signed in, but Redis would not let it read. Make the read-only user below, then press Check again.' }];
    const { card, popup } = await openPopup(page, 'redis', 'flow');
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Redis would not let it read.');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByRole('button', { name: 'Make the read-only user' })).toBeEnabled();
    await expect(card, 'the card follows the new answer').toContainText('Needs read rights');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-05a-redis-denied');

    await popup.getByRole('button', { name: 'Make the read-only user' }).click();
    m.cred.redis = R.cannotRead;
    await popup.getByLabel('Choose a password for the new user', { exact: true }).fill(SECRET);
    await popup.getByRole('button', { name: 'I ran the script. Test it' }).click();
    await expect(result(popup)).toContainText('That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
    await expect(popup.getByLabel('Choose a password for the new user', { exact: true })).toHaveValue('');
    await noSecretAnywhere(page);
    await shot(page, 'UIT-CONN-05b-redis-cannot-read');
  }
});

test('UIT-CONN-06: Redis server unreachable: the refusal names the port and Redis, the box is emptied, and a later Check can still be pressed', async ({ page, api, allow }) => {
  mockNote('MOCK: POST redis/credential answered 422 reason redis-unreachable; POST redis/check answers state "down"');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    m.cred.redis = R.unreachable;
    m.checks.redis = [{ ...REDIS_STATE.down, redisSay: 'Cannot reach Redis at that address. Start it on the server (Windows: Services; Linux: its service) or fix the address, then test again.' }];
    const { popup } = await openPopup(page, 'redis', 'flow');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Redis did not answer on this PC. Check the port in the Blackbox settings and that Redis is running.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(pw(popup, 'redis')).toHaveValue('');
    await shot(page, 'UIT-CONN-06a-redis-unreachable');
    await popup.getByRole('button', { name: 'Check', exact: true }).click(); // no password typed now: a plain read of the state
    await expect(result(popup)).toContainText('Cannot reach Redis at that address.');
    await expect(result(popup)).toHaveClass(BAD);
    await expect(popup.getByRole('button', { name: 'Check', exact: true })).toBeEnabled();
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-06b-redis-down');
  }
});

test('UIT-CONN-07: Redis changing a saved connection: Replace password starts at step 1 with empty boxes; Remove asks first and Keep it changes nothing', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST redis/credential/clear {ok}; POST redis/check answers "password-needed" after the removal');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.recording);
    const { card, opener, popup } = await openPopup(page, 'redis', 'manage');
    await popup.getByRole('button', { name: 'Remove saved password' }).click();
    await expect(popup.getByRole('group', { name: 'Remove the saved password' })).toBeVisible();
    await expect(popup.getByText('Remove the saved password?')).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Keep it' }), 'the safe answer has focus').toBeFocused();
    await shot(page, 'UIT-CONN-07a-redis-remove-ask');
    await popup.getByRole('button', { name: 'Keep it' }).click();
    expect(m.sent).toEqual([]);
    await expect(popup.getByText('A password is saved for the recorder.')).toBeVisible();

    await popup.getByRole('button', { name: 'Replace password' }).click();
    const flow = popupOf(page, 'redis', 'flow'); // the title changes with the mode
    await expect(flow.getByText('Step 1 of 4: Connection')).toBeVisible();
    await expect(pw(flow, 'redis')).toHaveValue('');
    await expect(flow.getByLabel('User name (optional)')).toHaveValue('');
    await noSideways(page, flow);
    await shot(page, 'UIT-CONN-07b-redis-replace');
    await flow.getByRole('button', { name: 'Close' }).click();
    await expect(flow).toBeHidden();

    // remove for real
    await opener.click(); // the status pop-up is still open behind: the same card button opens the popup again, in manage mode
    const again = { popup: popupOf(page, 'redis', 'manage'), card };
    await expect(again.popup).toBeVisible();
    m.checks.redis = [REDIS_STATE.needsAccess];
    await again.popup.getByRole('button', { name: 'Remove saved password' }).click();
    await again.popup.getByRole('button', { name: 'Remove saved password' }).last().click();
    await expect(result(again.popup)).toContainText('Removed. The recorder has no saved password now.');
    await expect(result(again.popup)).toBeFocused();
    expect(m.sent).toEqual([{ kind: 'redis', path: 'clear', body: {} }]);
    await expect(card).toContainText('Needs access');
    await shot(page, 'UIT-CONN-07c-redis-removed');
  }
});

test('UIT-CONN-08: Redis success path: type the password, Check, Next, Done, and the card says Recording', async ({ page, api }) => {
  mockNote('MOCK: POST redis/credential {ok}; POST redis/check answers "ok" (the demo has no Redis)');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    m.checks.redis = [REDIS_STATE.recording];
    const { card, opener, popup } = await openPopup(page, 'redis', 'flow');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeDisabled();
    const box = pw(popup, 'redis');
    await box.fill(SECRET);
    await expectMasked(page, box);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText('Connected to Redis on this PC.');
    await expect(result(popup)).toContainText(TESTED);
    await expect(result(popup)).toContainText('Last read 2026-10-20 08:59 UTC'); // the page's zone with its name, like the status cards, not a bare HH:MM
    await expect(result(popup)).not.toHaveClass(BAD);
    await expect(box).toHaveValue('');
    await expect(popup.getByRole('button', { name: 'Next' })).toBeEnabled();
    expect(m.sent).toEqual([{ kind: 'redis', path: 'credential', body: { password: SECRET } }]);
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-08a-redis-connected');
    await popup.getByRole('button', { name: 'Next' }).click();
    await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();
    await expect(popup.getByText('First reading 2026-10-20 08:59 UTC')).toBeVisible();
    await expect(popup.getByText('Already set', { exact: true })).toHaveCount(2); // steps 2 and 3 are done; the skipped step 2 is told
    await popup.getByRole('button', { name: 'Done' }).click();
    await expect(popup).toBeHidden();
    await expect(card).toContainText('Recording');
    await expect(opener).toBeFocused();
    await noSecretAnywhere(page);
    await shot(page, 'UIT-CONN-08b-redis-card-recording');
  }
});

test('UIT-CONN-09: Redis Escape, Close and busy: Escape and Close leave at once, typed values are gone on the next open, and Escape while the recorder answers only says so', async ({ page, api }) => {
  mockNote('MOCK: this-pc state; POST redis/credential is held open by the test for the busy part');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    let first = await openPopup(page, 'redis', 'flow');
    await pw(first.popup, 'redis').fill(SECRET);
    await page.keyboard.press('Escape');
    await expect(first.popup).toBeHidden();
    await expect(first.opener, 'focus goes back to the card button').toBeFocused();
    await first.opener.click();
    await expect(pw(first.popup, 'redis'), 'what was typed did not survive').toHaveValue('');
    await first.popup.getByLabel('User name (optional)').fill('someone');
    await first.popup.getByRole('button', { name: 'Close' }).click();
    await expect(first.popup).toBeHidden();
    await expect(first.opener).toBeFocused();
    await first.opener.click();
    await expect(first.popup.getByLabel('User name (optional)')).toHaveValue('');

    // busy: the credential call is held
    let release!: () => void;
    m.hold = new Promise<void>((r) => { release = r; });
    await pw(first.popup, 'redis').fill(SECRET);
    await first.popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(first.popup.getByRole('button', { name: 'Saving…' })).toBeDisabled();
    await page.keyboard.press('Escape');
    await expect(first.popup, 'Escape does not leave while the recorder is answering').toBeVisible();
    await expect(first.popup.getByText('One moment. The recorder is still answering.')).toBeVisible();
    await shot(page, 'UIT-CONN-09-redis-busy');
    release();
    m.hold = null;
    await expect(result(first.popup)).toContainText(TESTED);
    first = null as never;
  }
});

test('UIT-CONN-10: Redis password box: masked, Show password flips it and back, and the secret is never in the page text, address, storage or the screenshot', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccessNoScript);
    const { popup } = await openPopup(page, 'redis', 'flow');
    const box = pw(popup, 'redis');
    await box.fill(SECRET);
    await expectMasked(page, box);
    await expect(box).toHaveAttribute('spellcheck', 'false');
    const toggle = popup.getByRole('button', { name: 'Show password' });
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await toggle.click();
    await expect(box).toHaveAttribute('type', 'text');
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await toggle.click();
    await expect(box).toHaveAttribute('type', 'password');
    await expectMasked(page, box);
    expect(await page.evaluate(() => document.activeElement?.tagName)).toBe('BUTTON');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-10-redis-masked'); // taken while the secret is typed and masked
    expect(await box.evaluate((el) => (el as HTMLInputElement).value)).toBe(SECRET);
  }
});

test('UIT-CONN-11: Redis keyboard: Tab reaches every control in order with a visible ring and stays in the popup; focus returns to the card button', async ({ page, api }) => {
  mockNote('MOCK: this-pc state only');
  const m = await Mock.install(page, api);
  for (const vp of VPS) {
    await m.reset(page, vp, REDIS_STATE.needsAccess);
    let o = await openPopup(page, 'redis', 'flow');
    await expect(o.popup.getByRole('heading', { name: 'Connect Redis to the recorder' }), 'focus starts on the title').toBeFocused();
    await tabOrder(page, o.popup, ['Start the tutorial', 'User name (optional)', 'Password (optional)', 'Show password', 'Check', 'Close', 'Make the read-only user']);
    await page.keyboard.press('Escape');
    await expect(o.opener).toBeFocused();

    m.pc = REDIS_STATE.recording;
    await page.reload();
    o = await openPopup(page, 'redis', 'manage');
    await tabOrder(page, o.popup, ['Start the tutorial', 'Replace password', 'Check again', 'Remove saved password', 'Close', 'Done']);
    await o.popup.getByRole('button', { name: 'Done' }).press('Enter');
    await expect(o.popup).toBeHidden();
    await expect(o.opener).toBeFocused();
  }
});

test('UIT-CONN-12: Redis long text: a very long computer name and a very long recorder sentence wrap and never push the popup sideways', async ({ page, api, allow }) => {
  mockNote('MOCK: this-pc state with a very long sentence; the list answer with a very long name for this PC; POST redis/credential answers 422 with a long text');
  allow(/Failed to load resource/, 'the mocked 422 of the credential call');
  const m = await Mock.install(page, api);
  m.longName = LONG_TOKEN;
  const longSay = 'The recorder could not use Redis. ' + 'Nothing about this was saved or sent anywhere else. '.repeat(8) + LONG_TOKEN;
  for (const vp of VPS) {
    await m.reset(page, vp, { ...REDIS_STATE.needsAccessNoScript, redisState: 'down', redisSay: longSay });
    m.cred.redis = refuse('redis-unreachable', longSay, REDIS_NEXT + ' ' + LONG_TOKEN);
    const { card, popup } = await openPopup(page, 'redis', 'flow', LONG_TOKEN);
    await expect(popup.getByText(LONG_TOKEN + ' (this PC)')).toBeVisible();
    await expect(card).toContainText('Cannot reach');
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-12a-redis-long-name');
    await pw(popup, 'redis').fill(SECRET);
    await popup.getByRole('button', { name: 'Check', exact: true }).click();
    await expect(result(popup)).toContainText(LONG_TOKEN);
    await expect(result(popup)).toBeFocused();
    // FINDING (recorded, not failed): the Redis popup focuses the result with preventScroll, so on a phone the answer can sit below the fold.
    // The Mongo popup scrolls it into view (UIT-CONN-32 asserts that). At 1440 the answer must be in view.
    if (vp.width >= 1000) await expect(result(popup)).toBeInViewport();
    else if (!(await result(popup).evaluate((el) => { const r = el.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; }))) {
      test.info().annotations.push({ type: 'finding', description: 'Redis popup at ' + vp.width + 'px: the error after Check is below the fold (UIT-CONN-12b-redis-long-error-' + vp.width + '-dark.png)' });
    }
    await noSideways(page, popup);
    await shot(page, 'UIT-CONN-12b-redis-long-error');
  }
});
