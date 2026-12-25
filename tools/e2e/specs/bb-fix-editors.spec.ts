import { recorderMore, openArea, openStatus as openApprovalStatus, statusClose } from '../support/bbStatus';
import { goHome } from '../support/ui';
import { test, expect, type Page, type Locator } from '../support/fixtures';

// The fix buttons of the Check box: every failed state of SQL Server, Redis and MongoDB opens the real editor on top of the pop-up,
// never the Servers screen or the saved list. Answers of the check are stubbed; the editors are the app's own.
const ANSWERS: Record<string, any> = {
  unreachable: { ok: false, reasonCode: 'cannot_reach', plain: 'Nothing answered at that address and port.', nextStep: { label: 'Check the server and port', action: 'open-wizard-server' } },
  refused: { ok: false, reasonCode: 'login_refused', plain: 'The sign-in was refused.', nextStep: { label: 'Change the saved sign-in', action: 'change-saved' } },
  timeout: { ok: false, reasonCode: 'timeout', plain: 'It timed out.', nextStep: { label: 'Try again', action: 'retry' } }
};
const NAMES = { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' } as const;

async function stub(page: Page, answer: () => string) {
  const asked: any[] = [];
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.sqlInstalled = true;
    await route.fulfill({ response: res, json: j });
  });
  await page.route('**/api/blackbox/check-connection', async (route) => {
    const body = route.request().postDataJSON();
    asked.push(body);
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ kind: body.kind, tookMs: 5, ...ANSWERS[answer()] }) });
  });
  return asked;
}
async function openStatus(page: Page, name: string): Promise<Locator> {
  const more = await recorderMore(page, name);
  await expect(more.getByRole('heading', { name: 'Connections' })).toBeVisible();
  return more;
}
const row = (pop: Locator, kind: string) => pop.locator('[data-check="' + kind + '"]');

async function fillSource(r: Locator, kind: string, who: string) {
  if (who === 'thisPc') return;
  if (kind === 'redis') await r.locator('input[name="redis-host"]').fill('10.0.0.5');
  else await r.locator('select').selectOption({ index: 1 });
}

for (const who of ['thisPc', 'other'] as const) {
  for (const kind of ['sql', 'redis', 'mongo'] as const) {
    for (const reason of ['unreachable', 'refused', 'timeout'] as const) {
      test(`FIX-1: ${who} ${kind} ${reason} - the fix button opens the editor on top, Esc closes only it and gives focus back`, async ({ page }) => {
        await stub(page, () => reason);
        const pop = await openStatus(page, who === 'thisPc' ? 'web-a' : 'web-b');
        const r = row(pop, kind);
        await fillSource(r, kind, who);
        await r.getByRole('button', { name: new RegExp('^Check connection: ' + NAMES[kind]) }).click();
        const btn = r.locator('[data-check-edit="' + kind + '"]');
        await expect(btn).toBeVisible();
        await btn.click();
        const ed = page.locator('[data-fix-editor="' + kind + '"]').first();
        await expect(ed).toBeVisible();
        const top = await ed.evaluate((el) => {
          const b = el.getBoundingClientRect();
          const hit = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2);
          return { centre: !!hit && (el === hit || el.contains(hit)), inputs: el.querySelectorAll('input,select,textarea').length };
        });
        expect(top.centre, 'the editor is topmost at its centre').toBe(true);
        expect(top.inputs).toBeGreaterThan(0);
        await expect(page.getByRole('heading', { name: 'Saved connections' })).toHaveCount(0);
        if (kind === 'redis' && who === 'other') {
          await expect(r.locator('input[name="redis-host"]')).toBeFocused();
          return;
        }
        await page.keyboard.press('Escape');
        await expect(page.locator('[data-fix-editor="' + kind + '"]:visible')).toHaveCount(0);
        await expect(pop).toBeVisible();
        await expect(btn).toBeFocused();
      });
    }
  }
}

