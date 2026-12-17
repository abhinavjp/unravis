// BBMX-1: see ../support/bb-click-matrix-lib.ts for the matrix contract and run options.
import type { Locator } from '@playwright/test';
import { test, expect, type Page } from '../support/fixtures';
import { openStatus, recorderMore, statusClose, statusDialog, stubDoctorHealthy, thisPcOf } from '../support/bbStatus';
import {
  type Kind, KINDS, WORD, BOXES, answer, arrange, runCell, sticker, keep, matrixTest, matrixCell,
} from '../support/bb-click-matrix-lib';

// =====================================================================================================================================================
// 1b: the Check rows of the Blackbox of a shared folder and of another server. The lib's own row generator picks the saved connection the moment the row shows,
// before the saved lists have been read, so the pick is skipped now and then. This copy waits for the picker (or the Redis address boxes) first.
// =====================================================================================================================================================
const THIN_REASONS = ['ok', 'not_set_up', 'cannot_reach', 'login_refused', 'wrong_database', 'permission_missing', 'driver_too_old', 'timeout'];
const ALL_REASONS = ['ok', 'not_set_up', 'host_not_found', 'cannot_reach', 'timeout', 'blocked_address', 'login_refused', 'wrong_database', 'tls', 'certificate',
  'permission_missing', 'too_many_rights', 'driver_too_old', 'windows_auth', 'not_redis', 'too_many', 'keeper_unavailable', 'busy', 'unavailable', 'failed'];

/** Another server's row asks which saved connection or which Redis address to use. Wait for that control, then pick or type, so a press of Check can go. */
async function completeRow(row: Locator, kind: Kind) {
  if (kind === 'redis') {
    await row.getByLabel('Server', { exact: true }).fill('redis-b.example.com');
    await row.getByLabel('Port', { exact: true }).fill('6379');
  } else {
    const picker = row.locator('select');
    await expect(picker.locator('option')).toHaveCount(2);
    await picker.selectOption(kind === 'sql' ? 'sql-saved-1' : 'mongo-saved-1');
    await expect(picker).toHaveValue(kind === 'sql' ? 'sql-saved-1' : 'mongo-saved-1');
  }
}

for (const box of BOXES.slice(1)) {
  const reasons = process.env.BBMX_FULL === '1' ? ALL_REASONS : THIN_REASONS;
  for (const kind of KINDS) {
    for (const reason of reasons) {
      const title = 'BBMX-1b: ' + box.label + ' (' + box.name + '), ' + WORD[kind] + ', ' + reason + ': every button of the row';
      if (!keep(title)) continue;
      matrixTest(title, matrixCell(async ({ page }) => {
        const asked: any[] = [];
        await arrange(page, box, { reason, set: true, asked });
        await runCell(page, box.label + '/' + kind + '/' + reason, kind, asked, async () => {
          const more = await recorderMore(page, box.name);
          const row = more.locator('[data-connections]').locator('[data-check="' + kind + '"]');
          await completeRow(row, kind);
          await row.getByRole('button', { name: /^Check (connection|again): / }).first().click();
          await expect(sticker(row)).not.toHaveText(/Not checked yet|Checking/, { timeout: 8000 });
          return { scope: row, row };
        });
      }));
    }
  }
}

const SCRIPT = {
  sql: '-- SQL read-access script for the matrix fixture',
  redis: '# Redis read-access script for the matrix fixture',
  mongo: '// MongoDB read-access script for the matrix fixture',
};
const CHECK_FAILURE = 'Read access is still missing in the matrix fixture.';
// A refused read on the SQL card names the recorder's login (prototype srvPerm, blackbox-status-charts-PROTOTYPE.html:1611; web/src/lib/copy/blackboxGuideCopy.ts:10),
// not the route stub's `plain`. Redis and Mongo keep showing the stubbed `<kind>Say` text.
const SQL_DENIED_CHECK = /Failed\. The login NT SERVICE\\UnravisBlackboxSql can sign in but cannot read the health numbers\. A server admin has to grant it access\./;

