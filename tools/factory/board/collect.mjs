import schema from './snapshot.schema.json' with { type: 'json' };
import stages from '../stages.json' with { type: 'json' };
import { deriveItem } from '../conduct/derive.mjs';
import { deskItems } from '../rounds/desk.mjs';
import { unmetGates } from '../lib/state.mjs';
import { itemName } from '../lib/cli-util.mjs';
import { isDone, readClosed } from '../lib/derived-done.mjs';

const COLS = [
  ['plan', 'Planning', 'discover, prototype, clarify, spec, plan'],
  ['build', 'Building', 'implement'],
  ['check', 'Checking', 'review, merge'],
  ['done', 'Delivered', 'merged'],
];
const object = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const list = (v) => Array.isArray(v) ? v : [];
const date = (v) => typeof v === 'string' && Number.isFinite(Date.parse(v)) ? v : null;
const finite = (v) => typeof v === 'number' && Number.isFinite(v) && v >= 0;
const fullSha = (v) => typeof v === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/iu.test(v);
const safe = (v, fallback) => {
  try { return JSON.parse(JSON.stringify(v)); } catch { return fallback; }
};
const sourceTime = (value, fallback) => date(value?.observedAt) ?? date(value?.generatedAt) ?? date(fallback);

// This validates the subset of JSON Schema used by snapshot.schema.json.
// Keeping the schema as the source of the rules also makes it useful to other consumers.
export function validateSnapshot(value) {
  const errors = [];
  function visit(v, rule, at) {
    if (rule.$ref) return visit(v, schema.$defs[rule.$ref.slice('#/$defs/'.length)], at);
    if (rule.enum && !rule.enum.includes(v)) errors.push(`${at}: enum`);
    if (Object.hasOwn(rule, 'const') && v !== rule.const) errors.push(`${at}: const`);
    if (rule.type) {
      const types = Array.isArray(rule.type) ? rule.type : [rule.type];
      const matches = (type) => type === 'null' ? v === null
        : type === 'object' ? object(v) : type === 'array' ? Array.isArray(v)
          : type === 'integer' ? Number.isSafeInteger(v)
            : type === 'number' ? typeof v === 'number' && Number.isFinite(v) : typeof v === type;
      if (!types.some(matches)) { errors.push(`${at}: type`); return; }
    }
    if (typeof v === 'string') {
      if (rule.minLength !== undefined && v.length < rule.minLength) errors.push(`${at}: minLength`);
      if (rule.pattern && !new RegExp(rule.pattern, 'u').test(v)) errors.push(`${at}: pattern`);
    }
    if (typeof v === 'number' && rule.minimum !== undefined && v < rule.minimum) errors.push(`${at}: minimum`);
    if (Array.isArray(v)) {
      if (rule.minItems !== undefined && v.length < rule.minItems) errors.push(`${at}: minItems`);
      if (rule.maxItems !== undefined && v.length > rule.maxItems) errors.push(`${at}: maxItems`);
      if (rule.items) v.forEach((entry, i) => visit(entry, rule.items, `${at}[${i}]`));
    }
    if (object(v)) {
      for (const key of rule.required ?? []) if (!Object.hasOwn(v, key)) errors.push(`${at}.${key}: required`);
      for (const [key, child] of Object.entries(rule.properties ?? {})) {
        if (Object.hasOwn(v, key)) visit(v[key], child, `${at}.${key}`);
      }
    }
  }
  visit(value, schema, '$');
  return errors;
}

function number(values, { source, at, now, sample = false, size = null, text } = {}) {
  const known = Array.isArray(values) && values.length > 0 && values.every(finite) && date(at) &&
    Date.parse(at) <= now;
  return {
    values: known ? values : [], text: known ? text ?? values.join(' of ') : 'not measured yet',
    unknown: !known, sample: !!sample, source: source || 'unknown', observedAt: date(at),
    ageMs: date(at) && Date.parse(at) <= now ? now - Date.parse(at) : null,
    sampleSize: Number.isSafeInteger(size) && size >= 0 ? size : null,
  };
}

