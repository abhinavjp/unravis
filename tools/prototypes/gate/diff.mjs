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
  let line = '';
  let raw = '';
  const flush = () => {
    if (clean(line)) lines.push(clean(line));
    if (clean(raw)) rawLines.push(clean(raw));
    line = '';
    raw = '';
  };
  function visit(node) {
    if (node.nodeType === Node.TEXT_NODE) {
      const value = mask(node.nodeValue, node.parentElement);
      if (getComputedStyle(node.parentElement).whiteSpace.startsWith('pre')) {
        const original = node.nodeValue.split('\n');
        value.split('\n').forEach((part, index) => {
          if (index) flush();
          line += part;
          raw += original[index];
        });
      } else {
        line += value;
        raw += node.nodeValue;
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
  const scrolls = shown('*').filter((node) => {
    const css = getComputedStyle(node);
    return /auto|scroll/.test(css.overflowY) && node.scrollHeight > node.clientHeight + 1 ||
      /auto|scroll/.test(css.overflowX) && node.scrollWidth > node.clientWidth + 1;
  });
  const action = shown(config.actionRow)[0];
  let actionVisible;
  if (innerWidth === 390) {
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
  return {
    title: clean(screen?.innerText) || headings[0]?.text || config.title || document.title,
    screen: config.key, headings, lines, rawLines, type, scrollAreas: scrolls.length,
    actionVisible,
    controls, regions: Object.fromEntries(Object.entries(config.regions ?? {}).map(([key, selector]) => [key, box(shown(selector)[0])]))
  };
}

function accessibleNodes(tree, snapshot) {
  const nodes = new Map(tree.nodes.filter((node) => !node.ignored).map((node) => [node.backendDOMNodeId, node]));
  const { strings } = snapshot;
  const result = new Map();
  for (const { nodes: { attributes, backendNodeId } } of snapshot.documents) {
    attributes.forEach((pairs, index) => {
      for (let offset = 0; offset < pairs.length; offset += 2) {
        if (strings[pairs[offset]] === marker) result.set(Number(strings[pairs[offset + 1]]), nodes.get(backendNodeId[index]));
      }
    });
  }
  return result;
}

export async function inspect(page, config) {
  const matches = page.locator(config.selector).filter({ visible: true });
  const container = config.last ? matches.last() : matches.first();
  if (!await container.count()) return null;
  let session = sessions.get(page);
  if (!session) {
    session = await page.context().newCDPSession(page);
    sessions.set(page, session);
  }
  const measured = await container.evaluate(measure, { ...config, candidates, marker });
  let accessibility;
  try {
    const [tree, snapshot] = await Promise.all([
      session.send('Accessibility.getFullAXTree'),
      session.send('DOMSnapshot.captureSnapshot', { computedStyles: [] })
    ]);
    accessibility = accessibleNodes(tree, snapshot);
  } finally {
    await page.evaluate((name) => document.querySelectorAll('[' + name + ']').forEach((node) => node.removeAttribute(name)), marker);
  }
  const controls = measured.controls.flatMap((control) => {
    const node = accessibility.get(control.index);
    const role = control.tag === 'SUMMARY' ? 'summary' : control.tag === 'OPTION' ? 'option' :
      node?.role?.value ?? control.explicitRole ?? (control.type === 'password' ? 'textbox' : null);
    const name = (node?.name?.value || control.fallback).replace(/\s+/gu, ' ').trim();
    return roles.has(role) ? [{ ...control, role, name }] : [];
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
    placeholder: control.placeholder, invalid: control.invalid,
    options: control.tag === 'SELECT'
      ? controls.filter((option) => option.select === control.index && option.role === 'option')
        .map(({ name, disabled, selected }) => ({ name, disabled, selected })) : undefined
  }));
  return { ...measured, controls, fields };
}

const structure = ({ role, name, disabled, expanded, checked, selected }) => ({ role, name, disabled, expanded, checked, selected });
export function signature(screen) {
  const controls = screen.controls.map((control) => [
    structure(control), control.value, control.group
  ]);
  const textHash = digest(screen.rawLines);
  const stateHash = digest([screen.screen, screen.title, screen.headings, controls, screen.fields, textHash]);
  return {
    screen: screen.screen, title: screen.title, headings: screen.headings, textHash, stateHash,
    controls: screen.controls.map(({ role, name }) => role + ': ' + name).sort(),
    fields: screen.fields.map(({ label }) => label)
  };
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
  for (const region of new Set([...Object.keys(proto.regions), ...Object.keys(built.regions)])) {
    compare(region + ' bounding box', proto.regions[region], built.regions[region], 'INFO');
  }
  return differences;
}
