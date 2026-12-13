import { isMainThread, parentPort, Worker, workerData } from 'node:worker_threads';
import { readScreen, runPath, controlStep, editable, withPageRetry } from './driver.mjs';
import { signature } from './diff.mjs';
import { baseline, chromium, contextOptions, digest, forEachConcurrent, parallelism, prototypePageLimit, viewports } from './runtime.mjs';

export const depthLimit = 8;
export const nodeLimit = 2500;
const short = (value) => {
  const id = value.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
  return id.length > 70 ? id.slice(0, 60).replace(/-$/, '') + '-' + digest(id).slice(0, 6) : id;
};
const fieldKey = (control) => control.scriptKey ?? control.name;

/** The depth limit for one fixture: the default, raised (never lowered) by the gate's hook `depthFor(fixture)` for a family of fixtures whose longest honest path is deeper. A cap that is still hit is still reported. */
export function depthFor(gate, fixture, maxDepth = depthLimit) {
  const raised = Number(gate.hooks.depthFor?.(fixture));
  return Number.isInteger(raised) && raised > maxDepth ? raised : maxDepth;
}

export function crawlKey(fixture, path = []) {
  const entries = Object.entries(fixture).filter(([key]) => key !== 'theme').sort(([a], [b]) => a.localeCompare(b));
  return digest({ fixture: Object.fromEntries(entries), path }).slice(0, 24);
}

function clickEdge(control, gate) {
  const step = controlStep(control);
  const kind = control.role === 'summary' || step.role === 'button' && control.expanded !== null ? 'fold' :
    step.action === 'select' || ['checkbox', 'radio'].includes(step.role) ? 'form-state' : 'screen';
  const toggle = step.action === 'select' || ['checkbox', 'radio'].includes(step.role);
  return { steps: [step], covers: [step], kind: gate.hooks.stepKind?.(control) ?? kind, toggle, key: control.role + ':' + control.name };
}

function formEdges(screen, fields, gate) {
  const variants = new Map();
  for (const { cases, when } of gate.hooks.formScripts ?? []) {
    if (when && !when(screen)) continue;
    for (const [name, values] of Object.entries(cases)) {
      variants.set(name, { ...variants.get(name), ...values });
    }
  }
  const covered = new Set();
  const edges = [];
  for (const values of variants.values()) {
    const steps = [];
    const covers = [];
    for (const [key, control] of fields) {
      if (!Object.hasOwn(values, key)) continue;
      covered.add(key);
      const step = controlStep(control);
      covers.push(step);
      steps.push({ ...step, action: 'fill', value: values[key] });
    }
    if (steps.length) edges.push({ steps, covers, kind: 'form-state', filled: true });
  }
  const unfilled = [...fields].filter(([key]) => !covered.has(key)).map(([, control]) => controlStep(control));
  return { edges, unfilled };
}

