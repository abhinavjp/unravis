import { blackboxApi, type BlackboxItem } from './blackbox';
import { caseUse, useInCase, type CaseTag } from './blackboxCase';
import { caseUseApi } from './blackboxCaseApi';
import { cancelImportJob, classifyAnswer, importRunner, startCheckJob, waitForCheckJob } from './cases';
import { ackTextFor, batchReasonText } from './copy/importCopy';
import { SV_TEXT as T } from './copy/serversCopy';
import { readPulledFile } from './serversApi';
import { hostLabelForMachine } from './wizardHosts.svelte';
import type { FileResult } from './servers';
import type { ServersFlow } from './serversFlow.svelte';

type Group = ServersFlow['copiedGroups'][number];
type LogFile = { file: FileResult; importer: string };
export type TimelineChoice = {
  group: Group; box?: BlackboxItem; logs: LogFile[]; problem: string;
};

export function pulledBlackbox(group: Group, items: readonly BlackboxItem[]): BlackboxItem | undefined {
  return items.find((item) => item.id === group.job.blackboxId || item.name === group.job.blackboxName);
}

function checkBlackbox(group: Group, items: readonly BlackboxItem[], tags: CaseTag[]): TimelineChoice {
  const box = pulledBlackbox(group, items);
  if (!box || ['not-placed', 'unreachable', 'not-found'].includes(box.state.state)) return { group, logs: [], problem: T.landBlackboxUnavailable };
  if (caseUse(tags, box.name).state === 'other') return { group, logs: [], problem: T.landBlackboxTaken };
  return { group, box, logs: [], problem: '' };
}

async function checkLogs(group: Group, caseId: string, signal: AbortSignal): Promise<TimelineChoice> {
  const { job, files } = group;
  const logs: LogFile[] = [];
  // Bound the amount buffered in the browser. Keep large files in their own checks.
  let batch: { key: string; file: File }[] = [];
  let bytes = 0;
  async function checkBatch() {
    const keys = new Set(batch.map((entry) => entry.key));
    let jobId: string | undefined;
    try {
      const check = await startCheckJob({ caseId, files: batch }, signal);
      jobId = check.id;
      const report = await waitForCheckJob(caseId, check, { signal });
      for (const verdict of report.files) {
        if (keys.has(verdict.key) && verdict.verdict === 'ready' && verdict.importer) {
          logs.push({ file: files[Number(verdict.key)], importer: verdict.importer });
        }
      }
    } catch {
      if (signal.aborted && jobId) void cancelImportJob(caseId, jobId).catch(() => {});
      signal.throwIfAborted();
    }
    batch = []; bytes = 0;
  }
  for (const [index, file] of files.entries()) {
    signal.throwIfAborted();
    const size = file.outBytes;
    if (batch.length && (batch.length >= 20 || bytes + size > 25_000_000)) await checkBatch();
    try {
      batch.push({ key: String(index), file: await readPulledFile(job.server, job.id, file.outName, signal) });
      bytes += size;
    } catch { signal.throwIfAborted(); }
  }
  if (batch.length) await checkBatch();
  return { group, logs, problem: logs.length ? '' : T.landLogUnavailable };
}

export async function checkTimeline(groups: Group[], caseId: string, signal: AbortSignal): Promise<TimelineChoice[]> {
  const hasBlackbox = groups.some((group) => group.target.pullKind === 'blackbox');
  const [items, tags] = hasBlackbox
    ? await Promise.all([blackboxApi.list(signal).then((list) => list.items), caseUseApi.listTags(caseId)])
    : [[], []];
  const choices: TimelineChoice[] = [];
  for (const group of groups) {
    signal.throwIfAborted();
    if (group.target.pullKind === 'blackbox') choices.push(checkBlackbox(group, items, tags));
    else choices.push(await checkLogs(group, caseId, signal));
  }
  return choices;
}

export async function addTimeline(choices: TimelineChoice[], caseId: string): Promise<{ added: number; problems: { name: string; reason: string }[] }> {
  const run = importRunner(caseId, ackTextFor());
  const problems: { name: string; reason: string }[] = [];
  let added = 0;
  for (const { box, group, logs } of choices) {
    if (box) {
      try {
        const use = await useInCase(caseUseApi, caseId, box.name);
        if (use.state === 'this') added++;
        else problems.push({ name: box.name, reason: T.landBlackboxTaken });
      } catch (e) { problems.push({ name: box.name, reason: e instanceof Error ? e.message : T.landBlackboxUnavailable }); }
    }
    // Files pulled from a Salt machine are stored under the machine's own name (its minion id). A log that names a listed computer
    // of its own keeps that one; the machine's name only fills the gap, instead of the "which computer" question after the pull.
    const host = logs.length ? await hostLabelForMachine(group.target.machine) : '';
    for (const { file, importer } of logs) {
      try {
        const input = await readPulledFile(group.job.server, group.job.id, file.outName);
        const outcome = classifyAnswer(await run({ key: file.name, file: input, importer, host }));
        if (outcome.verdict !== 'rejected' || outcome.reason === 'duplicate') added++;
        else problems.push({ name: file.name, reason: batchReasonText(outcome) });
      } catch (e) { problems.push({ name: file.name, reason: e instanceof Error ? e.message : T.landLogUnavailable }); }
    }
  }
  return { added, problems };
}
