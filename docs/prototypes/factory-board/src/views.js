// views.js: every page is a pure function of the model F plus the route.
let PV = 'real';
let FILTER = 'all';
const H = (p) => `#/${p}${PV !== 'real' ? `?pv=${PV}` : ''}`;
const chip = (text, tone = '', ic = '') => `<span class="chip ${tone}">${ic}${esc(text)}</span>`;
const TRUTH_UI = {
  verified: ['ok', 'green', 'var(--green)'], 'merged-unverified': ['fail', 'red', 'var(--red)'], failing: ['fail', 'red', 'var(--red)'], 'waiting-you': ['need', 'amber', 'var(--amber)'],
  'in-progress': ['run', 'blue', 'var(--blue)'], stale: ['stale', 'amber', 'var(--amber)'], absorbed: ['idle', '', 'var(--muted)'],
};
const truthChip = (i) => { const u = TRUTH_UI[i.truth]; return chip(truthWords[i.truth], u[1], icon(u[0], '', 12, u[2])); };
const stageDots = (it) => `<span class="dots" role="img" aria-label="Stages: ${ORDER.map((s) => `${STAGE_NAME[s]} ${it.stages[s]}`).join(', ')}">${ORDER.map((s) => `<i title="${STAGE_NAME[s]}: ${it.stages[s]}">${dotSvg(dotKind(it.stages[s]), 10)}</i>`).join('')}</span>`;
const FILTERS = [['needs', 'Needs you'], ['blocked', 'Blocked'], ['merged', 'Merged, not verified'], ['progress', 'In progress'], ['all', 'All']];
const inFilter = (i, f) => f === 'all' || (f === 'needs' && i.truth === 'waiting-you') || (f === 'blocked' && (i.blockers.length || i.truth === 'failing')) || (f === 'merged' && i.truth === 'merged-unverified') || (f === 'progress' && (i.truth === 'in-progress' || i.truth === 'stale'));
const GROUPS = [['waiting-you', 'Needs you'], ['failing', 'Failing'], ['merged-unverified', 'Merged, not verified'], ['stale', 'Stale'], ['in-progress', 'In progress'], ['absorbed', 'Absorbed'], ['verified', 'Verified']];
const filterChips = (F) => `<div class="chips" role="group" aria-label="Filter the work board">${FILTERS.map(([k, l]) => { const n = F.items.filter((i) => inFilter(i, k)).length; return `<button type="button" class="fchip" data-filter="${k}" aria-pressed="${FILTER === k}">${l} <b>${n}</b></button>`; }).join('')}</div>`;
const itemRow = (i, sel) => `<a class="irow ${sel === i.item ? 'sel' : ''}" href="${H('work/' + i.item)}" ${sel === i.item ? 'aria-current="true"' : ''} data-item="${esc(i.item)}"><span class="ic">${icon(TRUTH_UI[i.truth][0], '', 15, TRUTH_UI[i.truth][2])}</span><span class="t" title="${esc(i.title)}">${esc(short(i.title, 6))}</span>${stageDots(i)}<span class="ln">${esc(i.line)}</span></a>`;
function groupedBoard(F, sel) {
  if (!F.items.length) return `<p class="empty">No work items yet. The first one appears when you tell the factory what to build.</p>`;
  const list = F.items.filter((i) => inFilter(i, FILTER));
  if (!list.length) return `<p class="empty">No item matches this filter.</p>`;
  return GROUPS.map(([k, label]) => { const l = list.filter((i) => i.truth === k); return l.length ? `<details class="grp" open data-testid="group-${k}"><summary>${icon('chev', 'chev', 14)}<span class="gl">${label}</span><span class="n">${l.length}</span></summary>${l.map((i) => itemRow(i, sel)).join('')}</details>` : ''; }).join('');
}
const usageChipHtml = (F) => (F.loading ? 'Hub lane load: loading (not your quota)' : F.usage.week == null ? 'Hub lane load: unknown (not your quota)' : `Hub lanes <b class="${F.usage.five >= 90 ? 'hot' : ''}">${F.usage.five}%</b> / <b class="${F.usage.week >= 90 ? 'hot' : ''}">${F.usage.week}%</b> <span class="nq">(not your quota)</span>`);

// ---------- top bar ----------
const NAV = [['overview', 'Overview'], ['work', 'Work'], ['decisions', 'Decisions'], ['jobs', 'Jobs'], ['evidence', 'Evidence'], ['health', 'Health'], ['efficiency', 'Efficiency'], ['activity', 'Activity']];
function navCount(F, k) {
  if (F.loading) return '';
  return { work: F.items.length, decisions: F.pendingRounds.length || '', jobs: F.hubWaiting || '', evidence: rowsRecorded(F).filter((r) => r.state === 'fail').length || '', health: F.unhealthy || '', activity: F.touches || '' }[k] ?? '';
}
function renderTop(F, route) {
  $('nav').innerHTML = `<ul>${NAV.map(([k, l]) => { const c = navCount(F, k); return `<li><a href="${H(k)}" ${route.page === k ? 'aria-current="page"' : ''} data-nav="${k}">${l}${c !== '' ? ` <span class="cnt" data-testid="nav-count-${k}">${c}</span>` : ''}</a></li>`; }).join('')}</ul>`;
  $('usage').innerHTML = usageChipHtml(F);
  $('usage').setAttribute('href', H('health') + '');
  $('usage').title = 'The hub\'s own Claude lane load over the last 5 hours and 7 days. A proxy for how busy the hub lanes are. It is not your Claude quota, which this page cannot read.';
}
const SOURCE_LINE = (F) => (F.sample ? '' : `Real data captured ${dayTime(S.capturedAt)} from this PC${R.readAt ? `, repo files read ${dayTime(R.readAt)}` : ''}. A frozen copy: buttons record in this browser only, nothing is sent or run.`);
function renderBanner(F) {
  const el = $('banner');
  if (F.sample) { el.className = 'banner sample'; el.innerHTML = `${icon('eye', '', 15)}<span><b>Preview with sample data, not happening now.</b> ${esc(SCN_NOTE[F.sc] ?? '')}</span><button type="button" class="btn quiet" data-pv="real">Back to real data</button>`; }
  else { el.className = 'banner real'; el.innerHTML = `<span>${esc(SOURCE_LINE(F))}</span>`; }
  const dc = F.disconnected ? `<div class="banner danger" role="status">${icon('wifi', '', 15)}<span><b>Disconnected.</b> The local server does not answer. Showing the last capture, ${esc(dayTime(S.capturedAt))}. Buttons that act are switched off; reading still works.</span></div>` : '';
  $('banner2').innerHTML = dc;
}

