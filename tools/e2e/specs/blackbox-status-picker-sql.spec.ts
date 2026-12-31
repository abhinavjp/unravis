import { test, expect } from '../support/fixtures';
import { SIZES, TYPED, openStatus, stubWorld, wholeDialog, openArea } from '../support/bbStatus';
import { SECRET_WORDS, countBeyond, extraIds, stubRecord, openList, openTick } from '../support/bbPicker';

// BBCK-1, BBCK-2: the What to record panel of SQL Server on the Open status screen. The checks list comes from the real items route of the
// demo app; what is recorded now and a save go through a stand-in record route, so no real recorder setting is written. Nothing typed is a password.
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    async function openSql(page: import('@playwright/test').Page) {
      const world = await stubWorld(page, 'sql', {});
      world.failed = false;
      const rec = await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'sql');
      const panel = pop.locator('[data-record-pick="sql"]');
      await expect(panel).toBeVisible();
      await panel.locator(':scope > summary').click();
      const picker = panel.locator('[data-record-picker="sql"]');
      await expect(picker).toBeVisible();
      await openList(picker);
      return { rec, pop, panel, picker };
    }

    test(`BBCK-1 SQL: each starting point ticks its set and the Save bar sends only the starting point (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openSql(page);
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Standard');
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      const extra = countBeyond('sql', 'everything', 'standard');
      await picker.locator('input[type="radio"][value="everything"]').check();
      await expect(picker.locator('[data-picker-tie]').first()).toHaveText(`Everything: ${extra} extra checks now ticked below.`);
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '1');
      await expect(panel.locator('[data-record-cue]')).toHaveText('Not saved yet');
      // Standard is the way back, and the bar clears when the ticks equal what is saved.
      await picker.locator('input[type="radio"][value="standard"]').check();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      await picker.locator('input[type="radio"][value="deep"]').check();
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-message]')).toContainText('Saved. Now: Deep');
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Deep');
      expect(rec.saves).toHaveLength(1);
      expect(rec.saves[0]).toMatchObject({ area: 'sql', startingPoint: 'deep', tick: [], untick: [] });
      expect(JSON.stringify(rec.saves)).not.toMatch(SECRET_WORDS);
    });

    test(`BBCK-2 SQL: one tick makes Custom with the change counted, Start over resets it, and Discard drops it (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openSql(page);
      const [one] = extraIds('sql', 'standard');
      await openTick(picker, one);
      await picker.locator(`[data-tick="${one}"]`).check();
      await expect(picker.locator('[data-picker-line]')).toContainText('Custom, based on Standard: 1 change');
      await expect(picker.locator('input[type="radio"][value="custom"]')).toBeChecked();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '1');
      await picker.locator('input[type="radio"][value="everything"]').check();
      await picker.locator('[data-act="p-undo"]').click();
      await expect(picker.locator('input[type="radio"][value="custom"]')).toBeChecked();
      await picker.locator('[data-act="p-reset"]').click();
      await expect(picker.locator('[data-picker-line]')).not.toContainText('Custom, based on');
      await expect(picker.locator(`[data-tick="${one}"]`)).not.toBeChecked();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      await openTick(picker, one);
      await picker.locator(`[data-tick="${one}"]`).check();
      await panel.locator('[data-record-discard]').click();
      await expect(picker.locator(`[data-tick="${one}"]`)).not.toBeChecked();
      await expect(panel.locator('[data-record-message]')).toHaveText('Changes dropped.');
      expect(rec.saves).toHaveLength(0);
      // A saved custom tick is sent as a tick on top of the starting point.
      await openTick(picker, one);
      await picker.locator(`[data-tick="${one}"]`).check();
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-now]')).toContainText('Custom, 13 of 13 counters, 1 extra check');
      expect(rec.saves[0]).toMatchObject({ startingPoint: 'standard', tick: [one], untick: [] });
    });

    test(`BBCK-2 SQL: the 13 counters are one parent tick that goes mixed, with Tick all and Untick all (${size.name})`, async ({ page }) => {
      const { panel, picker } = await openSql(page);
      const master = picker.locator('[data-master="counters"]');
      const count = picker.locator('[data-counter-count]');
      await expect(count).toHaveText('13 of 13');
      await expect(master).toBeChecked();
      await picker.locator('[data-figures="counters"] > summary').click();
      await picker.locator('[data-tick="deadlocksPerSec"]').uncheck();
      await expect(count).toHaveText('12 of 13');
      await expect(master).toHaveJSProperty('indeterminate', true);
      await expect(picker.locator('[data-picker-line]')).toContainText('Custom, based on Standard: 1 change');
      await picker.locator('[data-act="p-none"]').click();
      await expect(count).toHaveText('0 of 13');
      await expect(master).not.toBeChecked();
      await expect(master).toHaveJSProperty('indeterminate', false);
      await picker.locator('[data-act="p-all"]').click();
      await expect(count).toHaveText('13 of 13');
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      // The seven always-on checks are shown ticked and cannot be changed.
      await expect(picker.locator('[data-row="always"] [role="img"]')).toHaveAccessibleName(/cannot be changed/);
      await expect(picker.locator('[data-row="always"] input')).toHaveCount(0);
    });

    test(`BL-132 SQL: every figure has Details with meaning, importance, warning signs and saved data (${size.name})`, async ({ page }) => {
      const { picker } = await openSql(page);
      await picker.locator('[data-figures="counters"] > summary').click();
      const one = picker.locator('[data-figure-details="deadlocksPerSec:0"]');
      await one.locator('summary').click();
      for (const word of ['What it is', 'Why it matters', 'What to look out for', 'What is saved']) await expect(one).toContainText(word);
    });

    test(`BBCK-2 SQL: query text requires consent on this screen and a linked tick is announced both ways (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openSql(page);
      const queryText = picker.locator('[data-tick="qtext"]');
      const heaviest = picker.locator('[data-tick="qhash"]');
      const consent = picker.locator('[data-text-consent]');
      const announcement = picker.locator('[data-picker-announce]');
      const save = panel.locator('[data-record-save]');
      const message = panel.locator('[data-record-message]');

      await expect(queryText).toBeEnabled();
      await expect(queryText).not.toBeChecked();
      await expect(heaviest).not.toBeChecked();
      await openTick(picker, 'qtext');
      await queryText.check();
      await expect(heaviest).toBeChecked();
      await expect(announcement).toHaveAttribute('aria-live', 'polite');
      await expect(announcement).toHaveText('Also ticked Heaviest queries, which it needs.');
      await expect(consent).toContainText('Query text can show what people searched for or typed.');
      await expect(consent).toContainText('Table and column names still show.');
      await save.click();
      await expect(message).toHaveText('Press Keep query text under Text of the heaviest queries, or untick it, before you save.');
      expect(rec.saves).toEqual([]);

      await heaviest.uncheck();
      await expect(queryText).not.toBeChecked();
      await expect(announcement).toHaveText('Also unticked Text of the heaviest queries, which needs it.');
      await expect(consent).toHaveCount(0);
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');

      await heaviest.check();
      await expect(queryText).not.toBeChecked();
      await save.click();
      await expect(message).toContainText('Saved.');
      expect(rec.saves).toEqual([{ area: 'sql', startingPoint: 'standard', tick: ['qhash'], untick: [] }]);

      await openTick(picker, 'qtext');
      await queryText.check();
      await picker.getByLabel('Longest text kept per query').selectOption('2000');
      await consent.getByRole('button', { name: 'Keep query text', exact: true }).click();
      await save.click();
      await expect(message).toContainText('Query text is now recorded.');
      expect(rec.saves).toHaveLength(2);
      expect(rec.saves[1]).toEqual({ area: 'sql', startingPoint: 'standard', tick: ['qhash', 'qtext'], untick: [], confirmQueryText: true, textSize: 2000 });
    });

    test(`BBCK-1 SQL: Done on the pop-up after a save keeps unsaved ticks until the owner chooses, then lands on the list (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const rec = await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      const c = await openArea(pop, 'sql');
      await c.getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      // BL-1089, approved by nachi 13 Dec 2026 18:39 UTC (SQL-OTHER A): on This PC SQL starts on the recorder Windows account;
      // My own SQL login is the opt-in, and the User name and Password fields appear only after choosing it.
      await dlg.getByLabel('Authentication').selectOption('sql');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      const seam = dlg.locator('[data-record-pick="sql"]');
      await expect(seam).toBeVisible();
      await expect(seam.locator('[data-record-picker="sql"]')).toBeVisible();
      await openList(seam);
      const [one] = extraIds('sql', 'standard');
      await openTick(seam, one);
      await seam.locator(`[data-tick="${one}"]`).check();
      await dlg.locator('[data-key="done"]').click();
      await expect(dlg.locator('[id="ask-q"]')).toHaveText('Save your changes?');
      await dlg.locator('[data-act="ask-keep"]').click();
      await expect(dlg.locator('[id="ask-q"]')).toHaveCount(0);
      await expect(seam.locator(`[data-tick="${one}"]`)).toBeChecked();
      await dlg.locator('[data-key="done"]').click();
      await dlg.locator('[data-act="ask-save"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop).toBeVisible();
      expect(rec.saves).toHaveLength(1);
      expect(rec.saves[0]).toMatchObject({ area: 'sql', tick: [one] });
      expect(world.sent).toContain('sqlSetup');
    });

    test(`BBCK-1 SQL: Done then Leave without saving closes the pop-up and writes nothing (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', { ok: true, reasonCode: 'ok', plain: 'It works.' });
      const rec = await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      await (await openArea(pop, 'sql')).getByRole('button', { name: /^Change the whole connection/ }).click();
      const dlg = wholeDialog(page, 'sql');
      await dlg.getByLabel('Server name').fill('db1');
      // BL-1089, approved by nachi 13 Dec 2026 18:39 UTC (SQL-OTHER A): on This PC SQL starts on the recorder Windows account;
      // My own SQL login is the opt-in, and the User name and Password fields appear only after choosing it.
      await dlg.getByLabel('Authentication').selectOption('sql');
      await dlg.getByLabel('User name').fill('reader');
      await dlg.getByLabel('Password', { exact: true }).fill(TYPED);
      await dlg.locator('[data-key="save"]').click();
      const seam = dlg.locator('[data-record-pick="sql"]');
      await expect(seam).toBeVisible();
      await openList(seam);
      const [first] = extraIds('sql', 'standard');
      await openTick(seam, first);
      await seam.locator(`[data-tick="${first}"]`).check();
      await dlg.locator('[data-key="done"]').click();
      await dlg.locator('[data-act="ask-discard"]').click();
      await expect(dlg).toHaveCount(0);
      await expect(pop).toBeVisible();
      expect(rec.saves).toHaveLength(0);
    });

    test(`BBCK-1 SQL: choosing Custom opens "Pick items one by one" and a close by the person stays closed (BL-1163) (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', {});
      world.failed = false;
      await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'sql');
      const panel = pop.locator('[data-record-pick="sql"]');
      await expect(panel).toBeVisible();
      await panel.locator(':scope > summary').click();
      const picker = panel.locator('[data-record-picker="sql"]');
      await expect(picker).toBeVisible();

      const fold = picker.locator('details#cap-list[data-cl="sql"]');
      await expect(fold).toBeVisible();
      await expect(picker.locator('input[type="radio"][value="standard"]')).toBeChecked();
      await expect(fold).toHaveJSProperty('open', false);
      await expect(fold).not.toHaveAttribute('open', '');

      const custom = picker.locator('input[type="radio"][value="custom"]');
      await custom.check();
      await expect(fold).toHaveJSProperty('open', true);
      await expect(fold.locator('details.cap-grp').first()).toBeVisible();

      const figures = picker.locator('[data-figures="counters"]');
      await figures.locator(':scope > summary').click();
      const tick = figures.locator('[data-tick="deadlocksPerSec"]');
      await tick.setChecked(!(await tick.isChecked()));

      const summary = fold.locator(':scope > summary');
      await expect(summary).toHaveText('Pick items one by one');
      await summary.click();
      await expect(fold).toHaveJSProperty('open', false);
      await expect(fold).not.toHaveAttribute('open', '');

      const deadline = Date.now() + 1000;
      await expect.poll(async () => {
        const isOpen = await fold.evaluate((el: HTMLDetailsElement) => el.open);
        if (isOpen) return 'reopened';
        return Date.now() >= deadline ? 'stayed-closed' : 'waiting';
      }, { intervals: [200], timeout: 2500 }).toBe('stayed-closed');
      await expect(custom).toBeChecked();

      // The close is the person's choice: Custom coming back through Undo, or a save drawing the picker again, does not open the list.
      await picker.locator('input[type="radio"][value="standard"]').check();
      await picker.locator('[data-picker-undo]').click();
      await expect(custom).toBeChecked();
      await expect(fold).toHaveJSProperty('open', false);
      const before = await fold.elementHandle();
      await panel.locator('[data-record-save]').click();
      await expect.poll(() => before!.evaluate((el) => el.isConnected)).toBe(false);
      await expect(custom).toBeChecked();
      await expect(fold).toHaveJSProperty('open', false);
      await expect(fold).toHaveJSProperty('open', false);

      await picker.locator('input[type="radio"][value="standard"]').check();
      await custom.check();
      await expect(fold).toHaveJSProperty('open', true);
      await expect(fold.locator('details.cap-grp').first()).toBeVisible();
    });
  });
}
