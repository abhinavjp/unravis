import { createHash } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { availableParallelism } from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const root = fileURLToPath(new URL('../../../', import.meta.url));
export const viewports = { 1440: { width: 1440, height: 900 }, 390: { width: 390, height: 844 } };
export const themes = ['dark', 'light'];
export const baseline = { theme: 'dark', viewport: '1440' };
// A recorded picture path must be a plain relative path under shots/ with forward slashes only: no '..', no backslash (Windows reads it as a
// separator), no drive letter, no absolute form. Everything else is treated as tampering and the state is recaptured.
export const safeShot = (shot) => typeof shot === 'string' && /^shots\/[^\\:\0]+$/.test(shot) && !shot.split('/').some((part) => part === '..' || part === '.' || part === '');

export const verdictKey = (state) => [state.id, state.theme, state.viewport].join('|');
// Capture is mostly browser time, so 60 percent of the cores keeps the machine responsive and is roughly twice the old third.
// GATE_WORKERS overrides it; a bad value stops the run instead of silently falling back.
export function workerCount(env = process.env, cores = availableParallelism()) {
  const set = env.GATE_WORKERS;
  if (set === undefined || set === '') return Math.max(1, Math.floor(cores * 0.6));
  const value = Number(set);
  if (!/^\d+$/.test(set) || value < 1 || value > 64) throw new Error('GATE_WORKERS must be an integer from 1 to 64, got ' + JSON.stringify(set));
  return value;
}
export const parallelism = workerCount();
// Playwright adds a context init script on every virtual clock advance.
// Bound how much clock history a fresh navigation has to execute.
export const prototypePageLimit = 40;
export const sha256 = (value) => createHash('sha256').update(value).digest('hex');
export const digest = (value) => sha256(JSON.stringify(value));
export const readJson = async (file) => JSON.parse(await readFile(file, 'utf8'));
export const writeJson = (file, data) => writeFile(file, JSON.stringify(data, null, 2) + '\n');
export const urlFor = (file) => pathToFileURL(path.resolve(root, file)).href;

// Match the old fidelity tool's resolution, including the tools/e2e junction.
const bases = ['prototypes', 'uiaudit', 'e2e', 'screens'].map((name) => path.join(root, 'tools', name));
bases.push(process.cwd());
if (process.env.PRECHECK_NODE_MODULES) {
  const dir = path.resolve(process.env.PRECHECK_NODE_MODULES);
  bases.push(path.basename(dir) === 'node_modules' ? path.dirname(dir) : dir);
}
const requires = bases.map((base) => createRequire(path.join(base, 'noop.js')));

async function dependency(names, accept) {
  for (const name of names.filter(Boolean)) {
    for (const require of requires) {
      let resolved;
      try { resolved = require.resolve(name); } catch (error) {
        if (error.code !== 'MODULE_NOT_FOUND') throw error;
        continue;
      }
      const value = accept(await import(pathToFileURL(resolved).href));
      if (value) return value;
    }
  }
  throw new Error('Missing dependency: ' + names.filter(Boolean).join(' / '));
}

export async function chromium() {
  const engine = await dependency(
    [process.env.PRECHECK_PLAYWRIGHT, 'playwright', 'playwright-core', '@playwright/test'],
    (module) => module.chromium ?? module.default?.chromium
  );
  return engine.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined });
}

export async function imageDependencies() {
  const missing = (error) => {
    if (error.message.startsWith('Missing dependency:')) return null;
    throw error;
  };
  const [pixelmatch, externalPng] = await Promise.all([
    dependency(['pixelmatch'], (module) => module.default).catch(missing),
    dependency(['pngjs'], (module) => module.PNG ?? module.default?.PNG).catch(missing)
  ]);
  if (pixelmatch && externalPng) return { PNG: externalPng, countPixels: (a, b, left, right) =>
    pixelmatch(left.data, right.data, null, left.width, left.height, { threshold: 0.1 }) };

  // A minimal Playwright junction may only have the bundled copies. Use
  // Playwright's own PNG comparator, which calls its bundled Pixelmatch.
  const entry = requires.map((require) => {
    try { return require.resolve('playwright-core/package.json'); } catch (error) {
      if (error.code !== 'MODULE_NOT_FOUND') throw error;
      return null;
    }
  }).find(Boolean);
  if (!entry) throw new Error('Missing pixelmatch / pngjs and the Playwright bundles');
  const require = createRequire(entry);
  const PNG = externalPng ?? require('./lib/utilsBundle.js').PNG;
  const compare = require('./lib/coreBundle.js').utils.getComparator('image/png');
  return { PNG, countPixels: (a, b, left, right) => {
    if (pixelmatch) return pixelmatch(left.data, right.data, null, left.width, left.height, { threshold: 0.1 });
    const difference = compare(a, b, { comparator: 'pixelmatch', threshold: 0.1 });
    if (!difference) return 0;
    const count = /^(\d+) pixels \(ratio /.exec(difference.errorMessage)?.[1];
    if (!count) throw new Error('Unexpected Playwright pixel comparison result: ' + difference.errorMessage);
    return Number(count);
  } };
}

export function contextOptions(viewport, theme) {
  return { viewport, colorScheme: theme, locale: 'en-GB', timezoneId: 'UTC', reducedMotion: 'reduce' };
}

export async function forEachConcurrent(items, limit, run) {
  let next = 0;
  let failure;
  const workers = items.slice(0, limit).map(async (_, lane) => {
    while (!failure && next < items.length) {
      const index = next++;
      try { await run(items[index], index, lane); } catch (error) { failure = error; }
    }
  });
  await Promise.all(workers);
  if (failure) throw failure;
}
