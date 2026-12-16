import { CaseApiError, getHostSnapshot, getHostEntries, putHostEntries, modifyHosts, hostConflict } from './cases';
import type { HostEntry, HostsApi } from './cases';
export type { HostsApi } from './cases';
import { findListedHost, labelProblem, listedOwnerLabel, zoneNameProblem } from './zoneChoice';
import { listedLabel } from './hostDefault';

/**
 * The list of computers the "Which computer wrote it?" choice offers (packet P4). The list is the server's own (GET and PUT /api/hosts), shared
 * by every case. The wizard reads it, and adds one computer at a time. Adding one reads the list again first, so a computer someone else
 * saved a moment ago is never overwritten. In memory only.
 */

export const realHostsApi: HostsApi = { get: () => getHostSnapshot(), put: (entries, tag) => putHostEntries(entries, tag), getEntries: () => getHostEntries() };

export interface HostsView {
  /** The computers in the list, or null before the first read (or after one that failed). */
  entries: HostEntry[] | null;
  loading: boolean;
  /** The last read failed. */
  failed: boolean;
}

export const hostsView = $state<HostsView>({ entries: null, loading: false, failed: false });

let inflight: Promise<void> | null = null;

/** Reads the list. Safe to call from many rows at once: they share one read. `force` reads again even when the list is known. */
export function loadHosts(force = false, api: HostsApi = realHostsApi): Promise<void> {
  if (inflight) return inflight;
  if (hostsView.entries !== null && !force) return Promise.resolve();
  hostsView.loading = true;
  inflight = (async () => {
    try {
      hostsView.entries = api.getEntries ? await api.getEntries() : (await api.get()).entries;
      hostsView.failed = false;
    } catch {
      hostsView.failed = true;
    } finally {
      hostsView.loading = false;
      inflight = null;
    }
  })();
  return inflight;
}

/** Why a save did not happen. The first three are checked here; the rest are what the server (or the network) answered. `conflict` is the list changing under the person (BL-CF-05): nothing is wrong with what they typed. */
export type SaveFailReason = 'label' | 'zone' | 'taken' | 'clash' | 'locked' | 'invalid' | 'conflict' | 'readonly' | 'not-saved' | 'session' | 'network' | 'failed';

/** A failed save. `message` is the server's own sentence (for `invalid`, the rule that was broken) and `status` its HTTP status; both are only set when the server answered. */
export interface SaveFailure { ok: false; reason: SaveFailReason; message?: string; status?: number; owner?: string }

export type SaveHostResult = { ok: true; label: string } | SaveFailure;

const blankEntry = (label: string, tz: string): HostEntry => ({ label, aliases: [], role: '', tz, logicalCores: null, runtime: '' });

/** Turns what a save threw into a reason the screen can explain. The server's code and message are kept, never flattened into one sentence. */
export function failure(error: unknown): SaveFailure {
  if (!(error instanceof CaseApiError)) return { ok: false, reason: 'failed' };
  const { status, reason, message } = error;
  const detail = { message, status };
  if (status === 423) return { ok: false, reason: 'locked', ...detail };
  if (status === 401) return { ok: false, reason: 'session', ...detail };
  if (status === 0) return { ok: false, reason: 'network', ...detail };
  if (reason === 'hosts-readonly') return { ok: false, reason: 'readonly', ...detail };
  if (reason === 'host-name-taken') return { ok: false, reason: 'clash', ...detail };
  if (reason === 'invalid-hosts') return { ok: false, reason: 'invalid', ...detail };
  // BL-CF-05: the list changed under the person, or the save carried no revision. Neither is a value to change, so it gets its own reason.
  if (reason === 'hosts-stale' || reason === 'hosts-conflict' || reason === 'hosts-precondition-required') return { ok: false, reason: 'conflict', ...detail };
  if (reason === 'hosts-not-saved') return { ok: false, reason: 'not-saved', ...detail };
  return { ok: false, reason: 'failed', ...detail };
}

/** Local scheduling avoids needless collisions; snapshot CAS, not this per-tab queue, protects shared writes. */
let writeTail: Promise<unknown> = Promise.resolve();

/** Runs `work` after the save before it has finished. A failed save does not block the next one; the caller still gets its own result. */
function queued<T>(work: () => Promise<T>): Promise<T> {
  const run = writeTail.then(work);
  writeTail = run.then(
    () => undefined,
    () => undefined
  );
  return run;
}

