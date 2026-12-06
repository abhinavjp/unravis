import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { disabledSwitch, findProof, heavyJobs, makeProof, mergePullRequest } from './tree-green.mjs'

const now = Date.parse('2026-12-06T12:00:00Z')
const hour = 3600_000
const root = fileURLToPath(new URL('../../', import.meta.url))
const hash = (type, input) => execFileSync('git', ['hash-object', '-t', type, '--stdin'], { cwd: root, input, encoding: 'utf8' }).trim()
const treeFor = content => hash('tree', Buffer.concat([
  Buffer.from('100644 file.txt\0'),
  Buffer.from(hash('blob', content), 'hex'),
]))
const tree = treeFor('one byte: x\n')
const byteDifferent = treeFor('one byte: y\n')
assert.notEqual(tree, byteDifferent)
const base = 'b'.repeat(40)
const source = {
  event: 'pull_request', ref: 'refs/pull/12/merge', run_id: '42', run_attempt: 1,
  base, tree, commit: 'c'.repeat(40), workflow_sha256: 'd'.repeat(64), local_ci_sha256: 'e'.repeat(64),
}
const current = { ...source, event: 'push', ref: 'refs/heads/master', run_id: '90', commit: '9'.repeat(40) }
const needs = Object.fromEntries([...heavyJobs, 'changes', 'linux-gates'].map(job => [job, { result: 'success' }]))
needs.changes.outputs = { code: 'true', run_go: 'true', selected: 'false' }
const full = makeProof(source, needs, undefined, now - hour)
assert.equal(full.full, true)
assert.deepEqual(Object.keys(full.jobs).sort(), [...heavyJobs, 'changes', 'linux-gates'].sort())

const head = 'a'.repeat(40)
const repo = { id: 123, full_name: 'fixture/unravis', owner: { login: 'fixture' } }
// The shape of GET /repos/{repo}/pulls/N after the merge (live: PR 653, run 47056372326). N comes from the proof ref.
const promotion = (headSha, baseSha, branch = 'develop', number = 12) => ({
  number,
  merged_at: new Date(now - hour).toISOString(),
  base: { ref: 'master', sha: baseSha, repo: { id: repo.id } },
  head: { ref: branch, sha: headSha, repo: { id: repo.id } },
})
const run = {
  id: 42, run_attempt: 1, path: '.github/workflows/ci.yml', event: 'pull_request',
  status: 'completed', conclusion: 'success', head_sha: head, created_at: new Date(now - 2 * hour).toISOString(),
  head_branch: 'develop', repository: repo, head_repository: repo, pull_requests: [],
  actor: { login: 'Fixture' },
}
const commit = { sha: source.commit, tree: { sha: tree }, parents: [{ sha: base }, { sha: head }] }
const api = {
  repo: repo.full_name,
  runs: async () => [run],
  proof: async () => full,
  run: async () => run,
  commit: async () => commit,
  pull: async number => { if (number !== 12) throw new Error('HTTP 404'); return promotion(head, base) },
  mergeTree: () => tree,
}
const lookup = (context = {}, adapter = {}, verifyId) => findProof({ ...current, ...context }, { ...api, ...adapter }, now, verifyId)
const withProof = (fields) => ({ proof: async () => ({ ...full, ...fields }) })
const no = async (name, context, adapter, verifyId, reason) => {
  const result = await lookup(context, adapter, verifyId)
  assert.equal(result.reuse, false, name)
  assert.ok(result.reason, name)
  if (reason) assert.match(result.reason, reason, name)
}
assert.deepEqual(await lookup(), { reuse: true, proof_run: '42', tree })
{
  const asked = []
  await lookup({}, { pull: async number => { asked.push(number); return api.pull(number) } })
  assert.deepEqual(asked, [12], 'a PR proof reads the PR named by its refs/pull/N/merge')
}
for (const ref of ['refs/pull/abc/merge', 'refs/pull/012/merge', 'refs/pull/0/merge', 'refs/pull/99999999999999999/merge', 'refs/pull/9999999999999999/merge', 'refs/pull/12/head']) {
  // GitHub echoes whatever number is asked for, so only the ref parse can reject these.
  await no(`proof ref ${ref} does not name a PR number`, {}, { ...withProof({ ref }), pull: async number => ({ ...promotion(head, base), number }) }, '42')
}
assert.equal((await lookup({}, {}, '42')).proof_run, '42', 'verify accepts the named run')
await no('run head must match the PR head even when it is the merge SHA', {}, { run: async () => ({ ...run, head_sha: source.commit }) }, '42', /promotion PR/)
const masterSource = { ...full, event: 'push', ref: 'refs/heads/master' }
const pushRun = { ...run, event: 'push', head_branch: 'master', head_sha: source.commit, pull_requests: [] }
const pushApi = { runs: async () => [pushRun], run: async () => pushRun, proof: async () => masterSource, pull: async () => { throw new Error('master push must not look up PRs') } }
assert.equal((await lookup({}, pushApi)).reuse, true, 'master push lookup does not need PR metadata')
assert.equal((await lookup({}, pushApi, '42')).reuse, true, 'master push verification does not need PR metadata')
await no('a master push rerun cannot attest attempt one', {}, { ...pushApi, run: async () => ({ ...pushRun, run_attempt: 2 }) }, '42')

