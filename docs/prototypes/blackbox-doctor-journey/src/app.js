/* ===== helpers ===== */
const $ = (s, r = document) => r.querySelector(s);
const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const ic = (k, n = 16) => {
  const p = k === 'warn' ? '<path d="M12 3 2.5 20h19z M12 10v4.5 M12 17.5v.1"/>' : k === 'chev' ? '<path d="m9 6 6 6-6 6"/>' : k === 'chart' ? '<path d="M4 4v16h16"/><path d="m7.5 15 3.5-4.5 3 2.5 4.5-6"/>' : k === 'shield' ? '<path d="M12 3 4.5 6v5.5c0 4.6 3.2 7.8 7.5 9.5 4.3-1.7 7.5-4.9 7.5-9.5V6z"/>' : k === 'rec' ? '<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3.5" fill="currentColor"/>' :
    '<circle cx="12" cy="12" r="9"/>' + (k === 'good' ? '<path d="m8 12.5 3 3 5-6"/>' : k === 'bad' ? '<path d="M12 7.5v5 M12 16v.1"/>' : '<path d="M8.5 12h7"/>');
  return `<svg class="ico" width="${n}" height="${n}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${['chev', 'chart', 'rec', 'shield'].includes(k) ? 2 : 2.4}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${p}</svg>`;
};
const chip = (tone, word, card) => `<span class="chip ${tone} ${card ? 'card' : ''}">${ic(tone === 'good' ? 'good' : tone === 'warn' ? 'warn' : tone === 'bad' ? 'bad' : 'off', 13)}${esc(word)}</span>`;
const pad = n => String(n).padStart(2, '0');
function mkClock() { const d = new Date(); d.setHours(14, 32, 0, 0); return d.getTime(); }

/* ===== state ===== */
const newDoc = () => ({ phase: 'none', res: null, prev: null, err: null, startAt: 0, copied: {}, ran: {}, out: {}, sel: null, repeats: 0, runs: [], from: null, fixed: [], cmds: {}, port: '', portEdit: false, partial: null, sqlSeen: {}, grantAck: false, adminKeep: null, checking: false, note: '', lastAt: 0, stepDone: [] });
const S = {
  theme: 'dark', guide: false, scen: 'healthy',
  pc: { ...BASE }, shown: null,
  clock0: mkClock(), t0: Date.now(), skew: 0,
  opts: { clipBlocked: false, runMode: 'ok', portUnread: false, speed: 'fast', auto: true, autoMs: 10000 },
  ui: { fbOpen: {}, runFail: null, drawer: false, dlg: null, stripDismissed: null, opener: null, toast: '', uac: null, helpOpen: {}, ask: null, busy: null, sqlLine: null },
  dlg: { item: 'web-a', stack: ['overview'] },
  doc: newDoc(),
  srv: { tab: 'admin', out: 'Windows PowerShell\nPS C:\\> ', draft: '' },
  timers: {}, _guideKey: null
};
const now = () => S.clock0 + (Date.now() - S.t0) + S.skew;
const hm = t => { const d = new Date(t); return pad(d.getHours()) + ':' + pad(d.getMinutes()); };
function snap() { return JSON.parse(JSON.stringify(S.pc)); }
S.shown = snap();
function resetDoc() { clearTimeout(S.timers.runme); clearTimeout(S.timers.run); clearInterval(S.timers.tick); S.doc = newDoc(); }
function setScen(k) { S.form = null; S.ui.declined = null; clearTimeout(S.timers.runme); S.ui.runFail = null; S.ui.fbOpen = {}; S.ui.ask = null; S.ui.uac = null; S.ui.busy = null; if (S.ui.dlg && S.dlg) S.dlg.stack = ['overview']; S.scen = k; S.pc = { ...BASE, ...SCEN[k].pc }; S.shown = snap(); resetDoc(); S._guideKey = null; }

/* ===== derived product status (this PC) ===== */
function cardsOf(p) {
  const last = hm(now() - 90 * 1000);
  const rec = p.host === 'none' ? { tone: 'off', word: 'Not placed', note: 'No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.', trouble: true }
    : p.host !== 'running' ? { tone: 'bad', word: 'Stopped', note: 'Recording is stopped. Nothing was deleted.', trouble: true }
    : p.settings === 'invalid' ? { tone: 'bad', word: 'Needs you', note: 'The settings file is not valid.', trouble: true }
    : p.folder === 'missing' ? { tone: 'bad', word: 'Needs you', note: 'The recordings folder does not exist.', trouble: true }
    : { tone: 'good', word: 'Recording', note: 'Every 15 s. Last read ' + last + '.' };
  let sql;
  if (p.sqlSvc === 'none' && !p.sqlWanted) sql = { tone: 'off', word: 'Off', note: 'Optional. You have not turned this on.', off: true };
  else if (p.sqlSvc === 'none') sql = { tone: 'bad', word: 'Needs you', note: 'The SQL service is not set up on this PC yet.', trouble: true };
  else if (p.sqlSvc === 'stopped') sql = { tone: 'bad', word: 'Off', note: 'The SQL service is set up and stopped. Turn it on to start collecting.', trouble: true };
  else if (!p.grant) sql = { tone: 'bad', word: 'Refused', note: "The recorder's Windows login was refused by SQL Server.", trouble: true };
  else sql = { tone: 'good', word: 'Recording', note: 'Last sample ' + last + '.' };
  const none = p.host === 'none';
  const cards = [
    { id: 'recorder', title: 'Recorder', ...rec },
    { id: 'sql', title: 'SQL Server', ...sql },
    { id: 'redis', title: 'Redis', tone: 'good', word: 'Recording', note: 'Reads the basic health numbers.' },
    { id: 'mongo', title: 'MongoDB', tone: 'good', word: 'Recording', note: 'Reads the basic health numbers.' },
    { id: 'disk', title: 'Disk space', tone: none ? 'off' : 'good', word: none ? 'Not read' : 'All fine', note: none ? 'Nothing was read yet.' : '62% free. Recording stops below 10% free.' },
    { id: 'gaps', title: 'Gaps', tone: 'off', word: none ? 'Not read' : 'Old gaps', note: none ? 'Nothing was read yet.' : '1 gap, longest 1.8 min.' },
    { id: 'files', title: 'Files', tone: none ? 'off' : 'good', word: none ? 'Not read' : 'All fine', note: none ? 'Nothing was read yet.' : '5 files, kept 14 days.' },
    { id: 'tz', title: 'Time zone', tone: 'good', word: 'All fine', note: 'GMT Standard Time' }
  ];
  const bad = cards.find(c => c.tone === 'bad' || c.trouble);
  let head;
  if (none) head = { tone: 'bad', text: 'Recording is stopped', sub: 'No Blackbox has been placed on this PC yet.' };
  else if (bad) head = { tone: 'bad', text: bad.id === 'recorder' ? (p.host !== 'running' ? 'Recording is stopped' : 'The recorder needs you') : bad.id === 'sql' ? 'SQL recording needs you' : 'Something needs you', sub: 'Last reading ' + (p.host !== 'running' ? hm(now() - 22 * 60 * 1000) : last) + '.' };
  else head = { tone: 'good', text: 'Nothing needs you now', sub: 'Last reading ' + last + '.' + (cards[1].off ? ' Not in use (optional): SQL Server.' : '') };
  return { cards, head, trouble: head.tone === 'bad' };
}
function pcTrouble() { return cardsOf(S.shown).trouble; }
function remoteCards(id) {
  const e = id === 'web-e';
  const unk = (t, n) => ({ id: t.toLowerCase(), title: t, tone: 'off', word: 'Not known from here', note: n });
  const cards = [
    { id: 'recorder', title: 'Recorder', tone: e ? 'bad' : 'good', word: e ? 'Unreachable' : 'Recording', note: e ? 'Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.' : 'Every 15 s. Last read ' + hm(now() - 3 * 60 * 1000) + '.' },
    unk('SQL Server', 'This Blackbox did not report SQL Server on its status page, so Unravis cannot tell if it is set up.'),
    unk('Redis', 'A Blackbox on another server does not report Redis. Unravis cannot tell if it is set up.'),
    unk('MongoDB', 'A Blackbox on another server does not report MongoDB. Unravis cannot tell if it is set up.'),
    { id: 'disk', title: 'Disk space', tone: e ? 'off' : 'good', word: e ? 'Not read' : 'All fine', note: e ? 'Nothing was read yet.' : '62% free.' },
    { id: 'gaps', title: 'Gaps', tone: 'off', word: e ? 'Not read' : 'None', note: e ? 'Nothing was read yet.' : 'No stretch of missing readings.' },
    { id: 'files', title: 'Files', tone: e ? 'off' : 'good', word: e ? 'Not read' : 'All fine', note: e ? 'Nothing was read yet.' : '5 files.' },
    { id: 'tz', title: 'Time zone', tone: 'good', word: 'All fine', note: 'GMT Standard Time' }];
  return { cards, head: e ? { tone: 'bad', text: 'Recording is stopped', sub: '' } : { tone: 'good', text: 'Nothing needs you now', sub: 'Last reading ' + hm(now() - 3 * 60 * 1000) + '.' }, trouble: e };
}

/* ===== doctor: run, finish, derive ===== */
const SPEED = { rate: 600, fast: 2200, slow: 11000, timeout: 15000, blocked: 1400, unreadable: 1400, old: 1200, unavailable: 800 };
const FAILS = {
  timeout: { say: 'The check did not finish in time.', next: 'Wait a minute and try again. If it keeps happening, let Unravis run the full check with Windows approval.', cmd: 'unravis-blackbox doctor' },
  blocked: { say: 'The Blackbox program on this PC could not be verified, so the check was not run.', next: 'Reinstall the Blackbox from the Blackbox screen.' },
  unreadable: { say: 'The check did not answer in a form this app understands.', next: 'Update the Blackbox on this PC from the Blackbox screen and try again.' },
  old: { say: 'The Blackbox on this PC is too old to run the check.', next: 'Update it from the Blackbox screen.' },
  unavailable: { say: 'The check is not available in this build.', next: 'Make sure unravis-blackbox is installed next to this program and try again.' },
  rate: { say: 'Too many tries in a minute.', next: 'Wait a minute and try again.' }
};
function startRun(from) {
  const d = S.doc;
  if (d.phase === 'running' || d.checking) return;
  d.runs = d.runs.filter(t => now() - t < 60000);
  if (d.runs.length >= 30) { if (from === 'auto') return; d.checking = false; d.phase = 'failed'; d.err = 'rate'; render(); return; }
  d.runs.push(now());
  d.err = null; d.startAt = Date.now(); d.note = '';
  clearTimeout(S.timers.run); clearInterval(S.timers.tick);
  if (d.res && d.phase === 'result') d.checking = true; else d.phase = 'running';
  if (from !== 'auto') S.timers.tick = setInterval(() => { if (S.doc.phase === 'running' || S.doc.checking) render(); else clearInterval(S.timers.tick); }, 700);
  const ms = from === 'auto' || from === 'runforme' ? 900 : (SPEED[S.opts.speed] || 2200);
  S.timers.run = setTimeout(() => finishRun(from), ms);
  render();
  if (from !== 'auto') { announce('Checking this PC.'); setTimeout(focusHead, 30); }
}
function finishRun(from) {
  const d = S.doc; clearInterval(S.timers.tick);
  if (d.phase !== 'running' && !d.checking) return;
  const sp = S.opts.speed;
  if (FAILS[sp] && from !== 'runforme') {
    d.checking = false;
    if (from === 'auto') { d.note = 'Could not re-check just now. This list is from the last check.'; render(); return; }
    d.phase = 'failed'; d.err = sp; render(); setTimeout(focusHead, 30); return;
  }
  const an = ingest(from);
  d.checking = false; d.phase = 'result';
  render();
  if (from === 'auto') { if (d.stepDone.length) announce('Done: ' + d.stepDone.join(', ') + '.'); }
  else { announce('Check finished. ' + verdictOf(an).title + '.'); setTimeout(focusHead, 30); }
}
/* One read-only pass. Administrator-only results from an approved full check are kept for the rows a normal pass cannot see. */
function ingest(from, elev) {
  const d = S.doc;
  let checks = evalChecks(S.pc, elev);
  if (elev) { d.adminKeep = {}; checks.forEach(c => { if (['sql-install-record', 'program-folder-rights', 'elevation'].includes(c.id)) d.adminKeep[c.id] = c; }); d.adminAt = now(); }
  else if (d.adminKeep) checks = checks.map(c => (c.state === 'skipped' && c.reason === 'needs-admin' && d.adminKeep[c.id]) ? d.adminKeep[c.id] : c);
  d.count = (d.count || 0) + 1;
  const res = { at: now(), checks, host: S.pc.hostName, n: d.count, elev: !!elev };
  const an = analyse(checks);
  res.sig = an.roots.map(r => r.id + '.' + r.reason).join('|');
  const prevAn = d.res ? analyse(d.res.checks) : null;
  const doneNow = prevAn ? prevAn.bad.filter(b => !an.bad.some(n => n.id === b.id)).map(b => TITLE[b.id]) : [];
  d.stepDone = doneNow;
  d.fixed = doneNow.length ? doneNow : (from === 'auto' ? d.fixed : []);
  if (from !== 'auto') { d.repeats = d.res && d.res.sig === res.sig && res.sig ? d.repeats + 1 : 0; if (d.repeats === 0) { d.copied = {}; d.ran = {}; d.out = {}; } }
  d.prev = d.res; d.res = res; d.sel = null; d.lastAt = Date.now();
  if (!an.roots.length && !an.warn.length) d.partial = null;
  S.shown = snap(); S.ui.sqlLine = null;
  return an;
}
function autoTick() {
  const d = S.doc;
  if (!S.opts.auto || !S.ui.dlg || !S.dlg || S.dlg.stack[S.dlg.stack.length - 1] !== 'doctor' || d.phase !== 'result' || d.checking || S.ui.uac || S.ui.busy || document.visibilityState === 'hidden') return;
  if (Date.now() - d.lastAt < S.opts.autoMs) return;
  const ae = document.activeElement;
  if (ae && ae.closest && ae.closest('.dlg') && /^(INPUT|TEXTAREA|SELECT)$/.test(ae.tagName)) return;
  startRun('auto');
}
function verdictOf(an) {
  if (an.roots.length) {
    const r = an.roots[0];
    const f = an.followers(r.id).map(c => TITLE[c.id]).concat(an.alsoOther.map(c => TITLE[c.id])).filter((v, i, a) => a.indexOf(v) === i);
    const sub = an.roots.length > 1 ? `${an.roots.length} things need fixing. Do them in this order.` : (f.length ? `This also stops: ${f.join(', ')}.` : '');
    return { tone: 'bad', title: HEAD[r.id + '.' + r.reason] || TITLE[r.id] + ' needs you', sub };
  }
  if (an.warn.length) return { tone: 'warn', title: 'The recorder is working. One thing to know.', sub: an.admin.length ? `${an.admin.length} checks could not run without administrator rights.` : '' };
  const sk = an.admin.length;
  return { tone: 'good', title: sk ? 'No problems found in what could be checked' : 'Nothing wrong found on this PC', sub: `${an.fine.length} checks fine.` + (sk ? ` ${sk} could not run without administrator rights.` : '') };
}

