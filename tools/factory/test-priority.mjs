// BL-1269: the owner's three priorities decide the order of the backlog, and every open item has one.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { parseBacklog } from '../completeness/lib/backlog.mjs';
import { classify, isDeferred, loadMap, tierFromTag } from './lib/priority.mjs';
import { buildQueue, parseDependencies } from './queue.mjs';

const MAP = { sections: [{ starts: 'Later', tier: 3 }, { starts: 'Blackbox', tier: 2 }], subsections: [{ starts: 'Charts', tier: 2 }],
  items: [{ tier: 1, why: 'the owner said so', ids: ['BL-9'] }] };
const tiersOf = (text) => classify(parseBacklog(text), { text, map: MAP, dependsOn: parseDependencies });

test('every section with open items in the real backlog has a priority', () => {
  const text = fs.readFileSync(new URL('../../docs/BACKLOG.md', import.meta.url), 'utf8');
  const parsed = parseBacklog(text);
  const tiers = classify(parsed, { text, dependsOn: parseDependencies });
  const unknown = [...new Set(parsed.filter((i) => !i.ticked && !tiers.get(i.id).known).map((i) => i.section))];
  assert.deepEqual(unknown, [], 'add these sections to tools/factory/priority-map.json');
  const map = loadMap();
  for (const row of [...map.sections, ...map.subsections, ...map.items]) assert.ok([1, 2, 3].includes(row.tier), JSON.stringify(row).slice(0, 80));
  const named = map.items.flatMap((r) => r.ids);
  assert.equal(new Set(named).size, named.length, 'an item is named once');
});

test('section, subsection, tag and the named list give the priority; the section alone never makes work urgent', () => {
  const t = tiersOf(`## Later work
- [ ] BL-1 [Must, 2026] a feature
- [ ] BL-2 [Must, security] a hole
- [ ] BL-3 [Low, security] a nit
- [ ] BL-9 [Could] named
### Charts of X
- [ ] BL-4 a chart
## Blackbox gaps
- [ ] BL-5 a collector
- [ ] BL-6 [Must, defect] lost records
## Brand new section
- [ ] BL-7 who knows
`);
  assert.deepEqual([...t].map(([id, v]) => [id, v.tier]), [['BL-1', 3], ['BL-2', 1], ['BL-3', 3], ['BL-9', 1], ['BL-4', 2], ['BL-5', 2], ['BL-6', 1], ['BL-7', 3]]);
  assert.equal(t.get('BL-7').known, false);
  assert.equal(tierFromTag('text that says [Must, security] later'), null);
});

test('what an urgent item waits for is urgent too, all the way down; a parked item pulls nothing', () => {
  const t = tiersOf(`## Later work
- [ ] BL-1 [Must, urgent] fix; depends on BL-2
- [ ] BL-2 step; depends on BL-3
- [ ] BL-3 first step
- [ ] BL-4 [Must, urgent, deferred] parked; depends on BL-5
- [ ] BL-5 stays
`);
  assert.deepEqual([...t.values()].map((v) => v.tier), [1, 1, 1, 1, 3]);
  assert.equal(t.get('BL-3').why, 'BL-2 waits for it');
});

test('the queue puts a new urgent item above planned work and postponed work, and leaves parked items out', () => {
  const backlogText = `## Planned now
- [ ] BL-1 [P0] planned
- [ ] BL-2 [Must, rc.98] postponed; Moved: rc.92 -> rc.96; a; Moved: rc.96 -> rc.98; b
## Blackbox gaps
- [ ] BL-3 a collector
- [ ] BL-4 [Must, deferred] parked
## Later work
- [ ] BL-5 [Must, regression] broke yesterday
`;
  const q = buildQueue({ backlogText, map: { ...MAP, sections: [...MAP.sections, { starts: 'Planned now', tier: 3 }] } });
  assert.deepEqual(q.ready.map((r) => [r.id, r.tier]), [['BL-5', 1], ['BL-3', 2], ['BL-1', 3], ['BL-2', 3]]);
  assert.deepEqual(q.counts.tiers, { 1: 1, 2: 1, 3: 2 });
  assert.ok(isDeferred('[Must] DEFERRED by the owner') && !isDeferred('[Must] loads are deferred to idle time'));
});
