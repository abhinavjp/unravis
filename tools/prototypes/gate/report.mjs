import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { verdictKey } from './verdicts.mjs';
import { forEachConcurrent, parallelism, writeJson } from './runtime.mjs';

const escape = (value) => String(value ?? '').replace(/[&<>"']/g, (character) => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
})[character]);
const stringify = (value) => typeof value === 'string' ? value : JSON.stringify(value, null, 2);
const wordPath = (steps) => steps.map((step) => (
  step.action === 'fill' ? 'Fill ' + step.name : step.group ? step.group.name + ' → ' + step.name : step.name
)).join(' > ') || '(initial)';
const order = { FAIL: 0, MISSING: 1, UNREPRODUCIBLE: 2, 'TOOLING-ERROR': 3, PASS: 4 };
const fig = (label, source) => '<figure><figcaption>' + label + '</figcaption><a href="' + escape(source) + '">' +
  '<img loading="lazy" src="' + escape(source) + '" alt="' + label + ' screenshot"></a></figure>';

function metadata(report) {
  const counts = report.summary;
  return counts.states + ' states | PASS ' + counts.pass + ' | FAIL ' + counts.fail + ' | MISSING ' + counts.missing +
    ' | UNREPRODUCIBLE ' + counts.unreproducible + ' | uncovered ' + report.uncoveredControls.length +
    ' | caps ' + report.capsHit.length + ' | TOOLING-ERROR ' + (counts['tooling-error'] ?? 0) +
    ' | pairs ' + (counts.pairs ?? 0) + ' | sheets ' + Object.keys(report.sheets ?? {}).length +
    ' | not exercised ' + counts.notExercised.reduce((sum, row) => sum + row.count, 0) +
    (report.incomplete ? ' | INCOMPLETE' : '');
}

export function printSummary(report, directory, issues = []) {
  console.log(metadata(report));
  for (const reason of issues) console.log('Not ready: ' + reason);
  console.log('Report: ' + path.join(directory, 'report.html'));
}

export async function writeSheets(directory, report) {
  await mkdir(path.join(directory, 'sheets'), { recursive: true });
  const groups = Map.groupBy(report.states, (state) => state.screenId);
  const coveredCounts = new Map();
  for (const { theme, viewport, skipped } of report.summary.notExercised) {
    for (const { coverId } of skipped) {
      const key = verdictKey({ id: coverId, theme, viewport });
      coveredCounts.set(key, (coveredCounts.get(key) ?? 0) + 1);
    }
  }
  const sheets = Object.fromEntries([...groups].map(([screenId, states]) => {
    const entries = [];
    const dimensions = Map.groupBy(states, ({ theme, viewport }) => theme + '|' + viewport);
    for (const rows of dimensions.values()) {
      const [cover] = rows.filter((state) => state.shots?.pair).sort((a, b) =>
        Number(b.status === 'PASS') - Number(a.status === 'PASS') ||
        (coveredCounts.get(verdictKey(b)) ?? 0) - (coveredCounts.get(verdictKey(a)) ?? 0));
      if (cover) {
        const { id, theme, viewport, pairHash, shots, status } = cover;
        entries.push({ id, theme, viewport, pairHash, shot: shots.pair, status });
      }
    }
    return [screenId, { file: 'sheets/' + screenId + '.html', entries }];
  }));
  await forEachConcurrent(Object.entries(sheets), parallelism, async ([screenId, { file, entries }]) => {
    const html = '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">' +
      '<title>' + escape(screenId) + '</title><style>body{max-width:100rem;margin:auto;padding:1rem;font:1rem system-ui}' +
      'figure{margin:0 0 2rem}img{max-width:100%;height:auto;display:block}</style>' +
      '<p><a href="../report.html">Fidelity report</a></p><h1>' + escape(screenId) + '</h1>' +
      (entries.length ? entries.map(({ id, theme, viewport, shot, status }) =>
        fig(escape(theme + ' · ' + viewport + ' px · ' + status + ' · ' + id), '../' + shot)).join('') :
        '<p>No comparison images captured.</p>') + '</html>';
    await writeFile(path.join(directory, file), html);
  });
  return sheets;
}

const deviationLines = (report) => (report.deviations ?? []).map(({ id, note, approved, states }) =>
  'Deviation ' + id + ' · ' + (approved ? 'approved by nachi' : 'awaiting nachi') + ' · ' + states + ' states · ' + note);
const deviationHtml = (report) => report.deviations?.length
  ? '<h2>Deviations from the prototype</h2><ul>' + report.deviations.map(({ id, note, approved, states }) =>
    '<li><strong>' + escape(id) + '</strong> · ' + (approved ? 'approved by nachi' : 'awaiting nachi') + ' · ' + states + ' states<br>' + escape(note) + '</li>').join('') + '</ul>'
  : '';

