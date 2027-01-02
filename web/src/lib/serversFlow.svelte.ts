import { serversApi } from './serversApi';
import { browserStorage, forgetServer, loadMemory, patternFor, recordCheck, recordPatterns, recordPull, saveMemory, type Memory } from './serversMemory';
import { SV_TEXT } from './copy/serversCopy';
import {
  FAILURE_TEXT, ServersError, buildAddBody, buildPatchBody, buildPullBody, caseRange, caseRangeProblem, connectProblems, emptyConnectForm, findConnection,
  copyPercent, dedupeMachines, fileFailureAction, folderKindInfo, initialPicks, matchesConnection, patternsFrom, pullTargets, readableTargets, rangeHours, selectedFilePattern, togglePick, withFolder, withFolders, withoutFolder, withTimeout,
  type AuthKind, type ConnectForm, type Discovery, type Failure, type FileResult, type FolderMap, type HostKey, type JobView, type MachineView, type PlanView, type PullBody, type PulledResult, type PullTarget, type RangeChoice,
  type ServerEntry, type TestResult
} from './servers';
import type { WindowFields } from './tracing/windows';
import { pacedSleep } from './visibility';

/**
 * The state and the steps of the Servers screen. Everything here comes from the backend: nothing is made up for the page.
 * `connect` and `saveSecret` pass credentials to the API without keeping them in flow state.
 */

export type Step = 'connect' | 'trust' | 'pick' | 'reach' | 'has' | 'pull' | 'land';
export const STEP_ORDER: Step[] = ['connect', 'trust', 'pick', 'reach', 'has', 'pull', 'land'];

export interface ChangedKey { pinned: string; presented: string; next: string; error: string }
export interface TestState { state: 'running' | 'done' | 'failed'; result?: TestResult; failure?: Failure }
export interface DiscoverState { state: 'running' | 'done' | 'failed'; discovery?: Discovery; failure?: Failure }
export interface RowState { on: boolean; range: RangeChoice; state: 'idle' | 'loading' | 'ok' | 'failed'; plan: PlanView | null; failure?: Failure; note?: string }
export interface PullState {
  state: 'queued' | 'running' | 'done' | 'failed' | 'stopped';
  job?: JobView; result?: PulledResult; planned: number; failure?: Failure; stopping?: boolean;
  continuing?: boolean; autoResumes?: number; sampledAt?: number; leftOut?: FileResult[]; request?: PullBody; retained?: FileResult[];
}

interface Env { activeCaseId?: () => string; windows: () => WindowFields | null; now: () => number; sleep?: (ms: number) => Promise<void> }

const POLL_MS = 1000;
const MAX_AUTO_RESUMES = 6;
/** testAll checks this many machines, then finds their folders, before the next group (owner decision D4, 17 Dec 2026). Calls go one by one. */
const MACHINE_BATCH = 20;
/** The app's own limit on connections is per minute, so a refused call waits this long and asks again, for a little over a minute. */
const RATE_WAIT_MS = 5000;
const RATE_TRIES = 14;

const failureOf = (e: unknown): Failure => e instanceof ServersError ? e.failure : { status: 0, error: FAILURE_TEXT.offline, reason: 'offline' };

export class ServersFlow {
  private env: Env;
  private disposed = false;
  private stopAsked = false;
  private restartRequested = '';
  private call: AbortController | null = null;
  private listCall: AbortController | null = null;
  private provisionalServerId: string | null = null;
  private planBatch: symbol | null = null;
  private checkingTests: Record<string, TestState> | null = null;
  private sudoRetries = new Map<string, Promise<unknown>>();
  /** The newest plan read for each row: an older answer that comes back later is dropped, so the plan always matches the range on screen. */
  private planSeq = new Map<string, number>();

  constructor(env: Env) { this.env = env; }

  /** Machines whose current call is waiting out that limit, so their row can say why. */
  rateWaiting = $state<Record<string, boolean>>({});

  /** Runs one call, waiting while the app says there were too many tries in a minute. The limit itself stays as it is. */
  private async paced<T>(call: () => Promise<T>, wanted: () => boolean, machine?: string): Promise<T> {
    const sleep = this.env.sleep ?? ((ms: number) => new Promise<void>((done) => setTimeout(done, ms)));
    for (let tries = 1; ; tries++) {
      try {
        return await call();
      } catch (e) {
        if (failureOf(e).reason !== 'rate' || tries >= RATE_TRIES) throw e;
        if (machine) this.rateWaiting[machine] = true;
        try { await sleep(RATE_WAIT_MS); } finally { if (machine) delete this.rateWaiting[machine]; }
        if (this.disposed || !wanted()) throw e;
      }
    }
  }

  private remember(change: (m: Memory) => Memory): void { this.memory = change(this.memory); saveMemory(browserStorage(), this.memory); }

  list = $state<ServerEntry[] | null>(null);
  listError = $state('');
  step = $state<Step>('connect');
  reached = $state(0);
  server = $state<ServerEntry | null>(null);
  draft = $state(emptyConnectForm());
  needSecret = $state(false);
  busy = $state('');
  error = $state<Failure | null>(null);
  note = $state('');

