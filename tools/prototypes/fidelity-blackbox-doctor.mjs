// Drive module for tools/prototypes/fidelity.mjs --drive: the approved "Check this PC" prototype (docs/prototypes/blackbox-doctor-journey/index.html)
// and the built Blackbox status pop-up (demo exe), put into the same named states, one pair at a time.
// Run: node tools/prototypes/fidelity.mjs --proto docs/prototypes/blackbox-doctor-journey/index.html --built "<demo url with #t=token>" \
//        --drive tools/prototypes/fidelity-blackbox-doctor.mjs --out docs/prototypes/fidelity/blackbox-doctor-journey
// The prototype is switched with its own link form (#sc=<situation>:doctor). The built side answers the doctor routes with the same situation
// (page.route; the demo has no real recorder to break), and GET /api/blackbox / this-pc so that this PC is installed. Nothing is installed or run.
// FID_DIST=<folder> serves that folder as the page's files instead of the demo exe's own copy (a build that is not yet inside the exe).
import fs from 'node:fs';
import path from 'node:path';

const MIME = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.woff2': 'font/woff2', '.json': 'application/json' };
const START = ['Run as administrator: unravis-blackbox start'];
const OK = {
  elevation: 'You are running as a normal user.', 'host-service': 'The recorder service is running.', recording: 'The recorder wrote a sample 5 seconds ago.', settings: 'The settings file is valid.',
  'sql-service': 'SQL recording is running.', 'sql-reader': 'The SQL sign-in works.', 'sql-port': 'SQL Server answers on port 1433.', 'sql-install-record': 'The SQL install record is intact.',
  mongo: 'MongoDB is not used here.', redis: 'Redis is not used here.', 'program-folder-rights': 'The program folder rights are right.', leftovers: 'No leftover files.'
};
const ids = Object.keys(OK);
const report = (over = {}) => ({
  supported: true, version: '0.9.1', at: new Date().toISOString(), verdict: 'ok',
  checks: ids.map((id) => { const o = over[id]; return o ? { id, state: o[0], reason: o[1], say: o[2], fix: o[3] ?? [] } : id === 'mongo' || id === 'redis' ? { id, state: 'skipped', reason: 'not-configured', say: OK[id], fix: [] } : { id, state: 'ok', reason: '', say: OK[id], fix: [] }; })
});
const STOPPED = { 'host-service': ['fail', 'stopped', 'The recorder service is installed but not running.', START], recording: ['fail', 'late', 'The recorder has not written a sample for 9 minutes.', START] };
const PORT = ['fail', 'port-not-set', 'The recorder does not know which port SQL Server uses.', ['Run as administrator: unravis-blackbox config set probe.port <port>']];
const GRANT = ['fail', 'login', 'SQL Server refused the recorder sign-in.', ['Run the grant script in SQL Server Management Studio as a SQL administrator.']];

/** name -> { scen: the prototype's situation, trouble: does the headline offer Find out why, over: checks that are not fine } */
const S = {
  // The prototype's healthy PC has the two administrator-only checks skipped (its full-check box), so the built side does too.
  healthy: { scen: 'healthy', trouble: false, over: { 'program-folder-rights': ['skipped', 'needs-admin', 'Reading this needs administrator rights.'], leftovers: ['skipped', 'needs-admin', 'Reading this needs administrator rights.'] } },
  'recorder-stopped': { scen: 'stopped', trouble: true, over: STOPPED },
  'two-problems': { scen: 'two', trouble: true, over: { 'sql-service': ['fail', 'stopped', 'The SQL recording service is not running.', ['Run as administrator: unravis-blackbox start']], 'sql-reader': ['skipped', 'stopped', 'Not checked while the SQL service is stopped.'], 'sql-port': PORT } },
  'sql-login-refused': { scen: 'login', trouble: true, over: { 'sql-reader': GRANT } }
};
export const states = process.env.FID_STATES ? process.env.FID_STATES.split(',').filter((n) => S[n]) : Object.keys(S);