// The observer keeps develop and every open head separately. A partial read is
// never treated as a complete list, even when some usable rows are retained.
function statesFromFacts(facts, closed) {
  const git = facts?.git;
  const github = facts?.github?.unknown && object(facts.github.value)
    ? { ...facts.github.value, unknown: true } : facts?.github?.value ?? facts?.github;
  const base = list(git?.snapshots).find((entry) => entry.ref === 'origin/develop');
  const pulls = Array.isArray(github?.pulls) ? github.pulls : null;
  let complete = !!base && object(base.items) && !base.error && !git?.headsUnknown &&
    !!pulls && !github?.unknown && github.truncated?.pulls === false;
  if (list(pulls).some((pr) => !object(pr) || !Number.isSafeInteger(pr.number) || pr.number < 1 ||
      !['open', 'closed'].includes(pr.state) || pr.state === 'open' && !fullSha(pr.head?.sha) ||
      pr.merged_at && !date(pr.merged_at))) complete = false;
  const states = new Map();
  for (const [name, entry] of Object.entries(base?.items ?? {})) {
    if (!itemName(name) || !object(entry?.value) || entry.unknown || entry.value.item !== name) complete = false;
    else states.set(entry.value.item, entry.value);
  }
  for (const pr of list(pulls).filter((p) => p?.state === 'open')) {
    const head = list(git?.snapshots).find((entry) => entry.ref === pr.head?.sha);
    if (!head || head.error || head.comparison?.unknown || !object(head.items)) { complete = false; continue; }
    for (const [name, entry] of Object.entries(head.items)) {
      if (!itemName(name) || !object(entry?.value) || entry.unknown || entry.value.item !== name) { complete = false; continue; }
      const state = entry.value;
      if (state.links?.pr === pr.number || state.links?.branch === pr.head?.ref ||
          list(git.links).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha)) {
        if (list(git.divergences).some((d) => d.item === state.item && d.head === pr.head?.sha)) complete = false;
        else states.set(state.item, state);
      }
    }
  }
  for (const state of states.values()) {
    if (Object.hasOwn(closed.items, state.item)) continue;
    const matching = list(pulls).filter((pr) => state.links?.pr != null ? pr.number === state.links.pr
      : state.links?.branch && state.links.branch === pr.head?.ref ||
        list(git?.links).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha));
    if (matching.length > 1) complete = false;
    if (matching.length === 1 && matching[0].state === 'open') {
      const head = list(git?.snapshots).find((entry) => entry.ref === matching[0].head?.sha);
      if (!head?.items?.[state.item]?.value || head.items[state.item].unknown) complete = false;
    }
  }
  return { states: [...states.values()], complete, github, git };
}