  hostKeys = $state<HostKey[]>([]);
  changed = $state<ChangedKey | null>(null);

  machines = $state<MachineView[]>([]);
  picks = $state<string[]>([]);
  sudo = $state(false);

  tests = $state<Record<string, TestState>>({});
  discoveries = $state<Record<string, DiscoverState>>({});
  memory = $state<Memory>(loadMemory(browserStorage()));
  rows = $state<Record<string, RowState>>({});
  targets = $state<PullTarget[]>([]);
  pulls = $state<Record<string, PullState>>({});
  order = $state<string[]>([]);
  running = $state(false);
  freshRun = $state(false);
  copyPeak = $state(0);
  private purpose = $state<{ id: string; windows: WindowFields | null } | null>(null);
  planning = $state(false);

  get caseId(): string { return this.purpose?.id ?? this.env.activeCaseId?.() ?? ''; }
  get pullHours(): Array<number | null> {
    const now = this.env.now();
    const range = this.caseRange(now);
    return [...new Set(this.targets.map(({ key }) => {
      const row = this.rows[key];
      return row ? rangeHours(row.range, range, now) : null;
    }))];
  }

  /* ------------------------------------------------------------- basics */

  dispose(): void { this.disposed = true; this.abortCall(); this.listCall?.abort(); }

  caseRange(now = this.env.now()) {
    const windows = this.purpose && (!this.caseId || this.caseId !== this.env.activeCaseId?.())
      ? this.purpose.windows : this.env.windows();
    return caseRange(windows, now);
  }

  async setPurpose(id: string, windows: WindowFields | null): Promise<void> {
    this.purpose = { id, windows };
    await this.setAllRanges(this.defaultRange());
  }

  private goto(step: Step): void {
    this.step = step;
    this.reached = Math.max(this.reached, STEP_ORDER.indexOf(step));
  }

  /** Back to an earlier step. Not while a copy runs. */
  go(step: Step): void {
    if (this.running || STEP_ORDER.indexOf(step) > this.reached) return;
    this.abortCall();
    this.error = null; this.note = '';
    this.step = step;
    this.planBatch = null;
    this.planning = false;
  }

  private fail(e: unknown): void {
    const f = failureOf(e);
    if (f.reason === 'host-key-changed') {
      this.changed = { pinned: f.pinned ?? '', presented: f.presented ?? '', next: f.next ?? '', error: f.error };
      this.error = null;
      this.goto('trust');
      return;
    }
    this.error = f;
  }

  private abortCall(): void {
    this.call?.abort();
    this.call = null;
    this.busy = '';
  }

  private async guard<T>(label: string, fn: (signal: AbortSignal) => Promise<T>, apply?: (value: T) => void): Promise<T | undefined> {
    if (this.disposed) return;
    this.abortCall();
    const call = new AbortController();
    this.call = call;
    this.busy = label; this.error = null;
    try {
      const value = await fn(call.signal);
      if (this.call !== call) return;
      apply?.(value);
      return value;
    } catch (e) {
      if (this.call === call && !(e instanceof DOMException && e.name === 'AbortError')) this.fail(e);
    } finally {
      if (this.call === call) { this.call = null; this.busy = ''; }
    }
  }

  private setServer(entry: ServerEntry): void {
    this.server = entry;
    if (this.list) this.list = this.list.some((s) => s.id === entry.id) ? this.list.map((s) => (s.id === entry.id ? { ...entry, running: s.running } : s)) : [...this.list, entry];
    if (this.listCall) void this.load();
  }

  /* -------------------------------------------------------- saved servers */

  async load(): Promise<void> {
    this.listCall?.abort();
    const call = new AbortController();
    this.listCall = call;
    this.listError = '';
    try {
      const { items } = await serversApi.list(call.signal);
      if (!call.signal.aborted) this.list = items;
    } catch (e) {
      if (!call.signal.aborted) { this.listError = failureOf(e).error; if (!this.list) this.list = []; }
    } finally {
      if (this.listCall === call) this.listCall = null;
    }
  }

  private clearConnection(): void {
    this.server = null; this.needSecret = false; this.error = null; this.note = ''; this.changed = null; this.hostKeys = [];
    this.machines = []; this.picks = []; this.sudo = false; this.tests = {}; this.discoveries = {}; this.rows = {}; this.targets = []; this.pulls = {}; this.order = [];
    this.running = false; this.freshRun = false; this.copyPeak = 0; this.reached = 0;
  }

  reset(): void {
    this.abortCall();
    this.clearConnection();
    this.provisionalServerId = null;
    this.draft = emptyConnectForm();
    this.step = 'connect';
    void this.load();
  }

  private fillDraft(entry: ServerEntry): void {
    this.draft = { name: entry.name, seedMachine: '', host: entry.host, port: String(entry.port), user: entry.user, os: entry.os, auth: entry.auth };
  }