await no('one byte of the checked-out tree differs', { tree: byteDifferent }, {}, undefined, /different checked-out tree/)
await no('workflow hash differs', {}, withProof({ workflow_sha256: 'f'.repeat(64) }))
await no('local CI hash differs', {}, withProof({ local_ci_sha256: 'f'.repeat(64) }))
await no('lint base differs', { base: 'f'.repeat(40) })
await no('stale proof', {}, withProof({ created: new Date(now - 169 * hour).toISOString() }))
await no('future proof', {}, withProof({ created: new Date(now + hour).toISOString() }))
await no('stale run', {}, { run: async () => ({ ...run, created_at: new Date(now - 169 * hour).toISOString() }) })
await no('non-full proof', {}, withProof({ full: false, reused_from: '5' }))
await no('a claimed full proof must have every job', {}, withProof({ jobs: { ...full.jobs, 'linux-tests': 'skipped' } }))
await no('no artifact', {}, { proof: async () => null })
await no('API failure', {}, { runs: async () => { throw new Error('HTTP 503') } })
await no('unparseable proof', {}, { proof: async () => JSON.parse('{') })
await no('run no longer green', {}, { run: async () => ({ ...run, conclusion: 'failure' }) }, '42')
await no('named run vanished', {}, { run: async () => { throw new Error('HTTP 404') } }, '42')
await no('named proof points to current run', {}, {}, '90')
await no('a rerun cannot attest its earlier attempt', {}, { run: async () => ({ ...run, run_attempt: 2 }) })
await no('proof tree differs from source commit in GitHub', {}, { commit: async () => ({ ...commit, tree: { sha: byteDifferent } }) }, '42')
await no('PR commit does not belong to the source run', {}, { run: async () => ({ ...run, head_sha: base }) })
const developRun = { ...pushRun, head_branch: 'develop' }
const developApi = { runs: async () => [developRun], run: async () => developRun, proof: async () => ({ ...masterSource, ref: 'refs/heads/develop' }) }
await no('develop push is never a lookup source', {}, developApi)
await no('develop push is never a named source', {}, developApi, '42')

for (const [event, ref] of [
  ['schedule', 'refs/heads/master'], ['workflow_dispatch', 'refs/heads/master'],
  ['pull_request', 'refs/pull/12/merge'], ['push', 'refs/heads/develop'],
]) {
  let called = false
  await no(`${event} ${ref}`, { event, ref }, { runs: async () => { called = true; return [run] } })
  assert.equal(called, false, 'an ineligible event must not query GitHub')
}
await no('repository switch disables reuse', { disabled: true })
await no('local runner executes its own checks', { local: true })