function projectItem(state, { github, git, facts, rounds, dailyGates, sample, resolves, closed }) {
  const done = isDone(state, closed);
  const merge = done && Object.hasOwn(closed.items, state.item) ? closed.items[state.item] : null;
  const linkedPr = merge?.pr ?? state.links?.pr;
  const matches = list(github?.pulls).filter((pr) => linkedPr != null ? pr.number === linkedPr
    : state.links?.branch && state.links.branch === pr.head?.ref ||
      list(git?.links).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha));
  const pr = matches.length === 1 ? matches[0] : null;
  const openHead = pr?.state === 'open' ? list(git?.snapshots).find((entry) => entry.ref === pr.head?.sha) : null;
  const headValid = pr?.state !== 'open' || !!openHead && !openHead.error && !openHead.comparison?.unknown &&
    !!openHead.items?.[state.item]?.value && !openHead.items[state.item].unknown &&
    !list(git?.divergences).some((d) => d.item === state.item && d.head === pr.head?.sha);
  const recordedMerge = Object.values(state.stages ?? {}).some((entry) =>
    Number.isSafeInteger(entry?.closedBy?.pr) && fullSha(entry.closedBy.mergeSha));
  const merged = merge || pr?.merged_at || done && recordedMerge ? true
    : pr && ['open', 'closed'].includes(pr.state) ? false
      : done || matches.length > 1 || github?.unknown || github?.truncated?.pulls !== false ? null : false;
  const head = headValid && matches.length === 1 ? pr?.head?.sha : null;
  let derived = null;
  if (head && !github?.unknown && github?.truncated?.pulls === false) {
    try {
      const input = facts?.items?.[state.item] ?? {};
      derived = deriveItem({ ...input, state, pr, head, github, rounds,
        requiredChecks: input.requiredChecks ?? github.heads?.[head]?.requiredChecks?.map((check) => check.name),
        prepush: input.prepush ?? (facts?.prepush?.result?.head === head ? facts.prepush : undefined),
        attestationReader: input.attestationReader ?? facts?.attestationReader });
    } catch { /* A bad derivation stays unknown. */ }
  }
  const gateData = derived?.gates ?? {};
  const itemSample = !!(sample || state.sample);
  const stageMap = Object.fromEntries(stages.order.map((name) => [name,
    typeof state.stages?.[name] === 'string' ? state.stages[name] : state.stages?.[name]?.status ?? 'unknown']));
  const gates = stages.order.flatMap((stage) => {
    const entry = state.stages?.[stage];
    const lightSkip = ['discover', 'spec', 'plan'].includes(stage) &&
      list(state.history).some((event) => event?.event === 'skipped' && event.stage === stage &&
        event.detail === 'started at implement (light work item)');
    if (stages.optional.includes(stage) && ['skipped', 'not-needed'].includes(stageMap[stage]) ||
        stageMap[stage] === 'skipped' && lightSkip) return [];
    const records = list(entry?.gates);
    return list(stages.requiredGates[stage]).map((name) => {
      const record = records.filter((g) => g?.name === name).at(-1);
      const gate = gateData[name];
      const previous = object(dailyGates) && !dailyGates.unknown ? dailyGates[name] : null;
      const statusRecord = list(github?.heads?.[head]?.statuses).find((s) => s.context === `factory/${name}`);
      const manual = record?.manual === true || statusRecord?.description?.endsWith(' (hand-recorded)') === true;
      const evidence = list(gate?.evidence).filter((ref) => typeof ref === 'string');
      const evidenceStatus = evidence.map((ref) => {
        let verified = false;
        try { verified = resolves(ref, gate?.rev) === true; } catch { /* Unknown evidence. */ }
        return { ref, status: verified ? 'verified' : 'unverified' };
      });
      const evidenceVerified = evidenceStatus.length > 0 && evidenceStatus.every((entry) => entry.status === 'verified');
      const failed = gate?.state === 'fail' || record?.result === 'fail' && (!record.rev || record.rev === head);
      const valid = !failed && gate?.state === 'pass' && fullSha(head) && gate.rev === head && evidenceVerified;
      const status = valid ? 'proven' : failed ? 'failed'
        : gate?.state === 'pass' || record?.result === 'pass' || previous?.state === 'pass' ? 'unproven' : 'unknown';
      const result = gate?.state && gate.state !== 'unknown' ? gate.state : record?.result ?? previous?.state ?? 'unknown';
      return { stage, name, result, status, rev: gate?.rev ?? record?.rev ?? null,
        at: date(record?.at), note: typeof record?.note === 'string' ? record.note : '',
        evidence: evidence.length ? evidence : list(record?.evidence).filter((ref) => typeof ref === 'string'),
        evidenceStatus: evidence.length ? evidenceStatus : list(record?.evidence).filter((ref) => typeof ref === 'string')
          .map((ref) => ({ ref, status: 'unverified' })),
        manual, label: `${status === 'unproven' ? 'Recorded, unproven' : status === 'proven' ? 'Proven' : status === 'failed' ? 'Failed' : 'Unknown'}${manual ? ' (hand-recorded)' : ''}`,
        sample: !!(itemSample || record?.sample || gate?.sample || previous?.sample),
        ...(previous ? { lastKnown: safe(previous, {}) } : {}) };
    });
  });
  const unmet = gates.filter((g) => g.status !== 'proven').map((g) => g.name);
  const absorbedBy = typeof state.absorbedBy === 'string' && state.absorbedBy.trim() ? state.absorbedBy : null;
  const lane = merge ? 'done' : absorbedBy ? 'plan' : merged === true ? 'done' : state.stage === 'implement' ? 'build'
    : ['review', 'merge'].includes(state.stage) ? 'check' : stages.order.includes(state.stage) ? 'plan' : null;
  const tag = merge ? '' : absorbedBy ? 'Folded' : merged ? '' : state.stage === 'merge' ? 'Merge: waiting for the pull request'
    : stages.order.includes(state.stage) ? state.stage[0].toUpperCase() + state.stage.slice(1) : 'Unknown';
  const truth = merged === true ? gates.length && !unmet.length ? 'verified' : 'merged-unverified'
    : gates.some((g) => g.status === 'failed') ? 'failing' : lane && merged === false ? 'in-progress' : 'unknown';
  const blockers = list(state.blockers).filter((b) => object(b) && !b.resolvedAt);
  return { item: state.item, title: typeof state.title === 'string' ? state.title : state.item,
    stage: typeof state.stage === 'string' ? state.stage : 'unknown', stages: stageMap,
    stageUpdatedAt: date(state.stages?.[state.stage]?.updatedAt) ?? date(state.stageUpdatedAt),
    unmet, blockers: safe(blockers, []), links: safe(merge ? { ...state.links, pr: merge.pr } : state.links ?? {}, {}),
    gates, absorbedBy, head: fullSha(head) ? head : null,
    pullRequest: merge ? { number: merge.pr, state: 'closed', mergedAt: date(merge.mergedAt) }
      : pr ? { number: pr.number ?? null, state: pr.state ?? null, mergedAt: date(pr.merged_at) } : null,
    handoff: object(state.handoff) ? safe(state.handoff, null) : null, history: safe(list(state.history), []),
    decisions: safe(list(state.decisions), []), merged, lane, stageTag: tag, truth, sample: itemSample };
}

