import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { parseArgs, utc } from '../lib/cli-util.mjs';

// Feedback is also a Tell-the-factory chip in SPEC section 4.
export const reasons = Object.freeze(['decision', 'approval', 'live check', 'direction', 'feedback', 'nudge', 'routine approval']);
const allowed = new Set(reasons);
const maxBytes = 64 * 1024 * 1024;
const maxLineBytes = 4096;
const usage = `Usage: factory touch <reason> | --reason <reason> [--actor human|automation] | --summary
Reasons: ${reasons.join(', ')}
Automation-run touches must pass --actor automation. The default actor is human.`;

export function touchPath(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory', 'touches.jsonl');
}

export function recordTouch(reason, { env = process.env, now = Date.now, actor = 'human' } = {}) {
  if (!allowed.has(reason)) throw new Error('Unknown touch reason');
  if (!['human', 'automation'].includes(actor)) throw new Error('Unknown touch actor');
  const entry = { at: new Date(now()).toISOString(), reason, actor };
  if (!utc(entry.at)) throw new Error('Invalid touch timestamp');
  const file = touchPath(env);
  fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
  const fd = fs.openSync(file, 'a+', 0o600);
  try {
    const size = fs.fstatSync(fd).size;
    const last = Buffer.alloc(1);
    const prefix = size && fs.readSync(fd, last, 0, 1, size - 1) && last[0] !== 10 ? '\n' : '';
    fs.writeSync(fd, `${prefix}${JSON.stringify(entry)}\n`);
  } finally {
    fs.closeSync(fd);
  }
  return entry;
}

// ISO weeks use Monday and the year containing the week's Thursday, in UTC.
function week(at) {
  const date = new Date(at);
  date.setUTCHours(0, 0, 0, 0);
  date.setUTCDate(date.getUTCDate() + 4 - (date.getUTCDay() || 7));
  const year = date.getUTCFullYear();
  const first = new Date(date);
  first.setUTCFullYear(year, 0, 1);
  const number = Math.ceil(((date - first) / 86400000 + 1) / 7);
  return `${year}-W${String(number).padStart(2, '0')}`;
}

const emptyCounts = () => Object.fromEntries(reasons.map((reason) => [reason, 0]));

// Read a fixed snapshot in bounded chunks; never load the growing log in full.
// Invalid lines are reported while valid entries remain usable.
export function readTouches({ env = process.env, now = Date.now, limit = maxBytes } = {}) {
  const observedAt = new Date(now()).toISOString();
  const unknown = (reason) => ({ unknown: true, reason, since: observedAt, sampleSize: null, perReason: null, perWeek: null });
  let fd;
  try {
    if (!Number.isSafeInteger(limit) || limit < 0 || limit > maxBytes) throw new Error('invalid limit');
    fd = fs.openSync(touchPath(env), 'r');
    const stat = fs.fstatSync(fd);
    if (!stat.isFile()) return unknown('not a regular file');
    if (stat.size > limit) return unknown('log exceeds read limit');
    if (stat.size === 0) return unknown('empty log');
    const perReason = emptyCounts(), perWeek = {};
    let sampleSize = 0, valid = 0, position = 0, pending = Buffer.alloc(0), oversized = false, line = 1;
    const invalidLines = { count: 0, lines: [] };
    const invalid = () => {
      invalidLines.count++;
      if (invalidLines.lines.length < 10) invalidLines.lines.push(line);
    };
    const buffer = Buffer.alloc(16 * 1024);
    while (position < stat.size) {
      const size = fs.readSync(fd, buffer, 0, Math.min(buffer.length, stat.size - position), position);
      if (!size) throw new Error('log truncated during read');
      position += size;
      let data = Buffer.concat([pending, buffer.subarray(0, size)]);
      let end;
      while ((end = data.indexOf(10)) !== -1) {
        let entry;
        try {
          if (!oversized && end <= maxLineBytes) {
            entry = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(data.subarray(0, end)));
          }
        } catch { /* Count malformed lines below. */ }
        if (!entry || typeof entry !== 'object' || Array.isArray(entry) ||
            !Object.keys(entry).every((key) => ['at', 'reason', 'actor'].includes(key)) ||
            !utc(entry.at) || !allowed.has(entry.reason) ||
            (entry.actor !== undefined && !['human', 'automation'].includes(entry.actor))) invalid();
        else {
          valid++;
          if (entry.actor !== 'automation') {
            const key = week(entry.at);
            perWeek[key] ??= { sampleSize: 0, perReason: emptyCounts() };
            perReason[entry.reason]++;
            perWeek[key].perReason[entry.reason]++;
            perWeek[key].sampleSize++;
            sampleSize++;
          }
        }
        line++;
        oversized = false;
        data = data.subarray(end + 1);
      }
      if (data.length > maxLineBytes) oversized = true;
      pending = oversized ? Buffer.alloc(0) : Buffer.from(data);
    }
    if (pending.length || oversized) invalid();
    if (!valid) return { ...unknown('invalid log entry'), invalidLines };
    return { unknown: false, source: 'touches.jsonl', observedAt, sampleSize, perReason, perWeek, invalidLines };
  } catch (error) {
    const expected = ['invalid limit', 'log truncated during read', 'invalid log line', 'invalid log entry', 'incomplete log line'];
    return unknown(error.code === 'ENOENT' ? 'missing log' : expected.includes(error.message) ? error.message : 'unreadable log');
  } finally {
    if (fd !== undefined) fs.closeSync(fd);
  }
}

export function main(args, options = {}) {
  const { positionals, values } = parseArgs(args, { reason: 'value', actor: 'value', summary: 'flag', help: 'flag' }, [0, 1]);
  if (values.help) return { help: usage };
  if (values.summary) {
    if (positionals.length || values.reason !== undefined || values.actor !== undefined) throw new Error('Summary cannot record a touch');
    return readTouches(options);
  }
  if (positionals.length && values.reason !== undefined) throw new Error('Specify one reason');
  return recordTouch(values.reason ?? positionals[0], { ...options, ...(values.actor !== undefined ? { actor: values.actor } : {}) });
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    const result = main(process.argv.slice(2));
    process.stdout.write(result.help ? `${result.help}\n` : `${JSON.stringify(result)}\n`);
  } catch (error) {
    process.stderr.write(`touch: ${error.message}\n`);
    process.exitCode = 2;
  }
}