/**
 * Lays facts over what the recorder says. Same as the lib's patchBlackbox, except that a refresh still in flight when the test ends (the closing page
 * cuts it off) is let go instead of failing the test.
 */
async function patchBlackbox(page: Page, patch: (j: any) => void) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch().catch(() => null);
    const j = await res?.json().catch(() => null);
    if (!res || !j) return;
    patch(j);
    await route.fulfill({ response: res, json: j });
  });
}

// Screens a card button must never open: the Servers page, a drawer other than the Blackbox drawer the status was opened from, or a fix editor.
const OTHER_SCREENS = '.servers-page, .connections-drawer:not(.blackbox-drawer), [data-fix-editor]';

const AUTH = ['g-check', 'whole'];
const ADDRESS = ['check', 'sub:db-change', 'whole'];
const RIGHTS = ['g-check', 'g-copy', 'guide-help', 'whole'];
const DB_SETUP = ['sub:db-change'];
const SQL_SETUP = ['sub:sql-setup'];
// A SQL card in trouble also offers "Not sure what is wrong? Check this PC" (This PC only).
const SQL_DOCTOR = 'doctor-sql';

// Each cell names the recorder's wire value, the overview/detail chip and the expected detail actions.
const CARDS: Record<Kind, Record<string, [string, string, string[]]>> = {
  redis: {
    none: ['password-needed', 'Needs access', AUTH],
    refused: ['password-refused', 'Refused', AUTH],
    down: ['down', 'No answer', ADDRESS],
    old: ['too-old-for-user', 'Old Redis (before 6)', DB_SETUP],
    denied: ['denied', 'No access', RIGHTS],
    'not-trusted': ['not-trusted', 'Another program uses the port', DB_SETUP],
    'not-installed': ['not-installed', 'Not set up', DB_SETUP],
  },
  mongo: {
    none: ['credential-needed', 'Needs access', AUTH],
    refused: ['auth-refused', 'Refused', AUTH],
    down: ['down', 'No answer', ADDRESS],
    wide: ['wide', 'Too many rights', DB_SETUP],
    denied: ['denied', 'No access', [...RIGHTS, 'script-disclosure']],
    'not-trusted': ['not-trusted', 'Another program uses the port', DB_SETUP],
    'not-installed': ['not-installed', 'Not set up', DB_SETUP],
  },
  sql: {
    denied: ['denied', 'No access', ['check', 'sub:sql-grant', 'whole']],
    'auto-off': ['auto-off', 'Turned itself off', [...SQL_SETUP, SQL_DOCTOR]],
    'backing-off': ['backing-off', 'Retrying', [...SQL_SETUP, SQL_DOCTOR]],
    off: ['off', 'Off', SQL_SETUP],
  },
};

function back(pop: Locator) {
  return pop.getByRole('button', { name: 'Back', exact: true });
}

async function expectForm(pop: Locator, kind: Kind, addressOnly: boolean) {
  const form = pop.locator(`[data-whole-form="${kind}"]`);
  await expect(form).toBeVisible();
  const address = form.locator({ sql: '#f-srv', redis: '#r-port', mongo: '#m-uri' }[kind]);
  await expect(address).toBeEditable();
  await address.click();
  await expect(address).toBeFocused();
  if (kind === 'sql') {
    await expect(form.locator('#f-auth')).toBeVisible();
    // BL-1089 (prototype sqlForm, line 1840): Database sits in the collapsed "More settings" fold; open it first, then assert the same.
    await form.getByText('More settings', { exact: true }).click();
    await expect(form.locator('#f-db')).toBeEditable();
  } else {
    if (kind === 'redis') {
      await expect(form.locator('#r-host')).toHaveValue('127.0.0.1');
      // Owner 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H): the Redis server is never locked.
      await expect(form.locator('#r-host')).toBeEditable();
    }
    const password = form.locator(kind === 'redis' ? '#r-pw' : '#m-pw');
    if (addressOnly) {
      await expect(password).toBeHidden();
      await expect(pop.getByRole('button', { name: 'Change the whole connection', exact: true })).toBeVisible();
    } else {
      await expect(password).toBeEditable();
    }
  }
  await expect(pop.getByRole('button', { name: 'Test only', exact: true })).toBeEnabled();
  return form;
}

