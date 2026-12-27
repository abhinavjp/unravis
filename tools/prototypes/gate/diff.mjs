import { digest } from './runtime.mjs';

const candidates = 'button,a[href],summary,input:not([type=hidden]),select,option,textarea,[contenteditable]:not([contenteditable=false]),[role]';
const roles = new Set(['button', 'link', 'summary', 'tab', 'checkbox', 'radio', 'option', 'textbox', 'searchbox',
  'spinbutton', 'combobox', 'listbox', 'switch', 'menuitem', 'menuitemcheckbox', 'menuitemradio', 'slider']);
const marker = 'data-fidelity-gate-inspection';
const sessions = new WeakMap();

function measure(scope, config) {
  const clean = (value) => String(value ?? '').replace(/\s+/gu, ' ').trim();
  const visible = (node) => {
    if (!node.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return false;
    const rect = node.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  };
  const shown = (selector) => selector ? Array.from(scope.querySelectorAll(selector)).filter(visible) : [];
  const box = (node) => {
    if (!node) return null;
    const { x, y, width, height } = node.getBoundingClientRect();
    return { x, y, width, height };
  };
  const mask = (value, node) => config.dataSelectors && node.closest(config.dataSelectors) &&
    scope.contains(node.closest(config.dataSelectors)) ? value.replace(/\d+/gu, '#') : value;
  const lines = [];
  const rawLines = [];
  const crawlLines = [];
  let line = '';
  let raw = '';
  let crawlLine = '';
  const textBoxes = [];
  const flush = () => {
    if (clean(line)) lines.push(clean(line));
    if (clean(raw)) rawLines.push(clean(raw));
    if (clean(crawlLine)) crawlLines.push(clean(crawlLine));
    line = '';
    raw = '';
    crawlLine = '';
  };
  function visit(node) {
    if (node.nodeType === Node.TEXT_NODE) {
      // A textarea keeps its text as a child in one page and as a value in the other. Its value is compared as a field instead.
      if (node.parentElement?.tagName === 'TEXTAREA') return;
      if (node.nodeValue.trim()) {
        const range = document.createRange();
        range.selectNodeContents(node);
        for (const rect of range.getClientRects()) {
          if (textBoxes.length >= 4000) break;
          if (rect.width > 0 && rect.height > 0) textBoxes.push([Math.floor(rect.x), Math.floor(rect.y), Math.ceil(rect.width) + 1, Math.ceil(rect.height) + 1]);
        }
      }
      const value = mask(node.nodeValue, node.parentElement);
      const editableText = node.parentElement.isContentEditable;
      if (getComputedStyle(node.parentElement).whiteSpace.startsWith('pre')) {
        const original = node.nodeValue.split('\n');
        value.split('\n').forEach((part, index) => {
          if (index) flush();
          line += part;
          raw += original[index];
          if (!editableText) crawlLine += part;
        });
      } else {
        line += value;
        raw += node.nodeValue;
        if (!editableText) crawlLine += value;
      }
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE || node.matches('script,style,template,svg,select')) return;
    if (node.matches('br')) { flush(); return; }
    const css = getComputedStyle(node);
    if (css.display !== 'contents' && !visible(node)) return;
    if (css.display === 'contents' && (css.visibility !== 'visible' || css.opacity === '0')) return;
    if (css.clipPath === 'inset(50%)' || (css.clip !== 'auto' && node.offsetWidth <= 1 && node.offsetHeight <= 1)) return;
    const block = !css.display.startsWith('inline') && css.display !== 'contents';
    if (block) flush();
    const children = node.matches('details:not([open])') ? [node.querySelector(':scope > summary')].filter(Boolean) : node.childNodes;
    for (const child of children) visit(child);
    if (block) flush();
  }
  visit(scope);
  flush();
  const elements = [...scope.querySelectorAll(config.candidates)].filter((node) => {
    if (node.tagName !== 'OPTION') return visible(node);
    return !node.hidden && !node.closest('[hidden]') && !!node.closest('select') && visible(node.closest('select'));
  });
  scope.setAttribute(config.marker, 'scope');
  const indexes = new Map(elements.map((node, index) => [node, index]));
  const controls = elements.map((node, index) => {
    node.setAttribute(config.marker, String(index));
    const tag = node.tagName;
    const details = tag === 'SUMMARY' && node.parentElement.matches('details') ? node.parentElement : null;
    const field = ['INPUT', 'SELECT', 'TEXTAREA'].includes(tag) || node.isContentEditable;
    const type = tag === 'INPUT' ? node.type : tag.toLowerCase();
    return {
      index, tag, type, field,
      fallback: clean(node.getAttribute('aria-label') ||
        Array.from(node.labels ?? [], (label) => label.innerText).join(' ') ||
        (field ? node.getAttribute('title') ?? node.getAttribute('placeholder') : node.innerText)),
      explicitRole: node.getAttribute('role'),
      dataText: (config.dataSelectors && node.matches(config.dataSelectors) ? [node] : config.dataSelectors ? [...node.querySelectorAll(config.dataSelectors)].filter(visible) : [])
        .map((data) => clean(data.innerText)).filter((text) => /\d/u.test(text)),
      action: node.getAttribute('data-act'),
      scriptKey: node.id || null,
      select: indexes.get(node.closest('select')),
      disabled: node.matches(':disabled') || !!node.closest('[aria-disabled=true]'),
      expanded: details ? details.open : node.hasAttribute('aria-expanded') ? node.getAttribute('aria-expanded') === 'true' : null,
      checked: 'checked' in node ? (node.indeterminate ? 'mixed' : node.checked) : node.getAttribute('aria-checked'),
      selected: tag === 'OPTION' ? node.selected : node.getAttribute('aria-selected'),
      required: !!node.required || node.getAttribute('aria-required') === 'true',
      readonly: !!node.readOnly || node.getAttribute('aria-readonly') === 'true',
      invalid: node.getAttribute('aria-invalid'),
      placeholder: node.getAttribute('placeholder') ?? '',
      value: field && !['checkbox', 'radio'].includes(type) ? node.value ?? node.innerText : undefined
    };
  });
  const scrolls = (config.crawl ? [] : shown('*')).filter((node) => {
    const css = getComputedStyle(node);
    return /auto|scroll/.test(css.overflowY) && node.scrollHeight > node.clientHeight + 1 ||
      /auto|scroll/.test(css.overflowX) && node.scrollWidth > node.clientWidth + 1;
  });
  const action = !config.crawl && shown(config.actionRow)[0];
  let actionVisible;
  if (!config.crawl && innerWidth === 390) {
    const positions = [...new Set([document.scrollingElement, scope, ...scrolls])].filter(Boolean)
      .map((node) => ({ node, top: node.scrollTop, left: node.scrollLeft }));
    try {
      for (const { node } of positions) node.scrollTo({ top: 0, left: 0, behavior: 'instant' });
      actionVisible = action ? [action, ...Array.from(action.querySelectorAll('button,[role=button]')).filter(visible)].every((node) => {
        const { top, bottom, left, right } = node.getBoundingClientRect();
        return top >= -1 && left >= -1 && bottom <= innerHeight + 1 && right <= innerWidth + 1 &&
          scrolls.filter((scroll) => scroll.contains(node)).every((scroll) => {
            const region = scroll.getBoundingClientRect();
            return top >= region.top - 1 && bottom <= region.bottom + 1 && left >= region.left - 1 && right <= region.right + 1;
          });
      }) : null;
    } finally {
      for (const { node, top, left } of positions) node.scrollTo({ top, left, behavior: 'instant' });
    }
  }
  const headings = shown('h1,h2,h3,h4,h5,h6,[role=heading]').map((node) => ({
    text: clean(mask(node.innerText, node)), level: Number(node.getAttribute('aria-level') || node.tagName[1] || 2)
  }));
  const screen = shown(config.screenTitle)[0];
  const modal = scope.closest('dialog[open],[role=dialog],[aria-modal=true]');
  const type = scope.closest('[popover],[role=tooltip]') ? 'popover' :
    modal ? (modal.matches(config.drawer || ':not(*)') ? 'drawer' : 'dialog') :
      scope.closest(config.drawer || ':not(*)') ? 'drawer' : 'page';
  // Computed style and size of every classed element, keyed by tag, id, classes and occurrence, so the same element can be compared on both sides.
  const styles = [];
  if (!config.crawl) {
    const props = ['display', 'flexDirection', 'flexWrap', 'justifyContent', 'alignItems', 'gap', 'paddingTop', 'paddingRight', 'paddingBottom',
      'paddingLeft', 'marginTop', 'marginBottom', 'fontSize', 'fontWeight', 'lineHeight', 'color', 'backgroundColor', 'borderTopWidth',
      'borderTopColor', 'borderRadius', 'textAlign', 'textTransform', 'letterSpacing', 'maxWidth', 'overflowY'];
    const counts = new Map();
    // A container that is one element with nothing classed inside it (a single sentence) asks for its own look to be read (`own`):
    // it is keyed 'container' on both sides, whatever its classes, because it is the same element by definition. Its look is its
    // text, its box and its height. Where it stands among its neighbours (its margins and its width, which is the column's) is not
    // read: a container's surroundings are never part of a comparison.
    // An element without a class inside it (a wrapping span) is not read by the walk below, so it could carry another look than
    // the container's and pass. The container's entry therefore also says which elements are inside it (`inside`) and how each
    // run of its text is drawn (`text`): a wrapper on one side only, or text drawn another way, is a difference of the container.
    // `visible` is the browser's "is it there" (not display:none, not visibility:hidden, opacity not 0) and a size. That is not
    // "can it be read": a display:contents element has no box, so `visible` never passes it although its text is drawn, and a
    // sentence at opacity .01, cut away by an element around it or moved off the page passes it. So the own look judges for itself
    // what is drawn: `inside` also lists the display:contents elements, the look of every run of text says how faint it is, and a
    // run the text lines count but nobody can see says so ("not drawn"), which the other side does not say.
    if (config.own) {
      const css = getComputedStyle(scope);
      const entry = { key: 'container', size: [0, Math.round(scope.getBoundingClientRect().height)] };
      for (const prop of props) if (!/^margin|^maxWidth$/u.test(prop)) entry[prop] = css[prop];
      const boxless = (node) => getComputedStyle(node).display === 'contents';
      const cutAway = (node, at) => at.clipPath === 'inset(50%)' || (at.clip !== 'auto' && node.offsetWidth <= 1 && node.offsetHeight <= 1);
      // What the text walk above (`visit`) takes as on the page, from an element up to the container: the same rule, so the own look
      // reads the text the lines hold.
      const counted = (from) => {
        for (let node = from; node && node !== scope; node = node.parentElement) {
          const at = getComputedStyle(node);
          if (at.display === 'contents' ? at.visibility !== 'visible' || at.opacity === '0' : !visible(node)) return false;
          if (cutAway(node, at)) return false;
          if (node.parentElement?.matches('details:not([open])') && !node.matches('summary')) return false;
        }
        return true;
      };
      const there = (node) => node === scope || visible(node) || boxless(node) && counted(node);
      const topLayer = (node) => { try { return node.matches(':modal, :popover-open'); } catch { return false; } };
      // Whether a run of text is drawn where a person can see it: { opacity, clips } when it is, { not: why } when it is not.
      // Opacity is the product of every box around it. A box that hides its overflow cuts what stands outside it (a box that
      // scrolls does not: the text can be reached); an absolute box is cut by its positioned ancestors only, a fixed one by none,
      // and nothing in the document fades or cuts a window in the top layer (a modal dialog).
      const drawn = (text) => {
        const parent = text.parentElement;
        if (getComputedStyle(parent).visibility !== 'visible') return { not: 'visibility' };
        let opacity = 1;
        let free = '';
        const edges = [];
        const clips = [];
        for (let node = parent; node; node = node.parentElement) {
          const at = getComputedStyle(node);
          if (at.display === 'none') return { not: 'display' };
          if (at.display === 'contents') continue;
          if (free === 'absolute' && at.position !== 'static') free = '';
          if (cutAway(node, at)) return { not: 'clipped' };
          opacity *= Number(at.opacity);
          if (!free) {
            const rect = node.getBoundingClientRect();
            const hides = (value) => value === 'hidden' || value === 'clip';
            if (hides(at.overflowX)) edges.push({ left: rect.left, right: rect.right });
            if (hides(at.overflowY)) edges.push({ top: rect.top, bottom: rect.bottom });
          }
          if (at.clipPath !== 'none' && (node === scope || scope.contains(node))) clips.push(at.clipPath);
          if (topLayer(node)) break;
          if (at.position === 'fixed') free = 'fixed';
          else if (at.position === 'absolute' && !free) free = 'absolute';
        }
        const range = document.createRange();
        range.selectNodeContents(text);
        let all = 0;
        let kept = 0;
        for (const rect of range.getClientRects()) {
          let { left, top, right, bottom } = rect;
          if (right - left <= 0 || bottom - top <= 0) continue;
          all += (right - left) * (bottom - top);
          // Nothing left of or above the page can be scrolled to.
          left = Math.max(left, -scrollX);
          top = Math.max(top, -scrollY);
          for (const edge of edges) {
            if ('left' in edge) { left = Math.max(left, edge.left); right = Math.min(right, edge.right); }
            else { top = Math.max(top, edge.top); bottom = Math.min(bottom, edge.bottom); }
          }
          if (right > left && bottom > top) kept += (right - left) * (bottom - top);
        }
        // Under one square pixel is no size (a font of half a pixel); less than half of it left is cut away.
        if (all < 1) return { not: 'no size' };
        if (kept < all / 2) return { not: 'clipped' };
        if (!(opacity > 0)) return { not: 'opacity' };
        return { opacity: Math.round(opacity * 1000) / 1000, clips };
      };
      entry.inside = [...scope.querySelectorAll('*')].filter((node) => visible(node) || boxless(node) && counted(node)).map((node) => node.tagName.toLowerCase()).join(' ');
      const looks = [];
      const walker = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT);
      for (let text = walker.nextNode(); text; text = walker.nextNode()) {
        const parent = text.parentElement;
        if (!text.nodeValue.trim() || !parent || !there(parent)) continue;
        const at = getComputedStyle(parent);
        const how = drawn(text);
        // A box of its own is what an element inside the container adds; the container's is read above, and an element without a box has none.
        const boxed = parent !== scope && at.display !== 'contents';
        const look = how.not ? 'not drawn (' + how.not + ')' :
          ['fontSize', 'fontWeight', 'fontStyle', 'lineHeight', 'color', 'backgroundColor', 'letterSpacing', 'textTransform', 'textDecorationLine', 'paddingTop', 'paddingBottom', 'borderTopWidth', 'verticalAlign']
            .map((prop) => (!boxed && /^padding|^border|^background|^vertical/u.test(prop) ? '' : at[prop])).join(';') +
          ';opacity ' + how.opacity + (how.clips.length ? ';clip ' + how.clips.join(' ') : '');
        if (!looks.includes(look)) looks.push(look);
      }
      entry.text = looks.join(' | ');
      styles.push(entry);
    }
    for (const node of scope.querySelectorAll('*')) {
      if (node.closest('svg') || node.matches('option,script,style') || !visible(node)) continue;
      const ignored = new Set(config.ignoreClasses ?? []);
      const classes = [...node.classList].filter((name) => !/^svelte-/u.test(name) && !ignored.has(name)).sort().join('.');
      if (!classes && !node.id) continue;
      const base = node.tagName.toLowerCase() + (node.id && !classes ? '#' + node.id : '') + (classes ? '.' + classes : '');
      const n = counts.get(base) ?? 0;
      counts.set(base, n + 1);
      const css = getComputedStyle(node);
      const rect = node.getBoundingClientRect();
      const entry = { key: base + '[' + n + ']', size: [Math.round(rect.width), Math.round(rect.height)] };
      for (const prop of props) entry[prop] = css[prop];
      styles.push(entry);
    }
  }
  return {
    styles,
    title: clean(screen?.innerText) || headings[0]?.text || config.title || document.title,
    screen: config.key, headings, lines, rawLines, crawlLines, type, scrollAreas: scrolls.length,
    actionVisible, textBoxes,
    // Things that sit over the screen, not in it (a sticky footer, an open modal): the picture check hides them on both sides.
    covers: config.covers ? Array.from(document.querySelectorAll(config.covers)).filter(visible).map(box) : [],
    controls, regions: config.crawl ? {} : Object.fromEntries(Object.entries(config.regions ?? {}).map(([key, selector]) => [key, box(shown(selector)[0])]))
  };
}

