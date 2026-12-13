import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { createMachine, PORT_FOUND, SPEED_ANSWERS } from './sim.mjs';

// The built side. The demo app has no real recorder to break, so the doctor routes are answered here (page.route) with the shapes
// internal/server/blackbox_doctor*.go and blackbox_sqlport.go return, from the SAME simulated PC the prototype draws (sim.mjs). The screen,
// its state machine and its timers are the app's own. FID_DIST=<folder> serves that folder as the page's files instead of the app's own
// copy (a web build that is not yet inside the exe); without it the app's embedded files are used.
const MIME = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.woff2': 'font/woff2', '.json': 'application/json' };
export const hostName = 'web-a';
const json = (body, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body), headers: status >= 400 ? { 'x-fidelity-expected': 'the fixture stages this answer' } : {} });

/** The prototype's headline rule (cardsOf in app.js): is something on this PC needing the person? */
export function troubleOf(pc) {
  return pc.host !== 'running' || pc.settings === 'invalid' || pc.folder === 'missing' ||
    (pc.sqlWanted && pc.sqlSvc === 'none') || pc.sqlSvc === 'stopped' || (pc.sqlSvc === 'running' && !pc.grant);
}

async function serveDist(page, base) {
  const dist = process.env.FID_DIST && path.resolve(process.env.FID_DIST);
  if (!dist) return;
  await page.route((url) => url.origin === base && !url.pathname.startsWith('/api'), async (route) => {
    let name = decodeURIComponent(new URL(route.request().url()).pathname);
    if (name === '/' || !path.extname(name)) name = '/index.html';
    const file = path.join(dist, name);
    if (!file.startsWith(dist) || !existsSync(file)) return route.fulfill({ status: 404, body: 'not found' });
    await route.fulfill({ status: 200, contentType: MIME[path.extname(file)] || 'application/octet-stream', body: readFileSync(file) });
  });
}

// The grant the recorder prints for SQL Server (same text as the prototype's data.js, which cites internal/blackbox).
const SQL_GRANT = `-- Run in SSMS as an admin. The Blackbox never runs this for you.
-- Safe to run again: the login is only created when it is missing, and a repeat GRANT changes nothing.
IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'NT SERVICE\\UnravisBlackboxSql')
    CREATE LOGIN [NT SERVICE\\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;
GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\\UnravisBlackboxSql];
-- SQL Server 2019 and older: use VIEW SERVER STATE instead.
GRANT VIEW ANY DATABASE TO [NT SERVICE\\UnravisBlackboxSql];`;

// The recorder's own catalogue (internal/blackbox/doctor_fix.go, fixCatalogue), word for word.
export const FIX_CATALOGUE = [
  { action: 'start-recorder', title: 'Start the Blackbox recorder', consent: 'Unravis will ask Windows for administrator approval, then start the Blackbox recorder service on this PC. It only starts the service; nothing else is changed.', needsPort: false, manual: ['unravis-blackbox start'] },
  { action: 'install-sql', title: 'Add the SQL reader service', consent: 'Unravis will ask Windows for administrator approval, then add the small Blackbox SQL reader service and set it to sign in to SQL Server as its own Windows identity (NT SERVICE\\UnravisBlackboxSql). It only runs when no SQL reader service exists yet, does not change any existing SQL login, role or permission, and does not start recording yet.', needsPort: false, manual: ['unravis-blackbox install-sql'] },
  { action: 'set-sql-port', title: 'Save the SQL Server port', consent: 'Unravis will ask Windows for administrator approval, then save the SQL Server port you confirm (it is written into the Blackbox settings and replaces the SQL instance name there; the recorder restarts to use it).', needsPort: true, manual: ['unravis-blackbox config set probe.port <number>'] },
  { action: 'update-recorder', title: 'Update the Blackbox recorder', consent: 'Unravis will ask Windows for administrator approval, then replace the Blackbox recorder program on this PC with the one that came with Unravis, and start the recorder again if it was running. Your settings, key and recordings are kept.', needsPort: false, manual: ['unravis-blackbox update'] },
  { action: 'apply-settings', title: 'Save the Blackbox settings again', consent: 'Unravis will ask Windows for administrator approval, then save the current Blackbox settings again and restart the recorder. The settings are not changed.', needsPort: false, manual: ['unravis-blackbox apply'] },
  { action: 'enable-sql', title: 'Turn on the SQL reader service', consent: 'Unravis will ask Windows for administrator approval, then start the Blackbox SQL reader service that is already installed on this PC, and clear its "switched off" mark so it keeps recording. It does not run the SQL Server grant and does not change any SQL Server setting. Run the grant in SSMS first. If the reader was stopped for using too much of the server, it may stop itself again.', needsPort: false, manual: ['unravis-blackbox enable-sql'] },
  { action: 'repair-service', title: 'Make the recorder service start by itself and restart after a failure', consent: 'Unravis will ask Windows for administrator approval, then set the Blackbox recorder service to start by itself when Windows starts, and to restart itself after a failure. Nothing else about the service is changed, and the service is not started. If someone turned it off on purpose, this undoes that.', needsPort: false, manual: [
    'sc.exe config UnravisBlackbox start= auto',
    'sc.exe failure UnravisBlackbox reset= 86400 actions= restart/5000/restart/15000/restart/60000',
    'sc.exe failureflag UnravisBlackbox 1'
  ] },
  { action: 'repair-sql-service', title: 'Make the SQL reader service start by itself and restart after a failure', consent: 'Unravis will ask Windows for administrator approval, then set the Blackbox SQL reader service to start by itself when Windows starts, and to restart itself after a failure. Nothing else about the service is changed, and the service is not started. If someone turned it off on purpose, this undoes that.', needsPort: false, manual: [
    'sc.exe config UnravisBlackboxSql start= auto',
    'sc.exe failure UnravisBlackboxSql reset= 86400 actions= restart/5000/restart/15000/restart/60000',
    'sc.exe failureflag UnravisBlackboxSql 1'
  ] }
];

