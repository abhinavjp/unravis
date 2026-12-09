import { noCoverageLoss } from '../lib/gate-impact.mjs';
import { validate } from '../lib/gate-result.mjs';
import stages from '../stages.json' with { type: 'json' };

// Inputs are snapshots and results supplied by readers; this function does no I/O.
// Pass the observer's github VALUE (snapshot.github.value), or its unknown envelope
// when the observer failed, not the successful observer envelope itself.
// carryForward is the result of lib/statuses.mjs carryForward, not a status description.
const gate = (state, evidence, rev, derivedFrom) => ({ state, evidence: evidence ?? [], rev: rev ?? null, derivedFrom });
const evidence = (ref) => typeof ref === 'string' && ref.length ? [ref] : [];
const unknown = (head, source, reason) => ({ ...gate('unknown', [], head, source), ...(reason ? { reason } : {}) });
const validSha = (sha) => typeof sha === 'string' && /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/u.test(sha);

export function deriveItem({ state, head, pr, github, requiredChecks, prepush, packets, fidelity, rounds = [], lint = {}, attestationReader, carryForward } = {}) {
  const gates = {};
  const prHead = pr?.head?.sha;
  const headProblem = head != null && prHead != null && head !== prHead ? 'head differs from PR head'
    : !validSha(head) ? 'invalid head' : null;
  const checks = () => {
    if (headProblem || !Array.isArray(requiredChecks) || !requiredChecks.length || github?.unknown) return unknown(head, 'github');
    const data = github?.heads?.[head];
    if (!data || data.checkRuns?.unknown || data.statuses?.unknown || github.truncated?.heads?.[head]?.checkRuns !== false || github.truncated?.heads?.[head]?.statuses !== false) return unknown(head, 'github');
    const refs = [], results = [];
    for (const name of requiredChecks) {
      const run = data.checkRuns?.find((entry) => entry.name === name);
      const status = data.statuses?.find((entry) => entry.context === name);
      if (run) { results.push(run.status !== 'completed' ? 'unknown' : ['success', 'neutral', 'skipped'].includes(run.conclusion) ? 'pass' : 'fail'); refs.push(...evidence(run.html_url)); }
      else if (status) { results.push(status.state === 'success' ? 'pass' : ['failure', 'error'].includes(status.state) ? 'fail' : 'unknown'); refs.push(...evidence(status.target_url)); }
      else results.push('unknown');
    }
    return gate(results.includes('fail') ? 'fail' : results.every((x) => x === 'pass') && refs.length >= requiredChecks.length ? 'pass' : 'unknown', refs, head, 'github');
  };
  const ci = checks();
  const attested = (name) => {
    if (headProblem) return unknown(head, 'attestation');
    const a = typeof attestationReader === 'function' ? attestationReader({ item: state?.item, gate: name, rev: head }) : null;
    if (!a || a.verified !== true || a.gate !== name || !validSha(a.rev) || !evidence(a.evidence).length) return unknown(head, 'attestation');
    if (a.rev !== head) {
      const carry = a.carryForward ?? carryForward;
      if (!carry || carry.result !== 'ok' || carry.oldSha !== a.rev || carry.newSha !== head || !carry.carried?.includes(`factory/${name}`)) return unknown(head, 'attestation');
    }
    return { ...gate(a.state === 'pass' ? 'pass' : a.state === 'fail' ? 'fail' : 'unknown', evidence(a.evidence), head, a.rev === head ? 'attestation' : 'carryForward'),
      ...(a.rev === head ? {} : { carriedFrom: a.rev }) };
  };
  for (const name of ['goal-recorded', 'goldfish-review', 'owner-approved', 'spec-complete', 'plan-complete', 'merge-sentinel']) gates[name] = attested(name);
  for (const name of ['spec-complete', 'plan-complete']) if (gates[name].state === 'pass' && (lint[name]?.rev !== head || lint[name]?.state !== 'pass' || !evidence(lint[name]?.evidence).length)) gates[name] = unknown(head, 'attestation+lint');
  if (gates['merge-sentinel'].state === 'pass' && ci.state !== 'pass') gates['merge-sentinel'] = gate(ci.state, ci.evidence, head, 'attestation+github');
  gates['ci-green'] = ci;
  gates['packets-verified'] = !headProblem && packets?.rev === head && evidence(packets.evidence).length && ['pass', 'fail'].includes(packets.state) ? gate(packets.state, evidence(packets.evidence), head, 'completeness') : unknown(head, 'completeness');
  gates['fidelity-gate'] = !headProblem && fidelity?.rev === head && evidence(fidelity.evidence).length && Array.isArray(fidelity.differences) ? gate(fidelity.differences.length ? 'fail' : 'pass', evidence(fidelity.evidence), head, 'fidelity') : unknown(head, 'fidelity');
  const currentRounds = (rounds ?? []).filter((r) => r.item === state?.item && r.status !== 'superseded');
  gates['decisions-recorded'] = currentRounds.length && currentRounds.every((r) => r.status === 'answered' && r.answers?.revision === r.revision) ? gate('pass', currentRounds.map((r) => `.forge/${r.item}/decisions/${r.roundId}.answers.json`), null, 'rounds') : unknown(null, 'rounds');
  const result = prepush?.result;
  if (result && !validate(result).length && result.head === head && result.testedHead === head && evidence(prepush.evidence).length) {
    const failed = result.steps.some((s) => s.status === 'failed');
    const complete = result.scope === 'full' && !result.dirty && result.verdict === 'pass' && result.reason !== 'ended-early' && result.required.length > 0 && result.required.every((id) => result.steps.some((s) => s.id === id && s.status === 'ok')) && result.steps.every((s) => ['ok', 'na'].includes(s.status));
    gates.prepush = gate(failed ? 'fail' : complete ? 'pass' : 'unknown', evidence(prepush.evidence), head, 'gate-result');
    gates['no-coverage-loss'] = result.dirty ? unknown(head, 'gate-result') : gate(noCoverageLoss(result.regression ?? {}), evidence(prepush.evidence), head, 'gate-result');
  } else {
    gates.prepush = result ? unknown(head, 'gate-result') : { ...ci, evidence: [...ci.evidence] };
    gates['no-coverage-loss'] = unknown(head, 'gate-result');
  }
  if (headProblem) {
    for (const [name, value] of Object.entries(gates)) {
      if (name !== 'decisions-recorded') gates[name] = unknown(head, value.derivedFrom, headProblem);
    }
  }
  const merged = pr?.merged_at ? true : pr?.state === 'open' || pr?.state === 'closed' ? false : null;
  const stage = merged ? 'done' : state?.stage ?? null;
  const required = merged
    ? [...new Set(stages.order.flatMap((name) => stages.requiredGates[name] ?? []))]
    : stages.requiredGates[stage] ?? [];
  const unmet = required.filter((name) => gates[name]?.state !== 'pass');
  return { item: state?.item, stage, gates, merged, unmet, eligible: stage !== 'done' && required.length > 0 && unmet.length === 0 && !(state?.blockers ?? []).some((b) => !b.resolvedAt) };
}
