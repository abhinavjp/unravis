// Release gate for the hosted Blackbox clean-VM reliability harness (BL-1102).
// Verifies a successful workflow_dispatch run of blackbox-reliability.yml for the exact git tree being released
// (or for a tree that differs from it only in the generated web folders the promotion rebuilds, BL-1209).
// Reuses a recent verified run (within 7 days, triggered by the repo owner), waits on an in-flight run on the same SHA,
// or dispatches a new run on a temporary branch made at exactly that SHA: a run dispatched on develop tests whatever was merged
// last, so any merge after the candidate failed the tree check. Fail closed on every error.
import { execFile, execFileSync } from 'node:child_process'
import { mkdtemp, readFile, rm, stat } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { promisify } from 'node:util'

const exec = promisify(execFile)

export const WORKFLOW_FILE = 'blackbox-reliability.yml'
export const ARTIFACT_NAME = 'blackbox-reliability-evidence'
export const EXPECTATIONS_PATH = 'tools/blackbox-reliability/expectations.json'
export const DEFAULT_REPO = 'abhinavjp/unravis'
export const DEFAULT_OWNER = 'abhinavjp'
export const DEFAULT_WAIT_MINUTES = 55
export const MAX_ARTIFACT_BYTES = 5 * 1024 * 1024
export const MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000
const POLL_INTERVAL_MS = 30_000

const WORKFLOW_PATH_RE = /^\.github\/workflows\/blackbox-reliability\.yml(?:@.+)?$/
const GIT_HASH_RE = /^[0-9a-f]{40}$/
const RUN_ID_RE = /^[1-9][0-9]{0,19}$/
const REPO_RE = /^[\w.-]+\/[\w.-]+$/
const BRANCH_RE = /^(?!-)(?!.*\.\.)[A-Za-z0-9._/-]+$/
const EXPECTATION_RE = /^(pass|skip-ok|known-gap:FM-\w+)$/

// BL-1209 (docs/ci/CRITICAL-PATH.md): the promotion to master rebuilds and commits only the generated web folders
// (docs/pipeline/dist-on-promotion.md), so the master tree never equals the develop tree that the promotion verified and
// Release.ps1 used to run the ~10 minute harness a second time. A verified run is carried to another tree only when the two
// trees differ in nothing but these folders (exact case, no renames). None of them is an input of the harness: the workflow
// builds ./cmd/unravis-blackbox, which embeds nothing from them, and the harness scripts read none of them; the guard in
// test-check-blackbox-reliability.mjs fails when that stops being true.
export const CARRY_ONLY_PREFIXES = Object.freeze(['web/dist/', 'cmd/unravis-setup/ui/', 'cmd/unravis-lite/ui/'])

export function onlyGeneratedWebDiff(names) {
  if (!Array.isArray(names) || names.length === 0) return false
  return names.every(n => typeof n === 'string' && n.length > 0 && !n.includes('\\') && !n.split('/').includes('..') &&
    CARRY_ONLY_PREFIXES.some(p => n.startsWith(p) && n.length > p.length))
}

// The branch a run is dispatched on. Its name holds the commit, it is created there and never moved.
export const pinnedBranch = sha => `blackbox-check/${sha}`

class CheckError extends Error {
  constructor(message, code = 2) {
    super(message)
    this.code = code
  }
}

const validId = id => (typeof id === 'string' || Number.isSafeInteger(id)) && RUN_ID_RE.test(String(id))
const isGitHash = value => typeof value === 'string' && GIT_HASH_RE.test(value)
const isPlainObject = value => value !== null && typeof value === 'object' && !Array.isArray(value)
const stripBom = text => text.charCodeAt(0) === 0xfeff ? text.slice(1) : text
const cleanText = text => String(text ?? '').replace(/[\r\n\u0085\u2028\u2029]+/g, ' ').trim()

function isFresh(timestamp, nowMs) {
  const parsed = Date.parse(timestamp)
  if (!Number.isFinite(parsed)) return false
  const age = nowMs - parsed
  return age >= 0 && age <= MAX_AGE_MS
}

