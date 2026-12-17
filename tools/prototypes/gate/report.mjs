import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { verdictKey } from './verdicts.mjs';
import { changedMask, copyInto, deltaStates } from './incremental.mjs';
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

const pictureLine = ({ fraction, total }) => 'Picture difference ' + (100 * fraction).toFixed(3) + '% of ' + total + ' blocks';

export function pictureCounts(states) {
  const checked = states.filter((state) => state.picture?.checked).length;
  return { checked, failed: states.filter((state) => state.diffs?.some(({ kind }) => kind === 'picture')).length, skipped: states.length - checked };
}

function metadata(report) {
  const counts = report.summary;
  const picture = pictureCounts(report.states);
  return counts.states + ' states | PASS ' + counts.pass + ' | FAIL ' + counts.fail + ' | MISSING ' + counts.missing +
    ' | UNREPRODUCIBLE ' + counts.unreproducible + ' | uncovered ' + report.uncoveredControls.length +
    ' | caps ' + report.capsHit.length + ' | TOOLING-ERROR ' + (counts['tooling-error'] ?? 0) +
    ' | picture ' + picture.checked + ' checked / ' + picture.failed + ' fail / ' + picture.skipped + ' skipped' +
    ' | pairs ' + (counts.pairs ?? 0) + ' | sheets ' + Object.keys(report.sheets ?? {}).length +
    ' | not exercised ' + counts.notExercised.reduce((sum, row) => sum + row.count, 0) +
    (counts.reused !== undefined ? ' | reused ' + counts.reused + ' | recaptured ' + counts.recaptured : '') +
    (counts.retried !== undefined ? ' | retried ' + counts.retried + ' | retried recovered ' + counts.retriedRecovered : '') +
    (report.incomplete ? ' | INCOMPLETE' : '');
}

// Stage times are lane seconds for capture and diff (summed over parallel lanes, so they can exceed the wall clock); totalS is wall clock.
export const timingLine = (report) => report.timing ? 'Timing: enumerate ' + report.timing.enumerateS + ' s | prototype capture ' +
  report.timing.captureProtoS + ' s | built capture ' + report.timing.captureBuiltS + ' s | diff ' + report.timing.diffS +
  ' s | report ' + report.timing.reportS + ' s | total ' + report.timing.totalS + ' s (capture and diff are summed over lanes)' : '';

export function printSummary(report, directory, issues = []) {
  console.log(metadata(report));
  if (report.timing) console.log(timingLine(report));
  for (const reason of issues) console.log('Not ready: ' + reason);
  console.log('Report: ' + path.join(directory, 'report.html'));
}

export async function writeSheets(directory, report, delta) {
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
  report.delta = await writeDelta(directory, report, delta);
  return sheets;
}

