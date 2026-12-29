'use strict';
// Homestretch: the page. Overview, Runs, one run with its live log, Releases and Machines.
// Every view is a function that returns HTML from D (data.js) and is painted with innerHTML; all text goes through esc().
// Sizes that depend on data are written as data-h / data-w / data-flex and applied by applyDyn (the page's CSP forbids style="").

const P = () => D.projects.find((p) => p.id === D.pid) || {};
const REPO = () => P().repo || '';
const ghUrl = (path) => `https://github.com/${REPO()}${path}`;

// ---------- write actions that are not built yet ----------
const LATER = (why) => toast('Later, not in the first release. ' + why);
const WHY = {
  cancel: 'Cancel needs write actions built first, and it only works for runs on this PC.',
  rerun: 'Re-run needs write actions built first.',
  rerunjob: 'Re-running only the failed job needs write actions and a change to the runner.',
  pause: 'Pause needs write actions built first, and it only works for this PC.',
};
const laterBtn = (cls, icon, label, why, extra) => `<button type="button" class="${cls} later" data-later="${esc(why)}" title="Not available yet. ${esc(why)}" ${extra || ''}>${icon}${label}</button>`;

// ---------- reading the runner's words ----------
// "q-20261125-101500-..." is the request id; the run's wait is the time between the request and the start.
function waitMs(r) {
  const m = /^q-(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)(\d\d)/.exec(r.request || '');
  if (!m || !r.start) return null;
  const q = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]);
  const w = Date.parse(r.start) - q;
  return w >= 0 && w < 864e5 ? w : null;
}
const parseWhy = (reason) => { const m = /^job ([^,]+), step (\d+) (.+)$/.exec(reason || ''); return m ? { job: m[1], n: +m[2], name: m[3] } : null; };
function whereHtml(r) {
  const s = norm(r.status);
  if (s === 'passed') return '<span class="where none">All steps passed</span>';
  if (s === 'running') return '<span class="where none">Running…</span>';
  const w = parseWhy(r.reason);
  if (w) return `<span class="where"><span class="j">${esc(w.job)} › ${w.n}</span> ${esc(w.name)}</span>`;
  if (s === 'stopped' || s === 'waiting' || !r.reason) return `<span class="where none">${esc(r.reason || ({
    waiting: 'Waiting for a machine', stopped: 'Stopped before it finished', failed: 'Failure details not recorded',
  })[s] || 'No details recorded')}</span>`;
  return `<span class="where">${esc(r.reason)}</span>`;
}

// What GitHub's own run said, from the shadow comparison ("pr 294 d87cff2e8e fast-build: local fail, GitHub pass").
let DIS = [];
function loadDis() {
  const a = (D.overview && D.overview.shadow && D.overview.shadow.disagreeing) || [];
  DIS = a.map((x) => { const m = /^pr (\d+) ([0-9a-f]+) ([^:]+): (.+)$/.exec(x); return m && { pr: +m[1], sha: m[2], ctx: m[3], txt: m[4] }; }).filter(Boolean);
}
const disFor = (r) => (r.pr ? DIS.find((d) => d.pr === r.pr && (r.headSha || r.sha || '').startsWith(d.sha)) || null : null);

// The agreement cell names the commit each side judged (the comparison's own rows). A row for another commit of the same pull
// request is said to be another commit; no row is "not compared yet". Never a bare "agrees".
const OUT = { pass: 'passed', fail: 'failed', pending: 'running', none: 'no result' };
function agreementHtml(r) {
  if (!r.pr) return '';
  const rows = ((D.overview && D.overview.shadow && D.overview.shadow.rows) || []).filter((x) => x.kind === 'pr' && x.number === r.pr);
  const sha = r.headSha || r.sha || '';
  const mine = rows.filter((x) => sha && (x.sha.startsWith(sha) || sha.startsWith(x.sha)));
  const c = (s) => `<span class="mono">${esc(short(s))}</span>`;
  if (mine.length) {
    const bad = mine.find((x) => x.verdict === 'disagree') || mine[0];
    const both = `Local ${esc(OUT[bad.local] || bad.local)} · GitHub ${esc(OUT[bad.github] || bad.github)} on ${c(bad.sha)}`;
    return bad.verdict === 'agree' ? `<span class="muted">Agree on ${c(bad.sha)}</span>` : `<span class="muted">${both}</span>`;
  }
  if (rows.length) return `<span class="muted">Compared on ${c(rows[0].sha)}, a different commit from this run (${c(sha)})</span>`;
  return `<span class="muted">Not compared yet (${c(sha)})</span>`;
}
// A pull request GitHub reports as merged (null when GitHub has not been read: then nothing is treated as merged).
const mergedPR = (n) => (D.merged && D.merged.merged || []).find((m) => m.pr === n) || null;

// How often the same step failed in the last 12 finished runs of this workflow (counts only).
function stepRate(r) {
  const w = parseWhy(r.reason); if (!w) return null;
  const rs = D.runs.filter((x) => x.workflow === r.workflow && ['failed', 'passed'].includes(norm(x.status))).slice(0, 12);
  const same = rs.filter((x) => { const y = parseWhy(x.reason); return y && y.job === w.job && y.n === w.n; }).length;
  return { same, of: rs.length };
}
// How long a branch has been red: walk the pushes from the newest back to the last pass.
function redSince(branch, wf) {
  const rs = D.runs.filter((x) => x.branch === branch && x.workflow === wf && !x.pr && ['failed', 'passed'].includes(norm(x.status)));
  let since = null; let sawPass = false;
  for (const x of rs) { if (norm(x.status) === 'failed') since = x.start; else { sawPass = true; break; } }
  return since ? { since, sure: sawPass, n: rs.length } : null;
}

// ---------- state ----------
const S = { job: null, step: null, detailOpen: false, jobFilter: 'all', showPassed: false, readRunQuery: true, revealRunDetail: false, causeLogs: null,
  logQ: '', cq: '', logHit: 0, logFilter: 'all', wrap: true, follow: true, full: false, rel: null, menu: null, pin: null, lineTop: 0, runErr: '' };

