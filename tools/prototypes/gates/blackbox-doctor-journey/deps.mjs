// The doctor screens, the status pop-up they open in, the copy, the gate and the prototype can all change the result. Do not narrow an
// incremental capture on an unproven dependency: every change means a full run.
export function classify() {
  return { screens: 'all' };
}
