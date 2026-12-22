// BL-1057: each column tooltip of the Operation table ends with its twin, the command line sort and the AI client tool that give the
// same list, and says where the ID comes from (owner answer BL-1057.tooltips, 22 Dec 2026: the screen's comparison has no result ID).
// Prototype: docs/prototypes/operation-table-twin/operation-table-twin-PROTOTYPE.html
import { test, expect } from '../support/fixtures';

const COLUMNS: Array<[string, string]> = [['Events', 'events'], ['Δ traffic', 'traffic'], ['Δ P95', 'p95'], ['Δ 4xx', 'client'], ['Δ 5xx', 'server'], ['Δ completion', 'completion']];

test('BL-1057: every Operation table column tooltip names the command line sort and the AI client tool, and where ID comes from', async ({ page }) => {
  await page.getByRole('button', { name: 'Where is it?', exact: true }).click();
  await page.locator('summary', { hasText: 'API groups' }).click();
  await page.getByRole('group', { name: 'Table view' }).getByRole('button', { name: 'Operation', exact: true }).click();
  const table = page.locator('table.operation-table');
  await expect(table).toBeVisible();
  for (const [label, sortWord] of COLUMNS) {
    const header = table.locator('thead button.sort-button', { hasText: label });
    await expect(header).toHaveCount(1);
    const title = (await header.getAttribute('title')) ?? '';
    // Today's text stays first; the one new sentence ends the tooltip.
    expect(title, label).toMatch(/^[A-Z][^]*\. Same list from a command line: /);
    expect(title.endsWith(` Same list from a command line: unravis audit operations --result-id ID --sort ${sortWord}, where ID is what unravis audit compare prints; for an AI client: audit_get_operations.`), `${label}: ${title}`).toBe(true);
  }
});