  /** Opens a saved server at the step it needs. */
  async use(entry: ServerEntry): Promise<void> {
    this.reset();
    this.server = entry;
    this.fillDraft(entry);
    this.sudo = !!entry.saltSudo;
    if (!entry.hasSecret) { this.needSecret = true; this.goto('connect'); return; }
    if (!entry.hostKey) { this.goto('trust'); await this.fetchKeys(); return; }
    if (entry.running) { await this.attachRunning(); return; }
    await this.loadMachines();
  }

  async forget(entry: ServerEntry): Promise<void> {
    await this.guard('forget', (signal) => serversApi.forget(entry.id, signal), () => {
      this.memory = forgetServer(this.memory, entry.id); saveMemory(browserStorage(), this.memory);
      if (this.server?.id === entry.id) this.clearConnection();
      if (this.provisionalServerId === entry.id) this.provisionalServerId = null;
      if (this.list) this.list = this.list.filter((saved) => saved.id !== entry.id);
      void this.load();
    });
  }

  /* ---------------------------------------------------------------- connect */

  /** The secret and passphrase are used for this one call and are not kept. */
  async connect(form: ConnectForm, secret: string, passphrase: string): Promise<boolean> {
    const draft = { ...form };
    if (connectProblems(draft, true).length) return false;
    const previous = this.server;
    if (previous && matchesConnection(draft, previous)) {
      if (secret) return this.saveSecret(draft.auth, secret, passphrase);
      if (!previous.hasSecret) return false;
      this.openConnection(previous);
      return true;
    }

    const result = await this.guard('connect', async (signal) => {
      let entry: ServerEntry;
      let added = false;
      let list: ServerEntry[] | undefined;
      try {
        entry = await serversApi.add(buildAddBody(draft, secret, secret ? passphrase : ''), signal);
        added = true;
      } catch (e) {
        signal.throwIfAborted();
        if (failureOf(e).reason !== 'duplicate') throw e;
        let saved = findConnection(draft, this.list);
        if (!saved || (!secret && !saved.hasSecret)) {
          list = (await serversApi.list(signal)).items;
          signal.throwIfAborted();
          saved = findConnection(draft, list);
        }
        if (!saved || (!saved.hasSecret && !secret)) throw e;
        entry = secret ? await this.storeSecret(saved, draft.auth, secret, passphrase, signal) : saved;
      }
      signal.throwIfAborted();
      let forgotten: string | undefined;
      if (previous && previous.id === this.provisionalServerId && !previous.hostKey && previous.id !== entry.id) {
        try { await serversApi.forget(previous.id, signal); forgotten = previous.id; } catch { /* Keep the old entry if it cannot be removed. */ }
      }
      return { entry, added, list, forgotten };
    }, ({ entry, added, list, forgotten }) => {
      if (list) {
        this.listCall?.abort();
        this.listCall = null;
        this.list = list;
        this.listError = '';
      }
      if (forgotten && this.list) this.list = this.list.filter((saved) => saved.id !== forgotten);
      if (previous?.id !== entry.id) {
        this.clearConnection();
        this.provisionalServerId = added ? entry.id : null;
      }
      if (!matchesConnection(this.draft, entry)) this.fillDraft(entry);
      this.openConnection(entry);
    });
    return !!result;
  }

  async saveSecret(auth: AuthKind, secret: string, passphrase: string): Promise<boolean> {
    const server = this.server;
    if (!server || !secret) return false;
    return !!(await this.guard('secret', (signal) => this.storeSecret(server, auth, secret, passphrase, signal), (entry) => this.openConnection(entry)));
  }

  private async storeSecret(server: ServerEntry, auth: AuthKind, secret: string, passphrase: string, signal: AbortSignal): Promise<ServerEntry> {
    await serversApi.setSecret(server.id, auth, secret, passphrase, signal);
    return { ...server, hasSecret: true, auth };
  }

  private openConnection(entry: ServerEntry): void {
    this.needSecret = false;
    if (entry !== this.server) this.setServer(entry);
    this.sudo = !!entry.saltSudo;
    if (entry.hostKey) void this.loadMachines();
    else { this.goto('trust'); void this.fetchKeys(); }
  }

  /* ------------------------------------------------------------------ trust */

  async fetchKeys(): Promise<void> {
    const server = this.server;
    if (!server) return;
    await this.guard('keys', (signal) => serversApi.hostKeys(server.id, signal), ({ keys }) => { this.hostKeys = keys; });
  }

  async trust(fingerprint: string): Promise<void> {
    const server = this.server;
    if (!server || !fingerprint) return;
    await this.guard('pin', (signal) => serversApi.pin(server.id, fingerprint, signal), (entry) => {
      this.setServer(entry);
      this.hostKeys = [];
      void this.loadMachines();
    });
  }

  async replaceKey(): Promise<void> {
    const server = this.server, changed = this.changed;
    if (!server || !changed || !changed.pinned || !changed.presented) return;
    await this.guard('replace', (signal) => serversApi.replaceKey(server.id, changed.pinned, changed.presented, signal), (entry) => {
      this.setServer(entry);
      this.changed = null;
      void this.loadMachines();
    });
  }

