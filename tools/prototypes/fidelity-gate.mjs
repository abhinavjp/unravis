#!/usr/bin/env node
// Run with Node 22: node tools/prototypes/fidelity-gate.mjs --gate <slug> --built <url> --out <dir>
// Capture filters cannot produce a ready verdict. Every comparison includes dark at 1440 px.
// Review a contact sheet with --accept-sheet <screenId> --note <text> before --check-verdicts.
// Faster reruns: --cache <dir> reuses the prototype side; --baseline <runDir> [--changed-files <file>] reuses built states proven unchanged.
import { mkdir, readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
import path from 'node:path';
import { cacheKey, defaultCacheDir, loadEnumeration, openCache, protoCodeHash, saveEnumeration } from './gate/cache.mjs';
import { captureBatch } from './gate/capture.mjs';
import { openJournal } from './gate/journal.mjs';
import { checkEnvironment, demoStillAnswers } from './gate/health.mjs';
import { retryMissing } from './gate/retry.mjs';
import { crawlKey, enumerate } from './gate/enumerate.mjs';
import { summarizeDeviations } from './gate/deviations.mjs';
import { planCaptures } from './gate/coverage.mjs';
import { affectedScreens, carryVerdicts, changedSince, evaluateBaseline, evaluateCarryBaseline, captureCodeHash, gateCodeHash, gitState, reusedVerdicts, reusePlan, seedVerdicts, stateSeal, takeReused } from './gate/incremental.mjs';
import { printSummary, writeReports, writeSheets } from './gate/report.mjs';
import { baseline, chromium, forEachConcurrent, imageDependencies, parallelism, readJson, root, sha256, themes, verdictKey, viewports, writeJson } from './gate/runtime.mjs';
import { loadVerdicts, mergeVerdicts, readiness, sheetCandidates, verifyImages } from './gate/verdicts.mjs';

export function options(args) {
  const opt = { widths: Object.keys(viewports).reverse(), themes, fixtures: [] };
  const values = { '--gate': 'gate', '--out': 'out', '--built': 'built', '--built-exe': 'exe', '--only': 'only',
    '--viewports': 'widths', '--themes': 'themes', '--fixture': 'fixtures', '--accept-sheet': 'sheet', '--note': 'note',
    '--cache': 'cache', '--baseline': 'baseline', '--changed-files': 'changedFiles' };
  const flags = { '--enumerate-only': 'enumerate', '--check-verdicts': 'check', '--accept-deviations': 'deviations', '--accept-structural': 'structural' };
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
  if ([opt.built, opt.exe, opt.enumerate, opt.check, opt.sheet, opt.deviations, opt.structural].filter(Boolean).length !== 1) {
    throw new Error('Choose one of --built, --built-exe, --enumerate-only, --check-verdicts, --accept-sheet, --accept-deviations or --accept-structural');
  }
  if (opt.deviations || opt.structural ? !opt.note?.trim() : opt.sheet ? !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(opt.sheet) || !opt.note?.trim() : opt.note !== undefined) {
    throw new Error('--accept-sheet requires a screen id and a nonempty --note; --accept-deviations and --accept-structural require a nonempty --note');
  }
  if (opt.built && !['http:', 'https:', 'file:'].includes(new URL(opt.built).protocol)) throw new Error('Unsupported built URL scheme');
  if (!opt.widths.every((width) => Object.hasOwn(viewports, width)) || new Set(opt.widths).size !== opt.widths.length) {
    throw new Error('--viewports must list unique supported widths (1440,390)');
  }
  if (!opt.themes.every((theme) => themes.includes(theme)) || new Set(opt.themes).size !== opt.themes.length) {
    throw new Error('--themes must list unique supported themes (dark,light)');
  }
  if ((opt.check || opt.sheet || opt.deviations || opt.structural) && ['--fixture', '--viewports', '--themes', '--only', '--cache', '--baseline', '--changed-files'].some((key) => seen.has(key))) {
    throw new Error('Report review does not take capture filters, --cache or --baseline');
  }
  if ((opt.baseline || opt.changedFiles) && !opt.built && !opt.exe) throw new Error('--baseline and --changed-files apply to a comparison (--built or --built-exe)');
  if (opt.changedFiles && !opt.baseline) throw new Error('--changed-files needs --baseline');
  if (opt.baseline && path.resolve(opt.baseline) === path.resolve(opt.out)) throw new Error('--baseline must be a different directory from --out');
  return opt;
}

// deps.mjs sits beside the gate. Without a classifier every change counts as 'all', which is a full run.
async function loadClassify(gate) {
  if (typeof gate.classify === 'function') return gate.classify;
  try { return (await import(new URL('./gates/' + gate.slug + '/deps.mjs', import.meta.url).href)).classify; } catch (error) {
    console.log('No usable deps.mjs for ' + gate.slug + ' (' + error.code + '): changes cannot be narrowed');
    return null;
  }
}

const seconds = (milliseconds) => Math.round(milliseconds) / 1000;

export async function run(opt, suppliedGate) {
  const started = performance.now();
  const moduleUrl = suppliedGate ? undefined : new URL('./gates/' + opt.gate + '/index.mjs', import.meta.url).href;
  const gate = suppliedGate ?? await import(moduleUrl);
  if (gate.slug !== opt.gate || !gate.protoPath || typeof gate.fixtures !== 'function' || !gate.hooks?.containers?.proto?.length ||
      !gate.hooks.containers.built?.length) throw new Error('Invalid gate module ' + opt.gate);
  const directory = path.resolve(opt.out);
  const reportFile = path.join(directory, 'report.json');
  const verdictFile = path.join(directory, 'verdicts.json');
  const protoBytes = await readFile(path.resolve(root, gate.protoPath));
  const protoSha256 = sha256(protoBytes);
  if (opt.check || opt.sheet || opt.deviations || opt.structural) {
    const report = await readJson(reportFile).catch((error) => {
      if (error.code === 'ENOENT') return null;
      throw error;
    });
    if (!report) { console.log('Not ready: report.json is missing'); return 1; }
    const verdicts = await loadVerdicts(verdictFile);
    if (opt.deviations) {
      // Run only after every deviation state has been opened and read: each one gets a verdict that names the deviation it rests on.
      if (report.gate !== gate.slug || report.mode !== 'compare' || report.protoSha256 !== protoSha256) {
        console.log('Deviation approval requires a comparison of the current prototype');
        return 1;
      }
      let accepted = 0;
      for (const state of report.states) {
        const ids = [...new Set([...(state.deviations ?? []), ...state.diffs.filter(({ severity }) => severity === 'DEVIATION').flatMap(({ deviation, deviations }) => deviations ?? [deviation])])];
        if (!ids.length || state.status !== 'PASS' || !state.pairHash || !state.builtHash ||
            state.diffs.some(({ severity }) => severity === 'FAIL') || await verifyImages({ states: [state] }, directory)) continue;
        verdicts[verdictKey(state)] = { verdict: 'matches', note: opt.note + ' (' + ids.join(', ') + ')', builtHash: state.builtHash, pairHash: state.pairHash };
        accepted++;
      }
      if (accepted) {
        await writeJson(verdictFile, verdicts);
        await writeReports(directory, report, verdicts);
      }
      console.log('Accepted ' + accepted + ' deviation state verdicts');
      return accepted ? 0 : 1;
    }
    if (opt.structural) {
      // Honest scope: a state that was not personally opened gets the verdict 'structural', never 'matches'. The structural diff, the deviation match and the covering
      // sheet pair passed for it, but nobody looked at this exact pair. Readiness lists the count and waits for the owner to approve that scope.
      if (report.gate !== gate.slug || report.mode !== 'compare' || report.protoSha256 !== protoSha256) {
        console.log('Structural acceptance requires a comparison of the current prototype');
        return 1;
      }
      let accepted = 0;
      for (const state of report.states) {
        const current = verdicts[verdictKey(state)];
        if (state.status !== 'PASS' || !state.pairHash || !state.builtHash || !Array.isArray(state.diffs) || state.diffs.some(({ severity }) => severity === 'FAIL')) continue;
        if (current?.verdict === 'matches' && current.pairHash === state.pairHash && current.builtHash === state.builtHash) continue;
        if (await verifyImages({ states: [state] }, directory)) continue;
        verdicts[verdictKey(state)] = { verdict: 'structural', note: opt.note, builtHash: state.builtHash, pairHash: state.pairHash };
        accepted++;
      }
      if (accepted) {
        await writeJson(verdictFile, verdicts);
        await writeReports(directory, report, verdicts);
      }
      console.log('Recorded ' + accepted + ' structural-only verdicts');
      return accepted ? 0 : 1;
    }
    if (opt.sheet) {
      if (report.gate !== gate.slug || report.mode !== 'compare' || report.protoSha256 !== protoSha256) {
        console.log('Sheet approval requires a comparison of the current prototype');
        return 1;
      }
      const candidates = sheetCandidates(report, opt.sheet);
      let accepted = 0;
      const verified = new Map();
      const currentImages = (state) => {
        const key = verdictKey(state);
        if (!verified.has(key)) verified.set(key, verifyImages({ states: [state] }, directory));
        return verified.get(key);
      };
      await forEachConcurrent(candidates, parallelism, async ({ state, representative }) => {
        if (await currentImages(representative) || await currentImages(state)) return;
        verdicts[verdictKey(state)] = { verdict: 'matches', note: opt.note, builtHash: state.builtHash, pairHash: state.pairHash };
        accepted++;
      });
      if (accepted) {
        await writeJson(verdictFile, verdicts);
        await writeReports(directory, report, verdicts);
      }
      console.log('Accepted ' + accepted + ' state verdicts from sheet ' + opt.sheet);
      return accepted ? 0 : 1;
    }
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
  if (!all.length || all.some((fixture) => Object.hasOwn(fixture, 'theme')) || new Set(all.map((fixture) => crawlKey(fixture))).size !== all.length) {
    throw new Error('Gate fixtures must be unique and theme-free');
  }
  const filters = opt.fixtures.map((filter) => ({ ...gate.hooks.fixtureFilterDefaults, ...filter }));
  const matches = (fixture, filter) => Object.entries(filter).every(([key, choice]) => fixture[key] === choice);
  for (const filter of filters) {
    if (!all.some((fixture) => matches(fixture, filter))) throw new Error('No fixture matches ' + JSON.stringify(filter));
  }
  const fixtures = all.filter((fixture) => !filters.length || filters.some((filter) => matches(fixture, filter)));
  const narrowed = !!opt.only || fixtures.length !== all.length || opt.widths.length !== Object.keys(viewports).length ||
    opt.themes.length !== themes.length;
  await mkdir(directory, { recursive: true });
  const report = {
    gate: gate.slug, mode: opt.enumerate ? 'enumerate' : 'compare', protoSha256, generatedAt: new Date().toISOString(),
    incomplete: true, expectedCaptures: 0, enumeratedCount: 0, states: [], uncoveredControls: [], capsHit: [], toolingErrors: [],
    summary: { states: 0, pass: 0, fail: 0, missing: 0, unreproducible: 0, 'tooling-error': 0, reused: 0, recaptured: 0,
      pairs: 0, controlExclusions: [], notExercised: [] }
  };
  // The baseline is read before anything is written, so a mistaken --out cannot overwrite it.
  const current = gitState([directory, opt.baseline, opt.cache].filter(Boolean));
  const codeHash = await gateCodeHash(gate.slug, gate);
  const captureHash = await captureCodeHash(gate.slug, gate);
  Object.assign(report, { builtCommit: current.commit, builtDirty: current.dirty === null ? true : current.dirty.length > 0, gateCodeHash: codeHash, captureCodeHash: captureHash });
  let reuse = null;
  // Where reviewed verdicts may be carried from. It is the reuse baseline when there is one, or else a looser, clean baseline (see
  // evaluateCarryBaseline); a carry never skips a recapture.
  let carry = null;
  report.incremental = { used: false, reason: opt.baseline ? '' : 'no --baseline' };
  if (opt.baseline) {
    const baselineDirectory = path.resolve(opt.baseline);
    const orNull = (error) => { if (error.code === 'ENOENT') return null; throw error; };
    const prior = { report: await readJson(path.join(baselineDirectory, 'report.json')).catch(orNull),
      verdicts: await readJson(path.join(baselineDirectory, 'verdicts.json')).catch(orNull) };
    const verdict = evaluateBaseline({ ...prior, slug: gate.slug, protoSha256, captureCodeHash: captureHash });
    const carryVerdict = evaluateCarryBaseline({ ...prior, slug: gate.slug, protoSha256 });
    if (carryVerdict.ok) {
      carry = { ...prior, directory: baselineDirectory, protoChanged: carryVerdict.protoChanged };
    }
    const carryInfo = carryVerdict.ok
      ? { baseline: baselineDirectory, gateCodeChanged: prior.report.gateCodeHash !== codeHash, captureCodeChanged: prior.report.captureCodeHash !== captureHash, baselineBuiltDirty: prior.report.builtDirty !== false, protoChanged: carryVerdict.protoChanged }
      : { baseline: baselineDirectory, reason: carryVerdict.reason };
    if (!verdict.ok) {
      report.incremental.reason = 'baseline ignored: ' + verdict.reason;
    } else {
      const changed = await changedSince({ baselineCommit: prior.report.builtCommit, changedFilesFile: opt.changedFiles, current });
      const plan = affectedScreens(changed, await loadClassify(gate));
      reuse = { ...prior, directory: baselineDirectory, plan };
      report.incremental = { used: true, baseline: baselineDirectory, baselineCommit: prior.report.builtCommit, changedFiles: changed?.length ?? null,
        changedSource: opt.changedFiles ? 'file' : 'git',
        full: plan.full, prefixes: plan.prefixes, reasons: plan.reasons };
    }
    report.incremental.carry = carryInfo;
    console.log('Incremental: ' + (reuse ? (reuse.plan.full ? 'full recapture (' + (reuse.plan.reasons[0] ?? '') + ')' : 'screens ' + (JSON.stringify(reuse.plan.prefixes))) : report.incremental.reason +
      (carry ? '; reviewed verdicts may still be carried onto unchanged pairs' : '')));
  }
  const cacheBase = opt.cache ? path.resolve(opt.cache) : suppliedGate ? null : defaultCacheDir(gate.slug);
  // The fixture list is part of the key: a narrowed run crawls a different set of states.
  const protoCache = cacheBase ? openCache(cacheBase, cacheKey({ protoBytes, codeHash: await protoCodeHash(gate.slug, gate), fixtures })) : null;
  report.cache = { enabled: !!protoCache, key: protoCache ? path.basename(protoCache.dir) : null, enumeration: 'off', stateHits: 0, stateMisses: 0 };
  const stats = { protoMs: 0, builtMs: 0, diffMs: 0, cache: { hit: 0, miss: 0, off: 0 } };
  const timing = { enumerateS: 0, captureProtoS: 0, captureBuiltS: 0, diffS: 0, reportS: 0, totalS: 0 };
  await writeJson(reportFile, report);
  const browser = await chromium();
  let demo;
  try {
    const cached = protoCache ? await loadEnumeration(protoCache) : null;
    if (protoCache) report.cache.enumeration = cached ? 'hit' : 'miss';
    const result = cached ? { states: cached.states, ...cached.coverage } : await enumerate(browser, gate, fixtures, {
      moduleUrl,
      log: (row) => console.log('Fixture ' + JSON.stringify(row)),
      progress: (row) => console.log('Crawling ' + JSON.stringify(row))
    });
    const { states, ...coverage } = result;
    // A crawl that hit tooling errors may have hit a flaky test PC, so it is never kept.
    if (protoCache && !cached && !coverage.toolingErrors.length) await saveEnumeration(protoCache, states, coverage);
    timing.enumerateS = seconds(performance.now() - started);
    if (cached) console.log('Prototype crawl loaded from cache ' + report.cache.key.slice(0, 12));
    Object.assign(report, { uncoveredControls: coverage.uncoveredControls, capsHit: coverage.capsHit,
      fixtureCounts: coverage.fixtureCounts, toolingErrors: coverage.toolingErrors,
      enumeratedCount: states.length, incomplete: opt.enumerate || narrowed });
    report.summary.controlExclusions = coverage.notExercised;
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
      report.summary['tooling-error'] = coverage.toolingErrors.length;
      Object.assign(timing, { totalS: seconds(performance.now() - started) });
      report.timing = timing;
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
    await mkdir(path.join(directory, 'shots'), { recursive: true });
    if (builtUrl) await checkEnvironment(browser, builtUrl, directory);
    // What the built side really is. Without its bytes (a served URL) nothing can be resumed, because nothing shows it is unchanged.
    const builtFile = opt.exe ? path.resolve(opt.exe) : builtUrl?.startsWith('file:') ? new URL(builtUrl) : null;
    const journal = await openJournal(directory, builtFile && { gate: gate.slug, protoSha256, captureCodeHash: captureHash,
      builtSha256: sha256(await readFile(builtFile)), builtCommit: current.commit, browser: browser.version() });
    if (journal.note) console.log(journal.note);
    let resumed = 0;
    const byId = new Map(states.map((state) => [state.id, state]));
    const list = states.filter((state) => !opt.only || state.id.includes(opt.only));
    let reuseMs = 0;
    const compare = async (jobs) => {
      const results = new Array(jobs.length);
      const todo = [];
      const priors = reuse ? reusePlan({ baselineReport: reuse.report, plan: reuse.plan, jobs }) : [];
      const copied = performance.now();
      await forEachConcurrent(jobs.map((job, index) => index), parallelism, async (index) => {
        results[index] = await journal.take(jobs[index]);
        if (results[index]) resumed++;
        else if (priors[index]) results[index] = await takeReused(priors[index], reuse.directory, directory);
      });
      reuseMs += performance.now() - copied;
      jobs.forEach((job, index) => { if (!results[index]) todo.push(index); });
      const first = await captureBatch(browser, gate, todo.map((index) => jobs[index]), {
        moduleUrl, directory, builtUrl, protoCache, stats, onResult: journal.add,
        progress: (completed, total) => console.log('Captured ' + completed + ' of ' + total + ' in this phase')
      });
      const captured = await retryMissing({ jobs: todo.map((index) => jobs[index]), results: first,
        recapture: (batch) => captureBatch(browser, gate, batch, { moduleUrl, directory, builtUrl, protoCache, stats, onResult: journal.add }) });
      for (const state of captured) if (state.retries > 0) console.log('Retried ' + state.retries + ' time(s): ' + state.id + ' -> ' + state.status);
      todo.forEach((index, at) => { results[index] = captured[at]; });
      return results;
    };
    const baseStates = await compare(list.map((state) => ({ state, ...baseline })));
    const { captures, notExercised } = planCaptures(baseStates, opt.themes, opt.widths);
    report.summary.notExercised = notExercised;
    report.expectedCaptures = list.length + captures.length;
    console.log('Capture plan: ' + baseStates.length + ' baseline + ' + captures.length + ' additional comparisons');
    report.states = [...baseStates, ...await compare(captures.map(({ id, ...dimensions }) => ({ state: byId.get(id), ...dimensions })))];
    report.summary.states = report.states.length;
    report.stateSeal = stateSeal(report.states);
    report.deviations = summarizeDeviations(gate, report.states);
    for (const state of report.states) report.summary[state.status.toLowerCase()]++;
    report.summary.pairs = report.states.filter(({ shots }) => shots.pair).length;
    report.summary.reused = report.states.filter(({ reused }) => reused).length;
    report.summary.resumed = resumed;
    report.summary.recaptured = report.states.length - report.summary.reused - resumed;
    if (resumed) console.log('Resumed ' + resumed + ' states from the journal, captured ' + report.summary.recaptured);
    report.summary.retried = report.states.filter(({ retries }) => retries > 0).length;
    report.summary.retriedRecovered = report.states.filter(({ retries, status }) => retries > 0 && status !== 'MISSING').length;
    console.log('Retried states: ' + report.summary.retried + ', recovered: ' + report.summary.retriedRecovered);
    const diffStart = performance.now();
    // Verdicts that survive from the baseline: reused states verbatim, recaptured ones only when the structural result is the same
    // and the pair differs by noise at most. Everything else stays empty for a person to read.
    let seeds = [];
    let images;
    const source = reuse ?? carry;
    if (source) {
      images = await imageDependencies();
      const gateCodeChanged = source.report.gateCodeHash !== codeHash;
      const protoChanged = source.protoChanged === true;
      if (protoChanged) console.log('Prototype changed since the baseline: carrying only verdicts for byte-identical pairs');
      const { carried, stats: carriedStats } = await carryVerdicts({ states: report.states, baselineStates: source.report.states,
        baselineVerdicts: source.verdicts, baselineDirectory: source.directory, directory, decode: (buffer) => images.PNG.sync.read(buffer), gateCodeChanged, protoChanged });
      seeds = [...(reuse ? [reusedVerdicts(report.states, reuse.verdicts)] : []), carried];
      report.incremental.carried = carriedStats;
      Object.assign(report.incremental.carry, { exact: carriedStats.exact, noise: carriedStats.noise });
      console.log('Reused ' + report.summary.reused + ' states, recaptured ' + report.summary.recaptured + ', carried verdicts ' + JSON.stringify(carriedStats));
      if (!reuse) {
        console.log('Carried reviewed verdicts from ' + source.directory + ': ' + carriedStats.exact + ' exactly, ' + carriedStats.noise + ' as pixel noise' +
          (gateCodeChanged ? '; the gate code differs from the baseline, so every state was recaptured and checked again by the current code' : '') + '. States not carried need a verdict in delta.html.');
      }
    }
    const reportStart = performance.now();
    const verdicts = mergeVerdicts(seedVerdicts(await loadVerdicts(verdictFile), ...seeds), report.states);
    report.cache.stateHits = stats.cache.hit;
    report.cache.stateMisses = stats.cache.miss;
    report.sheets = await writeSheets(directory, report, source && { verdicts, baseline: { report: source.report, directory: source.directory }, images });
    await writeJson(verdictFile, verdicts);
    // Capture and diff are lane seconds summed over parallel lanes; reuse copying counts as built-side work.
    Object.assign(timing, { captureProtoS: seconds(stats.protoMs), captureBuiltS: seconds(stats.builtMs + reuseMs), diffS: seconds(stats.diffMs + reportStart - diffStart),
      reportS: seconds(performance.now() - reportStart), totalS: seconds(performance.now() - started) });
    report.timing = timing;
    // A run whose demo died is broken off, not a result: exit 2 makes the runner try again, and the journal keeps only the clean states.
    const broken = demo ? await demoStillAnswers(demo) : '';
    if (broken) report.environment = broken;
    await writeReports(directory, report, verdicts);
    if (broken) {
      printSummary(report, directory, [broken]);
      return 2;
    }
    if (opt.sheet) {
      if (report.gate !== gate.slug || report.mode !== 'compare' || report.protoSha256 !== protoSha256) {
        console.log('Sheet approval requires a comparison of the current prototype');
        return 1;
      }
      const candidates = sheetCandidates(report, opt.sheet);
      let accepted = 0;
      const verified = new Map();
      const currentImages = (state) => {
        const key = verdictKey(state);
        if (!verified.has(key)) verified.set(key, verifyImages({ states: [state] }, directory));
        return verified.get(key);
      };
      await forEachConcurrent(candidates, parallelism, async ({ state, representative }) => {
        if (await currentImages(representative) || await currentImages(state)) return;
        verdicts[verdictKey(state)] = { verdict: 'matches', note: opt.note, builtHash: state.builtHash, pairHash: state.pairHash };
        accepted++;
      });
      if (accepted) {
        await writeJson(verdictFile, verdicts);
        await writeReports(directory, report, verdicts);
      }
      console.log('Accepted ' + accepted + ' state verdicts from sheet ' + opt.sheet);
      return accepted ? 0 : 1;
    }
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
