import { fileURLToPath } from 'node:url';
import { action, actionKey } from '../../../factory/conduct/actions.mjs';
import { readRounds } from '../../../factory/rounds/read.mjs';

// The frozen capture is the only source of facts for the stubbed snapshot:
// every value below is read from the capture, or from the repo, evidence and
// build context the approved prototype embeds next to it, and is then
// expressed through the production collector's own inputs (rounds, conductor
// plan and health, usage facts). Nothing here invents factory state; the
// wording follows the approved prototype's rules for the same data.

const root = fileURLToPath(new URL('../../../../', import.meta.url));

// The prototype's To-do wording (docs/prototypes/factory-board/src/core.js):
// a title cut to a few words, and a sentence that always ends with a stop.
const words = (title, limit) => {
  const list = String(title).split(/\s+/u);
  return list.length > limit ? list.slice(0, limit).join(' ').replace(/[,:;.-]+$/u, '') + '…' : title;
};
const sentence = (text) => {
  const value = String(text ?? '').trim();
  return !value ? '' : /[.!?…]$/u.test(value) ? value : value + '.';
};
const latest = (item, name) => (item.gates ?? []).filter((gate) => gate?.name === name)
  .sort((a, b) => (String(a.at ?? '') < String(b.at ?? '') ? 1 : -1))[0] ?? null;
// The capture's prState records when a pull request merged, never the commit
// it merged, so no delivered check can be tied to the merged code.
const mergedRevision = () => null;

// The decision rounds the capture embeds, read from the same work item files
// through the production reader the live collector uses. A drift between the
// frozen capture and the work item files must fail loudly rather than
// silently show different facts.
function captureRounds(repo) {
  const read = readRounds({ root }).filter((entry) => entry && !entry.unknown);
  return (repo?.rounds ?? []).flatMap((round) => {
    const entry = read.find((candidate) => candidate.item === round?.item && candidate.roundId === round?.id);
    if (!entry || entry.status !== round?.status || entry.round?.title !== round?.title ||
      (round.status === 'answered' && entry.answers?.submittedAt !== round.answeredAt)) {
      throw new Error(`capture round ${round?.item ?? '?'}/${round?.id ?? '?'} differs from the work item files`);
    }
    return [entry];
  });
}

// The To-do rows the capture shows: the factory spec and prototype wait for
// the owner's approval (an earlier, more complex build was approved, and an
// approval of an older build is not an approval of this one), and every item
// blocked on the owner's live run waits with it.
function deskPlan({ at, source, repo, build }) {
  const plan = [];
  const factory = repo?.factoryComplete;
  const gates = Object.values(factory?.stages ?? {}).flatMap((stage) => stage?.gates ?? []);
  const approved = gates.find((gate) => gate?.name === 'owner-approved' && /prototype sha256 [0-9a-f]{8}/u.test(gate.note ?? ''));
  const earlier = approved && !(build?.hash ?? '').startsWith(/prototype sha256 ([0-9a-f]{8})/u.exec(approved.note)[1]);
  if (factory?.stage === 'prototype' && (!approved || earlier)) {
    plan.push({ ...action({ key: actionKey('approve-prototype', build.hash), kind: 'you', item: 'factory-complete',
      why: earlier ? 'You approved an earlier, more complex build. This one is simpler, so it needs your approval again. Nothing else in the roadmap can start before it.'
        : 'Nothing else in the roadmap can start before this. Approving lets the read-only board and the first build wave begin.',
      since: at, requestTemplate: { kind: 'approve-prototype', build: build.hash, commit: build.commit, path: build.rel }, guard: { owner: true },
      evidence: ['docs/prototypes/factory-board/factory-board-prototype.html'] }),
    // The card title the live To-do reads; the prototype words it the same way.
    title: 'Approve the factory spec and prototype',
    // The prototype's own time rule for this card (core.js: 'about 10 min').
    estimateMinutes: 10 });
  }
  for (const item of source.items) {
    for (const blocker of (item.blockers ?? []).filter((entry) => entry && !entry.resolvedAt)) {
      const why = sentence(String(blocker.text).replace(/\b[A-Z]{2,}-\d+\b/u, '')
        .replace(/^\s*owner live run/iu, 'Your live run').replace(/\s+/gu, ' ').trim());
      plan.push({ ...action({ key: actionKey('live-test', item.item, blocker.id), kind: 'you', item: item.item,
        why: `${why} Backlog items stay unticked until you run it.`,
        since: at, guard: {}, evidence: [] }),
      title: `${words(item.title, 4)}: your live test`,
      // The prototype's own time rule for a live test (core.js: 'about 20 min').
      estimateMinutes: 20 });
    }
  }
  return plan;
}

