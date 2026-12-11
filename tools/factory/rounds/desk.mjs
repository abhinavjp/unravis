import { itemName } from '../lib/cli-util.mjs';

// Project reader entries into actionable decisions and visible diagnostics.
const malformed = (entry) => !entry || typeof entry !== 'object' ||
  (!entry.unknown && (!itemName(entry.item) || typeof entry.roundId !== 'string' || !/^R[1-9]\d*$/u.test(entry.roundId) ||
    !Number.isSafeInteger(entry.revision) || entry.revision < 1 ||
    !['pending', 'answered', 'superseded'].includes(entry.status) ||
    !entry.round || typeof entry.round !== 'object' || Array.isArray(entry.round) ||
    entry.round.item !== entry.item || entry.round.roundId !== entry.roundId || entry.round.revision !== entry.revision ||
    !Array.isArray(entry.round.questions) || entry.round.questions.length === 0 ||
    entry.round.questions.some((question) => !question || typeof question !== 'object' || Array.isArray(question))));
const diagnostic = (entry, reason) => ({
  kind: 'unknown', ...(entry?.item ? { item: entry.item } : {}),
  ...(entry?.roundId ? { round: entry.roundId } : {}), reason,
});

export function deskItems(rounds) {
  return (Array.isArray(rounds) ? rounds : []).flatMap((entry) => {
    if (entry?.unknown || malformed(entry)) return [diagnostic(entry, `round unreadable: ${entry?.reason ?? 'malformed-round'}`)];
    if (entry.status === 'superseded') return [];
    const rows = [];
    if (entry.status === 'pending') rows.push({
      kind: 'decision', item: entry.item, round: entry.roundId,
      questions: entry.round.questions,
      path: `.forge/${entry.item}/decisions/${entry.roundId}.round.json`,
      revision: entry.revision,
      command: `node tools/decisions/decisions.mjs serve ${entry.item} ${entry.roundId}`,
      ...(entry.staleRevision !== undefined ? { staleRevision: entry.staleRevision } : {}),
    });
    if (entry.staleRevision < entry.revision) rows.push(diagnostic(entry, 'answers are for an older revision'));
    if (entry.answersStale) rows.push(diagnostic(entry, `round unreadable: ${entry.answersStale.reason ?? 'stale-answers-unverifiable'}`));
    return rows;
  });
}

// A missing or unreadable round cannot establish that decisions were recorded.
export function decisionsRecorded(rounds, item) {
  if (!Array.isArray(rounds)) return false;
  if (rounds.some((entry) => (entry?.unknown || malformed(entry)) && (!entry?.item || entry.item === item))) return false;
  const relevant = rounds.filter((entry) => entry?.item === item && entry.status !== 'superseded');
  return relevant.length > 0 && relevant.every((entry) => entry.status === 'answered' && !entry.answersStale && entry.staleRevision === undefined);
}
