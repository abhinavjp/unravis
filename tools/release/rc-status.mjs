import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';
import { scopeItems, parseTarget } from './check-release-scope.mjs';
import { blCommits, git } from '../requirements/lib/sources.mjs';
import { loadHaystack } from '../requirements/proto-coverage.mjs';

const clean = s => String(s ?? '').replace(/\s+/g, ' ').trim();
const cell = s => clean(s).replace(/\|/g, '\\|');
const order = (a, b) => a < b ? -1 : a > b ? 1 : 0;

// Commit lists have the same shape as blCommits; runner is injectable for offline tests.
export function rcStatus({ backlogText, scope, target, ref = 'origin/develop', refSha = '', now, slotAt = null, commits, runChecks = false, exe = '', runner = runCheck, markerScan = scanMarkers }) {
  const lines = backlogText.split(/\r?\n/);
  const entries = Object.entries(scope).filter(([k]) => /^rc\.\d+$/.test(k));
  const scoped = new Map();
  for (const [key, value] of entries) for (const item of value.items ?? []) {
    if (!scoped.has(item.id)) scoped.set(item.id, []);
    scoped.get(item.id).push({ ...item, rc: Number(key.slice(3)) });
  }
  const items = [], untagged = [], seen = new Set();
  for (const it of scopeItems(backlogText)) {
    if (seen.has(it.id)) continue;
    seen.add(it.id);
    let body = lines[it.line - 1];
    for (let i = it.line; i < lines.length && /^\s+\S/.test(lines[i]); i++) body += ' ' + lines[i].trim();
    const title = clean(body.replace(/^\s*- \[[ xX~]\] \*{0,2}[^\s*]+\*{0,2}\s*/, '').replace(/^\[[^\]]*\]\s*/, '').split(/\s*;\s*(?:Merged|Moved|Dropped|Owner-ack|Test):/)[0]);
    const records = scoped.get(it.id) ?? [];
    const approved = records.some(x => x.approvedRef);
    if (it.rc === null && !it.merged && !it.dropped) {
      const why = [approved && 'approvedRef', it.ownerAck && 'Owner-ack', /owner (ask|request|decision|order|rule|wish)|nachi (said|asked)|approved/i.test(body) && 'owner ask or approved wording'].filter(Boolean);
      if (why.length) untagged.push({ id: it.id, title, why: why.join(', ') });
    }
    const relevant = records.filter(x => x.rc <= target).sort((a, b) => a.rc - b.rc);
    const previousPromises = [...body.matchAll(/\bMoved:\s*rc\.(\d+)\s*->\s*rc\.\d+/gi)].some(m => Number(m[1]) <= target);
    if (it.rc === null || (!(it.rc <= target) && !relevant.length && !previousPromises)) continue;
    const record = relevant[0];
    const cls = it.must || it.ownerAsk || relevant.length ? 'Blocker' : 'Target';
    const moved = it.rc !== null && it.rc > target && it.moved && new RegExp(`Moved:\\s*rc\\.\\d+\\s*->\\s*rc\\.${it.rc}(?!\\d)`, 'i').test(body);
    const state = it.merged ? 'merged' : it.dropped ? 'dropped' : moved ? 'moved' : 'open';
    const commit = (commits(it.id) ?? []).find(c => c.code > 0 && (c.subject.match(/\bBL-(?:[A-Z]+-)?\d+[a-z]?(?:\.\d+)?\b/g) ?? []).includes(it.id));
    const test = /(?:^|[\s;(])Test:\s*([^;]+)/i.exec(body)?.[1]?.trim();
    const evidence = [...(record?.markers ?? []), ...(test ? [test] : [])];
    const check = record?.check;
    let checkText = record ? 'check: markers only (fallback)' : 'none', checkResult = null;
    const markerResult = runChecks && record?.markers?.length ? (markerScan(record.markers, exe) ? 'pass' : 'fail') : null;
    if (check) {
      const targetText = check.spec ?? check.name ?? (Array.isArray(check.args) ? check.args.join(' ') : '');
      checkText = `check: ${check.kind} ${targetText}`.trim();
      if (runChecks) checkResult = runner(check, exe) ? 'pass' : 'fail';
    }
    const atRisk = state === 'open' && !commit && slotAt && new Date(slotAt).getTime() - new Date(now).getTime() <= 86400000
      ? `no commit on ${ref} names ${it.id} and changes product code; slot at ${slotAt}` : null;
    items.push({ id: it.id, title, class: cls, state, commit: commit ? { sha: commit.sha.slice(0, 7), subject: commit.subject } : null,
      evidence: evidence.length ? evidence : ['none'], markerResult, check: checkText, checkResult, movedTwice: (body.match(/\bMoved:/gi) ?? []).length >= 2,
      ownerAck: cls === 'Blocker' && state === 'moved' ? (/\d{4}-\d{2}-\d{2}/.exec(it.ownerAck)?.[0] ?? 'MISSING') : null, atRisk });
  }
  items.sort((a, b) => order(a.class === 'Blocker' ? 0 : 1, b.class === 'Blocker' ? 0 : 1) || order(a.id, b.id));
  untagged.sort((a, b) => order(a.id, b.id));
  const counts = { Blocker: items.filter(x => x.class === 'Blocker').length, Target: items.filter(x => x.class === 'Target').length };
  return { target, ref, refSha, generated: now, counts, items, untagged, blockersWithoutCommit: items.filter(x => x.class === 'Blocker' && x.state === 'open' && !x.commit).map(x => x.id), failedChecks: items.filter(x => x.checkResult === 'fail' || x.markerResult === 'fail').map(x => x.id) };
}

