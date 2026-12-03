// BBFLOW-1 to BBFLOW-18: the Blackbox screens say the same thing in every place.
//   BBFLOW-1   One name rule: the Place wizard, the Add form and the case card give the same message and the same dash offer.
//   BBFLOW-2   The case card starts with the name this-pc and saves it.
//   BBFLOW-3   One label ("Name"), one noun ("Blackbox") and one shared hint in the Place wizard, the Add form and the case card.
//   BBFLOW-4   The case tiles and Blackbox cards say what each one is for.
//   BBFLOW-5   MongoDB is never written as a bare "Mongo" on the Place wizard and the Add form.
//   BBFLOW-7   Every status chip starts with a capital letter, and the word is MongoDB.
//   BBFLOW-9   A case reads one Blackbox, and the card says so and offers to switch.
//   BBFLOW-10  The footer says where an added recorder is saved.
//   BBFLOW-16  The "Zip file built" screen gives the numbered plain steps and says the read key is printed once, on that server.
//   BBFLOW-17  The SQL figures step of the Place wizard no longer says "nothing to choose" while a starting point is offered.
//   BBFLOW-18  The status headline says which databases need a fix.
// MOCK: the status tests (BBFLOW-7, BBFLOW-18) pass GET /api/blackbox through with SQL Server failing and the MongoDB part fine,
// because the demo has no failing database. The add test (BBFLOW-2) answers POST /api/blackbox with a name only, so the demo list is left as it was.
// MOCK: the zip test (BBFLOW-16) answers POST /api/blackbox/validate with {"ok":true} and POST /api/blackbox/pack with a tiny empty zip
// (200, application/zip, a Content-Disposition attachment: the shape bbPack in internal/server/blackbox.go sends), because the real build needs a folder on the D drive
// and runs on Windows only (bb-add.spec.ts BB-17 and BB-17a build the real zip there). Only the screen the app shows once the zip arrives is under test here.
// The BBFLOW-3, 5 and 17 tests run against the demo app with nothing stubbed.
import { test, expect, type Page } from '../support/fixtures';
import { goHome, openCase } from '../support/ui';

const OPEN = 'Checkout slowdown, 17 October';
const SPACE = 'No spaces. Use a dash instead.';
const pop = (page: Page) => page.locator('dialog.pop[open]');