test('FIX-2: saving the SQL Server editor of another server asks that one check again, with the saved connection', async ({ page }) => {
  let saved = false;
  const asked = await stub(page, () => (saved ? 'unreachable' : 'refused'));
  const conn = { id: 'sql-fixed-1', label: 'Fixed SQL', server: 'fixed-sql.example.invalid', host: 'fixed-sql.example.invalid' };
  await page.route('**/api/sql-connections', async (route) => {
    const m = route.request().method();
    if (m === 'POST') { saved = true; return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(conn) }); }
    if (m === 'GET' && saved) return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([conn]) });
    return route.fallback();
  });
  const pop = await openStatus(page, 'web-b');
  const r = row(pop, 'sql');
  await r.locator('select').selectOption({ index: 1 });
  await r.getByRole('button', { name: /^Check connection: SQL Server/ }).click();
  await expect(r.locator('[data-check-sentence]')).toContainText('refused');
  const before = asked.length;
  await r.locator('[data-check-edit="sql"]').click();
  const ed = page.locator('[data-fix-editor="sql"]');
  const inputs = ed.locator('input[type="text"]');
  await inputs.nth(0).fill('Fixed SQL');
  await inputs.nth(1).fill('fixed-sql.example.invalid');
  const user = ed.locator('input[type="text"]').nth(2);
  if (await user.count()) await user.fill('sa');
  const pw = ed.locator('input[type="password"]');
  if (await pw.count()) await pw.first().fill('x');
  await ed.getByRole('button', { name: /^Save/ }).first().click();
  await expect(ed).toHaveCount(0);
  await expect.poll(() => asked.length).toBeGreaterThan(before);
  expect(asked[asked.length - 1]).toEqual({ kind: 'sql', savedId: 'sql-fixed-1' });
  await expect(r.locator('[data-check-sentence]')).toContainText('Nothing answered');
  // focus stays inside the row (its Check button, or the row itself while a refused sign-in keeps that button off for a moment)
  await expect.poll(() => r.evaluate((el) => el.contains(document.activeElement))).toBe(true);
});

test('FIX-3: this PC without the recorder - the fix button shows a plain note, and its Close button closes only the note', async ({ page }) => {
  await stub(page, () => 'unreachable');
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const j = await res.json();
    if (j.thisPc) j.thisPc.installed = false;
    else if ('installed' in j) j.installed = false;
    await route.fulfill({ response: res, json: j });
  });
  const pop = await openStatus(page, 'web-a');
  const r = row(pop, 'redis');
  await r.getByRole('button', { name: new RegExp('^Check connection: Redis') }).click();
  const btn = r.locator('[data-check-edit="redis"]');
  await expect(btn).toBeVisible();
  await btn.click();
  const note = page.locator('[data-fix-note]');
  await expect(note).toBeVisible();
  await page.locator('[data-fix-note-close]').click();
  await expect(page.locator('[data-fix-note]')).toHaveCount(0);
  await expect(pop).toBeVisible();
});

test('FIX-4: this PC Redis - the fix button opens the address box, Save the port sends the new port and says it was saved', async ({ page }) => {
  await stub(page, () => 'unreachable');
  const applied: any[] = [];
  await page.route('**/api/blackbox/this-pc/apply', async (route) => {
    applied.push(route.request().postDataJSON());
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, restarted: true }) });
  });
  const pop = await openStatus(page, 'web-a');
  const r = row(pop, 'redis');
  await r.getByRole('button', { name: new RegExp('^Check connection: Redis') }).click();
  const btn = r.locator('[data-check-edit="redis"]');
  await expect(btn).toBeVisible();
  await btn.click();
  const ed = page.locator('[data-fix-editor="redis"]').first();
  await expect(ed).toBeVisible();
  const port = ed.locator('input[name="redis-port"]');
  await expect(port).toBeVisible();
  await port.fill('6390');
  await ed.locator('[data-fix-save-port]').click();
  await expect(ed.locator('[data-fix-port-note]')).toContainText('6390');
  expect(applied.length).toBe(1);
  expect(applied[0]?.redis?.port).toBe(6390);
});

test.afterEach(async ({ page }) => { await page.unrouteAll({ behavior: 'ignoreErrors' }); });

