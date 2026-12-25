// The Factory home page (owner approval 20 Dec 2026; prototype docs/prototypes/factory-home/). Read-only: it reads /api/snapshot every 5 s.
// Every sentence on the home page is a claim: claim() builds it from one reading, marks it data-claim and records its source and time,
// so "How we know" can show where each word comes from and test-home.cjs can fail any visible text that has none.
// All data is escaped (esc) before it reaches innerHTML; the page's CSP allows scripts from this origin only, so no inline handler runs.
'use strict';
const H = 3600e3, MIN = 60e3, DAY = 864e5;

const IC = {
  verified:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7.5" fill="currentColor"/><path d="M4.5 8.2l2.3 2.3 4.7-4.8" fill="none" stroke="var(--surface)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  failed:'<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M5 .8h6L15.2 5v6L11 15.2H5L.8 11V5z" fill="currentColor"/><path d="M5.6 5.6l4.8 4.8M10.4 5.6l-4.8 4.8" stroke="var(--surface)" stroke-width="1.7" stroke-linecap="round"/></svg>',
  blocked:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7.5" fill="currentColor"/><path d="M4.2 8h7.6" stroke="var(--surface)" stroke-width="2.2" stroke-linecap="round"/></svg>',
  stale:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.8" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M8 4.2V8l2.6 1.8" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
  unknown:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.8" fill="none" stroke="currentColor" stroke-width="1.5" stroke-dasharray="2.6 2"/><path d="M6.3 6.2a1.8 1.8 0 113 1.3c-.7.5-1.3.8-1.3 1.7" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/><circle cx="8" cy="11.4" r=".9" fill="currentColor"/></svg>',
  running:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.5" fill="none" stroke="currentColor" stroke-opacity=".25" stroke-width="2"/><path d="M8 1.5a6.5 6.5 0 016.5 6.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
  todo:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.6" fill="none" stroke="currentColor" stroke-width="1.6"/></svg>',
  scheduled:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.8" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M8 4.3V8h3" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>',
  stage:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="3.2" fill="currentColor"/></svg>',
  you:'<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="5.2" r="3" fill="currentColor"/><path d="M2.2 15c.6-3.2 3-4.8 5.8-4.8s5.2 1.6 5.8 4.8z" fill="currentColor"/></svg>',
};
const WORD = {verified:'Verified', failed:'Failed', blocked:'Blocked', stale:'Stale', unknown:'Unknown', running:'In progress', todo:'Not started', scheduled:'Scheduled'};
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[c]));
const st = (s, word) => `<span class="st s-${s}">${IC[s] || ''}${esc(word ?? WORD[s])}</span>`;
const pill = (s, word) => `<span class="pill s-${s}">${IC[s] || ''}${esc(word ?? WORD[s])}</span>`;
const hhmm = (t) => new Date(t).toLocaleTimeString('en-GB', {hour:'2-digit', minute:'2-digit'});
const ago = (ms) => ms < -MIN ? `in ${ms > -H ? Math.round(-ms / MIN) + ' min' : (-ms / H).toFixed(1) + ' h'}` : ms < MIN ? 'just now' : ms < H ? `${Math.round(ms / MIN)} min ago` : ms < 48 * H ? `${(ms / H).toFixed(1)} h ago` : `${Math.round(ms / DAY)} days ago`;
const short = (sha) => String(sha || '').slice(0, 7);
const plural = (n, one, many) => `${n} ${n === 1 ? one : (many || one + 's')}`;
const cap = (s) => s ? s[0].toUpperCase() + s.slice(1) : s;
const stc = (s, word, id, panel, field) => `<span class="st s-${s}">${IC[s] || ''}${claim(id, word, panel, field)}</span>`;

// ---------- claims: every sentence on the home page is one of these ----------
let CLAIMS = [];
function claim(id, text, panel, field, how) {
  const p = panel === '*' ? {source:`all ${SNAP.panels.length} readings (generatedAt)`, asOf:SNAP.generatedAt} : M.P(panel);
  CLAIMS.push({id, text:String(text), panel, field, how, source:p.source || '(no reading)', asOf:p.asOf ?? null, reading:panel === '*' ? (M.lost ? 'stale' : 'live') : M.fresh(p)});
  return `<span data-claim="${esc(id)}">${esc(text)}</span>`;
}

// ---------- derive: the only place that turns readings into what the page says ----------
const SHORTN = {ci:'local checks', prs:'pull requests', usage:'AI usage', rc:'release', backlog:'scope', pipeline:'work items', stages:'work item list', homestretch:'Home Stretch app', watchdog:'watchdog', tasks:'scheduled tasks', conductor:'conductor', delivery:'release plan', processes:'processes', claims:'branches', resources:'machine', work:'factory jobs', release:'release run', gate:'fidelity gate', decisions:'decisions'};
const PROJECT = (y) => !y.project || /^unclassified$/i.test(y.project) ? 'Project not recorded' : /^unravis$/i.test(y.project) ? 'Unravis' : /^factory$/i.test(y.project) ? 'Factory' : /^home[ -]?stretch$/i.test(y.project) ? 'Home Stretch' : y.project;
const GATE_FIX = {
  'github-ci':(g) => `Develop failed ci.yml on GitHub (${g.detail})`,
  auto:(g, rc) => rc.auto && rc.auto.oldSlot ? 'Automatic release is off: release slot script is old' : 'Automatic release is off',
  slot:() => 'The rc slot task will not run',
  hold:() => 'A hold covers Unravis',
  packet:() => 'An rc packet needs a person',
};
const GATE_WHY = {'github-ci':'develop failed ci.yml on GitHub', auto:'automatic release is off', slot:'the rc slot task will not run', hold:'a hold covers Unravis', packet:'an rc packet needs a person'};

