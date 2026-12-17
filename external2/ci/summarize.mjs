// CI vehicle only (external2/fidelity-ci, never merged into develop). Sums up a fidelity gate report that is too large to open whole:
// every state that did not pass, grouped by what went wrong, with the names that differ and a few sample pairs per group.
// Usage: node summarize.mjs <out-dir> <dest>. Writes summary.md and summary.json to <dest>, and copies up to SAMPLES pair shots per group.
import { cpSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const SAMPLES = 4;
const [from, to] = process.argv.slice(2);
const report = JSON.parse(readFileSync(path.join(from, 'report.json'), 'utf8'));
const label = (x) => (x && typeof x === 'object' ? (x.role ? x.role + ' ' : '') + (x.name ?? x.text ?? JSON.stringify(x)) : String(x)).slice(0, 140);
const bump = (map, key, n = 1) => map.set(key, (map.get(key) ?? 0) + n);
const top = (map, n = 25) => [...map].sort((a, b) => b[1] - a[1]).slice(0, n);

const groups = new Map();
const onlyProto = new Map();
const onlyBuilt = new Map();
const missingStep = new Map();
const byScreen = new Map();
const byFixture = new Map();
for (const s of report.states) {
  const fails = (s.diffs ?? []).filter((d) => d.severity === 'FAIL');
  if (s.status === 'PASS' && !fails.length) continue;
  bump(byScreen, s.status + ' ' + s.screenId);
  for (const [k, v] of Object.entries(s.fixture ?? {})) bump(byFixture, s.status + ' ' + k + '=' + v);
  const kinds = [...new Set(fails.map((d) => d.kind))].sort().join(' + ') || '(no failing difference)';
  const step = s.status === 'MISSING' && s.path?.length ? label(s.path[s.path.length - 1]) : '';
  if (step) bump(missingStep, step);
  const key = [s.status, s.picture?.reason ?? '', kinds, step].join(' | ');
  if (!groups.has(key)) groups.set(key, { status: s.status, reason: s.picture?.reason ?? '', kinds, step, count: 0, screens: new Map(), samples: [], differ: new Map() });
  const g = groups.get(key);
  g.count++;
  bump(g.screens, s.screenId);
  for (const d of fails) {
    if (Array.isArray(d.proto) && Array.isArray(d.built)) {
      const p = d.proto.map(label), b = d.built.map(label);
      for (const x of p.filter((x) => !b.includes(x))) { bump(onlyProto, d.kind + ': ' + x); bump(g.differ, '- ' + d.kind + ': ' + x); }
      for (const x of b.filter((x) => !p.includes(x))) { bump(onlyBuilt, d.kind + ': ' + x); bump(g.differ, '+ ' + d.kind + ': ' + x); }
      if (p.length === b.length && p.every((x, i) => x === b[i])) bump(g.differ, '= ' + d.kind + ': same items, other order or attributes');
    } else {
      bump(g.differ, '~ ' + d.kind + ': ' + label(d.proto) + ' -> ' + label(d.built));
    }
  }
  if (g.samples.length < SAMPLES) g.samples.push({ id: s.id, screenId: s.screenId, theme: s.theme, viewport: s.viewport, fixture: s.fixture, path: (s.path ?? []).map(label), shot: s.shots?.pair });
}

mkdirSync(to, { recursive: true });
const list = [...groups.values()].sort((a, b) => b.count - a.count);
for (const g of list) for (const x of g.samples) {
  if (x.shot && existsSync(path.join(from, x.shot))) { mkdirSync(path.join(to, path.dirname(x.shot)), { recursive: true }); cpSync(path.join(from, x.shot), path.join(to, x.shot)); }
}
const json = {
  summary: report.summary && { states: report.summary.states, pass: report.summary.pass, fail: report.summary.fail, missing: report.summary.missing },
  protoSha256: report.protoSha256, builtCommit: report.builtCommit, generatedAt: report.generatedAt,
  groups: list.map((g) => ({ ...g, screens: top(g.screens, 15), differ: top(g.differ, 30) })),
  onlyInPrototype: top(onlyProto, 60), onlyInBuilt: top(onlyBuilt, 60), missingSteps: top(missingStep, 40), byScreen: top(byScreen, 80), byFixture: top(byFixture, 80)
};
writeFileSync(path.join(to, 'summary.json'), JSON.stringify(json, null, 1));
const md = ['# Gate summary', '', '```', JSON.stringify(json.summary), '```', ''];
for (const g of json.groups) {
  md.push('## ' + g.count + ' x ' + g.status + (g.reason ? ' (' + g.reason + ')' : '') + ': ' + g.kinds + (g.step ? ' at step "' + g.step + '"' : ''));
  md.push('Screens: ' + g.screens.map(([k, n]) => k + ' ' + n).join(', '));
  for (const [k, n] of g.differ) md.push('- ' + n + ' ' + k);
  for (const x of g.samples) md.push('- sample ' + x.id + ' ' + x.theme + ' ' + x.viewport + ' ' + JSON.stringify(x.fixture) + ' path ' + JSON.stringify(x.path) + ' ' + (x.shot ?? ''));
  md.push('');
}
for (const [title, rows] of [['Only in the prototype', json.onlyInPrototype], ['Only in the built screen', json.onlyInBuilt], ['Missing steps', json.missingSteps], ['By screen', json.byScreen], ['By fixture value', json.byFixture]]) {
  md.push('## ' + title, ...rows.map(([k, n]) => '- ' + n + ' ' + k), '');
}
writeFileSync(path.join(to, 'summary.md'), md.join('\n'));
console.log('summarized ' + list.reduce((n, g) => n + g.count, 0) + ' states in ' + list.length + ' groups');
