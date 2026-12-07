// BBMX-1: see ../support/bb-click-matrix-lib.ts for the matrix contract and run options.
import { expect } from '../support/fixtures';
import { recorderMore } from '../support/bbStatus';
import {
  KINDS, WORD, BOXES, answer, arrange, runCell, keep, matrixTest, matrixCell, statusRows,
} from '../support/bb-click-matrix-lib';

for (const [title, run] of statusRows(BOXES.slice(0, 1))) {
  matrixTest(title, run);
}

// =====================================================================================================================================================
// 1c: "Not set up" as the page shows it (nothing saved, or not installed): the "Set it up" button of the row
// =====================================================================================================================================================
for (const box of BOXES) {
  for (const kind of KINDS) {
    const inlineAddress = kind === 'redis' && !box.thisPc;
    // Redis on this PC that is not installed has no address to ask for and no editor either: Check connection is the only button and says what is missing.
    const noAddress = kind === 'redis' && box.thisPc;
    const action = inlineAddress ? 'Check connection asks for the missing Redis address inline'
      : noAddress ? 'Check connection says the Redis address is missing and sends nothing' : 'the Set it up button opens the matching editor';
    const title = 'BBMX-1c: ' + box.label + ' (' + box.name + '), ' + WORD[kind] + ', not set up: ' + action;
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      const asked: any[] = [];
      await arrange(page, box, { set: false, asked });
      await page.route('**/api/blackbox/check-connection', async (route) => { asked.push(route.request().postDataJSON()); await route.fulfill({ status: 200, json: answer('not_set_up', kind) }); });
      await runCell(page, box.label + '/' + kind + '/not-set-up', kind, asked, async () => {
        const more = await recorderMore(page, box.name);
        const row = more.locator('[data-connections]').locator('[data-check="' + kind + '"]');
        if (inlineAddress) {
          await expect(row.getByLabel('Server', { exact: true })).toBeVisible();
          await expect(row.getByLabel('Port', { exact: true })).toBeVisible();
          await expect(row.locator('[data-check-btn]')).toBeVisible();
        } else if (noAddress) {
          await expect(row.locator('[data-check-state]')).toHaveText(/Not checked yet/);
          await expect(row.locator('[data-check-btn]')).toBeVisible();
          await expect(row.getByRole('button', { name: 'Set it up', exact: true })).toHaveCount(0);
        } else {
          await expect(row.locator('[data-check-state]')).toHaveText(/Not set up/);
          await expect(row.getByRole('button', { name: 'Set it up', exact: true })).toBeVisible();
        }
        return { scope: row, row };
      });
      expect(asked).toEqual([]);
    }));
  }
}
