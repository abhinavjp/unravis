// The What's new window (BL-1048): the headline is never cut, the badge and counter never wrap, the window keeps one height for the whole
// tour, a long slide scrolls inside itself with a cue, and the list view and its links read right.
//   WNW-01  A 25-word headline wraps in full: no ellipsis, nothing clipped.
//   WNW-02  The version badge and the counter stay on one line each.
//   WNW-03  One slide: no counter, no Back, and no empty gap between the bullets and the footer.
//   WNW-04  Three slides: the window height and the footer buttons do not move between slides.
//   WNW-05  A very long bullet and eight bullets scroll inside the slide, with the "Scroll for more" cue that goes at the end.
//   WNW-06  The footer link wording follows the number of versions; one version shows the newest five in the list.
//   WNW-07  "Open Update history (N older versions)" is a button that closes the window and opens Updates > Update history.
//   WNW-08  Loading shows a spinner and Got it; the empty state says what to do and its button opens Updates.
// The installed version and the notes are fed to the page by route (the demo is a development build with no real notes), so these tests
// do not depend on the notes shipped in web/public/releases/notes.json. The window is opened with the launch link.
import { test, expect, type Page } from '../support/fixtures';

type Note = { label?: string; text: string };
const release = (n: number, headline: string, highlights: Note[]) => ({ version: '0.1.0-rc.' + n, date: '2026-12-0' + (n % 9 + 1), headline, highlights, changes: [] });
const words = (n: number) => Array.from({ length: n }, (_, i) => 'word' + (i + 1)).join(' ');
const sentence = (n: number) => 'This change lets you ' + words(n) + ' and carry on with your work.';

/** Feeds the page an installed version and a notes file, sets the version "last read", and opens the window from the launch link. */
async function openWindow(page: Page, demo: { base: string; token: string }, o: { current: number; seen: number; releases: ReturnType<typeof release>[]; delayNotesMs?: number }) {
  await page.route('**/api/update/status*', (route) => route.fulfill({ json: { status: 'latest', current: '0.1.0-rc.' + o.current, latest: '0.1.0-rc.' + o.current, url: '' } }));
  await page.route('**/releases/notes.json*', async (route) => {
    if (o.delayNotesMs) await new Promise((done) => setTimeout(done, o.delayNotesMs));
    await route.fulfill({ json: { schema: 1, releases: o.releases } });
  });
  await page.addInitScript((seen) => { try { localStorage.setItem('unravis.whatsNewSeen', seen); } catch { /* ignore */ } }, '0.1.0-rc.' + o.seen);
  await page.goto('about:blank');
  await page.goto(demo.base + '/#t=' + demo.token + '&open=whatsnew');
  const box = page.getByTestId('whatsnew');
  await expect(box).toBeVisible();
  return box;
}

const one = (headline: string, notes: Note[]) => ({ current: 88, seen: 87, releases: [release(88, headline, notes), release(87, 'Older one', [{ text: 'Something older.' }])] });

test('BL-1048 WNW-01: a 25-word headline wraps in full, with no ellipsis and nothing clipped', async ({ page, demo }) => {
  const headline = words(25);
  const box = await openWindow(page, demo, one(headline, [{ text: 'A short note.' }]));
  const head = box.locator('.slide[aria-hidden="false"] .head');
  await expect(head).toHaveText(headline);
  const m = await head.evaluate((el) => { const c = getComputedStyle(el); return { overflow: c.textOverflow, wrap: c.whiteSpace, clipped: el.scrollHeight > el.clientHeight + 1, h: el.getBoundingClientRect().height, line: parseFloat(c.lineHeight) }; });
  expect(m.overflow).not.toBe('ellipsis');
  expect(m.wrap).not.toBe('nowrap');
  expect(m.clipped).toBe(false);
  expect(m.h).toBeGreaterThan(m.line * 1.5);
});

