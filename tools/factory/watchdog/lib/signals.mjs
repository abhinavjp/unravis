import fs from 'node:fs';
import { get } from 'node:http';
import path from 'node:path';
import { command, HOUSEKEEPING, powershell, psLiteral } from './actions.mjs';
import { readTranscript } from './transcript-tail.mjs';

export const MINUTE = 60_000;
export const TASK_NAMES = [HOUSEKEEPING, 'Homestretch-AutoRedeploy', 'Unravis rc slot'];
const DESKTOP_AGE = 7 * 24 * 60 * MINUTE;
const DESKTOP_BYTES = 512 * 1024;
const terminal = new Set(['done', 'failed', 'error', 'cancelled', 'canceled', 'timeout', 'timed_out', 'aborted']);
const timestamp = (value) => Number.isFinite(value) && Math.abs(value) <= 8.64e15 ? value : 0;
export const filetime = (value) => typeof value === 'string' && /^\d{1,20}$/u.test(value);

function stat(file) {
  try { return fs.lstatSync(file, { throwIfNoEntry: false }); } catch { return undefined; }
}

function entries(dir, info = stat(dir)) {
  try {
    if (info?.isDirectory()) {
      return fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name < b.name ? -1 : Number(a.name > b.name));
    }
  } catch { /* A folder may disappear during a scan. */ }
  return [];
}

function directories(dir) {
  return entries(dir).filter((entry) => entry.isDirectory()).map((entry) => path.join(dir, entry.name));
}

function readJson(file) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8').trim()); } catch { return null; }
}

export function readRegistry(claudeHome) {
  const dir = path.join(claudeHome, 'sessions');
  const sessions = [];
  let invalid = 0;
  for (const entry of entries(dir)) {
    if (!entry.name.endsWith('.json')) continue;
    const record = entry.isFile() ? readJson(path.join(dir, entry.name)) : null;
    if (!Number.isSafeInteger(record?.pid) || record.pid <= 0 || record.pid > 0xffffffff ||
        typeof record.sessionId !== 'string' || !/^[a-zA-Z0-9_.-]+$/u.test(record.sessionId) ||
        record.sessionId.endsWith('.') ||
        typeof record.cwd !== 'string' || !['busy', 'idle'].includes(record.status)) {
      invalid++;
    } else {
      sessions.push(record);
    }
  }
  return { sessions, invalid };
}

export function readDesktop(root, now) {
  const records = new Map();
  const cutoff = now - DESKTOP_AGE;
  for (const account of directories(root)) {
    for (const workspace of directories(path.join(account, 'claude-code-sessions'))) {
      for (const session of directories(workspace)) {
        for (const entry of entries(session)) {
          if (!entry.isFile() || !/^local_.*\.json$/u.test(entry.name)) continue;
          const file = path.join(session, entry.name);
          const info = stat(file);
          if (!info?.isFile() || info.mtimeMs < cutoff || info.size > DESKTOP_BYTES) continue;
          const record = readJson(file);
          const at = timestamp(record?.lastActivityAt);
          if (!record || record.isArchived || typeof record.cliSessionId !== 'string' ||
              at < cutoff || at > now ||
              at <= (records.get(record.cliSessionId)?.lastActivityAt ?? -Infinity)) continue;
          const spawn = record.remoteControlSpawn;
          records.set(record.cliSessionId, {
            lastActivityAt: at,
            pending: record.interruptedAwaitingPerson === true || record.postTurnSummary?.needs_action === true,
            ccrSessionId: typeof spawn?.ccrSessionId === 'string' ? spawn.ccrSessionId : null,
            projectThreadChild: ['string', 'boolean'].includes(typeof spawn?.projectThreadChild)
              ? spawn.projectThreadChild : null,
          });
        }
      }
    }
  }
  return records;
}

function newestFile(dir, suffix, freshAfter, stats, depth = 0) {
  const info = stats.read(dir);
  if (!info?.isDirectory()) return 0;
  if (info.mtimeMs > freshAfter) return info.mtimeMs;
  let newest = 0;
  for (const entry of entries(dir, info)) {
    if (!stats.remaining) break;
    const file = path.join(dir, entry.name);
    if (entry.isDirectory() && depth < 2) newest = Math.max(newest, newestFile(file, suffix, freshAfter, stats, depth + 1));
    else if (entry.isFile() && entry.name.endsWith(suffix)) newest = Math.max(newest, stats.read(file)?.mtimeMs ?? 0);
  }
  return newest;
}