/* ===== steps ===== */
function parseStep(s) {
  let m;
  if ((m = s.match(/^Run as administrator: (.+)$/))) return cmdStep(m[1], 'admin');
  if (/SQL Server Management Studio/.test(s)) return { kind: 'ssms', title: 'Run the grant in SQL Server Management Studio' };
  if (/^unravis-blackbox (doctor)\b/.test(s)) return null;
  if (/^unravis-blackbox (status|sql-status)/.test(s)) return cmdStep(s, 'ps');
  if (/^No action is required/.test(s)) return null;
  if (/^Run this command from an elevated/.test(s)) return null;
  const mm = s.replace(/\.$/, '').match(/^(.+?)(?: \((.+)\))?(?:, or (.+))?$/); return { kind: 'manual', title: mm[1], detail: [mm[2] && !/Configuration Manager/.test(s) ? 'Look in ' + mm[2] + '.' : '', mm[3] ? 'Or ' + mm[3] + '.' : ''].filter(Boolean).join(' '), where: /Configuration Manager/.test(s) ? 'cm' : '', see: /Configuration Manager/.test(s) ? 'In SQL Server Configuration Manager open SQL Server Network Configuration, then Protocols, then TCP/IP, then Properties, then the IP Addresses tab. The number next to TCP Port is the port. Not sure? Ask whoever runs SQL Server.' : '', done: /Configuration Manager/.test(s) ? 'You have a number, such as 1433 or 1655.' : '' };
}
function cmdStep(c, who) {
  const base = c.replace(/ <.+>$/, '');
  const info = CMD[base] || { t: 'Run this command', see: '' };
  return { kind: 'cmd', title: info.t, cmd: base, where: info.approval === false ? 'ps' : who, info };
}
const WHERE = { admin: 'Windows PowerShell, Run as administrator', ps: 'Windows PowerShell', ssms: 'SQL Server Management Studio, on the SQL Server', cm: 'SQL Server Configuration Manager' };
function stepsFor(check) { const out = []; for (const f of check.fix) { const s = parseStep(f); if (s) out.push(s); } return out; }

