import type { LintEntry } from '../copy/copylint';
import { REASON_TEXT } from '../copy/importCopy';
import type { TracingResponse, TracingSourceState } from './model';
import { formatStamp, rangeText, type Range } from './pickerModel';

/**
 * What the "Sources traced" row says about each source that shows nothing, and the one button that fixes it (BL-815).
 * Pure module, no Svelte. The server decides the state of every source (it holds the files); this only puts it in words,
 * groups sources that share a state into one line, and names the action. A source that is read and has events needs no line.
 */

export type StateActionKind = 'import' | 'retry' | 'move' | 'sources';

export interface StateLine {
  /** Stable key for the list: the state and the thing that tells two lines of that state apart. */
  key: string;
  state: TracingSourceState['state'];
  /** The source ids this line is about. */
  ids: string[];
  text: string;
  action?: { kind: StateActionKind; label: string; title: string; range?: Range };
}

export const SOURCE_STATE_TEXT = {
  heading: 'Why some sources show nothing',
  importNow: 'Import now',
  importNowTitle: 'Choose the file to add to this case. It is read on this computer only.',
  tryAgain: 'Try again',
  tryAgainTitle: 'Add the file again. The case does not keep a copy of a file that was refused, so choose it once more.',
  openSources: 'Open Sources',
  openSourcesTitle: 'Open the list of sources to see which file belongs to which source.',
  moveTo: 'Move the window to',
  moveTitle: 'Set the window to the time range these files cover, then trace again.',
  notImported: 'no file for this source has been added to this case, so the timeline has nothing from it.',
  unmatched: 'this case holds files, but Unravis cannot tell which one belongs to this source.',
  connection: 'a live connection. The timeline shows only data saved from it, and never connects by itself.',
  notRead: 'its files are in the case, but at most 8 sources are read at once, so this one was left out. Switch another off, then switch this one on.',
  importedNoRange: 'its files are in the case, but they carry no times. Unravis cannot say if any of it falls in this window.',
  failedFallback: 'it did not go through.'
} as const;

/** The short word on the source's chip, by state. */
export const STATE_FLAG: Record<TracingSourceState['state'], string> = {
  'in-window': '',
  imported: 'no time range',
  outside: 'none in this window',
  'not-imported': 'not imported',
  unmatched: 'file not identified',
  connection: 'live connection',
  failed: 'not added',
  'not-read': 'not read'
};

const MINUTE = 60_000;

/** "Redis (server_log.txt)" ... a list of up to three names, then "and 2 more". */
export function nameList(names: string[]): string {
  if (names.length <= 3) return names.join(', ');
  return `${names.slice(0, 3).join(', ')} and ${names.length - 3} more`;
}

const filesWord = (n: number): string => (n === 1 ? '1 file' : `${n} files`);

/** The range that holds every given range, as the window fields write it (UTC, to the minute, the end rounded up). */
export function coveringRange(states: readonly TracingSourceState[]): Range | null {
  let from = Infinity;
  let to = -Infinity;
  for (const state of states) {
    if (!state.from || !state.to) continue;
    const a = Date.parse(state.from);
    const b = Date.parse(state.to);
    if (!Number.isFinite(a) || !Number.isFinite(b)) continue;
    from = Math.min(from, a);
    to = Math.max(to, b);
  }
  if (!Number.isFinite(from) || !Number.isFinite(to)) return null;
  const start = Math.floor(from / MINUTE) * MINUTE;
  const end = Math.max(Math.ceil(to / MINUTE) * MINUTE, start + MINUTE) + MINUTE;
  return { start: formatStamp(start), end: formatStamp(end) };
}

/** The reason of a failure in plain words, from the import reason list; an id the page does not know is said without the id. */
export function failureWords(reason: string | undefined): string {
  if (!reason) return SOURCE_STATE_TEXT.failedFallback;
  return REASON_TEXT[reason] ?? SOURCE_STATE_TEXT.failedFallback;
}

/**
 * The lines to show, in a fixed order: failures first (they need the person), then the sources outside the window, then the ones
 * that could not be matched or are not imported, then the notes. States that need no line (in-window) give none.
 */
