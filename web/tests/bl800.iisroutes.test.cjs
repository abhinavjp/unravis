const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const m = loadTypeScript('src/lib/blackboxIisRoutes.ts');
const { IIS_ROUTES_TEXT: T } = loadTypeScript('src/lib/copy/blackboxIisRoutesCopy.ts');

test('BL-800: a window over a day is cut to its newest 24 hours, and says so', () => {
  const end = '2027-01-02T00:00:00.000Z';
  assert.deepEqual(m.routesWindow('2027-01-01T12:00:00.000Z', end), { start: '2027-01-01T12:00:00.000Z', end, cut: false });
  assert.deepEqual(m.routesWindow('2026-12-20T00:00:00.000Z', end), { start: '2027-01-01T00:00:00.000Z', end, cut: true });
});

test('BL-800: a time that was not recorded is not known, never 0', () => {
  assert.equal(m.routeMs(undefined), 'not known');
  assert.equal(m.routeMs(0), '0 ms');
  assert.equal(m.routeMs(1500), '1.5 s');
  assert.equal(m.routeMs(31000), '31 s');
});

test('BL-800: route name, unlisted requests, and the switch-on command', () => {
  assert.equal(m.routeName({ method: 'GET', route: '/api/orders/{id}' }), 'GET /api/orders/{id}');
  assert.equal(m.otherRequests({ other: [{ requests: 3 }, { requests: 4 }] }), 7);
  assert.equal(T.command, 'unravis-blackbox config set web.iisroutes on');
  assert.equal(T.other(1), '1 request matched no listed route.');
});
