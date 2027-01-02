// BL-1178: "Find the cause", the third tab of Open charts (docs/prototypes/blackbox-investigate/index.html, layout A, approved by the
// owner). Every flow starts at the home screen and reads the demo recordings through the real route POST /api/blackbox/{id}/suspects:
// web-a (things stand out), web-c (nothing stands out, SQL Server not recorded), web-f (a part could not be read).
// The demo has no recording for some answers (SQL not allowed, a stopped recorder, a cut list of readings, a named website finding on
// the server that has a files list, each remaining reason code). For those the real answer of the route is changed on its way to the
// page (changeAnswer), and the test says so in its title: "changed answer". A read that hangs or fails is made the same way.
// E2E_SHOTS=<folder> also saves one picture per state, for the build-fidelity review.
import { join } from 'node:path';
import { test, expect, type Locator, type Page } from '../support/fixtures';
import { DEMO_NOW } from '../support/launcher';
import { SIZES, openChartsFromRow } from '../support/bbStatus';

test.use({ demoOptions: { cases: false } });

const SHOTS = process.env.E2E_SHOTS;
const THEMES = ['dark', 'light'] as const;
const SUSPECTS = '**/api/blackbox/*/suspects';
type Suspect = { id: string; verdict: string; reason?: string; why: string; key?: string; firstSeen?: string; evidence: Array<{ t: string; collection: string; key?: string; say: string }>; evidenceTotal: number; evidenceCut: boolean };
type Answer = { start: string; end: string; state: { state: string }; read: { dropped: string[] }; suspects: Suspect[]; links: unknown[] };

/** Sets the theme the way the header button does: the saved setting and data-theme. */
async function theme(page: Page, scheme: 'dark' | 'light') {
  await page.emulateMedia({ colorScheme: scheme });
  await page.evaluate((value) => {
    localStorage.setItem('unravis.theme', value);
    document.documentElement.setAttribute('data-theme', value);
  }, scheme);
}
async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: join(SHOTS, name + '.png') });
}
/** A guided tour opens by itself the first time and takes the pointer: the owner would press Skip tour first. */
async function skipTour(page: Page) {
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
}

/** Home > Blackbox (under More on a phone) > Open charts on the row > a time range > Find the cause. */
async function openCause(page: Page, host: string, range = 'Last 6 hours'): Promise<{ charts: Locator; cause: Locator }> {
  await openChartsFromRow(page, host);
  const charts = page.locator('dialog.bbc[open]');
  await skipTour(page);
  await expect(charts.locator('canvas').first()).toBeVisible();
  await charts.getByRole('button', { name: 'Got it' }).click();
  if (range) await charts.getByRole('button', { name: range, exact: true }).click();
  const tab = charts.locator('[data-bbc-tab="cause"]');
  // On a phone the list of counters is folded away: its button in the bar opens the list, where the three tabs are.
  if (!await tab.isVisible()) await charts.locator('[data-bbc-side-toggle]').click();
  await tab.click();
  const cause = charts.locator('[data-bbc-cause]');
  await expect(cause).toBeVisible();
  return { charts, cause };
}
/** Types a time in one of the two boxes (text boxes, as the approved prototype has them). */
async function setTime(cause: Locator, box: 'from' | 'to', time: string) {
  await cause.locator(`[data-cause-${box}]`).fill(time);
}
/** Takes the marks off: the button beside the marks on a narrow screen, the finding's own button on a wide one. */
async function clearMarks(charts: Locator, cause: Locator, id: string) {
  const beside = charts.locator('[data-bbc-onchart-clear]');
  if (await beside.isVisible()) await beside.click(); else await cause.locator(`[data-cause-chart="${id}"]`).click();
}
async function check(cause: Locator, from: string, to: string) {
  await setTime(cause, 'from', from);
  await setTime(cause, 'to', to);
  await cause.locator('[data-cause-check]').click();
}
const title = (cause: Locator) => cause.locator('[data-cause-title]');
/** Changes the route's real answer on its way to the page. */
async function changeAnswer(page: Page, change: (a: Answer) => void) {
  await page.unroute(SUSPECTS);
  await page.route(SUSPECTS, async (route) => {
    const response = await route.fetch();
    if (!response.ok()) { await route.fulfill({ response }); return; }
    const json = await response.json() as Answer;
    change(json);
    await route.fulfill({ response, json });
  });
}
const cannot = (s: Suspect, reason: string) => { s.verdict = 'cannot_tell'; s.reason = reason; s.evidence = []; s.evidenceTotal = 0; s.evidenceCut = false; delete s.firstSeen; };
/** Nothing of the panel runs out of the window sideways. (The values table under the charts is not part of it.) */
const noSideways = async (page: Page) => expect(await page.locator('dialog.bbc[open] .bbc-side').evaluate((side) => {
  const limit = document.documentElement.clientWidth + 1;
  return [side, ...side.querySelectorAll('*')].filter((e) => { const r = e.getBoundingClientRect(); return r.width > 0 && (r.right > limit || r.left < -1); }).length;
})).toBe(0);

