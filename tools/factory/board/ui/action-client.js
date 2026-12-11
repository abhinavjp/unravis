// Only planner actions carry the authority and evidence required by the server.
const busyActions = new Set(), refusedActions = new Map(), actionEvents = new Map();
const planAction = (id) => LIVE.details.plan.find((a) => a.id === id && !a.sample);
function planButton(a) {
  if (!a || a.sample || !['claude', 'auto'].includes(a.kind)) return '';
  const key = `${a.kind === 'claude' ? 'ask' : 'run'}:${a.id}`;
  const disabled = connectionLost || busyActions.has(key) || refusedActions.has(key);
  return `<button type="button" class="btn ${a.kind === 'claude' ? 'ask' : ''}" data-live-plan="${esc(a.id)}" ${disabled ? 'disabled' : ''}>${a.kind === 'claude' ? 'Ask Claude' : 'Run'}</button>${refusedActions.has(key) ? ` <span class="small">${esc(refusedActions.get(key))}</span>` : ''}`;
}
const planButtons = (item) => LIVE.details.plan.filter((a) => a.item === item).map(planButton).join(' ');
const actionId = (type, fields) => `${type.startsWith('ask') ? 'ask' : type}:${fields.actionId ?? (type === 'answer' ? `${fields.item}/${fields.round}` : fields.reason ?? type)}`;
const actionDisabled = (type, fields) => connectionLost || busyActions.has(actionId(type, fields)) || refusedActions.has(actionId(type, fields));
function loseConnection() {
  if (connectionLost) return;
  connectionLost = true;
  window.__render?.();
  document.querySelectorAll('[data-live-plan], [data-live-run], [data-live-confirm], [data-live-answer], [data-live-approve], #live-tell [type=submit]')
    .forEach((button) => { button.disabled = true; });
}
const plainReason = (reason) => {
  const text = typeof reason === 'string' ? reason : 'The server could not complete this action.';
  return text.replace(/^effective autonomy below level (\d+)$/i, 'This action needs autonomy level $1 or higher.')
    .replace(/^paused$/i, 'The factory is paused.');
};
function actionStatus(title, text, extra = '') {
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">${esc(title)}</h2>${dClose}</div><p role="status" data-testid="action-status">${esc(text)}</p>${extra}<div class="foot"><button type="button" class="btn quiet" data-close>Close</button></div>`, '#dlg-title');
  say(text);
}
async function postAction(type, fields, button) {
  if (connectionLost) return null;
  const identity = actionId(type, fields);
  if (busyActions.has(identity) || refusedActions.has(identity)) return null;
  busyActions.add(identity);
  actionEvents.set(identity, { title: identity, status: 'Working', message: 'Waiting for the server.' });
  const label = button?.textContent;
  if (button) { button.disabled = true; button.textContent = 'Working…'; }
  say('Working…');
  try {
    const response = await fetch(`/api/actions/${type}`, { method: 'POST', cache: 'no-store',
      headers: { 'Content-Type': 'application/json', 'x-board-token': window.__BOARD_TOKEN__ },
      body: JSON.stringify({ revision: window.__BOARD_REVISION__, key: crypto.randomUUID().toLowerCase(), ...fields }) });
    const data = await response.json();
    if (response.status === 409 && data.error === 'Stale revision') {
      // Reload, never replay the write. The next page announces why it changed.
      sessionStorage.setItem('board-stale', 'The board changed; look again');
      location.reload();
      return null;
    }
    if (!response.ok) {
      const reason = plainReason(data.error ?? data.result?.reason);
      actionEvents.set(identity, { title: identity, status: 'Refused', message: reason });
      if (response.status === 403) {
        refusedActions.set(identity, reason);
        window.__render?.();
      }
      actionStatus('Refused', reason);
      return null;
    }
    // The fresh snapshot and its revision are applied together: the page never shows data from one revision while the next action carries another.
    if (data.revision && data.snapshot) {
      window.__BOARD_REVISION__ = data.revision;
      Object.assign(LIVE, data.snapshot);
      if (RAW_READY && !projectionKnown(LIVE)) RAW_READY = false;
    }
    actionEvents.set(identity, { title: identity, status: type === 'ask-confirm' ? 'Queued' : 'Answered',
      message: type === 'ask-confirm' ? 'The request was queued. Later status is not read here.' : 'The server answered.' });
    return data;
  } catch {
    loseConnection();
    actionEvents.set(identity, { title: identity, status: 'Failed', message: 'The server did not answer.' });
    // The write may have happened: keep this control off until the page is reloaded, so it is never sent twice.
    refusedActions.set(identity, 'The server did not answer. Reload the board to see what happened.');
    actionStatus('Could not complete', 'The server did not answer. Reload the board to see what happened before trying again.');
    return null;
  } finally {
    busyActions.delete(identity);
    if (button && button.isConnected) { button.disabled = connectionLost || refusedActions.has(identity); button.textContent = label; }
    window.__render?.();
  }
}
async function openPlan(id, button) {
  const a = planAction(id);
  if (!a) return actionStatus('Unavailable', 'This action is not in the current plan.');
  if (a.kind === 'auto') {
    openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">${esc(a.why ?? 'Run')}</h2>${dClose}</div><h3>Command</h3><pre class="code">${esc(JSON.stringify(a.command, null, 2))}</pre><div class="foot"><button type="button" class="btn" data-live-run="${esc(a.id)}">Run now</button><button type="button" class="btn quiet" data-close>Cancel</button></div>`, '#dlg-title');
    return;
  }
  const data = await postAction('ask-preview', { actionId: id }, button);
  if (!data) return;
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">${esc(a.why ?? 'Ask Claude')}</h2>${dClose}</div><h3>What Claude will be told</h3><textarea id="dr-prompt" rows="9" readonly>${esc(data.prompt)}</textarea><p class="small">This is the exact request. It cannot be edited here.</p><div class="foot"><button type="button" class="btn ask" data-live-confirm="${esc(id)}" data-preview="${esc(data.preview)}">Send to Claude</button><button type="button" class="btn quiet" data-close>Cancel</button></div>`, '#dlg-title');
}
function composer() {
  const actions = LIVE.details.plan.filter((a) => a.kind === 'claude' && !a.sample);
  openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">Tell the factory or ask Claude</h2>${dClose}</div><h3>Ask Claude</h3><p class="small">Choose a request from the current plan. Typed questions are not supported by the server.</p>${actions.map((a) => `<p>${esc(a.why ?? a.id)} ${planButton(a)}</p>`).join('') || '<p>No Claude request is in the current plan.</p>'}<form id="live-tell"><label for="cp-type">What is this?</label><select id="cp-type"><option value="direction">Direction</option><option value="feedback">Feedback</option><option value="nudge">Nudge</option></select><label for="cp-text">What should happen?</label><textarea id="cp-text" rows="6" maxlength="2000" required></textarea><p class="small">Tell records this as a human touch; it does not start Claude.</p><div class="foot"><button type="submit" class="btn ask">Tell</button><button type="button" class="btn quiet" data-close>Cancel</button></div></form>`, '#dlg-title');
}
viewHelp = () => openDialog(`<div class="dh"><h2 id="dlg-title" tabindex="-1">How to read this page</h2>${dClose}</div><p>The board reads a snapshot of the factory. Action buttons send requests to the local server; requests and action records are saved in the factory request store. The decision page saves answers.</p><p>Hub load is a proxy, not your Claude quota. Cloud threads are not visible from this PC.</p><div class="foot"><button type="button" class="btn quiet" data-close>Close</button></div>`, '#dlg-title');
document.addEventListener('submit', async (e) => {
  const form = e.target;
  if (form.id !== 'live-tell') {
    // Prototype-only forms have no server equivalent.
    e.preventDefault(); e.stopImmediatePropagation();
    return;
  }
  e.preventDefault(); e.stopImmediatePropagation();
  if (connectionLost) return;
  const text = $('cp-text').value.trim();
  if (!text) return;
  const data = await postAction('tell', { reason: $('cp-type').value, text }, form.querySelector('[type=submit]'));
  if (data) actionStatus('Recorded', 'Your message was recorded as a human touch.');
}, true);
document.addEventListener('click', async (e) => {
  const target = e.target;
  const match = (s) => target.closest?.(s);
  let el;
  if (connectionLost && match('#ask, #tell, [data-begin], [data-live-plan], [data-live-run], [data-live-confirm], [data-live-answer], [data-live-approve]')) {
    e.preventDefault(); e.stopImmediatePropagation(); return;
  }
  if ((el = match('#ask, #tell, [data-begin]'))) {
    e.preventDefault(); e.stopImmediatePropagation(); composer(); return;
  }
  if ((el = match('[data-live-plan]'))) {
    e.preventDefault(); e.stopImmediatePropagation(); await openPlan(el.dataset.livePlan, el); return;
  }
  if ((el = match('[data-live-run]'))) {
    e.preventDefault(); e.stopImmediatePropagation();
    const data = await postAction('run', { actionId: el.dataset.liveRun }, el);
    if (data) {
      const result = data.result?.result;
      if (['skipped', 'wait', 'refused'].includes(result)) actionStatus('Not run', plainReason(data.result?.reason ?? 'The factory did not run this now.'));
      else actionStatus('Answered', plainReason(data.result?.reason ?? result ?? 'Done.'));
    }
    return;
  }
  if ((el = match('[data-live-confirm]'))) {
    e.preventDefault(); e.stopImmediatePropagation();
    const data = await postAction('ask-confirm', { actionId: el.dataset.liveConfirm, preview: el.dataset.preview }, el);
    if (data) actionStatus('Queued', 'Queued. The dispatcher can start it when ready.');
    return;
  }
  if ((el = match('[data-live-answer]'))) {
    e.preventDefault(); e.stopImmediatePropagation();
    const round = LIVE.details.rounds.find((r) => roundKey(r) === el.dataset.liveAnswer);
    if (!round) return;
    const data = await postAction('answer', { item: round.item, round: round.roundId }, el);
    if (data) {
      let url;
      try { const parsed = new URL(data.url); if (parsed.protocol === 'http:' && parsed.hostname === '127.0.0.1') url = parsed.href; } catch {}
      actionStatus('Answer', url ? 'The decision page is ready.' : 'The decision page could not be opened.',
        url ? `<p><a class="btn ask" href="${esc(url)}" target="_blank" rel="noopener">Open decision page</a></p>` : '');
    }
    return;
  }
  if (match('[data-approve-open]') && $('approve-confirm')) {
    e.preventDefault(); e.stopImmediatePropagation();
    $('approve-confirm').hidden = false; $('live-confirm')?.focus?.();
    return;
  }
  if (match('[data-approve-cancel]') && $('approve-confirm')) {
    e.preventDefault(); e.stopImmediatePropagation();
    $('approve-confirm').hidden = true;
    return;
  }
  if ((el = match('[data-live-approve]'))) {
    e.preventDefault(); e.stopImmediatePropagation();
    const a = planAction(el.dataset.liveApprove), confirm = $('live-confirm').value.trim();
    if (!a || !/^[a-f0-9]{8}$/.test(confirm)) return actionStatus('Approval', 'Type the first 8 characters of the build hash.');
    const data = await postAction('approve', { actionId: a.id, build: a.requestTemplate.build, confirm }, el);
    if (data) actionStatus('Answered', 'Approval recorded.');
    return;
  }
  if (match('[data-act], [data-send], [data-approve], [data-approve-open], [data-changes-open], [data-sim], [data-rst], [data-ack], [data-reset], [data-reset-confirm]')) {
    e.preventDefault(); e.stopImmediatePropagation();
    actionStatus('Unavailable', 'This control has no action in the current plan.');
  }
}, true);
