import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';
import { scopeItems, parseTarget, checkReleaseScope, DELEGATION_IDS } from './check-release-scope.mjs';
import { groupItems, checkFeatureGroups } from './check-feature-groups.mjs';
import { blCommits, expandIdRanges, git } from '../requirements/lib/sources.mjs';
import { loadHaystack } from '../requirements/proto-coverage.mjs';

const titleNames = (subject, id) => (expandIdRanges(subject).match(/\bBL-(?:[A-Z]+-)?\d+[a-z]?(?:\.\d+)?\b/g) ?? []).includes(id);

const clean = s => String(s ?? '').replace(/\s+/g, ' ').trim();
const cell = s => clean(s).replace(/\|/g, '\\|');
const order = (a, b) => a < b ? -1 : a > b ? 1 : 0;

// Commit lists have the same shape as blCommits; runner is injectable for offline tests.
export function rcStatus({ backlogText, scope, target, ref = 'origin/develop', refSha = '', now, slotAt = null, commits, runChecks = false, exe = '', runner = runCheck, markerScan = scanMarkers, preflight = false, baseText = null }) {
  const lines = backlogText.split(/\r?\n/);
  const entries = Object.entries(scope).filter(([k]) => /^rc\.\d+$/.test(k));
  const scoped = new Map();
  for (const [key, value] of entries) for (const item of value.items ?? []) {
    if (!scoped.has(item.id)) scoped.set(item.id, []);
    scoped.get(item.id).push({ ...item, rc: Number(key.slice(3)) });
  }
  const baseItems = new Map((baseText === null ? [] : scopeItems(baseText)).map(x => [x.id, x]));
  const items = [], untagged = [], seen = new Set(), preflightOnly = new Set(), originalBlockers = new Set();
  for (const it of scopeItems(backlogText)) {
    if (seen.has(it.id)) continue;
    seen.add(it.id);
    let body = lines[it.line - 1];
    for (let i = it.line; i < lines.length && /^\s+\S/.test(lines[i]); i++) body += ' ' + lines[i].trim();
    const title = clean(body.replace(/^\s*- \[[ xX~]\] \*{0,2}[^\s*]+\*{0,2}\s*/, '').replace(/^\[[^\]]*\]\s*/, '').split(/\s*;\s*(?:Merged|Moved|Dropped|Owner-ack|Test):/)[0]);
    const records = scoped.get(it.id) ?? [];
    const approved = records.some(x => x.approvedRef);
    if (it.rc === null && !it.merged && !it.dropped) {
      const why = [approved && 'approvedRef', clean(it.ownerAck) && 'Owner-ack', it.ownerAsk && 'owner ask'].filter(Boolean);
      if (why.length) untagged.push({ id: it.id, title, why: why.join(', ') });
    }
    const relevant = records.filter(x => x.rc <= target).sort((a, b) => a.rc - b.rc);
    const previousPromises = [...body.matchAll(/\bMoved:\s*rc\.(\d+)\s*->\s*rc\.\d+/gi)].some(m => Number(m[1]) <= target);
    const prior = baseItems.get(it.id);
    const promisedBefore = prior && prior.rc !== null && prior.rc <= target && !prior.merged;
    const normallyExcluded = it.rc === null || (it.rc > target && !relevant.length && !previousPromises);
    if (normallyExcluded && !(preflight && promisedBefore)) continue;
    if (normallyExcluded) preflightOnly.add(it.id);
    const record = relevant[0];
    if (it.must || it.ownerAsk || relevant.length) originalBlockers.add(it.id);
    const cls = it.must || it.ownerAsk || prior?.must || prior?.ownerAsk || relevant.length ? 'Blocker' : 'Target';
    const moved = it.rc !== null && it.rc > target && it.moved && new RegExp(`Moved:\\s*rc\\.\\d+\\s*->\\s*rc\\.${it.rc}(?!\\d)`, 'i').test(body);
    const state = it.merged ? 'merged' : it.dropped ? 'dropped' : moved ? 'moved' : 'open';
    const commit = (commits(it.id) ?? []).find(c => c.code > 0 && titleNames(c.subject, it.id));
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
  const result = { target, ref, refSha, generated: now, counts, items, untagged, blockersWithoutCommit: items.filter(x => x.class === 'Blocker' && x.state === 'open' && !x.commit && !preflightOnly.has(x.id) && originalBlockers.has(x.id)).map(x => x.id), failedChecks: items.filter(x => x.checkResult === 'fail' || x.markerResult === 'fail').map(x => x.id) };
  if (preflight) result.preflight = buildPreflight({ backlogText, baseText, scope, target, items, untagged, now });
  return preflight ? { preflight: result.preflight, ...result } : result;
}