async function exerciseCard(page: Page, box: typeof BOXES[number], kind: Kind, state: string, badge: string, actions: string[]) {
  const url = page.url();
  const pop = await openStatus(page, box.name);
  const card = pop.locator(`[data-card="${kind}"]`).getByRole('button');
  const heading = pop.getByRole('heading', { name: WORD[kind], exact: true });
  const help = pop.locator(`[data-act="help"][data-id="${kind}"]`);
  const guide = pop.locator(`[data-guide="${kind}"]`);
  const result = pop.locator('#res');

  async function enterDetail() {
    await expect(card.locator('.chip')).toHaveText(badge);
    await card.click();
    await expect(heading).toBeFocused();
    await expect(pop.locator('.d-title .chip')).toHaveText(badge);
  }

  const locate = (key: string) => key === 'area-help' ? pop.locator('[data-act="help"]:not([data-id="g"])')
    : key === 'guide-help' ? pop.locator('[data-act="help"][data-id="g"]')
    : key === 'script-disclosure' ? pop.locator('[data-guide] summary')
    : pop.locator(`[data-key="${key}"], [data-act="${key}"]`);

  await expect(pop.locator('#pt')).toContainText(box.name);
  await enterDetail();
  const controls = pop.locator('button:visible, a[href]:visible, [role="button"]:visible, summary:visible');
  const keys = await controls.evaluateAll((elements) => elements.map((el) => {
    if (el.matches('summary') && el.closest('[data-guide]')) return 'script-disclosure';
    if (el.matches('[data-act="help"]')) return el.getAttribute('data-id') === 'g' ? 'guide-help' : 'area-help';
    return el.getAttribute('data-key') ?? el.getAttribute('data-act') ?? el.textContent?.trim();
  }));
  expect(keys.slice().sort()).toEqual(['close', 'back', 'area-help', ...actions].sort());

  for (const [index, key] of keys.entries()) {
    if (index > 0) await enterDetail();
    await test.step(`Click ${key} on the ${WORD[kind]} detail`, async () => {
      // The guide keeps what it learned (a failed check leaves its note and offers "Copy a note for the server admin"), so the controls are found by name, not by place.
      const button = locate(key).first();
      await button.click();
      if (key === 'close') {
        await expect(pop).toBeHidden();
        await expect(page.getByRole('button', { name: 'Open status: ' + box.name, exact: true })).toBeFocused();
        await openStatus(page, box.name);
      } else if (key === 'back') {
        await expect(card).toBeFocused();
      } else {
        switch (key) {
          case 'area-help':
          case 'guide-help': {
            await expect(button).toHaveAttribute('aria-expanded', 'true');
            const panel = pop.locator('#' + await button.getAttribute('aria-controls'));
            const text = key === 'area-help'
              ? { sql: 'health numbers', redis: 'fast store', mongo: 'keep documents' }[kind]
              : 'command line tool';
            await expect(panel).toContainText(text);
            await expect(panel).toBeVisible();
            break;
          }
          case 'whole':
          case 'sub:sql-setup':
          case 'sub:db-change': {
            const form = await expectForm(pop, kind, key === 'sub:db-change' && state === 'down');
            await back(pop).click();
            await expect(form).toBeHidden();
            await expect(button).toBeFocused();
            await button.click();
            await expect(form).toBeVisible();
            await page.keyboard.press('Escape');
            await expect(form).toBeHidden();
            await expect(button).toBeFocused();
            break;
          }
          case 'sub:sql-grant':
            await expect(guide).toHaveAttribute('data-step', '1');
            await expect(guide.locator('#g-h')).toBeFocused();
            await expect(guide.locator('#g-code')).toHaveText(SCRIPT.sql);
            await back(pop).click();
            await expect(guide).toBeHidden();
            break;
          case 'doctor-sql':
            // The doctor opens on its own screen; Back returns to this detail with the opener focused.
            await expect(pop.locator('[data-doctor]').first()).toBeVisible();
            await back(pop).click();
            await expect(pop.locator('[data-doctor]')).toHaveCount(0);
            await expect(button).toBeFocused();
            break;
          case 'check':
            await expect(result).toContainText(kind === 'sql' ? SQL_DENIED_CHECK : /Failed\. Nothing answered at localhost:\d+/);
            break;
          case 'g-check':
            if (state === 'denied') {
              await expect(guide.locator('.g-still')).toContainText(CHECK_FAILURE);
            } else {
              const field = guide.locator(kind === 'redis' ? '#g-pw' : '#g-usr');
              await expect(field).toBeFocused();
              await expect(field).toHaveAttribute('aria-invalid', 'true');
              await expect(guide.getByText(kind === 'redis' ? 'Type the password.' : 'Type the user name and password.', { exact: true })).toBeVisible();
            }
            break;
          case 'g-copy':
            await expect(result).toContainText(/^\s*(Copied\.|Could not copy\.)/);
            break;
          case 'script-disclosure':
            await expect(guide.locator('#g-code')).toBeVisible();
            await expect(guide.locator('#g-code')).toHaveText(SCRIPT[kind]);
            break;
          case 'admin':
            await expect(result).toContainText(/^\s*(Copied\.|Could not copy\.)/);
            await expect(pop.locator('#note')).toContainText(`Blackbox on the server "${box.name}"`);
            await expect(pop.locator('#note')).toContainText('SQL Server');
            await expect(pop.locator('#note')).toContainText(state === 'denied' ? 'GRANT VIEW SERVER PERFORMANCE STATE' : 'turned itself off');
            await expect(pop.locator('[data-whole-form]')).toHaveCount(0);
            break;
          default:
            throw new Error(`Unclassified status control: ${key}`);
        }
        await expect(pop.locator('.d-title .chip')).toHaveText(badge);
        await back(pop).click();
        await expect(card).toBeFocused();
      }
      await expect(page).toHaveURL(url);
      await expect(page.locator(OTHER_SCREENS).filter({ visible: true })).toHaveCount(0);
    });
  }
  await statusClose(page).click();
  await expect(pop).toBeHidden();
}

