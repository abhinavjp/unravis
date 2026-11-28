'use strict';
// Appearance config: five choices (style, palette, font, density, mode) saved as one JSON in localStorage.
// THEMES (options, labels, defaults) is generated from tokens/tokens.json, so a new option shows up here by itself.
const Appearance = (() => {
  const KEY = 'rm-appearance';
  const GROUPS = [['mode', 'Light or dark'], ['style', 'Style'], ['palette', 'Status colours'], ['font', 'Fonts'], ['density', 'Row spacing']];
  const root = document.documentElement;
  const defaults = () => Object.fromEntries(GROUPS.map(([g]) => [g, THEMES[g].default]));
  const valid = (g, v) => THEMES[g].options.some((o) => o.id === v);
  let cfg = defaults();
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) || '{}');
    for (const [g] of GROUPS) if (valid(g, saved[g])) cfg[g] = saved[g];
  } catch (e) { /* private mode or bad JSON: keep defaults */ }
  const apply = () => { for (const [g] of GROUPS) root.dataset[g] = cfg[g]; };
  const save = () => { try { localStorage.setItem(KEY, JSON.stringify(cfg)); } catch (e) { /* not saved */ } };
  apply();

  const preview = (g, o) => {
    if (g === 'style') return `<span class="pv pv-style" data-style="${o.id}"><i></i><i></i></span>`;
    if (g === 'palette') return `<span class="pv pv-pal" data-palette="${o.id}"><i class="a"></i><i class="b"></i><i class="c"></i><i class="d"></i></span>`;
    if (g === 'font') return `<span class="pv pv-font" data-font="${o.id}">Aa</span>`;
    if (g === 'density') return `<span class="pv pv-dens" data-density="${o.id}"><i></i><i></i><i></i></span>`;
    return `<span class="pv pv-mode">${ico(o.id === 'dark' ? 'moon' : o.id === 'light' ? 'sun' : 'auto')}</span>`;
  };
  const optHtml = (g, o) => `<button type="button" class="ap-o" role="radio" aria-checked="${cfg[g] === o.id}" data-g="${g}" data-o="${o.id}">${preview(g, o)}<span class="ap-t">${esc(o.label)}${o.hint ? `<small>${esc(o.hint)}</small>` : ''}</span></button>`;
  const buttonLabel = () => 'Appearance: ' + THEMES.style.options.find((o) => o.id === cfg.style).label;

  function html(open) {
    return `<button type="button" class="btn-q" id="apb" aria-haspopup="dialog" aria-expanded="${open}" aria-label="${esc(buttonLabel())}">${ico('palette')}<span class="hide-s">Appearance</span></button>
    <div class="menu right ap" ${open ? '' : 'hidden'} role="dialog" aria-label="Appearance">
      <div class="ap-h"><div><b>Appearance</b><span class="sub">Choose how Homestretch looks on this PC.</span></div>
        <button type="button" class="btn ghost icon sm" id="appearance-close" aria-label="Close appearance">${ico('x')}</button></div>
      ${GROUPS.map(([g, t]) => `<div class="ap-g" role="radiogroup" aria-label="${t}"><div class="ap-l">${t}</div><div class="ap-opts ap-${g}">${THEMES[g].options.map((o) => optHtml(g, o)).join('')}</div></div>`).join('')}
      <div class="ap-f"><button type="button" class="btn sm" data-ap="copy">${ico('copy')}Copy settings</button><button type="button" class="btn sm ghost" data-ap="reset">Reset to default</button></div>
    </div>`;
  }

  function bind(host, cb) {
    const trigger = $('#apb', host), options = $$('.ap-o', host);
    const toggle = (e) => { e.stopPropagation(); cb.toggle(); };
    trigger.onclick = toggle;
    $('#appearance-close', host).onclick = toggle;
    $('.ap', host).onkeydown = (e) => { if (e.key === 'Escape') toggle(e); };
    const update = () => {
      apply(); save();
      trigger.setAttribute('aria-label', buttonLabel());
      for (const b of options) b.setAttribute('aria-checked', String(cfg[b.dataset.g] === b.dataset.o));
    };
    options.forEach((b) => { b.onclick = () => { cfg[b.dataset.g] = b.dataset.o; update(); }; });
    $('[data-ap=reset]', host).onclick = () => { cfg = defaults(); update(); };
    $('[data-ap=copy]', host).onclick = (e) => {
      e.stopPropagation();
      const text = JSON.stringify(cfg, null, 2);
      const done = () => cb.toast('Appearance settings copied');
      if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, done); else done();
    };
  }
  return { html, bind, get config() { return { ...cfg }; } };
})();
