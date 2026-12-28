// Is this backlog item already being built, or already merged, anywhere in the repository? Claims (lib/claims.mjs) only know this PC;
// other developers, cloud sessions and external handlers show their work as pull requests and pushed branches (BL-1397).
import { spawnSync } from 'node:child_process';
import { gitEnv } from './claims.mjs';

const LIMIT = 1000;
const MERGED = 1000; // about a month; older work shows as a tick in docs/BACKLOG.md

/** True when the text names this id: BL-12 is in "bl-12-fix" and "x-BL-12", not in "BL-123". */
export const names = (text, id) => new RegExp(`(?<![A-Za-z0-9])${id}(?![A-Za-z0-9])`, 'iu').test(text ?? '');

function run(command, args, cwd) {
  const r = spawnSync(command, args, { cwd, encoding: 'utf8', windowsHide: true, timeout: 60_000, maxBuffer: 64 * 1024 * 1024,
    env: { ...gitEnv(), GH_PROMPT_DISABLED: '1', GIT_TERMINAL_PROMPT: '0' } });
  return r.status === 0 ? r.stdout : null;
}

/** Open pull requests, recently merged ones and pushed branches. null: GitHub could not be read, which is never "nobody has it". */
export function readElsewhere(root, exec = run) {
  // Named, because gh does not know a remote that is a proxy or an SSH short name. In a clone of a fork the shared work is upstream.
  const address = (name) => exec('git', ['remote', 'get-url', name], root)?.trim();
  const remote = address('upstream') ? 'upstream' : 'origin';
  const repo = /([^/:\s]+\/[^/\s]+?)(?:\.git)?\/?$/u.exec(address(remote) ?? '')?.[1];
  const list = (state, limit, fields) => {
    const rows = JSON.parse(exec('gh', ['pr', 'list', '--state', state, '--limit', String(limit), '--json', fields, ...(repo ? ['--repo', repo] : [])], root));
    if (!Array.isArray(rows)) throw new Error('not a list');
    return rows;
  };
  try {
    const open = list('open', LIMIT, 'number,title,headRefName,body');
    if (open.length >= LIMIT) return null;
    const merged = list('merged', MERGED, 'number,title,headRefName');
    const heads = exec('git', ['ls-remote', '--heads', remote], root);
    if (heads === null) return null;
    const branches = heads.split(/\r?\n/u).map((l) => l.split('\t')[1]?.replace('refs/heads/', '')).filter(Boolean);
    return { open, merged, branches };
  } catch { return null; }
}

/** holders: work that must be answered for before a new claim. notes: only mentions, for a person to look at. */
export function heldElsewhere({ open, merged, branches }, id, branch) {
  const other = (p) => p.headRefName !== branch;
  const built = (p) => names(p.title, id) || names(p.headRefName, id);
  const say = (state) => (p) => ({ number: p.number, state, text: `pull request ${p.number} (${state}, ${p.headRefName}): ${p.title}` });
  const holders = [...open.filter((p) => other(p) && built(p)).map(say('open')), ...merged.filter((p) => other(p) && built(p)).map(say('merged'))];
  const withPull = new Set([...open, ...merged].map((p) => p.headRefName));
  const notes = [
    ...open.filter((p) => other(p) && !built(p) && names(p.body, id)).map((p) => `pull request ${p.number} (open) mentions it: ${p.title}`),
    ...branches.filter((b) => b !== branch && !withPull.has(b) && names(b, id)).map((b) => `branch ${b} is pushed without a pull request`),
  ];
  return { holders, notes };
}

/** A reason answers for the work found only when it names it: every open pull request, or one merged one when none is open. */
export function answered(holders, reason) {
  const named = (h) => new RegExp(`(?<![\\d.-])${h.number}(?!\\d)`, 'u').test(reason ?? '');
  const open = holders.filter((h) => h.state === 'open');
  return open.length ? open.every(named) : !holders.length || holders.some(named);
}

/** Whether other people can have work this PC does not know. Only no remote at all, or a folder as the remote, means no: the address of
 * GitHub can also be a proxy or a short name from the SSH settings. */
export function onGitHub(root, exec = run) {
  const url = exec('git', ['remote', 'get-url', 'origin'], root)?.trim();
  if (!url) return exec('git', ['remote'], root)?.trim() !== '';
  return !/^(?:file:|[/\\.]|[a-z]:[/\\])/iu.test(url);
}
