// Only the API supplies observations. Never fall back to the prototype capture.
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
      snapshot.items.some((i) => !/^[a-z0-9][a-z0-9-]*$/.test(i.item)) ||
      (snapshot.details.rounds ?? []).filter((r) => !r.unknown && r.round).some((r) => !/^[a-z0-9][a-z0-9-]*$/.test(r.item) ||
        !/^[a-zA-Z0-9_-]+$/.test(String(r.roundId)) || !/^[0-9]+$/.test(String(r.revision))) ||
      !Number.isFinite(Date.parse(snapshot.capturedAt))) throw new Error('Invalid snapshot');
  startBoard(snapshot);
}).catch(() => {
  document.getElementById('main').innerHTML = '<h1 id="h1">Disconnected</h1><p role="alert">The snapshot is unavailable. Reload this page to try again.</p>';
});

function startBoard(snapshot) {
// Isolate the prototype's store from both old prototype drafts and browser
// storage. The controls remain in place; writes are guarded below.
const localStorage = { getItem: () => null, setItem: () => {} };
const validDate = (v) => typeof v === 'string' && Number.isFinite(Date.parse(v));
const timing = snapshot.details.timing ?? {};
const measured = (v) => ({ p90: v?.p90 ?? null, median: v?.median ?? null, n: v?.n ?? null });
window.__LIVE__ = snapshot;
window.__SNAPSHOT__ = {
  ...snapshot,
  items: snapshot.items.map((item) => ({ ...item,
    stages: Object.fromEntries(snapshot.stageOrder.map((stage) => [stage, item.stages[stage] ?? 'unknown'])),
    blockers: item.blockers.filter((b) => typeof b.text === 'string').map((b) =>
      ({ ...b, since: validDate(b.since) ? b.since : undefined })),
    history: item.history.filter((h) => typeof h.event === 'string' && validDate(h.at)),
    gates: item.gates.filter((g) => g.status !== 'unknown').map((g) => ({ ...g, note: g.note ?? '' })),
  })),
  prState: Object.fromEntries(snapshot.items.filter((i) => i.links?.pr && i.pullRequest).map((i) =>
    [i.links.pr, { state: i.merged === true ? 'MERGED' : i.pullRequest.state?.toUpperCase(), mergedAt: i.pullRequest.mergedAt }])),
  hubs: {}, ledger: { entries: 0, byOutcome: {}, recent: [] }, runsNow: [], openPrs: [],
  sourceStatus: { gh: 'error' },
  gateTimes: { measured: { 'Fast gate|pull_request': measured(timing.pr), 'CI|push': measured(timing.ci) },
    limits: { fastGateSeconds: timing.targetsSeconds?.pr ?? 300, fullCiSeconds: timing.targetsSeconds?.ci ?? 900 } },
};
window.__REPO__ = { readAt: snapshot.sources?.items?.observedAt,
  rounds: snapshot.details.rounds.filter((r) => !r.unknown && r.round).map((r) => ({
    ...r.round, item: r.item, id: `${r.item}/${r.roundId}/${r.revision}`,
    title: r.round.title ?? `Round ${r.roundId}`, status: r.status,
    answeredAt: r.answers?.submittedAt, sample: !!r.sample,
    questions: (Array.isArray(r.round.questions) ? r.round.questions : []).map((q) => {
      const answer = r.answers?.answers?.find((a) => a.questionId === q.id);
      const outputs = answer?.out && typeof answer.out === 'object' ? Object.entries(answer.out)
        .map(([id, text]) => `${id}: ${text}`).join('; ') : '';
      return { ...q, choices: Array.isArray(q.choices) ? q.choices : [],
        ...(r.status === 'answered' ? { chosen: { label: outputs || answer?.custom || 'unknown' }, note: answer?.note } : {}) };
    }),
  })) };
window.__EVIDENCE__ = {};
window.__BUILD__ = null;
