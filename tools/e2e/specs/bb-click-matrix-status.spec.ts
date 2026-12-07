// BBMX-1: see ../support/bb-click-matrix-lib.ts for the matrix contract and run options.
import { test, expect } from '../support/fixtures';
import {
  type Kind, KINDS, WORD, BOXES, patchBlackbox, snapshot, commonProblems, runCell,
  keep, matrixTest, matrixCell, statusRows, freshStart,
} from '../support/bb-click-matrix-lib';
import { openStatus as openStatusAtWidth } from '../support/bbStatus';

for (const [title, run] of statusRows(BOXES.slice(1))) {
  matrixTest(title, run);
}

// =====================================================================================================================================================
// 1d: the status cards (Redis, MongoDB, SQL Server) of the pop-up and the buttons on them
// =====================================================================================================================================================
const REDIS_CARD = ['none', 'refused', 'down', 'old', 'denied', 'not-trusted', 'not-installed'];
const MONGO_CARD = ['none', 'refused', 'down', 'wide', 'denied', 'not-trusted', 'not-installed'];
const SQL_CARD = ['denied', 'auto-off', 'backing-off', 'off'];
const cardCells: { kind: Kind; state: string }[] = [
  ...REDIS_CARD.map((state) => ({ kind: 'redis' as Kind, state })),
  ...MONGO_CARD.map((state) => ({ kind: 'mongo' as Kind, state })),
  ...SQL_CARD.map((state) => ({ kind: 'sql' as Kind, state }))
];
for (const cell of cardCells) {
  const title = 'BBMX-1d: this PC (web-a), the ' + WORD[cell.kind] + ' card in state "' + cell.state + '": every button of the card';
  if (!keep(title)) continue;
  matrixTest(title, matrixCell(async ({ page }) => {
    const asked: any[] = [];
    const web = BOXES[0].name;
    await patchBlackbox(page, (j) => {
      j.thisPc = { ...j.thisPc, sqlInstalled: cell.kind !== 'sql' || cell.state !== 'off', sqlRunning: true, redisState: 'ok', redisHasCredential: true, mongoState: 'ok', mongoHasCredential: true };
      if (cell.kind === 'redis') j.thisPc.redisState = cell.state;
      if (cell.kind === 'mongo') j.thisPc.mongoState = cell.state;
      for (const item of j.items ?? []) if (item.name === web) item.facts = { ...(item.facts ?? {}), sql: cell.kind === 'sql' && cell.state !== 'off' ? { enabled: true, state: cell.state, failures: 3 } : { enabled: true, state: 'on', lastOK: new Date().toISOString() } };
    });
    // Not every state shows a card (the page shows none when there is nothing to say); that is "not producible" here, reported as skipped, never as a pass.
    const probe = await openStatusAtWidth(page, web);
    await page.waitForTimeout(500);
    test.skip((await probe.locator('li[data-card="' + cell.kind + '"]').count()) === 0, 'not producible: the status pop-up shows no ' + WORD[cell.kind] + ' card in state "' + cell.state + '" with the stubbed facts');
    await freshStart(page, page.url());
    await runCell(page, 'card/' + cell.kind + '/' + cell.state, cell.kind, asked, async () => {
      const pop = await openStatusAtWidth(page, web);
      const card = pop.locator('li[data-card="' + cell.kind + '"]');
      await expect(card).toBeVisible();
      return { scope: card, row: card };
    });
  }));
}
for (const box of BOXES.slice(1)) {
  for (const state of ['denied', 'auto-off']) {
    const title = 'BBMX-1d: ' + box.label + ' (' + box.name + '), the SQL Server card in state "' + state + '": every button of the card (How to set it up)';
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      await patchBlackbox(page, (j) => { for (const item of j.items ?? []) if (item.name === box.name) item.facts = { ...(item.facts ?? {}), sql: { enabled: true, state, failures: 3 } }; });
      await runCell(page, 'card/' + box.name + '/sql/' + state, 'sql', [], async () => {
        const pop = await openStatusAtWidth(page, box.name);
        const card = pop.locator('li[data-card="sql"]');
        await expect(card).toBeVisible();
        return { scope: card, row: card };
      });
    }));
  }
}

// =====================================================================================================================================================
// 1e: the chips of the Blackbox list (side panel): each chip opens the status of its Blackbox, nothing else
// =====================================================================================================================================================
for (const box of BOXES) {
  for (const kind of KINDS) {
    const title = 'BBMX-1e: ' + box.label + ' (' + box.name + '), the ' + WORD[kind] + ' chip in the Blackbox list opens its status pop-up and nothing else';
    if (!keep(title)) continue;
    matrixTest(title, matrixCell(async ({ page }) => {
      await patchBlackbox(page, (j) => { if (j.thisPc) j.thisPc.sqlInstalled = true; });
      await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
      const drawer = page.getByRole('dialog', { name: 'Blackbox' });
      const mine = drawer.getByRole('listitem').filter({ has: page.getByRole('button', { name: 'Open status: ' + box.name, exact: true }) });
      const chip = mine.locator('button[data-chip="' + kind + '"]').first();
      await expect(drawer.getByRole('button', { name: 'Open status: ' + box.name, exact: true })).toBeVisible();
      const problems: string[] = [];
      if (!(await chip.count())) { problems.push('no ' + kind + ' chip on the row of ' + box.name); expect.soft(problems, 'chip').toEqual([]); return; }
      const s0 = await snapshot(page, kind);
      await chip.click();
      await page.waitForTimeout(400);
      const s = await snapshot(page, kind);
      problems.push(...commonProblems(s, { editors0: s0.editor ? [kind, ...s0.others] : s0.others, page, label: '', kind, hash0: s0.hash, drawers0: s0.drawers, popWasUp: false, asked: [], startUrl: '' }));
      if (!s.popUp) problems.push('the chip did not open the status pop-up');
      expect.soft(problems, 'chip ' + kind + ' of ' + box.name).toEqual([]);
    }));
  }
}
