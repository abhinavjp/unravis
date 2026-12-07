import { test, expect } from '../support/fixtures';
import { stubWorld } from '../support/bbStatus';
import { goHome } from '../support/ui';

// BBST-8: the case wizard's Redis card ("Redis connection"): Save connection saves the named connection to the Redis list, adds the address to the case
// and says whether the port answered. The save is held here so the "saving" state can be seen; the password is a stand-in and is never shown.
const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
const FAKE = 'not-a-real-secret';

test('BBST-8 CWRS-1 Save connection shows saving, then the saved line, adds the address and sends the typed values once', async ({ page }) => {
  await stubWorld(page, 'redis', OK);
  await page.route('**/api/probe/reachable', (route) => route.fulfill({ json: { reachable: true } }));
  const bodies: Record<string, unknown>[] = [];
  let release!: () => void;
  const held = new Promise<void>((resolve) => { release = resolve; });
  await page.route('**/api/redis-connections', async (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: [] });
    const body = route.request().postDataJSON() as { label: string; host: string; port: number; username: string; password: string };
    bodies.push(body);
    await held;
    await route.fulfill({ json: { id: 'case-redis', label: body.label, host: body.host, port: body.port, username: body.username, hasPassword: body.password === FAKE } });
  });
  await goHome(page);
  await page.getByRole('button', { name: 'Create a new case' }).click();
  await page.getByLabel('Case name').fill('Redis connection save');
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  await page.getByRole('button', { name: /^Redis\b/ }).click();
  // The card has separate Server and Port fields (RedisCaseCard.svelte), not one "Redis address" box. Their ids are fixed, so the test does not depend on the copy.
  await page.locator('#cw-host').fill('127.0.0.1');
  await page.locator('#cw-port').fill('6380');
  await page.locator('#cw-usr').fill('case-reader');
  await page.locator('#cw-pw').fill(FAKE);
  await page.locator('#cw-name').fill('Redis for this case');
  const save = page.locator('[data-key="cw-save"]');
  await save.click();
  // Saving: the button is off (so a second press cannot send twice) and no result line yet.
  await expect(save).toBeDisabled();
  await expect(page.locator('#cw-res .line')).toHaveCount(0);
  await expect.poll(() => bodies.length).toBe(1);
  release();
  // Saved: the line names the connection, the address is on the case, the button is back, and the password field is empty again.
  await expect(page.locator('#cw-res .line')).toContainText('Redis for this case');
  await expect(page.getByRole('button', { name: 'Remove 127.0.0.1:6380' })).toBeVisible();
  await expect(save).toBeEnabled();
  await expect(page.locator('#cw-pw')).toHaveValue('');
  expect(bodies).toEqual([{ label: 'Redis for this case', host: '127.0.0.1', port: 6380, username: 'case-reader', password: FAKE, rememberPassword: true }]);
});
