import { test, expect, type Locator, type Page } from '../support/fixtures';
import { SIZES, STATUS_CARDS, STATUS_DATA, card, openStatus, statusClose, stubCardStates, stubWorld, thisPcOf, wholeDialog, type Kind } from '../support/bbStatus';
import { extraIds, stubRecord } from '../support/bbPicker';
import { enumerateControls } from '../support/enumerateControls';
import { goHome } from '../support/ui';

const OK = { ok: true, reasonCode: 'ok', plain: 'It works.' };
const FAKE = 'not-a-real-secret';

async function backFromEditor(editor: Locator, back: Locator, opener: Locator) {
  await expect(editor).toBeVisible();
  await expect.poll(() => editor.evaluate((el) => {
    const box = el.getBoundingClientRect();
    return el.contains(document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2));
  })).toBe(true);
  await back.click();
  await expect(editor).toHaveCount(0);
  await expect(opener).toBeFocused();
}

async function walkGuide(area: Locator) {
  const guide = area.locator('[data-fix-help]');
  const toggle = guide.locator('[data-fix-help-toggle]');
  const next = guide.locator('[data-fix-help-next]');
  const previous = guide.locator('[data-fix-help-previous]');
  await toggle.click();
  await expect(guide.locator('[data-fix-help-step="0"]')).toBeVisible();
  await next.click();
  await expect(guide.locator('[data-fix-help-script]')).toHaveJSProperty('readOnly', true);
  await guide.locator('[data-fix-help-copy]').click();
  await expect(guide.locator('[data-fix-help-note]')).toContainText(/Copied\.|Could not copy/);
  await previous.click();
  await expect(guide.locator('[data-fix-help-step="0"]')).toBeVisible();
  await next.click();
  await next.click();
  await guide.locator('[data-fix-help-check]').click();
  await expect(guide.locator('[data-fix-help-note]')).toHaveText('Still needs read access.');
  await previous.click();
  await expect(guide.locator('[data-fix-help-step="1"]')).toBeVisible();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
}