export function taskBuckets(tempRoot) {
  return directories(path.join(tempRoot, 'claude'));
}

export function sessionActivity(session, desktop, claudeHome, buckets, now, stallMinutes = 45) {
  const stats = {
    remaining: 500,
    read(file) {
      if (this.remaining > 0) {
        this.remaining--;
        return stat(file);
      }
    },
  };
  let at = Math.max(timestamp(session.updatedAt), timestamp(session.statusUpdatedAt), desktop?.lastActivityAt ?? 0);
  const project = path.join(claudeHome, 'projects', session.cwd.replace(/[^a-zA-Z0-9]/gu, '-'));
  const transcript = path.join(project, session.sessionId + '.jsonl');
  const sessionDir = path.join(project, session.sessionId);
  let transcriptStat;
  const hasProject = stats.read(path.join(claudeHome, 'projects'))?.isDirectory() && stats.read(project)?.isDirectory();
  if (hasProject) {
    transcriptStat = stats.read(transcript);
    if (transcriptStat?.isFile()) at = Math.max(at, transcriptStat.mtimeMs);
  }
  const readMarker = () => {
    try { return readTranscript(transcript, transcriptStat.mtimeMs).marker; } catch { return null; }
  };
  const busy = session.status !== 'idle';
  let marker = busy && transcriptStat?.isFile() ? readMarker() : null;
  // A recent directory can prove activity beyond the earliest applicable cutoff.
  // For idle sessions, defer reading old transcripts until the scan finds activity.
  let freshAfter = busy ? now - Math.min(stallMinutes, 10) * MINUTE : now - 24 * 60 * MINUTE;
  if (marker?.kind === 'usage-limit') freshAfter = Math.max(freshAfter, marker.resetsAt * 1000 + 5 * MINUTE);
  if (!busy && transcriptStat?.isFile()) freshAfter = now;
  if (hasProject && stats.read(sessionDir)?.isDirectory()) {
    at = Math.max(at, newestFile(path.join(sessionDir, 'subagents'), '', freshAfter, stats),
      newestFile(path.join(sessionDir, 'tool-results'), '', freshAfter, stats));
  }
  for (const bucket of buckets) {
    if (!stats.remaining) break;
    const dir = path.join(bucket, session.sessionId);
    if (stats.read(dir)?.isDirectory()) at = Math.max(at, newestFile(path.join(dir, 'tasks'), '.output', freshAfter, stats));
  }
  if (!busy && transcriptStat?.isFile() && now - at <= 24 * 60 * MINUTE) marker = readMarker();
  return { at, marker };
}

export function liveness(record, starts, domain) {
  if (record.pidDomain !== domain) return 'foreign pid domain';
  if (!filetime(record.procStart)) return 'missing or invalid process start';
  const actual = starts.get(record.pid);
  if (!filetime(actual)) return 'process start unavailable';
  const delta = BigInt(actual) - BigInt(record.procStart);
  return delta < -20_000_000n || delta > 20_000_000n ? 'process start mismatch' : null;
}

