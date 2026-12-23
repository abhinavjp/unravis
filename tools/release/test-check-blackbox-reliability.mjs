// BL-1102: Self-tests for tools/release/check-blackbox-reliability.mjs (fake API, no network).
import assert from 'node:assert/strict'
import {
  ARTIFACT_NAME,
  MAX_AGE_MS,
  MAX_ARTIFACT_BYTES,
  check,
  createGithubApi,
  pinnedBranch,
} from './check-blackbox-reliability.mjs'

const REPO = 'abhinavjp/unravis'
const OWNER = 'abhinavjp'
const SHA = 'a'.repeat(40)
const OTHER_SHA = 'b'.repeat(40)
const PIN = pinnedBranch(SHA)
const TREE = '1'.repeat(40)
const OTHER_TREE = '2'.repeat(40)
const NOW = Date.parse('2026-12-13T12:00:00Z')
const RECENT = new Date(NOW - 60 * 60 * 1000).toISOString()
const STALE = new Date(NOW - MAX_AGE_MS - 60 * 1000).toISOString()

const EXPECTATIONS = {
  R01: 'pass',
  R02: 'skip-ok',
  R03: 'known-gap:FM-040',
}

function goodRows() {
  return [
    { id: 'R01', title: 'install', fm: '', status: 'pass', expectation: 'pass', verdict: 'ok', observed: 'ok', evidence: [] },
    { id: 'R02', title: 'sql', fm: '', status: 'skipped', expectation: 'skip-ok', verdict: 'ok', observed: 'skip', evidence: [] },
    { id: 'R03', title: 'gap', fm: 'FM-040', status: 'fail', expectation: 'known-gap:FM-040', verdict: 'ok', observed: 'repro', evidence: [] },
  ]
}

function makeRun(overrides = {}) {
  return {
    id: 1001,
    event: 'workflow_dispatch',
    status: 'completed',
    conclusion: 'success',
    path: '.github/workflows/blackbox-reliability.yml',
    head_sha: SHA,
    head_branch: 'develop',
    created_at: RECENT,
    repository: { full_name: REPO },
    triggering_actor: { login: OWNER },
    html_url: `https://github.com/${REPO}/actions/runs/1001`,
    ...overrides,
  }
}

function makeArtifact(overrides = {}) {
  return {
    id: 5001,
    name: ARTIFACT_NAME,
    expired: false,
    size_in_bytes: 1024,
    ...overrides,
  }
}

function makeFakeApi(overrides = {}) {
  let clock = NOW
  const calls = { dispatch: 0, download: 0, runPolls: 0, pinned: [], unpinned: [] }
  const trees = { [SHA]: TREE, [OTHER_SHA]: OTHER_TREE }
  const base = {
    repo: REPO,
    calls,
    now: () => clock,
    sleep: async ms => { clock += ms },
    treeOf: async sha => trees[sha] ?? OTHER_TREE,
    expectations: async () => EXPECTATIONS,
    runs: async ({ status }) => status === 'success' ? [makeRun()] : [],
    run: async id => { calls.runPolls++; return makeRun({ id: Number(id) }) },
    artifacts: async () => ({ total_count: 1, artifacts: [makeArtifact()] }),
    downloadResults: async () => { calls.download++; return JSON.stringify(goodRows()) },
    dispatch: async () => { calls.dispatch++ },
    pin: async (branch, sha) => { calls.pinned.push([branch, sha]) },
    unpin: async branch => { calls.unpinned.push(branch) },
  }
  return { ...base, ...overrides, calls }
}

const opts = (extra = {}) => ({ sha: SHA, ref: 'develop', repo: REPO, waitMinutes: 2, pollMs: 30_000, ...extra })

let passed = 0
async function test(name, fn) {
  await fn()
  passed++
}

