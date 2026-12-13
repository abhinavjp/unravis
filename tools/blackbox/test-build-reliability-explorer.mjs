import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import {
  parseMarkdown,
  countSource,
  countModel,
  countRendered,
  assertCountsMatch,
  inlineMd,
  buildHtml,
} from './build-reliability-explorer.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(here, '..', '..')
const reportPath = path.join(root, 'docs', 'blackbox', 'RELIABILITY-REPORT.md')
const scriptPath = path.join(here, 'build-reliability-explorer.mjs')

test('parses and counts the real RELIABILITY-REPORT.md consistently', () => {
  const md = fs.readFileSync(reportPath, 'utf8')
  const model = parseMarkdown(md)
  const counts = assertCountsMatch(md, model)

  assert.equal(model.sections.length, 7)
  assert.deepEqual(
    model.sections.map((s) => s.id),
    ['s1', 's2', 's3', 's4', 's5', 's6', 's7'],
  )
  assert.equal(counts.tableRows, 21) // 10 in s1 + 11 in s4
  assert.equal(counts.olItems, 10) // s2
  assert.equal(counts.ulItems, 21) // 12 in s3 + 4 in s5 + 5 in s7
  assert.equal(counts.paragraphs, 2) // 1 in s6 + 1 in s7
  assert.equal(counts.total, 54)
  assert.equal(countRendered(model), 54)
  assert.equal(model.md, md.replace(/\r\n/g, '\n'))

  const html = buildHtml(model)
  assert.ok(!html.includes('https://fonts.googleapis.com'))
  assert.ok(html.includes('<script id="data" type="application/json">'))
  assert.ok(html.includes('In 30 seconds'))
})

test('inline sample: escaped pipe table, continued numbered item, bullet, and link', () => {
  const sample = `# Sample Report

Intro paragraph before sections.

## 1. Details

| Name | Note |
|---|---|
| Row A | left \\| right [ok](https://example.com) |

1. **First item.** Starts here
   and continues on the next line.

- A bullet with [bad](javascript:alert(1)) inside.
`

  const model = parseMarkdown(sample)
  const src = countSource(sample)
  const mod = countModel(model)
  const ren = countRendered(model)

  assert.deepEqual(src, { tableRows: 1, olItems: 1, ulItems: 1, paragraphs: 0, total: 3 })
  assert.deepEqual(mod, src)
  assert.equal(ren, 3)

  const tbl = model.sections[0].blocks.find((b) => b.type === 'table')
  assert.equal(tbl.rows[0][0], 'Row A')
  assert.equal(tbl.rows[0][1], 'left | right [ok](https://example.com)')

  const ol = model.sections[0].blocks.find((b) => b.type === 'ol')
  assert.equal(ol.items[0].num, 1)
  assert.equal(ol.items[0].text, '**First item.** Starts here and continues on the next line.')

  const ul = model.sections[0].blocks.find((b) => b.type === 'ul')
  assert.equal(ul.items[0], 'A bullet with [bad](javascript:alert(1)) inside.')
})

test('inlineMd allows http(s) links and refuses javascript: links', () => {
  const ok = inlineMd('See [PR 1](https://github.com/example/repo/pull/1)')
  assert.equal(
    ok,
    'See <a href="https://github.com/example/repo/pull/1" target="_blank" rel="noopener noreferrer">PR 1</a>',
  )

  const bad = inlineMd('Do not click [bad](javascript:alert(1))')
  assert.ok(!bad.includes('<a '), 'javascript: link must not render as an anchor')
  assert.ok(!bad.includes('href='), 'javascript: link must not produce an href attribute')
  assert.equal(bad, 'Do not click [bad](javascript:alert(1))')
})

test('--check passes against the committed output', () => {
  const out = execFileSync(process.execPath, [scriptPath, '--check'], { encoding: 'utf8' })
  assert.match(out, /^ok: 54 items/)
})
