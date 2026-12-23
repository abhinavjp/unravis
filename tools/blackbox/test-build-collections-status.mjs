import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync, spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import {
  parseMarkdown,
  parseCatalogueIds,
  backlogIds,
  checkAll,
  buildHtml,
  countStatuses,
  COLUMNS,
} from './build-collections-status.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(here, '..', '..')
const mdPath = path.join(root, 'docs', 'blackbox', 'COLLECTIONS-STATUS.md')
const htmlPath = path.join(root, 'docs', 'blackbox', 'collections-status-explorer.html')
const scriptPath = path.join(here, 'build-collections-status.mjs')
const catalogueText = fs.readFileSync(path.join(root, 'internal', 'blackbox', 'catalogue.go'), 'utf8')
const backlogText = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8')

// Small fixtures.
const GO = 'var catalogue = []CollectorInfo{\n\t{ID: "a.one", Kind: KindCounter},\n\t{ID: "b.two", Kind: KindFile},\n}\n'
const BACKLOG = '- [ ] **BL-1** one\n- [x] **BL-22** two\n'
const HEAD = '| ' + COLUMNS.join(' | ') + ' |\n|---|---|---|---|---|---|---|---|\n'
function fixture(rows, counts = 'DONE 1, IN PROGRESS 0, PENDING 1', total = rows.length) {
  return `# Fixture\n\n- **What it is:** A fixture.\n- **How many:** ${total} collections are listed.\n- **By status:** ${counts}.\n- **As of:** 13 Dec 2026.\n\n## Collections\n\n${HEAD}${rows.join('\n')}\n\n## Not verified\n`
}
const good = [
  '| 1 | One `a.one` | Machine | Records one. | DONE |  | rc.64 or earlier | BL-1 |',
  '| 2 | Two `b.two` | IIS | Records two. | PENDING | BL-22 waits | planned: BL-22 | BL-22 |',
]
const run = (md) => checkAll(md, GO, BACKLOG).errors

test('fixture that is right passes', () => {
  assert.deepEqual(run(fixture(good)), [])
})

test('a bad status word is reported', () => {
  const rows = [good[0].replace('DONE', 'FINISHED'), good[1]]
  const errs = run(fixture(rows))
  assert.ok(errs.some((e) => e.includes('"FINISHED"')), errs.join('\n'))
})

test('a collector id missing from the table is reported', () => {
  const errs = run(fixture([good[0]], 'DONE 1, IN PROGRESS 0, PENDING 0'))
  assert.ok(errs.some((e) => e.includes('b.two') && e.includes('0 times')), errs.join('\n'))
})

test('a collector id listed twice is reported', () => {
  const rows = [...good, good[0].replace('| 1 |', '| 3 |')]
  const errs = run(fixture(rows, 'DONE 2, IN PROGRESS 0, PENDING 1'))
  assert.ok(errs.some((e) => e.includes('a.one') && e.includes('2 times')), errs.join('\n'))
})

test('a BL id that is not in the backlog is reported', () => {
  const rows = [good[0].replace('BL-1 |', 'BL-999 |'), good[1]]
  const errs = run(fixture(rows))
  assert.ok(errs.some((e) => e.includes('BL-999')), errs.join('\n'))
})

test('a PENDING row with an empty reason is reported', () => {
  const rows = [good[0], good[1].replace('BL-22 waits', '')]
  const errs = run(fixture(rows))
  assert.ok(errs.some((e) => e.includes('PENDING without a reason')), errs.join('\n'))
})

test('counts in the top block must equal the rows', () => {
  const errs = run(fixture(good, 'DONE 2, IN PROGRESS 0, PENDING 0'))
  assert.ok(errs.some((e) => e.includes('top block says DONE 2')), errs.join('\n'))
  const errs2 = run(fixture(good, 'DONE 1, IN PROGRESS 0, PENDING 1', 5))
  assert.ok(errs2.some((e) => e.includes('says 5 collections')), errs2.join('\n'))
})

test('a wrong table header is reported', () => {
  const md = fixture(good).replace('| Why pending / what it waits on |', '| Why |')
  assert.ok(run(md).some((e) => e.includes('required columns')))
})

test('catalogue and backlog readers', () => {
  assert.deepEqual(parseCatalogueIds(GO), ['a.one', 'b.two'])
  assert.deepEqual([...backlogIds(BACKLOG)], ['BL-1', 'BL-22'])
})

test('html keeps every row visible and says Showing N of M', () => {
  const html = buildHtml(parseMarkdown(fixture(good)))
  assert.equal((html.match(/<tr class="item"/g) || []).length, 2)
  assert.ok(html.includes('Showing 2 of 2'))
  assert.ok(!/<tr class="item"[^>]*hidden/.test(html))
  assert.ok(html.includes('href="COLLECTIONS-STATUS.md"'))
  assert.ok(!/https?:\/\//.test(html), 'no network address in the page')
})

test('the real COLLECTIONS-STATUS.md passes every check', () => {
  const md = fs.readFileSync(mdPath, 'utf8')
  const { model, errors } = checkAll(md, catalogueText, backlogText)
  assert.deepEqual(errors, [])
  const ids = parseCatalogueIds(catalogueText)
  assert.equal(ids.length, 28)
  assert.ok(model.rows.length >= 40)
  const c = countStatuses(model.rows)
  assert.equal(c.DONE + c['IN PROGRESS'] + c.PENDING, model.rows.length)
})

test('the committed explorer html is current, deterministic and complete', () => {
  const md = fs.readFileSync(mdPath, 'utf8')
  const model = parseMarkdown(md)
  const a = buildHtml(model)
  const b = buildHtml(parseMarkdown(md))
  assert.equal(a, b)
  assert.equal(fs.readFileSync(htmlPath, 'utf8'), a)
  assert.equal((a.match(/<tr class="item"/g) || []).length, model.rows.length)
  assert.ok(a.includes(`Showing ${model.rows.length} of ${model.rows.length}`))
})

test('--check passes on the repository', () => {
  const out = execFileSync(process.execPath, [scriptPath, '--check'], { encoding: 'utf8' })
  assert.match(out, /^ok: \d+ collections/)
})

test('--check exits 1 when the committed html differs', () => {
  const orig = fs.readFileSync(htmlPath, 'utf8')
  try {
    fs.writeFileSync(htmlPath, orig + '\n<!-- changed -->\n')
    const r = spawnSync(process.execPath, [scriptPath, '--check'], { encoding: 'utf8' })
    assert.equal(r.status, 1)
    assert.match(r.stderr, /out of date/)
  } finally {
    fs.writeFileSync(htmlPath, orig)
  }
})