// ---------- overview ----------
function strip(F) {
  const L = F.loading;
  const sk = '<span class="skel" aria-hidden="true"></span><span class="vh">Loading</span>';
  const first = F.desk[0];
  const cNeed = L ? sk : `<span class="n" data-testid="strip-needs">${F.needsN}</span><span class="d">${first ? esc(first.title) + '. ' + esc(cut(first.why, 70)) : 'Nothing needs you.'}</span>`;
  const run = F.running.length + (F.hub.running ?? 0), queued = F.queuedRuns.length;
  const next = F.desk.find((d) => d.kind === 'approve') ? 'Next: your approval, then roadmap wave 1 (W1, W2).' : F.conductorOn ? 'Next: the conductor plan (sample).' : 'Next: no planner exists (spec W3), so you start each step.';
  const cDo = L ? sk : `<span class="n" data-testid="strip-doing">${run}</span><span class="d">${run} running, ${queued} waiting on GitHub (${esc(dayTime(S.capturedAt).replace(' UTC', ''))}). ${next}</span>`;
  const mt = F.merged.length;
  const cDel = L ? sk : `<span class="n" data-testid="strip-delivered">${mt}</span><span class="d">merged items tracked. Verified ${F.verified.length} of ${mt}${F.verified.length === 0 && !F.sample ? ': head revision not captured' : ''}. ${E.mergedPrs?.total ?? '?'} PRs merged since ${E.prSince ? day(E.prSince) : '?'}.</span>`;
  const cBlk = L ? sk : `<span class="n" data-testid="strip-blocked">${F.blockedN}</span><span class="d">${F.blockTop ? esc(cut(F.blockTop.text, 80)).replace(/\.?$/, '.') + ' Recovery: ' + esc(F.blockTop.rec) + '.' : 'Nothing is blocked.'}</span>`;
  const trend = (l) => `<li><span>${l}</span> <b>${F.conductorOn ? 'sample trend' : 'no trend yet'}</b></li>`;
  const cBet = L ? sk : `<ul class="better">${trend('Faster')}${trend('Cheaper')}${trend('More autonomous')}</ul><span class="d">One snapshot only.</span>`;
  const cell = (href, label, body, aria) => `<li><a href="${href}" ${aria ? `aria-label="${esc(aria)}"` : ''}><span class="lab">${label}</span>${body}</a></li>`;
  return `<ul class="strip" aria-label="Five answers" ${L ? 'aria-busy="true"' : ''}>${cell(H('decisions'), 'Needs you', cNeed)}${cell(H('jobs'), 'Doing now', cDo)}${cell(H('work'), 'Delivered', cDel)}${cell(H('health'), 'Blocked', cBlk)}${cell(H('efficiency'), 'Getting better?', cBet)}</ul>`;
}
function deskHtml(F, compact) {
  if (F.loading) return '<p class="empty">Loading the desk…</p>';
  const rows = F.desk.map((r) => {
    const btn = r.path ? `<a class="btn ask" href="${H(r.path)}" data-fk="${r.id}">${esc(r.btn)}</a>` : actBtn(r.act, r.btn);
    return `<div class="drow" data-testid="desk-row" data-kind="${r.kind}"><div class="dt"><b>${esc(r.title)}</b>${r.sample ? ' ' + chip('sample', 'amber') : ''}<span>${esc(r.why)}</span><span class="tm">${esc(r.time)}</span></div>${btn}</div>`;
  }).join('');
  return (rows || `<p class="calm">${icon('ok', '', 16, 'var(--green)')}<span><b>Nothing needs you.</b> Checked ${F.dogMin == null ? 'never' : Math.round(F.dogMin) + ' min before capture'}.</span></p>`)
    + `<button type="button" class="btn" id="tell" ${F.disconnected ? 'disabled title="Disconnected: the request would not be saved"' : ''}>${icon('chat', '', 14)}Tell the factory or ask Claude</button>`;
}
const runLines = (F) => {
  const l = [];
  F.running.forEach((r) => l.push(`<li><b>GitHub</b> ${esc(r.workflow)} on ${esc(r.branch)}, running</li>`));
  if (F.queuedRuns.length) l.push(`<li><b>GitHub</b> ${F.queuedRuns.length} waiting: ${esc([...new Set(F.queuedRuns.map((r) => r.workflow))].join(', '))}</li>`);
  l.push(F.hub.ok ? `<li><b>Hub</b> ${F.hub.running ? F.hub.running + ' running' : 'nothing running'}</li>` : '<li><b>Hub</b> does not answer</li>');
  l.push(`<li><b>Conductor</b> ${F.conductorOn ? 'sample: last pass 4 min before capture' : 'not built, so every move is manual (spec W3)'}</li>`);
  return `<ul class="plain">${l.join('')}</ul>`;
};
function proofHtml(F) {
  if (F.loading) return '<p class="empty">Loading the proof…</p>';
  const sp = F.speed.map(([n, m, limit, spec]) => { if (F.gh !== 'ok') return `<li class="sp1"><span>${n}</span><b>unknown</b><span>GitHub could not be read</span></li>`; const over = m.p90 > limit; return `<li class="sp1 ${over ? 'over' : ''}"><span>${n} (slowest 1 in 10)</span><b>${mins(m.p90)}</b><span>limit ${Math.round(limit / 60)} min, ${over ? 'over' : 'within'}. Typical ${mins(m.median)}. Spec ${spec}.</span></li>`; }).join('');
  const recs = rowsRecorded(F), rf = recs.filter((r) => EV_RESOLVES(r.ev.kind)).length, nFail = recs.filter((r) => r.state === 'fail').length;
  return `<h3>Speed against targets</h3><ul class="sps">${sp}<li class="sp1 over"><span>Local run</span><b>8 to 10 min</b><span>target 5 min. Not measured by this board (spec S3, W1).</span></li></ul>
  <h3>Truth of done</h3><ul class="plain tod"><li>Verified: <b>${F.verified.length} of ${F.merged.length}</b> merged items${F.sample ? ' (sample)' : ''}</li><li>Failed gates with a reason: <b>${F.sample && F.sc === 'healthy' ? 'all (sample)' : `0 of ${nFail}`}</b></li><li>Evidence that opens: <b>${F.sample && F.sc === 'healthy' ? 'all (sample)' : `${rf} of ${recs.length}`}</b></li></ul>
  <h3>Health</h3><ul class="plain"><li>Threads: ${F.threads.length ? `${F.threads.filter((t) => t.state === 'silent').length} silent of ${F.threads.length} (sample)` : F.watch ? `${Object.values(F.watch.counts).reduce((a, b) => a + b, 0)} sessions and tasks seen by the watchdog, names not captured` : 'unknown'}</li><li>Conductor: ${F.conductorOn ? 'on, level L1 (sample)' : 'not built; every move is manual'}</li><li>Hub: ${F.hub.ok ? 'reachable' : 'does not answer'}. GitHub: ${F.gh === 'ok' ? 'read' : 'could not be read'}</li></ul>
  <p class="more"><a href="${H('health')}">Open Health</a> <a href="${H('evidence')}">Open Evidence</a></p>`;
}
function pageOverview(F) {
  return `<h1 class="vh" id="h1" tabindex="-1">Overview</h1>${strip(F)}
  <div class="ov">
    <section class="col desk" aria-labelledby="h-desk"><h2 id="h-desk">Your desk <span class="n" data-testid="desk-count">${F.loading ? '' : F.desk.length}</span></h2><div class="scroll" tabindex="0" role="region" aria-label="Your desk, scrollable">${deskHtml(F)}<h3>Doing now</h3>${F.loading ? '' : runLines(F)}</div></section>
    <section class="col board" aria-labelledby="h-board"><h2 id="h-board">Work board <span class="n">${F.loading ? '' : F.items.length}</span></h2>${F.loading ? '' : filterChips(F)}<div class="scroll" tabindex="0" role="region" aria-label="Work board, scrollable" data-testid="board">${F.loading ? '<p class="empty">Loading work items…</p>' : groupedBoard(F)}</div></section>
    <aside class="col proof" aria-labelledby="h-proof"><h2 id="h-proof">Proof and health</h2><div class="scroll" tabindex="0" role="region" aria-label="Proof and health, scrollable">${proofHtml(F)}</div></aside>
  </div>`;
}

