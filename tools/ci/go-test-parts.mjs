import { execFileSync } from 'node:child_process'
import { pathToFileURL } from 'node:url'

export function partNames(names, part, of) {
  if (!Number.isInteger(of) || of < 1 || !Number.isInteger(part) || part < 1 || part > of) throw new Error('part must be 1..of; of must be positive')
  return [...new Set(names)].sort().filter((_, i) => i % of === part - 1)
}
export function partRegex(names, part, of) {
  const selected = partNames(names, part, of)
  if (!selected.length) throw new Error(`empty part ${part}/${of}`)
  return `^(${selected.map(n => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})$`
}
// The same part as partRegex, in as many regular expressions as it takes to keep each under max characters (a Windows command line holds about
// 32,000, and one -run holding every test name of a big package part outgrew it: spawnSync ENAMETOOLONG). One expression when it fits.
export function partRegexes(names, part, of, max = 16000) {
  const selected = partNames(names, part, of)
  if (!selected.length) throw new Error(`empty part ${part}/${of}`)
  const escaped = selected.map(n => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  const out = []
  let cur = [], size = 0
  for (const n of escaped) {
    if (cur.length && size + n.length + 1 > max) { out.push(cur); cur = []; size = 0 }
    cur.push(n); size += n.length + 1
  }
  if (cur.length) out.push(cur)
  return out.map(c => `^(${c.join('|')})$`)
}
export function listNames(pkg, flags = []) {
  // Preserve build selection flags and the inherited environment, but never -skip or -run:
  // the partition covers every name; the original test invocation applies its skip rule.
  const build = []
  for (let i = 0; i < flags.length; i++) {
    const flag = flags[i]
    if (/^-(tags|mod|modfile|overlay|compiler|gccgoflags|gcflags|asmflags|ldflags|p)(=|$)/.test(flag)) {
      build.push(flag)
      if (!flag.includes('=')) build.push(flags[++i])
    } else if (/^-(race|msan|asan|cover)(=|$)/.test(flag)) build.push(flag)
  }
  return execFileSync('go', ['test', ...build, '-list', '.*', pkg], { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] })
    .split(/\r?\n/).filter(n => /^(Test|Example|Fuzz)\S*$/.test(n))
}
export function checkParts(names, of) {
  if (!Number.isInteger(of) || of < 1) throw new Error('of must be positive')
  const regexes = Array.from({ length: of }, (_, i) => new RegExp(partRegex(names, i + 1, of)))
  for (const name of new Set(names)) if (regexes.filter(r => r.test(name)).length !== 1) throw new Error(`not in exactly one part: ${name}`)
  return regexes.map(r => names.filter(n => r.test(n)).length)
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const arg = n => process.argv[process.argv.indexOf(n) + 1]
  const pkg = arg('--package'), of = Number(arg('--of'))
  if (!process.argv.includes('--package') || !pkg) throw new Error('--package is required')
  const names = listNames(pkg)
  if (process.argv.includes('--check')) console.log(`${pkg}: ${checkParts(names, of).join(' / ')} names`)
  else console.log(partRegex(names, Number(arg('--part')), of))
}
