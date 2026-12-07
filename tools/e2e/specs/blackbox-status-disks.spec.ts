import { test, expect, type Page } from '../support/fixtures';
import { openArea, openStatus } from '../support/bbStatus';

// FID-22: "Which drives to watch" on the Disk space screen of this PC (web-a). Every control of the picker is clicked and what a person sees
// afterwards is checked: the box opens, a path is tested, added, removed, saved or discarded, and the "recorder too old" state offers Update.
// The drives route (GET and POST /api/blackbox/this-pc/disks, POST .../disks/test) is a small stand-in with the shapes of
// internal/server/blackbox_disks.go and blackbox_diskpath.go (the same shapes tools/prototypes/gates/blackbox-status/built-fixtures.mjs
// serves). Nothing reaches a real recorder, drive or share.
const SHARE = '\\\\fileserver\\backups';
const GB = 1e9;

interface Choice { mode: string; letters: string[]; shares: string[] }
interface DiskWorld {
  /** The saved choice, as the recorder would answer it. */
  choice: Choice;
  /** Whether the recorder knows the drive setting (false is the "recorder too old" state). */
  takes: boolean;
  /** Whether the recorder reports its own rows (then the Disk space card shows the per-drive list). */
  withStatus: boolean;
  /** Every save the page sent, as sent. */
  saves: Record<string, unknown>[];
  /** Every path test the page sent. */
  tests: Record<string, unknown>[];
  /** How many times the page asked the recorder to update. */
  updates: number;
}

const DRIVES = [
  { letter: 'C', label: 'Windows', type: 'fixed', system: true, freeBytes: 319 * GB, totalBytes: 448 * GB, pickable: true },
  { letter: 'D', label: 'Recordings', type: 'fixed', system: false, freeBytes: 349 * GB, totalBytes: 550 * GB, pickable: true, recording: true }
];

async function stubDisks(page: Page, start: Partial<DiskWorld> = {}): Promise<DiskWorld> {
  const world: DiskWorld = { choice: { mode: 'recording', letters: [], shares: [] }, takes: true, withStatus: false, saves: [], tests: [], updates: 0, ...start };
  const rowsOf = () => {
    const rows: Record<string, unknown>[] = DRIVES.map((d) => ({
      letter: d.letter, type: 'fixed', label: d.label, ...(d.recording ? { recording: true } : {}), state: 'ok',
      freePercent: Math.floor((d.freeBytes / d.totalBytes) * 1000) / 10, freeBytes: d.freeBytes, totalBytes: d.totalBytes, lastGoodAt: '2026-12-03T12:16:00Z'
    }));
    for (const path of world.choice.shares) rows.push({ path, type: 'share', state: 'ok', freePercent: 43, freeBytes: 1580 * GB, totalBytes: 3600 * GB, lastGoodAt: '2026-12-03T12:16:00Z' });
    return { mode: 'all', rows };
  };
  // The card's list on the Open status screen carries the same rows in the item's facts.
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch().catch(() => null);
    const json = await res?.json().catch(() => null);
    if (!res || !json) return;
    if (world.withStatus) for (const item of json.items ?? []) if (item.thisPc) item.facts = { ...(item.facts ?? {}), disks: rowsOf() };
    await route.fulfill({ response: res, json });
  });
  await page.route(/\/api\/blackbox\/this-pc\/disks(\?.*)?$/, async (route) => {
    const req = route.request();
    if (req.method() === 'POST') {
      const body = req.postDataJSON() as Choice;
      world.saves.push(body);
      world.choice = { mode: body.mode, letters: [...body.letters], shares: [...body.shares] };
      await route.fulfill({ json: { ok: true, restarted: true, wrote: true, changed: true, saved: true, after: world.choice, recordingDrive: 'D', watching: 1 + world.choice.shares.length } });
      return;
    }
    if (req.method() !== 'GET') return route.fallback();
    await route.fulfill({ json: {
      saved: true, selection: world.choice, recordingDrive: 'D', recorderTakesIt: world.takes,
      ...(world.takes ? {} : { tooOld: 'This recorder is too old to choose which drives to watch. Update it first.' }),
      drives: DRIVES, ...(world.withStatus ? { disks: rowsOf() } : {})
    } });
  });
  await page.route(/\/api\/blackbox\/this-pc\/disks\/test(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() as { path: string };
    world.tests.push(body);
    await route.fulfill({ json: { path: body.path, type: 'share', state: 'ok', freePercent: 43.9, freeBytes: 1580 * GB, totalBytes: 3600 * GB, checkedAt: '2026-12-03T12:16:00Z' } });
  });
  // "Update the recorder": the recorder then knows the setting, so the next read of the drives route says it takes it.
  await page.route(/\/api\/blackbox\/this-pc\/[^?]*update[^?]*(\?.*)?$/i, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    world.updates += 1;
    world.takes = true;
    await route.fulfill({ json: { ok: true, restarted: true, updated: true } });
  });
  return world;
}

