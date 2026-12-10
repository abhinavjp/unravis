// The UI, server, collector, fixture, prototype and gate can all affect the
// result. Do not narrow incremental captures based on an unproven dependency.
export function classify() {
  return { screens: 'all' };
}