// BL-998: the Windows approval step of "Start recording" for MongoDB and Redis in the Blackbox status pop-up (Home > Blackbox > web-a > MongoDB or Redis).
// The recorder's answers are stubbed (page.route), because the real approval box is Windows' own. The credential call is held until the test
// answers it, so every state of the waiting panel can be looked at. The reason words are the server's own (REASONS in web/src/lib/blackboxApproval.ts).
// Only the MongoDB desktop group and the home-page test carry the item ID in their titles: the release check (tools/completeness) runs the tests
// named for an ID and stops them after a time limit (SPEC_TIMEOUT_SECONDS), and all 47 take about 3 minutes. The rest run in every gate through the whole file.
test.describe('The Windows approval step of Start recording', () => {
  const openStatus = openApprovalStatus; // this file has its own openStatus above
  type Kind = 'mongo' | 'redis';
  const BOX = 'web-a'; // this PC, installed
  const KINDS: Kind[] = ['mongo', 'redis'];
  const SIZES = [{ name: 'desktop', width: 1280, height: 900 }, { name: '390 px', width: 390, height: 844 }];
  const PASSWORD = 'S3cret-pass';
  const PW = { mongo: '#m-pw', redis: '#r-pw' } as const;
  const WORD = { mongo: 'Mongo', redis: 'Redis' } as const;

  type Reply = { ok: true } | { refuse: string };

  /** The recorder on this PC with nothing set up for `kind`; the credential call waits for `answer`. */
  async function world(page: Page, kind: Kind, hold = true) {
    const state = { saved: false, calls: [] as any[], aborted: 0, pending: undefined as undefined | ((r: Reply) => void), auto: undefined as Reply | undefined };
    let latest: any = {};
    await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      const res = await route.fetch();
      const j = await res.json();
      const pc = j.thisPc ?? j;
      Object.assign(pc, { installed: true, running: true, sqlInstalled: true, sqlRunning: true,
        [kind + 'State']: state.saved ? 'ok' : 'not-installed', [kind + 'HasCredential']: state.saved });
      latest = pc;
      await route.fulfill({ response: res, json: j });
    });
    await page.route('**/api/blackbox/check-connection', (route) => route.fulfill({ json: { kind, ok: true, reasonCode: 'ok', plain: 'Works.', nextStep: { label: '', action: 'none' }, tookMs: 5 } }));
    await page.route('**/api/connections/test', (route) => route.fulfill({ json: { ok: true } }));
    await page.route(`**/api/blackbox/this-pc/${kind}/check`, (route) => route.fulfill({ json: { ...latest, [kind + 'State']: 'ok', [kind + 'HasCredential']: true } }));
    await page.route(`**/api/blackbox/this-pc/${kind}/credential`, async (route) => {
      state.calls.push(route.request().postDataJSON());
      const reply = state.auto ?? (hold ? await new Promise<Reply>((resolve) => { state.pending = resolve; }) : { ok: true } as Reply);
      try {
        if ('ok' in reply) { state.saved = true; await route.fulfill({ json: { ok: true } }); }
        else await route.fulfill({ status: 409, json: { error: 'The Blackbox request failed.', reason: reply.refuse } });
      } catch { state.aborted++; }
    });
    return { state, answer: (r: Reply) => expect.poll(() => !!state.pending).toBe(true).then(() => state.pending!(r)) };
  }

  async function openForm(page: Page, kind: Kind) {
    const pop = await openStatus(page, BOX);
    await openArea(pop, kind);
    await pop.locator('[data-key="sub:db-change"]').click();
    await expect(pop.locator(`[data-whole-form="${kind}"]`)).toBeVisible();
    return pop;
  }

  async function type(pop: Locator, kind: Kind) {
    await pop.locator(kind === 'mongo' ? '#m-usr' : '#r-usr').fill('unravis');
    await pop.locator(PW[kind]).fill(PASSWORD);
  }

  // The page polls the recorder; a poll still on its way when a test ends must not fail that test.
  test.afterEach(async ({ page }) => { await page.unrouteAll({ behavior: 'ignoreErrors' }); });

  const start = (pop: Locator) => pop.locator('[data-key="save"]');
  const status = (pop: Locator) => pop.locator('#res');

  for (const size of SIZES) {
    for (const kind of KINDS) {
      test.describe(`${size.name === 'desktop' && kind === 'mongo' ? 'BL-998 ' : ''}${WORD[kind]} approval at ${size.name}`, () => {
        test.use({ viewport: { width: size.width, height: size.height } });

        test(`waiting: locks the form, hides the note, counts down (${kind}, ${size.name})`, async ({ page, allow }) => {
          allow(/credential/, 'the held call is cut off when the page closes');
          const w = await world(page, kind);
          const pop = await openForm(page, kind);
          await expect(pop.getByTestId('bb-approve-note')).toHaveText(/Windows will ask you to approve this once: choose Yes in the box that appears\. Unravis does not keep this password\./);
          await type(pop, kind);
          await start(pop).click();
          await expect(status(pop)).toContainText('Windows is asking for your approval.');
          await expect(status(pop)).toHaveAttribute('role', 'status');
          await expect(status(pop)).toContainText('Choose Yes in the Windows box that asks to allow changes. Nothing is saved until you do. If nobody answers in 2 minutes, nothing is saved. Cancel keeps what you typed.');
          await expect(pop.getByTestId('bb-approve-counter')).toHaveText(/^Waiting (2:00|1:59)$/);
          await expect(pop.locator('.d-title .chip')).toHaveText('Needs you');
          await expect(pop.getByTestId('bb-approve-note')).toHaveCount(0);
          await expect(pop.locator(PW[kind])).toBeDisabled();
          await expect(pop.locator('.fields input, .fields select').first()).toBeDisabled();
          await expect(pop.locator('[data-key="approve-cancel"]')).toBeVisible();
          await expect(pop.getByTestId('bb-approve-counter')).toHaveText(/^Waiting 1:5\d$/, { timeout: 8000 });
          expect(w.state.calls).toHaveLength(1);
        });

        test(`cancel: ignores a click in the first 800 ms, then keeps everything typed (${kind}, ${size.name})`, async ({ page, allow }) => {
          allow(/credential/, 'Cancel aborts the held call');
          const w = await world(page, kind);
          const pop = await openForm(page, kind);
          await type(pop, kind);
          await start(pop).click();
          const cancel = pop.locator('[data-key="approve-cancel"]');
          await expect(cancel).toBeVisible();
          await cancel.click();
          await expect(status(pop)).toContainText('Windows is asking for your approval.');
          await page.waitForTimeout(900);
          await cancel.click();
          await expect(status(pop)).not.toContainText('Windows is asking for your approval.');
          await expect(pop.locator(PW[kind])).toBeEnabled();
          await expect(pop.locator(PW[kind])).toHaveValue(PASSWORD);
          await expect(pop.locator(kind === 'mongo' ? '#m-usr' : '#r-usr')).toHaveValue('unravis');
          await expect(pop.getByTestId('bb-approve-note')).toBeVisible();
          await expect(start(pop)).toBeFocused();
          expect(w.state.calls).toHaveLength(1);
        });

        const failures: [string, string, string, string, boolean][] = [
          ['declined', 'declined', 'The Windows permission prompt was cancelled.', 'Nothing was changed. Your details are still here. Press Try again and choose Yes.', false],
          ['no administrator', 'no-admin', 'This account cannot approve administrator changes.', 'Sign in as an administrator, or use the pack and set the Blackbox up on the server by hand. The pack is the install folder Unravis writes for an administrator.', true],
          ['program changed', 'helper-changed', 'The Blackbox program is not the one that came with Unravis, so it was not started.', 'Nothing was changed and your login was not sent anywhere. Reinstall Unravis to restore the program, then try again. If it keeps happening, tell whoever looks after this PC.', true],
          ['timed out', '', 'Windows was not answered in time.', 'Nothing was saved. Your details are still here. Press Try again when you can answer the Windows box.', false]
        ];
        for (const [label, reason, lead, text, blocked] of failures) {
          test(`${label}: says so, keeps what was typed, ${blocked ? 'primary disabled' : 'primary reads Try again'} (${kind}, ${size.name})`, async ({ page, allow }) => {
            allow(/status of 409.*credential/, 'the refusal under test');
            if (reason === '') await page.clock.install();
            const w = await world(page, kind);
            const pop = await openForm(page, kind);
            await type(pop, kind);
            await start(pop).click();
            if (reason === '') {
              // The page counts the same two minutes down and answers its own timeout (the server has no reason for it).
              await expect(status(pop)).toContainText('Windows is asking for your approval.');
              await page.clock.fastForward('02:01');
            } else await w.answer({ refuse: reason });
            await expect(status(pop)).toContainText(lead);
            await expect(status(pop)).toContainText(text);
            await expect(pop.locator(PW[kind])).toBeEnabled();
            await expect(pop.locator(PW[kind])).toHaveValue(PASSWORD);
            if (blocked) { await expect(start(pop)).toBeDisabled(); await expect(start(pop)).toHaveText('Start recording'); }
            else { await expect(start(pop)).toBeEnabled(); await expect(start(pop)).toHaveText('Try again'); await expect(start(pop)).toBeFocused(); }
          });
        }

        test(`login refused: names ${WORD[kind]}, keeps the fields and focuses the password (${kind}, ${size.name})`, async ({ page, allow }) => {
          allow(/status of 409.*credential/, 'the refusal under test');
          const w = await world(page, kind);
          const pop = await openForm(page, kind);
          await type(pop, kind);
          await start(pop).click();
          await w.answer({ refuse: kind === 'mongo' ? 'mongo-auth-refused' : 'redis-password-refused' });
          await expect(status(pop)).toContainText(WORD[kind] + ' refused this login.');
          await expect(status(pop)).toContainText(kind === 'mongo' ? 'Check the user name, password and login database, then try again.' : 'Check the password, then try again.');
          await expect(status(pop)).toContainText('Nothing was saved. Your details are still here.');
          await expect(pop.locator(PW[kind])).toBeFocused();
          await expect(pop.locator(PW[kind])).toHaveValue(PASSWORD);
          await expect(start(pop)).toHaveText('Try again');
        });

        test(`done: Recording chip, message, no form, no password, Back to status and Close (${kind}, ${size.name})`, async ({ page }) => {
          const remembered: any[] = [];
          if (kind === 'mongo') {
            // BL-1089 BBC-03 (approved: "Save this connection for next time is ticked at the start"): a pass posts the connection to the saved list.
            // The demo server has no saved-connection store (503), so the answer is stubbed.
            await page.route('**/api/connections/remember', async (route) => {
              if (route.request().method() !== 'POST') return route.fallback();
              remembered.push(route.request().postDataJSON());
              await route.fulfill({ status: 201, json: { id: 'e2e-mongo-new', label: 'localhost:27017', uri: 'mongodb://localhost:27017', username: 'unravis', authSource: '', tlsMode: 'off', collection: 'ApiAuditLog', hasCredentials: true, lastUsedAt: '2026-12-13T09:00:00Z' } });
            });
          }
          const w = await world(page, kind);
          const pop = await openForm(page, kind);
          await type(pop, kind);
          await start(pop).click();
          await w.answer({ ok: true });
          await expect(pop.locator('.d-title .chip')).toHaveText('Recording');
          await expect(status(pop)).toContainText('Recording started on this PC.');
          await expect(status(pop)).toContainText('Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it.');
          await expect(status(pop)).toBeFocused();
          await expect(pop.locator(`[data-whole-form="${kind}"]`)).toHaveCount(0);
          await expect(pop.locator('input[type="password"]')).toHaveCount(0);
          await expect(pop.locator('[data-key="open-status"]')).toHaveText('Back to status');
          await expect(pop.locator('[data-key="done-close"]')).toHaveText('Close');
          await expect(pop.locator('[data-key="open-status"]')).toHaveClass(/primary/);
          await expect(pop.locator('[data-key="done-close"]')).not.toHaveClass(/primary/);
          if (kind === 'mongo') expect(remembered).toHaveLength(1);
          if (kind === 'mongo') expect(remembered[0]).toMatchObject({ connection: { username: 'unravis', password: PASSWORD }, rememberPassword: true });
          await pop.locator('[data-key="open-status"]').click();
          await expect(pop.locator('#dt')).toBeVisible();
          await expect(pop.locator(`[data-whole-form="${kind}"]`)).toHaveCount(0);
          await pop.locator('[data-key="back"]').click();
          await statusClose(page).click();
          await expect(pop).toBeHidden();
        });

        test(`how is it handled?: opens inline, and still works while Windows is asked (${kind}, ${size.name})`, async ({ page, allow }) => {
          allow(/credential/, 'the held call is cut off when the page closes');
          await world(page, kind);
          const pop = await openForm(page, kind);
          const how = pop.getByTestId('bb-approve-how');
          const list = pop.getByTestId('bb-approve-how-list');
          await expect(how).toHaveText('How is it handled?');
          await expect(list).toBeHidden();
          await how.click();
          await expect(list).toBeVisible();
          await expect(list.locator('li')).toHaveCount(4);
          await expect(list.locator('li').nth(3)).toHaveText(/^On a PC set up only for you, other programs running under your own Windows account could see the password while you type it, as with any password typed here\.$/);
          await expect(pop.locator('dialog[open] dialog[open]')).toHaveCount(0);
          if (size.width < 500) expect((await how.boundingBox())!.height).toBeGreaterThanOrEqual(44);
          await type(pop, kind);
          await start(pop).click();
          await expect(status(pop)).toContainText('Windows is asking for your approval.');
          await expect(how).toBeEnabled();
          await expect(list).toBeVisible();
          await how.click();
          await expect(list).toBeHidden();
          await how.click();
          await expect(list).toBeVisible();
          if (size.width < 500) expect((await pop.locator('[data-key="approve-cancel"]').boundingBox())!.height).toBeGreaterThanOrEqual(44);
        });

        test(`help and hints: the ? help names the approval (${kind}, ${size.name})`, async ({ page }) => {
          await world(page, kind);
          const pop = await openForm(page, kind);
          await pop.locator('[data-act="help"]').click();
          await expect(pop.locator(`#help-${kind}`)).toContainText('Starting it needs a Windows approval because it runs with administrator rights. Test only checks the login: it starts nothing and keeps nothing.');
          if (kind === 'mongo') await expect(pop.locator('#h-m-auth')).toHaveText('The database that holds this user. If you are not sure, leave it as admin.');
        });
      });
    }

    test.describe(`MongoDB address at ${size.name}`, () => {
      test.use({ viewport: { width: size.width, height: size.height } });

      test(`empty address: asks for it, focuses it and makes no call (${size.name})`, async ({ page }) => {
        const w = await world(page, 'mongo');
        const pop = await openForm(page, 'mongo');
        await pop.locator('#m-uri').fill('');
        await pop.locator('#m-pw').fill(PASSWORD);
        await start(pop).click();
        await expect(status(pop)).toContainText('Type the connection address first.');
        await expect(status(pop)).toContainText('Windows was not asked anything.');
        await expect(pop.locator('#m-uri')).toBeFocused();
        expect(w.state.calls).toHaveLength(0);
      });

      test(`address with a login: one red line while it is there (${size.name})`, async ({ page }) => {
        const w = await world(page, 'mongo');
        const pop = await openForm(page, 'mongo');
        const hint = pop.locator('#e-m-uri');
        await expect(hint).toBeHidden();
        await pop.locator('#m-uri').fill('mongodb://user@localhost:27017');
        await expect(hint).toBeVisible();
        await expect(hint).toHaveText('Take the user name and password out of the address. Type them in the boxes below.');
        await pop.locator('#m-uri').fill('mongodb://localhost:27017');
        await expect(hint).toBeHidden();
        expect(w.state.calls).toHaveLength(0);
      });

      test(`Enter in a text box presses Start recording (${size.name})`, async ({ page, allow }) => {
        allow(/credential/, 'the held call is cut off when the page closes');
        const w = await world(page, 'mongo');
        const pop = await openForm(page, 'mongo');
        await pop.locator('#m-usr').fill('unravis');
        await pop.locator('#m-pw').fill(PASSWORD);
        await pop.locator('#m-pw').press('Enter');
        await expect.poll(() => w.state.calls.length).toBe(1);
      });
    });
  }

  test('BL-998: the dialog is reachable from the home page and shows the note under the password', async ({ page }) => {
    await world(page, 'mongo');
    await goHome(page);
    const pop = await openForm(page, 'mongo');
    await expect(pop.getByTestId('bb-approve-note')).toBeVisible();
    await expect(pop.getByTestId('bb-approve-how')).toBeVisible();
    await expect(start(pop)).toHaveText('Start recording');
  });
});