export async function writeReports(directory, report, verdicts) {
  const sorted = [...report.states].sort((left, right) => (order[left.status] ?? 9) - (order[right.status] ?? 9));
  const skips = (report.summary.controlExclusions ?? []).map(({ name, reason }) => 'not exercised: ' + name + ', because ' + reason);
  const coverage = {
    notExercised: report.summary.notExercised.map(({ skipped, ...row }) => row),
    controlExclusions: skips,
    uncoveredControls: [...Map.groupBy(report.uncoveredControls, ({ fixture, reason }) =>
      JSON.stringify({ fixture, reason }))].map(([group, entries]) => ({ ...JSON.parse(group), count: entries.length })),
    capsHit: report.capsHit,
    toolingErrors: { count: report.toolingErrors?.length ?? 0, examples: report.toolingErrors?.slice(0, 5) }
  };
  const coverageLines = coverage.notExercised.map(({ theme, viewport, count, reason }) =>
    theme + ' at ' + viewport + ' px · ' + count + ' states with no capture' + (count ? ' · ' + reason : ''));
  const sheetLinks = Object.entries(report.sheets ?? {}).map(([id, sheet]) =>
    '<li><a href="' + escape(sheet.file) + '">' + escape(id) + '</a></li>').join('');
  const title = report.gate + ' fidelity gate';
  const cards = sorted.map((state) => {
    const verdict = verdicts[verdictKey(state)];
    const sheet = report.sheets?.[state.screenId];
    const diffs = state.diffs.map(({ kind, proto, built, severity }) =>
      '<details><summary>' + escape(severity + ' · ' + kind) + '</summary><div class="evidence"><div><h4>Prototype</h4><pre>' +
      escape(stringify(proto)) + '</pre></div><div><h4>Built</h4><pre>' + escape(stringify(built)) + '</pre></div></div></details>').join('');
    return '<article><h2>' + escape(state.title || state.id) + ' <span class="' + escape(state.status) + '">' +
      escape(state.status) + '</span></h2><p>' + escape(wordPath(state.path)) + '</p><p>' +
      escape([state.id, state.theme, state.viewport + ' px', JSON.stringify(state.fixture)].join(' · ')) + '</p>' +
      (sheet ? '<p><a href="' + escape(sheet.file) + '">Review sheet</a></p>' : '') +
      (state.builtReplayFrom ? '<p>Built replay stopped at the same missing step as ' + escape(state.builtReplayFrom) + '.</p>' : '') +
      '<div class="shots">' + Object.entries(state.shots).map(([key, source]) =>
        fig({ proto: 'Prototype', built: 'Built', pair: 'Pair' }[key], source)).join('') + '</div>' +
      (state.pixel ? '<p>Pixel difference ' + escape(state.pixel.percent.toFixed(2)) + '%</p>' : '') + diffs +
      '<div class="verdict"><strong>Verdict</strong> ' + escape(verdict?.verdict || 'Pending') +
      (verdict?.note ? '<p>' + escape(verdict.note) + '</p>' : '') + '</div></article>';
  }).join('\n');
  const html = '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">' +
    '<title>' + escape(title) + '</title><style>' +
    'body{font:1rem system-ui;margin:auto;padding:1rem;max-width:90rem;color:#162131;background:#f3f6fa}' +
    'article{background:white;border:1px solid #a8b2c1;border-radius:.5rem;overflow-wrap:anywhere;padding:1rem;margin:1rem 0}' +
    'h2 span{font-size:.8rem;padding:.2rem .4rem;border-radius:.25rem;background:#e9ebf3}.FAIL,.MISSING,.UNREPRODUCIBLE{color:#930f22}' +
    '.PASS{color:#135b31}.DEVIATION{color:#8a5a00}.shots,.evidence{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:1rem}' +
    'figure{margin:0}figure:last-child{grid-column:1/-1}img{max-width:100%;height:auto}pre{white-space:pre-wrap;overflow-wrap:anywhere}' +
    'details{padding:.4rem 0}summary{cursor:pointer}.verdict{border:1px solid #a8b2c1;padding:.6rem;margin-top:.6rem}' +
    '@media(max-width:600px){.shots,.evidence{grid-template-columns:minmax(0,1fr)}}' +
    '</style><h1>' + escape(title) + '</h1><p>' + escape(metadata(report)) + '</p>' +
    (sheetLinks ? '<details open><summary>Review sheets</summary><ul>' + sheetLinks + '</ul></details>' : '') +
    deviationHtml(report) + '<h2>Capture coverage</h2><ul>' + coverageLines.map((line) => '<li>' + escape(line) + '</li>').join('') + '</ul>' +
    '<details><summary>Coverage details</summary><pre>' + escape(stringify(coverage)) + '</pre>' +
    '<p><a href="report.json">Full paths, uncovered controls, and covering state IDs</a></p></details>' + cards + '</html>';
  const md = ['# ' + title, metadata(report), ...deviationLines(report), ...skips, '## Capture coverage', ...coverageLines,
    JSON.stringify(coverage, null, 2), '[Full paths, uncovered controls, and covering state IDs](report.json)'];
  for (const state of sorted) {
    const verdict = verdicts[verdictKey(state)];
    const sheet = report.sheets?.[state.screenId];
    md.push('## ' + state.status + ' · ' + (state.title || state.id), wordPath(state.path),
      [state.id, state.theme, state.viewport + ' px', JSON.stringify(state.fixture)].join(' · '),
      'Verdict ' + (verdict?.verdict || 'Pending') + (verdict?.note ? ' · ' + verdict.note : ''),
      ...(sheet ? ['[Review sheet](' + sheet.file + ')'] : []),
      ...Object.entries(state.shots).map(([key, source]) => '- ' + key + ' ' + source),
      ...state.diffs.map(({ kind, proto, built, severity }) => '- ' + severity + ' · ' + kind +
        '\n  - Prototype ' + JSON.stringify(proto) + '\n  - Built ' + JSON.stringify(built)));
    if (state.pixel) md.push('Pixel difference ' + state.pixel.percent.toFixed(2) + '%');
  }
  await Promise.all([
    writeJson(path.join(directory, 'report.json'), report),
    writeFile(path.join(directory, 'report.html'), html),
    writeFile(path.join(directory, 'report.md'), md.join('\n\n') + '\n')
  ]);
}