// ---------- routing ----------
const route = () => {
  const raw = location.hash.replace(/^#\/?/, ''); const [path, qs] = raw.split('?'); const h = path.split('/');
  return { name: h[0] || 'overview', id: h[1] ? decodeURIComponent(h[1]) : null, q: new URLSearchParams(qs || '') };
};
const go = (p) => { location.hash = p; };
function setQuery(upd) {
  const raw = location.hash.replace(/^#\/?/, ''); const [base, qs] = raw.split('?'); const q = new URLSearchParams(qs || '');
  for (const [k, v] of Object.entries(upd)) { if (v === '' || v == null || v === false) q.delete(k); else q.set(k, v === true ? '1' : String(v)); }
  const s = q.toString(); history.replaceState(null, '', '#/' + base + (s ? '?' + s : ''));
}
let lastPath = '';
let landedOn = '';
// Which page the person is on: the route and the query that picks a section. Pinning a line or choosing a step rewrites
// other query parts without a hashchange, and a live refresh must not treat that as a new page.
const pageKey = (R = route()) => `${R.name}/${R.id || ''}?${['changes', 'controls'].map((k) => (R.q.has(k) ? k + '=' + R.q.get(k) : '')).join('&')}`;

// ---------- header ----------
function worst() {
  const o = D.overview; if (!o) return 'passed';
  return overviewVerdict(branchChecks(o)).state;
}
const FAV = { passed: 'favicon-passed.svg', failed: 'favicon-failed.svg', running: 'favicon-running.svg' };

function paintAppearance() {
  const host = $('#themesw'), open = S.menu === 'theme';
  if ($('button', host)?.getAttribute('aria-expanded') === String(open)) return;
  host.innerHTML = Appearance.html(open);
  Appearance.bind(host, { toggle: () => {
    S.menu = open ? null : 'theme';
    paintChrome();
    $(open ? '#apb' : '#appearance-close').focus();
  }, toast });
}

function paintChrome() {
  const w = worst(); const R = route(); const o = D.overview;
  $('#sw').innerHTML = `<button type="button" class="btn-q" id="swb" aria-haspopup="true" aria-expanded="${S.menu === 'proj'}">${sic(w)}<b class="fw6">${esc(P().name || 'No project')}</b>${ico('chev')}</button>
    <div class="menu" ${S.menu === 'proj' ? '' : 'hidden'} role="menu"><div class="hd">Projects</div>
    <button type="button" class="mi" role="menuitem" disabled><span class="dot dot-open"></span><span><b>All projects</b><span class="sub">One view of every project. Available once there are two or more projects.</span></span></button>
    ${D.projects.map((p) => `<button type="button" class="mi" role="menuitemradio" aria-checked="${p.id === D.pid}" data-proj="${esc(p.id)}">${p.id === D.pid ? sic(w) : '<span class="dot"></span>'}<span><b>${esc(p.name)}</b><span class="sub mono">${esc(p.repo || '')}</span>${p.channels && p.channels.length ? `<span class="sub">${esc(p.channels.join(' and '))} channels</span>` : ''}</span></button>`).join('')}
    <div class="note">${ico('plus')} To add a project, list it in the projects file and restart. Each project keeps its own runs, releases and machines.</div></div>`;
  const nR = D.runsTotal || D.runs.length; const nRel = D.snapshot && D.snapshot.releases ? D.snapshot.releases.length : '';
  const nM = D.machines && D.machines.machines ? D.machines.machines.length : '';
  const cur = isRun(R) ? 'runs' : R.name; const oc = Ops.counts();
  $('#tabs').innerHTML = [['overview', 'Overview', ''], ['runs', 'Runs', nR], ['queue', 'Queue', oc.queue], ['releases', 'Releases', nRel], ['machines', 'Machines', nM], ['holds', 'Holds', oc.holds], ['activity', 'Activity', oc.activity]]
    .map(([k, l, n]) => `<a class="tab" href="#/${k}" ${cur === k ? 'aria-current="page"' : ''}>${l}${n !== '' ? `<span class="n">${esc(n)}</span>` : ''}</a>`).join('');
  const run = D.ops?.queue?.counts?.running ?? o?.running?.length ?? 0;
  const wait = D.ops?.queue?.counts?.queued ?? o?.waiting?.length ?? 0;
  const held = Ops.heldCount(); const now = $('#now'), counts = `${Math.max(0, run - held)} running · ${held} on hold · ${wait} waiting`;
  if (now.textContent !== counts) now.innerHTML = `${run - (Ops.heldCount ? Ops.heldCount() : 0) > 0 ? '<span class="c-running">' + statusIcon('running') + '</span>' : ''}<span>${esc(counts)}</span>`;
  const fc = Fresh.chip(Date.now()); // the older of the two read times; the warning style after 3 missed polls of either
  const f = $('#fresh'); f.className = 'fresh' + (fc.stale ? ' stale' : ''); f.title = fc.title;
  f.innerHTML = fc.text ? (fc.stale ? ico('clock') : '') + esc(fc.text) : '';
  paintAppearance();
  $('#swb').onclick = (e) => { e.stopPropagation(); S.menu = S.menu === 'proj' ? null : 'proj'; paintChrome(); };
  $$('[data-proj]').forEach((b) => { b.onclick = () => { S.menu = null; if (b.dataset.proj !== D.pid) { Data.pick(b.dataset.proj); go('/overview'); render(); Data.tick(true); } else paintChrome(); }; });
  const favicon = $('#fav'), icon = FAV[w] || FAV.passed;
  if (favicon.getAttribute('href') !== icon) favicon.setAttribute('href', icon);
}

// ---------- small pieces ----------
const bindRows = () => $$('tr.row[data-href]').forEach((tr) => {
  const open = (e) => { if (e.target.closest('a,button,.rowmenu')) return; go(tr.dataset.href.slice(1)); };
  tr.onclick = open; A11y.onActivate(tr, open);
});
function branchHist(branch) {
  const rs = D.runs.filter((r) => r.branch === branch && !r.pr && r.event !== 'pull_request').slice(0, 16).reverse();
  if (!rs.length) return '<span class="muted">–</span>';
  const max = Math.max(1, ...rs.map((r) => r.ms || 0));
  const bad = rs.filter((r) => norm(r.status) === 'failed').length;
  return `<div class="hist" role="img" aria-label="Last ${rs.length} pushes on ${esc(branch)}: ${bad} failed">${rs.map((r) => `<i class="${esc(norm(r.status))}" data-h="${Math.max(5, Math.round(5 + 17 * (r.ms || 0) / max))}" title="${esc(wfName(r.workflow))} · ${esc(WORD[norm(r.status)])} · ${esc(exact(r.start))} · took ${esc(dur(r.ms))}"></i>`).join('')}</div>`;
}
const loadingHtml = '<div class="empty empty-top"><b>Loading…</b> Reading this PC’s check records.</div>';
function noStore(what) {
  return `<div class="empty empty-top"><b>${esc(what || 'No check records found for this project.')}</b> ${D.err ? esc(D.err) : 'Homestretch reads the runs saved by <span class="mono">unravis-ci</span> on this PC. Start the agent once, and they show up here.'}</div>`;
}

function runLocation(r, request = queueRequest(r)) {
  if (norm(r.status) === 'waiting') return Ops.waitForRun(r);
  const placement = runPlacement(r, request);
  const offline = norm(r.status) === 'running' ? Ops.stoppedReporting(r.agent || request?.claimedBy) : '';
  const stuck = r.stuck ? `<span class="why"><span class="chip warn">Stuck record</span> ${esc(r.note || '')}</span>` : '';
  return `${placement ? `<span class="why">${placement}</span>` : ''}${stuck}${offline}${request ? Ops.replacement(request) : ''}`;
}
function coverChip(r, request) {
  const n = changeCount(request);
  if (n <= 1 || request.state === 'superseded') return '';
  return ` <a class="chip" href="#/run/${encodeURIComponent(r.id)}?changes=1" title="${esc(CHANGE_TITLE)}">${esc(coverVerb(request, r))} ${esc(n)} changes</a>`;
}

// What an unknown feed's checks found, from the program's own record of them (kept in memory: a restart starts the count again).
// An HTTP answer is an answer, not "not reachable": a 404 means the feed was reached and has nothing published for the channel.
function feedProblem(f) {
  const code = /^the feed answered (\d+)/.exec((f && f.detail) || '');
  if (code) return code[1] === '404' ? 'The feed answered 404: nothing is published on this channel there' : `The feed answered ${code[1]}`;
  return 'Feed not reachable from this PC';
}
function feedDownText(f) {
  if (!f || !f.downSince) return '';
  const since = f.lastOk ? `Every check since ${exact(f.downSince)} failed; the last good answer was ${exact(f.lastOk)}.` : `No good answer since this program started checking ${exact(f.watching || f.downSince)}.`;
  const code = /^the feed answered \d+/.test(f.detail || '');
  return since + (f.detail && !code ? ` Reason: ${f.detail}` : '');
}

// ---------- Overview ----------
function branchChecks(o) {
  return (o.branches || []).map((b) => {
    const workflow = b.run?.workflow || 'ci.yml';
    const runs = [b.run, ...D.runs].filter((r) => r && r.branch === b.branch && r.workflow === workflow &&
      !r.pr && r.event !== 'pull_request' && ['failed', 'passed'].includes(norm(r.status)));
    runs.sort((a, b) => (ts(b.end || b.start) || 0) - (ts(a.end || a.start) || 0));
    return { ...b, finished: runs[0] };
  });
}

function overviewVerdict(branches) {
  const failed = branches.filter((b) => norm(b.finished?.status) === 'failed');
  const running = branches.filter((b) => norm(b.run?.status) === 'running');
  if (failed.length) return {
    state: 'failed', title: 'A main branch failed its last full check',
    // Plain words only: the step that failed is in the branch's row below, not in the headline.
    detail: failed.map(({ branch, finished, run }) => {
      const again = norm(run?.status) === 'running' && run.id !== finished.id;
      return `<a href="#/runs?branch=${encodeURIComponent(branch)}">${esc(branch)}</a>${again ? `: <a href="#/run/${encodeURIComponent(run.id)}">re-checking</a>` : ` failed its last full check ${esc(rel(finished.end || finished.start))}`}`;
    }).join('; '),
  };
  if (running.length) return {
    state: 'running', title: 'A main branch is being checked',
    detail: running.map(({ branch, finished }) => `${esc(branch)} running (${finished
      ? `last passed ${when(finished.end || finished.start)}` : 'no completed full check'})`).join(' · '),
  };
  if (branches.length && branches.every((b) => norm(b.finished?.status) === 'passed')) {
    return { state: 'passed', title: 'Main branches pass their last full check', detail: 'A release also needs its own check and no hold.' };
  }
  return { state: 'unknown', title: 'Still waiting for a full check', detail: 'Full check results are needed for every main branch.' };
}

function failureHistory(r) {
  const previous = D.runs.filter((x) => x.id !== r.id && x.pr === r.pr && x.workflow === r.workflow &&
    ts(x.start) < ts(r.start) && ['failed', 'passed'].includes(norm(x.status)))
    .sort((a, b) => ts(b.start) - ts(a.start));
  let since;
  for (const run of previous) {
    if (norm(run.status) !== 'failed' || run.reason !== r.reason) {
      return since ? `Failing since ${when(since)}` : 'First failed in this run';
    }
    since = run.end || run.start;
  }
  return since ? `Failing since at least ${when(since)}` : '';
}

function disagreementText(d) {
  return d.txt.split(/,\s*/).map((part) => part.replace(/^local\b/, 'Local')
    .replace(/\bpass$/, 'passed').replace(/\bfail$/, 'failed')).join(' · ');
}

function applyCq() {
  const input = $('#cq'); if (!input) return;
  const terms = input.value.toLowerCase().split(/\s+/).filter(Boolean);
  const rows = $$('#overview-pr-table tr.row[data-q]');
  let shown = 0;
  rows.forEach((tr) => { const ok = terms.every((x) => tr.dataset.q.includes(x)); tr.hidden = !ok; if (ok) shown++; });
  const none = $('#overview-pr-table .cq-none'); if (none) none.hidden = !(terms.length && !shown);
  const note = $('#cq-note');
  if (note) note.innerHTML = terms.length ? `${shown} of ${rows.length} shown. Older runs: <a href="#/runs?ev=pr&q=${encodeURIComponent(input.value.trim())}">search all pull request runs</a>` : '';
}
const bindCq = () => { const input = $('#cq'); if (input) input.oninput = () => { S.cq = input.value; applyCq(); }; applyCq(); };

function viewOverview() {
  const o = D.overview;
  if (!o) return D.err ? noStore('The overview could not be read.') : loadingHtml;
  if (!o.ciFound) return noStore('No check records found for this project.');

  const branches = branchChecks(o);
  const verdict = overviewVerdict(branches);
  const machines = reportedMachines();
  const machineState = (m) => ({ gone: 'offline', stopped: 'offline', paused: 'paused', draining: 'draining', 'low-disk': 'low disk', 'low-memory': 'low memory' })[m.state] || 'online';
  const online = machines.filter((m) => machineState(m) !== 'offline').length;
  const free = machines.reduce((n, m) => n + (m.state === 'ready' ? Math.max(0, (m.slots || 0) - (m.running || 0)) : 0), 0);
  const oneState = (m) => { const t = Ops.mstat(m); return t.key === 'busy' ? 'running' : t.label.toLowerCase(); };
  const machineSummary = machines.length === 1 ? `${machines[0].name} ${oneState(machines[0])}` : `${online} of ${machines.length} machines online`;
  const capacity = machines.length === 1 && machines[0].slots > 0 && Number.isInteger(machines[0].running)
    ? slotsBusy(machines[0]) : `${free} free ${free === 1 ? 'slot' : 'slots'}`;

  const snap = D.snapshot;
  const releases = snap?.releases || [];
  const rc = snap?.feeds?.find((f) => f.channel === 'rc');
  const stable = snap?.feeds?.find((f) => f.channel === 'stable');
  const candidate = releases.find((r) => r.version === rc?.version);
  const verified = releases.find((r) => r.verify === 'passed' && (!r.channel || r.channel === 'rc'));
  const verifyTime = verified?.steps?.find((s) => s.name.toLowerCase() === 'verify' && s.state === 'done')?.at || verified?.published;
  const rcName = (version) => version.replace(/^.*-(rc\.)/, '$1');
  const laneSummary = (feed, name) => feed?.status === 'ok' && feed.version
    ? `${name === 'rc' ? rcName(feed.version) : 'stable ' + feed.version}${name === 'rc' && candidate?.verify === 'passed' ? ' verified' : ''}`
    : `${name} unknown`;
  const lane = (f, name) => {
    if (f?.status === 'ok') {
      const v = releases.find((r) => r.version === f.version)?.verify === 'passed';
      return `<div class="lane"><div class="ch">${esc(name)}</div><div class="v">${esc(f.version)}</div>
        <div class="s">${st(v ? 'passed' : 'unknown', v ? 'Verified' : 'On feed')} <span class="muted">${when(f.published)}</span></div></div>`;
    }
    return `<div class="lane"><div class="ch">${esc(name)}</div><div class="v muted">Unknown</div><div class="s c-waiting">${esc(feedProblem(f))}</div>${feedDownText(f) ? `<div class="s muted">${esc(feedDownText(f))} <a href="#/releases">Why</a></div>` : ''}</div>`;
  };

  const latestPulls = new Map();
  for (const r of o.pulls || []) {
    const key = `${r.pr}|${r.workflow}`; const previous = latestPulls.get(key);
    if (!previous || ts(r.start) > ts(previous.start)) latestPulls.set(key, r);
  }
  const pulls = [...latestPulls.values()].sort((a, b) => (norm(b.status) === 'failed') - (norm(a.status) === 'failed'));
  const attention = [];
  for (const r of pulls) {
    const failed = norm(r.status) === 'failed', d = disFor(r);
    if (!failed && !d) continue;
    if (mergedPR(r.pr)) continue; // merged: nothing is left to do on it
    const w = parseWhy(r.reason);
    const log = runHref({ name: 'run', id: r.id }, w?.job, w?.n);
    const denied = /^(.+) is not in the allow-list of authors who may run code on this PC$/.exec(r.reason || '');
    const reason = denied ? `${denied[1].replace(/^app\//, '')} needs permission to run checks.` : r.reason;
    const on = ` on <span class="mono">${esc(short(r.headSha || r.sha))}</span>`;
    const description = failed ? (w ? `${esc(w.job)} failed at ${esc(w.name)}` : esc(reason || 'Check failed')) : esc(disagreementText(d)) + on;
    const extra = failed ? [failureHistory(r), d ? esc(disagreementText(d)) + on : ''].filter(Boolean).join(' · ') : '';
    attention.push(`<li>${sic(failed ? 'failed' : 'waiting')}<div><strong>PR ${esc(r.pr)}</strong> <span>${description}</span>
      ${extra ? `<small>${extra}</small>` : ''}</div><a href="${esc(log)}"${failed ? ` aria-label="See the log for PR ${esc(r.pr)}"` : ''}>${failed ? 'Log' : 'Run'}</a></li>`);
  }
  attention.push(...Ops.activeHolds().map((h) => `<li>${sic('waiting')}<div>Promotion held for <strong>${esc(Ops.projName(h.project))}</strong>
    <small>${esc(h.reason)}</small></div><a href="#/holds">See the hold</a></li>`));
  for (const m of machines) {
    const problem = Ops.machineProblem(m) || (m.state === 'stopped' ? `${machineLink(m.name)} is offline.` : '');
    if (problem && !(m.state === 'paused' && m.pausedBy === 'release')) attention.push(`<li>${sic('waiting')}<div>${problem}</div><a href="#/machines">See machine</a></li>`);
  }

  const branchRow = (b) => {
    const r = b.run, f = b.finished;
    if (!r) return `<tr class="row" tabindex="0" data-href="#/runs?branch=${encodeURIComponent(b.branch)}"><td class="muted">No run yet</td><td><a class="rl title" href="#/runs?branch=${encodeURIComponent(b.branch)}">${esc(b.branch)}</a></td><td></td><td class="hide-s"></td></tr>`;
    const shown = f || r;
    const failed = f && norm(f.status) === 'failed';
    const red = failed ? redSince(b.branch, f.workflow) : null;
    const redText = red ? (red.sure ? `Failing for ${dur(Date.now() - ts(red.since))}` : `No pass in last ${red.n}`) : '';
    const last = f ? `${st(f.status)}<small>${esc(rel(f.end || f.start))}${redText ? `<br><span title="${esc(red.sure ? 'Red since the last pass.' : 'Only the checks captured here are known: no pass among the last ' + red.n + ' checks, red for at least ' + dur(Date.now() - ts(red.since)) + '.')}">${esc(redText)}</span>` : ''}</small>` : st('unknown', 'No full check yet');
    const request = queueRequest(r);
    const now = f && r.id === f.id ? '<span class="muted">Idle</span>'
      : `<a class="rl" href="#/run/${encodeURIComponent(r.id)}">${st(r.status, norm(r.status) === 'running' ? (f ? 'Re-checking' : 'Checking') : null)}</a><small>${when(r.start)}</small>${norm(r.status) === 'running' ? (Ops.stoppedReporting(r.agent || request?.claimedBy) || '') : ''}`;
    const reason = failed && f.reason ? `<tr class="branch-reason"><td></td><td colspan="3">${whereHtml(f)}</td></tr>` : '';
    return `<tr class="row" tabindex="0" data-href="#/runs?branch=${encodeURIComponent(b.branch)}"><td>${last}</td>
      <td><a class="rl title" href="#/runs?branch=${encodeURIComponent(b.branch)}">${esc(b.branch)}</a> <span class="mono muted">${esc(short(shown.headSha || shown.sha))}</span>${shown.release ? ` <span class="chip mono">${ico('tag')}${esc(shown.release)}</span>` : ''}${coverChip(r, request)}
        <small>${esc(wfName(shown.workflow))} · took ${esc(dur(shown.ms))}</small>${runLocation(shown)}</td>
      <td>${now} <a href="#/run/${encodeURIComponent(r.id)}">Open latest run</a></td>
      <td class="hide-s">${branchHist(b.branch)}</td></tr>${reason}`;
  };
  const pullRow = (r) => {
    const m = mergedPR(r.pr);
    const hay = [r.pr, r.author, r.branch, short(r.headSha || r.sha), norm(r.status), WORD[norm(r.status)], r.reason, wfName(r.workflow), m ? 'merged' : ''].join(' ').toLowerCase();
    return `<tr class="row" tabindex="0" data-href="#/run/${encodeURIComponent(r.id)}" data-q="${esc(hay)}"><td class="w-st">${st(r.status)}</td>
      <td><a class="rl title" href="#/run/${encodeURIComponent(r.id)}">PR ${esc(r.pr)}</a>${m ? ` <span class="chip" title="GitHub reports it merged ${esc(exact(m.at))}">Merged</span>` : ''}<small>${r.author ? `${esc(r.author)} · ` : ''}<span class="mono" title="${esc(r.branch)}">${esc(r.branch)}</span></small></td>
      <td>${['failed', 'running'].includes(norm(r.status)) ? whereHtml(r) : ''}</td><td class="hide-s">${agreementHtml(r)}</td><td class="num">${when(r.start)}</td></tr>`;
  };
  const pullCounts = ['failed', 'running', 'waiting', 'stopped', 'passed', 'skipped', 'unknown']
    .map((s) => [s, pulls.filter((r) => norm(r.status) === s).length]).filter(([, n]) => n)
    .map(([s, n]) => `${n} ${s === 'unknown' ? 'not recorded' : s}`).join(', ');
  const sh = o.shadow || {};
  const shadowSummary = sh.available ? `${Math.min(sh.streak || 0, sh.gate || 20)} of ${sh.gate || 20} in a row agree · ${sh.agree || 0} agree, ${sh.disagree || 0} disagree in all` : 'Comparison unavailable';
  const streakRows = (s) => {
    const gate = s.gate || 20;
    const row = (label, n, note) => {
      const on = Math.min(n || 0, gate);
      return `<div class="streak-row"><span class="streak-label">${esc(label)}</span><div class="streak" role="img" aria-label="${on} of ${gate} in a row agree">${Array.from({ length: gate }, (_, i) => `<i class="${i < on ? 'on' : ''}"></i>`).join('')}</div><span class="streak-n">${on} of ${gate}</span>${note ? `<span class="streak-note muted">${esc(note)}</span>` : ''}</div>`;
    };
    const bases = Object.keys(s.streakByBase || {}).sort((x, y) => (x === 'develop' ? -1 : y === 'develop' ? 1 : x.localeCompare(y)));
    return `<h4 class="streak-h">Pull requests in a row that agree with GitHub</h4>
      ${row('All branches', s.streak, s.gateMet ? 'Gate met' : (s.streak ? '' : 'None in a row yet.'))}
      ${bases.map((b) => row('Into ' + b, s.streakByBase[b], s.streakByBase[b] ? '' : 'None in a row yet.')).join('')}
      <p class="muted streak-help">Counted newest first, stopping at the first disagreement. Lower than the totals.</p>`;
  };
  const q = D.ops?.queue;
  const running = q?.counts?.running ?? (o.running || []).length;
  const waiting = q?.counts?.queued ?? (o.waiting || []).length;
    const active = [...(o.running || []), ...(o.waiting || [])];
  const activeLine = (r) => {
    const request = queueRequest(r);
    return `<li>${st(r.status)} <a href="#/run/${encodeURIComponent(r.id)}">${esc(wfName(r.workflow))} · ${esc(subject(r))}</a>
      ${coverChip(r, request)}${runLocation(r, request)}</li>`;
  };
  const claims = runningClaims();
  const lastJob = [...(q?.done || [])].sort((a, b) => (ts(b.finishedAt) || 0) - (ts(a.finishedAt) || 0))[0];
  const lastDone = lastJob ? `${({ success: 'passed', failure: 'failed', error: 'failed', cancelled: 'stopped', superseded: 'replaced' })[lastJob.conclusion] || 'finished'} ${rel(lastJob.finishedAt)}` : '';
  const feedLine = snap ? `${rc?.status === 'ok' && rc.version ? `${rcName(rc.version)}${candidate?.verify === 'passed' ? ' verified' : ' on the feed'}` : 'rc unknown'}, ${stable?.status === 'ok' && stable.version ? `stable ${stable.version}` : 'stable unknown'}, read ${rel(snap.at)}` : '';
  return `<div class="overview">
    <section class="overview-verdict">${sic(verdict.state, 'lg')}<div>
      <h1>${esc(verdict.title)}</h1>${verdict.detail ? `<p>${verdict.detail}</p>` : ''}
      </div></section>
    ${attention.length ? `<section class="overview-needs"><h2>Needs you</h2><ul>${attention.slice(0, 4).join('')}</ul>
      ${attention.length > 4 ? `<details class="cover-more" id="overview-needs-more" data-cover><summary><span>and ${attention.length - 4} more</span><span>Show fewer</span></summary><ul>${attention.slice(4).join('')}</ul></details>` : ''}</section>`
      : '<p class="muted">Nothing needs you.</p>'}
    <section class="sec overview-branches"><div class="sh"><h2>Main branches</h2></div>
      <table class="tbl"><thead><tr><th title="The newest finished check of this branch. A re-check that is still running does not replace it.">Last full check</th><th>Branch</th><th title="A check running on this branch right now.">Now</th><th class="hide-s" title="Recent checks on this branch, oldest first. Green passed, orange failed, grey stopped, blue running. Holds do not change these.">Checks</th></tr></thead>
      <tbody>${branches.map(branchRow).join('') || '<tr><td colspan="4" class="muted">This project lists no main branches.</td></tr>'}</tbody></table></section>
    <section class="sec overview-branches overview-prs"><div class="sh"><h2>Pull requests</h2><span class="muted">${esc(pullCounts || 'No runs yet')}</span><a href="#/runs?ev=pr">All pull request runs</a></div>
      ${pulls.length ? `<div class="cq-bar"><label class="field">${ico('search')}<input id="cq" type="search" placeholder="Search PR, author, branch or commit" value="${esc(S.cq)}" aria-label="Search these pull requests" title="Searches only the latest run of each pull request shown here. Older runs are under All pull request runs."></label><span class="muted" id="cq-note" role="status"></span></div>
      <table class="tbl qt" id="overview-pr-table"><thead><tr><th>Result</th><th>Pull request</th><th>Where it failed</th><th class="hide-s">GitHub agrees?</th><th class="num">Started</th></tr></thead><tbody>${pulls.map(pullRow).join('')}<tr class="cq-none" hidden><td colspan="5" class="muted">No pull request here matches.</td></tr></tbody></table>` : ''}
      <p class="muted">${D.merged ? 'Merged pull requests are marked from GitHub’s list of recently closed ones and are left out of Needs you.' : 'Merge state could not be read from GitHub yet, so no pull request is treated as merged.'} Release membership is not recorded here yet.</p></section>
    <div class="overview-folds">
      ${fold('overview-releases', 'Releases', feedLine,
        `<p><a href="#/releases">All releases</a></p><p class="muted">Verified means the release's own smoke test passed. It says nothing about code checks on that commit.${stable?.status === 'ok' ? '' : ` ${feedProblem(stable)}, so the stable version is not known here.`}</p><div class="lanes">${lane(rc, 'rc')}<div class="arrow" aria-hidden="true">→</div>${lane(stable, 'stable')}</div>${!snap ? `<p>${esc(D.snapshotErr || 'Release data is still loading.')}</p>` : ''}`)}
      ${fold('overview-local', 'Local checks', shadowSummary, sh.available
        ? `${sh.disagree ? `<p><a href="#/runs?dis=1">See ${sh.disagree} ${sh.disagree === 1 ? 'disagreement' : 'disagreements'}</a></p>` : ''}
          ${streakRows(sh)}
          <dl class="kv"><dt>Only on GitHub</dt><dd>${sh.githubOnly || 0}</dd><dt>Only on this PC</dt><dd>${sh.localOnly || 0}</dd></dl>
          <p>${sh.gateMet ? `The last ${sh.gate || 20} pull requests all agree, so this PC’s checks may now decide merges.` : `GitHub decides merges until ${sh.gate || 20} pull requests in a row agree. Until then these checks only advise.`}</p>`
        : '<p>The comparison with GitHub has not been generated yet.</p>')}
      ${fold('overview-machines', 'Machines', `${machineSummary}, ${capacity}`, `<p><a href="#/machines">All machines</a></p>
        ${machines.length ? machines.map((m) => `<div class="mrow">${ico('pc')}${machineLink(m.name)}${machineChips(m)}</div>
          ${m.state === 'gone' ? `<p class="note">Offline (${lastSeen(m)}).</p>` : ''}${machineJobs(m, claims)}
          ${Number.isInteger(m.posted) ? `<p class="muted">${esc(m.posted)} results sent to GitHub, ${esc(m.postFailed || 0)} failed.</p>` : ''}`).join('') : '<p>No machine has reported yet.</p>'}`)}
      ${fold('overview-queue', 'Queue', `${running} running${waiting ? `, ${waiting} waiting` : ''}`, `<p><a href="#/queue">Open the queue</a>${lastDone ? ` · Last job ${lastDone}.` : ''}</p>
        ${active.length ? `<ul class="cover-list">${active.map(activeLine).join('')}</ul>` : ''}${Ops.queueDetail()}`)}
    </div></div>`;
}

// ---------- Runs ----------
function rowMenu(r) {
  const s = norm(r.status); const url = location.origin + location.pathname + '#/run/' + encodeURIComponent(r.id);
  return `<div class="rowmenu"><button type="button" class="btn ghost icon kebab" data-m aria-haspopup="true" aria-expanded="false" aria-label="Actions for this run">${ico('more')}</button>
  <div class="menu right" hidden role="menu">
    ${s === 'running' ? laterBtn('mi', ico('stop'), 'Cancel run', WHY.cancel) : ''}
    ${s === 'failed' ? laterBtn('mi', ico('rerun'), 'Re-run failed job', WHY.rerunjob) : ''}
    ${laterBtn('mi', ico('rerun'), 'Re-run all jobs', WHY.rerun)}
    ${r.pr ? `<a class="mi" href="${esc(ghUrl('/pull/' + r.pr))}" target="_blank" rel="noopener noreferrer">${ico('out')} Open PR ${esc(r.pr)} on GitHub</a>` : ''}
    <button type="button" class="mi" data-copy="${esc(url)}">${ico('copy')} Copy link to this run</button></div></div>`;
}
function bindMenus() {
  $$('.kebab').forEach((b) => { b.onclick = (e) => {
    e.stopPropagation(); const m = b.parentElement.querySelector('.menu'); const open = m.hidden;
    $$('.rowmenu .menu').forEach((x) => { x.hidden = true; }); $$('.kebab').forEach((x) => x.setAttribute('aria-expanded', 'false'));
    m.hidden = !open; b.setAttribute('aria-expanded', String(open)); S.menu = open ? 'row' : null;
  }; });
  $$('[data-later]').forEach((b) => { b.onclick = () => { LATER(b.dataset.later); $$('.rowmenu .menu').forEach((x) => { x.hidden = true; }); }; });
  $$('[data-copy]').forEach((b) => { b.onclick = () => { navigator.clipboard.writeText(b.dataset.copy).then(() => toast(b.closest('.cmd') ? 'Command copied.' : 'Link copied.'), () => toast('Could not copy.')); $$('.rowmenu .menu').forEach((x) => { x.hidden = true; }); }; });
}
function viewRuns() {
  if (!D.overview && !D.runs.length) return D.err ? noStore('The runs could not be read.') : loadingHtml;
  if (D.overview && !D.overview.ciFound) return noStore('No check records found for this project.');
  const q = route().q; const s = q.get('s') || 'all'; const wf = q.get('wf') || ''; const text = (q.get('q') || '').toLowerCase();
  const latest = q.get('latest') === '1'; const ev = q.get('ev') || ''; const dsh = q.get('dis') === '1';
  const br = q.get('branch') || '';
  let rs = br ? branchRuns(br) : D.runs.slice();
  if (ev === 'pr') rs = rs.filter((r) => r.event === 'pull_request');
  if (dsh) rs = rs.filter(disFor);
  if (latest && !br) { const seen = new Set(); rs = rs.filter((r) => { const k = r.workflow + '|' + (r.pr ? 'pr' + r.pr : r.branch); if (seen.has(k)) return false; seen.add(k); return true; }); }
  const cnt = (k) => (k === 'all' ? rs.length : rs.filter((r) => norm(r.status) === k).length);
  const wfs = [...new Set((br ? rs : D.runs).map((r) => r.workflow))];
  let list = rs;
  if (s !== 'all') list = list.filter((r) => norm(r.status) === s);
  if (wf) list = list.filter((r) => r.workflow === wf);
  if (text) list = list.filter((r) => [r.pr ? 'pr ' + r.pr : '', r.branch, r.author, wfName(r.workflow), r.reason, short(r.headSha || r.sha)].join(' ').toLowerCase().includes(text));
  const waits = list.map(waitMs).filter((x) => x != null).sort((a, b) => a - b);
  const med = waits.length ? dur(waits[Math.floor(waits.length / 2)]) : '';
  const row = (r) => { const d = disFor(r); const w = waitMs(r); const request = queueRequest(r); return `<tr class="row" tabindex="0" data-href="#/run/${encodeURIComponent(r.id)}"><td class="w-st">${st(r.status)}</td>
    <td><a class="rl" href="#/run/${encodeURIComponent(r.id)}"><span class="title">${esc(wfName(r.workflow))}</span> <span class="muted">·</span> ${esc(subject(r))}</a>${d ? ' <span class="chip warn" title="GitHub’s own run passed">GitHub disagrees</span>' : ''}${coverChip(r, request)}<small class="mono">${esc([r.event === 'pull_request' ? r.branch : '', r.author].filter(Boolean).join(' · ')) || '&nbsp;'}</small>${runLocation(r, request)}</td>
    <td class="run-where">${whereHtml(r)}</td><td class="hide-s mono muted">${esc(short(r.headSha || r.sha))}</td>
    <td class="num hide-s ${w != null && w > 3e5 ? 'c-waiting' : 'muted'}">${w == null ? '–' : esc(dur(w))}</td><td class="num" data-l="Time">${norm(r.status) === 'running' ? elapsed(r) : esc(dur(r.ms))}</td><td class="num" data-l="Started">${when(r.start)}</td><td>${rowMenu(r)}</td></tr>`; };
  return `<div class="ph ph-stacked"><h1>${br ? `Runs on <span class="mono">${esc(br)}</span>` : 'Runs'}</h1>${branchHead(br, rs)}</div>
  <div class="tools"><div class="seg" role="group" aria-label="Filter by result">${['all', 'failed', 'running', 'passed', 'stopped'].map((k) => `<button type="button" data-f="${k}" aria-pressed="${s === k}">${k === 'all' ? 'All' : WORD[k]} <span class="n">${cnt(k)}</span></button>`).join('')}</div>
    <select class="sel" id="wfs" aria-label="Workflow"><option value="">All workflows</option>${wfs.map((w) => `<option value="${esc(w)}" ${w === wf ? 'selected' : ''}>${esc(wfName(w))}</option>`).join('')}</select>
    <label class="field">${ico('search')}<input id="q" type="search" placeholder="PR, branch, step, commit" value="${esc(q.get('q') || '')}" aria-label="Search runs"><kbd>/</kbd></label>
    ${br ? '' : `<label class="tog" title="Hide older runs of the same pull request or branch"><input type="checkbox" id="latest" ${latest ? 'checked' : ''}> Latest per PR or branch</label>`}
    ${br ? `<span class="chip">Branch: ${esc(br)} <a href="#" data-clear="branch" aria-label="Clear branch filter">×</a></span>` : ''}${ev === 'pr' ? '<span class="chip">Pull requests only <a href="#" data-clear="ev" aria-label="Clear">×</a></span>' : ''}${dsh ? '<span class="chip warn">GitHub disagrees <a href="#" data-clear="dis" aria-label="Clear">×</a></span>' : ''}
    <span class="count">${list.length} of ${br ? (D.branchRuns[br] ? D.branchRuns[br].total : rs.length) : D.runs.length} ${br ? (D.branchRuns[br] ? 'on this branch' : 'loaded on this branch; total unavailable') : 'loaded'}${!br && D.runsTotal > D.runs.length ? ` (${D.runsTotal} in all)` : ''}${med ? ` · waited ${esc(med)} median for a machine` : ''}</span></div>
  ${list.length ? `<table class="tbl runs-table ${br ? 'branch-runs' : ''}"><thead><tr><th class="w-st">Result</th><th>Run</th><th>Where it failed</th><th class="hide-s">Commit</th><th class="num hide-s" title="Time from asking for the run to a machine starting it">Waited</th><th class="num">Time</th><th class="num">Started</th><th class="w40"><span class="sr">Actions</span></th></tr></thead><tbody>${list.map(row).join('')}</tbody></table>` : br && !rs.length ? `<div class="empty"><b>No runs on ${esc(br)} yet.</b> They appear here after the next push to it.</div>` : '<div class="empty"><b>No run matches.</b> Clear the search or pick All to see every run again.</div>'}`;
}
function bindRuns() {
  $$('[data-f]').forEach((b) => { b.onclick = () => { setQuery({ s: b.dataset.f === 'all' ? '' : b.dataset.f }); render(); }; });
  $('#wfs').onchange = (e) => { setQuery({ wf: e.target.value }); render(); };
  const lt = $('#latest'); if (lt) lt.onchange = (e) => { setQuery({ latest: e.target.checked }); render(); };
  const q = $('#q'); q.oninput = () => { const pos = q.selectionStart; setQuery({ q: q.value }); render(); const n = $('#q'); n.focus(); n.setSelectionRange(pos, pos); };
  $$('[data-clear]').forEach((a) => { a.onclick = (e) => { e.preventDefault(); setQuery({ [a.dataset.clear]: '' }); render(); }; });
  bindRows(); bindMenus();
}

// ---------- branch filter on the Runs screen ----------
function branchRuns(name) {
  if (D.branchRuns[name]) return D.branchRuns[name].runs.slice();
  const entry = (D.overview?.branches || []).find((b) => b.branch === name);
  let runs = D.runs.filter((r) => r.branch === name && r.event !== 'pull_request');
  if (!runs.length && entry) runs = [entry.run, entry.finished].filter((r, i, a) => r && r.event !== 'pull_request' && a.findIndex((x) => x && x.id === r.id) === i);
  return runs.sort((a, b) => (ts(b.start) || 0) - (ts(a.start) || 0));
}
function branchHead(name, runs) {
  const branches = D.overview?.branches || [];
  if (!name) return `<nav class="branch-switch" aria-label="Branches"><span aria-current="page">All runs</span>${branches.map((b) => `<a href="#/runs?branch=${encodeURIComponent(b.branch)}">${esc(b.branch)}</a>`).join('')}</nav><p class="branch-verdict">Find a check by branch, pull request or result. Open it for the log.</p>`;
  const latest = runs[0];
  const state = latest ? norm(latest.status) : 'unknown';
  const red = state === 'failed' ? redSince(name, latest.workflow) : null;
  const verdict = !latest ? 'No recorded run yet.' : state === 'failed' ? (red?.sure ? `Failing for ${dur(Date.now() - ts(red.since))}` : 'Failing')
    : ({ passed: 'Passing', running: 'Running', waiting: 'Waiting', stopped: 'Stopped', skipped: 'Skipped', unknown: 'Result not recorded' }[state] || 'Result not recorded');
  const prevFull = runs.find((r) => wfName(r.workflow) === 'Full CI' && !['running', 'waiting'].includes(norm(r.status)));
  const note = state === 'running' ? (prevFull && norm(prevFull.status) === 'failed' ? `The last full check failed ${rel(prevFull.end || prevFull.start)}. A new full check is running now.` : 'A new check is running now. It has not finished.') : '';
  const failedRun = state === 'failed' ? latest : (state === 'running' && prevFull && norm(prevFull.status) === 'failed' ? prevFull : null);
  const act = failedRun ? ` <a href="#/run/${encodeURIComponent(failedRun.id)}">Open the failed run</a>` : '';
  return `<nav class="branch-switch" aria-label="Branches">${name ? '<a href="#/runs">All runs</a>' : '<span aria-current="page">All runs</span>'}${branches.map((b) => b.branch === name ? `<span aria-current="page">${esc(b.branch)}</span>` : `<a href="#/runs?branch=${encodeURIComponent(b.branch)}">${esc(b.branch)}</a>`).join('')}</nav>
    <p class="branch-verdict"><b>${esc(verdict)}</b>${note ? ' ' + esc(note) : ''}${act}</p>`;
}

// ---------- one run ----------
const splitStep = (k) => { const i = k.lastIndexOf(':'); return [k.slice(0, i), +k.slice(i + 1)]; };
const isRun = (R) => (R.name === 'run' || R.name === 'ghrun') && !!R.id;
const detOf = (R) => {
  const runs = D[R.name];
  return runs && Object.hasOwn(runs, R.id) ? runs[R.id] : null;
};
const jobsOf = (R) => detOf(R)?.jobs || [];
const logOf = (R, jk, idx) => D.logs[Data.logKey(detOf(R)?.run.id || R.id, jk, idx)];
const failedStepOf = (j) => (j.steps || []).find((s) => norm(s.status) === 'failed');
const jobName = (j) => j.label || j.id || j.key;
const stepKey = (j, s) => `${j.key}:${s.index}`;
const githubURL = (url) => typeof url === 'string' && url.startsWith('https://github.com/') ? url : '';
const runStates = { passed: 'Passed', failed: 'Failed', running: 'Running', waiting: 'Not started',
  skipped: 'Skipped', stopped: 'Stopped', finished: 'Finished', unknown: 'Not recorded' };
const runState = (record) => Object.hasOwn(runStates, norm(record.status)) ? norm(record.status) : 'unknown';
const runWord = (record) => record.word && record.status !== 'waiting' ? record.word : runStates[runState(record)];
const runStatus = (record) => st(runState(record), runWord(record));
const stepSeen = new Map();
function elapsed(record, observed) {
  const start = ts(record.start);
  const since = Number.isFinite(start) ? start : observed;
  if (since == null) return record.ms != null ? esc(dur(record.ms)) : '';
  return `<span data-elapsed="${since}">${esc(dur(Math.max(0, Date.now() - since)))}</span>`;
}
function stepElapsed(j, s) {
  if (Number.isFinite(ts(s.start))) return elapsed(s);
  // Older live records report the current step without its start time.
  const key = stepKey(j, s);
  if (!stepSeen.has(key)) stepSeen.set(key, Date.now());
  return elapsed(s, stepSeen.get(key));
}
function tickElapsed() {
  if (document.hidden) return;
  const now = Date.now();
  for (const timer of $$('[data-elapsed]')) {
    const value = dur(Math.max(0, now - Number(timer.dataset.elapsed)));
    if (timer.firstChild.nodeValue !== value) timer.firstChild.nodeValue = value;
  }
}
const ERR_RE = /NEW FAILURE|^--- FAIL|panic:|::error::/;
const errorInLog = new WeakMap();
function firstError(log) {
  if (!log?.lines) return null;
  if (!errorInLog.has(log)) {
    const i = log.lines.findIndex((l) => ERR_RE.test(l.x));
    errorInLog.set(log, i < 0 ? null : { line: Number(log.from) + i + 1, text: log.lines[i].x });
  }
  return errorInLog.get(log);
}

function runColumns(jobs, unlisted) {
  const columns = [[]];
  const timed = [], waiting = [];
  for (const job of jobs) {
    const start = ts(job.start), end = ts(job.end);
    if (Number.isFinite(start)) timed.push({ job, start, end, depth: 0 });
    else if (runState(job) === 'waiting') waiting.push(job);
    else columns[0].push(job);
  }
  timed.sort((a, b) => a.start - b.start);
  const ended = timed.filter((j) => j.end >= j.start).sort((a, b) => a.end - b.end || a.start - b.start);
  let finished = 0, deepest = -1;
  for (const entry of timed) {
    // Equal starts share a depth, even if one job has zero recorded duration.
    while (finished < ended.length && ended[finished].end <= entry.start && ended[finished].start < entry.start) {
      deepest = Math.max(deepest, ended[finished++].depth);
    }
    entry.depth = deepest + 1;
    (columns[entry.depth] ||= []).push(entry.job);
  }
  const hasRun = timed.length || columns[0].some((j) => ['failed', 'passed', 'running', 'finished'].includes(runState(j)));
  const hasWaiting = !!(hasRun && (waiting.length || unlisted));
  if (hasWaiting) columns.push(waiting);
  else columns[0].push(...waiting);
  return { columns, hasWaiting };
}

function runHref(R, job, index, line) {
  const q = new URLSearchParams();
  if (job != null) q.set('job', job);
  if (index != null) q.set('step', index);
  if (line != null) q.set('L', line);
  return `#/${R.name}/${encodeURIComponent(R.id)}${q.size ? '?' + q : ''}`;
}

function initialRunStep(j, det) {
  const steps = j.steps || [];
  return failedStepOf(j) || steps.find((s) => runState(s) === 'running') ||
    steps.find((s) => s.hasLog) || steps[0] || (j.key === '_checkout' && det.checkout ? { index: 0 } : null);
}

function jobHtml(j) {
  const state = runState(j), selected = S.job === j.key;
  let active = null;
  const strip = (j.steps || []).map((s) => {
    const k = stepKey(j, s), status = runState(s);
    if ((status === 'failed' && active?.status !== 'failed') || (status === 'running' && !active)) active = s;
    const tip = `Step ${s.index} · ${s.name} · ${runWord(s)}${s.ms != null ? ' · ' + dur(s.ms) : ''}`;
    return `<span class="run-cell ${status}${S.step === k ? ' current' : ''}" data-strip="${esc(s.index)}" title="${esc(tip)}"></span>`;
  }).join('');
  return `<button class="run-node ${state}" type="button" id="node-${esc(j.key)}" data-job="${esc(j.key)}" data-job-state="${state}" aria-pressed="${selected}">
    <span class="run-node-head">${statusIcon(state)}<strong>${esc(jobName(j))}</strong>${state === 'running' || j.ms != null ? `<span class="mono">${state === 'running' ? elapsed(j) : esc(dur(j.ms))}</span>` : ''}</span>
    <span class="run-node-meta">${esc(runWord(j))}${active ? ` · Step ${esc(active.index)}${runState(active) === 'running' ? ` · ${stepElapsed(j, active)}` : ''}` : ''}
      ${j.reason && ['skipped', 'waiting', 'stopped'].includes(state) ? `<span class="run-reason">${esc(j.reason)}</span>` : ''}</span>
    ${strip ? `<span class="run-strip" aria-hidden="true">${strip}</span>` : ''}</button>`;
}

function runSteps(det, j) {
  const steps = j?.steps || [];
  const max = steps.reduce((n, s) => Math.max(n, s.ms || 0), 1);
  const canHide = j && runState(j) === 'failed' && steps.some((s) => runState(s) === 'passed');
  const hide = canHide && !S.showPassed;
  let hidden = 0;
  const rows = [];
  const flush = () => {
    if (hidden) rows.push(`<li class="run-step-note">${hidden} passed step${hidden === 1 ? '' : 's'} hidden</li>`);
    hidden = 0;
  };
  for (const s of steps) {
    const k = stepKey(j, s), state = runState(s);
    if (hide && state === 'passed' && k !== S.step) { hidden++; continue; }
    flush();
    rows.push(`<li><button type="button" class="run-step ${state}" id="step-${esc(k)}" data-step="${esc(s.index)}" ${S.step === k ? 'aria-current="true"' : ''}>
      <span class="mono">${esc(s.index)}</span>${statusIcon(state)}<span class="run-step-name">${esc(s.name)}<small>${esc(runWord(s))}${state === 'skipped' && s.err ? ` · ${esc(s.err)}` : ''}</small>
      ${s.ms > 0 ? `<span class="tb" aria-hidden="true"><i data-w="${Math.max(2, Math.round(100 * s.ms / max))}"></i></span>` : ''}</span>
      ${state === 'running' || s.ms != null ? `<span class="mono">${state === 'running' ? stepElapsed(j, s) : esc(dur(s.ms))}</span>` : ''}</button></li>`);
  }
  flush();
  const checkout = det.checkout ? `<button type="button" class="run-checkout link" id="run-checkout">Checkout log</button>` : '';
  return `<div class="panel run-steps" aria-label="Steps">
    <div class="run-step-head"><h3>${esc(S.step === '_checkout:0' && !j ? 'Getting the code' : j ? jobName(j) : 'Steps')}</h3>
    ${j ? `<div>${runStatus(j)}${runState(j) === 'running' ? ` · ${elapsed(j)}` : j.ms != null ? ` · ${esc(dur(j.ms))}` : ''}</div>` : ''}
    ${j?.reason && ['skipped', 'waiting', 'stopped'].includes(runState(j)) ? `<div class="run-reason">${esc(j.reason)}</div>` : ''}
    ${canHide ? `<button type="button" class="link" id="run-show-passed">${hide ? 'Show passed steps' : 'Hide passed steps'}</button>` : ''}</div>
    ${rows.length ? `<ol>${rows.join('')}</ol>` : '<p class="run-step-note">No steps recorded.</p>'}${checkout}</div>`;
}

function viewRun(R) {
  const det = detOf(R);
  const gh = R.name === 'ghrun';
  let crumb = '<a href="#/runs">Runs</a>';
  if (!det) return `<div class="crumb">${crumb}</div>${S.runErr ? `<div class="empty"><b>The run could not be read.</b> ${esc(S.runErr)} ${(D.overview?.branches || []).map((b) => `<a href="#/runs?branch=${encodeURIComponent(b.branch)}">See ${esc(b.branch)} runs</a>`).join(' ')}</div>` : loadingHtml}`;
  const r = det.run;
  if (r.event !== 'pull_request' && (D.overview?.branches || []).some((b) => b.branch === r.branch)) crumb += ` / <a href="#/runs?branch=${encodeURIComponent(r.branch)}">${esc(r.branch)}</a>`;
  const state = runState(r), jobs = jobsOf(R);
  const request = gh ? null : queueRequest(r);
  const placement = gh ? (r.agent ? machineLink(r.agent) : '') : runPlacement(r, request);
  const n = changeCount(request);
  const changes = n > 1 && request.state !== 'superseded';
  const runAgent = changes ? reportedMachines().find((m) => m.name === (r.agent || request.claimedBy)) : null;
  const posts = runAgent ? !!runAgent.statusMode : null;
  const byKey = new Map(jobs.map((j) => [j.key, j]));
  const failed = [], counts = Object.fromEntries(Object.keys(runStates).map((s) => [s, 0]));
  let running;
  for (const j of jobs) {
    const s = runState(j);
    counts[s]++;
    if (s === 'failed') failed.push(j);
    if (s === 'running' && !running) running = j;
  }
  const finish = (job) => ts(failedStepOf(job)?.end || job.end);
  failed.sort((a, b) => (finish(a) || Infinity) - (finish(b) || Infinity));
  if (!byKey.has(S.job) && !(S.job === '_checkout' && det.checkout)) {
    const job = failed[0] || running || jobs[0];
    S.job = job?.key ?? (det.checkout ? '_checkout' : null);
    S.step = null;
  }
  if (!S.step) {
    const job = byKey.get(S.job);
    const step = job && initialRunStep(job, det);
    S.step = step ? stepKey(job, step) : S.job === '_checkout' && det.checkout ? '_checkout:0' : null;
    if (step && runState(step) === 'failed') S.logFilter = 'err';
  }
  if (S.readRunQuery) {
    const job = byKey.get(R.q.get('job'));
    const index = R.q.get('step');
    const step = job && ((job.steps || []).find((s) => index != null && s.index === +index) || initialRunStep(job, det));
    if (job) {
      S.job = job.key;
      S.step = step ? stepKey(job, step) : null;
    } else if (R.q.get('job') === '_checkout' && det.checkout) {
      S.job = '_checkout'; S.step = '_checkout:0';
    }
    const line = Number(R.q.get('L'));
    S.pin = Number.isSafeInteger(line) && line > 0 ? line : null;
    if (S.pin) S.logFilter = 'all';
    if (S.pin || R.q.has('job')) { S.detailOpen = true; S.revealRunDetail = true; }
    S.readRunQuery = false;
  }
  const j = byKey.get(S.job);
  const selectedIndex = S.step ? splitStep(S.step)[1] : null;
  const selectedStep = j?.steps?.find((s) => s.index === selectedIndex);
  const title = r.release ? `Release ${r.release}` : [wfName(r.workflow), r.pr ? `PR ${r.pr}` : r.branch].filter(Boolean).join(' · ') || 'Run';
  const sha = r.headSha || r.sha, url = githubURL(r.url);
  const meta = [
    r.branch && `<span class="run-pill">${ico('branch')}${esc(r.branch)}</span>`,
    sha && `<span class="run-pill mono" title="${esc(sha)}">${ico('commit')}${esc(short(sha))}</span>`,
    r.start && `<span class="run-pill">${ico('clock')}<time datetime="${esc(r.start)}">${esc(exact(r.start))}</time></span>`,
    placement && `<span class="run-pill">${ico('pc')}<span>${placement}</span></span>`,
    changes && `<span class="run-pill" title="${esc(CHANGE_TITLE)}">${esc(n)} changes</span>`,
    r.author && `<span class="run-pill">${ico('user')}${esc(r.author)}</span>`,
  ].filter(Boolean).join('');
  const primary = ['failed', 'running', 'waiting', 'passed'];
  const unlisted = det.live ? Math.max(0, (det.planned || 0) - jobs.length) : 0;
  const total = jobs.length + unlisted;
  counts.waiting += unlisted;
  const extra = Object.keys(runStates).filter((s) => !primary.includes(s) && counts[s]);
  const states = [...primary, ...extra];
  const totals = states.map((s) => `${counts[s]} ${runStates[s].toLowerCase()}`);
  const tiles = primary.map((s) => `<div class="run-tile ${s}${counts[s] ? '' : ' zero'}">${statusIcon(counts[s] ? s : 'unknown')}<span><strong>${counts[s]}</strong> ${runStates[s].toLowerCase()}</span></div>`).join('');
  const why = parseWhy(r.reason);
  const namedFailure = why && failed.find((job) => [job.key, job.id, job.label].includes(why.job));
  const summaryJob = namedFailure || failed[0];
  const summaryStep = summaryJob && failedStepOf(summaryJob);
  const jobCount = (n) => `${n} ${n === 1 ? 'job' : 'jobs'}`;
  let story = '';
  if (state === 'running') {
    story = `${counts.running} of ${total} jobs running, ${counts.failed ? jobCount(counts.failed) + ' failed' : 'none failed yet'}${r.start || r.ms != null ? `, ${elapsed(r)} so far` : ''}.`;
  } else if (state === 'failed') {
    const failure = summaryJob ? `${esc(namedFailure ? why.job : jobName(summaryJob))} failed${summaryStep ? ` at step ${esc(summaryStep.index)} ${esc(summaryStep.name)}` : ''}` : esc(r.reason || 'The run failed before recording a failing job');
    const remaining = [counts.running ? `${jobCount(counts.running)} ${counts.running === 1 ? 'is' : 'are'} still running` : '',
      counts.waiting ? `${counts.running ? counts.waiting : jobCount(counts.waiting)} never started` : ''].filter(Boolean);
    story = `${failure}.${remaining.length ? ` ${remaining.join(', ')}.` : ''}`;
  } else if (state === 'passed') {
    story = `${total ? counts.passed === total ? 'all ' + jobCount(total) : jobCount(counts.passed) + ' passed' : 'check complete'}${r.ms != null ? `, ${esc(dur(r.ms))}` : ''}.`;
  } else {
    story = esc(r.reason || (total ? jobCount(total) + ' recorded.' : 'No jobs recorded.'));
  }
  const { columns, hasWaiting } = runColumns(jobs, unlisted);
  const filters = `<div class="run-filters" role="radiogroup" aria-label="Filter jobs">${[['all', 'All'], ...primary.map((s) => [s, runStates[s]])].map(([s, label]) =>
    `<label><input type="radio" name="run-filter" id="run-filter-${s}" value="${s}" ${S.jobFilter === s ? 'checked' : ''}><span>${label}</span></label>`).join('')}</div>`;
  const board = total ? `<div class="run-board" id="run-board" tabindex="0" aria-label="Jobs in run order">${columns.map((col, i) => {
    const label = hasWaiting && i === columns.length - 1 ? 'Not started yet' : i === 0 ? 'Started first' : 'Started after the one before';
    const notStarted = unlisted && i === (hasWaiting ? columns.length - 1 : 0) ? `<p class="run-unlisted">${unlisted} more ${unlisted === 1 ? 'job' : 'jobs'} will start when these finish; names show once they start</p>` : '';
    return `<div class="run-column${col.length >= 5 && columns.length <= 3 ? ' wide' : ''}">
      <h3><span>${i + 1}</span> ${label}</h3><div class="run-stack">${col.map(jobHtml).join('')}${notStarted}<p class="run-column-empty" hidden>No jobs match.</p></div></div>`;
  }).join('')}</div>` : '<p class="run-step-note">No jobs recorded.</p>';
  const actions = `${failed.length ? `<button type="button" class="btn" id="goerr">${gh ? 'Open failed job' : 'Go to error'} <kbd>e</kbd></button>` : ''}
    ${failed.length > 1 ? '<button type="button" class="btn" id="nextf">Next failed job <kbd>f</kbd></button>' : ''}`;
  const firstFailed = failed.filter((job) => Number.isFinite(finish(job))).sort((a, b) => finish(a) - finish(b))[0];
  const ordered = [...failed].sort((a, b) => (b === summaryJob) - (a === summaryJob));
  const cards = (state === 'failed' ? ordered : []).map((job, i) => {
    const step = failedStepOf(job);
    const lg = !gh && (step?.hasLog ? logOf(R, job.key, step.index) : job.key === '_checkout' && det.checkout ? logOf(R, job.key, 0) : null);
    const message = step?.err || job.reason;
    const first = firstError(lg)?.text;
    const ms = step?.ms ?? job.ms;
    return `<article class="run-cause">
      <div class="run-cause-head">${sic('failed')}<div><h3>${esc(jobName(job))}</h3>${step ? `<p>Step ${esc(step.index)} · ${esc(step.name)}</p>` : ''}</div></div>
      <p class="run-cause-timing">${ms != null ? `Failed after ${esc(ms < 1000 ? '<1 s' : dur(ms))}` : 'Failure time not recorded'}${failed.length > 1 && job === firstFailed ? ' · <strong>Failed first</strong>' : ''}${failed.length > 1 && job === summaryJob ? ' · <strong>Named in the banner</strong>' : ''}</p>
      ${message ? `<p class="run-cause-message">${esc(message)}</p>` : ''}
      <p class="run-cause-line mono" id="cause-${esc(job.key)}"${first && first !== message ? '' : ' hidden'}>${esc(first)}</p>
      <a class="btn sm${i === 0 ? ' primary' : ''}" data-cause="${esc(job.key)}" href="${esc(runHref(R, job.key, step?.index))}">See the log</a></article>`;
  }).join('');
  const rate = !gh && state === 'failed' ? stepRate(r) : null;
  return `<div class="run-page"><div class="crumb">${crumb} / ${esc(title)}</div>
    <header class="rh"><h1>${esc(title)}</h1><p class="run-source">Follow this check job by job, from start to log.</p><div class="meta">${meta}</div>
      ${gh ? `<p class="run-source">Read from GitHub${url ? ` · <a href="${esc(url)}" target="_blank" rel="noopener noreferrer">Open the run on GitHub</a>` : ''}</p>` : ''}</header>
    <section class="run-hero ${state}" aria-label="Run result">
      <div class="run-verdict">${statusIcon(state)}<div><h2>${esc(runWord(r))}:</h2> <p>${story}</p></div></div>
      ${total ? `<div class="run-bar" role="img" aria-label="${esc(totals.join(', '))}">${states.filter((s) => counts[s]).map((s) =>
        `<span class="${s}" data-flex="${counts[s]}"></span>`).join('')}</div>` : ''}
      <div class="run-tiles">${tiles}</div>
      ${extra.length ? `<p class="run-other-counts">${esc(totals.slice(primary.length).join(' · '))}</p>` : ''}</section>
    ${cards ? `<section class="run-failures" aria-labelledby="run-failures"><h2 id="run-failures">What failed</h2>
      <div class="run-causes">${cards}</div></section>` : ''}
    ${!gh && state === 'waiting' ? `<p class="note mt">${Ops.waitForRun(r)}</p>` : ''}
    ${!gh && state === 'running' ? Ops.stoppedReporting(r.agent || request?.claimedBy) : ''}
    ${request ? Ops.replacement(request) : ''}
    <section class="run-flow panel" aria-labelledby="run-order"><div class="run-flow-head"><h2 id="run-order">The run, in order</h2>${filters}</div>${board}</section>
    <details class="run-detail panel" id="run-detail"${S.detailOpen ? ' open' : ''}>
      <summary id="run-toggle">${ico('chev', 'ch')}<strong>Steps and log</strong>
        ${j ? `<span class="run-selected">${runStatus(j)} <span>${esc(jobName(j))}${selectedStep ? ` · Step ${esc(selectedStep.index)}` : ''}</span></span>` : ''}
        <span class="run-detail-toggle" aria-hidden="true"></span></summary>
      ${actions.trim() ? `<div class="run-actions">${actions}</div>` : ''}
      <div class="rbody">${runSteps(det, j)}<section id="logpane" aria-label="Log"></section></div>
    </details>
    ${changes ? `<section class="sec panel card" id="run-changes" tabindex="-1" aria-labelledby="run-changes-title">
      <div class="sh"><h2 id="run-changes-title" title="${esc(CHANGE_TITLE)}">Changes this run checks</h2></div>
      <p class="note">One run checks all of these changes together, so its result counts for each of them.${posts ? ' When the run ends, this agent sends the result to GitHub as a shadow <span class="mono">local/*</span> status. It does not block merging.' : posts === false ? ' This agent does not send results to GitHub, so they stay on this page.' : ''}</p>
      ${state === 'failed' ? '<p class="note">This run failed, so we cannot tell which of these changes broke it. The failing job is under “The run, in order” on this page. Open it to see the error.</p>' : ''}
      ${coverList(request, Ops.statusResult(state), posts ? 'Result on GitHub' : 'Result')}
    </section>` : ''}
    ${rate?.of > 1 ? `<p class="run-rate">This step failed in ${rate.same} of the last ${rate.of} finished runs of this workflow on this PC.</p>` : ''}</div>`;
}

const pendingLogs = new Map();
function ensureLog(R, jk, idx) {
  const epoch = Data.epoch;
  const id = detOf(R)?.run.id || R.id;
  const logKey = Data.logKey(id, jk, idx), k = `${epoch}|${logKey}`;
  if (pendingLogs.has(k)) return pendingLogs.get(k);
  const fetch = Data.loadLog(id, jk, idx).catch((e) => {
    if (Data.epoch !== epoch || D.logs[logKey]?.lines || D.logs[logKey]?.err === e.message) return false;
    D.logs[logKey] = { err: e.message };
    return true;
  }).finally(() => pendingLogs.delete(k));
  pendingLogs.set(k, fetch);
  return fetch;
}

function syncCauseLogs(R) {
  if (R.name !== 'run' || !$('#run-failures')) return;
  const epoch = Data.epoch, det = detOf(R);
  const work = S.causeLogs ||= { queue: [], seen: new Set(), active: 0 };
  const current = () => Data.epoch === epoch && sameRun(R) && S.causeLogs === work;
  for (const job of det.jobs || []) {
    if (runState(job) !== 'failed') continue;
    const step = failedStepOf(job);
    const idx = step?.hasLog ? step.index : job.key === '_checkout' && det.checkout ? 0 : null;
    if (idx == null || logOf(R, job.key, idx)) continue;
    const key = `${det.run.id}|${job.key}|${idx}`;
    if (!work.seen.has(key)) { work.seen.add(key); work.queue.push([job.key, idx]); }
  }
  const read = async () => {
    work.active++;
    try {
      while (work.queue.length && current()) {
        const [key, idx] = work.queue.shift();
        await ensureLog(R, key, idx);
        if (!current()) return;
        const error = firstError(logOf(R, key, idx));
        const line = document.getElementById('cause-' + key);
        if (error && line && error.text !== line.previousElementSibling?.textContent) {
          line.textContent = error.text;
          line.hidden = false;
        }
      }
    } finally {
      work.active--;
    }
  };
  const workers = Math.min(3 - work.active, work.queue.length);
  for (let i = 0; i < workers; i++) void read();
}

function paintLog() {
  const R = route(), pane = $('#logpane'), det = detOf(R);
  if (!pane || !det || !S.detailOpen) return;
  const [jk, idx] = S.step ? splitStep(S.step) : [S.job, null];
  const job = (det.jobs || []).find((j) => j.key === jk);
  const step = job?.steps?.find((s) => s.index === idx);
  const checkout = jk === '_checkout' && idx === 0 && det.checkout;
  const title = checkout ? 'Checkout log' : step ? `${jobName(job)} / ${step.index}. ${step.name}` : job ? jobName(job) : 'Log';
  const head = `<h3>${step ? runStatus(step) : ''}<span>${esc(title)}</span></h3>`;
  const empty = (html) => { pane.innerHTML = `<div class="log"><div class="lt">${head}</div><div class="empty pad-log">${html}</div></div>`; };
  const gh = R.name === 'ghrun';
  if (gh) {
    const url = githubURL(job?.url);
    if (job) empty(`GitHub keeps this log.${url ? ` <a href="${esc(url)}" target="_blank" rel="noopener noreferrer">Open the job on GitHub.</a>` : ''}`);
    else empty('No job selected.');
    return;
  }
  if (!checkout && !step?.hasLog) {
    empty(step ? step.err ? esc(step.err) : 'No log recorded for this step.' : job ? 'No step selected.' : 'No job selected.');
    return;
  }

  const lg = logOf(R, jk, idx);
  if (!lg || (lg.live && !det.live)) {
    if (!lg) empty('Loading the log…');
    const epoch = Data.epoch, key = S.step;
    ensureLog(R, jk, idx).then((changed) => {
      if (changed && Data.epoch === epoch && sameRun(R) && S.step === key && $('#logpane') === pane) paintLog();
    });
    if (!lg) return;
  }
  if (lg.err) { empty(`<b>The log could not be read.</b> ${esc(lg.err)}`); return; }
  const active = document.activeElement;
  const focused = pane.contains(active) ? active.id : '';
  const caret = ['lq', 'cq'].includes(focused) ? [active.selectionStart, active.selectionEnd] : null;
  const cls = (x) => (/NEW FAILURE|^--- FAIL|panic:|FAIL\t|::error::|exit code [1-9]/.test(x) ? 'err' : /::notice::|::warning::/.test(x) ? 'note' : /^\s+\|/.test(x) ? 'dim' : '');
  const all = (lg.lines || []).map((l, i) => [Number(lg.from) + i + 1, l.x, cls(l.x)]);
  const nErr = all.filter((l) => l[2] === 'err' || l[2] === 'note').length;
  const shown = S.logFilter === 'err' ? all.filter((l) => l[2] === 'err' || l[2] === 'note' || l[0] === S.pin) : all;
  const q = S.logQ.trim().toLowerCase();
  const hits = q ? shown.map((l, i) => (l[1].toLowerCase().includes(q) ? i : -1)).filter((i) => i >= 0) : [];
  if (S.logHit >= hits.length) S.logHit = 0;
  const re = q ? new RegExp(q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi') : null;
  const hl = (x, i) => {
    if (!re) return esc(x);
    let start = 0, html = '', match;
    while ((match = re.exec(x))) {
      html += esc(x.slice(start, match.index)) + `<mark${hits[S.logHit] === i && start === 0 ? ' class="cur"' : ''}>${esc(match[0])}</mark>`;
      start = re.lastIndex;
    }
    return html + esc(x.slice(start));
  };
  const live = !!lg.live;
  const error = firstError(lg);
  pane.innerHTML = `<div class="log${S.full ? ' full' : ''}"><div class="lt">${head}
    <div class="seg" role="group" aria-label="Log view">
      <button type="button" id="run-log-errors" data-lf="err" aria-pressed="${S.logFilter === 'err'}" title="Show errors and notes">Errors <span class="n">${nErr}</span></button>
      <button type="button" id="run-log-all" data-lf="all" aria-pressed="${S.logFilter === 'all'}">Whole log</button></div>
    <label class="field" id="lqf">${ico('search')}<input id="lq" type="search" placeholder="Search this log" value="${esc(S.logQ)}" aria-label="Search this log"></label>${q ? `<span class="hits" role="status">${hits.length ? S.logHit + 1 + ' of ' + hits.length : 'No match'}</span><button type="button" class="btn sm ghost icon" id="hp" aria-label="Previous match">${ico('up')}</button><button type="button" class="btn sm ghost icon" id="hn" aria-label="Next match">${ico('down')}</button>` : ''}
    <label class="tog"><input type="checkbox" id="wrap" ${S.wrap ? 'checked' : ''}> Wrap</label>${live ? `<label class="tog"><input type="checkbox" id="fol" ${S.follow ? 'checked' : ''}> Follow</label>` : ''}
    <button type="button" class="btn ghost icon" id="lcopy" title="Copy the log" aria-label="Copy the log">${ico('copy')}</button><button type="button" class="btn ghost icon" id="ldl" title="Download the log" aria-label="Download the log">${ico('dl')}</button><button type="button" class="btn ghost icon" id="lfull" title="${S.full ? 'Exit full screen' : 'Full screen'}" aria-label="${S.full ? 'Exit full screen' : 'Full screen'}">${ico('full')}</button></div>
    ${error ? `<div class="run-log-error">${sic('failed')}<span>First error on line ${error.line}</span><button class="btn sm" type="button" id="run-log-jump">Go to line</button></div>` : ''}
    <div class="lines${S.wrap ? '' : ' nowrap'}" id="lines" tabindex="0">${shown.map((l, i) => `<div class="ln ${l[2]} ${S.pin === l[0] ? 'pin' : ''}" id="L${l[0]}"><a class="g" href="${esc(runHref(R, jk, idx, l[0]))}" data-l="${l[0]}" title="Link to line ${l[0]}">${l[0]}</a><span>${hl(l[1], i)}</span></div>`).join('') || `<div class="empty pad-log">${all.length ? 'No errors or notes in this log.' : 'This log is empty so far.'}</div>`}</div>
    <div class="lf"><span>${esc(lg.total)} line${lg.total === 1 ? '' : 's'}${lg.cut ? ' · Earlier lines omitted' : ''}${live ? ' · Live' : ''}</span><span>Click a line number to copy its link</span></div></div>`;
  const ln = $('#lines');
  const cur = $('mark.cur', ln);
  const pin = S.pin && $('#L' + S.pin, ln);
  if (cur) ln.scrollTop += cur.getBoundingClientRect().top - ln.getBoundingClientRect().top - ln.clientHeight / 2;
  else if (pin) ln.scrollTop += pin.getBoundingClientRect().top - ln.getBoundingClientRect().top - 60;
  else if (live && S.follow) ln.scrollTop = ln.scrollHeight;
  else ln.scrollTop = S.lineTop;
  ln.onscroll = () => {
    S.lineTop = ln.scrollTop;
    if (live && S.follow && !cur && !pin && ln.scrollHeight - ln.scrollTop - ln.clientHeight > 40) {
      S.follow = false;
      $('#fol').checked = false;
    }
  };

  const lq = $('#lq');
  lq.oninput = () => { S.logQ = lq.value; S.logHit = 0; S.lineTop = 0; paintLog(); };
  const hop = (d) => {
    if (!hits.length) return;
    S.logHit = (S.logHit + d + hits.length) % hits.length;
    paintLog();
  };
  lq.onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); hop(e.shiftKey ? -1 : 1); } };
  if (q) { $('#hp').onclick = () => hop(-1); $('#hn').onclick = () => hop(1); }
  $$('[data-lf]', pane).forEach((b) => { b.onclick = () => { S.logFilter = b.dataset.lf; S.logHit = 0; S.lineTop = 0; paintLog(); }; });
  $('#wrap').onchange = (e) => { S.wrap = e.target.checked; paintLog(); };
  if (live) $('#fol').onchange = (e) => {
    S.follow = e.target.checked;
    if (S.follow) { S.pin = null; S.logQ = ''; setQuery({ L: '', job: '', step: '' }); }
    paintLog();
  };
  const text = () => all.map((l) => l[1]).join('\n');
  $('#lcopy').onclick = () => navigator.clipboard.writeText(text()).then(() => toast('Log copied.'), () => toast('Could not copy.'));
  $('#ldl').onclick = () => { const a = document.createElement('a'); const u = URL.createObjectURL(new Blob([text()], { type: 'text/plain' })); a.href = u; a.download = `${det.run.id}-${jk}-step${idx}.log`; a.click(); setTimeout(() => URL.revokeObjectURL(u), 1000); };
  $('#lfull').onclick = () => { S.full = !S.full; paintLog(); };
  const pinLine = (line) => {
    S.pin = line;
    setQuery({ L: line, job: jk, step: idx });
    paintLog();
  };
  if (error) $('#run-log-jump').onclick = () => { S.logQ = ''; S.logFilter = 'all'; pinLine(error.line); };
  ln.onclick = (e) => {
    const a = e.target.closest('a[data-l]');
    if (!a || !plainClick(e)) return;
    e.preventDefault();
    pinLine(+a.dataset.l);
    navigator.clipboard.writeText(location.href).then(() => toast(`Link to line ${S.pin} copied.`), () => toast('Could not copy.'));
  };
  if (focused) {
    const replacement = document.getElementById(focused);
    replacement?.focus({ preventScroll: true });
    if (replacement && caret) replacement.setSelectionRange(...caret);
  }
}

