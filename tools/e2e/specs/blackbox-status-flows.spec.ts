import { test, expect, type Locator } from '../support/fixtures';
import { SIZES, STATUS_CARDS, STATUS_DATA, card, openArea, openStatus, toOverview, statusDialog, statusClose, stubCardStates, stubWorld, thisPcOf, wholeDialog } from '../support/bbStatus';
import { extraIds, stubRecord, stubKeepSettings, openList } from '../support/bbPicker';
import { goHome } from '../support/ui';

const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
const FAKE = 'not-a-real-secret';

async function sweepCard(pop: Locator, id: string, remote: boolean) {
  await openArea(pop, id);
  const help = pop.locator('.d-title [data-act="help"]');
  await help.click();
  await expect(help).toHaveAttribute('aria-expanded', 'true');
  await expect(pop.locator('#help-' + id)).toBeVisible();
  await help.press('Escape');
  await expect(help).toBeFocused();
  await expect(pop.locator('#help-' + id)).toBeHidden();

  const disclosures = pop.locator('details.cap');
  if (!remote && id === 'disk') {
    await expect(pop.locator('[data-disks-picker] > summary')).toContainText('Which drives to watch');
    await expect(pop.locator('[data-cap="disk"] > summary')).toContainText('How much to keep');
  }
  for (const disclosure of await disclosures.all()) {
    await expect(disclosure).toHaveJSProperty('open', false);
    const summary = disclosure.locator(':scope > summary');
    await summary.click();
    await expect(disclosure).toHaveJSProperty('open', true);
    await summary.click();
    await expect(disclosure).toHaveJSProperty('open', false);
  }
  if (remote) {
    await expect(pop.locator('input, select, textarea, details.cap')).toHaveCount(0);
    const actions = pop.locator('.foot-r button');
    if (id === 'redis' || id === 'mongo') {
      await expect(pop.locator('.facts dd')).toHaveText('Not known from here');
      await expect(actions).toHaveCount(0);
    } else {
      await expect(actions).toHaveText(['Copy a note for the server admin']);
      await actions.click();
      await expect(pop.locator('#note')).toBeVisible();
    }
  }
  const whole = pop.locator('[data-key="whole"]');
  if (await whole.count()) {
    await whole.click();
    await expect(pop.getByLabel('Use a saved connection')).toBeVisible();
    await toOverview(pop);
    await expect(whole).toBeFocused();
  }
  await toOverview(pop);
  await expect(card(pop, id).getByRole('button')).toBeFocused();
}