// ---------- action buttons ----------
const runBtn = (id, label, cls = '') => `<button type="button" class="btn ${cls}" data-act="${id}" data-fk="${id}" ${dis0() ? 'disabled' : ''}>${icon('play', '', 13)}${esc(label)}</button>`;
const askBtn = (id, label = 'Ask Claude', cls = '') => `<button type="button" class="btn ask ${cls}" data-act="${id}" data-fk="${id}" ${dis0() ? 'disabled' : ''}>${icon('chat', '', 14)}${esc(label)}</button>`;
const actBtn = (id, label) => (ACT[id].kind === 'run' ? runBtn(id, label || 'Run') : askBtn(id, label || 'Ask Claude'));
let DIS = false;
const dis0 = () => DIS;

// ---------- item pane ----------
function gateRowHtml(r) {
  const st = r.state === 'pass' ? ['passed', 'Passed'] : r.state === 'fail' ? ['failed', 'Failed'] : r.state === 'later' ? ['pending', 'Not reached'] : ['pending', 'Not recorded'];
  const rev = r.rev ? `${ext(commitUrl(r.rev), r.rev.slice(0, 7))}, ${esc(r.revState)}` : r.state === 'pass' || r.state === 'fail' ? esc(r.revState) : '';
  const ev = r.ev.kind === 'none' && !r.rec ? '' : r.ev.href ? `Evidence: <a class="xl" href="${esc(r.ev.href)}" target="_blank" rel="noopener">${esc(r.ev.text)}</a> (${r.ev.kind})` : `Evidence: ${esc(r.ev.text)} (${r.ev.kind === 'label' || r.ev.kind === 'none' ? 'no evidence to open' : r.ev.kind})`;
  return `<li class="gate ${r.state}"><span class="st">${dotSvg(st[0], 12)}</span><span class="gn"><b>${STAGE_NAME[r.stage]}:</b> ${esc(gateText(r.name))} <i class="gk">${r.kind}</i></span><span class="gr">${st[1]}</span>${r.rec ? `<span class="gm">${[r.sample ? 'Sample record' : '', r.rec.note ? esc(cut(r.rec.note, 70)) : '', esc(ago(r.at)), 'Revision: ' + (rev || 'none recorded'), ev].filter(Boolean).map((x) => x.replace(/\.$/, '')).join('. ')}</span>` : ''}</li>`;
}
const ext = (href, text) => `<a class="xl" href="${esc(href)}" target="_blank" rel="noopener">${esc(text)} ${icon('link', '', 11)}</a>`;
function itemPane(F, id) {
  const it = F.byId[id];
  if (!it) return `<p class="empty">Select an item on the left to see its story.</p>`;
  const reason = F.failReason && F.failReason.item === it.item ? F.failReason : null;
  const prLine = it.links?.pr ? `${ext(prUrl(it.links.pr), 'PR ' + it.links.pr)}: ${it.pr?.state === 'MERGED' ? 'merged ' + (it.pr.mergedAt ? day(it.pr.mergedAt) : '') : it.pr?.state === 'OPEN' ? 'open' : F.gh === 'ok' ? 'state unknown' : 'unknown, GitHub could not be read'}` : it.merged ? 'Merged, according to evidence.json (the item has no PR link; no merge revision is recorded).' : 'No pull request linked.';
  const failRows = it.failed;
  const failBlock = failRows.length ? (reason ? `<div class="diag"><p><b>Why it failed</b> ${chip('sample', 'amber')}</p><p>${esc(reason.step)}, class ${esc(reason.klass)}</p><pre>${esc(reason.log.join('\n'))}</pre></div>` : `<div class="diag"><p><b>Why it failed:</b> not recorded. The factory kept only the commit${latestRec(it, 'prepush')?.rev ? ' ' + `<code>${esc(latestRec(it, 'prepush').rev.slice(0, 7))}</code>` : ''}. Failing step, failure class and last lines are all <b>not recorded</b> (spec W1).</p></div>`) : '';
  const rounds = F.rounds.filter((r) => r.item === it.item);
  const next = {
    'waiting-you': it.blockers.length ? 'Waits for your live test. Nothing moves it until you record it.' : 'Waits for your approval of the prototype.', failing: 'Waits for a person. Nothing retries the failed check by itself (conductor not built, spec W3).',
    'merged-unverified': `Already merged. ${it.unmet.length ? 'Unmet: ' + it.unmet.map((r) => gateText(r.name)).join(', ') + '. ' : ''}Nothing records or re-checks these by itself yet (conductor not built, spec W3).`,
    verified: 'Sample: the conductor recorded every gate on the merged revision.', stale: 'A gate passed on an older revision. It needs a new run.', 'in-progress': 'Gates are open. Nothing runs them by itself yet (conductor not built, spec W3).', absorbed: `Its work continues in ${it.absorbedBy}.`,
  }[it.truth];
  const btn = [];
  if (it.item === 'factory-complete' && it.apNeed) btn.push(`<a class="btn ask" href="${H('approve/factory-complete')}">${icon('eye', '', 14)}Review and approve</a>`);
  else if (it.blockers.length) { const d = F.desk.find((x) => x.item === it.item); if (d?.act) btn.push(actBtn(d.act, 'Get steps')); }
  if (it.truth === 'failing' || (it.truth === 'merged-unverified' && it.failed.length)) btn.push(askBtn(act(`why-${it.item}`, { kind: 'ask', title: `Find why ${short(it.title, 4)} failed`, why: reason ? 'Claude reads the recorded failure, runs the check again and proposes the smallest fix.' : 'The factory kept only the commit, not the reason. Claude runs the check again and reads the first failure.', prompt: `${itemLine(it)} Its pre-push check failed${latestRec(it, 'prepush')?.rev ? ' at commit ' + latestRec(it, 'prepush').rev.slice(0, 7) : ''}${it.links?.branch ? ' on branch ' + it.links.branch : ''}.${reason ? ' Recorded failure: ' + reason.step + ', last lines: ' + reason.log.join(' | ') + '.' : ''} Run tools/ci/prepush.sh there, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` }), 'Ask Claude to look into it'));
  if (it.truth === 'in-progress' && !it.absorbedBy && it.links?.branch) btn.push(runBtn(act(`missing-${it.item}`, { kind: 'run', title: `Show what ${short(it.title, 4)} is missing`, why: 'Read only. It prints the gates that are still open. Nothing changes.', cmds: [`${FACTORY} next ${it.item}`] }), 'Show what is missing'));
  const notes = [...it.blockers.map((b) => `<p><b>Blocked since ${day(b.since)}:</b> ${esc(b.text)}</p>`), it.handoff ? `<p><b>Last note:</b> ${esc(cut(it.handoff.summary, 260))}</p>` : ''].join('');
  const hist = it.history.filter((h) => h.event !== 'initialized').slice(-5).reverse();
  const myEv = F.feed.filter((f) => f.mine && f.item === it.item).slice(0, 4);
  return `<h2 id="pane-h" tabindex="-1">${esc(it.title)}</h2><p class="slug">${esc(it.item)}${it.links?.branch ? ' . ' + esc(it.links.branch) : ''}${it.readAt ? ' . read ' + esc(dayTime(it.readAt)) : ''}</p>
  <p class="tline">${truthChip(it)} <span data-testid="pane-line">${esc(it.line)}</span></p>${it.why ? `<p class="small">${esc(it.why)}</p>` : ''}
  <ol class="stg" aria-label="Stages">${ORDER.map((s) => `<li class="${s === it.stage ? 'now' : ''}" title="${esc(STAGE_HELP[s])}">${dotSvg(dotKind(it.stages[s]), 11)}<span>${STAGE_NAME[s]}</span></li>`).join('')}</ol>
  <h3>Gates</h3><p class="small">Observed: the factory reads it itself. Attested: a Claude job vouches for it. Owner: only you. Revision is compared with the newest revision recorded for this item, because the head revision is not captured.</p>
  <ul class="gates">${it.rows.map(gateRowHtml).join('') || '<li class="small">No gates apply yet.</li>'}</ul>${failBlock}
  <h3>Pull request</h3><p>${prLine}</p>
  <h3>Related</h3><dl class="rel"><dt>Prototype</dt><dd>${it.item === 'factory-complete' ? `<a href="${H('approve/factory-complete')}">The control centre prototype and its approval page</a>` : 'No prototype linked.'}</dd>
  <dt>Decision rounds</dt><dd>${rounds.length ? rounds.map((r) => `<a href="${H('decisions/' + r.id)}">${esc(r.id)}: ${esc(r.status)}</a>`).join(', ') : 'none for this item'}</dd>
  <dt>Delegated jobs</dt><dd><span class="nl">not linked</span> No recorded hub job can be tied to this item (spec W4).</dd>
  <dt>Tests</dt><dd>${(() => { const p = it.gates.filter((g) => g.name === 'prepush'); return p.length ? `${p.length} pre-push runs recorded: ${p.filter((g) => g.result === 'pass').length} passed, ${p.filter((g) => g.result === 'fail').length} failed. Log not recorded.` : 'no pre-push run recorded'; })()}</dd>
  <dt>Activity</dt><dd>${myEv.map((f) => `<span class="you">${esc(f.text)}</span>`).join('<br>')}${myEv.length && hist.length ? '<br>' : ''}${hist.map((h) => `${esc(day(h.at))}: ${esc(h.event)} ${esc(cut(String(h.detail ?? '').startsWith('{') ? '' : h.detail ?? '', 60))}`).join('<br>') || (myEv.length ? '' : 'none')}</dd></dl>
  <h3>What happens next</h3><p>${esc(next)}</p><div class="foot">${btn.join(' ')}</div>${notes ? `<details class="orig"><summary>Original notes</summary>${notes}</details>` : ''}`;
}