async function protoGo(page, url, scen) {
  await page.goto(url.split('#')[0] + '#sc=' + scen + ':doctor;light');
  await page.reload();
  await page.waitForTimeout(3500);
}

async function builtGo(page, url, st) {
  const base = new URL(url).origin;
  if (process.env.FID_DIST) {
    const dist = path.resolve(process.env.FID_DIST);
    await page.route((u) => u.origin === base && !u.pathname.startsWith('/api'), async (route) => {
      let p = decodeURIComponent(new URL(route.request().url()).pathname);
      if (p === '/' || !path.extname(p)) p = '/index.html';
      const file = path.join(dist, p);
      if (!file.startsWith(dist) || !fs.existsSync(file)) return route.fulfill({ status: 404, body: 'not found' });
      await route.fulfill({ status: 200, contentType: MIME[path.extname(file)] || 'application/octet-stream', body: fs.readFileSync(file) });
    });
  }
  const patch = async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch().catch(() => null);
    const j = res && (await res.json().catch(() => null));
    if (!j) return;
    const pc = j.thisPc ?? ('installed' in j ? j : null);
    if (pc) Object.assign(pc, { installed: true, sqlInstalled: true, sqlRunning: true });
    for (const it of j.items ?? []) {
      if (!it.thisPc) continue;
      it.state = { ...it.state, state: st.trouble ? 'stopped' : 'running', tone: st.trouble ? 'bad' : 'good' };
      it.facts = { ...it.facts, freePercent: 50, gaps: st.trouble ? 3 : 0 };
    }
    await route.fulfill({ response: res, json: j });
  };
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, patch);
  await page.route('**/api/blackbox/this-pc/doctor**', async (route) => {
    const p = new URL(route.request().url()).pathname.replace(/^.*\/doctor/, '') || '/';
    const json = (body, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
    if (p === '/') return json(report(st.over));
    if (p === '/fixes') return json({ fixes: [
      { action: 'start-recorder', title: 'Start the recorder', consent: 'Unravis will ask Windows for permission to start the recorder service on this PC. Nothing else is changed.', needsPort: false, manual: START },
      { action: 'set-sql-port', title: 'Tell the recorder the SQL port', consent: 'Unravis will ask Windows for permission to save the SQL Server port in the recorder settings.', needsPort: true, manual: ['Run as administrator: unravis-blackbox config set probe.port <port>'] }] });
    if (p === '/sql-port') return json({ candidates: [{ instance: 'MSSQLSERVER', port: 1655, source: 'registry', listening: true, dynamic: false }], found: true, say: 'Found SQL Server on port 1655.' });
    return json({}, 404);
  });
  await page.goto('about:blank'); // a fresh page: the check keeps its last answer for 2 minutes inside one page
  await page.goto(url);
  const open = page.getByRole('button', { name: 'Blackbox', exact: true });
  await open.waitFor({ timeout: 20000 });
  await open.click();
  const drawer = page.locator('.blackbox-drawer');
  await drawer.waitFor();
  await drawer.locator('[aria-label^="Open status: "]').first().click();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  const pop = page.locator('dialog.bb-status-pop[open]');
  await pop.locator('[data-area-headline]').waitFor();
  await pop.locator(st.trouble ? '[data-key="doctor-why"]' : '[data-key="doctor-foot"]').click();
  await pop.locator('.dc-head[data-state="result"]').waitFor({ timeout: 15000 });
  // The inventory takes the first drawer it sees over a dialog; the Blackbox drawer is only the dimmed page behind this pop-up, so it is hidden from the count.
  await page.evaluate(() => { const d = document.querySelector('.blackbox-drawer'); if (d) d.style.visibility = 'hidden'; const p = document.querySelector('dialog.bb-status-pop'); if (p) p.style.visibility = 'visible'; });
}

export default async function drive(page, side, name, url) {
  const st = S[name];
  if (!st) throw new Error(`unknown state ${name}`);
  if (side === 'proto') await protoGo(page, url, st.scen);
  else await builtGo(page, url, st);
  await page.waitForTimeout(500);
}
