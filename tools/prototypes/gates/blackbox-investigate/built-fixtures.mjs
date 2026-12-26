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

/** Stages the suspects answer of one prototype state. `page.__asked` counts the requests, for the states that must send none. */
export async function configureBuilt(page, fixture) {
  page.__asked = 0;
  page.__left = false;
  await page.route('**/api/blackbox/*/suspects', async (route) => {
    page.__asked += 1;
    // As in the prototype: "Stop" and "Try again" leave the state, and the next read is answered in full.
    const sit = page.__left ? 'found' : fixture.sit;
    if (sit === 'loading') return; // "Reading": never answered
    if (sit === 'failed') {
      return route.fulfill({ status: 500, contentType: 'application/json', headers: { 'x-fidelity-expected': '1' }, body: JSON.stringify({ error: 'The recording could not be read.' }) });
    }
    let asked = {};
    try { asked = JSON.parse(route.request().postData() ?? '{}'); } catch { /* answered by the app itself below */ }
    const answer = answerOf(sit, Date.parse(asked.start), Date.parse(asked.end));
    return answer ? route.fulfill({ json: answer }) : route.continue();
  });
  if (fixture.sit === 'stale') {
    // The recorder was stopped at the prototype's STOP. The list of Blackboxes says when the last reading was written (facts.lastSample).
    await page.route(/\/api\/blackbox(\?|$)/, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      const response = await route.fetch();
      if (!response.ok() || !/json/.test(response.headers()['content-type'] ?? '')) return route.fulfill({ response });
      const body = await response.json();
      const set = (node) => {
        if (!node || typeof node !== 'object') return;
        if (typeof node.lastSample === 'string') node.lastSample = iso(STOP);
        for (const value of Object.values(node)) set(value);
      };
      set(body);
      return route.fulfill({ response, json: body });
    });
  }
}
