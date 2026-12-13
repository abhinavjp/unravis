// BL-1102: Self-tests for tools/release/check-blackbox-reliability.mjs (fake API, no network).
import assert from 'node:assert/strict'
import {
  ARTIFACT_NAME,
  MAX_AGE_MS,
  MAX_ARTIFACT_BYTES,
  check,
} from './check-blackbox-reliability.mjs'

const REPO = 'abhinavjp/unravis'
const OWNER = 'abhinavjp'
const SHA = 'a'.repeat(40)
const OTHER_SHA = 'b'.repeat(40)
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
  const calls = { dispatch: 0, download: 0, runPolls: 0 }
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
      if (event === 'workflow_dispatch' && branch === 'develop' && !status) {
        return [makeRun({ id: 2002, status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() })]
      }
      return []
    },
    dispatch: async ref => {
      assert.equal(ref, 'develop')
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
})

// 17. Wait timeout exits 2.
await test('wait timeout exits 2', async () => {
  let dispatched = false
  const api = makeFakeApi({
    runs: async ({ event, branch, status }) => {
      if (!dispatched) return []
      if (event === 'workflow_dispatch' && branch === 'develop' && !status) {
        return [makeRun({ id: 3003, status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() })]
      }
      return []
    },
    dispatch: async () => { dispatched = true },
    run: async id => makeRun({ id: Number(id), status: 'in_progress', conclusion: null, created_at: new Date(NOW).toISOString() }),
  })
  const res = await check(api, opts({ waitMinutes: 1 }))
  assert.equal(res.exitCode, 2)
  assert.match(res.output.reason, /timed out/i)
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

console.log(`check-blackbox-reliability: ok (${passed} tests)`)
