// BBMX-2: the buttons of the create-a-case wizard that no other spec presses by their data-* hook: the Files card (each type card's Add button,
// Choose files, Choose a folder, Remove, Clear, Cancel, Add), the Computers block of the last step (Change and Done, Try again), the "Which
// computer wrote it?" choice (Save this computer, Cancel, Save the time zone, Read the list again), and the result table at the end of the run
// (Try again, Leave this file out, Add the computer and try again, Add all, Try the failed files again, Remove rejected files, Open the
// timeline, Open the case, Add more files). Each test starts from the start screen, reaches the control the way a person does, clicks it by its
// hook and checks what it did. The demo app keeps its computer list across the tests of this file, so each test sets the list it needs first.
import { test, expect, type Page } from '../support/fixtures';
import { goHome, filesTile } from '../support/ui';
import { putHostList, type ApiFn } from '../support/api';
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const FILES = join(__dirname, '..', 'fixtures', 'files');
const W3C = join(FILES, 'u_ex261020.log');
const HTTPERR = join(FILES, 'httperr1.log');
const W3C_TEXT = readFileSync(W3C, 'utf8');

/** An IIS web log written by `server`. The name goes into the lines too, so two files are never the same file. */
const iisFile = (name: string, server: string) => ({
  name, mimeType: 'text/plain', buffer: Buffer.from(W3C_TEXT.replace(/\bWEB-A\b/g, server).replace(/\/api\//g, '/api/' + name.replace(/\W/g, '')))
});

const putHosts = (api: ApiFn, labels: string[]) => putHostList(api, labels.map((label) => ({ label, role: 'iis', tz: 'UTC' })));
const labelsOf = async (api: ApiFn) => ((await api('GET', '/api/hosts')).json.hosts as Array<{ label: string }>).map((h) => h.label);
const row = (page: Page, name: string) => page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) });

async function openPanel(page: Page, title: string) {
  await goHome(page);
  await page.getByRole('button', { name: 'Create a new case' }).click();
  await expect(page.getByText('Nothing is saved until the last step.')).toBeVisible();
  await page.getByLabel('Case name').fill(title);
  await page.getByRole('button', { name: 'Next' }).click();
  await expect(page.getByRole('heading', { name: 'Choose what to look at' })).toBeVisible();
  await filesTile(page).click();
  await expect(page.getByRole('heading', { name: 'Add files', level: 5 })).toBeVisible();
}

