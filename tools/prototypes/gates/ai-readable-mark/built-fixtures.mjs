// The built side's answers: the prototype's invented data (its seed() and catalog()) served on /api/ai-readable. Nothing reaches a key
// keeper, Windows or a database. Keep in step with the prototype's script.
export const NOW = '2026-12-28T15:00:00Z'; // the time at which every "N days ago" of the prototype matches its "Allowed ..." date
const DBS = ['uae', 'ksa', 'uk', 'in', 'sg', 'de'].flatMap((r) => ['01', '02', '03', '04', '05', '06'].map((n) => `audit_${r}_${n}`));
const catalog = (id) => ({
  databases: id === 'pay' ? DBS.map((database, i) => ({ database, collections: i === 34 ? ['events'] : i === 35 ? [] : i < 8 ? ['api_audit', 'events'] : ['api_audit'] }))
    : id === 'ord' ? [{ database: 'orders', collections: ['audit'] }]
      : id === 'bil' ? ['billing', 'billing_archive'].map((database) => ({ database, collections: ['api_audit'] }))
        : [{ database: 'audit', collections: ['api_audit'] }]
});
const ago = (days) => new Date(Date.parse(NOW) - days * 86400000).toISOString();
const mark = (status, databases, collection, reads, markedAt, change) => ({ status, databases, collection, reads, markedAt, change });
const off = { status: 'off', databases: undefined, collection: undefined, reads: undefined, markedAt: undefined, change: undefined };

export function seed(state) {
  let rows = [
    { id: 'pay', label: 'Audit cluster (live)', user: 'audit_reader', ...mark('on', DBS.slice(0, 34), 'api_audit', ['analyze', 'slowest', 'coverage', 'stats'], '2026-11-17T14:02:00Z', 3) },
    { id: 'ord', label: 'Orders audit (live)', user: 'orders_read', ...off },
    { id: 'bil', label: 'Billing audit (UK)', user: 'billing_read', ...mark('stale', ['billing'], 'api_audit', ['analyze', 'slowest'], '2026-12-02T08:40:00Z', 4) }
  ].map((r) => ({ ...r, fingerprint: 'a'.repeat(64) }));
  if (state === 'off') rows = rows.map((r) => ({ ...r, ...off }));
  if (state === 'on') rows = rows.map((r) => ({ ...r, status: 'on', databases: r.databases ?? ['orders'], collection: r.collection ?? 'audit', reads: r.reads ?? ['analyze', 'coverage'], markedAt: r.markedAt ?? ago(0.125), change: r.change ?? 5 }));
  if (state === 'partly') rows[0] = { ...rows[0], databases: ['audit_uae_01', 'audit_uae_02', 'audit_ksa_01'] };
  if (state === 'stale') rows = [rows[2]];
  if (state === 'orphan') rows.push({ id: 'gone', label: '', ...mark('orphan', ['hr'], 'audit', ['coverage'], '2026-10-01T10:05:00Z', 2) });
  if (state === 'many') {
    for (let i = 1; i <= 37; i++) {
      rows.push({
        id: 'm' + i, label: i === 1 ? 'Test <img src=x onerror=alert(1)> \u202Egnp.exe' : `Tenant ${String(i).padStart(2, '0')} audit`, user: 'audit_reader', fingerprint: 'd'.repeat(64),
        ...(i % 5 === 0 ? mark('on', ['audit'], 'api_audit', ['analyze'], ago(i), 2) : off)
      });
    }
  }
  // "busy" keeps what was read a moment ago, as the server does.
  if (['down', 'unreadable', 'old', 'nokeeper', 'demo'].includes(state)) rows = rows.map((r) => ({ ...r, ...off, status: 'unk' }));
  if (state === 'none') rows = [];
  return {
    state: ['down', 'unreadable', 'old', 'nokeeper', 'demo', 'busy'].includes(state) ? state : 'ok',
    generation: 5,
    // "full": the banner needs the limit reached with the three invented connections, so the limit is the two that are allowed.
    limit: state === 'full' ? 2 : 64,
    connections: rows,
    notForAi: ['none', 'stale', 'many'].includes(state) ? [] : ['Reports SQL']
  };
}

const json = (body, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) });

export async function configureBuilt(page, fixture) {
  await page.clock.setFixedTime(new Date(NOW));
  let list = seed(fixture.state);
  if (fixture.flow && fixture.flow !== 'take') list.connections[0] = { ...list.connections[0], ...off };
  // The prototype's "pretend to be Windows" box is hidden, so there Windows never answers a path's own change. Here too: only the one
  // change that leads to the fixture's step is answered; every later one stays at "Waiting for Windows".
  let answers = fixture.state === 'denied' || ['cancelled', 'failed', 'unknown', 'done'].includes(fixture.flow) ? 1 : 0;
  // "Try again" after a failed listing is looked at while it is asking, as the prototype's is: a listing asked by that button is never
  // answered, one asked by opening the panel fails.
  await page.addInitScript(() => document.addEventListener('click', (event) => {
    const button = event.target.closest?.('button');
    if (button) window.fidelityRetry = button.textContent.trim() === 'Try again';
  }, true));
  await page.route('**/api/ai-readable**', async (route) => {
    const request = route.request(), url = new URL(request.url());
    const id = url.pathname.split('/api/ai-readable/')[1]?.split('/')[0];
    if (url.pathname.endsWith('/databases')) {
      if (fixture.dbs === 'loading') return; // never answered: the step stays "Asking the server"
      if (fixture.dbs === 'error') return await page.evaluate(() => window.fidelityRetry) ? undefined : route.fulfill({ ...json({ error: 'Could not list the databases. Nothing changed.' }, 502), headers: { 'x-fidelity-expected': 'the fixture' } });
      return route.fulfill(json(catalog(id)));
    }
    if (request.method() === 'GET') return route.fulfill(json(list));
    if (answers-- <= 0) return;
    const result = fixture.state === 'denied' ? 'refused' : fixture.flow ?? 'done';
    if (result === 'done') {
      const change = request.method() === 'PUT' ? { status: 'on', ...request.postDataJSON(), markedAt: NOW, change: 6 } : off;
      list = { ...list, generation: 6, connections: list.connections.map((r) => (r.id === id ? { ...r, ...change, fingerprint: r.fingerprint } : r)) };
    }
    return route.fulfill(json({ result }));
  });
}