async function controlTree(session) {
  // Inspect just this subtree so Chromium does not copy the prototype's
  // embedded fonts and scripts with every path.
  const { result: { objectId } } = await session.send('Runtime.evaluate', {
    expression: 'document.querySelector(' + JSON.stringify('[' + marker + '="scope"]') + ')'
  });
  if (!objectId) return null;
  try {
    const { node } = await session.send('DOM.describeNode', { objectId, depth: -1 });
    return node;
  } finally {
    await session.send('Runtime.releaseObject', { objectId });
  }
}

function accessibleNodes(tree, scope) {
  const nodes = new Map(tree.nodes.filter((node) => !node.ignored).map((node) => [node.backendDOMNodeId, node]));
  const result = new Map();
  const queue = scope?.children ? [...scope.children] : [];
  for (const { attributes, backendNodeId, children } of queue) {
    if (children) queue.push(...children);
    for (let index = 0; index < (attributes?.length ?? 0); index += 2) {
      if (attributes[index] === marker) result.set(Number(attributes[index + 1]), nodes.get(backendNodeId));
    }
  }
  return result;
}

export async function inspect(page, config) {
  const matches = page.locator(config.selector).filter({ visible: true });
  const container = config.last ? matches.last() : matches.first();
  if (!await container.count()) return null;
  // A one-shot flash or fade must not decide a measured colour: both sides are read with motion off.
  await page.evaluate(() => { if (document.adoptedStyleSheets.some((sheet) => sheet.__gateNoMotion)) return; const sheet = new CSSStyleSheet(); sheet.__gateNoMotion = true; sheet.replaceSync('*, *::before, *::after { animation: none !important; transition: none !important; }'); document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]; });
  let session = sessions.get(page);
  if (!session) {
    session = await page.context().newCDPSession(page);
    sessions.set(page, session);
  }
  const measured = await container.evaluate(measure, { ...config, candidates, marker });
  let accessibility;
  try {
    const [tree, scope] = await Promise.all([
      session.send('Accessibility.getFullAXTree'),
      controlTree(session)
    ]);
    if (!scope) return null;
    accessibility = accessibleNodes(tree, scope);
  } finally {
    await page.evaluate((name) => document.querySelectorAll('[' + name + ']').forEach((node) => node.removeAttribute(name)), marker);
  }
  const controls = measured.controls.flatMap((control) => {
    const node = accessibility.get(control.index);
    const role = control.tag === 'SUMMARY' ? 'summary' : control.tag === 'OPTION' ? 'option' :
      node?.role?.value ?? control.explicitRole ?? (control.type === 'password' ? 'textbox' : null);
    const name = (node?.name?.value || control.fallback).replace(/\s+/gu, ' ').trim();
    const structuralName = control.dataText.reduce((label, data) => label.replaceAll(data, data.replace(/\d+/gu, '#')), name);
    return roles.has(role) ? [{ ...control, role, name, structuralName }] : [];
  });
  const byIndex = new Map(controls.map((control) => [control.index, control]));
  const seen = new Map();
  for (const control of controls) {
    const parent = control.role === 'option' && byIndex.get(control.select);
    const group = parent ? { role: parent.role, name: parent.name, occurrence: parent.occurrence } : undefined;
    const key = JSON.stringify([control.role, control.name, group]);
    control.occurrence = seen.get(key) ?? 0;
    seen.set(key, control.occurrence + 1);
    control.group = group;
  }
  const fields = controls.filter((control) => control.field).map((control) => ({
    label: control.name, type: control.type, required: control.required, readonly: control.readonly,
    placeholder: control.placeholder, invalid: control.invalid === 'true' ? 'true' : null,
    ...(control.tag === 'TEXTAREA' ? { value: control.value } : {}),
    options: control.tag === 'SELECT'
      ? controls.filter((option) => option.select === control.index && option.role === 'option')
        .map(({ name, disabled, selected }) => ({ name, disabled, selected })) : undefined
  }));
  return { ...measured, controls, fields };
}

