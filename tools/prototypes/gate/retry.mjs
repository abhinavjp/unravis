// A MISSING state can be a click or waitFor timeout under CPU load, not a fact about the app. Recapture such states
// in parallel (one batch per round, so captureBatch runs them in its lanes) and once by default: retrying one at a
// time took hours on a full run. Only MISSING is retried; the record of the retry stays on the state.
export async function retryMissing({ jobs, results, recapture, attempts = 1 }) {
  const out = [...results];
  for (let round = 1; round <= attempts; round++) {
    const indexes = [];
    out.forEach((result, index) => { if (result?.status === 'MISSING' && (result.retries ?? 0) < attempts) indexes.push(index); });
    if (indexes.length === 0) break;
    const recaptured = await recapture(indexes.map((index) => jobs[index]));
    indexes.forEach((index, i) => { if (recaptured?.[i]) out[index] = { ...recaptured[i], retries: round }; });
  }
  return out;
}
