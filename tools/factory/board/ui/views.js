// views.js: every page is a pure function of the model F plus the route.
let PV = 'real';
let FILTER = 'all';
const H = (p) => `#/${p}${PV !== 'real' ? `?pv=${PV}` : ''}`;
const chip = (text, tone = '', ic = '') => `<span class="chip ${tone}">${ic}${esc(text)}</span>`;
const pk = (c) => { const t = esc(TIPS[c] ?? 'Planned work packet ' + c); return `<button type="button" class="pk" data-tip="${t}" aria-label="What this means: ${t}"><span aria-hidden="true">i</span></button>`; };
// a figure that differs from the real state is invented in a preview: carry the word sample wherever it is shown
const smk = (F, k) => (F.sample && F.real && String(F.real.fig[k]) !== String(F.fig[k]) ? '<span class="sm">sample</span>' : '');
const TRUTH_UI = {
  unknown: ['unk', '', 'var(--muted)'],
  verified: ['ok', 'green', 'var(--green)'], 'merged-unverified': ['fail', 'red', 'var(--red)'], failing: ['fail', 'red', 'var(--red)'], 'waiting-you': ['need', 'amber', 'var(--amber)'],
  'in-progress': ['run', 'blue', 'var(--blue)'], stale: ['stale', 'amber', 'var(--amber)'], absorbed: ['idle', '', 'var(--muted)'],
};
const truthChip = (i) => { const u = TRUTH_UI[i.truth]; return chip(truthWords[i.truth], u[1], icon(u[0], '', 12, u[2])); };
const lead = (t) => `<p class="lead" data-testid="lead">${t}</p>`;
const more = (label, html, id, open = false) => `<details class="more" data-testid="more-${id}" ${open ? 'open' : ''}><summary>${label}</summary><div class="mbody">${html}</div></details>`;
const stWord = (it, s) => STAGE_WORD[it.stagesView?.[s] ?? it.stages[s]] ?? it.stages[s];
const stageDots = (it) => `<span class="dots" role="img" aria-label="Stages: ${ORDER.map((s) => `${STAGE_NAME[s]} ${stWord(it, s)}`).join(', ')}">${ORDER.map((s) => `<i title="${STAGE_NAME[s]}: ${stWord(it, s)}">${dotSvg(dotKind(it.stagesView?.[s] ?? it.stages[s]), 10)}</i>`).join('')}</span>`;
const stageKey = () => `<p class="skey" data-testid="stage-key"><b>Stages, left to right on every row:</b> ${ORDER.map((s) => `<span title="${esc(STAGE_HELP[s])}">${STAGE_NAME[s]}</span>`).join(', ')}.<span class="kdl"><span class="kd">${dotSvg('passed', 10)} done</span> <span class="kd">${dotSvg('active', 10)} in progress now</span> <span class="kd">${dotSvg('pending', 10)} not yet</span> <span class="kd">${dotSvg('skipped', 10)} skipped</span> <span class="kd">${dotSvg('marked', 10)} marked merged, not confirmed</span></span></p>`;
// One counting function for every number that names a group of work: strip, desk, board chips, group headings, nav badge.
const FILTERS = [['needs', 'Needs you', 'needs'], ['blocked', 'Stuck', 'blocked'], ['merged', 'Marked merged, not verified', 'mergedUnv'], ['progress', 'In progress', 'inProg'], ['all', 'All', 'board']];
const inFilter = (r, f) => f === 'all' || (f === 'needs' && r.group === 'waiting-you') || (f === 'blocked' && r.group === 'blocked') || (f === 'merged' && r.group === 'merged-unverified') || (f === 'progress' && (r.group === 'in-progress' || r.group === 'stale'));
const filterCount = (F, k) => F.board.filter((r) => inFilter(r, k)).length;
const chipCount = (F, k) => (k === 'blocked' && F.blockedUnknown ? F.blockedShow : String(filterCount(F, k)));
const filterChips = (F) => `<div class="chips" role="group" aria-label="Filter the work board">${FILTERS.map(([k, l, fk]) => `<button type="button" class="fchip" data-filter="${k}" aria-pressed="${FILTER === k}">${l} <b data-testid="chip-${k}">${chipCount(F, k)}</b>${smk(F, fk)}</button>`).join('')}</div>`;
const GROUPS = [['waiting-you', 'Needs you'], ['blocked', 'Stuck'], ['merged-unverified', 'Marked merged, not verified'], ['stale', 'Stale'], ['in-progress', 'In progress'], ['absorbed', 'Absorbed'], ['verified', 'Verified']];
const metaOf = (i) => (i.truth === 'merged-unverified' ? `${i.mergedLine}. ${i.line}` : i.truth === 'verified' ? `${i.mergedLine}. ${i.line}${i.sv ? ' (sample)' : ''}` : i.line);
const itemRow = (i, sel) => `<a class="irow ${sel === i.item ? 'sel' : ''}" href="${H('work/' + i.item)}" ${sel === i.item ? 'aria-current="true"' : ''} data-item="${esc(i.item)}"><span class="ic">${icon(TRUTH_UI[i.truth][0], '', 15, TRUTH_UI[i.truth][2])}</span><span class="rt"><span class="t">${esc(i.ktitle)}${i.sampleFail || i.sampleNeed ? ' ' + chip('sample', 'amber') : ''}</span><span class="ln">${esc(metaOf(i))}</span></span>${stageDots(i)}</a>`;
const boardRow = (r, sel) => {
  if (r.type === 'item' && r.item) return itemRow(r.item, sel);
  if (r.type === 'round') return `<a class="irow" href="${H(r.row.path)}" data-row="${esc(r.key)}"><span class="ic">${icon('need', '', 15, 'var(--amber)')}</span><span class="rt"><span class="t">${esc(r.row.title)}${r.row.sample ? ' ' + chip('sample', 'amber') : ''}</span><span class="ln">${esc(r.row.line)}</span></span><span class="dots"></span></a>`;
  return `<a class="irow" href="${H('health')}" data-row="${esc(r.key)}"><span class="ic">${icon('fail', '', 15, 'var(--red)')}</span><span class="rt"><span class="t">${esc(r.row.title)}${r.row.sample ? ' ' + chip('sample', 'amber') : ''}</span><span class="ln">${esc(r.row.why)}</span></span><span class="dots"></span></a>`;
};
function groupedBoard(F, sel, cap = 0) {
  if (!F.board.length) return `<p class="empty">No work items yet. The first one appears when you tell the factory what to build.</p>`;
  const list = F.board.filter((r) => inFilter(r, FILTER));
  if (!list.length) return `<p class="empty">Nothing matches this filter.</p>`;
  const GK = { 'waiting-you': 'needs', blocked: 'blocked', 'merged-unverified': 'mergedUnv', verified: 'verified' };
  return GROUPS.map(([k, label]) => {
    const l = list.filter((r) => r.group === k);
    if (!l.length) return '';
    let budget = cap || Infinity, shown = 0;
    const take = (arr) => { const part = arr.slice(0, Math.max(0, budget)); budget -= part.length; shown += part.length; return part; };
    const body = k === 'merged-unverified'
      ? Object.keys(NEXT_MERGED).map((nk) => { const sub = l.filter((r) => r.item?.nextKey === nk); const part = take(sub); return part.length ? `<div class="sgrp" role="group" aria-label="Next: ${esc(NEXT_MERGED[nk])}"><p class="sgh">Next: ${esc(NEXT_MERGED[nk].replace(/^./, (c) => c.toLowerCase()))} <span class="n">${sub.length}</span></p>${part.map((r) => boardRow(r, sel)).join('')}</div>` : ''; }).join('')
      : take(l).map((r) => boardRow(r, sel)).join('');
    const more = l.length > shown ? `<p class="morerow"><a href="${H('work')}">Show all ${l.length} on the Work page</a> (${l.length - shown} more)</p>` : '';
    return `<details class="grp" open data-testid="group-${k}"><summary>${icon('chev', 'chev', 14)}<span class="gl">${label}</span><span class="n">${l.length}</span>${GK[k] ? smk(F, GK[k]) : ''}</summary>${body}${more}</details>`;
  }).join('');
}
// ---------- top bar: brand, state chip, Ask Claude, one Details menu ----------
const DETAILS = [['decisions', 'Decisions'], ['evidence', 'Evidence'], ['jobs', 'Helper jobs'], ['health', 'Health'], ['efficiency', 'Efficiency'], ['activity', 'Activity']];
const stateIcon = (lv, size = 16) => ({ green: icon('ok', '', size, 'var(--green)'), amber: icon('need', '', size, 'var(--amber)'), red: icon('fail', '', size, 'var(--red)'), grey: icon('run', '', size, 'var(--muted)') }[lv]);
function renderTop(F, route) {
  const st = F.state;
  $('schip').className = `schip ${st.level}`;
  $('schip').innerHTML = `${stateIcon(st.level, 14)}<span>${esc(st.word)}</span>`;
  $('schip').hidden = route.page === 'overview';
  const br = $('brand'); br.setAttribute('href', H('overview'));
  if (route.page === 'overview') br.setAttribute('aria-current', 'page'); else br.removeAttribute('aria-current');
  const ap = F.needs.find((r) => r.kind === 'approve');
  const li = (k, l, path, extra = '') => `<li><a href="${H(path)}" data-nav="${k}" ${route.page === k ? 'aria-current="page"' : ''}>${l}${extra}</a></li>`;
  $('menu-list').innerHTML = DETAILS.map(([k, l]) => li(k, l, k)).join('') + (ap ? li('approve', 'Approval', ap.path, ' <span class="chip amber">waiting</span>') : route.page === 'approve' ? li('approve', 'Approval', 'approve/factory-complete') : '') + `<li class="sep"><button type="button" class="mi" data-help>How to read this page</button></li>`;
  const ask = $('ask'); ask.disabled = true;
  ask.title = F.disconnected ? 'Switched off: the local server does not answer, so a request could not be saved.' : F.loading ? 'Switched off while the first read is running.' : '';
}
const T_SNAP = () => dayTime(S.capturedAt), T_EV = () => (E.generatedAt ? dayTime(E.generatedAt) : 'unknown'), T_REPO = () => (R.readAt ? dayTime(R.readAt) : 'unknown');
const SOURCE_LINE = (F) => `Frozen copy. Runs, hub and pull requests as of ${dayTimeFull(S.capturedAt)}, about ${capAgeNow()} before you opened this page. Evidence report as of ${T_EV()}; work item files as of ${T_REPO()}. Times on rows are counted from the capture, not from now. Buttons save in this browser only; nothing is sent or run.`;
function renderBanner(F) {
  const el = $('banner');
  const pop = (label, body) => `<details class="srcmore" id="src"><summary>${label}</summary><div class="srcpop">${body}</div></details>`;
  if (F.sample) { el.className = 'banner sample'; el.innerHTML = `${icon('eye', '', 15)}<span><b>Sample preview, not happening now.</b> ${esc(SCN_NOTE[F.sc] ?? '')}</span>${pop('About this preview', esc('Numbers not marked sample come from the real capture of ' + T_SNAP() + ', about ' + capAgeNow() + ' ago. ') + esc(SOURCE_LINE(F)))}<button type="button" class="btn quiet" data-pv="real">Back to real data</button>`; }
  else { el.className = 'banner real'; el.innerHTML = `<span>Snapshot from ${esc(T_SNAP())}. Nothing is sent.</span>${pop('About this copy', `Read-only snapshot from ${esc(T_SNAP())}. Nothing is sent or run.`)}`; }
  const dc = F.disconnected && ROUTE.page !== 'overview' ? `<div class="banner danger" role="status">${icon('wifi', '', 15)}<span><b>Disconnected.</b> The local server does not answer. Showing the last capture, ${esc(T_SNAP())}, about ${esc(capAgeNow())} ago. Buttons that act are switched off; reading still works.</span></div>` : '';
  const sw = LS_OK ? '' : `<div class="banner danger" role="alert" data-testid="storage-warn">${icon('fail', '', 15)}<span><b>This browser blocked saving.</b> What you do here lasts until you reload or close the page, and is then lost.</span></div>`;
  $('banner2').innerHTML = dc + sw;
}

