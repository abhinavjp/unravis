import { MINUTE } from './signals.mjs';

export const problemClasses = new Set([
  'stalled', 'disconnected', 'limit-reset-due', 'hub-stalled-job', 'hub-unreachable', 'task-overdue',
  'interrupted-release', 'release-needs-person',
  // BL-1212: dependency probes, work packets and durable jobs.
  'dependency-down', 'packet-escalated',
  // Installed watchdog files differ from the runtime (develop): a repair episode (Unravis-WatchdogRefresh), not only a report.
  'hash-drift', 'release-stalled', 'packet-waiting-ai', 'packet-waiting-owner', 'packet-blocked', 'job-interrupted',
  // BL-1342: the one-minute pulse, which watches this watchdog, stopped looking.
  'pulse-quiet', 'cleanup-stopped', 'cleanup-ineffective', 'cleanup-outdated', 'cleanup-changed',
]);
export const iso = (time) => new Date(time).toISOString();

export function classifySession({ session, desktop, dead, activity, jobs = [], now, stallMinutes = 45 }) {
  const { sessionId, name, status } = session;
  const subject = {
    sessionId, name: typeof name === 'string' ? name : null,
    ccrSessionId: desktop?.ccrSessionId ?? null, projectThreadChild: desktop?.projectThreadChild ?? null,
  };
  const row = { id: `session:${sessionId}`, kind: 'session', subject, activityAgeMinutes: null };
  const result = (classification, reason, details = {}) => ({
    ...row, class: classification, reason, evidence: [reason], ...details,
  });
  if (dead) return result('dead-record', dead);
  const { at, marker } = activity;
  const age = Math.max(0, (now - at) / MINUTE);
  row.activityAgeMinutes = at ? Math.floor(age) : null;
  const activityEvidence = at ? `last activity ${iso(at)}` : 'no activity timestamp';
  if (desktop?.pending) return result('pending-decision', 'desktop record requires a person');
  if (marker?.kind === 'usage-limit') {
    const reset = marker.resetsAt * 1000;
    const reason = `usage limit reset at ${iso(reset)}`;
    const details = { resetsAt: marker.resetsAt, evidence: [reason, activityEvidence] };
    if (now < reset) return result('usage-limited', reason, details);
    if (now >= reset + 5 * MINUTE && at < reset + 5 * MINUTE) {
      return result('limit-reset-due', reason, {
        ...details, suggestedAction: `resume session ${sessionId} now; the ${reason}`,
      });
    }
  }
  if (['network-retries-exhausted', 'synthetic-connection-lost'].includes(marker?.kind) && age >= 10) {
    const reason = marker.kind === 'network-retries-exhausted'
      ? `system api_error, retries exhausted (${marker.retryAttempt}/${marker.maxRetries})`
      : 'assistant synthetic connection-loss marker';
    const at = iso(marker.at);
    return result('disconnected', reason, {
      evidence: [reason, `marker timestamp ${at}`, activityEvidence],
      suggestedAction: `session ${sessionId} lost its connection at ${at}; send it a message or resume it`,
    });
  }
  if (status === 'idle') return result('intentional-idle', 'registry status idle');
  if (jobs.length && age > 15) {
    const names = [sessionId, typeof name === 'string' ? name : null, desktop?.ccrSessionId].filter(Boolean);
    const linked = jobs.some((job) => [job.owner, job.remoteId].some((value) => typeof value === 'string' && names.includes(value)));
    if (linked && age < stallMinutes * 2) return result('delegated-job', 'in-flight hub job linked to this session');
    if (!linked && age < stallMinutes * 1.5) return result('delegated-job', 'unlinked in-flight hub job');
  }
  if (age < stallMinutes) return result('healthy-long-run', activityEvidence);
  return result('stalled', activityEvidence, {
    suggestedAction: `session ${sessionId} idle-busy for ${Math.floor(age)} min with no transcript, subagent, tool-result or task output activity; check it`,
  });
}

export function classifyHub(hub) {
  if (hub.status === 'unknown') {
    const reason = 'remote hub jobs check unavailable';
    return [{
      id: 'hub', kind: 'hub', subject: { name: 'remote-hub' }, class: 'hub-unreachable',
      reason, evidence: [reason, ...(hub.reason ? [`check result: ${hub.reason}`] : [])],
      suggestedAction: 'No recovery command has run. Check the remote Runner Hub.',
    }];
  }
  return hub.jobs.filter((job) => job.stalled).map((job) => {
    const reason = `in-flight past timeout and grace at ${iso(job.deadline)}`;
    return {
      id: `job:${job.id}`, kind: 'job', subject: { id: job.id }, class: 'hub-stalled-job',
      reason, evidence: [reason], suggestedAction: `check Runner Hub job ${job.id}; no recovery command was run`,
    };
  });
}

export function classifyTasks(tasks, now, housekeeping) {
  const rows = new Map();
  for (const { name, state, lastRunTime, lastTaskResult } of tasks) {
    const parsed = typeof lastRunTime === 'string' ? Date.parse(lastRunTime) : lastRunTime;
    const last = Number.isFinite(parsed) && Math.abs(parsed) <= 8.64e15 ? parsed : null;
    const overdue = name === housekeeping && state === 'Ready' && (last === null || now - last > 180 * MINUTE);
    const reason = last === null ? 'no recorded run' : `last run ${iso(last)}`;
    rows.set(name, {
      id: `task:${name}`, kind: 'task', subject: { name, state, lastRunTime: last, lastTaskResult: lastTaskResult ?? null },
      class: overdue ? 'task-overdue' : 'task-info', reason, evidence: [`task ${name} is ${state}`, reason],
      suggestedAction: overdue ? `No recovery command has run. Start scheduled task ${name}.` : null,
    });
  }
  return [...rows.values()];
}
