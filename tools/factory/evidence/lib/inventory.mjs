// Per-spec rows and the UI state inventory (one row per screen id) with coverage-gap flags.
import { LOOKS } from './uiaudit.mjs';
import { byText, normSpec, specMatch } from './util.mjs';

const uniq = (list) => [...new Set(list)].sort();

function specStatus(tests) {
  if (tests.some((t) => t.status === 'failed')) return 'failed';
  if (tests.some((t) => t.status === 'flaky')) return 'flaky';
  if (tests.every((t) => t.status === 'skipped')) return 'skipped';
  return tests.some((t) => t.status === 'unknown') ? 'unknown' : 'passed';
}

/** One row per e2e spec file. Areas and backlog come from the matrix when there is one. */
export function specRows(tests, matrix) {
  const groups = new Map();
  for (const t of tests) groups.set(t.file, [...(groups.get(t.file) ?? []), t]);
  return [...groups].map(([file, list]) => {
    const m = (matrix?.specs ?? []).filter((s) => specMatch(s.spec, file));
    return {
      file, tests: list.length, status: specStatus(list), durationMs: list.reduce((s, t) => s + t.durationMs, 0),
      areas: matrix ? uniq(m.flatMap((s) => s.areas ?? [])) : null,
      backlog: matrix ? uniq(m.flatMap((s) => s.backlog ?? [])) : null
    };
  }).sort(byText('file'));
}

function linkSpecs(listed, specs, haveE2e) {
  return listed.map(normSpec).sort().map((spec) => {
    const row = specs.find((r) => specMatch(r.file, spec));
    return { spec, status: row ? row.status : haveE2e ? 'not-run' : 'unknown' };
  });
}

function gapReasons(row, { matrix, haveE2e, uiaudit }) {
  const gaps = [];
  if (matrix) {
    if (row.specs.length === 0) gaps.push('no e2e spec');
    else if (haveE2e) {
      const run = row.specs.filter((s) => s.status !== 'not-run');
      if (run.length === 0) gaps.push('linked specs not in the e2e results');
      else if (!run.some((s) => s.status === 'passed' || s.status === 'flaky')) gaps.push('only failing or skipped specs');
    }
  }
  if (uiaudit) for (const look of LOOKS) if (row.looks[look].status !== 'checked') gaps.push(`no uiaudit capture for ${look}`);
  return gaps;
}

function looksFor(id, looks) {
  const out = {};
  for (const look of LOOKS) {
    const r = looks.find((l) => l.id === id && l.look === look);
    out[look] = r ?? { status: 'none', errors: 0, warnings: 0, notes: 0, shot: null };
  }
  return Object.fromEntries(Object.entries(out).map(([k, v]) => [k, { status: v.status, errors: v.errors, warnings: v.warnings, shot: v.shot }]));
}

/** Rows come from the matrix screens; without a matrix, from the uiaudit screen ids. */
export function buildInventory({ matrix, uiaudit, specs, tests, haveE2e }) {
  const ids = matrix ? matrix.screens.map((s) => s.id) : uiaudit ? uniq(uiaudit.looks.map((l) => l.id)) : [];
  const ctx = { matrix, haveE2e, uiaudit };
  const rows = [...new Set(ids)].sort().map((id) => {
    const m = matrix?.screens.find((s) => s.id === id);
    const row = {
      id,
      areas: m ? uniq(m.areas ?? []) : null,
      looks: looksFor(id, uiaudit?.looks ?? []),
      specs: m ? linkSpecs(m.specs ?? [], specs, haveE2e) : null
    };
    row.e2eShots = row.specs ? tests.filter((t) => row.specs.some((s) => specMatch(s.spec, t.file)))
      .flatMap((t) => t.attachments.filter((a) => a.state !== 'missing' && a.contentType.startsWith('image/')).map((a) => a.href)).sort() : [];
    row.gaps = gapReasons(row, ctx);
    return row;
  });
  return { rows, gaps: rows.filter((r) => r.gaps.length).length, hasMatrix: !!matrix, hasUiaudit: !!uiaudit };
}