export function scanMarkers(markers, exe) {
  const hay = loadHaystack(exe);
  return markers.every(m => hay.includes(m.toLowerCase().replace(/\s+/g, ' ')));
}
export function runCheck(check, exe) {
  let command, args, cwd, env = { ...process.env };
  if (check.kind === 'e2e' && typeof check.spec === 'string') { command = process.execPath; cwd = path.resolve('tools/e2e'); try { args = [createRequire(path.join(cwd, 'package.json')).resolve('@playwright/test/cli'), 'test', path.resolve(check.spec)]; } catch { return false; } env.UNRAVIS_EXE = path.resolve(exe); }
  else if (check.kind === 'go-test' && typeof check.name === 'string' && typeof check.pkg === 'string') { command = 'go'; args = ['test', '-run', check.name, check.pkg]; env.GOTOOLCHAIN = 'local'; }
  else if (check.kind === 'cli' && Array.isArray(check.args) && check.args.every(x => typeof x === 'string')) { command = exe; args = check.args; }
  else return false;
  const r = spawnSync(command, args, { encoding: 'utf8', env, cwd, timeout: 120000, windowsHide: true, shell: false });
  return r.status === 0 && (!check.expect || (String(r.stdout) + String(r.stderr)).includes(check.expect));
}

const untaggedLines = r => r.untagged.length ? r.untagged.map(x => `- ${x.id}: ${x.title} — ${x.why}`) : ['- none'];
export function summary(r) {
  return [`### RC ${r.target} status`, `Blocker: ${r.counts.Blocker}; Target: ${r.counts.Target}`, `Blockers without a commit: ${r.blockersWithoutCommit.join(', ') || 'none'}`, 'At risk:', ...(r.items.filter(x => x.atRisk).map(x => `- ${x.id}: ${x.atRisk}`)), ...(!r.items.some(x => x.atRisk) ? ['- none'] : []), 'Untagged commitments:', ...untaggedLines(r)].join('\n') + '\n';
}
export function markdown(r) {
  const rows = r.items.map(x => `| ${cell(x.id)} | ${cell(x.title)} | ${x.class} | ${x.state} | ${cell(x.commit ? `${x.commit.sha} ${x.commit.subject}` : 'none')} | ${cell(x.evidence.join('; '))}${x.markerResult ? ` (${x.markerResult})` : ''} | ${cell(x.check)}${x.checkResult ? ` (${x.checkResult})` : ''} | ${x.movedTwice ? 'moved-twice' : ''}${x.ownerAck ? ` Owner-ack: ${x.ownerAck}` : ''} ${cell(x.atRisk ?? '')} |`);
  return [`# RC ${r.target} status`, `Ref: ${r.ref} (${r.refSha}); generated: ${r.generated}`, `Blocker: ${r.counts.Blocker}; Target: ${r.counts.Target}`, '', '| ID | Title | Class | State | Implementing commit | Evidence | Check | Notes |', '| --- | --- | --- | --- | --- | --- | --- | --- |', ...rows, '', '## Moved twice (for the morning list)', ...(r.items.filter(x => x.movedTwice).map(x => `- ${x.id}`)), ...(!r.items.some(x => x.movedTwice) ? ['- none'] : []), '', '## Untagged commitments', ...untaggedLines(r), ''].join('\n');
}
function main() {
  try {
    const args = process.argv.slice(2), opts = {}, flags = new Set(['--json', '--summary', '--run-checks']);
    for (let i = 0; i < args.length; i++) {
      const k = args[i];
      if (flags.has(k)) { opts[k] = true; continue; }
      if (!['--target','--ref','--backlog','--scope','--slot-at','--now','--write','--exe','--files-from-ref'].includes(k)) throw Error(`unknown option ${k}`);
      if (k === '--write' && (!args[i+1] || args[i+1].startsWith('--'))) { opts[k] = 'docs/releases/RC-STATUS.md'; continue; }
      if (!args[i+1] || args[i+1].startsWith('--')) throw Error(`${k} needs a value`);
      opts[k] = args[++i];
    }
    const target = parseTarget(opts['--target']); if (!target) throw Error('--target <N> is required');
    const ref = opts['--ref'] || 'origin/develop', now = opts['--now'] || new Date().toISOString(), slotAt = opts['--slot-at'];
    if (!Number.isFinite(Date.parse(now)) || (slotAt && !Number.isFinite(Date.parse(slotAt)))) throw Error('invalid time');
    if (opts['--run-checks'] && (!opts['--exe'] || !fs.statSync(opts['--exe']).isFile())) throw Error('--run-checks needs a readable --exe');
    const refSha = git('rev-parse', '--verify', `${ref}^{commit}`).trim();
    const read = (file) => opts['--files-from-ref'] ? git('show', `${opts['--files-from-ref']}:${file}`) : fs.readFileSync(file, 'utf8');
    const backlogText = read(opts['--backlog'] || 'docs/BACKLOG.md'), scope = JSON.parse(read(opts['--scope'] || 'docs/requirements/rc-scope.json'));
    if (!scope || typeof scope !== 'object' || Array.isArray(scope)) throw Error('invalid scope file');
    for (const [key, value] of Object.entries(scope)) if (/^rc\.\d+$/.test(key) && (!value || !Array.isArray(value.items))) throw Error(`invalid scope ${key}`);
    const commitMap = blCommits(ref, new Map());
    const r = rcStatus({ backlogText, scope, target, ref, refSha, now, slotAt, commits: id => commitMap.get(id), runChecks: opts['--run-checks'], exe: opts['--exe'] });
    if (opts['--write']) { fs.mkdirSync(path.dirname(opts['--write']), { recursive: true }); fs.writeFileSync(opts['--write'], markdown(r)); }
    if (opts['--json']) console.log(JSON.stringify(r, null, 2)); else if (opts['--summary']) process.stdout.write(summary(r)); else console.log(`Blockers without a commit: ${r.blockersWithoutCommit.join(', ') || 'none'}\nFailed checks: ${r.failedChecks.join(', ') || 'none'}`);
    if (r.blockersWithoutCommit.length || r.failedChecks.length) process.exitCode = 1;
  } catch (e) { console.error(`rc-status: cannot judge: ${clean(e.stderr || e.message || e)}`); process.exitCode = 2; }
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