const sameRun = (R) => { const now = route(); return now.name === R.name && now.id === R.id; };
const plainClick = (e) => !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey;
function pickRunStep(R, job, index, { reveal = false, open = true, scroll = true } = {}) {
  const det = detOf(R);
  const j = jobsOf(R).find((x) => x.key === job);
  if (!j && !(job === '_checkout' && det.checkout)) return;
  const step = j && (index == null ? initialRunStep(j, det) : j.steps?.find((s) => s.index === index));
  if (S.job !== job) S.showPassed = false;
  S.job = job;
  S.step = step ? stepKey(j, step) : job === '_checkout' && det.checkout ? '_checkout:0' : null;
  S.detailOpen = open;
  S.pin = null;
  S.logQ = '';
  S.logHit = 0;
  S.lineTop = 0;
  S.logFilter = step && runState(step) === 'failed' ? 'err' : 'all';
  setQuery({ L: '', job: '', step: '' });
  render();
  const d = $('#run-detail');
  if (open && scroll && (reveal || d.getBoundingClientRect().top > innerHeight * 0.65)) {
    d.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  }
}

async function gotoError(jobKey = S.job) {
  const R = route(), det = detOf(R);
  const failed = jobsOf(R).filter((j) => runState(j) === 'failed');
  const job = failed.find((j) => j.key === jobKey) || failed[0];
  if (!job) return;
  const step = failedStepOf(job);
  pickRunStep(R, job.key, step?.index, { reveal: true });
  const key = S.step, epoch = Data.epoch;
  const idx = step?.hasLog ? step.index : job.key === '_checkout' && det.checkout ? 0 : null;
  if (R.name !== 'run' || idx == null) return;
  if (!logOf(R, job.key, idx)) await ensureLog(R, job.key, idx);
  if (Data.epoch !== epoch || !sameRun(R) || S.step !== key) return;
  const error = firstError(logOf(R, job.key, idx));
  if (!error) return;
  S.pin = error.line;
  S.logFilter = 'all';
  setQuery({ L: S.pin, job: job.key, step: idx });
  paintLog();
}

