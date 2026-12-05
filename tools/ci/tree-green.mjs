// The full-CI proof protocol. GitHub is the source of the run's identity and conclusion.
import { execFile, execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtemp, rm, rmdir, writeFile, appendFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { promisify } from 'node:util'

const exec = promisify(execFile)
const master = 'refs/heads/master'
const week = 7 * 24 * 60 * 60 * 1000
const gitHash = /^[a-f0-9]{40}$/
const sha256 = /^[a-f0-9]{64}$/
const runId = /^[1-9][0-9]{0,19}$/
const workflowPath = /^\.github\/workflows\/ci\.yml(?:@.+)?$/
const no = reason => ({ reuse: false, reason })
const validId = id => (typeof id === 'string' || Number.isSafeInteger(id)) && runId.test(String(id))

export const heavyJobs = [
  'web', 'go-tests', 'go-race', 'package', 'package-checks',
  'desktop-sidecar', 'linux-lint', 'linux-tests', 'powershell-syntax',
]

export function canReuse({ event, ref, disabled, local }) {
  return event === 'push' && ref === master && !disabled && !local
}

function sourceEvent({ event, ref }) {
  return (event === 'push' && ref === master) || (event === 'pull_request' && /^refs\/pull\/\d+\/merge$/.test(ref))
}

function candidateRun(run) {
  return (run.event === 'pull_request' || (run.event === 'push' && run.head_branch === 'master'))
}

function sameFiles(proof, current) {
  return proof.workflow_sha256 === current.workflow_sha256 && proof.local_ci_sha256 === current.local_ci_sha256
}

function validJobs(jobs, heavyResult) {
  return jobs && Object.keys(jobs).length === heavyJobs.length + 2 &&
    jobs.changes === 'success' && jobs['linux-gates'] === 'success' &&
    heavyJobs.every(job => jobs[job] === heavyResult)
}

export function makeProof(current, needs, reusedFrom, now) {
  const jobs = Object.fromEntries(Object.entries(needs).map(([name, value]) => [name, value.result]))
  const { outputs } = needs.changes
  if (outputs.code !== 'true' || outputs.run_go !== 'true' || outputs.selected !== 'false' || !validJobs(jobs, reusedFrom ? 'skipped' : 'success')) {
    if (reusedFrom) throw new Error('the reuse run did not have the expected job results')
    return null
  }
  if (!reusedFrom && (!sourceEvent(current) || current.run_attempt !== 1)) return null
  const { tree, base, commit, run_id, run_attempt, event, ref, workflow_sha256, local_ci_sha256 } = current
  return {
    schema: 1, tree, base, commit, run_id, run_attempt, event, ref, workflow_sha256, local_ci_sha256,
    jobs, full: !reusedFrom, created: new Date(now).toISOString(),
    ...(reusedFrom ? { reused_from: reusedFrom } : {}),
  }
}

function fresh(timestamp, now) {
  const age = now - Date.parse(timestamp)
  return age >= 0 && age <= week
}

// GitHub may identify a PR run by its head SHA while checkout uses the synthetic merge.
export function validateSource(current, proof, run, commit, now) {
  const id = String(run.id)
  if (proof.schema !== 1 || proof.full !== true || 'reused_from' in proof || !validJobs(proof.jobs, 'success')) {
    throw new Error(`run ${id} has no full job proof`)
  }
  if (!validId(proof.run_id) || String(proof.run_id) !== id || proof.run_attempt !== 1 || proof.run_attempt !== run.run_attempt ||
      run.status !== 'completed' || run.conclusion !== 'success' || !workflowPath.test(run.path) ||
      !candidateRun(run) || proof.event !== run.event || !sourceEvent(proof) ||
      !fresh(proof.created, now) || !fresh(run.created_at, now) || Date.parse(proof.created) < Date.parse(run.created_at)) {
    throw new Error(`run ${id} does not match its successful CI run and attempt`)
  }
  if (proof.tree !== current.tree || !sameFiles(proof, current) || proof.base !== current.base) {
    throw new Error(`run ${id} has different tree, workflow files or lint base`)
  }
  const parents = commit.parents?.map(parent => parent.sha)
  if (commit.sha !== proof.commit || commit.tree?.sha !== proof.tree || parents?.[0] !== proof.base ||
      (proof.event === 'push' ? run.head_sha !== proof.commit :
        parents.length !== 2 || ![proof.commit, parents[1]].includes(run.head_sha))) {
    throw new Error(`run ${id} does not identify the checked-out commit and tree`)
  }
}

export async function findProof(current, api, now, verifyId) {
  try {
    if (!canReuse(current)) return no('reuse is disabled or this is outside a master push')
    if (!gitHash.test(current.base) || !gitHash.test(current.tree) ||
        !sha256.test(current.workflow_sha256) || !sha256.test(current.local_ci_sha256)) {
      return no('could not identify the checkout and lint base')
    }
    if (verifyId !== undefined && (!validId(verifyId) || String(verifyId) === current.run_id)) return no('invalid proof run ID')

    const runs = verifyId ? [{ id: verifyId }] : (await api.runs(now)).slice(0, 40).filter(run => {
      if (!validId(run.id) || typeof run.event !== 'string') throw new Error('invalid CI run list')
      return String(run.id) !== current.run_id && candidateRun(run)
    })
    let match
    // Read every candidate in the window so conflicting evidence cannot be hidden by an earlier hit.
    for (let i = 0; i < runs.length; i += 8) {
      const results = await Promise.all(runs.slice(i, i + 8).map(async ({ id }) => {
        const proof = await api.proof(id)
        if (proof === null) return null
        if (!proof || !gitHash.test(proof.tree) || ![true, false].includes(proof.full)) {
          throw new Error(`invalid tree-proof in run ${id}`)
        }
        if (proof.tree !== current.tree || proof.full === false) return null
        if (!sameFiles(proof, current)) throw new Error(`run ${id} conflicts with the checked-out workflow hashes`)
        if (proof.base !== current.base) return null
        if (!fresh(proof.created, now)) return null
        if (!gitHash.test(proof.commit)) throw new Error(`run ${id} has an invalid proof commit`)
        const [run, commit] = await Promise.all([api.run(id), api.commit(proof.commit)])
        if (!validId(run.id) || String(run.id) !== String(id)) throw new Error(`GitHub returned a different run for ${id}`)
        validateSource(current, proof, run, commit, now)
        return String(id)
      }))
      match ??= results.find(Boolean)
    }
    return match ? { reuse: true, proof_run: match, tree: current.tree } : no('no recent matching full CI proof')
  } catch (error) {
    return no(error.message)
  }
}

function checkout(env) {
  const git = (...args) => execFileSync('git', args, { stdio: ['ignore', 'pipe', 'ignore'], timeout: 5000 })
  const commit = git('rev-parse', 'HEAD').toString().trim()
  if (commit !== env.GITHUB_SHA || !gitHash.test(commit) || !validId(env.GITHUB_RUN_ID)) {
    throw new Error('checkout does not match the GitHub run')
  }
  // Read the raw parent header because a depth-one checkout hides it from revision walks.
  const headers = git('cat-file', 'commit', 'HEAD').toString().split('\n\n', 1)[0]
  const firstParent = headers.match(/^parent ([a-f0-9]{40})$/m)?.[1] ?? ''
  const base = env.GITHUB_EVENT_NAME === 'pull_request' && env.GITHUB_BASE_REF === 'master' ? firstParent :
    env.CI_PUSH_BEFORE === firstParent ? firstParent : ''
  const hash = file => createHash('sha256').update(git('show', `HEAD:${file}`)).digest('hex')
  return {
    event: env.GITHUB_EVENT_NAME, ref: env.GITHUB_REF, base, commit,
    run_id: env.GITHUB_RUN_ID, run_attempt: Number(env.GITHUB_RUN_ATTEMPT),
    tree: git('rev-parse', 'HEAD^{tree}').toString().trim(),
    workflow_sha256: hash('.github/workflows/ci.yml'), local_ci_sha256: hash('.github/local-ci.yml'),
  }
}

function github(repo) {
  if (!/^[\w.-]+\/[\w.-]+$/.test(repo)) throw new Error('missing or invalid GitHub repository')
  const signal = AbortSignal.timeout(30_000)
  const run = async (tool, args) => {
    try {
      return (await exec(tool, args, { encoding: 'buffer', signal, timeout: 8000, maxBuffer: 2 << 20 })).stdout
    } catch {
      throw new Error(`${tool} could not read GitHub CI proof data`)
    }
  }
  const request = path => run('gh', ['api', `repos/${repo}/${path}`])
  const json = async path => JSON.parse(await request(path))
  return {
    runs: async now => {
      const since = new Date(now - week).toISOString()
      const runs = await Promise.all(['pull_request', 'push'].map(async event => {
        const response = await json(`actions/workflows/ci.yml/runs?status=success&event=${event}&per_page=40&created=%3E%3D${since}`)
        if (!Array.isArray(response.workflow_runs) || response.workflow_runs.some(run => !fresh(run.created_at, now))) {
          throw new Error('invalid CI run list')
        }
        return response.workflow_runs
      }))
      return runs.flat().sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
    },
    run: id => json(`actions/runs/${id}`),
    commit: sha => json(`git/commits/${sha}`),
    proof: async id => {
      const list = await json(`actions/runs/${id}/artifacts?name=tree-proof&per_page=100`)
      if (!Array.isArray(list.artifacts) || list.total_count !== list.artifacts.length) throw new Error('invalid CI artifact list')
      const artifacts = list.artifacts.filter(artifact => artifact.name === 'tree-proof')
      if (artifacts.length === 0) return null
      if (artifacts.length !== 1) throw new Error(`run ${id} has ambiguous tree-proof artifacts`)
      const artifact = artifacts[0]
      if (artifact.expired === true) return null
      if (artifact.expired !== false || !validId(artifact.id) ||
          !Number.isSafeInteger(artifact.size_in_bytes) || artifact.size_in_bytes < 1 || artifact.size_in_bytes > 32768) {
        throw new Error(`run ${id} has invalid tree-proof artifact metadata`)
      }
      const zip = await request(`actions/artifacts/${artifact.id}/zip`)
      const dir = await mkdtemp(join(tmpdir(), 'tree-green-'))
      try {
        const file = join(dir, 'proof.zip')
        await writeFile(file, zip)
        return JSON.parse(await run('unzip', ['-p', file, 'tree-proof.json']))
      } finally {
        await rm(join(dir, 'proof.zip'), { force: true })
        await rmdir(dir)
      }
    },
  }
}

async function main([command], env) {
  const context = {
    event: env.GITHUB_EVENT_NAME, ref: env.GITHUB_REF,
    disabled: env.CI_DISABLE_TREE_REUSE?.toLowerCase() === 'true', local: env.LOCAL_CI_RUNNER === 'true',
  }
  if (command === 'lookup') {
    let result
    try {
      if (!canReuse(context)) result = no('reuse is disabled or this is outside a master push')
      else if (!env.GH_TOKEN?.trim()) result = no('GitHub Actions read token is missing')
      else result = await findProof({ ...checkout(env), ...context }, github(env.GITHUB_REPOSITORY), Date.now())
    } catch (error) {
      result = no(error.message)
    }
    console.log(JSON.stringify(result))
    return
  }
  if (command !== 'verify-and-write') throw new Error('expected lookup or verify-and-write')
  if (context.local) return
  const reuse = env.CI_REUSE === 'true'
  if (!reuse && (!sourceEvent(context) || env.GITHUB_RUN_ATTEMPT !== '1')) return
  const current = { ...checkout(env), ...context }
  if (!current.base && !reuse) return
  const now = Date.now()
  let verified
  if (reuse) {
    if (!env.CI_PROOF_RUN || !env.GH_TOKEN?.trim()) throw new Error('missing proof run ID or GitHub Actions read token')
    verified = await findProof(current, github(env.GITHUB_REPOSITORY), now, env.CI_PROOF_RUN)
    if (!verified.reuse) throw new Error(`could not re-verify CI proof ${env.CI_PROOF_RUN}: ${verified.reason}`)
  }
  const proof = makeProof(current, JSON.parse(env.CI_NEEDS), verified?.proof_run, Date.now())
  if (!proof) return
  await writeFile(join(env.RUNNER_TEMP, 'tree-proof.json'), JSON.stringify(proof, null, 2) + '\n')
  if (verified) {
    const message = `Reused full CI run ${verified.proof_run} for tree ${current.tree}.`
    console.log(message)
    await appendFile(env.GITHUB_STEP_SUMMARY, `### CI tree proof\n\n${message} [Source run](https://github.com/${env.GITHUB_REPOSITORY}/actions/runs/${verified.proof_run})\n`)
  }
  await appendFile(env.GITHUB_OUTPUT, 'written=true\n')
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    await main(process.argv.slice(2), process.env)
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  }
}
