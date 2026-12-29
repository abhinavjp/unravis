const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The "Server details" screen's words and grouping (BL-1325). The facts come from the answer; here they only get words.
const s = loadTypeScript('src/lib/serverDetails.ts');
const when = (iso) => iso.slice(11, 16);
const say = (change) => s.changeSentence({ t: '2026-12-24T10:00:00Z', ...change }, when);

test('BL1325 every change the server can name gets a sentence', () => {
  assert.equal(say({ what: 'hotfix-added', name: 'KB5044277' }), 'Windows update KB5044277 was installed.');
  assert.equal(say({ what: 'boot-time', to: '2026-12-24T09:41:00Z' }), 'The server restarted at 09:41.');
  assert.equal(say({ what: 'service-start', name: 'W3SVC', from: 'auto', to: 'manual' }), 'Service W3SVC started automatically, now starts manually.');
  assert.equal(say({ what: 'iis-pools', from: '12 (aaaa)', to: '12 (bbbb)' }), 'IIS app pools changed (still 12).');
  assert.equal(say({ what: 'firewall-rules', from: '388 (aaaa)', to: '390 (bbbb)' }), 'Firewall rules changed (388 before, 390 now).');
  for (const what of ['pending-reboot', 'os', 'iis', 'time-zone', 'dotnet', 'sql-version', 'service-state', 'service-added', 'service-removed', 'certificate-added', 'certificate-removed', 'hotfix-removed', 'scheduled-tasks', 'dns-settings', 'iis-bindings']) {
    assert.notEqual(say({ what, name: 'x', from: '1', to: '2' }), what, what);
  }
});

test('BL1325 changes are newest first, cut to the page size and grouped by day', () => {
  const changes = ['2026-12-23T08:00:00Z', '2026-12-24T09:00:00Z', '2026-12-24T07:00:00Z'].map((t) => ({ t, what: 'os' }));
  const groups = s.groupByDay(changes, 2, (iso) => iso.slice(0, 10));
  assert.deepEqual(groups.map((g) => [g.day, g.changes.length]), [['2026-12-24', 2]]);
  assert.equal(s.groupByDay(changes, 20, (iso) => iso.slice(0, 10)).length, 2);
});

test('BL1325 the kinds and the .NET names', () => {
  assert.equal(s.changeKind('boot-time'), 'restart');
  assert.equal(s.changeKind('service-state'), 'service');
  assert.equal(s.changeKind('iis-bindings'), 'settings');
  assert.equal(s.changeKind('certificate-added'), 'certificate');
  assert.equal(s.dotNetName(528049), '4.8');
  assert.equal(s.dotNetName(533320), '4.8.1');
  assert.equal(s.dotNetName(100), 'release 100');
});

test('BL1325 a reading older than two hours is called out of date', () => {
  const now = Date.parse('2026-12-24T12:00:00Z');
  assert.equal(s.isStale('2026-12-24T10:30:00Z', now), false);
  assert.equal(s.isStale('2026-12-24T09:00:00Z', now), true);
});

test('BL1055 the newer changes get sentences and kinds', () => {
  const whats = ['deploy', 'web-config', 'installed-software', 'drivers', 'service-delayed-start', 'service-recovery', 'restart-requested', 'restart-unexpected', 'clock-step',
    'software-installed', 'software-removed', 'software-updated', 'service-installed', 'cpu-model', 'cpu-count', 'memory', 'bios', 'licence', 'time-source', 'power-plan',
    'date-format', 'decimal-separator', 'system-proxy', 'hosts-file', 'hosts-match-added', 'hosts-match-removed', 'listener-added', 'listener-removed', 'listener-program',
    'chain-end', 'tls-binding-added', 'tls-binding-removed', 'tls-binding-certificate', 'platform', 'hypervisor-vendor', 'container', 'process-limits', 'platform-event',
    'av-realtime', 'av-tamper', 'av-signatures', 'av-exclusions', 'security-service-state', 'security-service-start', 'filter-added', 'filter-removed', 'filter-loaded', 'code-integrity-block'];
  for (const what of whats) assert.notEqual(say({ what, name: 'x', from: '1', to: '2' }), what, what);
  assert.equal(say({ what: 'deploy', app: 'D:\\apps\\orders', name: 'Orders.dll', from: '1.0', to: '1.1' }), 'D:\\apps\\orders: Orders.dll changed from 1.0 to 1.1.');
  assert.equal(s.changeKind('deploy'), 'software');
  assert.equal(s.changeKind('tls-binding-added'), 'certificate');
});

test('BL1055 the newer blocks become groups; an older recorder has none; a missing block has no rows', () => {
  const day = (iso) => iso.slice(0, 10);
  const base = { t: '2026-12-29T10:00:00Z', pendingReboot: false, sql: [], services: [], certificates: [], unread: [] };
  assert.deepEqual(s.factGroups(base, when, day), []);
  const groups = s.factGroups({ ...base, security: { filters: [{ id: 'filter-1a2b3c4d', class: 'anti-virus', loaded: true }] } }, when, day);
  assert.deepEqual(groups.map((g) => g.key), ['host', 'expiry', 'platform', 'security', 'apps']);
  assert.equal(groups[0].rows.length, 0);
  assert.deepEqual(groups[3].rows.at(-1), ['Antivirus driver filter-1a2b3c4d', 'Loaded', '']);
  assert.match(groups[3].note, /unravis-blackbox security-names/);
  const ends = s.factGroups({ ...base, expiry: { chains: [], bindings: [{ id: 'aa11bb22', port: 443, daysLeft: 0, state: 'missing' }] } }, when, day);
  assert.equal(ends[1].rows[0][2], 'bad');
  assert.equal(s.unreadWords(['hosts: no key', 'scheduled tasks', 'certs: 2 unreadable']), 'hosts file, scheduled tasks, certificates');
});