// What a reviewer reads instead of every pair: states with no verdict after carry-over, and carried ones whose pair visibly moved.
async function writeDelta(directory, report, delta) {
  const head = '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">' +
    '<title>Delta review</title><style>body{max-width:100rem;margin:auto;padding:1rem;font:1rem system-ui}' +
    'article{border:1px solid #a8b2c1;border-radius:.5rem;padding:1rem;margin:1rem 0}.three{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:1rem}' +
    'figure{margin:0}img{max-width:100%;height:auto;display:block}@media(max-width:900px){.three{grid-template-columns:minmax(0,1fr)}}</style>' +
    '<p><a href="report.html">Fidelity report</a></p><h1>Delta review</h1>';
  const page = (body) => writeFile(path.join(directory, 'delta.html'), head + body + '</html>');
  if (!delta?.baseline) {
    await page('<p>No baseline run was used, so there is no delta. Review the sheets and pairs in the full report.</p>');
    return { file: 'delta.html', states: null };
  }
  const { verdicts, baseline, images } = delta;
  const states = deltaStates(report, verdicts, baseline.report.states);
  if (!states.length) {
    await page('<p>No state changed visibly.</p>');
    return { file: 'delta.html', states: 0 };
  }
  const prior = new Map(baseline.report.states.map((state) => [verdictKey(state), state]));
  await mkdir(path.join(directory, 'delta'), { recursive: true });
  const cards = [];
  await forEachConcurrent(states, parallelism, async (state, index) => {
    const old = prior.get(verdictKey(state));
    const name = 'delta/' + state.id + '-' + state.theme + '-' + state.viewport;
    const figures = [];
    let note = old ? '' : 'New state: it has no baseline pair. ';
    if (old?.shots?.pair && !state.reused) {
      await copyInto(path.join(baseline.directory, old.shots.pair), path.join(directory, name + '-baseline.png')).catch((error) => {
        if (error.code !== 'ENOENT') throw error;
      });
      figures.push(fig('Baseline pair', name + '-baseline.png'));
    } else if (old?.shots?.pair) {
      figures.push(fig('Baseline pair (reused, same file)', state.shots.pair));
    }
    figures.push(fig('New pair', state.shots.pair));
    if (old?.shots?.pair && images) {
      try {
        const [before, after] = await Promise.all([readFile(path.join(baseline.directory, old.shots.pair)), readFile(path.join(directory, state.shots.pair))]);
        const left = images.PNG.sync.read(before);
        const right = images.PNG.sync.read(after);
        if (left.width !== right.width || left.height !== right.height) note += 'Pair size changed, so there is no mask. ';
        else {
          const mask = changedMask(left, right);
          const png = new images.PNG({ width: mask.width, height: mask.height });
          mask.data.copy(png.data);
          await writeFile(path.join(directory, name + '-mask.png'), images.PNG.sync.write(png, { deflateLevel: 1, filterType: 1 }));
          figures.push(fig('Changed pixels (' + mask.changed + ')', name + '-mask.png'));
        }
      } catch (error) {
        if (error.code !== 'ENOENT') throw error;
        note += 'A pair file is missing, so there is no mask. ';
      }
    }
    const verdict = verdicts[verdictKey(state)];
    cards[index] = '<article><h2>' + escape(state.title || state.id) + '</h2><p>' + escape(wordPath(state.path)) + '</p><p>' +
      escape([state.id, state.theme, state.viewport + ' px', JSON.stringify(state.fixture)].join(' · ')) + '</p>' +
      '<p>' + escape(note + (verdict?.carried ? 'Verdict carried as ' + verdict.carried + '.' : 'No verdict yet.')) + '</p><div class="three">' + figures.join('') + '</div></article>';
  });
  await page('<p>' + states.length + ' states to read.</p>' + cards.join('\n'));
  return { file: 'delta.html', states: states.length };
}

const deviationLines = (report) => (report.deviations ?? []).map(({ id, note, approved, states }) =>
  'Deviation ' + id + ' · ' + (approved ? 'approved by nachi' : 'awaiting nachi') + ' · ' + states + ' states · ' + note);
const deviationHtml = (report) => report.deviations?.length
  ? '<h2>Deviations from the prototype</h2><ul>' + report.deviations.map(({ id, note, approved, states }) =>
    '<li><strong>' + escape(id) + '</strong> · ' + (approved ? 'approved by nachi' : 'awaiting nachi') + ' · ' + states + ' states<br>' + escape(note) + '</li>').join('') + '</ul>'
  : '';

export async function writeReports(directory, report, verdicts) {
  report.summary.picture = pictureCounts(report.states);
  const sorted = [...report.states].sort((left, right) => (order[left.status] ?? 9) - (order[right.status] ?? 9));
  const skips = (report.summary.controlExclusions ?? []).map(({ name, screen, reason }) => 'not exercised: ' + name + (screen ? ' on ' + screen : '') + ', because ' + reason);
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
      (state.pixel ? '<p>Pixel difference ' + escape(state.pixel.percent.toFixed(2)) + '%</p>' : '') +
      (state.picture?.checked ? '<p>' + escape(pictureLine(state.picture)) + '</p>' : '') + diffs +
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
    (report.timing ? '<p>' + escape(timingLine(report)) + '</p>' : '') +
    (report.delta ? '<p><a href="' + escape(report.delta.file) + '">Delta review</a></p>' : '') +
    (sheetLinks ? '<details open><summary>Review sheets</summary><ul>' + sheetLinks + '</ul></details>' : '') +
    deviationHtml(report) + '<h2>Capture coverage</h2><ul>' + coverageLines.map((line) => '<li>' + escape(line) + '</li>').join('') + '</ul>' +
    '<details><summary>Coverage details</summary><pre>' + escape(stringify(coverage)) + '</pre>' +
    '<p><a href="report.json">Full paths, uncovered controls, and covering state IDs</a></p></details>' + cards + '</html>';
  const md = ['# ' + title, metadata(report), ...(report.timing ? [timingLine(report)] : []), ...deviationLines(report), ...skips, '## Capture coverage', ...coverageLines,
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
    if (state.picture?.checked) md.push(pictureLine(state.picture));
    if (state.pixel) md.push('Pixel difference ' + state.pixel.percent.toFixed(2) + '%');
  }
  await Promise.all([
    writeJson(path.join(directory, 'report.json'), report),
    writeFile(path.join(directory, 'report.html'), html),
    writeFile(path.join(directory, 'report.md'), md.join('\n\n') + '\n')
  ]);
}
