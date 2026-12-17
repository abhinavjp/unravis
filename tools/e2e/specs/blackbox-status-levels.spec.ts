import { test, expect } from '../support/fixtures';
import { SIZES, openStatus, stubWorld, openArea } from '../support/bbStatus';
import { SECRET_WORDS, stubRecord, openList } from '../support/bbPicker';

// BL-1018: the "How many programs to record" level picker under Process list on the Recorder card. The record route is a stand-in,
// so no real recorder setting is written. Desktop is the layout that is drawn and approved; the phone width is checked for fit only.
for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    async function openRecorder(page: import('@playwright/test').Page, caps?: string[]) {
      const world = await stubWorld(page, 'redis', {});
      world.failed = false;
      const rec = await stubRecord(page);
      if (caps) {
        await page.route(/\/api\/blackbox\/this-pc$/, async (route) => {
          const response = await route.fetch();
          const data = await response.json();
          data.recorderCapabilities = caps;
          await route.fulfill({ response, json: data });
        });
      }
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'recorder');
      const panel = pop.locator('[data-record-pick="recorder"]');
      await expect(panel).toBeVisible();
      await panel.locator(':scope > summary').click();
      await openList(panel);
      const levels = panel.locator('[data-levels]');
      await expect(levels).toBeVisible();
      return { rec, panel, levels };
    }

    test(`BL-1018 levels: six radios, Top 10 is chosen and saved, nothing to save yet (${size.name})`, async ({ page }) => {
      const { panel, levels } = await openRecorder(page);
      await expect(levels.locator('input[type="radio"]')).toHaveCount(6);
      await expect(levels.locator('[data-level="top10"]')).toBeChecked();
      await expect(levels.locator('[data-levels-saved]')).toHaveText('Saved now: Top 10.');
      await expect(levels).toContainText('Top 10 (default)');
      await expect(levels).toContainText('Every program (safety limit 600)');
      await expect(panel.locator('[data-record-save]')).toHaveCount(0);
    });

    test(`BL-1018 levels: picking Top 50 says what Save will do, and Save sends the level (${size.name})`, async ({ page }) => {
      const { rec, panel, levels } = await openRecorder(page);
      await levels.locator('[data-level="top50"]').check();
      await expect(levels.locator('[data-levels-pending]')).toHaveText('Not saved yet. Press Save to record the Top 50, about 61 MB a day.');
      await expect(panel.locator('[data-record-changed]')).toContainText('Top 10 (14 MB a day) to Top 50 (61 MB a day)');
      await panel.locator('[data-record-save]').click();
      await expect(levels.locator('[data-levels-saved]')).toHaveText('Saved now: Top 50.');
      await expect(panel.locator('[data-record-message]')).toContainText('Now recording the Top 50, about 61 MB a day.');
      expect(rec.saves[0]).toMatchObject({ area: 'recorder', processScope: 'top50' });
      expect(JSON.stringify(rec.saves)).not.toMatch(SECRET_WORDS);
    });

    test(`BL-1018 levels: Every program names its cost and asks for the confirming Save, then says how to go back (${size.name})`, async ({ page }) => {
      const { rec, panel, levels } = await openRecorder(page);
      await levels.locator('[data-level="all"]').check();
      await expect(levels.locator('[data-levels-reason]')).toHaveText('Every running program, up to 600. Keeps about 4 days, not 7.');
      await expect(levels.locator('[data-levels-pending]')).toContainText('about 490 MB a day. Press Save to confirm.');
      await panel.locator('[data-record-save]').click();
      await expect(panel.locator('[data-record-message]')).toContainText('To go back, pick Top 10 and press Save.');
      expect(rec.saves[0]).toMatchObject({ processScope: 'all' });
    });

    test(`BL-1018 levels: unticking Process list greys the levels, sends the pick back to Top 10 and says so (${size.name})`, async ({ page }) => {
      const { panel, levels } = await openRecorder(page);
      await levels.locator('[data-level="top20"]').check();
      await panel.locator('[data-tick="processes"]').uncheck();
      await expect(levels.locator('[data-levels-reason]')).toHaveText('Nothing is recorded while Process list is off. Turn it on to choose.');
      await expect(levels.locator('[data-level="top20"]')).toBeDisabled();
      await panel.locator('[data-tick="processes"]').check();
      await expect(levels.locator('[data-level="top10"]')).toBeChecked();
      await expect(levels.locator('[data-level="top20"]')).toBeEnabled();
    });

    test(`BL-1018 levels: Discard puts the saved level back (${size.name})`, async ({ page }) => {
      const { panel, levels } = await openRecorder(page);
      await levels.locator('[data-level="top100"]').check();
      await panel.locator('[data-record-discard]').click();
      await expect(levels.locator('[data-level="top10"]')).toBeChecked();
      await expect(levels.locator('[data-levels-pending]')).toHaveText('');
    });

    test(`BL-1018 levels: an older recorder cannot take a level, and Update the recorder is offered (${size.name})`, async ({ page }) => {
      const { levels } = await openRecorder(page, ['sql.textPurge']);
      await expect(levels.locator('[data-levels-reason]')).toHaveText('This recorder is too old for this. Update the recorder first.');
      await expect(levels.locator('[data-level="top50"]')).toBeDisabled();
      await expect(levels.locator('[data-levels-update]')).toBeVisible();
    });

    test(`BL-1018 levels: the cost and history fold lists every level (${size.name})`, async ({ page }) => {
      const { levels } = await openRecorder(page);
      const fold = levels.locator('[data-levels-fold]');
      await fold.locator(':scope > summary').click();
      await expect(fold.locator('tbody tr')).toHaveCount(6);
      await expect(fold).toContainText('unravis blackbox record set --area recorder --process-scope top50');
      await expect(fold.locator(':scope > summary')).toHaveText('Less detail');
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(overflow).toBeLessThanOrEqual(0);
    });
  });
}