/** A save of the computer list that fails, so the wizard cannot add the computers the files name and the run refuses those files. */
async function blockHostSaves(page: Page) {
  await page.route('**/api/hosts', (route) => (route.request().method() === 'PUT' ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"blocked for the test"}' }) : route.continue()));
}

/** Holds the files, goes to the last step, confirms the notice and makes the case. Answers the result table. */
async function createWith(page: Page, title: string, files: Array<{ name: string; mimeType: string; buffer: Buffer }>) {
  await openPanel(page, title);
  await page.getByLabel('Choose files to import').setInputFiles(files);
  await page.getByRole('button', { name: `Add ${files.length} ${files.length === 1 ? 'file' : 'files'}` }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('checkbox', { name: /I confirm (this file|these files)/ }).check();
  await page.getByRole('button', { name: 'Create case' }).click();
  const table = page.getByRole('table', { name: /result for each file/i });
  await expect(table).toBeVisible();
  return table;
}

test('BBMX-2s: the Files card adds through a type card and through Choose files, and Remove, Clear and Cancel each do their part', async ({ page }) => {
  await openPanel(page, 'QA BBMX2 Files Buttons');

  // A type card's own button opens the file picker, and what is picked there is counted on that card.
  const iisCard = page.locator('[data-file-card="iis"]');
  const cardPick = page.waitForEvent('filechooser');
  await iisCard.locator('[data-card-pick]').click();
  await (await cardPick).setFiles(W3C);
  await expect(page.locator('[data-card-count="iis"]')).toHaveText('1 file chosen');
  await expect(page.getByLabel('What u_ex261020.log is')).toHaveValue('iis-w3c');

  // Choose files at the foot of the card opens the general picker; its file is suggested by its name.
  const choose = page.locator('[data-files-choose]');
  await expect(choose).toHaveText('Choose files');
  const filePick = page.waitForEvent('filechooser');
  await choose.click();
  await (await filePick).setFiles(HTTPERR);
  await expect(page.getByLabel('What httperr1.log is')).toHaveValue('iis-httperr');

  // Remove takes that one row off the list; the other stays.
  await row(page, 'httperr1.log').locator('[data-remove-row]').click();
  await expect(row(page, 'httperr1.log')).toHaveCount(0);
  await expect(row(page, 'u_ex261020.log')).toHaveCount(1);

  // Clear empties the whole list and every card.
  const clear = page.locator('[data-files-clear]');
  await expect(clear).toHaveText('Clear');
  await clear.click();
  await expect(page.getByRole('table')).toHaveCount(0);
  await expect(page.locator('[data-card-count="iis"]')).toHaveText('No files chosen yet');

  // Cancel closes the card and goes back to the kinds to pick from.
  await page.locator('[data-cancel-files]').click();
  await expect(page.getByRole('heading', { name: 'What do you want to add?' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Add files', level: 5 })).toHaveCount(0);
});

test('BBMX-2t: Choose a folder lists the files of the folder, and Add puts them on the list of sources', async ({ page }) => {
  // The folder stays until the test ends: the page reads the files from disk when it needs them.
  const folder = mkdtempSync(join(tmpdir(), 'unravis-bbmx2t-'));
  try {
    const logs = join(folder, 'qa-logs');
    mkdirSync(logs);
    writeFileSync(join(logs, 'u_ex261020.log'), W3C_TEXT);
    await openPanel(page, 'QA BBMX2 Files Folder');
    const chooseFolder = page.locator('[data-files-choose-folder]');
    await expect(chooseFolder).toHaveText('Choose a folder…');
    const folderPick = page.waitForEvent('filechooser');
    await chooseFolder.click();
    await (await folderPick).setFiles(logs);
    await expect(page.getByRole('heading', { name: 'Files in this folder', level: 5 })).toBeVisible();
    await expect(page.getByLabel(/u_ex261020\.log is$/)).toHaveValue('iis-w3c');

    const add = page.locator('[data-files-add]');
    await expect(add).toHaveText('Add 1 file');
    await add.click();
    await expect(page.getByText('1 file is ready to add.')).toBeVisible();
    await expect(page.locator('[data-added-note]')).toContainText(/^Added /);
    await expect(page.getByRole('table')).toHaveCount(0);
  } finally {
    rmSync(folder, { recursive: true, force: true });
  }
});

test('BBMX-2u: the last step shows the computer picked, Change opens the pick, Save this computer adds one, Cancel drops the form, and Done closes it', async ({ page, api }) => {
  expect((await putHosts(api, ['WEB-A'])).status).toBe(200);
  await openPanel(page, 'QA BBMX2 Review Change');
  await page.getByLabel('Choose files to import').setInputFiles([HTTPERR]);
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();

  const section = page.locator('section.hosts');
  await expect(section.locator('[data-hosts-summary]')).toHaveText('1 file under WEB-A.');
  const change = section.locator('[data-hosts-change]');
  await expect(change).toHaveText('Change');
  await change.click();
  const pick = page.getByLabel('Which computer wrote httperr1.log');
  await expect(pick).toHaveValue('WEB-A');
  await expect(change).toHaveText('Done');

  // Add a computer: Save this computer puts it in the list and picks it for the file.
  await pick.selectOption({ label: 'Add a computer…' });
  await page.getByLabel('Name of the computer').fill('QA-WIZ-2U');
  const save = page.locator('[data-zone-save]');
  await expect(save).toHaveText('Save this computer');
  await save.click();
  await expect(pick).toHaveValue('QA-WIZ-2U');
  expect(await labelsOf(api)).toEqual(['WEB-A', 'QA-WIZ-2U']);

  // Cancel closes the form and keeps the pick as it was; nothing is saved.
  await pick.selectOption({ label: 'Add a computer…' });
  await page.getByLabel('Name of the computer').fill('QA-NOT-SAVED');
  await page.locator('[data-zone-cancel]').click();
  await expect(page.getByLabel('Name of the computer')).toHaveCount(0);
  await expect(pick).toHaveValue('QA-WIZ-2U');
  expect(await labelsOf(api)).toEqual(['WEB-A', 'QA-WIZ-2U']);

  // Done closes the pick, and the line says where the file goes now.
  await change.click();
  await expect(pick).toHaveCount(0);
  await expect(section.locator('[data-hosts-summary]')).toHaveText('1 file under QA-WIZ-2U.');
});

test('BBMX-2v: when the computer list cannot be read, Read the list again fills the pick, and Try again picks the computer by itself', async ({ page, api, allow }) => {
  allow(/500/, 'the computer list cannot be read, on purpose');
  expect((await putHosts(api, ['WEB-A'])).status).toBe(200);
  await page.route('**/api/hosts', (route) => (route.request().method() === 'GET' ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"blocked for the test"}' }) : route.continue()));
  await openPanel(page, 'QA BBMX2 Review Retry');
  await page.getByLabel('Choose files to import').setInputFiles([HTTPERR]);
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await expect(page.getByText(/could not be read or saved/)).toBeVisible();
  await expect(page.getByText('The list of computers could not be read. Try again, or add a computer.')).toBeVisible();
  const pick = page.getByLabel('Which computer wrote httperr1.log');
  await expect(pick.locator('option', { hasText: 'WEB-A' })).toHaveCount(0);

  await page.unroute('**/api/hosts');
  const readAgain = page.locator('[data-zone-retry]');
  await expect(readAgain).toHaveText('Read the list again');
  await readAgain.click();
  await expect(readAgain).toHaveCount(0);
  await expect(pick.locator('option', { hasText: 'WEB-A' })).toHaveCount(1);

  const tryAgain = page.locator('[data-hosts-retry]');
  await expect(tryAgain).toHaveText('Try again');
  await tryAgain.click();
  await expect(page.getByText(/could not be read or saved/)).toHaveCount(0);
  await expect(page.locator('section.hosts [data-hosts-summary]')).toHaveText('1 file under WEB-A.');
});

test('BBMX-2w: a computer with no time zone asks for it once on the last step, and Save the time zone saves it', async ({ page, api }) => {
  expect((await putHostList(api, [{ label: 'SQL-A' }])).status).toBe(200);
  await openPanel(page, 'QA BBMX2 Review Zone');
  // A SQL Server error log writes its computer's own clock, so its computer needs a time zone.
  await page.getByLabel('Choose files to import').setInputFiles([{ name: 'ERRORLOG', mimeType: 'text/plain', buffer: Buffer.from('2026-10-20 08:00:00.12 Server      Microsoft SQL Server 2022 (RTM)\n') }]);
  await expect(page.getByLabel('What ERRORLOG is')).toHaveValue('sql-errorlog');
  await page.getByRole('button', { name: 'Add 1 file' }).click();
  await page.getByRole('button', { name: 'Next' }).click();

  const ask = page.getByText(/^1 file comes from SQL-A, and its clock’s time zone is not saved yet\./);
  await expect(ask).toBeVisible();
  await page.locator('input[id$="-z0"]').fill('Europe/London');
  const saveZone = page.locator('[data-zone-save-zone]');
  await expect(saveZone).toHaveText('Save the time zone');
  await saveZone.click();
  await expect(ask).toHaveCount(0);
  await expect.poll(async () => ((await api('GET', '/api/hosts')).json.hosts as Array<{ label: string; tz?: string }>).find((h) => h.label === 'SQL-A')?.tz).toBe('Europe/London');
});

test('BBMX-2x: a refused file is read again by its own Try again, the rest by Try the failed files again, and Open the timeline opens it', async ({ page, api, allow }) => {
  allow(/422|409|500/, 'files the server refuses on purpose, and a computer list that cannot be saved');
  expect((await putHosts(api, ['WEB-H'])).status).toBe(200);
  await blockHostSaves(page);
  const table = await createWith(page, 'QA BBMX2 Result Retry', [iisFile('u_ex261031.log', 'WEB-B'), iisFile('u_ex261032.log', 'WEB-C')]);
  const first = table.getByRole('row').filter({ hasText: 'u_ex261031.log' });
  const second = table.getByRole('row').filter({ hasText: 'u_ex261032.log' });
  await expect(first).toContainText('Rejected');
  await expect(second).toContainText('Rejected');

  // The computer list now holds WEB-B, so that file goes in when it is tried again.
  await page.unroute('**/api/hosts');
  expect((await putHosts(api, ['WEB-H', 'WEB-B'])).status).toBe(200);
  const rowTry = first.locator('[data-row-try]');
  await expect(rowTry).toHaveText('Try again');
  await rowTry.click();
  await expect(first).toContainText('Used');
  await expect(second).toContainText('Rejected');

  expect((await putHosts(api, ['WEB-H', 'WEB-B', 'WEB-C'])).status).toBe(200);
  const retryFailed = page.locator('[data-retry-failed]');
  await expect(retryFailed).toHaveText('Try the failed files again');
  await retryFailed.click();
  await expect(second).toContainText('Used');
  await expect(retryFailed).toHaveCount(0);

  const timeline = page.locator('[data-open-timeline]');
  await expect(timeline).toHaveText('Open the timeline');
  await timeline.click();
  await expect(page.getByRole('heading', { name: 'Investigation timeline' })).toBeVisible();
});

test('BBMX-2y: Leave this file out, the add-the-computer fix of a row, Remove rejected files and Add more files each do their part', async ({ page, api, allow }) => {
  allow(/422|409|500/, 'files the server refuses on purpose, and a computer list that cannot be saved');
  expect((await putHosts(api, ['WEB-H'])).status).toBe(200);
  await blockHostSaves(page);
  const title = 'QA BBMX2 Result Leave';
  const table = await createWith(page, title, [iisFile('u_ex261041.log', 'WEB-B'), iisFile('u_ex261042.log', 'WEB-C'), iisFile('u_ex261043.log', 'WEB-D')]);
  const b = table.getByRole('row').filter({ hasText: 'u_ex261041.log' });
  const c = table.getByRole('row').filter({ hasText: 'u_ex261042.log' });
  const d = table.getByRole('row').filter({ hasText: 'u_ex261043.log' });
  for (const line of [b, c, d]) await expect(line).toContainText('Rejected');

  // Leave this file out: the row goes and the case keeps what it has.
  const leaveOut = b.locator('[data-row-leave-out]');
  await expect(leaveOut).toHaveText('Leave this file out');
  await leaveOut.click();
  await expect(b).toHaveCount(0);
  await expect(page.getByText('The file was left out. The case keeps what it already has.')).toBeVisible();

  // The fix of a row adds the computer the file names, and the file is then read.
  await page.unroute('**/api/hosts');
  const fix = c.locator('[data-computer-fix-add]');
  await expect(fix).toHaveText('Add WEB-C and try again');
  await fix.click();
  await expect(c).toContainText('Used');
  expect(await labelsOf(api)).toContain('WEB-C');

  // Remove rejected files takes the last refused file off the list.
  const removeRejected = page.locator('[data-remove-rejected]');
  await expect(removeRejected).toHaveText('Remove rejected files');
  await removeRejected.click();
  await expect(d).toHaveCount(0);
  await expect(removeRejected).toHaveCount(0);
  await expect(c).toContainText('Used');

  // Add more files opens the Add files pop-up on the case that was made.
  const addMore = page.locator('[data-add-more]');
  await expect(addMore).toHaveText('Add more files');
  await addMore.click();
  const popup = page.getByRole('dialog', { name: 'Add files' });
  await expect(popup).toBeVisible();
  await expect(popup.locator('.case-chip')).toContainText(title);
});

test('BBMX-2z: Add all 2 computers adds both servers the refused files name and reads them, and Open the case opens it', async ({ page, api, allow }) => {
  allow(/422|409|500/, 'files the server refuses on purpose, and a computer list that cannot be saved');
  expect((await putHosts(api, ['WEB-H'])).status).toBe(200);
  await blockHostSaves(page);
  const title = 'QA BBMX2 Result Add All';
  const table = await createWith(page, title, [iisFile('u_ex261051.log', 'WEB-E'), iisFile('u_ex261052.log', 'WEB-F')]);
  const e = table.getByRole('row').filter({ hasText: 'u_ex261051.log' });
  const f = table.getByRole('row').filter({ hasText: 'u_ex261052.log' });
  await expect(e).toContainText('Rejected');
  await expect(f).toContainText('Rejected');

  await page.unroute('**/api/hosts');
  const addAll = page.locator('[data-add-all-computers]');
  await expect(addAll).toHaveText('Add all 2 computers and try again');
  await addAll.click();
  await expect(e).toContainText('Used');
  await expect(f).toContainText('Used');
  expect(await labelsOf(api)).toEqual(expect.arrayContaining(['WEB-E', 'WEB-F']));

  const openCase = page.locator('[data-open-case]');
  await expect(openCase).toHaveText('Open the case');
  await openCase.click();
  await expect(page).toHaveTitle(title + ' - Unravis');
});
