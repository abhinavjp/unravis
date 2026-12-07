import type { LintEntry } from './copylint';

/**
 * The one place that words a Blackbox name: the label, the hint and every refusal. The Place wizard, the Add form
 * and the case card all read these, so the same slip gets the same sentence in all three (BBFLOW-1, 2 and 3).
 * The rule itself is nameProblem in blackbox.ts; the dash offer is suggestName in blackboxName.ts.
 */
export const NAME_COPY = {
  label: 'Name',
  hint: 'Up to 63 characters. Letters, numbers and dashes. No spaces. Start with a letter or number.',
  optionalNote: 'Leave it empty to use the name the Blackbox gives itself.',
  empty: 'Type a name.',
  long: 'Use 63 characters or fewer.',
  chars: 'Use letters, numbers and dashes only, starting with a letter or number.',
  space: 'No spaces. Use a dash instead.',
  limit: 'Up to 63 characters. You have reached the limit.',
  /** The button that swaps a refused name for the same name written with dashes. */
  useSuggested: (name: string) => 'Use ' + name + '?',
  /** The name a case gets when the owner adds a recorder for this PC and types nothing. */
  thisPc: 'this-pc'
} as const;

/** One sample of every string, for the copy lint. */
export function blackboxNameCopyEntries(): LintEntry[] {
  const entries: LintEntry[] = [];
  for (const [id, value] of Object.entries(NAME_COPY)) {
    entries.push({ id: 'blackboxName.' + id, text: typeof value === 'function' ? value('server-1') : value });
  }
  return entries;
}
