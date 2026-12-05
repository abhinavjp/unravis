import { availableParallelism } from 'node:os';
import { isMainThread, parentPort, Worker, workerData } from 'node:worker_threads';
import { readScreen, runPath, controlStep, editable } from './driver.mjs';
import { signature } from './diff.mjs';
import { chromium, contextOptions, digest, forEachConcurrent, viewports } from './runtime.mjs';

export const depthLimit = 6;
export const nodeLimit = 600;
const short = (value) => value.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
const fieldKey = (control) => control.scriptKey ?? control.name;

function stepsFor(screen, gate) {
  const edges = [];
  const unfilled = [];
  const scripts = gate.hooks.formScripts ?? [];
  const fields = new Map(screen.controls.filter(editable).map((control) => [fieldKey(control), control]));
  const fills = (control, value) => ({ ...controlStep(control), action: 'fill', value });
  const choices = new Set(scripts.flatMap(({ choices }) => choices ?? []));
  const groups = [];
  for (const control of screen.controls) {
    const step = controlStep(control);
    const skip = gate.hooks.skipControls?.[control.name];
    if (skip) {
      continue;
    }
    if (editable(control)) {
      const variants = new Set(scripts.flatMap(({ cases }) => Object.values(cases))
        .map((values) => values[fieldKey(control)]).filter((value) => value !== undefined));
      if (!variants.size) unfilled.push(step);
      for (const value of variants) edges.push({ steps: [fills(control, value)], covers: [step], kind: 'form-state' });
    } else {
      const kind = control.role === 'summary' || step.role === 'button' && control.expanded !== null ? 'fold' :
        step.action === 'select' || ['checkbox', 'radio'].includes(step.role) ? 'form-state' : 'screen';
      const edge = { steps: [step], covers: [step], kind: gate.hooks.stepKind?.(control) ?? kind };
      (choices.has(control.name) ? groups : edges).push(edge);
    }
  }
  // Coordinated values are queued along with the individual input edits.
  for (const { cases, when } of scripts) {
    if (when && !when(screen)) continue;
    for (const values of Object.values(cases)) {
      const covers = [];
      const steps = [];
      for (const [key, value] of Object.entries(values)) {
        const control = fields.get(key);
        if (!control || control.value === value || gate.hooks.skipControls?.[control.name]) continue;
        steps.push(fills(control, value));
        covers.push(controlStep(control));
      }
      if (steps.length > 1) groups.push({ steps, covers, kind: 'form-state' });
    }
  }
  return { edges: [...groups, ...edges], unfilled };
}

async function crawl(browser, gate, fixture, viewport, { maxDepth, maxNodes }) {
  const context = await browser.newContext(contextOptions(viewports[viewport], fixture.theme));
  try {
    const page = await context.newPage();
    await gate.hooks.preparePrototype?.(page, fixture);
    const work = Array.from({ length: maxDepth + 1 }, () => new Map());
    work[0].set('[]', { path: [], covers: [], kind: 'screen' });
    const states = [];
    const capsHit = [];
    const coverage = new Map();
    const seen = new Set();
    let depthCount = 0;
    let deepest;
    let dropped = 0;
    let firstDropped;
    let attempts = 0;
    const remember = (screen, step, reason = 'No exercised path from this screen', failedPath) => {
      const key = JSON.stringify([screen, step?.role, step?.name, step?.group, step?.occurrence,
        reason === 'No form script fills this field', failedPath]);
      if (!coverage.has(key)) coverage.set(key, { screen, ...step, path: failedPath, reason, covered: false });
      return key;
    };
    // Separate buckets keep multi-field paths in BFS depth order. Any path
    // behind a full bucket necessarily exceeds the fixture's total node budget.
    for (const bucket of work) {
      for (const pending of bucket.values()) {
        if (attempts >= maxNodes) break;
        attempts++;
        pending.done = true;
        const result = await runPath(page, 'proto', fixture, pending.path, { gate });
        const snapshot = await readScreen(page, gate, 'proto');
        if (!snapshot && !pending.path.length) throw new Error('No prototype container for ' + JSON.stringify(fixture));
        if (result.missing || !snapshot) {
          const step = pending.path.at(Math.max(0, (result.missing ?? 1) - 1));
          remember(pending.source, step, result.reason ?? 'Prototype container disappeared', pending.path);
          continue;
        }
        pending.exercised = true;
        for (const key of pending.covers) coverage.get(key).covered = true;
        const current = signature(snapshot);
        const screenId = short(gate.hooks.screenId?.(snapshot) ?? current.screen ?? current.title) || 'screen';
        const id = digest({ fixture, path: pending.path }).slice(0, 24);
        const kind = gate.hooks.stateKind?.(snapshot, pending.kind) ?? pending.kind;
        states.push({ id, fixture, path: pending.path, signature: { ...current, screenId }, kind });
        if (seen.has(current.stateHash)) continue;
        seen.add(current.stateHash);

        const { edges, unfilled } = stepsFor(snapshot, gate);
        for (const step of unfilled) remember(screenId, step, 'No form script fills this field');
        for (const edge of edges) {
          const keys = edge.covers.map((step) => remember(screenId, step));
          const path = [...pending.path, ...edge.steps];
          if (path.length > maxDepth) {
            depthCount++;
            deepest ??= path;
            continue;
          }
          const next = work[path.length];
          const key = JSON.stringify(path);
          const queued = next.get(key);
          if (queued) {
            if (queued.exercised) for (const covered of keys) coverage.get(covered).covered = true;
            else queued.covers.push(...keys);
          } else if (next.size < maxNodes) {
            next.set(key, { path, covers: keys, kind: edge.kind, source: snapshot.title });
          } else {
            dropped++;
            firstDropped ??= path;
          }
        }
      }
    }
    if (depthCount) capsHit.push({ cap: 'depth', limit: maxDepth, pending: depthCount, firstPath: deepest });
    const pending = work.flatMap((bucket) => [...bucket.values()].filter((item) => !item.done));
    if (pending.length || dropped) {
      capsHit.push({ cap: 'nodes', limit: maxNodes, pending: pending.length + dropped,
        firstPath: pending[0]?.path ?? firstDropped });
    }
    const uncoveredControls = [...coverage.values()].filter(({ covered }) => !covered);
    return { states, uncoveredControls, capsHit, signatures: seen.size };
  } finally {
    await context.close();
  }
}

