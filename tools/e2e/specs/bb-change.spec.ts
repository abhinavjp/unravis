import { openArea, openRecorderTool, recorderMore, statusDialog } from '../support/bbStatus';
// Blackbox actions that change the demo list or a case. The demo keeps its state for the whole
// file, so the order matters: the tests that need all nine rows come first, Forget and Remove last.
import { test, expect, type Page, type Locator } from '../support/fixtures';
import { fillTimeIn } from '../support/window-picker';

const CASE = 'Checkout slowdown, 17 October';
const CLOSED_CASE = 'Night batch overrun, 10 October';

async function openCase(page: Page, title: string) {
  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case ' + title }).click();
  await expect(page.locator('#home-sources')).toBeVisible();
}

async function openDrawer(page: Page) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  return dialog;
}

async function openStatus(page: Page, name: string, tool?: string) {
  const region = tool ? await openRecorderTool(page, name, tool) : await recorderMore(page, name);
  return { dialog: page.locator('.blackbox-drawer'), region };
}

/**
 * Types one window ("YYYY-MM-DDTHH:MM" start and end, UTC) into the inline picker of the Step 9 block. The inline picker has a start date,
 * a start time and an end time; the end date box only exists while "Ends on a different day" is ticked, so it is ticked for a window that
 * crosses midnight and left alone otherwise (the popover helper in support/window-picker.ts opens a dialog, which this form does not have).
 */
async function setInlineWindow(details: Locator, name: 'Incident' | 'Reference', [start, end]: [string, string]) {
  const group = details.getByRole('group', { name: `${name} window`, exact: true });
  const box = (part: string) => group.getByRole('textbox', { name: `${name} window ${part}`, exact: true });
  const [startDate = '', startTime = ''] = start.split('T');
  const [endDate = '', endTime = ''] = end.split('T');
  await box('start date').fill(startDate);
  await fillTimeIn(group, `${name} window start time`, startTime);
  await group.getByRole('checkbox', { name: 'Ends on a different day' }).setChecked(endDate !== startDate);
  if (endDate !== startDate) await box('end date').fill(endDate);
  await fillTimeIn(group, `${name} window end time`, endTime);
}

/** Set the four datetime fields of the Step 9 block (UTC, "YYYY-MM-DDTHH:MM") and read. */
async function readHost(region: Locator, incident: [string, string], reference?: [string, string]) {
  const details = region.locator('details', { hasText: 'Step 9: choose the windows to read' });
  if ((await details.getAttribute('open')) === null) await details.locator('summary').click();
  await setInlineWindow(details, 'Incident', incident);
  if (reference) await setInlineWindow(details, 'Reference', reference);
  await details.locator('[data-host-read]').click();
}

const WINDOW_PROBLEM = 'Each window needs an end after its start, and no window may be longer than 7 days.';