async function crawl(browser, gate, fixture, { maxDepth: defaultDepth, maxNodes, progress }) {
  const maxDepth = depthFor(gate, fixture, defaultDepth);
  const settings = { ...fixture, theme: baseline.theme };
  let context;
  let page;
  let replays = 0;
  const open = async () => {
    await context?.close().catch(() => {});
    context = await browser.newContext(contextOptions(viewports[baseline.viewport], baseline.theme));
    page = await context.newPage();
    await gate.hooks.preparePrototype?.(page, settings);
    replays = 0;
    return page;
  };
  try {
    // A coordinated form fill is one transition. Replay still lists every field step.
    const work = Array.from({ length: maxDepth + 1 }, () => []);
    work[0].push({ path: [], covers: [], kind: 'screen' });
    const paths = new Map([['[]', work[0][0]]]);
    const containerHints = new Map();
    const states = [];
    const toolingErrors = [];
    const capsHit = [];
    const coverage = new Map();
    const expanded = new Set();
    const clicked = new Set();
    const forms = new Set();
    const scriptedChoices = new Set((gate.hooks.formScripts ?? []).flatMap(({ choices }) => choices ?? []));
    const beyondDepth = new Map();
    let attempts = 0;
    const remember = (screenId, stateHash, step, reason = 'No exercised path from this screen', failedPath) => {
      const key = JSON.stringify([stateHash, step?.role, step?.name, step?.group, step?.occurrence, reason, failedPath]);
      if (!coverage.has(key)) coverage.set(key, { screen: screenId, ...step, path: failedPath, reason, covered: false });
      return key;
    };
    const mark = (keys) => {
      for (const key of keys) coverage.get(key).covered = true;
    };
    for (const [depth, bucket] of work.entries()) {
      for (const pending of bucket) {
        if (attempts >= maxNodes) break;
        attempts++;
        if (attempts % 1000 === 0) progress({ fixture, attempted: attempts, signatures: expanded.size });
        pending.done = true;
        const currentPage = () => page && replays++ < prototypePageLimit ? page : open();
        const { value, toolingError } = await withPageRetry(currentPage, open, async (active) => {
          const result = await runPath(active, 'proto', settings, pending.path, { gate, containerHints });
          return { result, snapshot: await readScreen(active, gate, 'proto', { crawl: true }) };
        });
        const id = crawlKey(fixture, pending.path);
        if (toolingError) {
          toolingErrors.push({ id, fixture, path: pending.path, status: 'TOOLING-ERROR', reason: toolingError });
          continue;
        }
        const { result, snapshot } = value;
        if (result.missing || !snapshot) {
          const step = result.missing ? pending.path[result.missing - 1] : pending.path.at(-1);
          remember(pending.source, pending.sourceHash, step, result.reason ?? 'Prototype container disappeared', pending.path);
          continue;
        }
        pending.exercised = true;
        containerHints.set(JSON.stringify(pending.path), snapshot.screen);
        mark(pending.covers);
        const current = signature(snapshot);
        const { stateHash } = current;
        const screenId = short(gate.hooks.screenId?.(snapshot) ?? current.screen ?? current.title) || 'screen';
        const kind = gate.hooks.stateKind?.(snapshot, pending.kind) ?? pending.kind;
        states.push({ id, fixture, path: pending.path, signature: { ...current, screenId }, kind });

        // A hook can name a state that is compared but not walked further (a hand-off to a screen that has its own fixtures).
        if (gate.hooks.leaf?.(snapshot, pending)) continue;
        const controls = snapshot.controls.filter(({ name }) => !gate.hooks.skipControls?.[name] && !gate.hooks.skipControlsOnScreen?.[screenId]?.[name]);
        // Same controls and headings (counts aside) as the screen it came from: a tick or a pick changed a value, not the screen. Keep the state, do not expand it.
        const shape = digest([snapshot.headings, controls.map(({ role, name }) => role + ':' + String(name).replace(/d+/g, '#')).sort()]);
        if (pending.toggle && pending.parentShape === shape) continue;
        const actions = controls.filter((control) => !editable(control));
        const edges = [];
        // Opening folds in different orders is not a new screen: after a fold, only what that fold revealed is explored further.
        const ownKeys = new Set(controls.map(({ role, name }) => role + ':' + name));
        const anchor = pending.foldChain ? pending.anchor : ownKeys;
        const expandKey = screenId + '|' + shape;
        if (!expanded.has(expandKey)) {
          expanded.add(expandKey);
          edges.push(...actions.map((control) => ({
            ...clickEdge(control, gate), filled: scriptedChoices.has(control.name)
          })).filter((edge) => !pending.foldChain || !anchor.has(edge.key)));
          const fields = new Map(controls.filter(editable).map((control) => [fieldKey(control), control]));
          if (fields.size && !forms.has(screenId)) {
            forms.add(screenId);
            const form = formEdges(snapshot, fields, gate);
            edges.push(...form.edges);
            for (const step of form.unfilled) remember(screenId, stateHash, step, 'No form script fills this field');
          }
        } else if (pending.filled) {
          // A value-only variant still needs its form actions to reach results and validation.
          const formActions = actions.filter((control) => gate.hooks.formAction?.(control, snapshot) ??
            (control.type === 'submit' || gate.hooks.stepKind?.(control) === 'form-state'));
          // A screen may ask (hook repeatFormActions) for each form action to be taken again after every value variant: validation and a saved result differ with what was typed.
          edges.push(...formActions.map((control) => ({ ...clickEdge(control, gate), again: gate.hooks.repeatFormActions?.(snapshot) === true })));
        }
        for (const edge of edges) {
          // One click per control per screen title is enough to reach what it leads to; the same control in another combination of open folds or ticks is not a new transition.
          if (edge.steps.length === 1 && edge.steps[0].action !== 'fill' && !edge.filled && !edge.again) {
            const once = snapshot.title + '|' + JSON.stringify([edge.steps[0].role, edge.steps[0].name, edge.steps[0].group, edge.steps[0].occurrence]);
            if (clicked.has(once)) continue;
            clicked.add(once);
          }
          const keys = edge.covers.map((step) => remember(screenId, stateHash, step));
          const path = [...pending.path, ...edge.steps];
          const key = JSON.stringify(path);
          const queued = paths.get(key);
          if (queued) {
            if (queued.exercised) mark(keys);
            else queued.covers.push(...keys);
          } else if (depth === maxDepth) {
            beyondDepth.set(key, path);
          } else {
            beyondDepth.delete(key);
            const next = { ...edge, path, covers: keys, source: screenId, sourceHash: stateHash, parentShape: shape,
              foldChain: edge.kind === 'fold', anchor };
            paths.set(key, next);
            work[depth + 1].push(next);
          }
        }
      }
    }
    if (beyondDepth.size) capsHit.push({
      cap: 'depth', limit: maxDepth, pending: beyondDepth.size, firstPath: beyondDepth.values().next().value
    });
    const pending = work.flat().filter((item) => !item.done);
    if (pending.length) capsHit.push({ cap: 'nodes', limit: maxNodes, pending: pending.length, firstPath: pending[0].path });
    const uncoveredControls = [...coverage.values()].filter(({ covered }) => !covered);
    return { states, uncoveredControls, capsHit, toolingErrors, signatures: expanded.size };
  } finally {
    await context?.close().catch(() => {});
  }
}

