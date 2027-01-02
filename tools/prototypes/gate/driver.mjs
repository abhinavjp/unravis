import { inspect } from './diff.mjs';
import { urlFor } from './runtime.mjs';
import { aliasStep } from './deviations.mjs';

const inputRoles = new Set(['textbox', 'searchbox', 'spinbutton']);
// A built control may need a moment on a busy test PC (the capture lanes run side by side), so it is waited for longer than a person would notice.
const timeout = 4000;
// First line of an error message, never empty: callers test failure text by truthiness.
export const entryFailureText = (error, fallback = 'the built page did not reach its entry step') => String(error?.message ?? '').split('\n')[0] || fallback;

const pageLost = (error) => /target crashed|(?:page|context|browser|target|session)(?: has been| is)? closed/i.test(error.message);

// Windows can run out of socket buffers while many pages load at once: that is the test PC, so such a load is tried again after a pause.
const transient = (error) => /ERR_NO_BUFFER_SPACE|ERR_ADDRESS_IN_USE|ERR_INSUFFICIENT_RESOURCES|ERR_NETWORK_CHANGED|ERR_CONNECTION_RESET/.test(error.message);

// Replay the whole path on a freshly prepared page before reading it again.
export async function withPageRetry(getPage, reopen, read) {
  let lost = 0, busy = 0;
  for (let attempt = 0; ; attempt++) {
    try {
      return { value: await read(await (attempt ? reopen() : getPage())) };
    } catch (error) {
      if (transient(error) && busy < 5) { busy += 1; await new Promise((resolve) => setTimeout(resolve, 2000 * busy)); continue; }
      if (!pageLost(error)) throw error;
      if (lost) return { toolingError: error.message.split(/\r?\n/)[0] };
      lost += 1;
    }
  }
}

// On a busy test PC the browser can refuse one picture ("Unable to capture screenshot"). The page itself is fine, so the same picture is asked for
// again after a pause. A picture that is still refused, or any other error, is passed on: nothing is ever recorded without its picture.
export async function takeScreenshot(page, options = {}, wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms))) {
  for (let attempt = 1; ; attempt++) {
    try {
      return await page.screenshot(options);
    } catch (error) {
      if (attempt > 4 || !/Unable to capture screenshot/.test(error.message)) throw error;
      await wait(2000 * attempt);
    }
  }
}

export function controlStep(control) {
  const { role, name, occurrence, group, type, disabled, readonly } = control;
  return {
    role, name, ...(occurrence ? { occurrence } : {}), ...(group ? { group } : {}),
    ...(type === 'password' ? { password: true } : {}),
    action: disabled || readonly ? 'observe' : group ? 'select' : 'click'
  };
}

function byName(scope, step) {
  const exact = { name: step.name, exact: true };
  if (step.password) return scope.getByLabel(step.name, { exact: true });
  if (step.role === 'summary') {
    // Playwright has no "summary" role selector. Chromium exposes the
    // native disclosure as DisclosureTriangle.
    // A count or an icon beside the words (a fold named "Fine 4") may or may not have a space in the markup, so a space in the name may be no space in the text.
    const escaped = step.name.replace(/[.*+?^$\{\}()|[\]\\]/g, '\\$&').replace(/ /g, '\\s*');
    // An occurrence number counts the folds a person can see (readScreen lists visible controls only), so a fold hidden inside a closed one is not counted.
    return scope.locator('summary').and(scope.getByText(new RegExp('^\\s*' + escaped + '\\s*$'))).filter({ visible: true });
  }
  return scope.getByRole(step.role, exact);
}

function containerScope(page, config) {
  const matches = page.locator(config.selector).filter({ visible: true });
  return config.last ? matches.last() : matches.first();
}

async function selectContainer(page, gate, side) {
  const configs = gate.hooks.containers[side];
  const index = await page.evaluate((selectors) => selectors.findIndex((selector) =>
    [...document.querySelectorAll(selector)].some((node) => {
      const rect = node.getBoundingClientRect();
      return rect.width && rect.height && getComputedStyle(node).visibility !== 'hidden';
    })), configs.map(({ selector }) => selector));
  if (index < 0) return null;
  const config = configs[index];
  return { config, scope: containerScope(page, config) };
}

export async function readScreen(page, gate, side, { crawl = false } = {}) {
  const current = await selectContainer(page, gate, side);
  return current && inspect(page, { ...current.config, crawl });
}