// 1. Reuse hit (with UTF-8 BOM stripped).
await test('reuse hit strips BOM and verifies', async () => {
  const api = makeFakeApi({
    downloadResults: async () => '\uFEFF' + JSON.stringify(goodRows()),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(res.output.verified, true)
  assert.equal(res.output.runId, '1001')
  assert.equal(res.output.tree, TREE)
  assert.equal(api.calls.dispatch, 0)
})

// 2. Tree mismatch ignored -> --no-dispatch says would dispatch and exits 1.
await test('tree mismatch ignored', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => status === 'success' ? [makeRun({ head_sha: OTHER_SHA })] : [],
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.equal(res.output.verified, false)
  assert.match(res.output.reason, /would dispatch/i)
})

// 3. PR-event run ignored.
await test('PR-event run ignored', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => status === 'success' ? [makeRun({ event: 'pull_request' })] : [],
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /would dispatch/i)
})

// 4. Failed run ignored.
await test('failed run ignored', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => status === 'success' ? [makeRun({ conclusion: 'failure' })] : [],
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /would dispatch/i)
})

// 5. Stale (older than 7 days) run ignored.
await test('stale run older than 7 days ignored', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => status === 'success' ? [makeRun({ created_at: STALE })] : [],
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /would dispatch/i)
})

// 6. Actor not the owner ignored.
await test('actor not the owner ignored', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => status === 'success' ? [makeRun({ triggering_actor: { login: 'stranger' } })] : [],
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /would dispatch/i)
})

