// The built side of the "Find the cause" gate. The demo build answers everything; only the answer of POST /api/blackbox/{id}/suspects is
// replaced, by the prototype's own answer for the same time (read from the prototype file, never copied here), in the shape
// internal/correlate sends it. The demo is started with the prototype's clock (start-demo.mjs), so both sides show the same times.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { root } from '../../gate/runtime.mjs';

export const protoPath = 'docs/prototypes/blackbox-investigate/index.html';
/** Minute 0 of the prototype's recording: 24 Dec 2026 03:00 UTC. Its last reading (LAST) is minute 2160, 25 Dec 15:00. */
export const T0 = Date.UTC(2026, 11, 24, 3);
export const LAST = 2160, STOP = 1959;
// The demo's last reading is written in the minute before its clock, so the clock is one minute after the prototype's last reading:
// "Last hour" then shows 14:00 to 15:00 on both sides.
export const DEMO_NOW = new Date(T0 + (LAST + 1) * 60_000).toISOString();
/** The demo server the charts are opened on ("this PC" of the demo). */
export const HOST = 'web-a';

let data;
/** D of the prototype: the engine's answers per data set and time, as index tables. */
export function protoData() {
  if (data) return data;
  const html = readFileSync(path.resolve(root, protoPath), 'utf8');
  const found = /\nconst D=(\{.*\});?\r?\nconst LAST=(\d+),H=\d+,WEEK=[^,]+,STOP=(\d+);/s.exec(html);
  if (!found || Number(found[2]) !== LAST || Number(found[3]) !== STOP) throw new Error('The prototype data block (const D, LAST, STOP) was not found as expected');
  data = JSON.parse(found[1]);
  return data;
}

const VERDICT = ['named', 'cannot_tell', 'ruled_out'];
const iso = (minute) => new Date(T0 + minute * 60_000).toISOString();
/** dataSet() of the prototype. */
export const dataSet = (sit) => sit === 'sqloff' ? 'nosql' : ['locked', 'partial', 'stale'].includes(sit) ? sit : 'full';

/**
 * The route answer for one state and time, or null when the prototype has no answer for exactly that time. The start and the end
 * must both be a time the prototype answers, to the millisecond: a time that is only near one (another minute, some seconds off) has
 * no answer, or an app that sent another time than the one on the screen would be given the answer of the time it should have sent.
 */
export function answerOf(sit, startMs, endMs) {
  const D = protoData(), S = D.S;
  const lo = (startMs - T0) / 60_000, hi = (endMs - T0) / 60_000;
  if (!Number.isInteger(lo) || !Number.isInteger(hi)) return null;
  const entry = D.AV[D.A[dataSet(sit) + ':' + lo + '_' + hi]];
  if (!entry) return null;
  const suspects = entry[1].map((index) => {
    const v = D.SU[index];
    return {
      id: S[v[0]], title: S[v[1]], verdict: VERDICT[v[2]], why: S[v[3]], ...(v[10] !== null && S[v[10]] ? { reason: S[v[10]] } : {}),
      ...(v[4] >= 0 ? { key: S[v[4]] } : {}), ...(v[5] !== null ? { firstSeen: iso(v[5]) } : {}), ...(v[6] !== null ? { afterOnsetSeconds: v[6] } : {}),
      evidence: v[7].map((e) => ({ t: iso(e[0]), collection: S[e[1]], say: S[e[2]] })), evidenceTotal: v[9], evidenceCut: v[8] === true, collections: []
    };
  });
  return {
    start: new Date(startMs).toISOString(), end: new Date(endMs).toISOString(), compareStart: new Date(2 * startMs - endMs).toISOString(), compareEnd: new Date(startMs).toISOString(),
    state: { state: sit === 'stale' ? 'stopped' : 'running' }, read: { torn: 0, dropped: sit === 'partial' ? ['one file'] : [], missing: [] },
    ...(entry[0] !== null ? { onset: iso(entry[0]) } : {}), suspects,
    links: entry[2].map((l) => ({ a: S[l[0]], b: S[l[1]], minute: iso(l[2]), say: '' })),
    ruledOut: suspects.filter((s) => s.verdict === 'ruled_out').map((s) => s.id)
  };
}

/**
 * Stages the suspects answer of one prototype state. `page.__asked` counts the requests, for the states that must send none.
 *
 * "Reading", "Read failed" and "Part could not be read" are staged states of the prototype: only the read the state opens with hangs,
 * fails or is partly unreadable. As in the
 * prototype, every later read ("Check this time", "Try again", a read after "Stop") is answered in full, and a reading that still
 * hangs is answered when the range changes (finishReading).
 */