function actorMatchesOwner(run, owner) {
  const target = String(owner).toLowerCase()
  const login = Object.hasOwn(run, 'triggering_actor') ? run.triggering_actor?.login : run.actor?.login
  return typeof login === 'string' && login.trim().length > 0 && login.toLowerCase() === target
}

function repoMatches(run, repo) {
  return typeof run.repository?.full_name === 'string' && run.repository.full_name.toLowerCase() === repo.toLowerCase()
}

function parseExpectations(raw) {
  let obj
  if (typeof raw === 'string') {
    try { obj = JSON.parse(stripBom(raw)) } catch { throw new CheckError(`could not parse ${EXPECTATIONS_PATH}`, 2) }
  } else {
    obj = raw
  }
  if (!isPlainObject(obj)) throw new CheckError(`${EXPECTATIONS_PATH} must be a JSON object`, 2)
  const keys = Object.keys(obj)
  if (keys.length === 0) throw new CheckError(`${EXPECTATIONS_PATH} is empty`, 2)
  for (const id of keys) {
    if (!id || typeof obj[id] !== 'string' || !EXPECTATION_RE.test(obj[id])) {
      throw new CheckError(`${EXPECTATIONS_PATH} has invalid expectation for ${id}`, 2)
    }
  }
  return obj
}

function validateResults(rawText, expectedMap) {
  if (typeof rawText !== 'string' && !Buffer.isBuffer(rawText)) {
    return { ok: false, reason: 'results.json content is not readable text' }
  }
  const buf = Buffer.isBuffer(rawText) ? rawText : Buffer.from(rawText, 'utf8')
  if (buf.length === 0) return { ok: false, reason: 'results.json is empty' }
  if (buf.length > MAX_ARTIFACT_BYTES) return { ok: false, reason: `results.json exceeds ${MAX_ARTIFACT_BYTES} bytes` }
  let rows
  try {
    rows = JSON.parse(stripBom(buf.toString('utf8')))
  } catch {
    return { ok: false, reason: 'results.json is not valid JSON' }
  }
  if (!Array.isArray(rows) || rows.length === 0) {
    return { ok: false, reason: 'results.json must be a non-empty array of rows' }
  }
  const seen = new Set()
  const expectedIds = Object.keys(expectedMap)
  const expectedSet = new Set(expectedIds)
  for (const row of rows) {
    if (!isPlainObject(row) || typeof row.id !== 'string' || !row.id.trim()) {
      return { ok: false, reason: 'results.json contains a row without a valid id' }
    }
    if (seen.has(row.id)) {
      return { ok: false, reason: `duplicate scenario id ${row.id} in results.json` }
    }
    seen.add(row.id)
    if (!expectedSet.has(row.id)) {
      return { ok: false, reason: `unexpected extra scenario id ${row.id} in results.json` }
    }
    const exp = expectedMap[row.id]
    if (row.expectation !== undefined && row.expectation !== exp) {
      return { ok: false, reason: `scenario ${row.id} expectation mismatch (${row.expectation} vs ${exp})` }
    }
    if (row.verdict !== 'ok') {
      return { ok: false, reason: `scenario ${row.id} verdict is ${String(row.verdict)} (expected ok)` }
    }
    if (exp === 'pass' && row.status !== 'pass') {
      return { ok: false, reason: `scenario ${row.id} expects pass but status is ${String(row.status)}` }
    }
    if (exp === 'skip-ok' && row.status !== 'pass' && row.status !== 'skipped') {
      return { ok: false, reason: `scenario ${row.id} expects skip-ok but status is ${String(row.status)}` }
    }
    if (exp.startsWith('known-gap:') && row.status !== 'fail') {
      return { ok: false, reason: `scenario ${row.id} expects ${exp} (fail) but status is ${String(row.status)}` }
    }
  }
  for (const id of expectedIds) {
    if (!seen.has(id)) {
      return { ok: false, reason: `missing scenario id ${id} in results.json` }
    }
  }
  return { ok: true, count: rows.length }
}

