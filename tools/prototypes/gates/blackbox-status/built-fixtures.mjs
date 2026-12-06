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
  { id: 's1', label: 'Orders reporting', server: 'sql01', host: 'sql01', port: 1433, auth: 'sql',
    username: 'blackbox_reader', database: 'master', encrypt: 'mandatory', trustServerCertificate: false, hasPassword: true },
  { id: 's2', label: 'Billing server', server: '192.168.4.2,1655', host: '192.168.4.2', port: 1655, auth: 'sql',
    username: 'report_user', database: '', encrypt: 'optional', trustServerCertificate: true, hasPassword: true },
  { id: 's3', label: 'This PC (SQL Express)', server: '.\\SQLEXPRESS', host: '.\\SQLEXPRESS', port: 1433, auth: 'windows',
    username: '', database: '', encrypt: 'optional', trustServerCertificate: true, hasPassword: false }
].map((entry) => ({ ...entry, savedAt: snap.lastSample }));

const savedMongo = [
  { id: 'm1', label: 'Local MongoDB', uri: 'mongodb://localhost:27017', username: '', authSource: '', tlsMode: 'system', hasCredentials: false },
  { id: 'm2', label: 'Orders database', uri: 'mongodb://mongo01:27017', username: 'unravis-bb', authSource: 'admin', tlsMode: 'system', hasCredentials: true },
  { id: 'm3', label: 'Staging cluster', uri: 'mongodb://stage-mongo:27018', username: 'reader', authSource: 'admin', tlsMode: 'uri', hasCredentials: true }
].map((entry) => ({ ...entry, lastUsedAt: snap.lastSample, collection: '', caCertificate: '' }));

const savedRedis = [
  { id: 'r1', label: 'This PC (Memurai)', host: '127.0.0.1', port: 6379, username: 'unravis-bb', hasPassword: true },
  { id: 'r2', label: 'Test Redis', host: '127.0.0.1', port: 6380, username: '', hasPassword: false },
  { id: 'r3', label: 'Orders cache', host: '10.0.0.5', port: 6379, username: 'reader', hasPassword: true }
].map((entry) => ({ ...entry, savedAt: snap.lastSample }));

// Under a full parallel run the built app can answer slowly: one long wait and one retry before it counts as a tooling error.
async function fetchRoute(route, options = {}) {
  try { return await route.fetch({ timeout: 90000, ...options }); } catch (error) {
    if (!/Timeout/i.test(String(error))) throw error;
    return route.fetch({ timeout: 90000, ...options });
  }
}

export async function configureBuilt(page, fixture, url) {
  const { who, data, prob, outcome } = fixture;
  // A request still in flight when a capture ends is cut off by the closing page: that is the end of the capture, not a failure of the flow.
  const addRoute = page.route.bind(page);
  page.route = (matcher, handler, options) => addRoute(matcher, async (route, request) => {
    try { return await handler(route, request); } catch (error) {
      if (/Request context disposed|has been closed|Target closed/i.test(String(error))) return undefined;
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
    }
    return route.fulfill({ status: 501, json: { error: 'No fidelity fixture for ' + request.method() + ' ' + address.pathname } });
  });
  let stopped = false, started = false, diskFreed = false;
  for (const [path, body, flag] of [['this-pc/snapshot', { dir: snap.folder + '\\snapshots\\status-2026-12-03-1616.json', bytes: 2048, recordings: 1, logs: 0 }], ['this-pc/stop', { ok: true, started: false }, true], ['this-pc/start', { ok: true, started: true }, false]]) {
    await page.route('**/api/blackbox/' + path, async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      if (flag !== undefined) stopped = flag;
      if (path === 'this-pc/start') started = true;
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
  await page.route('**/api/local/open-folder', async (route) => route.fulfill({ json: { opened: true } }));
  const { stubWorld } = await import('../../../e2e/support/bbStatus.ts');
  const world = await stubWorld(page, kind, { ok: outcome === 'pass', reasonCode, plain });
  // Redis connections saved in this visit (the case card's "Save connection") join the saved list, as the server would return them.
  const savedHere = [];
  for (const [endpoint, json] of [
    ['sql-connections', savedSql],
    ['redis-connections', data === 'real' ? [] : savedRedis],
    ['connections/recent', savedMongo]
  ]) {
    await page.route('**/api/' + endpoint, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      return route.fulfill({ json: endpoint === 'redis-connections' ? [...json, ...savedHere] : json });
    });
  }
  if (fixture.screen === 'case') {
    // The new-case wizard's Redis card: "Save connection" saves to the Redis list (the answer carries no password, only whether one was kept),
    // then the address is probed. The probe's rule, the same as the prototype's: nothing listens on unreachablePort, every other address answers.
    await page.route('**/api/redis-connections', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      const body = route.request().postDataJSON() ?? {};
      const entry = { id: 'rn' + (savedHere.length + 1), label: body.label, host: body.host, port: body.port, username: body.username, hasPassword: !!body.password && body.rememberPassword !== false, savedAt: snap.lastSample };
      const same = savedHere.findIndex((row) => row.host === entry.host && row.port === entry.port && row.username === entry.username);
      if (same >= 0) { entry.id = savedHere[same].id; savedHere[same] = entry; } else savedHere.push(entry);
      return route.fulfill({ json: entry });
    });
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
    if (body.kind === 'sql' && body.thisPc && sqlDenied && !world.sent.includes('check:sql') && await page.locator('#f-srv').count() > 0) {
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
      if (route.request().method() === 'POST') { const body = route.request().postDataJSON() ?? {}; passwords[kind] = !!(body.password || body.savedId); savedAreas.add(kind); }
      return route.fallback();
    });
  }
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
      // The recorder's own words on how it signs in (a newer recorder): the prototype's default is its Windows login; the "many problems" and
      // "No access" data use the saved login blackbox_reader on sql01, which the app knows from its own record of the set-up.
      sqlSignInFacts: true, recorderCapabilities: ['sql.perItemChecks', 'sql.signInFacts', 'sql.textAnyBase', 'sql.textPurge'],
      ...(() => {
        const typed = sqlSet.value;
        const saved = typed ? !typed.windows : sqlDenied;
        if (!typed && !sqlOn && !sqlDenied) return { sqlSignIn: 'none', sqlSignInFrom: 'recorder' };
        if (!saved) return { sqlSignIn: 'windows', sqlSignInFrom: 'recorder', sqlLogin: 'NT SERVICE\\UnravisBlackboxSql' };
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
      item.facts = { ...facts, ...(reread ? { lastSample: '2026-12-03T12:16:00Z' } : {}), name: hostName, state,
        freePercent: many && !diskFreed ? 8 : snap.freePercent, freeGB: many && !diskFreed ? 41 : freeGB,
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