export async function runPath(page, side, fixture, steps, { gate, builtUrl, containerHints }) {
  const hooks = gate.hooks;
  if (side === 'proto') {
    await page.goto(urlFor(gate.protoPath), { waitUntil: 'domcontentloaded' });
    await hooks.setupPrototype?.(page, fixture);
  } else {
    const unavailable = await hooks.unreproducible?.(fixture, steps);
    if (unavailable && hooks.canLoadUnreproducible?.(fixture) === false) return { unreproducible: unavailable };
    await hooks.setupBuilt?.(page, fixture, builtUrl);
    const response = await page.goto(builtUrl, { waitUntil: 'load' });
    if (response && !response.ok()) throw new Error('Built app navigation returned HTTP ' + response.status());
    try { await hooks.openBuilt?.(page, fixture); } catch (error) {
      if (pageLost(error)) throw error;
      return { entryFailure: entryFailureText(error), unreproducible: await hooks.unreproducible?.(fixture, steps) };
    }
  }
  const unreproducible = side === 'built' ? await hooks.unreproducible?.(fixture, steps) : undefined;
  const aliases = [];
  for (const [index, original] of steps.entries()) {
    const aliased = side === 'built' ? aliasStep(gate, fixture, original, steps, index) : undefined;
    const step = aliased?.step ?? original;
    if (aliased) for (const id of aliased.ids) if (!aliases.includes(id)) aliases.push(id);
    const hint = containerHints?.get(JSON.stringify(steps.slice(0, index)));
    const config = hint && hooks.containers[side].find(({ key }) => key === hint);
    const scope = config ? containerScope(page, config) : (await selectContainer(page, gate, side))?.scope ?? page.locator('body');
    const group = step.group && byName(scope, step.group).nth(step.group.occurrence ?? 0);
    // A gate may find a control another way where its name depends on the screen width (a name cut to fit, marks that join when the
    // bar is narrow): the same hook runs on both sides, so both press the same thing. It returns a locator, or nothing to keep the name.
    const item = (!group && await hooks.resolveStep?.(page, side, fixture, step, scope)) || byName(group || scope, step).nth(step.occurrence ?? 0);
    try {
      if (side === 'proto' && step.action === 'observe') {
        if (!await item.count()) throw new Error('Prototype role and name did not match');
      } else if (side === 'built' && !group) {
        await item.waitFor({ state: 'visible', timeout });
      }
      if (step.action === 'observe') {
        if (await item.isEnabled() && await item.isEditable().catch((error) => {
          if (pageLost(error)) throw error;
          return true;
        })) throw new Error('Control is actionable');
      } else if (step.action === 'fill') {
        // The same box is used for both steps: a box whose own label follows what is typed (the SQL port box says "Found 1655" only while it holds 1655) is not found by its old name after typing.
        const box = await item.elementHandle({ timeout });
        await box.fill(step.value, { timeout });
        // A person leaves the box after typing, so the change is committed (fill alone only fires input).
        await box.dispatchEvent('change', undefined, { timeout });
      } else if (step.action === 'select') {
        await item.waitFor({ state: 'attached', timeout });
        const optionIndex = await item.evaluate((option) => option.index, undefined, { timeout });
        await group.selectOption({ index: optionIndex }, { timeout });
      } else if (!await hooks.click?.(page, side, fixture, step, item)) {
        if (side === 'proto') {
          const clicked = await item.evaluateAll(([node]) => {
            if (!node?.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) || node.matches(':disabled')) return false;
            node.click();
            return true;
          });
          if (!clicked) throw new Error('Prototype role and name did not match a clickable control');
        } else await item.click({ timeout });
      }
      await hooks.settle?.(page, side, step);
    } catch (error) {
      if (pageLost(error)) throw error;
      return {
        unreproducible, aliases,
        missing: index + 1,
        message: 'MISSING at step ' + (index + 1) + ': ' + step.role + ' "' + step.name + '"',
        reason: entryFailureText(error, 'the step failed without a message')
      };
    }
  }
  return { unreproducible, aliases };
}

export function editable(control) {
  return inputRoles.has(control.role) && !control.disabled && !control.readonly;
}

/** Waits until the built page has no request in flight for `quietMs` in a row (at most `limitMs`): an event-driven settle in place of a fixed sleep. */
export async function waitQuiet(page, quietMs = 120, limitMs = 5000) {
  const started = Date.now();
  let since = Date.now();
  while (Date.now() - started < limitMs) {
    if ((page.__inflight?.size ?? 0) > 0) since = Date.now();
    else if (Date.now() - since >= quietMs) return;
    await page.waitForTimeout(25);
  }
}

export function watchBuilt(page) {
  const errors = [];
  const inflight = new Set();
  page.__inflight = inflight;
  page.on('request', (request) => inflight.add(request));
  page.on('requestfinished', (request) => inflight.delete(request));
  const requests = [];
  const requestInfo = (request) => {
    const url = new URL(request.url());
    return { method: request.method(), url: url.origin + url.pathname };
  };
  page.on('pageerror', (error) => errors.push(error.message));
  // A failed resource is reported with its URL by the request list below; the console line has no URL. The silent telemetry POST is not the screen.
  page.on('console', (message) => { if (message.type() === 'error' && !/^Failed to load resource/.test(message.text())) errors.push(message.text()); });
  // A request cut off by the page moving on (ERR_ABORTED) or by the PC's network adapter changing (ERR_NETWORK_CHANGED) says nothing about the app.
  page.on('requestfailed', (request) => {
    inflight.delete(request);
    const error = request.failure()?.errorText;
    if (/ERR_ABORTED|ERR_NETWORK_CHANGED/.test(String(error))) return;
    requests.push({ ...requestInfo(request), error });
  });
  page.on('response', (response) => {
    // A refusal the fixture itself stages (a wrong password) carries x-fidelity-expected: the app is meant to answer it, so it is not a failed request.
    if (response.status() >= 400 && !response.headers()['x-fidelity-expected'] && new URL(response.url()).pathname !== '/api/client-log') requests.push({ ...requestInfo(response.request()), status: response.status() });
  });
  return { errors, requests };
}