async function openDrawer(page: Page) {
  await page.getByRole('button', { name: 'Blackbox', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  return dialog;
}

async function openCaseCard(page: Page) {
  await goHome(page);
  await openCase(page, OPEN);
  await page.getByRole('tab', { name: 'Add data', exact: true }).click();
  const panel = page.getByRole('tabpanel');
  await panel.getByRole('button', { name: /^Blackbox/ }).click();
  await expect(panel.getByRole('heading', { name: 'Blackbox' })).toBeVisible();
  return panel;
}

test('BBFLOW-1: the Place wizard, the Add form and the case card give the same message and offer the same dashed name', async ({ page }) => {
  // The Place wizard.
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  const wizardName = pop(page).getByLabel('Name', { exact: true });
  await wizardName.fill('bad name');
  await expect(pop(page).getByText(SPACE)).toBeVisible();
  await expect(pop(page).getByTestId('name-suggest')).toHaveText('Use bad-name?');
  await pop(page).getByTestId('name-suggest').click();
  await expect(wizardName).toHaveValue('bad-name');
  await expect(pop(page).getByText(SPACE)).toHaveCount(0);
  // A server machine id with a dot and an underscore can be turned into a name too.
  await wizardName.fill('web_01.example.com');
  await expect(pop(page).getByTestId('name-suggest')).toHaveText('Use web-01-example-com?');

  // The Add form.
  await page.reload();
  const drawer = await openDrawer(page);
  await drawer.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  const addName = drawer.getByLabel('Name', { exact: true });
  await addName.fill('bad name');
  await expect(drawer.getByText(SPACE)).toBeVisible();
  await expect(drawer.getByTestId('name-suggest')).toHaveText('Use bad-name?');
  await drawer.getByTestId('name-suggest').click();
  await expect(addName).toHaveValue('bad-name');
  await expect(drawer.getByText('Leave it empty to use the name the Blackbox gives itself.')).toBeVisible();

  // The case card.
  await page.reload();
  const panel = await openCaseCard(page);
  const cardName = panel.getByLabel('Name', { exact: true });
  await cardName.fill('bad name');
  await expect(panel.getByText(SPACE)).toBeVisible();
  await expect(panel.getByTestId('name-suggest')).toHaveText('Use bad-name?');
  await cardName.fill('x'.repeat(70));
  await expect(cardName).toHaveValue('x'.repeat(63));
  // The same hint sits under the box in all three places.
  await expect(panel.getByText('Up to 63 characters. Letters, numbers and dashes. No spaces. Start with a letter or number.')).toBeVisible();
});

test('BBFLOW-2: the case card starts with the name this-pc and saves that name', async ({ page }) => {
  let sent: { name?: string; location?: string } | null = null;
  await page.route('**/api/blackbox', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    sent = route.request().postDataJSON();
    await route.fulfill({ status: 201, json: { name: sent?.name ?? '' } });
  });
  const panel = await openCaseCard(page);
  const name = panel.getByLabel('Name', { exact: true });
  await expect(name).toHaveValue('this-pc');
  await panel.getByRole('radio', { name: 'Another folder' }).check();
  await panel.getByLabel('Folder path', { exact: true }).fill(String.raw`D:\SecondBlackbox`);
  await panel.getByRole('button', { name: 'Add this recorder' }).click();
  await expect.poll(() => sent?.name).toBe('this-pc');
  await expect(page.getByText('this-pc').first()).toBeVisible();
});

test('BBFLOW-4: the case tiles say what each one is for', async ({ page }) => {
  await goHome(page);
  await openCase(page, OPEN);
  await page.getByRole('tab', { name: 'Add data', exact: true }).click();
  const panel = page.getByRole('tabpanel');
  for (const kind of [/^SQL Server/, /^Redis/, /^MongoDB/]) {
    await expect(panel.getByRole('button', { name: kind })).toContainText('The data you investigate');
  }
  await expect(panel.getByRole('button', { name: /^Blackbox/ })).toContainText('What the recorder collects');
  await expect(panel.getByRole('button', { name: /^Blackbox recorder/ })).toHaveCount(0);
});

test('BBFLOW-9: the case card says a case reads one Blackbox', async ({ page }) => {
  const panel = await openCaseCard(page);
  await expect(panel.getByTestId('bb-one-only')).toHaveText('A case reads one Blackbox. The case keeps only its name.');
});

test('BBFLOW-10: the footer says where an added recorder is saved', async ({ page }) => {
  await goHome(page);
  await openCase(page, OPEN);
  await page.getByRole('tab', { name: 'Add data', exact: true }).click();
  await expect(page.getByRole('tabpanel')).toContainText('Adding a recorder saves it in the Blackbox list for all cases. Cancelling this case does not remove it.');
});

/** The status of the demo recorder with the SQL Server part failing and the MongoDB part fine. */
async function statusWithSqlDenied(page: Page) {
  await page.route('**/api/blackbox', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const json = await res.json();
    json.thisPc = { ...json.thisPc, sqlInstalled: true, sqlRunning: true, redisState: 'denied', redisSay: '', redisHasCredential: true, mongoState: 'ok', mongoSay: '', mongoHasCredential: true };
    // SQL Server is the part that fails: the recorder signed in and was refused. This is a card the demo's own item can carry.
    for (const item of json.items) if (item.name === 'web-a') item.facts = { ...(item.facts ?? {}), sql: { enabled: true, state: 'denied', failures: 3 } };
    await route.fulfill({ response: res, json });
  });
  await page.reload();
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Open status: web-a' }).click();
  const region = dialog.getByRole('region', { name: 'web-a' });
  await expect(region).toBeVisible();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  return region;
}