for (const kind of ['redis', 'mongo', 'sql'] as const) {
  for (const [state, [wireState, badge, actions]] of Object.entries(CARDS[kind])) {
    const box = BOXES[0];
    const title = `BBMX-1d: ${box.label} (${box.name}), the ${WORD[kind]} card in state "${state}": every button of the card detail`;
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      await stubDoctorHealthy(page);
      await patchBlackbox(page, (j) => {
        if (j.thisPc) {
          j.thisPc = {
            ...j.thisPc, installed: true, sqlInstalled: kind !== 'sql' || state !== 'off', sqlRunning: true,
            sqlState: '', sqlSignInFacts: true, redisAclPossible: true,
            redisState: 'ok', redisHasCredential: true, mongoState: 'ok', mongoHasCredential: true,
            sqlGrantScript: SCRIPT.sql, redisAclScript: SCRIPT.redis, mongoAclScript: SCRIPT.mongo,
          };
          if (kind !== 'sql') {
            j.thisPc[kind + 'State'] = wireState;
            j.thisPc[kind + 'HasCredential'] = state !== 'none' && state !== 'not-installed';
          }
        }
        for (const item of j.items ?? []) {
          if (item.name !== box.name) continue;
          const sql = kind === 'sql'
            ? { enabled: state !== 'off', state: wireState, failures: 3 }
            : { enabled: true, state: 'on', lastOK: '2026-10-20T09:00:00Z' };
          item.facts = { ...item.facts, sql };
        }
      });
      if (kind === 'sql') {
        await page.route('**/api/blackbox/check-connection', async (route) => {
          expect(route.request().postDataJSON()).toEqual({ kind: 'sql', thisPc: true });
          await route.fulfill({ json: { ...answer('permission_missing', kind), plain: CHECK_FAILURE } });
        });
      } else {
        await page.route(`**/api/blackbox/this-pc/${kind}/check`, async (route) => {
          await route.fulfill({ json: { ...await thisPcOf(route), [kind + 'State']: wireState, [kind + 'Say']: CHECK_FAILURE } });
        });
      }
      await exerciseCard(page, box, kind, state, badge, actions);
    }));
  }
}

