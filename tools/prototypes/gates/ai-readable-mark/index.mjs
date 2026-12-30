// Fidelity gate of "Let the AI agent read this" (BL-1007): prototype docs/prototypes/ai-readable-mark against the built page and its
// steps. See README.md.
import { waitQuiet } from '../../gate/driver.mjs';
import { plexFaces } from '../blackbox-investigate/built-fixtures.mjs';
import { configureBuilt } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'ai-readable-mark';
export const protoPath = 'docs/prototypes/ai-readable-mark/ai-readable-mark-PROTOTYPE.html';

/** The states of the prototype's toolbar, the steps of one change and the two waiting states of the database list. */
export const fixtures = () => [
  ...['mixed', 'off', 'on', 'partly', 'many', 'stale', 'orphan', 'denied', 'down', 'unreadable', 'old', 'nokeeper', 'full', 'busy', 'none', 'demo'].map((state) => ({ state })),
  ...['pick', 'ask', 'take', 'waiting', 'cancelled', 'failed', 'unknown', 'done'].map((flow) => ({ state: 'mixed', flow })),
  ...['loading', 'error'].map((dbs) => ({ state: 'mixed', flow: 'pick', dbs })),
  { state: 'mixed', more: true }
];

/**
 * Built states with no counterpart in the approved prototype ("Turn on for this PC", TURN-ON-DESIGN.md). They are NOT compared and NOT part
 * of a verdict of this gate: the owner has not approved their words yet. tools/e2e/specs/ai-readable.spec.ts shows and tests each one.
 */
export const newStates = [
  { state: 'nokeeper', turnOn: true, test: 'UIT-AIR-11' }, { state: 'mixed', turnOn: true, test: 'UIT-AIR-15' },
  { state: 'nokeeper', turnOn: true, step: 'turn-ask', test: 'UIT-AIR-11' }, { state: 'nokeeper', turnOn: true, step: 'turn-waiting', test: 'UIT-AIR-12' },
  { state: 'nokeeper', turnOn: true, step: 'turn-moving', test: 'UIT-AIR-13' },
  ...['cancelled', 'update', 'offline', 'nosetup', 'blocked', 'failed', 'partly'].map((result) => ({ state: 'nokeeper', turnOn: true, step: 'turn-end', result, test: 'UIT-AIR-14' }))
];

// The accepted deviations are hidden on both sides. A style sheet made by script, because the app refuses an added style element.
// ".pretend" is the prototype's own "pretend to be Windows" box, not part of the screen.
async function mask(page) {
  const rule = [...deviations.flatMap((d) => d.mask), '.pretend'].join(', ') + '{display:none!important}';
  await page.evaluate((css) => {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(css);
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }, rule);
}
// The prototype scrolls the window, the app scrolls its stage: both are put back to the top.
const rest = (page) => page.evaluate(() => { document.activeElement?.blur(); window.scrollTo(0, 0); document.querySelector('.stage')?.scrollTo(0, 0); });

const containers = {
  proto: [
    { key: 'dialog', title: 'Change', selector: '#dlg[open]', screenTitle: 'h2', regions: { title: 'h2', acts: '.acts' } },
    { key: 'page', title: 'Saved connections', selector: 'body > main', screenTitle: 'h1', regions: { banner: '.banner', hero: '.hero', rows: 'ul.rows' } }
  ],
  built: [
    { key: 'dialog', title: 'Change', selector: 'dialog[data-step][open]', screenTitle: 'h2', regions: { title: 'h2', acts: '.acts' } },
    { key: 'page', title: 'Saved connections', selector: '.ai-page', screenTitle: 'h1', regions: { banner: '.banner', hero: '.hero', rows: 'ul.rows' } }
  ]
};

/** Takes the built page to the step that the prototype's address opens directly (its `flow`). */
async function openFlow(page, fixture) {
  const open = () => page.getByRole('switch', { name: 'Let the AI agent read this: Audit cluster (live)' }).click();
  const dialog = page.locator('dialog[data-step][open]');
  if (fixture.state === 'denied') {
    await open();
    await dialog.getByRole('button', { name: /Turn off/ }).click();
    await dialog.getByRole('heading', { name: 'Not saved' }).waitFor();
    await page.keyboard.press('Escape');
    return;
  }
  if (!fixture.flow) return;
  await open();
  if (fixture.flow === 'take' || fixture.flow === 'pick') return;
  await dialog.getByRole('button', { name: /^Tick all/ }).click();
  await dialog.getByRole('button', { name: 'Next: questions' }).click();
  for (const read of ['Totals and speed, compared with before', 'The slowest requests', 'Which hours have data']) await dialog.getByLabel(read).check();
  if (fixture.flow === 'ask') return;
  await dialog.getByRole('button', { name: /Allow \(Windows will ask\)/ }).click();
  await page.locator(`dialog[data-step="${fixture.flow}"][open]`).waitFor();
}

