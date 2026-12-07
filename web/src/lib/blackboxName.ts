import { NAME_MAX, nameProblem } from './blackbox';
import { NAME_COPY } from './copy/blackboxNameCopy';

/**
 * The one name check the Place wizard, the Add form and the case card share (BBFLOW-1, 2 and 3).
 * It adds no rule of its own: the rule is nameProblem in blackbox.ts. It turns that code into the one set of
 * words, and offers the same name written with dashes when the name would be turned down.
 */
export type NameProblemCode = 'empty' | 'long' | 'chars';

/** The name a case card starts with. It passes the Blackbox name rule, unlike "This PC". */
export const DEFAULT_RECORDER_NAME = NAME_COPY.thisPc;

/** The words for a problem code. A space gets its own sentence because it is the commonest slip. */
export function nameWords(raw: string, problem: NameProblemCode | null): string | null {
  if (problem === null) return null;
  if (problem === 'chars' && /\s/.test(raw)) return NAME_COPY.space;
  return NAME_COPY[problem];
}

/**
 * The same name written so it passes: spaces, dots and underscores (a server's machine id may have them) and any
 * other odd mark become one dash, repeated dashes collapse, the start is trimmed to a letter or number, the end
 * loses a dash, and it is cut to the limit. Null when nothing useful is left or when the raw name already passes.
 */
export function suggestName(raw: string): string | null {
  if (nameProblem(raw) === null) return null;
  let s = raw.trim().replace(/[^A-Za-z0-9]+/g, '-').replace(/^-+/, '');
  if (s.length > NAME_MAX) s = s.slice(0, NAME_MAX);
  s = s.replace(/-+$/, '');
  if (s === '' || s === raw || nameProblem(s) !== null) return null;
  return s;
}

export interface NameCheck {
  problem: NameProblemCode | null;
  words: string | null;
  /** A name that would pass, offered as "Use <name>?"; null when there is none to offer. */
  suggestion: string | null;
}

/**
 * Checks one typed name. With optional set an empty box is fine (Add: the Blackbox names itself); every other
 * problem is reported the same way in every place.
 */
export function checkName(raw: string, optional = false): NameCheck {
  if (optional && raw.trim() === '') return { problem: null, words: null, suggestion: null };
  const problem = nameProblem(raw);
  return { problem, words: nameWords(raw, problem), suggestion: problem === null || problem === 'empty' ? null : suggestName(raw) };
}