  /* ------------------------------------------------------------------- pick */

  async loadMachines(autoSudo = true): Promise<void> {
    const server = this.server;
    if (!server) return;
    this.goto('pick');
    this.note = '';
    this.machines = [];
    this.picks = [];
    await this.guard('machines', async (signal): Promise<{ machines: MachineView[]; entry?: ServerEntry }> => {
      await this.sudoRetries.get(server.id)?.catch(() => {});
      signal.throwIfAborted();
      try {
        return await withTimeout(signal, 100_000, (timed) => serversApi.machines(server.id, timed));
      } catch (e) {
        signal.throwIfAborted();
        if (!autoSudo || server.os !== 'linux' || this.sudo || failureOf(e).reason !== 'salt-master') throw e;
        const retry = this.retryMachinesWithSudo(server.id, e, signal);
        this.sudoRetries.set(server.id, retry);
        try { return await retry; } finally { this.sudoRetries.delete(server.id); }
      }
    }, ({ machines, entry }) => {
      if (entry) {
        this.setServer(entry);
        this.sudo = true;
        this.note = SV_TEXT.pickSudoSwitched;
      }
      this.machines = dedupeMachines(machines);
      this.picks = initialPicks(this.machines);
    });
  }

  private async retryMachinesWithSudo(id: string, original: unknown, signal: AbortSignal): Promise<{ machines: MachineView[]; entry: ServerEntry }> {
    let entry: ServerEntry | undefined;
    try {
      // Let the settings write settle so backing out can still undo it.
      entry = await serversApi.patch(id, buildPatchBody({ saltSudo: true }));
      signal.throwIfAborted();
      const { machines } = await withTimeout(signal, 100_000, (timed) => serversApi.machines(id, timed));
      signal.throwIfAborted();
      return { machines, entry };
    } catch (e) {
      if (entry) await withTimeout(new AbortController().signal, 5_000, (timed) => serversApi.patch(id, buildPatchBody({ saltSudo: false }), timed)).catch(() => {});
      signal.throwIfAborted();
      throw failureOf(e).reason === 'timeout' ? e : original;
    }
  }

  async setSudo(on: boolean): Promise<void> {
    const server = this.server;
    if (server?.os !== 'linux' || on === this.sudo) return;
    await this.guard('machines', async (signal) => {
      await this.sudoRetries.get(server.id)?.catch(() => {});
      signal.throwIfAborted();
      return serversApi.patch(server.id, buildPatchBody({ saltSudo: on }), signal);
    }, (entry) => {
      this.setServer(entry);
      this.sudo = !!entry.saltSudo;
      void this.loadMachines(false);
    });
  }

  toggle(id: string, on: boolean): void { this.picks = togglePick(this.picks, this.machines, id, on); }

  async confirmMachines(): Promise<void> {
    const server = this.server;
    if (!server || this.picks.length === 0) return;
    await this.guard('save-machines', (signal) => serversApi.patch(server.id, buildPatchBody({ minionIds: this.picks }), signal), (entry) => {
      this.setServer(entry);
      this.tests = {}; this.discoveries = {}; this.rows = {}; this.targets = [];
      this.goto('reach');
    });
  }

  /* ------------------------------------------------------------------ reach */

  async addFolder(kind: string, path: string): Promise<boolean> {
    const server = this.server;
    if (!server) return false;
    const next = withFolder(server.folders, kind, path);
    return this.saveFolders(next);
  }

  async addFolders(additions: readonly { kind: string; path: string }[]): Promise<boolean> {
    const server = this.server;
    if (!server) return false;
    const next = withFolders(server.folders, additions);
    const count = (folders: FolderMap | undefined) => Object.values(folders ?? {}).reduce((n, list) => n + list.length, 0);
    if (count(next) === count(server.folders)) return true;
    return this.saveFolders(next);
  }

  async removeFolder(kind: string, path: string): Promise<boolean> {
    const server = this.server;
    if (!server) return false;
    return this.saveFolders(withoutFolder(server.folders, kind, path));
  }

  /** Adding a folder keeps the earlier answers on the page, marked as out of date by the missing line for the new folder. Removing one clears them. */
  private async saveFolders(next: FolderMap, keepTests = false): Promise<boolean> {
    const server = this.server;
    if (!server) return false;
    return !!(await this.guard('folders', (signal) => serversApi.patch(server.id, buildPatchBody({ folders: next }), signal), (entry) => {
      this.setServer(entry);
      if (!keepTests) this.tests = {};
    }));
  }

  /** Adds the folders the recorder named, then checks the machine again so each new folder shows what it holds. */
  async addSuggestions(machine: string, list: readonly { kind: string; path: string }[]): Promise<void> {
    if (!this.server || list.length === 0) return;
    const saved = await this.addFolders(list);
    if (saved) await this.testMachine(machine, false);
  }