for (const box of BOXES.slice(1)) {
  for (const state of ['denied', 'auto-off']) {
    const title = `BBMX-1d: ${box.label} (${box.name}), the SQL Server card in state "${state}": read-only detail, admin note and How to set it up in recorder details`;
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      await patchBlackbox(page, (j) => {
        for (const item of j.items ?? []) {
          if (item.name === box.name) item.facts = { ...item.facts, sql: { enabled: true, state, failures: 3 } };
        }
      });
      const badge = state === 'denied' ? 'No access' : 'Turned itself off';
      await exerciseCard(page, box, 'sql', state, badge, ['admin']);

      const more = await recorderMore(page, box.name);
      const legacy = more.locator('[data-legacy-card="sql"]');
      const help = legacy.getByRole('button', { name: 'How to set it up', exact: true });
      await help.click();
      await expect(help).toBeHidden();
      await expect(legacy.locator('[data-help-toggle]')).toHaveAttribute('aria-expanded', 'true');
      await expect(legacy.locator('ol li').first()).toBeVisible();
      await legacy.getByRole('button', { name: 'Copy the fix', exact: true }).click();
      await expect(legacy.locator('[data-help-note]')).toContainText(/Copied|Could not copy/);
      await expect(statusDialog(page)).toBeHidden();
    }));
  }
}

for (const box of BOXES) {
  for (const kind of KINDS) {
    const title = `BBMX-1e: ${box.label} (${box.name}), the ${WORD[kind]} chip focuses its recorder's connection checks without opening a screen or running a check`;
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      await patchBlackbox(page, (j) => { if (j.thisPc) j.thisPc.sqlInstalled = true; });
      const checks: unknown[] = [];
      await page.route('**/api/blackbox/check-connection', async (route) => {
        checks.push(route.request().postDataJSON());
        await route.fulfill({ json: answer('ok', kind) });
      });
      const more = await recorderMore(page, box.name);
      const chip = more.locator(`[data-chip="${kind}"]`);
      const connections = more.locator('[data-connections]');
      const url = page.url();

      await expect(chip).toBeVisible();
      // The chip first shows "Not set up" and changes once the saved connection lists are read, so the state to compare with is the one that has stopped changing.
      let state: string | null = null;
      await expect.poll(async () => {
        const first = await chip.getAttribute('data-check-state');
        await page.waitForTimeout(400);
        const stable = first === await chip.getAttribute('data-check-state');
        if (stable) state = first;
        return stable;
      }).toBe(true);
      // covers: data-chip
      await chip.click();
      await expect(connections.getByRole('button', { name: 'Check all three', exact: true })).toBeFocused();
      await expect(chip).toHaveAttribute('data-check-state', state!);
      await expect(statusDialog(page)).toBeHidden();
      await expect(page.locator(OTHER_SCREENS).filter({ visible: true })).toHaveCount(box.thisPc ? 0 : 1);
      await expect(page).toHaveURL(url);
      expect(checks).toEqual([]);
    }));
  }
}
