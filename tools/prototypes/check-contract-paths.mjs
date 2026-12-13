// Every approved prototype has a build contract in docs/prototypes/contracts/<slug>.md, and the contract's "Prototype file:" line must name a file
// that is IN THE REPOSITORY. A contract that points at a Desktop copy, a scratch folder or a git-ignored path means nobody can check a build against
// the approved design (found 13 Dec 2026: three approved prototypes were not reachable from the repo).
//   node tools/prototypes/check-contract-paths.mjs [--root .]      exit 0 ok, 1 problems
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';

/** The first path on the "Prototype file:" line (backticks optional), or null. */
export function prototypePath(text) {
  const m = /^Prototype file:\s*(?:`([^`]+)`|(\S+))/mi.exec(String(text));
  return m ? (m[1] || m[2]) : null;
}

/** Problems for one contract: { slug, problem }[]; `exists(rel)` and `tracked(rel)` answer for repository-relative paths. */
export function checkContract(slug, text, { exists, tracked }) {
  const p = prototypePath(text);
  if (!p) return [{ slug, problem: 'has no "Prototype file:" line' }];
  if (/^([a-zA-Z]:|\/|~)/.test(p)) return [{ slug, problem: `prototype path "${p}" is outside the repository` }];
  if (!exists(p)) return [{ slug, problem: `prototype file "${p}" does not exist` }];
  if (!tracked(p)) return [{ slug, problem: `prototype file "${p}" is not tracked by git (ignored or never added)` }];
  return [];
}

export function checkAll(root) {
  const dir = path.join(root, 'docs', 'prototypes', 'contracts');
  const git = (args) => execFileSync('git', args, { cwd: root, windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
  const trackedSet = new Set(git(['ls-files']).split('\n').filter(Boolean));
  const problems = [];
  for (const f of fs.readdirSync(dir).filter((n) => n.endsWith('.md') && n !== 'README.md').sort()) {
    problems.push(...checkContract(f.replace(/\.md$/, ''), fs.readFileSync(path.join(dir, f), 'utf8'), {
      exists: (rel) => fs.existsSync(path.join(root, rel)), tracked: (rel) => trackedSet.has(rel.replace(/\\/g, '/')),
    }));
  }
  return problems;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const i = process.argv.indexOf('--root');
  const root = i >= 0 ? process.argv[i + 1] : path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
  const problems = checkAll(root);
  for (const p of problems) console.error(`ERROR: contract ${p.slug}: ${p.problem}`);
  console.log(problems.length ? `contract paths: ${problems.length} problem(s)` : 'contract paths: every contract names a prototype file that is in the repository');
  process.exit(problems.length ? 1 : 0);
}
