'use strict';
// The queue, machine rules, holds and activity pages (BL-706).
// Every answer comes from the four read routes (data.js, D.ops) and every change goes through Data.act (one action each,
// the same ones the unravis-ci command line runs, so the activity log records them with the same words).
// Nothing here is simulated: with no answer, a page says why in plain words. All text goes through esc().
const Ops = (() => {
  // State of the page itself: what is open, what is being typed, the last result. The data lives in D.ops.
  const O = { repo: '', actor: 'all', confirm: null, reason: '', modal: null, pol: null, edit: null, note: null, busy: {}, starting: {}, hold: { project: '', hours: '4h', reason: '' } };
  const repaint = () => render();
  const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
  const ops = () => D.ops;
  // A sentence from the server starts with a capital letter. A project path or an id (abhinavjp/unravis, q-2026...) is left as written.
  const cap = (t) => { const x = String(t == null ? '' : t); return /^[a-z]+(?= |,|\.|$)/.test(x) ? x[0].toUpperCase() + x.slice(1) : x; };
  // Times in the future (a hold's end) are not "just now": say how far away they are, and give the clock time.
  const fut = (t) => {
    const sec = (new Date(t).getTime() - Date.now()) / 1000; if (!(sec > 0)) return '';
    if (sec < 60) return 'in under a minute';
    if (sec < 3600) return `in ${Math.round(sec / 60)} min`;
    if (sec < 86400) return `in ${Math.round(sec / 3600)} h`;
    const n = Math.round(sec / 86400); return `in ${n} day${n === 1 ? '' : 's'}`;
  };
  const clock = (t) => { const d = new Date(t); return isNaN(d) ? '' : d.toLocaleString(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' }); };
  const at = (t) => { const f = t ? fut(t) : ''; return f ? `<time datetime="${esc(t)}" title="${esc(exact(t))}">${esc(f)}</time>` : when(t); };
  const until = (t) => { const f = t ? fut(t) : ''; return f ? `<time datetime="${esc(t)}" title="${esc(exact(t))}">${esc(clock(t))} (${esc(f)})</time>` : when(t); };
  const stw = (icon, word, cls, tip) => `<span class="st c-${cls}"${tip ? ` title="${esc(tip)}"` : ''}>${ico(icon)}<span class="st-l">${esc(word)}</span></span>`;
  const cli = (line, note) => `<div class="cli-wrap"><div class="cli-line"><span class="pr" aria-hidden="true">$</span><code>${esc(line)}</code><button type="button" class="btn sm ghost" data-ocopy="${esc(line)}" title="Copy this command">${ico('copy')} Copy</button></div>${note ? `<p class="cli-note">${esc(note)}</p>` : ''}</div>`;
  const loading = '<div class="empty empty-top"><b>Loading…</b> Reading this PC’s queue, rules and holds.</div>';
  const head = (title, lead, right) => `<div class="ph"><div class="minw0"><h1>${esc(title)}</h1><p>${esc(lead)}</p></div>${right ? `<div class="ml-a row-actions">${right}</div>` : ''}</div>`;
  const noteHtml = () => (O.note ? `<div class="warnbox ${O.note.kind === 'ok' ? 'ok' : O.note.kind === 'bad' ? 'bad' : ''}" role="status">${ico(O.note.kind === 'ok' ? 'passed' : O.note.kind === 'bad' ? 'failed' : 'waiting')}<div class="wb">${esc(O.note.text)}</div><button type="button" class="btn sm ghost icon" data-ops="dismiss" aria-label="Dismiss this message" title="Dismiss">${ico('x')}</button></div>` : '');

  // The first thing every page checks: is there an answer to draw? Returns the page's reason text, or '' when there is.
  function blocked(key, title, lead) {
    const o = ops();
    if (!D.loaded || !o.loaded) return head(title, lead) + loading;
    if (o.old) return head(title, lead) + '<div class="empty empty-top"><b>Update Homestretch to use this page.</b> Then open the new link it gives you.</div>';
    const v = o[key];
    if (!v) return head(title, lead) + `<div class="empty empty-top"><b>${esc(title)} could not be read.</b> ${esc(o.err[key] || 'Waiting for the first answer.')}</div>`;
    if (!v.ciFound) return head(title, lead) + `<div class="empty empty-top"><b>No check records found for this project.</b> This page reads them from the runs saved by <span class="mono">unravis-ci</span> on this PC. Start the agent once, and this page fills in.</div>`;
    return '';
  }
  const staleNote = (key) => { const o = ops(); const v = o[key]; return `${v && v.error ? `<div class="warnbox bad" role="status">${ico('failed')}<div class="wb"><b>Part of this could not be read.</b><p>${esc(v.error)}</p></div></div>` : ''}${o.err[key] ? `<div class="warnbox" role="status">${ico('waiting')}<div class="wb"><b>The last refresh failed.</b> ${esc(o.err[key])} Showing the last answer.</div></div>` : ''}`; };

  // ---------- doing things ----------
  const ACTION_WORD = { 'queue.top': 'Move to top', 'queue.cancel': 'Cancel', 'queue.retry': 'Retry', 'queue.pause': 'Pause the queue', 'queue.resume': 'Resume the queue', 'machines.pause': 'Pause a machine', 'machines.drain': 'Take a machine out of service', 'machines.resume': 'Resume a machine', 'machines.slots': 'Change slots', 'machines.start': 'Start the agent', 'machines.allow': 'Allow a machine', 'machines.deny': 'Deny a machine', 'policy.set': 'Set a machine rule', 'hold.add': 'Add a hold', 'hold.lift': 'Lift a hold' };
  const readableCode = (code) => String(code || '').replace(/([a-z])([A-Z])/g, '$1 $2').replace(/[._/-]+/g, ' ').trim().toLowerCase();
  const actionWord = (a) => ACTION_WORD[a] || cap(readableCode(a)) || 'Change';
  // A refusal or failure, in plain words. The server's own message is shown; nothing is swallowed.
  function plainFail(res) {
    const m = cap(String(res.message || '').trim());
    const e = res.error ? readableCode(res.error) : '';
    if (res.status === 404 && !res.error) return 'Update Homestretch to use this action.';
    if (res.status === 500) return `Homestretch could not save the change. ${m || cap(e)}`.trim();
    return m || cap(e) || 'The change could not be saved.';
  }
  async function run(key, id, args) {
    if (O.busy[key]) return null;
    O.busy[key] = 1; repaint();
    let res;
    try { res = await Data.act(id, D.pid, args); } catch (e) { res = { ok: false, message: 'Could not reach Homestretch. Check that it is still running. ' + e.message, status: 0 }; }
    delete O.busy[key];
    return res;
  }
  // After a change: show the server's own words and read the four answers again.
  async function finish(res, ok) {
    O.note = res.ok ? { kind: 'ok', text: cap(ok || res.message || 'Done.') } : { kind: 'bad', text: plainFail(res) };
    try { await Data.refreshOps(); } catch (e) { /* the next poll shows it */ }
    repaint();
  }
  async function simple(key, id, args, okText) {
    O.confirm = null; O.note = null;
    const res = await run(key, id, args);
    if (res) await finish(res, okText && res.ok ? okText(res) : '');
  }

  // A rule edit runs in two steps: a dry run that writes nothing and says what would change, then the real save that
  // echoes back what the dry run saw (base and the stranded ids), so a rule that moved in between is caught.
  async function check(id, args, where) {
    O.edit = null; O.note = null;
    const res = await run('check', id, { ...args, dryRun: true });
    if (!res) return;
    if (res.impact) { O.edit = { id, args, where, impact: res.impact, message: res.message, ack: false, moved: false }; repaint(); return; }
    if (res.ok) { O.pol = null; await finish(res); return; }
    O.note = { kind: 'bad', text: plainFail(res) }; repaint();
  }
  async function save() {
    const e = O.edit; if (!e) return;
    const imp = e.impact || {};
    const res = await run('save', e.id, { ...e.args, confirm: true, base: imp.base || '', stranded: imp.stranded || [] });
    if (!res) return;
    if (res.ok) { O.edit = null; O.pol = null; await finish(res); return; }
    if (res.impact) { O.edit = { ...e, impact: res.impact, ack: false, moved: true }; O.note = { kind: 'warn', text: 'The rules changed while you were looking at this. Read the new effect below, then save again.' }; repaint(); return; }
    O.note = { kind: 'bad', text: plainFail(res) }; repaint();
  }
  const dropEdit = () => { O.edit = null; };

  // ---------- the queue ----------
  const FORK = 'Pull requests from forks never run on your machines.';
  const prLink = (r) => (r.number && r.repo ? `https://github.com/${r.repo}/pull/${r.number}` : '');
  function jobCell(r) {
    const l = prLink(r);
    const name = l ? `<a class="rl title" href="${esc(l)}" target="_blank" rel="noopener noreferrer" title="Open on GitHub">${esc(r.label)}</a>` : `<span class="title">${esc(r.label)}</span>`;
    const bits = [wfName(r.workflow), r.repo, r.sha ? short(r.sha) : ''].filter(Boolean).map(esc).join(' · ');
    const run = runIdForRequest(r);
    return `${name}<small class="mono">${bits}</small>${run ? `<a class="why" href="#/run/${encodeURIComponent(run)}" title="Open the run in Homestretch">Open run</a>` : ''}`;
  }
  const FIX = {
    'no-machine': ['Add a machine', 'machines'], 'no-labels': ['Add a machine', 'machines'], denied: ['Change the rule', 'rule'], deferred: ['Open holds', 'holds'], paused: ['Resume the queue', 'resume'],
  };
  function fixBtn(r) {
    const f = r.why && FIX[r.why.code]; if (!f) return '';
    if (f[1] === 'machines') return `<a class="btn sm" href="#/machines">${f[0]}</a>`;
    if (f[1] === 'holds') return `<a class="btn sm" href="#/holds">${f[0]}</a>`;
    if (f[1] === 'resume') return `<button type="button" class="btn sm" data-ops="resume">${ico('play')}${f[0]}</button>`;
    return `<button type="button" class="btn sm" data-ops="pol-open" data-project="${esc(r.repo)}">${f[0]}</button>`;
  }
  function queuedState(r, first, paused) {
    const c = r.why && r.why.code;
    if (paused || c === 'paused') return stw('pause', 'Paused', 'waiting', 'The whole queue is paused. Nothing new starts.');
    if (c === 'deferred') return stw('lock', 'On hold', 'waiting', 'A hold is active for this project.');
    if (r.waiting || ['busy', 'offline', 'draining', 'no-machine', 'no-labels', 'denied'].includes(c)) return stw('waiting', 'Waiting', 'waiting', 'No machine can take this job yet. The next column says why.');
    if (c === 'ready' && r.why.machines?.length && longWait(r)) return stw('waiting', 'Waiting', 'waiting', 'A slot is free but this job is still waiting.');
    if (first && c === 'ready') return stw('play', 'Starts next', 'running', 'A machine has a free slot for this job.');
    return stw('waiting', 'Queued', 'unknown', 'In line behind the jobs above it.');
  }
  function confirmCell(kind, id, text, yes, extra) {
    return `<div class="note"><b>${esc(text)}</b></div>${extra || ''}<div class="row-actions mt6"><button type="button" class="btn sm bad" data-ops="${kind}-yes" data-id="${esc(id)}">${esc(yes)}</button><button type="button" class="btn sm ghost" data-ops="confirm-no">Keep it</button></div>`;
  }
  const reasonBox = (label) => `<label class="sr" for="why-in">${esc(label)}</label><input id="why-in" class="in" type="text" maxlength="300" placeholder="${esc(label)} (optional)" data-in="reason" value="${esc(O.reason)}">`;
  function queueActions(r, running) {
    const c = O.confirm;
    if (c && c.kind === 'cancel' && c.id === r.id) return confirmCell('cancel', r.id, running ? 'Stop this running job?' : 'Take this job out of the queue?', 'Yes, cancel it', reasonBox('Why (goes in the activity log)'));
    const top = !running && r.priorityLabel !== 'First' ? `<button type="button" class="btn sm" data-ops="top" data-id="${esc(r.id)}" ${O.busy['top:' + r.id] ? 'disabled' : ''} title="Start this job before everything else waiting">${ico('up')}Move to top</button>` : '';
    return `<div class="row-actions">${top}<button type="button" class="btn sm" data-ops="cancel" data-id="${esc(r.id)}" title="${running ? 'Stop this job on its machine' : 'Remove this job from the queue'}">${ico('stop')}Cancel</button></div>`;
  }
  const prio = (r) => (r.priorityLabel === 'First' ? `<span class="chip prio first" title="Starts before the Normal jobs">${ico('up')}First</span>` : '<span class="chip prio" title="Starts in the usual order">Normal</span>');
  const queueControls = '<a href="#/queue?controls=1" title="Go to the Pause or Resume button">Queue controls</a>';
  const seeMachine = '<a href="#/machines">See machine</a>';

  // Why a machine is not accepting: a release running on this PC, or a pause file. The agent reports which one.
  const isFull = (m) => Number.isInteger(m.running) && m.slots > 0 && m.running >= m.slots;
  const fullWord = (m) => (m.slots === 1 ? 'The slot is busy' : m.slots === 2 ? 'Both slots busy' : `All ${m.slots} slots busy`);
  const startingNow = (n) => !!(O.starting[n] && Date.now() - O.starting[n] < 90000);
  function pauseWhy(m) {
    if (m.buildHold === 'held') return 'You paused this PC. The running build is on hold after its current step. Resume to carry on, or stop the build from the Queue.';
    if (m.buildHold === 'pausing') return 'You paused this PC. The running build is finishing its current step, then it will hold.';
    if (m.pausedBy === 'release') {
      const live = D.snapshot && D.snapshot.live;
      return `${live && live.version ? `Release ${esc(live.version)}` : 'A release'} is running here: Unravis is publishing a new version. New jobs start when it ends, and only if a slot is free. Nothing to do.`;
    }
    if (m.pausedBy === 'file') return 'You paused this PC. It starts nothing new. Jobs already running carry on. Resume to let it take jobs again.';
    return 'This machine did not say why.';
  }
  // One answer to "what is this machine doing right now": tone for the icon, a short label, and a plain detail.
  // A release holding new starts is NOT a pause by you, and "slots busy" is NOT a pause either.
  function mstat(m) {
    const full = isFull(m);
    const busy = Number.isInteger(m.running) && m.running > 0;
    if ((m.state === 'gone' || m.state === 'stopped') && startingNow(m.name)) return { tone: 'waiting', label: 'Starting?', key: 'offline' };
    if (m.state === 'gone' || m.state === 'stopped') return { tone: 'stopped', label: 'Offline', key: 'offline' };
    if (m.state === 'draining') return { tone: 'waiting', label: 'Out of service soon', key: 'draining' };
    if (m.state === 'low-disk') return { tone: 'failed', label: 'Low disk', key: 'low-disk' };
    if (m.state === 'low-memory') return { tone: 'waiting', label: 'Low memory', key: 'low-memory' };
    if (m.buildHold === 'held') return { tone: 'stopped', label: 'Paused, build on hold', key: 'held' };
    if (m.buildHold === 'pausing') return { tone: 'waiting', label: 'Pausing', key: 'pausing' };
    if (m.state === 'paused' && m.pausedBy === 'release') return { tone: 'running', label: 'Release running', key: 'release', detail: full ? fullWord(m) : '' };
    if (m.state === 'paused') return { tone: 'stopped', label: 'Paused by you', key: 'paused' };
    if (m.state === 'ready' && busy) return { tone: 'running', label: full ? 'Running, full' : 'Running', key: 'running', detail: full ? fullWord(m) : '' };
    if (m.state === 'ready') return { tone: 'passed', label: 'Ready', key: 'ready' };
    if (m.state === 'reported') return { tone: busy ? 'running' : 'passed', label: busy ? 'Running' : 'Reporting', key: 'reported' };
    return { tone: 'unknown', label: 'Not reported', key: 'unknown' };
  }
    const pausedShort = (m) => (m.pausedBy === 'release' ? `Waiting for the release on ${machineLink(m.name)} to end${isFull(m) ? ', then for a free slot' : ''}.` : `${machineLink(m.name)} is paused${m.buildHold === 'held' ? ' and its build is on hold' : ''}.`);
  function machineProblem(m) {
    const link = machineLink(m.name);
    if (m.state === 'gone' && startingNow(m.name)) return `The agent on ${link} is starting. It shows here within about a minute. Jobs that need it wait in the queue. If it does not appear, run unravis-ci serve on the PC.`;
    if (m.state === 'gone') return `${link} is offline (${lastSeen(m)}). ${m.self ? 'Start the agent to wake it.' : 'Start the Unravis agent on it.'}`;
    if (m.state === 'low-disk') return `${link} is not starting runs: disk is low. Free some disk space on it.`;
    if (m.state === 'low-memory') return `${link} is not starting runs: memory is low. It takes work again by itself when memory frees up.`;
    if (m.state === 'draining') return `${link} is out of service. It finishes its current jobs before it stops.`;
    if (m.state === 'paused') return m.pausedBy === 'release' ? `${isFull(m) ? `${fullWord(m)}, new jobs wait. ` : ''}${pauseWhy(m)}` : pauseWhy(m);
    return '';
  }
  function stoppedReporting(name, machines = reportedMachines()) {
    const m = machines.find((m) => m.name === name);
    return m?.state === 'gone' ? `<span class="why">Running on ${machineLink(name)}, but it stopped reporting (${lastSeen(m)}).</span>` : '';
  }
  function nextFree(m) {
    if (m?.state !== 'ready' || !Number.isInteger(m.running) || m.running < 0 || m.running >= m.slots) return '';
    return `<span class="why">Next free: ${slotLabel(m.running + 1, m.slots)}</span>`;
  }
  function nextFreeEstimate(machines) {
    const active = (ops().queue?.running || []).filter((r) => machines.some((m) => m.name === r.claimedBy));
    if (!active.length || machines.some((m) => !m.slots || active.filter((r) => r.claimedBy === m.name).length !== m.running)) return '';
    const estimates = active.map((r) => {
      const samples = (D.runs || []).filter((run) => run.kind === 'run' && run.agent === r.claimedBy && run.workflow === r.workflow &&
        ['passed', 'failed'].includes(run.status) && Number.isFinite(run.ms) && run.ms > 0).map((run) => run.ms).sort((a, b) => a - b);
      if (samples.length < 3) return NaN;
      const middle = Math.floor(samples.length / 2);
      const median = (samples[middle] + samples[Math.floor((samples.length - 1) / 2)]) / 2;
      return Date.parse(r.claimedAt) + median;
    });
    const eta = Math.min(...estimates);
    if (!Number.isFinite(eta) || eta <= Date.now()) return '';
    const time = new Date(eta);
    return ` <span title="Estimate from the median recorded duration of this workflow on this machine">Estimated next free slot ${at(time.toISOString())}.</span>`;
  }
  function waitReason(r, page) {
    const why = r.why;
    const names = why?.machines || [];
    const matches = reportedMachines().filter((m) => names.includes(m.name));
    const m = matches[0];
    let text = esc(why?.text ? cap(why.text) : r.deferNote || r.reason || (r.waiting ? 'No machine can take this yet.' : 'The queue has not reported why this run is waiting.'));
    if (ops().queue?.paused || why?.code === 'paused') {
      text = ops().queue?.pausedReason === 'paused by hand' ? `You paused this PC by hand. Nothing new starts until you resume it.${page === 'machines' ? '' : ` ${seeMachine}`}` : `The queue is paused. Nothing new starts. ${queueControls}`;
    } else if ((why?.code === 'ready' || (why?.code === 'busy' && matches.length && matches.every((x) => x.state === 'ready' && Number.isInteger(x.running) && x.running < x.slots))) && names.length) {
      const link = machineLink(names[0]);
      text = longWait(r) ? `Not starting though a slot is free on ${link}. This is longer than usual. Is the queue paused? ${queueControls}` : `Slot free on ${link}. Starts soon.`;
    } else if (why?.code === 'busy' && names.length) {
      text = `Waiting for a free slot on ${names.map((name) => {
        const machine = matches.find((m) => m.name === name);
        return machineLink(name) + (machine && Number.isInteger(machine.running) && machine.slots > 0 ? ` (${esc(slotsBusy(machine))})` : '');
      }).join(', ')}.${matches.length === names.length ? nextFreeEstimate(matches) : ''}`;
    } else if (why?.code === 'offline' && names.length) {
      text = `${names.map((name) => {
        const machine = matches.find((m) => m.name === name);
        return `${machineLink(name)} is offline${machine ? ` (${lastSeen(machine)})` : ''}. Nothing can start. Start the Unravis agent on it.`;
      }).join(' ')}${page === 'machines' ? '' : ` ${seeMachine}`}`;
    } else if (why?.code === 'draining' && matches.length === names.length && matches.length &&
        matches.every((m) => ['low-disk', 'low-memory', 'draining', 'paused'].includes(m.state))) {
      text = `${matches.map((m) => (m.state === 'paused' ? pausedShort(m) : machineProblem(m))).join(' ')}${page === 'machines' ? '' : ` ${seeMachine}`}`;
    }
    const minutes = waitMinutes(r);
    const age = Number.isFinite(minutes) ? ` · waiting ${minutes >= 60 ? `${Math.floor(minutes / 60)} h ` : ''}${minutes % 60} min` : '';
    return `<span class="why${why?.code === 'ready' && !longWait(r) ? ' ok' : ''}">${text}${esc(age)}</span>${page === 'queue' && why?.code === 'ready' && !ops().queue?.paused ? nextFree(m) : ''}`;
  }
  const waitForRun = (run) => waitReason(queueRequest(run) || { enqueuedAt: run.start, reason: run.reason });
  const statusResult = (status) => ['waiting', 'running'].includes(status) ? st('waiting', 'after run') : st(status, status);
  function queueCovers(r, verb) {
    const n = changeCount(r);
    if (n <= 1) return '';
    return `<details id="queue-covers-${esc(r.id)}" class="cover-more" data-cover><summary title="${esc(CHANGE_TITLE)}">${esc(verb)} ${esc(n)} changes${verb === 'Will check' ? ' together' : ''}</summary>${coverList(r)}</details>`;
  }
  function coverSummary(r, verb, from) {
    const n = changeCount(r);
    if (n <= 1) return '';
    const run = runIdForRequest(r);
    const href = from === 'queue' ? `#/queue?changes=${encodeURIComponent(r.id)}` : `#/run/${encodeURIComponent(run)}?changes=1`;
    return `<span title="${esc(CHANGE_TITLE)}">${esc(verb)} ${esc(n)} changes</span> · <a href="${esc(href)}">See which changes</a>`;
  }
  function runningRow(r, claims, machines) {
    const offline = machines.find((m) => m.name === r.claimedBy && m.state === 'gone');
    const where = `<span class="why">Running on ${placementHtml(machinePlacement(r.claimedBy, r, claims, machines)) || 'a machine'}${offline ? `, but it stopped reporting (${lastSeen(offline)})` : r.claimedAt ? `, started ${when(r.claimedAt)}` : ''}${r.attempts > 1 ? `, attempt ${esc(r.attempts)}` : ''}.</span>${r.claimedAt && r.enqueuedAt ? `<span class="why">Waited ${esc(dur(ts(r.claimedAt) - ts(r.enqueuedAt)))} · running ${esc(dur(Date.now() - ts(r.claimedAt)))}</span>` : ''}`;
    const hm = machines.find((m) => m.name === r.claimedBy); const hs = hm && (hm.heldJobs || []).includes(r.id) ? st('waiting', 'On hold') : hm && hm.buildHold === 'pausing' ? st('waiting', 'Finishing step') : st('running', 'Running');
    return `<tr><td class="w-st">${hs}</td><td>${jobCell(r)}</td><td class="whyc">${where}${queueCovers(r, 'Checking')}</td><td class="hide-s" data-l="Priority">${prio(r)}</td><td class="num hide-s" data-l="Queued">${when(r.enqueuedAt)}</td><td>${queueActions(r, true)}</td></tr>`;
  }
  function queuedRow(r, first, paused) {
    const need = (r.labels || []).length ? `<span class="why">Needs a machine with: ${r.labels.map((x) => `<span class="mono">${esc(x)}</span>`).join(', ')}.</span>` : '';
    const fix = fixBtn(r);
    return `<tr><td class="w-st">${queuedState(r, first, paused)}</td><td>${jobCell(r)}</td><td class="whyc">${waitReason(r, 'queue')}${need}${queueCovers(r, 'Will check')}${fix ? `<div class="fixes">${fix}</div>` : ''}</td><td class="hide-s" data-l="Priority">${prio(r)}</td><td class="num hide-s" data-l="Queued">${when(r.enqueuedAt)}</td><td>${queueActions(r, false)}</td></tr>`;
  }
  const RESULT = { success: ['passed', 'Passed'], failure: ['failed', 'Failed'], error: ['failed', 'Error'], cancelled: ['stopped', 'Cancelled'], superseded: ['skipped', 'Replaced'] };
  function doneRow(r) {
    const [s, w] = RESULT[r.conclusion] || RESULT[r.state] || ['unknown', r.state || 'Done'];
    const c = O.confirm;
    const why = r.display || r.reason || '';
    const canRetry = s === 'failed' || s === 'stopped';
    const retry = !canRetry ? '' : r.runId ? (c && c.kind === 'retry' && c.id === r.runId
      ? confirmCell('retry', r.runId, 'Run this job again?', 'Yes, run it again')
      : `<button type="button" class="btn sm" data-ops="retry" data-id="${esc(r.runId)}" ${O.busy['retry:' + r.runId] ? 'disabled' : ''} title="Put this job back in the queue as a new run">${ico('rerun')}Retry</button>`) : '<span class="muted fs-xs" title="Only a job that made a run can be run again.">No run to repeat</span>';
    const covering = r.state === 'superseded' || r.conclusion === 'superseded' ? replacement(r) : '';
    return `<tr><td class="w-st">${st(s, w)}</td><td>${jobCell(r)}</td><td class="whyc">${why || !r.claimedBy ? `<span class="why">${esc(why) || '<span class="dim">nothing more recorded</span>'}</span>` : ''}${r.claimedBy ? `<span class="why">ran on ${machineLink(r.claimedBy)}</span>` : ''}${r.claimedAt && r.enqueuedAt && r.finishedAt ? `<span class="why">Waited ${esc(dur(ts(r.claimedAt) - ts(r.enqueuedAt)))} · ran ${esc(dur(ts(r.finishedAt) - ts(r.claimedAt)))}</span>` : ''}${covering}${!covering && s !== 'skipped' ? queueCovers(r, coverVerb(r)) : ''}</td><td class="num hide-s" data-l="Finished">${when(r.finishedAt)}</td><td>${retry}</td></tr>`;
  }
  function replacement(r) {
    if (r.state !== 'superseded' && r.conclusion !== 'superseded') return '';
    const q = ops().queue;
    const id = /^Replaced by a newer request \(([^()]+)\)$/.exec(r.display || '')?.[1] || r.supersededBy;
    const next = [...(q?.queued || []), ...(q?.running || []), ...(q?.done || [])].find((req) => req.id === id);
    if (!next?.sha || !r.sha || !next.covers?.some((c) => c.sha && short(c.sha) === short(r.sha) && (!r.number || c.number === r.number))) return '';
    const run = runIdForRequest(next);
    return `<span class="why">covered by run on <a class="mono" href="#/run/${encodeURIComponent(run)}?changes=1" title="Open the run that checks this commit">${esc(short(next.sha))}</a></span>`;
  }
  const doneTable = (rows) => `<table class="tbl qt"><thead><tr><th class="w-st">Result</th><th>Job</th><th>What happened</th><th class="num hide-s">Finished</th><th>Actions</th></tr></thead><tbody>${rows.map(doneRow).join('')}</tbody></table>`;
  function viewQueue() {
    const lead = 'See what is running, what is waiting for a machine, and why.';
    const b = blocked('queue', 'Queue', lead); if (b) return b;
    const q = ops().queue; const c = q.counts || {};
    const repos = [...new Set([...(q.running || []), ...(q.queued || []), ...(q.done || [])].map((r) => r.repo).filter(Boolean))];
    const repo = repos.includes(O.repo) ? O.repo : '';
    const f = (a) => (repo ? (a || []).filter((r) => r.repo === repo) : a || []);
    const run = f(q.running); const que = f(q.queued); const done = f(q.done);
    const right = q.paused
      ? `<button type="button" class="btn primary" id="queue-controls" data-ops="resume" ${O.busy['resume'] ? 'disabled' : ''} title="Let machines start jobs again">${ico('play')}Resume the queue</button>`
      : `<button type="button" class="btn" id="queue-controls" data-ops="pause" ${O.busy['pause'] ? 'disabled' : ''} title="Stop every project on this PC from starting new jobs. Jobs already running finish.">${ico('pause')}Pause the queue</button>`;
    const firstReady = que.findIndex((r) => r.why?.code === 'ready');
    const claims = runningClaims(), machines = reportedMachines();
    const rows = run.map((r) => runningRow(r, claims, machines)).join('') + que.map((r, i) => queuedRow(r, i === firstReady, q.paused)).join('');
    const next = [...run, ...que, ...done].find((r) => changeCount(r) > 1 && r.state !== 'superseded' && r.conclusion !== 'superseded');
    const summary = next ? coverSummary(next, { 'Will check': 'The next run will check', Checking: 'This run is checking', Checked: 'This run checked' }[coverVerb(next)] || 'This run was cancelled before it checked', 'queue') : '';
    const none = '<div class="empty-big"><h2>Nothing is waiting or running.</h2><p>When a pull request or a push needs checking, it appears here, with the reason if it has to wait.</p></div>';
    return `${head('Queue', lead, right)}${noteHtml()}${staleNote('queue')}
    <p class="queue-counts">${c.running ? statusIcon('running') : ''}<strong>${esc(queueCounts(c.running || 0, c.queued || 0, heldCount()))}</strong>
      ${c.waiting ? `<span class="muted">(${esc(c.waiting)} waiting for a machine)</span>` : ''}</p>
    ${q.paused ? `<div class="warnbox" role="status">${ico('pause')}<div class="wb"><b>The queue is paused.</b> No machine starts a new job until it is resumed.<p>It was paused by hand on this PC. Resuming lets it take jobs again.</p>${q.pausedReason ? `<p class="ev mono">${esc(q.pausedReason)}</p>` : ''}</div></div>` : ''}
    ${summary ? `<p class="note">${summary}</p>` : ''}
    ${repos.length > 1 ? `<div class="chips qf" role="group" aria-label="Show jobs for">${[''].concat(repos).map((x) => `<button type="button" class="chipbtn" data-ops="repo" data-repo="${esc(x)}" aria-pressed="${x === repo}">${x ? esc(x) : 'All projects'}</button>`).join('')}</div>` : ''}
    <section class="sec"><div class="sh"><h2>Now and next</h2><span class="muted">running first, then in the order they will start</span></div>
    ${rows ? `<table class="tbl qt"><thead><tr><th class="w-st">State</th><th>Job</th><th>Where it is, or why it waits</th><th class="hide-s">Priority</th><th class="num hide-s">Queued</th><th>Actions</th></tr></thead><tbody>${rows}</tbody></table>` : none}</section>
    ${fold('queue-finished', 'Recently finished', plural(done.length, 'job', 'jobs'),
      done.length ? `${doneTable(done.slice(0, 10))}${done.length > 10 ? `<details class="cover-more" id="queue-finished-older" data-cover><summary><span>Show ${done.length - 10} older</span><span>Show fewer</span></summary>${doneTable(done.slice(10))}</details>` : ''}` : '<p>No job has finished here yet.</p>', true)}
    ${fold('queue-help', 'Queue order and commands', '', `<p class="note">A passed check is not a finished release. Releases are on the Releases page.</p>
      <p class="note">Pull requests start before pushes. Scheduled runs follow pushes. Move to top puts a job ahead of everything waiting.</p>
      <p class="note">${esc(FORK)} Cancel and Retry are written to Activity.</p>
      ${cli('unravis-ci queue top <id|pr>', 'Other commands: unravis-ci cancel <id|pr> [--reason R], unravis-ci rerun <run id>, unravis-ci queue pause|resume.')}`)}`;
  }

  // ---------- who may build what (machine rules) ----------
  const pol = () => ops().policy;
  const modeText = { any: 'Any machine', only: 'Only these machines', except: 'Any machine except these' };
  const allowed = (p, name) => p.mode === 'any' || (p.mode === 'only' ? (p.machines || []).includes(name) : !(p.machines || []).includes(name));
  const polMachine = (name) => ((pol() && pol().machines) || []).find((m) => m.name === name) || null;
  const mst = (m) => { const s = mstat(m); return st(s.tone, s.label); };
  function impactBox(e) {
    const i = e.impact || {}; const n = i.strandedCount || (i.stranded || []).length;
    const ids = (i.stranded || []).slice(0, 8).map((x) => `<span class="chip mono">${esc(x)}</span>`).join(' ') + ((i.stranded || []).length > 8 ? ` <span class="muted">and ${(i.stranded || []).length - 8} more</span>` : '');
    if (n) return `<div class="warnbox bad in" role="alert">${ico('failed')}<div class="wb"><b>${plural(n, 'queued job would have', 'queued jobs would have')} no machine.</b><p>They would stay in the queue until a rule changes again.</p><p class="chips">${ids}</p>
      <label class="chk"><input type="checkbox" data-in="ack" ${e.ack ? 'checked' : ''}> <span>I understand they will wait until I change this again.</span></label></div></div>`;
    return `<div class="warnbox ok in" role="status">${ico('passed')}<div class="wb"><b>No queued job loses its machine.</b>${i.line ? `<p>${esc(i.line)}</p>` : ''}</div></div>`;
  }
  function editPanel(where, saveLabel) {
    const e = O.edit; if (!e || e.where !== where) return '';
    const n = (e.impact && (e.impact.strandedCount || (e.impact.stranded || []).length)) || 0;
    return `${e.moved ? '' : ''}${impactBox(e)}<div class="row-actions mt8"><button type="button" class="btn primary" data-ops="save" ${n && !e.ack ? 'disabled' : ''} ${O.busy.save ? 'disabled' : ''}>${esc(saveLabel)}</button><button type="button" class="btn ghost" data-ops="edit-cancel">Cancel</button></div>`;
  }
  function polCli(p) {
    const list = (p.machines || []).length ? p.machines.join(',') : '<machine>';
    return `unravis-ci policy set ${p.project} ${p.mode === 'any' ? '--any' : p.mode === 'only' ? '--only ' + list : '--except ' + list}`;
  }
  function polEditor() {
    const p = O.pol; if (!p) return '';
    const ms = (pol().machines || []);
    const emptyOnly = p.mode === 'only' && !p.machines.length;
    return `<div class="pedit" role="group" aria-label="Machine rule for ${esc(p.project)}"><div class="sh"><h2>Rule for ${esc(p.project)}</h2><button type="button" class="btn sm ghost end" data-ops="pol-close">Close</button></div>
      <p class="note">Labels decide whether a machine can run a job. This rule decides whether it may.</p>
      <div class="fld"><div class="lb" id="pm-l">Which machines may build this project?</div><div class="chips" role="group" aria-labelledby="pm-l">${['any', 'only', 'except'].map((m) => `<button type="button" class="chipbtn" data-ops="pol-mode" data-mode="${m}" aria-pressed="${p.mode === m}">${modeText[m]}</button>`).join('')}</div></div>
      <div class="fld"><div class="lb" id="pm-m">${p.mode === 'except' ? 'Keep these machines out' : 'Machines'}</div>${ms.length ? `<div class="chips" role="group" aria-labelledby="pm-m">${ms.map((m) => `<button type="button" class="chipbtn" data-ops="pol-mach" data-name="${esc(m.name)}" aria-pressed="${p.machines.includes(m.name)}" ${p.mode === 'any' ? 'disabled' : ''}>${esc(m.name)}</button>`).join('')}</div>` : '<p class="note">No machine has reported yet, so there is nothing to pick.</p>'}${p.mode === 'any' ? '<p class="h">Every machine may build it. Pick Only these machines, or Any machine except these, to choose.</p>' : ''}</div>
      ${emptyOnly ? `<div class="warnbox bad" role="status">${ico('failed')}<div class="wb">Pick at least one machine, or choose Any machine. A project with no machine can never build.</div></div>` : ''}
      ${editPanel('pol', 'Save the rule') || `<div class="row-actions"><button type="button" class="btn primary" data-ops="pol-check" ${emptyOnly || O.busy.check ? 'disabled' : ''} title="Shows what this would do. Nothing is saved yet.">Check what this changes</button><button type="button" class="btn ghost" data-ops="pol-close">Cancel</button></div>`}
      ${cli(polCli(p) + ' --dry-run', 'Run it with --dry-run to see the effect, then again with --confirm to save.')}</div>`;
  }
  function matrix() {
    const o = ops();
    if (o.old) return '';
    const p = pol();
    if (!p) return `<div class="empty">${esc(o.err.policy || 'The machine rules have not been read yet.')}</div>`;
    if (!p.ciFound) return '';
    const ms = p.machines || []; const ps = p.projects || [];
    const body = ps.map((x) => `<tr><td class="hd">${esc(x.project)}<div class="ev">${esc(x.text || modeText[x.mode] || '')}${x.explicit ? '' : ' (the default)'}</div>${x.error ? `<div class="ev c-failed">${esc(x.error)}</div>` : ''}</td>${ms.map((m) => `<td>${allowed(x, m.name) ? st('passed', 'Allowed') : st('stopped', 'Not allowed')}</td>`).join('')}<td><button type="button" class="btn sm" data-ops="pol-open" data-project="${esc(x.project)}">Change</button></td></tr>`).join('');
    return `<section class="sec" id="rules"><div class="sh"><h2>Who may build what</h2><span class="muted">One rule per project. Rules… on a machine shows the same rules from that machine's side.</span></div>
      <p class="note">Allowed means the project may use that PC. A job that asks for a label the PC lacks waits; the Queue says which. ${esc(FORK)}</p>
      ${ps.length && ms.length ? `<div class="tw"><table class="dtbl pm"><thead><tr><th>Project</th>${ms.map((m) => `<th><button type="button" class="thbtn" data-ops="modal-rules" data-name="${esc(m.name)}" title="Open the rules for ${esc(m.name)}">${esc(m.name)}</button><div class="ev">${esc(mstat(m).label)}</div></th>`).join('')}<th><span class="sr">Change</span></th></tr></thead><tbody>${body}</tbody></table></div>` : `<div class="empty"><b>${ms.length ? 'No project is listed.' : 'No machine has reported yet.'}</b> ${ms.length ? '' : 'Once a machine runs unravis-ci serve, you can choose who builds what here.'}</div>`}
      ${polEditor()}</section>`;
  }

  // ---------- slots: how many jobs this PC runs at once ----------
  const slotMax = (m) => Math.min(64, Math.max(1, (m.specs && m.specs.logicalCores) || 64));
  const slotValid = (m, v) => Number.isInteger(v) && v >= 1 && v <= slotMax(m);
  function slotFx(m, v) {
    if (!slotValid(m, v)) return `Enter a whole number from 1 to ${slotMax(m)}.`;
    if (v === m.slots) return `No change: it already runs ${v} at once.`;
    if (v > m.slots) return 'Takes effect at once. Waiting jobs can start sooner.';
    return m.running > v ? `The ${m.running} jobs running keep running. No new job starts until fewer than ${v} are running.` : 'Takes effect at once. Running jobs are not cancelled.';
  }
  // Why the recommended number: three plain lines, always visible (no fold, so nothing jumps).
  function slotReasons(m) {
    const a = m.advice; const sp = m.specs;
    if (!a || !sp || !sp.logicalCores || !a.widest) return '<p class="note">The information needed for a recommendation is not reported yet.</p>';
    const per = Math.floor(sp.logicalCores / a.widest);
    return `<div class="why-box"><h3>Why ${a.recommended}</h3><ul class="rsn">
      <li>Each running job needs about one processor core. This PC has ${sp.logicalCores}.</li>
      <li>The biggest check (${esc(a.widestCheck)}) runs up to ${a.widest} jobs at once, ${a.fromRuns ? `as seen in your last ${a.fromRuns} runs` : 'from the project checks'}. ${sp.logicalCores} ÷ ${a.widest} = ${per}.</li>
      <li>If the PC slows down while building, pick a lower number. Memory (${sp.ramGb == null ? 'not reported yet' : esc(sp.ramGb) + ' GB'}) is not measured per run, so it is not part of this number.${a.waiting ? ' ' + plural(a.waiting, 'job is', 'jobs are') + ' waiting now.' : ''}</li></ul></div>`;
  }

  // ---------- machine dialogs: pause, slots, rules ----------
  function dlg(id, title, sub, body, footer) {
    return `<div class="scrim" data-ops="modal-scrim"><div class="dlg" role="dialog" aria-modal="true" aria-labelledby="${id}-t"><header><h2 id="${id}-t">${esc(title)}</h2>${sub ? `<p class="note">${sub}</p>` : ''}</header><div class="body">${body}</div><footer>${footer}</footer></div></div>`;
  }
  const runningOn = (m) => ((ops().queue && ops().queue.running) || []).filter((r) => r.claimedBy === m.name);
  const opt = (id, value, on, title, text, extra, dis) => `<label class="opt${on ? ' on' : ''}${dis ? ' off' : ''}" for="${id}"><input type="radio" name="pchoice" id="${id}" value="${value}" data-in="pchoice" ${on ? 'checked' : ''} ${dis ? 'disabled' : ''}><span><b>${title}</b><span class="h">${text}</span>${extra || ''}</span></label>`;
  function pauseModal(m) {
    const c = O.modal.choice; const run = runningOn(m); const n = esc(m.name);
    const list = run.length ? `<ul class="rsn">${run.map((r) => `<li>${esc(r.label || r.workflow)} <span class="muted">(${esc(r.workflow || '')})</span></li>`).join('')}</ul>` : '';
    const rel = m.pausedBy === 'release' ? `<p class="note">A release is running here too. It carries on and is not held. Your pause stays after the release ends, until you resume.</p>` : '';
    const body = `<div class="opts" role="radiogroup" aria-label="How to pause ${n}">
      ${opt('pc-new', 'new', c === 'new', 'Stop new jobs; running jobs finish', 'Jobs running now carry on until they finish. Waiting jobs stay in the queue.')}
      ${opt('pc-hold', 'hold', c === 'hold', 'Hold the running jobs after their current step', run.length ? `${plural(run.length, 'running job', 'running jobs')} pause${run.length === 1 ? 's' : ''} after the step ${run.length === 1 ? 'it is' : 'each is'} on, so you can decide. Resume continues ${run.length === 1 ? 'it' : 'them'}.` : 'Nothing is running on this PC now.', c === 'hold' ? list : '', !run.length)}
      ${opt('pc-drain', 'drain', c === 'drain', 'Take out of service', `Finishes its running jobs, then stops. To bring it back, start the agent again.`)}</div>${rel}`;
    const label = c === 'hold' ? 'Pause and hold the build' : c === 'drain' ? 'Take out of service' : 'Pause';
    return dlg('mp', `Pause ${m.name}`, '', body, `<button type="button" class="btn ghost" data-ops="modal-close">Cancel</button><button type="button" class="btn ${c === 'drain' ? 'warn' : 'primary'}" data-ops="mp-go" data-focus ${O.busy['mpause:' + m.name] ? 'disabled' : ''}>${label}</button>`);
  }
  function slotsModal(m) {
    const v = Number(O.modal.value); const ok = slotValid(m, v) && v !== m.slots; const rec = m.advice && m.advice.recommended;
    const body = `<div class="stepper"><button type="button" class="btn icon" data-ops="sl-dec" aria-label="One fewer" ${v > 1 ? '' : 'disabled'}>−</button><input id="sl-in" type="number" inputmode="numeric" min="1" max="${slotMax(m)}" step="1" class="numin" data-in="slots" aria-label="Jobs at once" value="${esc(O.modal.value)}"><button type="button" class="btn icon" data-ops="sl-inc" aria-label="One more" ${v < slotMax(m) ? '' : 'disabled'}>+</button><span class="muted">now ${m.slots}</span></div>
      ${rec ? `<p class="recline">Recommended: <b>${rec}</b> <button type="button" class="chipbtn" data-ops="sl-rec" aria-pressed="${v === rec}">Use ${rec}</button></p>` : ''}
      <p class="note" id="sl-fx" aria-live="polite">${esc(slotFx(m, v))}</p>
      ${slotReasons(m)}`;
    return dlg('ms', `Jobs at once on ${m.name}`, 'One slot runs one waiting job from start to end.', body, `<button type="button" class="btn ghost" data-ops="modal-close">Cancel</button><button type="button" class="btn primary" data-ops="sl-save" ${ok && !O.busy['slots:' + m.name] ? '' : 'disabled'}>Save</button>`);
  }
  function rulesModal(m) {
    const ps = pol().projects || [];
    const rows = ps.map((x) => {
      const ok = allowed(x, m.name);
      return `<tr><td class="hd">${esc(x.project)}<div class="ev">${esc(x.text || modeText[x.mode] || '')}</div></td><td>${ok ? st('passed', 'Allowed') : st('stopped', 'Not allowed')}</td><td><button type="button" class="btn sm" data-ops="${ok ? 'm-deny' : 'm-allow'}" data-name="${esc(m.name)}" data-project="${esc(x.project)}" ${O.busy.check ? 'disabled' : ''}>${ok ? 'Deny' : 'Allow'}</button></td></tr>`;
    }).join('');
    const e = O.edit && O.edit.where === 'modal' ? O.edit : null;
    const body = `${noteHtml()}${ps.length ? `<table class="dtbl"><thead><tr><th>Project</th><th>Now</th><th><span class="sr">Change</span></th></tr></thead><tbody>${rows}</tbody></table>` : '<p class="note">No project is listed.</p>'}
      ${e ? editPanel('modal', e.id === 'machines.allow' ? 'Allow it' : 'Deny it') : ''}
      ${fold('machine-rules-info', 'Machine details and commands', '',
        `<dl class="kv"><dt>Last seen</dt><dd>${esc(m.seenAgo || 'Not recorded')}</dd><dt>Labels</dt><dd>${(m.labels || []).map(esc).join(', ') || 'None reported'}</dd></dl>
        <p class="note">${esc(FORK)} Allow and Deny show the effect before the rule is saved.</p>
        ${ps[0] ? cli(`unravis-ci machines ${allowed(ps[0], m.name) ? 'deny' : 'allow'} ${m.name} --project ${ps[0].project}`) : ''}
        ${cli(`unravis-ci machines pause ${m.name} --hold-build`, 'Pause, and hold the running build after its current step.')}${cli(`unravis-ci machines resume ${m.name}`)}${cli(`unravis-ci drain --name ${m.name}`, 'Take it out of service.')}${cli(`unravis-ci machines slots ${m.name} ${m.slots || '<number>'}`, 'Change how many jobs this PC runs at once.')}${cli(`unravis-ci machines start ${m.name}`, 'Wake an offline PC: start its agent again.')}`)}`;
    return dlg('mr', `Rules for ${m.name}`, `${mst(m)} Choose which projects this PC may build.`, body, '<button type="button" class="btn primary" data-ops="modal-close">Done</button>');
  }
  function modalHtml() {
    if (!O.modal || ops().old || !pol()) return '';
    const m = polMachine(O.modal.name); if (!m) return '';
    return O.modal.kind === 'pause' ? pauseModal(m) : O.modal.kind === 'slots' ? slotsModal(m) : rulesModal(m);
  }
  // The buttons at the top right of each machine card on the Machines page.
  function machineActs(x) {
    const o = ops();
    if (o.old) return '<span class="muted fs-xs">Update Homestretch to manage machines.</span>';
    const all = (pol() && pol().machines) || [];
    const m = polMachine(x.id) || polMachine(x.name) || (x.self ? (polMachine('local') || (all.length === 1 ? all[0] : null)) : null);
    if (!m) return `<span class="muted fs-xs">${o.loaded ? 'Rules for this machine are in Who may build what, below.' : 'Reading the rules…'}</span>`;
    const s = mstat(m); const n = esc(m.name); const busy = (k) => (O.busy[k + ':' + m.name] ? 'disabled' : '');
    let main = '';
    if (s.key === 'offline') main = !m.canStart ? '' : startingNow(m.name) ? `<button type="button" class="btn primary" data-ops="m-wake" data-name="${n}" disabled title="The agent is starting">Starting…</button>` : `<button type="button" class="btn primary" data-ops="m-wake" data-name="${n}" ${busy('mwake')} title="Start the Unravis agent on this PC again">${ico('play')}Start the agent</button>`;
    else if (['paused', 'held', 'pausing', 'draining'].includes(s.key)) main = `<button type="button" class="btn primary" data-ops="m-resume" data-name="${n}" ${busy('mres')} title="${s.key === 'held' ? 'Take new jobs again and continue the held build' : 'Let this PC take new jobs again'}">${ico('play')}${s.key === 'held' ? 'Resume machine and build' : 'Resume'}</button>`;
    else main = `<button type="button" class="btn" data-ops="modal-pause" data-name="${n}" title="Stop this PC taking new jobs, and choose what happens to the running build">${ico('pause')}Pause…</button>`;
    const slots = s.key === 'offline' ? '' : `<button type="button" class="btn" data-ops="modal-slots" data-name="${n}" title="Change how many jobs this PC runs at once">Slots…</button>`;
    return `<div class="mach-acts">${main}${slots}<button type="button" class="btn" data-ops="modal-rules" data-name="${n}" title="Choose which projects this PC may build">Rules…</button></div>`;
  }
  const heldCount = () => ((ops().queue && ops().queue.running) || []).filter((r) => { const m = ((pol() && pol().machines) || []).find((x) => x.name === r.claimedBy); return m && (m.heldJobs || []).includes(r.id); }).length;
  const machinesNote = () => (O.modal ? '' : noteHtml());
  const machinesExtra = () => `${matrix()}${modalHtml()}`;


  // ---------- holds ----------
  const HSTATE = { active: ['lock', 'Active', 'waiting'], upcoming: ['clock', 'Starts later', 'unknown'], lifted: ['stopped', 'Lifted', 'stopped'], ended: ['passed', 'Ended', 'passed'] };
  const projName = (id) => { if (!id || id === 'all') return 'All projects'; const p = (D.projects || []).find((x) => x.id === id); return p ? p.name : id; };
  const presentName = (value) => {
    const name = String(value || '').trim();
    return /^<[^<>]*>$/.test(name) ? '' : name;
  };
  function holdRow(h, kind) {
    const [ic, w, cls] = HSTATE[kind]; const c = O.confirm;
    const owner = presentName(h.owner), liftedBy = presentName(h.liftedBy);
    const who = [owner && `Owner: ${owner}`, liftedBy && `Lifted by ${liftedBy}`, h.liftReason].filter(Boolean).join(' · ');
    let act = '';
    if (kind === 'active' || kind === 'upcoming') {
      act = c && c.kind === 'lift' && c.id === h.id
        ? confirmCell('lift', h.id, kind === 'active' ? 'Lift this hold now?' : 'Cancel this hold?', kind === 'active' ? 'Yes, lift it' : 'Yes, cancel it', reasonBox('Why'))
        : `<button type="button" class="btn sm" data-ops="lift" data-id="${esc(h.id)}" ${O.busy['lift:' + h.id] ? 'disabled' : ''} title="${kind === 'active' ? 'End the hold now. Promote is no longer held by it' : 'Remove this hold before it starts'}">${kind === 'active' ? 'Lift hold' : 'Cancel hold'}</button>`;
    }
    return `<tr><td class="w-st">${stw(ic, w, cls)}</td><td data-l="Project">${esc(projName(h.project))}</td><td data-l="Why">${esc(h.reason)}${who ? `<div class="ev">${esc(who)}</div>` : ''}</td><td class="num" data-l="${kind === 'lifted' || kind === 'ended' ? 'Started' : 'Starts'}">${at(h.start)}</td><td class="num" data-l="${kind === 'lifted' ? 'Lifted' : kind === 'ended' ? 'Ended' : 'Ends'}">${at(kind === 'lifted' ? (h.liftedAt || h.end) : h.end)}</td><td>${act}</td></tr>`;
  }
  const HOURS = [['1h', 'An hour'], ['4h', '4 hours'], ['12h', '12 hours'], ['24h', 'A day'], ['3d', '3 days'], ['7d', 'A week'], ['30d', '30 days']];
  function holdForm() {
    const f = O.hold; const proj = f.project || D.pid;
    return `<form class="holdform" data-ops="hold-form" novalidate><div class="fld"><label for="hp">Which project?</label><select id="hp" class="in" data-in="hold-project">${[['all', 'All projects']].concat((D.projects || []).map((p) => [p.id, p.name])).map(([v, n]) => `<option value="${esc(v)}" ${v === proj ? 'selected' : ''}>${esc(n)}</option>`).join('')}</select></div>
      <div class="fld"><label for="hh">For how long?</label><select id="hh" class="in" data-in="hold-hours">${HOURS.map(([v, n]) => `<option value="${v}" ${v === f.hours ? 'selected' : ''}>${n}</option>`).join('')}</select></div>
      <div class="fld grow"><label for="hr">Why?</label><input id="hr" class="in" type="text" maxlength="300" data-in="hold-reason" placeholder="For example: demo on Friday, nothing new until it is over" value="${esc(f.reason)}" autocomplete="off"></div>
      <button type="submit" class="btn primary" ${O.busy.hold ? 'disabled' : ''}>${ico('lock')}Start the hold</button></form>`;
  }
  function viewHolds() {
    const lead = 'See or set temporary blocks on promotion from release candidate to stable.';
    const b = blocked('holds', 'Holds', lead); if (b) return b;
    const h = ops().holds;
    const act = h.active || []; const up = h.upcoming || []; const past = (h.lifted || []).concat(h.ended || []);
    const top = act.length
      ? `<div class="warnbox" role="status">${ico('lock')}<div class="wb"><b>${plural(act.length, 'hold blocks', 'holds block')} promotion.</b></div></div>`
      : `<div class="warnbox ok" role="status">${ico('passed')}<div class="wb"><b>No hold is active.</b> Holds stop Promote only; checks keep running. Other conditions can still block Promote.</div></div>`;
    const rows = act.map((x) => holdRow(x, 'active')).concat(up.map((x) => holdRow(x, 'upcoming'))).join('');
    return `${head('Holds', lead)}${noteHtml()}${staleNote('holds')}${top}
    ${rows ? `<section class="sec"><div class="sh"><h2>Active and scheduled holds</h2></div>
      <table class="tbl qt"><thead><tr><th class="w-st">State</th><th>Project</th><th>Why</th><th class="num">Starts</th><th class="num">Ends</th><th>Actions</th></tr></thead><tbody>${rows}</tbody></table></section>` : ''}
    <section class="sec"><div class="sh"><h2>Start a hold</h2></div>${holdForm()}</section>
    ${past.length ? fold('holds-earlier', 'Earlier holds', plural(past.length, 'hold', 'holds'), `<table class="tbl qt"><thead><tr><th class="w-st">State</th><th>Project</th><th>Why</th><th class="num">Started</th><th class="num">Ended or lifted</th><th><span class="sr">Actions</span></th></tr></thead><tbody>${(h.lifted || []).map((x) => holdRow(x, 'lifted')).join('')}${(h.ended || []).map((x) => holdRow(x, 'ended')).join('')}</tbody></table>`) : ''}
    ${fold('holds-help', 'How holds work', '', `<p class="note">Checks, the queue and candidate releases keep going. A hold ends at the time you pick, or you can lift it early here.</p>
      ${cli('unravis-ci hold add --project <id> --until 4h --reason "demo on Friday"', 'Lift one early with: unravis-ci hold lift <id> --reason R')}`)}`;
  }

  // ---------- activity ----------
  const ACTORS = [['all', 'Everyone'], ['ui', 'This screen'], ['cli', 'Command line'], ['claude', 'Claude']];
  const ACTIVITY_VERBS = {
    'queue.top': (t) => `moved ${t || 'a job'} to the top of the queue`,
    'queue.cancel': (t) => `cancelled ${t || 'a job'}`,
    'queue.retry': (t) => `retried ${t || 'a check'}`,
    'queue.pause': () => 'paused the queue',
    'queue.resume': () => 'resumed the queue',
    'machines.drain': (t) => t ? `drained machine ${t}` : 'drained a machine',
    'machines.resume': (t) => t ? `resumed machine ${t}` : 'resumed a machine',
    'machines.allow': (t) => t ? `allowed machine ${t}` : 'allowed a machine',
    'machines.deny': (t) => t ? `denied machine ${t}` : 'denied a machine',
    'policy.set': (t) => t ? `changed the machine rule for ${t}` : 'changed a machine rule',
    'hold.add': (t) => `put a hold on ${t}`,
    'hold.lift': (t) => `lifted a hold on ${t}`,
  };
  const holdTarget = (target) => /^(h-\d{8}-\d{6}-[a-f\d]+)(?:\s+(.+))?$/i.exec(target || '');
  function activityTable(entries) {
    const row = (e) => {
      const from = ACTORS.find(([key]) => key === e.actor)?.[1] || 'Other source';
      const person = presentName(e.person) || 'Someone';
      const hold = e.action === 'hold.add' || e.action === 'hold.lift';
      const owner = /\s*\(owner\s*([^()]*)\)\s*$/i.exec(e.target || '');
      const rawTarget = owner ? e.target.slice(0, owner.index) : e.target;
      const target = hold ? projName(holdTarget(rawTarget)?.[2] || rawTarget) : presentName(rawTarget);
      const verb = Object.hasOwn(ACTIVITY_VERBS, e.action) ? ACTIVITY_VERBS[e.action](target)
        : `made a change (${readableCode(e.action) || 'action unknown'})${target ? ' on ' + target : ''}`;
      const refused = e.outcome === 'invalid' || e.outcome === 'refused';
      const failed = e.outcome && !['done', 'invalid', 'refused'].includes(e.outcome);
      const outcome = refused ? 'Refused' : failed ? 'Unsuccessful' : '';
      const addReason = !outcome && e.action === 'hold.add' && e.reason;
      const detail = (e.detail || '').replace(/\) or "all"(?=\.?$)/, ', or "all")');
      const refusal = e.action === 'hold.add' ? 'hold not created' : e.action === 'hold.lift' ? 'hold not lifted' : 'change not made';
      const reason = detail ? ` Reason: ${detail}${/[.!?]$/.test(detail) ? '' : '.'}` : '';
      const event = refused ? `Refused: ${refusal}.${reason}` : failed ? `${person} tried to make a change.${reason}`
        : `${person} ${verb}${addReason ? ': ' + addReason : ''}`;
      return `<tr><td class="num" data-l="When">${when(e.time)}</td>
        <td class="act" title="${esc(holdTarget(rawTarget)?.[1] || '')}">${esc(event)}${outcome ? ` <span class="chip ${refused ? 'warn' : 'bad'}">${esc(outcome)}</span>` : ''}
          ${owner && presentName(owner[1]) ? `<small>Owner: ${esc(presentName(owner[1]))}</small>` : ''}</td>
        <td class="activity-who" data-l="Who / From">${esc(presentName(e.person) || 'Not recorded')} <span class="chip">${esc(from)}</span></td>
        <td data-l="Why">${addReason ? '' : esc(e.reason || '')}${detail && !outcome ? `<span class="ev">${esc(detail)}</span>` : ''}</td></tr>`;
    };
    return `<table class="tbl qt activity-table"><thead><tr><th class="num">When</th><th>What happened</th><th>Who / From</th><th>Why</th></tr></thead>
      <tbody>${entries.map(row).join('')}</tbody></table>`;
  }
  function viewActivity() {
    const lead = 'A record of changes people and tools made to this PC’s queue, machines and holds. Read-only. See who paused a machine or put a hold on a project, and when.';
    const b = blocked('activity', 'Activity', lead); if (b) return b;
    const a = ops().activity; const all = (a.entries || []).slice().reverse();
    const n = (k) => (k === 'all' ? all.length : all.filter((e) => e.actor === k).length);
    const list = O.actor === 'all' ? all : all.filter((e) => e.actor === O.actor);
    const real = list;
    return `${head('Activity', lead)}${staleNote('activity')}
    <div class="chips qf" role="group" aria-label="Show actions from">${ACTORS.map(([k, l]) => `<button type="button" class="chipbtn" data-ops="actor" data-actor="${k}" aria-pressed="${O.actor === k}">${l}<span class="n">${n(k)}</span></button>`).join('')}</div>
    ${real.length ? activityTable(real) : '<p class="empty">No recorded changes yet.</p>'}
    ${a.skipped ? `<p class="note mt8">${plural(a.skipped, 'line', 'lines')} of the log could not be read and ${a.skipped === 1 ? 'was' : 'were'} left out.</p>` : ''}`;
  }

  // ---------- small pieces other pages use ----------
  const activeHolds = () => ops().holds?.active || [];
  function queueDetail() {
    const o = ops(); const q = o.queue;
    if (o.old || !q || !q.ciFound) return '';
    const claims = runningClaims(), machines = reportedMachines();
    const next = q.queued?.[0];
    const covered = [...(q.running || []), ...(q.queued || []), ...(q.done || [])]
      .find((r) => changeCount(r) > 1 && r.state !== 'superseded' && r.conclusion !== 'superseded');
    const active = (q.running || []).map((r) => placementHtml(machinePlacement(r.claimedBy, r, claims, machines))).filter(Boolean);
    const capacity = machines.map((m) => machineProblem(m) || (Number.isInteger(m.running) && m.slots > 0
      ? `${machineLink(m.name)}: ${esc(slotsBusy(m))}` : '')).filter(Boolean);
    return `${q.paused && !next ? '<p>The queue is paused. Nothing new starts.</p>' : ''}
      ${active.length || capacity.length ? `<p title="A machine is a PC that runs checks. Each slot runs one job at a time. ${SLOT_TITLE}">${[...active, ...capacity].join(' · ')}</p>` : ''}
      ${next || covered ? `<p>${next ? waitReason(next) : ''}${covered ? coverSummary(covered, { 'Will check': 'Next run checks' }[coverVerb(covered)] || coverVerb(covered)) : ''}</p>` : ''}`;
  }
  // The numbers on the tabs. '' while there is nothing to say.
  function counts() {
    const o = ops(); const q = o.queue; const h = o.holds; const a = o.activity;
    return {
      queue: q && q.ciFound ? (q.counts.queued || 0) + (q.counts.running || 0) : '',
      holds: h && h.ciFound ? (h.active || []).length + (h.upcoming || []).length : '',
      activity: a && a.ciFound ? (a.entries || []).length : '',
    };
  }

  // ---------- events ----------
  const val = (el) => el.value;
  // The three machine dialogs (pause, slots, rules). One at a time; Esc, the scrim and Cancel all close it and give focus back.
  function focusDlg() { const d = $('.dlg'); if (d) (d.querySelector('[data-focus]') || d.querySelector('button:not([disabled]),input:not([disabled])'))?.focus(); }
  function openModal(kind, name) {
    const m = polMachine(name); if (!m) return;
    const openerIndex = $$('[data-ops^="modal-"]').indexOf(document.activeElement);
    O.modal = kind === 'slots' ? { kind, name, value: String(m.slots) } : kind === 'pause' ? { kind, name, choice: 'new' } : { kind, name };
    O.modal.openerIndex = openerIndex; O.modal.openerOps = document.activeElement?.dataset.ops; O.modal.openerName = document.activeElement?.dataset.name; O.edit = null; O.confirm = null; O.note = null;
    repaint(); focusDlg();
  }
  function closeModal() {
    const md = O.modal;
    O.modal = null; O.edit = null; O.confirm = null;
    repaint();
    if (md) {
      const buttons = $$('[data-ops^="modal-"]');
      const opener = md.openerOps == null ? null : buttons.find((b) => b.dataset.ops === md.openerOps && b.dataset.name === md.openerName);
      const target = opener || buttons[md.openerIndex] || document.querySelector('main');
      if (target && target.tagName === 'MAIN') target.tabIndex = -1;
      target?.focus();
    }
  }
  // Slot dialog: keep the number box, the effect line, the Save button and the stepper in step without redrawing (so typing keeps its place).
  function slotSync() {
    const md = O.modal; if (!md || md.kind !== 'slots') return;
    const m = polMachine(md.name); if (!m) return;
    const n = Number(md.value); const rec = m.advice && m.advice.recommended;
    const inp = $('#sl-in'); if (inp && inp.value !== md.value) inp.value = md.value;
    const fx = $('#sl-fx'); if (fx) fx.textContent = slotFx(m, n);
    const sv = $('[data-ops="sl-save"]'); if (sv) sv.disabled = !(slotValid(m, n) && n !== m.slots) || !!O.busy['slots:' + m.name];
    const dec = $('[data-ops="sl-dec"]'); if (dec) dec.disabled = !(n > 1);
    const inc = $('[data-ops="sl-inc"]'); if (inc) inc.disabled = !(n < slotMax(m));
    const rb = $('[data-ops="sl-rec"]'); if (rb) rb.setAttribute('aria-pressed', String(n === rec));
  }
  const slotSet = (v) => { if (O.modal) { O.modal.value = String(v); slotSync(); } };
  // Tab stays inside the open dialog.
  function trapTab(e) {
    if (e.key !== 'Tab' || !O.modal) return;
    const d = $('.dlg'); if (!d) return;
    // A radio group is one tab stop: only the checked radio (or the first, if none is checked) counts.
    const radios = [...d.querySelectorAll('input[type="radio"]:not([disabled])')];
    const stops = new Set(radios.filter((r) => { const g = radios.filter((x) => x.name === r.name); return g.some((x) => x.checked) ? r.checked : r === g[0]; }));
    const f = [...d.querySelectorAll('button:not([disabled]),input:not([disabled]),a[href],summary')].filter((x) => x.offsetParent !== null && (x.type !== 'radio' || stops.has(x)));
    if (!f.length) return;
    const first = f[0]; const last = f[f.length - 1];
    if (e.shiftKey && (document.activeElement === first || !d.contains(document.activeElement))) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && (document.activeElement === last || !d.contains(document.activeElement))) { e.preventDefault(); first.focus(); }
  }
  async function click(e) {
    const t = e.target.closest('[data-ops]'); if (!t || t.tagName === 'FORM') return;
    const k = t.dataset.ops; const id = t.dataset.id; const name = t.dataset.name; const project = t.dataset.project;
    if (t.tagName === 'A') return;
    switch (k) {
      case 'dismiss': O.note = null; return repaint();
      case 'repo': O.repo = t.dataset.repo; return repaint();
      case 'actor': O.actor = t.dataset.actor; return repaint();
      case 'pause': return simple('pause', 'queue.pause', {});
      case 'resume': return simple('resume', 'queue.resume', {});
      case 'top': return simple('top:' + id, 'queue.top', { id });
      case 'cancel': O.confirm = { kind: 'cancel', id }; O.reason = ''; return repaint();
      case 'cancel-yes': return simple('cancel:' + id, 'queue.cancel', O.reason.trim() ? { id, reason: O.reason.trim() } : { id });
      case 'retry': O.confirm = { kind: 'retry', id }; return repaint();
      case 'retry-yes': return simple('retry:' + id, 'queue.retry', { run: id });
      case 'confirm-no': O.confirm = null; return repaint();
      case 'lift': O.confirm = { kind: 'lift', id }; O.reason = ''; return repaint();
      case 'lift-yes': return simple('lift:' + id, 'hold.lift', O.reason.trim() ? { id, reason: O.reason.trim() } : { id });
      case 'modal-pause': case 'modal-slots': case 'modal-rules': return openModal(k.slice(6), name);
      case 'modal-close': return closeModal();
      case 'modal-scrim': return e.target === t ? closeModal() : undefined;
      case 'mp-go': {
        const md = O.modal; if (!md) return; const choice = md.choice; const n = md.name; const m = polMachine(n);
        O.modal = null;
        if (choice === 'drain') return simple('mdrain:' + n, 'machines.drain', { name: n }, () => `${n} takes no new jobs. Running jobs finish, then the machine stops.`);
        const hold = choice === 'hold';
        return simple('mpause:' + n, 'machines.pause', { name: n, holdRunning: hold }, () => (hold ? `${n} is paused. The running ${m && m.running === 1 ? 'build stops' : 'builds stop'} after the current step. Resume when you have decided.` : `${n} is paused. Jobs already running finish; nothing new starts.`));
      }
      case 'm-resume': { const m = polMachine(name); const held = m && m.buildHold && m.buildHold !== 'none'; return simple('mres:' + name, 'machines.resume', { name }, null); }
      case 'm-wake': { const res = await run('mwake:' + name, 'machines.start', { name }); if (!res) return; if (res.ok && /starting the agent/i.test(res.message || '')) { O.starting[name] = Date.now(); setTimeout(() => { delete O.starting[name]; repaint(); }, 90000); } return finish(res); }
      case 'sl-dec': { const n = Number(O.modal && O.modal.value); if (n > 1) slotSet(n - 1); return $('#sl-in')?.focus(); }
      case 'sl-inc': { const m = polMachine(O.modal && O.modal.name); const n = Number(O.modal && O.modal.value); if (m && n < slotMax(m)) slotSet(n + 1); return $('#sl-in')?.focus(); }
      case 'sl-rec': { const m = polMachine(O.modal && O.modal.name); if (m && m.advice) slotSet(m.advice.recommended); return $('#sl-in')?.focus(); }
      case 'sl-save': { const md = O.modal; if (!md) return; const n = Number(md.value); const m = polMachine(md.name); O.modal = null; return simple('slots:' + md.name, 'machines.slots', { name: md.name, slots: n }, () => `${md.name} now runs ${plural(n, 'job', 'jobs')} at once. Takes effect at once. Running jobs keep running.`); }
      case 'm-allow': return check('machines.allow', { name, project }, 'modal');
      case 'm-deny': return check('machines.deny', { name, project }, 'modal');
      case 'pol-open': {
        const p = ((pol() && pol().projects) || []).find((x) => x.project === project);
        O.modal = null;
        O.pol = { project, mode: p ? p.mode : 'any', machines: p ? (p.machines || []).slice() : [] }; O.edit = null; O.note = null;
        if (route().name !== 'machines') { go('/machines'); return; }
        repaint(); const r = $('#rules'); if (r && r.scrollIntoView) r.scrollIntoView({ block: 'start' }); return;
      }
      case 'pol-close': O.pol = null; O.edit = null; return repaint();
      case 'pol-mode': O.pol.mode = t.dataset.mode; if (O.pol.mode === 'any') O.pol.machines = []; dropEdit(); return repaint();
      case 'pol-mach': { const a = O.pol.machines; const i = a.indexOf(name); if (i >= 0) a.splice(i, 1); else a.push(name); dropEdit(); return repaint(); }
      case 'pol-check': return check('policy.set', { project: O.pol.project, mode: O.pol.mode, machines: O.pol.machines.slice() }, 'pol');
      case 'edit-cancel': O.edit = null; return repaint();
      case 'save': return save();
      default:
    }
  }
  function input(e) {
    const t = e.target; const k = t.dataset && t.dataset.in; if (!k) return;
    if (k === 'reason') O.reason = val(t);
    else if (k === 'hold-reason') O.hold.reason = val(t);
    else if (k === 'hold-hours') O.hold.hours = val(t);
    else if (k === 'hold-project') O.hold.project = val(t);
    else if (k === 'slots') { if (O.modal) { O.modal.value = val(t); const inp = $('#sl-in'); const keep = inp && inp.value; slotSync(); if (inp && keep !== undefined) inp.value = keep; } }
    else if (k === 'pchoice') { if (O.modal) { O.modal.choice = t.value; repaint(); $('#pc-' + t.value)?.focus(); } }
    else if (k === 'ack') { if (O.edit) O.edit.ack = !!t.checked; const b = $('[data-ops="save"]'); if (b) b.disabled = !!O.busy.save || !t.checked; }
  }
  function submit(e) {
    const f = e.target.closest('[data-ops="hold-form"]'); if (!f) return;
    e.preventDefault();
    const h = O.hold; const project = h.project || D.pid;
    if (!h.reason.trim()) { O.note = { kind: 'bad', text: 'Say why, in a few words. The reason is shown on the Overview while the hold is active.' }; repaint(); return; }
    const args = project === 'all' ? { all: true, until: h.hours, reason: h.reason.trim() } : { project, until: h.hours, reason: h.reason.trim() };
    run('hold', 'hold.add', args).then((res) => { if (!res) return; if (res.ok) O.hold.reason = ''; return finish(res, 'Hold started. Promote is stopped until the time shown below. You can lift it from the list at any time.'); });
  }
  function copy(e) {
    const t = e.target.closest('[data-ocopy]'); if (!t) return;
    navigator.clipboard.writeText(t.dataset.ocopy).then(() => toast('Command copied.'), () => toast('Could not copy.'));
  }
  // One set of handlers on #main, set again after each draw (the element itself stays).
  function bind() {
    const m = $('#main'); if (!m) return;
    m.onclick = (e) => { copy(e); click(e); };
    m.oninput = input; m.onchange = input; m.onsubmit = submit;
  }
  // On the document, so Tab is caught even when focus has fallen to the page body after a redraw.
  if (typeof document.addEventListener === 'function') document.addEventListener('keydown', trapTab);
  // After any redraw: if a dialog is open and focus is not inside it, put focus back in it.
  function keepDialogFocus() { const d = $('.dlg'); if (O.modal && d && !d.contains(document.activeElement)) focusDlg(); }
  // Esc closes the open dialog first, then the rule editor. True when it closed something.
  function escape() {
    if (O.modal) { closeModal(); return true; }
    if (O.pol) { O.pol = null; O.edit = null; repaint(); return true; }
    return false;
  }
  // A new page: forget what was half done there.
  function reset() { O.confirm = null; O.note = null; O.edit = null; O.modal = null; O.reason = ''; }

  return { isFull, fullWord, viewQueue, viewHolds, viewActivity, mstat, machineActs, machinesNote, machinesExtra, activeHolds, projName, queueDetail, counts, bind, keepDialogFocus, trapTab, escape, reset, state: O, allowed, actionWord, plainFail,
    waitReason, waitForRun, heldCount, machineProblem, stoppedReporting, nextFree, statusResult, replacement };
})();
