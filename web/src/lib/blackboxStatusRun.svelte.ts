import { blackboxApi, type BlackboxItem, type HelpScripts, type ThisPc } from './blackbox';
import { openFolder } from './sourceWizardApi';
import { timeZone, TIME_ZONE_OPTIONS, type TimeZoneChoice } from './timeZone.svelte';
import { driveLetter, needsYou, type AreaCard } from './blackboxAreas';
import { BBA_TEXT as A } from './copy/blackboxAreasCopy';
import { DETAIL as T } from './copy/blackboxDetailCopy';
import { FORM } from './copy/blackboxConnectionCopy';
import { folderOfFile } from './blackboxFolderPath';
import { GUIDE } from './copy/blackboxGuideCopy';
import { BB_TEXT } from './copy/blackboxCopy';
import { capList } from './blackboxListFolds.svelte';
import { button, screenFor, type Button, type Checked, type Mode, type Next, type Result, type Screen, type SessionState } from './blackboxDetail';
import { copyStatusText, redisSecurityNote, diskResult, disksCheckResult, folderOf, nextOf, noteFor, snapshotResult } from './blackboxStatusActions';
import { certStateOf, checkSaved, connectionDraft, connectionFailure, connectionTestWords, encryptionWords, radioOf, redisAt, saveConnection, shownAddress, testConnection, validateConnection, warnKey, type PartialConnection } from './blackboxStatusConnection';
import { sqlCheckPassedLine, sqlSignInView, sqlWho } from './blackboxSql';
import { guideKind, guideWords, startCode, stillLead, type GuideId, type GuideKind, type GuideState } from './blackboxStatusGuide';
import { outcomeOfSqlFailure, type RemoteAsk, type WholeKind, type WholeProblem } from './blackboxWhole';
import { canAnswer } from './blackboxWholeAsk';
import type { ConnectionDraft } from './blackboxStatusConnection';
import { cancelAllowed, createWatch, failureOf, secondsLeft, timedOut, type Failure, type Watch } from './blackboxApproval';
import { APPROVAL } from './copy/blackboxApprovalCopy';
import { visiblePoll } from './visibility';

interface StatusHost {
  item: () => BlackboxItem;
  pc: () => ThisPc;
  cards: () => AreaCard[];
  scripts: () => HelpScripts | undefined;
  when: () => string;
  refresh: () => Promise<void>;
  updateItem: (item: BlackboxItem) => void;
  updatePc: (pc: ThisPc) => void;
  focus: (selector: string) => void;
  onNext: (next: Next) => void;
  onZone: () => void;
  /** True when this page is opened on a server (the words say "this server" and "remote desktop"). */
  server?: () => boolean;
  /** Waits until the server has said whether a typed SQL server is this PC (HOTFIX-TRUST, BL-1208). A check never runs on a guess. */
  settleThisPc?: (server: string) => Promise<void> | undefined;
}

/** The zone as the status screen names it: the Windows name when it is one of the five, else the app's own short name. */
const zoneWords = (choice: TimeZoneChoice): string => {
  const zone = TIME_ZONE_OPTIONS.find((o) => o.id === choice)?.zone;
  return T.zones.find(([name]) => name === zone)?.[1].replace(/ \(UTC[^)]*\)$/, '') ?? timeZone.short;
};