// The finding the capture shows on Health: delivered items that still carry a
// failed check, and how many delivered items are not verified.
function healthFindings({ at, source, evidence }) {
  const reported = new Set((evidence?.items?.merged ?? []).map((entry) => entry?.item).filter(Boolean));
  const merged = source.items.filter((item) => reported.has(item.item) ||
    (item.links?.pr && source.prState?.[item.links.pr]?.state === 'MERGED'));
  const failed = merged.filter((item) => [...new Set((item.gates ?? []).map((gate) => gate?.name))]
    .some((name) => latest(item, name)?.result === 'fail'));
  // A delivered item is verified only when every check passed at the revision
  // that was actually merged. The capture, like the factory today, records no
  // merged revision for a delivered item (the prototype's W2 note on the
  // Evidence page), so none of the delivered items can be verified.
  const names = (item) => [...new Set((item.gates ?? []).map((gate) => gate?.name))];
  const verified = merged.filter((item) => names(item).length > 0 && mergedRevision(item) !== null &&
    names(item).every((name) => {
      const record = latest(item, name);
      return record?.result === 'pass' && record.rev === mergedRevision(item);
    }));
  if (!failed.length) return [];
  const unverified = merged.length - verified.length;
  return [{
    kind: 'merged-unverified', since: at, evidence: [],
    reason: `${failed.length === 1 ? '1 item marked merged has' : `${failed.length} items marked merged have`} a failed check, and ${unverified === 1 ? '1 is' : `${unverified} are`} not verified.`,
  }];
}

// The hub lane load the capture read from the hub status file, for the
// Health page's load bars.
function usageFact(source) {
  const usage = source.factoryStatus?.usage;
  if (!Number.isFinite(usage?.fiveHourPct) || !Number.isFinite(usage?.sevenDayPct)) return undefined;
  return { value: { pct5h: usage.fiveHourPct, pct7d: usage.sevenDayPct },
    observedAt: source.factoryStatus.generatedAt ?? source.capturedAt, source: 'hub usage' };
}

// The check timings the capture measured (its own gateTimes), as the collector's speed metric.
function speedMetric(source) {
  const fast = source.gateTimes?.measured?.['Fast gate|pull_request'], full = source.gateTimes?.measured?.['CI|push'];
  if (!fast || !full) return undefined;
  return { source: 'check timing', observedAt: source.capturedAt,
    pr: { n: fast.n, median: fast.median, p90: fast.p90, max: fast.max, last: fast.last },
    ci: { n: full.n, median: full.median, p90: full.p90, max: full.max, last: full.last } };
}

// The collector inputs that carry the capture's facts: the answered round
// with its questions and answers, the To-do desk as the conductor's plan,
// the health finding and the hub load, all observed at the capture time.
export function captureInputs({ source, context }) {
  const at = source.capturedAt;
  return {
    now: () => Date.parse(source.capturedAt),
    rounds: captureRounds(context.repo),
    conductor: {
      passTime: at,
      plan: deskPlan({ at, source, repo: context.repo, build: context.build }),
      health: healthFindings({ at, source, evidence: context.evidence }),
    },
    facts: { repo: source.repo, host: source.host, generatedAt: at, usage: usageFact(source) },
    metrics: { speed: speedMetric(source) },
  };
}
