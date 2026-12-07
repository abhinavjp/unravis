// approve.js: the approval page and the dialogs (composer, action preview, screenshot viewer).
const rel = (p) => `../../../${p}`;
const copyBtn = (t, label = 'Copy') => `<button type="button" class="copy" data-copy="${esc(t)}" aria-label="${esc(label)}">Copy</button>`;
function pageApprove(F, route) {
  const id = route.id, it = F.byId[id];
  if (!it) return `<h1 id="h1" tabindex="-1">Approval</h1><p class="empty">No item named ${esc(id ?? '')} on this screen. <a href="${H('overview')}">Back to the overview</a>.</p>`;
  const real = id === 'factory-complete';
  const ap = F.approvals[id], ch = F.changes[id];
  const hash = real ? B?.hash : null;
  const revision = real ? (B ? `<dl class="rev">
    <div><dt>Prototype file</dt><dd><code>${esc(B.rel)}</code></dd></div>
    <div><dt>Build hash (SHA-256)</dt><dd><code class="hash" data-testid="build-hash">${esc(B.hash)}</code> ${copyBtn(B.hash, 'Copy the build hash')}<span class="small">Computed at build time over this file with the build record removed. Check it with <code>node docs/prototypes/factory-board/verify-hash.mjs</code>.</span></dd></div>
    <div><dt>Built from git commit</dt><dd><code>${esc(B.commit)}</code> on ${esc(B.branch)}${B.dirty ? '. Files in docs/prototypes/factory-board had uncommitted changes when it was built; the hash identifies the exact content.' : '.'}<span class="small">The commit that stores this very file is the next one; a file cannot contain its own commit.</span></dd></div>
    <div><dt>Built</dt><dd>${esc(dayTime(B.builtAt))}</dd></div>
    <div><dt>Where it is</dt><dd>Relative: <code>${esc(B.rel)}</code><br>Absolute: <code>${esc(B.abs)}</code></dd></div>
    <div><dt>Open this exact build</dt><dd><a class="btn" href="${esc(B.fileName)}" target="_blank" rel="noopener">${icon('link', '', 13)}Open this prototype</a> <a class="xl" href="file:///${esc(B.abs.replace(/\\/g, '/'))}" target="_blank" rel="noopener">Absolute file link</a></dd></div></dl>
    <div class="tscroll"><table class="tbl"><caption class="vh">Documents approved with it</caption><thead><tr><th scope="col">Document</th><th scope="col">Path</th><th scope="col">Last commit</th><th scope="col">Lines</th></tr></thead><tbody>${(B.docs ?? []).map((d) => `<tr><th scope="row">${esc(d.name)}</th><td><a class="xl" href="${esc(rel(d.path))}" target="_blank" rel="noopener">${esc(d.path)}</a></td><td><code>${esc((d.commit || 'uncommitted').slice(0, 9))}</code></td><td>${d.lines ?? ''}</td></tr>`).join('')}</tbody></table></div>`
    : `<p class="warnline">${icon('fail', '', 14, 'var(--red)')}This copy has no build record (it was not built with <code>node build.mjs</code>), so there is no hash to approve. Do not approve it.</p>`)
    : `<p class="small">${chip('sample', 'amber')} No real build exists for this item. The revision below is invented.</p><dl class="rev"><div><dt>Build hash</dt><dd><code>sample-0000</code></dd></div></dl>`;
  const rv = B?.reviews ?? [];
  const rvGroup = (g) => rv.filter((r) => r.group === g).map((r) => `<li><a class="xl" href="${esc(rel(r.path))}" target="_blank" rel="noopener">${esc(r.title)}</a><span class="small">${esc(r.verdict)}${r.commit ? ' . ' + esc(r.commit.slice(0, 7)) : ' . uncommitted'}</span></li>`).join('');
  const shots = B?.shots?.approval;
  const shotHtml = shots?.length ? `<ul class="shots">${shots.map((s) => `<li><button type="button" class="shot" data-shot="approval|${s.vw}" aria-label="Open the ${s.vw} pixel wide screenshot full size"><img src="${s.thumb}" alt="Overview screen at ${s.vw} pixels wide" width="${s.tw}" height="${s.th}"><span>${s.vw} px</span></button></li>`).join('')}</ul>` : '<p class="empty">Screenshots are taken at build time and are not generated yet.</p>';
  const ck = B?.checks;
  const checks = ck ? `<div class="tscroll"><table class="tbl wide"><caption class="vh">Deterministic checks</caption><thead><tr><th scope="col">Check</th><th scope="col">Result</th><th scope="col">What it covers</th></tr></thead><tbody>${ck.groups.map((g) => `<tr><th scope="row">${esc(g.name)}</th><td>${chip(`${g.pass} of ${g.total} passed`, g.pass === g.total ? 'green' : 'red')}</td><td>${esc(g.note)}</td></tr>`).join('')}</tbody></table></div><p class="small">From the last run of <code>test-prototype.mjs</code> (${esc(ck.date)}). This build contains that result, so it was made after the run; it differs from the tested build only by holding the result. A second full run on this exact file is recorded in ITERATION-2.md. The test file is in the same folder.</p>` : '<p class="empty">No test run is recorded yet. Run <code>node test-prototype.mjs</code>, then build again.</p>';
  const state = ap ? `<p class="done" data-testid="approved">${icon('ok', '', 16, 'var(--green)')}<span><b>Approved</b> by you at ${esc(dayTime(ap.at))}, revision <code>${esc(String(ap.rev).slice(0, 16))}</code>. Saved in this browser only.</span></p>` : ch ? `<p class="done" data-testid="changes">${icon('need', '', 16, 'var(--amber)')}<span><b>Changes requested:</b> ${esc(ch)}</span></p>` : '';
  const unlocks = [['The board', 'The read-only board is built from the approved prototype'], ['First build wave', 'Structured check results and the session reader can start'], ['Spec review', 'The factory spec counts as accepted']];
  return `<h1 id="h1" tabindex="-1">${id === 'factory-complete' ? 'Approve the factory spec and prototype' : `Approve the prototype: ${esc(short(it.title, 5))}`}</h1>
  <p class="lede">Read what you are approving, look at the exact build, then decide. ${ap ? '' : 'Nothing is recorded until you press Approve.'}</p>${state}
  <div class="appr"><div class="apr-main">
  <section aria-labelledby="h-rev"><h2 id="h-rev" class="sub">The exact revision</h2>${revision}</section>
  <section aria-labelledby="h-ev"><h2 id="h-ev" class="sub">Review evidence</h2>
  ${real ? `<h3>Independent evaluator reports</h3><ul class="links">${rvGroup('evaluator') || '<li>none found</li>'}</ul><h3>First-time-reader (goldfish) reviews</h3><ul class="links">${rvGroup('goldfish') || '<li>none found</li>'}</ul><h3>Design gate</h3><ul class="links">${rvGroup('design') || '<li>none found</li>'}</ul><h3>Fidelity result</h3><p>${chip('not run', 'amber')} No fidelity attestation exists for this prototype. The fidelity check compares a built screen with an approved prototype, so it applies once the real board exists ${pk('W6')}.</p><h3>Screenshots of the overview</h3>${shotHtml}<h3>Deterministic checks</h3>${checks}` : '<p>Sample item: no review files exist.</p>'}</section>
  </div><aside class="apr-side" aria-label="Decision"><section aria-labelledby="h-rec"><h2 id="h-rec" class="sub">What approving records</h2>
  <dl class="rec"><div><dt>Item</dt><dd>${esc(it.item)}</dd></div><div><dt>Revision</dt><dd><code>${esc(hash ? hash.slice(0, 16) + '…' : 'sample-0000')}</code></dd></div><div><dt>Who</dt><dd>you</dd></div><div><dt>When</dt><dd>the moment you press Approve</dd></div><div><dt>Check</dt><dd><code>owner-approved</code>, kind owner (only you can record it)</dd></div></dl>
  <h3>What it unblocks</h3><ul class="plain">${unlocks.map(([a, b]) => `<li><b>${a}</b> ${esc(b)}</li>`).join('')}</ul>
  <p class="small">The checks <code>goldfish-review</code> and <code>fidelity-gate</code> stay open: nothing records them yet, because the conductor is not built ${pk('W3')}.</p>
  <div class="foot">${ap ? `<button type="button" class="btn" disabled>Approved</button>` : `<button type="button" class="btn ask" data-approve="${esc(id)}" data-fk="approve" ${F.disconnected || !(B || !real) ? 'disabled' : ''}>Approve</button>`}${ap || ch ? '' : `<button type="button" class="btn" data-changes-open data-fk="changes" ${F.disconnected ? 'disabled' : ''}>Request changes</button>`}</div>
  <form id="changes-form" data-item="${esc(id)}" hidden><label for="changes-reason">What should change? A reason is needed.</label><textarea id="changes-reason" rows="4" maxlength="1000" required placeholder="For example: show the approval page before the board."></textarea><p class="err" id="changes-err" role="alert" hidden>Write a reason first. It is needed so the factory knows what to change.</p><p class="small">1000 characters at most.</p><div class="foot"><button type="submit" class="btn ask">Send the request</button><button type="button" class="btn quiet" data-changes-cancel>Cancel</button></div></form>
  <p class="persist">${LS_OK ? 'Saved in this browser only.' : 'Could not save: this browser blocked storage.'} The real build writes <code>.forge/${esc(id)}/</code> files and the decision file. <button type="button" class="btn quiet" data-reset>Reset prototype state</button></p></section></aside></div>`;
}

