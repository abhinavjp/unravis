import fs from 'node:fs';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import { action } from './actions.mjs';
import { isPaused } from '../lib/control.mjs';
import { escalationActions } from './escalation.mjs';

const list = (value) => Array.isArray(value) ? value : [];

// A whitelist keeps routine work, usage and unrelated request details out of
// the board file. The clock is the observation timestamp, in UTC.
export function dailySummary(plan = [], facts = {}) {
  const at = typeof facts.generatedAt === 'string' ? Date.parse(facts.generatedAt) : NaN;
  if (!Number.isFinite(at)) return null;
  const date = new Date(at).toISOString().slice(0, 10);
  const decisions = list(plan).filter((entry) => entry.kind === 'you' &&
    ['answer-round', 'answer-request'].includes(entry.requestTemplate?.kind)).map((entry) => ({
    key: entry.key, item: entry.item, why: entry.why, since: entry.since,
    kind: entry.requestTemplate.kind,
    ...(entry.requestTemplate.kind === 'answer-round'
      ? { roundId: entry.requestTemplate.roundId, revision: entry.requestTemplate.revision }
      : { requestId: entry.requestTemplate.requestId }),
  }));
  const health = list(facts.health).map((entry) => ({
    kind: entry.kind, reason: entry.reason, since: entry.since, evidence: list(entry.evidence),
  }));
  const addUnknown = (kind, entry, extra = {}) => {
    if (entry?.unknown) health.push({ kind, reason: entry.reason, since: entry.since, evidence: [], ...extra });
  };
  addUnknown('git-unknown', facts.git);
  addUnknown('usage-unknown', facts.usage);
  if (facts.hub?.unknown) addUnknown('hub-unknown', facts.hub);
  else for (const [hub, entry] of Object.entries(facts.hub ?? {})) addUnknown('hub-unknown', entry, { hub });
  for (const round of list(facts.rounds)) addUnknown('rounds-unknown', round, { item: round.item ?? null });
  const github = facts.github?.value ?? facts.github;
  if (github?.unknown) {
    health.push({ kind: 'github-unknown', reason: github.reason, since: github.since, evidence: [] });
  } else if (github?.findings) {
    const findings = github.findings;
    if (findings.unknown) health.push({ kind: 'github-unknown', reason: findings.reason, since: findings.since, evidence: [] });
    if (github.truncated?.advisoryWorkflows === true) health.push({
      kind: 'github-unknown', reason: 'advisory workflow list incomplete', since: facts.generatedAt, evidence: [],
    });
    for (const entry of list(findings.unknown ? findings.partial : findings)) {
      if (entry.kind === 'advisory-red-workflow') health.push({
        kind: entry.kind, workflow: entry.workflow, since: entry.run?.created_at ?? null,
        evidence: entry.run?.html_url ? [entry.run.html_url] : [],
      });
    }
  }
  if (facts.sessions) {
    const escalation = escalationActions(facts.sessions, facts.generatedAt);
    health.push(...escalation.findings);
    for (const entry of escalation.actions) health.push({
      kind: 'watchdog-escalation', reason: entry.why, since: entry.since, evidence: entry.evidence,
      episodeId: entry.requestTemplate.episodeId, class: entry.requestTemplate.class,
    });
  }
  for (const entry of list(plan)) {
    if (entry.kind !== 'wait') continue;
    let parts;
    try { parts = JSON.parse(entry.key); } catch { continue; }
    if (!Array.isArray(parts) || !(parts[0] === 'observation' || ['unlinked', 'state-unknown'].includes(parts[1]))) continue;
    health.push({ kind: 'planner-health', reason: entry.why, since: entry.since, evidence: list(entry.evidence) });
  }
  if (!decisions.length && !health.length) return null;
  const key = `summary-${date}`;
  return action({
    key, kind: 'auto', item: null, why: 'Daily decisions and factory health summary', since: facts.generatedAt,
    command: { type: 'write-daily-summary', filename: `${key}.json`, content: { date, decisions, health } },
    guard: { local: true }, evidence: [],
  });
}

// Called explicitly by a future executor, never by the pure planner. A hard
// link publishes a complete file without replacing an earlier day's result.
export function writeDailySummary(summary, { directory, act = false, env = process.env } = {}) {
  const command = summary?.command;
  const date = command?.content?.date;
  if (!/^\d{4}-\d{2}-\d{2}$/u.test(date ?? '') || summary.key !== `summary-${date}` ||
      command.type !== 'write-daily-summary' || command.filename !== `${summary.key}.json` ||
      !Array.isArray(command.content.decisions) || !Array.isArray(command.content.health) ||
      !path.isAbsolute(directory ?? '')) throw new Error('invalid daily summary');
  if (!act || isPaused(env)) return { written: false, reason: act ? 'paused' : 'dry-run' };
  fs.mkdirSync(directory, { recursive: true });
  const file = path.join(directory, command.filename);
  const temporary = path.join(directory, `.${command.filename}.${randomUUID()}.tmp`);
  try {
    fs.writeFileSync(temporary, `${JSON.stringify(command.content, null, 2)}\n`, { flag: 'wx', mode: 0o600 });
    try {
      fs.linkSync(temporary, file);
      return { written: true, file };
    } catch (error) {
      if (error.code === 'EEXIST') return { written: false, reason: 'exists', file };
      throw error;
    }
  } finally {
    fs.rmSync(temporary, { force: true });
  }
}
