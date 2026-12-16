#!/usr/bin/env node
// Early-warning release scope status: runs the promotion scope + requirements chain gates
// continuously on develop and adds git evidence & repeat-deferral checks.
//   node tools/release/scope-status.mjs [--target N] [--now ISO] [--markers] [--json]
//   (exit 0 ok / warnings only, 1 hard problems, 2 usage or read errors)
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { NEXT_FIELD, parseRawBacklogItems } from './backlog-parser.mjs';
import { OWNER_DELEGATION_ID } from './check-release-scope.mjs';

const RC_TAG_RE = /^v(\d+)\.(\d+)\.(\d+)-rc\.(\d+)$/;

function defaultGit(args, cwd) {
  return execFileSync('git', args, {
    cwd,
    windowsHide: true,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  });
}

export function parseTargetArg(v) {
  const s = String(v ?? '').trim();
  const m = /^\d+$/.exec(s) || /^v?\d+\.\d+\.\d+-rc\.(\d+)$/.exec(s);
  if (!m) return null;
  const n = Number(m[1] ?? m[0]);
  return Number.isInteger(n) && n > 0 ? n : null;
}

export function defaultTargetFromTags(execGit = defaultGit, cwd = process.cwd()) {
  const out = execGit(['tag', '-l', 'v*-rc.*'], cwd);
  const parsed = out
    .split(/\r?\n/)
    .map((t) => t.trim())
    .filter(Boolean)
    .map((t) => {
      const m = RC_TAG_RE.exec(t);
      return m ? [Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])] : null;
    })
    .filter(Boolean)
    .sort((a, b) => a[0] - b[0] || a[1] - b[1] || a[2] - b[2] || a[3] - b[3]);
  if (!parsed.length) return null;
  return parsed[parsed.length - 1][3] + 1;
}

export function extractItemBodies(backlogText) {
  return new Map(parseRawBacklogItems(backlogText).map((it) => [it.line, it.body]));
}

