import { deriveItem } from './derive.mjs';
import { action, actionKey } from './actions.mjs';
import { escalationActions } from './escalation.mjs';
import { dailySummary } from './daily-summary.mjs';
import { hubBatchActions } from './hub-batch.mjs';
import { approvalActions } from './approve-actions.mjs';
import { proposeChecks } from '../learn/propose.mjs';
import { evaluateGuard } from '../dispatch/guard.mjs';
import { isWorkRequest } from '../dispatch/store.mjs';
import stages from '../stages.json' with { type: 'json' };

const interval = 10 * 60 * 1000;
const integration = 'develop';
const sha = (value) => typeof value === 'string' && /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/iu.test(value);
const itemName = (value) => typeof value === 'string' && /^[a-z0-9][a-z0-9-]*$/u.test(value);
const isObj = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const list = (value) => Array.isArray(value) ? value : [];
const rows = (value) => list(value).filter(isObj);
const time = (value) => typeof value === 'number' ? value : Date.parse(value);
// Identifiers end up in keys and in file paths, so only a plain safe alphabet is accepted.
const safeId = (value) => typeof value === 'string' && /^[A-Za-z0-9._-]{1,80}$/u.test(value) &&
  value !== '.' && value !== '..' && !value.includes('..');
const failureClassOf = (value) => typeof value === 'string' && /^[a-z0-9-]{1,40}$/u.test(value) ? value : 'other';
const iso = (ms) => {
  if (!Number.isFinite(ms)) return null;
  const date = new Date(ms);
  return Number.isFinite(date.getTime()) ? date.toISOString() : null;
};
// Same round-trip rule as the dispatcher guard: only strict UTC ISO-8601 strings are a clock.
function strictUtc(value) {
  if (typeof value !== 'string') return NaN;
  const parsed = Date.parse(value);
  const text = iso(parsed);
  return text && (value === text || value === text.replace(/\.000Z$/u, 'Z')) ? parsed : NaN;
}
const itemValues = (items) => Object.values(isObj(items) ? items : {}).filter(isObj);
const linksOf = (entry) => isObj(entry?.links) ? entry.links : {};
const sameRepo = (pr) => {
  const head = pr.head?.repo?.full_name, base = pr.base?.repo?.full_name;
  return typeof head === 'string' && head.length > 0 && head === base;
};

