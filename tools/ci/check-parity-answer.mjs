// Parity gate: a pull request that changes the web UI must say how the same thing is done from the CLI, the MCP server and Code mode.
// Run (repo root):  node tools/ci/check-parity-answer.mjs --base <ref> [--head <ref>] [--pr-body-file <file>]
// Exit 0 = fine or no UI change, 1 = a question to answer (printed), 2 = could not run.
//
// Why (owner rule, 2026-12-03): anything the UI can do must also be possible through the CLI (`unravis`), the MCP tools and Code mode
// (`unravis code run`), because the RC Agent and other tools drive Unravis that way. Routes are already guarded by
// internal/server/parity_routes_test.go (every route needs a ledger line); this gate covers the rest: a screen, control or flow.
//
// The pull request body needs a "## Parity" section with three lines, CLI, MCP and Code mode. Each line says one of:
//   - `unravis servers list`     a backticked name of the equivalent (it exists, or this PR adds it)
//   - no: <reason, 12+ characters>
//   - later: BL-123 <reason>     a backlog item (docs/BACKLOG.md) or plan item (OPS-xx) that will add it
// One line "No new capability: <reason>" replaces all three for a pure restyle, copy or layout change.
// Docs: docs/ci/COMPLETENESS-GATES.md, section "Parity".
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

/** web/src files that can add or change what a person does. Tests and type files do not count. */
export const isUiFile = (file) => /^web\/src\/.+\.(svelte|ts)$/.test(file)
  && !/\.(test|spec)\.ts$/.test(file) && !/\.d\.ts$/.test(file) && !/\/(__tests__|testdata|fixtures)\//.test(file);

const LINES = [['CLI', /^[-*]\s*CLI\s*:\s*(.*)$/i], ['MCP', /^[-*]\s*MCP\s*:\s*(.*)$/i], ['Code mode', /^[-*]\s*Code mode\s*:\s*(.*)$/i]];
const REASON = 12;

/** The lines of the "## Parity" section, with HTML comments removed. */
export function paritySection(body) {
  const text = String(body ?? '').replace(/<!--[\s\S]*?-->/g, '').replace(/\r/g, '');
  const lines = text.split('\n');
  const start = lines.findIndex((line) => /^##\s+Parity\b/i.test(line));
  if (start < 0) return null;
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((line) => /^##\s/.test(line));
  return (end < 0 ? rest : rest.slice(0, end)).map((line) => line.trim()).filter(Boolean);
}

/** Judge one value. Returns '' when fine, else what is wrong. */
export function judgeValue(value, knownIds) {
  const v = value.trim();
  if (!v) return 'empty';
  if (/^`[^`]{3,}`/.test(v)) return '';
  const no = /^no\s*:\s*(.+)$/i.exec(v);
  if (no) return no[1].trim().length >= REASON ? '' : `reason is shorter than ${REASON} characters`;
  const later = /^later\s*:\s*((?:BL-\d+|OPS-[A-Z]?\d+)(?:\s*,\s*(?:BL-\d+|OPS-[A-Z]?\d+))*)\b(.*)$/i.exec(v);
  if (later) {
    const unknown = later[1].split(/\s*,\s*/).filter((id) => !knownIds.has(id.toUpperCase()));
    return unknown.length ? `${unknown.join(', ')} is not in docs/BACKLOG.md or docs/ops/CLI-PARITY-PLAN.md` : '';
  }
  return 'use a `backticked name`, "no: <reason>" or "later: BL-123 <reason>"';
}

/** All problems for a change: files is the list of changed paths, body the pull request text. */
export function parityProblems({ files, body, knownIds }) {
  const ui = files.filter(isUiFile);
  if (ui.length === 0) return [];
  const shown = `${ui.slice(0, 3).join(', ')}${ui.length > 3 ? `, and ${ui.length - 3} more` : ''}`;
  const section = paritySection(body);
  const how = 'Add a "## Parity" section to the pull request body (see .github/PULL_REQUEST_TEMPLATE.md).';
  if (!section) return [`This change touches the web UI (${shown}) but the pull request has no "## Parity" section. ${how}`];
  const single = section.find((line) => /^no new capability\s*:/i.test(line.replace(/^[-*]\s*/, '')));
  if (single) {
    const reason = single.replace(/^[-*]\s*/, '').replace(/^no new capability\s*:/i, '').trim();
    return reason.length >= REASON ? [] : [`"No new capability" needs a reason of ${REASON}+ characters (what changed, why nothing new can be done).`];
  }
  const problems = [];
  for (const [name, pattern] of LINES) {
    const line = section.find((l) => pattern.test(l));
    if (!line) { problems.push(`Parity: the "${name}:" line is missing. ${how}`); continue; }
    const why = judgeValue(pattern.exec(line)[1], knownIds);
    if (why) problems.push(`Parity: "${name}:" ${why}.`);
  }
  return problems;
}

function knownIdsFrom(root) {
  const ids = new Set();
  for (const file of ['docs/BACKLOG.md', 'docs/ops/CLI-PARITY-PLAN.md']) {
    const path = `${root}/${file}`;
    if (!existsSync(path)) continue;
    for (const match of readFileSync(path, 'utf8').matchAll(/\b(BL-\d+|OPS-[A-Z]?\d+)\b/g)) ids.add(match[1]);
  }
  return ids;
}

function main(argv) {
  const arg = (name) => { const i = argv.indexOf(name); return i >= 0 ? argv[i + 1] : undefined; };
  const base = arg('--base');
  if (!base) { console.error('parity: --base <ref> is required'); return 2; }
  const head = arg('--head') ?? 'HEAD';
  const diff = spawnSync('git', ['diff', '--name-only', base, head], { encoding: 'utf8' });
  if (diff.status !== 0) { console.error('parity: git diff failed: ' + (diff.stderr || '').trim()); return 2; }
  const files = diff.stdout.split('\n').map((f) => f.trim()).filter(Boolean);
  const bodyFile = arg('--pr-body-file');
  if (!bodyFile) {
    // Before the push there is no pull request body yet: say so, and let CI be the gate.
    const ui = files.filter(isUiFile);
    if (ui.length) console.log(`note: ${ui.length} web UI file(s) changed. The pull request body needs a "## Parity" section (CLI, MCP, Code mode); CI checks it.`);
    return 0;
  }
  const body = existsSync(bodyFile) ? readFileSync(bodyFile, 'utf8') : '';
  const problems = parityProblems({ files, body, knownIds: knownIdsFrom('.') });
  for (const problem of problems) console.log(problem);
  return problems.length ? 1 : 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = main(process.argv.slice(2));