function nextFailedJob() {
  const R = route();
  const failed = jobsOf(R).filter((j) => runState(j) === 'failed');
  if (failed.length < 2) return;
  const i = failed.findIndex((j) => j.key === S.job);
  if (S.jobFilter !== 'all' && S.jobFilter !== 'failed') S.jobFilter = 'failed';
  pickRunStep(R, failed[(i + 1) % failed.length].key, null, { reveal: true });
}

function bindRun(R) {
  const details = $('#run-detail'), det = detOf(R);
  if (!details) return;
  details.ontoggle = () => {
    if (!details.isConnected || S.detailOpen === details.open) return;
    S.detailOpen = details.open;
    if (details.open) paintLog();
    else S.full = false;
  };
  if (!det) return;
  const filterBoard = () => {
    $$('.run-stack').forEach((stack) => {
      let visible = false;
      $$('[data-job]', stack).forEach((b) => {
        b.hidden = S.jobFilter !== 'all' && S.jobFilter !== b.dataset.jobState;
        if (!b.hidden) visible = true;
      });
      const unlisted = $('.run-unlisted', stack);
      if (unlisted) {
        unlisted.hidden = !['all', 'waiting'].includes(S.jobFilter);
        visible ||= !unlisted.hidden;
      }
      $('.run-column-empty', stack).hidden = visible;
    });
  };
  filterBoard();
  syncCauseLogs(R);
  paintLog();
  if (S.revealRunDetail) {
    S.revealRunDetail = false;
    details.scrollIntoView({ block: 'start' });
  }
  const board = $('#run-board');
  if (board) board.onclick = (e) => {
    const b = e.target.closest('[data-job]');
    if (!b) return;
    const cell = e.target.closest('[data-strip]');
    pickRunStep(R, b.dataset.job, cell ? +cell.dataset.strip : null);
    if (e.detail === 0) $('#run-toggle').focus();
  };
  $('.run-filters').onchange = (e) => {
    S.jobFilter = e.target.value;
    filterBoard();
    const first = $('[data-job]:not([hidden])');
    if (first && !jobsOf(R).some((j) => j.key === S.job && (S.jobFilter === 'all' || S.jobFilter === runState(j)))) {
      pickRunStep(R, first.dataset.job, null, { open: S.detailOpen, scroll: false });
    }
  };
  $$('.run-step').forEach((b) => { b.onclick = () => pickRunStep(R, S.job, +b.dataset.step, { scroll: false }); });
  $$('.run-cause [data-cause]').forEach((a) => {
    a.onclick = (e) => {
      if (!plainClick(e)) return;
      e.preventDefault();
      gotoError(a.dataset.cause);
    };
  });
  if ($('#run-checkout')) $('#run-checkout').onclick = () => pickRunStep(R, '_checkout', 0, { scroll: false });
  if ($('#run-show-passed')) $('#run-show-passed').onclick = () => { S.showPassed = !S.showPassed; render(); };
  if ($('#goerr')) $('#goerr').onclick = () => gotoError();
  if ($('#nextf')) $('#nextf').onclick = nextFailedJob;
}

