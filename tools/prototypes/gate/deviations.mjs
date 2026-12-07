// A deviation is a difference from the approved prototype that is written down, scoped and (once nachi says so) approved.
// It never hides a difference: the diff stays in the report, its severity changes from FAIL to DEVIATION, and the
// report lists every deviation with the number of states it touches. Anything not covered here is still a FAIL.
const text = (entry) => JSON.stringify(entry);

/**
 * The entries that differ between the two sides, found by the longest run of entries the two lists share, so a line added or
 * removed near the top does not make every later line look different. An entry that is only moved (it is in both lists, in another
 * place) is never explained by a deviation: it is reported as "#moved#", which no pattern matches.
 */
export function differing(proto, built) {
  const p = (proto ?? []).map(text), b = (built ?? []).map(text);
  const n = p.length, m = b.length;
  const table = Array.from({ length: n + 1 }, () => new Uint16Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--)
    table[i][j] = p[i] === b[j] ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1]);
  const onlyProto = [], onlyBuilt = [];
  let i = 0, j = 0;
  while (i < n && j < m) {
    if (p[i] === b[j]) { i++; j++; } else if (table[i + 1][j] >= table[i][j + 1]) onlyProto.push(p[i++]); else onlyBuilt.push(b[j++]);
  }
  while (i < n) onlyProto.push(p[i++]);
  while (j < m) onlyBuilt.push(b[j++]);
  const moved = onlyProto.filter((value) => onlyBuilt.includes(value));
  const note = (list) => list.map((value) => moved.includes(value) ? '#moved#' : value);
  return [...note(onlyProto), ...note(onlyBuilt)];
}

// A deviation may also list `everything(state)`: the whole of one named area the prototype does not draw (an existing panel kept on purpose), so every difference inside that area is covered. Keep it as narrow as the approval.
/** Every differing entry has to match a deviation that applies to this kind of difference and this state; a difference is covered only when all of them do. */
function coveredBy(gate, state, diff, usedSoFar = new Set()) {
  if (diff.severity !== 'FAIL') return undefined;
  const kind = diff.kind.replace(/ \(\d+\)$/, '');
  const candidates = (gate.deviations ?? []).filter((deviation) => !deviation.limit && deviation.kinds?.includes(kind) && (!deviation.scope || deviation.scope(state)) && (!deviation.after || deviation.after.some((id) => usedSoFar.has(id))));
  const entries = Array.isArray(diff.proto) || Array.isArray(diff.built) ? differing(diff.proto, diff.built) : [JSON.stringify([diff.proto ?? null, diff.built ?? null])];
  if (!entries.length) return undefined;
  const used = [];
  for (const entry of entries) {
    const match = candidates.find((deviation) => deviation.pattern.test(entry) || deviation.everything?.(state));
    if (!match) return undefined;
    if (!used.includes(match.id)) used.push(match.id);
  }
  return used;
}

/** Marks the FAIL diffs the listed deviations cover. Returns the ids used. */
export function coverDeviations(gate, state, diffs) {
  const used = new Set();
  // A deviation with `after` only explains the knock-on of another one (a longer line wraps, so the boxes round it are taller): it applies
  // only in a state where one of those deviations already covers a difference.
  const pass = () => {
    for (const diff of diffs) {
      const ids = coveredBy(gate, state, diff, used);
      if (!ids) continue;
      diff.severity = 'DEVIATION';
      diff.deviation = ids[0];
      if (ids.length > 1) diff.deviations = ids;
      for (const id of ids) used.add(id);
    }
  };
  pass();
  pass();
  return [...used];
}

/**
 * The built app may have to be asked for a control by the words it really has: a deviation can list `alias` entries
 * ({ when(fixture, steps, index), from: RegExp, to(match) }) for a control whose name differs from the prototype's on purpose.
 * Returns the step to look for and the deviation ids it touched.
 */
export function aliasStep(gate, fixture, step, steps, index = 0) {
  const ids = [];
  let name = step.name;
  for (const deviation of gate.deviations ?? []) {
    for (const alias of deviation.alias ?? []) {
      if (alias.when && !alias.when(fixture, steps, index)) continue;
      const match = alias.from.exec(name);
      if (!match) continue;
      name = alias.to(match);
      if (!ids.includes(deviation.id)) ids.push(deviation.id);
    }
  }
  return ids.length ? { step: { ...step, name }, ids } : undefined;
}

export function summarizeDeviations(gate, states) {
  return (gate.deviations ?? []).map(({ id, note, approved }) => ({
    id, note, approved: approved === true,
    states: states.filter((state) => state.deviations?.includes(id)).length
  }));
}
