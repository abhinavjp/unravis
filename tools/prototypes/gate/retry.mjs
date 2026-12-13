// A MISSING state can be a click or waitFor timeout under CPU load, not a fact about the app. Recapture such a state
// (whole capture, one at a time) before it is reported. Only MISSING is retried; the record of the retry stays on the state.
export async function retryMissing({ jobs, results, recapture, attempts = 2 }) {
  const out = [...results];
  for (let index = 0; index < out.length; index++) {
    if (out[index]?.status !== 'MISSING') continue;
    let retries = 0;
    let latest = out[index];
    while (retries < attempts && latest.status === 'MISSING') {
      retries++;
      [latest] = await recapture([jobs[index]]);
    }
    if (retries > 0) out[index] = { ...latest, retries };
  }
  return out;
}
