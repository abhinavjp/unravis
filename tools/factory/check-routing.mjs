// Routing gate: a branch that changes product code must go through the factory, or carry a waiver.
// Run (repo root):  node tools/factory/check-routing.mjs --base <ref> [--head <ref>] [--branch <name>] [--pr <number>] [--pr-body-file <file>] [--today YYYY-MM-DD] [--auto-start]
// Exit 0 = routed, waived, no product code, or a warning (before enforceFrom), 1 = violation on/after enforceFrom, 2 = could not run.
// --auto-start: in CI, turn a violation into an in-memory auto-start (no file written) and exit 0.
//
// Routed = a state file .forge/<item>/state.json with stage implement|review|merge|done that is linked to this branch
// (links.branch == branch, links.pr == --pr, or the state file is added/changed in the diff).
// Waived = a line `no-factory: <reason of 12+ characters>` in the PR body or in a commit message between base and head.
// tools/factory/routing.json holds { "enforceFrom": "YYYY-MM-DD" }: warn before that day (UTC), fail from it.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const REASON = 12;
const STAGES = ['implement', 'review', 'merge', 'done'];
const STATE_RE = /^\.forge\/[^/]+\/state\.json$/;

/** Product code: web UI, Go internal/cmd/desktop. Tests, type files and fixtures do not count. */
export const isProductFile = (file) => {
  const code = /^web\/src\/.+\.(svelte|ts)$/.test(file) || /^(internal|cmd|desktop)\/.+\.go$/.test(file);
  return code && !/(_test\.go|\.test\.ts|\.spec\.ts|\.d\.ts)$/.test(file) && !/\/(testdata|fixtures|__tests__)\//.test(file);
};

/** The reason of the first valid `no-factory:` line in the text, or null. */
export function findWaiver(...texts) {
  for (const text of texts) {
    for (const line of String(text ?? '').replace(/\r/g, '').split('\n')) {
      const m = /^\s*no-factory\s*:\s*(.*)$/i.exec(line);
      if (m && m[1].trim().length >= REASON) return m[1].trim();
    }
  }
  return null;
}

/** states: [{ path, data }] with data parsed JSON (non-objects are ignored by the caller). */
export function findRouted({ states, branch, pr, changed }) {
  for (const { path, data } of states) {
    if (!STAGES.includes(data?.stage)) continue;
    const links = data.links ?? {};
    const linked = (branch && links.branch === branch) || (pr != null && pr !== '' && String(links.pr) === String(pr)) || changed.has(path);
    if (linked) return { item: data.item ?? path.split('/')[1], stage: data.stage };
  }
  return null;
}

/** Decide. Returns { kind: 'none'|'routed'|'waived'|'violation', message }. */
export function judge({ files, states, branch, pr, waiver }) {
  const product = files.filter(isProductFile);
  if (product.length === 0) return { kind: 'none', message: 'routing: no product code changed' };
  const routed = findRouted({ states, branch, pr, changed: new Set(files) });
  if (routed) return { kind: 'routed', message: `routing ok: ${routed.item} (${routed.stage})` };
  if (waiver) return { kind: 'waived', message: `routing ok: waived (${waiver})` };
  const shown = `${product.slice(0, 3).join(', ')}${product.length > 3 ? `, and ${product.length - 3} more` : ''}`;
  return {
    kind: 'violation',
    message: `this branch${branch ? ` (${branch})` : ''} changes product code (${shown}) but is not routed through the factory (no work item at stage implement or later is linked to it). `
      + `Either run: node tools/factory/factory.mjs start <item> --title "..." --stage implement --branch ${branch || '<this branch>'}  `
      + `or add a line "no-factory: <reason, ${REASON}+ characters>" to the PR body (or a commit message).`,
  };
}

export const validDate = (s) => typeof s === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(s) && new Date(`${s}T00:00:00Z`).toISOString().slice(0, 10) === s;

function readStates(root, notes) {
  const states = [];
  const dir = `${root}/.forge`;
  if (!existsSync(dir)) return states;
  for (const item of readdirSync(dir, { withFileTypes: true })) {
    if (!item.isDirectory()) continue;
    const path = `.forge/${item.name}/state.json`;
    if (!existsSync(`${root}/${path}`)) continue;
    try {
      const data = JSON.parse(readFileSync(`${root}/${path}`, 'utf8'));
      if (data && typeof data === 'object') states.push({ path, data }); else notes.push(`${path} is not a JSON object, ignored`);
    } catch { notes.push(`${path} does not parse as JSON, ignored`); }
  }
  return states;
}

const git = (args) => spawnSync('git', args, { windowsHide: true, encoding: 'utf8' });

async function main(argv) {
  const arg = (name) => { const i = argv.indexOf(name); return i >= 0 ? argv[i + 1] : undefined; };
  const base = arg('--base');
  if (!base) { console.error('routing: --base <ref> is required'); return 2; }
  const head = arg('--head') ?? 'HEAD';
  let routing;
  try { routing = JSON.parse(readFileSync('tools/factory/routing.json', 'utf8')); } catch (e) { console.error(`routing: cannot read tools/factory/routing.json: ${e.message}`); return 2; }
  if (!validDate(routing?.enforceFrom)) { console.error('routing: tools/factory/routing.json needs "enforceFrom": "YYYY-MM-DD"'); return 2; }
  const today = arg('--today') ?? new Date().toISOString().slice(0, 10);
  if (!validDate(today)) { console.error('routing: --today must be YYYY-MM-DD'); return 2; }
  const autoStart = argv.includes('--auto-start');

  const diff = git(['diff', '--name-only', `${base}...${head}`]);
  if (diff.status !== 0) { console.error('routing: git diff failed: ' + (diff.stderr || '').trim()); return 2; }
  const files = diff.stdout.split('\n').map((f) => f.trim()).filter(Boolean);
  const log = git(['log', '--format=%B', `${base}..${head}`]);
  if (log.status !== 0) { console.error('routing: git log failed: ' + (log.stderr || '').trim()); return 2; }
  let branch = arg('--branch');
  if (!branch) {
    const r = git(['rev-parse', '--abbrev-ref', 'HEAD']);
    branch = r.status === 0 ? r.stdout.trim() : '';
  }
  const bodyFile = arg('--pr-body-file');
  const body = bodyFile && existsSync(bodyFile) ? readFileSync(bodyFile, 'utf8') : '';
  const notes = [];
  const states = readStates('.', notes);
  const result = judge({ files, states, branch, pr: arg('--pr'), waiver: findWaiver(body, log.stdout) });
  if (result.kind === 'violation') {
    for (const n of notes) console.log(`note: ${n}`);
    const fail = today >= routing.enforceFrom;
    // --auto-start: in CI, compute the item name in memory and pass (no file written)
    if (autoStart) {
      try {
        const { pickItemName } = await import('./auto-start.mjs');
        const picked = pickItemName('.', branch, arg('--pr'));
        const item = picked.existing ?? picked.name;
        console.log(`routing ok: auto-started ${item} in CI (no state file written)`);
        return 0;
      } catch (e) {
        // Import or pickItemName threw: fall through to the normal violation behavior
        console.error(`routing: --auto-start failed to compute item name: ${e.message}`);
      }
    }
    console.log(`${fail ? 'FAIL' : 'WARN'} routing: ${result.message}${fail ? '' : ` (this becomes a failure on ${routing.enforceFrom})`}`);
    return fail ? 1 : 0;
  }
  console.log(result.message);
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main(process.argv.slice(2)).then((code) => { process.exitCode = code ?? 0; }).catch((e) => { console.error(`routing: unexpected error: ${e.message}`); process.exitCode = 2; });
