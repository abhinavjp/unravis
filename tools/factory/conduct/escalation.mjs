import { action, actionKey } from './actions.mjs';

const text = (value) => typeof value === 'string' && value.trim().length > 0;

// The observer supplies envelopes, not paths to read. A failed probe can hide
// an existing episode, so unknown is a finding rather than an empty action list.
export function escalationActions(sessions, observedAt = null) {
  const actions = new Map();
  const findings = [];
  const finding = (reason, since, source) => findings.push({
    kind: 'watchdog-unknown', reason, since: since ?? observedAt, evidence: source ? [source] : [],
  });
  if (!sessions || sessions.unknown) {
    finding(sessions?.reason ?? 'sessions unknown', sessions?.since);
    return { actions: [], findings };
  }
  const report = sessions.escalation;
  if (!report || report.unknown || report.value?.schema !== 1 ||
      !Array.isArray(report.value?.open) || !Array.isArray(report.value?.unknown)) {
    finding(report?.reason ?? 'escalation.json invalid', report?.since, report?.source);
    return { actions: [], findings };
  }
  if (sessions.episodes?.unknown) {
    finding(sessions.episodes.reason ?? 'watchdog.json unknown', sessions.episodes.since, sessions.episodes.source);
  }
  for (const reason of report.value.unknown) {
    finding(text(reason) ? reason : 'watchdog probe unknown', report.observedAt, report.source);
  }
  for (const episode of report.value.open) {
    if (!text(episode?.id) || !text(episode.class) || !text(episode.since) ||
        !Number.isFinite(Date.parse(episode.since))) {
      finding('invalid watchdog episode', report.observedAt, report.source);
      continue;
    }
    // The first-seen timestamp distinguishes a reopened episode from the old one.
    const key = actionKey('watchdog', episode.id, episode.class, episode.since);
    if (actions.has(key)) continue;
    actions.set(key, action({
      key, kind: 'you', item: null, why: `Watchdog: ${episode.class}`, since: episode.since,
      requestTemplate: {
        kind: 'watchdog-escalation', episodeId: episode.id, class: episode.class,
        suggestedAction: text(episode.suggestedAction) ? episode.suggestedAction : null,
      },
      guard: { owner: true }, evidence: report.source ? [report.source] : [],
    }));
  }
  return { actions: [...actions.values()].sort((a, b) => a.key < b.key ? -1 : a.key > b.key ? 1 : 0), findings };
}