function derive(s, lostMs) {
  const now = Date.now(), P = (id) => s.panels.find((p) => p.id === id) || {id, data:{}, status:'UNAVAILABLE', source:'(this reading is not in the snapshot)'};
  const lost = lostMs > 20e3;
  // A reading is live only inside its own limit, judged on this browser's clock, so a server that stops answering ages every reading.
  // One without a limit (an idle release run, the gate) ages from when it was checked, 10 min at most.
  const fresh = (p) => { if (!p || p.status === 'UNAVAILABLE' || !p.data) return 'unknown'; const t = p.limitMs ? p.asOf : (p.checkedAt ?? p.asOf); if (t == null) return 'unknown'; if (p.status === 'STALE') return 'stale'; return now - t > (p.limitMs || 10 * MIN) ? 'stale' : 'live'; };
  const hstate = (p) => { const f = fresh(p); if (f !== 'live') return f; if (p.id === 'tasks' && (p.data?.rows || []).some((r) => r.state === 'Disabled' && r.lastResult && r.lastResult !== 0)) return 'blocked'; return {healthy:'verified', failed:'failed', blocked:'blocked', stale:'stale', unavailable:'unknown'}[p.health] || 'unknown'; };
  const live = (id) => fresh(P(id)) !== 'unknown';
  const rc = live('rc') ? P('rc').data : {}, ci = P('ci'), prs = P('prs'), bl = live('backlog') ? P('backlog').data : {}, pl = live('pipeline') ? P('pipeline').data : {};

  // Mandatory release gates: what really refuses a release (the collector names the script for each). Anything else is advisory.
  // A release reading from a build without gates proves none of them: one unknown gate stands for all.
  const gates = !live('rc') ? [] : Array.isArray(rc.gates) ? rc.gates : [{id:'none', name:'Release gates', state:'unknown', detail:'this release reading lists no gates', source:'rc'}];
  // BL-1235: a release run in progress, from execution state (locks, lock-info, audit), never from state.json alone.
  const RT = s.releaseTruth || null, ex = RT && RT.currentExecution && ['running', 'interrupted', 'no-sign-of-life'].includes(RT.currentExecution.state) && RT.currentExecution.reading !== 'missing' ? RT.currentExecution : null;
  const executing = ex && ex.state === 'running' ? ex : null;
  // While a run executes it has its own pinned, checked commit: every failing gate then holds the next cut, not this run.
  const gateFail = executing ? [] : gates.filter((g) => g.state === 'fail'), gateUnknown = executing ? [] : gates.filter((g) => g.state === 'unknown');
  const nextFail = executing ? gates.filter((g) => g.state === 'fail') : [];

  // Check: GitHub's ci.yml is the release gate; this PC (Home Stretch) is a second, advisory checker. Each named by the commit it judged.
  const tip = bl.developSha ? short(bl.developSha) : null;
  const gh = !live('rc') || !rc.developCi ? null : {ok:rc.developCi.conclusion === 'success', conclusion:rc.developCi.conclusion, sha:short(rc.developCi.sha), at:rc.developCi.at};
  const loc0 = live('ci') ? (ci.data.develop || []).find((d) => d.workflow === 'ci.yml') : null;
  const loc = loc0 ? {ok:loc0.conclusion === 'success', conclusion:loc0.conclusion, sha:short(loc0.sha), at:loc0.at, why:((loc0.reason || '').match(/step \d+ (.+?)(?: \(|:|$)/) || [])[1] || loc0.reason} : null;
  const recheck = live('ci') ? (ci.data.running || []).concat(ci.data.queued || []).find((r) => /re-check develop|^push develop/.test(r.what)) : null;
  let check;
  if (!gh) check = {s:'unknown', word:'No reading'};
  else if (!gh.ok) check = recheck ? {s:'running', word:'Re-checking'} : {s:'failed', word:'Failed'};
  else if (tip && gh.sha !== tip) check = {s:'unknown', word:'Not confirmed'};
  else check = {s:'verified', word:'Passed'};
  const disagree = gh && loc && gh.ok !== loc.ok && gh.sha === loc.sha;

  // Release
  // No next run is only "not scheduled" when the task was read; an unreadable task is unknown.
  const slotUnread = gates.some((g) => g.id === 'slot' && g.state === 'unknown');
  // The slot's last outcome and open stall episodes: a late release, not a refused one.
  const alert = executing || !live('rc') ? null : rc.slotCheck || null;
  const since = rc.latest?.sinceHours ?? null;
  let rel;
  if (!live('rc')) rel = {s:'unknown', word:'No reading'};
  else if (executing) rel = {s:'running', word:`Releasing ${String(executing.version || '').replace(/^0\.1\.0-/, '')}`};
  else if (ex) rel = {s:'failed', word:'Release run stopped'};
  else if (rc.nextAt && !gateFail.length && alert?.state !== 'fail') rel = {s:'scheduled', word:`Next ~${hhmm(rc.nextAt)}`};
  else if (rc.heldBy === 'decision') rel = {s:'blocked', word:'Waits for you'};
  else if (rc.nextAt) rel = {s:'blocked', word:`Next try ~${hhmm(rc.nextAt)}`};
  else if (slotUnread) rel = {s:'unknown', word:'Schedule not confirmed'};
  else rel = {s:'blocked', word:'Not scheduled'};
  const relWhy = !live('rc') ? 'no release reading' : executing ? `at ${executing.stage || 'an unknown stage'}${executing.candidate ? `, candidate ${short(executing.candidate)}` : ''}` : ex ? `${ex.version} ${ex.state === 'interrupted' ? 'was interrupted' : 'shows no sign of life'} at ${ex.stage || 'an unknown stage'}` : gateFail.length ? GATE_WHY[gateFail[0].id] || gateFail[0].detail : alert?.state === 'fail' ? 'the release is overdue' : rc.nextAt ? (check.s === 'verified' ? 'if GitHub stays green' : 'if GitHub passes first') : slotUnread ? 'the slot task could not be read' : 'no release slot is set';

  // Needs you: open Unravis-family decision rounds (ranks 0-2: holding the release or blocking Unravis, Unravis, its factory).
  // Other projects' rounds and rounds with no recorded project (ranks 3-4) are listed apart, never counted as this page's own.
  const youAll = live('decisions') ? (P('decisions').data.open || []).map((d, i) => ({i, ...d, rank:d.rank ?? 4})).sort((a, b) => a.rank - b.rank || (b.waitingDays ?? 0) - (a.waitingDays ?? 0)) : [];
  const you = youAll.filter((y) => y.rank <= 2), youOther = youAll.filter((y) => y.rank > 2);

  // For the factory: problems that are not owner decisions. "Started" only with evidence of an attempt. gate: holds the release or advisory.
  const fixes = [];
  const add = (o) => fixes.push({s:'todo', state:'Not started', ...o});
  for (const g of gateFail) add({panel:'rc', sev:4, gate:'mandatory', title:(GATE_FIX[g.id] || ((x) => x.detail))(g, rc), ev:`${g.detail} (gate: ${g.source})`, field:`rc.data.gates[${g.id}]`});
  if (loc && !loc.ok) add({panel:'ci', sev:2, gate:'advisory', title:disagree ? `Checkers disagree: this PC failed ${loc.why || 'a check'}` : `Develop failed ${loc.why || 'a check'} on this PC`, ev:`Home Stretch ran ci.yml on ${loc.sha} at ${hhmm(loc.at)}: ${loc0.reason || loc.conclusion}. ${gh ? `GitHub ${gh.ok ? 'passed' : gh.conclusion} ${gh.sha}.` : 'GitHub: no reading.'} The release gates do not read this PC's result.`, field:'ci.data.develop[ci.yml]', ...(recheck ? {s:'running', state:'Develop check running'} : {})});
  const failingPrs = fresh(prs) === 'unknown' ? [] : (prs.data.rows || []).filter((r) => (r.failing || []).length);
  const reqFail = failingPrs.filter((r) => (r.required || []).some((c) => c.state === 'fail'));
  if (reqFail.length) add({panel:'prs', sev:3, gate:'mandatory', title:`${plural(reqFail.length, 'pull request')} into master ${reqFail.length === 1 ? 'fails' : 'fail'} a required check`, ev:reqFail.map((r) => `#${r.number}: ${r.required.filter((c) => c.state === 'fail').map((c) => c.name).join(', ')}`).join('; '), field:'prs.data.rows[].required'});
  const advPrs = failingPrs.filter((r) => !reqFail.includes(r));
  if (advPrs.length) add({panel:'prs', sev:2, gate:'advisory', title:`${plural(advPrs.length, 'pull request')} ${advPrs.length === 1 ? 'fails' : 'fail'} a check`, ev:advPrs.map((r) => `#${r.number}`).join(', '), field:'prs.data.rows[].failing'});
  const WT = {'release-stalled':() => 'No release for too long', 'dependency-down':(e) => /homestretch/.test(e.id) ? 'Home Stretch app is not running' : /dashboard/.test(e.id) ? 'Watchdog cannot reach the Factory dashboard' : 'A dependency is down',
    'hash-drift':() => 'Installed watchdog tasks differ from the repo', 'resource-budget':() => 'A scheduled task went over its budget', 'app-down':() => 'Home Stretch is not answering', 'pulse-quiet':() => 'The one-minute Factory task has stopped',
    'cleanup-stopped':() => 'Disk cleanup has stopped', 'cleanup-ineffective':() => 'A drive is nearly full and cleanup cannot free more'};
  const HS_FIX = 'Start it from the Home Stretch drawer: it asks first, then checks that it answers.';
  if (live('watchdog')) for (const e of P('watchdog').data.open || []) add({panel:'watchdog', sev:1, manual:!e.executor || (e.executor === 'rc-slot' && !rc.nextAt), title:(WT[e.class] || (() => e.class))(e), ev:e.evidence, fix:e.id === 'dep:homestretch-app' ? HS_FIX : e.action, link:e.id === 'dep:homestretch-app' ? 'link:hs' : null, field:`watchdog.data.open[${e.id}]`, ...(e.attempts > 0 && e.executor ? {s:'running', state:`Retrying (attempt ${e.attempts})`} : e.executor === 'rc-slot' && rc.nextAt ? {s:'scheduled', state:`rc slot tries ~${hhmm(rc.nextAt)}`} : {})});
  if (alert?.state === 'fail' && !(rc.stalls || []).length) add({panel:'rc', sev:4, title:'The last rc slot run failed', ev:alert.detail, field:'rc.data.slotCheck', ...(rc.nextAt ? {s:'scheduled', state:`rc slot tries ~${hhmm(rc.nextAt)}`} : {manual:true})});
  if (fresh(P('usage')) === 'unknown') add({panel:'usage', sev:1, title:'AI usage has no reading', ev:P('usage').reason, field:'usage.status'});
  if (live('conductor')) for (const h of P('conductor').data.health || []) add({panel:'conductor', sev:1, title:'Daily snapshot skipped', ev:h.reason, field:'conductor.data.health'});
  for (const b of pl.blocked || []) add({panel:'pipeline', sev:1, title:`${b.item} is blocked`, ev:plural(b.blockers, 'open blocker'), field:'pipeline.data.blocked'});
  if (live('tasks')) for (const r of P('tasks').data.rows || []) if (r.health !== 'healthy') add({panel:'tasks', sev:1, title:`${r.name} task needs attention`, ev:r.meaning, field:'tasks.data.rows'});
  fixes.sort((a, b) => (b.gate === 'mandatory') - (a.gate === 'mandatory') || (b.s === 'running') - (a.s === 'running') || b.sev - a.sev);
  const started = fixes.filter((f) => f.s === 'running').length;
  const advisory = fixes.filter((f) => f.gate === 'advisory').length;

  // Who works: workers (AI sessions and branches with a commit in 2 h, product or enablement from their files) and the unattended
  // runner (factory jobs, Home Stretch runs, watchdog retries). Neither is ever inferred from where work items stand.
  const jobs = live('work') ? (P('work').data.jobs || []) : null;
  const jobsRunning = jobs ? jobs.filter((j) => j.state === 'running').length : null;
  const packetsOpen = live('work') ? (P('work').data.packets || []).filter((p) => !p.ended).length : null;
  const sessions = live('processes') ? (P('processes').data.rows || []).filter((r) => r.role === 'claude: AI session').length : null;
  const wts = live('claims') ? (P('claims').data.worktrees || []) : null;
  const moved = wts ? wts.filter((w) => w.ageHours != null && w.ageHours < 2) : null;
  const kinds = moved ? {product:moved.filter((w) => w.kind === 'product').length, enablement:moved.filter((w) => w.kind === 'enablement').length, other:moved.filter((w) => w.kind !== 'product' && w.kind !== 'enablement').length} : null;
  const ciRunning = live('ci') ? (ci.data.running || []).length : null, ciQueued = live('ci') ? (ci.data.queued || []).length : null;
  const retries = live('watchdog') ? (P('watchdog').data.open || []).filter((e) => e.attempts > 0).length : null;

  // Build: the step count says where items are, not that anyone works on them.
  const ITEMS = live('stages') ? (P('stages').data.items || []) : [];
  const buildItems = ITEMS.filter((x) => x.stage === 'implement');
  const by = pl.byStage || {};
  // The sweep's count (pipeline) and the item records (stages) are the same data; a current item list beats an old sweep count.
  const pipeLive = fresh(P('pipeline')) === 'live', stagesLive = fresh(P('stages')) === 'live';
  const inBuild = pipeLive ? (by.implement || 0) : stagesLive ? buildItems.length : live('pipeline') ? (by.implement || 0) : live('stages') ? buildItems.length : null;
  const countsDiffer = live('pipeline') && live('stages') && buildItems.length !== (by.implement || 0);
  const idleList = buildItems.filter((x) => x.updatedAt && now - x.updatedAt > 7 * DAY);
  const idle = idleList.length, blockedItems = live('stages') ? buildItems.filter((x) => (x.blockers || []).length).length : (pl.blocked || []).length;
  const build = !live('pipeline') && !live('stages') ? {s:'unknown'} : jobsRunning ? {s:'running'} : {s:'stage'};

  const t = (x) => ({...x, todo:Math.max(0, x.total - x.done - x.built)});
  const must = bl.tally ? t(bl.tally.Must) : null, should = bl.tally ? t(bl.tally.Should) : null;

  const blind = s.panels.filter((p) => fresh(p) !== 'live');
  const coreBlind = ['rc', 'ci', 'backlog', 'pipeline', 'decisions'].filter((id) => fresh(P(id)) !== 'live' && !(id === 'pipeline' && stagesLive));

  // Verdict: the single most important fact, then at most two reasons. Only mandatory gates hold the release.
  const youRel = you.find((y) => y.holdsRelease);
  const advTail = advisory ? ` ${plural(advisory, 'advisory failure')} ${advisory === 1 ? 'does' : 'do'} not hold it.` : '';
  let v;
  if (lost) v = {s:'unknown', t:'The status server does not answer', l:`This page has had no new reading for ${Math.round(lostMs / 1000)} s. Nothing here is shown as healthy until it answers.`, src:'*', open:'list:sources'};
  else if (coreBlind.length) v = {s:'unknown', t:'Some readings are missing', l:`No current reading for ${coreBlind.map((id) => SHORTN[id]).join(', ')}. Nothing here is shown as healthy without one.`, src:coreBlind[0], open:'list:sources'};
  else if (ex && !executing) v = {s:'failed', t:'The release run stopped', l:`${ex.version} ${ex.state === 'interrupted' ? 'was interrupted' : 'holds its lock but shows no sign of life'} at ${ex.stage || 'an unknown stage'}.`, src:'release', open:'rc'};
  else if (executing) v = {s:'running', t:`${executing.version} is being released`, l:`Stage ${executing.stage || 'unknown'}${executing.candidate ? `, frozen candidate ${short(executing.candidate)}` : ''}.${nextFail.length ? ` The next cut waits: ${nextFail.map((g) => GATE_WHY[g.id] || g.detail).join(', ')}.` : ''}`, src:'release', open:'rc'};
  else if (youRel) v = {s:'blocked', t:'The next release waits for you', l:`Your answer to “${youRel.title.replace(/[.?!]+$/, '')}” holds it.${check.s === 'verified' ? ' GitHub passed.' : ''}`, src:'decisions', open:`you:${youRel.i}`};
  else if (gateFail.length) v = {s:'blocked', t:'The next release is stuck', l:`${cap(gateFail.slice(0, 2).map((g) => GATE_WHY[g.id] || g.detail).join(', and '))}.${advTail}`, src:'rc', open:'rc'};
  else if (alert?.state === 'fail') v = {s:'failed', t:'The release is overdue', l:`${rc.slotRun?.outcome === 'running' ? 'The rc slot is running now.' : `The rc slot last said ${rc.slotRun?.outcome || 'nothing'}.`}${rc.nextAt ? ` ${rc.slotRun?.outcome === 'running' ? 'Next slot' : 'It tries again'} ~${hhmm(rc.nextAt)}.` : ''}${advTail}`, src:'rc', open:'rc'};
  else if (check.s === 'running') v = {s:'running', t:'Recovering', l:'Develop is being re-checked.', src:'ci', open:'ci'};
  else if (!gateUnknown.length && check.s !== 'unknown' && alert?.state === 'unknown') v = {s:'unknown', t:'Release gates not confirmed', l:'Open release stall episodes are not known.', src:'rc', open:'rc'};
  else if (gateUnknown.length || check.s === 'unknown') v = {s:'unknown', t:'Release gates not confirmed', l:gateUnknown.length ? `No reading for: ${gateUnknown.map((g) => g.name).join(', ')}.` : 'GitHub has not finished checking the newest develop commit.', src:'rc', open:'rc'};
  else v = {s:'verified', t:'On track', l:`Every release gate passes.${rc.nextAt ? ` Next release ~${hhmm(rc.nextAt)}.` : ''}${advTail}`, src:'rc', open:'rc'};

  return {now, lost, lostMs, P, fresh, hstate, v, you, youOther, youAll, fixes, started, advisory, jobsRunning, packetsOpen, sessions, moved, kinds, ciRunning, ciQueued, retries,
    RT, ex, executing, nextFail, check, gh, loc, loc0, tip, recheck, disagree, rel, relWhy, since, rc, gates, gateFail, must, should, inBuild, countsDiffer, buildItems, idle, idleList, blockedItems, build, failingPrs, reqFail, advPrs,
    prsOpen:fresh(prs) === 'unknown' ? null : (prs.data.rows || []).length, blind, by, ITEMS, mustBlocked:bl.mustBlocked || null};
}

// ---------- render ----------
let M = null, SNAP = null, lastOk = 0, lastError = null, lastHtml = '';
const waitTxt = (d) => d == null ? 'unknown' : d < 1 ? `${Math.max(1, Math.round(d * 24))}\u00a0h` : `${d.toFixed(1)}\u00a0days`;

function header() {
  const n = SNAP.panels.length, miss = M.blind.length;
  const f = miss ? stc(M.blind.some((p) => M.fresh(p) === 'unknown') ? 'unknown' : 'stale', `${miss} of ${n} readings ${M.blind.every((p) => M.fresh(p) === 'stale') ? 'old' : 'missing or old'}`, 'hdr-live', '*', 'asOf vs limitMs per panel, on this browser\'s clock')
    : stc('verified', `All ${n} readings current`, 'hdr-live', '*', 'asOf vs limitMs per panel, on this browser\'s clock');
  const day = new Date(SNAP.generatedAt).toLocaleDateString('en-GB', {day:'numeric', month:'short'});
  const hs = M.P('homestretch'), hsUrl = M.fresh(hs) === 'live' && hs.data.url ? hs.data.url : null;
  return `<header class="top"><div class="brand"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M2 17V8l5 3V8l5 3V4h6v13z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>Factory</div>
    <button type="button" class="fresh" data-open="list:sources"><span class="num">${claim('hdr-read', `Read ${day}, ${hhmm(SNAP.generatedAt)}`, '*', 'snapshot.generatedAt')}</span> · ${f}</button>
    ${M.lost ? `<button type="button" class="fresh lost" data-open="list:sources">${stc('stale', `No answer for ${Math.round(M.lostMs / 1000)} s`, 'hdr-lost', '*', 'time since the last /api/snapshot answer (browser clock)')}</button>` : ''}<span class="spacer"></span>
    ${hsUrl && hs.data.ready !== false ? '<button type="button" class="toplink" data-act="homestretch.open">Home Stretch ↗</button>' : '<button type="button" class="toplink" data-open="link:hs">Home Stretch ↗</button>'}
    <a class="toplink" href="/status">All details</a>
    <button type="button" class="qbtn" data-open="list:legend" aria-label="What the shapes mean">?</button></header>`;
}
function verdict() {
  return `<section class="verdict v-${M.v.s}" aria-label="Overall state" data-open="${M.v.open}"><span class="mark">${IC[M.v.s]}</span><div><h1><button type="button" class="hb vbtn" data-open="${M.v.open}">${claim('verdict', M.v.t, M.v.src, 'derived', 'verdict rule')}</button></h1><p>${claim('verdict-why', M.v.l, M.v.src, 'derived', 'verdict reasons')} <span class="why" aria-hidden="true">See why ›</span></p></div></section>`;
}
function pinBtn(s, text, key, id, panel, field, adv) {
  return `<button type="button" class="pin s-${s}${adv ? ' adv' : ''}" data-open="${key}"><span class="st s-${s}">${IC[s]}</span><span class="t">${claim(id, text, panel, field)}</span><span class="chev" aria-hidden="true">›</span></button>`;
}
function stop(name, key, node, big, word, say, pins) {
  return `<div class="stop" data-open="${key}"><span class="node c-${node}" aria-hidden="true">${IC[node] || ''}</span><h2 class="h nm"><button type="button" class="hb" data-open="${key}">${name}<span class="chev" aria-hidden="true">›</span></button></h2>
    <div class="big num">${big}</div><div class="word">${word}</div><div class="say">${say}</div><div class="pins">${pins}</div></div>`;
}
function workersText() {
  if (M.sessions == null && !M.kinds) return 'no reading';
  const parts = [];
  if (M.sessions != null) parts.push(plural(M.sessions, 'AI session'));
  const split = M.kinds ? [M.kinds.product ? `${M.kinds.product} Unravis` : '', M.kinds.enablement ? `${M.kinds.enablement} enablement` : ''].filter(Boolean).join(', ') : '';   // the rest are unclassified: listed in the drawer
  if (M.kinds) parts.push(M.moved.length ? `${plural(M.moved.length, 'branch', 'branches')} moved in 2 h${split ? ` (${split})` : ''}` : 'no branch moved in 2 h');
  return parts.join(', ') + '.';
}
function runnerText() {
  if (M.jobsRunning == null && M.ciRunning == null) return 'no reading';
  const parts = [];
  if (M.jobsRunning != null) parts.push(M.jobsRunning ? plural(M.jobsRunning, 'factory job') : 'no factory job');
  if (M.ciRunning != null) parts.push(M.ciRunning ? `${plural(M.ciRunning, 'check')} running` : 'no check');
  if (M.retries) parts.push(plural(M.retries, 'retry', 'retries'));
  return parts.join(', ') + '.';
}
function lineBlock() {
  const out = [];
  // Scope: verified only (ticked after it works on live data).
  if (!M.must) out.push(stop('Scope', 'backlog', 'unknown', claim('scope-must', '?', 'backlog', 'status'), st('unknown', 'No reading'), '', ''));
  else {
    const m = M.must, sh = M.should, f = M.fresh(M.P('backlog'));
    out.push(stop('Scope', 'backlog', f === 'stale' ? 'stale' : 'stage', claim('scope-must', `${m.done} of ${m.total}`, 'backlog', 'data.tally.Must.done/total'),
      `Must-haves verified<div class="bar" role="img" aria-label="${m.done} of ${m.total} Must-haves verified"><i class="seg-done" style="width:${Math.max(m.done ? 1.5 : 0, m.total ? m.done / m.total * 100 : 0)}%"></i></div>`,
      `${claim('scope-left', `${m.total - m.done} not verified yet.`, 'backlog', 'data.tally.Must')}<br>${claim('scope-should', `Should-haves: ${sh.done} of ${sh.total}.`, 'backlog', 'data.tally.Should')}`,
      (f === 'stale' ? pinBtn('stale', `Reading ${ago(M.now - M.P('backlog').asOf)}`, 'backlog', 'scope-stale', 'backlog', 'asOf') : '') + (m.blocked ? pinBtn('blocked', `${plural(m.blocked, 'Must-have')} waiting`, 'scope:blocked', 'scope-blocked', 'backlog', 'data.tally.Must.blocked') : '')));
  }
  // Build: workers and the unattended runner, said apart; the step count never says anything moves.
  const b = M.build;
  out.push(stop('Build', 'stage:implement', b.s, M.inBuild == null ? claim('build-n', '?', 'pipeline', 'status') : `${claim('build-n', String(M.inBuild), M.fresh(M.P('pipeline')) !== 'unknown' ? 'pipeline' : 'stages', 'data.byStage.implement')} <small>work items</small>`,
    b.s === 'unknown' ? st('unknown', 'No reading') : '',
    `<span class="wr"><b>Workers</b> ${claim('build-workers', workersText(), 'claims', 'processes "claude: AI session" + claims.worktrees ageHours < 2 by kind')}</span><span class="wr"><b>Runner</b> ${claim('build-runner', runnerText(), 'work', 'work.jobs running + ci.running + watchdog attempts')}</span>`,
    (M.blockedItems ? pinBtn('blocked', `${plural(M.blockedItems, 'work item')} blocked`, 'stage:blocked', 'build-blocked', 'stages', 'items[].blockers') : '') + (M.idle ? pinBtn('stale', `${M.idle} idle for over a week`, 'stage:idle', 'build-idle', 'stages', 'items updatedAt > 7 d') : '')));
  // Check: GitHub is the release gate; this PC and pull requests are advisory.
  const c = M.check;
  let say;
  if (!M.gh) say = 'No reading from GitHub, the release gate.';
  else if (M.recheck && !M.gh.ok) say = 'GitHub failed. This PC is checking develop again.';
  else if (!M.gh.ok) say = `GitHub failed ${M.gh.sha === M.tip ? 'the newest commit' : 'its newest finished run'}. It is a release gate.`;
  else if (c.s === 'unknown') say = 'GitHub passed an older commit, not the newest one yet.';
  else say = 'GitHub passed the newest commit. It is the release gate.';
  const prS = M.fresh(M.P('prs'));
  const locPin = !M.loc ? pinBtn('unknown', 'This PC: no reading', 'ci', 'check-loc', 'ci', 'ci.data.develop[ci.yml]', true)
    : !M.loc.ok ? pinBtn('failed', M.disagree ? 'This PC disagrees: failed' : 'This PC failed', 'ci', 'check-loc', 'ci', 'ci.data.develop[ci.yml] vs rc.data.developCi', true) : '';
  const reqPin = M.reqFail.length ? pinBtn('failed', `${plural(M.reqFail.length, 'master pull request')} failing`, 'prs', 'check-req', 'prs', 'data.rows[].required') : '';
  const prPin = prS === 'unknown' ? pinBtn('unknown', 'Pull requests: no reading', 'prs', 'check-prs', 'prs', 'status', true) : prS === 'stale' ? pinBtn('stale', 'Pull request reading old', 'prs', 'check-prs', 'prs', 'asOf', true) :
    M.advPrs.length ? pinBtn('failed', `${M.advPrs.length} of ${M.prsOpen} pull requests failing`, 'prs', 'check-prs', 'prs', 'data.rows[].failing', true) : '';
  const adv = locPin + prPin;
  out.push(stop('Check', 'ci', c.s, claim('check-word', c.word, 'rc', 'rc.data.developCi + backlog.developSha'), '', claim('check-say', say, 'rc', 'rc.data.gates[github-ci]'), reqPin + (adv ? `<div class="advh">Advisory: holds no release</div>${adv}` : '')));
  // Release
  const r = M.rel, tag = (M.rc.latest?.tag || '?').replace('v0.1.0-', '');
  out.push(stop('Release', 'rc', r.s, `${claim('rel-latest', tag, 'rc', 'data.latest.tag')} <small>${M.since == null ? '' : claim('rel-since', `${M.since.toFixed(1)} h ago`, 'rc', 'data.latest.sinceHours')}</small>`,
    stc(r.s, r.word, 'rel-word', 'rc', 'data.nextAt / gates / heldBy'),
    claim('rel-why', `${cap(M.relWhy)}. Target 2–3\u00a0h.`, 'rc', 'data.gates / data.nextAt; cadence objective'),
    M.gateFail.length > 1 ? pinBtn('blocked', `${M.gateFail.length} of ${M.gates.length} release gates fail`, 'rc', 'rel-gates', 'rc', 'data.gates[].state') : ''));
  return `<section class="card line" aria-label="Delivery line"><div class="rail">${out.join('')}</div></section>`;
}
function fixMeta(f, i) {
  const bits = [];
  if (f.s === 'running' || f.s === 'scheduled') bits.push(claim('fix-s-' + i, f.state, f.panel, f.s === 'running' ? 'recorded attempt' : 'rc.data.nextAt'));
  else if (f.manual) bits.push(claim('fix-s-' + i, 'no automatic start', f.panel, 'watchdog.data.open[].executor'));
  if (f.gate === 'mandatory') bits.push('<span class="tag gate">holds the release</span>');
  else if (f.gate === 'advisory') bits.push('<span class="tag">advisory</span>');
  return bits.join(' · ');
}
function factoryBlock() {
  const max = innerHeight < 720 ? 2 : 3, list = M.fixes.slice(0, max), rest = M.fixes.length - list.length;
  const manual = M.fixes.filter((f) => f.manual).length;
  const note = !M.fixes.length ? '' : claim('fac-note', `${M.started ? `${M.started} in progress` : 'None started yet'}${manual ? `. ${manual} have no automatic start` : ''}`, 'watchdog', 'attempts + re-check runs + jobs; watchdog.data.open[].executor');
  return `<section class="card fac" aria-label="For the factory"><div class="hrow"><h2 class="h"><button type="button" class="hb" data-open="list:fixes">For the factory · ${claim('fac-n', String(M.fixes.length), 'watchdog', 'derived list')}<span class="chev" aria-hidden="true">›</span></button></h2><span class="note">${note}</span></div>
    ${M.fixes.length ? `<ul class="rows">${list.map((f, i) => `<li><button type="button" class="row" data-open="fix:${i}">${st(f.s, '')}<span class="t">${claim('fix-' + i, f.title, f.panel, f.field)}</span><span class="m">${fixMeta(f, i)}</span><span class="chev" aria-hidden="true">›</span></button></li>`).join('')}</ul>${rest > 0 ? `<button type="button" class="more" data-open="list:fixes">${claim('fac-more', `${rest} more`, 'watchdog', 'derived list')}</button>` : ''}`
    : `<div>${stc('verified', 'Nothing for the factory to fix.', 'fac-none', 'watchdog', 'data.open')}</div>`}</section>`;
}
function inboxBlock() {
  const max = innerHeight < 600 ? 2 : innerHeight < 900 ? 3 : 4, list = M.you.slice(0, max), rest = M.you.length - list.length;
  const youF = M.fresh(M.P('decisions'));
  const marked = M.you.some((y) => y.holdsRelease);
  const total = M.you.length;
  const otherBtn = M.youOther.length ? `<button type="button" class="more" data-open="list:youOther">${claim('you-other', `${M.youOther.length} from other projects or not classified`, 'decisions', 'data.open[].project')}</button>` : '';
  return `<section class="card inbox" aria-label="Needs you"><h2 class="h">${IC.you.replace('<svg', '<svg style="width:14px;height:14px"')}Needs you</h2>
    ${youF !== 'live' ? `<div class="empty">${stc('unknown', 'No current reading of your decisions.', 'you-none', 'decisions', 'status')}</div>` : total ? `
    <div class="count num">${claim('you-n', String(total), 'decisions', 'data.open.length')}</div>
    <div class="sub">${claim('you-sub', `${total === 1 ? 'decision waits' : 'decisions wait'} for your answer.${marked ? '' : ' None is marked as holding the release.'}`, 'decisions', 'data.open[].holdsRelease')}</div>
    <ul class="asks">${list.map((y, k) => `<li><button type="button" class="ask${y.holdsRelease ? ' rel' : ''}" data-open="you:${y.i}"><span class="t">${claim('you-' + k, y.title, 'decisions', `data.open[${y.i}].title`)}</span>
      <span class="go"><span class="m">${claim('you-m-' + k, `${PROJECT(y)} · ${plural(y.questions ?? 0, 'choice')} · waiting ${waitTxt(y.waitingDays)}${y.holdsRelease ? ' · holds the release' : ''}`, 'decisions', `data.open[${y.i}].project/questions/waitingDays`)}</span><span class="abtn${k ? ' ghost' : ''}" aria-hidden="true">Answer</span></span></button></li>`).join('')}</ul>
    ${rest > 0 ? `<button type="button" class="more" data-open="list:you">${claim('you-more', `${rest} more`, 'decisions', 'data.open.length')}</button>` : ''}
    ${otherBtn}`
    : `<div class="empty">${IC.verified}${claim('you-none', 'Nothing needs you.', 'decisions', 'data.own = 0')}</div>${otherBtn}`}</section>`;
}
const PART_IDS = ['ci', 'prs', 'usage', 'watchdog', 'tasks', 'conductor', 'resources', 'processes', 'work', 'release', 'gate', 'claims', 'homestretch'];
function partsBlock() {
  const ids = PART_IDS.filter((id) => SNAP.panels.some((p) => p.id === id));
  const bad = ids.filter((id) => M.hstate(M.P(id)) !== 'verified').length;
  const plan = M.fresh(M.P('delivery')), told = M.P('delivery').data?.headline;
  const planBtn = `<button type="button" class="partsbtn" data-open="list:delivery">${plan === 'unknown' || !told ? stc('unknown', 'Release plan and priorities: no reading', 'plan', 'delivery', 'status')
    : plan === 'live' ? claim('plan', told, 'delivery', 'data.headline') : stc('stale', told, 'plan', 'delivery', 'data.headline')}</button>`;
  return `<footer class="parts">${planBtn}<button type="button" class="partsbtn" data-open="list:parts">Factory parts · ${bad ? stc('blocked', `${bad} of ${ids.length} need attention`, 'parts', '*', `health of ${ids.length} part readings`) : stc('verified', `all ${ids.length} working`, 'parts', '*', `health of ${ids.length} part readings`)}</button></footer>`;
}
function renderHome() { return `${header()}<main class="home">${verdict()}${inboxBlock()}${lineBlock()}${factoryBlock()}</main>${partsBlock()}`; }

// ---------- drawers: the diagnostics live here ----------
const PLAIN = {rc:'Release', delivery:'Release plan and priorities', backlog:'Scope: Must and Should', work:'Factory jobs', prs:'Pull requests', ci:'Checks on develop', usage:'AI usage', pipeline:'Work items', stages:'Work items in each step', homestretch:'Home Stretch app', conductor:'Conductor', claims:'Branches', processes:'Processes on this PC', release:'Release run', watchdog:'Watchdog', tasks:'Scheduled tasks', gate:'Fidelity gate', decisions:'Decisions waiting for you', resources:'Machine'};
const COLS = {prs:{rows:['number', 'title', 'harness', 'base', 'failing', 'tally']}, ci:{develop:['workflow', 'conclusion', 'sha', 'at', 'reason'], running:['what', 'workflow', 'sha', 'minutes'], queued:['what', 'workflow', 'sha', 'minutes'], workflows:['workflow', 'runs', 'success', 'failure', 'medianWaitMin', 'medianRunMin'], slowestJobs:['job', 'status', 'minutes'], agents:['name', 'state', 'slots', 'running', 'hold'], stuckRecords:['request', 'job', 'days']},
  tasks:{rows:['name', 'state', 'lastRun', 'nextRun', 'meaning']}, watchdog:{open:['class', 'since', 'attempts', 'action', 'evidence']}, decisions:{open:['title', 'project', 'questions', 'waitingDays']},
  processes:{rows:['role', 'runningMinutes', 'cpuSeconds', 'memoryMB']}, claims:{worktrees:['branch', 'kind', 'backlog', 'ageHours']}, work:{jobs:['id', 'state', 'minutes']}, rc:{gates:['name', 'state', 'detail', 'source']}, stages:{items:['item', 'title', 'stage', 'idleDays']}};
const HEAD = {number:'PR', harness:'from', failing:'failing checks', tally:'checks', sha:'commit', at:'when', lastRun:'last run', nextRun:'next run', medianWaitMin:'median wait (min)', medianRunMin:'median run (min)', runningMinutes:'running (min)', cpuSeconds:'CPU (s)', memoryMB:'memory (MB)', ageHours:'last commit (h ago)', waitingDays:'waiting (days)', class:'kind', meaning:'what it means', updatedAt:'last change', blockers:'blockers', idleDays:'idle (days)', kind:'work', moved:'times moved', since:'first promised', now:'now in'};
function cellOf(k, v) {
  if (v == null || v === '') return '';
  if (typeof v === 'number' && v > 1e12) return esc(`${hhmm(v)} (${ago(M.now - v)})`);
  if (k === 'minutes' && v > 1440) return `<span class="st s-stale">${IC.stale}${Math.round(v / 1440)} days: stuck record</span>`;
  if (k === 'number') return `<a href="https://github.com/abhinavjp/unravis/pull/${+v}" target="_blank" rel="noopener">#${+v}</a>`;
  if (k === 'sha') return `<span class="mono">${esc(short(v))}</span>`;
  if (k === 'tally') return `${+v.pass} passed${v.fail ? `, <b class="s-failed">${+v.fail} failed</b>` : ''}${v.wait ? `, ${+v.wait} running` : ''}`;
  if (k === 'conclusion') return st(v === 'success' ? 'verified' : v === 'failure' ? 'failed' : 'unknown', v === 'success' ? 'Passed' : v === 'failure' ? 'Failed' : v);
  if (k === 'state' && ['pass', 'fail', 'unknown'].includes(v)) return st(v === 'pass' ? 'verified' : v === 'fail' ? 'failed' : 'unknown', v === 'pass' ? 'Passes' : v === 'fail' ? 'Fails' : 'No reading');
  if (k === 'kind') return esc(v === 'product' ? 'Unravis' : v);
  if (Array.isArray(v)) return esc(v.map((x) => (x && typeof x === 'object' ? x.text ?? JSON.stringify(x) : x)).join(', '));
  if (typeof v === 'object') return esc(JSON.stringify(v).slice(0, 80));
  if (typeof v === 'number') return String(Math.round(v * 10) / 10);
  return esc(String(v).slice(0, 160));
}
// Ageing and repeated deferrals, in the backlog drill-down only (the home page stays as approved). A move is never progress.
function deferralBlock(data) {
  const rows = data?.deferrals || [], c = data?.deferralCounts;
  if (!c) return '';
  return `<div><h3 class="h">Moved to a later release</h3><p class="lead" style="font-size:13.5px">${esc(c.total ? `${plural(c.total, 'open item')} moved at least once (${c.must} Must-haves), ${c.repeat} of them more than once. The Factory starts these first when they can start; a move never counts as progress.` : 'No open Must or Should item has been moved to a later release.')}</p>${rows.length ? tableOf(rows, ['id', 'priority', 'moved', 'since', 'now', 'text'], 25) : ''}</div>`;
}
function tableOf(arr, cols, max = 14) {
  if (!Array.isArray(arr) || !arr.length || typeof arr[0] !== 'object') return '';
  const keys = cols || Object.keys(arr[0]).filter((k) => !/^(id|pid|started|lastSeen|line|section|startedAt|publishedAt|health|rank|detail|asks|readable|page|round)$/.test(k)).slice(0, 6);
  return `<table class="tbl"><thead><tr>${keys.map((k) => `<th>${esc(HEAD[k] || k)}</th>`).join('')}</tr></thead><tbody>${arr.slice(0, max).map((r) => `<tr>${keys.map((k) => `<td>${cellOf(k, r[k])}</td>`).join('')}</tr>`).join('')}</tbody></table>${arr.length > max ? `<div class="muted" style="font-size:12.5px;margin-top:4px">${arr.length - max} more rows in <a href="/status">All details</a>.</div>` : ''}`;
}
const freshPill = (p) => { const f = M.fresh(p); return f === 'live' ? pill('verified', 'Current reading') : f === 'stale' ? pill('stale', 'Stale reading') : pill('unknown', 'No reading'); };
const readingLine = (p) => `<dl class="kv"><dt>Reading</dt><dd>${p.asOf ? `as of ${hhmm(p.asOf)} (${ago(M.now - p.asOf)})` : 'none'}${p.limitMs ? `; counts as stale after ${Math.round(p.limitMs / MIN)} min` : ''}${p.reason ? `. ${esc(p.reason)}` : ''}</dd><dt>Comes from</dt><dd class="mono">${esc(p.source || '')}</dd></dl>`;
const howWeKnow = (panels) => { const l = CLAIMS.filter((c) => panels.includes(c.panel)); return l.length ? `<details><summary>How we know (${l.length} statements)</summary><div class="ev">${l.map((c) => `<div><span class="q">“${esc(c.text)}”</span><span class="muted">${esc(c.field)} · ${c.asOf ? 'read ' + hhmm(c.asOf) : 'no reading'} · ${c.reading}</span></div>`).join('')}</div></details>` : ''; };
const rawTables = (key, p) => M.fresh(p) === 'unknown' ? '' : Object.entries(p.data || {}).filter(([, v]) => Array.isArray(v) && v.length && typeof v[0] === 'object').map(([k, v]) => `<div><h3 class="h">${esc(k.replace(/([A-Z])/g, ' $1').toLowerCase())}</h3>${tableOf(v, (COLS[key] || {})[k])}</div>`).join('');
const AGE = (t) => t ? Math.floor((M.now - t) / DAY) : null;
const STAGE = {discover:'Discover', prototype:'Prototype', clarify:'Clarify', spec:'Spec', plan:'Plan', implement:'Build', review:'Review', merge:'Merge'};
function itemRows(list) {
  return `<ul class="drows">${[...list].sort((a, b) => ((b.blockers || []).length - (a.blockers || []).length) || ((b.updatedAt || 0) - (a.updatedAt || 0))).map((x) => { const d = AGE(x.updatedAt); const nb = (x.blockers || []).length; const s = nb ? 'blocked' : d != null && d > 7 ? 'stale' : 'todo'; return `<li class="row" style="cursor:default">${st(s, '')}<span class="t">${esc(x.title)} <span class="muted mono">${esc(x.item)}</span></span><span class="m">${nb ? esc(`blocked: ${x.blockers.map((b) => b.text).join('; ')}`.slice(0, 60)) : d == null ? '' : d === 0 ? 'changed today' : `no change ${d} d`}</span><span></span></li>`; }).join('')}</ul>`;
}
function gatesList() {
  if (!M.gates.length) return `<div class="callout">${M.fresh(M.P('rc')) === 'unknown' ? 'No release reading, so no gate is known to pass.' : 'This release reading lists no gates.'}</div>`;
  return `<div><h3 class="h">Release gates (mandatory)</h3><ul class="gates">${M.gates.map((g) => `<li>${st(g.state === 'pass' ? 'verified' : g.state === 'fail' ? 'failed' : 'unknown', g.state === 'pass' ? '' : '')}<span><b>${esc(g.name)}</b>: ${esc(g.detail)}</span><span class="src">${esc(g.source)}</span></li>`).join('')}</ul></div>`;
}
function advisoryList() {
  const a = M.fixes.filter((f) => f.gate === 'advisory');
  return `<div><h3 class="h">Advisory (holds no release)</h3>${a.length ? `<ul class="drows">${a.map((f) => `<li><button type="button" class="row" data-open="fix:${M.fixes.indexOf(f)}">${st('failed', '')}<span class="t">${esc(f.title)}</span><span class="m"></span><span class="chev" aria-hidden="true">›</span></button></li>`).join('')}</ul>` : '<div class="muted">None.</div>'}<div class="muted" style="font-size:12.5px;margin-top:6px">The rc slot, Promote-Develop.ps1 and Release.ps1 read GitHub's checks and Home Stretch's holds, not this PC's check results or pull requests into develop. Those are worth fixing, but they do not stop a release.</div></div>`;
}
function workersDrawer() {
  const P = M.P('claims'), pr = M.P('processes');
  const rows = (M.moved || []).map((w) => ({branch:w.branch, kind:w.kind || 'unclassified', backlog:w.backlog, ageHours:w.ageHours}));
  return `<div><h3 class="h">Workers</h3><p class="lead" style="font-size:13.5px">${esc(`${M.sessions == null ? 'AI sessions: no reading' : plural(M.sessions, 'AI session') + ' running on this PC'}. ${M.moved ? `${plural(M.moved.length, 'branch', 'branches')} had a commit in the last 2 hours.` : 'Branches: no reading.'}`)}</p>
    ${rows.length ? tableOf(rows, ['branch', 'kind', 'backlog', 'ageHours']) : ''}<div class="muted" style="font-size:12.5px;margin-top:4px">${esc(P.data?.kindRule || '')} An AI session's own work is not tied to a branch by any reading, so sessions are counted, not split.</div></div>
    <div><h3 class="h">Runner (unattended)</h3><p class="lead" style="font-size:13.5px">${esc(`${M.jobsRunning == null ? 'Factory jobs: no reading' : plural(M.jobsRunning, 'factory job') + ' running'}, ${M.packetsOpen == null ? 'packets: no reading' : plural(M.packetsOpen, 'work packet') + ' open'}. Home Stretch: ${M.ciRunning == null ? 'no reading' : `${M.ciRunning} running, ${M.ciQueued} queued`}. Watchdog: ${M.retries == null ? 'no reading' : plural(M.retries, 'episode') + ' with a retry'}.`)}</p>
    ${tableOf((M.P('work').data?.jobs || []), ['id', 'state', 'minutes'], 6)}${tableOf((M.P('ci').data?.running || []), ['what', 'workflow', 'sha', 'minutes'], 6)}</div>
    <div class="muted" style="font-size:12.5px">${esc(`Read: branches ${P.asOf ? hhmm(P.asOf) : 'never'}, processes ${pr.asOf ? hhmm(pr.asOf) : 'never'}.`)}</div>`;
}
const HS_WORD = {ready:['verified', 'Ready'], stopped:['blocked', 'Not running'], unhealthy:['failed', 'Not answering'], conflict:['blocked', 'Several copies'], 'not-installed':['unknown', 'Not installed']};
function hsDrawer(hs) {
  const d = hs.data || {}, f = M.fresh(hs);
  if (f === 'unknown') return `<div class="callout">${esc(hs.reason || 'No reading of the Home Stretch app.')}</div>`;
  const [s, w] = HS_WORD[d.state] || ['unknown', d.state || 'Unknown'];
  const b = d.install && d.install.build;
  const acts = (d.actions || []).filter((a) => a.enabled);
  return `<p class="lead">Home Stretch runs the checks on this PC and shows every run, the queue, the machines and the releases.</p>
    <dl class="kv"><dt>State</dt><dd>${st(s, w)} ${esc(d.why || '')}${f === 'stale' ? ' (old reading)' : ''}</dd><dt>Endpoint</dt><dd class="mono">${esc(d.url || 'none answers')}</dd>
    <dt>Installed</dt><dd>${b ? esc(`build ${b.revision || '?'}${b.time ? ` of ${b.time.slice(0, 10)}` : ''}${b.modified ? ' (modified tree)' : ''} at ${d.install.exe}`) : esc(d.install ? `no build info in ${d.install.exe}` : 'unknown')}</dd>
    <dt>Copies</dt><dd>${(d.apps || []).length ? esc(d.apps.map((a) => `pid ${a.pid}: ${a.port ? `port ${a.port}, ${a.answer}` : 'no loopback port'}${a.installed === false ? ', not the installed exe' : ''}`).join('; ')) : 'none running'}</dd></dl>
    <div class="acts">${acts.map((a, i) => `<button type="button" class="btn${i ? ' ghost' : ''}" data-act="${esc(a.id)}" data-consent="${a.consent ? 1 : 0}" title="${esc(a.why)}">${esc(a.label)}</button>`).join(' ')}</div>
    <div id="actOut" class="callout" role="status"${LAST_ACT ? '' : ' hidden'}>${LAST_ACT ? esc(LAST_ACT) : ''}</div>
    <div class="muted" style="font-size:12.5px">${esc(d.note || '')} Start and Recover ask you first; every action is recorded in factory/actions/audit.jsonl and checks Home Stretch answers before it says done.</div>`;
}
function truthBlock() {
  const T = M.RT; if (!T) return '';
  const R = (x) => x.reading === 'live' ? '' : ` <span class="tag">${esc(x.reading === 'last-known' ? 'last known' : x.reading)}</span>`;
  const e = T.currentExecution, c = T.frozenCandidate, n = T.nextScheduled, l = T.latestPublished;
  return `<div><h3 class="h">Where the release is</h3><dl class="kv">
    <dt>Latest published</dt><dd>${esc(l.tag || 'unknown')}${l.publishedAt ? esc(` (${ago(M.now - l.publishedAt)})`) : ''}${R(l)}</dd>
    <dt>Running now</dt><dd>${esc(['running', 'interrupted', 'no-sign-of-life'].includes(e.state) ? `${e.version}: ${e.state} at ${e.stage || '?'}${e.holder ? `, pid ${e.holder.pid} ${e.holder.alive ? 'alive' : 'gone'}` : ''}` : e.state === 'none' ? `nothing${e.lastFinished ? `; last finished ${e.lastFinished.version} (${e.lastFinished.status})` : ''}` : 'unknown')}${R(e)}</dd>
    <dt>Frozen candidate</dt><dd>${c.commit ? `<span class="mono">${esc(short(c.commit))}</span>${c.why ? esc(` (${c.why})`) : ''}` : esc(c.why || 'none')}${R(c)}</dd>
    <dt>Next scheduled</dt><dd>${esc(n.at ? `slot at ${hhmm(n.at)}` : n.text || 'unknown')}${R(n)}</dd></dl></div>`;
}
let LAST_ACT = null, TOKEN = null;
async function runAction(btn) {
  const id = btn.dataset.act;
  if (btn.disabled) return;
  const consent = btn.dataset.consent === '1';
  if (consent && !confirm(`${btn.textContent.trim()}? ${btn.title}`)) return;
  // A tab opened after awaits can be blocked as a popup: open it in the click, point it at the link when the answer comes.
  const tab = id === 'homestretch.open' ? window.open('about:blank', '_blank') : null;
  btn.disabled = true; btn.setAttribute('aria-busy', 'true');
  const out = document.getElementById('actOut'); if (out) { out.hidden = false; out.textContent = 'Working: it is checked before it says done…'; }
  let b;
  try {
    if (!TOKEN) TOKEN = (await (await fetch('/api/session', {cache:'no-store'})).json()).token;
    const r = await fetch(`/api/action/${encodeURIComponent(id)}`, {method:'POST', headers:{'Content-Type':'application/json', 'X-Factory-Token':TOKEN}, body:JSON.stringify({confirm:consent, key:crypto.randomUUID ? crypto.randomUUID() : String(Date.now())})});
    b = await r.json();
    if (r.status === 403) TOKEN = null;
  } catch (error) { b = {outcome:'failed', detail:`the page could not reach the status server (${error.message})`}; }
  if (tab) { if (b.open) { tab.opener = null; tab.location.href = b.open; } else tab.close(); } else if (b.open) window.open(b.open, '_blank', 'noopener');
  LAST_ACT = `${btn.textContent.trim()}: ${b.outcome}${b.joined ? ' (joined the run already in progress)' : ''}. ${b.detail || ''}`;
  btn.disabled = false; btn.removeAttribute('aria-busy');
  await poll();
  const d = document.getElementById('drawer');
  if (d.open && curKey === 'link:hs') openDrawer('link:hs', 'back'); else if (!b.open) openDrawer('link:hs', btn);
}
let opener = null, openedAt = 0, stack = [], curKey = null, leaving = false;
// Per-item trace (read on demand). Every line is a record; "not recorded" is shown as it is.
const TRACE = {};
function traceBody(key) {
  const v = TRACE[key];
  if (!v) return '<div class="callout">Reading the records…</div>';
  if (v.error) return `<div class="callout">${esc(v.error)}</div>`;
  if (key === 'list:items') return `<p class="lead">${v.length} backlog items. Open one to see its records.</p><ul class="rows">${v.map((i) => `<li><button type="button" class="row" data-open="item:${esc(i.id)}">${st(i.mark === 'x' || i.mark === 'X' ? 'verified' : 'todo', '')}<span class="t"><span class="mono">${esc(i.id)}</span> ${esc(i.text)}</span><span class="m">${esc(i.priority)}</span><span class="chev" aria-hidden="true">›</span></button></li>`).join('')}</ul>`;
  const lines = (title, list) => `<div><h3 class="h">${title}</h3>${list.length ? `<ul class="drows">${list.map((x) => `<li>${x}</li>`).join('')}</ul>` : '<div class="muted">not recorded</div>'}</div>`;
  const since = v.waitingSince ? `${AGE(v.waitingSince)} d` : 'not recorded';
  return `<p class="lead">${esc(v.text)}</p>${v.needsYou.length ? `<div class="callout"><b>Needs you:</b> ${v.needsYou.map((r) => `<a href="/round/${encodeURIComponent(r)}" target="_blank" rel="noopener">${esc(r)}</a>`).join(', ')}</div>` : ''}
    ${lines('Now', [['Stage', v.stage], ['Execution', v.execution], ['Owner', v.owner], ['Waiting', since], ['Next action', v.next], ['Pipeline version', v.pipelineVersion]].map(([k, x]) => `<b>${k}:</b> ${esc(x)}`))}
    ${lines('Stages', v.ladder.map((s) => `<b>${esc(s.name)}:</b> ${esc(s.status)}${s.justification ? esc(` (why: ${s.justification})`) : ''}${s.evidence.length ? `<br><span class="muted">${s.evidence.map(esc).join('<br>')}</span>` : ''}`))}
    ${lines('Blockers', v.blockers.map((b) => esc(`${b.text} (${b.source})`)))}
    ${lines('Dependencies', v.dependencies.map((d) => esc(`${d.ref}: ${d.source}`)))}
    ${lines('Decisions', v.decisions.map((d) => esc(`${d.round}: ${d.title}${d.answered === null ? '' : d.answered ? ' (answered)' : ' (waiting)'}`)))}
    ${lines('Prototypes', v.prototypes.map(esc))}
    ${lines('Pull requests', v.prs.map((p) => `<a href="${esc(p.url)}" target="_blank" rel="noopener">#${p.number}</a> ${esc(`${p.state}: ${p.title}`)}`))}
    ${lines('Commits on develop', v.commits.map((c) => esc(`${c.sha} ${c.subject}`)))}
    ${lines('Home Stretch runs', v.runs.map((x) => esc(`${x.id} ${x.workflow}: ${x.conclusion}`)))}
    ${lines('Work items and jobs', v.workItems.concat(v.jobs).map(esc))}
    ${v.unreadable.length ? `<div class="callout">Could not read: ${esc(v.unreadable.slice(0, 8).join(', '))}. "not recorded" may be wrong for these.</div>` : ''}`;
}
async function loadTrace(key) {
  try {
    const r = await fetch(key === 'list:items' ? '/api/item' : `/api/item/${encodeURIComponent(key.slice(5))}`, {cache:'no-store'});
    const v = await r.json();
    TRACE[key] = r.ok ? v : {error: v.error || `HTTP ${r.status}`};
  } catch (error) { TRACE[key] = {error: error.message}; }
  if (curKey === key && document.getElementById('drawer').open) document.getElementById('dBody').innerHTML = traceBody(key);
}
function openDrawer(key, from, nested) {
  const d = document.getElementById('drawer'), b = document.getElementById('dBody');
  if (nested) stack.push(curKey); else if (from !== 'back') { stack = []; opener = from; }
  curKey = key;
  let title = '', state = '', body = '';
  if (key === 'list:items' || key.startsWith('item:')) {
    title = key === 'list:items' ? 'Backlog items' : key.slice(5);
    body = traceBody(key); loadTrace(key);
  } else if (key === 'list:legend') {
    title = 'What the shapes mean';
    body = `<div class="legendlist">${[['verified', 'Checked and passed, on the named commit.'], ['running', 'In progress, with evidence: a check, a job, a retry or a recent commit.'], ['failed', 'Ran and failed.'], ['blocked', 'Cannot move until something else happens.'], ['stale', 'The reading is older than its limit, or an item has not changed for over a week.'], ['unknown', 'No reading. Never shown as healthy.'], ['todo', 'Nobody has started it: no retry, re-check or job is recorded.']].map(([s, t]) => `<div>${st(s)}<span>${t}</span></div>`).join('')}
      <div><span class="st">${IC.you}Needs you</span><span>A decision only you can make. Everything else is the factory's.</span></div>
      <div><span class="tag gate">holds the release</span><span>A mandatory release gate fails: the rc slot, Promote-Develop.ps1 or Release.ps1 refuses until it passes.</span></div>
      <div><span class="tag">advisory</span><span>A failure no release script reads: this PC's checks, pull requests into develop. Worth fixing; it does not stop a release.</span></div>
      <div><span class="bar" style="width:120px;margin:0"><i class="seg-done" style="width:30%"></i></span><span>Must-haves verified: ticked in the backlog, which the owner rule allows only after it works on live data. Nothing else fills the bar.</span></div></div>`;
  } else if (key === 'list:sources') {
    title = 'Readings behind this page';
    body = `<p class="lead">Every statement on the home page comes from one of these readings. Older than its limit is stale; missing is unknown, never healthy.${M.lost ? esc(` The status server has not answered for ${Math.round(M.lostMs / 1000)} s${lastError ? ` (${lastError})` : ''}.`) : ''}</p>` + tableOf(SNAP.panels.map((p) => ({reading:PLAIN[p.id] || p.id, state:M.fresh(p), 'as of':p.asOf ? `${hhmm(p.asOf)} (${ago(M.now - p.asOf)})` : 'none', limit:p.limitMs ? `${Math.round(p.limitMs / MIN)} min` : 'none'})), null, 20);
  } else if (key === 'list:parts') {
    title = 'Factory parts';
    const ids = PART_IDS.filter((id) => SNAP.panels.some((p) => p.id === id));
    body = `<p class="lead">The programs that keep the factory running. A problem in any of them is also listed under "For the factory".</p><ul class="drows">${ids.map((id) => { const s = M.hstate(M.P(id)); return `<li><button type="button" class="row" data-open="${id}">${st(s, '')}<span class="t">${esc(PLAIN[id])}</span><span class="m">${WORD[s]}</span><span class="chev" aria-hidden="true">›</span></button></li>`; }).join('')}</ul>`;
  } else if (key === 'list:delivery') {
    const p = M.P('delivery'), d = p.data || {};
    title = 'Release plan and priorities'; state = freshPill(p);
    // The report's own words for how sure each line is: only what is not simply checked gets a mark.
    const part = (name, rows) => `<h3>${name}</h3>${(rows || []).length ? `<ul class="drows">${rows.map((x) => `<li>${x.label === 'verified' ? '' : `<span class="tag">${esc(x.label)}</span> `}${esc(x.text)}</li>`).join('')}</ul>` : '<p class="muted">No reading.</p>'}`;
    body = `<p class="lead">From the newest hourly report, written without AI.${d.headline ? '' : ` ${esc(p.summary || p.reason || 'No report carries these lines yet.')}`}</p>${part('Next release', d.release)}${part('Progress by priority', d.priorities)}${part('Inactive workers and corrections', d.workers)}`;
  } else if (key === 'link:hs') {
    const hs = M.P('homestretch');
    title = 'Home Stretch'; state = freshPill(hs);
    body = hsDrawer(hs);
  } else if (key === 'list:you' || key === 'list:youOther') {
    const other = key === 'list:youOther', rows = other ? M.youOther : M.you;
    title = other ? `Other projects · ${rows.length}` : `Needs you · ${rows.length}`;
    body = `<p class="lead">${other ? 'Rounds in the shared decision folder that belong to another project, or that do not record their project. They are not Unravis decisions and are not counted here; answer them in their own project.' : 'Every Unravis, Factory and Home Stretch round waiting for your answer: holding the release or blocking Unravis first, then Unravis, then Factory and Home Stretch. Within each, the longest waiting first.'}</p><ul class="drows">${rows.map((y) => `<li><button type="button" class="row" data-open="you:${y.i}">${st(y.holdsRelease ? 'blocked' : 'todo', '')}<span class="t">${esc(y.title)}</span><span class="m">${esc(`${PROJECT(y)} · waiting ${waitTxt(y.waitingDays)}`)}</span><span class="chev" aria-hidden="true">›</span></button></li>`).join('')}</ul>`;
  } else if (key.startsWith('you:')) {
    const y = (M.P('decisions').data?.open || [])[+key.slice(4)] || {};
    title = y.title || 'Decision'; state = pill('blocked', 'Waiting for you');
    body = `<dl class="kv"><dt>Project</dt><dd>${esc(y.project ? PROJECT(y) : 'Not recorded by this round')}</dd><dt>Choices</dt><dd>${esc(y.questions ?? 'unknown')}</dd><dt>Waiting</dt><dd>${waitTxt(y.waitingDays)}</dd><dt>Holds the release</dt><dd>${y.holdsRelease ? 'Yes: the next release waits for this answer' : (y.rank ?? 4) > 2 ? 'No: not an Unravis round' : 'Not marked by this round'}</dd>${(y.blocks || []).length ? `<dt>Blocks</dt><dd>${esc(y.blocks.map((b) => `${b.ref}${b.reason ? ` (${b.reason})` : ''}`).join('; '))}</dd>` : ''}${y.purpose ? `<dt>Purpose</dt><dd>${esc(y.purpose)}</dd>` : ''}<dt>Round</dt><dd class="mono">${esc(y.round)}</dd></dl>
      ${(y.detail || []).map((q, n) => `<div class="callout"><b>${n + 1}. ${esc(q.title)}</b>${q.question ? `<div>${esc(q.question)}</div>` : ''}${q.options && q.options.length ? `<div class="muted" style="margin-top:4px">Choices: ${esc(q.options.join(' · '))}</div>` : ''}${q.rec && q.rec.length ? `<div style="margin-top:4px">Recommended: <b>${esc(q.rec.join(', '))}</b></div>` : ''}</div>`).join('')}
      ${y.page ? `<div><a class="btn" href="/round/${encodeURIComponent(y.round)}" target="_blank" rel="noopener">Answer on the decision page</a></div><div class="muted" style="font-size:12.5px">The page cannot send anything itself: after Submit, copy the answers and paste them into the project thread.</div>` : '<div class="callout">This round has no decision page on this PC yet. Answer it in the project thread.</div>'}`;
  } else if (key.startsWith('fix:') || key === 'list:fixes') {
    if (key === 'list:fixes') {
      title = `For the factory · ${M.fixes.length}`;
      body = `<p class="lead">Problems the factory can fix inside its approval rules. None of them needs a decision from you. A row says "started" only when a retry, re-check or job is recorded. Release blockers come first.</p><ul class="drows">${M.fixes.map((f, i) => `<li><button type="button" class="row" data-open="fix:${i}">${st(f.s, '')}<span class="t">${esc(f.title)}</span><span class="m">${esc(f.state)}${f.gate === 'mandatory' ? ' · <span class="tag gate">holds the release</span>' : f.gate === 'advisory' ? ' · <span class="tag">advisory</span>' : ''}</span><span class="chev" aria-hidden="true">›</span></button></li>`).join('')}</ul>
        <div class="callout">${esc(`${M.jobsRunning == null ? 'Factory jobs: no reading' : plural(M.jobsRunning, 'factory job') + ' running'} and ${M.packetsOpen == null ? 'packets: no reading' : plural(M.packetsOpen, 'work packet') + ' open'} right now.`)}</div>`;
    } else {
      const f = M.fixes[+key.slice(4)] || {title:'Gone', panel:'rc', s:'unknown', state:'No longer listed'}; const p = M.P(f.panel);
      title = f.title; state = pill(f.s, f.state);
      body = `<dl class="kv"><dt>Evidence</dt><dd>${esc(f.ev || 'none recorded')}</dd>${f.fix ? `<dt>What fixes it</dt><dd>${esc(f.fix)}</dd>` : ''}<dt>Release</dt><dd>${f.gate === 'mandatory' ? 'Holds the release: a release gate refuses until this passes.' : f.gate === 'advisory' ? 'Advisory: no release script reads it.' : 'Not a release gate.'}</dd><dt>Started?</dt><dd>${f.s === 'running' || f.s === 'scheduled' ? esc(f.state) : 'No: no retry, re-check or job is recorded for it.'}${f.manual ? ' Nothing starts it automatically: a factory session has to.' : ''}</dd><dt>Read</dt><dd>${p.asOf ? `${hhmm(p.asOf)} (${ago(M.now - p.asOf)})` : 'no reading'}, from ${esc(PLAIN[f.panel])}</dd></dl>
        <div><button type="button" class="btn" data-open="${esc(f.link || f.panel)}">${f.link === 'link:hs' ? 'Open Home Stretch actions' : 'Open the full reading'}</button></div>`;
    }
  } else if (key.startsWith('stage:') || key === 'scope:blocked') {
    const k = key.slice(6), open = M.ITEMS.filter((x) => x.stage !== 'done');
    let list, lead;
    if (key === 'scope:blocked') {
      const ms = M.mustBlocked || (M.P('backlog').data?.open?.Must || []).filter((x) => x.health === 'blocked');
      title = `${plural(M.must ? M.must.blocked : 0, 'Must-have')} waiting on something`; state = freshPill(M.P('backlog'));
      body = `<p class="lead">Their text in the backlog says blocked, waiting or parked.</p>${ms.length ? tableOf(ms, ['id', 'text'], 40) : ''}${M.must && ms.length < M.must.blocked ? `<div class="muted">${M.must.blocked - ms.length} more are not in this reading.</div>` : ''}`;
    } else {
      if (k === 'blocked') { list = M.buildItems.filter((x) => (x.blockers || []).length); title = `${plural(M.blockedItems, 'blocked work item')}`; lead = 'Each has an open blocker in its work-item record.'; }
      else if (k === 'idle') { list = M.idleList; title = `${M.idle} work items idle for over a week`; lead = 'No change to the item for 7 days or more. Idle is not the same as abandoned: check the branch before closing one.'; }
      else { list = open.filter((x) => x.stage === k); title = `${STAGE[k] || k}: ${list.length} work items`; lead = `Every open work item at this step.${k === 'implement' && M.countsDiffer ? ` The sweep counts ${M.by.implement || 0}; the item records list ${list.length}.` : ''}`; }
      state = freshPill(M.P('stages'));
      const steps = Object.keys(STAGE).map((s) => [s, open.filter((x) => x.stage === s).length]).filter(([, n]) => n);
      const others = steps.map(([s, n]) => `<button type="button" class="more" data-open="stage:${s}">${STAGE[s]} ${n}</button>`).join('');
      body = `${k === 'implement' ? workersDrawer() : ''}<div><h3 class="h">${esc(title)}</h3><p class="lead" style="font-size:13.5px">${esc(lead)}</p>${list.length ? itemRows(list) : `<div class="muted">${M.fresh(M.P('stages')) === 'unknown' ? 'No item list: the work-item reading is missing.' : 'No items.'}</div>`}</div>${others ? `<div><h3 class="h">Other steps</h3><div style="display:flex;flex-wrap:wrap;gap:2px">${others}</div></div>` : ''}
        <div class="muted" style="font-size:12.5px">${esc(M.P('stages').data?.rule || '')}</div>`;
      if (k === 'implement') title = 'Build: who works, and on what';
    }
  } else {
    const p = M.P(key);
    title = PLAIN[key] || p.title || key; state = freshPill(p);
    let lead = '';
    if (key === 'ci') {
      lead = `<div class="ev">${M.gh ? `<div>${st(M.gh.ok ? 'verified' : 'failed', `GitHub: ${M.gh.ok ? 'passed' : M.gh.conclusion} ${M.gh.sha}${M.gh.at ? ' at ' + hhmm(M.gh.at) : ''}`)}<span>The release gate: the rc slot and Release.ps1 wait for it.</span></div>` : `<div>${st('unknown', 'GitHub: no reading')}</div>`}
        ${M.loc ? `<div>${st(M.loc.ok ? 'verified' : 'failed', `This PC (Home Stretch): ${M.loc.ok ? 'passed' : 'failed'} ${M.loc.sha} at ${hhmm(M.loc.at)}`)}<span>Advisory: no release script reads it.${M.loc.ok ? '' : esc(` What failed: ${M.loc0.reason || ''}`)}</span></div>` : `<div>${st('unknown', 'This PC: no reading')}</div>`}
        ${M.tip ? `<div><span>Newest develop commit: <span class="mono">${esc(M.tip)}</span>${M.gh && M.gh.sha === M.tip ? ', judged by GitHub.' : ', not yet judged by GitHub.'}</span></div>` : ''}
        ${M.disagree ? '<div><b>The two checkers disagree on the same commit.</b><span>GitHub decides the release; this PC\'s failure is advisory until a release script reads it.</span></div>' : ''}</div>
        <div>${M.recheck ? st('running', `Re-check running on ${short(M.recheck.sha)}`) : (p.data?.running || []).length ? st('running', `${(p.data.running || []).length} running now`) : `<span class="muted">Nothing running or queued right now.${(p.data?.stuckRecords || []).length ? ' Old records that still say "running" are stuck records, not runs.' : ''}</span>`}</div>${gatesList()}${advisoryList()}`;
    }
    if (key === 'prs') lead = `<p class="lead">${esc(`${M.failingPrs.length} of ${M.prsOpen ?? '?'} open pull requests have a failing check. ${M.reqFail.length ? `${plural(M.reqFail.length, 'pull request')} into master fail a required check (${(p.data?.requiredNote || '').replace(/^Required on master[^:]*: /, '').replace(/\..*$/, '')}): those hold a release.` : 'None into master fails a required check, so none holds a release.'}`)}</p>`;
    if (key === 'rc') lead = `${truthBlock()}<p class="lead">${esc(`Latest ${M.rc.latest?.tag || 'unknown'}, ${M.since == null ? '' : M.since.toFixed(1) + ' h ago'}. ${M.rel.word}: ${M.relWhy}.`)}</p>${gatesList()}${M.rc.readiness ? `<div class="callout"><b>The release reading says:</b> ${esc(M.rc.readiness)}</div>` : ''}${advisoryList()}`;
    if (key === 'backlog') lead = `<p class="lead">${M.must ? esc(`Must-haves: ${M.must.done} verified, ${M.must.built} touched on develop, ${M.must.todo} not touched, of ${M.must.total}. Should-haves: ${M.should.done} verified, ${M.should.built} touched, of ${M.should.total}.`) : 'No reading.'}</p><div class="callout">Verified means ticked in the backlog, which the owner rule allows only after it works on live data. Touched means a develop commit names the item: built, groomed or only mentioned. Only verified fills the bar.</div>${deferralBlock(M.P('backlog').data)}`;
    if (key === 'processes') lead = `<p class="lead">${esc(`${M.sessions ?? '?'} of ${(p.data?.rows || []).length} watched processes are AI sessions.`)}</p>`;
    if (key === 'claims') lead = `<p class="lead">${esc(`${M.moved ? M.moved.length : '?'} of ${(p.data?.worktrees || []).length} branches had a commit in the last 2 hours.`)}</p><div class="callout">${esc(p.data?.kindRule || '')}</div>`;
    if (key === 'backlog') lead += '<div><button type="button" class="btn" data-open="list:items">Trace a backlog item</button></div>';
    body = `${lead || `<p class="lead">${esc(p.summary || p.reason || '')}</p>`}${howWeKnow([key])}${readingLine(p)}
      ${rawTables(key, p) ? `<details><summary>All rows</summary>${rawTables(key, p)}</details>` : ''}<div class="muted" style="font-size:12.5px">Every reading in full: <a href="/status">All details</a>.</div>`;
  }
  document.getElementById('dBack').hidden = !stack.length;
  document.getElementById('dTitle').textContent = title;
  document.getElementById('dState').innerHTML = state;
  b.innerHTML = body;
  if (!d.open) { d.showModal(); history.pushState({drawer:1}, ''); } else if (nested) history.pushState({drawer:stack.length + 1}, '');
  d.querySelector('.dw').scrollTop = 0; openedAt = Date.now();
  if (nested || from === 'back') document.getElementById('dTitle').focus();
}
document.getElementById('dBack').addEventListener('click', () => history.back());
const closeDrawer = () => { const d = document.getElementById('drawer'); if (d.open) d.close(); };
document.getElementById('dClose').addEventListener('click', closeDrawer);
document.getElementById('drawer').addEventListener('close', () => {
  if (!leaving && history.state && history.state.drawer) history.go(-(stack.length + 1));
  leaving = false; stack = [];
  const key = opener && opener.dataset ? opener.dataset.open : null;
  render();   // readings that arrived while the drawer was open
  const again = key ? document.querySelector(`#app [data-open="${CSS.escape(key)}"]`) : null;
  const target = again && again.matches('button,a') ? again : again ? again.querySelector('button') : null;
  if (target) target.focus();
});
window.addEventListener('popstate', () => { const d = document.getElementById('drawer'); if (!d.open) return; if (stack.length) openDrawer(stack.pop(), 'back'); else { leaving = true; d.close(); } });
document.getElementById('drawer').addEventListener('click', (e) => { if (e.target.id === 'drawer' && Date.now() - openedAt > 400) closeDrawer(); });

