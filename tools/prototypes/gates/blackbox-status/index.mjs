import { configureBuilt, hostName, unreachablePort } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';
import { waitQuiet } from '../../gate/driver.mjs';

export { deviations } from './deviations.mjs';
export { pictureLimitFor } from './picture-baselines.mjs';
export const slug = 'blackbox-status';
export const protoPath = 'web/prototype/blackbox-status-charts-PROTOTYPE.html';
// Owner approval of the review scope: pairs opened and read versus states compared structurally only (set true only when nachi approves it).
export const reviewScopeApproved = true; // nachi, 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): 7,025 states compared structurally only are approved

export function fixtures() {
  const base = [
    ['pc', 'real', 'none'],              // Baseline with SQL and database setup.
    ['pc', 'real', 'sqlperm', true],     // SQL grant and check use the outcome.
    ['pc', 'real', 'redis', true],       // Redis sign-in guide uses the outcome.
    ['pc', 'real', 'mongo', true],       // MongoDB sign-in guide uses the outcome.
    ['pc', 'real', 'service', true],     // Recorder service guide uses the outcome.
    ['pc', 'fine', 'none'],              // Healthy local connections and recording settings.
    ['pc', 'many', 'none', true],        // Disk recovery and SQL/Redis guides use the outcome.
    ['other', 'real', 'none'],           // View-only host and admin handoff.
    ['other', 'real', 'redis'],          // View-only Redis refusal and admin instructions.
    ['other', 'real', 'mongo'],          // View-only MongoDB refusal and admin instructions.
    ['other', 'many', 'none']            // View-only stopped recorder and disk warnings.
  ];
  const status = base.flatMap(([who, data, prob, checks]) =>
    (checks ? ['pass', 'same', 'other'] : ['pass']).map((outcome) => ({ who, data, prob, outcome, drives: 'real', screen: 'status' })));
  // The "Which drives to watch" picker: the other drive sets are compared on the base fixture only.
  const drives = ['three', 'full', 'share', 'slow'].map((set) => ({ who: 'pc', data: 'real', prob: 'none', outcome: 'pass', drives: set, screen: 'status' }));
  // The proposal and its continuation start from the same fixture settings.
  return [...status, ...drives, { who: 'pc', data: 'real', prob: 'none', outcome: 'pass', drives: 'real', screen: 'case' }];
}

// The recording-settings path (Open status, Set up Redis or MongoDB recording, Start recording, Back to status, What to record Now: Standard, Everything, Save and restart, What to record Now: Everything) is 8 steps long, so the clicks on its last screen need depth 9; 10 leaves one level for what those clicks open. Only the fixtures of this PC, where the recording can be set up, get it (the other fixtures keep the default limit, and a cap still hit is still reported).
export const recordingDepth = 10;
const recordingFixture = (fixture) => fixture.screen === 'status' && fixture.who === 'pc';

const toolbar = (
  'Prototype controls|This PC|Another server|Real|All fine (made up)|Many problems (made up)|None|' +
  'SQL permission missing|Redis password refused|MongoDB sign-in refused|Service not running|' +
  'This PC: C: and D:|Three drives (made up)|E: nearly full (made up)|Share not reachable (made up)|Share slow (made up)|' +
  'Fixed|Same problem|Another problem|Dark|Light|Blackbox status|Case: add Redis|About this prototype'
).split('|');

