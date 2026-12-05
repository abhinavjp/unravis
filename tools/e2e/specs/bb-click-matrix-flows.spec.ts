// BBMX-1: see ../support/bb-click-matrix-lib.ts for the matrix contract and run options.
import { test, expect } from '../support/fixtures';
import type { Locator } from '@playwright/test';
import { goHome, openCase } from '../support/ui';
import { openStatus as openStatusAtWidth, SIZES, statusClose, openArea } from '../support/bbStatus';
import { OTHER_POINT, PICK_AREAS, stubRecord, type RecordWorld } from '../support/bbPicker';
import {
  type Kind, KINDS, WORD, LIVE, BOXES, PICK_BUTTONS, answer, patchBlackbox, openStatus, sticker, tagKeys, snapshot,
  classify, commonProblems, editorProblems, runCell, keep, matrixTest, matrixCell, savedSql, savedMongo,
} from '../support/bb-click-matrix-lib';

// covers: data-record-save, data-record-discard, data-record-anyway, data-record-keep, data-record-retry

// 1i: the Open status picker. Each button starts from the same draft and the same recorder answer.
type PickButton = typeof PICK_BUTTONS[keyof typeof PICK_BUTTONS];
const pickDestinations: Record<PickButton, (panel: Locator, world: RecordWorld) => Promise<void>> = {
  all: async (p) => { await expect(p.locator('[data-counter-count]')).toHaveText('13 of 13'); },
  none: async (p) => { await expect(p.locator('[data-counter-count]')).toHaveText('0 of 13'); },
  reset: async (p) => { await expect(p.locator('[data-picker-reset]')).toHaveCount(0); },
  undo: async (p) => { await expect(p.locator('input[value="custom"]')).toBeChecked(); },
  save: async (p, w) => {
    await expect(p.locator('[data-record-message]')).toContainText('Saved.');
    expect(w.saves).toHaveLength(1);
  },
  discard: async (p, w) => {
    await expect(p.locator('[data-record-message]')).toHaveText('Changes dropped.');
    expect(w.saves).toHaveLength(0);
  },
  anyway: async (p, w) => {
    await expect(p.locator('[data-record-message]')).toContainText('It was saved without a test.');
    expect(w.saves).toHaveLength(2);
    expect(w.saves[1]).toMatchObject({ saveAnyway: true });
  },
  keep: async (p, w) => {
    await expect(p.locator('[data-record-save]')).toBeVisible();
    await expect(p.locator('[data-record-cue]')).toHaveText('Not saved yet');
    expect(w.saves).toHaveLength(1);
  },
  retry: async (p) => { await expect(p.locator('[data-record-picker]')).toBeVisible(); }
};