// ---------- Releases ----------
const vst = (v) => (v === 'passed' ? st('passed', 'Verified') : v === 'failed' ? st('failed', 'Verify failed') : v === 'pending' ? st('running', 'Verifying') : st('unknown'));
function viewReleases() {
  const sn = D.snapshot;
  const heading = '<div class="ph ph-stacked"><h1>Releases</h1><p>See which versions reached each channel and whether they passed verification.</p></div>';
  if (!sn) return `${heading}<div class="empty">${D.snapshotErr ? `<b>Releases could not be read.</b> ${esc(D.snapshotErr)}` : '<b>Loading…</b> Reading the releases from GitHub and this PC.'}</div>`;
  const rs = sn.releases || []; const feeds = sn.feeds || [];
  const sel = route().q.get('v') || S.rel || (rs[0] && rs[0].version); const cur = rs.find((x) => x.version === sel) || rs[0];
  const names = P().steps && P().steps.length ? P().steps : LegacyCore.STEPS;
  const stepsOf = (x) => (x.steps || []).map((s) => ({ ...s, t: s.at ? Date.parse(s.at) : NaN }));
  const lane = (name) => { const f = feeds.find((x) => x.channel === name); const rel0 = f && rs.find((x) => x.version === f.version);
    if (f && f.status === 'ok') return `<div class="lane"><div class="ch">${esc(name)} channel${f.paused ? ' <span class="chip warn">paused</span>' : ''}</div><div class="v">${esc(f.version)}</div><div class="row2">${vst(rel0 ? rel0.verify : 'unknown')} <span class="muted">published ${when(f.published)}</span> <span class="chip ok">Feed OK</span></div>
      <div class="btns"><a class="btn sm" href="#/releases?v=${encodeURIComponent(f.version)}">View release</a>${name === 'rc' ? laterBtn('btn sm', ico('promote'), 'How to promote to stable', 'Promoting runs in PowerShell today.', `data-dlg="promote" data-v="${esc(f.version)}"`) : ''}${laterBtn('btn sm', '', 'How to withdraw', 'Withdrawing runs in PowerShell today.', `data-dlg="withdraw" data-v="${esc(f.version)}" data-ch="${esc(name)}"`)}</div></div>`;
    return `<div class="lane"><div class="ch">${esc(name)} channel</div><div class="v muted">unknown</div><div class="row2"><span class="chip warn">${esc(feedProblem(f))}</span> So which version ${esc(name)} users have is unknown here.${feedDownText(f) ? ` ${esc(feedDownText(f))}` : ''}</div><div class="btns"><button type="button" class="btn sm" data-check>Check again</button></div></div>`; };
  let detail = '';
  if (cur) {
    const ss = stepsOf(cur); const ok = ss.filter((x) => isFinite(x.t));
    const tot = ok.length > 1 ? ok[ok.length - 1].t - ok[0].t : 0;
    const durs = ss.map((x, i) => (i && isFinite(x.t) && isFinite(ss[i - 1].t) ? Math.max(0, x.t - ss[i - 1].t) : 0)); const maxd = Math.max(0, ...durs);
    const wf = tot > 0 ? `<div class="wf" role="img" aria-label="Time spent in each step">${ss.slice(1).map((x, i) => `<i class="${durs[i + 1] === maxd && maxd > 0 ? 'slow' : ''}" data-flex="${Math.max(durs[i + 1], tot / 120).toFixed(0)}" title="${esc(x.name)}: ${esc(dur(durs[i + 1]))}"></i>`).join('')}</div>
      <div class="wfl">${ss.map((x, i) => `<div>${sic(x.state === 'done' ? 'passed' : x.state === 'failed' ? 'failed' : x.state === 'running' ? 'running' : 'waiting')} <b>${esc(x.name)}</b> <span>${i && durs[i] ? esc(dur(durs[i])) : isFinite(x.t) ? esc(new Date(x.t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })) : ''}</span></div>`).join('')}</div><p class="muted fs-xs mt8">Bar width is time spent in each step. The darkest part is the slowest step.</p>`
      : '<div class="empty">No step record on this PC. This release was made before step recording started, or on another PC. Its GitHub page still has the build log.</div>';
    detail = `<section class="panel rel-d" aria-live="polite"><div class="relh"><h2 class="mono fs-xl">${esc(cur.version)}</h2>${vst(cur.verify)}<span class="chip">${esc(cur.channel || 'rc')}</span>${cur.withdrawn ? '<span class="chip bad">Withdrawn</span>' : ''}</div>
      <p class="muted mt4">Published ${when(cur.published)}${tot > 0 ? `, the whole release took <b class="strong">${esc(dur(tot))}</b>` : ''}.</p>${wf}
      <dl class="facts"><dt>Tag</dt><dd class="mono">${esc(cur.tag || '–')}</dd><dt>Channel</dt><dd>${esc(cur.channel || 'rc')}</dd><dt>On GitHub</dt><dd>${cur.onGitHub ? 'Yes' : 'No'}</dd><dt>On the update feed</dt><dd>${(() => { const cf = feeds.find((f) => f.channel === (cur.channel || 'rc')); return cur.onFeed ? 'Yes' : cf && cf.status === 'ok' ? 'No' : `Unknown (${esc(cur.channel || 'rc')} feed not reachable)`; })()}</dd><dt>Published</dt><dd>${when(cur.published)}</dd><dt>Withdrawn</dt><dd>${cur.withdrawn ? 'Yes' : 'No'}</dd></dl>
      <div class="btnrow">${LegacyCore.link(cur.url, 'Release on GitHub') ? `<a class="btn" href="${esc(cur.url)}" target="_blank" rel="noopener noreferrer">${ico('out')} Release on GitHub</a>` : ''}${LegacyCore.link(cur.runUrl, 'x') ? `<a class="btn" href="${esc(cur.runUrl)}" target="_blank" rel="noopener noreferrer">${ico('out')} Build log on GitHub</a>` : ''}</div></section>`;
  }
  const row = (x) => `<tr class="row" tabindex="0" data-v="${esc(x.version)}" aria-selected="${cur && x.version === cur.version}"><td><a class="rl mono title" href="#/releases?v=${encodeURIComponent(x.version)}">${esc(x.version)}</a> <span class="muted">${esc(x.channel || '')}</span>${x.withdrawn ? ' <span class="chip bad">Withdrawn</span>' : ''}</td>
    <td class="hide-s"><span class="pips">${names.map((n) => { const s2 = (x.steps || []).find((y) => y.name === n); return `<i class="${s2 ? (s2.state === 'done' ? 'done' : s2.state === 'failed' ? 'failed' : '') : ''}" title="${esc(n)}${s2 ? ': ' + esc(s2.state) : ''}"></i>`; }).join('')}</span></td>
    <td>${vst(x.verify)}</td><td class="num hide-s">${(() => { const t = stepsOf(x).filter((y) => isFinite(y.t)); return t.length > 1 ? esc(dur(t[t.length - 1].t - t[0].t)) : '–'; })()}</td><td class="num">${when(x.published)}</td></tr>`;
  const withSteps = rs.filter((x) => (x.steps || []).length).length;
  return `${heading}
  ${Fresh.noteHtml('releases', Date.now())}
  ${sn.github && sn.github.ok === false ? `<p class="empty"><b>GitHub could not be reached.</b> ${esc(sn.github.detail || '')}</p>` : ''}
  <div class="chan">${lane('rc')}<div class="arrow" aria-hidden="true">→</div>${lane('stable')}</div>
  ${fold('release-list', 'All releases', `${rs.length} on GitHub, ${withSteps} with step records`,
    rs.length ? `<table class="tbl"><thead><tr><th>Version</th><th class="hide-s">Steps</th><th>Verify</th><th class="num hide-s">Took</th><th class="num">Published</th></tr></thead><tbody>${rs.map(row).join('')}</tbody></table>` : '<p>No release found yet.</p>')}
  ${cur ? fold('release-timing', 'Verification and timing', cur.version, detail) + fold('release-detail', 'Release logs and details', cur.version, '<div id="detail"></div>') : '<div id="detail"></div>'}`;
}
function bindReleases() {
  const sn = D.snapshot; if (!sn) return;
  $$('tr.row[data-v]').forEach((tr) => {
    const pick = (e) => {
      if (!plainClick(e)) return;
      e.preventDefault();
      S.rel = tr.dataset.v;
      setQuery({ v: tr.dataset.v });
      render();
      openReleaseTiming();
    };
    tr.onclick = pick; A11y.onActivate(tr, pick);
  });
  $$('[data-dlg]').forEach((b) => { b.onclick = () => dialog(b.dataset.dlg, b.dataset.v, b.dataset.ch); });
  const rs = sn.releases || []; const sel = route().q.get('v') || S.rel || (rs[0] && rs[0].version);
  Legacy.renderDetail(rs.find((x) => x.version === sel) || rs[0] || null, { releases: rs, snap: sn });
}
function openReleaseTiming() {
  const timing = $('#release-timing');
  if (!timing) return;
  timing.open = true;
  timing.scrollIntoView({ block: 'start' });
  timing.querySelector('summary').focus({ preventScroll: true });
}
function dialog(kind, v, ch = 'rc') {
  const promote = kind === 'promote';
  const cmd = promote ? 'pwsh tools/release/Release.ps1 -Channel stable' : `pwsh tools/release/Set-Control.ps1 -Channel ${ch === 'stable' ? 'stable' : 'rc'} -KeyFile <your key file> -Block ${v}`;
  const pts = promote
    ? [`It builds the newest master commit that has green checks. That may be a newer commit than ${v}; it only takes the version number from the rc.`, 'You type the signing passphrase in that PowerShell window. This page never sees the key.', 'It waits for the checks, signs, publishes on GitHub and the stable feed, then verifies on a clean GitHub machine.', 'If verify fails, the version is withdrawn on its own.']
    : [`It writes a signed control file that blocks ${v}. The feed still lists the version; PCs that have not installed it are not offered it.`, 'The control file lasts at most 90 days.', 'You type the signing passphrase in that PowerShell window.'];
  A11y.Layer.open(`<div class="scrim" id="scrim"><div class="dlg" role="dialog" aria-modal="true" aria-labelledby="dlgt"><header><h2 id="dlgt">${promote ? 'Promote to stable' : 'Withdraw ' + esc(v) + (ch === 'stable' ? ' from stable' : ' from rc')}</h2><p class="muted fs-xs mt4"><span class="chip">Later</span> A button here that runs it is not planned yet. Today you run it in PowerShell on this PC.</p></header>
    <div class="body"><p class="muted m0">Only one release action runs at a time; the others wait for the release lock.</p><ul>${pts.map((p) => `<li>${esc(p)}</li>`).join('')}</ul><div class="cmd"><code>${esc(cmd)}</code><button type="button" class="btn sm" data-copy="${esc(cmd)}">${ico('copy')} Copy</button></div></div>
    <footer><button type="button" class="btn primary" id="dlgc">Close</button></footer></div></div>`);
  $$('#layer [data-copy]').forEach((b) => { b.onclick = () => navigator.clipboard.writeText(b.dataset.copy).then(() => toast('Command copied.'), () => toast('Could not copy.')); });
}

