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
const isGitHash = value => typeof value === 'string' && gitHash.test(value)
class ProofError extends Error {}
const logText = message => message.replace(/[\r\n\u0085\u2028\u2029]+/g, ' ').replace(/:{2,}/g, ' ')
const reasonFor = (error, fallback) => error instanceof ProofError ? logText(error.message) : fallback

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
    if (reusedFrom) throw new ProofError('the reuse run did not have the expected job results')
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
async function validateSource(proof, run, commit, now, api) {
  const id = String(run.id)
  if (proof.schema !== 1 || proof.full !== true || 'reused_from' in proof || !validJobs(proof.jobs, 'success')) {
    throw new ProofError(`run ${id} has no full job proof`)
  }
  if (!validId(proof.run_id) || String(proof.run_id) !== id || proof.run_attempt !== 1 || proof.run_attempt !== run.run_attempt ||
      run.status !== 'completed' || run.conclusion !== 'success' || !workflowPath.test(run.path) ||
      !candidateRun(run) || proof.event !== run.event || !sourceEvent(proof) ||
      !fresh(proof.created, now) || !fresh(run.created_at, now) || Date.parse(proof.created) < Date.parse(run.created_at)) {
    throw new ProofError(`run ${id} does not match its successful CI run and attempt`)
  }
  const parents = commit.parents?.map(parent => parent.sha)
  if (!isGitHash(run.head_sha) || commit.sha !== proof.commit || commit.tree?.sha !== proof.tree || parents?.[0] !== proof.base ||
      (proof.event === 'push' ? run.head_sha !== proof.commit :
        parents.length !== 2 || ![proof.commit, parents[1]].includes(run.head_sha))) {
    throw new ProofError(`run ${id} does not identify the checked-out commit and tree`)
  }
  if (proof.event === 'pull_request') {
    if (!api.repo || run.head_repository?.full_name !== api.repo) {
      throw new ProofError(`run ${id} has a different or missing PR head repository`)
    }
    const repoId = run.repository?.id
    const branch = run.head_branch
    const promotionError = () => new ProofError(`run ${id} does not identify a same-repository promotion PR into master`)
    if (typeof branch !== 'string' || (branch !== 'develop' && !/^promote\/[0-9a-f]{7,40}$/.test(branch)) ||
        run.repository?.full_name !== api.repo || !Number.isSafeInteger(repoId) || repoId < 1) {
      throw promotionError()
    }
    // GitHub empties run.pull_requests once the PR merges, and reuse happens on the push after the merge,
    // so the PR binding comes from the commit's associated PRs instead. The base SHA is bound by parents[0] and merge-tree.
    let pulls
    try {
      pulls = await api.pullsForCommit(run.head_sha)
    } catch {
      throw new ProofError(`run ${id} could not read the promotion PR for its head commit`)
    }
    if (!Array.isArray(pulls) || pulls.length >= 100) throw promotionError()
    // A malformed entry fails the candidate rather than being filtered away.
    if (!pulls.every(pr => pr && typeof pr === 'object' && isGitHash(pr.head?.sha))) throw promotionError()
    const requests = pulls.filter(pr => pr.head.sha === run.head_sha)
    if (requests.length === 0 ||
        !requests.every(pr => typeof pr.merged_at === 'string' && Number.isFinite(Date.parse(pr.merged_at)) &&
          pr.base?.ref === 'master' && pr.base.repo?.id === repoId &&
          pr.head.ref === branch && pr.head.repo?.id === repoId)) {
      throw promotionError()
    }
    const ownerLogin = run.repository.owner?.login
    const matchesOwner = login => typeof login === 'string' && login.toLowerCase() === ownerLogin.toLowerCase()
    if (typeof ownerLogin !== 'string' || !ownerLogin.trim() || !matchesOwner(run.actor?.login) ||
        (Object.hasOwn(run, 'triggering_actor') && !matchesOwner(run.triggering_actor?.login))) {
      throw new ProofError(`run ${id} requires the repository owner's login for PR evidence`)
    }
    if (api.mergeTree(proof.base, run.head_sha) !== proof.tree) {
      throw new ProofError(`run ${id} has a different recomputed PR merge tree`)
    }
  }
}