const script = (name, valid, invalid) => ({
  name, cases: { valid, invalid: { ...valid, ...invalid }, empty: Object.fromEntries(Object.keys(valid).map((key) => [key, ''])) }
});
const formScripts = [
  script('SQL setup / whole connection',
    { 'f-srv': 'db1', 'f-usr': 'blackbox_reader', 'f-pw': 'test-password' },
    { 'f-srv': 'nosuch', 'f-pw': 'wrong' }),
  script('SQL optional fields', { 'f-db': 'master', 'f-name': 'Orders reporting' }, {}),
  { name: 'SQL guided grant', choices: ['SQL Server 2022 or newer', 'SQL Server 2019 or older'], cases: {} },
  script('Guided Redis / MongoDB sign-in', { 'g-usr': 'unravis-bb', 'g-pw': 'test-password' }, { 'g-pw': 'wrong' }),
  script('Redis change / whole connection', { 'r-port': '6379', 'r-usr': 'unravis-bb', 'r-pw': 'test-password' },
    { 'r-port': '0', 'r-pw': 'wrong' }),
  // Owner approval 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H): the Redis server is typed, never locked. A name of another computer shows the
  // other-server warning (Choose encryption, Copy a Redis security note); a name with a space is refused; an empty one asks for the name.
  // The app saves a Redis on another computer only with its password (BL-1195), so the valid case types one.
  script('Redis server on another computer', { 'r-host': 'cache01', 'r-pw': 'test-password' }, { 'r-host': 'bad host' }),
  script('MongoDB change / whole connection',
    { 'm-uri': 'mongodb://localhost:27017', 'm-usr': 'unravis-bb', 'm-pw': 'test-password' },
    { 'm-uri': 'mongodb://nosuch:27017', 'm-pw': 'wrong' }),
  script('MongoDB login database', { 'm-auth': 'admin' }, {}),
  // The Encryption block's fields appear only when "On, with my company's certificate file (CA file)" (or, for the server name, a trust-list choice) is picked. Keys are the prototype ids (also the built ids): r-ca and m-ca are the CA file paths, r-sn the server name on the Redis certificate. The prototype's own check only stops an empty CA path.
  script('Redis encryption / certificate', { 'r-ca': 'C:\\certs\\ca.pem', 'r-sn': 'redis-1.example.test' },
    { 'r-ca': 'C:\\certs\\nosuch-ca.pem', 'r-sn': 'wrong.example.test' }),
  script('MongoDB encryption / CA file', { 'm-ca': 'C:\\certs\\ca.pem' }, { 'm-ca': 'C:\\certs\\nosuch-ca.pem' }),
  { name: 'Time zone', choices: ['Arabian Standard Time (UTC+4)', 'UTC (UTC)'], cases: {} },
  // The case card's Redis connection: a good save on this PC, a bad server name, then one case for each other thing the card checks or answers.
  { name: 'Case Redis connection', cases: {
    valid: { 'cw-host': '127.0.0.1', 'cw-port': '6379', 'cw-usr': 'unravis-bb', 'cw-pw': 'test-password', 'cw-name': 'Orders cache' },
    invalid: { 'cw-host': 'bad host', 'cw-port': '0', 'cw-usr': 'unravis-bb', 'cw-pw': 'test-password', 'cw-name': 'Orders cache' },
    'case: bad port': { 'cw-host': '127.0.0.1', 'cw-port': '0' },
    'case: user without password': { 'cw-host': '127.0.0.1', 'cw-port': '6379', 'cw-usr': 'unravis-bb', 'cw-pw': '' },
    'case: another computer': { 'cw-host': 'cache01', 'cw-port': '6379', 'cw-usr': '', 'cw-pw': '', 'cw-name': 'Cache 01' },
    'case: nothing listens': { 'cw-host': '127.0.0.1', 'cw-port': String(unreachablePort), 'cw-usr': '', 'cw-pw': '', 'cw-name': 'Closed port' } } },
  // The Disk space screen's "Add a path" box (the prototype's dk-path): a good share, a bad name, and one case for each message the box gives.
  { name: 'Disks: add a path', cases: {
    valid: { 'dk-path': '\\\\fileserver\\backups' },
    invalid: { 'dk-path': 'fileserver' },
    empty: { 'dk-path': '' },
    'case: name with no slash': { 'dk-path': 'fileserver' },
    'case: server without a share': { 'dk-path': '\\\\server' },
    'case: already in the list': { 'dk-path': 'D:\\' },
    'case: a letter this PC does not have': { 'dk-path': 'Z:\\Archive' } } },
  script('Disk / Files retention', { 'c-floor': '10', 'c-gb': '2', 'c-days': '7' }, { 'c-floor': '0', 'c-gb': '0', 'c-days': '0' }),
  script('Recorder lists', { 'p-folders': 'C:\\inetpub\\logs\\LogFiles', 'p-counters': '\\Process(w3wp)\\Page Faults/sec' },
    { 'p-folders': 'relative', 'p-counters': 'invalid' })
];
const dataSelectors = '.facts dd,.card-line,.checked,#hsub,#listrow > p,summary .chip,#cap-say,#cap-based,.cap-status';
const builtDialog = 'dialog.pop[open]';
const builtRow = '.bb-row:has(button[aria-label="Open status: web"])';