test('WNW-02: the version badge and the counter stay on one line', async ({ page, demo }) => {
  const box = await openWindow(page, demo, { current: 62, seen: 59, releases: [62, 61, 60].map((n) => release(n, 'Headline ' + n, [{ text: sentence(10) }])) });
  const tag = box.locator('.tag'), count = box.locator('.count');
  await expect(tag).toHaveText('New in rc.62');
  await expect(count).toHaveText('1 of 3');
  for (const el of [tag, count]) {
    const m = await el.evaluate((node) => { const c = getComputedStyle(node); return { h: node.getBoundingClientRect().height, line: parseFloat(c.fontSize) * 1.6, wrap: c.whiteSpace }; });
    expect(m.wrap).toBe('nowrap');
    expect(m.h).toBeLessThan(m.line + 10); // one line of text plus the badge padding
  }
  await box.getByTestId('whatsnew-next').click();
  await expect(tag).toHaveText('From rc.61');
});

test('WNW-03: one slide has no counter and no Back, and no empty gap above the footer', async ({ page, demo }) => {
  const box = await openWindow(page, demo, one('Mongo and Redis now record over encrypted connections', [{ label: 'Blackbox', text: sentence(6) }, { text: sentence(8) }]));
  await expect(box.locator('.count')).toHaveCount(0);
  await expect(box.getByRole('button', { name: 'Back', exact: true })).toHaveCount(0);
  const bottom = (await box.locator('.slide[aria-hidden="false"] ul').boundingBox())!;
  const footer = (await box.locator('footer').boundingBox())!;
  expect(footer.y - (bottom.y + bottom.height)).toBeLessThan(40);
  await expect(box.getByRole('button', { name: 'See earlier versions' })).toBeVisible();
});

test('WNW-04: the window height and the footer buttons do not move between the slides of a tour', async ({ page, demo }) => {
  const releases = [release(62, 'Short', [{ text: 'One short note.' }]), release(61, 'Medium', [{ text: sentence(20) }, { text: sentence(30) }, { text: sentence(30) }]), release(60, 'Tall', [1, 2, 3, 4, 5].map((i) => ({ text: sentence(40 + i) })))];
  const box = await openWindow(page, demo, { current: 62, seen: 59, releases });
  const next = box.getByTestId('whatsnew-next');
  const seen: { h: number; y: number; x: number }[] = [];
  for (let i = 0; i < 3; i++) {
    const frame = (await box.boundingBox())!;
    const button = (await box.locator('footer .primary-button').boundingBox())!;
    seen.push({ h: Math.round(frame.height), y: Math.round(button.y), x: Math.round(button.x) });
    if (i < 2) await next.click();
  }
  expect(new Set(seen.map((s) => s.h)).size).toBe(1);
  expect(new Set(seen.map((s) => s.y)).size).toBe(1);
  expect(new Set(seen.map((s) => s.x)).size).toBe(1);
  await expect(box.getByRole('button', { name: 'Back', exact: true })).toBeEnabled();
  const back = (await box.getByRole('button', { name: 'Back', exact: true }).boundingBox())!;
  await box.getByRole('button', { name: 'Back', exact: true }).click();
  expect(Math.round((await box.getByRole('button', { name: 'Back', exact: true }).boundingBox())!.y)).toBe(Math.round(back.y));
});

