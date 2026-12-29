import { test, expect } from '../support/fixtures';
import { SIZES, openStatus, stubWorld, openArea } from '../support/bbStatus';
import { SECRET_WORDS, stubRecord, openList } from '../support/bbPicker';

// BBCK-1, BBCK-2, BBCK-6: the What to record panel on the Recorder card. The record route is a stand-in, so no real recorder setting is written.
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    async function openRecorder(page: import('@playwright/test').Page) {
      const world = await stubWorld(page, 'redis', {});
      world.failed = false;
      const rec = await stubRecord(page);
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'recorder');
      const panel = pop.locator('[data-record-pick="recorder"]');
      await expect(panel).toBeVisible();
      await panel.locator(':scope > summary').click();
      const picker = panel.locator('[data-record-picker="recorder"]');
      await expect(picker).toBeVisible();
      await openList(picker);
      return { rec, panel, picker };
    }

    test(`BBCK-1 BBCK-6 Recorder: Recommended ticks its four, Light ticks none, and a save sends the starting point only (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openRecorder(page);
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Recommended');
      for (const id of ['processes', 'logsCatalogue', 'facts', 'paths']) await expect(picker.locator(`[data-tick="${id}"]`)).toBeChecked();
      await expect(picker.locator('[data-tick="copyLogsOnSnapshot"]')).not.toBeChecked();
      await picker.locator('input[type="radio"][value="light"]').check();
      for (const id of ['processes', 'logsCatalogue', 'facts', 'paths']) await expect(picker.locator(`[data-tick="${id}"]`)).not.toBeChecked();
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-now]')).toContainText('Now: Light');
      expect(rec.saves[0]).toMatchObject({ area: 'recorder', startingPoint: 'light', tick: [], untick: [] });
      expect(JSON.stringify(rec.saves)).not.toMatch(SECRET_WORDS);
    });

    test(`BBCK-2 Recorder: one tick makes Custom and Start over resets it (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openRecorder(page);
      await picker.locator('[data-tick="copyLogsOnSnapshot"]').check();
      await expect(picker.locator('input[type="radio"][value="custom"]')).toBeChecked();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '1');
      await picker.locator('[data-picker-reset]').click();
      await expect(picker.locator('[data-tick="copyLogsOnSnapshot"]')).not.toBeChecked();
      await expect(panel.locator('[data-record-bar]')).toHaveAttribute('data-dirty', '0');
      expect(rec.saves).toHaveLength(0);
    });

    test(`BBCK-2 Recorder: unticked counters never go in a save for the other groups (${size.name})`, async ({ page }) => {
      const { rec, panel, picker } = await openRecorder(page);
      await expect(picker.locator('[data-tick="counters"]')).not.toBeChecked();
      await expect(picker.getByLabel('Counters', { exact: true })).toHaveCount(0);
      await picker.locator('[data-tick="facts"]').uncheck();
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-message]')).toContainText('Saved.');
      expect(rec.saves[0]).toMatchObject({ area: 'recorder', startingPoint: 'recommended', untick: ['facts'] });
      expect(JSON.stringify(rec.saves[0])).not.toContain('counters');
    });

    test(`BL-1219 Recorder: an old recorder refuses the IIS log switch and offers the update (${size.name})`, async ({ page, allow }) => {
      allow(/status of 409.*this-pc[/]record/, 'the stubbed old-recorder refusal');
      const { panel, picker } = await openRecorder(page);
      const old = 'Update the Blackbox on this PC first. Older recorders cannot switch IIS request logs off.';
      await page.route('**/api/blackbox/this-pc/record', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        await route.fulfill({ status: 409, json: { reason: 'recorder-too-old', error: old, what: old, next: 'Update the Blackbox on this PC, then try again.' } });
      });
      let updates = 0;
      await page.route('**/api/blackbox/this-pc/update', async (route) => { updates++; await route.fulfill({ json: { ok: true } }); });
      await picker.locator('[data-tick="facts"]').uncheck();
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-message]')).toContainText(old);
      await panel.locator('[data-record-update]').click();
      await expect(panel.locator('[data-record-update]')).toHaveCount(0);
      expect(updates).toBe(1);
    });

    test(`BBCK-6 Recorder: when what is recorded cannot be read, the panel says so and Try again loads it (${size.name})`, async ({ page, allow }) => {
      allow(/status of 500.*this-pc[/]record/, 'the stubbed read failure the panel is meant to handle');
      const world = await stubWorld(page, 'redis', {});
      world.failed = false;
      await stubRecord(page);
      let recorderReadable = false;
      await page.route('**/api/blackbox/this-pc/record?area=recorder', async (route) => {
        if (recorderReadable || route.request().method() !== 'GET') return route.fallback();
        await route.fulfill({ status: 500, json: { error: 'The recorder settings could not be read.' } });
      });
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'recorder');
      const panel = pop.locator('[data-record-pick="recorder"]');
      await panel.getByText('What to record', { exact: true }).click();
      const error = panel.getByRole('alert');
      await expect(error).toContainText('What is recorded now could not be read. Try again.');
      recorderReadable = true;
      await error.getByRole('button', { name: 'Try again', exact: true }).click();
      await expect(error).toHaveCount(0);
      const startingPoint = panel.getByRole('group', { name: 'Starting point', exact: true });
      await expect(startingPoint.getByRole('radio', { name: /^Recommended/ })).toBeChecked();
    });
  });
}
