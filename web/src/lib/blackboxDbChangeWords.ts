import { FORM as T } from './copy/blackboxConnectionCopy';

interface DraftPick { pick?: unknown; fresh?: boolean; savedPassword?: unknown }

/**
 * The password label and hint of the Redis and MongoDB sign-in form. Once a saved connection is picked, or typed over
 * (fresh), the refusal is no longer about the saved password, and a fresh form does not use it at all.
 */
export function passwordWords(kind: 'redis' | 'mongo', refused: boolean, draft: DraftPick): { label: string; hint: string } {
  const refusedHere = refused && !draft.pick && !draft.fresh;
  const label = refusedHere ? T.password : T.passwordOptional;
  if (draft.fresh) return { label, hint: T.notUsed };
  const hint = draft.savedPassword ? T.keptPassword : kind === 'redis' ? refusedHere ? T.redisRefused : T.redisPasswordHint : refusedHere ? T.mongoRefused : '';
  return { label, hint };
}