  /** Asks the machine's Blackbox where everything is. Never throws; a machine with no list gives `found: false`. */
  async discover(machine: string): Promise<void> {
    const server = this.server;
    if (!server) return;
    const discoveries = this.discoveries;
    if (this.disposed || discoveries[machine]?.state === 'running') return;
    this.discoveries[machine] = { state: 'running' };
    try {
      const discovery = await this.paced(() => serversApi.sources(server.id, machine), () => this.discoveries === discoveries, machine);
      if (this.disposed || this.discoveries !== discoveries) return;
      this.discoveries[machine] = { state: 'done', discovery };
      if (discovery.found) this.remember((m) => recordPatterns(m, server.id, machine, patternsFrom(discovery)));
    } catch (e) {
      if (this.disposed || this.discoveries !== discoveries) return;
      if (e instanceof DOMException && e.name === 'AbortError') return;
      const f = failureOf(e);
      if (f.reason === 'host-key-changed') { delete this.discoveries[machine]; this.fail(e); return; }
      this.discoveries[machine] = { state: 'failed', failure: f };
    }
  }

  async testMachine(machine: string, andFind = true): Promise<void> {
    const server = this.server;
    if (!server) return;
    const tests = this.tests;
    if (this.disposed || tests[machine]?.state === 'running') return;
    this.tests[machine] = { state: 'running' };
    try {
      const raw = await this.paced(() => serversApi.test(server.id, machine), () => this.tests === tests, machine);
      const result = raw.folders ? raw : { ...raw, folders: [] };
      if (this.disposed || this.tests !== tests) return;
      this.tests[machine] = { state: 'done', result };
      this.remember((m) => recordCheck(m, server.id, machine, new Date(), result.blackbox ? result.blackbox.ok : undefined));
      if (andFind && this.discoveries[machine]?.state !== 'running') void this.discover(machine);
    } catch (e) {
      if (this.disposed || this.tests !== tests) return;
      if (e instanceof DOMException && e.name === 'AbortError') return;
      const f = failureOf(e);
      if (f.reason === 'host-key-changed') { delete this.tests[machine]; this.fail(e); return; }
      this.tests[machine] = { state: 'failed', failure: f };
    }
  }

  async testAll(tests = this.tests): Promise<void> {
    if (this.checkingTests === tests) return;
    this.checkingTests = tests;
    try {
      const machines = this.server?.minionIds ?? [];
      for (let from = 0; from < machines.length; from += MACHINE_BATCH) {
        const stopped = () => this.disposed || this.step !== 'reach' || this.tests !== tests;
        const batch = machines.slice(from, from + MACHINE_BATCH).filter((m) => !tests[m]);
        for (const machine of batch) {
          if (stopped()) return;
          await this.testMachine(machine, false);
        }
        for (const machine of batch) {
          if (stopped()) return;
          if (this.tests[machine]?.state === 'done' && !this.discoveries[machine]) await this.discover(machine);
        }
      }
    } finally {
      if (this.checkingTests === tests) this.checkingTests = null;
    }
  }

  get readable(): PullTarget[] {
    const out: PullTarget[] = [];
    for (const machine of this.server?.minionIds ?? []) { const t = this.tests[machine]; if (t?.result) out.push(...readableTargets(machine, t.result)); }
    return out;
  }

  /* -------------------------------------------------------------------- has */

  private defaultRange(): RangeChoice { return this.caseRange().state === 'ok' ? 'case' : '72'; }

  /** Moves to the file lists and reads each one. A row the person already set keeps its choice. */
  async openHas(refresh = false): Promise<void> {
    this.targets = this.readable;
    const kept: Record<string, RowState> = {};
    for (const { key } of this.targets) {
      const row = this.rows[key];
      kept[key] = row && !refresh ? row : { on: row?.on ?? true, range: row?.range ?? this.defaultRange(), state: 'idle', plan: null };
    }
    this.rows = kept;
    this.goto('has');
    await this.planRows();
  }

  async planRow(key: string): Promise<void> {
    const server = this.server, row = this.rows[key], target = this.targets.find((t) => t.key === key);
    if (!server || !row || !target) return;
    const seq = (this.planSeq.get(key) ?? 0) + 1;
    this.planSeq.set(key, seq);
    const now = this.env.now();
    const hours = rangeHours(row.range, this.caseRange(now), now);
    if (hours === null) { row.state = 'failed'; row.plan = null; row.failure = { status: 0, error: caseRangeProblem(this.caseRange()) || 'Choose a time range.', reason: 'invalid' }; return; }
    row.state = 'loading'; row.failure = undefined;
    try {
      const plan = await this.paced(
        () => serversApi.plan(server.id, buildPullBody(target, hours, undefined, patternFor(this.memory, server.id, target.machine, target.dir))),
        () => this.planSeq.get(key) === seq);
      if (this.planSeq.get(key) !== seq) return;
      row.plan = plan; row.state = 'ok';
      if (plan.files.length === 0 || plan.problem) row.on = false;
    } catch (e) {
      if (this.planSeq.get(key) !== seq) return;
      if (e instanceof DOMException && e.name === 'AbortError') return;
      const f = failureOf(e);
      if (f.reason === 'host-key-changed') { row.state = 'idle'; this.fail(e); return; }
      row.state = 'failed'; row.plan = null; row.failure = f;
    }
  }