// facts is an observer snapshot. facts.items optionally supplies derivation inputs
// (prepush, packets, lint, rounds, attestationReader, carryForward) per item.
// state is an array of work-item states, or omitted to use the develop snapshot.
// ledger is an array of starts in dispatcher-guard format, or ledger rows joined
// to store records by actionId. An unjoinable row leaves start history unknown.
// The observation timestamp is the clock. No filesystem, clock or network reads occur here.
// Malformed rows (null or non-object elements) are skipped; this function never throws on them.
export function plan(facts, state, ledger, requests, usage, { wiring = false } = {}) {
  facts = isObj(facts) ? facts : {};
  if (usage === undefined) usage = facts.usage;
  const now = strictUtc(facts.generatedAt);
  const since = Number.isFinite(now) ? facts.generatedAt : null;
  const recheck = iso(now + interval);
  const output = new Map();
  const health = [];
  const add = (value) => { if (!output.has(value.key)) output.set(value.key, value); };
  const wait = (item, key, why, at = recheck, evidence = []) => add(action({
    key, kind: 'wait', item, why, since,
    command: { type: 'recheck', at }, guard: { reason: why, recheckAt: at }, evidence,
  }));
  if (wiring) for (const entry of rows(facts.mergePlans)) {
    const verdict = entry.verdict;
    const runnable = Number.isFinite(now) && entry.recorded === true && entry.eligible === true && entry.level === 3 &&
      verdict?.decision === 'merge' && Array.isArray(verdict.reasons) && verdict.reasons.length === 0;
    add(action({ key: actionKey('merge', entry.pr, entry.head), kind: runnable ? 'auto' : 'wait', item: null,
      why: `PR #${entry.pr}: merge guard ${verdict?.decision ?? 'unknown'}${verdict?.reasons?.length ? ` (${verdict.reasons.join('; ')})` : ''}${entry.recorded ? '' : '; shadow plan not recorded'}`,
      since, command: runnable ? { type: 'merge', pr: entry.pr, head: entry.head } : { type: 'recheck', at: recheck },
      guard: { level: 3, verdict, recorded: entry.recorded === true, eligible: entry.eligible === true }, evidence: [] }));
  }
  if (!Number.isFinite(now)) {
    wait(null, actionKey('observation', 'facts-time-unknown'), 'Observation time is unknown', null);
    return [...output.values()];
  }
  const rawGithub = facts.github?.value ?? facts.github;
  const github = isObj(rawGithub) ? rawGithub : null;
  const pulls = Array.isArray(github?.pulls) ? rows(github.pulls) : null;
  const git = isObj(facts.git) ? facts.git : {};
  const snapshots = rows(git.snapshots);
  const gitLinks = rows(git.links);
  const divergences = rows(git.divergences);
  const base = snapshots.find((snapshot) => snapshot.ref === `origin/${integration}`);
  const records = state == null ? itemValues(base?.items).map((entry) => entry.value).filter(isObj)
    : Array.isArray(state) ? rows(state) : isObj(state) ? Object.values(state).filter(isObj) : [];
  if (state == null && pulls) {
    const known = new Set(records.map((entry) => entry.item));
    for (const pr of pulls.filter((entry) => entry.state === 'open' && entry.head?.sha)) {
      const snapshot = snapshots.find((entry) => entry.ref === pr.head.sha);
      for (const observed of itemValues(snapshot?.items)) {
        const value = observed.value;
        if (isObj(value) && !known.has(value.item) && (value.links?.pr === pr.number || value.links?.branch === pr.head.ref ||
            gitLinks.some((link) => link.item === value.item && link.branch === pr.head.ref && link.ref === pr.head.sha))) {
          records.push(value);
          known.add(value.item);
        }
      }
    }
  }
  if (!pulls || github?.unknown) wait(null, actionKey('observation', 'github'), 'GitHub is unknown', recheck);
  else if (github.truncated?.pulls !== false) wait(null, actionKey('observation', 'github'), 'GitHub pull list is incomplete', recheck);
  if (state == null && (!base || base.error)) wait(null, actionKey('observation', 'git'), 'Develop states are unknown', recheck);

  const reqs = rows(requests).filter(isWorkRequest);
  for (const entry of approvalActions(reqs, facts.approvalBuilds, since)) add(entry);
  const activeRequests = reqs.filter((entry) => ['Waiting for usage', 'Queued', 'Working', 'Needs you'].includes(entry.status));
  const running = Array.isArray(requests) ? activeRequests.filter((entry) => entry.status === 'Working') : null;
  const starts = Array.isArray(ledger) ? ledger.map((entry) => {
    if (isObj(entry) && entry.context && Number.isSafeInteger(entry.startedAt)) return entry.context.diagnoseActionKey
      ? { ...entry, actionKey: entry.context.diagnoseActionKey } : entry;
    const request = isObj(entry) && entry.actionId != null ? reqs.find((value) => value.id === entry.actionId) : undefined;
    return request ? { actionKey: request.context?.diagnoseActionKey ?? request.actionKey,
      kind: request.kind, context: request.context, startedAt: time(entry.at) } : entry;
  }) : null;
  if (starts) {
    for (const request of activeRequests.filter((entry) => entry.status !== 'Needs you')) {
      if (!starts.some((start) => start?.actionKey === request.actionKey)) {
        starts.push({ actionKey: request.actionKey, kind: request.kind, context: request.context, startedAt: time(request.createdAt) });
      }
    }
  }
  const projected = [];
  for (const request of activeRequests.filter((entry) => entry.status === 'Needs you' && itemName(entry.context?.item) && entry.actionKey && safeId(entry.id))) {
    add(action({ key: actionKey(request.actionKey, 'needs-you'), kind: 'you', item: request.context.item,
      why: 'A request needs your answer', since: request.createdAt ?? since,
      requestTemplate: { kind: 'answer-request', requestId: request.id },
      guard: { owner: true }, evidence: [] }));
  }
  const validRounds = rows(facts.rounds);
  for (const round of validRounds.filter((entry) => entry.status === 'pending' && itemName(entry.item) && safeId(entry.roundId) &&
      Number.isSafeInteger(entry.revision) && entry.revision >= 0)) {
    add(action({ key: actionKey(round.item, 'decision', round.roundId, round.revision), kind: 'you', item: round.item,
      why: 'Decision round needs an answer', since,
      requestTemplate: { kind: 'answer-round', roundId: round.roundId, revision: round.revision },
      guard: { owner: true }, evidence: [`.forge/${round.item}/decisions/${round.roundId}.round.json`] }));
  }
  for (let entry of records.sort((a, b) => String(a?.item) < String(b?.item) ? -1 : String(a?.item) > String(b?.item) ? 1 : 0)) {
    if (!itemName(entry?.item) || !stages.order.includes(entry.stage)) continue;
    const item = entry.item;
    try {
      const itemLinks = linksOf(entry);
      const matches = (pulls ?? []).filter((pr) => itemLinks.pr != null
        ? pr.number === itemLinks.pr : (itemLinks.branch && pr.head?.ref === itemLinks.branch) ||
          gitLinks.some((link) => link.item === item && link.branch === pr.head?.ref && link.ref === pr.head?.sha));
      if (matches.length > 1) {
        wait(item, actionKey(item, 'pr-ambiguous'), 'Multiple pull requests match this item');
        continue;
      }
      const pr = matches[0];
      const byNumber = itemLinks.pr != null;
      const branchLookup = github?.lookups?.branches?.[itemLinks.branch];
      const exactMatch = pr && (byNumber && github?.lookups?.numbers?.[pr.number] === true ||
        itemLinks.branch === pr.head?.ref && branchLookup?.complete === true &&
        Array.isArray(branchLookup.numbers) && branchLookup.numbers.length === 1 && branchLookup.numbers[0] === pr.number);
      const verifiedMatch = github?.truncated?.pulls === false || exactMatch;
      if (state == null && pr?.state === 'open') {
        const snapshot = snapshots.find((head) => head.ref === pr.head?.sha);
        const observed = snapshot?.items?.[item];
        if (snapshot?.error || snapshot?.comparison?.unknown || observed?.unknown || !isObj(observed?.value) ||
            divergences.some((divergence) => divergence.item === item && divergence.head === pr.head?.sha)) {
          wait(item, actionKey(item, 'state-unknown'), 'Pull request state is unknown or diverged');
          continue;
        }
        entry = observed.value;
        if (entry.item !== item || !stages.order.includes(entry.stage)) {
          wait(item, actionKey(item, 'state-unknown'), 'Pull request state is invalid');
          continue;
        }
      }
      const links = linksOf(entry);
      const clean = { ...entry, blockers: rows(entry.blockers) };
      for (const stage of stages.order) {
        const latest = new Map(rows(entry.stages?.[stage]?.gates).map((record) => [record.name, record]));
        for (const record of latest.values()) {
          if (record.manual !== true || !itemName(record.name)) continue;
          wait(item, actionKey(item, 'hand-recorded', stage, record.name),
            `${record.name} (hand-recorded): ${record.result}`, recheck, list(record.evidence).filter((ref) => typeof ref === 'string'));
        }
      }
      if (!links.pr && !links.branch && !links.thread && !list(links.backlog).length) {
        wait(item, actionKey(item, 'unlinked'), 'Unlinked work item');
      }
      const supplied = isObj(facts.items) && isObj(facts.items[item]) ? facts.items[item] : {};
      const inputs = { ...supplied,
        attestationReader: supplied.attestationReader ?? facts.attestationReader,
        prepush: supplied.prepush ?? (facts.prepush?.result?.head === pr?.head?.sha ? facts.prepush : undefined) };
      const statuses = github?.heads?.[pr?.head?.sha]?.statuses;
      const seenStatuses = new Set();
      for (const status of rows(statuses)) {
        if (typeof status.context !== 'string' || seenStatuses.has(status.context)) continue;
        seenStatuses.add(status.context);
        const name = status.context.startsWith('factory/') ? status.context.slice(8) : '';
        if (itemName(name) && typeof status.description === 'string' && status.description.endsWith(' (hand-recorded)')) {
          wait(item, actionKey(item, 'hand-recorded-status', name), `${name} (hand-recorded): ${status.state}`,
            recheck, [status.target_url].filter((ref) => typeof ref === 'string' && ref.length));
        }
      }
      if (pr?.merged_at && Number.isSafeInteger(pr.number) && sha(pr.merge_commit_sha)) {
        // closeOnMerge requires a recorded PR link and independently verifies the merge.
        // A branch match needs complete PR evidence, a develop base and a same-repo head.
        const unverified = pr.base?.ref !== integration ? `Merged pull request does not target ${integration}`
          : !sameRepo(pr) ? 'Merged pull request head repository is unverified or a fork'
          : !byNumber && !verifiedMatch ? 'Pull list is incomplete, so the merged branch match is unverified' : null;
        if (unverified) {
          wait(item, actionKey(item, 'merge-unverified', pr.number), unverified);
          continue;
        }
        if (links.pr !== pr.number) {
          add(action({ key: actionKey(item, 'link', pr.number), kind: 'auto', item,
            why: 'Link merged pull request before closing', since, command: { type: 'link', pr: pr.number },
            guard: { level: 1, verifyLink: true }, evidence: [pr.html_url].filter(Boolean) }));
        } else {
          const derived = deriveItem({ ...inputs, rounds: list(inputs.rounds ?? validRounds).filter(isObj), state: clean, pr, head: pr.head?.sha, github });
          add(action({ key: actionKey(item, 'close-on-merge', pr.number), kind: 'auto', item,
            why: 'Pull request merged', since, command: { type: 'close-on-merge', pr: pr.number, mergeSha: pr.merge_commit_sha, unmetGates: derived.unmet },
            guard: { level: 1, verifyMerge: true }, evidence: [pr.html_url].filter(Boolean) }));
        }
        continue;
      }
      if (!pulls || github?.unknown || !verifiedMatch || !pr || pr.state !== 'open' || !sha(pr.head?.sha)) {
        wait(item, actionKey(item, 'no-branch'), 'No verified open pull request branch');
        continue;
      }
      const requiredChecks = inputs.requiredChecks ?? github.heads?.[pr.head.sha]?.requiredChecks?.map((check) => check.name);
      const derived = deriveItem({ ...inputs, requiredChecks, rounds: list(inputs.rounds ?? validRounds).filter(isObj), state: clean, pr, head: pr.head.sha, github });
      const required = stages.requiredGates[entry.stage] ?? [];
      const coverage = derived.gates['no-coverage-loss'];
      const localCoverage = Boolean(inputs.prepush);
      // The legacy pure-planner interface predates regression facts. Conduct
      // always enables wiring and treats even an incomplete local result as evidence.
      const checkCoverage = localCoverage && (wiring || inputs.prepush?.result?.regression);
      if (checkCoverage && coverage.state !== 'pass') {
        const why = `no-coverage-loss is ${coverage.state}`;
        wait(item, actionKey(item, 'no-coverage-loss', coverage.state), why, recheck, coverage.evidence);
        health.push({ kind: 'no-coverage-loss', reason: why, since, evidence: coverage.evidence });
      }
      const cloudCoverage = derived.gates['ci-green'].state === 'pass';
      if (!localCoverage && !cloudCoverage && derived.eligible) {
        wait(item, actionKey(item, 'no-coverage-loss', 'cloud-unknown'),
          `Coverage is not locally evidenced and cloud CI is ${derived.gates['ci-green'].state}`);
      }
      if (derived.eligible && (checkCoverage ? coverage.state === 'pass' : localCoverage || cloudCoverage)) {
        const carried = required.map((name) => derived.gates[name]?.carriedFrom).filter(Boolean);
        add({ ...action({ key: actionKey(item, 'advance', entry.stage), kind: 'auto', item,
          why: `All ${entry.stage} gates passed${carried.length ? ` (carried-from ${[...new Set(carried)].join(', ')})` : ''}`,
          since: entry.stages?.[entry.stage]?.updatedAt ?? since,
          command: { type: 'advance', from: entry.stage, head: pr.head.sha },
          guard: { level: 1, head: pr.head.sha, noBlockers: true },
          evidence: required.flatMap((name) => derived.gates[name]?.evidence ?? []) }),
          ...(!localCoverage ? { note: 'Coverage was not locally evidenced; cloud CI passed',
            cloudEvidence: derived.gates['ci-green'].evidence } : {}) });
        continue;
      }
      if (clean.blockers.some((blocker) => !blocker.resolvedAt)) {
        wait(item, actionKey(item, 'blocked', entry.stage), 'Work item has an open blocker');
      }
      for (const name of required) {
        const gate = derived.gates[name];
        if (!gate || gate.state === 'unknown') {
          wait(item, actionKey(item, name, 'unknown'), `${name} is unknown`, recheck, gate?.evidence ?? []);
          continue;
        }
        if (gate?.state !== 'fail') continue;
        const failureClass = name === 'prepush' ? failureClassOf(inputs.prepush?.result?.failing?.class) : 'other';
        const key = actionKey(item, name, failureClass);
        if (activeRequests.some((request) => request.actionKey === key ||
            request.context?.diagnoseActionKey === key)) continue;
        const template = { kind: 'judge', promptRef: 'diagnose', context: { item, gate: name, class: failureClass, rev: pr.head.sha,
          ...(wiring && inputs.prepush?.result && inputs.prepush?.logs
            ? { gateResult: inputs.prepush.result, logs: inputs.prepush.logs } : {}) } };
        const candidate = { actionKey: key, kind: template.kind, context: template.context };
        // Starts projected earlier in this pass count as running, so the parallel cap and the
        // one-job-per-item rule hold across the whole plan.
        const decision = evaluateGuard({ request: candidate, usage, running: running && [...running, ...projected],
          starts: starts && [...starts, ...projected], now, usageResetAt: facts.usageResetAt });
        if (decision.decision !== 'start') {
          wait(item, key, decision.reason, iso(decision.recheckAt) ?? recheck, gate.evidence);
        } else {
          add(action({ key, kind: 'claude', item, why: `${name} failed (${failureClass})`, since,
            requestTemplate: template, guard: { level: 2, gate: name, class: failureClass }, evidence: gate.evidence }));
          projected.push({ ...candidate, startedAt: now });
        }
      }
    } catch {
      wait(item, actionKey(item, 'malformed-input'), 'Work item inputs are malformed');
    }
  }
  // These are proposals, not runnable requests: their dedicated prompt
  // templates and an owner-visible event binding are not available yet.
  for (const proposal of hubBatchActions(facts, ledger)) {
    if (!reqs.some((request) => request.actionKey === proposal.key)) add(proposal);
  }
  if (facts.failureHistory) {
    const proposals = proposeChecks({ ...facts.failureHistory, now, requests: Array.isArray(requests) ? requests : null,
      starts, running: running && [...running, ...projected], usage, usageResetAt: facts.usageResetAt });
    for (const finding of proposals.findings) health.push({ ...finding, since, evidence: [] });
    for (const proposal of proposals.actions) {
      const cls = proposal.requestTemplate?.context?.class ?? proposal.guard?.class;
      if (activeRequests.some((request) => request.promptRef === 'propose-preventive-check' &&
          request.context?.class === cls)) continue;
      add(proposal);
    }
  }
  if (wiring && facts.starter) {
    for (const finding of rows(facts.starter.findings)) {
      health.push({ ...finding, since });
    }
    const level = facts.starter.level;
    if (!Number.isInteger(level) || level < 0 || level > 3 || !Array.isArray(facts.starter.items)) {
      health.push({ kind: 'starter-unknown', reason: 'Starter authority or queue is unknown', since, evidence: [] });
    } else {
      let created = false;
      for (const entry of rows(facts.starter.items)) {
        const key = actionKey('backlog', entry.id, 'implement');
        if (level < 2) {
          add(action({ key, kind: 'you', item: entry.item, why: `Ready to start: ${entry.id} ${entry.title}`,
            since, requestTemplate: { kind: 'ready-to-start', item: entry.item },
            guard: { owner: true }, evidence: [entry.cause.evidence] }));
          continue;
        }
        if (created) break;
        const template = { kind: 'implement', item: entry.item, packet: entry.packet,
          writeScope: entry.writeScope, proof: entry.proof, cause: entry.cause, rev: entry.rev,
          title: entry.title, definitionOfDone: entry.definitionOfDone };
        const candidate = { actionKey: key, kind: 'implement',
          context: { ...template, gate: 'implement' } };
        const reserved = activeRequests.filter((request) => request.kind === 'implement' && request.status !== 'Needs you');
        const occupied = running && [...running, ...reserved.filter((request) => request.status !== 'Working'), ...projected];
        const decision = evaluateGuard({ request: candidate, usage, running: occupied, starts,
          now, usageResetAt: facts.usageResetAt });
        if (decision.decision !== 'start') {
          wait(entry.item, key, decision.reason, iso(decision.recheckAt) ?? recheck, [entry.cause.evidence]);
          continue;
        }
        add(action({ key, kind: 'claude', item: entry.item, why: `Start ${entry.id}: ${entry.title}`, since,
          requestTemplate: template, guard: { level: 2 }, evidence: [entry.cause.evidence] }));
        created = true;
      }
    }
  }
  if (wiring && facts.sessions) {
    for (const entry of escalationActions(facts.sessions, facts.generatedAt).actions) add(entry);
  }
  let summary;
  if (wiring) {
    try {
      summary = dailySummary([...output.values()], {
        ...facts, rounds: rows(facts.rounds), health: [...rows(facts.health), ...health],
      });
    } catch {
      summary = dailySummary([], { generatedAt: facts.generatedAt,
        health: [{ kind: 'summary-unknown', reason: 'malformed summary inputs', since, evidence: [] }] });
    }
  }
  if (summary) add({ ...summary, kind: 'note' });
  return [...output.values()].sort((a, b) => a.key < b.key ? -1 : a.key > b.key ? 1 : 0);
}