export function mergePullRequest(base, head, cwd = process.cwd()) {
  const git = (args, timeout = 8000) => execFileSync('git', ['--no-replace-objects', ...args], {
    cwd, env: { ...process.env, GIT_TERMINAL_PROMPT: '0' },
    encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], timeout,
  }).trim()
  try {
    const shallowCheck = ['rev-parse', '--is-shallow-repository']
    const shallow = git(shallowCheck) === 'true'
    const history = shallow ? ['--unshallow'] : []
    git(['fetch', '--no-tags', '--no-write-fetch-head', ...history, 'origin', base, head], shallow ? 120_000 : 8000)
    if (shallow && git(shallowCheck) !== 'false') throw new Error('incomplete history')
    return git(['-c', 'merge.renames=true', '-c', 'diff.renames=true', '-c', 'diff.renameLimit=0', '-c', 'merge.renameLimit=0',
      'merge-tree', '--write-tree', base, head])
  } catch {
    throw new ProofError('could not fetch or recompute the PR merge tree')
  }
}

export async function findProof(current, api, now, verifyId) {
  try {
    if (!canReuse(current)) return no('reuse is disabled or this is outside a master push')
    if (!isGitHash(current.base) || !isGitHash(current.tree) ||
        !sha256.test(current.workflow_sha256) || !sha256.test(current.local_ci_sha256)) {
      return no('could not identify the checkout and lint base')
    }
    if (verifyId !== undefined && (!validId(verifyId) || String(verifyId) === current.run_id)) return no('invalid proof run ID')

    const runs = verifyId ? [{ id: verifyId }] : (await api.runs(now)).slice(0, 40).filter(run => {
      if (!validId(run.id) || typeof run.event !== 'string') throw new ProofError('invalid CI run list')
      return String(run.id) !== current.run_id && candidateRun(run)
    })
    let match
    let conflicting = false
    let reason = 'no recent matching full CI proof'
    // Read every candidate in the window so conflicting evidence cannot be hidden by an earlier hit.
    for (let i = 0; i < runs.length; i += 8) {
      const results = await Promise.all(runs.slice(i, i + 8).map(async ({ id }) => {
        try {
          const proof = await api.proof(id)
          if (proof === null) return {}
          if (!proof || !isGitHash(proof.tree) || typeof proof.full !== 'boolean') {
            throw new ProofError('invalid tree-proof')
          }
          if (!proof.full) return {}
          if (proof.tree !== current.tree) return { reason: 'proof has a different checked-out tree' }
          if (!isGitHash(proof.base) || typeof proof.created !== 'string' || !Number.isFinite(Date.parse(proof.created))) {
            throw new ProofError('invalid proof lint base or timestamp')
          }
          if (proof.base !== current.base) return { reason: 'proof has a different lint base' }
          if (!fresh(proof.created, now)) return { reason: 'proof is outside the seven-day window' }
          if (!isGitHash(proof.commit) || typeof proof.workflow_sha256 !== 'string' || !sha256.test(proof.workflow_sha256) ||
              typeof proof.local_ci_sha256 !== 'string' || !sha256.test(proof.local_ci_sha256)) {
            throw new ProofError('invalid proof commit or workflow hashes')
          }
          const [run, commit] = await Promise.all([api.run(id), api.commit(proof.commit)])
          if (!validId(run.id) || String(run.id) !== String(id)) throw new ProofError('GitHub returned a different run')
          await validateSource(proof, run, commit, now, api)
          if (!sameFiles(proof, current)) {
            const reason = 'proof conflicts with the checked-out workflow hashes'
            console.error(logText(`Skipping CI proof from run ${id}: ${reason}`))
            return { reason, conflicting: true }
          }
          return { id: String(id) }
        } catch (error) {
          const reason = reasonFor(error, 'could not read or validate tree-proof data')
          console.error(logText(`Skipping CI proof from run ${id}: ${reason}`))
          return { reason }
        }
      }))
      for (const result of results) {
        match ??= result.id
        if (result.reason) reason = result.reason
        conflicting ||= result.conflicting === true
      }
    }
    if (conflicting) return no('proof conflicts with the checked-out workflow hashes')
    return match ? { reuse: true, proof_run: match, tree: current.tree } : no(reason)
  } catch (error) {
    return no(reasonFor(error, 'could not read CI proof candidates'))
  }
}

