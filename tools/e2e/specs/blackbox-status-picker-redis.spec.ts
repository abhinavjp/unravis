import { test, expect } from '../support/fixtures';
import { SIZES, openStatus, stubWorld, openArea } from '../support/bbStatus';
import { SECRET_WORDS, countBeyond, stubRecord, openList } from '../support/bbPicker';

// BBCK-1, BBCK-6: the What to record panel on the Redis card. The slow-command argument is a tick linked to Slow commands (it is never a
// greyed-out box), and the screen says aloud what it also ticked or unticked. A stand-in record route answers; no real recorder is changed.
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    async function openRedis(page: import('@playwright/test').Page) {
      const world = await stubWorld(page, 'redis', {});
      world.failed = false;
      const rec = await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      const panel = (await openArea(pop, 'redis')).locator('[data-record-pick="redis"]');
      await expect(panel).toBeVisible();
      await panel.locator(':scope > summary').click();
      const picker = panel.locator('[data-record-picker="redis"]');
      await expect(picker).toBeVisible();
      await openList(picker);
      return { rec, panel, picker };
    }

    test(`BBCK-1 BBCK-6 Redis: Standard and Everything tick their sets, and a save sends the starting point only (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openRedis(page);
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Standard');
      await expect(picker.locator('[data-tick="slowlog"]')).toBeChecked();
      await expect(picker.locator('[data-tick="latency"]')).not.toBeChecked();
      await picker.locator('input[type="radio"][value="everything"]').check();
      await expect(picker.locator('[data-tick="latency"]')).toBeChecked();
      await expect(picker.locator('[data-tick="clients"]')).toBeChecked();
      await expect(picker.locator('[data-picker-tie]').first()).toHaveText('The ticks below now match Everything.');
      expect(countBeyond('redis', 'everything', 'standard')).toBe(2);
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Everything');
      expect(rec.saves[0]).toMatchObject({ area: 'redis', startingPoint: 'everything', tick: [], untick: [] });
      expect(JSON.stringify(rec.saves)).not.toMatch(SECRET_WORDS);
    });

    test(`BBCK-2 Redis: a change makes Custom and Start over takes the starting point back (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openRedis(page);
      await picker.locator('[data-tick="clients"]').check();
      await expect(picker.locator('[data-picker-line]')).toContainText('Custom, based on Standard: 1 change');
      await expect(picker.locator('input[type="radio"][value="custom"]')).toBeChecked();
      await picker.locator('[data-picker-reset]').click();
      await expect(picker.locator('[data-tick="clients"]')).not.toBeChecked();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      expect(rec.saves).toHaveLength(0);
    });

    test(`BBCK-6 Redis: the slow-command argument is linked to Slow commands, both ways, and the change is announced (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openRedis(page);
      const args = picker.locator('[data-tick="slowArgs"]');
      const slow = picker.locator('[data-tick="slowlog"]');
      const say = picker.locator('[data-picker-announce]');
      await expect(say).toHaveAttribute('aria-live', 'polite');
      // Never a disabled box: with Slow commands off the argument can still be ticked.
      await slow.uncheck();
      await expect(args).toBeEnabled();
      await args.check();
      await expect(slow).toBeChecked();
      await expect(say).toHaveText('Also ticked Slow commands, which it needs.');
      await expect(picker.locator('[data-row="slowArgs"] [data-picker-tie]')).toHaveText('Also ticked Slow commands, which it needs.');
      await slow.uncheck();
      await expect(args).not.toBeChecked();
      await expect(say).toHaveText('Also unticked Also keep the first argument of slow commands, which needs it.');
      // Tick the argument again and save: both go on top of the starting point.
      await args.check();
      await expect(say).toHaveText('Also ticked Slow commands, which it needs.');
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '1');
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-message]')).toContainText('Saved.');
      expect(rec.saves[0]).toMatchObject({ area: 'redis', startingPoint: 'standard', tick: ['slowArgs'], untick: [] });
      expect(rec.saved.redis).toEqual(expect.arrayContaining(['slowlog', 'slowArgs']));
    });

    test(`BBCK-6 Redis: a recorder that cannot test the choice offers Save anyway or Keep editing (${size.name})`, async ({ page, allow }) => {
      allow(/status of 409.*this-pc[/]record/, 'the stubbed refusal the panel is meant to handle');
      const { rec, panel, picker } = await openRedis(page);
      rec.refuse = 'check-unreachable';
      await picker.locator('[data-tick="clients"]').check();
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-message]')).toContainText('could not reach this server');
      await expect(panel.locator('[data-record-keep]')).toBeVisible();
      await panel.locator('[data-record-keep]').click();
      await expect(picker.locator('[data-tick="clients"]')).toBeChecked();
      await panel.locator('[data-record-save]').click();
      rec.refuse = '';
      await panel.locator('[data-record-anyway]').click();
      await expect(panel.locator('[data-record-message]')).toContainText('Saved.');
      expect(rec.saves.at(-1)).toMatchObject({ saveAnyway: true, tick: ['clients'] });
    });
  });
}