/* ===== doctor views ===== */
function viewDoctor() {
  const d = S.doc;
  if (d.phase === 'running') return runningView();
  if (d.phase === 'failed') return failedView();
  if (d.phase === 'result') return resultView();
  return '<div class="doc"><p class="note">Starting the check\u2026</p></div>';
}
function runningView() {
  const ms = Date.now() - S.doc.startAt, el = Math.floor(ms / 1000);
  return `<div class="doc">
   <div class="headline"><span class="big-ico">${ic('rec', 32)}</span><div class="hl-txt"><h3 id="dt" tabindex="-1">Checking this PC</h3><p role="status">Asking the recorder program on ${esc(S.pc.hostName)}. Usually a few seconds, at most 15. ${el >= 8 ? '<b>Taking longer than usual.</b>' : ''}</p></div><span class="tiny">${el} s</span></div>
   <div class="bar ind" aria-hidden="true"><i></i></div>
   <p class="note">Looking at: ${ORDER.map(id => TITLE[id].toLowerCase()).join(', ')}.</p>
   <p class="note">Reading only. Nothing on this PC is changed. If you go back, the check just stops.</p></div>`;
}
function failedView() {
  const e = FAILS[S.doc.err] || FAILS.unreadable;
  return `<div class="doc"><div class="headline warn"><span class="big-ico">${ic('warn', 32)}</span><div class="hl-txt"><h3 id="dt" tabindex="-1">The check could not be done</h3><p>${esc(e.say)} This is about the check, not about your recorder.</p></div></div>
   <div class="step" style="padding-left:16px"><div class="step-t"><b>${esc(e.next)}</b></div>
   ${e.cmd ? runBlock('fail-cmd', e.cmd, CMD[e.cmd], true, { label: 'Run the full check with approval' }) : ''}
   <div class="runme"><button class="primary-button" data-act="check" data-key="retry">Try again</button>${['blocked', 'old', 'unreadable'].includes(S.doc.err) ? '<button class="secondary-button" data-act="goto" data-to="recorder" data-key="torec">Open the recorder card</button>' : ''}</div></div>
   <p class="note">Nothing was checked, so nothing here says your recorder is fine or broken.</p>${S.doc.err === 'rate' && S.doc.res && analyse(S.doc.res.checks).roots.length ? `<div class="next-h"><h4>Your steps from the last check</h4></div>${(a2 => SQLIDS.includes(a2.roots[0].id) ? sqlPlanHtml(a2).html : stepsHtml(a2.roots[0]))(analyse(S.doc.res.checks))}` : ''}</div>`;
}
function cmdBox(key, text) {
  const done = S.doc.copied[key];
  return `<div class="cmd"><code>${esc(text)}</code><button class="cp" data-act="copy" data-k="${key}" data-key="cp-${key}" data-done="${done ? 'true' : 'false'}" aria-label="Copy command: ${esc(text)}">${done ? 'Copied' : 'Copy'}</button></div>${S.doc.sel === key ? `<p class="note">Select the text below and copy it by hand.</p><textarea class="script" id="selbox" readonly rows="2" data-key="selbox">${esc(copyPayload(key))}</textarea>` : ''}`;
}
function copyPayload(key) {
  if (key === 'note' || key === 'note2') return remoteNote(S.dlg.item);
  if (key === 'sqlnote') return 'Hello,\n\nPlease run this script on the SQL Server as an administrator (in SQL Server Management Studio). It lets the Unravis Blackbox recorder read SQL Server activity. It only grants read rights and is safe to run twice. It changes no data.\n\n' + SQL_GRANT + '\n\nThank you.';
  if (key.startsWith('grant')) return SQL_GRANT;
  const hit = S.doc.cmds[key];
  return hit ? hit.cmd : key;
}
/* The collapsed fallback. The command is only ever shown here, never as the main path. */
function fallbackHtml(key, cmd, who, info, force) {
  const open = !!(S.ui.fbOpen[key] || force || S.doc.sel === key);
  return `<details class="fallback" ${open ? 'open' : ''}><summary data-act="fb" data-k="${key}" data-key="fb-${key}">Can't run it here? Copy the command</summary><div class="fb-in">${who === 'admin' ? `<p class="see"><span class="where">${ic('shield', 13)}${WHERE.admin}</span> Right-click the Start button, then choose Windows PowerShell (Admin) or Terminal (Admin). Windows asks you to approve it.</p>` : ''}${cmdBox(key, cmd)}${info && info.see ? `<p class="see"><b>When it worked:</b> ${esc(info.see)} Unravis checks by itself, so you do not need to press anything.</p>` : ''}</div></details>`;
}
function stepsHtml(root, isCurrent = true) { return renderSteps(stepsFor(root), root.id, isCurrent, null); }
function renderSteps(list, rid, isCurrent, done) {
  const total = list.length;
  let cur = done ? list.findIndex((s, i) => !done[i] && !s.unknown) : list.findIndex((s, i) => !S.doc.copied[rid + i] && !S.doc.copied['grant-' + rid + i] && !S.doc.ran[rid + '|' + s.cmd]);
  if (cur < 0) cur = done ? total : total - 1;
  let h = '<ol class="steps">';
  list.forEach((s, i) => {
    const key = rid + i;
    if (done && done[i]) { h += `<li class="step is-done"><span class="n ok" aria-hidden="true">\u2713</span><div class="step-t"><b>${esc(s.doneText || s.title)}</b><span class="tiny">Done. The check saw it.</span></div></li>`; return; }
    const later = i > cur && isCurrent, isCur = (i === cur || (!!done && !!s.unknown)) && isCurrent;
    let body = '';
    if (s.kind === 'cmd' || s.kind === 'port') {
      body = `<div class="step-t"><b>${esc(s.title)}</b></div>`;
      if (!isCur) body += S.doc.out[key] ? `<div class="inline-ok" role="status"><b>Done.</b><pre class="outp">${esc(S.doc.out[key])}</pre></div>` : `<p class="see">${esc(s.info.does || '')}</p>`;
      else if (s.kind === 'port') body += portBox(key, s);
      else body += runBlock(key, s.cmd, s.info, s.where === 'admin', { ranKey: rid + '|' + s.cmd });
    } else if (s.kind === 'ssms') {
      S.doc.cmds['grant-' + key] = { cmd: SQL_GRANT, ph: '' };
      const dc = S.doc.copied['grant-' + key];
      body = `<div class="step-t"><b>${esc(s.title)}</b><span class="where">${ic('rec', 13)}${esc(WHERE.ssms)}</span></div>
        ${isCur ? '<p class="see">This step is for whoever looks after your SQL Server (your IT person). It lets the recorder read SQL performance numbers. Until it is done, SQL is not recorded; everything else is.</p>' : ''}${s.refused ? '<div class="inline-error" role="alert">SQL Server still refuses the recorder. Run the grant again, or ask your SQL administrator.</div>' : ''}
        <p class="see">Open a new query window on the SQL Server, paste the script, run it.</p>
        <div class="cmd"><code style="white-space:pre-wrap;font-size:12px">${esc(SQL_GRANT.split('\n').filter(l => !l.startsWith('--')).join('\n'))}</code><button class="cp" data-act="copy" data-k="grant-${key}" data-key="cp-grant-${key}" data-done="${dc ? 'true' : 'false'}" aria-label="Copy the grant script">${dc ? 'Copied' : 'Copy'}</button></div>
        ${S.doc.sel === 'grant-' + key ? `<p class="note">Select the text below and copy it by hand.</p><textarea class="script" id="selbox" readonly rows="6" data-key="selbox">${esc(SQL_GRANT)}</textarea>` : ''}`;
      if (isCur) body += `<p class="see"><b>When it worked:</b> SSMS says Commands completed successfully. It is safe to run twice. Your data is not changed.</p>
        <p class="see"><b>Unravis cannot run this one for you.</b> The Blackbox only prints it and never signs in to SQL Server as an administrator. A SQL administrator runs it, or you do in SSMS. <button class="link" data-act="copy" data-k="sqlnote" data-key="cp-sqlnote">${S.doc.copied.sqlnote ? 'Copied the note' : 'Copy a note for the SQL administrator'}</button></p>
        ${s.acked ? '<p class="see"><b>You marked this as done.</b> The check cannot confirm it until SQL is on. It will tell you then if SQL still refuses. <button class="link" data-act="unack-grant" data-key="unack">Undo</button></p>' : (s.unknown ? '<div class="btnrow"><button class="secondary-button" data-act="ack-grant" data-key="ackgrant">I ran it. Go on to the next step</button><span class="tiny">The check cannot see the grant until SQL is on (the next step confirms it).</span></div>' : '')}
        <p class="see">Rather use a SQL Server login of your own? <button class="link" data-act="goto" data-to="sqlform" data-key="tosqlform2">Change the sign-in</button></p>`;
    } else {
      body = `<div class="step-t"><b>${esc(s.title)}</b>${s.where ? `<span class="where">${esc(WHERE[s.where])}</span>` : ''}</div>${s.detail ? `<p class="see">${esc(s.detail)}</p>` : ''}${isCur && s.see ? `<p class="see">${esc(s.see)}</p><p class="see"><b>When it worked:</b> ${esc(s.done)}</p>` : ''}`;
    }
    h += `<li class="step ${later ? 'later' : ''}"><span class="n" aria-hidden="true">${i + 1}</span>${later ? `<p class="tiny">Step ${i + 1}. Do this after step ${i}.</p>` : ''}${body}</li>`;
  });
  return h + '</ol>';
}
function portBox(key, s) {
  const d = S.doc, found = S.opts.portUnread ? null : PORT_FOUND;
  const val = d.portEdit ? d.port : (found ? String(found) : '');
  const ok = /^\d{1,5}$/.test(val) && +val >= 1 && +val <= 65535;
  const isFound = found && val === String(found);
  const label = isFound ? `Found ${found} (read from this PC)` : (found ? `Port to use (Unravis found ${found} on this PC)` : 'SQL Server port');
  const side = found ? (isFound ? '<button class="link" data-act="port-edit" data-key="portedit">Use a different port</button>' : `<button class="link" data-act="port-found" data-key="portfound">Use the one found (${found})</button>`) : '';
  const msg = (!found ? '<p class="see">Unravis could not read the port from this PC, so type it. It is the TCP port number of your SQL Server, such as 1433 or 1655. Not sure? Ask whoever runs SQL Server.</p>' : '') + (val && !ok ? '<p class="see" role="status">A port is a number from 1 to 65535.</p>' : '');
  return `<div class="portbox"><label for="portin">${esc(label)}</label><div class="portrow"><input id="portin" inputmode="numeric" maxlength="5" autocomplete="off" value="${esc(val)}" aria-describedby="portmsg">${side}</div><div id="portmsg">${msg}</div></div>${runBlock(key, s.cmd + ' ' + val, s.info, true, { disabled: !ok, why: 'Type a port from 1 to 65535 first.', ranKey: 'port' })}`;
}
/* One consent-run block for any command: button, honest states, collapsed copy fallback. */
function runBlock(key, cmd, info, approval, o) {
  o = o || {}; info = info || {};
  const mode = S.opts.runMode, f = S.ui.runFail && S.ui.runFail.key === key ? S.ui.runFail.kind : null;
  S.doc.cmds[key] = { cmd, approval, ranKey: o.ranKey || key, recheck: !info.noRecheck };
  const who = approval ? 'admin' : 'ps', btnTxt = o.label || (approval ? 'Ask Windows, then run it' : 'Run it');
  const go = (t, k) => `<button class="${k || 'primary-button'}" data-act="ask-go" data-k="${key}" data-key="run-${key}" ${o.disabled ? `disabled title="${esc(o.why || '')}"` : ''}>${t}</button>`;
  const fb = '<span class="tiny">Or open the copy option below.</span>';
  const out = S.doc.out[key] ? `<div class="inline-ok" role="status"><pre class="outp">${esc(S.doc.out[key])}</pre></div>` : '';
  let body, force = false;
  if (approval && mode === 'noadmin') { force = true; body = '<div class="inline-error" role="alert">Windows cannot ask for approval here. This account is not an administrator, so Unravis cannot make this change. Nothing changed.<div class="btnrow" style="margin-top:8px"><span class="tiny">Ask an administrator to sign in, or give them the command below.</span></div></div>'; }
  else if (S.ui.busy === key) body = `<p class="say" role="status">${approval ? 'Windows approved. ' : ''}Running the command...</p>`;
  else if (f === 'refused') { force = true; body = `<div class="inline-error" role="alert">Windows ran it, but the change was refused (for example by security software). Nothing changed.<div class="btnrow" style="margin-top:8px">${go('Try again', 'quiet-button')}${fb}</div></div>`; }
  else if (f === 'timeout') { force = true; body = `<div class="inline-error" role="alert">Windows approved it, but the command did not finish in 30 seconds. It may or may not have changed something. Check now to find out.<div class="btnrow" style="margin-top:8px"><button class="primary-button" data-act="check" data-key="chk-${key}">Check now</button>${go('Try again', 'quiet-button')}</div></div>`; }
  else if (S.ui.declined === key) body = `<div class="inline-error" role="alert">You did not approve it, so nothing ran and nothing changed.<div class="btnrow" style="margin-top:8px">${go('Ask again', 'quiet-button')}${fb}</div></div>`;
  else body = `<div class="consent"><p>${approval ? 'Unravis will ask Windows for your approval, then do this for you and check the result by itself. ' : 'Unravis runs this for you and shows what it says. '}${esc(info.does || '')}</p><div class="runme">${go(btnTxt)}</div></div>`;
  return body + out + fallbackHtml(key, cmd, who, info, force);
}
function sqlSteps(an) {
  const d = S.doc, by = an.by, svc = by['sql-service'], rd = by['sql-reader'], pt = by['sql-port'];
  if (!svc) return null;
  const seen = d.sqlSeen, out = [];
  const add = (id, relevant, done, step) => { if (relevant || seen[id]) { if (relevant) seen[id] = true; out.push({ step, done }); } };
  const notInst = svc.state === 'fail' && svc.reason === 'not-installed';
  add('port', pt.state === 'fail', pt.state === 'ok', { ...cmdStep('unravis-blackbox config set probe.port', 'admin'), kind: 'port', doneText: 'The recorder knows the SQL Server port' });
  add('install', notInst, svc.reason !== 'not-installed', { ...cmdStep('unravis-blackbox install-sql', 'admin'), doneText: 'The SQL recording service is added' });
  if (rd.state === 'fail' && d.grantAck) { d.grantAck = false; d.grantRefused = true; }
  if (rd.state === 'ok') d.grantRefused = false;
  add('grant', svc.state === 'fail' || rd.state === 'fail', rd.state === 'ok', { kind: 'ssms', title: 'Run the grant in SQL Server Management Studio', unknown: rd.state !== 'fail' && rd.state !== 'ok', acked: !!d.grantAck, refused: !!d.grantRefused && rd.state === 'fail', doneText: 'SQL Server accepts the recorder' });
  add('enable', svc.state === 'fail', svc.state === 'ok', { ...cmdStep('unravis-blackbox enable-sql', 'admin'), doneText: 'SQL recording is on' });
  return { list: out.map(o => o.step), done: out.map(o => o.done) };
}
function sqlPlanHtml(an) {
  const p = sqlSteps(an); if (!p || !p.list.length) return { html: '', n: 0, left: 0 };
  return { html: renderSteps(p.list, 'sql', true, p.done), n: p.list.length, left: p.done.filter(x => !x).length };
}
function adminBlock(an) {
  const n = an.admin.length, names = an.admin.map(c => TITLE[c.id]).join(' and ');
  const head = `<div class="bundle"><b>${n} check${n === 1 ? ' was' : 's were'} skipped: ${esc(names)}. A skipped check is not a pass.</b>`;
  return head + runBlock('fullcheck', 'unravis-blackbox doctor', CMD['unravis-blackbox doctor'], true, { label: 'Run the full check with approval' }) + '</div>';
}
function rowText(c) {
  if (c.reason === 'needs-admin') return 'Needs administrator rights, so it was not checked.';
  if (c.reason === 'not-configured') return 'Not set up. Optional.';
  return c.say;
}
function resultView() {
  const d = S.doc, res = d.res, an = analyse(res.checks), v = verdictOf(an);
  const age = now() - res.at, stale = age > 10 * 60 * 1000, mins = Math.max(0, Math.round(age / 60000));
  const hasProblems = an.roots.length > 0;
  if (hasProblems) d.everBad = true;
  const success = !hasProblems && !an.warn.length && !!d.everBad;
  const fixedLine = d.fixed.length ? `<span>${ic('good', 14)} Done since the last check: <b>${esc(d.fixed.join(', '))}</b></span>` : '';
  const title = success ? (an.admin.length ? 'Fixed. Everything that could be checked is fine' : 'Fixed. Nothing wrong found on this PC') : v.title;
  const sub = success ? v.sub : (d.repeats === 1 && hasProblems ? 'Nothing changed since the last check. If a command reported an error, that is the cause.' : d.repeats >= 2 && hasProblems ? 'Still the same after three checks. That happens. Checking again changes nothing on your PC.' : v.sub);
  const sqlGo = (d.from === 'sqlsetup' || d.from === 'sqlform');
  const el = Math.floor((Date.now() - d.startAt) / 1000);
  let h = `<div class="doc"><div class="headline ${v.tone}"><span class="big-ico">${ic(v.tone === 'good' ? 'good' : v.tone === 'warn' ? 'warn' : 'bad', 32)}</span>
    <div class="hl-txt"><h3 id="dt" tabindex="-1">${esc(title)}</h3>${sub ? `<p>${esc(sub)}</p>` : ''}</div>
    <div class="hl-act">${success ? `<button class="primary-button" style="min-height:40px;font-size:14px" data-act="${sqlGo ? 'continue-sql' : 'done'}" data-key="finish">${sqlGo ? 'Continue with Collect SQL data' : 'Done'}</button><button class="btn" data-act="check" data-key="recheck">Check now</button>` : `<button class="btn strong" data-act="check" data-key="recheck">Check now</button>`}</div></div>`;
  h += `<div class="doc-meta"><span>${age < 60000 ? 'Checked just now' : 'Checked'} <b>${hm(res.at)}</b> on <b>${esc(res.host)}</b> (this PC)${res.n > 1 ? ` \u00b7 check ${res.n}` : ''}</span>${fixedLine}${d.checking ? `<span class="chk" role="status"><span class="spin"></span>Checking${el >= 8 ? ', taking longer than usual' : ''}...</span>` : (S.opts.auto && !stale ? '<span class="tiny">Re-checks by itself every 10 s while this is open.</span>' : '')}${d.note ? `<span class="tiny">${esc(d.note)}</span>` : ''}</div>`;
  if (d.partial && hasProblems) h += `<div class="stale" role="status">${ic('warn', 16)}<span><b>${esc(d.partial)}</b> ran and made its change, but the check still finds a problem. Nothing was undone. The steps below are updated.</span></div>`;
  if (stale) h += `<div class="stale" role="status">${ic('warn', 16)}<span>This result is ${mins} minutes old. The PC may have changed.</span><button class="btn" data-act="check" data-key="recheck2">Check now</button></div>`;
  const sqlActive = an.bad.some(c => SQLIDS.includes(c.id));
  const roots = an.roots.filter(r => !SQLIDS.includes(r.id));
  if (hasProblems) {
    const plan = sqlActive ? sqlPlanHtml(an) : null;
    const planLead = plan && plan.n ? `<div class="next-h"><h4>${roots.length ? 'Then' : 'Do this next'}: SQL recording</h4><span class="tiny">${plan.left} of ${plan.n} left. This list ticks itself when the check sees a step done.</span></div>${plan.html}` : '';
    const nextSub = 'Unravis does each step for you after Windows approves it, then checks the result by itself.';
    const hint = '';
    if (roots.length) h += `<div><div class="next-h"><h4>Do this next</h4><span class="tiny">${nextSub}</span></div>${hint}${stepsHtml(roots[0])}</div>`;
    else if (plan && plan.n) h += `<div><div class="next-h"><h4>Do this next: SQL recording</h4><span class="tiny">${plan.left} of ${plan.n} left. This list ticks itself when the check sees a step done.</span></div><p class="see" style="margin:0 0 4px">${nextSub}</p>${hint}${plan.html}</div>`;
    if (roots.length) { for (const r2 of roots.slice(1)) h += `<details class="fold" style="border:1px solid var(--line)"><summary>Then: ${esc(HEAD[r2.id + '.' + r2.reason] || TITLE[r2.id])}<span class="count">${stepsFor(r2).length} step${stepsFor(r2).length === 1 ? '' : 's'}</span></summary><div style="padding:0 14px 14px">${stepsHtml(r2, false)}</div></details>`; if (planLead) h += `<details class="fold" style="border:1px solid var(--line)"><summary>Then: SQL recording<span class="count">${plan.left} to do</span></summary><div style="padding:0 14px 14px">${plan.html}</div></details>`; }
    if (d.repeats >= 2) h += `<div class="bundle"><b>Still stuck? Send the recorder's own notes to support.</b><span class="tiny">This saves what the recorder recorded in the last 2 hours into one zip. It changes nothing.</span></div>`.replace('</div>', runBlock('bundle', 'unravis-blackbox bundle --since 2h', CMD['unravis-blackbox bundle --since 2h'], true, { label: 'Ask Windows, then save the bundle' }) + '<span class="tiny">If a server admin runs this PC, send them the saved zip.</span></div>');
  }
  for (const w of an.warn) h += `<div class="headline warn" style="min-height:0"><span class="big-ico">${ic('warn', 28)}</span><div class="hl-txt"><h3 style="font-size:16px">${esc(TITLE[w.id])}: a warning, not a problem</h3><p style="font-size:14px;color:var(--text)">${esc(w.say)}.</p><p>You do not have to do anything. The recorder works and nothing is blocked.</p></div></div>`;
  if (!hasProblems && an.admin.length) h += adminBlock(an);
  h += '<div class="folds">';
  if (an.admin.length || an.other.length) {
    h += `<details class="fold"><summary>${ic('off', 16)}Could not check<span class="count">${an.admin.length + an.other.length}</span></summary><ul class="rows">${an.admin.concat(an.other).map(c => `<li><b>${TITLE[c.id]}</b><span>${esc(rowText(c))}</span></li>`).join('')}${hasProblems && an.admin.length ? `<li class="blk">${adminBlock(an)}</li>` : ''}</ul></details>`;
  }
  const opt = [...new Set(an.optional.map(c => c.id.startsWith('sql') ? 'SQL Server' : TITLE[c.id]))];
  if (opt.length) h += `<details class="fold"><summary>${ic('off', 16)}Not in use, optional<span class="count">${opt.length}</span></summary><ul class="rows">${opt.map(n => `<li><b>${n}</b><span>Not set up. Nothing is broken.</span></li>`).join('')}</ul></details>`;
  h += `<details class="fold"><summary>${ic('good', 16)}Fine<span class="count">${an.fine.length}</span></summary><ul class="rows">${an.fine.map(c => `<li><b>${TITLE[c.id]}</b><span>Fine${d.adminKeep && d.adminKeep[c.id] ? '. Checked as administrator.' : ''}</span></li>`).join('')}</ul></details></div>`;
  h += `<div class="foot-note"><button class="help" data-act="help" data-k="cover" aria-expanded="${!!S.ui.helpOpen.cover}" aria-label="What this check does not cover">?</button><span>This check reads ${esc(res.host)} only. It cannot see other servers.</span></div>${S.ui.helpOpen.cover ? '<p class="helpnote">Not covered: other servers, whether SQL Server itself is healthy, and anything that needs administrator rights unless you approve the full check. It reads and never changes.</p>' : ''}`;
  return h + '</div>';
}
function remoteNote(id) {
  const e = id === 'web-e';
  return `Hello,\n\nUnravis cannot ${e ? 'reach' : 'check'} the Blackbox recorder on ${id}${e ? ' (http://web-e:7788). Nothing answered.' : '.'}\nCould you check it on the server, please?\n\n${e ? '1. Make sure the server is on and the Windows firewall lets port 7788 through.\n2. ' : '1. '}Open Windows PowerShell with "Run as administrator" on ${id}.\n${e ? '3. ' : '2. '}Run this command. It only reads and changes nothing:\n\n    unravis-blackbox doctor\n\nIt lists what is wrong and the exact steps to fix it. If it says the recorder is stopped, the fix it prints is:\n\n    unravis-blackbox start\n\nPlease send me what it printed. Thank you.`;
}
function remoteView() {
  const id = S.dlg.item, e = id === 'web-e';
  return `<div class="detail"><h3 class="dt" id="dt" tabindex="-1">The check has to run on ${esc(id)}</h3>
   <p>Unravis can only check the PC it runs on. ${esc(id)} is another server, so a person there has to run it.</p>
   ${e ? '<div class="kv"><span>Unravis can see from here</span><span>Nothing answered at http://web-e:7788</span></div>' : ''}
   <div class="step" style="padding-left:16px"><div class="step-t"><b>Send this note to the server admin</b></div><p class="see">It says what is wrong in plain words, the exact command, and where to paste it.</p>
   <div class="runme"><button class="primary-button" data-act="copy" data-k="note" data-key="cp-note">${S.doc.copied.note ? 'Copied' : 'Copy a note for the server admin'}</button><span class="tiny" role="status">${S.doc.copied.note ? 'Copied. Send the note above to the server admin.' : ''}</span></div>
   <pre class="note-box" id="notebox">${esc(remoteNote(id))}</pre>
   ${S.doc.sel === 'note' ? '<p class="note">Select the note above and copy it by hand.</p>' : ''}</div>
   <p class="note">Nothing here changes ${esc(id)}. Unravis never writes to another server.</p></div>`;
}