/**
 * Adds a computer to the list. The name and zone are checked first, with the server's own rules. `zoneOptional` lets the zone stay empty
 * (a kind that only labels UTC times needs no zone). A name already in the list is refused, not replaced.
 */
export async function saveHost(label: string, tz: string, zoneOptional: boolean, api: HostsApi = realHostsApi): Promise<SaveHostResult> {
  const name = label.trim();
  const zone = tz.trim();
  if (labelProblem(name, null) !== '') return { ok: false, reason: 'label' };
  if (!(zoneOptional && zone === '') && zoneNameProblem(zone) !== '') return { ok: false, reason: 'zone' };
  try {
    return await queued(async () => {
      const saved = await modifyHosts<SaveHostResult>((fresh) => {
        if (labelProblem(name, fresh) === 'taken') {
          const owner = listedOwnerLabel(name, fresh);
          return { entries: null, result: owner ? { ok: false, reason: 'taken', owner } : { ok: false, reason: 'taken' } };
        }
        return { entries: [...fresh, blankEntry(name, zone)], result: { ok: true, label: name } };
      }, api);
      hostsView.entries = saved.snapshot.entries;
      hostsView.failed = false;
      return saved.result;
    });
  } catch (error) {
    return failure(error);
  }
}

export type SaveHostsResult = { ok: true; labels: string[] } | SaveFailure;

/**
 * Adds several computers with one read and one write (no time zone). Names already in the list (any case) are left as they are, so asking for
 * a computer twice is harmless. Used when the wizard picks the computers for a batch of files by itself.
 */
export async function saveHosts(labels: readonly string[], api: HostsApi = realHostsApi): Promise<SaveHostsResult> {
  const wanted: string[] = [];
  for (const raw of labels) {
    const name = raw.trim();
    if (labelProblem(name, null) !== '') return { ok: false, reason: 'label' };
    // The same name test as the list check (label, other name, fully qualified form), so asking twice in two spellings adds one computer.
    if (!findListedHost(name, wanted.map((label) => ({ label })))) wanted.push(name);
  }
  try {
    return await queued(async () => {
      const saved = await modifyHosts((fresh) => {
        const added = wanted.filter((name) => labelProblem(name, fresh) !== 'taken');
        return { entries: added.length === 0 ? null : [...fresh, ...added.map((name) => blankEntry(name, ''))], result: null };
      }, api);
      hostsView.entries = saved.snapshot.entries;
      hostsView.failed = false;
      // The spelling the list holds, which may differ in case from the one asked for.
      return { ok: true, labels: wanted.map((name) => listedLabel(name, hostsView.entries) || name) } as const;
    });
  } catch (error) {
    return failure(error);
  }
}

/** Gives a computer in the list a time zone (it had none). The rest of its entry is kept as it is. */
export async function saveHostZone(label: string, tz: string, api: HostsApi = realHostsApi): Promise<SaveHostResult> {
  const zone = tz.trim();
  if (zoneNameProblem(zone) !== '') return { ok: false, reason: 'zone' };
  try {
    return await queued(async () => {
      let originalZone: string | undefined;
      const saved = await modifyHosts<SaveHostResult>((fresh) => {
        const found = fresh.find((entry) => entry.label === label);
        if (!found) {
          if (originalZone !== undefined) throw hostConflict();
          return { entries: null, result: { ok: false, reason: 'failed' } };
        }
        // Other fields may change; a different concurrent zone must be reviewed.
        if (originalZone !== undefined && found.tz !== originalZone && found.tz !== zone) throw hostConflict();
        originalZone ??= found.tz;
        return { entries: found.tz === zone ? null : fresh.map((entry) => entry.label === label ? { ...entry, tz: zone } : entry), result: { ok: true, label } };
      }, api);
      hostsView.entries = saved.snapshot.entries;
      hostsView.failed = false;
      return saved.result;
    });
  } catch (error) {
    return failure(error);
  }
}

/** Forgets the list (a test, or after the master key was locked). */
export function resetHosts(): void {
  hostsView.entries = null;
  hostsView.loading = false;
  hostsView.failed = false;
  inflight = null;
  // Drop the queue too: a save still in flight after a reset must not hold the next one back.
  writeTail = Promise.resolve();
}