test('BB-11: Use in this case shows Stop using it, survives closing the drawer, and Stop puts it back', async ({ page }) => {
  await openCase(page, CASE);
  const { dialog, region } = await openStatus(page, 'web-a', 'case');
  await expect(region.locator('[data-case-use-add]')).toHaveText('Use in this case');
  await region.locator('[data-case-use-add]').click();
  // Right after the press the line says what was done (BLACKBOX-27: the standing line is not repeated beside it).
  await expect(region.getByText(/^Added\. Step 9 reads this Blackbox/)).toBeVisible();
  await expect(region.getByRole('button', { name: 'Stop using it in this case' })).toBeVisible();
  // Focus stays in the status pop-up after the press (BLACKBOX-02), so the first Esc closes only the pop-up and the second the drawer.
  await page.keyboard.press('Escape');
  await expect(page.locator('dialog.pop[open]')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  const again = await openStatus(page, 'web-a', 'case');
  await expect(again.region.getByText('This case uses this Blackbox for Step 9.')).toBeVisible();
  await expect(again.region.locator('[data-case-use-stop]')).toHaveText('Stop using it in this case');
  await again.region.locator('[data-case-use-stop]').click();
  await expect(again.region.getByText('Removed from this case. The Blackbox and its recordings are as they were.')).toBeVisible();
  await expect(again.region.getByRole('button', { name: 'Use in this case' })).toBeEnabled();
});

test('BB-11a: a case reads one Blackbox, so another one cannot be added until the first is stopped (BBFLOW-9)', async ({ page }) => {
  await openCase(page, CASE);
  const a = await openStatus(page, 'web-a', 'case');
  await a.region.getByRole('button', { name: 'Use in this case' }).click();
  await expect(a.region.getByRole('button', { name: 'Stop using it in this case' })).toBeVisible();
  await page.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();
  const b = await openRecorderTool(page, 'web-b', 'case');
  await expect(b.getByText('This case already reads web-a. A case reads one Blackbox.')).toBeVisible();
  await expect(b.getByRole('button', { name: 'Use in this case' })).toBeDisabled();
  // leave the demo as it was found
  await page.getByRole('button', { name: 'Close this Blackbox', exact: true }).click();
  const again = await openRecorderTool(page, 'web-a', 'case');
  await again.getByRole('button', { name: 'Stop using it in this case' }).click();
  await expect(again.getByRole('button', { name: 'Use in this case' })).toBeEnabled();
});

test('BB-11b: a double press on Use and on Stop ends in one clear state', async ({ page }) => {
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-a', 'case');
  await region.getByRole('button', { name: 'Use in this case' }).dblclick();
  await expect(region.getByRole('button', { name: 'Stop using it in this case' })).toBeVisible();
  await expect(region.getByText(/^Added\. Step 9 reads this Blackbox/)).toHaveCount(1);
  await region.getByRole('button', { name: 'Stop using it in this case' }).dblclick();
  await expect(region.getByRole('button', { name: 'Use in this case' })).toBeEnabled();
});

test('BB-11c: on a closed case the button is off up front and the case is said to be closed', async ({ page }) => {
  await openCase(page, CLOSED_CASE);
  const closed = await openStatus(page, 'web-a', 'case');
  await expect(closed.region.getByRole('button', { name: 'Use in this case' })).toBeDisabled();
  await expect(closed.region.getByText('This case is closed. Its Blackbox use cannot be changed. Reopen the case to change it.')).toBeVisible();
});

test('BB-11d: with no case open the text says to open one first and the button is off', async ({ page }) => {
  const none = await openStatus(page, 'web-a', 'case');
  await expect(none.region.getByText('Open a case first. Then this Blackbox can be used in it.')).toBeVisible();
  await expect(none.region.getByRole('button', { name: 'Use in this case' })).toBeDisabled();
});

test('BB-12: the Step 9 host read names the first move and the busiest process, and never says Ready', async ({ page }) => {
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-a', 'host');
  await expect(region.getByRole('heading', { name: 'Step 9: Host and network' })).toBeVisible();
  await readHost(region, ['2026-10-20T07:30', '2026-10-20T08:10'], ['2026-10-20T06:30', '2026-10-20T07:20']);
  await expect(region.getByText('The host first moved at 2026-10-20 07:40 UTC')).toBeVisible();
  await expect(region.getByText(/w3wp/)).toBeVisible();
  await expect(region.getByText('Partly ready').first()).toBeVisible();
  await expect(region.getByText('Ready', { exact: true }), 'step 9 is never Ready in release 1').toHaveCount(0);
});

test('BB-12a: a window with its end before its start is refused in words, with no request sent and no old answer left beside it', async ({ page }) => {
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-a', 'host');
  await readHost(region, ['2026-10-20T07:30', '2026-10-20T08:10']);
  await expect(region.getByText('The host first moved at 2026-10-20 07:40 UTC')).toBeVisible();
  const posts: string[] = [];
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().includes('host-reading')) posts.push(r.url());
  });
  await readHost(region, ['2026-10-20T08:10', '2026-10-20T07:30']);
  await expect(region.getByText(WINDOW_PROBLEM)).toBeVisible();
  await expect(region.getByText('The host first moved at')).toHaveCount(0);
  expect(posts).toEqual([]);
});

test('BB-12b: empty windows and a window longer than seven days are refused the same way', async ({ page }) => {
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-a', 'host');
  await readHost(region, ['2026-10-20T07:30', '2026-10-20T08:10']);
  await expect(region.getByText('The host first moved at 2026-10-20 07:40 UTC')).toBeVisible();
  const details = region.locator('details', { hasText: 'Step 9: choose the windows to read' });
  await readHost(region, ['2026-10-01T00:00', '2026-10-20T08:10']);
  await expect(region.getByText(WINDOW_PROBLEM)).toBeVisible();
  const inc = details.getByRole('group', { name: 'Incident window', exact: true });
  await inc.getByRole('textbox', { name: 'Incident window start date', exact: true }).fill('');
  await expect(details.locator('[data-host-read]')).toHaveText('Read the host for these windows');
  await details.locator('[data-host-read]').click();
  await expect(region.getByText(WINDOW_PROBLEM)).toBeVisible();
});

