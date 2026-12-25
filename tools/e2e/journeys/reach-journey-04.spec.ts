// REACH-8, journey 4 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Connect Claude (or another AI) to Unravis so it can read the data."
// Expected clicks (journeys file): Home > More > AI access > approve a program; Connect an AI guide.
// Clicks as built (web/src, 2026-12-17): Home > More > AI access > the waiting program's card > Approve. The guide is BL-CONNAI-3, not built.
// The demo enrols made-up programs in a real grant store of its own (UNRAVIS_DEMO_MCP, support/launcher.ts); claude-desktop is waiting.
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';

test('REACH-8: journey 4, AI access > approve a waiting program: the tools it asks for are shown, then it is listed as approved', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'AI access');
  await expect(page.getByRole('heading', { name: 'AI access', level: 2 })).toBeVisible();
  await expect(page.getByTestId('mcp-panel')).toBeVisible();

  const card = page.locator('[data-testid="mcp-card"][data-profile="claude-desktop"]');
  await expect(card).toBeVisible();
  // What the program may do is shown, one box per tool, before it is approved.
  await expect(card.getByRole('checkbox', { name: 'Break requests down by status, user or version' })).toBeVisible();
  await expect(card.getByRole('group', { name: 'Sources it may read' })).toBeVisible();
  await card.getByTestId('mcp-approve').click();

  const row = page.locator('[data-testid="mcp-row"][data-profile="claude-desktop"]');
  await expect(row).toBeVisible();
  await expect(card).toHaveCount(0);
  await expect(row.getByTestId('mcp-row-state')).toHaveText(/Active|not connected yet/);
});

test.skip('REACH-8: journey 4, Connect an AI guide with copy buttons for the real install path, BL-CONNAI-3: the in-app guide is not built (prototype first)', async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'AI access');
  await page.getByRole('button', { name: 'Connect an AI guide' }).click();
});