// ---------- Machines ----------
// One status chip for what the machine is doing now (the wording lives in Ops.mstat so every page agrees).
const CHIP_TONE = { passed: 'ok', failed: 'bad', waiting: 'warn', stopped: 'warn', running: 'run', unknown: '' };
function machineChips(m) {
  const s = Ops.mstat(m);
  const n = Number.isInteger(m.running) ? m.running : 0;
  return `<span class="chip ${CHIP_TONE[s.tone] || ''}" title="What this machine is doing now">${statusIcon(s.tone)}${esc(s.label)}</span>
    ${s.detail ? `<span class="chip">${esc(s.detail)}</span>` : ''}
    ${n > 0 && !s.detail && ['release', 'held', 'pausing'].includes(s.key) ? `<span class="chip ${s.key === 'release' ? 'run' : ''}">${s.key === 'release' ? statusIcon('running') : ''}${esc(n)} ${s.key === 'held' ? (n === 1 ? 'job on hold' : 'jobs on hold') : s.key === 'pausing' ? (n === 1 ? 'job finishing a step' : 'jobs finishing a step') : 'running'}</span>` : ''}`;
}

function machineJobs(m, claims, allSlots = false) {
  const jobs = claims.filter((r) => r.claimedBy === m.name);
  const slots = slotCount(m.slots);
  const bySlot = new Map();
  const orderKnown = !m.fleet || new Set(jobs.map((j) => Date.parse(j.claimedAt))).size === jobs.length;
  const entry = (job, slot) => {
    const run = !m.fleet && runIdForRequest(job);
    const label = job.label || 'a job';
    const item = run ? `<a href="#/run/${encodeURIComponent(run)}">${esc(label)}</a>` : esc(label);
    const location = machineLink(m.name) + (slot ? `, ${slotLabel(slot, slots)}` : '');
    const running = !['gone', 'stopped'].includes(m.state);
    const mark = (m.heldJobs || []).includes(job.id) ? st('waiting', 'On hold') : m.buildHold === 'pausing' ? st('waiting', 'Finishing step') : running ? st('running') : st('unknown');
    return `<li>${mark} ${item} · ${location}${job.claimedAt ? ` · started ${when(job.claimedAt)}` : ''}</li>`;
  };
  const unplaced = [];
  for (const job of jobs) {
    const slot = orderKnown ? slotOf(job, claims) : null;
    if (slot && slot <= slots) bySlot.set(slot, job);
    else unplaced.push(entry(job));
  }
  const runningKnown = Number.isInteger(m.running) && m.running >= 0;
  const busy = runningKnown ? Math.max(m.running, jobs.length) : jobs.length;
  const rows = Array.from({ length: allSlots ? slots : Math.min(busy, slots) }, (_, i) => {
    const slot = i + 1, job = bySlot.get(slot);
    if (job) return entry(job, slot);
    const state = slot <= busy ? 'Busy · run placement not recorded' : m.state === 'gone' || m.state === 'stopped' ? 'Unavailable' : runningKnown ? 'Free' : 'Occupancy not recorded';
    return `<li>${slotLabel(slot, slots)} · ${state}</li>`;
  });
  const list = rows.join('') + unplaced.join('');
  return list ? `<ul class="cover-list why">${list}</ul>` : '';
}

