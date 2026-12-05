import { configureBuilt, builtLimit, hostName } from './built-fixtures.mjs';

export const slug = 'blackbox-status';
export const protoPath = 'web/prototype/blackbox-status-PROTOTYPE.html';

export function fixtures() {
  const combinations = [];
  for (const theme of ['dark', 'light']) {
    for (const who of ['pc', 'other']) {
      for (const data of ['real', 'fine', 'many']) {
        for (const prob of ['none', 'sqlperm', 'redis', 'mongo', 'service']) {
          // Many already causes the same SQL and Redis refusals, on both hosts.
          if (data === 'many' && ['sqlperm', 'redis'].includes(prob)) continue;
          // View-only screens never check. Plain Real/Fine only test typed
          // connections, whose results depend on the inputs, not this switch.
          const outcomeMatters = who === 'pc' && (data === 'many' || prob !== 'none');
          for (const outcome of outcomeMatters ? ['pass', 'same', 'other'] : ['pass']) {
            combinations.push({ who, data, prob, outcome, theme, screen: 'status' });
          }
        }
      }
    }
    // renderCase has one form independent of the fixture switches. Its "Use it
    // for recording" continuation switches to This PC, with the Real defaults.
    combinations.push({ who: 'pc', data: 'real', prob: 'none', outcome: 'pass', theme, screen: 'case' });
  }
  return combinations;
}

const toolbar = (
  'Prototype controls|This PC|Another server|Real|All fine (made up)|Many problems (made up)|None|' +
  'SQL permission missing|Redis password refused|MongoDB sign-in refused|Service not running|' +
  'Fixed|Same problem|Another problem|Dark|Light|Blackbox status|Case: add Redis (proposal)|About this prototype'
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
  script('MongoDB change / whole connection',
    { 'm-uri': 'mongodb://localhost:27017', 'm-usr': 'unravis-bb', 'm-pw': 'test-password' },
    { 'm-uri': 'mongodb://nosuch:27017', 'm-pw': 'wrong' }),
  script('MongoDB login database', { 'm-auth': 'admin' }, {}),
  { name: 'Time zone', choices: ['Arabian Standard Time (UTC+4)', 'UTC (UTC)'], cases: {} },
  script('Case Redis connection', { 'cw-host': '127.0.0.1', 'cw-port': '6379', 'cw-usr': 'unravis-bb',
    'cw-pw': 'test-password', 'cw-name': 'Orders cache' }, { 'cw-host': 'bad host', 'cw-port': '0' }),
  script('Disk / Files retention', { 'c-floor': '10', 'c-gb': '2', 'c-days': '7' }, { 'c-floor': '0', 'c-gb': '0', 'c-days': '0' }),
  script('Recorder lists', { 'p-folders': 'C:\\inetpub\\logs\\LogFiles', 'p-counters': '\\Process(w3wp)\\Page Faults/sec' },
    { 'p-folders': 'relative', 'p-counters': 'invalid' })
];
const dataSelectors = '.facts dd,.card-line,.checked,#hsub,#listrow > p';
const builtDialog = 'dialog.pop[open]';
const builtRow = '.bb-row:has(button[aria-label="Open status: web"])';

const containers = {
  proto: [
    { key: 'status', selector: '#scrim:not([hidden]) #pop', screenTitle: '#dt,#hl', dataSelectors,
      actionRow: '.foot-row', regions: { header: '.pop-head', body: '.pop-body', footer: '.pop-foot' } },
    { key: 'case', selector: '#casew:not([hidden])', screenTitle: '#cwh', dataSelectors,
      actionRow: '.cw-foot', regions: { header: 'h2', body: '.cw-card', footer: '.cw-foot' } },
    { key: 'list-row', title: 'Blackbox host row', selector: '#listrow', drawer: '.drawer', dataSelectors,
      actionRow: 'div:has(> button)', regions: { header: '.row-top', body: 'p', footer: 'div:has(> button)' } }
  ],
  built: [
    { key: 'status', selector: builtDialog, last: true, screenTitle: '[data-area-headline]', dataSelectors: '.bb-facts dd,.bbs-line',
      actionRow: '.shell-foot', regions: { header: '.shell-head', body: '.shell-body', footer: '.shell-foot' } },
    { key: 'list-row', selector: builtRow, drawer: '[role=dialog][aria-label=Blackbox],aside',
      dataSelectors: '.bb-note:nth-of-type(2),.bb-note:nth-of-type(3)', actionRow: '.bb-actions',
      regions: { header: '.bb-row-head', body: '.bb-note', footer: '.bb-actions' } }
  ]
};

export const hooks = {
  containers, formScripts,
  captureContext: (side) => side === 'built' ? { timezoneId: 'Asia/Dubai' } : {},
  skipControls: Object.fromEntries(toolbar.map((name) => [name, 'Prototype toolbar sets the fixture or explains the demo.'])),
  async preparePrototype(page) {
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await page.clock.install({ time: new Date('2026-12-03T16:16:00Z') });
    await page.clock.setFixedTime(new Date('2026-12-03T16:16:00Z'));
  },
  async setupPrototype(page, fixture) {
    await page.evaluate((settings) => {
      for (const key of ['who', 'data', 'prob', 'outcome', 'theme', 'screen']) {
        const button = document.querySelector('[data-p="' + key + '"][data-v="' + settings[key] + '"]');
        if (!button) throw new Error('Missing prototype fixture choice: ' + key + '=' + settings[key]);
        button.click();
      }
      document.querySelector('.proto').hidden = true;
      document.querySelector('.proto').style.display = 'none';
    }, fixture);
  },
  async settle(page, side, step) {
    if (side === 'proto' && step.action !== 'observe') await page.clock.fastForward(500);
    if (side === 'built') await page.locator('[aria-busy=true]:visible').first()
      .waitFor({ state: 'hidden', timeout: 2500 }).catch(() => {});
  },
  stepKind(control) {
    if (['help', 'g-help'].includes(control.action)) return 'help';
    if (['test', 'save', 'g-check', 'check', 'cw-save', 'tz-save'].includes(control.action)) return 'form-state';
    return undefined;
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
    if (guide && screen.controls.some(({ action }) => action?.startsWith('g-'))) return title + ' guide ' + guide;
    return form && screen.controls.some(({ action }) => ['test', 'tz-save'].includes(action)) ? title + ' form' : title;
  },
  async setupBuilt(page, fixture, url) {
    await page.clock.setFixedTime(new Date('2026-12-03T12:16:00Z'));
    await page.addInitScript((theme) => {
      localStorage.setItem('unravis.theme', theme);
      localStorage.setItem('unravis.timeZone', 'local');
    }, fixture.theme);
    await configureBuilt(page, fixture, url);
  },
  async openBuilt(page) {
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
  async click(page, side, fixture, step) {
    if (side !== 'built' || step.role !== 'button' || step.name !== 'Open status: ' + hostName) return false;
    const { openStatus } = await import('../../../e2e/support/bbStatus.ts');
    await openStatus(page, hostName);
    return true;
  },
  unreproducible: builtLimit
};
