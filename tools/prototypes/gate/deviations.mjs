// A deviation is a difference from the approved prototype that is written down, scoped and (once nachi says so) approved.
// It never hides a difference: the diff stays in the report, its severity changes from FAIL to DEVIATION, and the
// report lists every deviation with the number of states it touches. Anything not covered here is still a FAIL.
const text = (entry) => JSON.stringify(entry);

/** The entries that differ between the two sides: position by position when the lists are as long as each other, else as a multiset. */
export function differing(proto, built) {
  const p = (proto ?? []).map(text), b = (built ?? []).map(text);
  if (p.length === b.length) {
    const pairs = p.flatMap((value, index) => value === b[index] ? [] : [[value, b[index]]]);
    return [...pairs.map(([left]) => left), ...pairs.map(([, right]) => right)];
  }
  const rest = [...b];
  const onlyProto = p.filter((value) => { const at = rest.indexOf(value); if (at < 0) return true; rest.splice(at, 1); return false; });
  return [...onlyProto, ...rest];
}

/** Every differing entry has to match a deviation that applies to this kind of difference and this state; a difference is covered only when all of them do. */
function coveredBy(gate, state, diff) {
  if (diff.severity !== 'FAIL') return undefined;
  const kind = diff.kind.replace(/ \(\d+\)$/, '');
  const candidates = (gate.deviations ?? []).filter((deviation) => !deviation.limit && deviation.kinds?.includes(kind) && (!deviation.scope || deviation.scope(state)));
  const entries = Array.isArray(diff.proto) || Array.isArray(diff.built) ? differing(diff.proto, diff.built) : [JSON.stringify([diff.proto ?? null, diff.built ?? null])];
  if (!entries.length) return undefined;
  const used = [];
  for (const entry of entries) {
    const match = candidates.find((deviation) => deviation.pattern.test(entry));
    if (!match) return undefined;
    if (!used.includes(match.id)) used.push(match.id);
  }
  return used;
}

/** Marks the FAIL diffs the listed deviations cover. Returns the ids used. */
export function coverDeviations(gate, state, diffs) {
  const used = new Set();
  for (const diff of diffs) {
    const ids = coveredBy(gate, state, diff);
    if (!ids) continue;
    diff.severity = 'DEVIATION';
    diff.deviation = ids[0];
    if (ids.length > 1) diff.deviations = ids;
    for (const id of ids) used.add(id);
  }
  return [...used];
}

/**
 * The built app may have to be asked for a control by the words it really has: a deviation can list `alias` entries
 * ({ when(fixture), from: RegExp, to(match) }) for a control whose name differs from the prototype's on purpose.
 * Returns the step to look for and the deviation ids it touched.
 */
export function aliasStep(gate, fixture, step, steps) {
  const ids = [];
  let name = step.name;
  for (const deviation of gate.deviations ?? []) {
    for (const alias of deviation.alias ?? []) {
      if (alias.when && !alias.when(fixture, steps)) continue;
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