test('BB-12c: a window over the 90 second gap names the gap and only warns', async ({ page }) => {
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-a', 'host');
  await readHost(region, ['2026-10-20T05:30', '2026-10-20T06:30']);
  await expect(region.getByText('Some minutes were not recorded')).toBeVisible();
  await expect(region.getByText(/gaps of 2 minutes or less/)).toBeVisible();
  await expect(region.getByText('Missing minutes are never counted as zero', { exact: false }).first()).toBeVisible();
  await expect(region.getByText('Partly ready').first()).toBeVisible();
});

test('BB-13a: the 3 minute gap on web-b in the incident window is a long gap and the step cannot be tested', async ({ page }) => {
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-b', 'host');
  await readHost(region, ['2026-10-20T06:30', '2026-10-20T07:30'], ['2026-10-20T05:00', '2026-10-20T06:00']);
  await expect(region.getByText('Cannot test yet').first()).toBeVisible();
  await expect(region.getByText(/gaps longer than 2 minutes/)).toBeVisible();
});

test('BB-20a: no other server view has a write button, and the Blackbox list has no case-less write either', async ({ page }) => {
  const dialog = await openDrawer(page);
  const writes = /^(Start|Stop|Apply settings|Snapshot now|Remove|Install.*|Delete.*|Clean.*)$/;
  for (const name of ['web-old', 'web-g', 'old-box']) {
    await dialog.getByRole('button', { name: 'Open status: ' + name }).click();
    const region = statusDialog(page);
    await expect(region).toBeVisible();
    const buttons = await region.getByRole('button').evaluateAll((els) => els.map((e) => (e.textContent ?? '').trim()));
    for (const b of buttons) expect(b, name + ' offers "' + b + '"').not.toMatch(writes);
    await region.locator('.x').click();
  }
});

test('BB-10: Cancel keeps web-d; Forget this place removes only it, says nothing on the server was touched, and eight rows remain', async ({ page }) => {
  const { dialog, region } = await openStatus(page, 'web-d');
  const openForget = region.getByRole('button', { name: 'Forget this place', exact: true });
  const confirmation = page.getByRole('dialog', { name: /^web-d\b/ });
  await openForget.click();
  await expect(confirmation.getByRole('heading', { name: 'Remove web-d', exact: true })).toBeVisible();
  await expect(confirmation.getByText('Forget removes the saved place and its sealed read key from this PC. The Blackbox and its recordings are not touched.', { exact: true })).toBeVisible();
  await expect(confirmation.locator('[data-forget-cancel]')).toHaveText('Cancel');
  await confirmation.locator('[data-forget-cancel]').click();
  await expect(confirmation).toHaveCount(0);
  await expect(region).toBeVisible();
  await expect(dialog.getByRole('button', { name: /^Open status: / })).toHaveCount(9);

  await openForget.click();
  await expect(confirmation.locator('[data-forget-place]')).toHaveText('Forget this place');
  await confirmation.locator('[data-forget-place]').click();
  await expect(confirmation.getByRole('status').filter({ hasText: 'Removed from the list. The Blackbox and its recordings were not touched.' })).toBeVisible();
  await expect(confirmation.locator('[data-remove-back]')).toHaveText('Back to the list');
  await confirmation.locator('[data-remove-back]').click();
  await expect(dialog.getByRole('button', { name: /^Open status: / })).toHaveCount(8);
  await expect(dialog.getByRole('button', { name: 'Open status: web-d' })).toHaveCount(0);
});

test('BB-10a: a double press on the second Forget removes the row once without an error', async ({ page }) => {
  const { dialog, region } = await openStatus(page, 'web-f');
  await region.getByRole('button', { name: 'Forget this place', exact: true }).click();
  const confirmation = page.getByRole('dialog', { name: /^web-f\b/ });
  const deletes: string[] = [];
  page.on('request', (r) => {
    if (r.method() === 'DELETE') deletes.push(r.url());
  });
  await confirmation.getByRole('button', { name: 'Forget this place', exact: true }).dblclick();
  await expect(confirmation.getByRole('status').filter({ hasText: 'Removed from the list. The Blackbox and its recordings were not touched.' })).toBeVisible();
  expect(deletes).toHaveLength(1);
  await confirmation.getByRole('button', { name: 'Back to the list', exact: true }).click();
  await expect(dialog.getByRole('button', { name: /^Open status: / })).toHaveCount(7);
  await expect(dialog.getByRole('button', { name: 'Open status: web-f', exact: true })).toHaveCount(0);
});