// ---------- pages ----------
function pageWork(F, route) {
  const sel = route.id;
  return `<h1 id="h1" tabindex="-1">Work <span class="n">${F.items.length} items</span></h1><div class="split">
  <section class="list" aria-label="Work items">${F.loading ? '<p class="empty">Loading…</p>' : `${filterChips(F)}<div class="boardwide" data-testid="board">${groupedBoard(F, sel)}</div>`}</section>
  <aside class="pane" aria-label="Item detail" data-testid="pane">${F.loading ? '<p class="empty">Loading…</p>' : itemPane(F, sel)}</aside></div>`;
}

const ROADMAP_WAITS = (F) => {
  const ap = F.approvals['factory-complete'], ch = F.changes['factory-complete'];
  const r1 = F.rounds.find((r) => r.id === 'R1');
  const q = (n) => (r1 ? { st: 'answered', txt: `answered ${r1.answeredAt ? dayTime(r1.answeredAt) : ''}` } : { st: 'pending', txt: 'pending' });
  return [
    ['Spec review and prototype approval', 'W6 and wave 1', ap ? { st: 'answered', txt: `approved ${dayTime(ap.at)} in this browser` } : ch ? { st: 'changes', txt: 'changes requested' } : { st: 'pending', txt: 'pending: on your desk' }],
    ['Q1 live checks (FAC-Q1)', 'W9', q()], ['Q2 funding and transport (FAC-Q2)', 'W7, W8, W9', q()], ['Q3 autonomy ceiling (FAC-Q3)', 'W11', q()], ['Q4 interruption (FAC-Q4)', 'W6', q()], ['Q5 usage reserve (FAC-Q5)', 'W8', q()],
  ];
};
function roundPane(F, id) {
  const r = F.rounds.find((x) => x.id === id);
  if (!r) return '<p class="empty">Select a round on the left.</p>';
  const head = `<h2 id="pane-h" tabindex="-1">${esc(r.title)}</h2><p class="slug">${esc(r.id)}${r.item ? ' . item ' + esc(r.item) : ''} ${r.sample ? chip('sample', 'amber') : ''}</p>`;
  if (r.status === 'answered') {
    const a = r.answered;
    const qs = r.questions.map((q) => { const pick = a?.picks?.[q.id]; const ch = q.chosen ?? q.choices?.find((c) => c.id === pick?.id); return `<li><b>${esc(q.id)}: ${esc(q.title)}</b><span class="ans">${ch ? esc(ch.label) + (ch.recommended ? ' (recommended)' : '') : a?.simulated ? 'answer file arrived (prototype control), choices not shown' : 'no answer'}</span>${q.note ? `<span class="small">Note: ${esc(q.note)}</span>` : pick?.note ? `<span class="small">Note: ${esc(pick.note)}</span>` : ''}</li>`; }).join('');
    const when = r.answeredAt ? `${esc(dayTime(r.answeredAt))}` : a ? esc(dayTime(a.at)) : '';
    return `${head}<p class="tline">${chip('Answered', 'green', icon('ok', '', 12, 'var(--green)'))} by you, ${when}${r.sample ? ' (saved in this browser only)' : ''}</p><ol class="qa">${qs}</ol>
    ${r.file ? `<p class="small">Answer file: <code>${esc(r.file)}</code>. The factory carries on from it by itself; the board only reads it.</p><p><a class="xl" href="../../factory/vision/decisions/factory-decisions-round.html" target="_blank" rel="noopener">Open the decision page (a local file, not in git)</a></p>` : '<p class="small">Prototype: saved in this browser. The real build writes the decision file.</p>'}`;
  }
  const form = r.questions.map((q) => `<fieldset class="q"><legend>${esc(q.id)}: ${esc(q.title)}</legend>${q.choices.map((c, k) => `<label class="opt"><input type="radio" name="q-${esc(q.id)}" value="${esc(c.id)}" ${c.recommended ? 'checked' : ''}> <span>${esc(c.label)}${c.recommended ? ' ' + chip('recommended', 'blue') : ''}</span></label>`).join('')}<label class="free">Or write your own<textarea rows="2" name="note-${esc(q.id)}" placeholder="Optional note"></textarea></label></fieldset>`).join('');
  return `${head}<p class="tline">${chip('Pending', 'amber', icon('need', '', 12, 'var(--amber)'))} ${r.kind === 'question' ? 'Claude asks you' : plural(r.questions.length, 'question', 'questions')}, about ${r.minutes} min</p>
  <form id="answer-form" data-round="${esc(r.id)}">${form}<div class="foot"><button type="submit" class="btn ask" ${F.disconnected ? 'disabled' : ''}>Save answer</button></div></form><p class="small">Prototype: the answer is saved in this browser. The real build writes the answer file and the desk row disappears when it appears.</p>`;
}
function pageDecisions(F, route) {
  const sel = route.id ?? F.rounds[0]?.id;
  return `<h1 id="h1" tabindex="-1">Decisions <span class="n">${F.pendingRounds.length} pending</span></h1><div class="split">
  <section class="list" aria-label="Decision rounds"><div class="tscroll"><table class="tbl"><caption class="vh">Decision rounds</caption><thead><tr><th scope="col">Round</th><th scope="col">Item</th><th scope="col">Status</th><th scope="col">Questions</th><th scope="col">Answered</th></tr></thead><tbody>${F.rounds.map((r) => `<tr class="${sel === r.id ? 'sel' : ''}"><th scope="row"><a href="${H('decisions/' + r.id)}" ${sel === r.id ? 'aria-current="true"' : ''}>${esc(r.id)}</a>${r.sample ? ' ' + chip('sample', 'amber') : ''}</th><td>${esc(r.item ?? 'a Claude request')}</td><td>${chip(r.status === 'answered' ? 'Answered' : 'Pending', r.status === 'answered' ? 'green' : 'amber')}</td><td>${r.questions.length}</td><td>${r.answeredAt ? esc(dayTime(r.answeredAt)) : r.answered ? esc(dayTime(r.answered.at)) : '<span class="muted">not yet</span>'}</td></tr>`).join('') || '<tr><td colspan="5">No rounds yet.</td></tr>'}</tbody></table></div>
  <h2 class="sub">What waits on you (roadmap section 5)</h2><div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Wait</th><th scope="col">Needed by</th><th scope="col">Status</th></tr></thead><tbody>${ROADMAP_WAITS(F).map(([w, by, s]) => `<tr><th scope="row">${esc(w)}</th><td>${esc(by)}</td><td>${chip(s.txt, s.st === 'answered' ? 'green' : 'amber')}</td></tr>`).join('')}</tbody></table></div>
  <p class="small">Rows come from ROADMAP.md section 5 and the answered round R1. Approving on the approval page updates the first row.</p></section>
  <aside class="pane" aria-label="Round detail" data-testid="pane">${roundPane(F, sel)}</aside></div>`;
}