function checkout(env) {
  const git = (...args) => execFileSync('git', args, { stdio: ['ignore', 'pipe', 'ignore'], timeout: 5000 })
  const commit = git('rev-parse', 'HEAD').toString().trim()
  if (commit !== env.GITHUB_SHA || !gitHash.test(commit) || !validId(env.GITHUB_RUN_ID)) {
    throw new ProofError('checkout does not match the GitHub run')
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
  if (!/^[\w.-]+\/[\w.-]+$/.test(repo)) throw new ProofError('missing or invalid GitHub repository')
  const signal = AbortSignal.timeout(30_000)
  const run = async (tool, args) => {
    try {
      return (await exec(tool, args, { encoding: 'buffer', signal, timeout: 8000, maxBuffer: 2 << 20 })).stdout
    } catch {
      throw new ProofError(`${tool} could not read GitHub CI proof data`)
    }
  }
  const request = path => run('gh', ['api', `repos/${repo}/${path}`])
  const json = async path => JSON.parse(await request(path))
  return {
    repo,
    mergeTree: mergePullRequest,
    runs: async now => {
      const since = new Date(now - week).toISOString()
      const runs = await Promise.all(['pull_request', 'push'].map(async event => {
        const response = await json(`actions/workflows/ci.yml/runs?status=success&event=${event}&per_page=40&created=%3E%3D${since}`)
        if (!Array.isArray(response.workflow_runs) || response.workflow_runs.some(run => !fresh(run.created_at, now))) {
          throw new ProofError('invalid CI run list')
        }
        return response.workflow_runs
      }))
      return runs.flat().sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
    },
    run: id => json(`actions/runs/${id}`),
    commit: sha => json(`git/commits/${sha}`),
    pullsForCommit: sha => json(`commits/${sha}/pulls?per_page=100`),
    proof: async id => {
      const list = await json(`actions/runs/${id}/artifacts?name=tree-proof&per_page=100`)
      if (!Array.isArray(list.artifacts) || list.total_count !== list.artifacts.length) throw new ProofError('invalid CI artifact list')
      const artifacts = list.artifacts.filter(artifact => artifact.name === 'tree-proof')
      if (artifacts.length === 0) return null
      if (artifacts.length !== 1) throw new ProofError('ambiguous tree-proof artifacts')
      const artifact = artifacts[0]
      if (artifact.expired === true) return null
      if (artifact.expired !== false || !validId(artifact.id) ||
          !Number.isSafeInteger(artifact.size_in_bytes) || artifact.size_in_bytes < 1 || artifact.size_in_bytes > 32768) {
        throw new ProofError('invalid tree-proof artifact metadata')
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

// Any value other than empty or 'false' disables reuse, so a typo fails safe.
export function disabledSwitch(value) {
  const text = (value ?? '').trim().toLowerCase()
  return text !== '' && text !== 'false'
}

async function main([command], env) {
  const context = {
    event: env.GITHUB_EVENT_NAME, ref: env.GITHUB_REF,
    disabled: disabledSwitch(env.CI_DISABLE_TREE_REUSE), local: env.LOCAL_CI_RUNNER === 'true',
  }
  if (command === 'lookup') {
    let result
    try {
      if (!canReuse(context)) result = no('reuse is disabled or this is outside a master push')
      else if (!env.GH_TOKEN?.trim()) result = no('GitHub Actions read token is missing')
      else result = await findProof({ ...checkout(env), ...context }, github(env.GITHUB_REPOSITORY), Date.now())
    } catch (error) {
      result = no(reasonFor(error, 'could not read the CI checkout'))
    }
    console.log(JSON.stringify(result))
    return
  }
  if (command !== 'verify-and-write') throw new ProofError('expected lookup or verify-and-write')
  if (context.local) return
  const reuse = env.CI_REUSE === 'true'
  if (!reuse && (!sourceEvent(context) || env.GITHUB_RUN_ATTEMPT !== '1')) return
  const current = { ...checkout(env), ...context }
  if (!current.base && !reuse) return
  const now = Date.now()
  let verified
  if (reuse) {
    if (!validId(env.CI_PROOF_RUN) || !env.GH_TOKEN?.trim()) throw new ProofError('missing or invalid proof run ID or GitHub Actions read token')
    verified = await findProof(current, github(env.GITHUB_REPOSITORY), now, env.CI_PROOF_RUN)
    if (!verified.reuse) throw new ProofError(`could not re-verify CI proof ${env.CI_PROOF_RUN}: ${verified.reason}`)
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
    console.error(reasonFor(error, 'could not verify or write CI tree proof'))
    process.exitCode = 1
  }
}
