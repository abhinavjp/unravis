#!/usr/bin/env node
// Finds, before a push, the release list problem that release-scope.yml would report on the pull request (BL-1301).
// The same check runs on the base's backlog and scope file and on this branch's. Only a problem that the base does not have
// fails: one that develop already has must not stop everybody's push.
// Rule S2 (an item in the scope has an implementing commit) is left to GitHub: it reads the history of every item, which takes minutes.
//
//   node tools/ci/check-scope-own.mjs --base <ref>     exit 0 ok, 1 problems (one per line), 2 could not run
import { execFileSync } from 'node:child_process'
import { pathToFileURL } from 'node:url'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { defaultTargetFromTags, evaluateScopeStatus, loadDefaultDeps } from '../release/scope-status.mjs'

const FILES = ['docs/BACKLOG.md', 'docs/requirements/rc-scope.json']
const git = (args, cwd = process.cwd()) =>
  execFileSync('git', args, { cwd, encoding: 'utf8', maxBuffer: 1 << 27, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] })

/** The problems that were not there before. Two equal ones count as two. */
export function newProblems(before, after) {
  const left = [...before]
  return after.filter((p) => { const i = left.indexOf(p); if (i < 0) return true; left.splice(i, 1); return false })
}

/**
 * GitHub checks the merge of the pull request, whose first parent is the base. Here the base is merged into the branch, so
 * the list of merged pull requests is read from the base and not from HEAD.
 */
export const asOnGitHub = (run, base) => (args, cwd) =>
  run(args.includes('--first-parent') ? args.map((a) => (a === 'HEAD' ? base : a)) : args, cwd)

export const withoutS2 = (check) => (opts) => check({ ...opts, only: opts.only.filter((r) => r !== 'S2') })

/** Some messages name the file they read. The two copies lie in different folders, so the name must be the one in the repo. */
export const withRepoPaths = (problems, copies) =>
  problems.map((p) => copies.reduce((text, copy, i) => text.replaceAll(copy, FILES[i]), p))

export async function ownScopeProblems({ base, target, now = new Date(), cwd = process.cwd(), deps }) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scope-own-'))
  try {
    const at = async (ref, name) => {
      const paths = FILES.map((f) => {
        const to = path.join(dir, name, path.basename(f))
        fs.mkdirSync(path.dirname(to), { recursive: true })
        fs.writeFileSync(to, git(['show', `${ref}:${f}`], cwd))
        return to
      })
      const { report } = await evaluateScopeStatus({ target, now, cwd, backlogPath: paths[0], scopePath: paths[1], deps: { ...deps, execGit: asOnGitHub(deps.execGit, base), checkRequirements: withoutS2(deps.checkRequirements) } })
      return withRepoPaths(report.hardProblems, paths)
    }
    return newProblems(await at(base, 'base'), await at('HEAD', 'head'))
  } finally { fs.rmSync(dir, { recursive: true, force: true }) }
}

async function main(argv) {
  const base = argv.includes('--base') ? argv[argv.indexOf('--base') + 1] : ''
  if (!base) { console.error('usage: check-scope-own.mjs --base <ref>'); return 2 }
  if (!git(['diff', '--name-only', base, 'HEAD', '--', ...FILES]).trim()) return 0
  const target = defaultTargetFromTags()
  if (target === null) { console.error('no v*-rc.* tag found, so the next release is not known'); return 2 }
  const mine = await ownScopeProblems({ base, target, deps: await loadDefaultDeps() })
  for (const p of mine) console.log(p)
  return mine.length ? 1 : 0
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { process.exitCode = await main(process.argv.slice(2)) } catch (e) { console.error(e.message); process.exitCode = 2 }
}
