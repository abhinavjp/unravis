import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { FactoryError, findRoot, parseArgs, requireValid } from './lib/cli-util.mjs';

const defaultDir = 'docs/factory/profiles';
const sections = ['Documented', 'Verified here', 'Unknown', 'Effort guidance', 'Sources'];
const headerKeys = ['kind', 'id', 'verified-on', 'max-age-days', 'version-cmd', 'version', 'refresh-on'];
const dayMs = 86_400_000;
const warnBytes = 4096;
const maxBytes = 6144;

function dateValue(value, label) {
  const date = new Date(`${value}T00:00:00Z`);
  requireValid(/^\d{4}-\d{2}-\d{2}$/u.test(value) && Number.isFinite(date.valueOf())
    && date.toISOString().slice(0, 10) === value, `Invalid ${label}: ${value}`);
  return date.valueOf();
}

function parseProfile(text, id) {
  const lines = text.split(/\r?\n/u);
  const titleIndex = lines.findIndex((line) => line.trim());
  requireValid(/^# \S/u.test(lines[titleIndex] ?? ''), 'Missing profile title');
  const body = lines.slice(titleIndex + 1);
  const headerIndex = body.findIndex((line) => line.trim());
  const header = /^<!-- profile:\s*(.*?)\s*-->$/u.exec(body[headerIndex]?.trim() ?? '');
  requireValid(header, 'Missing profile header after title');

  const fields = new Map();
  for (const pair of header[1].split(';')) {
    const equals = pair.indexOf('=');
    requireValid(equals > 0, `Invalid header pair: ${pair.trim()}`);
    const key = pair.slice(0, equals).trim();
    const value = pair.slice(equals + 1).trim();
    requireValid(headerKeys.includes(key), `Unknown header key: ${key}`);
    requireValid(!fields.has(key), `Duplicate header key: ${key}`);
    requireValid(value, `Empty header value: ${key}`);
    fields.set(key, value);
  }
  for (const key of ['kind', 'id', 'verified-on']) {
    requireValid(fields.has(key), `Missing header key: ${key}`);
  }
  requireValid(['harness', 'model'].includes(fields.get('kind')), `Invalid kind: ${fields.get('kind')}`);
  requireValid(fields.get('id') === id, `Profile id ${fields.get('id')} does not match filename ${id}.md`);
  const verifiedOn = dateValue(fields.get('verified-on'), 'verified-on');
  const maxAge = fields.get('max-age-days') ?? '30';
  requireValid(/^\d+$/u.test(maxAge) && Number(maxAge) > 0, `Invalid max-age-days: ${maxAge}`);

  const bodyLines = new Set(body.slice(headerIndex + 1));
  for (const section of sections) {
    requireValid(bodyLines.has(`## ${section}`), `Missing section: ${section}`);
  }
  return { verifiedOn, maxAge: Number(maxAge), command: fields.get('version-cmd'), version: fields.get('version') };
}

function checkVersion(command, version, cwd) {
  if (!/^[\w .\-/\\:]+$/u.test(command)) return { state: 'unknown', reason: 'version-cmd has unsafe characters' };
  const [program, ...args] = command.split(/ +/u);
  let result;
  try {
    // On Windows most CLIs are .cmd shims, which cannot be spawned without a shell. The command was checked above.
    result = spawnSync(program, args, { windowsHide: true, cwd, encoding: 'utf8', shell: process.platform === 'win32', timeout: 10_000 });
  } catch (error) {
    result = { error };
  }
  if (result.error || result.status !== 0) {
    const problem = result.error?.code ?? result.signal ?? `exit ${result.status}`;
    return { state: 'unknown', reason: `version command failed: ${problem}` };
  }
  const actual = (result.stdout || result.stderr).split(/\r?\n/u, 1)[0].trim();
  if (actual !== version) return { state: 'stale', reason: `version changed: ${version} -> ${actual}` };
}

function checkProfile(root, file, today, versions) {
  const id = path.basename(file, '.md');
  let bytes;
  let profile;
  let age;
  try {
    bytes = fs.readFileSync(file);
    profile = parseProfile(bytes.toString('utf8'), id);
    age = (today - profile.verifiedOn) / dayMs;
    requireValid(age >= 0, 'verified-on is in the future');
  } catch (error) {
    return { id, state: 'invalid', reason: error.message };
  }

  if (bytes.length > maxBytes) {
    return { id, state: 'too-big', reason: `${bytes.length} bytes exceeds ${maxBytes}` };
  }
  if (versions && profile.command && profile.version) {
    const result = checkVersion(profile.command, profile.version, root);
    if (result) return { id, ...result };
  }
  if (age > profile.maxAge) {
    return { id, state: 'stale', reason: `verified ${age} days ago (max ${profile.maxAge})` };
  }
  if (bytes.length > warnBytes) {
    return { id, state: 'oversize', reason: `${bytes.length} bytes exceeds ${warnBytes}` };
  }
  return { id, state: 'fresh', reason: `verified ${age} days ago (max ${profile.maxAge})` };
}

export function checkProfiles(root, { dir = defaultDir, today = new Date().toISOString().slice(0, 10), versions = false } = {}) {
  const date = dateValue(today, '--today');
  const directory = path.resolve(root, dir);
  const relative = path.relative(root, directory);
  requireValid(!path.isAbsolute(dir) && !path.isAbsolute(relative) && relative !== '..'
    && !relative.startsWith(`..${path.sep}`), '--dir must be relative to the root');
  let entries;
  try {
    entries = fs.readdirSync(directory, { withFileTypes: true });
  } catch (error) {
    if (error.code === 'ENOENT') return [];
    throw error;
  }
  return entries.filter((entry) => entry.isFile() && entry.name.endsWith('.md') && entry.name !== 'README.md')
    .map((entry) => entry.name).sort()
    .map((name) => checkProfile(root, path.join(directory, name), date, versions));
}

export function profileExitCode(results) {
  if (!results.length || results.some(({ state }) => state === 'invalid')) return 2;
  if (results.some(({ state }) => ['stale', 'unknown', 'too-big'].includes(state))) return 1;
  return 0;
}

function main(args) {
  const { values } = parseArgs(args, { dir: 'value', today: 'value', versions: 'flag', json: 'flag' }, [0]);
  const results = checkProfiles(findRoot(values.root), values);
  if (values.json) console.log(JSON.stringify(results, null, 2));
  else if (!results.length) console.error(`No profile files found in ${values.dir ?? defaultDir}`);
  else for (const { id, state, reason } of results) console.log(`${id} ${state} | ${reason}`);
  return profileExitCode(results);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    process.exitCode = main(process.argv.slice(2));
  } catch (error) {
    console.error(error.message);
    process.exitCode = error instanceof FactoryError ? error.code : 2;
  }
}