test('BBFLOW-7: every status chip starts with a capital letter and the word is MongoDB', async ({ page }) => {
  const region = await statusWithSqlDenied(page);
  const words = await region.locator('[data-card] .bbs-word').allInnerTexts();
  expect(words.length).toBeGreaterThan(0);
  for (const w of words) expect(w, 'chip "' + w + '"').toMatch(/^[A-Z0-9]/);
  await expect(region.locator('[data-card="mongo"] strong')).toHaveText('MongoDB');
  const text = await region.innerText();
  expect(text, 'a bare "Mongo" is left in the status').not.toMatch(/\bMongo\b(?!DB)/);
});

test('BBFLOW-18: the status headline names the databases that need a fix', async ({ page }) => {
  const region = await statusWithSqlDenied(page);
  await expect(region.getByText(/^Recording\. \d+ of \d+ databases? needs? a fix: .*SQL Server/)).toBeVisible();
  await expect(region.getByText('Nothing to do. It is recording.')).toHaveCount(0);
});

const HINT = 'Up to 63 characters. Letters, numbers and dashes. No spaces. Start with a letter or number.';
const stepTitle = (page: Page) => pop(page).locator('h2').first();

/** Opens the Place wizard on its Name step. */
async function openPlace(page: Page) {
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await expect(stepTitle(page)).toHaveText('What do you call this Blackbox?');
  return dialog;
}

/** Types a name, goes on to Where and picks "On another server". */
async function toAnotherServer(page: Page, name: string) {
  await pop(page).getByLabel('Name', { exact: true }).fill(name);
  await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  await expect(stepTitle(page)).toHaveText('Where should it run?');
  await page.getByText('On another server', { exact: true }).click();
}

/** Presses Next until the step with this title shows. */
async function nextUntil(page: Page, title: string) {
  for (let i = 0; i < 9 && (await stepTitle(page).innerText()) !== title; i++) {
    await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  }
  await expect(stepTitle(page)).toHaveText(title);
}

test('BBFLOW-3: the Place wizard, the Add form and the case card all say Name, Blackbox and the same hint', async ({ page }) => {
  // The Place wizard: the label is Name, the noun is Blackbox, the hint is the shared one.
  await openPlace(page);
  await expect(stepTitle(page)).toContainText('Blackbox');
  await expect(pop(page).getByLabel('Name', { exact: true })).toBeVisible();
  await expect(pop(page).getByText(HINT, { exact: true })).toBeVisible();

  // The Add form: the same label and noun. Its hint line starts with the "leave it empty" note and ends with the same shared hint.
  await page.reload();
  const drawer = await openDrawer(page);
  await drawer.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  await expect(drawer.getByRole('heading', { name: 'Add a Blackbox' })).toBeVisible();
  await expect(drawer.getByLabel('Name', { exact: true })).toBeVisible();
  await expect(drawer.getByText(HINT)).toBeVisible();

  // The case card: the same label, the same noun (its heading) and the same hint.
  await page.reload();
  const panel = await openCaseCard(page);
  await expect(panel.getByRole('heading', { name: 'Blackbox' })).toBeVisible();
  await expect(panel.getByLabel('Name', { exact: true })).toBeVisible();
  await expect(panel.getByText(HINT, { exact: true })).toBeVisible();
  // No place calls the box "Recorder name", "Machine name" or "Title".
  for (const wrong of ['Recorder name', 'Blackbox name', 'Machine name', 'Title']) await expect(panel.getByLabel(wrong, { exact: true })).toHaveCount(0);
});

