// The built side of the Coverage gate (BL-1186). The demo build answers everything; only the answer of POST /api/blackbox/{id}/coverage and the
// names in the list of Blackboxes are the prototype's. Nothing reaches a recorder, a case or a database.
// The data is not copied: the prototype's own model (modelCoverage and SNAPSHOT) and its window rule (recordedSegments, windowCoverage) are
// cut out of its script and run here, so the built side answers what the prototype draws, and a change of the prototype's data is followed.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { root } from '../../gate/runtime.mjs';

const PROTO = 'web/prototype/blackbox-coverage-PROTOTYPE.html';
const MAX_WINDOW_DAYS = 7; // the prototype's MAX_WINDOW_MS; the app's default is 30 and takes the answer's value
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** The part of the prototype's file from `from` up to (not including) `to`; a file that no longer has them stops the run. */
function slice(html, from, to) {
  const start = html.indexOf(from);
  const end = start < 0 ? -1 : html.indexOf(to, start);
  if (end < 0) throw new Error('The prototype script was not found as expected: ' + from.trim() + ' ... ' + to.trim());
  return html.slice(start, end);
}

let loaded;
function prototype() {
  if (loaded) return loaded;
  const html = readFileSync(path.resolve(root, PROTO), 'utf8');
  const { SNAPSHOT, windowCoverage } = vm.runInNewContext(
    slice(html, '\nconst typeNames = {', '\nfunction chip(') + slice(html, '\nfunction recordedSegments(', '\nfunction missingText(') + '\n({ SNAPSHOT, windowCoverage })'
  );
  // The words of a banner, as the prototype's markup has them (its first sentence).
  const say = (key) => {
    const found = new RegExp('data-state="' + key + '"[^\\n]*?<p[^>]*>(.*?)</p>').exec(html);
    if (!found) throw new Error('The prototype banner "' + key + '" was not found');
    return found[1];
  };
  // The cells are made by this file's code, not shared with the page: a round trip through JSON hands over plain data.
  loaded = { snapshot: JSON.parse(JSON.stringify(SNAPSHOT)), windowCoverage, say };
  return loaded;
}

/** The recorder name the prototype shows in a state ("web" or "This PC"); the states without a recorder (loading, error, read limit) use "web". */
export const hostOf = (state) => (prototype().snapshot[state] ?? prototype().snapshot.fresh).items[0].name;

/** The demo's two Blackboxes are named as the prototype names its two: "web-a" is this PC, "web-b" another server. */
const RENAMED = { 'web-a': 'This PC', 'web-b': 'web' };

const iso = (ms) => new Date(ms).toISOString();
// One date style, as the prototype's fmtStamp: 6 Dec 14:02 UTC, with the year only when it is not the year of the read.
function stampOf(ms, readYear) {
  const d = new Date(ms);
  return d.getUTCDate() + ' ' + MONTHS[d.getUTCMonth()] + (d.getUTCFullYear() === readYear ? '' : ' ' + d.getUTCFullYear()) + ' ' + iso(ms).slice(11, 16) + ' UTC';
}

