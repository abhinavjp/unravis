// HOTFIX-TRUST (BL-1208): "is this typed SQL server this PC?" has one answer, and the server gives it. The page only knows the names this PC lists
// (its host name and full name); the server also knows this PC's own addresses and the names that point only here. So the form asks the server about
// what is typed and keeps the answers for the visit. Every part of the form (the trust box, the pick, the checks, the failure words) reads the one
// list of names that comes out of this file, so there is no second rule to drift.
import { sqlHostOf, isThisPcServer } from './blackboxWhole';

export type ThisPcAnswer = 'yes' | 'no' | 'failed';
export type ThisPcAnswers = Readonly<Record<string, ThisPcAnswer>>;
/** What the form knows about the typed server: nothing typed, this PC, not yet answered, or another computer. Informational: the form never shows "nothing" for any of these (it reads the page rule, see trustBoxShown). */
export type ThisPcState = 'empty' | 'this-pc' | 'asking' | 'other';

/** The server will not look at a name longer than this (the form's own limit). */
export const ASK_LIMIT = 400;
/** How long typing must pause before the server is asked. */
export const ASK_DELAY_MS = 350;
/** The longest a check waits for the answer (a name the server cannot find can take seconds to look up). After that the page rule stands, and a late answer still updates the form. */
export const ASK_PATIENCE_MS = 1500;

export const answerKey = (server: string): string => server.trim().toLowerCase();

/** The host of a typed server, as the page rule reads it. */
const hostOfTyped = (server: string): string => sqlHostOf(server.trim().replace(/^lpc:/i, ''));

/** The names this PC answers to: the ones the server lists, plus the host of every typed server the server said is this PC. */
export function namesWith(ownNames: readonly string[], answers: ThisPcAnswers): readonly string[] {
  const extra: string[] = [];
  for (const [key, answer] of Object.entries(answers)) if (answer === 'yes') extra.push(hostOfTyped(key));
  return extra.length ? [...ownNames, ...extra] : ownNames;
}

/** Whether the server has to be asked about this typed server: something is typed, it fits, and the page's own rule does not already know it. */
export const worthAsking = (server: string, ownNames: readonly string[]): boolean => {
  const s = server.trim();
  return s !== '' && s.length <= ASK_LIMIT && !isThisPcServer(s, ownNames);
};

export function thisPcStateOf(server: string, ownNames: readonly string[], answers: ThisPcAnswers): ThisPcState {
  if (server.trim() === '') return 'empty';
  if (isThisPcServer(server, namesWith(ownNames, answers))) return 'this-pc';
  return worthAsking(server, ownNames) && answers[answerKey(server)] === undefined ? 'asking' : 'other';
}

/**
 * Asks the server, one typed name at a time. Typing waits for a pause; a newer name replaces the waiting one; an answer is kept per typed name for the
 * visit; a failed ask is "failed" (the page rule stands: it never turns into "this PC").
 */
export class ThisPcAsker {
  private readonly cache = new Map<string, ThisPcAnswer>();
  private readonly flying = new Map<string, Promise<ThisPcAnswer>>();
  private readonly gaveUp = new Set<string>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  constructor(
    private readonly ask: (server: string) => Promise<boolean>,
    private readonly onAnswer: (key: string, answer: ThisPcAnswer) => void,
    private readonly delay: number = ASK_DELAY_MS,
    private readonly patience: number = ASK_PATIENCE_MS
  ) {}

  /** The typed name changed: ask after a pause (at once when it was not typed: a form that opens on a server asks as it opens). A name already answered, empty or known is not asked. */
  type(server: string, ownNames: readonly string[], typed = true): void {
    this.cancel();
    if (!worthAsking(server, ownNames) || this.settled(server)) return;
    if (!typed) { void this.now(server); return; }
    this.timer = setTimeout(() => { this.timer = undefined; void this.now(server); }, this.delay);
  }

  /** True while a check on this typed name would have to wait for the server's answer. */
  needs(server: string, ownNames: readonly string[]): boolean {
    return worthAsking(server, namesWith(ownNames, Object.fromEntries(this.cache))) && !this.settled(server) && !this.gaveUp.has(answerKey(server));
  }

  /** Ask now (a check is about to run, or a saved pick is being used) and wait for the answer. */
  now(server: string): Promise<ThisPcAnswer> {
    const key = answerKey(server);
    const known = this.cache.get(key);
    if (known && known !== 'failed') return Promise.resolve(known);
    const going = this.flying.get(key);
    if (going) return going;
    const p = this.ask(server.trim()).then((yes): ThisPcAnswer => (yes ? 'yes' : 'no'), (): ThisPcAnswer => 'failed').then((answer) => {
      this.flying.delete(key);
      this.gaveUp.delete(key);
      this.cache.set(key, answer);
      this.onAnswer(key, answer);
      return answer;
    });
    this.flying.set(key, p);
    // No answer in time: the form settles on the page rule ("failed" is never "this PC"). The question stays open, and its answer, when it comes, is used.
    setTimeout(() => {
      if (!this.flying.has(key)) return;
      this.gaveUp.add(key);
      this.onAnswer(key, 'failed');
    }, this.patience);
    return p;
  }

  /** Waits for the typed name to be answered, when the page rule does not know it already. Used before a check and before a pick is used. */
  async settle(server: string, ownNames: readonly string[]): Promise<void> {
    this.cancel();
    if (!this.needs(server, ownNames)) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const answer = this.now(server); // its own give-up timer is set first, so by the time this wait ends the form has settled on the page rule
    const late = new Promise<void>((resolve) => { timer = setTimeout(resolve, this.patience); });
    await Promise.race([answer, late]);
    clearTimeout(timer);
  }

  /** A real answer is kept for the visit; a failed ask is tried again the next time one is needed. */
  private settled(server: string): boolean {
    const known = this.cache.get(answerKey(server));
    return known !== undefined && known !== 'failed';
  }

  cancel(): void {
    if (this.timer !== undefined) clearTimeout(this.timer);
    this.timer = undefined;
  }
}
