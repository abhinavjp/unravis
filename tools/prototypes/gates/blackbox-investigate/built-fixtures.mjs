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

/** The route answer for one state and time, or null when the prototype has no answer for that time. */
export function answerOf(sit, startMs, endMs) {
  const D = protoData(), S = D.S;
  let lo = Math.round((startMs - T0) / 60_000), hi = Math.round((endMs - T0) / 60_000);
  let entry = D.AV[D.A[dataSet(sit) + ':' + lo + '_' + hi]];
  if (!entry) {
    // The prototype holds answers for times on its 5 minute grid only ("the build takes any minute", SPEC.md): the answer of the nearest
    // grid time is given, with the times that were asked.
    const near = (minute) => Math.round(minute / 5) * 5;
    entry = D.AV[D.A[dataSet(sit) + ':' + near(lo) + '_' + near(hi)]];
  }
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
    let asked = {};
    try { asked = JSON.parse(route.request().postData() ?? '{}'); } catch { /* answered by the app itself below */ }
    if (sit === 'loading') { page.__pending = { route, asked }; return; } // "Reading": not answered until the range changes
    if (sit === 'failed') {
      return route.fulfill({ status: 500, contentType: 'application/json', headers: { 'x-fidelity-expected': '1' }, body: JSON.stringify({ error: 'The recording could not be read.' }) });
    }
    const answer = answerOf(sit, Date.parse(asked.start), Date.parse(asked.end));
    return answer ? route.fulfill({ json: answer }) : route.continue();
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

/** Answers a reading that still hangs, in full: in the prototype the staged "Reading" ends when the range changes. */
export async function finishReading(page) {
  const pending = page.__pending;
  page.__pending = null;
  page.__left = true;
  if (!pending) return;
  const answer = answerOf('found', Date.parse(pending.asked.start), Date.parse(pending.asked.end));
  // The app may have stopped that read already (Stop, or a newer check): then there is nothing to answer.
  await (answer ? pending.route.fulfill({ json: answer }) : pending.route.continue()).catch(() => {});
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