const other = { ...run, id: 41 }
const two = (previous) => ({
  runs: async () => [run, other],
  run: async id => Number(id) === 42 ? run : other,
  proof: async id => Number(id) === 42 ? full : { ...full, run_id: '41', ...previous },
})
assert.equal((await lookup({}, two({}))).proof_run, '42', 'agreeing candidates choose the newest')
assert.equal((await lookup({}, two({ tree: byteDifferent }))).proof_run, '42', 'other trees do not conflict')
await no('two valid candidates for the same tree disagree about its workflow', {}, two({ workflow_sha256: 'f'.repeat(64) }), undefined, /conflicts with the checked-out workflow hashes/)
assert.equal((await lookup({}, two({ jobs: { ...full.jobs, web: 'failure' } }))).proof_run, '42', 'invalid job evidence cannot poison lookup')
assert.equal((await lookup({}, two({ workflow_sha256: 'f'.repeat(64), commit: '0'.repeat(40) }))).proof_run, '42', 'an invalid source cannot create a workflow conflict')
{
  const logs = []
  const log = console.error
  console.error = message => logs.push(message)
  try {
    const result = await lookup({}, {
      ...two({}),
      proof: async id => {
        if (Number(id) === 42) throw new Error('artifact text\n::error::injected')
        return { ...full, run_id: '41' }
      },
    })
    assert.equal(result.proof_run, '41', 'a malformed artifact ahead of a good proof cannot poison lookup')
    assert.deepEqual(logs, ['Skipping CI proof from run 42: could not read or validate tree-proof data'])
  } finally {
    console.error = log
  }
}