/* ===== dialog ===== */
function dlgView() {
  const st = S.dlg.stack, view = st[st.length - 1], rem = S.dlg.item !== 'web-a';
  const P = rem ? remoteCards(S.dlg.item) : cardsOf(S.shown);
  const title = S.dlg.item;
  const tag = rem ? '<span class="tag">Another server</span><span class="chip">View only</span>' : '<span class="tag">This PC</span>';
  let body = '', foot = '';
  const back = `<button class="secondary-button" data-act="back" data-key="back">Back</button>`;
  const close = `<button class="secondary-button" data-act="close-dlg" data-key="close">Close</button>`;
  if (view === 'overview') {
    const last = S.doc.res && !rem ? ` Last check ${hm(S.doc.res.at)}.` : '';
    const btns = `<button class="btn" data-act="toast" data-msg="Charts are not part of this prototype." ${P.trouble && !(rem && false) ? 'disabled' : ''}>${ic('chart')}Open charts</button>${P.trouble ? `<button class="btn strong" data-act="doctor" data-from="status" data-key="whybtn">Find out why</button>` : ''}`;
    body = `<div class="headline ${P.head.tone}"><span class="big-ico">${ic(P.head.tone === 'good' ? 'good' : 'bad', 32)}</span><div class="hl-txt"><h3 id="dt" tabindex="-1">${esc(P.head.text)}</h3><p role="status">${esc(P.head.sub)}${esc(P.trouble ? last : '')}</p></div><div class="hl-act">${btns}</div></div>
     <ul class="grid">${P.cards.map(c => `<li><button class="acard ${c.tone === 'bad' ? 'bad' : c.tone === 'warn' ? 'warn' : ''} ${c.off ? 'off' : ''}" data-act="card" data-id="${c.id}" data-key="card-${c.id}"><span class="card-top"><span>${c.title}</span><span class="chev">${ic('chev')}</span></span>${chip(c.tone, c.word, true)}<span class="card-line">${esc(c.note)}</span></button></li>`).join('')}</ul>`;
    foot = `${close}<span class="sp">${rem ? `<button class="secondary-button" data-act="copy" data-k="note" data-key="cp-note2">${S.doc.copied.note ? 'Copied' : 'Copy a note for the server admin'}</button>` : (!P.trouble ? `<button class="secondary-button" data-act="doctor" data-from="deliberate" data-key="checkpc">Check this PC</button>` : '')}</span>`;
  } else if (view === 'doctor') {
    body = viewDoctor();
    foot = `${back}<span class="sp"><span class="tiny">${S.doc.phase === 'running' ? 'Going back stops the check.' : ''}</span></span>`;
  } else if (view === 'remote') {
    body = remoteView(); foot = back;
  } else if (view === 'sql') {
    const c = P.cards[1];
    const say = c.off ? 'SQL Server is on this PC. Recording it is optional and you have not turned it on. Nothing is broken.' : c.note;
    body = `<div class="detail"><h3 class="dt" id="dt" tabindex="-1">SQL Server ${chip(c.tone, c.word)}</h3><p>${esc(say)}</p><div class="kv"><span>State</span><span>${esc(c.word)}</span></div>${c.trouble ? `<p><button class="link" data-act="doctor" data-from="sql" data-key="whysql">Not sure why? Check this PC</button></p>` : ''}</div>`;
    foot = `${back}<span class="sp"><button class="secondary-button" data-act="goto" data-to="sqlsetup" data-key="setup">Set up SQL recording</button></span>`;
  } else if (view === 'sqlform') {
    body = sqlFormView(); foot = `${back}<span class="sp"><button class="secondary-button" data-act="formgo" data-k="test" data-key="ftest" ${(S.form || {}).busy ? 'disabled' : ''}>${(S.form || {}).busy === 'test' ? 'Checking...' : 'Test only'}</button> <button class="primary-button" data-act="formgo" data-k="save" data-key="fsave" ${(S.form || {}).busy ? 'disabled' : ''}>${(S.form || {}).busy === 'save' ? 'Checking...' : 'Save and check'}</button></span>`;
  } else if (view === 'sqlsetup') {
    body = sqlSetupView(); foot = `${back}<span class="sp"><button class="secondary-button" data-act="done-sql" data-key="donesql">Done</button></span>`;
  } else if (view === 'recorder') {
    const c = P.cards[0];
    const rows = rem ? [['State', c.word], ['Reached by', 'http://web-e:7788']] : [['State', c.word], ['Reached by', 'Address and port: http://127.0.0.1:7788'], ['Samples every', 'Recording every 15 seconds']];
    const stopped = !rem && S.shown.host !== 'running';
    body = `<div class="detail"><h3 class="dt" id="dt" tabindex="-1">Recorder ${chip(c.tone, c.word)}</h3><p>${esc(c.note)}</p>${rows.map(r => `<div class="kv"><span>${r[0]}</span><span>${esc(r[1])}</span></div>`).join('')}
      ${stopped && S.shown.host !== 'none' ? `<p class="note">Windows asks for administrator approval for service changes. Choosing No changes nothing.</p><div class="btnrow"><button class="secondary-button" data-act="toast" data-msg="Start recording is the existing button. It is not part of this prototype.">Start recording</button><button class="link" data-act="doctor" data-from="status" data-key="whyrec">Not sure why it stopped? Check this PC</button></div>` : ''}</div>`;
    foot = back;
  } else if (view === 'installed') {
    body = `<div class="headline good"><span class="big-ico">${ic('good', 32)}</span><div class="hl-txt"><h3 id="dt" tabindex="-1">The Blackbox is installed on this PC</h3><p>Recording starts within about 15 seconds.</p></div></div><div class="detail"><p class="note">Want to be sure everything is in place?</p><div class="btnrow"><button class="secondary-button" data-act="doctor" data-from="installed" data-key="checkpc">Check this PC</button></div></div>`;
    foot = close;
  } else {
    const c = P.cards.find(x => x.id === S.dlg.card) || P.cards[4];
    body = `<div class="detail"><h3 class="dt" id="dt" tabindex="-1">${esc(c.title)} ${chip(c.tone, c.word)}</h3><p>${esc(c.note)}</p><div class="kv"><span>State</span><span>${esc(c.word)}</span></div></div>`;
    foot = back;
  }
  return `<div class="scrim s2"></div><div class="dlg" role="dialog" aria-modal="true" aria-labelledby="dlgt"><div class="dlg-head"><h2 id="dlgt">${esc(title)}</h2>${tag}<button class="xbtn" data-act="close-dlg" aria-label="Close" data-key="x">\u00d7</button></div><div class="dlg-body" id="dbody">${body}</div><div class="dlg-foot">${foot}</div></div>`;
}