const structure = ({ role, name, disabled, expanded, checked, selected }) => ({ role, name, disabled, expanded, checked, selected });
export function signature(screen) {
  const textHash = digest(screen.rawLines ?? screen.lines);
  const stateHash = structuralSignature(screen, { crawl: true });
  return {
    screen: screen.screen, title: screen.title, headings: screen.headings, textHash, stateHash,
    controls: screen.controls.map(({ role, name }) => role + ': ' + name).sort(),
    fields: screen.fields.map(({ label }) => label)
  };
}

export function structuralSignature(screen, { crawl = false } = {}) {
  if (!screen) return null;
  const controls = screen.controls.map((control) => {
    const entry = structure(control);
    if (!crawl) return entry;
    // A field value alone does not change the set of transitions on a screen.
    const { checked, selected, ...shape } = entry;
    return { ...shape, name: control.structuralName ?? control.name };
  });
  if (!crawl) return digest([screen.screen, screen.type, screen.headings, controls, screen.fields,
    screen.lines, screen.scrollAreas, screen.actionVisible]);
  const fields = screen.fields.map((field) => {
    const options = field.options?.map(({ selected, ...option }) => option);
    return { ...field, options };
  });
  return digest([screen.screen, screen.type, screen.headings, controls, fields, screen.crawlLines ?? screen.lines]);
}

