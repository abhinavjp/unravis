#!/usr/bin/env node
// Run with Node 22: node tools/prototypes/fidelity-gate.mjs --gate <slug> --built <url> --out <dir>
// Diagnostic filters (--fixture who=pc,data=real, --only <id part>, --viewports, --themes) cannot produce a ready verdict.
import { mkdir, readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
import path from 'node:path';
import { captureState, pairHeaders } from './gate/capture.mjs';
import { enumerate } from './gate/enumerate.mjs';
import { printSummary, writeReports } from './gate/report.mjs';
import { chromium, digest, forEachConcurrent, imageDependencies, readJson, root, sha256, themes, viewports, writeJson } from './gate/runtime.mjs';
import { loadVerdicts, mergeVerdicts, readiness, verifyImages } from './gate/verdicts.mjs';

export function options(args) {
  const opt = { widths: Object.keys(viewports).reverse(), themes, fixtures: [] };
  const values = { '--gate': 'gate', '--out': 'out', '--built': 'built', '--built-exe': 'exe', '--only': 'only',
    '--viewports': 'widths', '--themes': 'themes', '--fixture': 'fixtures' };
  const flags = { '--enumerate-only': 'enumerate', '--check-verdicts': 'check' };
  const seen = new Set();
  for (let index = 0; index < args.length; index++) {
    const key = args[index];
    if (!Object.hasOwn(values, key) && !Object.hasOwn(flags, key)) throw new Error('Unknown option ' + key);
    if (seen.has(key) && key !== '--fixture') throw new Error('Repeated option ' + key);
    seen.add(key);
    if (Object.hasOwn(flags, key)) { opt[flags[key]] = true; continue; }
    const value = args[++index];
    if (!value || value.startsWith('--')) throw new Error('Missing value for ' + key);
    if (key === '--fixture') {
      const terms = value.split(',').map((term) => /^([a-zA-Z]\w*)=([^=]+)$/.exec(term));
      if (terms.some((term) => !term)) throw new Error('--fixture needs comma-separated key=value terms');
      const filter = Object.fromEntries(terms.map(([, name, choice]) => [name, choice]));
      if (terms.length !== Object.keys(filter).length) throw new Error('Duplicate term in --fixture');
      opt.fixtures.push(filter);
    } else {
      opt[values[key]] = ['--viewports', '--themes'].includes(key) ? value.split(',') : value;
    }
  }
  if (!opt.gate || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(opt.gate) || !opt.out) throw new Error('A registered --gate and --out are required');
  if ([opt.built, opt.exe, opt.enumerate, opt.check].filter(Boolean).length !== 1) {
    throw new Error('Choose one of --built, --built-exe, --enumerate-only or --check-verdicts');
  }
  if (opt.built && !['http:', 'https:', 'file:'].includes(new URL(opt.built).protocol)) throw new Error('Unsupported built URL scheme');
  if (!opt.widths.every((width) => Object.hasOwn(viewports, width)) || new Set(opt.widths).size !== opt.widths.length) {
    throw new Error('--viewports must list unique supported widths (1440,390)');
  }
  if (!opt.themes.every((theme) => themes.includes(theme)) || new Set(opt.themes).size !== opt.themes.length) {
    throw new Error('--themes must list unique supported themes (dark,light)');
  }
  if (opt.check && ['--fixture', '--viewports', '--themes', '--only'].some((key) => seen.has(key))) {
    throw new Error('--check-verdicts always checks the entire report');
  }
  return opt;
}

export async function run(opt, suppliedGate) {
  const moduleUrl = suppliedGate ? undefined : new URL('./gates/' + opt.gate + '/index.mjs', import.meta.url).href;
  const gate = suppliedGate ?? await import(moduleUrl);
  if (gate.slug !== opt.gate || !gate.protoPath || typeof gate.fixtures !== 'function' || !gate.hooks?.containers?.proto?.length ||
      !gate.hooks.containers.built?.length) throw new Error('Invalid gate module ' + opt.gate);
  const directory = path.resolve(opt.out);
  const reportFile = path.join(directory, 'report.json');
  const verdictFile = path.join(directory, 'verdicts.json');
  const protoSha256 = sha256(await readFile(path.resolve(root, gate.protoPath)));
  if (opt.check) {
    const report = await readJson(reportFile).catch((error) => {
      if (error.code === 'ENOENT') return null;
      throw error;
    });
    if (!report) { console.log('Not ready: report.json is missing'); return 1; }
    const verdicts = await loadVerdicts(verdictFile);
    const issues = readiness(report, verdicts, gate);
    if (report.protoSha256 !== protoSha256) issues.push('Prototype changed since the comparison');
    if (!issues.length) {
      const invalid = await verifyImages(report, directory);
      if (invalid) issues.push(invalid + ' screenshots missing or changed');
    }
    await writeReports(directory, report, verdicts);
    printSummary(report, directory, issues);
    return issues.length ? 1 : 0;
  }

  const all = await gate.fixtures();
  if (!all.length || all.some(({ theme }) => !themes.includes(theme)) || new Set(all.map(JSON.stringify)).size !== all.length) {
    throw new Error('Gate fixtures must be unique and specify a supported theme');
  }
  const matches = (fixture, filter) => Object.entries(filter).every(([key, choice]) => fixture[key] === choice);
  for (const filter of opt.fixtures) {
    if (!all.some((fixture) => matches(fixture, filter))) throw new Error('No fixture matches ' + JSON.stringify(filter));
  }
  const fixtures = all.filter((fixture) => opt.themes.includes(fixture.theme) &&
    (!opt.fixtures.length || opt.fixtures.some((filter) => matches(fixture, filter))));
  if (!fixtures.length) throw new Error('No fixtures match these filters');
  const narrowed = !!opt.only || fixtures.length !== all.length || opt.widths.length !== Object.keys(viewports).length;
  await mkdir(directory, { recursive: true });
  const report = {
    gate: gate.slug, mode: opt.enumerate ? 'enumerate' : 'compare', protoSha256, generatedAt: new Date().toISOString(),
    incomplete: true, expectedCaptures: 0, states: [], uncoveredControls: [], capsHit: [],
    summary: { states: 0, pass: 0, fail: 0, missing: 0, unreproducible: 0, notExercised: [] }
  };
  await writeJson(reportFile, report);
  const browser = await chromium();
  let demo;
  try {
    const result = await enumerate(browser, gate, fixtures, opt.widths, {
      moduleUrl,
      log: (row) => console.log('Fixture ' + JSON.stringify(row))
    });
    const { states, ...coverage } = result;
    Object.assign(report, { uncoveredControls: coverage.uncoveredControls, capsHit: coverage.capsHit,
      fixtureCounts: coverage.fixtureCounts, incomplete: opt.enumerate || narrowed });
    report.summary.notExercised = coverage.notExercised;
    await Promise.all([
      writeJson(path.join(directory, 'enumerated.json'), states),
      writeJson(path.join(directory, 'enumeration-coverage.json'), coverage)
    ]);
    const screens = new Map();
    for (const state of states) {
      const id = state.signature.screenId;
      if (!screens.has(id)) screens.set(id, new Set());
      screens.get(id).add(state.signature.title);
    }
    console.log('Screens ' + JSON.stringify(Object.fromEntries([...screens].map(([id, titles]) => [id, [...titles]]))));
    if (opt.enumerate) {
      report.summary.states = states.length;
      const verdicts = await loadVerdicts(verdictFile);
      await writeReports(directory, report, verdicts);
      printSummary(report, directory, ['Prototype enumeration only', ...(report.capsHit.length ? ['Enumeration caps hit'] : [])]);
      return 1;
    }

    let builtUrl = opt.built;
    if (opt.exe) {
      const { startDemo } = await import(new URL('../e2e/support/launcher.ts', import.meta.url));
      const previous = process.env.UNRAVIS_EXE;
      process.env.UNRAVIS_EXE = path.resolve(opt.exe);
      try { demo = await startDemo(); } finally {
        if (previous === undefined) delete process.env.UNRAVIS_EXE;
        else process.env.UNRAVIS_EXE = previous;
      }
      builtUrl = demo.base + '/#t=' + encodeURIComponent(demo.token);
    }
    const images = await imageDependencies();
    await mkdir(path.join(directory, 'shots'), { recursive: true });
    const headers = await pairHeaders(browser, images.PNG, opt.widths);
    const byPath = new Map(states.map((state) => [state.id, state]));
    const fixtureKey = (fixture) => JSON.stringify(Object.entries(fixture).filter(([key]) => key !== 'theme').sort());
    const themeGroups = Map.groupBy(fixtures, fixtureKey);
    // A path exposed by only one theme still has to replay in the other.
    for (const state of states) {
      for (const fixture of themeGroups.get(fixtureKey(state.fixture))) {
        const id = digest({ fixture, path: state.path }).slice(0, 24);
        if (!byPath.has(id)) byPath.set(id, { ...state, id, fixture });
      }
    }
    const list = [...byPath.values()].filter((state) => !opt.only || state.id.includes(opt.only));
    const captures = list.flatMap((state) => opt.widths.map((width) => ({ state, width })));
    report.expectedCaptures = byPath.size * opt.widths.length;
    await forEachConcurrent(captures, 4, async ({ state, width }, index) => {
      report.states[index] = await captureState(browser, gate, state, width, directory, builtUrl, images, headers.get(width));
    });
    report.summary.states = report.states.length;
    for (const state of report.states) report.summary[state.status.toLowerCase()]++;
    const verdicts = mergeVerdicts(await loadVerdicts(verdictFile), report.states);
    await writeJson(verdictFile, verdicts);
    await writeReports(directory, report, verdicts);
    const issues = readiness(report, verdicts, gate);
    printSummary(report, directory, issues);
    return issues.length ? 1 : 0;
  } finally {
    await Promise.allSettled([browser.close(), demo?.stop()]);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    process.exitCode = await run(options(process.argv.slice(2)));
  } catch (error) {
    console.error('Fidelity tooling error: ' + (error.stack ?? error));
    process.exitCode = 2;
  }
}