test('BB-18a: Remove on this PC defaults to keeping the recordings, and Esc or Cancel remove nothing', async ({ page }) => {
  const { dialog, region } = await openStatus(page, 'web-a');
  const posts: string[] = [];
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().includes('/remove')) posts.push(r.url());
  });
  await region.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(dialog.getByRole('heading', { name: 'Remove web-a' })).toBeVisible();
  await expect(dialog.getByRole('radio', { name: /Keep the recordings/ })).toBeChecked();
  await expect(dialog.getByRole('radio', { name: /Delete the recordings too/ })).not.toBeChecked();
  await expect(dialog.locator('[data-remove-cancel]')).toHaveText('Cancel');
  await dialog.locator('[data-remove-cancel]').click();
  await expect(region).toBeVisible();
  await region.locator('[data-recorder-tool="remove"]').click();
  await page.keyboard.press('Escape');
  await expect(dialog.getByRole('button', { name: 'Open status: web-a' })).toBeVisible();
  expect(posts).toEqual([]);
});

test('BB-18: deleting the recordings needs the exact name, case and all, and removing frees the this-PC row', async ({ page }) => {
  const { dialog, region } = await openStatus(page, 'web-a');
  await region.getByRole('button', { name: 'Remove', exact: true }).click();
  await dialog.getByRole('radio', { name: /Delete the recordings too/ }).check();
  await expect(dialog.getByText('Type the name web-a to turn the button on')).toBeVisible();
  const confirm = dialog.locator('[data-remove-confirm]');
  await expect(confirm).toHaveText('Remove and delete recordings');
  const name = dialog.getByLabel('Name', { exact: true });
  await expect(confirm).toBeDisabled();
  for (const wrong of ['web-', 'WEB-A', 'web-A', 'web-aa', 'web-b', ' web-a']) {
    await name.fill(wrong);
    await expect(confirm, '"' + wrong + '"').toBeDisabled();
  }
  await name.fill('web-a');
  await expect(confirm).toBeEnabled();
  await name.fill('web-x');
  await expect(confirm).toBeDisabled();
  await name.fill('web-a');
  await confirm.click();
  await expect(dialog.getByText(/The service was removed and \d+ files? (was|were) deleted\./)).toBeVisible();
  await page.locator('dialog.pop[open]').getByRole('button', { name: 'Back to the list' }).click();
  await expect(dialog.getByRole('button', { name: 'Open status: web-a' })).toHaveCount(0);
});

// BBMX-2: the two ways on that only show after a failure. They run last and change nothing: the failures are answered by page.route.
test('BB-10b: when another window already forgot the place, Back to the list is the only way on and the list is read again', async ({ page, allow }) => {
  allow(/status of 404/, 'the forget is answered as already gone on purpose');
  await page.route(/\/api\/blackbox\/[^/?]+$/, (route) => {
    if (route.request().method() !== 'DELETE') return route.fallback();
    return route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ error: 'That Blackbox is not in the list any more (test).', reason: 'not-listed' }) });
  });
  const { dialog, region } = await openStatus(page, 'web-b');
  await region.getByRole('button', { name: 'Forget this place', exact: true }).click();
  const confirmation = page.getByRole('dialog', { name: /^web-b\b/ });
  await confirmation.locator('[data-forget-place]').click();
  await expect(confirmation.getByRole('alert')).toContainText('not in the list any more (test).');
  await expect(confirmation.locator('[data-forget-place]')).toHaveCount(0);
  const back = confirmation.locator('[data-forget-missing-back]');
  await expect(back).toHaveText('Back to the list');
  await back.click();
  await expect(confirmation).toHaveCount(0);
  await expect(dialog.getByRole('button', { name: 'Open status: web-b', exact: true })).toBeVisible();
});

test('BB-11c: when the case sources cannot be read, Look again reads them and the Use button comes back', async ({ page, allow }) => {
  allow(/status of 500/, 'the case sources fail once on purpose to show Look again');
  let fail = true;
  await page.route(/\/api\/cases\/[^/]+\/sources$/, (route) => {
    if (!fail || route.request().method() !== 'GET') return route.fallback();
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The case sources could not be read (test).' }) });
  });
  await openCase(page, CASE);
  const { region } = await openStatus(page, 'web-b', 'case');
  const retry = region.locator('[data-case-use-retry]');
  await expect(retry).toHaveText('Look again');
  await expect(region.getByRole('alert')).toContainText('could not be read (test).');
  fail = false;
  await retry.click();
  await expect(retry).toHaveCount(0);
  await expect(region.locator('[data-case-use-add], [data-case-use-stop]')).toBeVisible();
});
