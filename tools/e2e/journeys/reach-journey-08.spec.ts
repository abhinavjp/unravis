// REACH-8, journey 8 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Is there a newer version, and what is in it?"
// Expected clicks (journeys file): Home > More > Updates (the version chip does the same) > What's new.
// Clicks as built (web/src, 2026-12-17): Home > More > Updates; Home > More > What's new. The Updates panel's own "See what's new" is off
// when the copy has no notes for its version (a development build), so What's new is opened from More.
import { test, expect } from '../support/fixtures';
import { startAtHome, fromMore } from '../support/journeys';

test("REACH-8: journey 8, Updates shows the version and whether it is the newest; What's new shows the notes in words", async ({ page }) => {
  await startAtHome(page);
  await fromMore(page, 'Updates');
  const updates = page.getByRole('dialog', { name: 'Updates' });
  const now = page.getByTestId('updates-now');
  await expect(now).toBeVisible();
  // Up to date, a newer version ready, could not check, or a development build: always a line in words.
  const title = now.getByTestId('updates-title-line');
  await expect(title).toHaveText(/\S/, { timeout: 30_000 });
  await expect(title).not.toHaveText('Checking for updates', { timeout: 30_000 });
  // A development build (the demo run by these specs) has no version to compare and says so; an installed build names its version.
  if ((await title.textContent())?.trim() === 'This is a development build') await expect(now.getByTestId('updates-version')).toHaveText('—');
  else await expect(now.getByTestId('updates-version')).not.toHaveText('—');
  await expect(now.getByRole('button', { name: 'Check for updates' }).first()).toBeVisible();
  await updates.getByLabel('Close updates').click();
  await expect(now).toBeHidden();

  await fromMore(page, "What's new");
  const box = page.getByTestId('whatsnew');
  await expect(box).toBeVisible();
  // The notes, or (in a copy without them) a sentence that says so.
  await expect(box).toContainText(/Here is what changed in this version\.|You last read the notes for|The notes for this version are not in this copy of Unravis\./);
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();
});
