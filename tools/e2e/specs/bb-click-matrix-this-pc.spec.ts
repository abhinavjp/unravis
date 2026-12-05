// BBMX-1: see ../support/bb-click-matrix-lib.ts for the matrix contract and run options.
import {
  KINDS, WORD, BOXES, answer, arrange, openStatus, runCell, keep, matrixTest, matrixCell, statusRows,
} from '../support/bb-click-matrix-lib';

for (const [title, run] of statusRows(BOXES.slice(0, 1))) {
  matrixTest(title, run);
}

// =====================================================================================================================================================
// 1c: "Not set up" as the page shows it (nothing saved, or not installed): the "Set it up" button of the row
// =====================================================================================================================================================
for (const box of BOXES) {
  for (const kind of KINDS) {
    const title = 'BBMX-1c: ' + box.label + ' (' + box.name + '), ' + WORD[kind] + ', not set up: the Set it up button';
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      const asked: any[] = [];
      await arrange(page, box, { set: false, asked });
      await page.route('**/api/blackbox/check-connection', async (route) => { asked.push(route.request().postDataJSON()); await route.fulfill({ status: 200, json: answer('not_set_up', kind) }); });
      await runCell(page, box.label + '/' + kind + '/not-set-up', kind, asked, async () => {
        const pop = await openStatus(page, box.name);
        const row = pop.locator('[data-check="' + kind + '"]');
        // Redis of another server always asks for an address inline and never shows "Set it up"; the cell then has only its own buttons.
        return { scope: row, row };
      });
    }));
  }
}
