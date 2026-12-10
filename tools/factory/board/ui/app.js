// app.js: router, render loop, events. window.__render lets the store re-render after commit(event).
let ROUTE = { page: 'overview', id: null };
let CUR = null;
const TITLES = { overview: 'Overview', work: 'Work', decisions: 'Decisions', jobs: 'Jobs', evidence: 'Evidence', health: 'Health', efficiency: 'Efficiency', activity: 'Activity', approve: 'Approval' };
function parseHash() {
  const h = location.hash.replace(/^#\/?/, '');
  const [pq, q] = h.split('?');
  const parts = pq.split('/').filter(Boolean);
  const pv = new URLSearchParams(q || '').get('pv');
  PV = SCN.some((s) => s[0] === pv) ? pv : 'real';
  let page = parts[0] || 'overview';
  let bad = '';
  if (!TITLES[page]) { bad = `There is no page called "${parts[0]}".`; page = 'overview'; }
  else if (pv && !SCN.some((s) => s[0] === pv)) bad = `There is no preview state called "${pv}", so real data is shown.`;
  let id = null;
  try { id = parts[1] ? decodeURIComponent(parts.slice(1).join('/')) : null; } catch { id = null; bad = 'That address could not be read.'; }
  return { page, id, bad };
}
const PAGES = { overview: pageOverview, work: pageWork, decisions: pageDecisions, jobs: pageJobs, evidence: pageEvidence, health: pageHealth, efficiency: pageEfficiency, activity: pageActivity, approve: pageApprove };
function buildProto() {
  $('proto').innerHTML = `<summary><span>Preview a state</span><span class="cur" id="proto-cur"></span></summary><div class="pbody"><div class="chips" role="group" aria-label="Preview a state of the factory">${SCN.map(([k, l]) => `<button type="button" class="fchip" data-pv="${k}" aria-pressed="false">${esc(l)}</button>`).join('')}</div>
  <div class="pctl"><button type="button" class="btn" data-sim id="sim">Simulate the answer file arriving</button><button type="button" class="btn" data-reset>Reset prototype state</button><span class="small">Saved in this browser only. The real build writes <code>.forge/&lt;item&gt;/</code> files and the decision file.</span></div></div>`;
}
function updateProto(F) {
  document.querySelectorAll('#proto [data-pv]').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.pv === PV)));
  $('proto-cur').textContent = `showing: ${SCN.find((s) => s[0] === PV)[1]}`;
  const p = F.pendingRounds.find((r) => r.sample);
  const b = $('sim'); b.disabled = !p; b.title = p ? `Marks ${p.id} as answered, as if the answer file had appeared` : 'No sample round is waiting. Preview "Needs you" or "Claude asks" first.';
}
let lastFocusKey = null;
function render() {
  const route = ROUTE;
  const active = document.activeElement;
  lastFocusKey = active?.dataset?.fk ?? null;
  const F = model(PV);
  CUR = F;
  DIS = RAW_READY ? F.disconnected || F.loading : true;
  renderTop(F, route);
  if (!RAW_READY) $('ask').disabled = true;
  renderBanner(F); updateProto(F);
  const sy = window.scrollY;
  const wait = F.loading && ['decisions', 'jobs', 'evidence', 'efficiency', 'activity'].includes(route.page);
  const page = PV === 'real' && !RAW_READY ? LIVE_PAGES[route.page] ?? PAGES[route.page] : PAGES[route.page];
  $('main').innerHTML = noteHtml(route.page === 'approve' ? '' : badRoute(F, route)) + (wait ? `<h1 id="h1" tabindex="-1">${TITLES[route.page]}</h1><p class="empty">Loading…</p>` : page(F, route));
  $('main').setAttribute('aria-busy', String(!!F.loading));
  $('foot-line').innerHTML = 'Read-only board. Nothing is saved or sent; prototype drafts would be saved in this browser only.';
  $('foot-src').textContent = `Data: snapshot ${dayTime(S.capturedAt)}; evidence.json ${E.generatedAt ? dayTime(E.generatedAt) : 'n/a'}. Build ${B ? B.hash.slice(0, 12) : 'not built with build.mjs'}.`;
  document.title = `${TITLES[route.page]} . Factory control centre`;
  if (lastFocusKey) document.querySelector(`[data-fk="${CSS.escape(lastFocusKey)}"]`)?.focus({ preventScroll: true });
  renderPanel(F);
  window.scrollTo(0, sy);
}
// The item panel: a click on a board card opens the same detail the list shows, beside the board. Closing it puts back the scroll position and the focus on the card.
let PANEL = null, PANEL_Y = 0;
function setBackground(on) {
  const els = [$('main'), $('top'), $('chrome'), $('banner2'), document.querySelector('.foot-bar')].filter(Boolean);
  els.forEach((e) => { if (on) e.setAttribute('inert', ''); else e.removeAttribute('inert'); });
  document.documentElement.classList.toggle('panel-open', on);
}
function renderPanel(F) {
  const el = $('panel');
  if (PANEL && (!F.byId[PANEL] || ROUTE.page !== 'overview')) PANEL = null;
  if (!PANEL) { if (!el.hidden) { el.hidden = true; el.innerHTML = ''; } setBackground(false); return; }
  const keep = el.querySelector('.pscroll')?.scrollTop ?? 0;
  el.innerHTML = `<div class="pscrim" data-panel-close></div><div class="pbox" role="dialog" aria-modal="true" aria-labelledby="pane-h" data-testid="panel"><div class="ptop"><button type="button" class="btn" data-panel-close data-testid="panel-back" data-fk="panel-back">${icon('back', '', 14)}Back to the board</button><a class="slink" href="${H('work/' + PANEL)}" data-testid="panel-list">Open in the list</a></div><div class="pscroll" data-testid="pane">${itemPane(F, PANEL)}</div></div>`;
  el.hidden = false; setBackground(true);
  el.querySelector('.pscroll').scrollTop = keep;
}
function openPanel(id) {
  PANEL = id; PANEL_Y = window.scrollY;
  render();
  $('panel').querySelector('#pane-h')?.focus({ preventScroll: true });
  say('Details of ' + (CUR.byId[id]?.ktitle ?? id) + ' opened. Press Escape to go back to the board.');
}
function closePanel() {
  if (!PANEL) return;
  const id = PANEL; PANEL = null;
  render();
  window.scrollTo(0, PANEL_Y);
  const card = [...document.querySelectorAll('a.ci[data-item], a.fl[data-item]')].find((a) => a.dataset.item === id);
  card?.focus({ preventScroll: true });
}
window.__render = render;
let prevPage = null, prevId = null;
function onRoute() {
  ROUTE = parseHash();
  PANEL = null;
  $('menu').open = false; $('proto').open = false;
  if (dlg().open) { DLG = false; dlg().close(); }
  render();
  const samePage = prevPage === ROUTE.page && prevId === ROUTE.id;
  const itemChange = prevPage === ROUTE.page && prevId !== ROUTE.id && ['work', 'jobs', 'decisions'].includes(ROUTE.page);
  if (!samePage && prevPage !== null) {
    if (itemChange) {
      const pane = $('main').querySelector('#pane-h');
      if (pane) { if (window.innerWidth < 1000) pane.scrollIntoView({ block: 'start' }); pane.focus({ preventScroll: true }); }
    } else { window.scrollTo(0, 0); const h = $('main').querySelector('#h1'); if (h) h.focus({ preventScroll: true }); }
    $('live').textContent = `${TITLES[ROUTE.page]} page`;
  } else if (!samePage) window.scrollTo(0, 0);
  prevPage = ROUTE.page; prevId = ROUTE.id;
}
window.addEventListener('hashchange', onRoute);
const goPv = (pv) => { const p = location.hash.replace(/^#/, '').split('?')[0] || '/overview'; location.hash = `#${p}${pv !== 'real' ? '?pv=' + pv : ''}`; };
const say = (t) => { $('live').textContent = t; };
function sendReq(actId, prompt) {
  const a = ACT[actId];
  const rid = `req-${String(store.seq + 1).padStart(3, '0')}`;
  commit({ type: 'request', rid, kind: a.kind, title: a.title, prompt: prompt ?? a.prompt ?? a.cmds?.join('\n') });
  viewSaved(rid, a.kind);
}
document.addEventListener('submit', (e) => {
  const f = e.target;
  if (f.id === 'composer') {
    e.preventDefault();
    const text = $('cp-text').value.trim();
    if (!text) { $('cp-text').setAttribute('aria-invalid', 'true'); $('cp-err').hidden = false; $('cp-text').focus(); return; }
    const type = $('cp-type').value, about = CUR.byId[$('cp-about').value];
    const rid = `req-${String(store.seq + 1).padStart(3, '0')}`;
    commit({ type: 'request', rid, kind: 'ask', title: type === 'question' ? cut(text, 60) : `${$('cp-type').selectedOptions[0].text.split(' (')[0]}: ${cut(text, 50)}`, prompt: `${type}: ${text}\n${about ? itemLine(about) : 'About: the whole factory.'} ${TAIL}` });
    viewSaved(rid, 'ask');
  } else if (f.id === 'answer-form') {
    e.preventDefault();
    const r = CUR.rounds.find((x) => x.id === f.dataset.round);
    const picks = {};
    r.questions.forEach((q) => { const c = f.querySelector(`input[name="q-${CSS.escape(q.id)}"]:checked`); picks[q.id] = { id: c?.value ?? null, note: (f.querySelector(`textarea[name="note-${CSS.escape(q.id)}"]`)?.value ?? '').trim() }; });
    commit({ type: 'answer', round: r.id, picks });
    if (r.req) commit({ type: 'req-status', rid: r.req, status: 'done' });
    say(`Answer saved for ${r.id}. The desk row is gone.`);
  } else if (f.id === 'changes-form') {
    e.preventDefault();
    const v = $('changes-reason').value.trim();
    if (!v) { $('changes-reason').setAttribute('aria-invalid', 'true'); $('changes-err').hidden = false; $('changes-reason').focus(); return; }
    const rid = `req-${String(store.seq + 1).padStart(3, '0')}`;
    commit({ type: 'changes', item: f.dataset.item, reason: v });
    commit({ type: 'request', rid, kind: 'ask', title: `Changes to ${f.dataset.item}: ${cut(v, 50)}`, prompt: `Changes requested for ${f.dataset.item}: ${v}\n${TAIL}` });
    say('Changes requested. A request was created under Activity.');
  }
});
// Preview navigation is available, but no approval, answer, request or other
// action is recorded by this read-only task.
document.addEventListener('submit', (e) => { e.preventDefault(); e.stopImmediatePropagation(); }, true);
document.addEventListener('click', (e) => {
  if (e.target.closest?.('#ask, #tell, [data-act], [data-send], [data-begin], [data-approve], [data-approve-open], [data-changes-open], [data-sim], [data-rst], [data-ack], [data-reset], [data-reset-confirm]')) {
    if (RAW_READY && e.target.closest?.('#ask, #tell, [data-act]')) return;
    e.preventDefault(); e.stopImmediatePropagation();
    if (RAW_READY) say('This board is read-only. No action was saved or sent.');
  }
}, true);
document.addEventListener('click', (e) => {
  const t = e.target;
  const q = (s) => t.closest(s);
  let el;
  if (!q('#menu') && $('menu').open) $('menu').open = false;
  for (const id of ['src', 'proto']) { const d = $(id); if (d && d.open && !q('#' + id)) d.open = false; }
  if (q('[data-panel-close]')) return closePanel();
  if ((el = q('.cols4 a[data-item]')) && !e.ctrlKey && !e.metaKey && !e.shiftKey && e.button === 0) { e.preventDefault(); return openPanel(el.dataset.item); }
  if ((el = q('[data-gofilter]'))) EFILTER = el.dataset.gofilter;
  if (q('[data-showall]')) { SHOWALL = !SHOWALL; return render(); }
  if (q('.skip')) { e.preventDefault(); $('main').focus(); return; }
  if ((el = q('.copy'))) { navigator.clipboard?.writeText(el.dataset.copy).catch(() => {}); el.textContent = 'Copied'; setTimeout(() => (el.textContent = 'Copy'), 1500); return; }
  if (q('[data-close]')) return closeDialog();
  if ((el = q('[data-pv]'))) { e.preventDefault(); return goPv(el.dataset.pv); }
  if ((el = q('[data-filter]'))) { FILTER = el.dataset.filter; return render(); }
  if ((el = q('[data-jfilter]'))) { JFILTER = el.dataset.jfilter; return render(); }
  if ((el = q('[data-efilter]'))) { EFILTER = el.dataset.efilter; return render(); }
  if ((el = q('[data-afilter]'))) { AFILTER = el.dataset.afilter; return render(); }
  if (q('[data-why]')) return viewWhy(CUR);
  if (q('[data-help]')) { $('menu').open = false; return viewHelp(); }
  if ((el = q('[data-act]'))) return viewAction(el.dataset.act, CUR);
  if (q('#tell') || q('#ask')) return viewComposer(CUR);
  if ((el = q('[data-send]'))) { const p = $('dr-prompt'); return sendReq(el.dataset.send, p ? p.value : undefined); }
  if (q('[data-copyprompt]')) { navigator.clipboard?.writeText($('dr-prompt').value).catch(() => {}); const b = q('[data-copyprompt]'); b.textContent = 'Copied'; setTimeout(() => (b.textContent = 'Copy prompt'), 1500); return; }
  if (q('[data-approve-open]')) { const c = $('approve-confirm'); if (c) { c.hidden = false; $('ap-foot').hidden = true; $('ap-q').focus(); } return; }
  if (q('[data-approve-cancel]')) { $('approve-confirm').hidden = true; $('ap-foot').hidden = false; $('main').querySelector('[data-approve-open]')?.focus(); return; }
  if (q('[data-begin]')) return viewComposer(CUR, 'Begin build wave 1 of the factory. The spec and the prototype are approved.');
  if ((el = q('[data-approve]'))) { const id = el.dataset.approve; commit({ type: 'approve', item: id, hash: id === 'factory-complete' ? (B?.hash ?? 'sample-0000') : 'sample-0000' }); say('Approved. Nothing starts by itself: you tell the factory to begin wave 1.'); const h = $('main').querySelector('#h1'); h?.focus({ preventScroll: true }); window.scrollTo(0, 0); return; }
  if (q('[data-changes-open]')) { const f = $('changes-form'); f.hidden = false; $('changes-reason').focus(); return; }
  if (q('[data-changes-cancel]')) { $('changes-form').hidden = true; return; }
  if (q('[data-sim]')) { const p = CUR.pendingRounds.find((r) => r.sample); if (p) { commit({ type: 'sim-answer', round: p.id }); say(`The answer file for ${p.id} arrived. The desk row is gone.`); } return; }
  if ((el = q('[data-rst]'))) { const [rid, status] = el.dataset.rst.split('|'); return commit({ type: 'req-status', rid, status }); }
  if ((el = q('[data-ack]'))) return commit({ type: 'recovery-ack', what: el.dataset.ack });
  if (q('[data-reset-confirm]')) { closeDialog(); resetStore(); say('Prototype state reset.'); return; }
  if (q('[data-reset]')) return viewReset();
  if ((el = q('[data-goto]'))) { e.preventDefault(); GOTO = el.dataset.goto; return closeDialog(); }
  if ((el = q('[data-cell]'))) return viewCell(el.dataset.cell);
  if ((el = q('[data-shot]'))) {
    const p = el.dataset.shot.split('|');
    if (p[0] === 'approval') { const s = B.shots.approval.find((x) => String(x.vw) === p[1]); return viewShot(s.full, `Overview at ${s.vw} px wide`); }
    const c = B.shots.cells[`${p[1]}|${p[2]}|${p[3]}`]; return viewShot(c.thumb, `${p[1]} ${p[2]} at ${p[3]} px`);
  }
});
window.addEventListener('popstate', () => {
  if (DLG && dlg().open) { DLG = false; dlg().close(); }
  if (GOTO) { const g = GOTO; GOTO = null; location.hash = g; }
});
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') { hideTip(); if (PANEL && !dlg().open) { closePanel(); return; } const ac = $('approve-confirm'); if (ac && !ac.hidden && ac.contains(document.activeElement)) { ac.hidden = true; $('ap-foot').hidden = false; $('main').querySelector('[data-approve-open]')?.focus(); } for (const id of ['src', 'proto']) { const d = $(id); if (d && d.open && d.contains(document.activeElement)) { d.open = false; d.querySelector('summary')?.focus(); } } const m = $('menu'); if (m.open) { m.open = false; m.querySelector('summary').focus(); }  const f = $('changes-form'); if (f && !f.hidden && f.contains(document.activeElement)) { f.hidden = true; } } });
// a tooltip for the small "i" marks, shown on hover and on keyboard focus, kept inside the window
const tipEl = document.createElement('div'); tipEl.id = 'tip'; tipEl.setAttribute('role', 'tooltip'); tipEl.hidden = true; document.body.appendChild(tipEl);
const showTip = (el) => { tipEl.textContent = el.dataset.tip; tipEl.hidden = false; const r = el.getBoundingClientRect(), w = tipEl.offsetWidth; tipEl.style.left = `${Math.max(8, Math.min(window.innerWidth - w - 8, r.left + r.width / 2 - w / 2))}px`; tipEl.style.top = `${r.bottom + 6 + (r.bottom + 6 + tipEl.offsetHeight > window.innerHeight ? -(tipEl.offsetHeight + r.height + 12) : 0)}px`; };
const hideTip = () => { tipEl.hidden = true; };
document.addEventListener('mouseover', (e) => { const el = e.target.closest?.('.pk'); if (el) showTip(el); });
document.addEventListener('mouseout', (e) => { if (e.target.closest?.('.pk')) hideTip(); });
document.addEventListener('focusin', (e) => { const el = e.target.closest?.('.pk'); if (el) showTip(el); });
document.addEventListener('focusout', (e) => { if (e.target.closest?.('.pk')) hideTip(); });
buildProto();
onRoute();

document.getElementById('menu').addEventListener('focusout', (e) => { const m = document.getElementById('menu'); if (m.open && e.relatedTarget && !m.contains(e.relatedTarget)) m.open = false; });
}
