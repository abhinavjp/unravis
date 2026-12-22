/**
 * A MongoDB server version change that waits for the person (BL-AUD-061, approved prototype docs/prototypes/mongo-version-offer):
 * the server's MongoDB changed so that it needs the other driver, Unravis does not switch drivers by itself, and the source was not opened.
 * Accept and open accepts the change and adds the source again; Not now leaves it closed.
 */
export interface MongoChange { key: string; label: string; from: string; to: string; driver: string }

const KEY = /^[a-f0-9]{16,64}$/;
const LINE = /^[0-9]{1,2}\.[0-9]{1,2}$/;

/** The held change from an error answer, or undefined when any field is not the documented shape (then no Accept is offered). */
export function parseMongoChange(raw: unknown): MongoChange | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const r = raw as Record<string, unknown>;
  const text = (v: unknown, max: number) => (typeof v === 'string' && v.length > 0 && v.length <= max ? v : undefined);
  const key = text(r.key, 64), label = text(r.label, 200), from = text(r.from, 8), to = text(r.to, 8), driver = text(r.driver, 80);
  if (!key || !KEY.test(key) || !label || !from || !LINE.test(from) || !to || !LINE.test(to) || !driver) return undefined;
  return { key, label, from, to, driver };
}

/** The offer's words, as the prototype draws them: the bold line, then why the source was not opened. */
export function mongoChangeWords(c: MongoChange, message: string): { head: string; body: string } {
  const head = `MongoDB on ${c.label} changed from ${c.from} to ${c.to}.`;
  const body = message.startsWith(head) ? message.slice(head.length).trim() : message;
  return { head, body };
}

/** The words after Accept and open (prototype state 3). */
export const mongoAcceptedWords = (c: MongoChange) => `Accepted. Unravis now reads this server with ${c.driver}.`;
