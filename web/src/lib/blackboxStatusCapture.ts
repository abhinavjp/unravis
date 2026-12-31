import { extraCountersProblem, type Settings } from './blackbox';
import { levelOf } from './blackboxLevels';
import { autoRowsOf, type Catalog, type Selection } from './blackboxChecks';

export const DEFAULT_LOG_FOLDER = 'C:\\inetpub\\logs\\LogFiles';
export const captureLines = (text: string) => text.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);

export interface RecorderFields { every: number; folders: string; counters: string }
export function captureProblem(selection: Selection, fields: RecorderFields): 'folders' | 'counters' | null {
  const folders = captureLines(fields.folders);
  if (selection.ticks.logsCatalogue && (!folders.length || folders.length > 20 || folders.some((folder) => !/^[A-Za-z]:[\\/]/.test(folder)))) return 'folders';
  if (selection.ticks.counters && extraCountersProblem(captureLines(fields.counters))) return 'counters';
  return null;
}

export function settingsWithCapture(catalog: Catalog, settings: Settings, selection: Selection, fields: RecorderFields): Settings {
  const { ticks } = selection;
  const collectors = { ...settings.collectors };
  for (const i of catalog.areas.recorder.items) {
    if (!i.collector) continue;
    const { on: _, ...rest } = collectors[i.collector] ?? {};
    // The default is stored as no override; only the other state is written.
    if (!!ticks[i.id] === !!i.defaultOff) collectors[i.collector] = { ...rest, on: !!i.defaultOff };
    else if (Object.keys(rest).length > 0) collectors[i.collector] = rest;
    else delete collectors[i.collector];
  }
  const autoSnapshot = { ...settings.autoSnapshot };
  for (const [row, key] of autoRowsOf(catalog)) {
    if (ticks[row]) autoSnapshot[key] = true;
    else delete autoSnapshot[key];
  }
  return {
    ...settings, collectors, autoSnapshot: Object.keys(autoSnapshot).length > 0 ? autoSnapshot : undefined, intervalSeconds: fields.every,
    record: { processes: !!ticks.processes, logsCatalogue: !!ticks.logsCatalogue, copyLogsOnSnapshot: !!ticks.copyLogsOnSnapshot, processScope: levelOf(selection) },
    logPaths: ticks.logsCatalogue ? captureLines(fields.folders) : settings.logPaths,
    counters: { ...settings.counters, extra: ticks.counters ? captureLines(fields.counters) : [] }
  };
}