function render() {
  if (!SNAP) {
    document.getElementById('app').innerHTML = `<header class="top"><div class="brand">Factory</div></header><main class="home"><section class="verdict v-unknown"><span class="mark">${IC.unknown}</span><div><h1>${esc(lastError ? 'The status server does not answer' : 'Reading the factory…')}</h1><p>${esc(lastError ? `No reading yet (${lastError}). Nothing is shown as healthy without one.` : 'The first reading takes a few seconds.')}</p></div></section></main>`;
    return;
  }
  if (document.getElementById('drawer').open) return;   // re-rendered when it closes
  const focusKey = document.activeElement && document.activeElement.closest && document.activeElement.closest('#app [data-open]') ? document.activeElement.closest('[data-open]').dataset.open : null;
  M = derive(SNAP, lastOk ? Date.now() - lastOk : 0); CLAIMS = [];
  // The DOM is replaced only when the words change, so a poll never swaps a button out from under the pointer or the focus.
  const html = renderHome();
  if (html !== lastHtml) { document.getElementById('app').innerHTML = html; lastHtml = html; }
  window.CLAIMS = CLAIMS;
  document.title = `${M.v.t} · Factory`;
  if (focusKey) { const el = document.querySelector(`#app [data-open="${CSS.escape(focusKey)}"]`); const t = el && (el.matches('button,a') ? el : el.querySelector('button')); if (t) t.focus(); }
}
document.addEventListener('click', (e) => {
  const a = e.target.closest('[data-act]');
  if (a && M) { e.preventDefault(); runAction(a); return; }
  const o = e.target.closest('[data-open]');
  if (!o || !M) return;
  e.preventDefault();
  if (o.closest('#drawer')) openDrawer(o.dataset.open, null, true); else openDrawer(o.dataset.open, o.closest('button,a') || o.querySelector('button'));
});
async function poll() {
  try {
    const r = await fetch('/api/snapshot', {cache:'no-store'});
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    SNAP = await r.json(); lastOk = Date.now(); lastError = null;
  } catch (error) { lastError = error.message; }
  render();
}
let rz; window.addEventListener('resize', () => { clearTimeout(rz); rz = setTimeout(render, 120); });
poll(); setInterval(poll, 5000);
