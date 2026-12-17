// BL-AUD-080: words of the approved prototype web/prototype/recorder-connect.html in the real app, where no newer approved
// prototype says otherwise for the same place. Every test starts at the home screen.
// Paths: Home (start screen card); Home > Blackbox > Start the tutorial (Skip tour); Home > Blackbox > Open status: <this PC> > MongoDB > Connect.
import { test, expect } from '../support/fixtures';
import { goHome } from '../support/ui';
import { blackboxDrawer } from '../support/bbStatus';
import { MONGO_STATE, Mock, openPopup } from '../support/ui-connect-lib';

// The demo runs with its cases on: without them there is no start screen to begin from (no case store, the demo opens one case).

test('BL-AUD-080: the start screen card for a new case is called Start with your logs and opens the guide', async ({ page }) => {
  await goHome(page);
  const card = page.locator('#card-create');
  await expect(card).toHaveText('Start with your logs');
  await page.getByRole('button', { name: 'Create a new case' }).first().click();
  await expect(page.locator('#start-title')).toHaveCount(0);
});

test('BL-AUD-080: Skip tour says that Esc closes the tour and keeps it for later', async ({ page }) => {
  await goHome(page);
  const drawer = await blackboxDrawer(page);
  await drawer.locator('[data-tour="tutorial-panel"]').click();
  const skip = page.getByRole('button', { name: 'Skip tour', exact: true });
  await expect(skip).toBeVisible();
  await expect(skip).toHaveAttribute('title', 'Press Esc to close and see the tour later');
  await page.keyboard.press('Escape');
  await expect(skip).toHaveCount(0);
  // "see the tour later": Esc saves nothing as seen, and the tour opens again from its first step.
  const seen = await page.evaluate(() => Object.keys(localStorage).filter((k) => /tourSeen/.test(localStorage.getItem(k) ?? '')));
  expect(seen, 'Esc saves no tour as seen').toEqual([]);
  await drawer.locator('[data-tour="tutorial-panel"]').click();
  await expect(skip, 'the tour comes back').toBeVisible();
  await expect(page.locator('section.tour-pop[role="dialog"]').getByText(/^1 of \d+$/)).toBeVisible();
});

test('BL-AUD-080: a MongoDB user that can do more than read is named in plain words and the accept tick still asks', async ({ page, api }) => {
  const m = await Mock.install(page, api);
  await goHome(page);
  await m.reset(page, { width: 1440, height: 900 }, { ...MONGO_STATE.needsAccess, mongoState: 'wide', mongoHasCredential: true, mongoWide: true });
  const { popup } = await openPopup(page, 'mongo', 'flow');
  await expect(popup.getByText('This MongoDB user can do more than read. The recorder should have its own read-only user. Only continue if you accept that.')).toBeVisible();
  // The warning sits at the end of the step's own scroll area: it and its tick can be scrolled to, and are not hidden under the footer.
  const accept = popup.getByLabel('I accept this');
  await accept.scrollIntoViewIfNeeded();
  await expect(accept).toBeInViewport();
  await expect(popup.getByText('This MongoDB user can do more than read.', { exact: false })).toBeInViewport();
  expect(m.sent).toEqual([]);
});