/** Opens the Disk space screen of this PC and the "Which drives to watch" box (by the Watch other drives too button). */
async function openPicker(page: Page) {
  const pop = await openStatus(page, 'web-a');
  await openArea(pop, 'disk');
  const picker = pop.locator('[data-disks-picker]');
  await expect(picker).toBeVisible();
  // dk-open: the button that opens the box.
  await pop.locator('[data-act="dk-open"]').first().click();
  await expect(picker).toHaveJSProperty('open', true);
  await expect(picker.locator('[data-dk-master]')).toBeVisible();
  return { pop, picker };
}

const bar = (picker: ReturnType<Page['locator']>) => picker.locator('[data-disks-bar]');

test.describe('Which drives to watch', () => {
  test('FID-22 BBDK-1 Watch other drives too opens the box and puts the focus on the all-drives tick', async ({ page }) => {
    await stubDisks(page);
    const pop = await openStatus(page, 'web-a');
    await openArea(pop, 'disk');
    const picker = pop.locator('[data-disks-picker]');
    await expect(picker).toHaveJSProperty('open', false);
    await pop.locator('.dk-watch [data-act="dk-open"]').click();
    await expect(picker).toHaveJSProperty('open', true);
    await expect(picker.locator('[data-dk-master]')).toBeFocused();
    await expect(bar(picker)).toHaveAttribute('data-dirty', '0');
  });

  test('FID-22 BBDK-2 Change what is watched, on the per-drive list, opens the same box', async ({ page }) => {
    await stubDisks(page, { withStatus: true });
    const pop = await openStatus(page, 'web-a');
    await openArea(pop, 'disk');
    const list = pop.locator('[data-disks-list]');
    await expect(list).toBeVisible();
    const picker = pop.locator('[data-disks-picker]');
    await expect(picker).toHaveJSProperty('open', false);
    await list.locator('[data-act="dk-open"]').click();
    await expect(picker).toHaveJSProperty('open', true);
    await expect(picker.locator('[data-dk-master]')).toBeFocused();
  });

  test('FID-22 BBDK-3 Add puts the typed path in the list as not saved yet, and a bad path says what is wrong', async ({ page }) => {
    const world = await stubDisks(page);
    const { picker } = await openPicker(page);
    const path = picker.locator('#dk-path');
    // A path that is not a path: a plain line, no row.
    await path.fill('backups');
    await picker.locator('[data-act="dk-add"]').click();
    await expect(picker.locator('#e-dk-path')).toBeVisible();
    await expect(picker.locator('#e-dk-path')).not.toHaveText('');
    await expect(picker.locator('[data-path-row]')).toHaveCount(0);
    // A real one: a row appears, the box empties, the bar asks to save, and nothing was sent.
    await path.fill(SHARE);
    await picker.locator('[data-act="dk-add"]').click();
    await expect(picker.locator('[data-path-row]')).toHaveCount(1);
    await expect(picker.locator('[data-path-row]').first()).toContainText('fileserver');
    await expect(path).toHaveValue('');
    await expect(picker.locator('[data-disks-result]')).toHaveClass(/good/);
    await expect(bar(picker)).toHaveAttribute('data-dirty', '1');
    expect(world.saves).toEqual([]);
  });

  test('FID-22 BBDK-4 Test asks the recorder about the typed path and says the answer in a plain line', async ({ page }) => {
    const world = await stubDisks(page);
    const { picker } = await openPicker(page);
    await picker.locator('#dk-path').fill(SHARE);
    await picker.locator('[data-act="dk-test"]').click();
    await expect.poll(() => world.tests).toEqual([{ path: SHARE }]);
    const result = picker.locator('[data-disks-result]');
    await expect(result).toHaveClass(/good/);
    await expect(result).not.toHaveText('');
    // A test never adds the path.
    await expect(picker.locator('[data-path-row]')).toHaveCount(0);
    await expect(bar(picker)).toHaveAttribute('data-dirty', '0');
  });

  test('FID-22 BBDK-5 Save sends the whole choice, and the bar goes back to clean with a saved line', async ({ page }) => {
    const world = await stubDisks(page);
    const { picker } = await openPicker(page);
    await picker.locator('#dk-path').fill(SHARE);
    await picker.locator('[data-act="dk-add"]').click();
    await expect(bar(picker)).toHaveAttribute('data-dirty', '1');
    await picker.locator('[data-act="dk-save"]').click();
    await expect.poll(() => world.saves.length).toBe(1);
    expect(world.saves[0]).toMatchObject({ shares: [SHARE] });
    await expect(bar(picker)).toHaveAttribute('data-dirty', '0');
    await expect(picker.locator('[data-act="dk-save"]')).toHaveCount(0);
    await expect(picker.locator('#dk-status')).not.toHaveText('');
    await expect(picker.locator('[data-path-row]')).toHaveCount(1);
    await expect(picker.locator('[data-path-row] .tag.warn')).toHaveCount(0);
  });

  test('FID-22 BBDK-6 Discard throws the added path away and sends nothing', async ({ page }) => {
    const world = await stubDisks(page);
    const { picker } = await openPicker(page);
    await picker.locator('#dk-path').fill(SHARE);
    await picker.locator('[data-act="dk-add"]').click();
    await expect(picker.locator('[data-path-row]')).toHaveCount(1);
    await picker.locator('[data-act="dk-discard"]').click();
    await expect(picker.locator('[data-path-row]')).toHaveCount(0);
    await expect(bar(picker)).toHaveAttribute('data-dirty', '0');
    await expect(picker.locator('#dk-status')).not.toHaveText('');
    expect(world.saves).toEqual([]);
  });

  test('FID-22 BBDK-7 Remove takes a saved path out of the list, and Save then sends the list without it', async ({ page }) => {
    const world = await stubDisks(page, { choice: { mode: 'recording', letters: [], shares: [SHARE] } });
    const { picker } = await openPicker(page);
    await expect(picker.locator('[data-path-row]')).toHaveCount(1);
    await picker.locator('[data-act="dk-remove"]').click();
    await expect(picker.locator('[data-path-row]')).toHaveCount(0);
    await expect(picker.locator('[data-disks-result]')).toHaveClass(/good/);
    await expect(bar(picker)).toHaveAttribute('data-dirty', '1');
    expect(world.saves).toEqual([]);
    await picker.locator('[data-act="dk-save"]').click();
    await expect.poll(() => world.saves.length).toBe(1);
    expect(world.saves[0]).toMatchObject({ shares: [] });
    await expect(bar(picker)).toHaveAttribute('data-dirty', '0');
  });

  test('FID-22 BBDK-8 A recorder that is too old says so, offers Update, and takes the choice after it', async ({ page }) => {
    const world = await stubDisks(page, { takes: false });
    const { picker } = await openPicker(page);
    const old = picker.locator('[data-disks-too-old]');
    await expect(old).toBeVisible();
    await expect(old).toContainText('too old');
    // Nothing can be chosen until it is updated.
    await expect(picker.locator('[data-dk-master]')).toBeDisabled();
    await expect(picker.locator('#dk-path')).toBeDisabled();
    await old.locator('[data-act="dk-update"]').click();
    await expect.poll(() => world.updates).toBe(1);
    await expect(old).toHaveCount(0);
    await expect(picker.locator('[data-dk-master]')).toBeEnabled();
    await expect(picker.locator('#dk-path')).toBeEnabled();
  });
});
