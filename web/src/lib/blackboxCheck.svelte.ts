import { api } from './api';
import { serversApi } from './serversApi';
import type { ServerEntry } from './servers';
import type { CheckKind } from './copy/blackboxCheckCopy';
import type { CheckConnectionRequest } from './types';
import type { ThisPc } from './blackbox';
import { failedEntry, finishedEntry, resolveSources, runInOrder, type Candidate, type CheckEntry, type CheckJob, type Resolved } from './blackboxCheck';

/**
 * The shared state of "Check connection". One entry per source (see checkKey), kept only while the page is open. The result is the
 * app's own answer; a typed password is in the request for that one call and is never put in an entry.
 */
class CheckStore {
  entries = $state<Record<string, CheckEntry>>({});
  /** The sources a "Check all three" run still has to ask, in order. Empty when no such run is going. */
  allRunning = $state(false);
  private controllers = new Map<string, AbortController>();
  private cancelAll = false;

  get(key: string): CheckEntry | undefined { return this.entries[key]; }

  /** Asks the app once. A check already running for this key is left alone. Never throws. */
  async run(key: string, body: CheckConnectionRequest): Promise<void> {
    if (this.entries[key]?.phase === 'run') return;
    const startedAt = Date.now();
    const ctl = new AbortController();
    this.controllers.set(key, ctl);
    this.entries[key] = { phase: 'run', startedAt, at: 0, lockUntil: 0 };
    try {
      const res = await api.checkConnection(body, ctl.signal);
      if (this.controllers.get(key) !== ctl) return; // stopped: a late answer is not shown
      this.entries[key] = finishedEntry(startedAt, res, Date.now());
    } catch {
      if (this.controllers.get(key) !== ctl) return;
      this.entries[key] = failedEntry(startedAt, Date.now());
    } finally {
      if (this.controllers.get(key) === ctl) this.controllers.delete(key);
    }
  }

  /** Stops the waiting for one source. The app may still finish the check; its answer is not shown. */
  stop(key: string): void {
    const ctl = this.controllers.get(key);
    if (!ctl) return;
    this.controllers.delete(key);
    ctl.abort();
    this.entries[key] = { phase: 'done', startedAt: this.entries[key]?.startedAt ?? Date.now(), at: 0, stopped: true, lockUntil: 0 };
  }

  /** The three (or fewer) jobs one after another. A second call while one runs does nothing. */
  async runAll(jobs: readonly CheckJob[]): Promise<void> {
    if (this.allRunning) return;
    this.allRunning = true;
    this.cancelAll = false;
    try {
      await runInOrder(jobs, (job) => this.run(job.key, job.body()), () => this.cancelAll);
    } finally {
      this.allRunning = false;
    }
  }

  /** Ends a "Check all three" run after the check that is running now. */
  stopAll(keys: readonly string[]): void {
    this.cancelAll = true;
    for (const k of keys) this.stop(k);
  }

  /** Forgets one result, for example when the address it was about is changed. */
  forget(key: string): void {
    this.controllers.get(key)?.abort();
    this.controllers.delete(key);
    delete this.entries[key];
  }
}

export const checks = new CheckStore();

/**
 * What the Connections section reads once to know where each Blackbox's databases are: the saved servers, the saved SQL Server
 * entries and the saved MongoDB connections. Read-only. A failed read leaves a list empty, which shows as "Not set up".
 */
class CheckSources {
  servers = $state<ServerEntry[]>([]);
  sql = $state<Candidate[]>([]);
  mongo = $state<Candidate[]>([]);
  loaded = $state(false);
  /** What the person chose in a picker, by Blackbox id and kind. Kept while the page is open. */
  picks = $state<Record<string, Partial<Record<CheckKind, string>>>>({});
  /** The Redis address typed for a Blackbox that has none saved. */
  typed = $state<Record<string, { host: string; port: string }>>({});
  /** A fix form saved (or was closed after a change): the Check box of that kind runs once more. n changes every time, so the same kind can ask again. */
  fixed = $state<{ kind: CheckKind; n: number } | null>(null);
  private loading: Promise<void> | null = null;
  /** Counts the reads: an older read that ends after a newer one (`again`) does not put its lists back. */
  private reads = 0;

  /** Reads the three lists, once per page unless `again` is true. The demo has no saved servers to read (its server answers 503, which the browser logs as an error), so `demo` skips that list. Never throws. */
  load(demo = false, again = false): Promise<void> {
    if (this.loading && !again) return this.loading;
    const mine = ++this.reads;
    this.loading = (async () => {
      const [servers, sql, recent] = await Promise.allSettled([demo ? Promise.resolve({ items: [] as ServerEntry[] }) : serversApi.list(), api.sqlConnections(), api.recentConnections()]);
      if (mine !== this.reads) return;
      if (servers.status === 'fulfilled') this.servers = servers.value.items ?? [];
      if (sql.status === 'fulfilled') this.sql = (sql.value ?? []).map((s) => ({ id: s.id, label: s.label || s.server, server: s.host || s.server }));
      if (recent.status === 'fulfilled') this.mongo = (recent.value ?? []).map((r) => ({ id: r.id, label: r.label || r.uri, server: r.uri }));
      this.loaded = true;
    })();
    return this.loading;
  }

  /** The saved server entry of a Blackbox (the one that points at it), else undefined. */
  serverOf(id: string): ServerEntry | undefined { return this.servers.find((s) => s.blackboxId === id); }

  /** Says that the details of one database were changed, so its row asks again. */
  announceFixed(kind: CheckKind): void { this.fixed = { kind, n: (this.fixed?.n ?? 0) + 1 }; }

  pick(id: string, kind: CheckKind, value: string): void { this.picks[id] = { ...this.picks[id], [kind]: value }; }
  typedFor(id: string): { host: string; port: string } { return this.typed[id] ?? { host: '', port: '6379' }; }
  setTyped(id: string, part: Partial<{ host: string; port: string }>): void { this.typed[id] = { ...this.typedFor(id), ...part }; }
}

export const checkSources = new CheckSources();

/**
 * The three sources of one Blackbox as the page knows them now. Reads the loaded lists, the person's picks and the typed Redis
 * address, so a `$derived` over it updates when any of them changes. `pc` is what this PC's recorder reports (this PC's Blackbox only).
 */
export function sourcesOf(item: { id: string; thisPc: boolean }, pc?: ThisPc): Record<CheckKind, Resolved> {
  return resolveSources({
    thisPc: item.thisPc,
    pc: item.thisPc && pc ? { sqlInstalled: pc.sqlInstalled, redisState: pc.redisState, redisPort: pc.settings?.redis?.port, mongoState: pc.mongoState } : undefined,
    serverHost: item.thisPc ? '' : (checkSources.serverOf(item.id)?.host ?? ''),
    sql: checkSources.sql,
    mongo: checkSources.mongo,
    picks: checkSources.picks[item.id] ?? {},
    typed: checkSources.typedFor(item.id)
  });
}

/** True when a press of Check connection can be asked for this source (it is set up, or a picker or address box will complete it). */
export const canAsk = (r: Resolved): boolean => r.set || r.candidates.length > 0 || (r.kind === 'redis' && r.askAddress);