// A real merge, and a different merge with the same claimed tree and API-consistent parents.
{
  const scratch = mkdtempSync(join(tmpdir(), 'test-pr-merge-tree-'))
  const origin = join(scratch, 'origin')
  const checkout = join(scratch, 'checkout')
  const gitAt = (cwd, ...args) => execFileSync('git', args, { cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim()
  try {
    gitAt(scratch, 'init', '-q', '-b', 'master', 'origin')
    const git = (...args) => gitAt(origin, ...args)
    git('config', 'user.email', 'fixture@example.invalid')
    git('config', 'user.name', 'CI fixture')
    const add = (file, text) => {
      writeFileSync(join(origin, file), text)
      git('add', file)
      git('commit', '-qm', text)
      return git('rev-parse', 'HEAD')
    }
    const ancestor = add('initial.txt', 'ancestor')
    const lintBase = add('initial.txt', 'master edit')
    git('switch', '-qc', 'develop', ancestor)
    git('mv', 'initial.txt', 'renamed.txt')
    const genuineHead = add('pr.txt', 'one byte: x')
    const changedHead = add('pr.txt', 'one byte: y')
    const promoteBranch = 'promote/abc1234'
    git('switch', '-qc', promoteBranch, genuineHead)
    git('merge', '-q', '--no-ff', '-m', 'merge master into promotion branch', lintBase)
    const promoteHead = git('rev-parse', 'HEAD')
    git('switch', '-q', 'master')
    git('merge', '-q', '--no-ff', '-m', 'test merge', genuineHead)
    const genuineCommit = git('rev-parse', 'HEAD')
    const checkedTree = git('rev-parse', 'HEAD^{tree}')
    const promoteCommit = git('commit-tree', checkedTree, '-p', lintBase, '-p', promoteHead, '-m', 'promotion PR test merge')
    const forgedCommit = git('commit-tree', checkedTree, '-p', lintBase, '-p', changedHead, '-m', 'other test merge')
    gitAt(scratch, 'clone', '-q', '--depth', '1', pathToFileURL(origin).href, checkout)
    const check = async (head, commit, overrides = {}, verifyId = '42') => {
      const { pulls = [promotion(head, lintBase)], ...fields } = overrides
      return lookup({ base: lintBase, tree: checkedTree }, {
      proof: async () => ({ ...full, base: lintBase, tree: checkedTree, commit }),
      run: async () => ({ ...run, head_sha: head, ...fields }),
      pull: async number => {
        if (typeof pulls === 'function') return pulls(number)
        const found = pulls.find(pr => pr.number === number)
        if (!found) throw new Error('HTTP 404')
        return found
      },
      commit: async sha => ({
        sha, tree: { sha: git('rev-parse', `${sha}^{tree}`) },
        parents: git('show', '-s', '--format=%P', sha).split(' ').map(sha => ({ sha })),
      }),
      mergeTree: (base, head) => mergePullRequest(base, head, checkout),
    }, verifyId || undefined)
    }
    gitAt(checkout, 'config', 'merge.renames', 'false')
    assert.equal((await check(genuineHead, genuineCommit)).reuse, true, 'a develop promotion is verified from a shallow checkout with local rename detection disabled')
    const withBranch = branch => ({ head_branch: branch, pulls: [promotion(promoteHead, lintBase, branch)] })
    const ownerPromotion = { ...withBranch(promoteBranch), triggering_actor: { login: 'FIXTURE' } }
    const promotePR = ownerPromotion.pulls[0]
    for (const verifyId of ['42', null]) {
      assert.equal((await check(promoteHead, promoteCommit, ownerPromotion, verifyId)).reuse, true, 'the owner can promote from promote/abc1234')
      assert.equal((await check(promoteHead, promoteCommit, withBranch(promoteBranch), verifyId)).reuse, true, 'triggering_actor may be omitted')
      assert.equal((await check(promoteHead, promoteCommit, withBranch(`promote/${genuineHead}`), verifyId)).reuse, true, 'a full SHA suffix is allowed')
      // After the merge GitHub's PR base SHA is not reliable; parents[0] and the merge-tree recompute bind the base.
      assert.equal((await check(promoteHead, promoteCommit, { ...ownerPromotion, pulls: [{ ...promotePR, base: { ...promotePR.base, sha: ancestor } }] }, verifyId)).reuse, true,
        'the PR base SHA is not compared')
      for (const [name, fields, reason] of [
        ['collaborator', { actor: { login: 'collaborator' }, triggering_actor: { login: 'collaborator' } }, /owner's login/],
        ['owner actor with collaborator triggering actor', { triggering_actor: { login: 'collaborator' } }, /owner's login/],
        ['collaborator actor with owner triggering actor', { actor: { login: 'collaborator' } }, /owner's login/],
        ['missing owner login', { repository: { ...repo, owner: {} } }, /owner's login/],
        ['missing actor login', { actor: {} }, /owner's login/],
        ['missing triggering actor login', { triggering_actor: {} }, /owner's login/],
        ['malformed triggering actor', { triggering_actor: [{ login: 'fixture' }] }, /owner's login/],
        ['feature branch', withBranch('feature/x'), /promotion PR/],
        ['non-hex promotion branch', withBranch('promote/abc123g'), /promotion PR/],
        ['uppercase promotion suffix', withBranch('promote/ABC1234'), /promotion PR/],
        ['too-short promotion suffix', withBranch('promote/abc123'), /promotion PR/],
        ['too-long promotion suffix', withBranch(`promote/${'a'.repeat(41)}`), /promotion PR/],
      ]) {
        const result = await check(promoteHead, promoteCommit, { ...ownerPromotion, ...fields }, verifyId)
        assert.equal(result.reuse, false, name)
        assert.match(result.reason, reason, name)
      }
    }
    const forged = await check(changedHead, forgedCommit)
    assert.equal(forged.reuse, false)
    assert.match(forged.reason, /different recomputed PR merge tree/)
    const fork = await check(genuineHead, genuineCommit, { head_repository: { full_name: 'fork/unravis' } })
    assert.equal(fork.reuse, false)
    assert.match(fork.reason, /head repository/)
    const pr = promotion(genuineHead, lintBase)
    const otherBase = { ...pr, base: { ...pr.base, ref: 'other-base' } }
    const otherSha = { ...pr, head: { ...pr.head, sha: ancestor } }
    // Anyone can open a PR at a public head SHA; only PR N counts, so these must not block reuse.
    const forkPr = { ...pr, number: 13, base: { ...pr.base, repo: { id: 999 } }, head: { ...pr.head, ref: 'develop', repo: { id: 999 } }, merged_at: null }
    const intoDevelop = { ...pr, number: 14, base: { ...pr.base, ref: 'develop' } }
    for (const verifyId of ['42', null]) {
      assert.equal((await check(genuineHead, genuineCommit, { pulls: [forkPr, pr, intoDevelop] }, verifyId)).reuse, true,
        'PRs other than N at the same head are ignored')
      assert.equal((await check(genuineHead, genuineCommit, { pulls: [{ ...pr, base: { ...pr.base, sha: ancestor } }] }, verifyId)).reuse, true,
        'the PR base SHA is not compared')
    }
    for (const [name, fields] of [
      ['PR targets a different base branch with the same commit and tree', { pulls: [otherBase] }],
      ['uppercase develop branch', { head_branch: 'Develop', pulls: [promotion(genuineHead, lintBase, 'Develop')] }],
      ['PR head ref differs from run head branch', { pulls: [{ ...pr, head: { ...pr.head, ref: 'feature' } }] }],
      ['PR N does not exist', { pulls: [] }],
      ['PR N is absent but another merged PR at the head qualifies', { pulls: [{ ...pr, number: 13 }] }],
      ['the answer for PR N names a different number', { pulls: () => ({ ...pr, number: 13 }) }],
      ['the answer for PR N has the number as text', { pulls: () => ({ ...pr, number: '12' }) }],
      ['the run still lists a valid PR but the lookup finds none', { pull_requests: [pr], pulls: [] }],
      ['PR head SHA differs from the run head SHA', { pulls: [otherSha] }],
      ['PR is not merged', { pulls: [{ ...pr, merged_at: null }] }],
      ['PR merge time is not a time', { pulls: [{ ...pr, merged_at: 'soon' }] }],
      ['PR answer is empty', { pulls: () => null }],
      ['PR answer is a list', { pulls: () => [pr] }],
      ['PR answer has no head', { pulls: () => ({ number: 12 }) }],
      ['PR lookup fails', { pulls: () => { throw new Error('HTTP 502') } }],
      ['PR lookup fails while the run still lists a valid PR', { pull_requests: [pr], pulls: () => { throw new Error('HTTP 502') } }],
      ['PR base repository differs', { pulls: [{ ...pr, base: { ...pr.base, repo: { id: 999 } } }] }],
      ['PR head repository differs', { pulls: [{ ...pr, head: { ...pr.head, repo: { id: 999 } } }] }],
      ['PR head repository is gone', { pulls: [{ ...pr, head: { ...pr.head, repo: null } }] }],
      ['PR into master from another repository', { pulls: [{ ...pr, base: { ...pr.base, repo: { id: 999 } }, head: { ...pr.head, repo: { id: 999 } } }] }],
      ['PR repositories agree with each other but differ from the run repository', { repository: { ...repo, id: 999 } }],
    ]) {
      for (const verifyId of ['42', null]) {
        const result = await check(genuineHead, genuineCommit, fields, verifyId)
        assert.equal(result.reuse, false, name)
        assert.match(result.reason, /promotion PR/, name)
      }
    }
    rmSync(checkout, { recursive: true, force: true })
    gitAt(scratch, 'clone', '-q', '--depth', '1', pathToFileURL(origin).href, checkout)
    gitAt(checkout, 'remote', 'set-url', 'origin', pathToFileURL(join(scratch, 'missing')).href)
    for (const verifyId of ['42', null]) {
      const unavailable = await check(genuineHead, genuineCommit, {}, verifyId)
      assert.equal(unavailable.reuse, false)
      assert.match(unavailable.reason, /could not fetch or recompute/)
    }
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}

for (const outputs of [{ code: 'false' }, { run_go: 'false' }, { selected: 'true' }, { selected: '' }]) {
  assert.equal(makeProof(source, { ...needs, changes: { result: 'success', outputs: { ...needs.changes.outputs, ...outputs } } }, undefined, now), null)
}
for (const job of heavyJobs) {
  assert.equal(makeProof(source, { ...needs, [job]: { result: 'skipped' } }, undefined, now), null, job)
}
assert.equal(makeProof({ ...source, run_attempt: 2 }, needs, undefined, now), null, 'partial rerun cannot create a source proof')
const reuseNeeds = { ...needs, ...Object.fromEntries(heavyJobs.map(job => [job, { result: 'skipped' }])) }
const receipt = makeProof(current, reuseNeeds, '42', now)
assert.equal(receipt.full, false)
assert.equal(receipt.reused_from, '42')
assert.throws(() => makeProof(current, needs, '42', now), /expected job results/)

for (const value of [undefined, '', ' ', 'false', 'FALSE', ' False ']) assert.equal(disabledSwitch(value), false, JSON.stringify(value))
for (const value of ['true', ' TRUE ', '1', 'yes', 'on', 'flase', 'true\n']) assert.equal(disabledSwitch(value), true, JSON.stringify(value))
const cli = fileURLToPath(new URL('tree-green.mjs', import.meta.url))
const cliLookup = disable => JSON.parse(execFileSync(process.execPath, [cli, 'lookup'], {
  cwd: root, encoding: 'utf8',
  env: { ...process.env, GH_TOKEN: '', CI_DISABLE_TREE_REUSE: disable, LOCAL_CI_RUNNER: '', GITHUB_EVENT_NAME: 'push', GITHUB_REF: 'refs/heads/master' },
})).reason
for (const disable of ['', 'false', ' False ']) assert.match(cliLookup(disable), /token is missing/, disable)
for (const disable of [' TRUE ', '1', 'yes']) assert.match(cliLookup(disable), /reuse is disabled/, disable)

const scratch = mkdtempSync(join(tmpdir(), 'test-tree-green-'))
const output = join(scratch, 'output')
const artifact = join(scratch, 'tree-proof.json')
const rev = name => execFileSync('git', ['rev-parse', name], { cwd: root, encoding: 'utf8' }).trim()
try {
  const env = {
    ...process.env, GH_TOKEN: '', CI_DISABLE_TREE_REUSE: '', LOCAL_CI_RUNNER: '',
    GITHUB_EVENT_NAME: 'pull_request', GITHUB_REF: 'refs/pull/12/merge', GITHUB_BASE_REF: 'master',
    GITHUB_SHA: rev('HEAD'), GITHUB_RUN_ID: '42', GITHUB_RUN_ATTEMPT: '1',
    GITHUB_OUTPUT: output, RUNNER_TEMP: scratch, CI_REUSE: '', CI_NEEDS: JSON.stringify(needs),
  }
  execFileSync(process.execPath, [cli, 'verify-and-write'], { cwd: root, env })
  assert.equal(readFileSync(output, 'utf8'), 'written=true\n')
  const written = JSON.parse(readFileSync(artifact, 'utf8'))
  assert.equal(written.full, true)
  assert.equal(written.tree, rev('HEAD^{tree}'))
  const rejected = spawnSync(process.execPath, [cli, 'verify-and-write'], {
    cwd: root, encoding: 'utf8',
    env: { ...env, GITHUB_EVENT_NAME: 'push', GITHUB_REF: 'refs/heads/master', CI_REUSE: 'true', CI_PROOF_RUN: '41' },
  })
  assert.equal(rejected.status, 1, 'build verification fails without credentials')
  assert.match(rejected.stderr, /read token/)
} finally {
  rmSync(output, { force: true })
  rmSync(artifact, { force: true })
  rmdirSync(scratch)
}

// Match the workflow's actual jobs and proof steps so adding or bypassing a job requires updating the protocol.
const ci = readFileSync(new URL('../../.github/workflows/ci.yml', import.meta.url), 'utf8').replaceAll('\r\n', '\n')
const block = (text, name) => text.split(new RegExp(`^  ${name}:\n`, 'm'))[1]?.split(/^  [\w-]+:/m)[0] ?? ''
function wiring(text) {
  const build = block(text, 'build')
  const changes = block(text, 'changes')
  const gated = [...text.split(/^jobs:\n/m)[1].matchAll(/^  ([\w-]+):\n/gm)]
    .map(match => match[1]).filter(job => !['changes', 'build', 'linux-gates'].includes(job))
  assert.deepEqual(gated.sort(), [...heavyJobs].sort())
  const needsLine = build.match(/^    needs: \[(.+)\]$/m)?.[1].split(', ').sort()
  assert.deepEqual(needsLine, [...heavyJobs, 'changes', 'linux-gates'].sort(), 'build needs all proof jobs')
  for (const job of heavyJobs) {
    assert.match(block(text, job), /^    if: .* && needs\.changes\.outputs\.reuse != 'true' \}\}$/m, job)
    const env = job.toUpperCase().replaceAll('-', '_')
    assert.ok(build.includes(`${env}: \${{ needs.${job}.result }}`), job)
    assert.match(build, new RegExp(`"${job}=\\$${env}:(?:\\$want(?:go)?|skipped)"`), job)
  }
  assert.match(changes, /id: tree_green\n        if: \$\{\{ github\.event_name == 'push' && github\.ref == 'refs\/heads\/master' \}\}/)
  assert.match(changes, /if answer="\$\(node tools\/ci\/tree-green\.mjs lookup\)"/)
  for (const output of ['reuse', 'proof_run']) assert.ok(changes.includes(`${output}: \${{ steps.tree_green.outputs.${output} }}`))
  assert.match(build, /name: Verify reused CI or write full CI tree proof\n        if: \$\{\{ steps\.tree_checkout\.outcome == 'success' \}\}/)
  assert.match(build, /id: tree_proof\n        continue-on-error: \$\{\{ needs\.changes\.outputs\.reuse != 'true' \}\}/)
  assert.match(build, /run: node tools\/ci\/tree-green\.mjs verify-and-write/)
  assert.match(build, /CI_PROOF_RUN: \$\{\{ needs\.changes\.outputs\.proof_run \}\}/)
  assert.match(build, /persist-credentials: \$\{\{ needs\.changes\.outputs\.reuse == 'true' \}\}/)
  assert.match(build, /Upload the CI tree proof\n        if: \$\{\{ steps\.tree_proof\.outputs\.written == 'true' \}\}\n        id: tree_upload\n        continue-on-error: \$\{\{ needs\.changes\.outputs\.reuse != 'true' \}\}/)
  assert.match(build, /Require a receipt for reused CI\n        if: \$\{\{ needs\.changes\.outputs\.reuse == 'true' && steps\.tree_upload\.outcome != 'success' \}\}/)
  assert.match(build, /name: tree-proof\n.*\n          if-no-files-found: error\n          retention-days: 14/)
  assert.match(block(text, 'linux-lint'), /base="\$\(git rev-parse --verify HEAD\^1\)" \|\| exit 1\n            golangci-lint run --new-from-rev="\$base"/)
}
wiring(ci)
for (const [before, after] of [
  [" && needs.changes.outputs.reuse != 'true'", ''],
  [" && github.ref == 'refs/heads/master' }}\n        shell: bash\n        env:\n          GH_TOKEN:", ' }}\n        shell: bash\n        env:\n          GH_TOKEN:'],
  ['node tools/ci/tree-green.mjs verify-and-write', 'echo bypassed'],
  ["id: tree_proof\n        continue-on-error: ${{ needs.changes.outputs.reuse != 'true' }}", 'id: tree_proof\n        continue-on-error: true'],
  [', desktop-sidecar, linux-lint', ', linux-lint'],
  ["persist-credentials: ${{ needs.changes.outputs.reuse == 'true' }}", 'persist-credentials: false'],
  ['git rev-parse --verify HEAD^1', 'git rev-parse --verify origin/master'],
]) {
  const mutant = ci.replace(before, after)
  assert.notEqual(mutant, ci)
  assert.throws(() => wiring(mutant), before)
}
console.log('CI tree proof: ok')
