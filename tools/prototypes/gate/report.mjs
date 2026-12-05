import { writeFile } from 'node:fs/promises';
import path from 'node:path';
import { verdictKey } from './verdicts.mjs';
import { writeJson } from './runtime.mjs';

const escape = (value) => String(value ?? '').replace(/[&<>"']/g, (character) => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
})[character]);
const stringify = (value) => typeof value === 'string' ? value : JSON.stringify(value, null, 2);
const wordPath = (steps) => steps.map((step) => (
  step.action === 'fill' ? 'Fill ' + step.name : step.group ? step.group.name + ' → ' + step.name : step.name
)).join(' > ') || '(initial)';
const order = { FAIL: 0, MISSING: 1, UNREPRODUCIBLE: 2, PASS: 3 };
const fig = (label, source) => '<figure><figcaption>' + label + '</figcaption><a href="' + escape(source) + '">' +
  '<img loading="lazy" src="' + escape(source) + '" alt="' + label + ' screenshot"></a></figure>';

function metadata(report) {
  const counts = report.summary;
  return counts.states + ' states | PASS ' + counts.pass + ' | FAIL ' + counts.fail + ' | MISSING ' + counts.missing +
    ' | UNREPRODUCIBLE ' + counts.unreproducible + ' | uncovered ' + report.uncoveredControls.length +
    ' | caps ' + report.capsHit.length + ' | not exercised ' + counts.notExercised.length +
    (report.incomplete ? ' | INCOMPLETE' : '');
}

export function printSummary(report, directory, issues = []) {
  console.log(metadata(report));
  for (const reason of issues) console.log('Not ready: ' + reason);
  console.log('Report: ' + path.join(directory, 'report.html'));
}

export async function writeReports(directory, report, verdicts) {
  const sorted = [...report.states].sort((left, right) => (order[left.status] ?? 9) - (order[right.status] ?? 9));
  const skips = report.summary.notExercised.map(({ name, reason }) => 'not exercised: ' + name + ', because ' + reason);
  const coverage = { skipped: skips, uncoveredControls: report.uncoveredControls, capsHit: report.capsHit };
  const title = report.gate + ' fidelity gate';
  const cards = sorted.map((state) => {
    const verdict = verdicts[verdictKey(state)];
    const diffs = state.diffs.map(({ kind, proto, built, severity }) =>
      '<details><summary>' + escape(severity + ' · ' + kind) + '</summary><div class="evidence"><div><h4>Prototype</h4><pre>' +
      escape(stringify(proto)) + '</pre></div><div><h4>Built</h4><pre>' + escape(stringify(built)) + '</pre></div></div></details>').join('');
    return '<article><h2>' + escape(state.title || state.id) + ' <span class="' + escape(state.status) + '">' +
      escape(state.status) + '</span></h2><p>' + escape(wordPath(state.path)) + '</p><p>' +
      escape([state.id, state.theme, state.viewport + ' px', JSON.stringify(state.fixture)].join(' · ')) + '</p>' +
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
    '.PASS{color:#135b31}.shots,.evidence{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:1rem}' +
    'figure{margin:0}figure:last-child{grid-column:1/-1}img{max-width:100%;height:auto}pre{white-space:pre-wrap;overflow-wrap:anywhere}' +
    'details{padding:.4rem 0}summary{cursor:pointer}.verdict{border:1px solid #a8b2c1;padding:.6rem;margin-top:.6rem}' +
    '@media(max-width:600px){.shots,.evidence{grid-template-columns:minmax(0,1fr)}}' +
    '</style><h1>' + escape(title) + '</h1><p>' + escape(metadata(report)) + '</p>' +
    '<details><summary>Coverage</summary><pre>' + escape(stringify(coverage)) + '</pre></details>' + cards + '</html>';
  const md = ['# ' + title, metadata(report), ...skips, '## Coverage', JSON.stringify(coverage, null, 2)];
  for (const state of sorted) {
    const verdict = verdicts[verdictKey(state)];
    md.push('## ' + state.status + ' · ' + (state.title || state.id), wordPath(state.path),
      [state.id, state.theme, state.viewport + ' px', JSON.stringify(state.fixture)].join(' · '),
      'Verdict ' + (verdict?.verdict || 'Pending') + (verdict?.note ? ' · ' + verdict.note : ''),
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
