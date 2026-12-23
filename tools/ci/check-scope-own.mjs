#!/usr/bin/env node
// Finds, before a push, the release list problem that release-scope.yml would report on the pull request (BL-1301).
// Only problems that name a backlog item this branch adds or changes fail: one that develop already has must not stop everybody's push.
//
//   node tools/ci/check-scope-own.mjs --base <ref>     exit 0 ok, 1 problems (one per line), 2 could not run
import { execFileSync, spawnSync } from 'node:child_process'
import { pathToFileURL, fileURLToPath } from 'node:url'
import path from 'node:path'

const FILES = ['docs/BACKLOG.md', 'docs/requirements/rc-scope.json']
const ID = /\bBL-[A-Z0-9]+(?:-[A-Z0-9]+)*/g

/** Backlog ids on the added and removed lines of a `git diff -U0`. */
export function changedIds(diff) {
  const lines = diff.split(/\r?\n/).filter((l) => /^[+-](?![+-]{2} )/.test(l))
  // An item's own id is the first on its line; the others there are only mentioned.
  return new Set(lines.flatMap((l) => (/^.\s*- \[/.test(l) ? (l.match(ID) || []).slice(0, 1) : l.match(ID) || [])))
}

/** The problems that name one of the ids. */
export const ownProblems = (problems, ids) => problems.filter((p) => (p.match(ID) || []).some((id) => ids.has(id)))

function main(argv) {
  const base = argv[argv.indexOf('--base') + 1]
  if (!argv.includes('--base') || !base) { console.error('usage: check-scope-own.mjs --base <ref>'); return 2 }
  const diff = execFileSync('git', ['diff', '-U0', base, 'HEAD', '--', ...FILES], { encoding: 'utf8', maxBuffer: 1 << 26, windowsHide: true })
  if (!diff.trim()) return 0
  const script = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'release', 'scope-status.mjs')
  const run = spawnSync(process.execPath, [script, '--json'], { encoding: 'utf8', maxBuffer: 1 << 26, windowsHide: true })
  let report
  try { report = JSON.parse(run.stdout) } catch { console.error(`scope-status could not run (exit ${run.status}): ${(run.stderr || '').trim().slice(0, 500)}`); return 2 }
  const mine = ownProblems(report.hardProblems, changedIds(diff))
  for (const p of mine) console.log(p)
  return mine.length ? 1 : 0
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { process.exitCode = main(process.argv.slice(2)) } catch (e) { console.error(e.message); process.exitCode = 2 }
}