export function buildPreflight({ backlogText, baseText, scope, target, items, untagged, now }) {
  const approvals = [], current = new Map(scopeItems(backlogText).map(x => [x.id, x]));
  const previous = new Map((baseText === null ? [] : scopeItems(baseText)).map(x => [x.id, x]));
  const lines = backlogText.split(/\r?\n/);
  const add = (id, kind, line, where) => approvals.push({ id, kind, line, where });
  const scopeBlockers = new Set(Object.values(scope ?? {}).flatMap(v => [...(v?.items ?? []), ...(v?.deferrals ?? [])]).filter(x => x?.blocker === true).map(x => x.id));
  for (const item of items) {
    const it = current.get(item.id), old = previous.get(item.id);
    let body = lines[it.line - 1];
    for (let i = it.line; i < lines.length && /^\s+\S/.test(lines[i]); i++) body += ' ' + lines[i].trim();
    const moves = [...body.matchAll(/\bMoved:\s*rc\.(\d+)\s*->\s*rc\.(\d+)/gi)], last = moves.at(-1);
    const ack = /\d{4}-\d{2}-\d{2}/.test(it.ownerAck);
    // docs/releases/SCHEDULING-AUTHORITY.md: a move under the owner's delegation needs no Owner-ack unless the item is a designated
    // blocker, and a repeat deferral is a flag (REPEAT-DEFER, the "Moved twice" list), never an approval. Same rule as check-release-scope.
    const delegated = DELEGATION_IDS.has(it.ownerDelegation) && !it.blocker && !old?.blocker && !scopeBlockers.has(it.id);
    if (!it.merged && !it.dropped && !delegated && (item.state === 'moved' || (old && old.rc !== null && old.rc <= target && (it.rc === null || it.rc > target))) && (it.must || it.ownerAsk || old?.must || old?.ownerAsk) && !ack)
      add(it.id, 'move', `Owner-ack: YYYY-MM-DD for ${it.id} moved rc.${last?.[1] ?? old?.rc ?? target} -> rc.${last?.[2] ?? it.rc}`, `docs/BACKLOG.md:${it.line}`);
    if (!it.merged && item.movedTwice && !delegated)
      add(it.id, 'moved twice', `Owner-ack: YYYY-MM-DD for ${it.id} moved rc.${last?.[1] ?? '?'} -> rc.${last?.[2] ?? '?'}`, `docs/BACKLOG.md:${it.line} (owner decision on repeated move)`);
    if (!it.merged && it.dropped && (it.must || it.ownerAsk || old?.must || old?.ownerAsk) && !ack)
      add(it.id, 'drop', `Owner-ack: YYYY-MM-DD for ${it.id} dropped from rc.${old?.rc ?? it.rc ?? target}`, `docs/BACKLOG.md:${it.line}`);
  }
  for (const [key, value] of Object.entries(scope)) {
    if (!/^rc\.\d+$/.test(key) || Number(key.slice(3)) > target) continue;
    for (const it of value.items ?? []) if (!/^cmsg_[A-Za-z0-9]+$/.test(it.approvedRef ?? ''))
      add(it.id, 'approval reference', `approvedRef: cmsg_<owner-message-id> for ${it.id}`, `docs/requirements/rc-scope.json ${key} item ${it.id} (approvedRef)`);
  }
  for (const it of untagged) if (current.get(it.id)?.ownerAsk) add(it.id, 'untagged', `Owner decision: ${it.id} -> rc.<N>`, `docs/BACKLOG.md item ${it.id} (add [rc.N]); docs/requirements/rc-scope.json rc.N`);
  approvals.sort((a,b) => order(a.id,b.id) || order(a.kind,b.kind) || order(a.where,b.where));
  const groups = groupItems(backlogText);
  const memberships = items.map(it => {
    const member = groups.find(g => g.id === it.id);
    return { id: it.id, group: member?.group ?? null, members: member ? groups.filter(g => g.group === member.group && g.id !== it.id).map(g => ({ id:g.id, state:g.state })).sort((a,b) => order(a.id,b.id)) : [] };
  }).sort((a,b) => order(a.id,b.id));
  const dependencies = items.flatMap(item => {
    const it = current.get(item.id); let body = lines[it.line - 1];
    for (let i = it.line; i < lines.length && /^\s+\S/.test(lines[i]); i++) body += ' ' + lines[i].trim();
    return [...body.matchAll(/\bDepends on:\s*([^.;]+)/gi)].map(m => ({ id:item.id, text:clean(m[1]) }));
  }).sort((a,b) => order(a.id,b.id) || order(a.text,b.text));
  const featureGroups = checkFeatureGroups({ backlogText, today: now?.slice(0,10) }).errors.sort(order);
  const mandatory = items.filter(x => x.class === 'Blocker' && x.state !== 'merged').map(x => ({ id:x.id, state:x.state, commit:x.commit }));
  const scopeConstraints = checkReleaseScope({ backlogText, baseText, target }).errors;
  for (const [key, value] of Object.entries(scope)) if (/^rc\.\d+$/.test(key) && Number(key.slice(3)) <= target)
    for (const it of value.items ?? []) if (!current.has(it.id)) scopeConstraints.push(`${it.id} is in ${key} scope but absent from the backlog; its state cannot be determined`);
  scopeConstraints.sort(order);
  return { approvals, memberships, dependencies, featureGroups, mandatory, scopeConstraints };
}

