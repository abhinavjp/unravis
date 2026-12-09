// Attach measured impact and regression evidence to a gate result.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { logPath, resultPath, validate } from './gate-result.mjs';
import { loadMap, selectE2e } from '../../ci/impact.mjs';
import { fails as diffCoverFails } from '../../ci/diff-cover.mjs';

const warn = (message) => console.error(`gate-impact: warning: ${message}`);
const readJson = (file) => JSON.parse(fs.readFileSync(file, 'utf8'));

function measured(read, missing) {
  try {
    return read();
  } catch (err) {
    if (missing && err.code === 'ENOENT') return { reason: missing };
    const reason = err.message.split(/\r?\n/, 1)[0];
    warn(reason);
    return { reason };
  }
}

function current(report, head, base) {
  if (!report || !head) return report;
  if (!report.head) return report.reason ? report : { reason: 'report has no recorded head' };
  if (report.head !== head) return { reason: `stale report for head ${report.head}` };
  if (report.base && report.base !== base) return { reason: `stale report for base ${report.base}` };
  return report;
}

export function noCoverageLoss(regression) {
  const values = [regression.ratchet, regression.diffCover];
  return values.includes('fail') ? 'fail' : values.every((v) => v === 'pass') ? 'pass' : 'unknown';
}

export function facts({ impact, ratchet, diffCover, map, head, base } = {}) {
  const selection = current(impact, head, base);
  let impactFacts = { areas: null, specs: null, reason: selection?.reason ?? 'no valid impact report' };
  if (!selection?.reason && Array.isArray(selection?.files) && Array.isArray(selection.e2e?.specs)) {
    const selected = measured(() => {
      const specs = selection.e2e.specs;
      if (selection.widen === true || selection.e2e.all === true) return { areas: 'all', specs, widened: true };
      const e2e = selectE2e(selection.files, map, specs);
      return e2e.all ? { areas: 'all', specs, widened: true } : { areas: [...e2e.areas].sort(), specs };
    });
    impactFacts = selected.reason ? { ...impactFacts, reason: selected.reason } : selected;
  }
  const matrix = current(ratchet, head);
  const coverage = current(diffCover, head, base);
  const regression = {
    ratchet: typeof matrix?.ok === 'boolean' ? (matrix.ok ? 'pass' : 'fail') : 'unknown',
    diffCover: ['pass', 'fail'].includes(coverage?.verdict) ? coverage.verdict : 'unknown',
  };
  if (regression.ratchet === 'unknown') regression.ratchetReason = matrix?.reason ?? 'no valid matrix ratchet verdict';
  if (regression.diffCover === 'unknown') regression.diffCoverReason = coverage?.reason ?? 'no valid diff-cover verdict';
  regression.noCoverageLoss = noCoverageLoss(regression);
  return { impact: impactFacts, regression };
}

function impactReport(base, head) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gate-impact-'));
  try {
    const report = path.join(dir, 'impact.json');
    const env = { ...process.env, GOFLAGS: `${process.env.GOFLAGS ?? ''} -mod=readonly`.trim() };
    delete env.GITHUB_OUTPUT;
    delete env.GITHUB_STEP_SUMMARY;
    execFileSync(process.execPath, ['tools/ci/impact.mjs', '--base', base, '--head', head, '--report', report], {
      env, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true,
    });
    return readJson(report);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function ratchetReport(runId, head) {
  if (process.env.PREPUSH_RATCHET_REPORT) {
    return measured(() => readJson(process.env.PREPUSH_RATCHET_REPORT), 'matrix ratchet report is missing');
  }
  // Step 4 captures check-matrix output on failure and prints "ok" when the tool checks pass.
  return measured(() => {
    const log = fs.readFileSync(logPath(runId, '4'), 'utf8').split(/\r?\n/);
    if (log.includes('FAIL: test impact matrix check') && log.includes('check-matrix: FAILED')) return { head, ok: false };
    if (log.includes('ok') && !log.some((line) => line.startsWith('FAIL: '))) return { head, ok: true };
    return { reason: 'step 4 log contains no measured matrix ratchet verdict' };
  }, 'step 4 matrix ratchet log is missing');
}

function diffCoverReport() {
  if (process.env.PREPUSH_DIFF_COVER_REPORT) {
    return measured(() => readJson(process.env.PREPUSH_DIFF_COVER_REPORT), 'diff-cover report is missing');
  }
  const file = process.env.GITHUB_STEP_SUMMARY;
  if (!file) return { reason: 'no diff-cover report; the local gate does not generate one' };
  return measured(() => {
    const summary = fs.readFileSync(file, 'utf8');
    const reports = summary.split(/^## Diff coverage\r?$/m).slice(1);
    if (reports.length !== 1) return { reason: 'no unique diff-cover report in the CI step summary' };
    const row = reports[0].match(/^Changed lines the tests can see: \*\*(\d+)\*\*; run by a test: \*\*(\d+)\*\* \(\*\*[\d.]+%\*\*\)\. Threshold ([\d.]+)% from (\d+) lines/m);
    const head = process.env.GITHUB_SHA;
    if (!row) return { head, reason: 'diff-cover report contains no measurable changed lines' };
    const [measurable, covered, min, minLines] = row.slice(1).map(Number);
    if (measurable === 0 || covered > measurable || !Number.isFinite(min)) return { head, reason: 'invalid diff-cover counts or threshold' };
    const verdict = diffCoverFails({ measurable, percent: covered / measurable * 100 }, { min, minLines }) ? 'fail' : 'pass';
    return { head, verdict };
  }, 'CI step summary is missing');
}

function collectFacts({ base, testedHead: head, runId }) {
  let map;
  const impact = measured(() => {
    const report = impactReport(base, head);
    if (!report.widen && !report.e2e?.all) map = loadMap();
    return report;
  });
  return facts({ head, base, impact, map, ratchet: ratchetReport(runId, head), diffCover: diffCoverReport() });
}

function checkedResult(contents) {
  const result = JSON.parse(contents);
  const errors = validate(result);
  if (errors.length) throw new Error(errors.join('; '));
  return result;
}

export function appendFacts(file, inputs) {
  const original = fs.readFileSync(file, 'utf8');
  const result = checkedResult(original);
  Object.assign(result, inputs ? facts(inputs) : collectFacts(result));
  const temporary = `${file}.${process.pid}.impact.tmp`;
  try {
    fs.writeFileSync(temporary, `${JSON.stringify(result, null, 2)}\n`);
    if (fs.readFileSync(file, 'utf8') !== original) throw new Error('gate result changed while collecting evidence');
    fs.renameSync(temporary, file);
  } finally {
    fs.rmSync(temporary, { force: true });
  }
  return result;
}

// The running result predates argument parsing and fetch. Re-measure if the gate used a different diff.
export function preserveFacts(file, result) {
  const previous = measured(() => checkedResult(fs.readFileSync(file, 'utf8')), 'running gate result is missing');
  const reason = previous.reason ?? 'no impact or regression evidence from this run';
  const unknown = { reason };
  const evidence = facts({ impact: unknown, ratchet: unknown, diffCover: unknown });
  if (previous.runId !== result.runId || (!previous.impact && !previous.regression)) return evidence;
  if (previous.base !== result.base || previous.testedHead !== result.testedHead) return collectFacts(result);
  return { impact: previous.impact ?? evidence.impact, regression: previous.regression ?? evidence.regression };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    appendFacts(resultPath());
  } catch (err) {
    warn(`${err.message}; impact and regression are unknown`);
  }
}