function viewMachines() {
  const m = D.machines; const o = D.overview;
  if (!o && !m) return D.err ? noStore('Machines could not be read.') : loadingHtml;
  const ag = reportedMachines(), claims = runningClaims();
  const fleet = m?.machines || [];
  const ms = fleet.map((x) => {
    // The fleet id is opaque, and an agent may be started with any --name, so match by the id its heartbeat carries.
    // The page's own agent is the single one when only one is reported.
    const a = ag.find((agent) => agent.fleetId && agent.fleetId === x.id) || ag.find((agent) => agent.name === x.id) ||
      (x.self ? (ag.find((agent) => agent.name === 'local') || (ag.length === 1 ? ag[0] : null)) : null);
    if (a) return { ...x, ...a, agent: a };
    return { ...x, name: x.id, fleet: true, state: ({ Quiet: 'gone', Stopped: 'stopped', Idle: 'reported', Running: 'reported' })[x.state], lastSeen: x.lastHeard, running: x.jobs?.length };
  });
  for (const a of ag) {
    if (!ms.some((x) => x.name === a.name)) ms.push({ ...a, id: a.name, agent: a });
  }
  const now = Date.now(); const hourAgo = now - 3600e3;
  const waits = D.runs.map(waitMs).filter((x) => x != null).sort((a, b) => a - b);
  const pc = (k) => (waits.length ? dur(waits[Math.min(waits.length - 1, Math.floor(waits.length * k))]) : '–');
  const card = (x) => {
    const slots = slotCount(x.slots), a = x.agent;
    const mine = D.runs.filter((r) => r.agent === x.name && ts(r.start) > hourAgo);
    const freeNow = x.state === 'ready' && Number.isInteger(x.running) && x.running < x.slots;
    const waiting = freeNow ? [] : (D.ops?.queue?.queued || []).filter((r) => r.why?.code !== 'ready' && r.why?.machines?.includes(x.name) &&
      ['busy', 'offline', 'draining'].includes(r.why.code));
    // The fleet API returns labels and start times only. Tied or missing times cannot identify a slot there.
    const fleetJobs = (x.jobs || []).map((j, i) => ({ id: String(i), label: j.label, claimedAt: j.since, claimedBy: x.name }));
    const s = Ops.mstat(x);
    const off = s.key === 'offline';
    const rec = x.advice && x.advice.recommended;
    const hint = rec && rec !== x.slots && !off ? ` <span class="muted rec-hint">Recommended ${rec}</span>` : '';
    const problem = ['offline', 'low-disk', 'low-memory', 'draining', 'paused', 'held', 'pausing', 'release'].includes(s.key) ? Ops.machineProblem(x) : '';
    return `<div class="mach"><div class="mach-head">${ico('pc')}<b class="mach-name">${machineLink(x.name)}</b>${x.self ? '<span class="chip">This PC</span>' : ''}${machineChips(x)}${Ops.machineActs(x)}</div>
      <div class="mach-body"><div class="mach-main">
        <p class="note">${lastSeen(x)} · Disk: ${x.state === 'low-disk' ? 'low' : x.specs?.freeDiskGb != null ? esc(x.specs.freeDiskGb) + ' GB free' : 'not reported yet'}</p>
        ${problem ? `<p class="mach-problem">${problem}</p>` : ''}
      </div><div class="mach-slots">
        <div class="lbl">Slots</div><div class="val">${off ? `<span class="muted">None running: the agent is not running (${slots || '?'} slots when it is)</span>` : slots && Number.isInteger(x.running) ? `${slotSquares(slots, x.running)}${esc(slotsBusy(x))}${hint}` : '<span class="muted">Capacity not recorded</span>'}</div>
        ${Ops.nextFree(x)}${off ? '' : machineJobs(x, x.fleet ? fleetJobs : claims, true)}
      </div></div>
      ${waiting.length ? `<p class="note mach-wait">${waiting.length === 1 ? '1 job is' : waiting.length + ' jobs are'} waiting for this PC. <a href="#/queue">See the Queue</a> for which and why.</p>` : ''}
      ${fold('machine-stats-' + x.id, 'Machine statistics', '', `<dl class="kv">
        <dt>Processor cores</dt><dd>${x.specs?.logicalCores == null ? 'not reported yet' : esc(x.specs.logicalCores)}</dd><dt>Memory</dt><dd>${x.specs?.ramGb == null ? 'not reported yet' : esc(x.specs.ramGb) + ' GB'}</dd><dt>Free disk</dt><dd>${x.specs?.freeDiskGb == null ? 'not reported yet' : esc(x.specs.freeDiskGb) + ' GB'}</dd><dt>Last hour</dt><dd>${a ? `${mine.length} ${mine.length === 1 ? 'run' : 'runs'}, ${mine.filter((r) => norm(r.status) === 'failed').length} failed` : 'Not reported by other PCs'}</dd>
        <dt>Wait for a slot</dt><dd>${pc(0.5)} median. Slowest 1 in 20 waited ${pc(0.95)} or more.</dd>
        <dt>Results to GitHub</dt><dd>${a ? `${a.posted || 0} sent, ${a.postFailed || 0} failed, ${a.postWaiting || 0} waiting` : 'Not reported'}<br>GitHub uses its own checks to decide merges.</dd></dl>`)}</div>`;
  };
  const cmd = `unravis-ci serve --repo ${REPO()}`;
  return `<div class="ph ph-stacked"><h1>Machines</h1><p>See which PCs can start checks and which jobs occupy their slots.</p></div>
  ${Ops.machinesNote()}
  ${ms.length ? `<div class="panel">${ms.map(card).join('')}</div>` : '<div class="empty"><b>No machine has reported yet.</b></div>'}
  ${fold('machine-add', 'Add a machine', '', `<p class="muted lede">A second PC can run checks while this one is busy or offline. Start the check agent on that PC:</p>
    <div class="cmd"><code>${esc(cmd)}</code><button type="button" class="btn sm" data-copy="${esc(cmd)}">${ico('copy')} Copy</button></div>
    <p class="muted m0">It appears here within about a minute. The agent needs a GitHub token with write access to the repository.</p>`)}
  ${Ops.machinesExtra()}`;
}