const containers = {
  proto: [
    { key: 'status', selector: '#scrim:not([hidden]) #pop', screenTitle: '#dt,#hl', dataSelectors, covers: '#charts[open], #cover[open]',
      actionRow: '.foot-row', regions: { header: '.pop-head', body: '.pop-body', footer: '.pop-foot' } },
    { key: 'case', selector: '#casew:not([hidden]) .step', screenTitle: '.main h3', actionRow: '.cw-foot', covers: 'dialog[open], .cw-foot, footer.bar, .rail',
      regions: { header: '.main h3', body: '.tiles, .cw-card', footer: '.hint.foot' } },
    { key: 'list-row', title: 'Blackbox host row', selector: '#listrow', drawer: '.drawer', dataSelectors,
      actionRow: 'div:has(> button)', regions: { header: '.row-top', body: 'p', footer: 'div:has(> button)' } }
  ],
  built: [
    { key: 'status', selector: builtDialog, last: true, ignoreClasses: ['in-card'], screenTitle: '[data-area-headline]', dataSelectors: '.facts dd,.card-line,.checked,#hsub,summary .chip,#cap-say,#cap-based,.cap-status', covers: 'dialog.bbc[open], dialog.cov[open]',
      actionRow: '.foot-row', regions: { header: '.pop-head', body: '.pop-body', footer: '.pop-foot' } },
    { key: 'list-row', selector: builtRow, drawer: '.blackbox-drawer',
      dataSelectors: '.bb-row > p', actionRow: 'div:has(> button[data-act="open-status"])',
      regions: { header: '.row-top', body: 'p', footer: 'div:has(> button[data-act="open-status"])' } },
    // The Sources step of the New case guide (the Redis connection card is one of its cards). Last, so an open Blackbox panel or status pop-up in front of it is read first.
    { key: 'case', selector: '.step-body .step', screenTitle: '.main h3', actionRow: '.cw-foot', covers: 'dialog[open], .cw-foot, footer.bar, .rail',
      regions: { header: '.main h3', body: '.tiles, .cw-card', footer: '.hint.foot' } }
  ]
};

// The case screen: from the app's start page, "Create a new case", a name, Next, and the Sources step lists the kinds of source (the person then picks Redis).
async function openBuiltCase(page) {
  const create = page.getByRole('button', { name: 'Create a new case', exact: true });
  const cases = page.getByRole('button', { name: 'All cases', exact: true });
  const more = page.getByRole('button', { name: 'More', exact: true });
  await create.or(cases).or(more).filter({ visible: true }).first().waitFor({ timeout: 10000 });
  if (!await create.isVisible()) {
    // On a phone the page names live in the More menu.
    if (await cases.isVisible()) await cases.click();
    else { await more.click(); await page.getByRole('menuitem', { name: 'All cases', exact: true }).click(); }
  }
  await create.click({ timeout: 10000 });
  await page.getByLabel('Case name').fill('Fidelity case');
  await page.getByRole('button', { name: /^Next/ }).last().click();
  await page.getByRole('button', { name: /^Redis/ }).waitFor({ state: 'visible', timeout: 10000 });
  await waitQuiet(page);
}

/** The built's Check again runs several requests one after another, with gaps that waitQuiet can mistake for quiet under load. Its footer buttons stay disabled while it is pending, so wait for that (capped at 4 s: a stuck button is still captured as it is, and fails the gate). Only for that step, so a button disabled by design costs nothing elsewhere. */
// The built actions that disable the footer while their request is pending (Check again, the Stop recorder confirm "Yes, stop", Start recording, Take a snapshot). Not every step: a button disabled by design would cost 4 s on every state.
const PENDING_STEPS = /check again|yes, stop|start recording|take a snapshot/i;
const waitFootEnabled = (page) => page.waitForFunction(() => document.querySelectorAll('.bb-status-pop .foot-r button:disabled').length === 0, null, { timeout: 4000 }).catch(() => {});