export function extractMergedPrNumbers(body) {
  const re = new RegExp(`(?:^|[\\s;(])Merged:[ \\t]+(.*?)(?=;\\s*${NEXT_FIELD}:|$)`, 'gi');
  const nums = [];
  let m;
  while ((m = re.exec(body)) !== null) {
    const val = m[1];
    const prRe = /(?:PR\s*#?|#)(\d+)\b/gi;
    let pm;
    let found = false;
    while ((pm = prRe.exec(val)) !== null) {
      nums.push(pm[1]);
      found = true;
    }
    if (!found) {
      const bare = /^\s*(\d+)\s*$/.exec(val);
      if (bare) nums.push(bare[1]);
    }
  }
  return nums;
}

export function hasRepeatDefer(body) {
  const re = /(?:^|[\s;(])Moved:/gi;
  let count = 0;
  let lastIdx = -1;
  let m;
  while ((m = re.exec(body)) !== null) {
    count++;
    lastIdx = m.index;
  }
  if (count < 2) return false;
  const tail = body.slice(lastIdx);
  return !/\bOwner-ack:\s*\d{4}-\d{2}-\d{2}\b/i.test(tail);
}

function reasonOf(text) {
  const t = String(text || '').trim();
  const semi = t.indexOf(';');
  if (semi >= 0) return t.slice(semi + 1).trim().length >= 10;
  const arrow = t.indexOf('->');
  if (arrow >= 0) return t.slice(arrow + 2).replace(/^\s*(?:rc\.\d+|none)[\s:,.-]*/i, '').trim().length >= 10;
  return false;
}

function isValidMoved(it, isBlocker = false) {
  if (!it.moved) return false;
  if (!reasonOf(it.moved)) return false;
  if (isBlocker) {
    return /\d{4}-\d{2}-\d{2}/.test(it.ownerAck) && /\bcmsg_[A-Za-z0-9]+\b/.test(it.ownerAck);
  }
  if (it.must || it.ownerAsk) {
    if (/\d{4}-\d{2}-\d{2}/.test(it.ownerAck)) return true;
    return it.ownerDelegation === OWNER_DELEGATION_ID;
  }
  return true;
}

function getFirstParentSubjects(execGit, cwd) {
  try {
    return execGit(['log', '--first-parent', '--format=%s', 'HEAD'], cwd)
      .split(/\r?\n/)
      .filter(Boolean);
  } catch {
    return [];
  }
}

function findCommitForId(id, execGit, cwd) {
  const refs = ['HEAD'];
  try {
    execGit(['rev-parse', '--verify', '--quiet', 'origin/develop'], cwd);
    refs.push('origin/develop');
  } catch {
    // origin/develop may not exist in local/test repos
  }
  for (const ref of refs) {
    try {
      const sha = execGit(['log', '--format=%H', '-i', `--grep=${id}\\b`, '-n', '1', ref], cwd).trim();
      if (sha) return sha;
    } catch {
      // ignore unborn HEAD or missing ref
    }
  }
  return '';
}

function formatMarkdown(report) {
  const lines = [];
  const statusLabel = report.ok ? (report.warnings.length ? 'AT RISK (warnings only)' : 'OK') : 'FAILED';
  lines.push(`## Release scope status: rc.${report.target} — ${statusLabel}`);
  lines.push('');
  if (report.cutAt) {
    lines.push(`- Cut time: \`${report.cutAt}\` (${report.hoursToCut.toFixed(1)}h to cut from \`${report.now}\`)`);
  } else {
    lines.push(`- Cut time: not set in \`rc-scope.json\` (evaluated at \`${report.now}\`)`);
  }
  const c = report.counts;
  lines.push(
    `- Counts: DONE=${c.DONE}, MOVED=${c.MOVED}, IN-FLIGHT=${c['IN-FLIGHT']}, NOT-STARTED=${c['NOT-STARTED']}, FALSE-DONE=${c['FALSE-DONE']}, REPEAT-DEFER=${c['REPEAT-DEFER']}`,
  );
  lines.push('');
  lines.push('| id | class | state | evidence | why |');
  lines.push('| --- | --- | --- | --- | --- |');
  for (const row of report.items) {
    const esc = (s) => String(s || '').replace(/\|/g, '\\|').replace(/\r?\n/g, ' ');
    lines.push(`| ${esc(row.id)} | ${esc(row.class)} | ${esc(row.state)} | ${esc(row.evidence)} | ${esc(row.why)} |`);
  }
  if (report.hardProblems.length) {
    lines.push('');
    lines.push('### Hard problems');
    for (const p of report.hardProblems) lines.push(`- ${p}`);
  }
  if (report.warnings.length) {
    lines.push('');
    lines.push('### WARNINGS (AT RISK)');
    for (const w of report.warnings) lines.push(`- WARNING (AT RISK): ${w}`);
  }
  return lines.join('\n') + '\n';
}

export async function loadDefaultDeps() {
  const [{ checkReleaseScope, scopeItems }, { check: checkRequirements }, { scanMarkersInSources }] = await Promise.all([
    import('./check-release-scope.mjs'),
    import('../requirements/check.mjs'),
    import('../requirements/markers-sources.mjs'),
  ]);
  return { scopeItems, checkReleaseScope, checkRequirements, scanMarkersInSources, execGit: defaultGit };
}

export async function evaluateScopeStatus({
  target,
  now = new Date(),
  backlogPath = 'docs/BACKLOG.md',
  scopePath = 'docs/requirements/rc-scope.json',
  cwd = process.cwd(),
  deps = null,
  markers = false,
}) {
  const { scopeItems, checkReleaseScope, checkRequirements, scanMarkersInSources, execGit } = deps ?? (await loadDefaultDeps());
  const absBacklog = path.isAbsolute(backlogPath) ? backlogPath : path.join(cwd, backlogPath);
  const absScope = path.isAbsolute(scopePath) ? scopePath : path.join(cwd, scopePath);

  const backlogText = fs.readFileSync(absBacklog, 'utf8');
  const scopeAll = fs.existsSync(absScope) ? JSON.parse(fs.readFileSync(absScope, 'utf8')) : {};
  const rcEntry = scopeAll[`rc.${target}`];
  const cutAt = rcEntry?.cutAt ? String(rcEntry.cutAt) : null;
  let hoursToCut = null;
  if (cutAt !== null) {
    const cutMs = Date.parse(cutAt);
    if (Number.isNaN(cutMs)) {
      throw new Error(`invalid cutAt timestamp "${cutAt}" under rc.${target}`);
    }
    hoursToCut = (cutMs - now.getTime()) / 3600000;
  }
  const urgent = cutAt === null || hoursToCut <= 24;

  const bodies = extractItemBodies(backlogText);
  const allItems = scopeItems(backlogText);
  const allById = new Map();
  for (const it of allItems) if (!allById.has(it.id)) allById.set(it.id, it);
  const blockerIds = new Set();
  for (const entry of Object.values(scopeAll ?? {})) {
    for (const list of [entry?.items, entry?.deferrals]) {
      for (const x of list ?? []) if (x?.blocker === true && x.id) blockerIds.add(x.id);
    }
  }
  const items = allItems.filter((it) => it.rc !== null && it.rc <= target);
  const subjects = getFirstParentSubjects(execGit, cwd);

  const rows = [];
  const hardProblems = [];
  const warnings = [];
  const counts = {
    DONE: 0,
    MOVED: 0,
    'IN-FLIGHT': 0,
    'NOT-STARTED': 0,
    'FALSE-DONE': 0,
    'REPEAT-DEFER': 0,
  };

  for (const it of items) {
    const itemClass = it.must || it.ownerAsk ? 'BLOCKER' : 'TARGET';
    const body = bodies.get(it.line) ?? '';
    const prNums = extractMergedPrNumbers(body);
    const missingPrs = prNums.filter((n) => {
      const re = new RegExp(`\\(#${n}\\)|pull request #${n}\\b`, 'i');
      return !subjects.some((s) => re.test(s));
    });
    const commitSha = findCommitForId(it.id, execGit, cwd);
    const repeatDefer = hasRepeatDefer(body);

    let state;
    let evidence = '-';
    const whyParts = [];
    let hard = false;

    if (missingPrs.length > 0) {
      state = 'FALSE-DONE';
      hard = true;
      evidence = `missing PR ${missingPrs.map((n) => `#${n}`).join(', ')}`;
      whyParts.push(`FALSE-DONE: Merged PR ${missingPrs.map((n) => `#${n}`).join(', ')} not in first-parent history of HEAD`);
    } else if (it.mark === 'x' && !commitSha) {
      state = 'FALSE-DONE';
      hard = true;
      evidence = 'no commit';
      whyParts.push('FALSE-DONE: ticked [x] but no commit mentions id');
    } else if (it.merged) {
      state = 'DONE';
      evidence = prNums.length ? `PR ${prNums.map((n) => `#${n}`).join(', ')}` : `commit ${commitSha.slice(0, 7)}`;
      whyParts.push('merged');
    } else if (isValidMoved(it, Boolean(it.blocker || blockerIds.has(it.id)))) {
      state = 'MOVED';
      evidence = it.moved;
      whyParts.push('valid Moved');
    } else if (commitSha) {
      state = 'IN-FLIGHT';
      evidence = `commit ${commitSha.slice(0, 7)}`;
      whyParts.push('open, commit mentions id');
    } else {
      state = 'NOT-STARTED';
      evidence = 'no commit';
      whyParts.push('open, no commit mentions id');
    }

    if (repeatDefer) {
      counts['REPEAT-DEFER']++;
      whyParts.push('REPEAT-DEFER: 2+ Moved: entries without later Owner-ack: date (goes first in the next cycle)');
      warnings.push(`${it.id}: REPEAT-DEFER (two or more Moved: entries without a later Owner-ack: date; goes first in the next cycle)`);
    }

    if (state === 'FALSE-DONE') {
      hardProblems.push(`${it.id}: ${whyParts[0]}`);
    }

    if (state === 'NOT-STARTED' && itemClass === 'BLOCKER') {
      const msg = `${it.id} is a NOT-STARTED BLOCKER for rc.${it.rc}`;
      if (cutAt !== null && hoursToCut <= 24) {
        hard = true;
        hardProblems.push(msg);
      } else if (cutAt !== null && hoursToCut > 24) {
        warnings.push(msg);
      }
    }

    if (!it.merged && !it.dropped && state !== 'MOVED') {
      for (const depId of it.depends ?? []) {
        const dep = allById.get(depId);
        if (dep && !dep.merged && !dep.dropped && (dep.rc === null || dep.rc > it.rc)) {
          hard = true;
          const depRc = dep.rc !== null ? `rc.${dep.rc}` : 'untagged';
          whyParts.push(`BLOCKED-BY ${depId} (${depRc})`);
          hardProblems.push(`${it.id}: BLOCKED-BY ${depId} (open in ${depRc}, later than rc.${it.rc})`);
        }
      }
    }

    counts[state] = (counts[state] ?? 0) + 1;
    rows.push({
      id: it.id,
      class: itemClass,
      state,
      evidence,
      why: whyParts.join('; '),
      hardProblem: hard,
      repeatDefer,
    });
  }

  const scopeRes = checkReleaseScope({ backlogText, baseText: null, target, scopeData: scopeAll });
  const reqProblems = checkRequirements({
    rc: target,
    scopePath: absScope,
    backlogPath: absBacklog,
    ref: 'HEAD',
    only: ['S0', 'S1', 'S2', 'S4', 'S7'],
  });

  const gateMsgs = [
    ...scopeRes.errors,
    ...reqProblems.map((p) => `${p.rule} ${p.msg}`),
  ];

  for (const msg of gateMsgs) {
    if (urgent) hardProblems.push(msg);
    else warnings.push(msg);
  }

  if (markers) {
    const scanner = scanMarkersInSources ?? (await import('../requirements/markers-sources.mjs')).scanMarkersInSources;
    const missingMarkers = scanner({ rc: target, scopePath: absScope, root: cwd });
    for (const m of missingMarkers) {
      hardProblems.push(`MARKER-MISSING-SOURCE ${m.id}: "${m.marker}" is not in any tracked non-test source file`);
    }
  }

  rows.sort((a, b) => {
    if (a.repeatDefer !== b.repeatDefer) return a.repeatDefer ? -1 : 1;
    if (a.hardProblem !== b.hardProblem) return a.hardProblem ? -1 : 1;
    if (a.class !== b.class) return a.class === 'BLOCKER' ? -1 : 1;
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });

  const report = {
    target,
    now: now.toISOString(),
    cutAt,
    hoursToCut,
    ok: hardProblems.length === 0,
    counts,
    items: rows,
    hardProblems,
    warnings,
  };

  return {
    exitCode: hardProblems.length > 0 ? 1 : 0,
    report,
    markdown: formatMarkdown(report),
  };
}

function parseCliArgs(argv) {
  let targetArg;
  let nowArg;
  let json = false;
  let markers = false;
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--json') {
      json = true;
    } else if (a === '--markers') {
      markers = true;
    } else if (a === '--target') {
      if (i + 1 >= argv.length) throw new Error('--target requires a value');
      targetArg = argv[++i];
    } else if (a === '--now') {
      if (i + 1 >= argv.length) throw new Error('--now requires an ISO timestamp');
      nowArg = argv[++i];
    } else {
      throw new Error(`unknown argument: ${a}`);
    }
  }
  return { targetArg, nowArg, json, markers };
}

async function main() {
  const usage = (msg) => {
    console.error(`release scope status: ${msg}`);
    process.exit(2);
  };

  let args;
  try {
    args = parseCliArgs(process.argv.slice(2));
  } catch (e) {
    usage(e.message);
  }

  let target;
  if (args.targetArg !== undefined) {
    target = parseTargetArg(args.targetArg);
    if (target === null) usage(`invalid --target "${args.targetArg}"`);
  } else {
    try {
      target = defaultTargetFromTags();
    } catch (e) {
      usage(`cannot read git tags: ${e.message}`);
    }
    if (target === null) usage('cannot determine default --target: no v*-rc.* tags found');
  }

  let now = new Date();
  if (args.nowArg !== undefined) {
    const ms = Date.parse(args.nowArg);
    if (Number.isNaN(ms)) usage(`invalid --now "${args.nowArg}"`);
    now = new Date(ms);
  }

  let result;
  try {
    result = await evaluateScopeStatus({ target, now, markers: args.markers });
  } catch (e) {
    usage(e.message);
  }

  if (args.json) {
    console.log(JSON.stringify(result.report, null, 2));
  } else {
    process.stdout.write(result.markdown);
  }

  const summaryFile = process.env.GITHUB_STEP_SUMMARY;
  if (summaryFile) {
    fs.appendFileSync(summaryFile, result.markdown, 'utf8');
  }

  process.exit(result.exitCode);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
