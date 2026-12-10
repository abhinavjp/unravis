// Fetch only the server's snapshot. Never fall back to the prototype capture.
const requestHeaders = {};
const token = new URL(location.href).searchParams.get('token');
if (token) requestHeaders.Authorization = `Bearer ${token}`;
document.getElementById('main').innerHTML = '<h1 id="h1">Loading</h1><p>Reading the factory. Nothing is known yet.</p>';
document.getElementById('ask').disabled = true;
fetch('/api/snapshot', { headers: requestHeaders, cache: 'no-store' }).then((response) => {
  if (!response.ok) throw new Error('Snapshot unavailable');
  return response.json();
}).then((snapshot) => {
  if (!snapshot || !Array.isArray(snapshot.items) || !Array.isArray(snapshot.lanes) ||
      !snapshot.state || !snapshot.desk || !snapshot.numbers || !snapshot.details ||
      !Array.isArray(snapshot.stageOrder) || !snapshot.requiredGates ||
      !Number.isFinite(Date.parse(snapshot.capturedAt))) throw new Error('Invalid snapshot');
  startBoard(snapshot);
}).catch(() => {
  document.getElementById('main').innerHTML = '<h1 id="h1">Disconnected</h1><p role="alert">The snapshot is unavailable. Reload this page to try again.</p>';
});

function startBoard(snapshot) {
// Adapt only the fields used by the prototype model. Missing sources remain
// unknown in the live projection below, never a frozen prototype capture.
window.__LIVE__ = snapshot;
window.__SNAPSHOT__ = {
  ...snapshot,
  items: snapshot.items.map((item) => ({ ...item,
    blockers: item.blockers.filter((b) => typeof b.text === 'string' && Number.isFinite(Date.parse(b.since))),
    history: item.history.filter((h) => typeof h.event === 'string' && Number.isFinite(Date.parse(h.at))),
  })),
  prState: Object.fromEntries(snapshot.items.filter((i) => i.links?.pr && i.pullRequest).map((i) =>
    [i.links.pr, { state: i.merged === true ? 'MERGED' : i.pullRequest.state?.toUpperCase(), mergedAt: i.pullRequest.mergedAt }])),
  hubs: {}, ledger: { entries: 0, byOutcome: {}, recent: [] }, runsNow: [], openPrs: [],
  sourceStatus: { gh: 'error' }, gateTimes: { measured: {
    'Fast gate|pull_request': { p90: null, median: null, n: null },
    'CI|push': { p90: null, median: null, n: null },
  }, limits: { fastGateSeconds: 300, fullCiSeconds: 900 } },
};
window.__REPO__ = {};
window.__EVIDENCE__ = {};
window.__BUILD__ = null;
