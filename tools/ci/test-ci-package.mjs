// Guards the full package step inventory and baseline paths across the parallel split.
import assert from 'node:assert/strict'
import fs from 'node:fs'
const ci = fs.readFileSync(new URL('../../.github/workflows/ci.yml', import.meta.url), 'utf8').replace(/\r\n/g, '\n')
const originalNames = [
  "Check out the code",
  "Screenshot baselines are not regenerated on develop",
  "Set up Go",
  "Set up Node",
  "Caches - which week",
  "Exe build cache - restore",
  "Go build cache (vet) - restore",
  "Go - vet",
  "Go - build and root test with the tauri_sidecar tag",
  "Go - formatting of changed files",
  "Go - modules are tidy",
  "Release scripts - checksum self-test",
  "Build dist\\unravis.exe",
  "No UPX in dist (BL-421 guard and its self-test)",
  "Screenshots - install",
  "Screenshots - tests of the tools themselves",
  "Screenshots - are the saved pictures from this runner?",
  "Screenshots - compare with the saved pictures",
  "Screenshots - warn that the compare did not match",
  "Screenshots - regenerate baselines on this runner",
  "Screenshots - keep the regenerated baselines",
  "Docs - check links and screens",
  "Screenshots - keep the differences",
  "Exe build cache - save (master and develop pushes, once a week)",
  "Go build cache (vet) - save (master and develop pushes, once a week)"
]

function job(text, name) {
  return text.match(new RegExp(`^  ${name}:\\n([\\s\\S]*?)(?=^  [\\w-]+:|$(?![\\s\\S]))`, 'm'))?.[1] ?? ''
}
function check(text) {
  const pkg = job(text, 'package'), checks = job(text, 'package-checks'), both = pkg + checks
  for (const name of originalNames) assert.ok(both.includes(`      - name: ${name}\n`), `original package step retained: ${name}`)
  for (const command of ['go vet ./...', 'go mod tidy', 'git diff --exit-code go.mod go.sum', './tools/release/Test-Release.ps1', 'run: npm test']) assert.ok(checks.includes(command), `parallel checks retain ${command}`)
  assert.ok(pkg.indexOf('run: node docs-check.mjs') > pkg.indexOf('run-screens.ps1 -Update'), 'docs check sees regenerated screenshots on manual baseline runs')
  for (const command of ['go build -tags tauri_sidecar ./... && go test -tags tauri_sidecar .', './build.ps1 -SkipWeb -SkipTests -Version "ci-$($env:GITHUB_SHA.Substring(0, 7))"', './tools/release/Test-NoUpx.Tests.ps1', './tools/release/Test-NoUpx.ps1 -Path dist']) assert.ok(pkg.includes(command), `package retains ${command}`)
  assert.equal((text.match(/run: \.\/build.ps1 -SkipWeb -SkipTests/g) ?? []).length, 1, 'only one expensive exe build')
  assert.ok(!checks.includes('needs: [changes, package]'), 'checks do not wait for the exe')
  for (const [name, cond] of [
    ['Screenshot baselines are not regenerated on develop', "inputs.regenerate_baselines == true && github.ref == 'refs/heads/develop'"],
    ['Screenshots - compare with the saved pictures', 'inputs.regenerate_baselines != true'],
    ['Screenshots - warn that the compare did not match', "steps.compare.outcome == 'failure' && steps.reference.outputs.blocking != 'true'"],
    ['Screenshots - regenerate baselines on this runner', 'inputs.regenerate_baselines == true'],
    ['Screenshots - keep the regenerated baselines', 'inputs.regenerate_baselines == true'],
    ['Screenshots - keep the differences', "always() && (failure() || steps.compare.outcome == 'failure')"],
  ]) {
    const step = pkg.slice(pkg.indexOf(`      - name: ${name}\n`)).split(/\n(?=      - name:)/)[0]
    assert.ok(step.includes(`if: \${{ ${cond} }}`), `${name} keeps its condition`)
  }
  for (const token of [
    "continue-on-error: ${{ steps.reference.outputs.blocking != 'true' }}",
    'id: reference', 'id: compare', 'RUNNER-BASELINES.txt',
    './tools/screens/run-screens.ps1 -Update',
    'name: screenshot-baselines\n          path: docs/user/screenshots\n          if-no-files-found: error',
    'name: screenshot-differences\n          path: tools/screens/test-results\n          if-no-files-found: ignore',
  ]) assert.ok(pkg.includes(token), `baseline path retains ${token}`)
  for (const t of [pkg, checks]) assert.ok(t.includes('npm ci\n          npx playwright install chromium'), 'each screenshot job has its dependencies')
  assert.ok(job(text, 'powershell-syntax').includes('./tools/release/Test-ReleaseManager.ps1'), 'release manager stays in syntax job')
  assert.ok(job(text, 'powershell-syntax').includes('./tools/remote/Test-RemoteSalt.ps1'), 'Remote Salt stays in the syntax job (not a required check)')
}
check(ci)
for (const [before, after] of [
  ['run: go vet ./...', 'run: echo missing vet'],
  ['-SkipWeb -SkipTests -Version', '-SkipWeb -Version'],
  ['inputs.regenerate_baselines != true', 'inputs.regenerate_baselines == true'],
  ['name: screenshot-baselines', 'name: lost-baselines'],
  ['if-no-files-found: error', 'if-no-files-found: ignore'],
  ['run: ./tools/remote/Test-RemoteSalt.ps1', 'run: echo lost remote test'],
]) {
  const mutant = ci.replace(before, after)
  assert.notEqual(mutant, ci, `mutant ${before} changes the file`)
  assert.throws(() => check(mutant), `reject mutation: ${before}`)
}
console.log('ci package split: ok')
