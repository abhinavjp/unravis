// The prototype's toolbar states (web/prototype/blackbox-charts-services-PROTOTYPE.html SETS), as the series route sends them
// (internal/server/blackbox_series_services.go): the services.<name>.state lines (the last state read in each point, the first and last
// at [4] and [5]), serviceChanges, serviceNotes, the group cover and the recording's gaps. The prototype's window ends at 14:30 London
// time on a winter day, so London time is UTC and every time on both sides is the same.
const M = 60_000;
export const END = Date.parse('2026-12-27T14:30:00Z');
const T = (h, m, s = 0) => END + ((h * 60 + m + s / 60) - (14 * 60 + 30)) * M;
const BASE = ['W3SVC', 'WAS', 'MSSQLSERVER', 'SQLSERVERAGENT', 'MSSQL$REPORTING', 'SQLAgent$REPORTING', 'Memurai', 'UnravisBlackbox', 'UnravisKeeper'];
const only = (name, ev) => BASE.map((n) => (n === name ? { name: n, ev } : { name: n }));
export const SETS = {
  normal: { svc: BASE.map((name) => ({ name })) },
  'stopped-back': { svc: only('W3SVC', [[T(13, 2, 15), 1, { exit: 1067 }], [T(13, 40, 45), 2], [T(13, 41, 0), 4, { restart: true }]]) },
  'stopped-now': { svc: only('SQLSERVERAGENT', [[T(13, 58, 30), 3], [T(13, 58, 45), 1, { exit: 0 }]]) },
  paused: { svc: only('W3SVC', [[T(9, 10, 0), 6], [T(9, 10, 15), 7], [T(9, 52, 0), 5], [T(9, 52, 15), 4]]) },
  flapping: { svc: only('Memurai', [[T(13, 41, 0), 1, { exit: 1 }], [T(13, 41, 15), 2], [T(13, 41, 30), 4, { restart: true }], [T(13, 44, 0), 4, { restart: true }], [T(13, 47, 0), 1, { exit: 1 }], [T(13, 47, 15), 4, { restart: true }], [T(13, 52, 0), 4, { restart: true }], [T(13, 55, 0), 1, { exit: 1 }], [T(13, 55, 15), 2], [T(13, 55, 30), 4, { restart: true }]]) },
  gaps: { gap: [T(10, 20), T(10, 42)], svc: BASE.map((name) => (name === 'MSSQL$REPORTING' ? { name, ev: [[T(11, 0), null], [T(11, 31), 4]], unread: 'part' } : name === 'SQLAgent$REPORTING' ? { name, unread: 'all' } : { name })) },
  'not-installed': { svc: [...BASE, 'MongoDB'].map((name) => (name === 'MongoDB' ? { name, ev: [[T(12, 0, 15), 0]] } : { name })), notFound: ['OrdersWorker'] },
  many: { svc: ['W3SVC', 'WAS', 'MSSQLSERVER', 'SQLSERVERAGENT', ...[1, 2, 3, 4, 5].flatMap((i) => ['MSSQL$TENANT0' + i, 'SQLAgent$TENANT0' + i]), 'Memurai', 'UnravisBlackbox'].map((name) => (name === 'SQLAgent$TENANT03' ? { name, ev: [[T(11, 12, 30), 1, { exit: 0 }], [T(11, 40, 0), 2], [T(11, 40, 15), 4, { restart: true }]] } : { name })), leftOut: ['MSSQL$TENANT06', 'SQLAgent$TENANT06', 'UnravisKeeper'] },
  'long-names': { svc: ['W3SVC', 'MSSQL$LONGINSTANCENAMEFORREPORTING2019', 'SQLAgent$LONGINSTANCENAMEFORREPORTING2019', 'Contoso.Orders.Background-Worker#2', 'UnravisBlackbox'].map((name) => (name === 'Contoso.Orders.Background-Worker#2' ? { name, ev: [[T(12, 30, 0), 1, { exit: 3 }], [T(12, 34, 0), 2], [T(12, 34, 15), 4, { restart: true }]] } : { name })) },
  empty: { svc: [], empty: true },
  'not-recorded': { svc: [], none: true }
};
// The view states read the stopped-and-back data, as the prototype's toolbar does.
for (const view of ['changes', 'command-line', 'keyboard']) SETS[view] = SETS['stopped-back'];