export function stateLinesOf(res: Pick<TracingResponse, 'sources' | 'auditSources' | 'sourceStates'>, readOnly = false): StateLine[] {
  const states = res.sourceStates ?? [];
  if (states.length === 0) return [];
  const labels = new Map<string, string>();
  for (const ref of [...res.auditSources, ...res.sources]) labels.set(ref.sourceId, ref.label || ref.sourceId);
  const groups = new Map<string, TracingSourceState[]>();
  for (const state of states) {
    if (state.state === 'in-window') continue;
    const key = state.state === 'failed' ? `failed:${state.reason ?? ''}:${state.fileName ?? ''}:${state.sourceId}` : state.state;
    groups.set(key, [...(groups.get(key) ?? []), state]);
  }
  const lines: StateLine[] = [];
  for (const [key, group] of groups) {
    const names = group.map((state) => labels.get(state.sourceId) ?? state.sourceId);
    const who = nameList(names);
    const ids = group.map((state) => state.sourceId);
    const head = group[0]!;
    switch (head.state) {
      case 'failed': {
        const file = head.fileName ? `the file ${head.fileName} was not added. ` : 'the file was not added. ';
        lines.push({ key, state: head.state, ids, text: `${who}: ${file}${failureWords(head.reason)}`,
          ...(readOnly ? {} : { action: { kind: 'retry' as const, label: SOURCE_STATE_TEXT.tryAgain, title: SOURCE_STATE_TEXT.tryAgainTitle } }) });
        break;
      }
      case 'outside': {
        const range = coveringRange(group);
        const files = group.reduce((sum, state) => sum + (state.files ?? 0), 0);
        const span = range ? rangeText(range) : '';
        const text = `${who}: ${files > 0 ? filesWord(files) + ' imported' : 'imported'}, but none inside this window.${span ? ' ' + (files === 1 ? 'It covers ' : 'They cover ') + span + '.' : ''}`;
        lines.push({ key, state: head.state, ids, text,
          ...(range && !readOnly ? { action: { kind: 'move' as const, label: `${SOURCE_STATE_TEXT.moveTo} ${span}`, title: SOURCE_STATE_TEXT.moveTitle, range } } : {}) });
        break;
      }
      case 'not-imported':
        lines.push({ key, state: head.state, ids, text: `${who}: ${SOURCE_STATE_TEXT.notImported}`,
          ...(readOnly ? {} : { action: { kind: 'import' as const, label: SOURCE_STATE_TEXT.importNow, title: SOURCE_STATE_TEXT.importNowTitle } }) });
        break;
      case 'unmatched':
        lines.push({ key, state: head.state, ids, text: `${who}: ${SOURCE_STATE_TEXT.unmatched}`,
          action: { kind: 'sources', label: SOURCE_STATE_TEXT.openSources, title: SOURCE_STATE_TEXT.openSourcesTitle } });
        break;
      case 'imported':
        lines.push({ key, state: head.state, ids, text: `${who}: ${SOURCE_STATE_TEXT.importedNoRange}` });
        break;
      case 'not-read':
        lines.push({ key, state: head.state, ids, text: `${who}: ${SOURCE_STATE_TEXT.notRead}` });
        break;
      case 'connection':
        lines.push({ key, state: head.state, ids, text: `${who}: ${SOURCE_STATE_TEXT.connection}` });
        break;
      default:
        break;
    }
  }
  const order: Record<string, number> = { failed: 0, outside: 1, 'not-imported': 2, unmatched: 3, 'not-read': 4, imported: 5, connection: 6 };
  return lines.sort((a, b) => (order[a.state] ?? 9) - (order[b.state] ?? 9));
}

/** The chip flag for every source the server described, by source id. A source with no entry keeps the old flags. */
export function flagsOf(res: Pick<TracingResponse, 'sourceStates'>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const state of res.sourceStates ?? []) if (STATE_FLAG[state.state]) out[state.sourceId] = STATE_FLAG[state.state];
  return out;
}

export const sourceStateCopyEntries = (): LintEntry[] => [
  ...Object.entries(SOURCE_STATE_TEXT).map(([id, text]) => ({ id: 'sourceStates.' + id, text })),
  ...Object.entries(STATE_FLAG).filter(([, text]) => text !== '').map(([id, text]) => ({ id: 'sourceStates.flag.' + id, text }))
];