export const hooks = {
  containers, formScripts, depthFor: (fixture) => recordingFixture(fixture) ? recordingDepth : undefined, cacheMissingBuilt: true, reusePrototypePage: true,
  // A diagnostic base fixture selects its normal status and pass outcome.
  fixtureFilterDefaults: { screen: 'status', outcome: 'pass', drives: 'real' },
  captureContext: (side) => side === 'built' ? { timezoneId: 'Asia/Dubai' } : {},
  skipControls: Object.fromEntries(toolbar.map((name) => [name, 'Prototype toolbar sets the fixture or explains the demo.'])),
  // The recorder tools in the host row's fold (DEV-1) each open a screen of their own (Apply settings, Snapshot, Charts and so on) that this status prototype does not draw; the prototype buttons are inert. Only on the host row: the same names elsewhere are still crawled.
  // The other kinds of source on the Sources step each open a card of their own (Find on this PC, MongoDB, SQL Server, Files, Blackbox); only the Redis card is drawn here. A name chosen for a source is typed in the Names fold of that list.
  skipControlsOnScreen: { case: Object.fromEntries(['Find on this PC Start here Looks for what is here', 'MongoDB API audit logs and app data The data you investigate', 'SQL Server Slow calls, Query Store The data you investigate', 'Files IIS, app logs, exports', 'Blackbox Machine health over time What the recorder collects', 'Or drop files or a folder here', 'Names (optional)'].map((name) => [name, 'Opens a card or list of the Sources step that this status prototype does not draw (only the Redis card is drawn).'])), 'list-row': Object.fromEntries(['Apply settings', 'Snapshot', 'Remove', 'Charts', 'Diagnostics', 'Use in a case', 'Check connection'].map((name) => [name, 'Opens a screen of its own that the status prototype does not draw (the fold itself is DEV-1).'])) },
  async preparePrototype(page) {
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await page.clock.install({ time: new Date('2026-12-03T16:16:00Z') });
    await page.clock.setFixedTime(new Date('2026-12-03T16:16:00Z'));
  },
  async setupPrototype(page, fixture) {
    await page.evaluate((settings) => {
      for (const key of ['who', 'data', 'prob', 'outcome', 'drives', 'theme', 'screen']) {
        const button = document.querySelector('[data-p="' + key + '"][data-v="' + settings[key] + '"]');
        if (!button) throw new Error('Missing prototype fixture choice: ' + key + '=' + settings[key]);
        if (button.getAttribute('aria-pressed') !== 'true') button.click();
      }
      document.querySelector('.proto').hidden = true;
      document.querySelector('.proto').style.display = 'none';
    }, fixture);
  },
  async settle(page, side, step) {
    if (side === 'proto' && step.action !== 'observe') {
      await page.clock.fastForward(500);
      // The prototype swallows a click made under 400 ms after its last render (a double-click guard). A person waits longer than the faked clock does.
      await page.evaluate('typeof ui !== "undefined" && (ui.t = -1e9)');
    }
    if (side === 'built') await page.locator('[aria-busy=true]:visible').first()
      .waitFor({ state: 'hidden', timeout: 2500 }).catch(() => {});
    if (side === 'built') {
      // The picker asks the recorder what it can record a moment after its card opens, so give that request time to start.
      if (/recording|Redis|MongoDB|Recorder|Done|Save|What to record|Check connection|check again|yes, stop/i.test(step.name)) { await page.waitForTimeout(150); await waitQuiet(page); if (PENDING_STEPS.test(step.name)) await waitFootEnabled(page); }
      await page.getByText(/^Reading what the recorder can record/).first().waitFor({ state: 'hidden', timeout: 5000 }).catch(() => {});
    }
    // The drive is by mouse: a focus ring that only the scripted (prototype) side shows is not a difference, so drop focus from both pictures.
    await page.evaluate(() => { const a = document.activeElement; if (a && a !== document.body && typeof a.blur === 'function') a.blur(); }).catch(() => {});
    // The prototype lets focus scroll its whole pop-up (the hidden live-region paragraph lies outside the body's clip), which hides the header and leaves a blank band: a defect of the prototype, not a design. The built is fixed at the source (position: relative on the body). Put the pop-up back to its top in the prototype picture.
    if (side === 'proto') await page.evaluate(() => { for (let n = document.getElementById('pop'); n; n = n.parentElement) n.scrollTop = 0; window.scrollTo(0, 0); }).catch(() => {});
    // Inner scroll areas of the open dialog start at the same position on both sides, so a scroll offset the click left behind is not a picture difference. The built "Open status" step keeps its carve-out.
    if (!(side === 'built' && step.role === 'button' && step.name === 'Open status: ' + hostName)) {
      await page.evaluate((selector) => {
        const dialog = document.querySelector(selector) ?? document.getElementById('pop');
        if (!dialog) return;
        for (const node of [dialog, ...dialog.querySelectorAll('*')]) {
          if (node.scrollTop > 0) node.scrollTop = 0;
          if (node.scrollLeft > 0) node.scrollLeft = 0;
        }
        return new Promise((resolve) => requestAnimationFrame(() => resolve()));
      }, side === 'built' ? builtDialog : '#pop').catch(() => {});
    }
    // The New case Sources step: the click on Save connection (at the foot of the card) scrolls the built page further than the prototype's, so both pages start at their top, as a person who has just opened the step sees them.
    await page.evaluate(() => {
      const step = document.querySelector('#casew:not([hidden]) .step, .step-body .step');
      if (!step) return;
      for (let node = step.parentElement; node; node = node.parentElement) if (node.scrollTop > 0) node.scrollTop = 0;
      window.scrollTo(0, 0);
      return new Promise((resolve) => requestAnimationFrame(() => resolve()));
    }).catch(() => {});
  },
  // The case card: validation and the saved result depend on what was typed, so its Save is pressed again after each variant.
  repeatFormActions: (screen) => screen.screen === 'case',
  // "Use it for recording" hands over to the Blackbox status screens, which have their own fixtures: the screen it lands on is compared, and not walked again from here.
  leaf: (screen, pending) => (pending.path ?? []).some((step) => step.name === 'Use it for recording'),
  stepKind(control) {
    if (['help', 'g-help'].includes(control.action)) return 'help';
    if (['test', 'save', 'g-check', 'check', 'cw-save', 'tz-save', 'dk-test', 'dk-add', 'dk-save'].includes(control.action)) return 'form-state';
    return undefined;
  },
  formAction(control) {
    return ['test', 'save', 'g-check', 'cw-save', 'cw-back', 'cap-save', 'tz-save', 'dk-test', 'dk-add', 'dk-save'].includes(control.action);
  },
  stateKind(screen, kind) {
    if (screen.lines.some((line) => /Save your changes\?|Stop recording on this PC\?/.test(line))) return 'confirm';
    return kind;
  },
  screenId(screen) {
    if (screen.screen !== 'status') return screen.screen;
    if (!screen.headings.some(({ level }) => level === 3) || !screen.controls.some(({ name }) => name === 'Back')) return 'overview';
    const title = screen.title;
    const guide = screen.headings.find(({ level }) => level === 4)?.text;
    const form = screen.fields.find(({ type }) => ['text', 'password', 'select'].includes(type));
    if (screen.controls.some(({ action }) => action === 'test')) {
      return title + ' form ' + screen.fields.map(({ label }) => label).join(' ');
    }
    if (guide && screen.controls.some(({ action }) => action?.startsWith('g-'))) return title + ' guide ' + guide;
    if (form) return title + ' form ' + screen.fields.map(({ label }) => label).join(' ');
    return title;
  },
  async setupBuilt(page, fixture, url) {
    await page.clock.setFixedTime(new Date('2026-12-03T12:16:00Z'));
    await page.addInitScript((theme) => {
      localStorage.setItem('unravis.theme', theme);
      localStorage.setItem('unravis.timeZone', 'local');
    }, fixture.theme);
    await configureBuilt(page, fixture, url);
  },
  async openBuilt(page, fixture) {
    if (fixture.screen === 'case') return openBuiltCase(page);
    const drawer = page.getByRole('dialog', { name: 'Blackbox', exact: true });
    const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
    if (!await drawer.isVisible()) {
      const more = page.getByRole('button', { name: 'More', exact: true });
      await direct.or(more).filter({ visible: true }).first().waitFor({ timeout: 10000 });
      if (await direct.isVisible()) await direct.click();
      else {
        await more.click();
        await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
      }
    }
    await drawer.getByRole('button', { name: 'Open status: ' + hostName, exact: true }).waitFor({ timeout: 10000 });
  },
  async click(page, side, fixture, step, item) {
    if (side === 'proto') {
      // Both sides scroll the control to the centre of its scroll container so the pictures share one scroll position; the driver then clicks.
      await item.evaluate((node) => { node.scrollIntoView({ block: 'center', inline: 'nearest' }); }, undefined, { timeout: 2000 }).catch(() => {});
      return false;
    }
    if (side === 'built' && !(step.role === 'button' && step.name === 'Open status: ' + hostName)) {
      // Same centring as the prototype side; the item may be hidden or absent, so ignore failures.
      await item.evaluate((node) => { node.scrollIntoView({ block: 'center', inline: 'nearest' }); }, undefined, { timeout: 2000 }).catch(() => {});
    }
    if (side !== 'built' || step.role !== 'button' || step.name !== 'Open status: ' + hostName) return false;
    // Plain clicks only: the gate must not depend on a helper that tracks the app's own markup.
    await item.click();
    const tour = page.locator('section.tour-pop[role="dialog"]');
    if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) {
      await tour.getByRole('button', { name: 'Skip tour' }).click();
    }
    await page.locator(builtDialog).last().waitFor({ state: 'visible', timeout: 10000 });
    return true;
  },
  unreproducible: (fixture, steps) => deviations.find((deviation) => deviation.limit && deviation.applies(fixture, steps))?.id
};
