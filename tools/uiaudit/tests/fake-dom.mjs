// A very small DOM built from fixture HTML, enough for lib/reach-checks.js pageFindings (tests only, no browser).
// It reads tags, attributes and text; it handles void tags and nesting; it does not do CSS or layout, so every element counts as visible.
const VOID = new Set(['meta', 'link', 'br', 'hr', 'img', 'input']);

function matchesSimple(el, sel) {
  sel = sel.trim();
  let m = /^\[([\w-]+)(\*?=)([^\]]+)\]$/.exec(sel);
  if (m) {
    const v = el.getAttribute(m[1]);
    if (v == null) return false;
    return m[2] === '*=' ? v.includes(m[3]) : v === m[3];
  }
  return el.tagName.toLowerCase() === sel.toLowerCase();
}

class Node_ {
  constructor(tag, attrs) {
    this.tagName = tag.toUpperCase();
    this.attrs = attrs;
    this.childNodes = [];
    this.parentElement = null;
    this.nodeType = 1;
  }
  getAttribute(n) { return Object.hasOwn(this.attrs, n) ? this.attrs[n] : null; }
  matches(sel) { return sel.split(',').some((s) => matchesSimple(this, s)); }
  get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
  get firstChild() { return this.childNodes[0] || null; }
  get previousElementSibling() {
    const sibs = this.parentElement ? this.parentElement.children : [];
    const i = sibs.indexOf(this);
    return i > 0 ? sibs[i - 1] : null;
  }
  contains(o) { for (let a = o; a; a = a.parentElement) if (a === this) return true; return false; }
  get textContent() { return this.childNodes.map((n) => (n.nodeType === 3 ? n.nodeValue : n.textContent)).join(''); }
  get innerText() { return this.textContent; }
  all() { return this.children.flatMap((c) => [c, ...c.all()]); }
}

export function parseHtml(html) {
  const root = new Node_('root', {});
  const stack = [root];
  const re = /<!--[\s\S]*?-->|<!doctype[^>]*>|<\/([a-zA-Z0-9]+)\s*>|<([a-zA-Z][a-zA-Z0-9]*)((?:\s+[^\s=>\/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?)*)\s*\/?>|([^<]+)/g;
  let m;
  while ((m = re.exec(html))) {
    const top = stack[stack.length - 1];
    if (m[4] !== undefined) { top.childNodes.push({ nodeType: 3, nodeValue: m[4].replace(/&amp;/g, '&') }); continue; }
    if (m[1]) { for (let i = stack.length - 1; i > 0; i--) if (stack[i].tagName === m[1].toUpperCase()) { stack.length = i; break; } continue; }
    if (m[2]) {
      const attrs = {};
      String(m[3] || '').replace(/([^\s=>\/]+)(?:\s*=\s*("([^"]*)"|'([^']*)'|[^\s>]+))?/g, (_, k, _v, dq, sq) => { attrs[k.toLowerCase()] = dq ?? sq ?? (_v || ''); return ''; });
      const el = new Node_(m[2], attrs);
      el.parentElement = top === root ? null : top;
      top.childNodes.push(el);
      if (!VOID.has(m[2].toLowerCase())) stack.push(el);
    }
  }
  const find = (tag) => root.all().find((e) => e.tagName === tag.toUpperCase());
  const body = find('body') || root;
  const doc = { body, getElementById: (id) => root.all().find((e) => e.attrs.id === id) || null };
  return { doc, elements: body.all(), byId: doc.getElementById };
}