// Capture the underlying observations, not the board's proof or headline
// projection. Null means that the corresponding prototype source was not read.
function captureFacts({ states, complete, observed, facts, metrics, capturedAt, itemsAt, itemsSource }) {
  const github = observed.github;
  const pulls = Array.isArray(github?.pulls) ? github.pulls : null;
  const githubComplete = !!pulls && !facts?.github?.unknown && !github?.unknown && github.truncated?.pulls === false &&
    pulls.every((pr) => object(pr) && Number.isSafeInteger(pr.number) && pr.number > 0 &&
      ['open', 'closed'].includes(pr.state) && (pr.merged_at == null || date(pr.merged_at)));
  const rawItems = states.map((s) => {
    const entries = Object.entries(s.stages ?? {});
    let unmet = Array.isArray(s.unmet) ? safe(s.unmet, null) : null;
    if (unmet === null) {
      try { unmet = unmetGates(s); } catch { /* The source did not provide enough to calculate it. */ }
    }
    return {
      item: s.item, title: typeof s.title === 'string' ? s.title : null,
      stage: typeof s.stage === 'string' ? s.stage : null,
      stages: Object.fromEntries(entries.map(([name, value]) => [name, typeof value === 'string' ? value : value?.status ?? 'unknown'])),
      stageUpdatedAt: date(s.stages?.[s.stage]?.updatedAt) ?? date(s.stageUpdatedAt),
      unmet,
      blockers: Array.isArray(s.blockers) ? safe(s.blockers.filter((b) => object(b) && !b.resolvedAt), null) : null,
      links: object(s.links) ? safe(s.links, null) : null,
      gates: Array.isArray(s.gates) ? safe(s.gates, null) : entries.length && entries.every(([, value]) => Array.isArray(value?.gates))
        ? safe(entries.flatMap(([stage, value]) => value.gates.map((gate) => ({ ...gate, stage }))), null) : null,
      handoff: object(s.handoff) ? safe(s.handoff, null) : null, lastEventAt: date(list(s.history).at(-1)?.at),
      history: Array.isArray(s.history) ? safe(s.history, null) : null,
      decisions: Array.isArray(s.decisions) ? safe(s.decisions, null) : null,
      ...(s.absorbedBy ? { absorbedBy: s.absorbedBy } : {}),
    };
  });
  const prState = pulls && Object.fromEntries(pulls.filter((pr) => Number.isSafeInteger(pr?.number)).map((pr) => [
    pr.number, { state: pr.merged_at != null && !date(pr.merged_at) ? 'UNKNOWN' : pr.merged_at ? 'MERGED'
      : pr.state === 'open' ? 'OPEN' : pr.state === 'closed' && pr.merged_at === null ? 'CLOSED' : 'UNKNOWN',
      mergedAt: date(pr.merged_at), base: pr.base?.ref ?? null },
  ]));
  const hubEntries = object(facts?.hub) && !facts.hub.unknown ? Object.entries(facts.hub) : [];
  const hubs = hubEntries.length ? Object.fromEntries(hubEntries.map(([name, source]) => {
    if (source?.unknown || !Array.isArray(source?.value?.jobs)) return [name, null];
    return [name, { reachable: true, runningNow: safe(source.value.jobs.filter((job) =>
      ['running', 'queued', 'claimed'].includes(job.status)), []), truncated: source.value.truncated ?? null }];
  })) : null;
  const usage = facts?.usage && !facts.usage.unknown ? facts.usage.value : null;
  const speed = metrics?.speed && !metrics.speed.unknown ? metrics.speed : null;
  const timing = (value) => object(value) ? {
    n: value.n ?? null, median: value.median ?? null, p90: value.p90 ?? null,
    max: value.max ?? null, last: value.last ?? null, samples: safe(value.samples ?? null, null),
  } : null;
  return {
    repo: typeof facts?.repo === 'string' ? facts.repo : null, capturedAt,
    host: typeof facts?.rawHost === 'string' ? facts.rawHost : typeof facts?.host === 'string' ? facts.host : null,
    sources: {
      items: itemsAt ? itemsSource : null,
      itemsObservedAt: itemsAt, itemsComplete: complete,
    },
    items: rawItems, stageOrder: stages.order, requiredGates: stages.requiredGates, optionalStages: stages.optional,
    sourceStatus: { gh: githubComplete ? 'ok' : github?.unknown || facts?.github?.unknown ? 'error' : null },
    openPrs: githubComplete ? pulls.filter((pr) => pr.state === 'open').map((pr) => ({
      number: pr.number, title: pr.title ?? null, branch: pr.head?.ref ?? null, base: pr.base?.ref ?? null,
      draft: typeof pr.draft === 'boolean' ? pr.draft : null, updatedAt: pr.updated_at ?? null,
      createdAt: pr.created_at ?? null, checks: null,
    })) : null,
    prState: prState ?? null,
    gateTimes: { measured: {
      'Fast gate|pull_request': timing(speed?.pr),
      'CI|push': timing(speed?.ci),
    }, limits: { fastGateSeconds: 300, fullCiSeconds: 900 } },
    runsNow: null,
    factoryStatus: usage ? { usage: { fiveHourPct: usage.pct5h ?? null, sevenDayPct: usage.pct7d ?? null } } : null,
    escalation: safe(!facts?.sessions?.escalation?.unknown ? facts?.sessions?.escalation?.value ?? null : null, null),
    watchdog: safe(!facts?.sessions?.episodes?.unknown ? facts?.sessions?.episodes?.value ?? null : null, null),
    watchdogLastRun: null, watchdogRuns24h: null,
    ledger: object(facts?.ledger) && !facts.ledger.unknown ? safe(facts.ledger, null) : null, hubs,
    gateRecording: null, syncFlags: null,
  };
}