export function statusRun(host: StatusHost, session: SessionState) {
  const state = $state({
    message: undefined as Result | undefined, note: '', /** The data-key of the button that copied the note, so Close note can give the focus back to it. */ noteFrom: '', copied: '', busy: '',
    checked: {} as Partial<Record<AreaCard['id'], Checked>>, redisRefusals: 0, notice: '', fixed: '', stop: false,
    problem: undefined as WholeProblem | undefined, anyway: false, zone: timeZone.choice as TimeZoneChoice,
    /** Windows is being asked: when the waiting panel appeared, and the seconds left of the 2 minutes. */
    waiting: undefined as { kind: 'mongo' | 'redis'; since: number; left: number } | undefined,
    /** The last Windows approval problem. A blocked one keeps the primary button off. */
    failure: undefined as Failure | undefined,
    /** Recording started: the form is gone and the dialog says so. */
    done: undefined as { kind: 'mongo' | 'redis'; address: string } | undefined,
    /** The other-server warning, waiting for the person's answer. `mode` says whether Save or Test only asked, `key` what it was about. */
    warning: undefined as { mode: 'save' | 'test'; key: string; plain: boolean; insecure: boolean; ask: RemoteAsk } | undefined,
    /** BBC-03: counts up each time a connection joins a saved list, so the saved-connection picker of that form reads its list again. */
    listVersion: { sql: 0, redis: 0, mongo: 0 } as Record<WholeKind, number>
  });
  // BBC-01: this PC starts SQL on the recorder's own Windows account, another server on the SQL login.
  const initial = () => ({ sql: connectionDraft(host.pc(), 'sql', host.item().thisPc), redis: connectionDraft(host.pc(), 'redis'), mongo: connectionDraft(host.pc()) });
  const drafts = $state(initial());
  const points = $state<{ [key in GuideId]?: GuideState }>({});
  const ids: Partial<Record<WholeKind, string>> = {};
  let epoch = 0;
  let editedEpoch = 0;
  let mutation = false;
  let watch: Watch | undefined;
  let stopTick: (() => void) | undefined;
  const stopTicker = () => { stopTick?.(); stopTick = undefined; state.waiting = undefined; };

  function guide(id: GuideId): GuideState {
    return points[id] ?? { step: 1, version: '2022' };
  }
  function editGuide(id: GuideId, changes: Partial<GuideState>) {
    points[id] = { ...guide(id), ...changes };
  }
  function clear({ password = false } = {}) {
    watch?.abort('leave');
    stopTicker();
    epoch++;
    if (!mutation) state.busy = '';
    Object.assign(state, { message: undefined, note: '', noteFrom: '', copied: '', problem: undefined, anyway: false, stop: false, fixed: '', failure: undefined, done: undefined, warning: undefined });
    if (password) for (const draft of Object.values(drafts)) draft.password = '';
  }
  function edited() {
    if (mutation) return;
    editedEpoch = ++epoch;
    // A blocked approval problem (no administrator, program changed) stays said: typing does not change it.
    Object.assign(state, { message: state.failure?.blocked ? state.message : undefined, problem: undefined, anyway: false, busy: '' });
    // A changed address, Encryption choice, CA file or login database is a different question, so the warning is asked again.
    if (state.warning && state.warning.key !== warnKey(drafts.mongo)) state.warning = undefined;
  }
  /** Close note: the note and the copied line go. Returns the data-key of the button that copied it, so the dialog can give the focus back. */
  function closeNote(): string {
    const from = state.noteFrom;
    Object.assign(state, { note: '', noteFrom: '', copied: '', message: undefined });
    return from;
  }
  /** The answer to the other-server warning: Cancel and Choose Encryption only close it, Go sends the same request again with its token. */
  function closeWarning() { state.warning = undefined; }
  /** Windows is asking: lock the form, say so, and count the 2 minutes down. */
  function beginWaiting(kind: 'mongo' | 'redis', mine: number) {
    if (mine !== epoch || !watch) return;
    const since = Date.now();
    state.waiting = { kind, since, left: secondsLeft(since, since) };
    state.message = { tone: 'idle', lead: APPROVAL.waitingLead, text: host.server?.() ? APPROVAL.waitingServerText : APPROVAL.waitingText, actions: [button('approve-cancel', APPROVAL.cancel)] };
    host.focus('#res');
    stopTick = visiblePoll(() => {
      if (!state.waiting) return false;
      state.waiting.left = secondsLeft(since, Date.now());
      if (state.waiting.left <= 0) watch?.abort('timeout');
    }, 1000);
  }
  /** Cancel in the waiting panel. A click in the first 800 ms is a double click on Start recording and is ignored. */
  function cancelWaiting(): boolean {
    if (!state.waiting || !cancelAllowed(state.waiting.since, Date.now())) return false;
    watch?.abort('cancel');
    return true;
  }
  function result(value: Result, focus = true) {
    state.message = value;
    if (focus) host.focus('#res');
  }
  /** "Copy script" in the SQL form's script fold: the result under the buttons (prototype `g-copy`: "Copied." and the hint, or the by-hand line). */
  function copyResult(ok: boolean) {
    result({ tone: ok ? 'good' : 'bad', lead: ok ? A.copied : A.copyFailed, text: ok ? GUIDE.sqlCopyHint : GUIDE.selectScript }, false);
  }
  function checkResult(ok: boolean, text: string, active: boolean, id: AreaCard['id'], at = host.when()) {
    if (active) result({ tone: ok ? 'good' : 'bad', lead: ok ? T.passed : T.failed, text, at });
    else {
      state.checked[id] = { at, text };
      state.notice = T.finished(host.cards().find((c) => c.id === id)?.title ?? id, text);
    }
  }
  /** The server asked about another server: the box appears under Encryption and the person answers it. */
  function askAnswer(draft: ConnectionDraft, save: boolean, ask: RemoteAsk) {
    const choice = radioOf(draft.tls);
    state.warning = { mode: save ? 'save' : 'test', key: warnKey(draft), plain: choice === 'off', insecure: choice === 'insecure', ask };
    host.focus(canAnswer(ask) && choice !== 'off' ? '[data-key="warn-go"]' : '[data-key="warn-choose"]');
  }
  /** What a failed save or test says after the reason: nothing was saved (unless a login stayed saved), and the old connection keeps recording. */
  function failureText(kind: WholeKind, why: string, mode: Mode, kept: boolean): string {
    if (kind === 'sql' || kept) return why;
    const pc = host.pc();
    const old = kind === 'redis' ? pc.redisRemoteAddress?.trim() || '127.0.0.1:' + (pc.settings?.redis?.port ?? 6379) : 'localhost:' + (pc.settings?.mongo?.port ?? 27017);
    const said = why.trim().endsWith(FORM.nothingSaved) ? why.trim() : why.trim() + ' ' + FORM.nothingSaved;
    return mode === 'setup' ? said : said + ' ' + FORM.keepsRecording(old);
  }
  function setProblem(problem: WholeProblem) {
    state.problem = problem;
    host.focus('#' + problem.field);
  }
  async function submit(kind: WholeKind, mode: Mode, partial: PartialConnection, save: boolean, name: string, refused: boolean, accept = false) {
    if (state.busy) return;
    const draft = $state.snapshot(drafts[kind]);
    if (save && kind === 'mongo' && partial !== 'signin' && !draft.address.trim()) {
      state.failure = undefined;
      result({ tone: 'bad', lead: APPROVAL.emptyAddressLead, text: APPROVAL.emptyAddressText }, false);
      host.focus('#m-uri');
      return;
    }
    const problem = validateConnection(kind, draft, partial, refused, host.pc().ownNames ?? []);
    if (problem) {
      setProblem(problem);
      // As in the prototype, a refusal of what was typed is also said in the result line (SQL Server keeps its per-field messages).
      if (kind !== 'sql') result({ tone: 'bad', lead: save ? FORM.notSaved : T.failed, text: failureText(kind, problem.message, mode, false), at: host.when() }, false);
      return;
    }
    // The same request goes again with the token of the warning the person just answered. Anything else asks again.
    const token = accept && state.warning && state.warning.mode === (save ? 'save' : 'test') && state.warning.key === warnKey(draft) ? state.warning.ask.token : undefined;
    state.warning = undefined;
    const mine = ++epoch;
    const startUntested = state.anyway;
    mutation = save;
    state.message = undefined;
    state.failure = undefined;
    state.busy = save ? 'save' : 'test';
    const approving = save && kind !== 'sql';
    const mine_watch = approving ? createWatch({ onWaiting: () => beginWaiting(kind as 'mongo' | 'redis', mine), onEnd: stopTicker }) : undefined;
    watch = mine_watch;
    try {
      const answer = save
        ? await saveConnection(kind, draft, host.pc(), partial, startUntested, mine_watch, token)
        : { outcome: await testConnection(kind, draft, partial, token, host.pc().ownNames) };
      if ('found' in answer && answer.found) host.updatePc(answer.found);
      let o = answer.outcome;
      // Prototype `classify`: a failed check of the recorder's own Windows login is a refusal, never a "saved without access", so Save and check stays on the form.
      if (kind === 'sql' && draft.auth === 'windows' && o.r === 'noaccess') o = { r: 'rejected', why: FORM.winRefused, code: o.code };
      // HOTFIX-TRUST (BL-1208): the check never waits for the server to say whether the typed server is this PC (an unknown name can take seconds to look up).
      // Only the words of a certificate failure depend on that answer: when it was still to come, they are worded again from it (the wait is capped, and
      // a missing answer leaves the careful page rule, never "this PC").
      if (kind === 'sql' && o.r === 'rejected' && (o.code === 'certificate' || o.code === 'trust-not-this-pc')) {
        const asked = host.settleThisPc?.(draft.server);
        if (asked) { await asked; o = outcomeOfSqlFailure(o.code, o.why, certStateOf(draft, host.pc().ownNames ?? [])); }
      }
      const winRefused = kind === 'sql' && draft.auth === 'windows' && o.r === 'rejected' && o.why === FORM.winRefused;
      if (mine_watch?.ended === 'leave') return;
      if (o.r === 'ask') {
        if (mine === epoch) askAnswer(draft, save, o.ask);
        return;
      }
      if (mine_watch && mine === epoch && kind !== 'sql') {
        const db = kind as 'mongo' | 'redis';
        // Cancel keeps everything typed and says nothing more. The countdown ending is the same as Windows not being answered.
        const failure = mine_watch.ended === 'cancel' ? undefined : mine_watch.ended === 'timeout' ? timedOut(db) : failureOf(mine_watch.reason, db);
        if (mine_watch.ended === 'cancel') { state.message = undefined; host.focus('[data-key="save"]'); return; }
        if (failure) {
          if (db === 'redis' && failure.kind === 'refused' && draft.password) state.redisRefusals++;
          state.failure = failure;
          result({ tone: 'bad', lead: failure.lead, text: failure.text }, false);
          host.focus(failure.focus === 'password' ? (db === 'redis' ? '#r-pw' : '#m-pw') : '[data-key="save"]');
          return;
        }
      }
      if (mine !== epoch) {
        if (!save && mine > editedEpoch) checkResult(o.r === 'ok', o.r === 'ok' ? connectionTestWords(kind, draft, partial) : o.why, false, kind);
        return;
      }
      if (kind === 'redis' && o.r === 'rejected' && draft.password) state.redisRefusals++;
      if (!save || o.r === 'rejected' || o.r === 'unreachable' && !startUntested) {
        if ('kept' in answer && answer.kept) await host.refresh();
        state.anyway = o.r === 'unreachable';
        if (o.r === 'ok') checkResult(true, connectionTestWords(kind, draft, partial), true, kind);
        else {
          // Prototype `sqlFailed`: a failed SQL test or save opens "If the test fails, copy this script" by itself (not for an unreachable server).
          if (kind === 'sql' && o.r !== 'unreachable') capList.sqlscript = true;
          const kept = 'kept' in answer && !!answer.kept;
          // Prototype finish()/WIN_REFUSED: the recorder's own account being refused says "Failed." even from Save and check.
          const lead = save && !kept && !winRefused ? FORM.notSaved : T.failed;
          result({ tone: 'bad', lead, text: failureText(kind, o.why, mode, kept), ...(kind === 'sql' && o.r === 'unreachable' ? { next: FORM.nextUnreachableSql } : {}), at: host.when() }, false);
          host.focus(save ? '[data-key="save"]' : '[data-key="test"]');
        }
        return;
      }
      if (kind === 'redis') state.redisRefusals = 0;
      if ('savedId' in answer && answer.savedId) ids[kind] = answer.savedId;
      // BBC-03: a connection that joined the saved list is now the one in use, and the picker reads its list again.
      const listed = 'listed' in answer ? answer.listed : undefined;
      if (listed === 'kept') {
        state.listVersion[kind]++;
        if ('listedId' in answer && answer.listedId) Object.assign(drafts[kind], { pick: answer.listedId, savedPassword: !!draft.password && (kind !== 'sql' || draft.remember && draft.auth === 'sql'), fresh: false });
      }
      const keepLine = listed === 'kept' ? FORM.keptLine : listed === 'not' ? FORM.notKeptLine : listed === 'failed' ? FORM.keepFailed : '';
      if (kind === 'sql') { session.windows = draft.auth === 'windows'; session.sqlUser = draft.user; }
      drafts[kind].password = '';
      state.checked[kind] = undefined;
      delete points[kind];
      await host.refresh();
      if (mine !== epoch) return;
      const next = nextOf(kind, name, mode, o.r === 'noaccess' ? 'noaccess' : o.r === 'unreachable' ? 'untested' : 'ok');
      // The line of a saved MongoDB connection says where it reads and with which Encryption choice, as the prototype does.
      if (kind !== 'sql' && partial !== 'signin' && next.state === 'ok' && !next.fixed) {
        next.confirmation = kind === 'mongo' ? FORM.savedMongo(shownAddress(draft.address), encryptionWords(draft)) : FORM.savedRedis(redisAt(draft), encryptionWords(draft));
        next.text = next.confirmation.replace(/^(MongoDB|Redis) saved\. /, '');
      }
      const audit = 'audit' in answer && answer.audit ? answer.audit : undefined;
      if (keepLine) {
        next.confirmation = [next.confirmation, keepLine].filter(Boolean).join(' ');
        if (next.text) next.text = next.text + ' ' + keepLine;
      }
      session.db = { ...session.db, [kind]: next.state };
      // Start recording that worked: the form goes, the dialog says so, and Open status leads to the recording.
      // The prototype's banner has no saved-list suffix (the picker shows "Already saved."); only a real failure to add it is said.
      if (mode === 'setup' && kind !== 'sql' && next.state === 'ok') {
        const address = kind === 'redis' ? redisAt(draft) : draft.address.trim();
        state.done = { kind, address };
        result({ tone: 'good', lead: APPROVAL.doneLead(!!host.server?.()), text: [APPROVAL.doneText(address), listed === 'failed' ? keepLine : ''].filter(Boolean).join(' '), audit });
        return;
      }
      host.onNext(audit ? { ...next, audit } : next);
    } catch (error) {
      if (mine === epoch) checkResult(false, connectionFailure(error), true, kind);
    } finally {
      if (mine === epoch || save) state.busy = '';
      if (save) mutation = false;
      if (watch === mine_watch) { watch = undefined; stopTicker(); }
    }
  }

  /** The SQL login the recorder signs in with, when known (never the Windows account), untrimmed: the grant of a "No access" card names it (FID-24). */
  const sqlLoginNow = (): string | undefined => sqlSignInView(host.pc(), host.item().thisPc, session).grantLogin;

  /** Prototype `srvPerm`: a refused read on the card's SQL connection names the login, in the guide's "Still not fixed." and in the card's "Failed." */
  function permWhy(kind: WholeKind, o: { r: string; why: string; code?: string }): string {
    if (kind !== 'sql' || o.r !== 'noaccess' || o.code !== 'permission_missing') return o.why;
    const who = sqlWho(sqlSignInView(host.pc(), host.item().thisPc, session));
    return GUIDE.sqlPerm(who ?? FORM.recorderLogin);
  }
  async function check(kind: WholeKind, mode: Mode, guided?: { id: GuideId; kind: GuideKind }) {
    if (state.busy) return;
    const auth = guided?.kind === 'auth';
    const draft = $state.snapshot(drafts[kind]);
    if (auth && kind === 'mongo' && !draft.user.trim()) {
      setProblem({ field: 'g-usr', message: draft.password ? FORM.typedUser : FORM.typedBoth, ...(draft.password ? {} : { all: { 'g-pw': '' } }) });
      return;
    }
    if (auth && !draft.password.trim()) { setProblem({ field: 'g-pw', message: FORM.typedPassword }); return; }
    const mine = ++epoch;
    state.busy = guided ? 'g-check' : 'check';
    state.message = undefined;
    state.notice = '';
    state.checked[kind] = undefined;
    const writes = auth || mode === 'saved' && kind === 'sql';
    mutation = writes;
    try {
      const a = auth ? await saveConnection(kind, draft, host.pc(), 'signin', false) : await checkSaved(kind, ids[kind]);
      if (a.found) host.updatePc(a.found);
      const o = a.outcome;
      if (o.r === 'ok') {
        if (kind === 'sql' && ids.sql && mode === 'saved') await blackboxApi.sqlSetup({ mode: 'login', savedId: ids.sql, enable: true });
        if (guided || mode === 'saved' || mode === 'grant') session.db = { ...session.db, [kind]: 'ok' };
        drafts[kind].password = '';
        await host.refresh();
        if (mine === epoch && (guided || mode === 'grant')) {
          delete points[kind];
          host.onNext(nextOf(kind, host.cards().find((c) => c.id === kind)?.title ?? kind, mode, 'ok', true));
        } else {
          // A passed check says how it signed in, as the prototype does: with the saved sign-in, or with no password.
          const pc = host.pc();
          const saved = kind === 'redis' ? !!pc.redisHasCredential : kind === 'mongo' ? !!pc.mongoHasCredential : false;
          const words = kind === 'sql' ? (mode === 'saved' ? T.startedSql : sqlCheckPassedLine(sqlSignInView(pc, true, session))) : connectionTestWords(kind, { ...draft, savedPassword: draft.savedPassword || saved }, 'signin');
          checkResult(true, words, mine === epoch, kind);
        }
      } else if (guided && mine === epoch) {
        if (o.r === 'noaccess' && auth && a.found) {
          drafts[kind].password = '';
          editGuide(guided.id, { accepted: true, still: '' });
        } else {
          // The card's reason before the first check is the baseline; later it is the reason of the check before.
          const code = 'code' in o ? o.code : undefined;
          const before = guide(guided.id).reason ?? startCode(guided.kind);
          editGuide(guided.id, { still: permWhy(kind, o), noteOffer: true, lead: stillLead(before, code), reason: code });
          // The check can show the problem is a different one (the login is missing, not short of a right): read the recorder again and start the new step from its beginning.
          if (kind === 'sql') {
            await host.refresh();
            const card = host.cards().find((c) => c.id === 'sql');
            if (card && guideKind('sql', card) !== guided.kind) editGuide('sql', { step: 1, copied: undefined, noteOffer: false });
          }
        }
        host.focus(auth && o.r !== 'noaccess' ? '#g-pw' : '#g-h');
      } else {
        // A failed check can mean the problem has changed (the login is gone, not only short of a right): read the recorder again so the card says so.
        if (kind === 'sql') await host.refresh();
        checkResult(false, permWhy(kind, o), mine === epoch, kind);
      }
    } catch (error) {
      checkResult(false, connectionFailure(error), mine === epoch, kind);
    } finally {
      if (mine === epoch || mutation) state.busy = '';
      mutation = false;
    }
  }

  async function perform(b: Button, screen: Screen | undefined, guideId?: GuideId, guideKind?: GuideKind) {
    if (state.busy) return;
    const item = host.item(), pc = host.pc();
    const current = host.cards().find((c) => c.id === screen?.id);
    const path = b.path ?? folderOf(item, pc);
    const readOnly = ['copy-path', 'r-copy', 'admin', 'g-note', 'redis-far', 'g-copy', 'copy-grant', 'g-next'].includes(b.key);
    if (!item.thisPc && !readOnly) return;
    const mine = ++epoch;
    state.busy = b.key;
    mutation = ['stop-yes', 'start-rec', 'snap', 'sql-update'].includes(b.key);
    let answer: Result | undefined;
    try {
      switch (b.key) {
        case 'stop':
          state.stop = true; state.message = undefined; host.focus('[data-key="stop-no"]'); break;
        case 'stop-no':
          state.stop = false; host.focus('[data-key="stop"]'); break;
        case 'stop-yes':
          await blackboxApi.stop();
          session.paused = true; session.room = false; state.stop = false;
          await host.refresh();
          answer = { tone: 'idle', lead: T.stopped, text: T.stoppedText };
          break;
        case 'start-rec':
          // The recorder would start and stop again at once on a drive this full, so say so before it is asked.
          if (item.state.state === 'disk-low' && item.state.tone === 'bad') {
            throw new Error(T.startDiskLow(driveLetter(item.location) ?? '', pc.settings?.minFreePercent ?? item.facts?.minFreePercent ?? 10));
          }
          await blackboxApi.start();
          session.paused = false; session.room = false;
          await host.refresh();
          answer = { tone: 'good', lead: T.started, text: T.startedText };
          break;
        case 'sql-update': {
          // The same one-approval update the panel offers. It keeps recordings and settings; the next read of this PC then carries the sign-in facts.
          const done = await blackboxApi.updateThisPc();
          host.updatePc(await blackboxApi.thisPc());
          await host.refresh();
          answer = { tone: 'good', lead: T.updatedLead, text: done.updated ? T.sqlSignInUpdated : BB_TEXT.updateCurrent };
          break;
        }
        case 'snap':
          answer = snapshotResult((await blackboxApi.snapshot()).dir); break;
        case 'disk-check': {
          const disk = await diskResult(item, pc, host.when);
          host.updateItem(disk.item);
          if (disk.room) session.room = true;
          answer = disk.result;
          // More than one drive or path watched: read them again and say the card line, not only the recording drive.
          if (current?.disks && !disk.room) {
            await host.refresh();
            const again = disksCheckResult(host.cards().find((c) => c.id === 'disk') ?? current, host.when(), current);
            if (again) answer = again;
          }
          break;
        }
        case 'tz-save': {
          const next = state.zone;
          timeZone.set(next);
          host.onZone();
          answer = { tone: 'good', lead: T.saved, text: T.zoneSaved(zoneWords(next)) };
          break;
        }
        case 'open-folder': case 'r-open': {
          const r = await openFolder({ path });
          answer = r.opened ? { tone: 'good', lead: T.folderOpened, text: b.key === 'r-open' ? folderOfFile(path) : path } : { tone: 'bad', lead: T.failed, text: r.line };
          if (b.key === 'r-open') answer.actions = snapshotResult(path).actions;
          break;
        }
        case 'copy-path': case 'r-copy': {
          const ok = await copyStatusText(path);
          answer = { tone: ok ? 'good' : 'bad', lead: ok ? A.copied : A.copyFailed, text: ok ? path : T.pathFailed, actions: b.key === 'r-copy' ? snapshotResult(path).actions : undefined };
          if (ok && mine === epoch) state.copied = b.key;
          break;
        }
        case 'admin': case 'g-note': {
          const needs = host.cards().filter(needsYou).sort((a, b) => weight(b) - weight(a));
          const note = noteFor(item.name, current ? [current] : needs, host.scripts(), sqlLoginNow());
          const ok = await copyStatusText(note);
          if (mine !== epoch) break;
          state.note = note;
          state.noteFrom = b.key;
          state.copied = ok ? b.key : '';
          answer = { tone: ok ? 'good' : 'bad', lead: ok ? A.copied : A.copyFailed, text: ok ? (b.key === 'g-note' ? A.sendGuideNote : A.sendNote) : A.selectNote };
          break;
        }
        case 'redis-far': {
          // "Copy a Redis security note" under the Redis server field: it names the server and port typed in the form.
          const typed = drafts.redis;
          const note = redisSecurityNote(item.name, typed.host, typed.port, host.scripts()?.redis || pc.redisAclScript || '');
          const ok = await copyStatusText(note);
          if (mine !== epoch) break;
          state.note = note;
          state.noteFrom = b.key;
          state.copied = ok ? b.key : '';
          answer = { tone: ok ? 'good' : 'bad', lead: ok ? A.copied : A.copyFailed, text: ok ? A.sendRedisNote : A.selectNote };
          break;
        }
        case 'g-next':
          editGuide('sql', { step: 2, still: '' }); state.message = undefined; state.copied = ''; host.focus('#g-h'); break;
        case 'g-copy': case 'copy-grant': {
          if (!guideId || !guideKind) break;
          const words = guideWords(guideId, guideKind, guide(guideId), pc, host.scripts(), '', FORM.recorderLogin, sqlLoginNow());
          const ok = await copyStatusText(words.script ?? '');
          if (mine !== epoch) break;
          if (guideId === 'sql') editGuide('sql', { copied: ok });
          state.copied = ok ? b.key : '';
          answer = { tone: ok ? 'good' : 'bad', lead: ok ? A.copied : A.copyFailed, text: ok ? words.copyHint ?? '' : GUIDE.selectScript };
          break;
        }
        case 'g-check': {
          const found = await blackboxApi.thisPc();
          host.updatePc(found);
          await host.refresh();
          if (mine !== epoch) break;
          if (found.running) { state.fixed = T.fixedService; host.focus('#g-fixed'); }
          else { editGuide('service', { still: GUIDE.serviceStill }); host.focus('#g-h'); }
          break;
        }
      }
    } catch (error) {
      answer = { tone: 'bad', lead: b.key === 'start-rec' ? T.startFail : T.failed, text: connectionFailure(error),
        actions: b.key === 'start-rec' && item.state.state === 'disk-low' ? [button('r-disk', T.openDisk, 'quiet', screenFor('disk', 'r-disk'))] : undefined };
    } finally {
      if (mine === epoch || mutation) state.busy = '';
      mutation = false;
    }
    if (answer && (mine === epoch || b.key === 'tz-save')) result(answer, b.key !== 'stop-yes');
    if (b.key === 'stop-yes' && mine === epoch) host.focus('[data-key="start-rec"]');
  }

  return { state, drafts, guide, editGuide, clear, edited, closeWarning, setProblem, copyResult, closeNote, submit, check, perform, cancelWaiting, get mutation() { return mutation; } };
}

const weight = (c: AreaCard) => c.tone === 'idle' ? -1 : c.id === 'recorder' ? 3 : c.id === 'disk' && c.tone === 'bad' ? 2 : c.tone === 'bad' ? 1 : 0;
