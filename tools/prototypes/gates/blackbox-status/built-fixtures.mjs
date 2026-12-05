export const hostName = 'web';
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

export function builtLimit({ who, data, prob, screen, outcome }) {
  if (screen === 'case') return 'Case add-Redis is a proposal with no built route.';
  if (who === 'other' && (data !== 'real' || ['redis', 'mongo'].includes(prob))) {
    return 'The remote status API has no Redis or MongoDB facts.';
  }
  if (prob === 'service' && outcome !== 'same') return 'The recorder API has no simulated start-service check result.';
  if (data === 'many' && outcome === 'other') return 'The recorder API cannot supply the proposal’s alternate disk check result.';
  return undefined;
}

export async function configureBuilt(page, fixture, url) {
  const { who, data, prob, outcome } = fixture;
  const many = data === 'many';
  const fine = data === 'fine';
  const sqlDenied = many || prob === 'sqlperm';
  const redisState = many || prob === 'redis' ? 'password-refused' : fine ? 'ok' : 'not-installed';
  const mongoState = prob === 'mongo' ? 'auth-refused' : many ? 'down' : fine ? 'ok' : 'not-installed';
  const kind = ['redis', 'mongo'].includes(prob) ? prob : 'sql';
  const reasonCode = outcome === 'pass' ? 'ok' : outcome === 'other'
    ? (kind === 'sql' ? 'login_refused' : 'permission_missing')
    : (kind === 'sql' ? 'permission_missing' : 'login_refused');
  const plain = {
    ok: 'Connection works.', login_refused: 'The saved sign-in was refused.',
    permission_missing: 'Signed in, but this login still cannot read the health numbers. Run the access script first.'
  }[reasonCode];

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
  let stopped = false;
  for (const [path, body, flag] of [['this-pc/snapshot', { dir: snap.folder + '\\snapshots\\status-2026-12-03-1616.json', bytes: 2048, recordings: 1, logs: 0 }], ['this-pc/stop', { ok: true, started: false }, true], ['this-pc/start', { ok: true, started: true }, false]]) {
    await page.route('**/api/blackbox/' + path, async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      if (flag !== undefined) stopped = flag;
      return route.fulfill({ json: body });
    });
  }
  await page.route('**/api/connections/test', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    return outcome === 'pass' ? route.fulfill({ json: { databases: [] } }) : route.fulfill({ status: 401, json: { error: plain, code: reasonCode } });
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
    const response = await route.fetch();
    const view = await response.json();
    const area = new URL(request.url()).searchParams.get('area') ?? view.area;
    const saved = records[area];
    if (!saved) return route.fulfill({ response, json: view });
    const changes = (saved.tick?.length ?? 0) + (saved.untick?.length ?? 0);
    const catalog = await (await route.fetch({ url: new URL('/api/blackbox/items', request.url()).href, method: 'GET' })).json();
    const start = catalog.areas?.[area]?.startingPoints?.find((point) => point.id === saved.startingPoint)?.itemIds ?? view.selected ?? [];
    const selected = [...new Set([...start, ...(saved.tick ?? [])])].filter((id) => !(saved.untick ?? []).includes(id));
    return route.fulfill({ response, json: { ...view, startingPoint: changes ? 'custom' : saved.startingPoint, basedOn: saved.startingPoint, custom: changes > 0, changes, selected } });
  });
  await page.route('**/api/local/open-folder', async (route) => route.fulfill({ json: { opened: true } }));
  const { stubWorld } = await import('../../../e2e/support/bbStatus.ts');
  const world = await stubWorld(page, kind, { ok: outcome === 'pass', reasonCode, plain });
  for (const [endpoint, json] of [
    ['sql-connections', savedSql],
    ['redis-connections', data === 'real' ? [] : savedRedis],
    ['connections/recent', savedMongo]
  ]) {
    await page.route('**/api/' + endpoint, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      return route.fulfill({ json });
    });
  }
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const response = await route.fetch();
    if (!response.ok()) return route.fulfill({ response });
    const json = await response.json();
    const pc = json.thisPc ?? json;
    const running = prob !== 'service' && !many && !stopped;
    const sqlChanged = !world.failed && world.sent.includes('sqlSetup');
    const sqlOn = sqlChanged || fine && !sqlDenied;
    const currentRedis = !world.failed && world.sent.includes('redisCredential') ? 'ok' : redisState;
    const currentMongo = !world.failed && world.sent.includes('mongoCredential') ? 'ok' : mongoState;
    Object.assign(pc, {
      name: who === 'pc' ? hostName : pc.name, folder: snap.folder,
      recorderVersion: snap.version, programVersion: snap.version, running,
      sqlInstalled: sqlOn || sqlDenied, sqlRunning: sqlOn, sqlShowGrant: sqlDenied && !sqlChanged,
      sqlState: sqlOn ? 'ok' : sqlDenied && !sqlChanged ? 'needs-grant' : 'waiting',
      sqlLastOK: sqlOn ? snap.lastSample : undefined,
      redisState: currentRedis, redisHasCredential: currentRedis === 'ok' || currentRedis === 'password-refused',
      redisShowScript: currentRedis === 'password-refused', redisLastOK: currentRedis === 'ok' ? snap.lastSample : undefined,
      mongoState: currentMongo, mongoHasCredential: currentMongo === 'ok' || currentMongo === 'auth-refused',
      mongoShowScript: currentMongo === 'auth-refused', mongoLastOK: currentMongo === 'ok' ? snap.lastSample : undefined
    });
    if (pc.settings) {
      Object.assign(pc.settings, { name: pc.name, intervalSeconds: snap.intervalSeconds, keepDays: snap.keepDays,
        maxGB: snap.maxGB, minFreePercent: snap.minFreePercent, timeZone: snap.timeZone,
        targets: [{ kind: 'service', name: 'Tailscale' }], logPaths: ['C:\\inetpub\\logs\\LogFiles'] });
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
      const state = prob === 'service' || stopped ? 'stopped' : many ? 'disk-low' : 'running';
      item.state = { ...item.state, state, tone: running ? 'good' : 'bad',
        label: running ? 'Recording' : prob === 'service' ? 'Not running' : 'Stopped' };
      const { folder, timeZone, minFreePercent, freeGB, ...facts } = snap;
      // After a setup the recorder has just read again, so its last reading is the moment of the prototype's clock.
      const reread = outcome === 'pass' && ['sqlSetup', 'redisCredential', 'mongoCredential', 'redisCheck', 'mongoCheck'].some((key) => world.sent.includes(key));
      item.facts = { ...facts, ...(reread ? { lastSample: '2026-12-03T12:16:00Z' } : {}), name: hostName, state,
        freePercent: many ? 8 : snap.freePercent, freeGB: many ? 41 : freeGB,
        gaps: fine ? 2 : snap.gaps, longestGapSeconds: fine ? 180 : snap.longestGapSeconds,
        sql: { enabled: sqlOn || sqlDenied, state: sqlOn ? 'on' : sqlDenied ? 'denied' : 'off',
          ...(sqlOn ? { lastOK: snap.lastSample } : {}) }
      };
    }
    await route.fulfill({ response, json });
  });
}
