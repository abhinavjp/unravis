export const hostName = 'web';
// The port the case card's reachability probe finds closed (the prototype uses the same rule); every other address answers.
export const unreachablePort = 6390;
const snap = {
  host: 'DESKTOP-QQDVSD1', version: '0.1.0-rc.79', intervalSeconds: 15, keepDays: 7, maxGB: 2,
  bytes: 100 * 1024 * 1024, minFreePercent: 10, files: 149, samples: 25759, gaps: 682,
  longestGapSeconds: 21.6 * 3600, freePercent: 63, freeGB: 349.6,
  firstSample: '2026-11-26T08:00:00Z', lastSample: '2026-12-03T12:14:00Z',
  folder: 'D:\\UnravisBlackbox', timeZone: 'Arabian Standard Time'
};

const savedSql = [
  { id: 's1', label: 'Orders reporting (example)', server: 'sql01', host: 'sql01', port: 1433, auth: 'sql',
    username: 'blackbox_reader', database: 'master', encrypt: 'mandatory', trustServerCertificate: false, hasPassword: true },
  { id: 's2', label: 'Billing server (example)', server: '192.168.4.2,1655', host: '192.168.4.2', port: 1655, auth: 'sql',
    username: 'report_user', database: '', encrypt: 'optional', trustServerCertificate: false, hasPassword: true },
  { id: 's3', label: 'This PC (SQL Express) (example)', server: '.\\SQLEXPRESS', host: '.\\SQLEXPRESS', port: 1433, auth: 'windows',
    username: '', database: '', encrypt: 'optional', trustServerCertificate: true, hasPassword: false }
].map((entry) => ({ ...entry, savedAt: snap.lastSample }));

const savedMongo = [
  { id: 'm1', label: 'Local MongoDB (example)', uri: 'mongodb://localhost:27017', username: '', authSource: '', tlsMode: 'off', hasCredentials: false },
  { id: 'm2', label: 'Orders database (example)', uri: 'mongodb://mongo01:27017', username: 'unravis-bb', authSource: 'admin', tlsMode: 'off', hasCredentials: true },
  { id: 'm3', label: 'Staging cluster (example)', uri: 'mongodb://stage-mongo:27018', username: 'reader', authSource: 'admin', tlsMode: 'uri', hasCredentials: true }
].map((entry) => ({ ...entry, lastUsedAt: snap.lastSample, collection: '', caCertificate: '' }));

const savedRedis = [
  { id: 'r1', label: 'This PC (Memurai) (example)', host: '127.0.0.1', port: 6379, username: 'unravis-bb', hasPassword: true },
  { id: 'r2', label: 'Test Redis (example)', host: '127.0.0.1', port: 6380, username: '', hasPassword: false },
  { id: 'r3', label: 'Orders cache (example)', host: '10.0.0.5', port: 6379, username: 'reader', hasPassword: true }
].map((entry) => ({ ...entry, savedAt: snap.lastSample }));

// Under a full parallel run the built app can answer slowly: one long wait and one retry before it counts as a tooling error.
// A long full run opens many short connections to the built app, so Windows can run out of local ports for a moment (EADDRINUSE, EADDRNOTAVAIL, ECONNRESET, ENOBUFS): wait and try again, up to six times, before it counts as a tooling error.
async function fetchRoute(route, options = {}) {
  for (let attempt = 0; ; attempt++) {
    try { return await route.fetch({ timeout: 90000, ...options }); } catch (error) {
      const text = String(error);
      if (/Timeout/i.test(text) && attempt < 1) continue;
      if (/EADDRINUSE|EADDRNOTAVAIL|ECONNRESET|ENOBUFS/.test(text) && attempt < 6) { await new Promise((resolve) => setTimeout(resolve, 1000 * (attempt + 1))); continue; }
      throw error;
    }
  }
}

