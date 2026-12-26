import {
  ACTION_CHECKS, ADMIN_IDS, DoctorFailure, adminOf, analyse, doctorApi, endOf, isSettled, keepAdmin, mergeReport, newSqlMemory, portOk, sqlPlan, recheckIds, signatureOf, createRecheckLoop, titleOf,
  type DoctorApi, type DoctorCheck, type DoctorReport, type FailKind, type FixAction, type FixEnd, type FixSpec, type PortAnswer, type RecheckResult, type SqlMemory, type SqlPlan, type Step
} from './blackboxDoctor';
import { DOC } from './copy/blackboxDoctorCopy';

/**
 * The store behind "Check this PC": what the screen shows, and every call it makes. One store for the whole page, so a change that was started
 * keeps running (and its answer still triggers a re-check) when the pop-up is closed. Plain functions and `$state` only: the tests load it as is.
 */

export type DoctorPhase = 'none' | 'running' | 'result' | 'failed';
export interface DoctorFixing { id: number; key: string; action: FixAction | 'full-check' | 'bundle'; startedAt: number }
export interface DoctorRunState {
  open: boolean;
  phase: DoctorPhase;
  report?: DoctorReport;
  /** Why the check could not be done, and the recorder's own sentence when it gave one. */
  err?: { kind: FailKind; say: string };
  /** A re-check of the list on screen is running (the list stays). */
  checking: boolean;
  startedAt: number;
  lastAt: number;
  /** How many full checks this screen has made (the number shown after the time). */
  count: number;
  /** How many times in a row a full check found the same thing. */
  repeats: number;
  sig: string;
  everBad: boolean;
  /** Titles of the checks that went from failing to fine since the last pass. */
  fixed: string[];
  note: string;
  backoff: boolean;
  /** The change that is waiting for Windows or running. Only one at a time. */
  fixing?: DoctorFixing;
  /** The change that ended, and the result is being read. */
  verifying?: string;
  /** How each step's last change ended, by step key. */
  ends: Record<string, FixEnd>;
  partialWhat: string;
  fixes: FixSpec[];
  port: { phase: 'idle' | 'reading' | 'done'; answer?: PortAnswer; say: string; value: string; edited: boolean };
  /** Whether Unravis can run the full check itself. 'unknown' until it was tried once. */
  fullCheck: 'unknown' | 'yes' | 'no';
  adminKeep: Record<string, DoctorCheck>;
  adminAt: number;
  sql: SqlMemory;
  /** The SQL list for the report on screen. Worked out here, where the memory of what was seen may change, never inside a component's derived value. */
  plan: SqlPlan | null;
  /** Which check the person came from (for the label of the Back button after Continue). */
  from: string;
  /** A change that ran while the screen was closed (BL-AUD-086): the Blackbox panel says so until the check is opened again. */
  ranClosed: boolean;
  /** The support bundle this screen saved last ("Still stuck?"): where the zip is. Kept until the screen is opened again. */
  bundle?: { path: string; files: number; zipBytes: number };
}

export interface DoctorRunDeps {
  api: DoctorApi;
  now: () => number;
  setTimer: (fn: () => void, ms: number) => unknown;
  clearTimer: (handle: unknown) => void;
  visible: () => boolean;
  /** True when the person is typing in a box on the screen (a quiet re-check waits). */
  typing: () => boolean;
}

const FRESH_MS = 2 * 60 * 1000;
const initial = (): DoctorRunState => ({
  open: false, phase: 'none', checking: false, startedAt: 0, lastAt: 0, count: 0, repeats: 0, sig: '', everBad: false, fixed: [], note: '', backoff: false, ends: {}, partialWhat: '', fixes: [],
  port: { phase: 'idle', say: '', value: '', edited: false }, fullCheck: 'unknown', adminKeep: {}, adminAt: 0, sql: newSqlMemory(), plan: null, from: '', ranClosed: false
});