async function verifyRunArtifact(api, run, expectedMap) {
  const id = String(run.id)
  let list
  try {
    list = await api.artifacts(id)
  } catch (err) {
    return { ok: false, reason: `run ${id}: could not list artifacts (${cleanText(err?.message)})`, apiError: true }
  }
  const items = Array.isArray(list) ? list : list?.artifacts
  if (!Array.isArray(items) || (list?.total_count !== undefined && list.total_count !== items.length)) {
    return { ok: false, reason: `run ${id}: invalid artifact list` }
  }
  const matches = items.filter(a => a && a.name === ARTIFACT_NAME)
  if (matches.length !== 1) {
    return { ok: false, reason: `run ${id}: expected exactly 1 ${ARTIFACT_NAME} artifact, found ${matches.length}` }
  }
  const artifact = matches[0]
  if (artifact.expired !== false) {
    return { ok: false, reason: `run ${id}: ${ARTIFACT_NAME} artifact is expired or has invalid expiry` }
  }
  if (!validId(artifact.id)) {
    return { ok: false, reason: `run ${id}: ${ARTIFACT_NAME} artifact has invalid id` }
  }
  if (!Number.isSafeInteger(artifact.size_in_bytes) || artifact.size_in_bytes < 1 || artifact.size_in_bytes > MAX_ARTIFACT_BYTES) {
    return { ok: false, reason: `run ${id}: ${ARTIFACT_NAME} artifact size ${String(artifact.size_in_bytes)} is invalid or exceeds ${MAX_ARTIFACT_BYTES} bytes` }
  }
  let rawResults
  try {
    rawResults = await api.downloadResults(id, artifact.id)
  } catch (err) {
    return { ok: false, reason: `run ${id}: could not download ${ARTIFACT_NAME} (${cleanText(err?.message)})` }
  }
  return validateResults(rawResults, expectedMap)
}

function checkRunMetadata(run, { repo, owner, nowMs, requireSuccess = true }) {
  if (!validId(run?.id)) return { ok: false, reason: 'invalid run id' }
  const id = String(run.id)
  if (run.event !== 'workflow_dispatch') return { ok: false, reason: `run ${id}: event is ${String(run.event)} (need workflow_dispatch)` }
  if (!repoMatches(run, repo)) return { ok: false, reason: `run ${id}: repository ${String(run.repository?.full_name)} does not match ${repo}` }
  if (run.path && !WORKFLOW_PATH_RE.test(run.path)) return { ok: false, reason: `run ${id}: unexpected workflow path ${String(run.path)}` }
  if (requireSuccess && (run.status !== 'completed' || run.conclusion !== 'success')) {
    return { ok: false, reason: `run ${id}: status=${String(run.status)} conclusion=${String(run.conclusion)}` }
  }
  if (!isFresh(run.created_at, nowMs)) return { ok: false, reason: `run ${id}: created_at ${String(run.created_at)} is outside the 7-day window` }
  if (!actorMatchesOwner(run, owner)) return { ok: false, reason: `run ${id}: triggering actor is not ${owner}` }
  if (!isGitHash(run.head_sha)) return { ok: false, reason: `run ${id}: invalid head_sha` }
  return { ok: true }
}

function runUrl(repo, id) {
  return `https://github.com/${repo}/actions/runs/${id}`
}

async function pollUntilComplete(api, runId, deadlineMs, now, sleep, pollMs) {
  while (true) {
    const run = await api.run(String(runId))
    if (!run || !validId(run.id)) throw new CheckError(`could not read run ${runId} status`, 2)
    if (run.status === 'completed') return run
    if (now() >= deadlineMs) throw new CheckError(`timed out waiting for run ${runId} to complete`, 2)
    await sleep(Math.min(pollMs, Math.max(0, deadlineMs - now())))
  }
}

