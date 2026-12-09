// Plan lint: acyclic graph, disjoint write scopes of unordered tasks, REQ coverage, eval block present.
// Usage: node tools/factory/plan/lint.mjs [<plan dir, default .forge/factory-complete>]
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

export const DEFAULT_ROOT = '.forge/factory-complete';
const TASK_ID = /^TSK-\d+\.\d+$/;
const EVAL_BLOCK = /```json eval\r?\n([\s\S]*?)\r?\n```/;

const norm = (p) => String(p).replace(/\\/g, '/').replace(/^\.\//, '');

// Text of a "## <name>" section up to the next "## " heading.
export function section(text, name) {
  const lines = text.split(/\r?\n/);
  const start = lines.findIndex((l) => l.trim().toLowerCase() === `## ${name}`.toLowerCase());
  if (start < 0) return null;
  const out = [];
  for (let i = start + 1; i < lines.length && !/^## /.test(lines[i]); i++) out.push(lines[i]);
  return out.join('\n');
}

const bullets = (body) => (body ?? '').split(/\r?\n/).map((l) => /^\s*-\s+(.*\S)\s*$/.exec(l)?.[1]).filter(Boolean);

export function parseTaskFile(text, file, phaseDir) {
  const head = /^#\s+(TSK-\d+\.\d+)\s+(.*)$/m.exec(text);
  const requirements = (/^risk:.*\brequirements:\s*(.*)$/m.exec(text)?.[1] ?? '').match(/REQ-\d+/g) ?? [];
  const depLines = bullets(section(text, 'Depends on'));
  const deps = depLines.map((l) => /^(TSK-\d+\.\d+)/.exec(l)?.[1]).filter(Boolean);
  const task = {
    id: head?.[1] ?? null, title: head?.[2]?.trim() ?? '', file, phaseDir, requirements, deps,
    hasDependsSection: depLines.length > 0,
    writeScope: bullets(section(text, 'Write scope')).map(norm),
    hasProof: section(text, 'Proof') !== null,
    eval: null, evalError: null,
  };
  const block = EVAL_BLOCK.exec(text);
  if (!block) task.evalError = 'no json eval block';
  else {
    try { task.eval = JSON.parse(block[1]); } catch (e) { task.evalError = `eval block is not valid JSON: ${e.message}`; }
  }
  return task;
}

// Reads <root>/plan.md and <root>/phases/*/ (phase.md, progress.md, task files).
export function loadPlan(root = DEFAULT_ROOT, opts = {}) {
  const cwd = opts.cwd ?? process.cwd();
  const dir = path.resolve(cwd, root);
  const planText = fs.readFileSync(path.join(dir, 'plan.md'), 'utf8');
  const tasks = new Map();
  const duplicates = [];
  const phases = [];
  const phasesDir = path.join(dir, 'phases');
  for (const name of fs.existsSync(phasesDir) ? fs.readdirSync(phasesDir).sort() : []) {
    const phaseDir = path.join(phasesDir, name);
    if (!fs.statSync(phaseDir).isDirectory()) continue;
    const progressFile = path.join(phaseDir, 'progress.md');
    phases.push({
      name, dir: phaseDir,
      hasPhaseFile: fs.existsSync(path.join(phaseDir, 'phase.md')),
      progress: fs.existsSync(progressFile) ? fs.readFileSync(progressFile, 'utf8') : '',
    });
    for (const f of fs.readdirSync(phaseDir).sort()) {
      if (!/^\d+\.\d+-.*\.md$/.test(f)) continue;
      const full = path.join(phaseDir, f);
      const task = parseTaskFile(fs.readFileSync(full, 'utf8'), full, phaseDir);
      if (!task.id) { duplicates.push(`${f}: no "# TSK-n.m" title`); continue; }
      if (tasks.has(task.id)) duplicates.push(`duplicate task id ${task.id}`);
      tasks.set(task.id, task);
    }
  }
  const trace = new Map();
  for (const m of planText.matchAll(/^\|\s*(REQ-\d+)\s*\|\s*(.*?)\s*\|\s*$/gm)) trace.set(m[1], m[2].match(/TSK-\d+\.\d+/g) ?? []);
  const sharedText = /shared append-only files\s*\(([^)]*)\)/i.exec(planText)?.[1] ?? '';
  const shared = new Set(sharedText.split(',').map((s) => norm(s.trim())).filter(Boolean));
  for (const t of tasks.values()) for (const s of t.eval?.scope?.sharedAppendOnly ?? []) shared.add(norm(s));
  return { root: dir, rootArg: root, planText, tasks, phases, trace, shared: [...shared], loadErrors: duplicates };
}

export function globToRegExp(glob) {
  let re = '';
  const g = norm(glob);
  for (let i = 0; i < g.length; i++) {
    const c = g[i];
    if (c === '*' && g[i + 1] === '*') {
      if (g[i + 2] === '/') { re += '(?:.*/)?'; i += 2; } else { re += '.*'; i += 1; }
    } else if (c === '*') re += '[^/]*';
    else if (c === '?') re += '[^/]';
    else re += c.replace(/[.+^${}()|[\]\\]/g, '\\$&');
  }
  return new RegExp(`^${re}$`);
}

const hasWild = (p) => /[*?]/.test(p);
const expand = (p) => (p.endsWith('/') ? `${p}**` : p);

export function inScope(file, patterns) {
  const f = norm(file);
  return patterns.some((p) => { const e = expand(norm(p)); return hasWild(e) ? globToRegExp(e).test(f) : e === f; });
}

export function scopesOverlap(a, b) {
  const x = expand(norm(a));
  const y = expand(norm(b));
  if (!hasWild(x) && !hasWild(y)) return x === y;
  if (hasWild(x) && !hasWild(y)) return globToRegExp(x).test(y);
  if (!hasWild(x) && hasWild(y)) return globToRegExp(y).test(x);
  const px = x.slice(0, x.search(/[*?]/));
  const py = y.slice(0, y.search(/[*?]/));
  return px.startsWith(py) || py.startsWith(px);
}

// Topological levels (Kahn). Returns {levels: Map(id -> level, 1-based), cycle: [ids]} (cycle empty when acyclic).
export function levelsOf(tasks) {
  const level = new Map();
  const remaining = new Set(tasks.keys());
  let current = 0;
  while (remaining.size) {
    current += 1;
    const ready = [...remaining].filter((id) => tasks.get(id).deps.every((d) => !tasks.has(d) || level.has(d)));
    if (!ready.length) return { levels: level, cycle: [...remaining].sort() };
    for (const id of ready) level.set(id, current);
    for (const id of ready) remaining.delete(id);
  }
  return { levels: level, cycle: [] };
}

function ancestorsOf(tasks) {
  const memo = new Map();
  const visit = (id, seen = new Set()) => {
    if (memo.has(id)) return memo.get(id);
    if (seen.has(id)) return new Set();
    seen.add(id);
    const out = new Set();
    for (const d of tasks.get(id)?.deps ?? []) if (tasks.has(d)) { out.add(d); for (const a of visit(d, seen)) out.add(a); }
    seen.delete(id);
    memo.set(id, out);
    return out;
  };
  for (const id of tasks.keys()) visit(id);
  return memo;
}

const COMMAND_INVOKES_EVAL = /(^|[\s/\\"'=])eval\.mjs\b/;

function lintEval(t, errors) {
  const where = t.id;
  if (!t.hasProof) errors.push(`${where}: missing Proof section`);
  if (!t.eval) { errors.push(`${where}: missing eval block (${t.evalError})`); return; }
  const ev = t.eval;
  if (ev.task !== t.id) errors.push(`${where}: eval block names task ${ev.task}`);
  const commands = Array.isArray(ev.commands) ? ev.commands : [];
  const hasAny = commands.length > 0 || ['jsonChecks', 'contentChecks', 'globCount'].some((k) => Array.isArray(ev[k]) && ev[k].length > 0);
  if (!hasAny) errors.push(`${where}: missing Proof command (needs commands, jsonChecks, contentChecks or globCount)`);
  commands.forEach((c, i) => {
    if (typeof c?.run !== 'string' || !c.run.trim()) errors.push(`${where}: command ${i} has no run string`);
    else if (COMMAND_INVOKES_EVAL.test(c.run)) errors.push(`${where}: command ${i} invokes eval.mjs (a proof never calls the evaluator)`);
    if (!Number.isInteger(c?.exit)) errors.push(`${where}: command ${i} has no integer exit`);
    if (!Array.isArray(c?.tapCases)) errors.push(`${where}: command ${i} has no tapCases array`);
  });
  if (!Array.isArray(ev.scope?.write) || !ev.scope.write.length) errors.push(`${where}: eval scope.write is missing`);
  else if (JSON.stringify(ev.scope.write.map(norm)) !== JSON.stringify(t.writeScope)) errors.push(`${where}: eval scope.write differs from the Write scope list`);
}

// Returns {ok, errors, levels}.
export function lint(plan) {
  const errors = [...plan.loadErrors];
  const { tasks } = plan;
  if (!tasks.size) errors.push('no tasks found');
  for (const t of tasks.values()) {
    if (!TASK_ID.test(t.id)) errors.push(`${t.id}: bad task id`);
    if (!t.hasDependsSection) errors.push(`${t.id}: missing Depends on section`);
    for (const d of t.deps) if (!tasks.has(d)) errors.push(`${t.id}: depends on unknown task ${d}`);
    lintEval(t, errors);
  }
  const { levels, cycle } = levelsOf(tasks);
  if (cycle.length) errors.push(`cycle detected among: ${cycle.join(', ')}`);
  else {
    const anc = ancestorsOf(tasks);
    const ids = [...tasks.keys()].sort();
    const shared = new Set(plan.shared.map(norm));
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const [a, b] = [tasks.get(ids[i]), tasks.get(ids[j])];
        if (anc.get(a.id).has(b.id) || anc.get(b.id).has(a.id)) continue;
        for (const pa of a.writeScope) for (const pb of b.writeScope) {
          if (shared.has(norm(pa)) && shared.has(norm(pb))) continue;
          if (scopesOverlap(pa, pb)) errors.push(`write scope overlap between unordered tasks ${a.id} and ${b.id}: ${pa} / ${pb}`);
        }
      }
    }
  }
  const covered = new Set();
  for (const t of tasks.values()) for (const r of t.requirements) covered.add(r);
  for (const req of plan.trace.keys()) if (!covered.has(req)) errors.push(`${req} is not covered by any task`);
  for (const t of tasks.values()) for (const r of t.requirements) if (plan.trace.size && !plan.trace.has(r)) errors.push(`${t.id}: requirement ${r} is not in the plan traceability table`);
  for (const [req, ids] of plan.trace) for (const id of ids) if (!tasks.has(id)) errors.push(`${req}: traceability names unknown task ${id}`);
  return { ok: errors.length === 0, errors, levels };
}

function main(argv) {
  const root = argv[0] ?? DEFAULT_ROOT;
  let plan;
  try { plan = loadPlan(root); } catch (e) { process.stderr.write(`lint: cannot load plan ${root}: ${e.message}\n`); return 1; }
  const result = lint(plan);
  if (!result.ok) {
    for (const e of result.errors) process.stderr.write(`lint: ${e}\n`);
    process.stderr.write(`lint: FAIL (${result.errors.length} problem(s))\n`);
    return 1;
  }
  process.stdout.write(`lint: OK ${plan.tasks.size} tasks, ${new Set(result.levels.values()).size} levels, ${plan.trace.size} requirements covered\n`);
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) process.exitCode = main(process.argv.slice(2));