for (const size of SIZES) {
  test.describe(`${size.name} px`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    for (const server of [{ name: 'web-a', label: 'This PC' }, { name: 'web-b', label: 'another server' }]) {
      for (const data of STATUS_DATA) {
        test(`BBCK-12 BBCK-11 BBST-1 BBST-5 ${server.label}, ${data}: all eight cards have a way back (${size.name})`, async ({ page }) => {
          await stubCardStates(page, server.name, data);
          await stubRecord(page);
          const pop = await openStatus(page, server.name);
          const headline = data === 'ok' ? 'Nothing needs you now' : data === 'failed' ? '1 thing needs you: SQL Server' : 'Recording has stopped';
          await expect(pop.locator('#hl')).toHaveText(headline);
          const ids = await pop.locator('li[data-card]').evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.card!));
          expect(ids).toEqual(STATUS_CARDS);
          if (server.name === 'web-b') {
            await expect(pop.locator('[data-record-pick]')).toHaveCount(0);
          }
          if (server.name === 'web-a' && data === 'many problems') {
            await expect(card(pop, 'redis')).toContainText('No answer');
            await expect(card(pop, 'mongo')).toContainText('No access');
            await expect(card(pop, 'disk')).toContainText('8% free');
            await expect(card(pop, 'gaps')).toContainText('3 gaps');
            await expect(card(pop, 'files')).toContainText('1 file was not read');
          }
          for (const id of ids) await sweepCard(pop, id, server.name === 'web-b');
          await statusClose(page).click();
          await expect(pop).toHaveCount(0);
          await expect(page.getByRole('dialog', { name: 'Blackbox' }).getByRole('button', { name: 'Open status: ' + server.name })).toBeFocused();
        });
      }
    }

    test(`BBST-6 Disk and Files share retention and validate Custom before applying (${size.name})`, async ({ page }) => {
      const saves = await stubKeepSettings(page);
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'disk');
      const cap = pop.locator('details[data-cap="disk"]');
      await cap.locator(':scope > summary').click();
      await cap.getByRole('radio', { name: /^Long/ }).check();
      await cap.getByText('Custom', { exact: true }).click();
      const days = cap.getByLabel('Keep for (days)');
      await days.fill('0');
      await cap.locator('[data-act="cap-save"]').click();
      await expect(days).toBeFocused();
      await expect(cap.getByText('Type a whole number, 1 to 365.')).toBeVisible();
      expect(saves).toEqual([]);
      await days.fill('21');
      await cap.locator('[data-act="cap-save"]').click();
      await expect(cap.locator('#cap-status')).toContainText('Saved. Now: 10 GB cap, 21 days.');
      expect(saves).toEqual([{ keepDays: 21, maxGB: 10, minFreePercent: 10 }]);
      await toOverview(pop);
      await openArea(pop, 'files');
      const files = pop.locator('details[data-cap="files"]');
      await expect(files.locator(':scope > summary')).toContainText('Now: 21 days');
      await files.locator(':scope > summary').click();
      await files.getByRole('radio', { name: /^Short/ }).check();
      await files.getByRole('button', { name: 'Save and restart', exact: true }).click();
      await expect(files.locator('#cap-status')).toContainText('Saved. Now: 3 days.');
      expect(saves.at(-1)).toEqual({ keepDays: 3, maxGB: 10, minFreePercent: 10 });
    });

    test(`BBCK-11 Redis: a partial address form opens the whole connection inline (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'redis', OK);
      world.patch.redisState = 'down';
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'redis');
      await pop.getByRole('button', { name: 'Change the address', exact: true }).click();
      await expect(pop.getByLabel('Use a saved connection')).toHaveCount(0);
      await pop.getByLabel('Port').fill('6381');
      await pop.locator('[data-act="whole-swap"]').click();
      await expect(pop.getByLabel('Use a saved connection')).toBeVisible();
      await expect(pop.getByLabel('Port')).toHaveValue('6381');
      await expect(pop.getByLabel('Show password')).toBeVisible();
    });

    test(`BBST-6 Time zone saves the display choice and returns to the card (${size.name})`, async ({ page }) => {
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'tz');
      await pop.getByRole('button', { name: 'Change the time zone' }).click();
      await pop.getByLabel('Show times in').selectOption('utc');
      await pop.getByRole('button', { name: 'Save', exact: true }).click();
      await expect(pop.locator('#dt')).toHaveText('Time zone');
      await expect(pop.locator('#res')).toContainText('Times now show in UTC.');
      await expect(pop.locator('.facts')).toContainText('UTC');
      expect(await page.evaluate(() => localStorage.getItem('unravis.timeZone'))).toBe('utc');
    });

    test(`BBST-2 BBST-3 BBCK-10 SQL: Windows sign-in checks first and goes straight to recording choices (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', OK);
      const record = await stubRecord(page);
      const [extra] = extraIds('sql', 'standard');
      record.saved.sql = [...record.saved.sql, extra];
      const modes: string[] = [];
      await page.route('**/api/blackbox/this-pc/sql/setup', async (route) => {
        modes.push(route.request().postDataJSON().mode);
        world.failed = false;
        await route.fulfill({ json: { installed: true, started: true } });
      });
      const pop = await openStatus(page, 'web-a');
      const sql = await openArea(pop, 'sql');
      await expect(sql.locator('[data-key="whole"]')).toHaveText('Change the whole connection');
      await sql.locator('[data-key="whole"]').click();
      const editor = wholeDialog(page, 'sql');
      await editor.getByLabel('Authentication').selectOption('windows');
      await expect(editor.getByLabel('Password', { exact: true })).toHaveCount(0);
      // The server name is always asked for (prototype "Type the server name first."); "." is this PC.
      await editor.getByLabel('Server name').fill('.');
      await editor.locator('[data-key="save"]').click();
      const choice = editor.locator('[data-record-pick="sql"]');
      await openList(choice);
      await expect(choice.locator(`[data-tick="${extra}"]`)).toBeChecked();
      // BL-1089, approved by nachi 13 Dec 2026 18:39 UTC (BL1089-PROTO A, build the prototype as shown; SQL-OTHER A: "Save this connection
      // for next time is ticked at the start"). The prototype's saveRow('sql') shows that tick for Windows sign-in too, so a passing
      // Windows check on This PC also saves the connection record (saveSql, no password).
      expect(world.sent).toEqual(['check:sql', 'saveSql']);
      expect(modes).toEqual(['windows']);
      await editor.locator('[data-key="whole"]').click();
      const step = page.locator('[data-whole-form="sql"]');
      await expect(step.getByLabel('Server name')).toBeVisible();
      await pop.getByRole('button', { name: 'Back', exact: true }).click();
      await expect(step).toHaveCount(0);
      await expect(sql).toBeVisible();
    });

    test(`BBST-2 BBCK-10 SQL: a saved login is checked and reused by ID, then Done returns to the card (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', OK);
      await stubRecord(page);
      const calls: string[] = [];
      await page.route('**/api/sql-connections/test', async (route) => {
        calls.push('test:' + route.request().postDataJSON().savedId);
        await route.fulfill({ json: { ok: true, version: '16', edition: 'Standard', databases: [] } });
      });
      await page.route('**/api/blackbox/this-pc/sql/setup', async (route) => {
        const { mode, savedId } = route.request().postDataJSON();
        calls.push(mode + ':' + savedId);
        world.failed = false;
        await route.fulfill({ json: { installed: true, started: true } });
      });
      const pop = await openStatus(page, 'web-a');
      const sql = await openArea(pop, 'sql');
      await sql.locator('[data-key="whole"]').click();
      const editor = wholeDialog(page, 'sql');
      await editor.getByLabel('Use a saved connection').selectOption('e2e-sql-0');
      await expect(editor.getByLabel('Password', { exact: true })).toHaveValue('');
      await editor.locator('[data-key="save"]').click();
      await expect(editor.locator('[data-record-pick="sql"] [data-record-picker="sql"]')).toBeVisible();
      expect(calls).toEqual(['test:e2e-sql-0', 'login:e2e-sql-0']);
      expect(world.sent).not.toContain('saveSql');
      await editor.locator('[data-key="done"]').click();
      await expect(editor).toHaveCount(0);
      await expect(card(pop, 'sql')).toBeVisible();
    });

    for (const kind of ['redis', 'mongo'] as const) {
      test(`BBST-4 BBCK-10 BBCK-11 ${kind}: no answer offers a way to save untested and finish (${size.name})`, async ({ page }) => {
        const world = await stubWorld(page, kind, { ok: false, reasonCode: 'cannot_reach', plain: 'Nothing answered.' });
        if (kind === 'mongo') {
          await page.route('**/api/blackbox/this-pc/mongo/check', async (route) => {
            world.sent.push('mongoCheck');
            await route.fulfill({ json: { ...await thisPcOf(route), mongoState: 'down' } });
          });
        }
        const pop = await openStatus(page, 'web-a');
        await (await openArea(pop, kind)).locator('[data-key="whole"]').click();
        const editor = wholeDialog(page, kind);
        if (kind === 'mongo') await editor.getByLabel('Connection address').fill('mongodb://example.invalid:27017');
        await editor.getByLabel('User name (optional)').fill('reader');
        await editor.getByLabel(/^Password/).fill(FAKE);
        await editor.locator('[data-key="save"]').click();
        await expect(editor.locator('#res .result.bad')).toBeVisible();
        if (kind === 'mongo') expect(world.sent).toEqual(['mongoCredential', 'mongoCheck', 'mongoClear']);
        else expect(world.sent).toEqual(['check:redis']);
        await editor.locator('[data-key="save"]:text("Save (still no access)")').click();
        await expect(editor.getByText('Next: press Check connection.', { exact: false })).toBeVisible();
        await expect(editor.locator('[data-record-pick]')).toBeVisible();
        await expect(editor.getByRole('button', { name: 'Check connection' })).toBeVisible();
        await toOverview(pop);
        await expect(card(pop, kind)).toBeVisible();
      });
    }

    test(`BBCK-10 BBCK-11 BBST-4 MongoDB: a saved sign-in that lacks access still has a repair path (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'mongo', OK);
      world.patch = { mongoState: 'denied' };
      await page.route('**/api/blackbox/this-pc/mongo/check', async (route) => {
        world.sent.push('mongoCheck');
        await route.fulfill({ json: { ...await thisPcOf(route), mongoState: 'denied' } });
      });
      const pop = await openStatus(page, 'web-a');
      const mongo = await openArea(pop, 'mongo');
      await mongo.locator('[data-key="whole"]').click();
      const editor = wholeDialog(page, 'mongo');
      await editor.getByLabel('Connection address').fill('mongodb://example.invalid:27017');
      await editor.getByLabel('User name (optional)').fill('reader');
      await editor.getByLabel(/^Password/).fill(FAKE);
      await editor.locator('[data-key="save"]').click();
      await expect(editor.locator('#next-step[data-next-state="noaccess"]')).toBeVisible();
      await expect(editor.getByText(/Next: give the login access/)).toBeVisible();
      expect(world.sent).toEqual(['mongoCredential', 'mongoCheck']);
      await expect(mongo.getByRole('button', { name: 'Change the whole connection' })).toBeVisible();
      await toOverview(pop);
      await expect(editor).toHaveCount(0);
    });

    test(`BBST-7 BBCK-12 stopped recorder service: copy, failed recheck and return to the card (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'sql', OK);
      await page.route(/\/api\/blackbox(\/this-pc)?$/, async (route) => {
        const response = await route.fetch();
        const list = await response.json();
        const local = list.items?.find((row: { thisPc: boolean }) => row.thisPc);
        if (local) local.state = { ...local.state, state: 'stopped', tone: 'bad' };
        Object.assign(list.thisPc ?? list, { scanned: true, installed: true, running: false });
        await route.fulfill({ response, json: list });
      });
      const pop = await openStatus(page, 'web-a');
      await openArea(pop, 'recorder');
      const guide = pop.locator('[data-guide="service"]');
      await expect(guide).toBeVisible();
      await guide.getByRole('button', { name: 'Copy command' }).click();
      await expect(pop.locator('#res')).toContainText(/Copied|Could not copy/);
      await guide.getByRole('button', { name: 'I did it, check again' }).click();
      await expect(guide).toContainText('The service is still not running.');
      await toOverview(pop);
      await expect(card(pop, 'recorder')).toBeVisible();
    });

    test(`BBST-8 Redis: a named connection from the case wizard is selectable in Open status (${size.name})`, async ({ page }) => {
      await stubWorld(page, 'redis', OK);
      await page.route('**/api/probe/reachable', (route) => route.fulfill({ json: { reachable: true } }));
      const entries: { id: string; label: string; host: string; port: number; username: string; hasPassword: boolean }[] = [];
      await page.route('**/api/redis-connections', async (route) => {
        if (route.request().method() === 'GET') return route.fulfill({ json: entries });
        const { label, host, port, username, password } = route.request().postDataJSON();
        const saved = { id: 'case-redis', label, host, port, username, hasPassword: password === FAKE };
        entries.push(saved);
        await route.fulfill({ json: saved });
      });
      if (size.width === 390) {
        await page.getByRole('button', { name: 'More', exact: true }).click();
        await page.getByRole('menuitem', { name: 'All cases', exact: true }).click();
      } else {
        await goHome(page);
      }
      await page.getByRole('button', { name: 'Create a new case' }).click();
      await page.getByLabel('Case name').fill('Redis connection check');
      await page.getByRole('button', { name: 'Next', exact: true }).click();
      await page.getByRole('button', { name: /^Redis\b/ }).click();
      await page.getByLabel('Server', { exact: true }).fill('127.0.0.1');
      await page.getByLabel('Port', { exact: true }).fill('6380');
      await page.getByLabel('User name (optional)').fill('case-reader');
      await page.getByLabel('Password (optional)').fill(FAKE);
      await page.getByLabel('Name (optional)', { exact: true }).fill('Redis for this case');
      await page.getByRole('button', { name: 'Save connection', exact: true }).click();
      await expect(page.getByRole('button', { name: 'Remove 127.0.0.1:6380' })).toBeVisible();
      await expect.poll(() => entries).toEqual([{ id: 'case-redis', label: 'Redis for this case', host: '127.0.0.1', port: 6380, username: 'case-reader', hasPassword: true }]);
      await page.goBack();
      await expect(page.locator('#start-title')).toBeVisible();
      const pop = await openStatus(page, 'web-a');
      const redis = await openArea(pop, 'redis');
      await redis.getByRole('button', { name: /^Change the whole connection/ }).click();
      const editor = wholeDialog(page, 'redis');
      const saved = editor.getByRole('combobox', { name: 'Use a saved connection', exact: true });
      await expect(saved.getByRole('option', { name: 'Redis for this case (password saved)', exact: true })).toHaveAttribute('value', 'case-redis');
      await saved.selectOption('case-redis');
      await expect(saved).toHaveValue('case-redis');
      await expect(editor.getByLabel('Server (locked: this PC only)', { exact: true })).toHaveValue('127.0.0.1');
      await expect(editor.getByLabel('Port')).toHaveValue('6380');
      await expect(editor.getByLabel('User name (optional)')).toHaveValue('case-reader');
      await expect(editor.getByLabel(/^Password/)).toHaveValue('');
      await editor.locator('[data-key="back"]').click();
      await expect(editor).toHaveCount(0);
      await expect(pop.locator('#dt')).toHaveText('Redis');
    });
  });
}
