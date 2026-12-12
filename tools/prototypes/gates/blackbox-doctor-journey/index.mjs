import { configureBuilt, openBuilt } from './built-fixtures.mjs';
import { deviations, endsOn } from './deviations.mjs';

export { deviations };
export const slug = 'blackbox-doctor-journey';
export const protoPath = 'docs/prototypes/blackbox-doctor-journey/index.html';
// nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C (QE): eyes on one pair per distinct screen or state, the rest compared structurally.
export const reviewScopeApproved = true;

// What the prototype's guide would set, one choice per fixture (the guide itself is not the product and is never compared):
//   scen   the state of the PC (SCEN in the prototype's data.js)
//   mode   when Unravis asks Windows to run a step: ok, refused, timeout, partial, noadmin
//   win    the answer at the Windows approval box: yes, no (the prototype's simulated prompt is answered by the gate; the real built box is the
//          recorder's own, and its answer is staged by the fixture's route)
//   speed  how the check itself behaves: fast, rate, blocked, unreadable, old, unavailable, timeout
//   port   the SQL port is read from this PC (found) or not (unread)
//   clip   the clipboard works (ok) or is blocked
//   admin  Unravis was started as administrator (the real app normally is not)
//   entry  the screen the walk starts on: doctor (the check, the way the footer button and Find out why open it), or status (the pop-up's overview, to cross every door)
const base = { scen: 'healthy', mode: 'ok', win: 'yes', speed: 'fast', port: 'found', clip: 'ok', admin: 'no', entry: 'doctor' };
const fixture = (scen, over = {}) => ({ ...base, scen, ...over });

export function fixtures() {
  const list = [
    fixture('healthy'), fixture('healthy', { win: 'no' }), fixture('healthy', { mode: 'refused' }), fixture('healthy', { admin: 'yes' }), fixture('wide'),
    fixture('stopped'), fixture('stopped', { win: 'no' }), ...['refused', 'timeout', 'partial', 'noadmin'].map((mode) => fixture('stopped', { mode })),
    fixture('stopped', { clip: 'blocked' }),
    ...['notinstalled', 'disabled', 'settings', 'folder', 'sqlmissing', 'two', 'login'].map((scen) => fixture(scen)),
    fixture('two', { port: 'unread' }),
    ...['rate', 'blocked', 'unreadable', 'old', 'unavailable', 'timeout'].map((speed) => fixture('stopped', { speed }))
  ];
  return list;
}

// The prototype draws the pop-up's other views (the overview, a card's detail, Collect SQL data, the sign-in form) as stand-ins; they are told apart by what they hold.
const protoBase = { selector: '.dlg[role="dialog"]', screenTitle: '#dt', actionRow: '.dlg-foot', regions: { header: '.dlg-head', body: '.dlg-body', footer: '.dlg-foot' } };
const builtBase = { last: true, screenTitle: '#dt', actionRow: '.pop-foot', regions: { header: '.pop-head', body: '.pop-body', footer: '.pop-foot' } };
const views = [['doctor', '.doc', '[data-doctor], .dc-head, [data-state="failed"]'], ['signin', '.fields', '[data-signin], .bb-conn, form'], ['overview', '.grid', '[data-area-headline]'], ['detail', '*', '*']];
const protoDialogs = views.map(([key, has]) => ({ ...protoBase, key, selector: protoBase.selector + (has === '*' ? '' : ':has(' + has + ')') }));
const builtDialogs = views.map(([key, , has]) => ({ ...builtBase, key, selector: 'dialog.bb-status-pop[open]' + (has === '*' ? '' : ':has(' + has + ')') }));
const clock = '2026-12-11T14:32:30.000Z';

const script = (name, valid, invalid) => ({
  name, cases: { valid, invalid: { ...valid, ...invalid }, empty: Object.fromEntries(Object.keys(valid).map((key) => [key, ''])) }
});
// The port box of the SQL port step (app-found, prefilled, editable) and the sign-in form's own boxes. Test values only.
const formScripts = [
  script('SQL port', { portin: '1655' }, { portin: '99999' }),
  script('SQL sign-in server', { 'f-server': 'WEB-A,1433' }, { 'f-server': 'nosuch' }),
  script('SQL sign-in optional boxes', { 'f-database': 'master', 'f-name': 'Orders reporting' }, {})
];