/** The answer of the coverage route for one state and one asked window pair, shaped as blackbox_get_coverage gives it. */
export function answerOf(state, ask) {
  const { snapshot, windowCoverage } = prototype();
  const snap = snapshot[state] ?? snapshot.fresh;
  const item = snap.items[0];
  const pulled = item.copy ? Date.parse(item.copy.pulledThrough) : null;
  const readYear = new Date(item.copy?.pulledThrough ?? snap.now).getUTCFullYear();

  const result = (from, to) => {
    // A saved copy judges a window only up to its pull.
    const end = pulled !== null && Date.parse(to) > pulled ? pulled : Date.parse(to);
    const win = { from: Date.parse(from), to: end };
    const kinds = item.dataTypes.map((entry) => {
      const res = windowCoverage(entry, win);
      const kind = { type: entry.type, state: res.kind === 'full' ? 'recorded' : res.kind === 'none' ? 'not-recorded' : 'partly', recordedMinutes: res.got, totalMinutes: res.total };
      if (res.kind === 'partly') kind.missing = res.missing.map(([a, b]) => ({ from: iso(a), to: iso(b) }));
      kind.say = res.kind === 'full' ? 'Recorded for all ' + res.total + ' minutes.' : res.kind === 'none' ? 'Nothing was recorded for this kind in this window.' : '';
      return kind;
    });
    return { from: iso(win.from), to: iso(end), ...(end !== Date.parse(to) ? { clampedToPull: true } : {}), kinds };
  };

  const earliest = item.retention.earliest ? Date.parse(item.retention.earliest) : null;
  const comparison = ask.compareFrom && ask.compareTo ? result(ask.compareFrom, ask.compareTo) : null;
  const refMissing = comparison && earliest !== null && Date.parse(ask.compareFrom) < earliest;
  return {
    now: snap.now,
    items: [{
      name: item.name,
      ...(item.copy ? { copy: { pulledThrough: item.copy.pulledThrough, say: prototype().say(state) } } : {}),
      truncated: item.truncated,
      ...(item.clockAhead ? { clockAhead: true } : {}),
      newest: item.newest, lagSeconds: item.lagSeconds, stale: item.stale, retainedFrom: item.retainedFrom,
      // The prototype's "Times unreliable" is the app's clockAhead on a recording row; its "Saved" chip is a recording row of a copy.
      dataTypes: item.dataTypes.map((entry) => ({
        type: entry.type, status: entry.status === 'unreliable' ? 'recording' : entry.status, statusSay: entry.say,
        ...(entry.behindHostSeconds ? { behindHostSeconds: entry.behindHostSeconds } : {})
      })),
      sql: { verdict: item.sql.verdict, ...(item.sql.code ? { code: item.sql.code } : {}), say: item.sql.say },
      retention: { keepDays: item.retention.keepDays, maxGB: item.retention.maxGB, earliest: item.retention.earliest, limitedBy: item.retention.limitedBy },
      windows: {
        maxWindowDays: MAX_WINDOW_DAYS, earliest: item.retention.earliest, investigation: result(ask.from, ask.to), ...(comparison ? { comparison } : {}),
        ...(refMissing ? { comparisonMissing: 'Recording started on ' + stampOf(earliest, readYear) + ', so there is no earlier time to compare with. Choose the comparison period yourself.' } : {})
      }
    }]
  };
}

/** The states that are not a recording: how the app is refused, with the words of the prototype's banner. */
const refusals = { error: [502, 'unreadable'], rate: [429, 'busy'] };

const json = (body, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) });

export async function configureBuilt(page, fixture) {
  const { snapshot, say } = prototype();
  // The windows of the screen are "the last 24 hours up to now": now is the moment of the prototype's read.
  await page.clock.setFixedTime(new Date((snapshot[fixture.state] ?? snapshot.fresh).now));
  let asked = 0;
  await page.route('**/api/blackbox/*/coverage', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const first = asked++ === 0;
    // "Try again" after a read that failed, was cut short or never ended: the prototype pretends the read now works and shows "All fresh".
    const state = first || !['error', 'rate', 'loading', 'partial'].includes(fixture.state) ? fixture.state : 'fresh';
    if (first && fixture.state === 'loading') return; // never answered: the screen stays at "Reading the recording..."
    if (first && refusals[fixture.state]) {
      const [status, reason] = refusals[fixture.state];
      return route.fulfill({ ...json({ error: say(fixture.state), reason }, status), headers: { 'x-fidelity-expected': 'the fixture' } });
    }
    return route.fulfill(json(answerOf(state, route.request().postDataJSON() ?? {})));
  });
  // The names of the Blackboxes are the prototype's ("web" and "This PC"); everything else of the list is the demo's.
  await page.route(/\/api\/blackbox(\?|$)/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const response = await route.fetch();
    if (!response.ok() || !/json/.test(response.headers()['content-type'] ?? '')) return route.fulfill({ response });
    const body = await response.json();
    if (Array.isArray(body?.items)) body.items = body.items.map((it) => (RENAMED[it.name] ? { ...it, name: RENAMED[it.name] } : it));
    return route.fulfill({ response, json: body });
  });
}