async function sweepCard(page: Page, pop: Locator, id: string) {
  const area = card(pop, id);
  const root = `dialog.pop[open] [data-card="${id}"]`;
  const controls = await enumerateControls(page, root);
  for (const { key, hook } of controls) {
    await test.step(`${id} / ${key}`, async () => {
      const url = page.url();
      const drawers = page.locator('.connections-drawer:visible, .drawer-scrim:visible');
      const drawerCount = await drawers.count();
      const attr = hook?.split('=')[0];
      const button = area.locator(`[${attr ?? 'data-unknown-control'}]`);
      switch (attr) {
        case 'data-card-whole': {
          await button.click();
          const editor = wholeDialog(page, id as Kind);
          await expect(editor.getByText(/This could also be the wrong/)).toBeVisible();
          await backFromEditor(editor, editor.locator('[data-whole-back]'), button);
          break;
        }
        case 'data-card-action':
        case 'data-card-change': {
          await button.click();
          const editor = page.locator(`dialog[data-fix-editor="${id}"][open]`);
          const close = editor.getByRole('button', { name: 'Close', exact: true }).last();
          await backFromEditor(editor, close, button);
          break;
        }
        case 'data-card-note':
          await button.click();
          await expect(pop.getByRole('status').filter({ hasText: /^Copied\.|^Could not copy/ })).toBeVisible();
          break;
        case 'data-fix-help-toggle':
          await walkGuide(area);
          break;
        case 'data-help-toggle': {
          await button.click();
          await expect(button).toHaveAttribute('aria-expanded', 'true');
          await area.locator('[data-help-copy]').click();
          await expect(area.locator('[data-help-note]')).toContainText(/Copied|Could not copy/);
          const rules = area.locator('[data-why-toggle]');
          if (await rules.count()) {
            await rules.click();
            await expect(area.locator('[data-why-rules]')).toBeVisible();
            await rules.click();
            await expect(area.locator('[data-why-rules]')).toHaveCount(0);
          }
          await button.click();
          await expect(button).toHaveAttribute('aria-expanded', 'false');
          break;
        }
        default:
          throw new Error('Unclassified status card control: ' + key);
      }
      expect(page.url() === url, 'the status flow stays on the same page').toBe(true);
      await expect(drawers).toHaveCount(drawerCount);
      await expect(area).toBeVisible();
    });
  }
  // The matrix exercises the nested picker controls. Here each card must return from its disclosure to the same headline.
  const picker = area.locator('details[data-record-pick]');
  if (await picker.count()) {
    await picker.locator(':scope > summary').click();
    await expect(picker.locator('[data-record-picker]')).toBeVisible();
    await picker.locator(':scope > summary').click();
    await expect(picker).toHaveJSProperty('open', false);
  }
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
          const headline = data === 'ok' ? 'Nothing needs you now' : data === 'failed' ? '1 thing needs you: SQL Server' : 'Recording is stopped';
          await expect(pop.locator('[data-area-headline] strong')).toHaveText(headline);
          const ids = await pop.locator('li[data-card]').evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.card!));
          expect(ids.filter((id) => id !== 'sites')).toEqual(STATUS_CARDS);
          if (server.name === 'web-b') {
            await expect(pop.locator('[data-card-action], [data-card-change], [data-card-whole], [data-record-pick]')).toHaveCount(0);
          }
          if (server.name === 'web-a' && data === 'many problems') {
            for (const kind of ['redis', 'mongo']) {
              await expect(card(pop, kind).locator('[data-card-action]')).toBeVisible();
              await expect(card(pop, kind).locator('[data-card-whole]')).toBeVisible();
            }
            await expect(card(pop, 'disk')).toContainText('8% free');
            await expect(card(pop, 'gaps')).toContainText('3 stretches');
            await expect(card(pop, 'files')).toContainText('1 file was not read');
          }
          for (const id of ids) await sweepCard(page, pop, id);
          await statusClose(page).click();
          await expect(pop).toHaveCount(0);
          await expect(page.getByRole('dialog', { name: 'Blackbox' }).getByRole('button', { name: 'Open status: ' + server.name })).toBeFocused();
        });
      }
    }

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
      const sql = card(pop, 'sql');
      await expect(sql.locator('[data-card-whole]')).toHaveText('Change the whole connection');
      await sql.locator('[data-card-whole]').click();
      const editor = wholeDialog(page, 'sql');
      await editor.getByLabel('Authentication').selectOption('windows');
      await expect(editor.getByLabel('Password', { exact: true })).toHaveCount(0);
      await editor.locator('[data-whole-save]').click();
      const choice = editor.locator('[data-collect-seam="sql"]');
      await expect(choice.locator(`[data-tick="${extra}"]`)).toBeChecked();
      expect(world.sent).toEqual(['check:sql']);
      expect(modes).toEqual(['windows']);
      await editor.locator('[data-whole-change]').click();
      const step = page.locator('dialog[data-fix-editor="sql"][open]');
      await expect(step.getByRole('heading', { name: 'Change SQL Server', exact: true })).toBeVisible();
      await step.locator('[data-change-close]').click();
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
      const sql = card(pop, 'sql');
      await sql.locator('[data-card-whole]').click();
      const editor = wholeDialog(page, 'sql');
      await editor.getByLabel('Use a saved connection').selectOption('e2e-sql-0');
      await expect(editor.getByLabel('Password', { exact: true })).toHaveValue('');
      await editor.locator('[data-whole-save]').click();
      await expect(editor.locator('[data-collect-seam="sql"] [data-record-picker="sql"]')).toBeVisible();
      expect(calls).toEqual(['test:e2e-sql-0', 'login:e2e-sql-0']);
      expect(world.sent).not.toContain('saveSql');
      await editor.locator('[data-whole-done]').click();
      await expect(editor).toHaveCount(0);
      await expect(sql).toBeVisible();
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
        await card(pop, kind).locator('[data-card-whole]').click();
        const editor = wholeDialog(page, kind);
        if (kind === 'mongo') await editor.getByLabel('Connection address').fill('mongodb://example.invalid:27017');
        await editor.getByLabel('User name (optional)').fill('reader');
        await editor.getByLabel(/^Password/).fill(FAKE);
        await editor.locator('[data-whole-save]').click();
        await expect(editor.locator('[data-whole-result="unreachable"]')).toBeVisible();
        if (kind === 'mongo') expect(world.sent).toEqual(['mongoCredential', 'mongoCheck', 'mongoClear']);
        else expect(world.sent).toEqual(['check:redis']);
        await editor.locator('[data-whole-anyway]').click();
        await expect(editor.getByText('Next: press Check connection.', { exact: false })).toBeVisible();
        await expect(editor.locator('[data-collect-seam]')).toHaveCount(0);
        await editor.locator('[data-whole-done]').click();
        await expect(editor).toHaveCount(0);
        await expect(card(pop, kind)).toBeVisible();
        await expect(card(pop, kind).locator('[data-card-whole]')).toBeVisible();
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
      const mongo = card(pop, 'mongo');
      await mongo.locator('[data-card-whole]').click();
      const editor = wholeDialog(page, 'mongo');
      await editor.getByLabel('Connection address').fill('mongodb://example.invalid:27017');
      await editor.getByLabel('User name (optional)').fill('reader');
      await editor.getByLabel(/^Password/).fill(FAKE);
      await editor.locator('[data-whole-save]').click();
      await expect(editor.locator('[data-whole-banner="noaccess"]')).toBeVisible();
      await expect(editor.getByText(/Next: give the login access/)).toBeVisible();
      expect(world.sent).toEqual(['mongoCredential', 'mongoCheck']);
      await editor.locator('[data-whole-done]').click();
      await expect(editor).toHaveCount(0);
      await expect(mongo.locator('[data-card-whole]')).toBeVisible();
    });

    test(`BBST-7 BBCK-12 stopped SQL service: copy, failed recheck and return to the card (${size.name})`, async ({ page }) => {
      const world = await stubWorld(page, 'sql', { ok: false, reasonCode: 'permission_missing', plain: 'Still needs read access.' });
      world.patch = { sqlRunning: false };
      const pop = await openStatus(page, 'web-a');
      const sql = card(pop, 'sql');
      await expect(sql.locator('[data-fix-help="stopped"]')).toBeVisible();
      await walkGuide(sql);
      await expect(sql).toBeVisible();
      expect(world.sent).toEqual(['check:sql']);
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
      await page.getByLabel('Redis address').fill('127.0.0.1:6380');
      await page.getByLabel('User name (optional)').fill('case-reader');
      await page.getByLabel('Password (optional)').fill(FAKE);
      await page.getByLabel('Connection name (optional)').fill('Redis for this case');
      await page.getByRole('button', { name: 'Check and add: Redis' }).click();
      await expect(page.getByRole('button', { name: 'Remove 127.0.0.1:6380' })).toBeVisible();
      await expect.poll(() => entries).toEqual([{ id: 'case-redis', label: 'Redis for this case', host: '127.0.0.1', port: 6380, username: 'case-reader', hasPassword: true }]);
      await page.goBack();
      await expect(page.locator('#start-title')).toBeVisible();
      const pop = await openStatus(page, 'web-a');
      await card(pop, 'redis').locator('[data-card-whole]').click();
      const editor = wholeDialog(page, 'redis');
      await editor.getByLabel('Use a saved connection').selectOption('case-redis');
      await expect(editor.getByLabel('Port')).toHaveValue('6380');
      await expect(editor.getByLabel('User name (optional)')).toHaveValue('case-reader');
      await expect(editor.getByLabel(/^Password/)).toHaveValue('');
      await editor.locator('[data-whole-back]').click();
      await expect(editor).toHaveCount(0);
      await expect(card(pop, 'redis')).toBeVisible();
    });
  });
}