export async function check(api, opts = {}) {
  const repo = opts.repo ?? api.repo ?? DEFAULT_REPO
  const owner = opts.owner ?? DEFAULT_OWNER
  const sha = opts.sha
  const ref = opts.ref
  const noDispatch = Boolean(opts.noDispatch)
  const waitMinutes = opts.waitMinutes ?? DEFAULT_WAIT_MINUTES
  const pollMs = opts.pollMs ?? POLL_INTERVAL_MS
  const now = api.now ?? (() => Date.now())
  const sleep = api.sleep ?? (ms => new Promise(resolve => setTimeout(resolve, ms)))
  const log = opts.log ?? (() => {})

  const result = (exitCode, verified, run, tree, reason, carriedFromTree = null) => ({
    exitCode,
    output: {
      verified,
      runId: run ? String(run.id) : null,
      runUrl: run ? (run.html_url || runUrl(repo, run.id)) : null,
      tree: tree ?? null,
      ...(carriedFromTree ? { carriedFromTree } : {}),
      reason,
    },
  })

  if (!REPO_RE.test(repo)) return result(2, false, null, null, `invalid repository ${String(repo)}`)
  if (!isGitHash(sha)) return result(2, false, null, null, `invalid commit sha ${String(sha)} (need 40-hex SHA)`)
  if (typeof ref !== 'string' || !BRANCH_RE.test(ref)) return result(2, false, null, null, `invalid ref ${String(ref)}`)
  if (typeof waitMinutes !== 'number' || !Number.isFinite(waitMinutes) || waitMinutes <= 0) {
    return result(2, false, null, null, `invalid wait-minutes ${String(waitMinutes)}`)
  }

  let tree
  let expectedMap
  try {
    tree = cleanText(await api.treeOf(sha))
    if (!isGitHash(tree)) throw new CheckError(`invalid tree hash for ${sha}`, 2)
    expectedMap = parseExpectations(await api.expectations(sha))
  } catch (err) {
    return result(2, false, null, tree ?? null, cleanText(err?.message) || `could not read git tree or ${EXPECTATIONS_PATH}`)
  }

  const nowMs = now()
  let runsList
  try {
    const raw = await api.runs({ status: 'success', event: 'workflow_dispatch' })
    runsList = Array.isArray(raw) ? raw : raw?.workflow_runs
    if (!Array.isArray(runsList)) throw new CheckError('invalid workflow run list', 2)
  } catch (err) {
    return result(2, false, null, tree, `could not list ${WORKFLOW_FILE} runs: ${cleanText(err?.message)}`)
  }

  const kept = []
  for (const r of runsList) {
    const meta = checkRunMetadata(r, { repo, owner, nowMs })
    if (!meta.ok) {
      log(`skip: ${meta.reason}`)
      continue
    }
    let runTree
    try {
      runTree = cleanText(await api.treeOf(r.head_sha))
    } catch {
      log(`skip: run ${r.id}: could not resolve tree for head_sha ${r.head_sha}`)
      continue
    }
    if (!isGitHash(runTree)) {
      log(`skip: run ${r.id}: invalid tree for head_sha ${r.head_sha}`)
      continue
    }
    if (runTree !== tree) {
      // Carry only across the promotion's generated-web rebuild; any other difference, or any doubt, is a mismatch.
      let names = null
      if (typeof api.diffNames === 'function') {
        try { names = await api.diffNames(r.head_sha, sha) } catch { names = null }
      }
      if (!onlyGeneratedWebDiff(names)) {
        log(`skip: run ${r.id}: tree mismatch (${runTree} vs ${tree})`)
        continue
      }
      kept.push({ run: r, carriedFromTree: runTree })
      continue
    }
    kept.push({ run: r, carriedFromTree: null })
  }
  // An exact tree beats a carried one; then the newest.
  kept.sort((a, b) => (a.carriedFromTree ? 1 : 0) - (b.carriedFromTree ? 1 : 0) ||
    Date.parse(b.run.created_at) - Date.parse(a.run.created_at))

  let lastRejectReason = null
  if (kept.length > 0) {
    const { run: newest, carriedFromTree } = kept[0]
    log(`candidate: checking newest matching run ${newest.id} for tree ${tree}`)
    const checkArtifact = await verifyRunArtifact(api, newest, expectedMap)
    if (checkArtifact.ok) {
      const reason = carriedFromTree
        ? `verified run ${newest.id} (${checkArtifact.count} scenarios ok) for tree ${carriedFromTree}, carried to tree ${tree}: the trees differ only in the generated web folders (${CARRY_ONLY_PREFIXES.join(', ')})`
        : `verified run ${newest.id} (${checkArtifact.count} scenarios ok) for tree ${tree}`
      log(reason)
      return result(0, true, newest, tree, reason, carriedFromTree)
    }
    lastRejectReason = checkArtifact.reason
    log(`ruled out newest run ${newest.id}: ${lastRejectReason}`)
  }

  if (noDispatch) {
    const reason = lastRejectReason
      ? `no usable run (${lastRejectReason}); would dispatch ${WORKFLOW_FILE} on ${ref}`
      : `no matching verified run for tree ${tree}; would dispatch ${WORKFLOW_FILE} on ${ref}`
    log(reason)
    return result(1, false, null, tree, reason)
  }

  const deadlineMs = now() + waitMinutes * 60_000

  // Look for an already queued or in-progress workflow_dispatch run on the same head_sha.
  let targetRun = null
  let pinned = null
  // Every way out of the dispatch and the wait goes through this. A run gets its commit when it is dispatched, so a run that is still
  // going does not need the branch, and a later call finds it by its commit.
  const unpin = async () => {
    if (!pinned) return
    try { await api.unpin(pinned) } catch (err) { log(`could not delete ${pinned}: ${cleanText(err?.message)}`) }
    pinned = null
  }
  try {
    for (const status of ['queued', 'in_progress']) {
      const raw = await api.runs({ status, event: 'workflow_dispatch' })
      const list = Array.isArray(raw) ? raw : raw?.workflow_runs
      if (!Array.isArray(list)) throw new CheckError(`invalid ${status} run list`, 2)
      const hit = list.find(r =>
        validId(r?.id) &&
        r.event === 'workflow_dispatch' &&
        repoMatches(r, repo) &&
        r.head_sha === sha &&
        actorMatchesOwner(r, owner),
      )
      if (hit) {
        targetRun = hit
        if (hit.head_branch === pinnedBranch(sha)) pinned = hit.head_branch   // left by a call that timed out
        log(`waiting on existing ${status} run ${hit.id} for ${sha}`)
        break
      }
    }
  } catch (err) {
    return result(2, false, null, tree, `could not check in-flight runs: ${cleanText(err?.message)}`)
  }

  let finished
  try {
    if (!targetRun) {
      const dispatchTimeMs = now()
      const pin = pinnedBranch(sha)
      log(`dispatching ${WORKFLOW_FILE} on ${pin} (candidate of ${ref})`)
      try {
        await api.pin(pin, sha)
        pinned = pin
        await api.dispatch(pin)
      } catch (err) {
        return result(2, false, null, tree, `failed to dispatch ${WORKFLOW_FILE} on ${pin}: ${cleanText(err?.message)}`)
      }
      while (!targetRun) {
        let recent
        try {
          const raw = await api.runs({ event: 'workflow_dispatch', branch: pin })
          recent = Array.isArray(raw) ? raw : raw?.workflow_runs
          if (!Array.isArray(recent)) throw new CheckError('invalid run list after dispatch', 2)
        } catch (err) {
          return result(2, false, null, tree, `could not find dispatched run: ${cleanText(err?.message)}`)
        }
        targetRun = recent
          .filter(r =>
            validId(r?.id) &&
            r.event === 'workflow_dispatch' &&
            r.head_branch === pin &&
            repoMatches(r, repo) &&
            Number.isFinite(Date.parse(r.created_at)) &&
            Date.parse(r.created_at) >= dispatchTimeMs - 5000,
          )
          .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))[0] ?? null
        if (!targetRun) {
          if (now() >= deadlineMs) {
            return result(2, false, null, tree, `timed out waiting for dispatched ${WORKFLOW_FILE} run on ${pin} to appear`)
          }
          await sleep(Math.min(pollMs, Math.max(0, deadlineMs - now())))
        }
      }
      log(`found dispatched run ${targetRun.id} on ${pin}`)
    }

    try {
      finished = await pollUntilComplete(api, targetRun.id, deadlineMs, now, sleep, pollMs)
    } catch (err) {
      return result(2, false, targetRun, tree, cleanText(err?.message) || `timed out waiting for run ${targetRun.id}`)
    }
  } finally {
    await unpin()
  }

  const finalMeta = checkRunMetadata(finished, { repo, owner, nowMs: now() })
  if (!finalMeta.ok) {
    return result(1, false, finished, tree, `dispatched run refused: ${finalMeta.reason}`)
  }
  let finishedTree
  try {
    finishedTree = cleanText(await api.treeOf(finished.head_sha))
  } catch {
    return result(2, false, finished, tree, `could not resolve tree for run ${finished.id} head_sha ${finished.head_sha}`)
  }
  if (!isGitHash(finishedTree) || finishedTree !== tree) {
    return result(1, false, finished, tree, `run ${finished.id} tree ${finishedTree} does not match candidate tree ${tree}`)
  }
  const finalArtifact = await verifyRunArtifact(api, finished, expectedMap)
  if (!finalArtifact.ok) {
    const code = finalArtifact.apiError ? 2 : 1
    return result(code, false, finished, tree, finalArtifact.reason)
  }
  const reason = `verified run ${finished.id} (${finalArtifact.count} scenarios ok) for tree ${tree}`
  log(reason)
  return result(0, true, finished, tree, reason)
}