// ---------- dialogs ----------
const dlg = () => $('dlg');
let DLG = false, GOTO = null;
const dClose = `<button type="button" class="x" data-close aria-label="Close this panel">${icon('close', '', 16)}</button>`;
// Back closes an open dialog: opening one adds a history entry, and a popstate closes it
function openDialog(html, focusSel) {
  const d = dlg(); d.innerHTML = html;
  if (!d.open) { d.showModal(); if (!DLG) { try { history.pushState({ dlg: 1 }, '', location.href); DLG = true; } catch { DLG = false; } } }
  (d.querySelector(focusSel || 'h2') ?? d).focus?.();
}
function closeDialog() { const d = dlg(); if (d.open) d.close(); }
dlg().addEventListener('close', () => { dlg().innerHTML = ''; if (DLG) { DLG = false; if (history.state?.dlg) history.back(); } });
const lanesText = (F) => (F.usageKnown ? `5 h ${F.usage.five}% / 7 d ${F.usage.week}%${F.usageSample ? ' (sample)' : ''}` : F.usage.week != null ? `unknown, the hub does not answer (last known 5 h ${F.usage.five}% / 7 d ${F.usage.week}%, ${capAgeNow()} ago)` : 'unknown');
const saveNote = (F) => (F.disconnected ? `<p class="warnline" role="alert">${icon('fail', '', 14, 'var(--red)')}<span><b>This cannot be saved right now.</b> The local server does not answer, so the request would be lost. Reload this page when the server is back.</span></p>` : `<p class="guard">${icon('pause', '', 15)}<span>Nothing is sent or run from this prototype. Saving only adds the request to your list under Activity, in this browser. The real build would hand it to a dispatcher (not built ${pk('W8')}) that holds requests while the hub lanes are above 90%. Hub lanes now: ${lanesText(F)}; this is a proxy and not your quota.</span></p>`);
function viewAction(id, F) {
  const a = ACT[id]; if (!a) return;
  const isRun = a.kind === 'run';
  const list = a.list ? `<details class="dl"><summary>${plural(a.list.length, 'item', 'items')} included</summary><ul>${a.list.map((t) => `<li>${esc(t)}</li>`).join('')}</ul></details>` : '';
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">${esc(a.title)}</h2>${dClose}</div>
    <p class="kind ${isRun ? 'run' : 'ask'}">${isRun ? icon('play', '', 14) + 'Run: a tool command' : icon('chat', '', 14) + 'Ask Claude: handed to a Claude session'}</p><p>${esc(a.why)}</p>${list}
    ${isRun ? `<h3>Commands</h3><div class="cmds">${a.cmds.map((c) => `<span class="cmd"><code>${esc(c)}</code>${copyBtn(c, 'Copy this command')}</span>`).join('')}</div><p class="small">Nothing runs here. Copy a command to run it yourself, or save it to your list.</p>` : `<h3>What Claude will be told</h3><label class="vh" for="dr-prompt">Request text for Claude</label><textarea id="dr-prompt" rows="9" maxlength="4000">${esc(a.prompt)}</textarea><p class="small">You can edit this before saving. 4000 characters at most.</p>${saveNote(F)}`}
    <div class="foot"><button type="button" class="btn ${isRun ? '' : 'ask'}" data-send="${esc(id)}" ${F.disconnected ? 'disabled' : ''}>${isRun ? icon('play', '', 13) + 'Save this command to my list' : icon('chat', '', 14) + 'Save this request'}</button>${isRun ? '' : '<button type="button" class="btn" data-copyprompt>Copy prompt</button>'}<button type="button" class="btn quiet" data-close>Cancel</button></div>`, '#dlg-title');
}
function viewSaved(rid, kind) {
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Saved as ${esc(rid)}</h2>${dClose}</div><p data-testid="saved-note">${kind === 'run' ? 'Saved only. Nothing was run.' : 'Saved in this browser. Nothing was sent: no dispatcher exists yet to start it.'} It is listed under Activity.</p><div class="foot"><button type="button" class="btn" data-goto="${H('activity')}">Open Activity</button><button type="button" class="btn quiet" data-close>Close</button></div>`, '#dlg-title');
  say(`Saved as ${rid}. It is listed under Activity.`);
}
function viewReset() {
  const n = store.events.length;
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Reset this prototype?</h2>${dClose}</div>${n ? `<p>This clears the ${plural(n, 'thing', 'things')} you did here: approvals, answers, change requests and saved requests. The real data does not change.</p><div class="foot"><button type="button" class="btn danger" data-reset-confirm>Reset, clear ${n}</button><button type="button" class="btn quiet" data-close>Keep them</button></div>` : '<p>There is nothing to reset: you have not done anything here yet.</p><div class="foot"><button type="button" class="btn quiet" data-close>Close</button></div>'}`, '#dlg-title');
}
function viewComposer(F, seed = '') {
  const opts = ['<option value="">The whole factory</option>', ...F.items.map((i) => `<option value="${esc(i.item)}">${esc(short(i.title, 8))}</option>`)].join('');
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Tell the factory or ask Claude</h2>${dClose}</div>
    <form id="composer"><label for="cp-type">What is this?</label><select id="cp-type"><option value="question">Question for Claude</option><option value="direction">Direction (what to build next)</option><option value="feedback">Feedback</option><option value="nudge">Nudge (something looks stuck)</option></select>
    <label for="cp-about">About</label><select id="cp-about">${opts}</select>
    <label for="cp-text">What should happen?</label><textarea id="cp-text" rows="6" maxlength="2000" placeholder="For example: why is the slowest pull request check so slow?">${esc(seed)}</textarea><p class="err" id="cp-err" role="alert" hidden>Write something first.</p><p class="small">2000 characters at most.</p>
    ${saveNote(F)}
    <div class="foot"><button type="submit" class="btn ask" ${F.disconnected ? 'disabled' : ''}>${icon('chat', '', 14)}Save request</button><button type="button" class="btn quiet" data-close>Cancel</button></div></form>`, '#cp-text');
}
function viewShot(src, label) { openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">${esc(label)}</h2>${dClose}</div><div class="imgwrap"><img src="${src}" alt="${esc(label)}"></div>`, '#dlg-title'); }
function viewCell(key) {
  const M = B.matrix; const [s, st] = key.split('|');
  const sc = M.screens.find((x) => x.key === s), stt = M.states.find((x) => x.key === st);
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">${esc(sc.label)}, ${esc(stt.label)}</h2>${dClose}</div><p class="small">Screenshots taken at build time with a headless browser, one per width.</p><ul class="shots">${M.viewports.map((v) => { const c = B.shots?.cells?.[`${s}|${st}|${v}`]; return c ? `<li><button type="button" class="shot" data-shot="cell|${s}|${st}|${v}" aria-label="Open the ${v} pixel wide screenshot full size"><img src="${c.thumb}" alt="${esc(sc.label)} in state ${esc(stt.label)} at ${v} pixels" width="${c.tw}" height="${c.th}"><span>${v} px</span></button></li>` : `<li class="noshot"><span>${v} px: ${M.planned[`${s}|${st}|${v}`] ? 'not generated yet' : 'not covered'}</span></li>`; }).join('')}</ul>`, '#dlg-title');
}
