// BBFLOW-0: the SQL Server figures step of the Place pop-up. The three starting-point choices
// (Standard, Everything, Deep) must show their whole label and their description line at every
// width: nothing cut off, nothing over another choice, no sideways scroll.
// Set BB_SHOTS to a folder to also save a picture of the step at each width.
import { test, expect, type Page } from '../support/fixtures';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

const WIDTHS = [
  { w: 1280, h: 800 },
  { w: 900, h: 700 },
  { w: 390, h: 844 }
];

const pop = (page: Page) => page.locator('dialog.pop[open]');
const stepTitle = (page: Page) => pop(page).locator('h2').first();

async function toSqlStep(page: Page) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await pop(page).getByLabel('Name', { exact: true }).fill('bb-sql-layout');
  await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  await page.getByText('On another server', { exact: true }).click();
  for (let i = 0; i < 9 && (await stepTitle(page).innerText()) !== 'SQL Server figures'; i++) {
    await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  }
  await expect(stepTitle(page)).toHaveText('SQL Server figures');
}

for (const { w, h } of WIDTHS) {
  test('BBFLOW-0: the SQL figures choices are whole and apart at ' + w + ' px wide', async ({ page }) => {
    // Open at the usual size, then narrow the window: the header buttons fold away on a narrow window.
    await toSqlStep(page);
    await page.setViewportSize({ width: w, height: h });
    const group = pop(page).getByRole('group', { name: 'Starting point' });
    const radios = group.getByRole('radio');
    await expect(radios).toHaveCount(3);
    const dir = process.env.BB_SHOTS;
    if (dir) {
      mkdirSync(dir, { recursive: true });
      await group.getByRole('radio', { name: /^Standard/ }).check();
      await group.scrollIntoViewIfNeeded();
      await page.screenshot({ path: join(dir, (process.env.BB_SHOT_TAG ?? 'shot') + '-' + w + '.png') });
    }
    // Every choice keeps its radio, its name and a description line.
    // The radios keep a readable name (name, colon, description), as before the split into two lines.
    for (const name of ['Standard: Usual health figures', 'Everything: All the safe figures', 'Deep: Everything, plus heavier checks']) await expect(group.getByRole('radio', { name, exact: true })).toHaveCount(1);

    const report = await group.evaluate((fs) => {
      const box = (e: Element) => e.getBoundingClientRect();
      const labels = [...fs.querySelectorAll('label')];
      const rects = labels.map((l) => box(l));
      const problems: string[] = [];
      const holder = fs.querySelector('.segments') as HTMLElement | null;
      const holderBox = holder ? box(holder) : box(fs);
      labels.forEach((l, i) => {
        const text = (l.textContent ?? '').trim();
        const lb = rects[i];
        if (lb.left < holderBox.left - 0.5 || lb.right > holderBox.right + 0.5) problems.push('outside its holder: ' + text);
        for (const el of [l, ...l.querySelectorAll('*')]) {
          const cs = getComputedStyle(el);
          if (el.scrollWidth > el.clientWidth + 1 && el.clientWidth > 0) problems.push('text wider than its box: ' + (el.textContent ?? '').trim());
          if (cs.textOverflow === 'ellipsis') problems.push('ellipsis on ' + el.tagName);
          // The text must fit inside the choice it belongs to.
          if (el !== l && el.children.length === 0 && (el.textContent ?? '').trim() !== '') {
            const eb = box(el);
            if (eb.right > lb.right + 1 || eb.bottom > lb.bottom + 1 || eb.left < lb.left - 1 || eb.top < lb.top - 1) problems.push('text spills out of its choice: ' + (el.textContent ?? '').trim());
          }
        }
        for (let j = i + 1; j < labels.length; j++) {
          const o = rects[j];
          if (lb.left < o.right - 1 && o.left < lb.right - 1 && lb.top < o.bottom - 1 && o.top < lb.bottom - 1) problems.push('two choices overlap: ' + text + ' / ' + (labels[j].textContent ?? '').trim());
        }
      });
      // Every choice carries a description line as well as a label.
      for (const l of labels) if (l.querySelectorAll('.name, .sub').length < 2) problems.push('no separate description line: ' + (l.textContent ?? '').trim());
      return problems;
    });
    expect(report, 'layout problems at ' + w + ' px').toEqual([]);

    const sideways = await pop(page).evaluate((d) => {
      let worst = 0;
      for (const el of [d, ...d.querySelectorAll('*')]) worst = Math.max(worst, el.scrollWidth - el.clientWidth);
      return { worst, page: document.documentElement.scrollWidth - document.documentElement.clientWidth };
    });
    expect(sideways.page, 'the page scrolls sideways').toBeLessThanOrEqual(0);

    // The chosen choice still works and shows the Deep notes.
    await group.getByRole('radio', { name: /^Deep/ }).check();
    await expect(pop(page).getByText('Deep uses more of the server than the other choices.')).toBeVisible();
  });
}