  /** Drops any plan read still running for a row, so its answer is not written over a newer choice. */
  private dropPlanRead(key: string): void {
    this.planSeq.set(key, (this.planSeq.get(key) ?? 0) + 1);
  }

  async setRange(key: string, range: RangeChoice): Promise<void> {
    const row = this.rows[key];
    if (!row) return;
    row.range = range;
    await this.planRow(key);
  }

  async setAllRanges(range: RangeChoice): Promise<void> {
    for (const { key } of this.targets) {
      const row = this.rows[key];
      this.dropPlanRead(key);
      row.range = range;
      row.state = 'idle';
      row.plan = null;
    }
    await this.planRows();
  }

  private async planRows(): Promise<void> {
    const batch = this.planBatch = Symbol();
    this.planning = true;
    try {
      for (const { key } of this.targets) {
        if (this.disposed || this.step !== 'has' || this.planBatch !== batch) return;
        if (this.rows[key]?.state === 'idle') await this.planRow(key);
      }
    } finally {
      if (this.planBatch === batch) {
        this.planBatch = null;
        this.planning = false;
      }
    }
  }

  get chosenKeys(): string[] {
    return this.targets.filter((t) => { const r = this.rows[t.key]; return !!r && r.on && r.state === 'ok' && !!r.plan && r.plan.files.length > 0 && !r.plan.problem; }).map((t) => t.key);
  }

  /* ------------------------------------------------------------------- pull */

  private bodyFor(target: PullTarget, resume?: string) {
    const row = this.rows[target.key];
    const now = this.env.now();
    const hours = row ? rangeHours(row.range, this.caseRange(now), now) : null;
    return buildPullBody(target, hours ?? 0, resume, patternFor(this.memory, this.server?.id ?? '', target.machine, target.dir), this.freshRun);
  }

  /** Copies the chosen items one after the other. One copy runs on a server at a time. */
  async startPulls(fresh = false): Promise<void> {
    const keys = this.chosenKeys;
    if (!this.server || keys.length === 0 || this.running) return;
    this.freshRun = fresh;
    this.pulls = {}; this.order = keys; this.stopAsked = false; this.restartRequested = ''; this.copyPeak = 0; this.error = null;
    for (const k of keys) this.pulls[k] = { state: 'queued', planned: this.rows[k]?.plan?.bytes ?? 0 };
    this.goto('pull');
    this.running = true;
    try {
      for (const key of keys) {
        if (this.disposed) return;
        if (this.stopAsked) { this.pulls[key].state = 'stopped'; continue; }
        const target = this.targets.find((t) => t.key === key);
        if (target) await this.runOne(key, target);
      }
    } finally { this.running = false; }
  }

  async getAgain(): Promise<void> {
    if (!this.running) await this.startPulls(true);
  }

  private finishIfDone(): void {
    if (this.order.length > 0 && this.order.every((k) => this.pulls[k]?.state === 'done')) this.goto('land');
  }

  get copyTotals() {
    let bytes = 0, planned = 0, done = 0, files = 0;
    let reusedFiles = 0, reusedBytes = 0, copiedNowBytes = 0;
    for (const key of this.order) {
      const p = this.pulls[key], progress = p?.job?.progress;
      if (!p) continue;
      reusedFiles += p.result?.reusedFiles ?? 0;
      reusedBytes += p.result?.reusedBytes ?? 0;
      copiedNowBytes += (p.job?.state === 'running' ? progress?.jobBytes : p.result?.bytesCopied ?? progress?.jobBytes) ?? 0;
      const saved = (p.result?.files ?? []).filter((f) => f.status === 'done');
      const planBytes = p.state === 'done' && p.leftOut?.length ? p.planned : (progress?.planBytes || p.planned);
      const planFiles = this.rows[key]?.plan?.files.length ?? p.result?.files?.length ?? 0;
      planned += planBytes;
      bytes += Math.min(planBytes, p.state === 'done' && p.leftOut?.length
        ? saved.reduce((sum, f) => sum + f.rawBytes, 0) : progress?.bytesDone ?? progress?.jobBytes ?? saved.reduce((sum, f) => sum + f.rawBytes, 0));
      done += p.state === 'done' && p.leftOut?.length ? saved.length : progress?.filesDone ?? saved.length;
      files += (p.state === 'done' && p.leftOut?.length || p.retained?.length) ? planFiles : progress?.filesTotal || planFiles;
    }
    return { bytes, planned, done, files, reusedFiles, reusedBytes, copiedNowBytes, percent: copyPercent(bytes, planned, this.copyPeak) };
  }

