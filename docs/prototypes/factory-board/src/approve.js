// approve.js: the approval page and the dialogs (composer, action preview, screenshot viewer).
const rel = (p) => `../../../${p}`;
const copyBtn = (t, label = 'Copy') => `<button type="button" class="copy" data-copy="${esc(t)}" aria-label="${esc(label)}">Copy</button>`;
// the verdict for THIS build comes first; older reports are marked as older builds, never shown as a bare verdict
function reviewHtml(hash8) {
  const rv = B?.reviews ?? [], RS = B?.reviewStatus ?? { reports: {} }, rep = RS.reports ?? {};
  const link = (r) => `<a class="xl" href="${esc(rel(r.path))}" target="_blank" rel="noopener">${esc(r.title)}</a>`;
  const mine = rv.filter((r) => rep[r.title]);
  const older = rv.filter((r) => !rep[r.title]);
  const last = [...mine].reverse()[0], ls = last ? rep[last.title] : null;
  const lead = `<p class="verdict" data-testid="this-build-verdict"><b>This build (${esc(hash8)}): ${esc(RS.thisBuild?.status ?? 'not reviewed yet by an independent reader')}.</b> ${esc(RS.thisBuild?.text ?? '')}${ls ? ` The last independent review (${esc(last.title)}, of build ${esc(ls.build)}) said ${esc(ls.verdict)}: ${ls.blockers} blockers, ${ls.majors} majors, ${ls.minors} minors. This build fixes ${ls.majorsFixed} of ${ls.majors} majors and ${ls.minorsFixed} of ${ls.minors} minors.` : ''}</p>`;
  const tbl = mine.length ? `<div class="tscroll"><table class="tbl wide" data-testid="review-table"><caption class="vh">Independent reviews of this prototype and what happened to their findings</caption><thead><tr><th scope="col">Report</th><th scope="col">Build reviewed</th><th scope="col">Said then</th><th scope="col">Findings in this build</th></tr></thead><tbody>${mine.map((r) => { const x = rep[r.title]; return `<tr><th scope="row">${link(r)}</th><td><code>${esc(x.build)}</code> (an older build)</td><td>${esc(x.verdict)}: ${x.blockers} blockers, ${x.majors} majors, ${x.minors} minors</td><td>${chip(`${x.majorsFixed} of ${x.majors} majors fixed`, x.majorsFixed === x.majors ? 'green' : 'red')} ${chip(`${x.minorsFixed} of ${x.minors} minors fixed`, x.minorsFixed === x.minors ? 'green' : 'amber')}<span class="small">${esc(x.open ?? '')}</span></td></tr>`; }).join('')}</tbody></table></div>` : '';
  const old = older.length ? `<details class="orig"><summary>${older.length} reports on earlier builds (older builds, superseded)</summary><ul class="links">${older.map((r) => `<li>${link(r)} ${chip('older build, superseded', '')}<span class="small">Said then: ${esc(r.verdict)}. Its findings were about a build that no longer exists.${r.commit ? ' Commit ' + esc(r.commit.slice(0, 7)) + '.' : ' Not committed yet.'}</span></li>`).join('')}</ul></details>` : '';
  return `${lead}${more('Reviews of earlier builds and what became of their findings', `${tbl}${old}`, 'approve-reviews')}`;
}
function pageApprove(F, route) {
  const id = route.id, it = F.byId[id];
  if (!it) return `<h1 id="h1" tabindex="-1">Approval</h1><p class="empty">No item named ${esc(id ?? '')} on this screen. <a href="${H('overview')}">Back to the overview</a>.</p>`;
  const real = id === 'factory-complete';
  const ap = F.approvals[id], ch = F.changes[id];
  const hash = real ? B?.hash : null;
  const hash8 = hash ? hash.slice(0, 8) : 'sample-0000';
  const revision = real ? (B ? `<dl class="rev">
    <div><dt>Prototype file</dt><dd><code>${esc(B.rel)}</code></dd></div>
    <div><dt>Build hash (SHA-256)</dt><dd><code class="hash" data-testid="build-hash">${esc(B.hash)}</code> ${copyBtn(B.hash, 'Copy the build hash')}<span class="small">Computed at build time over this file with the build record removed. Check it with <code>node docs/prototypes/factory-board/verify-hash.mjs</code>.</span></dd></div>
    <div><dt>Built from git commit</dt><dd><code>${esc(B.commit)}</code> on ${esc(B.branch)}${B.dirty ? '. Files in docs/prototypes/factory-board had uncommitted changes when it was built; the hash identifies the exact content.' : '.'}<span class="small">The commit that stores this very file is the next one; a file cannot contain its own commit.</span></dd></div>
    <div><dt>Built</dt><dd>${esc(dayTime(B.builtAt))}</dd></div>
    <div><dt>Where it is</dt><dd>Relative: <code>${esc(B.rel)}</code><br>Absolute: <code>${esc(B.abs)}</code></dd></div>
    <div><dt>Open this exact build</dt><dd><a class="btn" href="${esc(B.fileName)}" target="_blank" rel="noopener">${icon('link', '', 13)}Open this prototype</a> <a class="xl" href="file:///${esc(B.abs.replace(/\\/g, '/'))}" target="_blank" rel="noopener">Absolute file link</a></dd></div></dl>
    <div class="tscroll"><table class="tbl"><caption class="vh">Documents approved with it</caption><thead><tr><th scope="col">Document</th><th scope="col">Path</th><th scope="col">Last commit</th><th scope="col">Lines</th></tr></thead><tbody>${(B.docs ?? []).map((d) => `<tr><th scope="row">${esc(d.name)}</th><td><a class="xl" href="${esc(rel(d.path))}" target="_blank" rel="noopener">${esc(d.path)}</a></td><td>${d.commit ? `<code>${esc(d.commit.slice(0, 9))}</code>` : '<span class="muted">not committed yet</span>'}</td><td>${d.lines ?? ''}</td></tr>`).join('')}</tbody></table></div>`
    : `<p class="warnline">${icon('fail', '', 14, 'var(--red)')}This copy has no build record (it was not built with <code>node build.mjs</code>), so there is no hash to approve. Do not approve it.</p>`)
    : `<p class="small">${chip('sample', 'amber')} No real build exists for this item. The revision below is invented.</p><dl class="rev"><div><dt>Build hash</dt><dd><code>sample-0000</code></dd></div></dl>`;
  const shots = B?.shots?.approval;
  const shotHtml = shots?.length ? `<p class="small">Taken by the build at ${esc(B?.builtAt ? dayTime(B.builtAt) : 'build time')}. The age text inside them (for example "about 4 h ago") was true at that moment, not now.</p><ul class="shots">${shots.map((s) => `<li><button type="button" class="shot" data-shot="approval|${s.vw}" aria-label="Open the ${s.vw} pixel wide screenshot full size"><img src="${s.thumb}" alt="Overview screen at ${s.vw} pixels wide" width="${s.tw}" height="${s.th}"><span>${s.vw} px</span></button></li>`).join('')}</ul>` : '<p class="empty">Screenshots are taken at build time and are not generated yet.</p>';
  const ck = B?.checks;
  const checks = ck ? `<div class="tscroll"><table class="tbl wide"><caption class="vh">Automatic checks run by the build, not a review</caption><thead><tr><th scope="col">Check</th><th scope="col">Result</th><th scope="col">What it covers</th></tr></thead><tbody>${ck.groups.map((g) => `<tr><th scope="row">${esc(g.name)}</th><td>${chip(`${g.pass} of ${g.total} passed`, g.pass === g.total ? 'green' : 'red')}</td><td>${esc(g.note)}</td></tr>`).join('')}</tbody></table></div><p class="small">From the last run of <code>test-prototype.mjs</code> (${esc(ck.date)}). This build holds that result, so it was made after the run; it differs from the tested build only by holding the result. A second full run on this exact file is recorded in ITERATION-2.md. The test file is in the same folder.</p>` : '<p class="empty">No test run is recorded yet. Run <code>node test-prototype.mjs</code>, then build again.</p>';
  const next = `<p class="next" data-testid="next-step"><b>What happens next:</b> nothing starts by itself yet. You tell the factory to begin wave 1 yourself.</p>`;
  const state = ap ? `<div class="done" data-testid="approved">${icon('ok', '', 16, 'var(--green)')}<span><b>Approved</b> by you at ${esc(dayTime(ap.at))}, revision <code>${esc(String(ap.rev).slice(0, 8))}</code>. Saved in this browser only. <b>Nothing starts by itself yet:</b> you tell the factory to begin wave 1.</span><button type="button" class="btn ask" data-begin ${F.disconnected ? 'disabled' : ''}>${icon('chat', '', 14)}Tell the factory to begin wave 1</button></div>` : ch ? `<p class="done" data-testid="changes">${icon('need', '', 16, 'var(--amber)')}<span><b>Changes requested:</b> ${esc(ch)}</span></p>` : '';
  const unlocks = [['The board', 'The read-only board can be built from the approved prototype (you ask for it)'], ['First build wave', 'Structured check results and the session reader can start (you start it)'], ['Spec review', 'The factory spec counts as accepted']];
  const bad = F.disconnected ? 'disabled' : '';
  const summary = real ? `<section class="plainsum" data-testid="approve-summary" aria-labelledby="h-sum"><h2 id="h-sum" class="sub">What you are deciding, in five lines</h2><ol>
    <li><b>What the factory does.</b> It moves each piece of work from idea to merge, using helper AI workers on this PC and on the shared hub, and shows you the state on this board.</li>
    <li><b>What you already answered (round R1).</b> Claude may run read-only live checks; the hub does the judging and this PC does the building; it may go up to level three without asking; it interrupts you only for decisions and problems; it keeps ten percent of Claude usage free for you.</li>
    <li><b>What it will not do.</b> Nothing starts by itself yet: the program that would move work along is not built, so you tell the factory when to begin.</li>
    <li><b>What this build is.</b> The simplified prototype you see here, not the real board. The page below says it has not been reviewed by an independent reader.</li>
    <li><b>What you decide.</b> Whether this spec and prototype are what you want built. Approving lets the read-only board and the first build wave be built.</li></ol></section>` : '';
  return `<h1 id="h1" tabindex="-1">${id === 'factory-complete' ? 'Approve the factory spec and prototype' : `Approve the prototype: ${esc(short(it.title, 5))}`}</h1>
  ${real && it.priorApproval && !ap ? `<p class="warnline" data-testid="prior-approval">${icon('need', '', 14, 'var(--amber)')}<span>You approved the earlier build ${esc(it.priorApproval.hash8)} on ${esc(dayTime(it.priorApproval.at))}. This build is simpler, so it needs your approval again.</span></p>` : ''}${state}${summary}${real ? reviewHtml(hash8) : ''}<p class="lede">${ap ? '' : 'Nothing is recorded until you press Approve and confirm.'}${F.disconnected ? ' The local server does not answer, so every button on this page is switched off.' : ''}</p>
  <div class="appr"><div class="apr-main">${more('Evidence: the exact build, screenshots and automatic checks', `
  <section aria-labelledby="h-rev"><h2 id="h-rev" class="sub">The exact revision</h2>${revision}</section>
  <section aria-labelledby="h-ev"><h2 id="h-ev" class="sub">Review evidence</h2>
  ${real ? `<p class="small">The verdict for this build and the reports on older builds are at the top of this page.</p><h3>Fidelity result</h3><p>${chip('not run', 'amber')} No fidelity attestation exists for this prototype. The fidelity check compares a built screen with an approved prototype, so it applies once the real board exists ${pk('W6')}.</p><h3>Screenshots of the overview</h3>${shotHtml}` : '<p>Sample item: no review files exist.</p>'}</section>
  ${real ? `<section aria-labelledby="h-ck"><h2 id="h-ck" class="sub">Automatic checks run by the build (not a review)</h2><p class="small">These are tests the build runs on itself. They show the page does what its author expected. They say nothing about whether a first-time reader understands it.</p>${checks}</section>` : ''}
  `, 'approve-evidence')}</div><aside class="apr-side" aria-label="Decision"><section aria-labelledby="h-rec"><h2 id="h-rec" class="sub">What approving records</h2>
  <dl class="rec"><div><dt>Item</dt><dd>${esc(it.item)}</dd></div><div><dt>Revision</dt><dd><code>${esc(hash ? hash.slice(0, 16) + '…' : 'sample-0000')}</code></dd></div><div><dt>Who</dt><dd>you</dd></div><div><dt>When</dt><dd>the moment you confirm</dd></div><div><dt>Check</dt><dd><code>owner-approved</code>, kind owner (only you can record it)</dd></div></dl>
  <h3>What it allows</h3><ul class="plain">${unlocks.map(([a, b]) => `<li><b>${a}</b> ${esc(b)}</li>`).join('')}</ul>${next}
  <p class="small">The checks <code>goldfish-review</code> and <code>fidelity-gate</code> stay open: nothing records them yet, because the automatic mover (conductor) is not built ${pk('W3')}.</p>
  <div class="foot" id="ap-foot">${ap ? `<button type="button" class="btn" disabled>Approved</button>` : `<button type="button" class="btn ask" data-approve-open data-fk="approve" ${F.disconnected || !(B || !real) ? 'disabled' : ''}>Approve</button>`}${ap || ch ? '' : `<button type="button" class="btn" data-changes-open data-fk="changes" ${bad}>Request changes</button>`}</div>
  ${ap || ch ? '' : `<div id="approve-confirm" class="confirm" data-testid="approve-confirm" role="group" aria-labelledby="ap-q" hidden><p id="ap-q" tabindex="-1"><b>Approve revision ${esc(hash8)}?</b></p><p class="small">This records your approval of this exact file (hash ${esc(hash8)}…). Afterwards nothing starts by itself: you tell the factory to begin wave 1 yourself. Only Reset can take the approval back.</p><div class="foot"><button type="button" class="btn ask" data-approve="${esc(id)}" data-fk="approve-yes">Yes, approve ${esc(hash8)}</button><button type="button" class="btn quiet" data-approve-cancel>Not yet</button></div></div>`}
  <form id="changes-form" data-item="${esc(id)}" hidden><label for="changes-reason">What should change? A reason is needed.</label><textarea id="changes-reason" rows="4" maxlength="1000" required placeholder="For example: show the approval page before the board."></textarea><p class="err" id="changes-err" role="alert" hidden>Write a reason first. It is needed so the factory knows what to change.</p><p class="small">1000 characters at most.</p><div class="foot"><button type="submit" class="btn ask">Send the request</button><button type="button" class="btn quiet" data-changes-cancel>Cancel</button></div></form>
  <p class="persist">${LS_OK ? 'Saved in this browser only.' : 'Could not save: this browser blocked storage.'}</p></section></aside></div>`;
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
    <p class="kind ${isRun ? 'run' : 'ask'}">${isRun ? icon('play', '', 14) + 'Run: a tool command' : icon('chat', '', 14) + 'Ask Claude: a draft request, nothing is sent'}</p><p>${esc(a.why)}</p>${list}
    ${isRun ? `<h3>Commands</h3><div class="cmds">${a.cmds.map((c) => `<span class="cmd"><code>${esc(c)}</code>${copyBtn(c, 'Copy this command')}</span>`).join('')}</div><p class="small">Nothing runs here. Copy a command to run it yourself, or save it to your list.</p>` : `<h3>What Claude will be told</h3><label class="vh" for="dr-prompt">Request text for Claude</label><textarea id="dr-prompt" rows="9" maxlength="4000">${esc(a.prompt)}</textarea><p class="small">You can edit this before saving. 4000 characters at most.</p>${saveNote(F)}`}
    <div class="foot"><button type="button" class="btn ${isRun ? '' : 'ask'}" data-send="${esc(id)}" ${F.disconnected ? 'disabled' : ''}>${isRun ? icon('play', '', 13) + 'Save this command to my list' : icon('chat', '', 14) + 'Save this request'}</button>${isRun ? '' : '<button type="button" class="btn" data-copyprompt>Copy prompt</button>'}<button type="button" class="btn quiet" data-close>Cancel</button></div>`, '#dlg-title');
}
function viewSaved(rid, kind) {
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Saved as ${esc(rid)}</h2>${dClose}</div><p data-testid="saved-note">${kind === 'run' ? 'Saved only. Nothing was run.' : 'Saved in this browser. Nothing was sent: no dispatcher exists yet to start it.'} It is listed under Activity.</p><div class="foot"><button type="button" class="btn" data-goto="${H('activity')}">Open Activity</button><button type="button" class="btn quiet" data-close>Close</button></div>`, '#dlg-title');
  say(`Saved as ${rid}. It is listed under Activity.`);
}
function viewReset() {
  const n = store.events.length;
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Reset this prototype?</h2>${dClose}</div>${n ? `<p>This clears the ${plural(n, 'thing', 'things')} you did here: approvals, answers, change requests and saved requests. The real data does not change.</p><div class="foot"><button type="button" class="btn danger" data-reset-confirm>Reset and clear ${plural(n, 'thing', 'things')}</button><button type="button" class="btn quiet" data-close>Keep them</button></div>` : '<p>There is nothing to reset: you have not done anything here yet.</p><div class="foot"><button type="button" class="btn quiet" data-close>Close</button></div>'}`, '#dlg-title');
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

function viewWhy(F) {
  const m = F.merged, v = F.verified.length, un = m.length - v;
  const withPr = m.filter((i) => i.links?.pr).length, rep = m.length - withPr;
  const failed = m.filter((i) => i.failed.length).length, notRec = m.filter((i) => i.truth !== 'verified' && !i.failed.length && i.notRec.length && !i.unproven.length).length;
  const unp = Math.max(0, un - failed - notRec);
  const parts = [];
  if (failed) parts.push(`${plural(failed, 'has', 'have')} a check that failed`);
  if (unp) parts.push(`${unp} passed a check only on paper, with no commit or evidence to open`);
  if (notRec) parts.push(`${notRec} have no checks recorded`);
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Delivered is not the same as proven</h2>${dClose}</div>
    <p>${v ? `${v} of ${m.length} delivered items are proven.` : `${m.length} items are delivered and none is proven.`} Proven means: every required check passed on the delivered commit, and the evidence can be opened.</p>
    <p>${withPr} of them have a pull request. ${rep} are only reported as delivered, with no pull request, so there is no date and no commit to check against.</p>
    ${parts.length ? `<p>Of the ${un} not proven: ${esc(parts.join('; '))}.</p>` : ''}
    <p class="small">Nothing here says the work is bad. It says the factory cannot show that it is good.</p>
    <div class="foot"><a class="btn" href="${H('evidence')}" data-goto="${H('evidence')}">Open Evidence</a><button type="button" class="btn quiet" data-close>Close</button></div>`);
}
function viewHelp() {
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">How to read this page</h2>${dClose}</div>
    <p class="pop-h"><b>What you are looking at</b></p>
    <ul class="plain"><li><b>Real data.</b> A frozen copy of the factory, captured on this PC. The time is under the top bar.</li><li><b>Sample.</b> Anything marked sample or shown in a preview state is invented.</li><li><b>Buttons.</b> They save in this browser only. Nothing is sent or run.</li></ul>
    <p class="pop-h"><b>Words</b></p>
    <ul class="plain"><li><b>Needs you.</b> The state when something waits in the To do list.</li><li><b>To do.</b> The list of things only you can do: a decision, an approval, a live test or a go-ahead.</li><li><b>Stuck.</b> Stopped and cannot go on by itself. Things that only wait for you are not counted here.</li><li><b>Delivered.</b> Reported as merged into the code. It is proven only when every required check passed and its evidence opens.</li><li><b>Check.</b> Something a work item must pass before it moves on.</li><li><b>Work item.</b> One piece of work the factory tracks, from idea to merge.</li><li><b>Hub workers.</b> The helper AI workers on the shared hub. Their load is a proxy, not your Claude quota.</li><li><b>Automatic mover (the conductor).</b> The planned program that moves items on by itself. Not built yet.</li></ul>
    <div class="foot"><button type="button" class="btn quiet" data-close>Close</button></div>`);
}