// Project the supplied observations and the local completion overlay. Gate
// evidence is proven only when the supplied resolver confirms it.
export function collect({ conductor, facts, rounds, daily, metrics = {}, sample = false,
  now = Date.now, resolves = () => false, closedPath } = {}) {
  const clock = now();
  if (!Number.isFinite(clock)) throw new Error('invalid board clock');
  const capturedAt = new Date(clock).toISOString();
  const factTime = date(facts?.generatedAt);
  const dailyValue = daily?.value ?? daily;
  sample = !!(sample || facts?.sample || conductor?.sample);
  const closed = closedPath === undefined && facts?.closed ? facts.closed : readClosed(closedPath);
  const observed = statesFromFacts(facts, closed);
  let states = observed.states;
  let complete = observed.complete;
  let itemsAt = factTime;
  let itemsSource = list(observed.git?.snapshots).some((entry) => entry?.ref === 'origin/develop')
    ? 'git and GitHub observations' : null;
  if (!states.length && !complete && Array.isArray(dailyValue?.items)) {
    states = dailyValue.items;
    itemsAt = date(dailyValue.generatedAt);
    itemsSource = 'daily snapshot (last known)';
    sample ||= dailyValue.sample === true;
  }
  const validStates = states.filter((s) => object(s) && itemName(s.item));
  if (validStates.length !== states.length) complete = false;
  const items = validStates.map((s) => projectItem(s, { ...observed, facts, rounds: list(rounds),
    dailyGates: dailyValue?.gates?.[s.item], sample, resolves, closed }));
  if (items.some((item) => !item.lane || item.merged === null)) complete = false;
  const plan = Array.isArray(conductor?.plan) ? conductor.plan : [];
  const roundRows = deskItems(rounds).map((row) => {
    const original = list(rounds).find((entry) => entry?.item === row.item && entry.roundId === row.round &&
      (row.revision === undefined || entry.revision === row.revision));
    return original?.sample || original?.round?.sample ? { ...row, sample: true } : row;
  });
  const actionRows = plan.filter((a) => a?.kind === 'you' &&
    !(a.requestTemplate?.kind === 'answer-round' && roundRows.some((r) =>
      r.kind === 'decision' && r.item === a.item && r.round === a.requestTemplate.roundId)));
  // A time hint is shown only when its source states one: the conductor's
  // action or the round file carries `estimateMinutes`. Without it the field is
  // absent and the board says "unknown"; the collector never estimates.
  const minutes = (...values) => values.find((v) => Number.isSafeInteger(v) && v > 0 && v <= 600);
  const roundOf = (row) => list(rounds).find((entry) => entry?.item === row.item && entry.roundId === row.round &&
    (row.revision === undefined || entry.revision === row.revision));
  const desk = [...roundRows.filter((r) => r.kind !== 'unknown'), ...actionRows]
    .map((row) => {
      const estimate = minutes(row.estimateMinutes, row.kind === 'decision' ? roundOf(row)?.round?.estimateMinutes : undefined);
      return { ...safe(row, {}), ...(estimate ? { estimateMinutes: estimate } : {}), sample: !!(sample || row.sample) };
    });
  const sampleItems = !!sample || items.some((item) => item.sample || item.gates.some((g) => g.sample));
  const sampleDesk = !!sample || desk.some((row) => row.sample);
  const nopts = { now: clock, at: itemsAt, source: itemsAt && itemsSource ? itemsSource : 'unknown',
    sample: sampleItems, size: items.length };
  const lanes = COLS.map(([id, label, hint]) => {
    const ids = items.filter((item) => item.lane === id).map((item) => item.item);
    return { id, label, hint, items: ids, count: number(complete ? [ids.length] : null, nopts) };
  });
  const delivered = items.filter((item) => item.merged === true && !item.absorbedBy);
  const proofKnown = delivered.every((item) => item.gates.every((gate) => gate.status !== 'unknown'));
  const proven = number(complete && proofKnown ? [delivered.filter((item) => item.truth === 'verified').length, delivered.length] : null, nopts);
  const speedInput = metrics.speed;
  const speedAt = sourceTime(speedInput, null);
  const pr = speedInput?.pr, ci = speedInput?.ci;
  const speedKnown = !speedInput?.unknown && Number.isSafeInteger(pr?.n) && pr.n > 0 && finite(pr.p90) &&
    Number.isSafeInteger(ci?.n) && ci.n > 0 && finite(ci.p90);
  const speedStale = speedAt && Date.parse(speedAt) <= clock && clock - Date.parse(speedAt) > 14 * 86400000;
  const speed = number(speedKnown && !speedStale ? [pr.p90, ci.p90] : null, { source: speedInput?.source ?? 'check timing',
    at: speedAt, now: clock, sample: !!(sample || speedInput?.sample),
    text: speedKnown ? `${pr.p90} s check, ${ci.p90} s full CI` : undefined,
    size: speedKnown ? Math.min(pr.n, ci.n) : null });
  if (speedStale) { speed.reason = 'stale'; speed.text = 'unknown-stale'; }
  else if (speedInput?.unknown) speed.reason = speedInput.reason;
  const hands = metrics.handsOff;
  const handsKnown = Number.isSafeInteger(hands?.automatic) && hands.automatic >= 0 &&
    Number.isSafeInteger(hands?.total) && hands.total > 0 && hands.automatic <= hands.total;
  const handsOff = number(handsKnown ? [100 * hands.automatic / hands.total] : null, {
    source: hands?.source ?? 'conductor action log', at: sourceTime(hands, null), now: clock,
    sample: !!(sample || hands?.sample), size: handsKnown ? hands.total : null,
    text: handsKnown ? `${100 * hands.automatic / hands.total}%` : undefined });
  const usage = facts?.usage;
  const usageValue = usage?.value;
  const usageOpts = { now: clock, at: sourceTime(usage, null), source: usage?.source ?? 'hub usage',
    sample: !!(sample || usage?.sample || usageValue?.sample) };
  const usageNumber = (v) => number(finite(v) && v <= 100 && !usage?.unknown ? [v] : null, usageOpts);
  const summaryHealth = plan.flatMap((a) => a?.command?.type === 'write-daily-summary' ? list(a.command.content?.health) : []);
  const health = [...list(conductor?.health), ...list(conductor?.recorderSummary?.command?.content?.health), ...summaryHealth,
    ...roundRows.filter((r) => r.kind === 'unknown')].filter(object);
  const sessions = facts?.sessions;
  const hub = facts?.hub;
  const github = observed.github;
  const blindChecks = list(github?.pulls).filter((p) => p?.state === 'open').some((p) =>
    !github.heads?.[p.head?.sha] || github.heads[p.head.sha].checkRuns?.unknown ||
    github.heads[p.head.sha].statuses?.unknown || github.truncated?.heads?.[p.head.sha]?.checkRuns !== false ||
    github.truncated?.heads?.[p.head.sha]?.statuses !== false);
  const activeUnknown = items.some((item) => item.merged !== true &&
    item.gates.some((gate) => gate.stage === item.stage && ['unknown', 'unproven'].includes(gate.status)));
  const passAt = date(conductor?.passTime);
  const liveness = conductor?.liveness;
  const passAge = passAt && Date.parse(passAt) <= clock ? clock - Date.parse(passAt) : null;
  const staleAge = liveness ? liveness.state === 'stale' && finite(liveness.ageSeconds) ? liveness.ageSeconds * 1000 : null
    : passAge !== null && passAge > 2 * 60 * 60 * 1000 ? passAge : null;
  const incomplete = !complete || activeUnknown || !Array.isArray(rounds) || roundRows.some((r) => r.kind === 'unknown') ||
    !Array.isArray(conductor?.plan) || !factTime || !date(conductor?.passTime) ||
    clock - Date.parse(factTime) > 2 * 60 * 60 * 1000 || Date.parse(factTime) > clock ||
    clock - Date.parse(conductor.passTime) > 2 * 60 * 60 * 1000 || Date.parse(conductor.passTime) > clock ||
    !!conductor?.error || liveness && liveness.state !== 'alive' || health.length > 0 || facts?.usage?.unknown || !object(facts?.usage?.value) ||
    !object(hub) || hub.unknown || !Object.keys(hub).length ||
    Object.values(hub).some((h) => !h || h.unknown || h.value?.truncated !== false) ||
    !object(sessions) || sessions.unknown || !sessions.episodes || sessions.episodes.unknown ||
    !sessions.escalation || sessions.escalation.unknown || !Array.isArray(sessions.escalation?.value?.unknown) ||
    !Array.isArray(sessions.escalation?.value?.open) || list(sessions.escalation?.value?.unknown).length > 0 ||
    list(sessions.escalation?.value?.open).length > 0 ||
    github?.findings?.unknown || github?.truncated?.advisoryWorkflows === true || blindChecks;
  const failed = items.find((item) => item.truth === 'failing');
  const deliveredFailure = items.find((item) => item.merged && item.gates.some((gate) => gate.status === 'failed'));
  const deliveredUnproven = items.find((item) => item.truth === 'merged-unverified' && !item.absorbedBy);
  const staleSentence = staleAge !== null
    ? `The automatic mover (conductor) is stale; its last ${liveness ? 'successful signal' : 'pass'} was ${Math.floor(staleAge / 60000)} min ago.` : null;
  const state = failed ? { word: 'Stuck', sentence: `${failed.title} has a failed check.` }
    : desk.length ? { word: 'Needs you', sentence: incomplete ? 'Something needs you; other conditions are unknown.' : 'Something needs you.' }
      : staleSentence ? { word: 'Cannot tell', sentence: staleSentence }
      : deliveredFailure ? { word: 'Problem', sentence: `${deliveredFailure.title} was delivered with a failed check.` }
        : deliveredUnproven ? { word: 'Cannot tell', sentence: `${deliveredUnproven.title} was delivered with checks not proven.` }
      : incomplete ? { word: 'Cannot tell', sentence: 'Some factory observations are unknown or stale.' }
        : { word: 'Healthy', sentence: 'No problems were observed.' };
  const deskCount = number(Array.isArray(rounds) && Array.isArray(conductor?.plan) && passAge !== null &&
    passAge <= 2 * 60 * 60 * 1000 && !roundRows.some((r) => r.kind === 'unknown') ? [desk.length] : null,
    { now: clock, at: date(conductor?.passTime), source: 'decision rounds and conductor plan', sample: sampleDesk, size: desk.length });
  const snapshot = {
    repo: typeof facts?.repo === 'string' ? facts.repo : null, capturedAt, host: typeof facts?.host === 'string' ? facts.host : null,
    sources: { items: { source: nopts.source, observedAt: itemsAt, complete },
      conductor: { observedAt: passAt, ...(liveness ? { liveness: safe(liveness, null) } : {}) },
      hub: object(hub) && hub.unknown ? { unknown: true, reason: hub.reason ?? 'unavailable' }
        : object(hub) ? Object.fromEntries(Object.entries(hub).map(([name, value]) =>
          [name, value?.unknown ? { unknown: true, reason: value.reason ?? 'unavailable' } : { unknown: false }]))
          : { unknown: true, reason: 'unavailable' } },
    items, stageOrder: stages.order, requiredGates: stages.requiredGates, optionalStages: stages.optional,
    facts: captureFacts({ states: validStates, complete, observed, facts, metrics, capturedAt, itemsAt, itemsSource }),
    sample: !!(sample || sampleItems || sampleDesk || speed.sample || handsOff.sample || usageOpts.sample),
    state: { ...state, sample: !!(sample || sampleItems || sampleDesk) },
    desk: { items: desk, count: deskCount }, lanes, numbers: { proven, speed, handsOff },
    details: { plan: safe(plan.filter(object), []), rounds: safe(list(rounds).filter(object), []),
      health: safe(health, []), hubLoad: { label: 'Hub load proxy, not your Claude quota',
        fiveHour: usageNumber(usageValue?.pct5h), sevenDay: usageNumber(usageValue?.pct7d) },
      daily: object(dailyValue) ? safe(dailyValue, null) : null,
      timing: { pr: speed.unknown ? null : safe(pr, null), ci: speed.unknown ? null : safe(ci, null),
        targetsSeconds: { pr: 300, ci: 900 } } },
  };
  const errors = validateSnapshot(snapshot);
  if (errors.length) throw new Error(`invalid board snapshot: ${errors.join(', ')}`);
  return snapshot;
}

export { collectSnapshot } from './live.mjs';
