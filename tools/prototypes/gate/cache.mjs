// Prototype-side cache. The prototype is a fixed file, so its crawl and every prototype screenshot and snapshot only change when
// the prototype bytes or the code that produces them change. Entries are content-addressed under one key directory and written
// as temp file then rename, so two runs can share a cache without either seeing a half-written file.
import { randomBytes } from 'node:crypto';
import { mkdir, readFile, rename, rm, stat, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { digest, root, sha256 } from './runtime.mjs';

// Bump when the entry layout below changes, so old entries are simply never found.
const format = 1;
// Prototype side only. gates/<slug>/built-fixtures.mjs configures the built app, so it is deliberately not here.
const gateFiles = ['gate/enumerate.mjs', 'gate/driver.mjs', 'gate/capture.mjs', 'gate/diff.mjs', 'gate/runtime.mjs'];
const here = new URL('../', import.meta.url);

async function fileOrNull(file) {
  try { return await readFile(file); } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
}

// A gate handed in as an object (tests) has no index.mjs to read, so its hook source stands in for the file.
const hooksSource = (gate) => JSON.stringify(gate?.hooks ?? null, (_, value) => typeof value === 'function' ? String(value) : value);

export async function protoCodeHash(slug, gate, base = here) {
  const parts = [];
  for (const file of [...gateFiles, 'gates/' + slug + '/index.mjs']) {
    const bytes = await fileOrNull(new URL(file, base));
    parts.push(file + ':' + (bytes ? sha256(bytes) : file.endsWith('index.mjs') ? 'supplied:' + sha256(hooksSource(gate)) : 'missing'));
  }
  return sha256(parts.join('\n'));
}

export const fixturesHash = (fixtures) => digest(fixtures);
export const cacheKey = ({ protoBytes, codeHash, fixtures }) => digest([format, sha256(protoBytes), codeHash, fixturesHash(fixtures)]);
export const stateCacheKey = (state, { theme, viewport }) => digest([state.id, { ...state.fixture, theme }, state.path, theme, viewport]);
export const defaultCacheDir = (slug) => path.join(root, '.fidelity-cache', slug);

async function writeAtomic(file, data) {
  const temporary = file + '.' + process.pid + '.' + randomBytes(6).toString('hex') + '.tmp';
  await writeFile(temporary, data);
  for (let attempt = 0; ; attempt++) {
    try { await rename(temporary, file); return; } catch (error) {
      // Windows refuses to replace a file that another writer is replacing at the same moment (EPERM). Entries are content-addressed, so the file
      // that is already there holds the same data: keep it. If it is not there yet, try again a few times.
      if (!['EPERM', 'EBUSY', 'EACCES'].includes(error.code)) { await rm(temporary, { force: true }); throw error; }
      if (await stat(file).then(() => true, () => false)) { await rm(temporary, { force: true }); return; }
      if (attempt >= 5) { await rm(temporary, { force: true }); throw error; }
      await new Promise((resolve) => setTimeout(resolve, 20 * (attempt + 1)));
    }
  }
}

const plain = (value) => JSON.parse(JSON.stringify(value));

// The cache is plain data: { dir } survives a trip to a worker thread, so every method takes it.
export function openCache(base, key) {
  return { dir: path.join(base, key) };
}

export async function loadEnumeration({ dir }) {
  try {
    const entry = JSON.parse(await readFile(path.join(dir, 'enumeration.json'), 'utf8'));
    if (entry.key !== path.basename(dir) || !Array.isArray(entry.states) || !entry.coverage) return null;
    return { states: entry.states, coverage: entry.coverage };
  } catch (error) {
    if (error.code === 'ENOENT' || error instanceof SyntaxError) return null;
    throw error;
  }
}

export async function saveEnumeration({ dir }, states, coverage) {
  await mkdir(dir, { recursive: true });
  await writeAtomic(path.join(dir, 'enumeration.json'), JSON.stringify({ key: path.basename(dir), states, coverage }));
}

export async function loadProto({ dir }, state, dimensions) {
  const name = stateCacheKey(state, dimensions);
  try {
    const entry = JSON.parse(await readFile(path.join(dir, 'states', name + '.json'), 'utf8'));
    const image = await readFile(path.join(dir, 'states', name + '.png'));
    // The json is written last, so it is the commit point; the hash proves the png belongs to it.
    if (entry.name !== name || entry.imageSha256 !== sha256(image)) return null;
    return { result: entry.result, snapshot: entry.snapshot, image, diagnostics: null };
  } catch (error) {
    if (error.code === 'ENOENT' || error instanceof SyntaxError) return null;
    throw error;
  }
}

// Returns the value as a later hit will read it, so a miss and a hit feed identical data to the diff.
export async function saveProto({ dir }, state, dimensions, { result, snapshot, image }) {
  const name = stateCacheKey(state, dimensions);
  const saved = plain({ result, snapshot });
  await mkdir(path.join(dir, 'states'), { recursive: true });
  await writeAtomic(path.join(dir, 'states', name + '.png'), image);
  await writeAtomic(path.join(dir, 'states', name + '.json'),
    JSON.stringify({ name, imageSha256: sha256(image), result: saved.result, snapshot: saved.snapshot }));
  return { ...saved, image, diagnostics: null };
}