for (const size of SIZES) {
  test.describe(`What to record at ${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });
    for (const area of PICK_AREAS) {
      for (const state of ['custom', 'preset', 'save refused', 'load refused'] as const) {
        const title = `BBMX-1i: What to record, ${area}, ${state} (${size.name})`;
        if (!keep(title) || LIVE) continue;
        test(title, async ({ page, allow }) => {
          const kind = area === 'recorder' ? 'sql' : area;
          await patchBlackbox(page, (j) => {
            if (j.thisPc) Object.assign(j.thisPc, { installed: true, sqlInstalled: true, sqlRunning: true, redisState: 'ok', redisHasCredential: true, mongoState: 'ok', mongoHasCredential: true });
            for (const item of j.items ?? []) if (item.name === BOXES[0].name) item.facts = { ...item.facts, sql: { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } };
          });
          if (state === 'save refused' || state === 'load refused') {
            allow(/status of (409|503).*\/api\/blackbox\/this-pc\/record/, 'the recorder refuses once to expose the recovery controls');
          }

          async function setup() {
            await page.unroute(/\/api\/blackbox\/this-pc\/record(\?.*)?$/);
            const world = await stubRecord(page);
            world.unreadable = state === 'load refused';
            world.refuse = state === 'save refused' ? 'check-unreachable' : '';
            const pop = await openStatusAtWidth(page, BOXES[0].name);
            await openArea(pop, area);
            const panel = pop.locator(`details[data-record-pick="${area}"]`);
            await panel.locator(':scope > summary').click();
            if (world.unreadable) {
              await expect(panel.locator('[data-record-retry]')).toBeVisible();
            } else {
              const picker = panel.locator('[data-record-picker]');
              await expect(picker).toBeVisible();
              if (area === 'sql') await picker.locator('[data-figures="counters"] summary').click();
              const tick = picker.locator(area === 'sql' ? '[data-tick="deadlocksPerSec"]' : '[data-tick]:enabled').first();
              await tick.setChecked(!(await tick.isChecked()));
              await expect(picker.locator('input[value="custom"]')).toBeChecked();
              if (state === 'preset') {
                await picker.locator(`input[value="${OTHER_POINT[area]}"]`).check();
                await expect(picker.locator('[data-picker-undo]')).toBeVisible();
              }
              if (state === 'save refused') {
                await panel.locator('[data-record-save]').click();
                await expect(panel.locator('[data-record-anyway]')).toBeVisible();
              }
            }
            return { panel, pop, world };
          }

          let { panel, pop, world } = await setup();
          const keys = await tagKeys(panel, true);
          expect(keys).toContain('record-fold');
          let reset = false;
          for (const [idx, key] of keys.entries()) {
            await test.step(key, async () => {
              if (reset) {
                await statusClose(page).click();
                ({ panel, pop, world } = await setup());
                expect(await tagKeys(panel, true)).toEqual(keys);
                reset = false;
              }
              const target = panel.locator(`[data-bbmx="${idx}"]`);
              const url = page.url();
              const base = await snapshot(page, kind);
              const dialogs = page.locator('dialog[open]');
              const count = await dialogs.count();
              if (key === 'retry') world.unreadable = false;
              if (key === 'record-fold' || key === 'figures') {
                const disclosure = target.locator('..');
                const wasOpen = await disclosure.evaluate((el: HTMLDetailsElement) => el.open);
                await target.click();
                await expect(disclosure).toHaveJSProperty('open', !wasOpen);
                await target.click();
                await expect(disclosure).toHaveJSProperty('open', wasOpen);
              } else {
                const judge = pickDestinations[key as PickButton];
                expect(Object.hasOwn(pickDestinations, key), `unclassified button "${key}"`).toBe(true);
                await target.click();
                await judge(panel, world);
                reset = true;
              }
              const after = await snapshot(page, kind);
              expect(after.drawers).toBe(base.drawers);
              expect(after.editor).toBe(base.editor);
              expect(after.others).toEqual(base.others);
              expect(after.servers).toBe(false);
              expect(page.url() === url, 'the picker must stay on the same page').toBe(true);
              await expect(dialogs).toHaveCount(count);
              await expect(pop).toBeVisible();
              await expect(pop.locator('#dt')).toBeVisible();
            });
          }
        });
      }
    }
  });
}

// =====================================================================================================================================================
// 1f: the Place wizard (SQL Server figures step, Redis step): the SetupCheck box of the step
// =====================================================================================================================================================
const WIZ_REASONS = ['ok', 'cannot_reach', 'login_refused', 'wrong_database', 'permission_missing', 'timeout'];
for (const kind of ['sql', 'redis'] as Kind[]) {
  for (const reason of WIZ_REASONS) {
    const title = 'BBMX-1f: Place wizard, another server, ' + WORD[kind] + ' step, ' + reason + ': every button of the check box';
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      const asked: any[] = [];
      await page.route('**/api/blackbox/check-connection', async (route) => { const b = route.request().postDataJSON(); asked.push(b); await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(answer(reason, kind)) }); });
      await page.route('**/api/sql-connections', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(savedSql) }));
      await page.route('**/api/connections/recent', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(savedMongo) }));
      const pop = page.locator('dialog.pop[open]');
      const title = pop.locator('h2').first();
      await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
      await page.getByRole('dialog', { name: 'Blackbox' }).getByRole('button', { name: 'Place a Blackbox' }).click();
      await pop.getByLabel('Name', { exact: true }).fill('bbmx-wizard');
      await pop.getByRole('button', { name: 'Next', exact: true }).click();
      await page.getByText('On another server', { exact: true }).click();
      const want = kind === 'sql' ? 'SQL Server figures' : /Redis/;
      for (let i = 0; i < 9 && !(await title.innerText()).match(want as any); i++) await pop.getByRole('button', { name: 'Next', exact: true }).click();
      await expect(title).toHaveText(want as any);
      const box = pop.locator('[data-check-scope="wizard"]').first();
      await expect(box).toBeVisible();
      // Fill whatever the box asks for so the Check can go.
      if ((await box.locator('select').count()) > 0) await box.locator('select').first().selectOption(kind === 'sql' ? 'sql-saved-1' : 'mongo-saved-1');
      for (const f of await box.locator('input[type=text], input:not([type])').all()) if (!(await f.inputValue())) await f.fill(/port/i.test((await f.getAttribute('aria-label')) || '') ? '1433' : 'db-b.example.com').catch(() => undefined);
      const check = box.locator('[data-check-btn]').first();
      await check.click();
      await expect(box.locator('[data-check-state]').first()).not.toHaveText(/Not checked yet|Checking/, { timeout: 8000 });
      const keys = await tagKeys(box);
      for (let n = 0; n < keys.length; n++) {
        const key = keys[n];
        const cls = classify(key);
        if (!cls) { expect.soft('unclassified button "' + key + '"', 'wizard ' + kind + '/' + reason).toBe(''); continue; }
        // An earlier press may have re-drawn the box and dropped the tags: tag again and make sure the same button is still at this place.
        const nowKeys = await tagKeys(box);
        if (nowKeys[n] !== key) { expect.soft(nowKeys[n], 'wizard ' + kind + '/' + reason + ': after the last press the buttons changed; button ' + n + ' was "' + key + '"').toBe(key); break; }
        const s0 = await snapshot(page, kind);
        const before = asked.length;
        const btn = box.locator('[data-bbmx="' + n + '"]');
        const locked = await btn.isDisabled();
        if (!locked) await btn.click({ timeout: 5000 }).catch(() => undefined);
        await page.waitForTimeout(300);
        const s = await snapshot(page, kind);
        const wizardUp = await pop.locator('h2').first().isVisible().catch(() => false);
        const problems = commonProblems({ ...s, popUp: true }, { editors0: s0.editor ? [kind, ...s0.others] : s0.others, page, label: '', kind, hash0: s0.hash, drawers0: s0.drawers, popWasUp: false, asked, startUrl: '' });
        if (!wizardUp) problems.push('the wizard was left or covered by the press');
        if (s.editor) problems.push(...editorProblems(s, { editors0: s0.editor ? [kind, ...s0.others] : s0.others, page, label: '', kind, hash0: s0.hash, drawers0: s0.drawers, popWasUp: false, asked, startUrl: '' }));
        if (cls === 'check' && !locked && asked.length <= before) problems.push('no check request was sent');
        if (cls === 'focus-pw' && !(await page.evaluate(() => document.activeElement instanceof HTMLInputElement && document.activeElement.type === 'password'))) problems.push('the password box did not take the focus');
        expect.soft(problems, 'wizard ' + kind + '/' + reason + ' -> button "' + key + '"').toEqual([]);
        if (!wizardUp || s.drawers > s0.drawers) break; // the page is no longer where the next press expects it
      }
    }));
  }
}

// =====================================================================================================================================================
// 1g: the case screen has no Check box. If one is added, this fails until the matrix covers it.
// =====================================================================================================================================================
const caseTitle = 'BBMX-1g: the case screen (Add data > Blackbox) has no Check box, so there is nothing there to click';
if (keep(caseTitle)) {
  matrixTest(caseTitle, matrixCell(async ({ page }) => {
    await goHome(page);
    await openCase(page, 'Checkout slowdown, 17 October');
    await page.getByRole('tab', { name: 'Add data', exact: true }).click();
    const panel = page.getByRole('tabpanel');
    await panel.getByRole('button', { name: /^Blackbox/ }).click();
    await expect(panel.getByRole('heading', { name: 'Blackbox' })).toBeVisible();
    await expect(panel.locator('[data-check], [data-connections], [data-check-all], [data-set-it]')).toHaveCount(0);
  }));
}

// =====================================================================================================================================================
// 1h: LIVE mode. No stubs: every row of every Blackbox, in whatever state the exe really gives, every button pressed, same judgement.
// =====================================================================================================================================================
for (const box of BOXES) {
  for (const kind of KINDS) {
    const title = 'BBMX-1h: LIVE ' + box.label + ' (' + box.name + '), ' + WORD[kind] + ': Check connection, then every button of the row in the state it gets';
    if (!keep(title)) continue;
    (LIVE ? test : test.skip)(title, async ({ page }) => {
      test.setTimeout(240_000);
      const asked: any[] = [];
      page.on('request', (r) => { if (r.url().endsWith('/api/blackbox/check-connection') && r.method() === 'POST') asked.push(r.postDataJSON()); });
      await runCell(page, 'live/' + box.name + '/' + kind, kind, asked, async () => {
        const pop = await openStatus(page, box.name);
        const row = pop.locator('[data-check="' + kind + '"]');
        const btn = row.getByRole('button', { name: /^Check (connection|again): / }).first();
        if (await btn.count()) {
          await btn.click();
          await expect(sticker(row)).not.toHaveText(/Not checked yet|Checking/, { timeout: 60_000 });
        }
        return { scope: row, row };
      });
    });
  }
}
