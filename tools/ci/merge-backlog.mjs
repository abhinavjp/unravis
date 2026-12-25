// Settles a merge conflict in docs/BACKLOG.md row by row. Most pull requests add a row at the end of that file, and every release rewrites
// rc.N tags in it, so branches collide there although nobody disagrees. Anything that is a real disagreement is refused, with the row named.
//   git merge origin/develop            (stops on the conflict)
//   node tools/ci/merge-backlog.mjs     (settles docs/BACKLOG.md and stages it; exit 1 = a person has to decide, nothing was changed)
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { definedId, findDuplicateIds } from './check-backlog-ids.mjs';

export const FILE = 'docs/BACKLOG.md';
const HEAD = /^(\s*- \[[ xX]\] \*\*[^*]+\*\* \[)([^\]]*)(\].*)$/su; // The bracket after the id holds the release tag.
const TAG = /\brc\.\d+\b/u;
const tagOf = (row) => TAG.exec(HEAD.exec(row)?.[2] ?? '')?.[0] ?? null;
const swapTag = (row, tag) => row.replace(HEAD, (_, a, b, c) => a + b.replace(TAG, tag) + c);
// What a release does to every open row at its freeze: a new tag, and exactly this note at the end.
const ROLLED = /^(?:; Moved: rc\.\d+ -> rc\.\d+; rolled at the rc\.\d+ freeze on \d{4}-\d\d-\d\d, not merged then)*$/u;
const same = (a, b) => a === b || (tagOf(a) && tagOf(b) && swapTag(a, 'rc.0') === swapTag(b, 'rc.0'));

/** The release's own change to a row, as {tag, note}; null when develop's row changed in any other way. */
function releaseRoll(base, develop) {
  if (!tagOf(base) || !tagOf(develop)) return null;
  const old = swapTag(base, tagOf(develop));
  if (!develop.startsWith(old) || !ROLLED.test(develop.slice(old.length))) return null;
  return { tag: tagOf(develop), note: develop.slice(old.length) };
}

/** One row, three versions (undefined = not there). Returns {row} (row undefined = removed) or {why}. */
export function settleRow(base, branch, develop) {
  if (branch === develop) return { row: branch };
  if (base === undefined) {
    if (branch === undefined) return { row: develop };
    if (develop === undefined) return { row: branch };
    // Already on develop with the same text: develop's release tag counts, because a release may have moved the row on since.
    return same(branch, develop) ? { row: develop } : { why: 'is a new item on both sides with different text: one of them needs a new number' };
  }
  if (branch === base) return { row: develop };
  if (develop === base) return { row: branch };
  if (branch === undefined || develop === undefined) return { why: 'was removed on one side and changed on the other' };
  const [was, mine, theirs] = [base, branch, develop].map(tagOf);
  // The branch only chose another release: that choice stays, unless develop chose one too.
  if (same(branch, base) && (theirs === was || theirs === mine)) return { row: swapTag(develop, mine) };
  const roll = mine === was ? releaseRoll(base, develop) : null; // The branch's text with develop's release.
  if (roll) return { row: swapTag(branch, roll.tag) + roll.note };
  return { why: 'was changed on both sides' };
}