/* ===== the whole-connection form (real labels from blackboxConnectionCopy.ts; behaviour simulated) ===== */
const FORM0 = () => ({ saved: 'new', server: '', auth: 'windows', encrypt: 'mandatory', trust: false, user: '', password: '', remember: false, database: '', name: '', show: false, keptPw: false, note: '', res: null, busy: false });
function sqlFormView() {
  const f = S.form || (S.form = FORM0());
  const fld = (id, label, inner, hint) => `<div class="fld"><label for="f-${id}">${label}</label>${inner}${hint ? `<span class="hint">${esc(hint)}</span>` : ''}</div>`;
  const opt = (v, t, cur) => `<option value="${v}" ${cur === v ? 'selected' : ''}>${esc(t)}</option>`;
  const txt = (id, val, extra) => `<input id="f-${id}" data-f="${id}" value="${esc(val)}" autocomplete="off" spellcheck="false" ${extra || ''}>`;
  let h = `<div class="detail"><h3 class="dt" id="dt" tabindex="-1">Set up SQL recording</h3><p class="note">Fill in every part of the connection. Unravis checks it first and saves it only when it works.</p><div class="fields">`;
  h += fld('saved', 'Use a saved connection', `<select id="f-saved" data-act="fsel" data-f="saved" data-key="f-saved">${opt('new', 'Type a new connection', f.saved)}${opt('weba', 'WEB-A,1433 (password saved)', f.saved)}</select>`, f.note);
  h += fld('server', 'Server name', txt('server', f.server, 'placeholder="WEB-A,1433"'), 'For example 192.168.4.2,1655 (the port after a comma), or db1 if it uses the usual port.');
  h += fld('auth', 'Authentication', `<select id="f-auth" data-act="fsel" data-f="auth" data-key="f-auth">${opt('windows', 'Windows Authentication', f.auth)}${opt('sql', 'SQL Server Authentication', f.auth)}</select>`, f.auth === 'windows' ? 'Chosen for you. The recorder signs in as its own service identity, NT SERVICE\\UnravisBlackboxSql. There is no password to keep.' : '');
  h += fld('encrypt', 'Encrypt', `<select id="f-encrypt" data-act="fsel" data-f="encrypt" data-key="f-encrypt">${opt('mandatory', 'Mandatory', f.encrypt)}${opt('optional', 'Optional', f.encrypt)}${opt('strict', 'Strict', f.encrypt)}</select>`);
  h += `<label class="fld tick"><input type="checkbox" data-act="fsel" data-f="trust" ${f.trust ? 'checked' : ''}> <span>Trust server certificate</span></label>`;
  if (f.auth === 'sql') {
    h += fld('user', 'User name', txt('user', f.user));
    h += fld('password', 'Password', `<span class="pw"><input id="f-password" data-f="password" type="${f.show ? 'text' : 'password'}" value="${esc(f.password)}" placeholder="${f.keptPw ? 'Saved password kept' : ''}" autocomplete="off"><button type="button" class="quiet-button" data-act="formshow" data-key="fshow">${f.show ? 'Hide' : 'Show'}</button></span>`, f.keptPw ? 'The saved password is used. It is never shown.' : '');
    h += `<label class="fld tick"><input type="checkbox" data-act="fsel" data-f="remember" ${f.remember ? 'checked' : ''}> <span>Remember password</span><span class="hint">Off: the password is not kept at all. On: it is kept on this computer, sealed to your Windows account, and never shown again.</span></label>`;
  }
  h += fld('database', 'Database (optional)', txt('database', f.database), 'The login\u2019s default database');
  h += fld('name', 'Connection name (optional)', txt('name', f.name), 'A short name to find it by. Without one the server name is used.');
  h += '</div>';
  if (f.res) h += `<div class="${f.res.ok ? 'inline-ok' : 'inline-error'}" role="status">${esc(f.res.text)}${f.res.next ? `<div class="btnrow" style="margin-top:8px"><button class="btn strong" data-act="doctor" data-from="sqlform" data-key="formwhy">${f.res.ok ? 'Check this PC' : 'Find out why'}</button></div>` : ''}</div>`;
  h += `<p class="note">Recording starts with the Standard set. Once it runs, change it under What to record.</p><p class="note">Only the Windows login or a SQL login that can read can record. A login used here is checked, never changed.</p></div>`;
  return h;
}
function formGo(kind) {
  const f = S.form, p = S.pc;
  const bad = txt => { f.res = { ok: false, text: txt }; render(); setTimeout(() => { const e = $('#f-' + f._focus); if (e) e.focus(); }, 20); };
  f.res = null;
  if (f.auth === 'sql') {
    if (!f.server.trim()) { f._focus = 'server'; return bad('Type the server name first.'); }
    if (!f.user.trim()) { f._focus = 'user'; return bad('Type the user name, or choose Windows Authentication.'); }
    if (!f.password && !f.keptPw) { f._focus = 'password'; return bad('Type the password first, or choose Windows Authentication.'); }
    if (f.encrypt === 'optional') { f._focus = 'encrypt'; return bad('The Blackbox always encrypts the SQL connection. Set Encrypt to mandatory, then try again.'); }
  }
  f.busy = kind; render();
  setTimeout(() => {
    f.busy = false;
    const srv = f.server.trim() || 'this PC';
    if (/down|bad/i.test(f.server)) f.res = { ok: false, text: 'Could not reach ' + srv + '. It may be switched off, or the address is wrong. Not saved.' };
    else if (f.auth === 'windows') {
      if (p.grant) f.res = { ok: true, text: kind === 'test' ? 'Connected as the recorder\u2019s Windows login. Read the server version only. Nothing was changed.' : 'Saved. The recorder signs in with its own Windows login.', next: kind === 'save' };
      else f.res = { ok: false, text: 'Not connected. SQL Server refused the recorder\u2019s Windows login NT SERVICE\\UnravisBlackboxSql. It needs the read-only grant first.' + (kind === 'save' ? ' Not saved.' : ''), next: true };
    } else if (f.user.trim() === 'unravis_reader' && (f.password === 'Dummy-Pass-123' || f.keptPw)) {
      if (kind === 'save') { p.grant = true; if (p.sqlSvc === 'none') p.sqlSvc = 'stopped'; }
      f.res = { ok: true, text: kind === 'test' ? 'Connected and signed in as ' + f.user.trim() + '. Read the server version only. Nothing was changed.' : 'Saved. The recorder will sign in as ' + f.user.trim() + (f.remember ? ' (password kept on this PC).' : ' (password not kept).'), next: kind === 'save' };
    } else f.res = { ok: false, text: 'Not connected. SQL Server refused the login ' + f.user.trim() + '. Not saved.' };
    render(); setTimeout(() => { const e = document.querySelector('[data-key=formwhy]') || $('#dt'); if (e) e.focus({ preventScroll: true }); }, 30);
  }, 900);
}
function sqlSetupView() {
  const p = S.shown, line = S.ui.sqlLine;
  const running = p.sqlSvc === 'running' && p.grant;
  let h = `<div class="detail"><h3 class="dt" id="dt" tabindex="-1">Collect SQL data</h3><p class="note">The Blackbox can also record how a SQL Server is doing: waits, running requests, blocking and more. It only reads. It never changes data. It signs in with its own Windows login, NT SERVICE\\UnravisBlackboxSql, so no SQL login needs to be saved in Unravis.</p>`;
  if (running) {
    h += `<p class="say" role="status">SQL Server: recording</p><div class="pick" role="group" aria-label="What to record"><b>What to record</b><label><input type="radio" name="rp" checked> Standard (recommended)</label><label><input type="radio" name="rp"> Everything the recorder can read</label><label><input type="radio" name="rp"> Only waits and blocking</label></div><p class="note">Standard is already chosen. Press Done to keep it.</p>`;
  } else {
    h += `<p class="say ${line ? 'bad' : ''}" role="status">${p.sqlSvc === 'none' ? 'The SQL service is not set up on this PC yet.' : p.sqlSvc === 'stopped' ? 'The SQL service is set up and stopped. Turn it on to start collecting.' : "The recorder's Windows login was refused by SQL Server."}</p>
    <div class="btnrow"><button class="primary-button" data-act="turnon" data-key="turnon" ${S.ui.busy === 'turnon' ? 'disabled' : ''}>${S.ui.busy === 'turnon' ? 'Turning on\u2026' : "Turn on with the recorder's Windows login"}</button></div>
    <p class="note">Turning it on asks Windows for one administrator approval.</p><p class="note">Recording starts with the Standard set. Once it runs, change it under What to record.</p>`;
    if (line) h += `<div class="inline-error" role="alert">${esc(line)}<div class="btnrow" style="margin-top:8px"><button class="btn strong" data-act="doctor" data-from="sqlsetup" data-key="whyfail">Find out why</button></div></div>`;
  }
  return h + '<p class="note"><button class="link" data-act="goto" data-to="sqlform" data-key="tosqlform">Use a different sign-in (SQL Server login, encryption, saved connections)</button></p><p class="note">Another PC: the Blackbox there signs in with its own Windows login. Check it from that PC.</p></div>';
}

/* ===== shell ===== */
function headerHtml() {
  const t = pcTrouble();
  return `<header class="topbar"><div class="brand-lockup"><div class="brand-mark" aria-hidden="true"><span></span><span></span><span></span></div><span class="brand-name">Unravis</span></div>
  <nav class="nav-items" aria-label="Main">${['Patterns', 'Ledger', 'Export', 'Add files'].map(n => `<button class="header-button nav-button" data-act="toast" data-msg="${n} is not part of this prototype.">${n}</button>`).join('')}</nav>
  <div class="actions"><span class="updated-label">Data reference time 11 Dec ${hm(now())} GMT+0</span><button class="header-button" data-act="toast" data-msg="Sources are not part of this prototype."><span class="dot"></span>2 sources</button>
  <label class="eli"><input type="checkbox"> Explain simply</label>
  <button class="header-button" data-act="open-drawer" data-key="hdr-bb" aria-haspopup="dialog" aria-expanded="${!!S.ui.drawer}">${t ? `<span class="dot bad" aria-hidden="true"></span>` : ''}Blackbox${t ? '<span class="sr">, the recorder on this PC needs you</span>' : ''}</button>
  <button class="header-button" data-act="toast" data-msg="Glossary is not part of this prototype.">Glossary</button>
  <button class="header-button theme-toggle" data-act="theme" aria-label="Switch between dark and light theme" data-key="theme">\u25d0</button></div></header>`;
}
function stripSig() { return JSON.stringify([S.shown.host, S.shown.settings, S.shown.folder, S.shown.sqlSvc, S.shown.sqlWanted, S.shown.grant]); }
function stripHtml() {
  const c = cardsOf(S.shown);
  if (!c.trouble || S.ui.stripDismissed === stripSig()) return '';
  return `<div class="livebar" role="status"><span class="ic">${ic('bad', 18)}</span><div class="msg"><strong>${S.shown.host === 'running' ? 'Part of the recorder on this PC needs you' : 'The recorder on this PC is not recording'}</strong><span>${esc(c.head.sub)}</span></div><button class="btn strong" data-act="doctor" data-from="strip" data-key="stripwhy">Find out why</button><button class="x" data-act="dismiss-strip" aria-label="Dismiss until it changes" data-key="stripx">\u00d7</button></div>`;
}
function pageHtml() {
  const bars = Array.from({ length: 60 }, (_, i) => { const h = 35 + ((i * 37) % 60); return `<rect x="${10 + i * 13}" y="${190 - h}" width="8" height="${h}" fill="var(--accent)" opacity=".35"/>`; }).join('');
  const line = Array.from({ length: 60 }, (_, i) => `${14 + i * 13},${70 + ((i * 11) % 14)}`).join(' ');
  const ph = 'The home screen is a backdrop in this prototype.';
  return `<div class="toolbar"><span class="lbl">Range</span><span class="seg"><button class="chipbtn on" data-act="toast" data-msg="${ph}">Last 15 min</button><button class="chipbtn" data-act="toast" data-msg="${ph}">Last hour</button><button class="chipbtn" data-act="toast" data-msg="${ph}">Last 4 hours</button></span><span class="grow"></span><button class="primary-button" data-act="toast" data-msg="${ph}">Run analysis</button></div>
  <div class="content"><div class="kpis"><div class="kpi"><small>Requests</small><b>508</b><span>in the selected period</span></div><div class="kpi"><small>Completion</small><b>98.4%</b><span>500 completed</span></div><div class="kpi"><small>Observed P95</small><b>256 ms</b><span>5.0x the earlier period</span></div><div class="kpi"><small>4xx</small><b>0</b><span>0.0% of requests</span></div><div class="kpi"><small>5xx</small><b>0</b><span>0.0% of requests</span></div></div>
  <svg class="chart" viewBox="0 0 800 190" preserveAspectRatio="none" aria-hidden="true">${bars}<polyline fill="none" stroke="var(--accent)" stroke-width="2" points="${line}"/></svg>
  <table class="bk-t"><thead><tr><th>Operation</th><th>Calls</th><th>P95</th></tr></thead><tbody><tr><td>Payroll.Run</td><td>112</td><td>612 ms</td></tr><tr><td>Employee.List</td><td>201</td><td>140 ms</td></tr><tr><td>Leave.Balance</td><td>95</td><td>98 ms</td></tr><tr><td>Auth.Token</td><td>100</td><td>41 ms</td></tr></tbody></table></div>`;
}
function drawerHtml() {
  const c = cardsOf(S.shown), rec = c.cards[0], trouble = c.trouble;
  const word = S.shown.host === 'none' ? 'Recorder not placed' : S.shown.host !== 'running' ? 'Recorder stopped' : trouble ? 'Needs you' : 'Nothing needs you';
  const rcard = `<section class="rcard ${trouble ? 'bad' : ''}" aria-label="web-a"><div class="rcard-top"><h3>web-a</h3><span class="tiny">this PC</span>${chip(trouble ? 'bad' : 'good', word)}${!trouble ? chip('good', 'Recording') : ''}</div><p class="rcard-line">${esc(trouble ? rec.trouble ? rec.note : c.head.text : 'Last reading ' + hm(now() - 90000) + '. 1.3 MB of 5 GB used.')}</p>
    <div class="rcard-actions"><button class="secondary-button" data-act="open-status" data-item="web-a" data-key="open-weba">Open status</button>${trouble ? `<button class="secondary-button" data-act="doctor" data-from="card" data-key="card-why" style="border-color:var(--text-2)">Find out why</button>` : `<button class="secondary-button" data-act="toast" data-msg="Charts are not part of this prototype.">${ic('chart')} Open charts</button>`}</div><div class="more">More about this recorder</div></section>`;
  const other = (id, bad) => `<section class="rcard ${bad ? 'bad' : ''}" aria-label="${id}"><div class="rcard-top"><h3>${id}</h3><span class="tiny">another server</span><span class="chip">View only</span>${bad ? chip('bad', 'Recorder stopped') : chip('good', 'Nothing needs you')}</div><p class="rcard-line">${bad ? 'Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.' : 'Last reading ' + hm(now() - 3 * 60000) + '.'}</p><div class="rcard-actions"><button class="secondary-button" data-act="open-status" data-item="${id}" data-key="open-${id}">Open status</button>${bad ? `<button class="secondary-button" data-act="open-remote" data-item="${id}" data-key="why-${id}" style="border-color:var(--text-2)">Find out why</button>` : ''}</div><div class="more">More about this recorder</div></section>`;
  return `<div class="scrim" data-act="close-drawer"></div><aside class="drawer" role="dialog" aria-label="Blackbox"><div class="drawer-head"><div><h2 id="dt" tabindex="-1">Blackbox</h2><p>A recorder you place on a server. It is not part of any case.</p></div><button class="xbtn" data-act="close-drawer" aria-label="Close" data-key="x">\u00d7</button></div>
  <div class="drawer-body"><div class="nutshell"><b>In a nutshell</b> Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.</div>
  <div class="btnrow"><button class="primary-button" data-act="toast" data-msg="Place a Blackbox is not part of this prototype.">Place a Blackbox</button><button class="secondary-button" data-act="toast" data-msg="Scan this PC is not part of this prototype.">Scan this PC</button><span class="tiny"><b>Add one by folder, share or address</b></span></div>
  <p class="note">Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.</p>${rcard}${other('web-b', false)}${other('web-e', true)}</div></aside>`;
}

