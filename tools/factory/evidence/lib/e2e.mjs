// Reads Playwright JSON reporter files (one per shard) into flat test records.
import { readdirSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { InputError, byText, firstLines, readJson } from './util.mjs';
import { locate, place } from './shots.mjs';

const STATUS = { expected: 'passed', unexpected: 'failed', flaky: 'flaky', skipped: 'skipped' };
const FILE_SUITE = /\.(spec|test)\.[cm]?[jt]sx?$/;

function walkDir(dir, found) {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) walkDir(p, found);
    else if (/^results.*\.json$/.test(e.name)) found.push(p);
  }
}

/** Files and directories (searched recursively for results*.json) to a sorted, unique list of files. */
export function findResultFiles(inputs) {
  const found = [];
  for (const input of inputs) {
    let st;
    try { st = statSync(input); } catch { throw new InputError(`${input}: not found`); }
    if (!st.isDirectory()) { found.push(input); continue; }
    const before = found.length;
    walkDir(input, found);
    if (found.length === before) throw new InputError(`${input}: no results*.json files found`);
  }
  return [...new Set(found.map((f) => resolve(f)))].sort();
}

function attachments(results, ctx, file) {
  const seen = new Map();
  for (const r of results) {
    for (const a of r.attachments ?? []) {
      if (!a.path || seen.has(a.path)) continue;
      const abs = locate(a.path, [ctx.e2eRoot, dirname(file)]);
      const rec = { name: a.name ?? '', contentType: a.contentType ?? '', path: a.path, state: 'missing', href: null };
      if (abs) Object.assign(rec, place(abs, { outDir: ctx.outDir, copy: ctx.copy, folder: 'e2e' }));
      seen.set(a.path, rec);
    }
  }
  return [...seen.values()].sort(byText('path'));
}

function firstError(results) {
  const failing = [...results].reverse().find((r) => (r.errors ?? []).length);
  const msg = failing?.errors[0]?.message ?? failing?.errors[0]?.value;
  return msg ? firstLines(msg, 20) : null;
}

function toRecord(spec, test, trail, shard, ctx, file) {
  const results = test.results ?? [];
  return {
    file: spec.file ?? '',
    line: spec.line ?? null,
    title: [...trail, spec.title].join(' > '),
    project: test.projectName ?? null,
    status: STATUS[test.status] ?? 'unknown',
    retries: results.reduce((m, r) => Math.max(m, r.retry ?? 0), 0),
    durationMs: results.reduce((s, r) => s + (r.duration ?? 0), 0),
    shard,
    error: firstError(results),
    attachments: attachments(results, ctx, file)
  };
}

function walk(suite, trail, shard, ctx, file, out) {
  const own = suite.title && suite.title !== suite.file && !(trail.length === 0 && FILE_SUITE.test(suite.title));
  const here = own ? [...trail, suite.title] : trail;
  for (const spec of suite.specs ?? []) {
    spec.file ??= suite.file;
    for (const test of spec.tests ?? []) out.push(toRecord(spec, test, here, shard, ctx, file));
  }
  for (const child of suite.suites ?? []) walk(child, here, shard, ctx, file, out);
}

/** ctx: { e2eRoot, outDir, copy }. Returns { tests, shards, runErrors }. */
export function loadE2e(files, ctx) {
  const tests = [], shards = [];
  let runErrors = 0;
  files.forEach((file, shard) => {
    const json = readJson(file);
    if (!json || !Array.isArray(json.suites)) throw new InputError(`${file}: not a Playwright JSON report (no "suites" array)`);
    for (const suite of json.suites) walk(suite, [], shard, ctx, file, tests);
    runErrors += (json.errors ?? []).length;
    shards.push({ shard, file, durationMs: json.stats?.duration ?? null });
  });
  tests.sort(byText('file', 'line', 'title', 'shard'));
  return { tests, shards, runErrors };
}