// What sets the exit code, first: the slot shows only the first lines of this output as its reason.
export function exitLines(r) {
  return [`Blockers without a commit: ${r.blockersWithoutCommit.join(', ') || 'none'}`, `Failed checks: ${r.failedChecks.join(', ') || 'none'}`];
}
export function preflightLines(r) {
  const p = r.preflight; if (!p) return [];
  return ['## Preflight approvals', ...(p.approvals.length ? p.approvals.map((a,i) => `${i+1}. ${a.id} (${a.kind}): ${a.line} ? ${a.where}`) : ['- none']), '', '## Preflight constraints', 'Mandatory commitments:', ...(p.mandatory.length ? p.mandatory.map(x => `- ${x.id}: ${x.state}; implementing commit: ${x.commit ? `${x.commit.sha} ${x.commit.subject}` : 'none'}`) : ['- none']), 'Release groups:', ...(p.memberships.length ? p.memberships.map(x => `- ${x.id}: ${x.group ?? 'no group'}; other members: ${x.members.map(m => `${m.id} (${m.state})`).join(', ') || 'none'}`) : ['- none']), 'Declared dependencies:', ...(p.dependencies.length ? p.dependencies.map(x => `- ${x.id}: ${x.text}`) : ['- none']), 'Feature group findings (flag and announcement evidence not checked):', ...(p.featureGroups.length ? p.featureGroups.map(x => `- ${x}`) : ['- none']), 'Release scope findings:', ...(p.scopeConstraints.length ? p.scopeConstraints.map(x => `- ${x}`) : ['- none'])];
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

export function validateChecks(options) {
  try { return collectChecks(options); }
  catch (error) { return { results: [], exitCode: 2, error }; }
}
function collectChecks({ base, head = 'HEAD', exe, gitReader = git, commitReader = blCommits, runner = runCheck }) {
  if (!base || !head || !exe) throw Error('--validate-checks needs --base and --exe');
  const file = 'docs/requirements/rc-scope.json';
  gitReader('rev-parse', '--verify', `${base}^{commit}`);
  gitReader('rev-parse', '--verify', `${head}^{commit}`);
  const readScope = text => {
    const scope = JSON.parse(text);
    if (!scope || typeof scope !== 'object' || Array.isArray(scope)) throw Error('invalid scope file');
    const items = new Map();
    for (const [key, value] of Object.entries(scope)) if (/^rc\.\d+$/.test(key)) {
      if (!value || !Array.isArray(value.items)) throw Error(`invalid scope ${key}`);
      for (const item of value.items) {
        if (!item || typeof item.id !== 'string' || !item.id) throw Error(`invalid item in ${key}`);
        if (items.has(item.id) && JSON.stringify(items.get(item.id).check) !== JSON.stringify(item.check)) throw Error(`conflicting checks for ${item.id}`);
        items.set(item.id, item);
      }
    }
    return items;
  };
  const oldItems = gitReader('ls-tree', '--name-only', base, '--', file).trim()
    ? readScope(gitReader('show', `${base}:${file}`)) : new Map();
  const items = readScope(gitReader('show', `${head}:${file}`));
  const commits = commitReader(`${base}..${head}`, new Map());
  const results = [];
  for (const [id, item] of [...items].sort(([a], [b]) => order(a, b))) {
    const changed = JSON.stringify(item.check) !== JSON.stringify(oldItems.get(id)?.check);
    const delivered = (commits.get(id) ?? []).some(c => c.code > 0 && titleNames(c.subject, id));
    const itemChangedWithoutCheck = !item.check && JSON.stringify(item) !== JSON.stringify(oldItems.get(id));
    if (!changed && !delivered && !itemChangedWithoutCheck) continue;
    const check = item.check;
    const checkText = check ? `${check.kind} ${check.spec ?? check.name ?? (Array.isArray(check.args) ? check.args.join(' ') : '')}`.trim() : '';
    const status = !check ? 'NO-CHECK' : runner(check, exe) ? 'PASS' : 'FAIL';
    results.push({ id, status, checkText });
  }
  return { results, exitCode: results.some(x => x.status === 'FAIL') ? 1 : 0 };
}
const untaggedLines = r => r.untagged.length ? r.untagged.map(x => `- ${x.id}: ${x.title} — ${x.why}`) : ['- none'];
export function summary(r) {
  return [...preflightLines(r), ...(r.preflight ? [''] : []), `### RC ${r.target} status`, `Blocker: ${r.counts.Blocker}; Target: ${r.counts.Target}`, `Blockers without a commit: ${r.blockersWithoutCommit.join(', ') || 'none'}`, 'At risk:', ...(r.items.filter(x => x.atRisk).map(x => `- ${x.id}: ${x.atRisk}`)), ...(!r.items.some(x => x.atRisk) ? ['- none'] : []), 'Untagged commitments:', ...untaggedLines(r)].join('\n') + '\n';
}
export function markdown(r) {
  const rows = r.items.map(x => `| ${cell(x.id)} | ${cell(x.title)} | ${x.class} | ${x.state} | ${cell(x.commit ? `${x.commit.sha} ${x.commit.subject}` : 'none')} | ${cell(x.evidence.join('; '))}${x.markerResult ? ` (${x.markerResult})` : ''} | ${cell(x.check)}${x.checkResult ? ` (${x.checkResult})` : ''} | ${x.movedTwice ? 'moved-twice' : ''}${x.ownerAck ? ` Owner-ack: ${x.ownerAck}` : ''} ${cell(x.atRisk ?? '')} |`);
  return [...preflightLines(r), ...(r.preflight ? [''] : []), `# RC ${r.target} status`, `Ref: ${r.ref} (${r.refSha}); generated: ${r.generated}`, `Blocker: ${r.counts.Blocker}; Target: ${r.counts.Target}`, '', '| ID | Title | Class | State | Implementing commit | Evidence | Check | Notes |', '| --- | --- | --- | --- | --- | --- | --- | --- |', ...rows, '', '## Moved twice (for the morning list)', ...(r.items.filter(x => x.movedTwice).map(x => `- ${x.id}`)), ...(!r.items.some(x => x.movedTwice) ? ['- none'] : []), '', '## Untagged commitments', ...untaggedLines(r), ''].join('\n');
}
function main() {
  try {
    const args = process.argv.slice(2), opts = {}, flags = new Set(['--json', '--summary', '--run-checks', '--preflight', '--validate-checks']);
    for (let i = 0; i < args.length; i++) {
      const k = args[i];
      if (flags.has(k)) { opts[k] = true; continue; }
      if (!['--target','--ref','--backlog','--scope','--slot-at','--now','--write','--exe','--files-from-ref','--base-ref','--base-backlog','--base','--head'].includes(k)) throw Error(`unknown option ${k}`);
      if (k === '--write' && (!args[i+1] || args[i+1].startsWith('--'))) { opts[k] = 'docs/releases/RC-STATUS.md'; continue; }
      if (!args[i+1] || args[i+1].startsWith('--')) throw Error(`${k} needs a value`);
      opts[k] = args[++i];
    }
    if (opts['--validate-checks']) {
      if (!opts['--base'] || !opts['--exe'] || !fs.statSync(opts['--exe']).isFile()) throw Error('--validate-checks needs --base and a readable --exe');
      const result = validateChecks({ base: opts['--base'], head: opts['--head'] || 'HEAD', exe: opts['--exe'] });
      if (result.error) throw result.error;
      for (const item of result.results) console.log(`${item.status} ${item.id}${item.checkText ? ` ${item.checkText}` : ''}`);
      process.exitCode = result.exitCode;
      return;
    }
    if (opts['--base'] || opts['--head']) throw Error('--base and --head require --validate-checks');
    const target = parseTarget(opts['--target']); if (!target) throw Error('--target <N> is required');
    const ref = opts['--ref'] || 'origin/develop', now = opts['--now'] || new Date().toISOString(), slotAt = opts['--slot-at'];
    if (!Number.isFinite(Date.parse(now)) || (slotAt && !Number.isFinite(Date.parse(slotAt)))) throw Error('invalid time');
    if (opts['--run-checks'] && (!opts['--exe'] || !fs.statSync(opts['--exe']).isFile())) throw Error('--run-checks needs a readable --exe');
    const refSha = git('rev-parse', '--verify', `${ref}^{commit}`).trim();
    const read = (file) => opts['--files-from-ref'] ? git('show', `${opts['--files-from-ref']}:${file}`) : fs.readFileSync(file, 'utf8');
    const backlogText = read(opts['--backlog'] || 'docs/BACKLOG.md'), scope = JSON.parse(read(opts['--scope'] || 'docs/requirements/rc-scope.json'));
    if (!scope || typeof scope !== 'object' || Array.isArray(scope)) throw Error('invalid scope file');
    for (const [key, value] of Object.entries(scope)) if (/^rc\.\d+$/.test(key) && (!value || !Array.isArray(value.items))) throw Error(`invalid scope ${key}`);
    if (opts['--base-ref'] && opts['--base-backlog']) throw Error('use --base-ref or --base-backlog, not both');
    const baseText = opts['--base-ref'] ? git('show', `${opts['--base-ref']}:docs/BACKLOG.md`) : opts['--base-backlog'] ? fs.readFileSync(opts['--base-backlog'], 'utf8') : null;
    const commitMap = blCommits(ref, new Map());
    const r = rcStatus({ backlogText, scope, target, ref, refSha, now, slotAt, commits: id => commitMap.get(id), runChecks: opts['--run-checks'], exe: opts['--exe'], preflight: opts['--preflight'], baseText });
    if (opts['--write']) { fs.mkdirSync(path.dirname(opts['--write']), { recursive: true }); fs.writeFileSync(opts['--write'], markdown(r)); }
    if (opts['--json']) console.log(JSON.stringify(r, null, 2)); else if (opts['--summary']) process.stdout.write(summary(r)); else if (opts['--preflight']) process.stdout.write([...exitLines(r), ...preflightLines(r)].join('\n') + '\n'); else console.log(`Blockers without a commit: ${r.blockersWithoutCommit.join(', ') || 'none'}\nFailed checks: ${r.failedChecks.join(', ') || 'none'}`);
    if (r.blockersWithoutCommit.length || r.failedChecks.length) process.exitCode = 1;
  } catch (e) { console.error(`rc-status: cannot judge: ${clean(e.stderr || e.message || e)}`); process.exitCode = 2; }
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
