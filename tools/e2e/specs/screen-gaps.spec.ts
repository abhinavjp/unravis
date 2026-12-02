// Screens that no other spec opened (found by comparing the app's panels, dialogs and drawers with every spec, tools/screens/screens.json and
// tools/uiaudit/extra-screens.json; the list is in docs/ui/computer-flows-audit.md). Each is opened in the demo and read, with its close paths.
// What the demo cannot show (a Salt master, a real update, a real recording) is named in each test; those parts are not checked here.
//   SCRGAP-01  Servers panel: opens from the header, shows the seven steps and the Connect form, says in words that saved servers are not
//              available in this build, offers Try again, does not accept an empty form, and closes with Close and with Escape.
//   SCRGAP-02  Updates panel: opens from the launch link, says a development build does not look for updates, and shows both tabs.
//   SCRGAP-03  What's new window: opens from the launch link, says the notes are not in this copy, and closes with Got it and with Escape.
//   SCRGAP-04  Code mode window: opens from AI access, walks Next and back through the steps, and closes with Escape.
//   SCRGAP-05  Failure panel (All operations, Failures tab): the 4xx and 5xx counts and the status-code table.
import { test, expect, type Page } from '../support/fixtures';

/** Starts a fresh page from a launch link, which asks the app to open one screen first. */
async function launch(page: Page, demo: { base: string; token: string }, to: 'updates' | 'whatsnew') {
  await page.goto('about:blank');
  await page.goto(demo.base + '/#t=' + demo.token + '&open=' + to);
}

test('SCRGAP-01: the Servers panel shows the steps and the connect form, says plainly it is not available in this build, and closes', async ({ page, allow }) => {
  allow(/503/, 'the demo has no Salt master and answers the saved-servers list with 503 on purpose');
  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  const panel = page.getByRole('dialog').filter({ hasText: 'Get data from a server' });
  await expect(panel).toBeVisible();
  for (const step of ['Connect', 'Trust the key', 'Choose machines', 'Reach them', 'See what they have', 'Copy to your PC', 'In your timeline']) {
    await expect(panel).toContainText(step);
  }
  await expect(panel.getByRole('heading', { name: 'Where is the data?' })).toBeVisible();
  for (const label of ['Address', 'Port', 'User name']) await expect(panel.getByLabel(label).first()).toBeVisible();
  await expect(panel.getByText('Unravis only reads. It never changes, restarts or deletes anything on a server.')).toBeVisible();
  // Saved servers are not available here, and the page says so in words with a way to ask again.
  await expect(panel.getByText('The list of servers could not be loaded.')).toBeVisible();
  await expect(panel.getByRole('button', { name: 'Try again' })).toBeVisible();
  // Nothing is sent from an empty form.
  const posts: string[] = [];
  page.on('request', (r) => { if (r.method() !== 'GET' && r.url().includes('/api/servers')) posts.push(r.method() + ' ' + r.url()); });
  await panel.getByRole('button', { name: 'Connect and check the key' }).click();
  await expect(panel).toBeVisible();
  expect(posts).toEqual([]);
  // Close puts the panel away, and Escape does the same.
  await panel.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(panel).toBeHidden();
  await page.getByRole('button', { name: 'Servers', exact: true }).click();
  await expect(panel).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
});

test('SCRGAP-02: the Updates panel opens from the launch link, says a development build does not look for updates, and has both tabs', async ({ page, demo }) => {
  await launch(page, demo, 'updates');
  const now = page.getByTestId('updates-now');
  await expect(now).toBeVisible();
  await expect(now.getByText('This is a development build')).toBeVisible();
  await expect(now.getByText('A development build has nothing to compare with, so it does not look for updates.')).toBeVisible();
  await expect(now.getByRole('button', { name: 'Check for updates' })).toBeVisible();
  await expect(now.getByRole('button', { name: "See what's new" })).toBeVisible();
  await expect(now.getByText('Check for updates by itself')).toBeVisible();
  await page.getByRole('tab', { name: 'Update history' }).click();
  await expect(page.getByRole('tab', { name: 'Update history' })).toHaveAttribute('aria-selected', 'true');
  await expect(now).toBeHidden();
  await page.getByRole('tab', { name: 'This version' }).click();
  await expect(now).toBeVisible();
  await page.getByRole('dialog', { name: 'Updates' }).getByLabel('Close updates').click();
  await expect(now).toBeHidden();
});

test("SCRGAP-03: the What's new window opens, says the notes are not in this copy, and closes with Got it and with Escape", async ({ page, demo }) => {
  await launch(page, demo, 'whatsnew');
  const box = page.getByTestId('whatsnew');
  await expect(box).toBeVisible();
  await expect(box.getByText('Here is what changed in this version.')).toBeVisible();
  await expect(box.getByText('The notes for this version are not in this copy of Unravis.')).toBeVisible();
  await box.getByRole('button', { name: 'Got it' }).click();
  await expect(box).toBeHidden();
  // The Updates panel has no notes to show for this build, so its button for them is off rather than opening an empty window.
  await launch(page, demo, 'updates');
  await expect(page.getByTestId('updates-open-whatsnew')).toBeDisabled();
  // The launch link opens the window again, and Escape closes it.
  await launch(page, demo, 'whatsnew');
  await expect(box).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();
});

test('SCRGAP-04: the Code mode window opens from AI access, steps through and back, and closes with Escape without switching anything on', async ({ page, api }) => {
  await page.getByRole('button', { name: 'AI access', exact: true }).click();
  const entry = page.getByTestId('code-entry');
  await expect(entry).toBeVisible();
  await expect(entry.getByText('It is off until you switch it on.')).toBeVisible();
  await entry.getByRole('button', { name: 'Open code mode' }).click();
  const popup = page.getByTestId('code-popup');
  await expect(popup).toBeVisible();
  await expect(popup.getByText('Step 1 of 6 · What it is')).toBeVisible();
  await expect(popup.getByText('Code mode is off until you switch it on. Nothing changes until you press the button on the last step.')).toBeVisible();
  await popup.getByRole('button', { name: 'Next', exact: true }).click();
  await expect(popup.getByText(/^Step 2 of 6/)).toBeVisible();
  await popup.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(popup.getByText('Step 1 of 6 · What it is')).toBeVisible();
  const before = JSON.stringify((await api('GET', '/api/code-mode')).json ?? null);
  await page.keyboard.press('Escape');
  await expect(popup).toBeHidden();
  expect(JSON.stringify((await api('GET', '/api/code-mode')).json ?? null)).toBe(before);
});

test('SCRGAP-05: the failure panel counts the 4xx and 5xx failures and lists the status codes the requests return', async ({ page }) => {
  await page.getByRole('button', { name: 'Where is it?', exact: true }).click();
  await page.getByRole('button', { name: 'All operations', exact: true }).click();
  await page.getByRole('tab', { name: 'Failures' }).click();
  const panel = page.locator('#failure-investigation');
  await expect(panel).toBeVisible();
  await expect(panel.getByRole('heading', { name: 'Are requests failing, and with what status?' })).toBeVisible();
  await expect(panel.getByText('0 4xx client errors')).toBeVisible();
  await expect(panel.getByText('0 5xx server errors and failed jobs')).toBeVisible();
  await expect(panel.getByRole('heading', { name: 'Which statuses are the requests returning?' })).toBeVisible();
  const row = panel.getByRole('row').filter({ hasText: '200 OK' });
  await expect(row).toContainText('502');
  await expect(panel.getByText('508 requests · 2 distinct values')).toBeVisible();
});