  get copiedGroups() {
    return this.targets.flatMap((target) => {
      const pull = this.pulls[target.key], job = pull?.job;
      const files = (pull?.result?.files ?? []).filter((f) => f.status === 'done')
        .sort((a, b) => Number(!!a.reused) - Number(!!b.reused));
      return job && files.length ? [{ target, job, files }] : [];
    });
  }

  private observe(key: string, job: JobView): void {
    const p = this.pulls[key];
    p.job = job; p.sampledAt = this.env.now();
    this.copyPeak = this.copyTotals.percent;
  }

  private async runOne(key: string, target: PullTarget, body = this.bodyFor(target), first?: JobView): Promise<void> {
    const server = this.server;
    if (!server) return;
    const p = this.pulls[key];
    p.request = body;
    p.failure = undefined;
    let limitFiles = -1, limitBytes = 0;
    try {
      let job = first;
      while (!this.disposed) {
        p.state = 'running'; p.stopping = false;
        // A refusal for too many tries started nothing, so asking again is safe.
        job ??= await this.paced(() => serversApi.startPull(server.id, body), () => !this.stopAsked);
        p.continuing = false;
        this.observe(key, job);
        if (this.stopAsked && job.state === 'running') await this.stop();
        job = await this.follow(server.id, key, job);
        if (this.disposed) return;
        p.state = job.state;
        p.result = job.result ?? p.result;
        if (p.result && p.retained?.length) {
          const names = new Set((p.result.files ?? []).map((f) => f.name));
          p.result = { ...p.result, files: [...(p.result.files ?? []), ...p.retained.filter((f) => !names.has(f.name))] };
          if (p.state === 'done' && p.result.files.some((f) => f.status !== 'done')) p.state = 'failed';
        }
        p.failure = job.failure;
        const restart = this.restartRequested === key;
        if (restart) this.restartRequested = '';
        const filesDone = job.progress?.filesDone ?? job.result?.files?.filter((f) => f.status === 'done').length ?? 0;
        const bytesDone = job.progress?.bytesDone ?? job.progress?.jobBytes ?? 0;
        const auto = job.state === 'stopped' && job.stopReason === 'time-limit' &&
          (p.autoResumes ?? 0) < MAX_AUTO_RESUMES && (filesDone > limitFiles || bytesDone > limitBytes);
        if (this.stopAsked || (!auto && !(restart && job.state === 'stopped'))) break;
        if (auto && !restart) {
          p.autoResumes = (p.autoResumes ?? 0) + 1;
          p.continuing = true;
          limitFiles = filesDone;
          limitBytes = bytesDone;
          await pacedSleep(POLL_MS);
          if (this.stopAsked || this.disposed) break;
        }
        body = { ...body, resume: job.id };
        p.request = body;
        job = undefined;
      }
      if (p.state === 'done') this.remember((m) => recordPull(m, server.id, target.machine, new Date()));
    } catch (e) {
      const f = failureOf(e);
      p.state = p.job?.state === 'stopped' ? 'stopped' : 'failed';
      p.failure = f;
      if (f.reason === 'host-key-changed') this.fail(e);
    } finally {
      p.continuing = false; p.stopping = false;
      if (this.restartRequested === key) this.restartRequested = '';
    }
  }

  private async follow(serverId: string, key: string, first: JobView): Promise<JobView> {
    let job = first, misses = 0;
    while (job.state === 'running' && !this.disposed) {
      await pacedSleep(POLL_MS);
      if (this.disposed) break;
      try { job = await serversApi.pull(serverId, job.id); this.observe(key, job); misses = 0; } catch (e) {
        if (!(e instanceof ServersError) || e.failure.reason !== 'offline' || ++misses > 5) throw e;
      }
    }
    // The job may settle just before the Blackbox entry is published.
    for (let attempt = 0; attempt < 4 && !this.disposed && job.state === 'done' && job.kind === 'blackbox' &&
      !job.blackboxId && !job.blackboxName && !job.blackboxNote; attempt++) {
      await pacedSleep(POLL_MS);
      if (this.disposed) break;
      try { job = await serversApi.pull(serverId, job.id); this.observe(key, job); }
      catch { break; }
    }
    return job;
  }

  /** Asks the server to stop the copy that is running. The page then sees it as stopped. */
  async stop(): Promise<void> {
    const server = this.server;
    if (!server) return;
    this.stopAsked = true;
    this.restartRequested = '';
    for (const key of this.order) {
      const p = this.pulls[key];
      if (p?.state === 'running' && p.job?.state === 'running' && !p.stopping) {
        p.stopping = true;
        try { await serversApi.cancel(server.id, p.job.id); } catch (e) { p.stopping = false; this.error = failureOf(e); }
      }
    }
  }

  /** Resumes the same job so the finished files are kept. */
  async resume(key: string): Promise<void> {
    const target = this.targets.find((t) => t.key === key), p = this.pulls[key];
    if (!target || !p || !this.server) return;
    if (this.running) {
      if (p.state !== 'running' || p.job?.state !== 'running' || p.stopping) return;
      this.error = null; this.restartRequested = key; p.stopping = true;
      try { await serversApi.cancel(this.server.id, p.job.id); }
      catch (e) { this.restartRequested = ''; p.stopping = false; this.error = failureOf(e); }
      return;
    }
    this.error = null;
    await this.resumeOne(key, target, { ...(p.request ?? this.bodyFor(target)), resume: p.job?.id });
  }