/* ===== guide ===== */
function guideHtml() {
  const sc = k => `<button class="sc" data-act="scen" data-k="${k}" aria-pressed="${S.scen === k}">${SCEN[k].label}</button>`;
  const J = [['j1', 'Reach it on purpose (card, status, footer)'], ['j2', 'Trouble shows in the status headline'], ['j3', 'Shell strip and header dot'], ['j4', 'After a failed action: Collect SQL data'], ['j5', 'First run after install'], ['j6', 'Remote server unreachable']];
  const sel = (v, t) => `<option value="${v}" ${S.opts.speed === v ? 'selected' : ''}>${t}</option>`;
  return `<div class="guide-in"><div style="display:flex;justify-content:space-between;align-items:flex-start;gap:8px"><div><h2>Prototype guide</h2><span class="guide-tag">not part of the product</span></div><button class="sc" data-act="toggle-guide" data-key="gclose" style="font-family:var(--mono);padding:4px 8px;border:1px solid var(--control-line);background:var(--surface)">Hide</button></div>
  <p>The product is on the right. Click there as a user would. This panel only sets up a situation.</p>
  <section><h3>1. Start a journey</h3><div class="row" style="flex-direction:column;align-items:stretch">${J.map(j => `<button class="sc" data-act="journey" data-k="${j[0]}">${j[1]}</button>`).join('')}</div></section>
  <section><h3>2. The state of this PC <span class="sim-mark">simulated</span></h3><div class="row">${Object.keys(SCEN).map(sc).join('')}</div>
   <label><input type="checkbox" data-act="opt" data-k="elevatedApp" ${S.pc.elevatedApp ? 'checked' : ''}> Unravis was started as administrator (the real app normally is not)</label></section>
  <section><h3>3. Make things go wrong <span class="sim-mark">simulated</span></h3>
   <label>When Unravis asks Windows to run a step: <select data-act="runmode" aria-label="What happens when a step runs">${[['ok', 'it works'], ['refused', 'the change is refused (security software)'], ['timeout', 'it does not finish in time'], ['partial', 'partly done: changed, but a check still fails'], ['noadmin', 'not an administrator: Windows cannot approve']].map(m => `<option value="${m[0]}" ${S.opts.runMode === m[0] ? 'selected' : ''}>${m[1]}</option>`).join('')}</select><span class="tiny">Saying No in the approval window is the denied case. Try it for real.</span></label>
   <label><input type="checkbox" data-act="opt" data-k="portUnread" ${S.opts.portUnread ? 'checked' : ''}> Unravis cannot read the SQL Server port from this PC</label>
   <label><input type="checkbox" data-act="opt" data-k="auto" ${S.opts.auto ? 'checked' : ''}> The check screen re-checks by itself every 10 s</label>
   <label><input type="checkbox" data-act="opt" data-k="clipBlocked" ${S.opts.clipBlocked ? 'checked' : ''}> Clipboard blocked (Copy cannot work)</label>
   <label>The check behaves like: <select data-act="speed" aria-label="How the check behaves">${sel('fast', 'normal (2 s)')}${sel('rate', 'rate limit reached')}${sel('slow', 'slow (11 s)')}${sel('timeout', 'times out (15 s)')}${sel('blocked', 'program cannot be verified')}${sel('unreadable', 'answer unreadable')}${sel('old', 'recorder too old')}${sel('unavailable', 'not in this build')}</select></label>
   <div class="row"><button class="sc" data-act="skip">Skip 10 minutes (simulated clock ${hm(now())})</button></div></section>
  <section><h3>4. The other window <span class="sim-mark">simulated</span></h3><p class="tiny">Stands in for the server's own windows. Paste what you copied, then press Run. Only the commands from the steps work.</p>
   <div class="srv"><div class="srv-tabs" role="tablist">${[['ps', 'PowerShell'], ['admin', 'PowerShell (admin)'], ['ssms', 'SSMS']].map(t => `<button role="tab" data-act="srvtab" data-k="${t[0]}" aria-selected="${S.srv.tab === t[0]}">${t[1]}</button>`).join('')}</div><pre id="srvout" aria-live="polite">${esc(S.srv.out)}</pre><textarea id="srvin" aria-label="Paste here" placeholder="Paste here, then press Run">${esc(S.srv.draft)}</textarea><button class="go" data-act="srvrun">Run</button></div></section>
  <section><h3>5. Owner rulings built in</h3><p class="tiny">Wherever a command is needed, Unravis offers to run it after consent and Windows approval, then checks the result by itself. The command shows only under \"Can't run it here? Copy the command\". The one exception is the SQL grant, which only a SQL administrator can run. Windows approval is asked every time the full check is run. SQL sign-in has exactly two choices, Windows Authentication (the recorder's own identity, chosen first) and SQL Server Authentication.</p></section>
  <section><h3>Where it lives, and why</h3><p>One home: the Blackbox status pop-up the person already opens. When something needs you, the headline gains one button, <b>Find out why</b>. When nothing does, the footer offers <b>Check this PC</b>. The result is one more screen inside that pop-up and Back lands on the cards. It is not a card, because a card is a continuing area and this is a one-time question. It is not a drawer, because that would cover the status being explained. Every other door uses the same two words: the recorder card, the strip under the header, the header dot and a failed action.</p></section>
  <section><h3>Prototype vs final application</h3><table><tr><th>Part</th><th>Here</th><th>Final</th></tr>
   <tr><td>Check result</td><td class="sim">Simulated</td><td>GET /api/blackbox/this-pc/doctor: one answer, 15 s budget, rate limited, no streaming. Sentences and steps come from the registry.</td></tr>
   <tr><td>SQL sign-in choices</td><td>Real labels, <span class="sim">simulated</span> test and save. Dummy login: unravis_reader / Dummy-Pass-123</td><td>Two choices exist for the recorder: Windows Authentication (the recorder's own login NT SERVICE\\UnravisBlackboxSql, default here per BL-1089) and SQL Server Authentication. Encrypt: Mandatory, Optional (refused: the recorder always encrypts), Strict. Trust server certificate. Remember password. Saved connections. Database and name optional. The Windows identity of whoever is logged in is NOT offered for the recorder: it runs as a service and the backend refuses it ("Only a SQL login can be saved for the Blackbox").</td></tr>
   <tr><td>Ask Windows, then run it: start the recorder, create the recordings folder</td><td><span class="sim">Simulated approval and run</span></td><td>REAL-APP-SUPPORTED. The Start operation runs the recorder program through the Windows approval prompt (internal/blackbox/thispc.go OpStart). Registry maps a missing folder to start.</td></tr>
   <tr><td>Ask Windows, then run it: install the recorder</td><td><span class="sim">Simulated</span></td><td>REAL-APP-SUPPORTED (OpInstall, the Place a Blackbox button).</td></tr>
   <tr><td>Ask Windows, then run it: add the SQL service (install-sql) and turn SQL on (enable-sql)</td><td><span class="sim">Simulated</span></td><td>REAL-APP-SUPPORTED (OpSQLSetup, Windows sign-in: the first call adds the service and prints the grant, the second starts it).</td></tr>
   <tr><td>Steps the app runs for you with Windows approval, and the check that follows</td><td><span class="sim">Simulated approval, run and outcome</span></td><td>Every step with a command is a consent button. The command is only in a collapsed copy fallback. After a run the check repeats by itself and the step ticks when it sees it done. Failure states shown: denied, not an administrator, refused, timed out, partly done, plus recovery buttons.</td></tr>
   <tr><td>Apply the SQL grant for the person, with a SQL administrator login typed once</td><td>Not offered</td><td>NOT POSSIBLE BY DESIGN. The Blackbox and the app only print the grant script (cmd/unravis-blackbox/grant.go: "it never executes them"). No code path takes a one-time administrator login. A saved SQL login (mode login) must already have the rights. The step says so and offers a note for the SQL administrator.</td></tr>
   <tr><td>Full check with administrator approval (skipped rows become results)</td><td><span class="sim">Simulated approval and result</span></td><td>NEEDS-NEW-BACKEND (small). The approval helper can run any recorder verb elevated, but the doctor route only runs doctor un-elevated and no operation exists for it. Each use asks for approval again, so later quiet re-checks keep the last administrator-only results.</td></tr>
   <tr><td>Read the SQL Server TCP port from this PC and prefill it</td><td><span class="sim">Simulated (1655)</span></td><td>NEEDS-NEW-BACKEND (small, read only). No code reads the configured TCP port today. If it cannot be read, the box is empty and the person types it. The example number here is made up.</td></tr>
   <tr><td>Set the SQL port with approval</td><td><span class="sim">Simulated</span></td><td>NEEDS-NEW-BACKEND. The apply operation exists (OpApply) but is not wired to one setting such as probe.port.</td></tr>
   <tr><td>Rewrite the settings file (apply) and let Windows start a disabled service (sc.exe config)</td><td><span class="sim">Simulated</span></td><td>NEEDS-NEW-BACKEND. OpApply exists but is not wired to this repair. No operation changes the service start type today.</td></tr>
   <tr><td>Read the recorder status</td><td><span class="sim">Simulated</span></td><td>REAL-APP-SUPPORTED without a command: the app already reads the recorder state itself, no approval needed.</td></tr>
   <tr><td>Save a bundle for support</td><td><span class="sim">Simulated</span></td><td>NEEDS-NEW-BACKEND (small). A snapshot operation exists (OpSnapshot, no approval). A 2-hour bundle is not wired.</td></tr>
   <tr><td>Quiet re-check every 10 s while the check screen is open</td><td><span class="sim">Simulated detection</span></td><td>REAL-APP-SUPPORTED with a cost: the same read-only route, one full 12-check pass (about 1.5 s) each time, sharing the 30-per-window probe limit. A cheaper "re-check only these checks" mode is NEEDS-NEW-BACKEND. The doctor does not test SQL encryption or reachability (that lives in the SQL connection test), so TLS is not in the one list.</td></tr>
   <tr><td>MongoDB and Redis</td><td>Not modelled</td><td>Their real forms are unchanged. The check only lists them as fine or not in use. Mongo: address, user, password, login database, encryption and trust. Redis: this PC only, port, user, password.</td></tr>
   <tr><td>Progress</td><td>Honest wait, rows resolve together</td><td>One answer at the end. Row-by-row needs a backend change.</td></tr>
   <tr><td>Run time</td><td class="sim">2 s</td><td>1.5 s measured on the dev PC. Up to 15 s.</td></tr>
   <tr><td>Administrator</td><td class="sim">Toggle</td><td>The app asks un-elevated. Settings, install record and folder rights are skipped (needs-admin) unless the full check runs in an admin window.</td></tr>
   <tr><td>Verdict word</td><td>Derived here</td><td>Un-elevated runs report degraded even when fine. The screen derives its own headline.</td></tr>
   <tr><td>Clock, "Checked" time</td><td class="sim">Simulated</td><td>Time of the report.</td></tr>
   <tr><td>Other window</td><td class="sim">Simulated PowerShell, SSMS</td><td>Only for trying commands by hand. The journey no longer needs it.</td></tr>
   <tr><td>Windows approval</td><td class="sim">Simulated prompt</td><td>Start, Install and Turn on SQL already ask Windows in the real status screen. The doctor-side buttons reuse that approval.</td></tr>
   <tr><td>Copy</td><td>Real clipboard; blocked case simulated</td><td>Same. The fallback is select and copy by hand.</td></tr>
   <tr><td>Step order across checks</td><td>UI logic</td><td>UI only. Inside one check the registry order is kept.</td></tr>
   <tr><td>"When it worked" lines, plain titles</td><td>UI-written</td><td>Verify against real command output before building.</td></tr>
   <tr><td>Remote note</td><td>Extends the real note</td><td>Adds the doctor command to "Copy a note for the server admin".</td></tr>
   <tr><td>Home, charts, other pop-ups</td><td>Backdrop only</td><td>The real screens.</td></tr>
   <tr><td>Cannot be reproduced</td><td colspan="2">Real Windows approval prompt, true recorder timing, security software blocking, real remote networks. AI hosts only see closed-catalogue sentences.</td></tr></table></section>
  <p class="tiny">Esc goes back one step. Tab stays inside the pop-up. Dark is the product default; the \u25d0 button switches theme.</p></div>`;
}