export async function configureBuilt(page, fixture, url) {
  const { who, data, prob, outcome } = fixture;
  // A request still in flight when a capture ends is cut off by the closing page (including a response body disposed while the handler reads it): that is the end of the capture, not a failure of the flow.
  const addRoute = page.route.bind(page);
  page.route = (matcher, handler, options) => addRoute(matcher, async (route, request) => {
    try { return await handler(route, request); } catch (error) {
      if (/Request context disposed|Response has been disposed|has been closed|Target closed/i.test(String(error))) return undefined;
      // The PC could not reach the built app at all: the page records a failed request, so only this state fails and is taken again (see capture.mjs).
      // Thrown from a route handler it would end the whole run.
      if (/route\.fetch: /.test(String(error))) return route.abort('connectionfailed').catch(() => {});
      throw error;
    }
  }, options);
  const many = data === 'many';
  const fine = data === 'fine';
  const sqlDenied = many || prob === 'sqlperm';
  const redisState = many || prob === 'redis' ? 'password-refused' : fine ? 'ok' : 'not-installed';
  const mongoState = prob === 'mongo' ? 'auth-refused' : many ? 'down' : fine ? 'ok' : 'not-installed';
  const kind = ['redis', 'mongo'].includes(prob) ? prob : 'sql';
  const reasonCode = outcome === 'pass' ? 'ok' : outcome === 'other'
    ? (kind === 'sql' ? 'windows_auth' : 'permission_missing')
    : (kind === 'sql' ? 'permission_missing' : 'login_refused');
  // The sentences the server really sends for these reasons (internal/dbcheck/result.go), worded for the area they are about.
  const plainOf = (area, code) => ({
    ok: 'Connection works.',
    login_refused: { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' }[area] + ' was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired.',
    // The recorder reporting that SQL Server has no such login maps to this reason (internal/dbcheck/map.go FromRecorderSQL, reason 'login').
    windows_auth: 'Windows sign-in did not work. This PC or account may not be allowed on that server.',
    permission_missing: 'The sign-in works, but this login is missing a right the Blackbox needs to read. A server admin has to grant it.'
  })[code];
  const reasonOf = (area) => outcome === 'pass' ? 'ok' : outcome === 'other' ? (area === 'sql' ? 'windows_auth' : 'permission_missing') : (area === 'sql' ? 'permission_missing' : 'login_refused');
  const plain = plainOf(kind, reasonCode);

  // Blackbox mutations must be handled by fixture routes. Keep background
  // analysis available and stub UI presence so neither produces a false failure.
  const origin = new URL(url).origin;
  await page.route('**/*', async (route) => {
    const request = route.request();
    const address = new URL(request.url());
    if (address.origin === origin) {
      if (['GET', 'HEAD', 'OPTIONS'].includes(request.method())) return route.fallback();
      if (request.method() === 'POST' && address.pathname === '/api/ui/presence') return route.fulfill({ json: { ok: true } });
      if (request.method() === 'POST' && ['/api/analyze', '/api/breakdown'].includes(address.pathname)) return route.fallback();
      // HOTFIX-TRUST (BL-1208): the form asks the server whether a typed SQL server is this PC. The question is read-only and answers one flag, so the real built server answers it.
      if (request.method() === 'POST' && address.pathname === '/api/blackbox/this-pc/sql/this-pc') return route.fallback();
    }
    return route.fulfill({ status: 501, json: { error: 'No fidelity fixture for ' + request.method() + ' ' + address.pathname } });
  });
  // The charts window asks for the recording's readings. This fixture has none, so the share "does not answer": a staged refusal the window is meant to show, not a failed request.
  await page.route('**/api/blackbox/*/series', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    return route.fulfill({ status: 502, headers: { 'x-fidelity-expected': '1' }, json: { error: 'The recording share did not answer.', reason: 'unreachable', what: 'The recording share did not answer.', next: 'Check that the share is reachable, then press Try again.' } });
  });
  // The Coverage window (DEV-25, a stand-in in the prototype) asks for the recording's coverage. This fixture has no recording to read, so the
  // window gets a staged refusal it is meant to show, not a failed request. Its content is not compared (covered on both sides).
  await page.route('**/api/blackbox/*/coverage', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    return route.fulfill({ status: 502, headers: { 'x-fidelity-expected': '1' }, json: { error: 'Unravis could not read the recording from that computer.', reason: 'unreadable' } });
  });
  // The Server details window (DEV-27) asks for the recorded server facts. The demo behind this gate records none, so the window gets the same
  // staged refusal as Coverage, not a failed request. Its content is covered by the window's own tests, not by this comparison.
  await page.route('**/api/blackbox/*/facts', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    return route.fulfill({ status: 502, headers: { 'x-fidelity-expected': '1' }, json: { error: 'Unravis could not read the recording from that computer.', reason: 'unreadable' } });
  });
  let stopped = false, started = false, diskFreed = false;
  // Keep the last recorder restart active through the capture.
  let restartReason = '';
  for (const [path, body, flag] of [['this-pc/snapshot', { dir: snap.folder + '\\snapshots\\status-2026-12-03-1616.json', bytes: 2048, recordings: 1, logs: 0 }], ['this-pc/stop', { ok: true, started: false }, true], ['this-pc/start', { ok: true, started: true }, false]]) {
    await page.route('**/api/blackbox/' + path, async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      if (flag !== undefined) stopped = flag;
      if (path === 'this-pc/start') { started = true; restartReason = 'start'; }
      if (path === 'this-pc/stop') restartReason = 'stop';
      return route.fulfill({ json: body });
    });
  }
  // The whole-connection form's test (MongoDB) is answered the way the prototype's own check is: it passes, unless the typed words say "wrong" or "bad".
  await page.route('**/api/connections/test', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    if (/wrong|bad/i.test((body.password ?? '') + ' ' + (body.username ?? ''))) {
      return route.fulfill({ status: 401, headers: { 'x-fidelity-expected': '1' }, json: { error: plainOf('mongo', 'login_refused'), code: 'login_refused' } });
    }
    return route.fulfill({ json: { databases: [] } });
  });

  // What to record: the saved choice lives in the fixture, so a save is read back the way the recorder would answer.
  const records = {};
  await page.route(/\/api\/blackbox\/this-pc\/record(\?.*)?$/, async (route) => {
    const request = route.request();
    if (request.method() === 'POST') {
      const body = request.postDataJSON();
      records[body.area] = body;
      restartReason = 'level';
      return route.fulfill({ json: { ok: true, changed: true, wrote: true, added: body.tick ?? [], removed: body.untick ?? [], customTicks: (body.tick?.length ?? 0) + (body.untick?.length ?? 0) > 0 } });
    }
    const response = await fetchRoute(route);
    const view = await response.json();
    const area = new URL(request.url()).searchParams.get('area') ?? view.area;
    const saved = records[area];
    if (!saved) return route.fulfill({ response, json: view });
    const changes = (saved.tick?.length ?? 0) + (saved.untick?.length ?? 0);
    const catalog = await (await fetchRoute(route, { url: new URL('/api/blackbox/items', request.url()).href, method: 'GET' })).json();
    const start = catalog.areas?.[area]?.startingPoints?.find((point) => point.id === saved.startingPoint)?.itemIds ?? view.selected ?? [];
    const selected = [...new Set([...start, ...(saved.tick ?? [])])].filter((id) => !(saved.untick ?? []).includes(id));
    return route.fulfill({ response, json: { ...view, startingPoint: changes ? 'custom' : saved.startingPoint, basedOn: saved.startingPoint, custom: changes > 0, changes, selected } });
  });
  // The saved-connection screen of the SQL Server form lists the servers it can use; none are saved in the fixtures.
  await page.route('**/api/servers', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    return route.fulfill({ json: { items: [] } });
  });
  // BL-1073: the Settings changes tab. The same two made-up changes the prototype lists.
  await page.route('**/api/blackbox/this-pc/config-history', async (route) => route.fulfill({ json: { verified: true, pending: false, undo: 3, changes: [
    { seq: 3, at: '2026-12-02T12:16:00Z', who: 'local-admin', detail: 'collector processes every 30 s', result: 'applied' },
    { seq: 2, at: '2026-12-01T12:16:00Z', who: 'local-admin', detail: 'collector iis off', result: 'applied' },
  ] } }));
  await page.route('**/api/blackbox/this-pc/config-rollback', async (route) => route.fulfill({ json: { ok: true, restarted: false } }));
  await page.route('**/api/local/open-folder', async (route) => route.fulfill({ json: { opened: true } }));
  const { stubWorld } = await import('../../../e2e/support/bbStatus.ts');
  const world = await stubWorld(page, kind, { ok: outcome === 'pass', reasonCode, plain });
  // Observe the apply before the shared fixture answers it. Keep the restart flag set through the capture.
  await page.route(/\/api\/blackbox\/this-pc\/apply$/, async (route) => {
    if (route.request().method() === 'POST') restartReason = 'apply';
    return route.fallback();
  });
  // The prototype's saved lists are samples shown only outside the Real data (demo(): [] when data is real). Connections saved in this visit
  // (Redis from the case card, and "Save this connection" on the SQL, Redis and MongoDB forms) join the list, as the server would return them.
  const demo = (list) => (data === 'real' ? [] : list);
  const savedHere = [];
  const sqlHere = [];
  const mongoHere = [];
  // A save of a connection already in the list updates that entry (the real store matches on the address and login): a sample entry is matched too, so it is not listed twice.
  const addTo = (list, entry, same, samples = []) => {
    const sample = samples.find(same);
    if (sample) { entry.id = sample.id; return entry; }
    const at = list.findIndex(same); if (at >= 0) { entry.id = list[at].id; list[at] = entry; } else list.push(entry); return entry;
  };
  for (const [endpoint, json, here] of [
    ['sql-connections', demo(savedSql), sqlHere],
    ['redis-connections', demo(savedRedis), savedHere],
    ['connections/recent', demo(savedMongo), mongoHere]
  ]) {
    await page.route('**/api/' + endpoint, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      return route.fulfill({ json: [...json, ...here] });
    });
  }
  // POST /api/sql-connections, /api/redis-connections and /api/connections/remember answer like the real server: the saved entry, without a password.
  await page.route('**/api/sql-connections', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    const [host, port] = String(body.server ?? '').split(',');
    const entry = { id: 'sn' + (sqlHere.length + 1), label: body.label, server: body.server, host, port: Number(port) || 1433, auth: body.auth, username: body.username ?? '', database: body.database ?? '', encrypt: body.encrypt, trustServerCertificate: !!body.trustServerCertificate, hasPassword: !!body.password && body.rememberPassword !== false, savedAt: snap.lastSample };
    return route.fulfill({ json: addTo(sqlHere, entry, (row) => row.server === entry.server && row.auth === entry.auth && row.username === entry.username, demo(savedSql)) });
  });
  await page.route('**/api/redis-connections', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    const entry = { id: 'rn' + (savedHere.length + 1), label: body.label, host: body.host, port: body.port, username: body.username, hasPassword: !!body.password && body.rememberPassword !== false, savedAt: snap.lastSample };
    return route.fulfill({ json: addTo(savedHere, entry, (row) => row.host === entry.host && row.port === entry.port && row.username === entry.username, demo(savedRedis)) });
  });
  await page.route('**/api/connections/remember', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    const c = body.connection ?? {};
    const entry = { id: 'mn' + (mongoHere.length + 1), label: body.label, uri: c.uri, username: c.username ?? '', authSource: c.authSource ?? '', tlsMode: c.tlsMode ?? 'off', caCertificate: '', collection: body.collection ?? '', hasCredentials: !!(c.username || c.password), lastUsedAt: snap.lastSample };
    return route.fulfill({ json: addTo(mongoHere, entry, (row) => row.uri === entry.uri && row.username === entry.username, demo(savedMongo)) });
  });
  if (fixture.screen === 'case') {
    // The new-case wizard's Redis card: "Save connection" saves to the Redis list (the answer carries no password, only whether one was kept),
    // then the address is probed. The probe's rule, the same as the prototype's: nothing listens on unreachablePort, every other address answers.
    await page.route('**/api/probe/reachable', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      const body = route.request().postDataJSON() ?? {};
      return route.fulfill({ json: body.port === unreachablePort ? { reachable: false, reason: 'refused' } : { reachable: true, reason: '' } });
    });
  }
  // The outcome ("Fixed", "Same problem", "Another problem") answers only the fix of the area that has the problem. Setting up or saving
  // any other area works as in the "Fixed" case (MongoDB being switched off, as in the many-problems data, is fixed by its address, not by a sign-in), so a flow on a healthy area does not depend on it.
  const problem = { sql: many || prob === 'sqlperm', redis: many || prob === 'redis', mongo: prob === 'mongo' };
  const worksFor = (area) => !problem[area] || outcome === 'pass';
  await page.route('**/api/blackbox/check-connection', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    // A Redis test typed into the whole-connection form (it names a host) is answered like the prototype's: it passes unless the typed words say "wrong" or "bad".
    const wholeForm = body.kind === 'redis' && body.host;
    if (wholeForm && /wrong|bad/i.test((body.password ?? '') + ' ' + (body.username ?? ''))) {
      return route.fulfill({ json: { kind: body.kind, tookMs: 5, nextStep: { label: '', action: '' }, ok: false, reasonCode: 'login_refused', plain: plainOf('redis', 'login_refused') } });
    }
    // The form's Test only and the check after Save read what the recorder holds (the login as it is): with no access and no fix run yet it still cannot read.
    // The card's own Check connection and the access guide answer "Fixed"; only a check made from the open whole-connection form is refused here.
    // "Test again" under the script is asked after the script was run: the prototype's `sql-again` answers it with the outcome ("Fixed" passes). The request is the same as Test only's
    // (the server takes no extra field), so the fixture reads which button is pressed.
    const testAgain = outcome === 'pass' && await page.evaluate(() => document.activeElement?.getAttribute('data-key') === 'sql-again').catch(() => false);
    if (body.kind === 'sql' && body.thisPc && sqlDenied && !testAgain && !world.sent.includes('check:sql') && await page.locator('#f-srv').count() > 0) {
      return route.fulfill({ json: { kind: 'sql', tookMs: 5, nextStep: { label: '', action: '' }, ok: false, reasonCode: 'permission_missing', plain: plainOf('sql', 'permission_missing') } });
    }
    if (problem[body.kind] && !wholeForm) {
      world.sent.push('check:' + body.kind);
      const code = reasonOf(body.kind);
      return route.fulfill({ json: { kind: body.kind, tookMs: 5, nextStep: { label: '', action: '' }, ok: outcome === 'pass', reasonCode: code, plain: plainOf(body.kind, code) } });
    }
    world.sent.push('check:' + body.kind);
    return route.fulfill({ json: { kind: body.kind, tookMs: 5, nextStep: { label: '', action: '' }, ok: true, reasonCode: 'ok', plain: 'Connection works.' } });
  });
  // A SQL sign-in typed and saved in this visit: the recorder then reports that method, and the app shows the name it was given (its own record).
  const sqlSet = { value: null };
  // The person is setting up the very login that was just denied ("Same problem"): the server refuses it. A fix that works ("Fixed"), another login ("Another problem") or a login that was never denied is accepted.
  const sameDeniedLogin = () => sqlDenied && outcome === 'same';
  await page.route(/\/api\/blackbox\/this-pc\/sql\/setup$/, async (route) => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON() ?? {};
      sqlSet.value = body.mode === 'login' ? { windows: false, server: body.server ?? 'sql01', user: body.username ?? 'blackbox_reader' } : { windows: true };
      // The server refuses to turn SQL on for a login that cannot read the health numbers (409, with the access report), and saves nothing.
      if (sameDeniedLogin()) return route.fulfill({ status: 409, json: { ok: false, reason: 'access', error: 'This login is not ready for the Blackbox, so nothing was changed.', report: { reached: true, checks: [], ready: false, verdict: 'needs-grant', script: '-- grant', writableDatabases: 0 } } });
    }
    return route.fallback();
  });
  const savedAreas = new Set();
  // Whether the last saved Redis or MongoDB connection kept a password (typed now, or the saved one kept): the card's "Sign-in" line follows it.
  const passwords = {};
  for (const kind of ['redis', 'mongo']) {
    await page.route(new RegExp('/api/blackbox/this-pc/' + kind + '/credential/clear$'), async (route) => {
      if (route.request().method() === 'POST') { passwords[kind] = false; savedAreas.add(kind); }
      return route.fallback();
    });
    await page.route(new RegExp('/api/blackbox/this-pc/' + kind + '/credential$'), async (route) => {
      if (route.request().method() === 'POST') { const body = route.request().postDataJSON() ?? {}; passwords[kind] = !!(body.password || body.savedId); savedAreas.add(kind); restartReason = 'keeper-handover'; }
      return route.fallback();
    });
  }
  // Which drives to watch (FID-22). The drives of this PC and the share are the prototype's own numbers (dkWorld, dkReach in the prototype), as bytes.
  // The saved choice lives here, so a save is read back by the next GET like the recorder would answer it.
  const gb = (value) => Math.round(value * 1e9);
  const driveSet = fixture.drives ?? 'real';
  const nowIso = '2026-12-03T12:16:00Z';
  const lastGoodIso = '2026-12-03T12:12:00Z'; // "4 min ago" on the built page's frozen clock (12:16 UTC)
  const sharePath = '\\\\fileserver\\backups';
  const pathKey = (path) => path.toLowerCase();
  const driveList = () => {
    const six = driveSet === 'real';
    const rows = [
      { letter: 'C', label: 'Windows', type: 'fixed', system: true, free: data === 'real' && six ? 23.0 : 319.2, total: 448.6 },
      { letter: 'D', label: 'NonWindows', type: 'fixed', system: false, free: many && !diskFreed ? 44.5 : 349.6, total: 550.5, recording: true }
    ];
    if (!six) rows.push({ letter: 'E', label: 'Backup', type: 'fixed', system: false, free: driveSet === 'full' ? 38.2 : 730.0, total: 931.5 },
      { letter: 'F', label: 'USB stick', type: 'removable', system: false, free: 30.1, total: 59.5 });
    return rows;
  };
  const driveBody = (row) => ({ letter: row.letter, label: row.label, type: row.type, system: row.system, freeBytes: gb(row.free), totalBytes: gb(row.total) });
  const drivesView = () => driveList().map((row) => ({ ...driveBody(row), pickable: row.type === 'fixed', ...(row.recording ? { recording: true } : {}),
    ...(row.type === 'fixed' ? {} : { note: 'Not offered: it can be unplugged. To watch it anyway, add its path below.' }) }));
  // The simulated reach of a path, as the prototype's dkReach: a name with nosuch, down, offline, denied or private does not answer.
  const hashOf = (text) => { let h = 0; for (const c of text.toLowerCase()) h = (h * 31 + c.charCodeAt(0)) >>> 0; return h; };
  const reasonOf2 = (path) => /offline/i.test(path) ? 'unavailable' : /denied|private/i.test(path) ? 'accessDenied' : 'notFound';
  const reach = (path) => {
    if (/nosuch|down|offline|denied|private/i.test(path)) return { ok: false };
    if (/^[A-Za-z]:/.test(path)) { const row = driveList().find((d) => d.letter === path[0].toUpperCase()); return row ? { ok: true, total: gb(row.total), free: gb(row.free) } : { ok: false }; }
    if (/^\\\\fileserver\\backups/i.test(path)) return { ok: true, total: gb(3600), free: gb(1580) };
    const h = hashOf(path), total = [500, 1000, 2000, 4000][h % 4];
    return { ok: true, total: gb(total), free: gb(Math.round(total * (30 + h % 50) / 10) / 10) };
  };
  const slowPaths = new Set(driveSet === 'slow' ? [pathKey(sharePath)] : []);
  const deadPaths = new Set(driveSet === 'share' ? [pathKey(sharePath)] : []);
  const kindOf = (path) => path.startsWith('\\\\') ? 'share' : 'folder';
  let choice = { mode: driveSet === 'real' ? 'recording' : 'all', letters: [], shares: driveSet === 'share' || driveSet === 'slow' ? [sharePath] : [] };
  let choiceSaved = driveSet !== 'real';
  const copyChoice = (value) => ({ mode: value.mode, letters: [...value.letters], shares: [...value.shares] });
  // One spelling of a path (the prototype's dkNormX): capital drive letter, no repeated or trailing backslashes, . and .. resolved.
  const normPath = (raw) => {
    const text = raw.trim(), unc = text.startsWith('\\\\'); let rest = unc ? text.slice(2) : text, drive = '';
    if (!unc && /^[A-Za-z]:/.test(rest)) { drive = rest[0].toUpperCase() + ':'; rest = rest.slice(2); }
    const keep = unc ? 2 : 0, out = []; let above = false;
    for (const part of rest.split('\\')) { if (part === '' || part === '.') continue; if (part === '..') { if (out.length > keep) out.pop(); else if (unc) above = true; } else out.push(part); }
    return { path: unc ? '\\\\' + out.join('\\') : drive + '\\' + out.join('\\'), above };
  };
  const fullPath = 'Use a full path such as \\\\fileserver\\backups or D:\\Archive. ';
  // The server's validation sentences (docs/blackbox/FID-22-api.md section 6; the prototype's dkCheckPath). Returns '' when the path is fine.
  const pathProblem = (raw) => {
    const text = raw.trim();
    if (!text) return 'Type a path, such as \\\\fileserver\\backups.';
    if (/[\r\n;`]|&&|\$\(|^(rm|del|cmd|powershell|curl|wget)\s/i.test(text)) return 'That looks like a script, not a path.';
    if (text.length > 260) return 'A path can have up to 260 characters.';
    if (text.includes('/')) return 'Use backslashes (\\), not slashes (/). For example \\\\fileserver\\backups.';
    const unc = text.startsWith('\\\\'), local = /^[A-Za-z]:/.test(text);
    if (!unc && !local) {
      if (text[0] === '\\') return fullPath + 'Yours starts with one backslash. A server name starts with two.';
      if (/^\.\.?(\\|$)/.test(text)) return fullPath + 'Yours is a relative path, so it does not say which drive or server it is on.';
      return fullPath + 'Yours has no drive letter or server name.';
    }
    const body = text.slice(2);
    if (local && body && body[0] !== '\\') return fullPath + 'Yours needs a backslash right after the drive letter.';
    if (unc) {
      const parts = body.split('\\');
      if (!parts[0]) return fullPath + 'Yours has no server name after the two backslashes.';
      if (/\s/.test(parts[0])) return fullPath + 'A server name cannot have spaces.';
      if (!parts[1]) return fullPath + 'Yours has a server name but no share name. Add one, such as \\\\fileserver\\backups.';
    }
    if (/[*?"<>|:]/.test(body)) return 'A path cannot contain any of these characters: * ? " < > | : Remove them and try again.';
    const normal = normPath(text);
    if (normal.above) return 'That path goes above its share. Check the .. parts.';
    if (/^[A-Z]:\\$/.test(normal.path) && driveList().some((d) => d.type === 'fixed' && d.letter === normal.path[0])) return 'That drive is already in the list.';
    return '';
  };
  const refuse = (route, problems) => route.fulfill({ status: 422, headers: { 'x-fidelity-expected': '1' },
    json: { error: problems[0].message, reason: 'bad-disks', what: problems[0].message, problems } });
  // Checks a whole choice and returns the normalised one, or the list of every problem found.
  const readChoice = (body) => {
    const problems = [];
    const mode = String(body.mode ?? '').toLowerCase();
    if (!['recording', 'all', 'selected'].includes(mode)) problems.push({ field: 'mode', value: body.mode, message: 'Mode must be recording, all or selected.' });
    const letters = [];
    if ((body.letters ?? []).length && mode !== 'selected') problems.push({ field: 'letters', value: body.letters, message: 'Drive letters can be chosen only when the mode is selected.' });
    else (body.letters ?? []).forEach((value, index) => {
      const letter = String(value).replace(/:$/, '').toUpperCase();
      if (!/^[A-Z]$/.test(letter)) problems.push({ field: 'letters', index, value, message: 'A drive letter is one letter from A to Z, such as E.' });
      else if (letter === 'D' || letters.includes(letter)) { if (letter !== 'D') problems.push({ field: 'letters', index, value, message: 'That drive is already in the list.' }); } else letters.push(letter);
    });
    const shares = [];
    (body.shares ?? []).forEach((value, index) => {
      const message = pathProblem(String(value));
      if (message) { problems.push({ field: 'shares', index, value, message }); return; }
      const path = normPath(String(value)).path;
      if (shares.some((other) => pathKey(other) === pathKey(path))) problems.push({ field: 'shares', index, value, message: 'That path is already in the list.' });
      else shares.push(path);
    });
    const fixed = driveList().filter((d) => d.type === 'fixed');
    const watched = (mode === 'all' ? fixed.length : 1 + letters.length) + shares.length;
    if (!problems.length && watched > 16) problems.push({ field: 'selection', message: 'You can watch up to 16 drives and paths.' });
    return { problems, after: { mode, letters: letters.sort(), shares }, watching: watched };
  };
  // A path read for the first time answers waiting and the same ask again answers its result (the server never holds the request). A slow share stays waiting.
  const asked = new Set();
  const pathState = (path, { poll }) => {
    const key = pathKey(path);
    if (slowPaths.has(key)) return { state: 'waiting' };
    if (!poll && !asked.has(key)) { asked.add(key); return { state: 'waiting' }; }
    const found = reach(path);
    if (deadPaths.has(key) || !found.ok) return { state: 'unreachable', reason: deadPaths.has(key) ? 'notFound' : reasonOf2(path), checkedAt: nowIso };
    return { state: 'ok', freePercent: Math.floor(found.free / found.total * 1000) / 10, freeBytes: found.free, totalBytes: found.total, checkedAt: nowIso };
  };
  // The recorder's own rows for the saved choice.
  const disksStatus = () => {
    if (!choiceSaved) return undefined;
    const fixed = driveList().filter((d) => d.type === 'fixed' && (choice.mode === 'all' || d.letter === 'D' || choice.letters.includes(d.letter)));
    const rows = fixed.map((d) => ({ letter: d.letter, type: 'fixed', label: d.label, ...(d.recording ? { recording: true } : {}), state: 'ok',
      freePercent: Math.floor(d.free / d.total * 1000) / 10, freeBytes: gb(d.free), totalBytes: gb(d.total), lastGoodAt: nowIso }));
    for (const path of choice.shares) {
      const key = pathKey(path), found = reach(path);
      if (slowPaths.has(key)) rows.push({ path, type: kindOf(path), state: 'waiting', freePercent: Math.floor(found.free / found.total * 1000) / 10, freeBytes: found.free, totalBytes: found.total, lastGoodAt: lastGoodIso });
      else if (deadPaths.has(key) || !found.ok) rows.push({ path, type: kindOf(path), state: 'unreachable', reason: deadPaths.has(key) ? 'notFound' : reasonOf2(path) });
      else rows.push({ path, type: kindOf(path), state: 'ok', freePercent: Math.floor(found.free / found.total * 1000) / 10, freeBytes: found.free, totalBytes: found.total, lastGoodAt: nowIso });
    }
    return { mode: choice.mode, rows };
  };
  const planOf = (after, watching, check) => {
    const before = copyChoice(choice);
    const changed = !choiceSaved || JSON.stringify(before) !== JSON.stringify(after);
    const addedShares = after.shares.filter((path) => !before.shares.some((other) => pathKey(other) === pathKey(path)));
    const notes = [];
    if (after.letters.includes('F')) notes.push('F: is a removable drive. It is listed but never read, because it can disappear or hang.');
    if (changed) notes.push('Saving restarts the recorder, so recording pauses for a few seconds.');
    return { changed, before, after, saved: choiceSaved,
      addedLetters: after.letters.filter((l) => !before.letters.includes(l)), removedLetters: before.letters.filter((l) => !after.letters.includes(l)),
      addedShares, removedShares: before.shares.filter((path) => !after.shares.some((other) => pathKey(other) === pathKey(path))),
      watching, recordingDrive: 'D',
      ...(check ? { paths: addedShares.map((path) => ({ path, type: kindOf(path), ...pathState(path, { poll: false }) })) } : {}),
      notes, settings: { diskDrives: after } };
  };
  await page.route(/\/api\/blackbox\/this-pc\/drives(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    return route.fulfill({ json: { drives: driveList().map(driveBody) } });
  });
  await page.route(/\/api\/blackbox\/this-pc\/disks(\?.*)?$/, async (route) => {
    const request = route.request();
    if (request.method() === 'POST') {
      const { problems, after, watching } = readChoice(request.postDataJSON() ?? {});
      if (problems.length) return refuse(route, problems);
      const plan = planOf(after, watching, false);
      choice = copyChoice(after); choiceSaved = true;
      return route.fulfill({ json: { ok: true, restarted: plan.changed, wrote: plan.changed, ...plan } });
    }
    if (request.method() !== 'GET') return route.fallback();
    const status = disksStatus();
    return route.fulfill({ json: { saved: choiceSaved, selection: copyChoice(choice), recordingDrive: 'D', recorderTakesIt: true, drives: drivesView(), ...(status ? { disks: status } : {}) } });
  });
  await page.route(/\/api\/blackbox\/this-pc\/disks\/plan(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    const { problems, after, watching } = readChoice(body);
    if (problems.length) return refuse(route, problems);
    return route.fulfill({ json: planOf(after, watching, !!body.check) });
  });
  await page.route(/\/api\/blackbox\/this-pc\/disks\/test(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const body = route.request().postDataJSON() ?? {};
    const message = pathProblem(String(body.path ?? ''));
    if (message) return refuse(route, [{ field: 'path', value: body.path, message }]);
    const path = normPath(String(body.path)).path;
    return route.fulfill({ json: { path, type: kindOf(path), ...pathState(path, { poll: false }) } });
  });
  const shape = (json) => {
    const pc = json.thisPc ?? json;
    const running = prob !== 'service' && (!many || diskFreed && started) && !stopped;
    // A passing "Check connection" means the recorder can now read, so its next reading is fine (it reads again every few seconds).
    const sqlChanged = world.sent.includes('check:sql') && outcome === 'pass' || worksFor('sql') && world.sent.includes('sqlSetup') && !sameDeniedLogin();
    const sqlOn = sqlChanged || fine && !sqlDenied;
    // "Another problem" after a check of the SQL login: the recorder now says there is no such login (the prototype's "No login").
    const sqlNoLogin = sqlDenied && !sqlChanged && outcome === 'other' && world.sent.includes('check:sql');
    const currentRedis = savedAreas.has('redis') && worksFor('redis') ? 'ok' : redisState;
    const currentMongo = savedAreas.has('mongo') && worksFor('mongo') ? 'ok' : mongoState;
    Object.assign(pc, {
      name: who === 'pc' ? hostName : pc.name, folder: snap.folder,
      recorderVersion: snap.version, programVersion: snap.version, running,
      sqlInstalled: sqlOn || sqlDenied, sqlRunning: sqlOn, sqlShowGrant: sqlDenied && !sqlChanged && !sqlNoLogin,
      ...(sqlNoLogin ? { sqlReason: 'login' } : {}),
      // The recorder's own words on how it signs in (a newer recorder): the prototype's default is its Windows login; a login typed in the form is the saved one
      // (blackbox_reader on sql01 by default), which the app knows from its own record of the set-up.
      sqlSignInFacts: true, recorderCapabilities: ['sql.perItemChecks', 'sql.signInFacts', 'sql.textAnyBase', 'sql.textPurge', 'record.processScope', 'disk.drives'],
      ...(() => {
        const typed = sqlSet.value;
        // Nothing typed yet: the prototype's denied card names sqlWho(), which is the recorder's own Windows account on this PC (BL-1089 / SQL-OTHER A),
        // so "SQL permission missing" answers the Windows login. The "many problems" data answers the same (prototype sqlWho() falls back to RECORDER_LOGIN); a login typed in the form is the saved one.
        const saved = !!typed && !typed.windows;
        if (!typed && !sqlOn && !sqlDenied) return { sqlSignIn: 'none', sqlSignInFrom: 'recorder' };
        // The prototype's form opens on the card's saved server (sqlOpen: `g ? 'sql01'`); the denied card (many problems or sqlperm) is a saved connection to sql01 with the Windows login.
        if (!saved) return { sqlSignIn: 'windows', sqlSignInFrom: 'recorder', sqlLogin: 'NT SERVICE\\UnravisBlackboxSql', ...(sqlDenied ? { sqlServer: 'sql01' } : {}) };
        return { sqlSignIn: 'sql', sqlSignInFrom: 'app', sqlLogin: typed ? typed.user : 'blackbox_reader', sqlServer: typed ? typed.server : 'sql01' };
      })(),
      ...(sqlDenied && !sqlChanged && !sqlNoLogin ? { sqlReason: 'rights' } : {}),
      sqlState: sqlOn ? 'ok' : sqlDenied && !sqlChanged ? 'needs-grant' : 'waiting',
      sqlLastOK: sqlOn ? snap.lastSample : undefined,
      // The demo recorder's own sentences would say "is being recorded" for every state: the app words each state itself.
      redisSay: '', mongoSay: '',
      redisState: currentRedis, redisHasCredential: (currentRedis === 'ok' || currentRedis === 'password-refused') && passwords.redis !== false,
      redisShowScript: currentRedis === 'password-refused', redisLastOK: currentRedis === 'ok' ? snap.lastSample : undefined,
      mongoState: currentMongo, mongoHasCredential: (currentMongo === 'ok' || currentMongo === 'auth-refused') && passwords.mongo !== false,
      mongoShowScript: currentMongo === 'auth-refused', mongoLastOK: currentMongo === 'ok' ? snap.lastSample : undefined
    });
    if (pc.settings) {
      Object.assign(pc.settings, { name: pc.name, intervalSeconds: snap.intervalSeconds, keepDays: snap.keepDays,
        maxGB: snap.maxGB, minFreePercent: snap.minFreePercent, timeZone: snap.timeZone,
        targets: [{ kind: 'service', name: 'Tailscale' }], logPaths: ['C:\\inetpub\\logs\\LogFiles'] });
      // A saved "What to record" choice is the recorder's own setting afterwards, so the card reads it back.
      const recordedSql = records.sql;
      if (recordedSql) pc.settings.sql = { ...pc.settings.sql, profile: (recordedSql.tick?.length ?? 0) + (recordedSql.untick?.length ?? 0) > 0 ? 'custom' : recordedSql.startingPoint };
      if (currentRedis === 'not-installed') delete pc.settings.redis;
      else pc.settings.redis = { ...pc.settings.redis, port: 6379, profile: 'standard' };
      if (currentMongo === 'not-installed') delete pc.settings.mongo;
      else pc.settings.mongo = { ...pc.settings.mongo, port: 27017 };
    }
    const host = who === 'pc' ? 'web-a' : 'web-b';
    const matches = (json.items ?? []).filter((item) => !!item.thisPc === (who === 'pc'));
    const item = matches.find((row) => row.name === host) ??
      (who === 'pc' && pc.listId != null ? matches.find((row) => row.id === pc.listId) : undefined);
    if (item) {
      // The prototype has one host row. Serving one row also makes the shared
      // Open status helper unambiguous among demo hosts named web-*.
      json.items = [item];
      item.name = hostName;
      item.recorderHost = snap.host;
      item.recorderName = hostName;
      if (item.thisPc) item.location = snap.folder;
      const state = prob === 'service' || stopped ? 'stopped' : many && !diskFreed ? 'disk-low' : many && !started ? 'stopped' : 'running';
      item.state = { ...item.state, state, tone: running ? 'good' : 'bad',
        label: running ? 'Recording' : prob === 'service' ? 'Not running' : 'Stopped' };
      const { folder, timeZone, minFreePercent, freeGB, ...facts } = snap;
      // After a setup the recorder has just read again, so its last reading is the moment of the prototype's clock.
      const reread = [['sqlSetup', 'sql'], ['check:sql', 'sql'], ['redisCredential', 'redis'], ['redisClear', 'redis'], ['redisCheck', 'redis'], ['mongoCredential', 'mongo'], ['mongoClear', 'mongo'], ['mongoCheck', 'mongo']]
        .some(([key, area]) => world.sent.includes(key) && worksFor(area));
      if (item.thisPc && restartReason) {
        item.restarting = { since: '2026-12-03T12:16:00Z', reason: restartReason, waitingForWindows: false, elapsedSeconds: 0, graceSeconds: 90 };
        // The server keeps the reported disk pause while the recorder still answers during a restart.
        if (state !== 'disk-low') item.state = { ...item.state, state: 'restarting', label: 'Applying your change', tone: 'idle', readiness: 'Partly ready' };
      }
      item.facts = { ...facts, ...(reread ? { lastSample: '2026-12-03T12:16:00Z' } : {}), name: hostName, state: state === 'disk-low' ? 'running' : state,
        freePercent: many && !diskFreed ? 8 : snap.freePercent, freeGB: many && !diskFreed ? 44.5 : freeGB,
        ...(disksStatus() ? { disks: disksStatus() } : {}),
        gaps: fine ? 2 : snap.gaps, longestGapSeconds: fine ? 180 : snap.longestGapSeconds,
        sql: { enabled: sqlOn || sqlDenied, state: sqlOn ? 'on' : sqlDenied ? 'denied' : 'off',
          ...(sqlOn ? { lastOK: snap.lastSample } : {}) }
      };
    }
    return json;
  };
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const response = await fetchRoute(route);
    if (!response.ok()) return route.fulfill({ response });
    const json = await response.json();
    shape(json);
    await route.fulfill({ response, json });
  });
  // "Check again" on the disk card: the person has freed space, so the recorder now reads a roomy drive (the "same problem" answer reads it still full).
  await page.route(new RegExp('/api/blackbox/[^/]+/check$'), async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    if (many && outcome === 'pass') diskFreed = true;
    // Check again tries a watched path that did not answer once more: it answers now when the outcome is pass, and stays dead otherwise.
    if (outcome === 'pass') deadPaths.clear();
    const response = await fetchRoute(route, { url: origin + '/api/blackbox', method: 'GET' });
    const json = shape(await response.json());
    return route.fulfill({ json: json.items[0] });
  });
  // "Check connection" on a Redis or MongoDB card asks the recorder again: it answers what it holds now, so a service that is still off or still refusing stays that way.
  await page.route(/\/api\/blackbox\/this-pc\/(redis|mongo)\/check$/, async (route) => {
    // Only the "many problems" data has services that stay off or refusing; elsewhere a check after a setup passes as before.
    if (route.request().method() !== 'POST' || !many) return route.fallback();
    world.sent.push(route.request().url().includes('/redis/') ? 'redisCheck' : 'mongoCheck');
    const response = await fetchRoute(route, { url: origin + '/api/blackbox/this-pc', method: 'GET' });
    const json = shape(await response.json());
    return route.fulfill({ json: json.thisPc ?? json });
  });
}