  private async resumeOne(key: string, target: PullTarget, body: PullBody): Promise<void> {
    this.running = true; this.stopAsked = false;
    try { await this.runOne(key, target, body); } finally { this.running = false; }
    if (this.pulls[key].leftOut?.length) this.finishIfDone();
  }

  async actOnFile(key: string, name: string): Promise<void> {
    const target = this.targets.find((t) => t.key === key), p = this.pulls[key], server = this.server;
    const result = p?.result;
    const file = result?.files?.find((f) => f.name === name && f.status === 'failed');
    if (this.running || !target || !p || !server || !result || !file) return;
    const leave = fileFailureAction(file.reason) === 'leave-out';
    const row = this.rows[key];
    this.running = true; this.error = null;
    try {
      const original = p.request ?? this.bodyFor(target);
      const plan = row?.plan ?? await serversApi.plan(server.id, original);
      if (this.disposed) return;
      const finished = new Set(result.files.filter((f) => f.status === 'done').map((f) => f.name));
      const byName = new Map(plan.files.map((f) => [f.name, f]));
      for (const f of result.files) {
        if (!byName.has(f.name)) byName.set(f.name, { name: f.name, size: f.rawBytes, mtime: '' });
      }
      const planFiles = [...byName.values()];
      const files = planFiles.filter((f) => !leave || f.name !== name);
      const selected = leave ? files : files.filter((f) => finished.has(f.name) || f.name === name);
      const retained = leave ? [] : result.files.filter((f) => !finished.has(f.name) && f.name !== name);
      const selectedNames = new Set(selected.map((f) => f.name));
      const excluded = [...(p.leftOut ?? []).map((f) => f.name), ...planFiles.filter((f) => !selectedNames.has(f.name)).map((f) => f.name)];
      const complete = leave && files.every((f) => finished.has(f.name));
      // A Blackbox needs a successful server run to register the pulled folder.
      const needsPull = !complete || (target.pullKind === 'blackbox' && files.length > 0 && !p.job?.blackboxId);
      const pattern = selectedFilePattern(selected.map((f) => f.name), excluded);
      if (needsPull && (!pattern || plan.problem)) throw new ServersError({ status: 0, reason: 'invalid', error: SV_TEXT.copySelectionProblem });
      if (leave) {
        const bytes = files.reduce((n, f) => n + f.size, 0);
        this.rows[key] = { on: files.length > 0, range: row?.range ?? this.defaultRange(), state: 'ok', plan: { ...plan, files, bytes } };
        p.planned = bytes;
        p.leftOut = [...(p.leftOut ?? []), file];
        p.result = { ...result, files: result.files.filter((f) => f.name !== name) };
      }
      if (needsPull && pattern) {
        p.retained = retained;
        await this.resumeOne(key, target, { ...original, pattern, sinceHours: 0, resume: p.job?.id });
      } else {
        p.state = 'done'; p.failure = undefined;
      }
    } catch (e) { this.error = failureOf(e); }
    finally { this.running = false; }
    if (leave) this.finishIfDone();
  }

  /** A copy that was already running when the panel opened. */
  async attachRunning(): Promise<void> {
    const server = this.server;
    if (!server) return;
    await this.guard('pulls', (signal) => serversApi.pulls(server.id, signal), ({ items }) => {
      const job = items.find((j) => j.state === 'running');
      if (job) void this.showRunning(job);
      else void this.loadMachines();
    });
  }

  private async showRunning(job: JobView): Promise<void> {
    const key = (job.machine ?? '') + '|' + (folderKindInfo(job.kind)?.kind ?? job.kind) + '|' + job.dir;
    this.order = [key];
    this.freshRun = false;
    this.copyPeak = 0; this.stopAsked = false; this.restartRequested = '';
    this.pulls = { [key]: { state: 'running', job, planned: job.progress?.planBytes ?? 0 } };
    this.targets = [{ machine: job.machine ?? '', kind: folderKindInfo(job.kind)?.kind ?? job.kind, pullKind: job.kind, label: folderKindInfo(job.kind)?.label ?? job.kind, dir: job.dir, key }];
    this.note = 'attached';
    this.goto('pull');
    this.running = true;
    try { await this.runOne(key, this.targets[0], this.bodyFor(this.targets[0]), job); }
    finally { this.running = false; }
  }

  goLand(): void { this.goto('land'); }

  async getMore(refresh = false): Promise<void> {
    if (this.readable.length) await this.openHas(refresh);
    else await this.loadMachines();
  }

  /** Every target the server could pull, whether or not it was tested. Used when the person wants to see the folders only. */
  get allowedTargets(): PullTarget[] { return pullTargets(this.server?.minionIds ?? [], this.server?.folders); }
}