// One PowerShell process returns { starts, tasks }; a part that failed is null.
export async function lookupWindows(pids, names = TASK_NAMES, run = powershell) {
  pids = [...new Set(pids)].filter((pid) => Number.isSafeInteger(pid) && pid > 0 && pid <= 0xffffffff);
  const processScript = pids.length ? `
try {
  $starts = @(Get-Process -Id ${pids.join(',')} -ErrorAction SilentlyContinue -ErrorVariable processErrors | ForEach-Object {
    try { [pscustomobject]@{ pid = $_.Id; start = [string]($_.StartTime.ToFileTimeUtc()) } } catch {}
  })
  if ($processErrors | Where-Object { $_.FullyQualifiedErrorId -notlike 'NoProcessFoundForGivenId,*' }) { $starts = $null }
} catch { $starts = $null }` : '';
  const taskScript = names.length ? `
try {
  $tasks = @(Get-ScheduledTask -TaskName ${names.map(psLiteral).join(',')} -ErrorAction SilentlyContinue -ErrorVariable taskErrors | ForEach-Object {
    $info = $_ | Get-ScheduledTaskInfo -ErrorAction Stop
    [pscustomobject]@{
      name = $_.TaskName; state = [string]$_.State
      lastRunTime = if ($info.LastRunTime.Year -gt 1999) { $info.LastRunTime.ToUniversalTime().ToString('o') } else { $null }
      lastTaskResult = $info.LastTaskResult
    }
  })
  if ($taskErrors | Where-Object { $_.FullyQualifiedErrorId -notlike 'CmdletizationQuery_NotFound_TaskName,*' }) { $tasks = $null }
} catch { $tasks = $null }` : '';
  const output = await run(`
$ErrorActionPreference = 'Stop'
$starts = @()
$tasks = @()
${processScript}
${taskScript}
ConvertTo-Json -InputObject @{ starts = $starts; tasks = $tasks } -Compress`);
  const payload = JSON.parse(output);
  const starts = Array.isArray(payload?.starts) ? new Map(payload.starts
    .filter((row) => pids.includes(row?.pid) && filetime(row.start)).map((row) => [row.pid, row.start])) : null;
  const tasks = Array.isArray(payload?.tasks) ? payload.tasks.filter((row) => names.includes(row?.name)) : null;
  return { starts, tasks };
}

export async function dockerStatus(run = command) {
  const output = await run('docker', ['ps', '-a', '--filter', 'name=^fj-hub$', '--format', '{{.Names}}|{{.Status}}']);
  const status = output.split(/\r?\n/u).find((line) => line.startsWith('fj-hub|'))?.slice(7);
  if (/^(Exited|Stopped)(\s|$)/iu.test(status ?? '')) return 'stopped';
  if (/^Up(\s|$)/iu.test(status ?? '')) return 'running';
  return status ? 'present' : 'missing';
}

function getJobs(url, token) {
  return new Promise((resolve, reject) => {
    const request = get(url, {
      agent: false, headers: { Authorization: `Bearer ${token}` }, signal: AbortSignal.timeout(3000),
    }, (response) => {
      response.on('error', reject);
      if (response.statusCode !== 200) {
        resolve(null);
        response.destroy();
        return;
      }
      response.setEncoding('utf8');
      let body = '';
      let bytes = 0;
      response.on('data', (chunk) => {
        bytes += Buffer.byteLength(chunk);
        if (bytes > 1024 * 1024) request.destroy(new Error('Hub response too large'));
        else body += chunk;
      });
      response.on('end', () => resolve(body));
    });
    request.on('error', reject);
  });
}

export async function checkHub({ hubUrl, hubTokenFile }, now) {
  try {
    const url = URL.parse(hubUrl);
    if (url?.protocol !== 'http:' || url.hostname !== '127.0.0.1' || url.username || url.password) {
      return { status: 'unknown', jobs: [] };
    }
    const token = fs.readFileSync(hubTokenFile, 'utf8').trim();
    if (!token) return { status: 'unknown', jobs: [] };
    const body = await getJobs(new URL('/api/jobs?limit=100', url), token);
    const { items, total } = JSON.parse(body) ?? {};
    if (!Array.isArray(items)) return { status: 'unknown', jobs: [] };
    const jobs = new Map();
    for (const job of items.slice(0, 100)) {
      if (!job || !['string', 'number'].includes(typeof job.id) || typeof job.status !== 'string' ||
          job.owner === 'probe' || terminal.has(job.status.toLowerCase())) continue;
      const id = String(job.id);
      if (id.includes(token)) continue;
      const start = job.started || job.created;
      const deadline = (start + job.timeout + 300) * 1000;
      const known = Number.isFinite(start) && Number.isFinite(job.timeout) && timestamp(deadline) > 0;
      jobs.set(id, {
        id, deadline: known ? deadline : null, stalled: known && now > deadline,
        owner: job.owner, remoteId: job.remote_id,
      });
    }
    return { status: 'ok', jobs: [...jobs.values()], total: Number.isFinite(total) ? total : items.length };
  } catch {
    return { status: 'unknown', jobs: [] };
  }
}
