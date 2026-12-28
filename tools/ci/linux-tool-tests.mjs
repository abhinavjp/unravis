// Runs the tool tests of the changed tools in a Linux container, because GitHub runs them on Linux and this PC is Windows (BL-1335).
//   node tools/ci/linux-tool-tests.mjs --base <ref>
// Selected: the tests of tools/ci/tool-tests.txt that changed, or that name a changed tool. What is committed is tested, not the working
// tree. A test that also fails in the container at the merge base says nothing about this change (it may need Go or a browser, which the
// image does not have): it is named and does not fail the run. Nothing is downloaded: without Docker or the image this ends with 0 and says so.
import fs from 'node:fs'
import path from 'node:path'
import { spawn, spawnSync } from 'node:child_process'
import { dockerOwner } from './docker-owner.mjs'
import { parseList, root } from './run-tool-tests.mjs'

const IMAGE = 'node:22'
const LIMIT = 15 * 60_000

/** The test files to run, out of `tests`, for the changed files. `read` gives the text of a test file. */
export function select(tests, changed, read) {
  const tools = changed.filter((f) => f.startsWith('tools/') && /\.(mjs|js|json|sh|ps1)$/.test(f))
  const names = new Set(tools.map((f) => path.posix.basename(f)))
  return tests.filter((t) => tools.includes(t) || [...names].some((n) => read(t).includes(`/${n}`)))
}

/** The test files named by tool-tests.txt. */
export const testFiles = (manifest) => [...new Set(parseList(manifest).flatMap((e) => /^node (?:--test )?(\S*\/test-[^/\s]+\.mjs)$/.exec(e.command)?.[1] ?? []))]

/** The files that failed, from the container's output; null when it did not get to the end. */
export function failures(text) {
  return /^linux-tools: done$/m.test(text) ? [...text.matchAll(/^linux-tools: FAILED (\S+)$/gm)].map((m) => m[1]) : null
}

const git = (...args) => {
  const r = spawnSync('git', args, { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 64 * 1024 * 1024 })
  if (r.status !== 0) throw new Error(`git ${args[0]}: ${r.stderr.trim()}`)
  return r.stdout
}

// The commit goes in as a tar on stdin, so the container sees no folder of this PC and has no network.
const SCRIPT = `mkdir /r && cd /r && tar x && git init -q . && git config user.email t@example.invalid && git config user.name t && git add -A && git commit -qm t || exit 9
for t in "$@"; do
  [ -f "$t" ] || continue
  if timeout 240 node "$t" >/tmp/o 2>&1 </dev/null; then echo "ok $t"; else grep -E "^not ok|^# Subtest|Error|error:|expected|actual|✖" /tmp/o | tail -15; echo "linux-tools: FAILED $t"; fi
done
echo "linux-tools: done"`

function runIn(commit, tests) {
  return new Promise((resolve, reject) => {
    const name = `unravis-linux-tools-${process.pid}-${commit.slice(0, 9)}`
    const tar = spawn('git', ['archive', '--format=tar', commit], { cwd: root, windowsHide: true, stdio: ['ignore', 'pipe', 'inherit'] })
    const box = spawn('docker', ['run', '--rm', '-i', '--pull', 'never', '--network', 'none', '--cpus', '2', '--name', name, IMAGE, 'bash', '-c', SCRIPT, 'linux-tools', ...tests],
      { windowsHide: true, stdio: ['pipe', 'pipe', 'inherit'] })
    let text = ''
    const timer = setTimeout(() => spawnSync('docker', ['kill', name], { windowsHide: true, stdio: 'ignore' }), LIMIT)
    box.stdin.on('error', () => {}) // it ended before it read everything; its own output says why
    tar.stdout.pipe(box.stdin)
    box.stdout.on('data', (c) => { text += c })
    for (const p of [tar, box]) p.on('error', (e) => { clearTimeout(timer); reject(e) })
    box.on('close', (code) => { clearTimeout(timer); resolve(code === 0 ? text : `${text}\nlinux-tools: the container ended with ${code}`.replace(/^linux-tools: done$/gm, '')) })
  })
}

async function main(argv) {
  const base = argv[argv.indexOf('--base') + 1]
  if (!argv.includes('--base') || !base) throw new Error('--base <ref> is needed')
  const from = git('merge-base', base, 'HEAD').trim()
  const changed = git('diff', '--name-only', '--diff-filter=d', from, 'HEAD').split('\n').filter(Boolean)
  const tests = select(testFiles(fs.readFileSync(path.join(root, 'tools/ci/tool-tests.txt'), 'utf8')), changed,
    (t) => { try { return fs.readFileSync(path.join(root, t), 'utf8') } catch { return '' } })
  if (!tests.length) { console.log('linux tool tests: no tool with a test changed'); return 0 }
  if (process.platform === 'linux') { console.log('linux tool tests: this is Linux already'); return 0 }
  const docker = await dockerOwner()
  if (docker.state === 'refused') { console.log(`linux tool tests: FAILED, nothing was sent to Docker: ${docker.reason}`); return 1 }
  if (docker.state === 'absent') { console.log(`linux tool tests: NOT RUN, ${docker.reason}; GitHub runs these ${tests.length} on Linux`); return 0 }
  const there = spawnSync('docker', ['image', 'inspect', '--format', 'ok', IMAGE], { encoding: 'utf8', windowsHide: true, timeout: 30_000 })
  if (there.status !== 0) { console.log(`linux tool tests: NOT RUN, Docker or its ${IMAGE} image is not available here; GitHub runs these ${tests.length} on Linux`); return 0 }
  const text = await runIn(git('rev-parse', 'HEAD').trim(), tests)
  const bad = failures(text)
  if (!bad) { console.log(text.slice(-2000)); console.log('linux tool tests: FAILED, the container did not get to the end'); return 1 }
  const before = bad.length ? failures(await runIn(from, bad)) ?? [] : []
  const known = bad.filter((t) => before.includes(t))
  const mine = bad.filter((t) => !before.includes(t))
  if (known.length) console.log(`linux tool tests: cannot run in this container, before this change either: ${known.join(', ')}`)
  if (mine.length) { console.log(text); console.log(`linux tool tests: FAILED on Linux: ${mine.join(', ')}`); return 1 }
  console.log(`linux tool tests: ${tests.length - known.length} of ${tests.length} passed on Linux`)
  return 0
}

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(import.meta.filename)) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code }, (e) => { console.error(`linux tool tests: FAILED, ${e.message}`); process.exitCode = 1 })
}
