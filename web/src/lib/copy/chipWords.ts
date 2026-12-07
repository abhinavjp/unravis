/**
 * Every status chip starts with a capital letter, whichever screen or copy file it comes from (BBFLOW-7).
 * One helper, so SQL, Redis and MongoDB chips cannot drift apart again.
 */
export const chip = (word: string): string => (word === '' ? word : word.charAt(0).toUpperCase() + word.slice(1));

/** The same for a whole table of chip words. */
export function chips<T extends Record<string, string>>(table: T): T {
  const out: Record<string, string> = {};
  for (const [key, word] of Object.entries(table)) out[key] = chip(word);
  return out as T;
}
