(() => {
const S = window.__SNAPSHOT__;
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const NOW = Date.parse(S.capturedAt);

const STAGE_NAME = { discover: 'Discover', prototype: 'Prototype', clarify: 'Clarify', spec: 'Spec', plan: 'Plan', implement: 'Implement', review: 'Review', merge: 'Merge' };
const STAGE_HELP = {
  discover: 'Write down the goal.', prototype: 'Draw it first and check it with a first-time reader.', clarify: 'Get your answers to open questions.',
  spec: 'Say exactly what it must do.', plan: 'Split the build into small packets.', implement: 'Build it and run the checks.',
  review: 'Code review before merging.', merge: 'The merge and the full CI run.',
};
const GATE_LABEL = {
  'goal-recorded': 'goal written', 'goldfish-review': 'first-time-user review', 'fidelity-gate': 'matches the prototype', 'owner-approved': 'your approval',
  'decisions-recorded': 'your answers recorded', 'spec-complete': 'spec done', 'plan-complete': 'plan done', 'packets-verified': 'packets verified',
  prepush: 'pre-push check', 'merge-sentinel': 'code review', 'ci-green': 'CI green',
};
const TOOL_CAN = new Set(['prepush', 'packets-verified', 'fidelity-gate', 'ci-green']); // sync.mjs --prepush --completeness --fidelity --ci
const WATCHDOG_WORDS = { 'dead-record': 'Old session files, ignored', 'intentional-idle': 'Waiting on purpose', 'healthy-long-run': 'Long run, looks fine', 'task-info': 'Scheduled tasks seen' };

const I = {
  ok: '<circle cx="12" cy="12" r="9"/><path d="M8 12.5l3 3 5-6"/>',
  need: '<path d="M6 21V4"/><path d="M6 4h12l-3 4.5L18 13H6"/>',
  fail: '<path d="M12 3.5L22 20H2z"/><path d="M12 10v4.5"/><path d="M12 17.4v.2"/>',
  run: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
  idle: '<circle cx="12" cy="12" r="9" stroke-dasharray="3 3"/>',
  hand: '<path d="M7 12V6.5a1.5 1.5 0 013 0V11m0-5.5V4.5a1.5 1.5 0 013 0V11m0-4a1.5 1.5 0 013 0v7a6 6 0 01-6 6h-1a6 6 0 01-5-2.7L4 14.5a1.5 1.5 0 012.4-1.8L7 13.5"/>',
  chev: '<path d="M9 6l6 6-6 6"/>',
};
const icon = (k, cls = '', size = 20, color = 'currentColor') =>
  `<svg class="${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${I[k]}</svg>`;

const mins = (sec) => (sec == null ? '–' : sec < 90 ? `${Math.round(sec)} s` : `${Math.round(sec / 60)} min`);
const ago = (iso) => {
  const d = (NOW - Date.parse(iso)) / 1000;
  if (!isFinite(d)) return '';
  if (d < 3600) return `${Math.max(1, Math.round(d / 60))} min ago`;
  if (d < 86400) return `${Math.round(d / 3600)} h ago`;
  return `${Math.round(d / 86400)} d ago`;
};
const dayTime = (iso) => new Date(iso).toLocaleString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
const day = (iso) => new Date(iso).toLocaleDateString([], { day: 'numeric', month: 'short' });
const latest = (it, name) => it.gates.filter((g) => g.name === name).sort((a, b) => (a.at < b.at ? 1 : -1))[0] ?? null;
const who = (g) => (/recorded by tools\//.test(g.note) ? 'by a tool' : /backfill/.test(g.note) ? 'written afterwards from notes' : 'by hand');
const cut = (s, n) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);
const short = (t, n = 7) => { const w = t.split(/\s+/); return w.length > n ? w.slice(0, n).join(' ').replace(/[,:;.-]+$/, '') + '…' : t; };
const code = (t) => `<code>${esc(t)}</code>`;
const cmd = (t) => `<span class="cmd"><code>${esc(t)}</code><button type="button" class="copy" data-copy="${esc(t)}" aria-label="Copy this command">Copy</button></span>`;
const prUrl = (n) => `https://github.com/${S.repo}/pull/${n}`;

// ---------- header ----------
$('asof').textContent = dayTime(S.capturedAt);
$('asof').title = 'Time of the snapshot. This is a frozen copy of real factory data; the prototype changes nothing.';
const u = S.factoryStatus?.usage;
$('usage').innerHTML = u ? `Claude usage: 5 h <b class="${u.fiveHourPct >= 90 ? 'usage-hot' : ''}">${u.fiveHourPct}%</b>, week <b class="${u.sevenDayPct >= 90 ? 'usage-hot' : ''}">${u.sevenDayPct}%</b>` : '';
$('usage').title = 'How much of your Claude plan limit is used: the last 5 hours and the last 7 days.';

function dotSvg(k, size = 12) {
  const c = size / 2;
  if (k === 'passed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1}" fill="var(--green)"/></svg>`;
  if (k === 'active') return `<svg width="${size + 2}" height="${size + 2}" viewBox="0 0 ${size + 2} ${size + 2}" aria-hidden="true"><circle cx="${c + 1}" cy="${c + 1}" r="${c}" fill="none" stroke="var(--blue)" stroke-width="2"/><circle cx="${c + 1}" cy="${c + 1}" r="${c - 3}" fill="var(--blue)"/></svg>`;
  if (k === 'skipped') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M2 ${c}h${size - 4}" stroke="var(--muted)" stroke-width="2" stroke-linecap="round"/></svg>`;
  return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1.25}" fill="none" stroke="var(--muted)" stroke-width="1.5"/></svg>`;
}
const dotKind = (st) => (st === 'passed' ? 'passed' : st === 'active' ? 'active' : st === 'skipped' || st === 'not-needed' ? 'skipped' : 'pending');

$('legend-stages').innerHTML = S.stageOrder.map((s) => `<li><b>${STAGE_NAME[s]}</b><span>${esc(STAGE_HELP[s])}</span></li>`).join('');
$('legend-dots').innerHTML = [['passed', 'Done'], ['active', 'Where it is now'], ['pending', 'Not reached yet'], ['skipped', 'Skipped or not needed']]
  .map(([k, t]) => `<li>${dotSvg(k, 14)}<span>${t}</span></li>`).join('')
  + '<li><span>Speed bars: the solid line is your limit, the dotted line is the slowest 1 in 10 runs. Amber means the slowest runs go over the limit.</span></li>';

// ---------- classify items ----------
const items = S.items.map((it) => {
  const pr = it.links?.pr ? S.prState[it.links.pr] : null;
  let g;
  if (it.blockers.length) g = 'wait';
  else if (pr?.state === 'MERGED' || it.unmet.length === 0) g = 'done';
  else if (['prepush', 'packets-verified'].some((n) => latest(it, n)?.result === 'fail')) g = 'fail';
  else g = 'work';
  return { ...it, pr, g };
});
const G = { wait: [], fail: [], done: [], work: [] };
items.forEach((i) => G[i.g].push(i));
Object.values(G).forEach((l) => l.sort((a, b) => (a.stageUpdatedAt < b.stageUpdatedAt ? -1 : 1)));

// ---------- verdict ----------
const dogFresh = S.watchdogLastRun && NOW - Date.parse(S.watchdogLastRun.at) < 30 * 60 * 1000 && !(S.escalation?.open?.length);
const nWait = G.wait.length, nFail = G.fail.length;
const bits = [];
if (nWait) bits.push(`${nWait} needs you`);
if (nFail) bits.push(`${nFail} items failing`);
$('verdict').innerHTML = `
  ${icon(nWait ? 'need' : nFail ? 'fail' : 'ok', 'big', 52, nWait ? 'var(--amber)' : nFail ? 'var(--red)' : 'var(--green)')}
  <h1>${dogFresh ? 'Factory running.' : 'Check the watchdog.'} ${bits.length ? bits.join(', ') + '.' : 'Nothing needs you.'}</h1>
  <div class="need" id="need"></div>`;

// ---------- speed ----------
const lim = S.gateTimes.limits;
const speedRows = [
  ['Pull request check', S.gateTimes.measured['Fast gate|pull_request'], lim.fastGateSeconds],
  ['Full CI', S.gateTimes.measured['CI|push'], lim.fullCiSeconds],
];
$('speed').innerHTML = speedRows.map(([name, m, limit]) => {
  const scale = limit * 2;
  const over = m.p90 > limit;
  const tip = `${name}: typical ${mins(m.median)}, limit ${mins(limit)}, slowest 1 in 10 runs ${mins(m.p90)}${over ? ' (over the limit)' : ''}. Last ${m.n} runs.`;
  return `<div class="sp ${over ? 'over' : ''}" title="${tip}">
    <div class="lbl">${name}</div>
    <div class="track" role="img" aria-label="${tip}">
      <div class="fill" style="width:${Math.min(100, (m.median / scale) * 100)}%"></div>
      <div class="p90" style="left:${Math.min(99.5, (m.p90 / scale) * 100)}%"></div>
      <div class="lim" style="left:50%"></div>
    </div>
    <div class="num ${over ? 'warn' : ''}"><b>${mins(m.median)}</b> of ${Math.round(limit / 60)}<br><span>${over ? icon('fail', '', 13, 'currentColor') + ' ' : ''}slowest ${mins(m.p90)}${over ? ', over' : ''}</span></div>
  </div>`;
}).join('');

// ---------- items: stage header doubles as the column header of every row ----------
const counts = Object.fromEntries(S.stageOrder.map((s) => [s, items.filter((i) => i.stage === s).length]));
$('stagebar').innerHTML = `<li class="lead">${items.length} items</li>` + S.stageOrder.map((s) => `<li class="${counts[s] ? 'has' : ''}"><span class="node">${counts[s] || ''}</span><span class="nm">${STAGE_NAME[s]}</span></li>`).join('') + '<li class="end"></li>';

const GROUPS = [
  ['fail', 'Check failing', 'fail', 'var(--red)', true],
  ['done', 'Finished, not moved on', 'ok', 'var(--green)', false],
  ['work', 'Not checked yet', 'idle', 'var(--muted)', false],
];
const gateText = (g) => GATE_LABEL[g] ?? g;

function nextStep(it) {
  const f = (cmd) => `<div class="next"><b>Next step</b> ${cmd}</div>`;
  if (it.g === 'wait') return f(`${it.blockers.map((b) => `Do the live test, then ${cmd(`node tools/factory/factory.mjs unblock ${it.item} ${b.id}`)}`).join('; ')}`);
  if (it.g === 'fail') {
    const g = latest(it, 'prepush');
    return `<div class="next"><b>Why it failed</b> The factory stored only the commit${g?.rev ? ' ' + code(g.rev.slice(0, 7)) : ''}, not the reason.</div>` + f(`Run ${cmd('tools/ci/prepush.sh')} on branch ${code(it.links?.branch ?? 'the branch')} to see it.`);
  }
  if (it.g === 'done') return f(it.pr?.state === 'MERGED' ? `Record the merge: ${cmd(`node tools/factory/sync.mjs ${it.item} --ci`)}, then ${cmd(`node tools/factory/factory.mjs advance ${it.item}`)}` : `Move it on: ${cmd(`node tools/factory/factory.mjs advance ${it.item}`)}`);
  return f(`See what is missing: ${cmd(`node tools/factory/factory.mjs next ${it.item}`)}`);
}

function rowHtml(it, idx) {
  const cells = S.stageOrder.map((s) => `<span class="cell" title="${STAGE_NAME[s]}: ${it.stages[s]}">${dotSvg(dotKind(it.stages[s]), 13)}</span>`).join('');
  const chips = [];
  if (it.g === 'wait') {
    const b = it.blockers[0];
    const bid = (b.text.match(/\b[A-Z]{2,}-\d+\b/) || [''])[0];
    let t = b.text.replace(bid, '').replace(/\s+/g, ' ').trim().replace(/^owner live run/i, 'Your live test');
    chips.push(`<span class="chip amber">${esc(t.charAt(0).toUpperCase() + t.slice(1))}</span>`);
  }
  if (it.g === 'fail') chips.push(`<span class="chip red">${it.unmet.map(gateText).join(', ')}</span>`);
  if (it.g === 'work') chips.push(`<span class="chip">Needs ${it.unmet.map((g) => gateText(g).replace(' verified', '').replace(' check', '')).join(', ')}</span>`);
  if (it.g === 'done') chips.push(it.pr?.state === 'MERGED' ? `<span class="chip green">PR ${it.links.pr} merged</span>` : `<span class="chip green">All checks passed</span>`);
  if (it.pr && it.pr.state === 'OPEN') chips.push(`<span class="chip blue">PR ${it.links.pr} open</span>`);
  const k = it.g === 'wait' ? ['need', 'var(--amber)'] : it.g === 'fail' ? ['fail', 'var(--red)'] : it.g === 'done' ? ['ok', 'var(--green)'] : ['idle', 'var(--muted)'];
  const id = `d-${idx}`;
  const gateRows = S.stageOrder.flatMap((s) => {
    const req = S.requiredGates[s] ?? [];
    const st = it.stages[s];
    if (!req.length) return [];
    if (st === 'skipped' || st === 'not-needed') return [`<div class="gate"><span class="st">${dotSvg('skipped')}</span><span>${STAGE_NAME[s]}</span><span class="w">${st === 'skipped' ? 'Skipped' : 'Not needed'}</span></div>`];
    return req.map((gn) => {
      const g = latest(it, gn);
      const res = g ? (g.result === 'pass' ? 'Passed' : g.result === 'fail' ? 'Failed' : g.result) : 'Not recorded';
      const mark = g?.result === 'fail' ? `<svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M6 1.5l5 9H1z" fill="var(--red)"/></svg>` : dotSvg(g ? 'passed' : 'pending');
      const how = g ? ` · ${who(g)}, ${ago(g.at)}` : ` · ${TOOL_CAN.has(gn) ? 'a tool can record it' : 'by hand'}`;
      return `<div class="gate"><span class="st">${mark}</span><span>${STAGE_NAME[s]}: ${gateText(gn)}</span><span class="w">${res}${how}</span></div>`;
    });
  }).join('');
  const notes = [
    ...it.blockers.map((b) => `<p><b>Blocked since ${day(b.since)}:</b> ${esc(b.text)}</p>`),
    it.handoff ? `<p><b>Last note:</b> ${esc(cut(it.handoff.summary, 300))} <b>Next:</b> ${esc(cut(it.handoff.next, 200))}</p>` : '',
  ].join('');
  return `<div class="row ${it.g === 'wait' ? 'attn' : ''}">
    <div class="rowmain" data-d="${id}">
      <span class="tcell">${icon(k[0], '', 18, k[1])}<span class="tt"><button class="rowbtn" aria-expanded="false" aria-controls="${id}" title="${esc(it.title)}">${esc(short(it.title))}</button><span class="chips">${chips.join('')}</span></span></span>
      ${cells}
      <span class="stage-txt">${STAGE_NAME[it.stage]}</span>
      <span class="go">${icon('chev', 'chev', 14)}</span>
    </div>
    <div class="detail" id="${id}" hidden>
      <div class="full">${esc(it.title)}</div>
      <div class="gates">${gateRows}</div>
      ${nextStep(it)}
      ${notes ? `<details class="orig"><summary>Original notes</summary>${notes}</details>` : ''}
      <div class="slug">${esc(it.item)}${it.links?.branch ? ' · ' + esc(it.links.branch) : ''}</div>
    </div>
  </div>`;
}
let idx = 0;
$('need').innerHTML = G.wait.map((i) => rowHtml(i, idx++)).join('');
$('groups').innerHTML = GROUPS.map(([key, label, ik, col, open]) => G[key].length
  ? `<details class="grp" ${open ? 'open' : ''}><summary>${icon('chev', 'chev', 16)}${icon(ik, '', 18, col)}<span>${label}</span><span class="n">${G[key].length}</span></summary>${G[key].map((i) => rowHtml(i, idx++)).join('')}</details>`
  : '').join('');
document.addEventListener('click', (e) => {
  const cp = e.target.closest('.copy');
  if (cp) { navigator.clipboard?.writeText(cp.dataset.copy).catch(() => {}); cp.textContent = 'Copied'; setTimeout(() => (cp.textContent = 'Copy'), 1500); e.stopPropagation(); return; }
  const m = e.target.closest('.rowmain');
  if (!m) return;
  const b = m.querySelector('.rowbtn');
  const d = $(m.dataset.d);
  const open = b.getAttribute('aria-expanded') === 'true';
  b.setAttribute('aria-expanded', String(!open));
  m.classList.toggle('open', !open);
  d.hidden = open;
});

// ---------- side panels ----------
const sum = (id, title, sub) => {
  document.querySelector(`#${id} > summary`).innerHTML = `${icon('chev', 'chev', 16)}<span class="st"><b>${title}</b><span>${sub}</span></span>`;
};
const runs = S.runsNow;
const running = runs.filter((r) => r.status === 'in_progress');
sum('d-run', 'Running now', `${running.length} running`);
$('b-run').innerHTML = runs.slice(0, 8).map((r) => `<div class="li"><span class="nm">${esc(r.workflow)} · ${esc(cut(r.branch, 30))}</span><span class="r">${r.status === 'in_progress' ? 'running ' + ago(r.startedAt).replace(' ago', '') : 'waiting'}</span></div>`).join('')
  + '<p class="note">Helper machines (hubs)</p>'
  + Object.entries(S.hubs).map(([n, h]) => `<div class="li"><span class="nm">${n === 'local' ? 'Local' : 'Remote'} hub</span><span class="r">${!h.reachable ? 'not reachable' : h.runningNow.length ? h.runningNow.length + ' jobs' : 'idle'}</span></div>`).join('');
const prs = S.openPrs;
const prFailed = prs.filter((p) => p.checks.failed).length;
sum('d-pr', 'Pull requests', `${prs.length} open${prFailed ? `, ${prFailed} with failed checks` : ''}`);
$('b-pr').innerHTML = prs.map((p) => `<div class="li"><a class="nm" href="${prUrl(p.number)}" target="_blank" rel="noopener" title="Opens GitHub: ${esc(p.title)}">#${p.number} ${esc(cut(p.title, 40))} <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17L17 7M9 7h8v8"/></svg></a><span class="r">${p.draft ? 'draft' : p.checks.total === 0 ? 'no checks' : p.checks.done < p.checks.total ? `${p.checks.done}/${p.checks.total} done` : p.checks.failed ? `${p.checks.failed} failed` : 'all passed'}</span></div>`).join('')
  + '<p class="note">These are the open pull requests on GitHub. They are separate from the failing work items above.</p>';
const L = S.ledger.byOutcome;
const unrev = L.unreviewed ?? 0;
sum('d-hub', 'Hub jobs', `${unrev} to accept`);
const rem = S.hubs.remote?.claudeCode;
$('b-hub').innerHTML = `<div class="li"><span class="nm">Accepted</span><span class="r">${L.accepted ?? 0}</span></div>
  <div class="li"><span class="nm">Not accepted yet</span><span class="r">${unrev}</span></div>
  <div class="li"><span class="nm">Redone or dropped</span><span class="r">${(L.reworked ?? 0) + (L.abandoned ?? 0)}</span></div>`
  + (rem?.recent?.length ? `<p class="note">Latest jobs from Claude Code, remote hub</p>` + rem.recent.slice(0, 4).map((j) => `<div class="li"><span class="nm">${esc(j.lane)}</span><span class="r">${j.status}${j.seconds != null ? ', ' + mins(j.seconds) : ''}, ${j.finishedAgoMin < 90 ? j.finishedAgoMin + ' min' : Math.round(j.finishedAgoMin / 60) + ' h'} ago</span></div>`).join('') : '')
  + `<p class="note">Accept the latest one: ${cmd(`node tools/factory/ledger-hub.mjs ${rem?.recent?.[0]?.id ?? '<job>'} --outcome accepted`)}</p>`;
const w = S.watchdogLastRun;
sum('d-dog', 'Watchdog', w ? (S.escalation?.open?.length ? S.escalation.open.length + ' problems' : 'no stuck sessions') : 'no data');
$('b-dog').innerHTML = w ? Object.entries(w.counts).map(([k, v]) => `<div class="li"><span class="nm">${esc(WATCHDOG_WORDS[k] ?? k.replace(/-/g, ' '))}</span><span class="r">${v}</span></div>`).join('')
  + `<p class="note">Last look ${ago(w.at)}. It sees sessions on this PC only, not cloud threads.</p>` : '';

// ---------- automatic or by hand, stage by stage ----------
const rec = (g) => S.gateRecording[g] ?? { total: 0, auto: 0, backfill: 0, hand: 0 };
const nMerged = items.filter((i) => i.pr?.state === 'MERGED').length;
const nMovable = items.filter((i) => i.unmet.length === 0 || i.pr?.state === 'MERGED').length;
const branchItems = items.filter((i) => i.links?.branch).length;
const adds = (...g) => g.reduce((a, n) => a + rec(n).total, 0);
const afterwards = (...g) => g.reduce((a, n) => a + rec(n).backfill, 0);
const stageRows = [
  ['Discover', 'hand', `${adds('goal-recorded')} recorded, ${afterwards('goal-recorded')} written afterwards`],
  ['Prototype', 'hand', `${adds('goldfish-review', 'owner-approved')} recorded; a tool can check the match`],
  ['Clarify', 'hand', `${adds('decisions-recorded')} answers recorded`],
  ['Spec', 'hand', `${adds('spec-complete')} recorded, ${afterwards('spec-complete')} written afterwards`],
  ['Plan', 'hand', `${adds('plan-complete')} recorded, ${afterwards('plan-complete')} written afterwards`],
  ['Implement', 'tool', `${rec('prepush').auto + rec('packets-verified').auto} of ${adds('prepush', 'packets-verified')} results written by tools`],
  ['Review', 'hand', `${adds('merge-sentinel')} recorded`],
  ['Merge', 'hand', `${adds('ci-green')} recorded; a tool can, ${nMerged} PRs merged`],
];
const betweenRows = [
  ['Start an item from a branch', 'tool', `${branchItems} of ${items.length} items`],
  ['Move an item to its next stage', 'hand', `0 moved, ${nMovable} could move`],
  ['Note hub jobs in the ledger', 'tool', `${S.ledger.entries} entries`],
  ['Accept a hub job', 'hand', `${unrev} of ${S.ledger.entries} waiting`],
  ['Watchdog looks for stuck sessions', 'tool', w ? `every 10 min, last ${ago(w.at)}` : ''],
];
const nTool = [...stageRows, ...betweenRows].filter((r) => r[1] === 'tool').length;
const nHand = [...stageRows, ...betweenRows].filter((r) => r[1] === 'hand').length;
document.querySelector('#d-hand > summary').innerHTML = `${icon('chev', 'chev', 16)}<span>Tool or by hand</span><span class="n">${nHand} by hand</span>`;
const whoChip = (k) => (k === 'tool' ? `<span class="chip green">${icon('ok', '', 13)} Tool</span>` : `<span class="chip amber">${icon('hand', '', 13)} By hand</span>`);
const hrows = (rows) => rows.map(([n, k, e]) => `<div class="hrow"><span class="nm">${n}</span>${whoChip(k)}<span class="ev">${esc(e)}</span></div>`).join('');
$('hand').innerHTML = `<div class="hcol"><h3>Each stage</h3>${hrows(stageRows)}</div><div class="hcol"><h3>Between stages</h3>${hrows(betweenRows)}</div>`;
})();