export function structuralDiff(proto, built) {
  if (!proto || !built) return [{ kind: 'container', proto: proto?.type ?? null, built: built?.type ?? null, severity: 'FAIL' }];
  const differences = [];
  const compare = (kind, a, b, severity = 'FAIL') => {
    if (JSON.stringify(a) !== JSON.stringify(b)) differences.push({ kind, proto: a ?? null, built: b ?? null, severity });
  };
  compare('container type', proto.type, built.type);
  compare('headings in order', proto.headings, built.headings);
  compare('controls in order', proto.controls.map(structure), built.controls.map(structure));
  compare('details and summaries', proto.controls.filter(({ role }) => role === 'summary').map(structure),
    built.controls.filter(({ role }) => role === 'summary').map(structure));
  compare('form fields', proto.fields, built.fields);
  compare('visible text lines', proto.lines, built.lines);
  compare('nested scroll areas', proto.scrollAreas, built.scrollAreas);
  compare('action row visible at 390', proto.actionVisible, built.actionVisible);
  differences.push(...styleDiffs(proto.styles ?? [], built.styles ?? []));
  for (const region of new Set([...Object.keys(proto.regions), ...Object.keys(built.regions)])) {
    compare(region + ' bounding box', proto.regions[region], built.regions[region], 'INFO');
  }
  return differences;
}

