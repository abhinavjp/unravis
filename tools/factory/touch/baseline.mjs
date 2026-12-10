import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { exactKeys, parseArgs, utc } from '../lib/cli-util.mjs';

const rulesPath = fileURLToPath(new URL('./baseline-rules.json', import.meta.url));
const classes = Object.freeze(['direction', 'feedback', 'decision', 'routine nudge', 'routine approval']);
const duration = 14 * 24 * 60 * 60 * 1000;
const maxEndAge = 7 * 24 * 60 * 60 * 1000;
const source = 'project-chat-and-threads';
const usage = `Usage: node tools/factory/touch/baseline.mjs --check <evidence>
       node tools/factory/touch/baseline.mjs --write <evidence> --end <UTC timestamp> [--replace-unknown]
For --write, pass only a JSON object of counts on stdin, one non-negative integer
for each class: ${classes.join(', ')}. Read the published rules first.
The classified window is [end minus 14 days, end); do not write unresolved messages.
The end must be no more than 7 days before generation, and counts cannot all be zero.
--replace-unknown replaces only an unmeasured placeholder, never a measured baseline.`;

export function rulesHash(file = rulesPath) {
  return crypto.createHash('sha256').update(fs.readFileSync(file, 'utf8').replace(/\r\n/g, '\n')).digest('hex');
}

class NoMeasurementError extends Error {}

function validateCounts(counts) {
  exactKeys(counts, classes, 'counts');
  for (const name of classes) {
    if (!Number.isSafeInteger(counts[name]) || counts[name] < 0) throw new Error('Counts must be non-negative safe integers');
  }
  if (classes.every((name) => counts[name] === 0)) throw new NoMeasurementError('all counts are zero: not a measurement');
}

function validatePlaceholder(pending) {
  exactKeys(pending, ['status', 'source', 'window', 'counts', 'rulesHash', 'generatedAt'], 'placeholder');
  exactKeys(pending.window, ['start', 'end', 'days'], 'window');
  exactKeys(pending.counts, classes, 'counts');
  if (pending.status !== 'unknown' || pending.source !== source || pending.window.days !== 14 ||
      pending.window.start !== null || pending.window.end !== null || pending.generatedAt !== null ||
      pending.rulesHash !== null || classes.some((name) => pending.counts[name] !== null)) {
    throw new Error('Not an unmeasured placeholder');
  }
}

function timestamp(value) {
  return utc(value) && Number.isFinite(Date.parse(value));
}

export function createBaseline(counts, end, { now = Date.now, rulesFile = rulesPath } = {}) {
  validateCounts(counts);
  const generatedAt = new Date(now()).toISOString();
  if (!timestamp(end) || Date.parse(end) > Date.parse(generatedAt) ||
      Date.parse(generatedAt) - Date.parse(end) > maxEndAge) throw new Error('Invalid, future, or stale window end');
  const baseline = {
    source,
    window: { start: new Date(Date.parse(end) - duration).toISOString(), end: new Date(end).toISOString(), days: 14 },
    counts: Object.fromEntries(classes.map((name) => [name, counts[name]])),
    rulesHash: rulesHash(rulesFile),
    generatedAt,
  };
  validateBaseline(baseline, { now, rulesFile });
  return baseline;
}

export function validateBaseline(baseline, { now = Date.now, rulesFile = rulesPath } = {}) {
  exactKeys(baseline, ['source', 'window', 'counts', 'rulesHash', 'generatedAt'], 'baseline');
  if (baseline.source !== source) throw new Error('Invalid baseline source');
  exactKeys(baseline.window, ['start', 'end', 'days'], 'window');
  const { start, end, days } = baseline.window;
  if (days !== 14 || !timestamp(start) || !timestamp(end) || Date.parse(end) - Date.parse(start) !== duration) {
    throw new Error('Window must span exactly 14 days');
  }
  if (!timestamp(baseline.generatedAt) || Date.parse(baseline.generatedAt) < Date.parse(end) ||
      Date.parse(baseline.generatedAt) - Date.parse(end) > maxEndAge ||
      !Number.isFinite(now()) || Date.parse(baseline.generatedAt) > now()) {
    throw new Error('Invalid generation date');
  }
  validateCounts(baseline.counts);
  if (baseline.rulesHash !== rulesHash(rulesFile)) throw new Error('Rules hash mismatch');
  return true;
}

export function main(args, { now = Date.now, rulesFile = rulesPath, input = () => fs.readFileSync(0, 'utf8') } = {}) {
  const { values } = parseArgs(args, { check: 'value', write: 'value', end: 'value', 'replace-unknown': 'flag', help: 'flag' }, [0, 0]);
  if (values.root !== undefined) throw new Error('Unknown option');
  if (values.help && !values.check && !values.write && !values.end && !values['replace-unknown']) return { help: usage };
  if (values.check && !values.write && !values.end && !values.help && !values['replace-unknown']) {
    const baseline = JSON.parse(fs.readFileSync(path.resolve(values.check), 'utf8'));
    if (baseline?.status === 'unknown') {
      validatePlaceholder(baseline);
      return { unknown: true };
    }
    validateBaseline(baseline, { now, rulesFile });
    return { valid: true };
  }
  if (values.write && values.end && !values.check && !values.help) {
    const counts = JSON.parse(input());
    const baseline = createBaseline(counts, values.end, { now, rulesFile });
    const file = path.resolve(values.write);
    if (values['replace-unknown']) {
      const pending = JSON.parse(fs.readFileSync(file, 'utf8'));
      validatePlaceholder(pending);
    }
    fs.writeFileSync(file, `${JSON.stringify(baseline, null, 2)}\n`, { flag: values['replace-unknown'] ? 'w' : 'wx' });
    return { written: true };
  }
  throw new Error('Specify --check or --write with --end');
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    const result = main(process.argv.slice(2));
    if (result.unknown) {
      process.stderr.write('baseline: unknown placeholder, not a measurement\n');
      process.exitCode = 3;
    } else {
      process.stdout.write(result.help ? `${result.help}\n` : `${JSON.stringify(result)}\n`);
    }
  } catch (error) {
    // Input may contain message text. Never echo it, even in validation errors.
    process.stderr.write(error instanceof NoMeasurementError
      ? 'baseline: all counts are zero: not a measurement\n'
      : 'baseline: invalid input, evidence, rules, or file operation\n');
    process.exitCode = 2;
  }
}
