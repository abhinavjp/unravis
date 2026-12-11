// Fetch only the server's snapshot. Never fall back to the prototype capture.
const requestHeaders = {};
const token = new URL(location.href).searchParams.get('token');
if (token) requestHeaders.Authorization = `Bearer ${token}`;
document.getElementById('main').innerHTML = '<h1 id="h1">Loading</h1><p>Reading the factory. Nothing is known yet.</p>';
document.getElementById('ask').disabled = true;
Promise.all([
  fetch('/', { cache: 'no-store' }).then((response) => {
    if (!response.ok) throw new Error('Board unavailable');
    return response.headers.get('x-board-token');
  }),
  fetch('/api/snapshot', { headers: requestHeaders, cache: 'no-store' }).then(async (response) => {
    if (!response.ok) throw new Error('Snapshot unavailable');
    return { snapshot: await response.json(), revision: response.headers.get('x-board-revision') };
  }),
]).then(([boardToken, { snapshot, revision }]) => {
  if (!snapshot || !Array.isArray(snapshot.items) || !Array.isArray(snapshot.lanes) ||
      !snapshot.state || !snapshot.desk || !snapshot.numbers || !snapshot.details ||
      !Array.isArray(snapshot.stageOrder) || !snapshot.requiredGates ||
      !Number.isFinite(Date.parse(snapshot.capturedAt)) || !/^[a-f0-9]{64}$/.test(boardToken ?? '') ||
      !/^[a-f0-9]{64}$/.test(revision ?? '')) throw new Error('Invalid snapshot');
  window.__BOARD_TOKEN__ = boardToken;
  window.__BOARD_REVISION__ = revision;
  startBoard(snapshot);
}).catch(() => {
  document.getElementById('main').innerHTML = '<h1 id="h1">Disconnected</h1><p role="alert">The snapshot is unavailable. Reload this page to try again.</p>';
});

function startBoard(snapshot) {
let connectionLost = false;
// The prototype's private preview store is not a source of live factory
// facts. The existing read-only board must not import or write that store.
const localStorage = { getItem: () => null, setItem: () => {} };
// The prototype model assumes all of its sources were read. Until that is
// true, retain the conservative live views rather than interpreting missing
// lists as zero or an unreadable hub as down.
window.__LIVE__ = snapshot;
const raw = snapshot.facts;
const projectionKnown = (value) => !value.desk.count.unknown && value.lanes.every((lane) => !lane.count.unknown) &&
  Object.values(value.numbers).every((number) => !number.unknown);
// FACTS_READY: the raw capture is complete, so the prototype's own views may draw
// the pages. RAW_READY additionally needs every headline figure known: while one
// is unknown the overview's figures and state line stay the collector's, never
// the prototype's own count.
const FACTS_READY = !!(raw && typeof raw.repo === 'string' && snapshot.context?.repo && snapshot.context?.evidence && snapshot.context?.build &&
  Array.isArray(raw.stageOrder) && raw.requiredGates && raw.watchdogLastRun &&
  ['ok', 'error'].includes(raw.sourceStatus?.gh) &&
  typeof raw.sources?.items === 'string' && raw.sources.itemsComplete !== false &&
  Array.isArray(raw.items) && raw.items.every((item) => item &&
  typeof item.item === 'string' && typeof item.title === 'string' && typeof item.stage === 'string' &&
  item.stages && Array.isArray(item.gates) &&
  Array.isArray(item.blockers) && item.blockers.every((blocker) => typeof blocker?.text === 'string') &&
  Array.isArray(item.history)) && Array.isArray(raw.openPrs) &&
  raw.openPrs.every((pr) => typeof pr?.title === 'string' && typeof pr.draft === 'boolean' &&
    pr.checks && ['total', 'done', 'failed'].every((key) => Number.isSafeInteger(pr.checks[key]) && pr.checks[key] >= 0)) &&
  Array.isArray(raw.runsNow) && raw.prState && raw.items.every((item) => !item.links?.pr ||
    ['OPEN', 'CLOSED', 'MERGED'].includes(raw.prState[item.links.pr]?.state)) &&
  Number.isSafeInteger(raw.ledger?.entries) && raw.ledger.entries >= 0 && raw.ledger.byOutcome &&
  Array.isArray(raw.ledger.recent) && raw.hubs &&
  raw.hubs.local && raw.hubs.remote && Object.values(raw.hubs).every((hub) => hub && typeof hub.reachable === 'boolean' &&
    (hub.truncated === undefined || hub.truncated === false) && (!hub.reachable || Array.isArray(hub.runningNow))) &&
  ['Fast gate|pull_request', 'CI|push'].every((key) => Number.isFinite(raw.gateTimes?.measured?.[key]?.p90)) &&
  raw.gateTimes?.limits && Array.isArray(raw.syncFlags) && raw.gateRecording);
let RAW_READY = FACTS_READY && projectionKnown(snapshot);
window.__SNAPSHOT__ = FACTS_READY ? raw : {
  ...snapshot,
  items: snapshot.items.map((item) => ({ ...item,
    blockers: item.blockers.filter((b) => typeof b.text === 'string' && Number.isFinite(Date.parse(b.since))),
    history: item.history.filter((h) => typeof h.event === 'string' && Number.isFinite(Date.parse(h.at))),
  })),
  prState: Object.fromEntries(snapshot.items.filter((i) => i.links?.pr && i.pullRequest).map((i) =>
    [i.links.pr, { state: i.merged === true ? 'MERGED' : i.pullRequest.state?.toUpperCase(), mergedAt: i.pullRequest.mergedAt }])),
  hubs: {}, ledger: { entries: 0, byOutcome: {}, recent: [] }, runsNow: [], openPrs: [],
  sourceStatus: { gh: snapshot.facts?.sourceStatus?.gh ?? 'ok' }, gateTimes: { measured: {
    'Fast gate|pull_request': { p90: null, median: null, n: null },
    'CI|push': { p90: null, median: null, n: null },
  }, limits: { fastGateSeconds: 300, fullCiSeconds: 900 } },
};
window.__REPO__ = FACTS_READY ? snapshot.context?.repo ?? {} : {};
window.__EVIDENCE__ = FACTS_READY ? snapshot.context?.evidence ?? {} : {};
window.__BUILD__ = FACTS_READY ? snapshot.context?.build ?? null : null;