// ---------- overview: one calm screen in a fixed order: state line, Needs you, the work, three numbers ----------
const NW = ['', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten'];
const timeWords = (t) => { const m = /(\d+)/.exec(t ?? ''); if (!m) return ''; const n = Number(m[1]); return n === 1 ? 'about a minute' : n <= 10 ? `about ${NW[n]} minutes` : n === 20 ? 'about twenty minutes' : n === 30 ? 'about half an hour' : 'a few minutes'; };
const dn = (v) => `<span data-num>${esc(v)}</span>`;
function stateLine(F) {
  const st = F.state;
  const link = st.link ? ` <a class="slink" href="${H(st.link.path)}"${st.link.filter ? ` data-gofilter="${st.link.filter}"` : ''}>${esc(st.link.text)}</a>` : '';
  return `<section class="state ${st.level}" data-testid="state-line" data-level="${st.level}" aria-labelledby="h-state"><span class="si">${stateIcon(st.level, 30)}</span><div><h2 id="h-state" class="sw">${esc(st.word)}</h2><p class="ss" data-testid="state-sentence">${esc(st.sentence)}${link}</p></div></section>`;
}
function inboxCard(r) {
  const btn = r.begin ? `<button type="button" class="btn ask" data-begin data-fk="begin" ${dis0() ? 'disabled' : ''}>${icon('chat', '', 14)}${esc(r.btn)}</button>` : r.path ? `<a class="btn ask" href="${H(r.path)}" data-fk="${r.id}">${esc(r.btn)}</a>` : actBtn(r.act, r.btn);
  return `<li class="card" data-testid="inbox-card" data-kind="${r.kind}"><p class="ct"><b>${esc(r.title)}</b>${r.sample ? ' ' + chip('sample', 'amber') : ''}</p><p class="cw">${esc(r.why)}</p><div class="cf">${btn}<span class="tm">${esc(timeWords(r.time))}</span></div></li>`;
}
function inboxHome(F) {
  if (F.loading) return `<h2 id="h-needs">To do</h2><p class="empty">Loading…</p>`;
  const cards = F.needs.map(inboxCard).join('');
  return `<h2 id="h-needs">To do ${dn(F.needsN).replace('data-num', 'data-num data-testid="desk-count"')}${smk(F, 'needs')}</h2>${cards ? `<ul class="cards">${cards}</ul>` : `<p class="calm">${icon('ok', '', 18, 'var(--green)')}<span><b>${F.firstRun ? 'Nothing needs you yet.' : 'Nothing needs you.'}</b> The factory will put a card here when it does.</span></p>${F.firstRun ? `<p class="first-go"><button type="button" class="btn ask" id="tell" data-fk="tell" ${dis0() ? 'disabled' : ''}>${icon('chat', '', 14)}Tell the factory what to build</button></p>` : ''}`}`;
}
const FIGCOL = { plan: 'colPlan', build: 'colBuild', check: 'colCheck', done: 'colDone' };
const TONE_ICON = { stuck: ['fail', 'var(--red)'], failed: ['fail', 'var(--red)'], need: ['need', 'var(--amber)'], warn: ['unk', 'var(--muted)'], ok: ['ok', 'var(--green)'], '': ['idle', 'var(--muted)'] };
const OWN_TIP = { 'Waits for you': 'It needs your approval or your live test before it can move.', 'You start this': 'Nothing moves it by itself yet: you start the next step.', 'Nobody yet': 'Nobody is working on it, and nothing retries it by itself.', 'Factory starts this': 'Sample: shown as if the automatic mover were running.' };
let SHOWALL = false;
// One board card. The lane is the status, so the card never repeats the stage. It shows the title, a badge when it waits for you, is stuck, failed or is not proven,
// a bar of checks proven out of required (solid green only when a reader can open the evidence; a hollow outline when it was only recorded; a striped red mark when it failed),
// who acts next, how long it has been there and the pull request. The age and the pull request number are card detail, not counted numbers.
function homeItem(i, k) {
  const [ic, col] = TONE_ICON[i.tone], f = i.facts, stg = stageTag(i);
  const bd = i.phrase ? `<span class="bd ${i.tone}">${icon(ic, '', 13, col)}${esc(i.phrase)}</span>` : '';
  const label = `${f.passed} of ${f.segs.length} required checks proven${f.unproven ? ', ' + f.unproven + ' recorded but not proven' : ''}${f.failedN ? ', ' + f.failedN + ' failed' : ''}`;
  const bar = f.segs.length ? `<span class="kbar" role="img" aria-label="${label}" title="${label}">${f.segs.map((s) => `<i class="${s}"></i>`).join('')}</span>` : '<span class="kbar none">No checks listed yet</span>';
  const own = f.owner ? `<span class="own ${f.owner === 'Waits for you' ? 'you' : ''}" title="${esc(OWN_TIP[f.owner] ?? '')}">${esc(f.owner)}</span>` : '';
  const age = f.age ? `<span class="age" title="Counted from the capture, not from now">${k === 'done' ? `last change ${esc(f.age)} ago` : `${esc(f.age)} in this stage`}</span>` : '<span class="age">age unknown</span>';
  const pr = f.pr ? `<a class="prn" href="${esc(prUrl(f.pr))}" target="_blank" rel="noopener" title="Open the pull request on GitHub">Pull request ${esc(f.pr)}</a>` : '';
  return `<li class="kw ${i.tone}"><a class="ci ${i.tone}" href="${H('work/' + encodeURIComponent(i.item))}" data-item="${esc(i.item)}" data-testid="ci" draggable="false"><span class="t">${esc(i.ktitle)}${f.sample ? ' ' + chip('sample', 'amber') : ''}</span>${bd}${bar}<span class="km">${stg ? `<span class="stg-tag" data-stage="${esc(i.stage)}">${esc(stg)}</span>` : ''}${own}${age}</span></a>${pr}</li>`;
}
function deliveredLine(F) {
  const n = F.colN.done, v = F.verified.length;
  if (!n) return `<p class="lane-empty">Nothing delivered yet.${smk(F, 'colDone')}</p>`;
  const words = v === 0 ? 'delivered, none proven.' : v === n ? 'delivered, all proven.' : `delivered, ${dn(v)} proven.`;
  const tag = F.cols.done.some((i) => i.facts.sample) ? '<span class="sm">sample</span>' : smk(F, 'colDone');
  return `<p class="dline" data-testid="delivered-line">${dn(n)} ${words}${tag} <button type="button" class="lnk" data-why>${v === n ? 'What is proven?' : 'Why?'}</button></p>`;
}
const idleNote = (F) => (F.conductorOn ? '<p class="idle" data-testid="idle-note-sample">Sample: shown as if the automatic mover were running.</p>' : '<p class="idle" data-testid="idle-note">Not running. Nothing moves these by itself yet; you start each step.</p>');
function colBody(F, k) {
  const all = F.cols[k], folded = all.filter((i) => i.absorbedBy), live = all.filter((i) => !i.absorbedBy);
  const head = k === 'done' ? deliveredLine(F) : '';
  const fold = folded.length ? `<details class="folded" data-testid="folded-rows"><summary>Show ${dn(folded.length)} folded</summary><ul class="rows">${folded.map((i) => `<li><a class="fl" href="${H('work/' + i.item)}" data-item="${esc(i.item)}" draggable="false"><span class="t">${esc(i.ktitle)}</span><span class="small">Folded into another item</span></a></li>`).join('')}</ul></details>` : '';
  const shown = k === 'done' ? live.slice(0, 5) : live, rest = k === 'done' ? live.slice(5) : [];
  const list = shown.length ? `<ul class="rows">${shown.map((i) => homeItem(i, k)).join('')}</ul>` : folded.length || (k === 'done' && !all.length) ? '' : '<p class="lane-empty">Nothing here</p>';
  const more = rest.length ? `<div class="drows" data-testid="delivered-rows"><ul class="rows" id="rest-done" ${SHOWALL ? '' : 'hidden'}>${rest.map((i) => homeItem(i, k)).join('')}</ul><button type="button" class="lnk" data-showall data-fk="showall" aria-expanded="${SHOWALL}" aria-controls="rest-done">${SHOWALL ? 'Show fewer' : `Show all ${dn(F.colN.done)}`}</button></div>` : '';
  return `${head}${fold}${list}${more}${k === 'build' && live.length ? idleNote(F) : ''}`;
}
function boardHome(F) {
  if (F.loading) return `<div class="cols4" data-testid="board" aria-busy="true">${COLS.map(([k, label, hint]) => `<section class="c4 lane-${k}" aria-label="${label}, loading"><div class="lh"><h3>${label}</h3><p class="hint">${esc(hint)}</p></div><span class="skel kskel" aria-hidden="true"></span><span class="skel kskel" aria-hidden="true"></span></section>`).join('')}</div><p class="vh">Loading work items…</p>`;
  const failedDone = F.cols.done.some((i) => i.tone === 'failed');
  return `<div class="cols4" data-testid="board">${COLS.map(([k, label, hint]) => `<section class="c4 lane-${k}${k === 'done' && failedDone ? ' hasfail' : ''}" aria-labelledby="h-c-${k}" data-col="${k}"><div class="lh"><h3 id="h-c-${k}">${label} ${dn(F.colN[k]).replace('data-num', `data-num data-testid="col-n-${k}"`)}${k === 'done' ? '' : smk(F, FIGCOL[k])}</h3><p class="hint">${esc(hint)}</p>${k === 'done' && failedDone ? `<p class="lm" data-testid="lane-marker">${icon('fail', '', 13, 'var(--red)')}Failed checks first</p>` : ''}</div>${colBody(F, k)}</section>`).join('')}</div>`;
}
const boardLegend = () => `<ul class="legend" data-testid="board-legend" aria-label="How to read a card"><li><b>Bar</b> one block for each required check: <span class="kbar mini"><i class="proven"></i></span> proven <span class="kbar mini"><i class="unproven"></i></span> recorded, not proven <span class="kbar mini"><i class="fail"></i></span> failed <span class="kbar mini"><i class="open"></i></span> not recorded yet</li><li><b>Left edge</b> <span class="edge need"></span> waits for you <span class="edge stuck"></span> stuck or failed <span class="edge warn"></span> not proven</li><li><b>Chip</b> who acts next</li><li class="swipe">Scroll sideways for the other lanes.</li></ul>`;
function threeNumbers(F) {
  if (F.loading) return `<ul class="three" aria-busy="true"><li><span class="skel" aria-hidden="true"></span><span class="vh">Loading</span></li></ul>`;
  const t = F.three, sp = t.speed;
  const speed = sp.st === 'none' ? ['no runs yet', 'Nothing has run, so there is nothing to time.'] : sp.st === 'unknown' ? ['unknown', 'GitHub could not be read, so speed is not known.'] : [`${dn(Math.round(sp.pr / 60))} min check, ${dn(Math.round(sp.ci / 60))} min full CI${F.speedSample ? '<span class="sm">sample</span>' : ''}`, `Slowest pull request check, then full CI. Targets are five and fifteen minutes: ${sp.over ? 'over target.' : 'within target.'}`];
  const cell = (tid, href, lab, big, sub, tip) => `<li><a href="${href}" data-testid="${tid}" title="${esc(tip)}"><span class="lab">${lab}</span><span class="big">${big}</span><span class="sub">${sub}</span></a></li>`;
  return `<ul class="three" aria-label="Three numbers">${cell('three-verified', H('evidence'), 'Proven', `${dn(t.verified.n)} of ${dn(t.verified.m)}${F.verifiedSample ? '<span class="sm">sample</span>' : smk(F, 'verified') || smk(F, 'delivered')}`, 'Delivered items proven.', 'Open Evidence: every check and whether it can be proven')}${cell('three-speed', H('efficiency'), 'Speed', speed[0], speed[1], 'Open Efficiency: the targets are 5 min for the pull request check and 15 min for full CI')}${cell('three-hands', H('health'), 'Hands-off', t.hands.st === 'sample' ? `${dn(t.hands.text)}<span class="sm">sample</span>` : 'not measured yet', 'Share of moves the factory made by itself.', 'Open Health: what would move work by itself, and what it does today')}</ul>`;
}
function pageOverview(F) {
  return `<h1 class="vh" id="h1" tabindex="-1">Overview</h1>${stateLine(F)}
  <div class="home"><section class="inbox" aria-labelledby="h-needs">${inboxHome(F)}</section>
  <section class="work" aria-labelledby="h-work"><div class="wh"><h2 id="h-work">The work${F.loading ? '' : ` <a class="slink small" href="${H('work')}">See as a list</a>`}</h2>${F.loading ? '' : '<p class="boardcap" data-testid="board-caption">Cards move when their checks pass, not by dragging.</p>'}</div>${F.loading ? '' : boardLegend()}${boardHome(F)}</section></div>${threeNumbers(F)}`;
}

function deskCard(r, blocked) {
  const btn = r.path ? `<a class="btn ask" href="${H(r.path)}" data-fk="${r.id}">${esc(r.btn)}</a>` : actBtn(r.act, r.btn);
  const tm = r.time ? `<span class="tm">Time needed: ${esc(r.time)}</span>` : '';
  return `<div class="drow ${blocked ? 'blk' : ''}" data-testid="${blocked ? 'blocked-row' : 'desk-row'}" data-kind="${r.kind ?? r.type}"><div class="dt"><b>${esc(r.title)}</b>${r.startHere ? ' ' + chip('Start here', 'blue') : ''}${r.sample ? ' ' + chip('sample', 'amber') : ''}<span>${esc(r.why)}</span>${blocked ? `<span class="tm">Recovery: ${esc(r.rec)}</span>` : tm}</div>${btn}</div>`;
}

const runLines = (F) => {
  const l = [];
  if (F.firstRun) l.push('<li><b>GitHub</b> nothing running</li>');
  else if (F.gh !== 'ok') l.push(`<li><b>GitHub</b> could not be read. Last known at capture: ${F.running.length} running, ${F.queuedRuns.length} waiting.</li>`);
  else { F.running.forEach((r) => l.push(`<li><b>GitHub</b> ${esc(r.workflow)} on ${esc(r.branch)}, running</li>`)); if (F.queuedRuns.length) l.push(`<li><b>GitHub</b> ${F.queuedRuns.length} waiting: ${esc([...new Set(F.queuedRuns.map((r) => r.workflow))].join(', '))}</li>`); if (!F.running.length && !F.queuedRuns.length) l.push('<li><b>GitHub</b> nothing running</li>'); }
  l.push(F.hub.ok ? `<li><b>Hub</b> ${F.hub.running ? F.hub.running + ' running' : 'nothing running'}</li>` : `<li><b>Hub</b> does not answer. Last known: ${F.ledgerBy.unreviewed ?? 0} jobs not accepted, ${capAgeNow()} ago.</li>`);
  l.push(`<li><b>Automatic mover</b> ${F.conductorOn ? 'sample: last pass 4 min before capture' : `(the conductor) not built: nothing plans or moves work by itself ${pk('W3')}`}</li>`);
  return `<ul class="plain">${l.join('')}</ul>`;
};

// ---------- action buttons ----------
const runBtn = (id, label, cls = '') => `<button type="button" class="btn ${cls}" data-act="${id}" data-fk="${id}" ${dis0() ? 'disabled' : ''}>${icon('play', '', 13)}${esc(label)}</button>`;
const askBtn = (id, label = 'Ask Claude', cls = '') => `<button type="button" class="btn ask ${cls}" data-act="${id}" data-fk="${id}" ${dis0() ? 'disabled' : ''}>${icon('chat', '', 14)}${esc(label)}</button>`;
const actBtn = (id, label) => (ACT[id].kind === 'run' ? runBtn(id, label || 'Run') : askBtn(id, label || 'Ask Claude'));
let DIS = false;
const dis0 = () => DIS;
const ext = (href, text) => `<a class="xl" href="${esc(href)}" target="_blank" rel="noopener">${esc(text)} ${icon('link', '', 11)}</a>`;

// ---------- checks (gates): proven or only recorded ----------
const REV_WORDS = { current: 'matches the merged commit', 'latest recorded': 'the newest commit recorded for this item', 'older revision': 'an older commit than the merged one', 'older than latest recorded': 'older than the newest commit recorded', 'no revision': 'no commit recorded' };
const KIND_WORDS = { observed: 'Observed: the factory read this itself.', attested: 'Attested: a Claude job says so and nothing proves it.', owner: 'Owner: only you can record this.' };
function unprovenWhy(r, merged) {
  if (!EV_RESOLVES(r.ev.kind)) return 'there is no evidence a reader can open';
  if (!r.rev) return 'the record names no commit, so it cannot be tied to the code';
  if (merged && !/^current$/.test(r.revState)) return 'the factory does not record which commit was merged, so it cannot tell that this passed on it';
  return 'it passed on an older commit than the newest one recorded';
}
function gateRowHtml(r, it) {
  const pr = proven(r, it.merged), un = r.state === 'pass' && !pr;
  const st = pr ? ['passed', 'Proven', 'passed'] : un ? ['pending', 'Recorded, unproven', 'unproven'] : r.state === 'fail' ? ['failed', 'Failed', 'failed'] : r.state === 'later' ? ['pending', 'Not reached', 'pending'] : ['pending', 'Not recorded', 'pending'];
  const rev = r.rev ? `${ext(commitUrl(r.rev), r.rev.slice(0, 7))}, ${esc(REV_WORDS[r.revState] ?? r.revState)}` : 'none recorded';
  const ev = r.ev.kind === 'none' && !r.rec ? '' : r.ev.href ? `Evidence: <a class="xl" href="${esc(r.ev.href)}" target="_blank" rel="noopener">${esc(r.ev.text)}</a>` : `Evidence: ${esc(r.ev.text)}${EV_RESOLVES(r.ev.kind) ? '' : ' (nothing to open)'}`;
  const parts = [r.sample ? 'Sample record' : '', r.rec?.note && !r.sample ? esc(cut(r.rec.note, 70)) : '', r.rec ? esc(ago(r.at)) : '', r.rec ? 'Commit: ' + rev : '', ev, un ? `<span class="unp">Unproven because ${esc(unprovenWhy(r, it.merged))}.</span>` : ''];
  return `<li class="gate ${st[2]}"><span class="st">${dotSvg(st[0], 12)}</span><span class="gn"><b>${STAGE_NAME[r.stage]}:</b> ${esc(gateText(r.name))} <i class="gk" title="${esc(KIND_WORDS[r.kind] ?? '')}">${r.kind}</i></span><span class="gr">${st[1]}</span>${r.rec ? `<span class="gm">${parts.filter(Boolean).map((x) => x.replace(/\.$/, '')).join('. ')}</span>` : ''}</li>`;
}
const checkChip = (r) => (r.proven ? chip('Proven', 'green') : r.state === 'pass' ? chip('Recorded, unproven', 'unproven') : chip('Failed', 'red', icon('fail', '', 11, 'var(--red)')));

// ---------- item pane ----------
const titleJob = (F, it) => { const m = /hub job (\d+)/.exec(it.rawTitle ?? ''); if (!m) return ''; const listed = F.jobs.some((j) => jobId(j.id) === m[1]); return ` The original title mentions hub job #${m[1]}, but that is only words typed into the title. The ledger does not link it to this item${listed ? ' (under Jobs it shows as not linked)' : ''}; a person has to link it by hand.`; };
function itemPane(F, id) {
  const it = F.byId[id];
  if (!it) return `<p class="empty">Select a work item on the left to see its story.</p>`;
  const reason = F.failReason && F.failReason.item === it.item ? F.failReason : null;
  const prLine = it.links?.pr ? `${ext(prUrl(it.links.pr), 'PR ' + it.links.pr)}: ${it.pr?.state === 'MERGED' ? 'merged ' + (it.pr.mergedAt ? day(it.pr.mergedAt) : '') : it.pr?.state === 'OPEN' ? 'open' : F.gh === 'ok' ? 'state unknown' : 'unknown, GitHub could not be read'}` : it.merged ? 'Marked merged in the evidence report. This item has no pull request link, so there is no merge date and no merged commit.' : 'No pull request linked.';
  const pp = latestRec(it, 'prepush');
  const failBlock = it.failed.length ? (reason ? `<div class="diag"><p><b>Why it failed</b> ${chip('sample', 'amber')}</p><p>${esc(reason.step)}, kind of failure: ${esc(reason.klass)}</p><pre>${esc(reason.log.join('\n'))}</pre></div>` : `<div class="diag"><p><b>Why it failed:</b> not recorded. The factory kept only the commit${pp?.rev ? ` <code>${esc(pp.rev.slice(0, 7))}</code>` : ''}. The failing step, the kind of failure and the last lines are all not recorded ${pk('W1')}.</p></div>`) : '';
  const rounds = F.rounds.filter((r) => r.item === it.item);
  const conductor = `Nothing does it by itself yet: the automatic mover (conductor) is not built ${pk('W3')}.`;
  const next = {
    'waiting-you': it.blockers.length ? 'Waits for your live test. Nothing moves it until you record it.' : 'Waits for your approval of the prototype.', failing: `Waits for a person. Nothing retries the failed check. ${conductor}`,
    'merged-unverified': `Already merged. ${it.unmet.length ? 'Checks not proven: ' + esc(it.unmet.map((r) => gateText(r.name)).join(', ')) + '. ' : ''}${conductor}`,
    verified: 'Sample: the conductor recorded every check on the merged commit.', stale: 'A check passed on an older commit. It needs a new run.', 'in-progress': `Checks are still open. ${conductor}`, absorbed: `Its work continues in ${esc(it.absorbedBy ?? '')}.`,
  }[it.truth];
  const btn = [];
  const need = F.needs.find((x) => x.item === it.item);
  if (need?.kind === 'approve') btn.push(`<a class="btn ask" href="${H(need.path)}">${icon('eye', '', 14)}Review and approve</a>`);
  else if (need?.act) btn.push(actBtn(need.act, 'Ask Claude to write the steps'));
  const blk = F.blocked.find((x) => x.item === it.item);
  if (blk?.act) btn.push(askBtn(blk.act, 'Ask Claude to look into it'));
  else if (it.truth === 'merged-unverified' && it.failed.length) btn.push(askBtn(whyAct(it, reason), 'Ask Claude to look into it'));
  if (it.truth === 'in-progress' && !it.absorbedBy && it.links?.branch) btn.push(runBtn(act(`missing-${it.item}`, { kind: 'run', title: `Show what ${short(it.title, 4)} is missing`, why: 'Read only. It prints the checks that are still open. Nothing changes.', cmds: [`${FACTORY} next ${it.item}`] }), 'Show what is missing'));
  const notes = [...it.blockers.map((b) => `<p><b>Waiting since ${day(b.since)}:</b> ${esc(b.text)}</p>`), it.handoff ? `<p><b>Last note:</b> ${esc(cut(it.handoff.summary, 260))}</p>` : ''].join('');
  const hist = it.history.filter((h) => h.event !== 'initialized').slice(-5).reverse();
  const myEv = F.feed.filter((f) => f.mine && f.item === it.item).slice(0, 4);
  const tests = (() => { const p = it.gates.filter((g) => g.name === 'prepush'); return p.length ? `${p.length} runs of the tests before push recorded: ${p.filter((g) => g.result === 'pass').length} passed, ${p.filter((g) => g.result === 'fail').length} failed. The log is not recorded.` : 'no run of the tests before push recorded'; })();
  const ph = itemPhrase(it), [pic, pcol] = TONE_ICON[ph[1]] ?? TONE_ICON[''];
  return `<h2 id="pane-h" tabindex="-1">${esc(it.ktitle ?? it.title)}</h2>${ph[0] || stageTag(it) ? `<p class="pbadge">${stageTag(it) ? `<span class="stg-tag" data-testid="panel-stage">${esc(stageTag(it))}</span>` : ''}${ph[0] ? `<span class="bd ${ph[1]}">${icon(pic, '', 13, pcol)}${esc(ph[0])}</span>` : ''}</p>` : ''}${it.ktitle && it.ktitle !== it.title ? `<p class="small" data-testid="full-name">Full name: ${esc(it.title)}</p>` : ''}<p class="slug" title="The item's file name and branch">${esc(it.item)}${it.links?.branch ? ' . ' + esc(it.links.branch) : ''}${it.readAt ? ' . read ' + esc(dayTime(it.readAt)) : ''}</p>${it.rawTitle && it.rawTitle !== it.title ? `<p class="small" data-testid="orig-title">Original title (a commit subject): ${esc(it.rawTitle)}</p>` : ''}
  <p class="tline">${truthChip(it)} <span data-testid="pane-line">${esc(it.line)}</span></p>${it.merged ? `<p class="small">${esc(it.mergedLine)}.</p>` : ''}${it.why ? `<p class="small">${esc(it.why)}</p>` : ''}
  <ol class="stg" aria-label="Stages">${ORDER.map((s) => `<li class="${s === it.stage ? 'now' : ''}" title="${esc(STAGE_NAME[s] + ': ' + stWord(it, s) + '. ' + STAGE_HELP[s])}">${dotSvg(dotKind(it.stagesView?.[s] ?? it.stages[s]), 11)}<span>${STAGE_NAME[s]}</span></li>`).join('')}</ol>
  <h3>Checks</h3><p class="small">A check is something the item must pass before it moves on. A filled dot means it is proven: it passed and a reader can open the evidence. A hollow dot with "Recorded, unproven" means something was written down but cannot be shown to be true.</p>
  <ul class="gates">${it.rows.map((r) => gateRowHtml(r, it)).join('') || '<li class="small">No checks apply yet.</li>'}</ul>${failBlock}
  <h3>Pull request</h3><p>${prLine}</p>
  <h3>Related</h3><dl class="rel"><dt>Prototype</dt><dd>${it.item === 'factory-complete' ? `<a href="${H('approve/factory-complete')}">The control centre prototype and its approval page</a>` : 'No prototype linked.'}</dd>
  <dt>Decision rounds</dt><dd>${rounds.length ? rounds.map((r) => `<a href="${H('decisions/' + r.id)}">${esc(r.id)}: ${esc(r.status)}</a>`).join(', ') : 'none for this item'}</dd>
  <dt>Hub jobs</dt><dd><span class="nl">not linked</span> No recorded hub job can be tied to this item ${pk('W4')}.${titleJob(F, it)}</dd>
  <dt>Tests</dt><dd>${esc(tests)}</dd>
  <dt>Activity</dt><dd>${myEv.map((f) => `<span class="you">${esc(f.text)}</span>`).join('<br>')}${myEv.length && hist.length ? '<br>' : ''}${hist.map((h) => `${esc(day(h.at))}: ${esc(h.event)} ${esc(cut(String(h.detail ?? '').startsWith('{') ? '' : h.detail ?? '', 60))}`).join('<br>') || (myEv.length ? '' : 'none')}</dd></dl>
  <h3>What happens next</h3><p>${next}</p><div class="foot">${btn.join(' ')}</div>${notes ? `<details class="orig"><summary>Original notes</summary>${notes}</details>` : ''}`;
}

// ---------- pages ----------
function badRoute(F, route) {
  if (route.bad) return route.bad;
  if (F.loading) return '';
  const first = (what) => ` Showing ${what} instead.`;
  if (route.page === 'work' && route.id && !F.byId[route.id]) return `There is no work item called "${route.id}" in this view.${first(window.innerWidth >= 900 ? 'the first item' : 'the list')}`;
  if (route.page === 'decisions' && route.id && !F.rounds.some((r) => r.id === route.id)) return `There is no decision round called "${route.id}" in this view.${first('the first round')}`;
  if (route.page === 'jobs' && route.id && !F.jobs.some((j) => j.id === route.id)) return `There is no hub job called "${route.id}" in the latest ${F.jobsListed} the snapshot keeps.${first('the first job')}`;
  if (['evidence', 'health', 'efficiency', 'activity', 'overview'].includes(route.page) && route.id) return `The ${TITLES[route.page]} page has no part called "${route.id}".${first('the whole page')}`;
  return '';
}
const noteHtml = (t) => (t ? `<p class="warnline" role="alert" data-testid="notfound">${icon('fail', '', 14, 'var(--red)')}<span>${esc(t)} <a href="${H('overview')}">Go to the overview</a>.</span></p>` : '');
function firstItemId(F) {
  for (const [k] of GROUPS) { const r = F.board.find((x) => x.group === k && x.item && inFilter(x, FILTER)); if (r) return r.item.item; }
  return null;
}
function pageWork(F, route) {
  const sel = route.id && F.byId[route.id] ? route.id : window.innerWidth >= 900 ? firstItemId(F) : null;
  return `<h1 id="h1" tabindex="-1">Work <span class="n" data-testid="work-count">${F.loading ? '' : F.board.length + ' on the board'}</span>${F.loading ? '' : smk(F, 'board')}</h1>${lead('Every item the factory tracks, with its story. Pick one on the left to read it; nothing here runs anything.')}<div class="split">
  <section class="list" aria-label="Work board">${F.loading ? '<p class="empty">Loading…</p>' : `${filterChips(F)}${stageKey()}<div class="boardwide" data-testid="board">${groupedBoard(F, sel)}</div>`}</section>
  <aside class="pane" aria-label="Work item detail" data-testid="pane">${F.loading ? '<p class="empty">Loading…</p>' : itemPane(F, sel)}</aside></div>`;
}

const ROADMAP_WAITS = (F) => {
  const ap = F.approvals['factory-complete'], ch = F.changes['factory-complete'];
  const r1 = F.rounds.find((r) => r.id === 'R1');
  const q = () => (r1 ? { st: 'answered', txt: `answered ${r1.answeredAt ? dayTime(r1.answeredAt) : ''}` } : { st: 'pending', txt: 'pending' });
  return [
    ['Spec review and prototype approval', 'the read-only board and the first build wave', ap ? { st: 'answered', txt: `approved ${dayTime(ap.at)} in this browser` } : ch ? { st: 'changes', txt: 'changes requested' } : { st: 'pending', txt: 'pending: waiting for you' }],
    ['Live checks', 'live checks', q()], ['Funding and transport', 'the hub, the dispatcher and live checks', q()], ['Autonomy ceiling', 'the automatic mover (conductor)', q()], ['Interruption rules', 'the read-only board', q()], ['Usage reserve', 'the dispatcher', q()],
  ];
};
function roundPane(F, id) {
  const r = F.rounds.find((x) => x.id === id);
  if (!r) return '<p class="empty">Select a round on the left.</p>';
  const head = `<h2 id="pane-h" tabindex="-1">${esc(r.title)}</h2><p class="slug">${esc(r.id)}${r.item ? ' . item ' + esc(r.item) : ''} ${r.sample ? chip('sample', 'amber') : ''}</p>`;
  if (r.status === 'answered') {
    const a = r.answered;
    const qs = r.questions.map((q) => { const pick = a?.picks?.[q.id]; const ch = q.chosen ?? q.choices?.find((c) => c.id === pick?.id); return `<li><b>${esc(q.title)}</b><span class="ans">${ch ? esc(ch.label) + (ch.recommended ? ' (recommended)' : '') : a?.simulated ? 'answer file arrived (prototype control), choices not shown' : 'no answer'}</span>${q.note && !/^nachi \S+ \S+ answered /.test(q.note) ? `<span class="small">Note: ${esc(q.note)}</span>` : pick?.note ? `<span class="small">Note: ${esc(pick.note)}</span>` : ''}</li>`; }).join('');
    const when = r.answeredAt ? `${esc(dayTime(r.answeredAt))}` : a ? esc(dayTime(a.at)) : '';
    return `${head}<p class="tline">${chip('Answered', 'green', icon('ok', '', 12, 'var(--green)'))} by you, ${when}${r.sample ? ' (saved in this browser only)' : ''}</p><ol class="qa">${qs}</ol>
    ${r.file ? `<details class="orig"><summary>Where the answer is stored</summary><p class="small">Answer file: <code>${esc(r.file)}</code>. The factory carries on from it by itself; this board only reads it.</p><p><a class="xl" href="../../factory/vision/decisions/factory-decisions-round.html" target="_blank" rel="noopener">Open the decision page (a local file, not in git)</a></p></details>` : '<p class="small">Prototype: saved in this browser. The real build writes the decision file.</p>'}`;
  }
  const form = r.questions.map((q, n) => `<fieldset class="q"><legend>Question ${n + 1}: ${esc(q.title)}</legend>${q.choices.map((c) => `<label class="opt"><input type="radio" name="q-${esc(q.id)}" value="${esc(c.id)}" ${c.recommended ? 'checked' : ''}> <span>${esc(c.label)}${c.recommended ? ' ' + chip('recommended', 'blue') : ''}</span></label>`).join('')}<label class="free">Or write your own<textarea rows="2" maxlength="500" name="note-${esc(q.id)}" placeholder="Optional note (500 characters at most)"></textarea></label></fieldset>`).join('');
  return `${head}<p class="tline">${chip('Pending', 'amber', icon('need', '', 12, 'var(--amber)'))} ${r.kind === 'question' ? 'Claude asks you' : plural(r.questions.length, 'question', 'questions')}, about ${r.minutes} min</p>
  <form id="answer-form" data-round="${esc(r.id)}">${form}<div class="foot"><button type="submit" class="btn ask" ${F.disconnected ? 'disabled' : ''}>Save answer</button></div></form><p class="small">Prototype: the answer is saved in this browser. The real build writes the answer file, and this row disappears when the file appears.</p>`;
}
function pageDecisions(F, route) {
  const sel = route.id && F.rounds.some((r) => r.id === route.id) ? route.id : F.rounds[0]?.id;
  const waiting = F.needs.filter((r) => r.kind === 'approve' || r.kind === 'round' || r.kind === 'answer');
  return `<h1 id="h1" tabindex="-1">Decisions <span class="n" data-testid="dec-pending">${F.loading ? '' : waiting.length + ' waiting for you'}</span>${F.loading ? '' : smk(F, 'decisions')}</h1>${F.liveN && !F.loading ? `<p class="small" data-testid="dec-note">Needs you on Home counts ${F.needsN}: ${esc(F.needsSplit)}. Only the decisions are listed here; a live test is not a decision, it is in the Needs you list on Home.</p>` : ''}${lead('Your answers and approvals live here. Answer what waits for you; answered rounds stay as a record.')}<div class="split">
  <section class="list" aria-label="Decisions"><h2 class="sub">Waiting for you</h2>${waiting.length ? waiting.map((r) => deskCard(r, false)).join('') : '<p class="calm">' + icon('ok', '', 16, 'var(--green)') + '<span><b>No decision is waiting for you.</b></span></p>'}
  <h2 class="sub">Decision rounds</h2><div class="tscroll"><table class="tbl"><caption class="vh">Decision rounds</caption><thead><tr><th scope="col">Round</th><th scope="col">Item</th><th scope="col">Status</th><th scope="col">Questions</th><th scope="col">Answered</th></tr></thead><tbody>${F.rounds.map((r) => `<tr class="${sel === r.id ? 'sel' : ''}"><th scope="row"><a href="${H('decisions/' + r.id)}" ${sel === r.id ? 'aria-current="true"' : ''}>${esc(r.id)}</a>${r.sample ? ' ' + chip('sample', 'amber') : ''}</th><td>${esc(r.item ?? 'a Claude request')}</td><td>${chip(r.status === 'answered' ? 'Answered' : 'Pending', r.status === 'answered' ? 'green' : 'amber')}</td><td>${r.questions.length}</td><td>${r.answeredAt ? esc(dayTime(r.answeredAt)) : r.answered ? esc(dayTime(r.answered.at)) : '<span class="muted">not yet</span>'}</td></tr>`).join('') || '<tr><td colspan="5">No rounds yet.</td></tr>'}</tbody></table></div>
  ${more('Show more: what else waits on you (from the roadmap)', `<div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Wait</th><th scope="col">Needed for</th><th scope="col">Status</th></tr></thead><tbody>${ROADMAP_WAITS(F).map(([w, by, s]) => `<tr><th scope="row">${esc(w)}</th><td>${esc(by)}</td><td>${chip(s.txt, s.st === 'answered' ? 'green' : 'amber')}</td></tr>`).join('')}</tbody></table></div>
  <p class="small">These rows come from section 5 of the roadmap and the answered round R1. Approving on the approval page updates the first row.</p>`, 'roadmap')}</section>
  <aside class="pane" aria-label="Round detail" data-testid="pane">${roundPane(F, sel)}</aside></div>`;
}

const OUTCOME_WORD = { accepted: 'Accepted', unreviewed: 'Not accepted yet', reworked: 'Redone', abandoned: 'Dropped' };
const JF = [['all', 'All'], ['unreviewed', 'Not accepted'], ['accepted', 'Accepted'], ['reworked', 'Redone or dropped'], ['noitem', 'No work item']];
let JFILTER = 'all';
const jobMatch = (j, k) => k === 'all' || (k === 'noitem' ? !j.item : k === 'reworked' ? j.outcome === 'reworked' || j.outcome === 'abandoned' : j.outcome === k);
function jobPane(F, id) {
  const j = F.jobs.find((x) => x.id === id);
  if (!j) return '<p class="empty">Select a job on the left.</p>';
  const a = act(`job-${j.id}`, { kind: 'ask', title: `Check hub job ${jobId(j.id)}`, why: 'Claude opens the job on the hub, reads what it changed and says whether to accept it.', prompt: `Hub job ${j.id} (lane ${j.lane}, model ${j.model ?? 'unknown'}, ${mins(j.seconds)}, outcome in the ledger: ${j.outcome}). The ledger keeps no summary and no work item for it. Open it on the hub, read its patch, tell me what it did and which work item it belongs to, and whether to accept it (node tools/factory/ledger-hub.mjs ${jobId(j.id)} --outcome accepted). ${TAIL}` });
  return `<h2 id="pane-h" tabindex="-1">Hub job #${esc(jobId(j.id))}</h2><p class="slug">${esc(j.id)}</p>
  <dl class="kvs"><div><dt>Lane</dt><dd>${esc(j.lane)}</dd></div><div><dt>Model</dt><dd>${esc(j.model ?? 'unknown')}</dd></div><div><dt>Started</dt><dd>${esc(dayTime(j.at))}</dd></div><div><dt>Took</dt><dd>${mins(j.seconds)}</dd></div><div><dt>Output tokens</dt><dd>${j.tokensOut == null ? 'unknown' : num(j.tokensOut)}</dd></div><div><dt>Result</dt><dd>${OUTCOME_WORD[j.outcome] ?? esc(j.outcome)}${j.sampleOutcome ? ' (sample)' : ''}</dd></div></dl>
  <h3>Work item</h3><p>${j.item ? `<a href="${H('work/' + j.item)}">${esc(j.item)}</a> ${chip('sample', 'amber')} ` : '<span class="nl">not linked</span> '}${esc(j.itemSource)}</p><h3>Patch summary</h3><p class="muted">Not recorded. The ledger keeps the job number only, not a summary or the patch.</p>
  <div class="foot">${j.outcome === 'accepted' ? '' : askBtn(a, 'Ask Claude to check it')}</div>`;
}
function pageJobs(F, route) {
  const sel = route.id && F.jobs.some((j) => j.id === route.id) ? route.id : F.jobs[0]?.id;
  const L = F.ledgerBy, N = F.ledgerN;
  const list = F.jobs.filter((j) => jobMatch(j, JFILTER));
  const noitem = N - F.jobs.filter((j) => j.item).length;
  const cnt = { all: N, unreviewed: L.unreviewed ?? 0, accepted: L.accepted ?? 0, reworked: (L.reworked ?? 0) + (L.abandoned ?? 0), noitem };
  const stale = F.hub.ok ? '' : ` Last known, ${capAgeNow()} ago.`;
  return `<h1 id="h1" tabindex="-1">Jobs <span class="n" data-testid="jobs-total">${N} in the ledger${F.hub.ok ? '' : ', last known'}</span>${smk(F, 'jobs')}</h1>
  ${F.hub.ok ? '' : `<p class="warnline">${icon('fail', '', 14, 'var(--red)')}The hub does not answer. The counts below are the last ones the factory kept, ${capAgeNow()} ago.</p>`}
  ${lead('Small tasks the Runner Hub helper workers did for the factory. Look at the ones not accepted yet; nothing here runs anything.')}
  <p class="kv"><span><b>${L.accepted ?? 0}</b> accepted</span><span><b>${L.unreviewed ?? 0}</b> not accepted yet</span><span><b>${(L.reworked ?? 0) + (L.abandoned ?? 0)}</b> redone or dropped</span><span class="muted">of ${N} jobs in the whole ledger (hub status as of ${T_SNAP()}).${stale}</span></p>
  <p class="small" data-testid="accepted-def"><b>Accepted</b> means a person told the ledger that the helper's patch was taken into the code. <b>Not accepted yet</b> means nobody has said so. A person links each job to its work item by hand until the job trailer (see the design preview below) exists.</p>
  <div class="split"><section class="list" aria-label="Recent hub jobs"><div class="chips" role="group" aria-label="Filter jobs">${JF.map(([k, l]) => `<button type="button" class="fchip" data-jfilter="${k}" aria-pressed="${JFILTER === k}">${l} <b data-testid="jchip-${k}">${cnt[k]}</b></button>`).join('')}</div>
  <p class="small" data-testid="jobs-listed">Listed here: ${list.length} of ${JFILTER === 'all' ? N : cnt[JFILTER]}. The snapshot keeps only the latest ${F.jobsListed} of ${N} jobs; the counts above cover all of them.</p>
  <div class="tscroll"><table class="tbl jobs"><caption class="vh">Latest hub jobs</caption><thead><tr><th scope="col">Job</th><th scope="col">Lane and model</th><th scope="col">Result</th><th scope="col">Took</th><th scope="col">Work item</th></tr></thead><tbody>${list.map((j) => `<tr class="${sel === j.id ? 'sel' : ''}"><th scope="row"><a href="${H('jobs/' + j.id)}" ${sel === j.id ? 'aria-current="true"' : ''}>#${esc(jobId(j.id))}</a> <span class="muted">${esc(ago(j.at).replace(' before capture', ''))}</span></th><td>${esc(j.lane)}, ${esc((j.model ?? 'unknown').replace('claude-', ''))}</td><td>${chip(OUTCOME_WORD[j.outcome] ?? j.outcome, j.outcome === 'accepted' ? 'green' : j.outcome === 'unreviewed' ? 'amber' : '')}${j.sampleOutcome ? ' <span class="muted">(sample)</span>' : ''}</td><td class="nw">${mins(j.seconds)}</td><td>${j.item ? `<a href="${H('work/' + j.item)}">${esc(short(j.item, 3))}</a> <span class="muted">(sample)</span>` : '<span class="nl">not linked</span>'}</td></tr>`).join('') || `<tr><td colspan="5">No job among the latest ${F.jobsListed} matches.</td></tr>`}</tbody></table></div>
  <p class="small">${F.conductorOn ? 'Sample: a finished automatic mover would link each job to its work item.' : `Work item is <b>not linked</b> for every row: the ledger writes no work item for a hub job (${E.hub?.autoRows ?? '?'} automatic rows in the evidence report, all without one), so a person has to link them by hand.`}</p>
  <details class="more preview" data-testid="more-jobs-design"><summary>Show more: how a job will be tied to its work item (design preview)</summary><div class="mbody"><section aria-labelledby="h-w4"><h2 id="h-w4" class="sub">Design preview ${chip('planned, not built', 'amber')} ${pk('W4')}</h2><p>How a job would be tied to a work item: the job's commit carries a trailer, and the request id names the item.</p>
  <pre class="code">fix: guard the queue counter reset

Hub-Job: 105236
Work-Item: import-popup</pre>
  <div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Job</th><th scope="col">Lane</th><th scope="col">Work item</th><th scope="col">Result</th></tr></thead><tbody><tr><th scope="row">#105236 ${chip('sample', 'amber')}</th><td>claude-it-sonnet</td><td>import-popup (sample)</td><td>${chip('Accepted: patch lines found in the merge (sample)', 'green')}</td></tr></tbody></table></div><p class="small">The result would be worked out from the merge diff. Today it is typed by hand, which is why ${L.unreviewed ?? 0} jobs wait.</p></section></div></details></section>
  <aside class="pane" aria-label="Job detail" data-testid="pane">${jobPane(F, sel)}</aside></div>`;
}

// evidence
const EF = [['all', 'All'], ['fail', 'Failed'], ['unproven', 'Recorded, unproven'], ['noev', 'No evidence to open']];
let EFILTER = 'all';
const efMatch = (r, k) => k === 'all' || (k === 'fail' && r.state === 'fail') || (k === 'unproven' && r.state === 'pass' && !r.proven) || (k === 'noev' && !EV_RESOLVES(r.ev.kind));
function matrixHtml() {
  const M = B?.matrix;
  if (!M) return '<p class="empty">The screenshot matrix is generated at build time. It is not generated yet: run <code>node build.mjs</code> in docs/prototypes/factory-board.</p>';
  const rows = M.screens.map((s) => `<tr><th scope="row">${esc(s.label)}</th>${M.states.map((st) => { const got = M.viewports.filter((v) => M.planned[`${s.key}|${st.key}|${v}`]); const have = M.viewports.filter((v) => B.shots?.cells?.[`${s.key}|${st.key}|${v}`]); return `<td>${got.length ? `<button type="button" class="mcell ${have.length === M.viewports.length ? 'all' : 'some'}" data-cell="${s.key}|${st.key}" aria-label="${esc(s.label)}, ${esc(st.label)}: covered at ${got.join(', ')}. Open the screenshots">${M.viewports.map((v) => `<i class="${got.includes(v) ? 'on' : ''}"></i>`).join('')}<span class="vh">covered</span></button>` : `<span class="mcell none" title="Not covered"><span class="mx">not covered</span></span>`}</td>`; }).join('')}</tr>`).join('');
  const total = M.screens.length * M.states.length * M.viewports.length, cov = Object.keys(M.planned).length;
  return `<p class="small">Each square is one viewport (${M.viewports.join(', ')} px wide). A filled square is a screenshot taken at build time; an empty one was not taken. ${cov} of ${total} combinations are covered. ${B.shots ? '' : 'Thumbnails are not generated yet.'}</p><div class="tscroll"><table class="tbl matrix"><thead><tr><th scope="col">Screen</th>${M.states.map((st) => `<th scope="col">${esc(st.label)}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table></div>`;
}
function evGroups(f) {
  if (!f.length) return '<p class="empty">No record matches.</p>';
  const by = new Map();
  f.forEach((r) => { if (!by.has(r.item)) by.set(r.item, []); by.get(r.item).push(r); });
  return `<ul class="egroups">${[...by.entries()].map(([item, rs]) => {
    const nf = rs.filter((r) => r.state === 'fail').length, np = rs.filter((r) => r.proven).length;
    const status = nf ? chip(nf + ' failed', 'red', icon('fail', '', 11, 'var(--red)')) : np === rs.length ? chip('all proven', 'green') : np ? chip(np + ' of ' + rs.length + ' proven', 'amber') : chip('none proven', 'unproven');
    const rows = rs.map((r) => `<tr><th scope="row">${esc(gateText(r.name))}</th><td>${checkChip(r)}</td><td>${r.ev.href ? `<a class="xl" href="${esc(r.ev.href)}" target="_blank" rel="noopener">${esc(cut(r.ev.text, 40))}</a>` : '<span class="muted">nothing to open</span>'}</td></tr>`).join('');
    return `<li><details class="eitem" data-testid="evidence-item"><summary><a href="${H('work/' + item)}">${esc(CUR?.byId?.[item]?.ktitle ?? short(rs[0].title, 6))}</a>${rs[0].sample ? ' ' + chip('sample', 'amber') : ''}<span class="ec">${plural(rs.length, 'check', 'checks')}</span>${status}</summary><div class="tscroll"><table class="tbl"><caption class="vh">Checks of this work item</caption><thead><tr><th scope="col">Check</th><th scope="col">Result</th><th scope="col">Evidence</th></tr></thead><tbody>${rows}</tbody></table></div></details></li>`;
  }).join('')}</ul>`;
}
function pageEvidence(F) {
  const recs = rowsRecorded(F);
  const f = recs.filter((r) => efMatch(r, EFILTER));
  const failed = recs.filter((r) => r.state === 'fail');
  const rr = recs.filter((r) => EV_RESOLVES(r.ev.kind)).length;
  const sampleN = recs.filter((r) => r.sample).length;
  return `<h1 id="h1" tabindex="-1">Evidence <span class="n" data-testid="evidence-count">${recs.length} check records</span>${smk(F, 'evRecs')}</h1>${lead('Every check the factory recorded, and whether it can be proven. Open the failed ones first.')}<p class="lede">${recs.length} check records across ${F.items.length} work items${sampleN ? ` (${sampleN} ${sampleN === 1 ? 'is' : 'are'} sample)` : ''}, from work item files as of ${T_REPO()}. ${rr} have evidence a reader can open; ${recs.length - rr} are a label only. The factory does not record which version of the code a pull request merged, so no record can be matched to what was merged ${pk('W2')}.</p>
  <section aria-labelledby="h-g"><h2 id="h-g" class="sub">Checks</h2><div class="chips" role="group" aria-label="Filter checks">${EF.map(([k, l]) => `<button type="button" class="fchip" data-efilter="${k}" aria-pressed="${EFILTER === k}">${l} <b data-testid="echip-${k}">${recs.filter((r) => efMatch(r, k)).length}</b></button>`).join('')}</div>
  ${evGroups(f)}</section>
  <section aria-labelledby="h-f"><h2 id="h-f" class="sub">Failures</h2><p class="lede" data-testid="fail-lede">${failed.length} failed check records. ${failed.length === 0 ? 'Nothing failed.' : F.failReason ? 'The sample failure has a recorded reason; the others do not.' : `<b>${failed.length} of ${failed.length}</b> have no recorded reason today: the failing step, the kind of failure and the last lines are not recorded. ${pk('W1')}`}</p>
  ${failed.length ? `<ul class="plain">${failed.map((r) => { const fr = F.failReason && F.failReason.item === r.item ? F.failReason : null; return `<li><a href="${H('work/' + r.item)}">${esc(F.byId[r.item]?.ktitle ?? short(r.title, 6))}</a>: ${esc(gateText(r.name))}, ${esc(dayTime(r.at))}${r.sample ? ' ' + chip('sample', 'amber') : ''}${fr ? `. ${esc(fr.step)}, ${esc(fr.klass)}: <code>${esc(fr.log.join(' | '))}</code>` : ''}</li>`; }).join('')}</ul>` : ''}</section>
  ${more('Show more: screens and states of this prototype', `<section aria-labelledby="h-m"><h2 id="h-m" class="sub">Screens and states</h2><p class="lede">Which screens of this prototype were screenshotted, at which width, in which state. Generated at build time with a headless browser. It describes this prototype only; the production product's criteria are in section 3 of the spec and are not shown as done.</p>${matrixHtml()}</section>`, 'matrix')}`;
}

function healthRows(F) {
  const blind = F.problems.filter((p) => p.cls === 'blind'), notes = F.problems.filter((p) => p.cls === 'note');
  const card = (t, why, rec, a, path, tone, btn, sample) => `<div class="drow ${tone}" data-testid="problem-row"><div class="dt"><b>${esc(t)}</b>${sample ? ' ' + chip('sample', 'amber') : ''}<span>${esc(why)}</span>${rec ? `<span class="tm">Recovery: ${esc(rec)}</span>` : ''}</div>${a ? actBtn(a, btn) : path ? `<a class="btn" href="${H(path)}">Open</a>` : ''}</div>`;
  const blk = F.blocked.map((r) => card(r.title, r.why, r.rec, r.act, r.item ? 'work/' + r.item : null, 'blk', r.btn, r.sample)).join('');
  const bl = blind.map((p) => card(p.t, p.d, null, p.a, null, '', 'Ask Claude', F.sample)).join('');
  const nt = notes.map((p) => card(p.t, p.d, null, p.a, null, '', 'Ask Claude', F.sample)).join('');
  const sec = (h, n, tid, body, hint) => (n ? `<h3>${h} <span class="n" data-testid="${tid}">${n}</span></h3>${hint ? `<p class="small">${hint}</p>` : ''}${body}` : '');
  return sec('Stuck', F.blockedN, 'health-blocked', blk, 'Stopped and cannot go on by itself.') + sec('Blind spots', F.blindN, 'health-blind', bl, 'A source or the checker that watches for stops cannot be read, so some numbers show unknown and Stuck cannot be known. Nothing is known to be stopped.') + sec('Notes', F.noteN, 'health-notes', nt, 'Worth knowing. They block nothing.')
    || `<p class="calm">${icon('ok', '', 16, 'var(--green)')}<span><b>Nothing is stopped.</b> Some things cannot be seen from this PC; they are listed under Sources and blind spots.</span></p>`;
}
function ifItStops() {
  return `<section aria-labelledby="h-stop" class="stop" data-testid="if-it-stops"><h2 id="h-stop" class="sub">If it stops</h2>
  <div class="two"><div><h3>What the factory is</h3><p>A set of programs on this PC and on the shared hub. Work items are files in git. A ledger records hub jobs. A watchdog looks every 10 minutes. The automatic mover (the conductor) that would move work along by itself is not built ${pk('W3')}, so you start each step.</p>
  <h3>What stopped looks like</h3><ul class="plain"><li>The state line on Overview says Stuck and names what stopped.</li><li>Health says the hub does not answer, or the banner says Disconnected.</li><li>Health lists the watchdog as silent for more than 30 min.</li><li>A number shows unknown with its age instead of a figure.</li></ul></div>
  <div><h3>Who restarts what</h3><div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Part</th><th scope="col">Restarted by</th></tr></thead><tbody><tr><th scope="row">Housekeeping task</th><td>The watchdog, by itself (allowed action 1 of 2)</td></tr><tr><th scope="row">Local hub</th><td>The watchdog, by itself (allowed action 2 of 2)</td></tr><tr><th scope="row">Watchdog</th><td>Nobody. You ask Claude to find why; it reads the task and its log and changes nothing.</td></tr><tr><th scope="row">Remote hub</th><td>Nobody here. Check the hub machine, then reload.</td></tr><tr><th scope="row">GitHub unreadable</th><td>Nobody. It clears by itself after a few minutes.</td></tr><tr><th scope="row">This page's server</th><td>You, then reload the page.</td></tr></tbody></table></div>
  <h3>What you do</h3><ol class="plain"><li>Open Overview and read the state line.</li><li>Press Ask Claude to look into it on the row. Claude reads logs and says the cause. It changes nothing without your word.</li><li>Only the two allowed restarts happen by themselves. Everything else waits for you.</li></ol></div></div></section>`;
}
function pageHealth(F) {
  const w = F.watch;
  const gh = F.gh === 'ok';
  const src = [
    ['Work item files', 'ok', `${S.items.length} read at capture${R.factoryComplete ? ', plus factory-complete read at build time' : ''}`], ['GitHub', gh ? 'ok' : 'bad', gh ? 'pull requests and runs read' : 'rate limited, numbers show unknown'],
    ['Remote hub', F.hub.ok ? 'ok' : 'bad', F.hub.ok ? 'reachable' : `does not answer. Last known ${capAgeNow()} ago`], ['Local hub', S.hubs.local?.reachable && F.hub.ok ? 'ok' : 'bad', S.hubs.local?.reachable && F.hub.ok ? 'reachable' : 'not reachable'],
    ['Watchdog', F.dogMin != null && F.dogMin > 30 ? 'bad' : 'ok', F.dogMin == null ? 'no run found' : `last run ${Math.round(F.dogMin)} min before capture, every 10 min`], ['Automatic mover (conductor)', F.conductorOn ? 'ok' : 'blind', F.conductorOn ? 'sample: on' : 'not built, so nothing plans or moves items'],
    ['Cloud threads', 'blind', 'cannot be seen from this PC'], ['Your own Claude quota', 'blind', 'not readable: the hub reports only its own lane load; no source for your account exists'], ['Head commit of pull requests', 'blind', 'not captured'],
  ];
  if (F.loading || F.disconnected || F.firstRun || F.sc === 'healthy') src.forEach((s) => { if (s[1] !== 'blind') { s[1] = 'blind'; s[2] = F.loading ? 'unknown: the first read is still running' : F.disconnected ? 'unknown: the local server does not answer, so this is only the last capture' : 'unknown: this is an invented preview, so nothing was read'; } });
  const sIc = { ok: ['ok', 'var(--green)', 'Read'], bad: ['fail', 'var(--red)', 'Failed'], blind: ['unk', 'var(--muted)', 'Blind'] };
  const dog = w ? Object.entries(w.counts).map(([k, v]) => `<tr><th scope="row">${esc({ 'dead-record': 'Old session files, ignored', 'intentional-idle': 'Waiting on purpose', 'healthy-long-run': 'Long run, looks fine', 'task-info': 'Scheduled tasks seen' }[k] ?? k.replace(/-/g, ' '))}</th><td>${v}</td></tr>`).join('') : '';
  const C = F.conductorOn ? F : null, Rl = F.conductorOn ? F.real : F;
  const planTbl = (P, label, sample) => `<div class="plancol"><h3>${label}${sample ? ' ' + chip('sample', 'amber') : ''}</h3><div class="tscroll"><table class="tbl plan"><caption class="vh">${label}</caption><thead><tr><th scope="col">Move</th><th scope="col">Kind</th><th scope="col">Level</th><th scope="col">State</th></tr></thead><tbody>${P.plan.map((r) => `<tr><th scope="row">${esc(r.text)}${r.detail ? `<span class="small">${esc(cut(r.detail, 90))}</span>` : ''}</th><td>${chip(r.kind, { auto: 'blue', claude: 'purple', you: 'amber', wait: '' }[r.kind])}</td><td>${r.lvl}</td><td>${esc({ manual: 'manual: nobody does it by itself', done: 'done', queued: 'queued', you: 'waiting for you', waiting: 'waiting' }[r.state])}</td></tr>`).join('')}</tbody></table></div>
  <p class="small">Marked merged, not verified: <b>${P.mergedUnv.length}</b>. Stale: <b>${P.stale.length}</b>. Needs you: <b>${P.needsN}</b>.${sample ? ' All invented.' : ''}</p></div>`;
  const ladder = `<ol class="ladder" aria-label="Autonomy ladder">${F.ladder.map(([l, t, p, rel]) => `<li class="${l === 'L3' ? 'ceil' : ''} ${F.conductorOn && l === 'L1' ? 'cur' : ''}"><b>${l}</b><span>${esc(t)}</span><span class="small">Proof: ${esc(p)}. ${esc(rel)}.</span>${l === 'L3' ? '<span class="tag">your ceiling</span>' : ''}${F.conductorOn && l === 'L1' ? '<span class="tag">sample level</span>' : ''}</li>`).join('')}</ol>`;
  const u = F.usage;
  const bar = (n, v) => (!F.usageKnown ? `<li><span>${n}</span><b>unknown</b><span class="small">${F.hub.ok || v == null ? 'The hub did not report it.' : `Last known ${v}%${F.usageSample ? ' (sample)' : ''}, ${capAgeNow()} ago. The hub does not answer.`}</span></li>` : `<li><span>${n}</span><b>${v}%</b><span class="track" role="img" aria-label="${n}: ${v}% of hub lane load"><i style="width:${v}%"></i></span>${F.usageSample ? '<span class="small">sample</span>' : ''}</li>`);
  return `<h1 id="h1" tabindex="-1">Health <span class="n" data-testid="health-count">${F.loading ? '' : F.unhealthy + (F.unhealthy === 1 ? ' problem' : ' problems')}</span>${F.loading ? '' : smk(F, 'health')}</h1>
  ${lead('Is anything stuck or unreadable? Read Problems now first; the rest explains how the factory recovers and what is planned.')}
  <section aria-labelledby="h-p"><h2 id="h-p" class="sub">Problems now</h2>${F.loading ? '<p class="empty">Loading…</p>' : healthRows(F)}</section>
  <div class="two"><section aria-labelledby="h-s"><h2 id="h-s" class="sub">Sources and blind spots</h2><ul class="srcs">${src.map(([n, k, d]) => `<li>${icon(sIc[k][0], '', 15, sIc[k][1])}<span><b>${n}</b> <span class="muted">${sIc[k][2]}:</span> ${esc(d)}</span></li>`).join('')}</ul></section>
  <section aria-labelledby="h-u" data-testid="hub-load"><h2 id="h-u" class="sub">Hub lane load (proxy)</h2><ul class="bars">${bar('Last 5 hours', u.five)}${bar('Last 7 days', u.week)}</ul><p class="small">How busy the hub's Claude lanes are, read from the hub's status file at capture. It is not your Claude quota.</p><p><b>Your own Claude quota:</b> not readable. No file or endpoint on this PC reports it, so the board does not guess. The reserve rule you chose: the dispatcher, once built ${pk('W8')}, holds new Claude requests while hub lane load is above 90%. That is a rule, not a prediction of when anything runs.</p></section></div>
  ${more('Show more: how the factory recovers, what runs now, the automatic mover, threads and open pull requests', `  ${ifItStops()}
  <section aria-labelledby="h-c"><h2 id="h-c" class="sub">Automatic mover (conductor) and autonomy</h2><p class="lede">Today the automatic mover is <b>not built</b> ${pk('W3')}, so every move is manual. The plan below is what it would do now, worked out from the real work items. Level today: ${esc(F.level)}. The ceiling you chose: ${F.ceiling}.</p>${ladder}<div class="plans">${planTbl(Rl, 'Today (real)', false)}${C ? planTbl(C, 'Automatic mover on (preview)', true) : ''}</div></section>
<section aria-labelledby="h-n"><h2 id="h-n" class="sub">Running now</h2>${F.loading ? '' : runLines(F)}</section>
  <section aria-labelledby="h-t"><h2 id="h-t" class="sub">Threads and sessions</h2>${F.threads.length ? `<div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Name</th><th scope="col">Where it runs</th><th scope="col">Last activity</th><th scope="col">State</th></tr></thead><tbody>${F.threads.map((t) => `<tr><th scope="row">${esc(t.name)} ${chip('sample', 'amber')}</th><td>${esc(t.where)}</td><td>${esc(t.last)}</td><td>${chip(t.state, t.state === 'silent' ? 'red' : t.state === 'recovered' ? 'blue' : t.state === 'working' ? 'green' : '', t.state === 'silent' ? icon('fail', '', 11, 'var(--red)') : '')}</td></tr>`).join('')}</tbody></table></div>` : `<p>Names, places and last activity of single threads are <b>not captured</b> ${pk('W2')}. What the watchdog counted at ${w ? esc(dayTime(w.at)) : 'an unknown time'}:</p>${dog ? `<table class="tbl narrow"><tbody>${dog}</tbody></table>` : '<p class="empty">No data.</p>'}<p class="small">Open actions: ${w ? w.open : 'unknown'}. Work items link ${S.items.filter((i) => i.links?.thread).length} thread(s); their state is not observed.</p>`}</section>
  <section aria-labelledby="h-r"><h2 id="h-r" class="sub">Recovery log</h2><p class="small">The watchdog may take only 2 allowed actions today: restart the housekeeping task and start the hub.</p>${F.recoveryLog.length ? `<div class="tscroll"><table class="tbl"><thead><tr><th scope="col">When</th><th scope="col">What it did</th><th scope="col">Outcome</th><th scope="col"></th></tr></thead><tbody>${F.recoveryLog.map((r) => `<tr><td>${esc(dayTime(r.at))}${r.sample ? ' ' + chip('sample', 'amber') : ''}</td><th scope="row">${esc(r.what)}</th><td>${esc(r.outcome)}</td><td>${store.events.some((e) => e.type === 'recovery-ack' && e.what === r.what) ? chip('Acknowledged', 'green') : `<button type="button" class="btn" data-ack="${esc(r.what)}" ${F.disconnected ? 'disabled' : ''}>Acknowledge</button>`}</td></tr>`).join('')}</tbody></table></div>` : `<p>No recovery action in the last watchdog run (${w ? esc(dayTime(w.at)) : 'unknown'}). Nothing needed one.</p>`}</section>
  <section aria-labelledby="h-o"><h2 id="h-o" class="sub">Open pull requests</h2>${gh ? `<ul class="plain">${S.openPrs.map((p) => `<li>${ext(prUrl(p.number), `#${p.number} ${cut(p.title, 60)}`)} <span class="muted">${p.draft ? 'draft' : p.checks.total === 0 ? 'no checks' : p.checks.done < p.checks.total ? `${p.checks.done}/${p.checks.total} done` : p.checks.failed ? `${p.checks.failed} failed` : 'passed'}</span></li>`).join('')}</ul>` : `<p class="empty">Open pull requests: unknown, GitHub could not be read. Last known at capture: ${S.openPrs.length}.</p>`}</section>`, 'health-more', F.conductorOn)}`;
}

function trendSlot(label, fill) { return `<li class="slot"><b>${label}</b><span class="empty-trend" role="img" aria-label="No trend yet">no trend yet</span><span class="small">${fill}</span></li>`; }
function pageEfficiency(F) {
  const lanes = R.ledgerLanes ?? [];
  const lt = lanes.filter((l) => l.n >= 5);
  const tok = S.factoryStatus?.ledger?.tokensTotal;
  const sp = F.speed.map(([n, m, limit]) => (F.gh !== 'ok' ? `<tr><th scope="row">${n}</th><td colspan="3">unknown, GitHub could not be read. Last known: slowest 1 in 10 ${mins(m.p90)}</td></tr>` : `<tr><th scope="row">${n}</th><td><b>${mins(m.p90)}</b> slowest 1 in 10${F.speedSample ? ' (sample)' : ''}</td><td>typical ${mins(m.median)}</td><td>limit ${Math.round(limit / 60)} min, n = ${m.n} runs</td></tr>`)).join('');
  return `<h1 id="h1" tabindex="-1">Efficiency</h1>${lead('How fast the checks are and how much the factory does by itself. There is one snapshot so far, so there are no trends yet.')}
  <div class="two"><section aria-labelledby="h-sp"><h2 id="h-sp" class="sub">Speed</h2><table class="tbl"><tbody>${sp}<tr><th scope="row">Local run before push</th><td colspan="3"><b>8 to 10 min</b> for a full run, target 5 min. Not measured by this board ${pk('S3')}. n = not recorded.</td></tr></tbody></table></section>
  <section aria-labelledby="h-co"><h2 id="h-co" class="sub">Cost</h2><ul class="plain"><li>Hub tokens recorded in the ledger: <b>${tok != null ? num(tok) : 'unknown'}</b> (all lanes, ${S.ledger.entries} jobs)</li><li>Hub cost in money: <b>unknown</b>. Needs a dated price table.</li><li>Claude session cost: <b>not recorded</b>. No file on this PC keeps it.</li><li>Cost per verified outcome: <b>unknown</b>. Needs both of the above and verified outcomes ${pk('E4')}.</li></ul></section></div>
  <div class="two"><section aria-labelledby="h-hu"><h2 id="h-hu" class="sub">Human touches and AI operations avoided</h2><ul class="plain"><li>Routine touches by you: <b>unknown</b>. No touch log exists ${pk('A6')}.</li><li>AI operations avoided: <b>unknown</b> until the automatic mover records what it did by itself ${pk('W3')}.</li><li>Check records written by a tool: ${(E.gates?.bySource?.['tool:prepush'] ?? 0) + (E.gates?.bySource?.['tool:sync'] ?? 0)} of ${E.gates?.total ?? '?'} in the evidence report (every attempt, so more than the current checks on Evidence); ${E.gates?.bySource?.backfill ?? 0} were written afterwards from notes.</li></ul></section>
</div>
  ${more('Show more: accept rate per lane, learning and trends', `  <section aria-labelledby="h-ac"><h2 id="h-ac" class="sub">Hub accept rate per lane</h2>${lanes.length ? `<div class="tscroll"><table class="tbl"><caption class="vh">Accept rate per lane</caption><thead><tr><th scope="col">Lane</th><th scope="col">Rows</th><th scope="col">Accepted</th><th scope="col">Redone or dropped</th><th scope="col">Not reviewed</th><th scope="col">Accept rate</th></tr></thead><tbody>${lanes.map((l) => { const rev = l.accepted + l.reworked + l.abandoned + (l.rejected ?? 0); return `<tr><th scope="row">${esc(l.lane)}</th><td>${l.n}</td><td>${l.accepted}</td><td>${l.reworked + l.abandoned}</td><td>${l.unreviewed}</td><td>${rev ? Math.round((l.accepted / rev) * 100) + '% of ' + rev + (rev < 3 ? ' (too few)' : '') : 'no reviewed row'}</td></tr>`; }).join('')}</tbody></table></div><p class="small">From both ledger files, read at build time (${esc(R.ledgerRead ?? '')}). Counts only.</p>` : '<p class="empty">The ledger could not be read at build time.</p>'}</section>  <section aria-labelledby="h-le"><h2 id="h-le" class="sub">Learning</h2><p>Routing suggestions need 5 ledger rows per task type. The ledger has no usable task type yet, so lanes with 5 or more rows stand in: <b>${lt.length}</b> of ${lanes.length}${lt.length ? ' (' + lt.map((l) => esc(l.lane)).join(', ') + ')' : ''}. Until then the model policy table decides.</p></section>
  <section aria-labelledby="h-tr"><h2 id="h-tr" class="sub">Trends</h2><ul class="slots">${trendSlot('Faster (PR check, full CI)', 'Fills from daily snapshots. A sparkline appears at 3 or more points; none are stored yet.')}${trendSlot('Cheaper (tokens per merged outcome)', `Needs 20 merged outcomes with tokens ${pk('E4')}.`)}${trendSlot('More autonomous (human touches)', `Needs the touch log ${pk('A6')} and the retrospective baseline.`)}${trendSlot('Fewer failures by kind', `Needs a kind of failure on every failed check ${pk('W1')}, then a weekly report.`)}</ul>
  <p class="small"><b>Snapshot history slot (design):</b> one JSON file per day, <code>%LOCALAPPDATA%\\Unravis\\factory\\snapshots\\YYYY-MM-DD.json</code>. Today there is one capture (${esc(dayTimeFull(S.capturedAt))}).</p></section>`, 'eff-more')}`;
}

const AF = [['all', 'All'], ['you', 'You'], ['factory', 'Factory']];
let AFILTER = 'all';
const REQ_ST = { queued: ['Queued', 'idle'], working: ['Working', 'run'], needs: ['Needs you', 'need'], done: ['Done', 'ok'], failed: ['Failed', 'fail'] };
function pageActivity(F) {
  const feed = F.feed.filter((f) => AFILTER === 'all' || (AFILTER === 'you' ? f.who === 'You' : f.who === 'Factory'));
  const lim = 40;
  const reqs = F.requests.map((r) => { const st = REQ_ST[r.status]; return `<li class="req"><p>${icon(st[1], '', 15)}<b>${esc(cut(r.title, 70))}</b> ${chip(st[0])}</p><p class="small">${r.kind === 'run' ? 'Saved only: nothing was run.' : `Saved, not sent: nothing starts it yet. The dispatcher that would is not built ${pk('W8')}; it would hold requests while the hub lanes are above 90%.`} Request file in the real build: <code>%LOCALAPPDATA%\\Unravis\\factory\\requests\\${esc(r.rid)}.json</code></p><div class="seg" role="group" aria-label="Preview this request as"><span class="small">Prototype only: show as</span>${Object.entries(REQ_ST).map(([k, v]) => `<button type="button" class="seg-b" data-rst="${r.rid}|${k}" aria-pressed="${r.status === k}">${v[0]}</button>`).join('')}</div></li>`; }).join('');
  return `<h1 id="h1" tabindex="-1">Activity <span class="n" data-testid="activity-count">${F.touches} done in this browser</span></h1>${lead('What you and the factory did, newest first. Requests you saved are listed on the right.')}<p class="small">Times are UTC. The real data was captured ${esc(dayTimeFull(S.capturedAt))}. A row marked "recorded after the capture" happened later than that and is not in the snapshot figures.</p><div class="split"><section class="list" aria-label="Activity log"><div class="chips" role="group" aria-label="Filter activity">${AF.map(([k, l]) => `<button type="button" class="fchip" data-afilter="${k}" aria-pressed="${AFILTER === k}">${l}</button>`).join('')}</div>
  <ol class="feed" data-testid="feed">${feed.slice(0, lim).map((f) => `<li class="${f.mine ? 'mine' : ''}"><span class="t">${esc(dayTime(f.at))}</span><span class="w">${f.who}</span><span class="x">${f.item ? `<a href="${H('work/' + f.item)}">${esc(f.text)}</a>` : esc(f.text)}${f.n > 1 ? ` <span class="rep">(${f.n} times)</span>` : ''}${f.after ? ` <span class="after">${f.after}</span>` : ''}</span></li>`).join('') || '<li class="empty">No events yet.</li>'}</ol>${feed.length > lim ? `<p class="small">Showing the latest ${lim} of ${feed.length}.</p>` : ''}</section>
  <aside class="pane" aria-label="Your requests" data-testid="pane"><h2 id="pane-h" tabindex="-1">Your requests <span class="n">${F.requests.length}</span></h2>${reqs ? `<ul class="reqs">${reqs}</ul>` : '<p class="empty">No request yet. Use Ask Claude, or any Ask button, and it appears here.</p>'}</aside></div>`;
}
