// BBMX-2: every button of the "Connect MongoDB to the recorder" and "Connect Redis to the recorder" pop-ups, pressed by its data hook,
// with what it changes checked afterwards. Path: Home > Blackbox (header) > web-a row > More about this recorder > the MongoDB or Redis
// card button. Each test starts at home.
// The demo has no real Redis or MongoDB, so the recorder's answers are the test's, through the same mock the UI packet B specs use
// (tools/e2e/support/ui-connect-lib.ts): the this-PC state, POST {redis,mongo}/check, POST {redis,mongo}/credential[/clear].
import { test, expect, type Page } from '../support/fixtures';
import { goHome } from '../support/ui';
import { MONGO_STATE, MONGO_USER, Mock, REDIS_STATE, SECRET, TESTED, fillMongo, openPopup, popupOf, pw, result } from '../support/ui-connect-lib';

const VP = { width: 1440, height: 900 };
const tourOf = (page: Page) => page.locator('section.tour-pop[role="dialog"]');

/** The mock, the state of this PC for the test, and the start screen. */
async function start(page: Page, api: Parameters<typeof Mock.install>[1], state: Record<string, unknown>): Promise<Mock> {
  await goHome(page);
  const m = await Mock.install(page, api);
  await m.reset(page, VP, state);
  await goHome(page);
  return m;
}

const clipboard = (page: Page) => page.evaluate(() => navigator.clipboard.readText());

test('BBMX-2bh: MongoDB saved sign-in: Check again reads, Remove asks first and Keep it keeps, Replace starts over, Close closes, Remove removes, Done closes, and the tutorial button starts the tour', async ({ page, api }) => {
  const m = await start(page, api, MONGO_STATE.recording);
  const { card, opener, popup } = await openPopup(page, 'mongo', 'manage');

  m.checks.mongo = [MONGO_STATE.recording];
  await popup.locator('[data-mongox-check-again]').click();
  await expect(result(popup)).toContainText('Connected to: localhost:27017.');
  await expect(result(popup)).toContainText(TESTED);
  expect(m.checkCalls.mongo).toBe(1);

  const ask = popup.getByText('Remove the saved sign-in? Recording will stop until you add a new one.');
  await popup.locator('[data-mongox-remove-ask]').click();
  await expect(ask).toBeVisible();
  const keep = popup.locator('[data-mongox-keep]');
  await expect(keep).toBeFocused();
  await keep.click();
  await expect(ask).toHaveCount(0);
  expect(m.sent).toEqual([]);

  await popup.locator('[data-mongox-replace]').click();
  const flow = popupOf(page, 'mongo', 'flow');
  await expect(flow.getByText('Step 1 of 4: Connection')).toBeVisible();
  await expect(flow.getByText('Replacing the saved sign-in. Nothing changes until you press Test and list databases.')).toBeVisible();
  await flow.locator('[data-mongox-close]').click();
  await expect(flow).toBeHidden();
  await expect(opener).toBeFocused();

  await opener.click();
  await expect(popup).toBeVisible();
  await popup.locator('[data-mongox-remove-ask]').click();
  m.checks.mongo = [MONGO_STATE.needsAccess];
  await popup.locator('[data-mongox-remove]').click();
  await expect(result(popup)).toContainText('Removed. The recorder has no saved sign-in now.');
  expect(m.sent).toEqual([{ kind: 'mongo', path: 'clear', body: {} }]);
  await popup.locator('[data-mongox-primary]').click();
  await expect(popup).toBeHidden();
  await expect(card).toContainText('Needs access');

  await card.locator('[data-card-action="mongo"]').click();
  const again = popupOf(page, 'mongo', 'flow');
  await expect(again).toBeVisible();
  await again.locator('[data-mongox-tour]').click();
  await expect(again).toBeHidden();
  await expect(tourOf(page)).toBeVisible();
});