test('BBFLOW-5: MongoDB is written MongoDB, never a bare Mongo, on the Place wizard and the Add form', async ({ page }) => {
  const bare = /\bMongo\b(?!DB)/;
  // The Place wizard: every step on the way to Redis, which is where it says MongoDB is set up later.
  await openPlace(page);
  await toAnotherServer(page, 'bb-mongo-words');
  let sawMongoDB = false;
  for (let i = 0; i < 9; i++) {
    const title = (await stepTitle(page).innerText()).trim();
    const text = await pop(page).innerText();
    expect(text, 'step "' + title + '" has a bare "Mongo"').not.toMatch(bare);
    if (/MongoDB/.test(text)) sawMongoDB = true;
    if (title === 'Redis') break;
    await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  }
  expect(sawMongoDB, 'the wizard says MongoDB somewhere before Redis').toBe(true);

  // The Add form.
  await page.reload();
  const drawer = await openDrawer(page);
  await drawer.getByRole('button', { name: 'Add one by folder, share or address' }).click();
  await expect(drawer.getByRole('heading', { name: 'Add a Blackbox' })).toBeVisible();
  expect(await drawer.innerText(), 'the Add form has a bare "Mongo"').not.toMatch(bare);
});

test('BBFLOW-17: the SQL figures step says all figures are recorded and one thing is left to choose, never "nothing to choose"', async ({ page }) => {
  await openPlace(page);
  await toAnotherServer(page, 'bb-sql-words');
  await nextUntil(page, 'SQL Server figures');
  // The three starting points are offered, so the line must not say there is nothing to choose.
  await expect(pop(page).getByRole('group', { name: 'Starting point' }).getByRole('radio')).toHaveCount(3);
  await expect(pop(page).getByText(/^All \d+ figures are recorded on their own\. The only thing to choose is how far to look beyond them\.$/)).toBeVisible();
  expect(await pop(page).innerText()).not.toContain('There is nothing to choose here');
});

/** A zip with no files in it: the 22 bytes of an empty archive's end record. The app only keeps the bytes and offers them for download. */
const EMPTY_ZIP = Buffer.from('504b0506000000000000000000000000000000000000', 'hex');

test('BBFLOW-16: the Zip file built screen gives the numbered steps and says the read key is printed once, on that server', async ({ page }) => {
  // MOCK: the settings check and the build are answered here. The real build needs a folder on the D drive and runs on Windows only.
  await page.route('**/api/blackbox/validate', (route) => route.fulfill({ status: 200, json: { ok: true } }));
  let built: { name?: string; folder?: string } | null = null;
  await page.route('**/api/blackbox/pack', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    built = route.request().postDataJSON();
    await route.fulfill({
      status: 200,
      headers: { 'Content-Type': 'application/zip', 'Content-Disposition': 'attachment; filename=unravis-blackbox-bb-zip-steps.zip', 'Content-Length': String(EMPTY_ZIP.length), 'Cache-Control': 'no-store' },
      body: EMPTY_ZIP
    });
  });
  await openPlace(page);
  await toAnotherServer(page, 'bb-zip-steps');
  await nextUntil(page, 'Check it, then finish');
  const build = pop(page).getByRole('button', { name: 'Build the pack' });
  await expect(build).toBeEnabled();
  const [download] = await Promise.all([page.waitForEvent('download'), build.click()]);
  expect(download.suggestedFilename()).toBe('unravis-blackbox-bb-zip-steps.zip');
  expect(built?.name).toBe('bb-zip-steps');

  await expect(stepTitle(page)).toHaveText('Zip file built');
  await expect(pop(page).getByText('Your zip file is ready: unravis-blackbox-bb-zip-steps.zip')).toBeVisible();
  // The numbered plain steps, in order.
  const steps = pop(page).locator('ol.steps > li');
  await expect(steps).toHaveCount(4);
  await expect(steps.nth(0)).toHaveText('Copy the zip file to the other server and unzip it there.');
  await expect(steps.nth(1)).toContainText('right-click PowerShell');
  await expect(steps.nth(1)).toContainText('Run as administrator');
  await expect(steps.nth(1)).toContainText('.\\unravis-blackbox.exe install');
  await expect(steps.nth(2)).toContainText('Recordings will go to');
  await expect(steps.nth(3)).toContainText('The install prints the read key once, on that server.');
  const screen = await pop(page).innerText();
  expect(screen).not.toContain('install --');
  expect(page.url()).not.toContain('ubk-');
});
