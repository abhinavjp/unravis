import { test, expect } from '../support/fixtures';
import { recorderMore } from '../support/bbStatus';

// BBFLOW-8: "How to set it up" on a database card (in the older Blackbox panel, under the Blackbox's "more" disclosure) of a Blackbox on another server (web-b). The toggle opens the plain steps and the recorder's
// own script text; "Copy the fix" puts them on the clipboard and says so. The clipboard is granted to the page, so the test also reads it back.
test('BBFLOW-8 BBHELP-1 How to set it up opens and closes the help, and Copy the fix says Copied and fills the clipboard', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const region = await recorderMore(page, 'web-b');
  const card = region.locator('[data-legacy-card="sql"]');
  await expect(card).toBeVisible();
  const toggle = card.locator('[data-help-toggle="sql"]');
  const how = card.locator('[data-help="sql"]');
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(how.locator('[data-help-script="sql"]')).toHaveCount(0);
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(how).toContainText('An admin on that server does these steps');
  await expect(how.locator('[data-help-script="sql"]')).toBeVisible();
  await how.locator('[data-help-copy="sql"]').click();
  await expect(how.locator('[data-help-note="sql"]')).toContainText('Copied.');
  const clip = await page.evaluate(() => navigator.clipboard.readText());
  expect(clip).toContain('CREATE LOGIN');
  expect(clip, 'the clipboard has plain text, no code ticks').not.toContain('`');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(how.locator('[data-help-script="sql"]')).toHaveCount(0);
});