/* ===== render ===== */
function guideKey() { return [S.scen, S.pc.elevatedApp, S.opts.runMode, S.opts.portUnread, S.opts.clipBlocked, S.opts.speed, S.opts.auto, S.srv.tab, S.srv.out.length, hm(now())].join('|'); }
function uacHtml() {
  return `<div class="uac" role="alertdialog" aria-labelledby="uact"><div><header id="uact">User Account Control <span class="sim-mark" style="color:#fff;border-color:#fff">simulated</span></header><div class="b"><p class="tiny" style="color:#fff">Windows is waiting for your answer. Choose Yes to let the command run.</p><p><b>Do you want to allow this app to make changes to your device?</b></p><p>Unravis Blackbox (unravis-blackbox.exe)</p><p style="color:#555">${esc(S.ui.uac.cmd)}</p></div><footer><button class="y" data-act="uac-yes" data-key="uacyes">Yes</button><button data-act="uac-no">No</button></footer></div></div>`;
}
function render() {
  const ae = document.activeElement;
  const keep = ae && ae.dataset ? ae.dataset.key : null;
  const typing = ae && (ae.id === 'portin' || ae.id === 'srvin' || (ae.dataset && ae.dataset.f && ae.tagName === 'INPUT'));
  const tops = { d: $('#dbody') ? $('#dbody').scrollTop : 0, g: $('#guide-wrap') ? $('#guide-wrap').scrollTop : 0, dr: $('.drawer-body') ? $('.drawer-body').scrollTop : 0 };
  const sel = typing ? [ae.id, ae.selectionStart] : null;
  document.documentElement.dataset.theme = S.theme;
  $('.stage').classList.toggle('guide-open', S.guide);
  $('#hdr').innerHTML = headerHtml();
  $('#strip').innerHTML = stripHtml();
  $('#page').innerHTML = pageHtml();
  $('#ovl').innerHTML = (S.ui.drawer ? drawerHtml() : '') + (S.ui.dlg ? dlgView() : '') + (S.ui.uac ? uacHtml() : '') + (S.ui.toast ? `<div class="toast" role="status">${esc(S.ui.toast)}</div>` : '');
  if (S._guideKey !== guideKey()) { const gk = document.activeElement && document.activeElement.closest && document.activeElement.closest('#guide'); $('#guide').innerHTML = guideHtml(); S._guideKey = guideKey(); $('#guide-wrap').scrollTop = tops.g; if (gk && keep) { const e = document.querySelector(`[data-key="${keep}"]`); if (e) e.focus({ preventScroll: true }); } }
  const ss = $('#srvout'); if (ss) ss.scrollTop = ss.scrollHeight;
  if ($('#dbody')) $('#dbody').scrollTop = tops.d;
  if ($('.drawer-body')) $('.drawer-body').scrollTop = tops.dr;
  if (sel) { const e = $('#' + sel[0]); if (e) { e.focus(); try { e.setSelectionRange(sel[1], sel[1]); } catch (_) { } } }
  else if (keep && !(ae && ae.closest && ae.closest('#guide'))) { const e = document.querySelector(`[data-key="${keep}"]`); if (e && !e.disabled) e.focus({ preventScroll: true }); }
  if (S.doc.sel) { const b = $('#selbox'); if (b) { b.focus(); b.select(); } }
  $('#pillg').hidden = S.guide;
}
function announce(t) { const l = $('#live'); l.textContent = ''; setTimeout(() => l.textContent = t, 40); }
function focusHead() { const h = $('#dt'); if (h) h.focus({ preventScroll: true }); }
function toast(m) { S.ui.toast = m; render(); clearTimeout(S.timers.toast); S.timers.toast = setTimeout(() => { S.ui.toast = ''; render(); }, 2200); }

/* ===== navigation ===== */
function openDrawer() { S.ui.drawer = true; render(); setTimeout(focusHead, 30); }
function closeDrawer() { S.ui.drawer = false; render(); const b = document.querySelector('[data-key="hdr-bb"]'); if (b) b.focus(); }
function openDlg(item, stack, openerKey) { S.ui.opener = openerKey || null; S.dlg = { item, stack: stack || ['overview'] }; S.ui.dlg = true; render(); setTimeout(focusHead, 30); }
function stopRun() { clearTimeout(S.timers.run); clearInterval(S.timers.tick); S.doc.checking = false; if (S.doc.phase === 'running') S.doc.phase = S.doc.res ? 'result' : 'none'; }
function closeDlg() { stopRun(); S.ui.runFail = null; S.ui.fbOpen = {}; S.ui.declined = null; S.ui.dlg = null; S.ui.ask = null; S.ui.uac = null; S.ui.busy = null; render(); const b = document.querySelector(`[data-key="${S.ui.opener}"]`) || document.querySelector('[data-key="hdr-bb"]'); if (b) b.focus(); }
function pushView(v) { S.dlg.stack.push(v); S.doc.sel = null; render(); setTimeout(focusHead, 30); }
function backView() {
  if (S.dlg.stack.length <= 1) return closeDlg();
  stopRun(); S.dlg.stack.pop(); S.doc.sel = null; S.ui.ask = null; render(); setTimeout(focusHead, 30);
}
function sameState(res) { return JSON.stringify(res.checks) === JSON.stringify(evalChecks(S.pc)); }
function openDoctor(from) {
  S.doc.from = from;
  if (!S.ui.dlg) { S.ui.drawer = false; S.dlg = { item: 'web-a', stack: ['overview'] }; S.ui.dlg = true; S.ui.opener = from === 'strip' ? 'stripwhy' : from === 'card' ? 'card-why' : 'hdr-bb'; }
  if (S.dlg.stack[S.dlg.stack.length - 1] !== 'doctor') S.dlg.stack.push('doctor');
  const fresh = S.doc.res && now() - S.doc.res.at < 2 * 60 * 1000 && sameState(S.doc.res);
  if (fresh && S.doc.phase !== 'running') { S.doc.phase = 'result'; render(); setTimeout(focusHead, 30); return; }
  S.doc.phase = 'none'; startRun(from); setTimeout(focusHead, 30);
}

/* ===== simulated server window ===== */
const ADMIN_VERBS = ['install', 'start', 'install-sql', 'enable-sql', 'apply', 'config', 'remove', 'update', 'stop'];
function execCmd(raw, tab) {
  const p = S.pc; raw = raw.trim(); if (!raw) return '';
  const t = raw.replace(/\s+/g, ' ');
  if (tab === 'ssms') {
    if (/CREATE LOGIN/i.test(raw) && /GRANT VIEW/i.test(raw)) { p.grant = true; return 'Commands completed successfully.'; }
    if (/^unravis|^Run as|^sc\.exe/i.test(t)) return `Msg 102, Level 15, State 1, Line 1\nIncorrect syntax near '${t.split(' ')[0]}'.\n(This window runs SQL, not commands.)`;
    return 'Msg 102, Level 15, State 1, Line 1\nIncorrect syntax. Paste the grant script from the step.';
  }
  if (/^Run as administrator:/i.test(t)) return `Run : The term 'Run' is not recognized as the name of a cmdlet, function, script file, or operable program.\n(Paste only the command, not the words before it.)`;
  let m = t.match(/^sc\.exe (config|failure|failureflag) (\S+)(.*)$/i), verb, arg = '';
  if (m) { verb = 'sc-' + m[1]; arg = m[3]; }
  else { m = t.match(/^unravis-blackbox (\S+)(.*)$/); if (!m) return `${t.split(' ')[0]} : The term '${t.split(' ')[0]}' is not recognized as the name of a cmdlet, function, script file, or operable program.`; verb = m[1]; arg = m[2].trim(); }
  const needsAdmin = verb.startsWith('sc-') || ADMIN_VERBS.includes(verb);
  if (needsAdmin && tab !== 'admin') return 'Access is denied. Run this command from an elevated (Run as administrator) prompt.\n(You are in a standard window. Open PowerShell with Run as administrator.)';
  if (needsAdmin && S.opts.runMode === 'refused') return 'The operation could not be completed. Security software refused the change. Nothing was changed.';
  switch (verb) {
    case 'install': p.stuck = false; if (p.host !== 'none') return 'The UnravisBlackbox service is already installed.'; p.host = 'running'; p.folder = 'ok'; p.settings = 'ok'; return 'Installed UnravisBlackbox and started it.\nRead key (shown once): bbk-7f3a-\u2022\u2022\u2022\u2022-\u2022\u2022\u2022\u2022\nKeep it somewhere safe.';
    case 'start': p.stuck = false; if (p.host === 'none') return 'The UnravisBlackbox service is not installed. Run install first.'; if (p.host === 'disabled') return 'The service is disabled. Run: sc.exe config UnravisBlackbox start= auto'; p.host = 'running'; if (p.folder === 'missing') p.folder = 'ok'; return 'Started UnravisBlackbox.';
    case 'sc-config': if (/start= ?auto/.test(arg) && p.host === 'disabled') p.host = 'stopped'; return '[SC] ChangeServiceConfig SUCCESS';
    case 'sc-failure': case 'sc-failureflag': return '[SC] ChangeServiceConfig2 SUCCESS';
    case 'apply': if (p.host === 'none') return 'Nothing is installed to apply settings to.'; p.stuck = false; p.settings = 'ok'; return 'Settings saved. The recorder was restarted.';
    case 'install-sql': if (p.host === 'none') return 'The UnravisBlackbox service is not installed. Run install first.'; if (p.sqlSvc === 'none') p.sqlSvc = 'stopped'; return 'The SQL service is installed.\nRun this grant in SQL Server Management Studio, then run enable-sql:\n\n' + SQL_GRANT;
    case 'enable-sql': if (p.sqlSvc === 'none') return 'The SQL service is not installed. Run install-sql first.'; p.sqlSvc = 'running'; return p.grant ? 'SQL collection is on. The first samples show in a minute.' : 'SQL service started. SQL Server refused the login NT SERVICE\\UnravisBlackboxSql. Run the grant, then enable-sql again.';
    case 'config': { const mm = arg.match(/^set probe\.port (\d{1,5})$/); if (mm) { if (+mm[1] < 1 || +mm[1] > 65535) return 'probe.port must be a number from 1 to 65535.'; p.port = 'ok'; return `Saved probe.port = ${mm[1]}.`; } if (/probe\.port/.test(arg)) return 'probe.port needs a number, for example 1433. Do not paste the words in angle brackets.'; return 'Saved.'; }
    case 'status': case 'sql-status': return `Recorder: ${p.host === 'running' ? 'running' : p.host === 'none' ? 'not installed' : 'stopped'}\nLast sample: ${p.host === 'running' && !p.stuck ? hm(now() - 60000) : 'none recent'}`;
    case 'bundle': return 'Wrote C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-' + hm(now()).replace(':', '') + '.zip\nSend that file to support.';
    case 'doctor': { const cs = evalChecks({ ...p, elevatedApp: tab === 'admin' }); return cs.map(c => `[${c.state === 'ok' ? 'ok' : c.state.toUpperCase()}] ${c.id}${c.reason ? ': reason ' + c.reason : ''}`).join('\n') + '\n\nVerdict: ' + (cs.some(c => c.state === 'fail') ? 'failing' : 'no failures'); }
    default: return `Unknown command "${verb}".`;
  }
}
function srvRun() {
  const ta = $('#srvin'); const text = ta ? ta.value : S.srv.draft;
  if (!text.trim()) return;
  const out = execCmd(text, S.srv.tab);
  S.srv.out += text.trim().split('\n')[0].slice(0, 90) + (text.trim().includes('\n') ? ' \u2026' : '') + '\n' + out + '\nPS C:\\> ';
  S.srv.draft = ''; S._guideKey = null; render();
}