// What the staged "Read failed" answers. It is not the sentence the page shows ("The recording could not be read."): the page's own
// words are compared with the prototype, so a page that printed the server's words instead would differ and fail.
export const STAGED_FAILURE = 'Staged by the fidelity fixture: this read fails.';

/**
 * A read the fixture has no prototype answer for is refused, and the gate counts it as a failed request (no x-fidelity-expected
 * header): the demo's own answer never stands in for the prototype's, so a state is never compared with another recording.
 */
const refuse = (route, why) => route.fulfill({ status: 422, contentType: 'application/json', body: JSON.stringify({ error: 'Fidelity fixture: ' + why }) });

/**
 * Answers one read of a state. A time the prototype has no answer for is refused first, whatever the state: a staged "Reading" or
 * "Read failed" never hides it, or a state would hang or fail for a time the prototype cannot show at all and still be compared.
 */
export function stagedAnswer(page, route, sit, asked) {
  const answer = answerOf(sit, Date.parse(asked.start), Date.parse(asked.end));
  if (!answer) return refuse(route, 'the prototype has no answer for ' + asked.start + ' to ' + asked.end + '.');
  if (sit === 'loading') { page.__pending = { route, asked }; return undefined; } // "Reading": not answered until the range changes
  if (sit === 'failed') {
    return route.fulfill({ status: 500, contentType: 'application/json', headers: { 'x-fidelity-expected': '1' }, body: JSON.stringify({ error: STAGED_FAILURE }) });
  }
  return route.fulfill({ json: answer });
}

export async function configureBuilt(page, fixture) {
  page.__asked = 0;
  page.__left = false;
  page.__retried = false;
  page.__pending = null;
  await page.route('**/api/blackbox/*/suspects', async (route) => {
    page.__asked += 1;
    // The partly unreadable recording stays so for every check ("Check again", a new range) until "Try again" (the prototype's `retry`).
    const staged = fixture.sit === 'partial' ? !page.__retried : !page.__left && page.__asked === 1;
    const sit = staged || !['loading', 'failed', 'partial'].includes(fixture.sit) ? fixture.sit : 'found';
    let asked = null;
    try { asked = JSON.parse(route.request().postData() ?? ''); } catch { /* refused below */ }
    if (!asked || !Number.isFinite(Date.parse(asked.start)) || !Number.isFinite(Date.parse(asked.end))) return refuse(route, 'the read names no time this fixture can read.');
    return stagedAnswer(page, route, sit, asked);
  });
  // The Windows events are the prototype's own, for the time each read asks for. The readings (the lines of the charts) stay the demo's.
  // The read is asked as JSON here, which the app takes as it takes the packed form.
  await page.route('**/api/blackbox/*/series', async (route) => {
    let asked = {};
    try { asked = JSON.parse(route.request().postData() ?? '{}'); } catch { /* the app's own answer stands */ }
    const headers = { ...route.request().headers(), accept: 'application/json' };
    const response = await route.fetch({ headers });
    if (!response.ok() || !/json/.test(response.headers()['content-type'] ?? '')) return route.fulfill({ response });
    const body = await response.json();
    // The app's answer says which time it covers; a read without a time of its own (the newest readings) uses that.
    const start = Date.parse(asked.start ?? body.start), end = Date.parse(asked.end ?? body.end);
    if (!Number.isFinite(start) || !Number.isFinite(end)) return route.fulfill({ response, json: body });
    const rows = eventsOf(fixture.sit, start, end);
    const merged = new Map();
    for (const { channel, eventId, level, count, firstAt, lastAt } of rows) {
      const key = channel + ':' + eventId + ':' + level, row = merged.get(key) ?? { channel, eventId, level, count: 0, firstAt, lastAt };
      row.count += count;
      if (firstAt < row.firstAt) row.firstAt = firstAt;
      if (lastAt > row.lastAt) row.lastAt = lastAt;
      merged.set(key, row);
    }
    body.eventIds = [...merged.values()];
    body.eventProviders = rows;
    // "No events" has none on the timeline either: the demo's event counts per reading (the lines events.levelN) are emptied, or the app
    // lists times of events under the sentence that says there were none.
    if (fixture.sit === 'none') for (const line of body.lines ?? []) if (/^events\.level\d$/.test(line.key)) line.points = (line.points ?? []).map((point) => point.map((value, at) => (at ? 0 : value)));
    return route.fulfill({ response, json: body });
  });
  // Server details shows the prototype's three setup rows and its files list, in the shape the facts route sends.
  await page.route('**/api/blackbox/*/facts', async (route) => {
    const response = await route.fetch();
    // A read the app itself fails is shown as it failed, as the two routes above do: the prototype's facts never cover a broken route.
    if (!response.ok() || !/json/.test(response.headers()['content-type'] ?? '')) return route.fulfill({ response });
    return route.fulfill({ response, json: factsOf(fixture.sit, await response.json()) });
  });
  // The prototype's recording starts at its minute 0 (24 Dec 03:00) and is 36 hours long; the demo's is 4 hours. The list of
  // Blackboxes says when the first reading was written (facts.firstSample), and the app starts a range there, so it is given the
  // prototype's start: "Last 6 hours" and "Last 24 hours" are then the same times on both sides. A stopped recorder also gets the
  // prototype's last reading (STOP). The readings themselves stay the demo's.
  await page.route(/\/api\/blackbox(\?|$)/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const response = await route.fetch();
    if (!response.ok() || !/json/.test(response.headers()['content-type'] ?? '')) return route.fulfill({ response });
    const body = await response.json();
    const set = (node) => {
      if (!node || typeof node !== 'object') return;
      if (typeof node.firstSample === 'string') node.firstSample = iso(0);
      if (fixture.sit === 'stale' && typeof node.lastSample === 'string') node.lastSample = iso(STOP);
      for (const value of Object.values(node)) set(value);
    };
    set(body);
    return route.fulfill({ response, json: body });
  });
}

