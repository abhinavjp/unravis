import { extraCountersProblem, type Settings } from './blackbox';
import { DEFAULT_LEVEL, levelOf } from './blackboxLevels';
import { RECORDER_COLLECTORS, type Selection } from './blackboxChecks';

export const DEFAULT_LOG_FOLDER = 'C:\\inetpub\\logs\\LogFiles';
export const captureLines = (text: string) => text.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);

export interface RecorderFields { every: number; folders: string; counters: string }
export function captureProblem(selection: Selection, fields: RecorderFields): 'folders' | 'counters' | null {
  const folders = captureLines(fields.folders);
  if (selection.ticks.logsCatalogue && (!folders.length || folders.length > 20 || folders.some((folder) => !/^[A-Za-z]:[\\/]/.test(folder)))) return 'folders';
  if (selection.ticks.counters && extraCountersProblem(captureLines(fields.counters))) return 'counters';
  return null;
}

export function settingsWithCapture(settings: Settings, selection: Selection, fields: RecorderFields): Settings {
  const { ticks } = selection;
  const collectors = { ...settings.collectors };
  for (const [row, id] of Object.entries(RECORDER_COLLECTORS)) {
    if (ticks[row]) delete collectors[id];
    else collectors[id] = { ...collectors[id], on: false };
  }
  return {
    ...settings, collectors, intervalSeconds: fields.every,
    record: { processes: !!ticks.processes, logsCatalogue: !!ticks.logsCatalogue, copyLogsOnSnapshot: !!ticks.copyLogsOnSnapshot, ...(levelOf(selection) !== DEFAULT_LEVEL ? { processScope: levelOf(selection) } : {}) },
    logPaths: ticks.logsCatalogue ? captureLines(fields.folders) : settings.logPaths,
    counters: { ...settings.counters, extra: ticks.counters ? captureLines(fields.counters) : [] }
  };
}