export const hooks = {
  formScripts,
  containers: { proto: protoDialogs, built: builtDialogs },
  fixtureFilterDefaults: {},
  reusePrototypePage: true,
  // The pop-up's own cards (other than the two that lead to the check) are stand-ins with made-up figures: not walked (documented limit LIM-1).
  skipControls: new Proxy({}, { get: (_, name) => typeof name === 'string' && /^(Redis|MongoDB|Disk space|Gaps|Files|Time zone) |^Open charts$|^Close$|^Start recording$/.test(name) ? 'stand-in of the existing pop-up, compared by the blackbox-status gate' : undefined }),
  // A screen of the pop-up reached by going into a card and then on (Set up SQL recording, the sign-in form) is kept as a state and not walked further.
  leaf: (snapshot, pending) => ['sub', 'sub-door'].includes(endsOn(pending.path)),
  async preparePrototype(page) {
    await page.clock.install({ time: new Date(clock) });
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
  },
  async setupPrototype(page, fixture) {
    // The prototype's own link form opens the check; the guide's choices are then set the way its select boxes and ticks would, before the check is asked.
    page.__fixture = fixture;
    await page.evaluate((f) => {
      S.opts = { clipBlocked: f.clip === 'blocked', runMode: f.mode, portUnread: f.port === 'unread', speed: f.speed, auto: true, autoMs: 36e5 };
      setScen(f.scen);
      S.theme = f.theme === 'light' ? 'light' : 'dark';
      S.pc.elevatedApp = f.admin === 'yes';
      S.pc.hostName = 'web-a';
      S.guide = false;
      render();
      S.ui.drawer = true;
      openDlg('web-a', ['overview'], 'open-weba');
      if (f.entry === 'doctor') openDoctor('status');
      document.querySelector('#pillg').hidden = true;
    }, fixture);
    await settleProto(page, fixture);
  },
  async setupBuilt(page, fixture, url) {
    await page.addInitScript((theme) => { localStorage.setItem('unravis.theme', theme); }, fixture.theme);
    // The prototype's "clipboard blocked" choice: writing to the clipboard is refused, so the person is told to copy by hand.
    if (fixture.clip === 'blocked') await page.addInitScript(() => { Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: () => Promise.reject(new Error('blocked')), readText: () => Promise.reject(new Error('blocked')) } }); const exec = document.execCommand.bind(document); document.execCommand = (name, ...rest) => name === 'copy' ? false : exec(name, ...rest); });
    await configureBuilt(page, fixture, url, clock);
  },
  async openBuilt(page, fixture) {
    await openBuilt(page, fixture);
    await settleBuilt(page);
  },
  async settle(page, side, step) {
    if (side === 'proto') await settleProto(page, page.__fixture);
    else await settleBuilt(page);
    await page.evaluate(() => { const a = document.activeElement; if (a && a !== document.body && typeof a.blur === 'function') a.blur(); }).catch(() => {});
  },
  // A path that ends on one of the pop-up's own screens is the documented limit LIM-1 (compared by blackbox-status), not a comparison.
  unreproducible: (fixture, steps) => deviations.find((deviation) => deviation.limit && deviation.applies(fixture, steps))?.id,
  screenId(screen) {
    return screen.title;
  }
};

/** The prototype side goes on until nothing is pending: the simulated Windows box is answered the way the fixture says, and time passes for the run and the check that follows. */
async function settleProto(page, fixture) {
  for (let turn = 0; turn < 400; turn++) {
    const state = await page.evaluate(() => ({ uac: !!S.ui.uac, busy: !!S.ui.busy, phase: S.doc.phase, checking: !!S.doc.checking, run: !!S.timers.runme && !!S.ui.busy }));
    if (state.uac) {
      await page.evaluate((answer) => document.querySelector(answer === 'no' ? '[data-act="uac-no"]' : '[data-act="uac-yes"]').click(), fixture?.win ?? 'yes');
      continue;
    }
    if (!state.busy && state.phase !== 'running' && !state.checking) break;
    await page.clock.runFor(100);
  }
}

/** The built side: the check, the Windows box and the re-check that follows are the app's own and take real time on this PC. */
async function settleBuilt(page) {
  const pop = page.locator('dialog.bb-status-pop[open]');
  await pop.locator('[data-state="running"], [data-state="waiting"], [data-state="verifying"], .dc-chk').first().waitFor({ state: 'hidden', timeout: 25000 }).catch(() => {});
  await page.waitForTimeout(150);
}