// Waits between tries of a GitHub read. GitHub answered 503 for a moment during RC 98 and the release stopped for it.
const GH_READ_WAITS_MS = [5_000, 15_000, 45_000]

// A fault of GitHub or the network that may be gone on the next try. A 4xx answer is a real one and is never retried.
function passingGhFault(err) {
  const text = String(err?.stderr ?? '')
  if (/HTTP 4\d\d/.test(text)) return false
  return err?.killed === true || /HTTP 5\d\d|error connecting|timeout|timed out|connection reset|connection refused|forcibly closed|actively refused|did not properly respond|\bEOF\b|TLS handshake|no such host/i.test(text)
}

export function createGithubApi(repo = DEFAULT_REPO, deps = {}) {
  if (!REPO_RE.test(repo)) throw new CheckError(`invalid repository ${repo}`, 2)
  const execGh = deps.execGh ?? ((args, options) => exec('gh', args, { ...options, windowsHide: true }))
  const sleep = deps.sleep ?? (ms => new Promise(resolve => setTimeout(resolve, ms)))
  // waits: how long to wait before each further try. Only reads pass any; a write runs once, because a lost answer may still have worked.
  const runGh = async (args, timeoutMs = 30_000, waits = []) => {
    for (let tried = 1; ; tried++) {
      try {
        return (await execGh(args, { encoding: 'utf8', timeout: timeoutMs, maxBuffer: 8 << 20 })).stdout
      } catch (err) {
        if (tried <= waits.length && passingGhFault(err)) { await sleep(waits[tried - 1]); continue }
        const http = /HTTP \d{3}/.exec(String(err?.stderr ?? ''))?.[0]
        throw new CheckError(`gh ${args.slice(0, 3).join(' ')} failed${http ? ` (${http})` : ''}${tried > 1 ? ` after ${tried} attempts` : ''}`, 2)
      }
    }
  }
  const readGh = (args, timeoutMs) => runGh(args, timeoutMs, GH_READ_WAITS_MS)
  const git = (...args) => {
    try {
      return execFileSync('git', args, { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], timeout: 10_000 })
    } catch {
      throw new CheckError(`git ${args[0]} failed`, 2)
    }
  }
  return {
    repo,
    treeOf: sha => git('rev-parse', `${sha}^{tree}`).trim(),
    expectations: sha => git('show', `${sha}:${EXPECTATIONS_PATH}`),
    // Every path whose content, mode or presence differs; renames are split into a delete and an add.
    diffNames: (fromSha, toSha) => {
      if (!isGitHash(fromSha) || !isGitHash(toSha)) throw new CheckError('invalid sha for diff', 2)
      return git('-c', 'core.quotePath=false', 'diff', '-z', '--no-renames', '--no-ext-diff', '--name-only', fromSha, toSha, '--')
        .split('\0').filter(Boolean)
    },
    runs: async ({ status, event, branch } = {}) => {
      const qs = new URLSearchParams({ per_page: '30' })
      if (status) qs.set('status', status)
      if (event) qs.set('event', event)
      if (branch) qs.set('branch', branch)
      const text = await readGh(['api', `repos/${repo}/actions/workflows/${WORKFLOW_FILE}/runs?${qs.toString()}`])
      try {
        return JSON.parse(text)
      } catch {
        throw new CheckError('invalid JSON from GitHub runs API', 2)
      }
    },
    run: async id => {
      const text = await readGh(['api', `repos/${repo}/actions/runs/${id}`])
      try {
        return JSON.parse(text)
      } catch {
        throw new CheckError(`invalid JSON from GitHub run ${id} API`, 2)
      }
    },
    artifacts: async id => {
      const text = await readGh(['api', `repos/${repo}/actions/runs/${id}/artifacts?name=${ARTIFACT_NAME}&per_page=100`])
      try {
        return JSON.parse(text)
      } catch {
        throw new CheckError(`invalid JSON from GitHub artifacts API for run ${id}`, 2)
      }
    },
    downloadResults: async (runId) => {
      const dir = await mkdtemp(join(tmpdir(), 'bb-reliability-'))
      try {
        await readGh(['run', 'download', String(runId), '--repo', repo, '--name', ARTIFACT_NAME, '--dir', dir], 60_000)
        const file = join(dir, 'results.json')
        const info = await stat(file)
        if (info.size > MAX_ARTIFACT_BYTES) {
          throw new CheckError(`results.json exceeds ${MAX_ARTIFACT_BYTES} bytes`, 1)
        }
        return await readFile(file, 'utf8')
      } finally {
        await rm(dir, { recursive: true, force: true })
      }
    },
    // Creates the branch at sha. One that exists is only read: anything but this exact commit is refused, never moved.
    pin: async (branch, sha) => {
      if (!isGitHash(sha) || branch !== pinnedBranch(sha)) throw new CheckError('invalid pinned branch', 2)
      try {
        await runGh(['api', `repos/${repo}/git/refs`, '-f', `ref=refs/heads/${branch}`, '-f', `sha=${sha}`])
        return   // made at sha; a second read that failed would leave it behind
      } catch { /* it may exist: read it */ }
      const at = (await readGh(['api', `repos/${repo}/git/ref/heads/${branch}`, '--jq', '.object.sha'])).trim()
      if (at !== sha) throw new CheckError(`${branch} is not at ${sha}`, 2)
    },
    unpin: async branch => {
      if (!/^blackbox-check\/[0-9a-f]{40}$/.test(branch)) throw new CheckError('invalid pinned branch', 2)
      await runGh(['api', '-X', 'DELETE', `repos/${repo}/git/refs/heads/${branch}`])
    },
    dispatch: async ref => {
      await runGh(['workflow', 'run', WORKFLOW_FILE, '--repo', repo, '--ref', ref], 30_000)
    },
  }
}