// 7. Expired artifact rules out candidate.
await test('expired artifact refused', async () => {
  const api = makeFakeApi({
    artifacts: async () => ({ total_count: 1, artifacts: [makeArtifact({ expired: true })] }),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /expired/i)
  assert.match(res.output.reason, /would dispatch/i)
})

// 8. Two artifacts rules out candidate.
await test('two artifacts refused', async () => {
  const api = makeFakeApi({
    artifacts: async () => ({ total_count: 2, artifacts: [makeArtifact({ id: 1 }), makeArtifact({ id: 2 })] }),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /found 2/)
})

// 9. Missing scenario id.
await test('missing id refused', async () => {
  const api = makeFakeApi({
    downloadResults: async () => JSON.stringify(goodRows().slice(0, 2)),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /missing scenario id R03/)
})

// 10. Extra scenario id.
await test('extra id refused', async () => {
  const rows = [...goodRows(), { id: 'R99', title: 'extra', fm: '', status: 'pass', expectation: 'pass', verdict: 'ok', observed: '', evidence: [] }]
  const api = makeFakeApi({
    downloadResults: async () => JSON.stringify(rows),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /extra scenario id R99/)
})

// 11. Duplicate scenario id.
await test('duplicate id refused', async () => {
  const rows = [...goodRows(), { ...goodRows()[0] }]
  const api = makeFakeApi({
    downloadResults: async () => JSON.stringify(rows),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /duplicate scenario id R01/)
})

// 12. Row unexpected-fail.
await test('unexpected-fail refused', async () => {
  const rows = goodRows()
  rows[0] = { ...rows[0], status: 'fail', verdict: 'unexpected-fail' }
  const api = makeFakeApi({
    downloadResults: async () => JSON.stringify(rows),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /unexpected-fail/)
})

// 13. Row now-passes.
await test('now-passes refused', async () => {
  const rows = goodRows()
  rows[2] = { ...rows[2], status: 'pass', verdict: 'now-passes' }
  const api = makeFakeApi({
    downloadResults: async () => JSON.stringify(rows),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /now-passes/)
})

// 14. Garbage or oversized results file.
await test('garbage results.json refused', async () => {
  const api = makeFakeApi({ downloadResults: async () => '{not json' })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /not valid JSON/)
})

await test('oversized artifact metadata refused', async () => {
  const api = makeFakeApi({
    artifacts: async () => ({ total_count: 1, artifacts: [makeArtifact({ size_in_bytes: MAX_ARTIFACT_BYTES + 1 })] }),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /exceeds/)
})

await test('oversized results.json content refused', async () => {
  const api = makeFakeApi({
    downloadResults: async () => 'x'.repeat(MAX_ARTIFACT_BYTES + 1),
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /exceeds/)
})

// 15. Dispatch then wait then verify.
await test('dispatch then wait then verify succeeds', async () => {
  let dispatched = false
  let pollCount = 0
  const api = makeFakeApi({
    runs: async ({ status, event, branch }) => {
      if (!dispatched) return []
      if (event === 'workflow_dispatch' && branch === PIN && !status) {
        return [makeRun({ id: 2002, head_branch: PIN, status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() })]
      }
      return []
    },
    dispatch: async ref => {
      assert.equal(ref, PIN)
      dispatched = true
      api.calls.dispatch++
    },
    run: async id => {
      pollCount++
      if (pollCount < 2) return makeRun({ id: Number(id), status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() })
      return makeRun({ id: Number(id), status: 'completed', conclusion: 'success', created_at: new Date(NOW).toISOString() })
    },
  })
  const res = await check(api, opts())
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(res.output.verified, true)
  assert.equal(res.output.runId, '2002')
  assert.equal(api.calls.dispatch, 1)
  assert.ok(pollCount >= 2)
  assert.deepEqual(api.calls.pinned, [[PIN, SHA]])
  assert.deepEqual(api.calls.unpinned, [PIN])
})

// 15b. rc.98: develop moved on before the dispatch. A run gets the commit its branch is at, so only the pinned branch gives the candidate.
function movingDevelopApi(overrides = {}) {
  const branches = { develop: OTHER_SHA }
  let made = null
  const api = makeFakeApi({
    runs: async ({ branch, status }) => made && branch === made.head_branch && !status ? [made] : [],
    pin: async (branch, sha) => { branches[branch] = sha; api.calls.pinned.push([branch, sha]) },
    dispatch: async ref => {
      made = makeRun({ id: 4004, head_branch: ref, head_sha: branches[ref], created_at: new Date(NOW).toISOString() })
    },
    run: async () => made,
    ...overrides,
  })
  return api
}
await test('a merge into develop after the candidate does not change the commit that is tested', async () => {
  const res = await check(movingDevelopApi(), opts())
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(res.output.tree, TREE)
})
await test('a run on another tree is still refused', async () => {
  const wrong = makeRun({ id: 4004, head_branch: PIN, head_sha: OTHER_SHA, created_at: new Date(NOW).toISOString() })
  const res = await check(movingDevelopApi({ run: async () => wrong }), opts())
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /does not match candidate tree/)
})
await test('a branch that cannot be pinned at the candidate dispatches nothing', async () => {
  const api = makeFakeApi({ runs: async () => [], pin: async () => { throw new Error('not at the candidate') } })
  const res = await check(api, opts())
  assert.equal(res.exitCode, 2)
  assert.equal(api.calls.dispatch, 0)
})
await test('a failed delete of the pinned branch does not change the verdict', async () => {
  const res = await check(movingDevelopApi({ unpin: async () => { throw new Error('HTTP 500') } }), opts())
  assert.equal(res.exitCode, 0, res.output.reason)
})

await test('a pinned run left by a timed out call is waited on, and its branch is deleted', async () => {
  const left = makeRun({ id: 5005, head_branch: PIN, status: 'in_progress', conclusion: null })
  const api = makeFakeApi({ runs: async ({ status }) => status === 'in_progress' ? [left] : [], run: async () => ({ ...left, status: 'completed', conclusion: 'success' }) })
  const res = await check(api, opts())
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(api.calls.dispatch, 0)
  assert.deepEqual(api.calls.unpinned, [PIN])
})

// 16. Dispatch failure exits 2.
await test('dispatch failure exits 2', async () => {
  const api = makeFakeApi({
    runs: async () => [],
    dispatch: async () => { throw new Error('HTTP 403') },
  })
  const res = await check(api, opts())
  assert.equal(res.exitCode, 2)
  assert.equal(res.output.verified, false)
  assert.match(res.output.reason, /failed to dispatch/i)
  assert.deepEqual(api.calls.unpinned, [PIN])
})

// 17. Wait timeout exits 2.
await test('wait timeout exits 2', async () => {
  let dispatched = false
  const api = makeFakeApi({
    runs: async ({ event, branch, status }) => {
      if (!dispatched) return []
      if (event === 'workflow_dispatch' && branch === PIN && !status) {
        return [makeRun({ id: 3003, head_branch: PIN, status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() })]
      }
      return []
    },
    dispatch: async () => { dispatched = true },
    run: async id => makeRun({ id: Number(id), status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() }),
  })
  const res = await check(api, opts({ waitMinutes: 1 }))
  assert.equal(res.exitCode, 2)
  assert.match(res.output.reason, /timed out/i)
  assert.deepEqual(api.calls.unpinned, [PIN])
})
await test('a dispatched run that never appears, or cannot be listed, leaves no branch', async () => {
  for (const after of [async () => [], async () => { throw new Error('HTTP 502') }]) {
    let dispatched = false
    const api = makeFakeApi({ runs: async q => dispatched ? after(q) : [], dispatch: async () => { dispatched = true } })
    const res = await check(api, opts({ waitMinutes: 1 }))
    assert.equal(res.exitCode, 2)
    assert.deepEqual(api.calls.unpinned, [PIN])
  }
})

// 18. --no-dispatch prints would dispatch and exits 1.
await test('no-dispatch exits 1 with would dispatch', async () => {
  const api = makeFakeApi({ runs: async () => [] })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.match(res.output.reason, /would dispatch/i)
  assert.equal(api.calls.dispatch, 0)
})

// 19. Queued run on same sha is waited on instead of dispatching a second one.
await test('queued run on same sha is waited on without dispatch', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => {
      if (status === 'queued') return [makeRun({ id: 4004, status: 'queued', conclusion: null, created_at: new Date(NOW).toISOString() })]
      return []
    },
    run: async id => makeRun({ id: Number(id), status: 'completed', conclusion: 'success', created_at: new Date(NOW).toISOString() }),
  })
  const res = await check(api, opts())
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(res.output.runId, '4004')
  assert.equal(api.calls.dispatch, 0)
})

// BL-1209: carry a develop run across the promotion's generated-web rebuild, and nothing else.
const DIST_ONLY = ['web/dist/index.html', 'web/dist/assets/x-AbC.js', 'cmd/unravis-setup/ui/app.js', 'cmd/unravis-lite/ui/index.html']
const carryApi = (names, extra = {}) => makeFakeApi({
  runs: async ({ status }) => status === 'success' ? [makeRun({ head_sha: OTHER_SHA })] : [],
  diffNames: async (from, to) => {
    assert.equal(from, OTHER_SHA)
    assert.equal(to, SHA)
    if (names instanceof Error) throw names
    return names
  },
  ...extra,
})

await test('carry: a run whose tree differs only in the generated web folders is reused, and says so', async () => {
  const api = carryApi(DIST_ONLY)
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(res.output.verified, true)
  assert.equal(res.output.tree, TREE)
  assert.equal(res.output.carriedFromTree, OTHER_TREE)
  assert.match(res.output.reason, /carried to tree/)
  assert.equal(api.calls.download, 1, 'the carried run still has its evidence downloaded and checked')
  assert.equal(api.calls.dispatch, 0)
})

for (const [label, extraPath] of [
  ['Go code of the recorder', 'internal/blackbox/redis.go'],
  ['the harness expectations', 'tools/blackbox-reliability/expectations.json'],
  ['a harness scenario', 'tools/blackbox-reliability/scenarios/R01.ps1'],
  ['the workflow file', '.github/workflows/blackbox-reliability.yml'],
  ['go.sum', 'go.sum'],
  ['a case variant of web/dist', 'Web/Dist/x.js'],
  ['a sibling folder with the same prefix', 'web/dist2/x.js'],
  ['the bare folder name', 'web/dist/'],
  ['a dot-dot path', 'web/dist/../../internal/blackbox/x.go'],
  ['a backslash path', 'web/dist\\..\\x.go'],
  ['web source next to dist', 'web/src/main.ts'],
]) {
  await test(`carry refused when the diff also holds ${label}`, async () => {
    const api = carryApi([...DIST_ONLY, extraPath])
    const res = await check(api, opts({ noDispatch: true }))
    assert.equal(res.exitCode, 1, res.output.reason)
    assert.equal(res.output.verified, false)
    assert.match(res.output.reason, /would dispatch/)
    assert.equal(api.calls.download, 0)
  })
}

await test('carry refused for a rename from outside into web/dist (--no-renames lists the old path)', async () => {
  const api = carryApi(['internal/blackbox/service.go', 'web/dist/service.go'])
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
})

await test('carry refused (fail closed) when the diff cannot be read, is empty or is not a list', async () => {
  for (const names of [new Error('git diff failed'), [], null, 'web/dist/x.js']) {
    const api = carryApi(names)
    const res = await check(api, opts({ noDispatch: true }))
    assert.equal(res.exitCode, 1, `names=${String(names)}`)
    assert.equal(api.calls.download, 0)
  }
})

await test('carry needs the api to offer a diff at all', async () => {
  const api = makeFakeApi({ runs: async ({ status }) => status === 'success' ? [makeRun({ head_sha: OTHER_SHA })] : [] })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
})

await test('carry keeps every other rule: a carried run from a PR, another actor or older than 7 days is refused', async () => {
  for (const o of [{ event: 'pull_request' }, { triggering_actor: { login: 'someone-else' } }, { created_at: STALE }, { conclusion: 'failure' }]) {
    const api = carryApi(DIST_ONLY, { runs: async ({ status }) => status === 'success' ? [makeRun({ head_sha: OTHER_SHA, ...o })] : [] })
    const res = await check(api, opts({ noDispatch: true }))
    assert.equal(res.exitCode, 1, JSON.stringify(o))
  }
})

await test('carry: the carried run evidence is still validated (a failing scenario refuses it)', async () => {
  const rows = goodRows()
  rows[0].verdict = 'fail'
  const api = carryApi(DIST_ONLY, { downloadResults: async () => JSON.stringify(rows) })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 1)
  assert.equal(res.output.verified, false)
})

await test('an exact-tree run wins over a newer carried run', async () => {
  const api = makeFakeApi({
    runs: async ({ status }) => status === 'success'
      ? [makeRun({ id: 7001, head_sha: OTHER_SHA, created_at: new Date(NOW - 60_000).toISOString() }), makeRun({ id: 7002 })]
      : [],
    diffNames: async () => DIST_ONLY,
  })
  const res = await check(api, opts({ noDispatch: true }))
  assert.equal(res.exitCode, 0, res.output.reason)
  assert.equal(res.output.runId, '7002')
  assert.equal(res.output.carriedFromTree, undefined)
})

// Guard (defect injection for the allow-list): the carry is only sound while none of the carried folders is an input of the
// harness. The workflow builds ./cmd/unravis-blackbox and runs the scripts in tools/blackbox-reliability; if the binary ever
// embeds a file from those folders, or a script or the workflow names one, this test fails and the allow-list must shrink.
{
  const { execFileSync } = await import('node:child_process')
  const { readFileSync, readdirSync, statSync } = await import('node:fs')
  const { join, resolve, dirname } = await import('node:path')
  const { fileURLToPath } = await import('node:url')
  const { CARRY_ONLY_PREFIXES, onlyGeneratedWebDiff } = await import('./check-blackbox-reliability.mjs')
  const root = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..')
  const folderRe = /web[\\/]dist|unravis-setup[\\/]ui|unravis-lite[\\/]ui/i

  await test('guard: the recorder binary embeds nothing from the carried folders', async () => {
    let out
    try {
      out = execFileSync('go', ['list', '-deps', '-f', '{{.Dir}}|{{join .EmbedFiles ","}}|{{join .EmbedPatterns ","}}', './cmd/unravis-blackbox'],
        { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 32 << 20 })
    } catch (err) {
      throw new Error(`go list failed, so the carry rule cannot be proven: ${err.message}`)
    }
    const lines = out.split(/\r?\n/).filter(Boolean)
    assert.ok(lines.length > 10, 'go list returned the dependency closure')
    for (const line of lines) {
      const [dir, files, patterns] = line.split('|')
      const rel = dir.startsWith(root) ? dir.slice(root.length + 1) : ''
      assert.ok(!folderRe.test(rel), `package ${rel} lives in a carried folder`)
      for (const f of [...files.split(','), ...patterns.split(',')].filter(Boolean)) {
        assert.ok(!folderRe.test(join(rel, f)), `package ${rel} embeds ${f} from a carried folder`)
      }
    }
  })

  await test('guard: the harness scripts and the workflow name none of the carried folders', async () => {
    const files = [join(root, '.github', 'workflows', 'blackbox-reliability.yml')]
    const walk = d => { for (const n of readdirSync(d)) { const p = join(d, n); statSync(p).isDirectory() ? walk(p) : files.push(p) } }
    walk(join(root, 'tools', 'blackbox-reliability'))
    assert.ok(files.length > 5)
    for (const f of files) {
      const text = readFileSync(f, 'utf8')
      assert.ok(!folderRe.test(text), `${f} names a carried folder: the carry would no longer be sound`)
    }
  })

  await test('guard: the allow-list is exactly the three folders the promotion rebuilds, and the matcher fails a real input', async () => {
    assert.deepEqual([...CARRY_ONLY_PREFIXES], ['web/dist/', 'cmd/unravis-setup/ui/', 'cmd/unravis-lite/ui/'])
    // Mutation check of the matcher itself: a matcher that ignored one bad path would let this pass.
    assert.equal(onlyGeneratedWebDiff(['web/dist/a.js']), true)
    assert.equal(onlyGeneratedWebDiff(['web/dist/a.js', 'cmd/unravis-blackbox/main.go']), false)
  })
}

// A GitHub 503 stopped RC 98 at this gate: a read is tried again, a bounded number of times; a write or a real refusal is not.
{
  const ghError = stderr => Object.assign(new Error('Command failed'), { stderr })
  const fake = (...answers) => {
    const calls = [], waits = []
    const api = createGithubApi(REPO, {
      execGh: async args => { calls.push(args); const a = answers.length > 1 ? answers.shift() : answers[0]; if (a instanceof Error) throw a; return { stdout: a } },
      sleep: async ms => { waits.push(ms) },
    })
    return { api, calls, waits }
  }
  const busy = ghError('gh: Service Unavailable (HTTP 503)')
  const ok = fake(busy, busy, '{"workflow_runs":[]}')
  assert.deepEqual(await ok.api.runs({}), { workflow_runs: [] })
  assert.equal(ok.calls.length, 3)
  assert.ok(ok.waits.length === 2 && ok.waits[1] > ok.waits[0], 'each wait is longer')
  const down = fake(busy)
  await assert.rejects(down.api.run(7), e => e.code === 2 && /HTTP 503/.test(e.message) && /4 attempts/.test(e.message))
  assert.equal(down.calls.length, 4)
  const cut = fake(ghError('error connecting to api.github.com'), '{"artifacts":[]}')
  assert.deepEqual(await cut.api.artifacts(7), { artifacts: [] })
  for (const fault of ['read tcp 10.0.0.2:5000: wsarecv: An existing connection was forcibly closed by the remote host.',
    'dial tcp 10.0.0.1:443: connectex: No connection could be made because the target machine actively refused it.',
    'connectex: A connection attempt failed because the connected party did not properly respond after a period of time', 'Get "https://api.github.com/x": EOF']) {
    const windows = fake(ghError(fault), '{}')
    await windows.api.run(7)
    assert.equal(windows.calls.length, 2, fault)
  }
  for (const no of ['gh: Not Found (HTTP 404)', 'gh: Bad credentials (HTTP 401)', 'gh: Resource not accessible (HTTP 403)']) {
    const refused = fake(ghError(no), '{}')
    await assert.rejects(refused.api.run(7), e => e.code === 2)
    assert.equal(refused.calls.length, 1, no)
  }
  // Starting the workflow twice would run it twice; deleting twice would fail on the second.
  const write = fake(busy)
  await assert.rejects(write.api.dispatch('develop'))
  await assert.rejects(write.api.unpin(PIN))
  assert.equal(write.calls.length, 2)
}

console.log(`check-blackbox-reliability: ok (${passed} tests)`)
