// Build the command list for prepush step 4 from the test files it names, keeping each command's weight and `serial` marker from
// tools/ci/tool-tests.txt so the pool starts the slow ones first and runs exclusive ones alone. Every other command of tool-tests.txt is
// added too: GitHub runs them all, and a test that only GitHub runs fails there after the gate here said "passed" (BL-1319).
//   node tools/ci/prepush-tool-list.mjs <test file> ... [-- <extra command> ...]   prints the list for run-tool-tests.mjs --list
import fs from 'node:fs'
import path from 'node:path'
import { parseList, root } from './run-tool-tests.mjs'

export function buildList(files, extras, manifestText) {
  // "node X" and "node --test X" run the same tests, so one of them is enough.
  const same = command => command.replace(/^node --test (\S+)$/, 'node $1')
  const byCommand = new Map()
  const manifest = parseList(manifestText)
  for (const e of manifest) byCommand.set(same(e.command), e)
  const seen = new Set()
  const lines = []
  for (const command of [...files.map(f => `node ${f}`), ...extras, ...manifest.map(e => e.command)]) {
    if (seen.has(same(command))) continue
    seen.add(same(command))
    const known = byCommand.get(same(command))
    lines.push(`${known?.weight ? `@${known.weight} ` : ''}${known?.serial ? 'serial ' : ''}${command}`)
  }
  return lines.join('\n') + '\n'
}

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(import.meta.filename)) {
  const args = process.argv.slice(2)
  const cut = args.indexOf('--')
  const files = (cut < 0 ? args : args.slice(0, cut)).map(f => f.replaceAll('\\', '/'))
  const extras = cut < 0 ? [] : args.slice(cut + 1)
  process.stdout.write(buildList(files, extras, fs.readFileSync(path.join(root, 'tools/ci/tool-tests.txt'), 'utf8')))
}
