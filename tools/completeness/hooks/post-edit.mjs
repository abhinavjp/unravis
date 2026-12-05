// PostToolUse Edit|Write|MultiEdit: instant format lint of docs/BACKLOG.md and What's new fragments. Feedback only, silent when clean.
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { spawnSync } from 'node:child_process';
import { runHook, run, PROJECT, repoFile, loadFactory } from './lib.mjs';

const FIELDS = 'Group:, Path:, Test:, Flag:, Merged: (written "Name: value" ended by ";" or the end of the line, e.g. "Group: blackbox-check; Path: Home > Connections > Check; Test: tools/e2e/specs/x.spec.ts; Merged: PR #615, rc.78")';

/** 1-based numbers of the lines of file that differ from HEAD (every line when untracked/new). */
function changedLineNumbers(rel, lines) {
  const d = spawnSync('git', ['diff', '-U0', 'HEAD', '--', rel], { cwd: PROJECT, encoding: 'utf8', windowsHide: true });
  if (d.status !== 0 || !d.stdout.trim()) return new Set(lines.map((_, i) => i + 1)); // untracked or no diff: lint everything
  const set = new Set();
  for (const m of d.stdout.matchAll(/^@@ -\S+ \+(\d+)(?:,(\d+))? @@/gm)) {
    const start = Number(m[1]), n = m[2] === undefined ? 1 : Number(m[2]);
    for (let k = 0; k < n; k++) set.add(start + k);
  }
  return set;
}

/** Fallback field lint: a changed, ticked item needs Path: and Test: unless its first [bracket] says backend only. */
function lintItems(text, rel) {
  const lines = text.split(/\r?\n/);
  const changed = changedLineNumbers(rel, lines);
  const problems = [];
  lines.forEach((line, i) => {
    if (!changed.has(i + 1)) return;
    const m = /^\s*- \[([xX])\] \*{0,2}((?:BL|SWP)-[0-9A-Za-z-]+?)\*{0,2}(?=[\s:.)]|$)/.exec(line);
    if (!m) return;
    const tags = /\[([^\]]*)\]/.exec(line.slice(line.indexOf(m[2]) + m[2].length));
    if (tags && /backend only/i.test(tags[1])) { problems.push(`${m[2]} is tagged backend only and is ticked: a backend-only item can never be ticked.`); return; }
    const missing = ['Path', 'Test'].filter((f) => !new RegExp('(?:^|[\\s;*])' + f + ':\\s*\\S').test(line));
    if (missing.length) problems.push(`${m[2]} is ticked but has no ${missing.map((f) => f + ':').join(' or ')} field.`);
  });
  return problems;
}

await runHook(async (ev) => {
  const t = ev.tool_name;
  if (!/^(Edit|Write|MultiEdit)$/.test(t || '')) return;
  const file = ev.tool_input?.file_path;
  if (!file) return;
  const rel = path.relative(PROJECT, path.resolve(PROJECT, file)).split(path.sep).join('/');
  const problems = [];
  if (rel === 'docs/BACKLOG.md') {
    const abs = path.resolve(PROJECT, rel);
    const ids = repoFile('tools/ci/check-backlog-ids.mjs');
    if (ids) {
      const r = await run(process.execPath, [ids, abs]);
      if (r.code === 1) problems.push(...r.err.trim().split(/\r?\n/).filter(Boolean));
    }
    const text = fs.readFileSync(abs, 'utf8');
    const factory = await loadFactory();
    let used = false;
    if (factory && typeof factory.lintBacklogFields === 'function') {
      try { const r = await factory.lintBacklogFields(text, { file: rel, changedLines: changedLineNumbers(rel, text.split(/\r?\n/)) }); problems.push(...(r || []).map(String)); used = true; } catch { /* fall back */ }
    }
    if (!used) problems.push(...lintItems(text, rel));
  } else if (/^docs\/whatsnew\/fragments\/[^/]+\.json$/.test(rel)) {
    const lib = repoFile('tools/whatsnew/lib.mjs');
    if (!lib) return;
    let data;
    try { data = JSON.parse(fs.readFileSync(path.resolve(PROJECT, rel), 'utf8')); } catch (e) { problems.push(`${rel}: not valid JSON (${e.message})`); }
    if (data !== undefined) {
      const { validateFragment } = await import(pathToFileURL(lib).href);
      problems.push(...validateFragment(data, path.basename(rel, '.json')));
    }
  } else return;
  if (!problems.length) return;
  const additionalContext = `Completeness lint of ${rel}:\n- ${problems.join('\n- ')}\nBACKLOG item fields are ${FIELDS}. A ticked item needs a Path (click path or CLI/MCP entry) and a Test naming a spec that contains the id; "backend only" items are never ticked.`;
  return { out: { hookSpecificOutput: { hookEventName: 'PostToolUse', additionalContext } } };
});