/* ===== copy ===== */
async function copyText(text) {
  if (S.opts.clipBlocked) return false;
  try { await navigator.clipboard.writeText(text); return true; } catch (e) { /* fall through */ }
  try { const ta = document.createElement('textarea'); ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0'; document.body.appendChild(ta); ta.select(); const ok = document.execCommand('copy'); ta.remove(); return ok; } catch (e) { return false; }
}

/* ===== consent-run: Windows approval (simulated), run, then the in-place re-check ===== */
function runNow(u) {
  const mode = S.opts.runMode, ap = u.approval !== false;
  clearTimeout(S.timers.runme);
  S.ui.busy = u.key; S.ui.runFail = null; S.ui.declined = null; S.doc.partial = null; render();
  S.timers.runme = setTimeout(() => {
    S.ui.busy = null;
    if (ap && (mode === 'refused' || mode === 'timeout')) { S.ui.runFail = { key: u.key, kind: mode }; render(); return; }
    if (u.elev) { if (!S.ui.dlg) { toast('The full check finished. Open Check this PC to see it.'); return; } ingest('again', true); S.doc.phase = 'result'; render(); announce('Full check finished. Skipped checks now have results.'); return; }
    const out = execCmd(u.cmd, ap ? 'admin' : 'ps');
    if (!ap || u.recheck === false) { S.doc.out[u.key] = out; if (!ap) S.doc.ran[u.ranKey] = true; render(); announce('Done.'); return; }
    if (ap && mode === 'partial') { S.pc.stuck = true; S.doc.partial = (CMD[u.cmd.replace(/ \d+$/, '')] || {}).t || 'The command'; }
    if (!S.ui.dlg) { S.shown = snap(); toast('The command ran. Open the check to confirm.'); return; }
    render(); startRun('runforme');
  }, mode === 'timeout' && ap ? 2200 : (ap ? 1100 : 600));
}

/* ===== events ===== */
document.addEventListener('click', async e => {
  const b = e.target.closest('[data-act]'); if (!b || b.disabled || b.tagName === 'SELECT' || b.tagName === 'INPUT') return;
  const a = b.dataset.act;
  switch (a) {
    case 'toast': return toast(b.dataset.msg);
    case 'theme': S.theme = S.theme === 'dark' ? 'light' : 'dark'; return render();
    case 'open-drawer': return S.ui.drawer ? closeDrawer() : openDrawer();
    case 'close-drawer': return closeDrawer();
    case 'open-status': return openDlg(b.dataset.item, ['overview'], b.dataset.key);
    case 'open-remote': return openDlg(b.dataset.item, ['overview', 'remote'], b.dataset.key);
    case 'close-dlg': return closeDlg();
    case 'back': return backView();
    case 'card': { const id = b.dataset.id; S.dlg.card = id; return pushView(id === 'sql' && S.dlg.item === 'web-a' ? 'sql' : id === 'recorder' ? 'recorder' : 'other'); }
    case 'goto': return pushView(b.dataset.to);
    case 'doctor': if (S.ui.dlg && S.dlg.item !== 'web-a') return pushView('remote'); return openDoctor(b.dataset.from);
    case 'check': return startRun('again');
    case 'dismiss-strip': S.ui.stripDismissed = stripSig(); return render();
    case 'copy': {
      const k = b.dataset.k; const ok = await copyText(copyPayload(k));
      if (ok) { S.doc.copied[k] = true; S.doc.sel = null; render(); announce('Copied.'); }
      else { S.doc.sel = k; render(); announce('Could not copy. The text is selected. Copy it by hand.'); }
      return;
    }
    case 'help': S.ui.helpOpen[b.dataset.k] = !S.ui.helpOpen[b.dataset.k]; return render();
    case 'fb': e.preventDefault(); S.ui.fbOpen[b.dataset.k] = !S.ui.fbOpen[b.dataset.k]; return render();
    case 'port-edit': { S.doc.portEdit = true; S.doc.port = String(S.opts.portUnread ? '' : PORT_FOUND); render(); const p = $('#portin'); if (p) { p.focus(); p.select(); } return; }
    case 'port-found': S.doc.portEdit = false; S.doc.port = ''; render(); return setTimeout(() => { const p = $('#portin'); if (p) p.focus(); }, 20);
    case 'ack-grant': S.doc.grantAck = true; S.doc.grantRefused = false; return render();
    case 'unack-grant': S.doc.grantAck = false; return render();
    case 'ask-cancel': S.ui.ask = null; return render();
    case 'ask-go': { const k = b.dataset.k, c = S.doc.cmds[k]; if (!c) return; S.ui.runFail = null; S.ui.declined = null; const u = { cmd: c.cmd, key: k, ranKey: c.ranKey, approval: c.approval, recheck: c.recheck, elev: c.cmd === 'unravis-blackbox doctor' }; if (c.approval === false) return runNow(u); S.ui.uac = u; render(); return setTimeout(() => { const g = document.querySelector('[data-key=uacyes]'); if (g) g.focus(); }, 20); }
    case 'uac-no': S.ui.declined = S.ui.uac.key; S.ui.uac = null; return render();
    case 'uac-yes': { const u = S.ui.uac; S.ui.uac = null; return runNow(u); }
    case 'scen': setScen(b.dataset.k); return render();
    case 'skip': S.skew += 10 * 60 * 1000; S.doc.runs = []; S._guideKey = null; return render();
    case 'srvtab': S.srv.tab = b.dataset.k; S._guideKey = null; return render();
    case 'srvrun': return srvRun();
    case 'journey': return journey(b.dataset.k);
    case 'turnon': S.ui.busy = 'turnon'; S.ui.sqlLine = null; render(); setTimeout(() => { S.ui.busy = null; const p = S.pc; if (p.sqlSvc === 'running' && p.grant) { S.shown = snap(); S.ui.sqlLine = null; } else S.ui.sqlLine = 'It could not be turned on. Nothing was left half done.'; render(); setTimeout(() => { const t = document.querySelector('[data-key=whyfail]') || $('#dt'); if (t) t.focus(); }, 30); }, 1100); return;
    case 'continue-sql': S.dlg.stack = ['overview', 'sql', 'sqlsetup']; S.shown = snap(); render(); return setTimeout(focusHead, 30);
    case 'done': case 'done-sql': S.dlg.stack = ['overview']; S.shown = snap(); render(); return setTimeout(focusHead, 30);
    case 'formshow': S.form.show = !S.form.show; return render();
    case 'formgo': return formGo(b.dataset.k);
    case 'toggle-guide': S.guide = !S.guide; return render();
  }
});
document.addEventListener('change', e => {
  const b = e.target.closest('[data-act]'); if (!b) return;
  if (b.dataset.act === 'opt') { const k = b.dataset.k; if (k === 'elevatedApp') S.pc.elevatedApp = b.checked; else S.opts[k] = b.checked; S._guideKey = null; render(); }
  else if (b.dataset.act === 'fsel') { const f = S.form || (S.form = FORM0()), k = b.dataset.f; f[k] = b.type === 'checkbox' ? b.checked : b.value; f.res = null; if (k === 'saved') { if (b.value === 'weba') Object.assign(f, { server: 'WEB-A,1433', auth: 'sql', user: 'unravis_reader', password: '', remember: true, keptPw: true, note: 'Replaced what you typed with WEB-A,1433.' }); else Object.assign(f, { keptPw: false, note: 'This is now a new connection.' }); } render(); }
  else if (b.dataset.act === 'runmode') { S.opts.runMode = b.value; S.ui.runFail = null; S._guideKey = null; render(); }
  else if (b.dataset.act === 'speed') { S.opts.speed = b.value; S._guideKey = null; render(); }
});
document.addEventListener('input', e => {
  if (e.target.id === 'portin') { S.doc.portEdit = true; S.doc.port = e.target.value.replace(/\D/g, '').slice(0, 5); render(); }
  if (e.target.id === 'srvin') S.srv.draft = e.target.value;
  if (e.target.dataset && e.target.dataset.f && S.form) { S.form[e.target.dataset.f] = e.target.value; if (e.target.dataset.f === 'password') S.form.keptPw = false; }
});
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') {
    if (e.target.id === 'srvin') return;
    if (S.ui.uac) { S.ui.declined = S.ui.uac.key; S.ui.uac = null; render(); return; }
    if (S.ui.ask) { S.ui.ask = null; render(); return; }
    if (S.ui.dlg) { backView(); e.preventDefault(); return; }
    if (S.ui.drawer) { closeDrawer(); return; }
  }
  if (e.key === 'Tab' && (S.ui.dlg || S.ui.drawer || S.ui.uac)) {
    const root = S.ui.uac ? $('.uac') : S.ui.dlg ? $('.dlg') : $('.drawer');
    if (!root) return;
    const f = [...root.querySelectorAll('button:not([disabled]),input,textarea,select,summary,[tabindex="0"]')].filter(x => x.offsetParent !== null);
    if (!f.length) return;
    const first = f[0], last = f[f.length - 1];
    if (!root.contains(document.activeElement)) { first.focus(); e.preventDefault(); }
    else if (e.shiftKey && document.activeElement === first) { last.focus(); e.preventDefault(); }
    else if (!e.shiftKey && document.activeElement === last) { first.focus(); e.preventDefault(); }
  }
});
function journey(k) {
  S.ui.drawer = false; S.ui.dlg = null; S.ui.uac = null; S.ui.ask = null; S.ui.stripDismissed = null; S.ui.sqlLine = null;
  setScen({ j1: 'healthy', j2: 'stopped', j3: 'stopped', j4: 'sqlmissing', j5: 'healthy', j6: 'healthy' }[k]);
  if (k === 'j1') { render(); openDrawer(); }
  else if (k === 'j2') { S.ui.drawer = true; openDlg('web-a', ['overview'], 'open-weba'); }
  else if (k === 'j3') render();
  else if (k === 'j4') { S.ui.drawer = true; openDlg('web-a', ['overview', 'sql', 'sqlsetup'], 'open-weba'); }
  else if (k === 'j5') { S.ui.drawer = true; openDlg('web-a', ['installed'], 'open-weba'); }
  else if (k === 'j6') { S.ui.drawer = true; render(); setTimeout(() => { const b = document.querySelector('[data-key="why-web-e"]'); if (b) b.focus(); }, 30); }
}
function applyHash() {
  const h = location.hash.replace('#', '');
  S.ui.drawer = false; S.ui.dlg = null; S.ui.uac = null; S.ui.ask = null; S.ui.busy = null; S.ui.stripDismissed = null; S.ui.sqlLine = null; S.ui.toast = '';
  S.theme = /light/.test(h) ? 'light' : 'dark';
  if (h.startsWith('sc=')) {
    const [name, view] = h.slice(3).replace(/[;&]light/, '').split(':');
    S.opts = { clipBlocked: false, runMode: 'ok', portUnread: false, speed: 'fast', auto: true, autoMs: 10000 };
    setScen(SCEN[name] ? name : 'healthy');
    render();
    if (view === 'drawer') openDrawer();
    else if (view === 'status') { S.ui.drawer = true; openDlg('web-a', ['overview'], 'open-weba'); }
    else if (view === 'doctor') { S.ui.drawer = true; openDlg('web-a', ['overview'], 'open-weba'); openDoctor('status'); }
    else if (view === 'sql') { S.ui.drawer = true; openDlg('web-a', ['overview', 'sql', 'sqlsetup'], 'open-weba'); }
    else if (view === 'remote') { S.ui.drawer = true; openDlg('web-e', ['overview', 'remote'], 'why-web-e'); }
    return;
  }
  render();
}
window.addEventListener('hashchange', applyHash);
setInterval(autoTick, 1000);
document.addEventListener('DOMContentLoaded', () => {
  $('#pillg').addEventListener('click', () => { S.guide = true; render(); });
  setInterval(() => { if (!S.ui.dlg && !S.ui.drawer) return; render(); }, 30000);
  applyHash();
});