for (const size of SIZES) for (const scheme of THEMES) {
  const at = `at ${size.name}px, ${scheme}`;
  const tag = `${size.name}-${scheme}`;
  const phone = size.width < 640;

  test(`BL-1178: first time, things stand out, marks on the chart and an answer cleared by a new range, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const asked: string[] = [];
    page.on('request', (r) => { if (r.url().endsWith('/suspects')) asked.push(r.postData() ?? ''); });
    const { charts, cause } = await openCause(page, 'web-a');

    // First time: the boxes hold the range shown, and nothing is answered before the person asks.
    await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
    await expect(cause).toContainText(phone ? 'Change the times.' : 'Drag across the slow part of a chart, or change the times.');
    await expect(cause).toContainText('Unravis then checks 20 usual causes.');
    await expect(cause.locator('[data-cause-from]')).toHaveValue(/^05:\d\d$/);
    await expect(cause.locator('[data-cause-to]')).toHaveValue(/^0[89]:\d\d$/);
    // A text box, as the approved prototype has it: the time is typed.
    expect(await cause.locator('[data-cause-from]').evaluate((box) => [box.tagName, (box as HTMLInputElement).type])).toEqual(['INPUT', 'text']);
    await expect(cause.locator('[data-cause-zone]')).toHaveText('UTC');
    await expect(cause.locator('[data-cause-check]')).toHaveText('Check this time');
    await expect(title(cause)).toHaveCount(0);
    expect(asked).toHaveLength(0);
    await shot(page, `first-${tag}`);

    // Things stand out, in the engine's order: the first two, then the rest behind "Show 1 more".
    await check(cause, '07:35', '08:00');
    await expect(title(cause)).toContainText('3 things stand out');
    expect(JSON.parse(asked[0])).toEqual({ start: '2026-10-20T07:35:00.000Z', end: '2026-10-20T08:00:00.000Z' });
    await expect(cause).toContainText('Places to look, not proof.');
    await expect(cause.locator('[data-cause-lead]')).toHaveText('Earliest first.');
    await expect(cause.locator('[data-cause-check]')).toHaveText('Check again');
    const lead = cause.locator('[data-cause-list="lead"] > li');
    await expect(lead.locator('.inv-t')).toHaveText(['A crash file was saved', 'The processor was too busy']);
    // One time per finding, and the highest reading the answer lists.
    await expect(lead.nth(0).locator('.inv-n')).toHaveText('from 07:20');
    await expect(lead.nth(1).locator('.inv-n')).toHaveText('94% busy, from 07:40');
    await expect(lead.nth(1)).toContainText('Next: Open Busiest programs');
    await expect(lead.nth(0)).toContainText('Next: Give the crash file to the program’s owner.');
    await expect(lead.nth(0).getByRole('button', { name: 'Where are the logs?' })).toBeVisible();
    // The comparison is behind "?": the same length just before.
    await cause.locator('[data-cause-compare]').click();
    await expect(cause.locator('[data-cause-compared]')).toHaveText('Compared with 07:10 to 07:35, the same length just before.');
    // The charts of the usual causes are drawn without asking.
    await expect(charts.locator('.bbc-legend').first()).toContainText('Processor');
    await expect(cause.locator('[data-cause-fold="cannot"] > summary')).toHaveText('Cannot tell (16)');
    await expect(cause.locator('[data-cause-fold="ruled"] > summary')).toHaveText('Ruled out (1)');
    await title(cause).scrollIntoViewIfNeeded();
    await shot(page, `found-${tag}`);

    const more = cause.locator('[data-cause-more-toggle]');
    await expect(more).toHaveText('Show 1 more');
    await more.click();
    await expect(more).toHaveText('Show fewer');
    await expect(more).toHaveAttribute('aria-expanded', 'true');
    await expect(cause).toContainText('Also stood out, earliest first:');
    await expect(cause.locator('[data-cause-list="rest"] .inv-t')).toHaveText(['Queries blocked each other for good']);
    // The same findings stay first.
    await expect(lead.locator('.inv-t')).toHaveText(['A crash file was saved', 'The processor was too busy']);

    // Details: who was busiest, in plain text.
    await lead.nth(1).getByRole('button', { name: 'Details: The processor was too busy' }).click();
    await expect(cause.locator('[data-cause-more="hostCpu"]')).toContainText('The web server (w3wp) was the busiest program.');
    await expect(lead.nth(1).getByRole('button', { name: 'Hide details: The processor was too busy' })).toHaveAttribute('aria-expanded', 'true');
    await lead.nth(1).scrollIntoViewIfNeeded();
    await shot(page, `details-${tag}`);

    // Marks: on the finding's own chart, with how many; on a phone the marked chart comes into view.
    await lead.nth(1).getByRole('button', { name: 'Chart: The processor was too busy' }).click();
    const onchart = charts.locator('[data-bbc-onchart]');
    await expect(onchart).toContainText('Marked: 1 reading.');
    await expect(onchart).not.toContainText('The processor');
    await expect(onchart).toBeInViewport();
    // The marks line sits on the finding's own chart: inside the chart's box, not above all the charts.
    const [lineBox, chartBox] = [await onchart.boundingBox(), await charts.locator('.bbc-canvas').boundingBox()];
    expect(lineBox!.y).toBeGreaterThanOrEqual(chartBox!.y);
    await expect(cause.locator('[data-cause-finding="hostCpu"]')).toHaveClass(/\bon\b/);
    await shot(page, `marks-${tag}`);
    await expect(onchart.getByRole('button', { name: 'Clear marks' })).toHaveCount(phone ? 1 : 0);
    await clearMarks(charts, cause, 'hostCpu');
    await expect(onchart).toHaveCount(0);
    await expect(cause.locator('[data-cause-chart="hostCpu"]')).toBeFocused();
    await expect(cause.locator('[data-cause-chart="hostCpu"]')).toBeInViewport();

    // "Open Busiest programs" has a way back, and the answer is still there.
    await cause.locator('[data-cause-programs]').click();
    await charts.locator('[data-bbc-cause-back]').click();
    await expect(title(cause)).toContainText('3 things stand out');

    // Nothing recorded is HTML or a link.
    await expect(cause.locator('a, img')).toHaveCount(0);
    await noSideways(page);

    // A new range that no longer holds the checked time clears the answer and names the time.
    await charts.getByRole('button', { name: 'Last 15 min', exact: true }).click();
    await expect(cause.locator('[data-cause-cleared]')).toHaveText('07:35 to 08:00 is outside this range, so its answer was cleared.');
    await expect(title(cause)).toHaveCount(0);
    await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
    await cause.scrollIntoViewIfNeeded();
    await shot(page, `cleared-${tag}`);
    // A range that still holds it keeps it.
    await charts.getByRole('button', { name: 'Last 6 hours', exact: true }).click();
    await check(cause, '07:35', '08:00');
    await expect(title(cause)).toContainText('3 things stand out');
    await charts.getByRole('button', { name: 'Last 24 hours', exact: true }).click();
    await expect(title(cause)).toContainText('3 things stand out');
    await expect(cause.locator('[data-cause-cleared]')).toHaveCount(0);
  });

  test(`BL-1178: nothing stands out never says all is fine, and SQL Server not recorded is said above the findings, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const { cause } = await openCause(page, 'web-c');
    await check(cause, '07:35', '08:00');
    await expect(title(cause)).toContainText('Nothing stands out');
    await expect(title(cause)).toContainText('07:35 to 08:00');
    await expect(cause).not.toContainText(/all (is )?fine|healthy|no problem/i);
    await expect(cause).not.toContainText('Places to look, not proof.');
    const quiet = cause.locator('[data-cause-note="quiet"]');
    await expect(quiet).toContainText('2 of 20 checks were read in full and showed nothing. 18 cannot tell.');
    await expect(quiet.getByRole('button', { name: 'Use the whole range shown' })).toBeVisible();
    // Another server: the page offers no What to record button there.
    const sql = cause.locator('[data-cause-note="sql-off"]');
    await expect(sql).toHaveText('SQL Server not recorded.');
    await expect(sql.locator('button')).toHaveCount(0);
    // The cannot tell count is always visible; each row has a short reason and the engine's full reason as its tooltip.
    const fold = cause.locator('[data-cause-fold="cannot"]');
    await expect(fold.locator('> summary')).toHaveText('Cannot tell (18)');
    await fold.locator('> summary').click();
    await expect(fold.locator('li')).toHaveCount(18);
    await expect(fold.locator('[data-cause-check-id="redis"]')).toHaveText('–Redis: Not recorded: off, or not on this server.');
    await expect(fold.locator('[data-cause-check-id="crashDump"]')).toContainText('Crash files: No crash file was recorded. There may be one.');
    await expect(fold.locator('[data-cause-check-id="redis"] div')).toHaveAttribute('title', /Redis was not recorded in the incident window/);
    const ruled = cause.locator('[data-cause-fold="ruled"]');
    await expect(ruled.locator('> summary')).toHaveText('Ruled out (2)');
    await ruled.locator('> summary').click();
    await expect(ruled.locator('li')).toHaveText(['✓Processor: It stayed well below busy.', '✓Server changes: The hourly readings show no change.']);
    // Redis and MongoDB are never ruled out.
    await expect(ruled).not.toContainText(/Redis|MongoDB/);
    await title(cause).scrollIntoViewIfNeeded();
    await shot(page, `quiet-${tag}`);
    await noSideways(page);
    // The whole range shown is checked with one press; then the page says a longer range can be chosen above.
    await quiet.getByRole('button', { name: 'Use the whole range shown' }).click();
    await expect(title(cause)).toContainText(/05:00 to 08:59/);
    await expect(cause.locator('[data-cause-note="quiet"]')).toContainText('You can choose a longer time range above.');
    await expect(cause).toContainText('Pick only the slow part: a long time mixes separate problems.');
  });

  test(`BL-1178: clumsy input: From after To, an empty box, a time off the chart and a time too long send nothing, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    let asked = 0;
    page.on('request', (r) => { if (r.url().endsWith('/suspects')) asked++; });
    const { charts, cause } = await openCause(page, 'web-a');
    await check(cause, '07:35', '08:00');
    await expect(title(cause)).toContainText('3 things stand out');
    expect(asked).toBe(1);

    // From after To: the boxes keep what was picked, the error names the fix, and the earlier answer is not shown beside it.
    await check(cause, '08:00', '07:35');
    const error = cause.locator('#inv-err');
    await expect(error).toHaveText('From must be before To.');
    await expect(error).toHaveAttribute('role', 'alert');
    await expect(cause.locator('[data-cause-from]')).toHaveValue('08:00');
    await expect(cause.locator('[data-cause-from]')).toHaveAttribute('aria-invalid', 'true');
    await expect(title(cause)).toHaveCount(0);
    await expect(cause.locator('[data-cause-finding]')).toHaveCount(0);
    await cause.locator('[data-cause-form]').scrollIntoViewIfNeeded();
    await shot(page, `order-${tag}`);
    expect(asked).toBe(1);
    await cause.getByRole('button', { name: 'Swap them' }).click();
    await expect(title(cause)).toContainText('3 things stand out');
    await expect(cause.locator('[data-cause-from]')).toHaveValue('07:35');
    expect(asked).toBe(2);

    // An empty box.
    await cause.locator('[data-cause-to]').fill('');
    await cause.locator('[data-cause-check]').click();
    await expect(error).toHaveText('Enter both From and To.');
    await expect(title(cause)).toHaveCount(0);
    // Something that is not a time: the text stays in the box and the error says how to write one.
    await cause.locator('[data-cause-to]').fill('half past eight');
    await cause.locator('[data-cause-check]').click();
    await expect(error).toHaveText('Write a time like 14:05.');
    await expect(cause.locator('[data-cause-to]')).toHaveValue('half past eight');
    expect(asked).toBe(2);
    // A time that is not on the chart.
    await setTime(cause, 'to', '08:00');
    await setTime(cause, 'from', '01:00');
    await cause.locator('[data-cause-check]').click();
    await expect(error).toHaveText('That time is not on the chart. Choose a longer time range first.');
    expect(asked).toBe(2);

    // Too long: a range of two days is not sent; one button picks the last 24 hours and both boxes show the day.
    await charts.locator('[data-bbc-custom]').click();
    const from = charts.locator('[data-bbc-range-from] input').first();
    await from.fill('2026-10-18');
    await from.blur();
    await charts.locator('[data-bbc-range-show]').click();
    // The checked time still fits the longer range, so it is kept with its boxes.
    await expect(cause.locator('#inv-err')).toHaveCount(0);
    // A range of two days: the boxes say the day.
    await expect(cause.locator('[data-cause-from]')).toHaveValue(/^\d{1,2} Oct \d\d:\d\d$/);
    await expect(cause.locator('[data-cause-form]')).toHaveClass(/\bdated\b/);
    await cause.locator('[data-cause-from]').fill('18 Oct 07:35');
    await cause.locator('[data-cause-to]').fill('20 Oct 08:00');
    await cause.locator('[data-cause-check]').click();
    const tooLong = cause.locator('[data-cause-toolong]');
    await expect(tooLong).toContainText('This time is too long to check. Choose 24 hours or less.');
    await expect(tooLong).toHaveAttribute('role', 'alert');
    expect(asked).toBe(2);
    await tooLong.scrollIntoViewIfNeeded();
    await shot(page, `toolong-${tag}`);
    await tooLong.getByRole('button', { name: 'Use the last 24 hours' }).click();
    await expect(title(cause)).toBeVisible();
    expect(asked).toBe(3);
    await expect(charts.getByRole('button', { name: 'Last 24 hours', exact: true })).toHaveAttribute('aria-pressed', 'true');
    // The demo recording is four hours of one day, so its last 24 hours are on one day and the boxes hold times only (the day is
    // shown when the range covers two days, as a few lines above).
    await expect(cause.locator('[data-cause-from]')).toHaveValue(/^05:\d\d$/);
    await expect(cause.locator('[data-cause-to]')).toHaveValue(/^0[89]:\d\d$/);
    await expect(cause.locator('[data-cause-form]')).not.toHaveClass(/\bdated\b/);
    await noSideways(page);
  });

  test(`BL-1178: reading says it is working and Stop keeps the times; a failed read is tried again with the same time, ${at}`, async ({ page, allow }) => {
    allow(/suspects|Failed to load resource|ERR_FAILED/, 'this test stops one read and makes the next one fail');
    await page.setViewportSize(size);
    await theme(page, scheme);
    const bodies: string[] = [];
    let release: () => void = () => {};
    let mode: 'hang' | 'fail' | 'pass' = 'hang';
    await page.route(SUSPECTS, async (route) => {
      bodies.push(route.request().postData() ?? '');
      if (mode === 'hang') { await new Promise<void>((done) => { release = done; }); await route.abort().catch(() => {}); return; }
      if (mode === 'fail') { await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'The recording could not be read.' }) }); return; }
      await route.continue();
    });
    const { cause } = await openCause(page, 'web-a');
    await check(cause, '07:35', '08:00');
    const loading = cause.locator('[data-cause-loading]');
    await expect(loading).toHaveText('Checking 20 usual causes…');
    await expect(loading).toHaveAttribute('role', 'status');
    await shot(page, `reading-${tag}`);
    await cause.getByRole('button', { name: 'Stop', exact: true }).click();
    release();
    await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
    await expect(cause.locator('[data-cause-from]')).toHaveValue('07:35');
    await expect(cause.locator('[data-cause-to]')).toHaveValue('08:00');
    await expect(title(cause)).toHaveCount(0);

    mode = 'fail';
    await cause.locator('[data-cause-check]').click();
    const failed = cause.locator('[data-cause-failed]');
    await expect(failed).toContainText('The recording could not be read.');
    await expect(failed).toHaveAttribute('role', 'alert');
    await expect(cause).toContainText('If it fails again, check that the server is on.');
    await failed.scrollIntoViewIfNeeded();
    await shot(page, `failed-${tag}`);
    mode = 'pass';
    await failed.getByRole('button', { name: 'Try again' }).click();
    await expect(title(cause)).toContainText('3 things stand out');
    // The same time was asked each time.
    expect(new Set(bodies).size).toBe(1);
    expect(bodies).toHaveLength(3);
  });

  test(`BL-1178: a part that could not be read is said, and nothing is ruled out from it, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const { cause } = await openCause(page, 'web-f');
    await check(cause, '08:30', '08:59');
    await expect(title(cause)).toContainText('Nothing stands out');
    const note = cause.locator('[data-cause-note="partial"]');
    await expect(note).toContainText('Part was unreadable.');
    await expect(note.getByRole('button', { name: 'Try again' })).toBeVisible();
    await expect(cause.locator('[data-cause-fold="ruled"]')).toHaveCount(0);
    await expect(cause.locator('[data-cause-note="quiet"]')).toContainText('0 of 20 checks were read in full and showed nothing. 20 cannot tell.');
    const fold = cause.locator('[data-cause-fold="cannot"]');
    await fold.locator('> summary').click();
    await expect(fold.locator('[data-cause-check-id="hostCpu"]')).toContainText('Processor: Part was unreadable.');
    await title(cause).scrollIntoViewIfNeeded();
    await shot(page, `partial-${tag}`);
    await note.getByRole('button', { name: 'Try again' }).click();
    await expect(title(cause)).toContainText('Nothing stands out');
  });

  test(`BL-1178: changed answer: SQL off on this PC, no permission, each reason in plain words, a cut list of readings and a stopped recorder, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    const by = (a: Answer, id: string) => a.suspects.find((s) => s.id === id)!;
    const sqlChecks = ['sqlBlocking', 'sqlPlanChange', 'sqlQueryCost', 'sqlDeadlock'];

    // SQL Server not recorded on this PC: the app's own What to record is beside the line. A switched-off part and a server that
    // did not answer have their own words, and a code this page does not know shows the engine's sentence.
    await changeAnswer(page, (a) => {
      for (const id of sqlChecks) cannot(by(a, id), id === 'sqlBlocking' ? 'disabled' : 'no_data');
      cannot(by(a, 'redis'), 'service_unavailable');
      cannot(by(a, 'mongo'), 'no_comparison');
      cannot(by(a, 'hostMemory'), 'stale');
      cannot(by(a, 'network'), 'a_code_from_later');
      by(a, 'network').why = 'A reason this page has no words for.';
    });
    const { charts, cause } = await openCause(page, 'web-a');
    await check(cause, '07:35', '08:00');
    await expect(title(cause)).toContainText('2 things stand out');
    const off = cause.locator('[data-cause-note="sql-off"]');
    await expect(off).toContainText('SQL Server not recorded.');
    await expect(off.getByRole('button', { name: 'What to record' })).toBeVisible();
    const fold = cause.locator('[data-cause-fold="cannot"]');
    await fold.locator('> summary').click();
    await expect(fold.locator('[data-cause-check-id="sqlBlocking"]')).toContainText('Held-up database work: Switched off.');
    await expect(fold.locator('[data-cause-check-id="redis"]')).toContainText('Redis: That server did not answer.');
    await expect(fold.locator('[data-cause-check-id="mongo"]')).toContainText('MongoDB: No earlier recording to compare with.');
    await expect(fold.locator('[data-cause-check-id="hostMemory"]')).toContainText('Memory: The recording stops before the end.');
    await expect(fold.locator('[data-cause-check-id="hostDisk"]')).toContainText('Disks: Raised a little, not clearly.');
    await expect(fold.locator('[data-cause-check-id="network"]')).toContainText('Network: A reason this page has no words for.');
    await title(cause).scrollIntoViewIfNeeded();
    await shot(page, `sql-off-${tag}`);

    // No permission for SQL: who to ask, above the findings; and a list of readings the engine cut says how many of how many.
    await changeAnswer(page, (a) => {
      for (const id of sqlChecks) cannot(by(a, id), 'insufficient_permissions');
      const cpu = by(a, 'hostCpu');
      const first = Date.parse(cpu.firstSeen!);
      cpu.evidence = [91, 97, 93, 96, 99, 94, 92, 98].map((v, i) => ({ t: new Date(first + i * 60_000).toISOString(), collection: 'processes', key: 'w3wp', say: `Highest processor reading: ${v}% of the whole machine.` }));
      cpu.evidenceTotal = 18;
      cpu.evidenceCut = true;
    });
    await cause.locator('[data-cause-check]').click();
    await expect(cause.locator('[data-cause-note="sql-locked"]')).toHaveText('SQL: ask an administrator.');
    await expect(cause.locator('[data-cause-note="sql-off"]')).toHaveCount(0);
    await cause.locator('[data-cause-fold="cannot"] > summary').click();
    await expect(cause.locator('[data-cause-check-id="sqlQueryCost"]')).toContainText('Costly queries: Needs an administrator.');
    const cpu = cause.locator('[data-cause-finding="hostCpu"]');
    await expect(cpu.locator('.inv-n')).toHaveText('99% busy, from 07:40');
    await cpu.locator('[data-cause-details="hostCpu"]').click();
    await expect(cpu.locator('.bars li')).toHaveCount(8);
    await expect(cpu).toContainText('The first and the highest, 8 of 18 readings.');
    await cpu.locator('[data-cause-chart="hostCpu"]').click();
    await expect(charts.locator('[data-bbc-onchart]')).toContainText('Marked: 8 of 18, first and highest.');
    await shot(page, `marks-cut-${tag}`);
    await clearMarks(charts, cause, 'hostCpu');
    await cause.locator('[data-cause-note="sql-locked"]').scrollIntoViewIfNeeded();
    await shot(page, `sql-locked-${tag}`);

    // A stopped recorder: no finding and no "nothing stands out"; one button goes to the hour of the last reading, one to Blackbox status.
    await changeAnswer(page, (a) => { a.state.state = 'stopped'; for (const s of a.suspects) cannot(s, 'no_data'); });
    await cause.locator('[data-cause-check]').click();
    await expect(title(cause)).toContainText('Nothing was recorded then');
    await expect(cause.locator('[data-cause-finding]')).toHaveCount(0);
    await expect(cause.locator('[data-cause-note="quiet"]')).toHaveCount(0);
    // Nothing at all was recorded then, so the line about SQL Server is not shown beside it.
    await expect(cause.locator('[data-cause-note="sql-off"]')).toHaveCount(0);
    const stopped = cause.locator('[data-cause-note="stopped"]');
    await expect(stopped).toContainText('The recorder was stopped. Last reading: 08:59.');
    await expect(stopped).toContainText('To record again, press Start recording in Blackbox status.');
    await expect(stopped.getByRole('button', { name: 'Open Blackbox status' })).toBeVisible();
    await cause.locator('[data-cause-fold="cannot"] > summary').click();
    await expect(cause.locator('[data-cause-fold="cannot"] li')).toHaveText(['–All 20 checks: The recorder was not running.']);
    await title(cause).scrollIntoViewIfNeeded();
    await shot(page, `stopped-${tag}`);
    await stopped.getByRole('button', { name: 'Go to the last reading' }).click();
    // Third review (P1): the checked time now holds the last reading (08:59), so something was recorded in it. The page no longer
    // says that nothing was (this line expected "Nothing was recorded then" before), nor that the recorder was not running.
    await expect(title(cause)).toContainText('Nothing stands out');
    await expect(cause).not.toContainText('Nothing was recorded then');
    await expect(cause).not.toContainText('The recorder was not running.');
    await expect(cause.locator('[data-cause-from]')).toHaveValue('08:30');
    // The checked time now holds the last reading, so the button is gone.
    await expect(cause.locator('[data-cause-note="stopped"]').getByRole('button', { name: 'Go to the last reading' })).toHaveCount(0);
    await noSideways(page);
    // Open Blackbox status closes the charts and shows the status window, where Open charts and Server details are.
    await cause.locator('[data-cause-status-open]').click();
    await expect(page.locator('dialog.bbc[open]')).toHaveCount(0);
    const status = page.locator('dialog.bb-status-pop[open]');
    await expect(status.getByRole('button', { name: 'Server details', exact: true })).toBeVisible();
    await expect(status.locator('[data-act="open-charts"]').first()).toBeVisible();
  });

  test(`BL-1178: changed answer: "Where are the logs?" opens Server details with the files list open, and Back to Charts returns to the finding, ${at}`, async ({ page }) => {
    await page.setViewportSize(size);
    await theme(page, scheme);
    // web-c has a files list and, in the demo, no website finding: the route's answer gets one.
    await changeAnswer(page, (a) => {
      const web = a.suspects.find((s) => s.id === 'webRequests')!;
      const t = '2026-10-20T07:41:00Z';
      Object.assign(web, { verdict: 'named', reason: undefined, key: 'orders.example.com', firstSeen: t, evidenceTotal: 2, evidenceCut: false, evidence: [
        { t, collection: 'iisLog', key: 'orders.example.com', say: "The slowest twentieth of the site's requests took up to 7.9 s or longer." },
        { t: '2026-10-20T07:44:00Z', collection: 'iisLog', key: 'orders.example.com', say: "The slowest twentieth of the site's requests took up to 6.1 s or longer." }
      ] });
      a.suspects = [web, ...a.suspects.filter((s) => s !== web)];
    });
    const { charts, cause } = await openCause(page, 'web-c');
    await check(cause, '07:35', '08:00');
    await expect(title(cause)).toContainText('1 thing stands out');
    const web = cause.locator('[data-cause-finding="webRequests"]');
    await expect(web.locator('.inv-t')).toHaveText('Web requests were slow');
    await expect(web.locator('.inv-n')).toHaveText('5 in 100 took 7.9 s, from 07:41');
    const door = web.getByRole('button', { name: 'Where are the logs?' });
    await expect(web).toContainText('Next: Where are the logs?');
    await web.locator('[data-cause-details="webRequests"]').click();
    await expect(web).toContainText('Slowest website: orders.example.com.');
    await expect(web.locator('.bars li')).toHaveCount(2);
    await web.scrollIntoViewIfNeeded();
    await shot(page, `web-finding-${tag}`);
    // The screen asks for the last 24 hours of the PC's own clock; the demo recording ends at the demo's pinned time.
    await page.clock.setFixedTime(new Date(Date.parse(DEMO_NOW) + 60_000));
    await door.click();
    const details = page.getByRole('dialog', { name: 'Server details' });
    await expect(details.locator('.sd-body')).toHaveAttribute('aria-busy', 'false');
    const files = details.locator('details.sd-files');
    await expect(files).toHaveAttribute('open', '');
    await expect(files.getByText('Unravis never opens these files.')).toBeVisible();
    await expect(files.locator('> ul.sd-paths > li strong').first()).toHaveText('Web server error log');
    await expect(files.locator('a')).toHaveCount(0);
    await files.scrollIntoViewIfNeeded();
    await shot(page, `logs-from-finding-${tag}`);
    // Esc closes Server details only; the charts and the answer stay.
    await page.keyboard.press('Escape');
    await expect(details).toHaveCount(0);
    await expect(charts).toBeVisible();
    await expect(door).toBeFocused();
    await door.click();
    await page.getByRole('dialog', { name: 'Server details' }).getByRole('button', { name: 'Back to Charts' }).click();
    await expect(page.getByRole('dialog', { name: 'Server details' })).toHaveCount(0);
    await expect(title(cause)).toContainText('1 thing stands out');
    await expect(door).toBeFocused();
  });
}

test('BL-1178: dragging across a chart checks that time, and a recorded file name stays plain text', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { charts, cause } = await openCause(page, 'web-a');
  await expect(charts.locator('.bbc-main')).toHaveClass(/\binv\b/);
  // The grid of the first chart: the axis runs from the first reading (05:00:00) to the last (08:59:45).
  const box = (await charts.locator('.bbc-canvas').boundingBox())!;
  const lo = Date.parse('2026-10-20T05:00:00Z'), hi = Date.parse('2026-10-20T08:59:45Z');
  const x = (iso: string) => box.x + 86 + (Date.parse(iso) - lo) / (hi - lo) * (box.width - 86 - 24);
  await page.mouse.move(x('2026-10-20T08:10:00Z'), box.y + 90);
  await page.mouse.down();
  await page.mouse.move(x('2026-10-20T08:20:00Z'), box.y + 100, { steps: 4 });
  await expect(charts.locator('.bbc-band')).toBeVisible();
  await page.mouse.move(x('2026-10-20T08:30:00Z'), box.y + 100, { steps: 4 });
  await page.mouse.up();
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await expect(title(cause)).toContainText(/things? stands? out/);
  await expect(cause.locator('[data-cause-from]')).toHaveValue(/^08:\d\d$/);
  const minute = Number((await cause.locator('[data-cause-from]').inputValue()).slice(3));
  expect(Math.abs(minute - 10)).toBeLessThanOrEqual(2);
  // The crash file of that time has a hostile name: it is printed as text, in the card's details.
  const crash = cause.locator('[data-cause-finding="crashDump"]');
  await crash.locator('[data-cause-details="crashDump"]').click();
  // The file's name is in Details (owner decision D3d, contract DEV-2): the name only, as text. Nothing of it becomes an element.
  await expect(crash).toContainText('A memory dump file was written.');
  await expect(crash.locator('[data-cause-file]')).toHaveText('Crash file: <img src=x onerror=alert(1)>.dmp');
  await expect(crash.locator('[data-cause-file] *')).toHaveCount(0);
  await expect(charts.locator('img')).toHaveCount(0);
  await expect(cause.locator('a')).toHaveCount(0);
  // The disks were named from Windows events, not from a number.
  const disk = cause.locator('[data-cause-finding="hostDisk"]');
  await expect(disk.locator('.inv-n')).toContainText('Windows recorded stalls');
  await disk.locator('[data-cause-details="hostDisk"]').click();
  await expect(disk).toContainText('Windows event 129 (Storage driver), 4 times.');
  await expect(disk).not.toContainText('moved the most data');
});

test('BL-1178: Last 7 days on a short recording checks from the first reading and says so; a crash finding names its file', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  // The demo recording is four hours long (05:00 to 08:59), so "Last 7 days" starts at its first reading.
  const { cause } = await openCause(page, 'web-a', 'Last 7 days');
  await expect(cause.locator('[data-cause-from]')).toHaveValue('05:00');
  await expect(cause.locator('[data-cause-coverage]')).toHaveCount(0);
  const asked: string[] = [];
  page.on('request', (r) => { if (r.url().endsWith('/suspects')) asked.push(r.postData() ?? ''); });
  await cause.locator('[data-cause-check]').click();
  await expect(title(cause)).toBeVisible();
  // Owner decision D3c (contract DEV-1): one plain sentence says what was really checked.
  const to = await cause.locator('[data-cause-to]').inputValue();
  await expect(cause.locator('[data-cause-coverage]')).toHaveText('The recording starts at 05:00, so this check covers 05:00 to ' + to + '.');
  expect(JSON.parse(asked[0]).start).toBe('2026-10-20T05:00:00.000Z');
  // A time the person picks inside the recording is checked as it is, with no such sentence.
  await check(cause, '07:35', '08:00');
  await expect(title(cause)).toContainText('3 things stand out');
  await expect(cause.locator('[data-cause-coverage]')).toHaveCount(0);
  // Owner decision D3d (contract DEV-2): the crash file's name, from the recording, as plain text.
  const crash = cause.locator('[data-cause-finding="crashDump"]');
  await crash.locator('[data-cause-details="crashDump"]').click();
  await expect(crash.locator('[data-cause-file]')).toHaveText('Crash file: w3wp.exe.4412.dmp');
  await expect(cause.locator('a')).toHaveCount(0);
});

test('BL-1178: the first check works by keyboard alone', async ({ page }) => {
  const { charts, cause } = await openCause(page, 'web-a', 'Last hour');
  await charts.locator('[data-bbc-tab="cause"]').focus();
  await expect(charts.locator('[data-bbc-tab="cause"]')).toHaveAttribute('aria-pressed', 'true');
  // Tab from the tabs goes through the two boxes to the button.
  for (let i = 0; i < 12 && !(await cause.locator('[data-cause-check]').evaluate((b) => b === document.activeElement)); i++) await page.keyboard.press('Tab');
  await expect(cause.locator('[data-cause-check]')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(title(cause)).toBeVisible();
  // The result takes the focus, so it is read out.
  await expect(cause.locator('#inv-h')).toBeFocused();
});

// Review findings of 27 Dec 2026 (F3, F6, F11, F12, F13): each test failed before its fix.
test('BL-1178: a check never changes the counters the person ticked', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { charts, cause } = await openCause(page, 'web-a');
  // The person's own pick on the Counters tab: one counter, so one chart.
  await charts.locator('[data-bbc-tab="counters"]').click();
  await charts.locator('[data-bbc-clear]').click();
  const boxes = charts.locator('.bbc-side label.bbc-pick input[type="checkbox"]:not([data-testid])');
  await boxes.nth(3).check();
  const ticked = () => boxes.evaluateAll((list) => list.map((box, i) => ((box as HTMLInputElement).checked ? i : -1)).filter((i) => i >= 0));
  expect(await ticked()).toEqual([3]);
  await expect(charts.locator('.bbc-legend')).toHaveCount(1);
  const saved = () => page.evaluate(() => JSON.stringify(Object.entries(localStorage).filter(([, v]) => /"keys":/.test(v)).map(([, v]) => JSON.parse(v).keys)));
  const before = await saved();
  expect(JSON.parse(before)[0]).toHaveLength(1);
  // Find the cause draws its own charts (processor, disk, web and the findings').
  await charts.locator('[data-bbc-tab="cause"]').click();
  await check(cause, '07:35', '08:00');
  await expect(title(cause)).toContainText('3 things stand out');
  await expect(charts.locator('.bbc-legend').first()).toContainText('Processor');
  expect(await charts.locator('.bbc-legend').count()).toBeGreaterThan(1);
  await cause.locator('[data-cause-chart="hostCpu"]').click();
  await expect(charts.locator('[data-bbc-onchart]')).toContainText('Marked: 1 reading.');
  // The saved picks are as the person left them, and the Counters tab draws them again.
  expect(await saved()).toBe(before);
  await charts.locator('[data-bbc-tab="counters"]').click();
  expect(await ticked()).toEqual([3]);
  await expect(charts.locator('.bbc-legend')).toHaveCount(1);
  expect(await saved()).toBe(before);
});

test('BL-1178: a result does not take the focus from a box being typed in, and a wrong time stops the read that is running', async ({ page, allow }) => {
  allow(/suspects|Failed to load resource|ERR_FAILED|ERR_ABORTED/, 'this test stops a read by typing a wrong time');
  await page.setViewportSize({ width: 1440, height: 900 });
  let release: () => void = () => {};
  let held = 0;
  const failed: string[] = [];
  page.on('requestfailed', (r) => { if (r.url().endsWith('/suspects')) failed.push(r.failure()?.errorText ?? ''); });
  await page.route(SUSPECTS, async (route) => {
    held += 1;
    await new Promise<void>((done) => { release = done; });
    await route.continue().catch(() => {});
  });
  const { cause } = await openCause(page, 'web-a');
  await check(cause, '07:35', '08:00');
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  // The person goes on typing another time while the check reads; its result does not move the focus or the text.
  const from = cause.locator('[data-cause-from]');
  await from.click();
  await from.fill('07:4');
  release();
  await expect(title(cause)).toContainText('3 things stand out');
  await expect(from).toBeFocused();
  await expect(from).toHaveValue('07:4');
  // The answer is the one of the time that was asked, not of what the box says now: its title names that time, and a screen
  // reader is told that it came, because the focus stayed in the box.
  await expect(cause.locator('[data-cause-when]')).toHaveText('07:35 to 08:00');
  await expect(cause.locator('xpath=following-sibling::*[@data-cause-said]')).toHaveText('3 things stand out, 07:35 to 08:00.');
  await expect(cause.locator('xpath=following-sibling::*[@data-cause-said]')).toHaveAttribute('aria-live', 'polite');
  await page.keyboard.type('0');
  await expect(from).toHaveValue('07:40');

  // A wrong time while a check reads: the page shows only what is wrong (no "Checking…", no Stop), so the read is stopped.
  await cause.locator('[data-cause-check]').click();
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  expect(held).toBe(2);
  await from.fill('half past two');
  await cause.locator('[data-cause-check]').click();
  await expect(cause.locator('#inv-err')).toHaveText('Write a time like 14:05.');
  await expect(cause.locator('[data-cause-stop]')).toHaveCount(0);
  await expect.poll(() => failed.length).toBe(1);
  release();
  await expect(title(cause)).toHaveCount(0);
  // Put right, the time is checked as usual.
  await from.fill('07:35');
  await cause.locator('[data-cause-check]').click();
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  release();
  await expect(title(cause)).toContainText('3 things stand out');
  expect(held).toBe(3);
  // Asked and answered with nothing typed between: the boxes say the checked time, so the title is as approved (no time of its own),
  // the heading has the focus and nothing more is said.
  await expect(cause.locator('[data-cause-when]')).toHaveCount(0);
  await expect(cause.locator('#inv-h')).toBeFocused();
  await expect(cause.locator('xpath=following-sibling::*[@data-cause-said]')).toHaveText('');
});

// Second review of 27 Dec 2026 (R4, R5, R8, R9): each test failed before its fix.
test('BL-1178: a result never takes the focus in a panel opened while the check reads, or from a button outside the panel', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  let release: () => void = () => {};
  await page.route(SUSPECTS, async (route) => {
    await new Promise<void>((done) => { release = done; });
    await route.continue().catch(() => {});
  });
  const { charts, cause } = await openCause(page, 'web-a');
  const said = charts.locator('[data-cause-said]');
  await check(cause, '07:35', '08:00');
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  // Another tab and back while the check reads, then into a box (not one keystroke yet): the result leaves the focus there.
  await charts.locator('[data-bbc-tab="processes"]').click();
  await charts.locator('[data-bbc-tab="cause"]').click();
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  const to = cause.locator('[data-cause-to]');
  await to.click();
  release();
  await expect(title(cause)).toContainText('3 things stand out');
  await expect(to).toBeFocused();
  await expect(said).toHaveText('3 things stand out, 07:35 to 08:00.');
  // The same on a button of the panel the person moved to by keyboard.
  await cause.locator('[data-cause-check]').click();
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  await expect(said).toHaveText('');
  await cause.locator('[data-cause-stop]').focus();
  await page.keyboard.press('Shift+Tab');
  const at = await page.evaluate(() => document.activeElement?.getAttribute('data-cause-check'));
  expect(at).not.toBeNull();
  await page.keyboard.press('Shift+Tab');
  await expect(to).toBeFocused();
  release();
  await expect(title(cause)).toContainText('3 things stand out');
  await expect(to).toBeFocused();
  await expect(said).toHaveText('3 things stand out, 07:35 to 08:00.');

  // A drag starts a check from wherever the focus is. On a range button (outside the panel) it stays there.
  const range = charts.getByRole('button', { name: 'Last 6 hours', exact: true });
  await range.focus();
  const box = (await charts.locator('.bbc-canvas').boundingBox())!;
  await page.mouse.move(box.x + 300, box.y + 90);
  await page.mouse.down();
  await page.mouse.move(box.x + 500, box.y + 100, { steps: 4 });
  await page.mouse.up();
  await expect(cause.locator('[data-cause-loading]')).toBeVisible();
  await expect(range).toBeFocused();
  release();
  await expect(title(cause)).toBeVisible();
  await expect(range).toBeFocused();
  await expect(said).toContainText(' to ');
  // Stop leaves the focus nowhere (its button is gone): the heading takes it, and nothing is said twice.
  await cause.locator('[data-cause-check]').click();
  await cause.locator('[data-cause-stop]').click();
  await expect(cause.locator('#inv-h')).toBeFocused();
  await expect(said).toHaveText('');
  release();
});

test('BL-1178: a drag checks nothing once Find the cause was left by keyboard, or after Escape', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { charts, cause } = await openCause(page, 'web-a');
  const asked: string[] = [];
  page.on('request', (r) => { if (r.url().endsWith('/suspects')) asked.push(r.postData() ?? ''); });
  const box = (await charts.locator('.bbc-canvas').boundingBox())!;
  const drag = async () => {
    await page.mouse.move(box.x + 300, box.y + 90);
    await page.mouse.down();
    await page.mouse.move(box.x + 500, box.y + 100, { steps: 4 });
    await expect(charts.locator('.bbc-band')).toBeVisible();
  };
  // The focus is on the Counters tab; the button of the mouse is held on the chart, and Enter opens that tab.
  await charts.locator('[data-bbc-tab="counters"]').focus();
  await drag();
  await page.keyboard.press('Enter');
  await expect(charts.locator('[data-bbc-tab="counters"]')).toHaveAttribute('aria-pressed', 'true');
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await page.mouse.move(box.x + 600, box.y + 100, { steps: 2 });
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await page.mouse.up();
  await charts.locator('[data-bbc-tab="cause"]').click();
  await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
  expect(asked).toHaveLength(0);
  // The same for another view chosen by keyboard while the button is held.
  await charts.getByRole('button', { name: 'What happened', exact: true }).focus();
  await drag();
  await page.keyboard.press('Enter');
  await skipTour(page);
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await page.mouse.up();
  await charts.getByRole('button', { name: 'Charts', exact: true }).click();
  await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
  expect(asked).toHaveLength(0);
  // Escape ends the drag and leaves the window open.
  await expect(charts.locator('canvas').first()).toBeVisible();
  await drag();
  await page.keyboard.press('Escape');
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await expect(charts).toBeVisible();
  await page.mouse.up();
  await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
  expect(asked).toHaveLength(0);
  // BL-1620: the left button let go while the right one is held ends the drag too, and checks nothing.
  await drag();
  await page.mouse.down({ button: 'right' });
  await page.mouse.up();
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await page.mouse.up({ button: 'right' });
  expect(asked).toHaveLength(0);
  // The next drag works as usual.
  await drag();
  await page.mouse.up();
  await expect(title(cause)).toBeVisible();
  expect(asked).toHaveLength(1);
});

test('BL-1178: a drag the browser takes away ends without a check, and leaves no band on the chart', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { charts, cause } = await openCause(page, 'web-a');
  const asked: string[] = [];
  page.on('request', (r) => { if (r.url().endsWith('/suspects')) asked.push(r.postData() ?? ''); });
  const box = (await charts.locator('.bbc-canvas').boundingBox())!;
  // The drag belongs to the pointer that started it (its id is read from its own press).
  await page.evaluate(() => window.addEventListener('pointerdown', (e) => { (window as unknown as { dragPointer: number }).dragPointer = e.pointerId; }, { capture: true, once: true }));
  await page.mouse.move(box.x + 300, box.y + 90);
  await page.mouse.down();
  await page.mouse.move(box.x + 500, box.y + 100, { steps: 4 });
  await expect(charts.locator('.bbc-band')).toBeVisible();
  // Another pointer (a pen lifted, a second finger) that is cancelled, let go or pressed on the chart does not end this drag.
  const other = await page.evaluate(({ x, y }) => {
    const mine = (window as unknown as { dragPointer: number }).dragPointer;
    const pen = { bubbles: true, pointerId: mine + 7, pointerType: 'pen', clientX: x, clientY: y, button: 0, buttons: 1 };
    window.dispatchEvent(new PointerEvent('pointercancel', pen));
    window.dispatchEvent(new PointerEvent('pointerup', { ...pen, buttons: 0 }));
    document.elementFromPoint(x, y)!.dispatchEvent(new PointerEvent('pointerdown', { ...pen, clientX: x + 5 }));
    window.dispatchEvent(new PointerEvent('pointermove', { ...pen, clientX: x + 90 }));
    return mine;
  }, { x: box.x + 340, y: box.y + 95 });
  // The band is still the first pointer's, from where it was pressed to where it is (the browser hands moves over once per frame).
  await expect.poll(async () => Math.round((await charts.locator('.bbc-band').boundingBox())?.width ?? 0)).toBe(200);
  expect(asked).toHaveLength(0);
  await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
  await page.evaluate((id) => window.dispatchEvent(new PointerEvent('pointercancel', { bubbles: true, pointerId: id })), other);
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  // Letting go afterwards checks nothing, and moving draws no band: the drag is over.
  await page.mouse.move(box.x + 600, box.y + 100, { steps: 2 });
  await expect(charts.locator('.bbc-band')).toHaveCount(0);
  await page.mouse.up();
  await expect(cause.getByRole('heading', { name: 'When was it slow?' })).toBeVisible();
  expect(asked).toHaveLength(0);
  // The next drag works as usual.
  await page.mouse.move(box.x + 300, box.y + 90);
  await page.mouse.down();
  await page.mouse.move(box.x + 500, box.y + 100, { steps: 4 });
  await page.mouse.up();
  await expect(title(cause)).toBeVisible();
  expect(asked).toHaveLength(1);
});

test('BL-1178: changed answer: a recorder that stopped part way through the checked time is not said to have recorded nothing', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const SQL = ['sqlBlocking', 'sqlPlanChange', 'sqlQueryCost', 'sqlDeadlock'];
  await changeAnswer(page, (a) => { for (const s of a.suspects) cannot(s, SQL.includes(s.id) ? 'no_data' : 'stale'); a.links = []; });
  const { cause } = await openCause(page, 'web-a');
  // The demo's last reading (08:59) is after the checked time, so readings exist in it.
  await check(cause, '07:35', '08:00');
  await expect(title(cause)).toContainText('Nothing stands out');
  await expect(cause).not.toContainText('The recorder was not running.');
  await cause.locator('[data-cause-fold="cannot"] > summary').click();
  await expect(cause.locator('[data-cause-check-id="hostCpu"]')).toContainText('Processor: The recording stops before the end.');
  // With no reading of anything, the page says so, as approved.
  await changeAnswer(page, (a) => { for (const s of a.suspects) cannot(s, 'no_data'); a.links = []; });
  await cause.locator('[data-cause-check]').click();
  await expect(title(cause)).toContainText('Nothing was recorded then');
  await expect(cause.locator('[data-cause-fold="cannot"]')).toContainText('All 20 checks: The recorder was not running.');
  // Second review (R3): the same answer with a part of the recording unread. The readings may be in that part, so the page says the
  // part was unreadable and does not say the recorder was not running.
  await changeAnswer(page, (a) => { for (const s of a.suspects) cannot(s, 'no_data'); a.links = []; a.read.dropped = ['bb-20261020-07.ndjson']; });
  await cause.locator('[data-cause-check]').click();
  await expect(cause.locator('[data-cause-note="partial"]')).toContainText('Part was unreadable.');
  await expect(title(cause)).toContainText('Nothing stands out');
  await expect(cause).not.toContainText('The recorder was not running.');
  await expect(cause).not.toContainText('Nothing was recorded then');
  await cause.locator('[data-cause-fold="cannot"] > summary').click();
  await expect(cause.locator('[data-cause-check-id="hostCpu"]')).toContainText('Processor: Not recorded: off, or not on this server.');
});

// Third review of 27 Dec 2026 (P1): failed before its fix (a result stood under boxes that said another time, without its own time).
test('BL-1178: a result names the time it checked as soon as the boxes say another time, and no longer when they say it again', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { cause } = await openCause(page, 'web-a');
  const from = cause.locator('[data-cause-from]'), to = cause.locator('[data-cause-to]'), when = cause.locator('[data-cause-when]');
  await check(cause, '07:35', '08:00');
  await expect(title(cause)).toContainText('3 things stand out');
  // Asked and answered: the boxes say the checked time, so the title is as approved (no time of its own).
  await expect(when).toHaveCount(0);
  // The person types another time and has not checked it yet: the findings stay, and say which time they are for (the answer's).
  await to.fill('07:50');
  await expect(when).toHaveText('07:35 to 08:00');
  await expect(title(cause)).toContainText('3 things stand out');
  await expect(cause.locator('[data-cause-list="lead"] > li')).toHaveCount(2);
  await to.fill('08:00');
  await expect(when).toHaveCount(0);
  await from.fill('07:4');
  await expect(when).toHaveText('07:35 to 08:00');
  await from.fill('07:40');
  await expect(when).toHaveText('07:35 to 08:00');
  // Checked: the result is the one of the boxes again, and nothing of the earlier time is left.
  await cause.locator('[data-cause-check]').click();
  await expect(from).toHaveValue('07:40');
  await expect(title(cause)).not.toContainText('07:35');
  await expect(cause.locator('[data-cause-title]')).toBeVisible();
  // "Nothing stands out" always names its time, and keeps naming the answer's (never the boxes') while another time is typed.
  await changeAnswer(page, (a) => { for (const s of a.suspects) if (s.verdict === 'named') { s.verdict = 'ruled_out'; s.evidence = []; s.evidenceTotal = 0; delete s.firstSeen; } });
  await check(cause, '07:35', '08:00');
  await expect(title(cause)).toContainText('Nothing stands out');
  await expect(when).toHaveText('07:35 to 08:00');
  await to.fill('07:50');
  await expect(when).toHaveText('07:35 to 08:00');
});

// covers: data-cause-swap, data-cause-door, data-cause-retry, data-cause-last24, data-cause-golast, data-cause-whole
// (the tests above press those by their names; the two below are pressed here by their own attribute)
test('BL-1178, BL-1620: What to record beside "SQL Server not recorded" opens the recorder list, and See Windows events opens What happened', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const by = (a: Answer, id: string) => a.suspects.find((s) => s.id === id)!;
  await changeAnswer(page, (a) => {
    for (const id of ['sqlBlocking', 'sqlPlanChange', 'sqlQueryCost', 'sqlDeadlock']) cannot(by(a, id), 'no_data');
    // The app pool finding borrows the processor finding's time and readings: only its button is under test here.
    const cpu = by(a, 'hostCpu');
    const pool = by(a, 'appPool');
    Object.assign(pool, { verdict: cpu.verdict, firstSeen: cpu.firstSeen, evidence: cpu.evidence, evidenceTotal: cpu.evidenceTotal, evidenceCut: cpu.evidenceCut, key: 'ShopPool' });
    delete pool.reason;
  });
  let { charts, cause } = await openCause(page, 'web-a');
  await check(cause, '07:35', '08:00');
  await cause.locator('[data-cause-more-toggle]').click();
  await cause.locator('[data-cause-details="appPool"]').click();
  await cause.locator('[data-cause-events]').click();
  await expect(charts.locator('[data-bbc-view="happened"]')).toHaveAttribute('aria-pressed', 'true');

  await page.locator('.tour').getByRole('button', { name: 'Skip tour' }).click();
  await charts.locator('[data-bbc-view="charts"]').click();
  cause = charts.locator('[data-bbc-cause]');
  await expect(cause.locator('[data-cause-note="sql-off"]')).toContainText('SQL Server not recorded.');
  await cause.locator('[data-cause-record]').click();
  await expect(page.locator('dialog.bbc[open]')).toHaveCount(0);
  await expect(page.locator('[data-record-pick="recorder"] [data-record-picker="recorder"] details.cap-list')).toHaveJSProperty('open', true);
});

test('BL-1620: changed answer: a log with no new line and a log that was not found each say their own sentence', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const by = (a: Answer, id: string) => a.suspects.find((s) => s.id === id)!;
  await changeAnswer(page, (a) => {
    cannot(by(a, 'redis'), 'no_new_lines');
    cannot(by(a, 'mongo'), 'log_missing');
  });
  const { cause } = await openCause(page, 'web-a');
  await check(cause, '07:35', '08:00');
  const fold = cause.locator('[data-cause-fold="cannot"]');
  await fold.locator('> summary').click();
  await expect(fold.locator('[data-cause-check-id="redis"]')).toContainText('Redis: Nothing new was written.');
  await expect(fold.locator('[data-cause-check-id="mongo"]')).toContainText('MongoDB: The log was not found.');
});

// The demo has no recording that names the four newest checks, so the route's answer is changed for each of the three verdicts.
test('BL-1178: changed answer: the four newest checks read in plain words, named, ruled out and cannot tell', async ({ page }) => {
  const newest = [
    { id: 'webRoutes', key: 'orders.example.com GET /api/orders/{id}', title: 'One page or call was slow or failing', area: 'Web pages and calls', next: 'Ask the team that owns the app.', more: 'Page or call: orders.example.com GET /api/orders/{id}.', out: 'No page or call was often slow or failing.' },
    { id: 'dotnetGC', key: 'w3wp', title: 'An app spent its time tidying memory', area: '.NET memory', next: 'Ask the team that owns the app.', more: 'It was w3wp.', out: 'Apps spent little time on it.' },
    { id: 'sqlMemory', key: '', title: 'Database work waited for memory', area: 'Database memory', next: 'Ask your database admin.', more: '', out: 'No request waited for memory.' },
    { id: 'dbLogs', key: '', title: 'Redis or MongoDB reported trouble', area: 'Redis and MongoDB logs', next: 'Read that log on the server.', more: '', out: 'The logs showed none of that.' }
  ];
  const ids = newest.map((n) => n.id);
  let verdict = 'named';
  await changeAnswer(page, (a) => {
    const t = '2026-10-20T07:41:00Z';
    for (const n of newest) {
      const s = a.suspects.find((x) => x.id === n.id)!;
      if (verdict === 'cannot_tell') cannot(s, 'no_data');
      else if (verdict === 'ruled_out') Object.assign(s, { verdict, reason: undefined, evidence: [], evidenceTotal: 0, firstSeen: undefined });
      else Object.assign(s, { verdict, reason: undefined, key: n.key || undefined, firstSeen: t, evidenceTotal: 1, evidenceCut: false, evidence: [{ t, collection: 'iisLog', key: n.key || undefined, say: 'Recorded for this test.' }] });
    }
    a.suspects = [...a.suspects.filter((s) => ids.includes(s.id)), ...a.suspects.filter((s) => !ids.includes(s.id))];
  });
  const { cause } = await openCause(page, 'web-c');

  await check(cause, '07:35', '08:00');
  await expect(title(cause)).toContainText('4 things stand out');
  await cause.getByRole('button', { name: 'Show 2 more' }).click();
  for (const n of newest) {
    const card = cause.locator(`[data-cause-finding="${n.id}"]`);
    await expect(card.locator('.inv-t')).toHaveText(n.title);
    await expect(card).toContainText('Next: ' + n.next);
    await card.locator(`[data-cause-details="${n.id}"]`).click();
    if (n.more) await expect(card).toContainText(n.more);
    await card.scrollIntoViewIfNeeded();
    await shot(page, `newest-named-${n.id}`);
  }

  for (const [next, fold] of [['ruled_out', 'ruled'], ['cannot_tell', 'cannot']] as const) {
    verdict = next;
    await cause.locator('[data-cause-check]').click();
    await expect(title(cause)).toContainText('Nothing stands out');
    const list = cause.locator(`[data-cause-fold="${fold}"]`);
    await expect(list).toBeVisible();
    if (!await list.evaluate((d) => (d as HTMLDetailsElement).open)) await list.locator('summary').click();
    for (const n of newest) await expect(list.locator('li').filter({ hasText: n.area + ':' })).toContainText(n.area + ': ' + (next === 'ruled_out' ? n.out : 'Not recorded: off, or not on this server.'));
    await list.scrollIntoViewIfNeeded();
    await shot(page, `newest-${fold}`);
  }
});