export async function configureBuilt(page, fixture, url, clock) {
  const target = new URL(url);
  if (target.protocol !== 'http:' || target.hostname !== '127.0.0.1' || target.username || target.password) throw new Error('The doctor gate needs an HTTP 127.0.0.1 URL');
  await page.clock.setFixedTime(new Date(clock));
  const machine = createMachine(fixture);
  page.__machine = machine;
  await serveDist(page, target.origin);
  // This PC is installed and has the SQL service, on top of the demo's own list; the card state follows the simulated machine.
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const body = await res.json();
    const pc = body.thisPc ?? ('installed' in body ? body : null);
    if (pc) Object.assign(pc, { installed: true, sqlInstalled: true, sqlRunning: true, sqlGrantScript: SQL_GRANT });
    const trouble = troubleOf(machine.pc);
    for (const item of body.items ?? []) if (item.thisPc) {
      item.state = { ...item.state, state: trouble ? 'stopped' : 'running', tone: trouble ? 'bad' : 'good' };
      item.facts = { ...item.facts, freePercent: 50, gaps: trouble ? 3 : 0 };
    }
    await route.fulfill({ response: res, json: body });
  });
  await page.route('**/api/blackbox/this-pc/doctor**', async (route) => {
    const request = route.request();
    const requestUrl = new URL(request.url());
    const sub = requestUrl.pathname.replace(/^.*\/doctor/, '') || '/';
    machine.calls.push(request.method() + ' ' + sub + requestUrl.search);
    if (sub === '/' ) {
      const answer = SPEED_ANSWERS[fixture.speed];
      // The prototype lets the re-check after a change through (runforme) and only lets the person's own checks fail.
      if (answer && !requestUrl.searchParams.has('quiet') && !requestUrl.searchParams.has('only')) return route.fulfill(json(answer.body, answer.status));
      return route.fulfill(json(machine.report(false)));
    }
    // The recorder's own catalogue (internal/blackbox/doctor_fix.go, fixCatalogue), word for word.
    if (sub === '/fixes') return route.fulfill(json({ fixes: FIX_CATALOGUE }));
    if (sub === '/sql-port') {
      return route.fulfill(json(fixture.port === 'unread'
        ? { candidates: [], found: false, say: 'Could not read the SQL Server port from this PC.' }
        : { candidates: [{ instance: 'MSSQLSERVER', port: PORT_FOUND, source: 'registry', listening: true, dynamic: false }], found: true, say: 'Found SQL Server on port ' + PORT_FOUND + '.' }));
    }
    if (sub === '/fix') {
      const body = request.postDataJSON() ?? {};
      const end = machine.fix(body.action, body.port);
      const verify = end.outcome === 'done' ? machine.report(false).checks.map(({ id, state }) => ({ id, state })) : [];
      return route.fulfill(json({ result: { action: body.action, outcome: end.outcome, reason: end.reason, say: end.say, next: end.next ?? '', manual: [] }, verify }));
    }
    if (sub === '/full-check') {
      // The full check is refused the same ways as a fix, with the recorder's own words for each.
      const end = machine.fix('full-check');
      if (end.outcome !== 'done' && end.outcome !== 'partial') return route.fulfill(json({ outcome: end.outcome, reason: end.reason, say: end.say, next: end.next ?? '', manual: [] }));
      return route.fulfill(json({ outcome: 'done', elevated: true, report: machine.report(true) }));
    }
    return route.fulfill({ status: 404, contentType: 'text/plain', body: 'not found' });
  });
  await page.route('**/api/blackbox/this-pc/snapshot', (route) => route.fulfill(json({ dir: 'C:\\ProgramData\\UnravisBlackbox\\snapshots\\x', bytes: 1258291, recordings: 3, logs: 2 })));
}

/** From the app's start page to the Check this PC screen, by the same buttons a person presses. */
export async function openBuilt(page, fixture) {
  const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
  const more = page.getByRole('button', { name: 'More', exact: true });
  await direct.or(more).filter({ visible: true }).first().waitFor({ timeout: 15000 });
  if (await direct.isVisible()) await direct.click();
  else { await more.click(); await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click(); }
  const drawer = page.locator('.blackbox-drawer');
  await drawer.waitFor();
  await drawer.locator('[aria-label^="Open status: "]').first().click();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  const pop = page.locator('dialog.bb-status-pop[open]');
  await pop.locator('[data-area-headline]').waitFor();
  if (fixture.entry === 'status') return;
  const trouble = troubleOf(page.__machine.pc);
  await pop.locator(trouble ? '[data-key="doctor-why"]' : '[data-key="doctor-foot"]').click();
  await pop.locator('.dc-head, [data-state="failed"]').first().waitFor({ timeout: 25000 });
}
