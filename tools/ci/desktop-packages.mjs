import fs from 'node:fs'
import { fileURLToPath } from 'node:url'

export const defaultDesktopFile = fileURLToPath(new URL('./desktop-packages.json', import.meta.url))
export function readDesktopPackages(file = defaultDesktopFile) {
  const { packages } = JSON.parse(fs.readFileSync(file, 'utf8'))
  if (!Array.isArray(packages)) throw new Error('desktop packages must be an array')
  const names = new Set()
  for (const entry of packages) {
    if (!entry.package || !entry.why?.trim() || names.has(entry.package)) throw new Error('invalid or duplicate desktop package')
    names.add(entry.package)
  }
  return names
}

export function filterDesktop(packages, desktop, only) {
  return packages.filter(p => desktop.has(p.split('@')[0]) === only)
}

export function checkDesktopPartition(packages, ordinary, desktop) {
  if (JSON.stringify([...packages].sort()) !== JSON.stringify([...ordinary, ...desktop].sort())) {
    throw new Error('desktop filters must partition every shard exactly once')
  }
}

// POSIX shell words, without expansion or execution. Producers single-quote paths;
// prepush also uses Bash printf %q for spaces, apostrophes and backslashes.
export function commandWords(text) {
  const words = []
  let word = '', quote = '', started = false
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    if (c === '\\' && quote !== "'") {
      const next = text[++i]
      if (next === undefined) throw new Error('unfinished command escape')
      if (quote === '"' && !['$', '`', '"', '\\', '\n'].includes(next)) word += '\\'
      word += next; started = true
    } else if (quote) {
      if (c === quote) quote = ''
      else word += c
    } else if (c === "'" || c === '"') { quote = c; started = true }
    else if (/\s/.test(c)) {
      if (started) { words.push(word); word = ''; started = false }
    } else { word += c; started = true }
  }
  if (quote) throw new Error('unfinished command quote')
  if (started) words.push(word)
  if (!words.length || !words[0]) throw new Error('empty exclusive command')
  return words
}