/** The services part of an answer for [startMs, endMs] with points `bucketMs` wide; the recorder reads every 15 seconds. */
export function servicesPart(set, startMs, endMs, bucketMs) {
  const every = 15_000, lines = [], changes = [], unread = [];
  const inGap = (t) => !!set.gap && t >= set.gap[0] && t < set.gap[1];
  const n = Math.ceil((endMs - startMs) / bucketMs);
  for (const s of set.svc) {
    if (s.unread) unread.push(s.name);
    if (s.unread === 'all') continue;
    const ev = (s.ev ?? []).map(([t, st, x]) => ({ t, st, x: x ?? {} })).sort((a, b) => a.t - b.t);
    const stateAt = (t) => { let cur = 4; for (const e of ev) if (e.t <= t) cur = e.st; return cur; };
    const points = [];
    for (let i = 0; i < n; i++) {
      const b0 = startMs + i * bucketMs, b1 = Math.min(endMs, b0 + bucketMs), reads = [];
      for (let t = Math.ceil(b0 / every) * every; t < b1; t += every) { const v = stateAt(t); if (v !== null && !inGap(t)) reads.push(v); }
      if (reads.length) points.push([b0, reads[reads.length - 1], Math.min(...reads), Math.max(...reads), reads[0], reads[reads.length - 1]]);
    }
    lines.push({ key: 'services.' + s.name + '.state', group: 'services', label: s.name, unit: 'state', points });
    let prev = 4;
    for (const e of ev) {
      if (e.st === null) continue;
      // An entry is listed only where the recorder moved the change time: a new state, or a restart between two readings.
      if (e.t >= startMs && e.t <= endMs && (e.st !== prev || e.x.restart)) {
        changes.push({ t: new Date(e.t).toISOString(), service: s.name, state: e.st, ...(e.st !== prev ? { from: prev } : {}), restart: e.x.restart === true, ...(e.x.exit !== undefined ? { exitCode: e.x.exit } : {}) });
      }
      prev = e.st;
    }
  }
  return { lines, changes: changes.sort((a, b) => Date.parse(a.t) - Date.parse(b.t)), unread };
}

const RANGE_MS = { '1h': 60 * M, '6h': 360 * M, '24h': 1440 * M };

/** The demo build answers everything; the series route also gets the prototype's services and its window. */
export async function configureBuilt(page, fixture) {
  const set = SETS[fixture.state];
  // The prototype's "now" is the end of its window: the axis names Today and Yesterday from it.
  await page.clock.setFixedTime(END);
  await page.route('**/api/blackbox/*/series', async (route) => {
    if (fixture.state === 'loading') return; // never answered: the lane keeps reading
    if (fixture.state === 'error') return route.fulfill({ status: 500, headers: { 'x-fidelity-expected': 'the error state' }, contentType: 'application/json', body: JSON.stringify({ error: 'Internal server error.' }) });
    const ask = route.request().postDataJSON() ?? {};
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const body = await response.json();
    // A range button reads the demo's own (October) recording: it is the prototype's range ending at 14:30. A zoom from the lane asks for
    // the prototype's own times and keeps them.
    let startMs = Date.parse(ask.start), endMs = Date.parse(ask.end);
    if (!(startMs >= END - 7 * 1440 * M)) { endMs = END; startMs = END - RANGE_MS[fixture.range ?? '6h']; }
    const points = Math.max(1, Math.min(600, Number(ask.points) || 600));
    const bucketMs = Math.max(1000, Math.ceil((endMs - startMs) / points / 1000) * 1000);
    Object.assign(body, { start: new Date(startMs).toISOString(), end: new Date(endMs).toISOString(), bucketSeconds: bucketMs / 1000, intervalSeconds: 15, hostBreaks: [] });
    body.lines = (body.lines ?? []).filter((l) => l.group !== 'services');
    body.groups = (body.groups ?? []).filter((g) => g.group !== 'services');
    delete body.serviceChanges; delete body.serviceNotes; delete body.serviceChangesTruncated;
    body.gaps = [];
    if (!set.none) {
      const part = servicesPart(set, startMs, endMs, bucketMs);
      body.lines.push(...part.lines);
      // None installed is what the route sends for a recorder that found none of the watched services: no block, and the
      // services type in notHere (BL-1173, BL-1008f).
      body.groups.push(set.empty
        ? { group: 'services', read: 0, missing: 0, slow: 0, busy: 0, partial: 0 }
        : { group: 'services', read: body.samples || 1, missing: 0, slow: 0, busy: 0, partial: 0, ...(part.unread.length ? { unread: part.unread } : {}) });
      if (set.empty) body.notHere = [...new Set([...(body.notHere ?? []), 'services'])];
      if (part.changes.length) body.serviceChanges = part.changes;
      if (set.notFound || set.leftOut) body.serviceNotes = { ...(set.notFound ? { notFound: set.notFound } : {}), ...(set.leftOut ? { leftOut: set.leftOut } : {}) };
      if (set.gap && set.gap[0] < endMs && set.gap[1] > startMs) body.gaps = [{ from: new Date(set.gap[0]).toISOString(), to: new Date(set.gap[1]).toISOString(), seconds: (set.gap[1] - set.gap[0]) / 1000, cause: 'stopped' }];
    }
    return route.fulfill({ response, json: body });
  });
}
