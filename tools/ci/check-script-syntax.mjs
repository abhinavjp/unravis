// Syntax only: reuse the web job's pinned TypeScript, without loading specs or browsers.
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('../../', import.meta.url))
const ts = createRequire(new URL('../../web/package.json', import.meta.url))('typescript')
const roots = ['tools/e2e', 'tools/uiaudit', 'tools/screens']

export function check(root = repo) {
  const files = []
  function walk(dir) {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name < b.name ? -1 : a.name > b.name ? 1 : 0)) {
      if (entry.name === 'node_modules' || entry.name === '.git') continue
      const file = path.join(dir, entry.name)
      if (entry.isDirectory()) walk(file)
      else if (entry.isFile() && /\.(ts|js|mjs)$/.test(entry.name)) files.push(file)
    }
  }
  for (const dir of roots) walk(path.join(root, dir))
  if (!files.length) throw new Error('No script files found')
  let errors = 0
  for (const file of files) {
    const result = ts.transpileModule(fs.readFileSync(file, 'utf8'), {
      fileName: file,
      reportDiagnostics: true,
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    for (const diagnostic of result.diagnostics ?? []) {
      // transpileModule reports syntactic and option diagnostics, never semantic ones.
      if (!diagnostic.file || diagnostic.category !== ts.DiagnosticCategory.Error) continue
      const { line, character } = diagnostic.file.getLineAndCharacterOfPosition(diagnostic.start ?? 0)
      console.error(`${path.relative(root, file).split(path.sep).join('/')}:${line + 1}:${character + 1} ${ts.flattenDiagnosticMessageText(diagnostic.messageText, ' ')}`)
      errors++
    }
  }
  if (!errors) console.log(`Script syntax: ${files.length} files passed`)
  return errors ? 1 : 0
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    process.exitCode = check(process.argv[2] ? path.resolve(process.argv[2]) : repo)
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  }
}
