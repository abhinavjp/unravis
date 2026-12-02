/* PROTOTYPE shim: real Homestretch UI files, real data captured 2026-12-02 ~19:33 UTC from the live app.
   Nothing here reaches a network. fetch() is answered from the captured data below; actions change nothing. */
(() => {
  const F = window.__FIXTURES__;
  // Scenario switch (prototype only, not part of the app): live = the real report; develop11 / gateMet = same data, counts changed to show the other states.
  const scenario = new URLSearchParams(location.search).get('state') || 'live';
  const sh = F.overview.shadow;
  if (scenario === 'develop11') { sh.streak = 11; sh.streakByBase = { develop: 11, master: 0 }; sh.gateMet = false; }
  if (scenario === 'gateMet') { sh.streak = 20; sh.streakByBase = { develop: 20, master: 20 }; sh.gateMet = true; }
  document.addEventListener('DOMContentLoaded', () => {
    const bar = document.createElement('div');
    bar.setAttribute('style', 'position:fixed;left:50%;bottom:10px;transform:translateX(-50%);z-index:99999;background:#222;color:#fff;font:12px/1.2 sans-serif;padding:6px 10px;border-radius:6px;display:flex;gap:10px;align-items:center;box-shadow:0 2px 8px rgba(0,0,0,.4)');
    const mk = (id, label) => '<a href="?state=' + id + '#/overview" style="color:' + (id === scenario ? '#7fe3a1' : '#fff') + ';text-decoration:' + (id === scenario ? 'underline' : 'none') + ';font-weight:' + (id === scenario ? '700' : '400') + '">' + label + '</a>';
    bar.innerHTML = '<b>PROTOTYPE</b> ' + mk('live', 'Real data now') + mk('develop11', 'Example: develop at 11') + mk('gateMet', 'Example: gate met');
    document.body.appendChild(bar); document.body.style.paddingBottom = '60px';
  });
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
  window.fetch = async (input, init) => {
    const url = new URL(typeof input === 'string' ? input : input.url, 'http://proto.local/');
    if (!url.pathname.startsWith('/api/')) return realFetch(input, init);
    const p = url.pathname.slice(5); const q = url.searchParams;
    if (init && init.method === 'POST') return json({ ok: true, message: 'Prototype: nothing was changed.' });
    if (p === 'ping' || p === 'bye') return json({ ok: true });
    if (p === 'run') { const r = F.runDetail[q.get('id')]; return r ? json(stamp(r)) : json({ error: 'This prototype holds only a few real runs and logs. The real app opens every one.' }, 404); }
    if (p === 'run/log') {
      const title = q.get('job') + ' / step ' + q.get('step');
      if (q.get('id') === '20261128-142153-pr493-ci' && title === F.log.title) return json(F.log);
      return json({ error: 'This prototype holds only a few real runs and logs. The real app opens every one.' }, 404);
    }
    if (p === 'ghrun' || p.startsWith('release') || p === 'log') return json({ error: 'Not part of the prototype data.' }, 404);
    if (F[p]) return json(stamp(F[p]));
    return json({ error: 'Not part of the prototype data.' }, 404);
  };
})();