export async function enumerate(browser, gate, fixtures, widths, {
  maxDepth = depthLimit, maxNodes = nodeLimit, log = () => {}, moduleUrl
} = {}) {
  const jobs = fixtures.flatMap((fixture) => widths.map((viewport) => ({ fixture, viewport })));
  const results = [];
  const accept = ({ index, result }) => {
    results[index] = result;
    const { fixture, viewport } = jobs[index];
    log({ fixture, viewport, states: result.states.length, signatures: result.signatures,
      uncoveredControls: result.uncoveredControls.length, capsHit: result.capsHit.map(({ cap, pending }) => ({ cap, pending })) });
  };
  const workers = moduleUrl && jobs.length >= 16 ? Math.min(4, Math.floor(availableParallelism() / 4)) : 0;
  if (workers > 1) {
    await parallelCrawls(jobs, workers, { moduleUrl, maxDepth, maxNodes }, accept);
  } else {
    await forEachConcurrent(jobs, Math.min(4, availableParallelism()), async ({ fixture, viewport }, index) => {
      accept({ index, result: await crawl(browser, gate, fixture, viewport, { maxDepth, maxNodes }) });
    });
  }
  // A responsive presentation can reach the same fixture and path.
  const states = new Map();
  const uncoveredControls = [];
  const capsHit = [];
  const fixtureCounts = [];
  const notExercised = new Map(Object.entries(gate.hooks.skipControls ?? {})
    .map(([name, reason]) => [name, { name, reason }]));
  results.forEach((result, index) => {
    const job = jobs[index];
    fixtureCounts.push({ ...job, states: result.states.length, signatures: result.signatures });
    uncoveredControls.push(...result.uncoveredControls.map((entry) => ({ ...job, ...entry })));
    capsHit.push(...result.capsHit.map((entry) => ({ ...job, ...entry })));
    for (const state of result.states) {
      const key = digest({ fixture: state.fixture, path: state.path });
      if (!states.has(key)) states.set(key, state);
    }
  });
  return { states: [...states.values()], fixtureCounts, uncoveredControls, capsHit, notExercised: [...notExercised.values()] };
}

async function parallelCrawls(jobs, count, options, accept) {
  const assignments = Array.from({ length: count }, () => []);
  jobs.forEach((job, index) => assignments[index % count].push({ ...job, index }));
  const active = [];
  try {
    await Promise.all(assignments.map((assignment) => new Promise((resolve, reject) => {
      const worker = new Worker(new URL(import.meta.url), { workerData: { ...options, assignment } });
      active.push(worker);
      worker.on('message', accept);
      worker.once('error', reject);
      worker.once('exit', (code) => code === 0 ? resolve() : reject(new Error('Enumeration worker exited ' + code)));
    })));
  } finally {
    await Promise.allSettled(active.map((worker) => worker.terminate()));
  }
}

if (!isMainThread && workerData?.assignment) {
  const { assignment, moduleUrl, maxDepth, maxNodes } = workerData;
  const gate = await import(moduleUrl);
  const browser = await chromium();
  try {
    await forEachConcurrent(assignment, 4, async ({ fixture, viewport, index }) => {
      parentPort.postMessage({ index, result: await crawl(browser, gate, fixture, viewport, { maxDepth, maxNodes }) });
    });
  } finally {
    await browser.close();
  }
}