const OUTCOME_WORD = { accepted: 'Accepted', unreviewed: 'Not accepted yet', reworked: 'Redone', abandoned: 'Dropped' };
const JF = [['all', 'All'], ['unreviewed', 'Not accepted'], ['accepted', 'Accepted'], ['reworked', 'Redone'], ['noitem', 'No item']];
let JFILTER = 'all';
function jobPane(F, id) {
  const j = F.jobs.find((x) => x.id === id);
  if (!j) return '<p class="empty">Select a job on the left.</p>';
  const a = act(`job-${j.id}`, { kind: 'ask', title: `Check hub job ${jobId(j.id)}`, why: 'Claude opens the job on the hub, reads what it changed and says whether to accept it.', prompt: `Hub job ${j.id} (lane ${j.lane}, model ${j.model ?? 'unknown'}, ${mins(j.seconds)}, outcome in the ledger: ${j.outcome}). The ledger keeps no summary and no work item for it. Open it on the hub, read its patch, tell me what it did and which work item it belongs to, and whether to accept it (node tools/factory/ledger-hub.mjs ${jobId(j.id)} --outcome accepted). ${TAIL}` });
  return `<h2 id="pane-h" tabindex="-1">Hub job #${esc(jobId(j.id))}</h2><p class="slug">${esc(j.id)}</p>
  <dl class="kvs"><div><dt>Lane</dt><dd>${esc(j.lane)}</dd></div><div><dt>Model</dt><dd>${esc(j.model ?? 'unknown')}</dd></div><div><dt>Started</dt><dd>${esc(dayTime(j.at))}</dd></div><div><dt>Took</dt><dd>${mins(j.seconds)}</dd></div><div><dt>Output tokens</dt><dd>${j.tokensOut == null ? 'unknown' : num(j.tokensOut)}</dd></div><div><dt>Result</dt><dd>${OUTCOME_WORD[j.outcome] ?? esc(j.outcome)}${j.sampleOutcome ? ' (sample)' : ''}</dd></div></dl>
  <h3>Work item</h3><p><span class="nl">not linked</span> ${esc(j.itemSource)}</p><h3>Patch summary</h3><p class="muted">Not recorded. The ledger keeps the job number only, not a summary or the patch.</p>
  <div class="foot">${j.outcome === 'accepted' ? '' : askBtn(a, 'Ask Claude to check it')}</div>`;
}
function pageJobs(F, route) {
  const sel = route.id ?? F.jobs[0]?.id;
  const L = F.ledgerBy;
  const list = F.jobs.filter((j) => JFILTER === 'all' || (JFILTER === 'noitem' ? !j.item : j.outcome === JFILTER));
  const cnt = (k) => F.jobs.filter((j) => k === 'all' || (k === 'noitem' ? !j.item : j.outcome === k)).length;
  return `<h1 id="h1" tabindex="-1">Jobs <span class="n">${S.ledger.entries} in the ledger</span></h1>
  ${F.hub.ok ? '' : `<p class="warnline">${icon('fail', '', 14, 'var(--red)')}The hub does not answer. This list is the last one the factory kept.</p>`}
  <p class="kv"><span><b>${L.accepted ?? 0}</b> accepted</span><span><b>${L.unreviewed ?? 0}</b> not accepted yet</span><span><b>${(L.reworked ?? 0) + (L.abandoned ?? 0)}</b> redone or dropped</span></p>
  <div class="split"><section class="list" aria-label="Recent hub jobs"><div class="chips" role="group" aria-label="Filter jobs">${JF.map(([k, l]) => `<button type="button" class="fchip" data-jfilter="${k}" aria-pressed="${JFILTER === k}">${l} <b>${cnt(k)}</b></button>`).join('')}</div>
  <div class="tscroll"><table class="tbl jobs"><caption class="vh">Recent hub jobs</caption><thead><tr><th scope="col">Job</th><th scope="col">Lane and model</th><th scope="col">Result</th><th scope="col">Took</th><th scope="col">Work item</th></tr></thead><tbody>${list.map((j) => `<tr class="${sel === j.id ? 'sel' : ''}"><th scope="row"><a href="${H('jobs/' + j.id)}" ${sel === j.id ? 'aria-current="true"' : ''}>#${esc(jobId(j.id))}</a> <span class="muted">${esc(ago(j.at).replace(' before capture', ''))}</span></th><td>${esc(j.lane)}, ${esc((j.model ?? 'unknown').replace('claude-', ''))}</td><td>${chip(OUTCOME_WORD[j.outcome] ?? j.outcome, j.outcome === 'accepted' ? 'green' : j.outcome === 'unreviewed' ? 'amber' : '')}</td><td class="nw">${mins(j.seconds)}</td><td><span class="nl">not linked</span></td></tr>`).join('') || '<tr><td colspan="5">No job matches.</td></tr>'}</tbody></table></div>
  <p class="small">The latest ${S.ledger.recent.length} of ${S.ledger.entries} jobs. Work item is <b>not linked</b> for every row: the ledger writes no item for a hub job (evidence.json: ${E.hub?.autoRows ?? '?'} automatic rows, item null by construction).</p>
  <section class="preview" aria-labelledby="h-w4"><h2 id="h-w4" class="sub">Design preview ${chip('Spec W4, not built', 'amber')}</h2><p>How a job would be tied to a work item: the job's commit carries a trailer, and the request id names the item.</p>
  <pre class="code">fix: guard the queue counter reset

Hub-Job: 105236
Work-Item: import-popup</pre>
  <div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Job</th><th scope="col">Lane</th><th scope="col">Work item</th><th scope="col">Result</th></tr></thead><tbody><tr><th scope="row">#105236 ${chip('sample', 'amber')}</th><td>claude-it-sonnet</td><td>import-popup (sample)</td><td>${chip('Accepted: patch lines found in the merge (sample)', 'green')}</td></tr></tbody></table></div><p class="small">The outcome would be derived from the merge diff. Today it is typed by hand, which is why ${L.unreviewed ?? 0} jobs wait.</p></section></section>
  <aside class="pane" aria-label="Job detail" data-testid="pane">${jobPane(F, sel)}</aside></div>`;
}

// evidence
const rowsRecorded = (F) => F.items.flatMap((i) => i.rows.filter((r) => r.rec && !r.sample).map((r) => ({ ...r, item: i.item, title: i.title })));
const EF = [['all', 'All'], ['fail', 'Failed'], ['older', 'Not current'], ['noev', 'No evidence to open']];
let EFILTER = 'all';
function matrixHtml() {
  const M = B?.matrix;
  if (!M) return '<p class="empty">The screenshot matrix is generated at build time. It is not generated yet: run <code>node build.mjs</code> in docs/prototypes/factory-board.</p>';
  const rows = M.screens.map((s) => `<tr><th scope="row">${esc(s.label)}</th>${M.states.map((st) => { const got = M.viewports.filter((v) => M.planned[`${s.key}|${st.key}|${v}`]); const have = M.viewports.filter((v) => B.shots?.cells?.[`${s.key}|${st.key}|${v}`]); return `<td>${got.length ? `<button type="button" class="mcell ${have.length === M.viewports.length ? 'all' : 'some'}" data-cell="${s.key}|${st.key}" aria-label="${esc(s.label)}, ${esc(st.label)}: covered at ${got.join(', ')}. Open the screenshots">${M.viewports.map((v) => `<i class="${got.includes(v) ? 'on' : ''}"></i>`).join('')}<span class="vh">covered</span></button>` : `<span class="mcell none" title="Not covered"><span class="mx">not covered</span></span>`}</td>`; }).join('')}</tr>`).join('');
  const total = M.screens.length * M.states.length * M.viewports.length, cov = Object.keys(M.planned).length;
  return `<p class="small">Each square is one viewport (${M.viewports.join(', ')} px wide). A filled square is a screenshot taken at build time; an empty one was not taken. ${cov} of ${total} combinations are covered. ${B.shots ? '' : 'Thumbnails are not generated yet.'}</p><div class="tscroll"><table class="tbl matrix"><thead><tr><th scope="col">Screen</th>${M.states.map((st) => `<th scope="col">${esc(st.label)}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table></div>`;
}
function pageEvidence(F) {
  const recs = rowsRecorded(F);
  const f = recs.filter((r) => EFILTER === 'all' || (EFILTER === 'fail' && r.state === 'fail') || (EFILTER === 'older' && !/^current$/.test(r.revState)) || (EFILTER === 'noev' && !EV_RESOLVES(r.ev.kind)));
  const cnt = (k) => recs.filter((r) => k === 'all' || (k === 'fail' && r.state === 'fail') || (k === 'older' && !/^current$/.test(r.revState)) || (k === 'noev' && !EV_RESOLVES(r.ev.kind))).length;
  const failed = recs.filter((r) => r.state === 'fail');
  const rr = recs.filter((r) => EV_RESOLVES(r.ev.kind)).length;
  return `<h1 id="h1" tabindex="-1">Evidence</h1><p class="lede">${recs.length} gate records across ${F.items.length} items. ${rr} have evidence a reader can open; ${recs.length - rr} are a label only. Head revision is not captured, so no record can be marked <i>current</i> (spec W2).</p>
  <section aria-labelledby="h-g"><h2 id="h-g" class="sub">Gates</h2><div class="chips" role="group" aria-label="Filter gates">${EF.map(([k, l]) => `<button type="button" class="fchip" data-efilter="${k}" aria-pressed="${EFILTER === k}">${l} <b>${cnt(k)}</b></button>`).join('')}</div>
  <div class="tscroll"><table class="tbl gt"><caption class="vh">Gate records</caption><thead><tr><th scope="col">Item</th><th scope="col">Gate</th><th scope="col">Result</th><th scope="col">Kind</th><th scope="col">Revision</th><th scope="col">Against the item's newest</th><th scope="col">Evidence</th></tr></thead><tbody>${f.map((r) => `<tr><th scope="row"><a href="${H('work/' + r.item)}">${esc(short(r.title, 4))}</a></th><td>${esc(gateText(r.name))}</td><td>${chip(r.state === 'pass' ? 'Passed' : 'Failed', r.state === 'pass' ? 'green' : 'red', r.state === 'pass' ? '' : icon('fail', '', 11, 'var(--red)'))}</td><td>${r.kind}</td><td>${r.rev ? `<code>${esc(r.rev.slice(0, 7))}</code>` : '<span class="muted">none</span>'}</td><td>${esc(r.revState)}</td><td>${r.ev.href ? `<a class="xl" href="${esc(r.ev.href)}" target="_blank" rel="noopener">${esc(cut(r.ev.text, 40))}</a>` : `<span class="muted">${esc(cut(r.ev.text, 40))}. No evidence to open</span>`}</td></tr>`).join('') || '<tr><td colspan="7">No record matches.</td></tr>'}</tbody></table></div></section>
  <section aria-labelledby="h-f"><h2 id="h-f" class="sub">Failures</h2><p class="lede">${failed.length} failed gate records. ${F.failReason ? 'One sample failure below has a recorded reason.' : `<b>${failed.length} of ${failed.length}</b> have no recorded reason today (failing step, class and last lines: not recorded; spec W1 adds them).`}</p>
  <div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Item</th><th scope="col">Gate</th><th scope="col">Time</th><th scope="col">Failing step</th><th scope="col">Class</th><th scope="col">Last lines</th></tr></thead><tbody>${F.failReason ? `<tr><th scope="row">${esc(short(F.byId[F.failReason.item]?.title ?? F.failReason.item, 4))} ${chip('sample', 'amber')}</th><td>tests before push</td><td>${esc(dayTime(F.failReason.at))}</td><td>${esc(F.failReason.step)}</td><td>${esc(F.failReason.klass)}</td><td><code>${esc(F.failReason.log.join(' | '))}</code></td></tr>` : ''}${failed.map((r) => `<tr><th scope="row"><a href="${H('work/' + r.item)}">${esc(short(r.title, 4))}</a></th><td>${esc(gateText(r.name))}</td><td>${esc(dayTime(r.at))}</td><td class="muted">not recorded</td><td class="muted">not recorded</td><td class="muted">not recorded</td></tr>`).join('')}</tbody></table></div></section>
  <section aria-labelledby="h-m"><h2 id="h-m" class="sub">Screens and states</h2><p class="lede">Which screens of this prototype were screenshotted, at which width, in which state. Generated at build time with a headless browser. It describes this prototype only; the production product's criteria are in SPEC section 3 and are not shown as done.</p>${matrixHtml()}</section>`;
}

function pageHealth(F) {
  const w = F.watch;
  const src = [
    ['Work item files', 'ok', `${S.items.length} read at capture${R.factoryComplete ? ', plus factory-complete read at build time' : ''}`], ['GitHub', F.gh === 'ok' ? 'ok' : 'bad', F.gh === 'ok' ? 'pull requests and runs read' : 'rate limited, numbers show unknown'],
    ['Remote hub', F.hub.ok ? 'ok' : 'bad', F.hub.ok ? 'reachable' : 'does not answer'], ['Local hub', S.hubs.local?.reachable && F.hub.ok ? 'ok' : 'bad', S.hubs.local?.reachable && F.hub.ok ? 'reachable' : 'not reachable'],
    ['Watchdog', F.dogMin != null && F.dogMin > 30 ? 'bad' : 'ok', F.dogMin == null ? 'no run found' : `last run ${Math.round(F.dogMin)} min before capture, every 10 min`], ['Conductor', F.conductorOn ? 'ok' : 'blind', F.conductorOn ? 'sample: on' : 'not built (spec W3), so nothing plans or moves items'],
    ['Cloud threads', 'blind', 'cannot be seen from this PC'], ['Your own Claude quota', 'blind', 'not readable: the hub reports only its own lane load; no source for your account exists'], ['Head revision of PRs', 'blind', 'not captured (spec W2)'],
  ];
  const sIc = { ok: ['ok', 'var(--green)', 'Read'], bad: ['fail', 'var(--red)', 'Failed'], blind: ['unk', 'var(--muted)', 'Blind'] };
  const dog = w ? Object.entries(w.counts).map(([k, v]) => `<tr><th scope="row">${esc({ 'dead-record': 'Old session files, ignored', 'intentional-idle': 'Waiting on purpose', 'healthy-long-run': 'Long run, looks fine', 'task-info': 'Scheduled tasks seen' }[k] ?? k.replace(/-/g, ' '))}</th><td>${v}</td></tr>`).join('') : '';
  const C = model('conductor');
  const planTbl = (P, label, sample) => `<div class="plancol"><h3>${label}${sample ? ' ' + chip('sample', 'amber') : ''}</h3><div class="tscroll"><table class="tbl plan"><caption class="vh">${label}</caption><thead><tr><th scope="col">Move</th><th scope="col">Kind</th><th scope="col">Level</th><th scope="col">State</th></tr></thead><tbody>${P.plan.map((r) => `<tr><th scope="row">${esc(r.text)}${r.detail ? `<span class="small">${esc(cut(r.detail, 90))}</span>` : ''}</th><td>${chip(r.kind, { auto: 'blue', claude: 'purple', you: 'amber', wait: '' }[r.kind])}</td><td>${r.lvl}</td><td>${esc({ manual: 'manual: nobody does it by itself', done: 'done', queued: 'queued', you: 'on your desk', waiting: 'waiting' }[r.state])}</td></tr>`).join('')}</tbody></table></div>
  <p class="small">Stuck items: <b>${P.stuck}</b>. Needs you: <b>${P.needsN}</b>.${sample ? ' All invented.' : ''}</p></div>`;
  const ladder = `<ol class="ladder" aria-label="Autonomy ladder">${F.ladder.map(([l, t, p, rel]) => `<li class="${l === 'L3' ? 'ceil' : ''} ${F.conductorOn && l === 'L1' ? 'cur' : ''}"><b>${l}</b><span>${esc(t)}</span><span class="small">Proof: ${esc(p)}. ${esc(rel)}.</span>${l === 'L3' ? '<span class="tag">ceiling (Q3)</span>' : ''}${F.conductorOn && l === 'L1' ? '<span class="tag">sample level</span>' : ''}</li>`).join('')}</ol>`;
  const u = F.usage;
  const bar = (n, v) => (v == null ? `<li><span>${n}</span><b>unknown</b></li>` : `<li><span>${n}</span><b>${v}%</b><span class="track" role="img" aria-label="${n}: ${v}% of hub lane load"><i style="width:${v}%"></i></span></li>`);
  return `<h1 id="h1" tabindex="-1">Health</h1>
  <section aria-labelledby="h-c"><h2 id="h-c" class="sub">Conductor and autonomy</h2><p class="lede">Today the conductor is <b>not built</b> (spec W3), so every move is manual. The plan below is what it would do now, derived from the real items. Level today: ${esc(F.level)}. Ceiling you chose: ${F.ceiling}.</p>${ladder}<div class="plans">${planTbl(model('real'), 'Today (real)', false)}${planTbl(C, 'Conductor on (spec preview)', true)}</div></section>
  <div class="two"><section aria-labelledby="h-s"><h2 id="h-s" class="sub">Sources and blind spots</h2><ul class="srcs">${src.map(([n, k, d]) => `<li>${icon(sIc[k][0], '', 15, sIc[k][1])}<span><b>${n}</b> <span class="muted">${sIc[k][2]}:</span> ${esc(d)}</span></li>`).join('')}</ul></section>
  <section aria-labelledby="h-u"><h2 id="h-u" class="sub">Hub lane load (proxy)</h2><ul class="bars">${bar('Last 5 hours', u.five)}${bar('Last 7 days', u.week)}</ul><p class="small">This is how busy the hub's Claude lanes are, read from the hub's status file at capture. It is not your Claude quota.</p><p><b>Your own Claude quota:</b> not readable. No file or endpoint on this PC reports it, so the board does not guess. The reserve rule (decision Q5): the dispatcher, once built (spec W8), holds new Claude requests while hub lane load is above 90%. That is a rule, not a prediction of when anything runs.</p></section></div>
  <section aria-labelledby="h-t"><h2 id="h-t" class="sub">Threads and sessions</h2>${F.threads.length ? `<div class="tscroll"><table class="tbl"><thead><tr><th scope="col">Name</th><th scope="col">Where it runs</th><th scope="col">Last activity</th><th scope="col">State</th></tr></thead><tbody>${F.threads.map((t) => `<tr><th scope="row">${esc(t.name)} ${chip('sample', 'amber')}</th><td>${esc(t.where)}</td><td>${esc(t.last)}</td><td>${chip(t.state, t.state === 'silent' ? 'red' : t.state === 'recovered' ? 'blue' : t.state === 'working' ? 'green' : '', t.state === 'silent' ? icon('fail', '', 11, 'var(--red)') : '')}</td></tr>`).join('')}</tbody></table></div>` : `<p>Names, places and last activity of single threads are <b>not captured</b> (spec W2 reads sessions). What the watchdog counted at ${w ? esc(dayTime(w.at)) : 'an unknown time'}:</p>${dog ? `<table class="tbl narrow"><tbody>${dog}</tbody></table>` : '<p class="empty">No data.</p>'}<p class="small">Open actions: ${w ? w.open : 'unknown'}. Work items link ${S.items.filter((i) => i.links?.thread).length} thread(s); their state is not observed.</p>`}</section>
  <section aria-labelledby="h-r"><h2 id="h-r" class="sub">Recovery log</h2><p class="small">The watchdog may take only 2 allow-listed actions today: restart the housekeeping task and start the hub (GAP-ANALYSIS section 3).</p>${F.recoveryLog.length ? `<div class="tscroll"><table class="tbl"><thead><tr><th scope="col">When</th><th scope="col">What it did</th><th scope="col">Outcome</th><th scope="col"></th></tr></thead><tbody>${F.recoveryLog.map((r, k) => `<tr><td>${esc(dayTime(r.at))}${r.sample ? ' ' + chip('sample', 'amber') : ''}</td><th scope="row">${esc(r.what)}</th><td>${esc(r.outcome)}</td><td>${store.events.some((e) => e.type === 'recovery-ack' && e.what === r.what) ? chip('Acknowledged', 'green') : `<button type="button" class="btn" data-ack="${esc(r.what)}" ${F.disconnected ? 'disabled' : ''}>Acknowledge</button>`}</td></tr>`).join('')}</tbody></table></div>` : `<p>No recovery action in the last watchdog run (${w ? esc(dayTime(w.at)) : 'unknown'}). Nothing needed one.</p>`}</section>
  <section aria-labelledby="h-o"><h2 id="h-o" class="sub">Open pull requests</h2>${F.gh === 'ok' ? `<ul class="plain">${S.openPrs.map((p) => `<li>${ext(prUrl(p.number), `#${p.number} ${cut(p.title, 60)}`)} <span class="muted">${p.draft ? 'draft' : p.checks.total === 0 ? 'no checks' : p.checks.done < p.checks.total ? `${p.checks.done}/${p.checks.total} done` : p.checks.failed ? `${p.checks.failed} failed` : 'passed'}</span></li>`).join('')}</ul>` : '<p class="empty">Open pull requests: unknown, GitHub could not be read.</p>'}</section>`;
}

function trendSlot(label, fill) { return `<li class="slot"><b>${label}</b><span class="empty-trend" role="img" aria-label="No trend yet">no trend yet</span><span class="small">${fill}</span></li>`; }
function pageEfficiency(F) {
  const lanes = R.ledgerLanes ?? [];
  const lt = lanes.filter((l) => l.n >= 5);
  const tok = S.factoryStatus?.ledger?.tokensTotal;
  const sp = F.speed.map(([n, m, limit]) => F.gh !== 'ok' ? `<tr><th scope="row">${n}</th><td colspan="3">unknown, GitHub could not be read</td></tr>` : `<tr><th scope="row">${n}</th><td><b>${mins(m.p90)}</b> slowest 1 in 10</td><td>typical ${mins(m.median)}</td><td>limit ${Math.round(limit / 60)} min, n = ${m.n} runs</td></tr>`).join('');
  return `<h1 id="h1" tabindex="-1">Efficiency</h1><p class="lede">One snapshot exists, so there are no trends. Slots below say what fills them and when.</p>
  <div class="two"><section aria-labelledby="h-sp"><h2 id="h-sp" class="sub">Speed</h2><table class="tbl"><tbody>${sp}<tr><th scope="row">Local run</th><td colspan="3"><b>8 to 10 min</b> for a full pre-push, target 5 min. Not measured by this board (spec S3). n = not recorded.</td></tr></tbody></table></section>
  <section aria-labelledby="h-co"><h2 id="h-co" class="sub">Cost</h2><ul class="plain"><li>Hub tokens recorded in the ledger: <b>${tok != null ? num(tok) : 'unknown'}</b> (all lanes, ${S.ledger.entries} jobs)</li><li>Hub cost in money: <b>unknown</b>. Needs a dated price table (spec section 4).</li><li>Claude session cost: <b>not recorded</b>. No file on this PC keeps it.</li><li>Cost per verified outcome: <b>unknown</b>. Needs both of the above and verified outcomes (spec E4).</li></ul></section></div>
  <div class="two"><section aria-labelledby="h-hu"><h2 id="h-hu" class="sub">Human touches and AI operations avoided</h2><ul class="plain"><li>Routine touches by you: <b>unknown</b>. No touch log exists (spec A6, W5).</li><li>AI operations avoided: <b>unknown</b> until the conductor records what it did by itself (spec W3).</li><li>Gates recorded by a tool: ${(E.gates?.bySource?.['tool:prepush'] ?? 0) + (E.gates?.bySource?.['tool:sync'] ?? 0)} of ${E.gates?.total ?? '?'} gate records in evidence.json (every attempt, so more than the current gates on Evidence) were recorded by a tool, ${E.gates?.bySource?.backfill ?? 0} afterwards from notes.</li></ul></section>
  <section aria-labelledby="h-ac"><h2 id="h-ac" class="sub">Hub accept rate per lane</h2>${lanes.length ? `<div class="tscroll"><table class="tbl"><caption class="vh">Accept rate per lane</caption><thead><tr><th scope="col">Lane</th><th scope="col">Rows</th><th scope="col">Accepted</th><th scope="col">Redone or dropped</th><th scope="col">Not reviewed</th><th scope="col">Accept rate</th></tr></thead><tbody>${lanes.map((l) => { const rev = l.accepted + l.reworked + l.abandoned + (l.rejected ?? 0); return `<tr><th scope="row">${esc(l.lane)}</th><td>${l.n}</td><td>${l.accepted}</td><td>${l.reworked + l.abandoned}</td><td>${l.unreviewed}</td><td>${rev ? Math.round((l.accepted / rev) * 100) + '% of ' + rev + (rev < 3 ? ' (too few)' : '') : 'no reviewed row'}</td></tr>`; }).join('')}</tbody></table></div><p class="small">From both ledger files, read at build time (${esc(R.ledgerRead ?? '')}). Counts only.</p>` : '<p class="empty">The ledger could not be read at build time.</p>'}</section></div>
  <section aria-labelledby="h-le"><h2 id="h-le" class="sub">Learning</h2><p>Routing suggestions need 5 ledger rows per task type. The ledger has no usable task type yet, so lanes with 5 or more rows stand in: <b>${lt.length}</b> of ${lanes.length}${lt.length ? ' (' + lt.map((l) => esc(l.lane)).join(', ') + ')' : ''}. Until then the model policy table decides (spec 2.7, router).</p></section>
  <section aria-labelledby="h-tr"><h2 id="h-tr" class="sub">Trends</h2><ul class="slots">${trendSlot('Faster (PR check, full CI)', 'Fills from daily snapshots. A sparkline appears at 3 or more points; none are stored yet.')}${trendSlot('Cheaper (tokens per merged outcome)', 'Needs 20 merged outcomes with tokens (spec E4).')}${trendSlot('More autonomous (human touches)', 'Needs the touch log (spec A6) and the retrospective baseline.')}${trendSlot('Fewer failures by class', 'Needs failure classes on every failed gate (spec W1), then a weekly report.')}</ul>
  <p class="small"><b>Snapshot history slot (design):</b> one JSON file per day, <code>%LOCALAPPDATA%\\Unravis\\factory\\snapshots\\YYYY-MM-DD.json</code>. Today there is one capture (${esc(dayTime(S.capturedAt))}).</p></section>`;
}

const AF = [['all', 'All'], ['you', 'You'], ['factory', 'Factory']];
let AFILTER = 'all';
const REQ_ST = { queued: ['Queued', 'idle'], working: ['Working', 'run'], needs: ['Needs you', 'need'], done: ['Done', 'ok'], failed: ['Failed', 'fail'] };
function pageActivity(F) {
  const feed = F.feed.filter((f) => AFILTER === 'all' || (AFILTER === 'you' ? f.who === 'You' : f.who === 'Factory'));
  const lim = 40;
  const reqs = F.requests.map((r) => { const st = REQ_ST[r.status]; return `<li class="req"><p>${icon(st[1], '', 15)}<b>${esc(cut(r.title, 70))}</b> ${chip(st[0])}</p><p class="small">${r.kind === 'run' ? 'Run, saved only: nothing executed.' : 'Queued. The dispatcher decides when it runs; it holds requests while the hub lanes are above 90% (decision Q5, spec W8).'} Request file in the real build: <code>%LOCALAPPDATA%\\Unravis\\factory\\requests\\${esc(r.rid)}.json</code></p><div class="seg" role="group" aria-label="Preview this request as"><span class="small">Prototype only: show as</span>${Object.entries(REQ_ST).map(([k, v]) => `<button type="button" class="seg-b" data-rst="${r.rid}|${k}" aria-pressed="${r.status === k}">${v[0]}</button>`).join('')}</div></li>`; }).join('');
  return `<h1 id="h1" tabindex="-1">Activity</h1><div class="split"><section class="list" aria-label="Activity log"><div class="chips" role="group" aria-label="Filter activity">${AF.map(([k, l]) => `<button type="button" class="fchip" data-afilter="${k}" aria-pressed="${AFILTER === k}">${l}</button>`).join('')}</div>
  <ol class="feed" data-testid="feed">${feed.slice(0, lim).map((f) => `<li class="${f.mine ? 'mine' : ''}"><span class="t">${esc(dayTime(f.at))}</span><span class="w">${f.who}</span><span class="x">${f.item ? `<a href="${H('work/' + f.item)}">${esc(f.text)}</a>` : esc(f.text)}</span></li>`).join('') || '<li class="empty">No events yet.</li>'}</ol>${feed.length > lim ? `<p class="small">Showing the latest ${lim} of ${feed.length}.</p>` : ''}</section>
  <aside class="pane" aria-label="Your requests" data-testid="pane"><h2 id="pane-h" tabindex="-1">Your requests <span class="n">${F.requests.length}</span></h2>${reqs ? `<ul class="reqs">${reqs}</ul>` : '<p class="empty">No request yet. Use Ask Claude, or any Ask button, and it appears here.</p>'}</aside></div>`;
}