function rowsOf(lines) {
  const rows = new Map();
  for (const line of lines) {
    if (!line.trim()) continue;
    const id = definedId(line);
    if (!id || !/^- \[/u.test(line)) return { why: `a line that is not a backlog row of its own is part of the conflict: "${line.trim().slice(0, 80)}"` };
    if (rows.has(id)) return { why: `${id} is there twice on one side` };
    rows.set(id, line);
  }
  return { rows };
}

/** Settles one conflict: develop's order, then what only the branch has. `tail` = the text right after it belongs to its last row. Returns {lines} or {why}. */
function settleHunk({ base, branch, develop }, tail) {
  const [b, o, t] = [base, branch, develop].map(rowsOf);
  const bad = b.why ?? o.why ?? t.why;
  if (bad) return { why: [bad] };
  const lines = []; const why = [];
  for (const id of new Set([...t.rows.keys(), ...o.rows.keys()])) {
    const r = settleRow(b.rows.get(id), o.rows.get(id), t.rows.get(id));
    if (r.why) why.push(`${id} ${r.why}`);
    else if (r.row !== undefined) lines.push(r.row);
  }
  if (why.length) return { why };
  const last = [[...o.rows.keys()], [...t.rows.keys()], lines.map(definedId)].map((ids) => ids.at(-1));
  if (tail && (!last[0] || last.some((id) => id !== last[0]))) return { why: [`the text under the conflict would move to another row: "${tail.trim().slice(0, 80)}"`] };
  return { lines };
}

/** The line after a conflict when it belongs to the row above it: indented, or text without an empty line in between. */
function tailOf(lines, from) {
  let i = from;
  while (i < lines.length && !lines[i].trim()) i++;
  const next = lines[i] ?? '';
  if (/^\s/u.test(next)) return next;
  return i > from || !next || /^(?:- |#)/u.test(next) ? null : next;
}

const MAX = 32 * 1024 * 1024;
/** git's own three-way merge, with only its conflicts settled here. Returns {text, settled} or {why: [...]}. */
export function mergeBacklog({ base, branch, develop }) {
  const all = [base, branch, develop];
  if (all.some((t) => t.length > MAX)) return { why: ['the file is too large to be a backlog'] };
  if (all.some((t) => t.includes('\uFFFD'))) return { why: ['the file holds bytes that are not readable text'] };
  // Longer than any run of these characters in the text, so that no line of the text can look like a marker.
  let size = 40;
  for (const t of all) for (const [run] of t.matchAll(/<{40,}|={40,}|>{40,}|\|{40,}/gu)) size = Math.max(size, run.length + 1);
  if (size > 1000) return { why: ['the file holds a line that looks like a conflict marker'] };
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'merge-backlog-'));
  let merged;
  try {
    const files = Object.entries({ branch, base, develop }).map(([name, text]) => {
      const file = path.join(dir, name); fs.writeFileSync(file, text.replaceAll('\r\n', '\n')); return file;
    });
    merged = spawnSync('git', ['merge-file', '-p', '--diff3', `--marker-size=${size}`, '-L', 'branch', '-L', 'base', '-L', 'develop', ...files], { encoding: 'utf8', windowsHide: true, timeout: 20_000, maxBuffer: 256 * 1024 * 1024 });
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
  if (merged.error || merged.status === null || merged.status < 0 || merged.status > 127) return { why: [`git could not merge the file: ${merged.error?.message ?? merged.stderr}`] };
  const mark = (c) => c.repeat(size);
  const out = []; const why = []; let hunk = null; let side = null; let settled = 0;
  const read = merged.stdout.split('\n');
  for (const [i, line] of read.entries()) {
    if (line === `${mark('<')} branch`) { hunk = { branch: [], base: [], develop: [] }; side = 'branch'; }
    else if (hunk && line === `${mark('|')} base`) side = 'base';
    else if (hunk && line === mark('=')) side = 'develop';
    else if (hunk && line === `${mark('>')} develop`) {
      const r = settleHunk(hunk, tailOf(read, i + 1));
      for (const x of r.why ?? r.lines) (r.why ? why : out).push(x); // Not push(...x): a very long list overflows the stack.
      if (!r.why) settled++;
      hunk = null;
    } else (hunk ? hunk[side] : out).push(line);
  }
  if (hunk || settled + why.length < Math.min(merged.status, 1)) why.push('the conflict markers could not be read');
  if (why.length) return { why };
  const text = out.join('\n');
  // The same number taken on both sides in different places does not conflict for git, but it is the same mistake.
  const twice = findDuplicateIds(text).map((d) => `${d.id} is defined twice after the merge: one of them needs a new number`);
  return twice.length ? { why: twice } : { text, settled };
}

/** What makes each generated file again. Any other file is solved by hand. */
const MAKE = {
  'internal/codemode/bindings/testdata/unravis.d.ts': 'go test ./internal/codemode/bindings -update',
  'internal/mcp/testdata/catalog.sha256': 'go test ./internal/mcp -run TestCatalogDigest -update',
  'internal/clicore/cmdtree/testdata/followups.golden': 'UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run ParityCompareAndFollowUps',
  'internal/clicore/cmdtree/testdata/adapter-contracts.golden': 'UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run SnapshotAdapterContracts',
  'internal/capdata/llms.txt': 'go test ./internal/capabilities -run TestUpdateGolden -update',
  'internal/capdata/capabilities.json': 'go test ./internal/capabilities -run TestUpdateGolden -update',
  'docs/llms.txt': 'go test ./internal/capabilities -run TestUpdateGolden -update',
};
/** What to do about each conflicted file of a merge of develop, one line each. `r` is what mergeBacklog said, if the backlog is one of them. */
export function nextSteps(files, r) {
  return files.map((file) => {
    if (file === FILE) return r?.why ? `${file}: a person has to decide: ${r.why.join('; ')}` : `${file}: run node tools/ci/merge-backlog.mjs, it settles this one`;
    if (Object.hasOwn(MAKE, file)) return `${file}: generated; take develop's (git checkout --theirs -- ${file}), then make it again once the code is merged: ${MAKE[file]}`;
    return `${file}: solve by hand`;
  });
}

export function main({ cwd = process.cwd(), out = console.log, err = console.error } = {}) {
  const git = (...args) => spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true, maxBuffer: 256 * 1024 * 1024 });
  const top = git('rev-parse', '--show-toplevel').stdout.trim();
  const stages = git('ls-files', '-u', '--', `:/${FILE}`).stdout.trim().split('\n').filter(Boolean).map((l) => /^\d+ ([0-9a-f]+) (\d)/u.exec(l));
  if (!stages.length) { out(`${FILE} has no conflict to settle`); return 0; }
  if (git('merge-base', '--is-ancestor', 'MERGE_HEAD', 'origin/develop').status !== 0) { err('Not settled: only a merge of origin/develop into a branch can be settled here (no rebase, no other branch).'); return 1; }
  // AUTO_MERGE is what git itself wrote into the folder. Anything else is somebody's work on this conflict. The names behind the markers do not
  // count: `git checkout --merge`, the way to start over, writes other ones. Git's names have no spaces: more words are somebody's note.
  const plain = (s) => s.replace(/\r\n/gu, '\n').replace(/^([<|>])\1{6} (?:\S+|merged common ancestors)$/gmu, (m) => m.slice(0, 7));
  const wrote = git('rev-parse', '--verify', '--quiet', `AUTO_MERGE:${FILE}`).stdout.trim();
  if (!wrote || !fs.existsSync(path.join(top, FILE)) || plain(fs.readFileSync(path.join(top, FILE), 'utf8')) !== plain(git('cat-file', 'blob', wrote).stdout)) { err(`Not settled: ${FILE} was already edited after the merge, and that work would be lost. Finish it by hand, or start over with \`git checkout --merge -- ${FILE}\` only if it can go.`); return 1; }
  const blob = Object.fromEntries(stages.map(([, sha, n]) => [n, git('cat-file', 'blob', sha).stdout]));
  if (!blob[1] || !blob[2] || !blob[3]) { err(`Not settled: ${FILE} is missing on one side.`); return 1; }
  const r = mergeBacklog({ base: blob[1], branch: blob[2], develop: blob[3] });
  if (r.why) { err(`Not settled, nothing was changed. A person has to decide:\n${r.why.map((w) => `- ${w}`).join('\n')}`); return 1; }
  fs.writeFileSync(path.join(top, FILE), r.text);
  if (git('add', '--', `:/${FILE}`).status !== 0) { err(`${FILE} is settled but could not be staged.`); return 1; }
  const left = git('diff', '--name-only', '--diff-filter=U').stdout.trim();
  out(`${FILE} is settled and staged (${r.settled} conflict${r.settled === 1 ? '' : 's'}).${left ? ` Still in conflict: ${left.split('\n').join(', ')}.` : ' Look at it with `git diff --cached origin/develop -- docs/BACKLOG.md`, then `git commit --no-edit`.'}`);
  return 0;
}
if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) process.exitCode = main();
