/**
 * BL-1004: the "Top statements" part of a series answer. The server ranks the statements and decides every state
 * (internal/server/blackbox_sqltop.go); this only reads it, joins the parts of a range loaded in pieces, and words it.
 * A statement is its query code and figures: nothing here reads or shows statement text.
 */
import { SQL_TOP_TEXT as T } from './copy/blackboxSqlTopCopy';

export interface TopStatement {
  rank: number; qHash: string; cpuUs: number; elapsedUs: number; reads: number; execs: number;
  plans: string[]; plansMore: number; planSeen: boolean; planSeenAt?: string;
  /** BL-1175: absent when not recorded. */
  longestUs?: number; longestInRange?: boolean;
  /** BL-1175: procedures or functions the statement is inside, only when the recorder reads them. */
  objects?: string[]; objectsMore?: number;
}
export interface SqlTop {
  topStatements?: TopStatement[]; topStatementsState?: string; topJoined?: boolean;
  deadlocksState?: string; deadlocksCut?: number; deadlocksTotal?: number;
}

const TOP_MAX = 20;
/** The only shape shown as a statement or plan code. */
const HASH = /^0x[0-9A-Fa-f]{16}$/;
const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0);
const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const TOP_STATES = ['rows', 'none', 'not-recorded', 'cut', 'partly'];
const DEADLOCK_STATES = ['rows', 'none', 'not-recorded', 'counter-only', 'partly'];

/** A procedure or function by name; by its numbers when the recorder could not name it. Never guessed. */
const objectName = (o: Record<string, unknown>): string =>
  typeof o.name === 'string' && o.name ? o.name : 'object ' + num(o.objectId) + ' in database ' + num(o.databaseId);

export function readSqlTop(v: Record<string, unknown>): SqlTop {
  const out: SqlTop = {};
  if (typeof v.topStatementsState === 'string' && TOP_STATES.includes(v.topStatementsState)) {
    out.topStatementsState = v.topStatementsState;
    const rows = Array.isArray(v.topStatements) ? v.topStatements : [];
    out.topStatements = rows.flatMap((r) => {
      if (!isObj(r) || typeof r.qHash !== 'string' || !HASH.test(r.qHash)) return [];
      const plans = (Array.isArray(r.plans) ? r.plans : []).flatMap((p) => (isObj(p) && typeof p.qPlanHash === 'string' && HASH.test(p.qPlanHash) ? [p.qPlanHash] : []));
      const objects = (Array.isArray(r.objects) ? r.objects : []).flatMap((o) => (isObj(o) ? [objectName(o)] : []));
      return [{
        rank: num(r.rank), qHash: r.qHash, cpuUs: num(r.cpuUs), elapsedUs: num(r.elapsedUs), reads: num(r.reads), execs: num(r.execs),
        plans, plansMore: num(r.plansMore), planSeen: r.planSeen === true,
        ...(typeof r.planSeenAt === 'string' ? { planSeenAt: r.planSeenAt } : {}),
        ...(num(r.longestUs) ? { longestUs: num(r.longestUs), longestInRange: r.longestInRange === true } : {}),
        ...(objects.length ? { objects, objectsMore: num(r.objectsMore) } : {})
      }];
    }).slice(0, TOP_MAX);
  }
  if (typeof v.deadlocksState === 'string' && DEADLOCK_STATES.includes(v.deadlocksState)) {
    out.deadlocksState = v.deadlocksState;
    out.deadlocksCut = num(v.deadlocksCut);
    out.deadlocksTotal = num(v.deadlocksTotal);
  }
  return out;
}

/** The state of two parts of one range: never "nothing there" while a part was not read. */
function joinState(a: string | undefined, b: string | undefined): string | undefined {
  if (a === undefined || b === undefined || a === b) return a ?? b;
  if (a === 'cut' || b === 'cut') return 'cut';
  if (a === 'partly' || b === 'partly' || a === 'not-recorded' || b === 'not-recorded') return 'partly';
  if (a === 'rows' || b === 'rows') return 'rows';
  return 'counter-only';
}

export function joinSqlTop(a: SqlTop, b: SqlTop): SqlTop {
  const byHash = new Map<string, TopStatement>();
  for (const r of [...(a.topStatements ?? []), ...(b.topStatements ?? [])]) {
    const had = byHash.get(r.qHash);
    if (!had) { byHash.set(r.qHash, { ...r, plans: [...r.plans] }); continue; }
    had.cpuUs += r.cpuUs; had.elapsedUs += r.elapsedUs; had.reads += r.reads; had.execs += r.execs;
    had.plans = [...new Set([...had.plans, ...r.plans])];
    had.plansMore = Math.max(had.plansMore, r.plansMore);
    had.planSeen = had.planSeen || r.planSeen;
    if ((r.longestUs ?? 0) > (had.longestUs ?? 0)) { had.longestUs = r.longestUs; had.longestInRange = r.longestInRange; }
    if (r.objects) { had.objects = r.objects; had.objectsMore = r.objectsMore; }
    if (r.planSeenAt && !(had.planSeenAt && had.planSeenAt >= r.planSeenAt)) had.planSeenAt = r.planSeenAt;
  }
  const top = [...byHash.values()].sort((x, y) => y.cpuUs - x.cpuUs || x.qHash.localeCompare(y.qHash)).slice(0, TOP_MAX).map((r, i) => ({ ...r, rank: i + 1 }));
  const state = joinState(a.topStatementsState, b.topStatementsState);
  const dead = joinState(a.deadlocksState, b.deadlocksState);
  return {
    ...(state ? { topStatements: top, topStatementsState: state, topJoined: true } : {}),
    ...(dead ? { deadlocksState: dead, deadlocksCut: (a.deadlocksCut ?? 0) + (b.deadlocksCut ?? 0), deadlocksTotal: (a.deadlocksTotal ?? 0) + (b.deadlocksTotal ?? 0) } : {})
  };
}

const figure = new Intl.NumberFormat('en-GB', { maximumFractionDigits: 2 });
export const topNumber = (v: number): string => figure.format(v);
export const topMs = (us: number): string => figure.format(us / 1000) + ' ms';

export function topNotes(s: SqlTop): string[] {
  const say: Record<string, string> = { none: T.none, 'not-recorded': T.notRecorded, partly: T.partly, cut: T.cut };
  const first = say[s.topStatementsState ?? ''];
  return [...(first ? [first] : []), ...(s.topJoined && s.topStatements?.length ? [T.joined] : []), T.noText];
}

/** The deadlock line, built from the answer's own numbers; the marks are counted only to split exact from approximate. */
export function deadlockLine(s: SqlTop, markers: ReadonlyArray<{ kind: string }>): string {
  const exact = markers.filter((m) => m.kind === 'deadlock').length;
  const seen = markers.filter((m) => m.kind === 'deadlock-seen').length;
  const say: Record<string, string> = { none: T.deadlockNone, 'counter-only': T.deadlockCounterOnly, 'not-recorded': T.deadlockNotRecorded, partly: T.deadlockPartly };
  const cut = s.deadlocksCut ?? 0, total = s.deadlocksTotal ?? 0;
  return [
    exact + seen > 0 ? T.deadlockRows(exact, seen) : '',
    say[s.deadlocksState ?? ''] ?? '',
    cut > 0 ? (s.topJoined || s.deadlocksState === 'partly' ? T.deadlockSome : T.deadlockNewest)(total - cut, total) : ''
  ].filter(Boolean).join(' ');
}
