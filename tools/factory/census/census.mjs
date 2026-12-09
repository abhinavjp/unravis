import fs from 'node:fs';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { nonempty, requireValid, utc } from '../lib/cli-util.mjs';

export function censusPath(localAppData = process.env.LOCALAPPDATA) {
  requireValid(nonempty(localAppData), 'LOCALAPPDATA is required');
  return path.join(localAppData, 'Unravis', 'factory', 'thread-census.json');
}

function validateThreads(threads) {
  requireValid(Array.isArray(threads), 'Thread list must be an array');
  for (const thread of threads) {
    requireValid(thread && typeof thread === 'object' && !Array.isArray(thread)
      && nonempty(thread.title) && nonempty(thread.state) && utc(thread.lastActivity),
    'Each thread must have a title, state and UTC lastActivity');
  }
}

export function writeCensus(threads, { file = censusPath(), now = new Date() } = {}) {
  validateThreads(threads);
  const census = { at: now.toISOString(), emptyListMeaning: 'The list call returned nothing', threads: threads.map(({ title, state, lastActivity }) => ({ title, state, lastActivity })) };
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temporary = path.join(path.dirname(file), `.${path.basename(file)}.${randomUUID()}.tmp`);
  try {
    fs.writeFileSync(temporary, `${JSON.stringify(census, null, 2)}\n`, { flag: 'wx' });
    fs.renameSync(temporary, file);
  } finally {
    fs.rmSync(temporary, { force: true });
  }
  return census;
}

export function readCensus({ file = censusPath(), now = new Date() } = {}) {
  let census;
  try {
    census = JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch (error) {
    if (error.code === 'ENOENT') return { status: 'unknown', at: null, ageMs: null, threads: [], threadCount: null };
    throw error;
  }
  validateThreads(census.threads);
  const threadCount = census.threads.length;
  if (!utc(census.at)) return { ...census, status: 'unknown', reason: 'invalid timestamp', ageMs: null, threadCount };
  const ageMs = now.valueOf() - Date.parse(census.at);
  if (ageMs < -5 * 60 * 1000) return { ...census, status: 'unknown', reason: 'timestamp in the future', ageMs: null, threadCount };
  return { ...census, status: 'seen', ageMs: Math.max(0, ageMs), threadCount };
}

function main(args) {
  if (args[0] === '--root') {
    requireValid(nonempty(args[1]) && !args[1].startsWith('--'), 'Missing value for --root');
    args = args.slice(2);
  } else if (args[0]?.startsWith('--root=')) {
    requireValid(nonempty(args[0].slice(7)), 'Missing value for --root');
    args = args.slice(1);
  }
  requireValid(args.length === 0 || (args.length === 2 && args[0] === '--from' && nonempty(args[1])), 'Usage: census [--from <file|stdin|->]');
  const source = args[1];
  const input = fs.readFileSync(source === undefined || source === 'stdin' || source === '-' ? 0 : source, 'utf8');
  writeCensus(JSON.parse(input));
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main(process.argv.slice(2));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 2;
  }
}