// Added after the independent review: saving with Process list off, Update the recorder, and going back to Top 10.
test.describe('1440 px review follow-ups', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  async function open(page: import('@playwright/test').Page, caps?: { list: string[] }) {
    const world = await stubWorld(page, 'redis', {});
    world.failed = false;
    const rec = await stubRecord(page);
    if (caps) {
      await page.route(/\/api\/blackbox\/this-pc$/, async (route) => {
        const response = await route.fetch();
        const data = await response.json();
        data.recorderCapabilities = caps.list;
        await route.fulfill({ response, json: data });
      });
      await page.route('**/api/blackbox/this-pc/update', async (route) => {
        caps.list = ['sql.textPurge', 'record.processScope'];
        await route.fulfill({ json: { ok: true, updated: true, wasRunning: true, restarted: true } });
      });
    }
    const pop = await openStatus(page, 'web-a');
    await openArea(pop, 'recorder');
    const panel = pop.locator('[data-record-pick="recorder"]');
    await panel.locator(':scope > summary').click();
    await openList(panel);
    const levels = panel.locator('[data-levels]');
    await expect(levels).toBeVisible();
    return { rec, panel, levels };
  }

  test('BL-1018 levels: saving with Process list off from a higher level says the list is off, not "back to Top 10"', async ({ page }) => {
    const { rec, panel, levels } = await open(page);
    await levels.locator('[data-level="top50"]').check();
    await panel.locator('[data-record-save]').click();
    await expect(levels.locator('[data-levels-saved]')).toHaveText('Saved now: Top 50.');
    await panel.locator('[data-tick="processes"]').uncheck();
    await expect(levels.locator('[data-levels-pending]')).toHaveText('');
    await panel.locator('[data-record-save]').click();
    await expect(panel.locator('[data-record-message]')).toContainText('Process list is now off. No programs are recorded.');
    await expect(panel.locator('[data-record-message]')).not.toContainText('Back to the Top 10');
    expect(rec.saves[1]).toMatchObject({ area: 'recorder', processScope: 'top10' });
  });

  test('BL-1018 levels: going back to Top 10 after a higher level is saved sends top10 and says so', async ({ page }) => {
    const { rec, panel, levels } = await open(page);
    await levels.locator('[data-level="top100"]').check();
    await panel.locator('[data-record-save]').click();
    await expect(levels.locator('[data-levels-saved]')).toHaveText('Saved now: Top 100.');
    await levels.locator('[data-level="top10"]').check();
    await expect(levels.locator('[data-levels-pending]')).toHaveText('Not saved yet. Press Save to go back to the Top 10, about 14 MB a day.');
    await panel.locator('[data-record-save]').click();
    await expect(panel.locator('[data-record-message]')).toContainText('Back to the Top 10.');
    expect(rec.saves[1]).toMatchObject({ processScope: 'top10' });
  });

  test('BL-1018 levels: Update the recorder frees the radios, keeps its answer on the screen and keeps the keyboard in the picker', async ({ page }) => {
    const { levels } = await open(page, { list: ['sql.textPurge'] });
    await expect(levels.locator('[data-level="top50"]')).toBeDisabled();
    await levels.locator('[data-levels-update]').click();
    await expect(levels.locator('[data-levels-update-note]')).toHaveText('Recorder updated.');
    await expect(levels.locator('[data-level="top50"]')).toBeEnabled();
    await expect(levels.locator('[data-levels-update]')).toHaveCount(0);
    expect(await page.evaluate(() => document.activeElement?.getAttribute('name'))).toBe('scope-level');
  });
});