export async function enumerate(browser, gate, fixtures, {
  maxDepth = depthLimit, maxNodes = nodeLimit, log = () => {}, progress = () => {}, moduleUrl
} = {}) {
  const results = [];
  const accept = (index, result) => {
    const { states, signatures, uncoveredControls, capsHit, toolingErrors } = result;
    const counts = { fixture: fixtures[index], ...baseline, states: states.length, signatures };
    results[index] = { ...result, counts };
    log({ ...counts, uncoveredControls: uncoveredControls.length, toolingErrors: toolingErrors.length,
      capsHit: capsHit.map(({ cap, pending }) => ({ cap, pending })) });
  };
  const workers = moduleUrl ? Math.min(fixtures.length, 4, Math.floor(parallelism / 2)) : 0;
  if (workers > 1) {
    await parallelCrawls(fixtures, workers, { moduleUrl, maxDepth, maxNodes }, accept, progress);
  } else {
    await forEachConcurrent(fixtures, parallelism, async (fixture, index) => {
      accept(index, await crawl(browser, gate, fixture, { maxDepth, maxNodes, progress }));
    });
  }
  return {
    states: results.flatMap(({ states }) => states),
    fixtureCounts: results.map(({ counts }) => counts),
    uncoveredControls: results.flatMap(({ uncoveredControls, counts }) =>
      uncoveredControls.map((entry) => ({ fixture: counts.fixture, ...entry }))),
    capsHit: results.flatMap(({ capsHit, counts }) => capsHit.map((entry) => ({ fixture: counts.fixture, ...entry }))),
    toolingErrors: results.flatMap(({ toolingErrors }) => toolingErrors),
    notExercised: [
      ...Object.entries(gate.hooks.skipControls ?? {}).map(([name, reason]) => ({ name, reason })),
      // A control skipped only on one screen (the same name elsewhere is still crawled).
      ...Object.entries(gate.hooks.skipControlsOnScreen ?? {}).flatMap(([screen, names]) => Object.entries(names).map(([name, reason]) => ({ name, screen, reason })))
    ]
  };
}

async function parallelCrawls(fixtures, count, options, accept, progress) {
  const assignments = Array.from({ length: count }, () => []);
  fixtures.forEach((fixture, index) => assignments[index % count].push({ fixture, index }));
  const active = [];
  try {
    await Promise.all(assignments.map((assignment, index) => new Promise((resolve, reject) => {
      const lanes = Math.floor(parallelism / count) + Number(index < parallelism % count);
      const worker = new Worker(new URL(import.meta.url), { workerData: { ...options, assignment, lanes } });
      active.push(worker);
      worker.on('message', (message) => {
        if (message.progress) progress(message.progress);
        else accept(message.index, message.result);
      });
      worker.once('error', reject);
      worker.once('exit', (code) => code === 0 ? resolve() : reject(new Error('Enumeration worker exited ' + code)));
    })));
  } finally {
    await Promise.allSettled(active.map((worker) => worker.terminate()));
  }
}

if (!isMainThread && workerData?.assignment) {
  const { assignment, moduleUrl, lanes, maxDepth, maxNodes } = workerData;
  const gate = await import(moduleUrl);
  const browser = await chromium();
  try {
    const progress = (row) => parentPort.postMessage({ progress: row });
    await forEachConcurrent(assignment, lanes, async ({ fixture, index }) => {
      parentPort.postMessage({ index, result: await crawl(browser, gate, fixture, { maxDepth, maxNodes, progress }) });
    });
  } finally {
    await browser.close();
  }
}
