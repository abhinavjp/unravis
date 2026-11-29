/* PROTOTYPE shim: real Homestretch UI files, real data captured 2026-11-28 ~15:00 UTC from the live app.
   Nothing here reaches a network. fetch() is answered from the captured data below.
   Only the machine actions (pause, resume, slots, wake, drain) change anything, and only in this page's memory (reload resets). */
(() => {
  const F = window.__FIXTURES__;
  const CAPTURE = Date.parse(F.overview.now);           // the moment the data was captured
  const OFF = CAPTURE - Date.now();                      // time moves on from there, so ages and elapsed timers look live
  const RealDate = Date;
  class ShiftDate extends RealDate {
    constructor(...a) { if (a.length) super(...a); else super(RealDate.now() + OFF); }
    static now() { return RealDate.now() + OFF; }
  }
  window.Date = ShiftDate;
  const json = (obj, status = 200) => new Response(JSON.stringify(obj), { status, headers: { 'Content-Type': 'application/json' } });
  const realFetch = window.fetch.bind(window);
  const stamp = (o) => (o && typeof o === 'object' && 'now' in o ? { ...o, now: new ShiftDate().toISOString().replace(/\.\d+Z$/, 'Z') } : o);
  // Prototype state of the machine: release (real now), busy, ready, pausing, held, hand, offline. SLOTS is the slot count you can change.
  let ST = 'release'; let SLOTS = 2; let HOLD_TIMER = 0;
  const STATES = { release: 'A release is running, both slots busy (real, now)', busy: 'Running, both slots busy', ready: 'Ready, a slot is free', pausing: 'Pausing: build finishing its current step', held: 'Paused, build on hold', hand: 'Paused by you (jobs finish, none start)', draining: 'Out of service soon (jobs finish, then it stops)', offline: 'Offline (agent not running)' };
  // Real numbers from the captured runs: the most jobs that ran at the same moment in one workflow.
  const widest = (() => {
    const by = {}; let n = 0;
    for (const [id, r] of Object.entries(F.runDetail)) {
      n++; const wf = id.replace(/^.*-(ci|fast-gate)$/, '$1') + '.yml';
      const ev = [];
      (r.jobs || []).forEach((j) => { if (j.start && j.end) { ev.push([Date.parse(j.start), 1], [Date.parse(j.end), -1]); } });
      ev.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
      let cur = 0, max = 0; ev.forEach((e) => { cur += e[1]; if (cur > max) max = cur; });
      if (!by[wf] || max > by[wf]) by[wf] = max;
    }
    const top = Object.entries(by).sort((a, b) => b[1] - a[1])[0] || ['ci.yml', 1];
    return { check: top[0], jobs: Math.max(1, top[1]), runs: n };
  })();
  const SPECS = { logicalCores: 32, ramGb: 63.7, freeDiskGb: 337.7, minFreeGb: 10 };
  const patch = (o) => {
    const c = JSON.parse(JSON.stringify(o));
    const paused = ST === 'release' || ST === 'hand' || ST === 'pausing' || ST === 'held';
    const by = ST === 'release' ? 'release' : paused ? 'file' : '';
    const hold = ST === 'held' ? 'held' : ST === 'pausing' ? 'pausing' : 'none';
    const running = ST === 'offline' ? 0 : ST === 'ready' ? 1 : 2;
    const waiting = ((F.queue && F.queue.queued) || c.queued || []).length;
    const advice = { recommended: Math.max(1, Math.min(SPECS.logicalCores, Math.floor(SPECS.logicalCores / widest.jobs))), cores: SPECS.logicalCores, widest: widest.jobs, widestCheck: widest.check, fromRuns: widest.runs, waiting };
    const fix = (m) => { if (!m || m.name !== 'local') return; m.state = ST === 'offline' ? 'gone' : ST === 'draining' ? 'draining' : paused ? 'paused' : 'ready'; m.drainAsked = ST === 'draining'; m.pausedBy = by; m.buildHold = hold; m.slots = SLOTS; m.running = running; m.specs = SPECS; m.advice = advice; if (Array.isArray(m.jobs)) m.jobs = ST === 'offline' ? [] : ST === 'ready' ? m.jobs.slice(0, 1) : m.jobs; if (ST === 'offline') { m.seenAgo = '4 minutes'; m.lastSeen = new ShiftDate(RealDate.now() + OFF - 240000).toISOString(); m.self = true; } };
    if (Array.isArray(c.running)) c.running = ST === 'offline' ? [] : ST === 'ready' ? c.running.slice(0, 1) : c.running;
    if (c.counts && typeof c.counts.running === 'number') c.counts.running = running;
    if (c.agents) c.agents.forEach(fix);
    if (c.machines) c.machines.forEach(fix);
    if (c.paused !== undefined && !c.machines) { c.paused = ST === 'hand' || ST === 'pausing' || ST === 'held'; if (c.paused) c.pausedReason = 'paused by hand'; }
    if (c.queued && ST === 'offline') c.queued.forEach((r) => { if (r.why) r.why = { code: 'offline', text: 'the machine that may run it is offline: local', machines: ['local'] }; });
    else if (c.queued && !paused) c.queued.forEach((r) => { if (r.why) r.why = ST === 'ready' ? { code: 'ready', text: 'a slot is free on local', machines: ['local'] } : { code: 'busy', text: 'the machines that may run it have no free slot: local', machines: ['local'] }; });
    if (c.policy && c.policy.machines) c.policy.machines.forEach(fix);
    return c;
  };
  const withState = (p, o) => (p === 'overview' || p === 'policy' || p === 'queue' || p === 'machines') ? patch(o) : o;
  const bar = () => {
    const st = document.createElement('style');
    st.textContent = '.protobar{position:fixed;left:12px;bottom:12px;z-index:99;background:#1c1f26;color:#eee;font:13px/1.4 system-ui,sans-serif;padding:8px 10px;border-radius:8px;box-shadow:0 2px 12px #0006;max-width:340px}.protobar b{display:block;margin-bottom:4px}.protobar select{width:100%;font:inherit;padding:4px;color:#111;background:#fff}.protobar small{display:block;opacity:.75;margin-top:4px}';
    document.head.appendChild(st);
    const d = document.createElement('div'); d.className = 'protobar';
    d.innerHTML = '<b>PROTOTYPE: pretend the machine is&hellip;</b><select id="protoSt">' + Object.entries(STATES).map(([k, v]) => `<option value="${k}">${v}</option>`).join('') + '</select><small>Buttons change this page only. Reload resets.</small>';
    document.body.appendChild(d);
    d.querySelector('select').addEventListener('change', (e) => { ST = e.target.value; clearTimeout(HOLD_TIMER); const dm = document.querySelector('[data-ops=dismiss]'); if (dm) dm.click(); location.hash = location.hash || '#/machines'; document.dispatchEvent(new Event('visibilitychange')); setTimeout(() => window.Data && Data.refreshOps && Data.refreshOps(), 0); });
  };
  const sync = (v) => { ST = v; const sel = document.getElementById('protoSt'); if (sel) sel.value = v; };
  addEventListener('DOMContentLoaded', bar);
  window.fetch = async (input, init) => {
    const url = new URL(typeof input === 'string' ? input : input.url, 'http://proto.local/');
    if (!url.pathname.startsWith('/api/')) return realFetch(input, init);
    const p = url.pathname.slice(5); const q = url.searchParams;
    if (init && init.method === 'POST') {
      const id = decodeURIComponent(p.replace(/^action\//, ''));
      const body = (() => { try { return JSON.parse((init && init.body) || '{}'); } catch (e) { return {}; } })();
      const args = body.args || body;
      const refresh = () => { document.dispatchEvent(new Event('visibilitychange')); setTimeout(() => window.Data && Data.refreshOps && Data.refreshOps(), 0); };
      if (id === 'queue.pause') { sync('hand'); return json({ ok: true, message: 'Queue paused.' }); }
      if (id === 'machines.pause') {
        clearTimeout(HOLD_TIMER);
        if (args.holdRunning && ST !== 'offline') { sync('pausing'); HOLD_TIMER = setTimeout(() => { if (ST === 'pausing') { sync('held'); refresh(); } }, 2500); }
        else sync('hand');
        return json({ ok: true, message: 'Machine paused.' });
      }
      if (id === 'machines.resume') { clearTimeout(HOLD_TIMER); sync('busy'); return json({ ok: true, message: 'Machine resumed.' }); }
      if (id === 'machines.drain') { clearTimeout(HOLD_TIMER); sync('draining'); HOLD_TIMER = setTimeout(() => { if (ST === 'draining') { sync('offline'); refresh(); } }, 8000); return json({ ok: true, message: 'Draining.' }); }
      if (id === 'queue.resume') { sync('busy'); return json({ ok: true, message: 'Queue resumed.' }); }
      if (id === 'machines.start') { setTimeout(() => { sync('ready'); document.dispatchEvent(new Event('visibilitychange')); setTimeout(() => window.Data && Data.refreshOps && Data.refreshOps(), 0); }, 3500); return json({ ok: true, message: 'Starting the agent.' }); }
      if (id === 'machines.slots') { const n = Number(JSON.parse((init && init.body) || '{}').args?.slots ?? JSON.parse((init && init.body) || '{}').slots); if (Number.isInteger(n) && n >= 1 && n <= SPECS.logicalCores) { SLOTS = n; return json({ ok: true, message: 'Slots changed.' }); } return json({ ok: false, error: 'Enter a whole number from 1 to ' + SPECS.logicalCores + '.' }, 400); }
      return json({ ok: true, message: 'Prototype: nothing was changed.' });
    }
    if (p === 'ping' || p === 'bye') return json({ ok: true });
    if (p === 'run') { const r = F.runDetail[q.get('id')]; return r ? json(stamp(r)) : json({ error: 'This run is not part of the prototype data.' }, 404); }
    if (p === 'run/log') {
      const title = q.get('job') + ' / step ' + q.get('step');
      if (q.get('id') === '20261128-142153-pr493-ci' && title === F.log.title) return json(F.log);
      return json({ error: 'This step’s log was not captured.' }, 404);
    }
    if (p === 'ghrun' || p.startsWith('release') || p === 'log') return json({ error: 'Not part of the prototype data.' }, 404);
    if (F[p]) return json(withState(p, stamp(F[p])));
    return json({ error: 'Not part of the prototype data.' }, 404);
  };
})();
