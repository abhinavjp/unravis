#!/usr/bin/env node
// Prints the Blackbox coverage counts from repository files, so no report copies numbers by hand.
// Run: node tools/blackbox/coverage-status.mjs [--released <tag>] [--json]
// implemented = the generated collection matrix; released = the matrix at the newest rc tag (or --released);
// verified = docs/blackbox/live-verified.json (a row is listed only with a read of a real recording); missing = planned rows.
// containerOnly = that file's "container" list (a disposable server in a container); shown apart, never as verified.
// charts = the same rows through the matrix chart door (see status() below).
// synthetic = docs/blackbox/synthetic-charts.json, the rows the chart journey (internal/server, TestSynthChartJourneyDrawsEveryMatrixRow)
// drew from the synthetic recording of internal/blackbox/synth. It is test data: shown on its own lines, never as a real recording.
// blocked = a row of that file's "blocked" list, with its reason. Stage gaps come from collection-expectations.json.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

export function status({ matrix, expectations, released, live, synthetic }) {
  const built = matrix.rows.filter((r) => r.implemented === true);
  const ids = new Set(built.map((r) => r.id));
  const inRelease = released ? released.rows.filter((r) => r.implemented === true && ids.has(r.id)).map((r) => r.id) : null;
  const verified = (live.verified ?? []).filter((v) => ids.has(v.id)).map((v) => v.id);
  // Container evidence is counted on its own and never added to the verified figure: it is not the owner's recording.
  const container = (live.container ?? []).filter((v) => ids.has(v.id) && !verified.includes(v.id)).map((v) => v.id);
  const blocked = (live.blocked ?? []).filter((v) => ids.has(v.id) && !verified.includes(v.id));
  const gaps = [];
  for (const c of expectations.classes) {
    for (const [stage, a] of Object.entries(c.stages)) if (a.state === 'gap') gaps.push({ class: c.id, stage, backlog: a.backlog });
  }
  // Charts use the same rows and the same three words. A row has a chart when the matrix chart door is "yes"; a row the door calls
  // not_applicable is not counted at all. A chart is "seen" only with a row in live-verified.json "charts" (drawn from a real recording).
  const chartable = built.filter((r) => (r.doors?.chart?.state ?? 'no') !== 'not_applicable');
  const drawn = chartable.filter((r) => r.doors?.chart?.state === 'yes').map((r) => r.id);
  const releasedChart = released ? released.rows.filter((r) => r.implemented === true && r.doors?.chart?.state === 'yes' && drawn.includes(r.id)).length : null;
  const seen = (live.charts ?? []).filter((v) => drawn.includes(v.id)).map((v) => v.id);
  // Synthetic evidence is a third class, apart from a real recording and from a container: it proves the chart path draws the row, not
  // that a server ever produced it. Rows the chart door calls not_applicable ("a journey test must prove it") are counted on their own.
  const synth = [...new Set((synthetic?.charts ?? []).map((v) => v.id))].filter((id) => ids.has(id));
  const charts = {
    applicable: chartable.length,
    built: drawn.length,
    released: releasedChart,
    seenOnRealRecording: seen.length,
    drawnFromSynthetic: synth.filter((id) => drawn.includes(id)).length,
    journeyOnlyDrawnFromSynthetic: synth.filter((id) => !drawn.includes(id)).length,
    builtNotDrawnFromSynthetic: drawn.filter((id) => !synth.includes(id)),
    syntheticNotDrawn: (synthetic?.notDrawn ?? []).filter((v) => ids.has(v.id)).map((v) => ({ id: v.id, reason: v.reason })),
    noChart: chartable.filter((r) => r.doors?.chart?.state !== 'yes').map((r) => ({ id: r.id, state: r.doors?.chart?.state ?? 'no' })),
  };
  return {
    charts,
    rows: matrix.rows.length,
    implemented: built.length,
    released: inRelease === null ? null : inRelease.length,
    unreleased: inRelease === null ? null : built.map((r) => r.id).filter((id) => !inRelease.includes(id)),
    verified: verified.length,
    notVerified: built.length - verified.length,
    containerOnly: container.length,
    noEvidence: built.length - verified.length - container.length,
    blocked,
    missing: matrix.rows.filter((r) => r.implemented !== true).map((r) => ({ id: r.id, title: r.title })),
    stageGaps: gaps,
  };
}

export function markdown(s, tag) {
  const out = ['# Blackbox coverage', '',
    `- Collections in the matrix: ${s.rows}`,
    `- Implemented: ${s.implemented}`,
    `- Released (${tag ?? 'no rc tag found'}): ${s.released ?? 'unknown'}`,
    `- Verified on a real recording: ${s.verified} (not verified: ${s.notVerified}, of which blocked: ${s.blocked.length})`,
    `- Recorded and read back only in a container (not production): ${s.containerOnly}`,
    `- No recording evidence at all: ${s.noEvidence}`,
    `- Missing (planned, not built): ${s.missing.length}`,
    `- Open collection-to-investigation stages: ${s.stageGaps.length}`, '',
    '## Charts',
    `- Collections that should have a chart: ${s.charts.applicable}`,
    `- Chart built: ${s.charts.built}`,
    `- Chart released (${tag ?? 'no rc tag found'}): ${s.charts.released ?? 'unknown'}`,
    `- Chart checked drawn from a real recording (recorded evidence only): ${s.charts.seenOnRealRecording}`,
    `- Chart checked drawn from the synthetic recording: ${s.charts.drawnFromSynthetic}`,
    `- SQL lines with no chart door of their own, checked drawn from the synthetic recording: ${s.charts.journeyOnlyDrawnFromSynthetic}`,
    ...s.charts.builtNotDrawnFromSynthetic.map((id) => `- Chart built but not drawn from the synthetic recording: ${id}`),
    ...s.charts.syntheticNotDrawn.map((c) => `- Not drawn by the series route: ${c.id} (${c.reason})`),
    ...s.charts.noChart.map((c) => `- No chart: ${c.id} (${c.state})`), '',
    '## Missing', ...s.missing.map((m) => `- ${m.id}: ${m.title}`), '',
    '## Blocked', ...s.blocked.map((b) => `- ${b.id}: ${b.reason}`), '',
    '## Stage gaps', ...s.stageGaps.map((g) => `- ${g.class}: ${g.stage} (${g.backlog})`), ''];
  return out.join('\n');
}

function main(argv) {
  const git = (...a) => execFileSync('git', a, { encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 1 << 26 });
  const read = (p) => JSON.parse(readFileSync(p, 'utf8'));
  const flag = argv.indexOf('--released');
  let tag = flag >= 0 ? argv[flag + 1] : null;
  let released = null;
  try {
    tag ??= git('tag', '--list', 'v*-rc.*', '--sort=-version:refname').split('\n')[0] || null;
    if (tag) released = JSON.parse(git('show', `${tag}:docs/blackbox/collection-matrix.json`));
  } catch { released = null; }
  const s = status({
    matrix: read('docs/blackbox/collection-matrix.json'),
    expectations: read('docs/blackbox/collection-expectations.json'),
    live: read('docs/blackbox/live-verified.json'),
    synthetic: (() => { try { return read('docs/blackbox/synthetic-charts.json'); } catch { return null; } })(),
    released,
  });
  console.log(argv.includes('--json') ? JSON.stringify({ releasedTag: tag, ...s }, null, 2) : markdown(s, tag));
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main(process.argv.slice(2));