// ---------- keys ----------
function keysDialog() {
  const trigger = $('#keysb');
  trigger.setAttribute('aria-expanded', 'true');
  const rows = [['g', 'then o Overview, r Runs, q Queue, l Releases, m Machines, h Holds, a Activity'], ['/', 'Search the runs, or the log on a run page'], ['e', 'Go to the first error of a failed run'], ['f', 'Next failed job'], ['Enter', 'In log search: next match (Shift for previous)'], ['Esc', 'Close a menu, dialog or full-screen log']];
  A11y.Layer.open(`<div class="scrim" id="scrim"><div class="dlg" role="dialog" aria-modal="true" aria-labelledby="dlgt"><header><h2 id="dlgt">Keyboard shortcuts</h2><p class="note">Navigate Homestretch and jump to errors from the keyboard.</p></header><div class="body"><div class="keys">${rows.map(([k, t]) => `<kbd>${esc(k)}</kbd><span>${esc(t)}</span>`).join('')}</div></div><footer><button type="button" class="btn primary" id="dlgc">Close shortcuts</button></footer></div></div>`, { onClose: () => trigger.setAttribute('aria-expanded', 'false') });
}

// ---------- render ----------
const TITLES = { overview: 'Overview', runs: 'Runs', run: 'Run', ghrun: 'GitHub run', releases: 'Releases', machines: 'Machines', queue: 'Queue', holds: 'Holds', activity: 'Activity' };
let lastMarkup = '';
function render() {
  const R = route(); const main = $('#main'); const w = worst();
  const run = isRun(R);
  const active = document.activeElement;
  const samePage = main.dataset.route === pageKey(R);
  const focused = samePage && main.contains(active) ? active.id : '';
  const summary = samePage && active?.matches('details[data-cover] > summary') ? active.parentElement.id : '';
  const openCovers = samePage ? $$('details[data-cover][open]', main).map((d) => d.id) : [];
  const closedDefaults = samePage ? $$('details[data-open-default]:not([open])', main).map((d) => d.id) : [];
  const href = samePage && main.contains(active) ? active.getAttribute('href') : null;
  const links = () => $$('a[href]', main).filter((a) => a.getAttribute('href') === href);
  const linkIndex = href ? links().indexOf(active) : -1;
  // A row or button with no id is found again by its data- attributes, so the keyboard stays on it across a redraw.
  const where = samePage && !focused && !href && !summary ? A11y.focusKey(active, main) : null;
  const scroll = samePage ? [scrollX, scrollY] : null;
  const caret = ['lq', 'cq'].includes(focused) ? [active.selectionStart, active.selectionEnd] : null;
  const boardScroll = run ? $('#run-board')?.scrollLeft : null;
  const stepScroll = run ? $('.run-steps')?.scrollTop : null;
  loadDis(); paintChrome();
  const loading = !D.loaded;
  let html;
  if (loading) html = loadingHtml;
  else if (D.projectsErr && !D.projects.length) html = `<div class="empty empty-top"><b>The project list could not be read.</b> ${esc(D.projectsErr)}</div>`;
  else if (R.name === 'overview') html = viewOverview();
  else if (R.name === 'runs') html = viewRuns();
  else if (run) html = viewRun(R);
  else if (R.name === 'releases') html = viewReleases();
  else if (R.name === 'machines') html = viewMachines();
  else if (R.name === 'queue') html = Ops.viewQueue();
  else if (R.name === 'holds') html = Ops.viewHolds();
  else if (R.name === 'activity') html = Ops.viewActivity();
  else html = '<div class="empty"><b>No such page.</b> <a href="#/overview">Back to the overview</a>.</div>';
  // Older data is named at the top of the page; the Releases page puts its own note under its heading (viewReleases).
  const banner = (R.name === 'releases' ? '' : Fresh.noteHtml(R.name, Date.now())) || (D.err && D.loaded && !D.at ?`<div class="empty"><b>The last refresh failed.</b> ${esc(D.err)}</div>` : '');
  // A redraw that would write the same markup is skipped, so nothing under the keyboard or the mouse is replaced for no reason.
  const markup = banner + html;
  if (!(samePage && markup === lastMarkup)) main.innerHTML = markup;
  lastMarkup = markup;
  main.dataset.route = pageKey(R);
  for (const id of openCovers) {
    const details = document.getElementById(id);
    if (details) details.open = true;
  }
  for (const id of closedDefaults) {
    const details = document.getElementById(id);
    if (details) details.open = false;
  }
  $$('[data-check]', main).forEach((b) => { b.onclick = () => { toast('Checking again…'); Data.tick(true); }; });
  $$('table.tbl th', main).forEach((th) => th.setAttribute('scope', 'col'));
  $$('table.tbl', main).forEach((t) => { if (t.parentElement.className !== 'tw') { const d = document.createElement('div'); d.className = 'tw'; t.replaceWith(d); d.appendChild(t); } });
  applyDyn(main);
  if (!loading) {
    if (R.name === 'overview') { bindRows(); bindCq(); }
    else if (R.name === 'runs') bindRuns();
    else if (run) bindRun(R);
    else if (R.name === 'releases') bindReleases();
    else if (R.name === 'machines') { bindMenus(); Ops.bind(); }
    else if (['queue', 'holds', 'activity'].includes(R.name)) Ops.bind();
  }
  if (boardScroll && $('#run-board')) $('#run-board').scrollLeft = boardScroll;
  if (stepScroll && $('.run-steps')) $('.run-steps').scrollTop = stepScroll;
  if (focused) {
    const replacement = document.getElementById(focused);
    replacement?.focus({ preventScroll: true });
    if (replacement && caret) replacement.setSelectionRange(...caret);
  }
  if (where) A11y.focusBack(where, main)?.focus({ preventScroll: true });
  if (scroll && (scrollX !== scroll[0] || scrollY !== scroll[1])) scrollTo(scroll[0], scroll[1]);
  if (summary) document.getElementById(summary)?.querySelector('summary')?.focus({ preventScroll: true });
  if (!focused && linkIndex >= 0) links()[linkIndex]?.focus({ preventScroll: true });
  if (landedOn !== pageKey(R)) landOnSection(R);
  if (R.name === 'machines') Ops.keepDialogFocus();
  document.title = ({ failed: 'Failing · ', running: 'Running · ', passed: 'Passing · ' }[w]) + (TITLES[R.name] || 'Homestretch') + ' · ' + (P().name || 'Homestretch') + ' · Homestretch';
}

function landOnSection(R) {
  let target;
  if (R.name === 'releases' && R.q.has('v') && $('#release-timing')) {
    landedOn = pageKey(R);
    openReleaseTiming();
    return true;
  }
  if (R.name === 'queue' && R.q.has('controls')) target = $('#queue-controls');
  else if (R.name === 'queue' && R.q.has('changes')) {
    const details = document.getElementById('queue-covers-' + R.q.get('changes'));
    if (details) {
      details.open = true;
      target = details.querySelector('summary');
    }
  } else if (R.name === 'run' && R.q.has('changes')) target = $('#run-changes');
  if (!target) return false;
  landedOn = pageKey(R);
  target.scrollIntoView({ block: 'start' });
  target.focus({ preventScroll: true });
  return true;
}

// A run that is open keeps refreshing its jobs and the log of the step on screen while it is live.
const pendingRuns = new Map();
async function refreshRun(force = false) {
  const R = route();
  if (!D.loaded || !isRun(R)) return false;
  const prior = detOf(R);
  if (!force && prior && !prior.live) return false;
  const epoch = Data.epoch, key = `${epoch}|${R.name}|${R.id}`;
  const current = () => Data.epoch === epoch && sameRun(R);
  if (pendingRuns.has(key)) return pendingRuns.get(key);
  const load = async () => {
    let changed = false;
    try {
      const read = R.name === 'ghrun' ? Data.loadGhRun : Data.loadRun;
      changed = !!(await read(R.id));
      if (!current()) return false;
      if (S.runErr) { S.runErr = ''; changed = true; }
    } catch (e) {
      if (!current()) return false;
      if (!detOf(R) && S.runErr !== e.message) { S.runErr = e.message; changed = true; }
    }
    if (R.name === 'run' && S.step && (prior?.live || detOf(R)?.live)) {
      const selected = S.step, [jk, idx] = splitStep(selected);
      const det = detOf(R), job = det?.jobs?.find((j) => j.key === jk);
      const hasLog = job?.steps?.some((s) => s.index === idx && s.hasLog) || (jk === '_checkout' && det?.checkout);
      if (hasLog && (S.detailOpen || logOf(R, jk, idx)?.live)) {
        const logChanged = await ensureLog(R, jk, idx);
        if (!current()) return false;
        if (logChanged && !changed && S.step === selected) paintLog();
      }
    }
    return changed;
  };
  const pending = load().finally(() => pendingRuns.delete(key));
  pendingRuns.set(key, pending);
  return pending;
}

function start() {
  if (!location.hash) history.replaceState(null, '', '#/overview');
  lastPath = location.hash.split('?')[0];
  addEventListener('hashchange', () => {
    A11y.Layer.close(); S.menu = null;
    $('#keysb').setAttribute('aria-expanded', 'false');
    landedOn = '';
    const p = location.hash.split('?')[0];
    if (p !== lastPath) {
      stepSeen.clear();
      Object.assign(S, { job: null, step: null, detailOpen: false, jobFilter: 'all', showPassed: false, revealRunDetail: false, causeLogs: null,
        logQ: '', logHit: 0, logFilter: 'all', full: false, pin: null, lineTop: 0, runErr: '' });
      scrollTo(0, 0);
      Ops.reset();
    }
    S.readRunQuery = true;
    lastPath = p;
    render();
    Data.loadBranch().then((c) => { if (c) render(); });
    if (isRun(route())) refreshRun(true).then((c) => { if (c) render(); });
  });
  document.addEventListener('click', (e) => {
    const link = e.target.closest('a[href]');
    if (link && link.getAttribute('href') === location.hash && plainClick(e)) {
      if (!landOnSection(route()) && link.closest('.bar')) {
        scrollTo(0, 0);
        const heading = $('#main h1');
        if (heading) { heading.tabIndex = -1; heading.focus({ preventScroll: true }); }
      }
    }
    if (S.menu && !e.target.closest('.sw') && !e.target.closest('.rowmenu')) { S.menu = null; paintChrome(); $$('.rowmenu .menu').forEach((x) => { x.hidden = true; }); $$('.kebab').forEach((x) => x.setAttribute('aria-expanded', 'false')); }
  });
  $('#keysb').onclick = keysDialog;
  let gPending = 0;
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (A11y.Layer.escape()) return;
      if (Ops.escape()) return;
      if (S.full) { S.full = false; paintLog(); return; }
      if (S.menu) { S.menu = null; paintChrome(); $$('.rowmenu .menu').forEach((x) => { x.hidden = true; }); }
      return;
    }
    if (['INPUT', 'SELECT', 'TEXTAREA'].includes(document.activeElement && document.activeElement.tagName) || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === '/') {
      if (isRun(route()) && $('#run-detail') && !S.detailOpen) { S.detailOpen = true; $('#run-detail').open = true; paintLog(); }
      const t = $('#lq') || $('#q'); if (t) { e.preventDefault(); t.focus(); } return;
    }
    if (e.key === '?') { keysDialog(); return; }
    if (e.key === 'g') { gPending = Date.now(); return; }
    if (gPending && Date.now() - gPending < 1200) { const t = { o: 'overview', r: 'runs', q: 'queue', l: 'releases', m: 'machines', h: 'holds', a: 'activity' }[e.key]; gPending = 0; if (t) { go('/' + t); return; } }
    if (isRun(route())) { if (e.key === 'e') gotoError(); else if (e.key === 'f') nextFailedJob(); }
  });
  render();
  setInterval(tickElapsed, 1000);
  Data.start(async (kind) => {
    if (kind === 'tick') { paintChrome(); const c = await refreshRun(); if (c) render(); return; }
    const ae = document.activeElement; const typing = ae && ['INPUT', 'SELECT'].includes(ae.tagName) && ae.id !== 'lq';
    const c = await refreshRun();
    if (!typing || c) render();
    else paintChrome();
  });
  if (isRun(route())) refreshRun(true).then((c) => { if (c) render(); });
}
start();