export function parseArgs(argv) {
  const opts = { repo: DEFAULT_REPO, waitMinutes: DEFAULT_WAIT_MINUTES, noDispatch: false, json: false }
  const args = [...argv]
  while (args.length) {
    const key = args.shift()
    if (key === '--no-dispatch') { opts.noDispatch = true; continue }
    if (key === '--json') { opts.json = true; continue }
    if (!['--sha', '--ref', '--repo', '--wait-minutes'].includes(key) || !args.length) {
      throw new CheckError('usage: check-blackbox-reliability.mjs --sha <commit> --ref <branch> [--repo owner/name] [--no-dispatch] [--wait-minutes N] [--json]', 2)
    }
    const val = args.shift()
    if (key === '--sha') opts.sha = val
    else if (key === '--ref') opts.ref = val
    else if (key === '--repo') opts.repo = val
    else if (key === '--wait-minutes') {
      const n = Number(val)
      if (!Number.isFinite(n) || n <= 0) throw new CheckError(`invalid --wait-minutes: ${val}`, 2)
      opts.waitMinutes = n
    }
  }
  if (!opts.sha || !opts.ref) {
    throw new CheckError('both --sha and --ref are required', 2)
  }
  return opts
}

async function main() {
  const opts = parseArgs(process.argv.slice(2))
  const api = createGithubApi(opts.repo)
  const log = opts.json ? () => {} : line => console.log(line)
  const res = await check(api, { ...opts, log })
  if (opts.json) {
    console.log(JSON.stringify(res.output))
  } else {
    console.log(res.output.reason)
  }
  process.exitCode = res.exitCode
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    await main()
  } catch (err) {
    const message = cleanText(err?.message) || 'blackbox reliability check failed'
    console.error(message)
    process.exitCode = err instanceof CheckError ? err.code : 2
  }
}