export function createDoctorRun(deps: DoctorRunDeps) {
  const state = $state<DoctorRunState>(initial());
  let fixSeq = 0;
  let controller: AbortController | undefined;
  let fixesLoaded = false;

  const loop = createRecheckLoop({
    run: () => pass('quiet'),
    idle: () => !state.checking && !state.fixing && !state.verifying && state.phase === 'result' && !deps.typing(),
    visible: deps.visible,
    setTimer: deps.setTimer,
    clearTimer: deps.clearTimer
  });

  const failure = (cause: unknown): { kind: FailKind; say: string } => cause instanceof DoctorFailure ? { kind: cause.kind, say: cause.kind === 'unsupported' || cause.kind === 'other' ? cause.message === cause.kind ? '' : cause.message : '' } : { kind: 'other', say: '' };

  /** Takes in an answer. A partial answer is merged by check id; the answers of an approved full check are kept for the checks a normal pass cannot see. */
  function ingest(next: DoctorReport, mode: 'full' | 'quiet' | 'elevated'): RecheckResult {
    const prev = state.report;
    let report = mergeReport(prev, next);
    if (mode === 'elevated') { state.adminKeep = adminOf(report); state.adminAt = deps.now(); }
    else if (Object.keys(state.adminKeep).length) report = keepAdmin(report, state.adminKeep);
    const an = analyse(report.checks ?? []);
    const prevAn = prev?.checks ? analyse(prev.checks) : undefined;
    const done = prevAn ? prevAn.bad.filter((b) => !an.bad.some((n) => n.id === b.id)).map((b) => titleOf(b.id)) : [];
    state.fixed = done.length ? done : mode === 'quiet' ? state.fixed : [];
    const sig = signatureOf(report.checks ?? []);
    // The approved prototype numbers every pass, the quiet re-checks too ("check 2" after a change).
    state.count += 1;
    if (mode !== 'quiet') {
      state.repeats = prev && state.sig === sig && sig ? state.repeats + 1 : 0;
    }
    if (sig !== state.sig && state.ends) {
      // What was found changed, so leftover results from earlier changes (including a "done" for the same step key) no longer describe the screen.
      for (const key of Object.keys(state.ends)) delete state.ends[key];
    }
    state.sig = sig;
    if (an.bad.length) state.everBad = true;
    if (!an.bad.length && !an.warn.length) state.partialWhat = '';
    if (!an.bad.length && !an.other.length) state.sql = newSqlMemory();
    state.report = report;
    state.plan = sqlPlan(an, state.sql);
    state.lastAt = deps.now();
    state.note = '';
    state.backoff = false;
    return isSettled(report.checks ?? []) ? 'settled' : 'again';
  }

  /** One pass. 'full' is the person's (or the open): every check. 'quiet' asks again only for the checks that can change. */
  async function pass(kind: 'full' | 'quiet', extra: readonly string[] = []): Promise<RecheckResult> {
    const checks = state.report?.checks ?? [];
    const ids = kind === 'quiet' ? recheckIds(checks, extra) : [];
    if (kind === 'quiet' && !ids.length) return 'settled';
    const own = new AbortController();
    controller = own;
    try {
      const report = await deps.api.report(kind === 'quiet' ? { quiet: true, only: ids } : {}, own.signal);
      if (own.signal.aborted) return 'again';
      const sig = state.sig;
      const result = ingest(report, kind);
      if (kind === 'quiet' && state.sig !== sig && state.report?.collections?.length) await refreshCollections(own.signal);
      return result;
    } catch (cause) {
      if (own.signal.aborted) return 'again';
      const f = failure(cause);
      if (kind === 'quiet') {
        state.note = f.kind === 'rate' ? DOC.autoBackoff : DOC.failedKeep;
        state.backoff = f.kind === 'rate';
        return f.kind === 'rate' ? 'rate' : 'error';
      }
      state.err = f;
      state.phase = 'failed';
      return 'error';
    } finally {
      if (controller === own) controller = undefined;
    }
  }

  /** A partial answer has no collections, so after a change the old list is wrong. It is asked again whole, and left out if that fails. */
  async function refreshCollections(signal: AbortSignal) {
    if (state.report) state.report = { ...state.report, collections: undefined };
    try {
      const { collections } = await deps.api.report({}, signal);
      if (!signal.aborted && state.report) state.report = { ...state.report, collections };
    } catch { /* Check now asks again */ }
  }

  async function loadFixes() {
    if (fixesLoaded) return;
    fixesLoaded = true;
    try { state.fixes = await deps.api.fixes(); } catch { fixesLoaded = false; }
  }

  async function runPass() {
    if (state.checking || state.phase === 'running') return;
    state.err = undefined;
    state.note = '';
    state.startedAt = deps.now();
    if (state.report && state.phase === 'result') state.checking = true; else state.phase = 'running';
    const result = await pass('full');
    state.checking = false;
    if (state.err) return;
    state.phase = 'result';
    if (state.open && result !== 'settled') loop.start(); else loop.stop();
  }

  function stopPass() { controller?.abort(); controller = undefined; state.checking = false; if (state.phase === 'running') state.phase = state.report ? 'result' : 'none'; }

  /** Restarts the quiet re-check after a branch that stopped it without running a verify pass. */
  const restartLoop = (outcome?: FixEnd['outcome']) => {
    if (state.open && state.phase === 'result' && outcome !== 'session' && !isSettled(state.report?.checks ?? [])) loop.start();
  };

  /** Ends of a change: ask again at once for the checks it moves, so the result shows without a press. */
  async function afterChange(action: FixAction | 'full-check', verifyIds: readonly string[], ranSomething: boolean, outcome?: FixEnd['outcome']) {
    if (!ranSomething) { restartLoop(outcome); return; }
    const own = action === 'full-check' ? [] : ACTION_CHECKS[action];
    for (const id of own) if (ADMIN_IDS.includes(id)) delete state.adminKeep[id];
    state.verifying = action;
    try {
      const result = await pass('quiet', [...own, ...verifyIds]);
      if (state.open) { if (result === 'settled') loop.stop(); else loop.start(); }
    } finally { state.verifying = undefined; }
  }

  return {
    state,
    loop,
    /** The screen opens. A result under 2 minutes old is shown as it is; otherwise one full check runs. */
    async open(from = '') {
      state.open = true;
      state.from = from;
      state.ranClosed = false;
      state.bundle = undefined;
      delete state.ends.bundle;
      void loadFixes();
      // An approved full check is not shown again as it is: the screen opened again runs a normal check (what the approved prototype does, because its answer no longer matches the machine as a normal check sees it).
      const fresh = state.report && state.phase === 'result' && deps.now() - state.lastAt < FRESH_MS && !Object.keys(state.adminKeep).length;
      if (fresh) { if (!isSettled(state.report?.checks ?? [])) loop.start(); return; }
      state.phase = state.report ? 'result' : 'none';
      await runPass();
    },
    /** The screen closed or went back. A check that is running stops; a change that is running goes on. */
    close() {
      state.open = false;
      loop.stop();
      stopPass();
    },
    /** "Check now": the full pass, with its own limit on the server. */
    async checkNow() { loop.stop(); await runPass(); },
    /** The tab was shown or hidden. */
    visibility() { if (deps.visible()) loop.resume(); },
    /** The person typed in a box and left it: the loop may go on. */
    resume() { loop.resume(); },
    /** Windows approval, then the change, then the check of the result. `port` only for the SQL port. */
    async runStep(step: Step, port?: number) {
      if (!step.action || state.fixing) return;
      if (step.action === 'set-sql-port' && !(port !== undefined && portOk(String(port)))) return;
      const id = ++fixSeq;
      const key = step.key;
      const action = step.action;
      delete state.ends[key];
      state.partialWhat = '';
      state.fixing = { id, key, action, startedAt: deps.now() };
      loop.stop();
      let end: FixEnd;
      try { end = await deps.api.runFix(action, port); } catch { end = endOf('network'); }
      const mine = state.fixing?.id === id;
      if (mine) state.fixing = undefined;
      // A change the person stopped waiting for can still finish: its real answer replaces the note, and the result is read either way.
      state.ends[key] = end;
      if (end.outcome === 'partial') state.partialWhat = step.title;
      // The approved prototype's toast: a change that ran after the screen was closed is said in the Blackbox panel (BL-AUD-086).
      if (!state.open && ['done', 'partial'].includes(end.outcome)) state.ranClosed = true;
      await afterChange(action, end.verify.map((v) => v.id), !['cancelled', 'not-permitted', 'refused', 'busy', 'session'].includes(end.outcome), end.outcome);
    },
    /** Stop waiting. The change is not undone and its answer is still read when it comes. */
    cancelWait() {
      const f = state.fixing;
      if (!f) return;
      state.fixing = undefined;
      state.ends[f.key] = endOf('stopped');
      restartLoop();
    },
    /** The full check with Windows approval. Asked again on every press. */
    async fullCheck() {
      if (state.fixing) return;
      const id = ++fixSeq;
      state.fixing = { id, key: 'fullcheck', action: 'full-check', startedAt: deps.now() };
      delete state.ends.fullcheck;
      loop.stop();
      const answer = await deps.api.fullCheck().catch(() => ({ kind: 'end' as const, end: endOf('network') }));
      if (state.fixing?.id === id) state.fixing = undefined;
      if (answer.kind === 'not-built') { state.fullCheck = 'no'; restartLoop(); return; }
      if (answer.kind === 'end') { state.ends.fullcheck = answer.end; restartLoop(answer.end.outcome); return; }
      state.fullCheck = 'yes';
      const result = ingest(answer.report, 'elevated');
      state.phase = 'result';
      if (state.open) { if (result === 'settled') loop.stop(); else loop.start(); }
    },
    /** "Still stuck?": save the support bundle after Windows approval. Asked again on every press; it changes nothing, so nothing is re-checked. */
    async saveBundle() {
      if (state.fixing) return;
      const id = ++fixSeq;
      state.fixing = { id, key: 'bundle', action: 'bundle', startedAt: deps.now() };
      delete state.ends.bundle;
      state.bundle = undefined;
      loop.stop();
      const answer = await deps.api.bundle().catch(() => ({ kind: 'end' as const, end: endOf('network') }));
      if (state.fixing?.id === id) state.fixing = undefined;
      if (answer.kind === 'saved') { state.bundle = { path: answer.path, files: answer.files, zipBytes: answer.zipBytes }; delete state.ends.bundle; }
      else state.ends.bundle = answer.end;
      restartLoop(answer.kind === 'end' ? answer.end.outcome : undefined);
    },
    /** The port box is first shown: read the port from this PC once. */
    async readPort() {
      if (state.port.phase !== 'idle') return;
      state.port.phase = 'reading';
      try {
        const answer = await deps.api.sqlPort();
        state.port.answer = answer;
        state.port.say = answer.say;
        const first = answer.found ? answer.candidates[0]?.port : undefined;
        if (!state.port.edited && first !== undefined) state.port.value = String(first);
      } catch (cause) {
        state.port.say = failure(cause).kind === 'rate' ? DOC.fail.rate.say : '';
      }
      state.port.phase = 'done';
    },
    setPort(value: string) { state.port.edited = true; state.port.value = value.replace(/\D/g, '').slice(0, 5); },
    usePortFound() {
      const first = state.port.answer?.found ? state.port.answer.candidates[0]?.port : undefined;
      state.port.edited = false;
      state.port.value = first === undefined ? '' : String(first);
    },
    /** "I ran it" for the SQL grant: the check cannot see the grant until SQL is on. */
    ackGrant(on: boolean) { state.sql.ack = on; if (on) state.sql.refused = false; const grant = state.plan?.steps.find((st) => st.key === 'sql:grant'); if (grant) { grant.acked = on; if (on) grant.refused = false; } },
    /** For a test or a new session: forget everything. */
    reset() { loop.stop(); controller?.abort(); for (const k of Object.keys(state)) delete (state as unknown as Record<string, unknown>)[k]; Object.assign(state, initial()); fixesLoaded = false; },
    consentOf: (action: FixAction): FixSpec | undefined => state.fixes.find((f) => f.action === action)
  };
}

/** The real store for the page. */
function realDeps(): DoctorRunDeps {
  return {
    api: doctorApi,
    now: () => Date.now(),
    setTimer: (fn, ms) => setTimeout(fn, ms),
    clearTimer: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
    visible: () => typeof document === 'undefined' || document.visibilityState !== 'hidden',
    typing: () => {
      const a = typeof document === 'undefined' ? null : document.activeElement;
      return !!a && /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName) && !!a.closest('[data-doctor]') && !(a instanceof HTMLInputElement && (a.type === 'checkbox' || a.type === 'radio'));
    }
  };
}

export const doctor = createDoctorRun(realDeps());