// Same element (tag, id, classes, occurrence) on both sides: its computed style and size must match. Elements only one side has are information.
function styleDiffs(protoStyles, builtStyles) {
  const builtByKey = new Map(builtStyles.map((entry) => [entry.key, entry]));
  const found = [];
  const onlyProto = [];
  for (const a of protoStyles) {
    const b = builtByKey.get(a.key);
    if (!b) { onlyProto.push(a.key); continue; }
    builtByKey.delete(a.key);
    for (const prop of Object.keys(a)) {
      if (prop === 'key' || prop === 'size') continue;
      if (a[prop] !== b[prop]) found.push({ element: a.key, property: prop, proto: a[prop], built: b[prop] });
    }
    if (Math.abs(a.size[0] - b.size[0]) > 3 || Math.abs(a.size[1] - b.size[1]) > 3) {
      found.push({ element: a.key, property: 'size', proto: a.size.join('x'), built: b.size.join('x') });
    }
  }
  const out = [];
  if (found.length) out.push({ kind: 'element styles (' + found.length + ')', proto: found.slice(0, 60).map(({ element, property, proto }) => element + ' ' + property + ': ' + proto),
    built: found.slice(0, 60).map(({ element, property, built }) => element + ' ' + property + ': ' + built), severity: 'FAIL' });
  if (onlyProto.length) out.push({ kind: 'classed elements only in the prototype', proto: onlyProto.slice(0, 40), built: null, severity: 'INFO' });
  if (builtByKey.size) out.push({ kind: 'classed elements only in the built screen', proto: null, built: [...builtByKey.keys()].slice(0, 40), severity: 'INFO' });
  return out;
}