export const hooks = {
  containers,
  formScripts: [
    { name: 'Find a connection', cases: { valid: { find: 'Tenant 07' }, none: { find: 'nothing like this' } } },
    { name: 'Find a database', cases: { valid: { dbq: 'uae' }, none: { dbq: 'nothing like this' } } },
    { name: 'Paste names', cases: { valid: { names: 'audit_uae_01, nowhere' }, empty: { names: '' } } }
  ],
  // The 37 extra connections of "many" each open the same dialog as the three named ones: it is compared once per path, not walked on.
  leaf: (snapshot, pending) => snapshot.screen === 'dialog' && pending.path.some((step) => /Tenant \d|Test </.test(step.name)),
  async preparePrototype(page) {
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
    // The prototype names IBM Plex Sans but carries no font file; give it the app's own faces so both sides draw the same letters.
    await page.addInitScript((css) => {
      const add = () => { const style = document.createElement('style'); style.textContent = css; document.head.append(style); };
      if (document.head) add(); else document.addEventListener('DOMContentLoaded', add);
    }, plexFaces());
  },
  async setupPrototype(page, fixture) {
    const query = new URLSearchParams({ state: fixture.state, theme: fixture.theme ?? 'dark', ...(fixture.flow ? { flow: fixture.flow } : {}), ...(fixture.dbs ? { dbs: fixture.dbs } : {}) });
    await page.goto(new URL('?' + query, page.url()).href, { waitUntil: 'load' });
    // The toolbar picks the fixture; it is not the screen. Two pieces of its invented data are put as the built side's answers have
    // them: the limit of "full" (three connections cannot fill 64), and the dates of the states whose dates contradict their ages.
    await page.evaluate(([state, flow]) => {
      document.querySelector('.proto').hidden = true;
      /* global BANNERS, rows, render */
      if (state === 'full') { BANNERS.full[1] = '2 connections are allowed, the most possible'; render(); }
      if (state === 'many') rows.filter((r) => /^m\d/.test(r.id) && r.st === 'on').forEach((r) => {
        const d = new Date(Date.parse('2026-12-28T15:00:00Z') - Number(r.id.slice(1)) * 86400000);
        r.at = `${d.getUTCDate()} ${d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })} 2026, 15:00 UTC`;
      });
      if (state === 'on') rows.filter((r) => r.id === 'ord').forEach((r) => { r.at = '28 Dec 2026, 12:00 UTC'; });
      if (state === 'many' || state === 'on') render();
      // The pretend change behind "done" has no date of its own (the built side's is the clock's) and keeps the names as ticked (the
      // key keeper stores them sorted, as the built side's answer does).
      if (flow === 'done') { rows[0].at = '28 Dec 2026, 15:00 UTC'; rows[0].dbs.sort(); render(); }
    }, [fixture.state, fixture.flow]);
    // "&more=1" opens the help without saying so on the button; press it, as on the built side.
    if (fixture.more) await page.getByRole('button', { name: 'What can the agent read?' }).click();
    await page.evaluate(() => document.fonts.ready);
    await mask(page);
    await rest(page);
  },
  async setupBuilt(page, fixture) {
    await page.addInitScript((theme) => { localStorage.setItem('unravis.theme', theme); }, fixture.theme ?? 'dark');
    await configureBuilt(page, fixture);
  },
  async openBuilt(page, fixture) {
    const direct = page.getByRole('button', { name: 'AI access', exact: true });
    const more = page.getByRole('button', { name: 'More', exact: true });
    await direct.or(more).filter({ visible: true }).first().waitFor({ timeout: 10000 });
    if (await direct.isVisible()) await direct.click();
    else {
      await more.click();
      await page.getByRole('menuitem', { name: 'AI access', exact: true }).click();
    }
    await page.locator('[data-ai-readable-access]').click();
    await page.getByTestId('ai-readable-page').locator('.row, .banner').first().waitFor({ timeout: 10000 });
    await openFlow(page, fixture);
    if (fixture.more) await page.getByRole('button', { name: 'What can the agent read?' }).click();
    await mask(page);
    await waitQuiet(page);
    await rest(page);
  },
  async settle(page, side) {
    if (side === 'built') await waitQuiet(page, 120, 1500);
    // A closed dialog hands focus back in a later task (its close event). Wait it out, so the blur below comes after it on both sides.
    else await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done, 0))));
    await rest(page);
  },
  skipControls: {
    Close: 'The added link (DEV-1) leaves the screen.',
    '+ MongoDB': 'Leaves the screen for the connection form.',
    'Change the whole connection': 'Leaves the screen for the connection form.',
    'Check again': 'The prototype pretends the reading now succeeds with other data; the app reads the same answer again.',
    Refresh: 'As "Check again".'
  },
  screenId: (screen) => screen.screen
};

// Owner approval, 2026-12-30T07:00:03Z, decision round 2026-12-30-unravis-waiting, "review-scope" = one pair per screen and starting data (169 opened).
export const reviewScopeApproved = true;