test('BBMX-2bi: MongoDB steps: Make the read-only user, Show the script, Copy script and undo, Back, Test and list databases, Next, and Open charts', async ({ page, api, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const m = await start(page, api, MONGO_STATE.needsAccess);
  const { popup } = await openPopup(page, 'mongo', 'flow');

  const primary = popup.locator('[data-mongox-primary]');
  await expect(primary).toHaveText('Make the read-only user');
  await primary.click();
  await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();

  const script = popup.getByRole('textbox', { name: 'Script' });
  const toggle = popup.locator('[data-mongox-script-toggle]');
  await expect(script).toBeHidden();
  await toggle.click();
  await expect(script).toBeVisible();
  await expect(toggle).toHaveText('Hide the script');
  await popup.locator('[data-mongox-copy-script]').click();
  await expect(popup.getByText('Copied.', { exact: true })).toHaveCount(1);
  await expect.poll(() => clipboard(page)).toContain('createUser(');
  await popup.getByText('Undo later', { exact: true }).click();
  await popup.locator('[data-mongox-copy-undo]').click();
  await expect(popup.getByText('Copied.', { exact: true })).toHaveCount(2);
  await expect.poll(() => clipboard(page)).toContain('dropUser(');

  await popup.locator('[data-mongox-back]').click();
  await expect(popup.getByText('Step 1 of 4: Connection')).toBeVisible();

  m.checks.mongo = [MONGO_STATE.recording];
  await fillMongo(popup, { user: MONGO_USER, password: SECRET });
  await popup.locator('[data-mongox-test]').click();
  await expect(result(popup)).toContainText('Connected to: localhost:27017 (3 databases)');
  expect(m.sent).toEqual([{ kind: 'mongo', path: 'credential', body: { address: 'localhost:27017', user: MONGO_USER, password: SECRET } }]);
  await expect(primary).toHaveText('Next');
  await primary.click();
  await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();

  await popup.locator('[data-mongox-open-charts]').click();
  await expect(popup).toBeHidden();
  await expect(page.getByRole('dialog', { name: 'Charts: web-a' })).toBeVisible();
});

test('BBMX-2bj: Redis saved password: Check again reads, Remove asks first and Keep it keeps, Replace starts over, Close closes, Remove removes, Done closes, and the tutorial button starts the tour', async ({ page, api }) => {
  const m = await start(page, api, REDIS_STATE.recording);
  const { card, opener, popup } = await openPopup(page, 'redis', 'manage');

  m.checks.redis = [REDIS_STATE.recording];
  await popup.locator('[data-redisx-check-again]').click();
  await expect(result(popup)).toContainText('Connected to Redis on this PC.');
  await expect(result(popup)).toContainText(TESTED);
  expect(m.checkCalls.redis).toBe(1);

  const ask = popup.getByText('Remove the saved password? Recording will stop until you add a new one.');
  await popup.locator('[data-redisx-remove-ask]').click();
  await expect(ask).toBeVisible();
  const keep = popup.locator('[data-redisx-keep]');
  await expect(keep).toBeFocused();
  await keep.click();
  await expect(ask).toHaveCount(0);
  expect(m.sent).toEqual([]);

  await popup.locator('[data-redisx-replace]').click();
  const flow = popupOf(page, 'redis', 'flow');
  await expect(flow.getByText('Step 1 of 4: Connection')).toBeVisible();
  await expect(flow.getByText('Replacing the saved password. Nothing changes until you press Check.')).toBeVisible();
  await flow.locator('[data-redisx-close]').click();
  await expect(flow).toBeHidden();
  await expect(opener).toBeFocused();

  await opener.click();
  await expect(popup).toBeVisible();
  await popup.locator('[data-redisx-remove-ask]').click();
  m.checks.redis = [REDIS_STATE.needsAccess];
  await popup.locator('[data-redisx-remove]').click();
  await expect(result(popup)).toContainText('Removed. The recorder has no saved password now.');
  expect(m.sent).toEqual([{ kind: 'redis', path: 'clear', body: {} }]);
  await popup.locator('[data-redisx-primary]').click();
  await expect(popup).toBeHidden();
  await expect(card).toContainText('Needs access');

  await card.locator('[data-card-action="redis"]').click();
  const again = popupOf(page, 'redis', 'flow');
  await expect(again).toBeVisible();
  await again.locator('[data-redisx-tour]').click();
  await expect(again).toBeHidden();
  await expect(tourOf(page)).toBeVisible();
});

test('BBMX-2bk: Redis steps: Show password, Make the read-only user, Show the script, Copy script and undo, Back, Check, Next, and Open charts', async ({ page, api, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const m = await start(page, api, REDIS_STATE.needsAccess);
  const { popup } = await openPopup(page, 'redis', 'flow');

  const box = pw(popup, 'redis');
  await box.fill(SECRET);
  const show = popup.locator('[data-redisx-show-password]');
  await expect(show).toHaveAttribute('aria-pressed', 'false');
  await show.click();
  await expect(box).toHaveAttribute('type', 'text');
  await expect(show).toHaveAttribute('aria-pressed', 'true');
  await show.click();
  await expect(box).toHaveAttribute('type', 'password');
  await box.fill('');

  const primary = popup.locator('[data-redisx-primary]');
  await expect(primary).toHaveText('Make the read-only user');
  await primary.click();
  await expect(popup.getByText('Step 2 of 4: Read-only user')).toBeVisible();
  await popup.getByLabel('Choose a password for the new user', { exact: true }).fill(SECRET);

  const script = popup.getByRole('textbox', { name: 'Script' });
  const toggle = popup.locator('[data-redisx-script-toggle]');
  await expect(script).toBeHidden();
  await toggle.click();
  await expect(script).toBeVisible();
  await expect(toggle).toHaveText('Hide the script');
  await popup.locator('[data-redisx-copy-script]').click();
  await expect(popup.getByText('Copied.', { exact: true })).toHaveCount(1);
  await expect.poll(() => clipboard(page)).toContain('ACL SETUSER unravis-bb');
  await popup.getByText('Undo later', { exact: true }).click();
  await popup.locator('[data-redisx-copy-undo]').click();
  await expect(popup.getByText('Copied.', { exact: true })).toHaveCount(2);
  await expect.poll(() => clipboard(page)).toContain('ACL DELUSER unravis-bb');

  await popup.locator('[data-redisx-back]').click();
  await expect(popup.getByText('Step 1 of 4: Connection')).toBeVisible();

  m.checks.redis = [REDIS_STATE.recording];
  await pw(popup, 'redis').fill(SECRET);
  await popup.locator('[data-redisx-check]').click();
  await expect(result(popup)).toContainText('Connected to Redis on this PC.');
  expect(m.sent).toEqual([{ kind: 'redis', path: 'credential', body: { password: SECRET } }]);
  await expect(primary).toHaveText('Next');
  await primary.click();
  await expect(popup.getByText('Step 4 of 4: Recording')).toBeVisible();

  await popup.locator('[data-redisx-open-charts]').click();
  await expect(popup).toBeHidden();
  await expect(page.getByRole('dialog', { name: 'Charts: web-a' })).toBeVisible();
});