// The reader keeps at most 600 characters of a highlight, so a single long bullet only overflows in a short window.
for (const [name, height, notes] of [
  ['one very long bullet in a short window', 380, [{ text: Array.from({ length: 60 }, (_, i) => 'Sentence ' + i + ' says what changed.').join(' ') }]],
  ['eight bullets', 900, Array.from({ length: 8 }, (_, i) => ({ label: 'Area ' + (i + 1), text: sentence(70) }))]
] as const) {
  test('WNW-05: ' + name + ' scrolls inside the slide, with the "Scroll for more" cue that goes at the end', async ({ page, demo }) => {
    await page.setViewportSize({ width: 1440, height });
    const box = await openWindow(page, demo, one('A short headline', [...notes]));
    const frame = (await box.boundingBox())!;
    const viewport = page.viewportSize()!;
    expect(frame.height).toBeLessThanOrEqual(viewport.height * 0.9 + 1);
    const pane = box.locator('.slide[aria-hidden="false"] .txt');
    const cue = box.locator('.scroll-caption');
    await expect.poll(() => pane.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeGreaterThan(20);
    await expect(cue).toBeVisible();
    await expect(cue).toHaveText('Scroll for more');
    const style = await cue.evaluate((el) => ({ size: getComputedStyle(el).fontSize, color: getComputedStyle(el).color, text: getComputedStyle(el.closest('dialog')!).color }));
    expect(style.size).toBe('13px');
    expect(style.color).toBe(style.text);
    await expect(box.locator('.scroll-area.more-below')).toHaveCount(1);
    await expect(box.locator('.scroll-area.has-overflow')).toHaveCount(1);
    await pane.evaluate((el) => { el.scrollTop = el.scrollHeight; });
    await expect(cue).toBeHidden();
    await expect(box.locator('.scroll-area.more-below')).toHaveCount(0);
    const after = (await box.boundingBox())!;
    expect(Math.round(after.height)).toBe(Math.round(frame.height)); // the window itself did not grow or move
  });
}

test('WNW-06: the footer link wording follows the versions covered, and one version lists the newest five', async ({ page, demo }) => {
  const many = Array.from({ length: 9 }, (_, i) => release(88 - i, 'Headline ' + (88 - i), [{ text: sentence(8) }]));
  const box = await openWindow(page, demo, { current: 88, seen: 87, releases: many });
  await box.getByRole('button', { name: 'See earlier versions' }).click();
  await expect(box.getByRole('heading', { name: 'Changes in the last 5 versions' })).toBeVisible();
  await expect(box.getByTestId('whatsnew-list').locator('section')).toHaveCount(5);
  await expect(box.getByTestId('whatsnew-list').locator('section').first()).toContainText('rc.88');
  await expect(box.locator('.tag')).toBeHidden(); // no pill in the list
  await box.getByRole('button', { name: 'Back to the tour' }).click();
  await expect(box.getByRole('button', { name: 'See earlier versions' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();

  const several = await openWindow(page, demo, { current: 88, seen: 85, releases: many });
  await expect(several.getByRole('button', { name: 'See the full list' })).toBeVisible();
  await several.getByRole('button', { name: 'See the full list' }).click();
  await expect(several.getByRole('heading', { name: 'Changes in the last 3 versions' })).toBeVisible();
  await expect(several.getByTestId('whatsnew-list').locator('section')).toHaveCount(3);
});

test('WNW-07: "Open Update history" is a button that closes the window and opens Updates > Update history', async ({ page, demo }) => {
  const many = Array.from({ length: 9 }, (_, i) => release(88 - i, 'Headline ' + (88 - i), [{ text: sentence(8) }]));
  const box = await openWindow(page, demo, { current: 88, seen: 85, releases: many });
  await box.getByRole('button', { name: 'See the full list' }).click();
  const older = box.getByRole('button', { name: 'Open Update history (6 older versions)' });
  await expect(older).toBeVisible();
  await older.click();
  await expect(box).toBeHidden();
  await expect(page.getByRole('tab', { name: 'Update history' })).toHaveAttribute('aria-selected', 'true');
});

test('WNW-08: loading shows a quiet spinner and Got it; the empty state says what to do and opens Updates', async ({ page, demo }) => {
  const loading = await openWindow(page, demo, { ...one('x', [{ text: 'A note.' }]), delayNotesMs: 1500 });
  await expect(loading.getByRole('status')).toContainText('Reading the list');
  await expect(loading.locator('.spin')).toBeVisible();
  await expect(loading.getByRole('button', { name: 'Got it' })).toBeEnabled();
  await expect(loading.getByTestId('whatsnew-done')).toBeVisible({ timeout: 10_000 });
  await loading.getByTestId('whatsnew-done').click();
  await expect(loading).toBeHidden();

  // Notes that do not know the installed version: nothing to show.
  const empty = await openWindow(page, demo, { current: 99, seen: 98, releases: [release(5, 'Old', [{ text: 'Old note.' }])] });
  await expect(empty).toContainText('The notes for this version are not in this copy of Unravis.');
  await expect(empty).toContainText('Open Updates to read the release notes.');
  await empty.getByRole('button', { name: 'Open Updates' }).click();
  await expect(empty).toBeHidden();
  await expect(page.getByRole('dialog', { name: 'Updates' })).toBeVisible();
});
