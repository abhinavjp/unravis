import type { AreaCard } from './blackboxAreas';
import type { HelpScripts, ThisPc } from './blackbox';
import { redisFarAddress } from './blackboxRedis';
import { adminButton, button, wholeButton, type Mode, type RecorderMode } from './blackboxDetail';
import { DETAIL as T } from './copy/blackboxDetailCopy';
import { FORM } from './copy/blackboxConnectionCopy';
import { GUIDE as G } from './copy/blackboxGuideCopy';
import { BBA_TEXT } from './copy/blackboxAreasCopy';
import { sqlGrantForLogin, sqlScriptFor } from './blackboxSql';

export type GuideId = 'sql' | 'redis' | 'mongo' | 'service';
export type GuideKind = 'perm' | 'nologin' | 'auth' | 'rights' | 'stopped';
export interface GuideState { step: 1 | 2; version: string; copied?: boolean; noteOffer?: boolean; still?: string; lead?: string; reason?: string; accepted?: boolean }

export function guideId(card: AreaCard, mode: Mode, rec: RecorderMode, pc: ThisPc): GuideId | undefined {
  if (card.id === 'recorder' && rec === 'service') return 'service';
  if (card.id === 'sql' && mode === 'grant') return 'sql';
  // BL-1205: a Redis on another server is signed in on the whole form, where the Encryption choice is made (the guided sign-in has none, so it could not save).
  // A refused-for-rights card (access denied) stays guided: that guide only checks again, it never saves a password.
  if (card.id === 'redis' && mode === 'signin' && pc.redisAclPossible !== false && !(redisFarAddress(pc) && card.access !== 'denied')) return 'redis';
  if (card.id === 'mongo' && mode === 'signin') return 'mongo';
}

export function guideKind(id: GuideId, card: AreaCard): GuideKind {
  return id === 'service' ? 'stopped' : id === 'sql' ? card.word === T.noLogin ? 'nologin' : 'perm' : card.access === 'denied' ? 'rights' : 'auth';
}

/** The answer code each guide starts from: what the card said before the first "check again". */
export const startCode = (k: GuideKind): string => ({ perm: 'permission_missing', nologin: 'windows_auth', rights: 'permission_missing', auth: 'login_refused', stopped: 'not_set_up' })[k];

/** The lead before the server's sentence once "check again" still fails: the same reason as before, or a new one. */
export function stillLead(before: string | undefined, now: string | undefined): string {
  if (!now) return '';
  return before === now ? G.stillNotFixed : G.newProblem;
}

/**
 * `sqlLogin` is the SQL login the recorder signs in with, when it is known (sqlSignInView's untrimmed `grantLogin`; never the Windows account). For a login that
 * may not read (FID-24) the script then grants to that login, and the "give these same rights to that login" line goes, because it is true already.
 */
export function guideWords(id: GuideId, k: GuideKind, g: GuideState, pc: ThisPc, scripts?: HelpScripts, user = '', who: string = FORM.recorderLogin, sqlLogin?: string) {
  if (id === 'sql') {
    const version = g.version === '2019' ? '2019' : '2022';
    // The version is set on the template before the login goes in, so a login that holds the permission's name is never rewritten.
    const named = k === 'perm' && scripts?.sqlLogin ? sqlGrantForLogin(sqlScriptFor(scripts.sqlLogin, version), sqlLogin) : undefined;
    const code = named ?? sqlScriptFor(pc.sqlGrantScript || scripts?.sql || '', version);
    if (g.step === 2) return { done: g.copied ? G.copied : '', undone: g.copied === false ? G.notCopied : '', title: G.admin, instruction: G.adminRuns, help: G.ssms, helpText: G.ssmsHelp, script: code, small: code && !named ? G.sqlOtherLogin : undefined, fold: true, open: g.copied === false };
    return { count: G.stepOne, title: k === 'nologin' ? G.sqlCreate : T.grant, why: k === 'nologin' ? G.sqlNoLogin(who) : G.sqlNoRead(who), instruction: G.sqlCopy, script: code, small: code && !named ? G.sqlOtherLogin : undefined, fold: k === 'nologin', copyHint: G.sqlCopyHint, wrong: k === 'nologin' ? T.wholeHint.sql : undefined };
  }
  if (id === 'service') return { title: G.serviceTitle, why: G.serviceWhy, instruction: G.serviceHow, help: G.serviceHelp, helpText: G.serviceHelpText, script: G.serviceScript, copyHint: G.servicePaste };
  if (id === 'redis') return k === 'rights'
    ? { count: G.stepTwo, done: g.accepted ? G.passwordAccepted : '', title: G.readRights, why: G.redisRights, instruction: G.redisAdmin, help: G.redisCli, helpText: G.redisCliHelp, script: pc.redisAclScript || scripts?.redis, small: G.redisSmall, copyHint: G.redisPaste }
    : { count: G.step, title: G.redisPassword, why: BBA_TEXT.redisRefused, instruction: G.redisInstruction, password: true, wrong: T.wholeHint.redis };
  return k === 'rights'
    ? { count: G.stepTwo, done: g.accepted ? G.loginAccepted(user) : '', title: G.readRights, why: G.mongoRights, instruction: G.mongoAdmin, help: G.mongosh, helpText: G.mongoshHelp, script: pc.mongoAclScript || scripts?.mongo, fold: true, copyHint: G.mongoPaste }
    : { count: G.step, title: G.mongoLogin, why: BBA_TEXT.mongoRefused, instruction: G.mongoInstruction, user: true, password: true, wrong: T.wholeHint.mongo };
}

export function guideButtons(id: GuideId, kind: GuideKind, g: GuideState, script?: string) {
  const actions = [];
  if (id === 'sql' && g.step === 1) {
    if (script) actions.push(button('copy-grant', G.copy, g.copied === undefined ? 'primary' : undefined));
    if (g.copied !== undefined || !script) actions.push(button('g-next', G.next, 'primary'));
  } else {
    if (id === 'sql' || g.noteOffer) actions.push({ ...adminButton, key: 'g-note', style: undefined });
    if (id !== 'sql' && script) actions.push(button('g-copy', id === 'mongo' ? G.copy : G.copyCommand));
    actions.push(button('g-check', kind === 'auth' ? FORM.save : G.check, 'primary'));
  }
  if (id !== 'service') actions.push(wholeButton(id));
  return actions;
}