/** A constant the prototype's script writes as a plain literal (single-quoted strings, no quote inside one), read from the file. */
function protoLiteral(name, close) {
  const html = readFileSync(path.resolve(root, protoPath), 'utf8');
  const start = html.indexOf('\nconst ' + name + '=');
  const end = start < 0 ? -1 : html.indexOf(close + ';', start);
  if (end < 0) throw new Error('The prototype constant ' + name + ' was not found as expected');
  return JSON.parse(html.slice(start + name.length + 8, end + close.length).replace(/'/g, '"'));
}

// The recorder's code for each source the prototype's events name (internal/blackbox/events_providers.go: provDisk, provWAS,
// provAppError, provDotNetRuntime, provTimeService, the first miniport). The plain word of a source is the server's (eventProviderPlain),
// which the prototype's SRC repeats.
const PROVIDER = {
  disk: [1, 'Disk'], 'Microsoft-Windows-WAS': [5, 'Website workers'], 'Application Error': [6, 'Program crashes'], '.NET Runtime': [7, '.NET programs'],
  'Microsoft-Windows-Time-Service': [17, 'Windows clock'], storvsc: [64, 'Storage driver']
};
// The website worker events the server's table gives a meaning (eventMeanings, provWAS): the prototype's data still holds the line from
// before that entry was added ("Logged by ...") and writes the new one itself (its WASBAD), so the route answer carries the server's line.
const WORKER_EVENTS = [5002, 5011, 5013, 5074], WORKER_MEANING = 'A website worker failed, restarted or was stopped';

/**
 * The Windows events of one state for the asked time, as POST /api/blackbox/{id}/series sends them (eventProviders: one row per log,
 * source, event ID and level). The events are the prototype's own (E in its data block, or OLD for the older recording).
 */
export function eventsOf(sit, startMs, endMs) {
  const lo = (startMs - T0) / 60_000, hi = Math.min((endMs - T0) / 60_000, (sit === 'stale' ? STOP : LAST) + 1);
  if (sit === 'none') return [];
  if (sit === 'old') {
    // An older recording keeps no source: the row has no provider code.
    return protoLiteral('OLD', ']]').filter((r) => r[6] < hi && r[7] >= lo)
      .map((r) => ({ channel: r[0], eventId: r[3], level: r[1], count: r[4], firstAt: iso(r[6]), lastAt: iso(r[7]) }));
  }
  const rows = new Map();
  for (const e of protoData().E) {
    if (e[0] < lo || e[0] >= hi) continue;
    const key = [e[1], e[3], e[2], e[4]].join('|');
    const row = rows.get(key) ?? { channel: e[1], source: e[2], eventId: e[4], level: e[3], count: 0, meaning: e[6], first: e[0], last: e[0] };
    row.count += e[5];
    row.first = Math.min(row.first, e[0]);
    row.last = Math.max(row.last, e[0]);
    rows.set(key, row);
  }
  return [...rows.values()].map(({ source, first, last, meaning, ...row }) => {
    const known = PROVIDER[source];
    if (!known && source !== 'source not read') throw new Error('The prototype names an event source this fixture does not know: ' + source);
    return {
      ...row, ...(known ? { provider: known[0], providerName: source, providerPlain: known[1] } : { provider: 255, providerLabel: source }),
      meaning: source === 'Microsoft-Windows-WAS' && WORKER_EVENTS.includes(row.eventId) ? WORKER_MEANING : meaning, firstAt: iso(first), lastAt: iso(last)
    };
  });
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const BYTES = { bytes: 1, KB: 1024, MB: 1024 ** 2, GB: 1024 ** 3 };
/**
 * The files list of the prototype (PATHS and SIZE in its script) as POST /api/blackbox/{id}/facts sends it (`paths`), or undefined
 * for the state where the files were not recorded.
 */
export function pathsOf(sit) {
  if (sit === 'nopaths') return undefined;
  const sizes = protoLiteral('SIZE', '}');
  return protoLiteral('PATHS', ']]').map(([title, name, state, note, hint]) => {
    const size = sizes[title] ?? '', added = /Added in the settings/.test(size);
    const amount = /^File, ([\d.]+) (bytes|KB|MB|GB)/.exec(size), day = /^(\d{1,2}) ([A-Z][a-z]{2}) (\d{2}):(\d{2})$/.exec(note);
    if (state === 'ok' && !day) throw new Error('The prototype file "' + title + '" has no time this fixture can read');
    return {
      name: added ? 'added path ' + title.replace(/\D+/g, '') : name, title, exists: state === 'ok', folder: size.startsWith('Folder'),
      bytes: amount ? Math.round(Number(amount[1]) * BYTES[amount[2]]) : 0,
      ...(state === 'ok' ? { modified: new Date(Date.UTC(2026, MONTHS.indexOf(day[2]), Number(day[1]), Number(day[3]), Number(day[4]))).toISOString() } : {}),
      ...(state === 'un' ? { problem: note === 'A link, not followed' ? 'link' : 'unreadable' } : {}),
      ...(hint === 'On the server, open the newest file.' ? { logFolder: true } : {}), ...(added ? { added: true } : {})
    };
  });
}

/** The answer of POST /api/blackbox/{id}/facts for the prototype's Server details: its three setup rows, no change, and its files. */
export function factsOf(sit, real = {}) {
  const paths = pathsOf(sit);
  return {
    ...real, missing: false, notice: undefined,
    facts: {
      readings: 24, changes: [], changesMore: 0,
      latest: { t: iso(LAST), os: 'Server 2022', iis: '10.0', pendingReboot: false, sql: [{ instance: 'MSSQLSERVER', version: '16.0.4175.1' }], services: [], certificates: [], unread: [] }
    },
    // "Files and folders not recorded" is staged here, not left to what the demo happens to record: its own files list is taken out.
    paths, pathsAt: paths ? iso(LAST) : undefined
  };
}

/** Answers a reading that still hangs, in full: in the prototype the staged "Reading" ends when the range changes. */
export async function finishReading(page) {
  const pending = page.__pending;
  page.__pending = null;
  page.__left = true;
  if (!pending) return;
  const answer = answerOf('found', Date.parse(pending.asked.start), Date.parse(pending.asked.end));
  // The app may have stopped that read already (Stop, or a newer check): then there is nothing to answer, and only that is let pass.
  const stopped = (error) => { if (!/already handled|not found|disposed|closed|aborted|cancell?ed|Invalid InterceptionId/i.test(String(error?.message ?? error))) throw error; };
  await (answer ? pending.route.fulfill({ json: answer }) : refuse(pending.route, 'the prototype has no answer for ' + pending.asked.start + ' to ' + pending.asked.end + '.')).catch(stopped);
}

/**
 * The prototype names "IBM Plex Sans" first and carries no font file, so on a PC without that font its text is drawn in another one
 * and every width differs from the app, which ships the font. The gate gives the prototype page the app's own font faces (the
 * @font-face lines of web/src/brand/tokens.css, with the files inlined), so both sides draw the font the prototype names.
 */
export function plexFaces() {
  const dir = path.resolve(root, 'web/src/brand');
  const css = readFileSync(path.join(dir, 'tokens.css'), 'utf8');
  const faces = css.split('\n').filter((line) => line.startsWith('@font-face') && line.includes('IBM Plex'));
  if (!faces.length) throw new Error('The IBM Plex font faces were not found in web/src/brand/tokens.css');
  return faces.map((face) => face.replace(/url\("([^"]+)"\)/, (_, file) => 'url("data:font/woff2;base64,' + readFileSync(path.resolve(dir, file)).toString('base64') + '")')).join('\n');
}
