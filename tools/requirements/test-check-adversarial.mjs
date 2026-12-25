// Adversarial proof that the completeness chain catches the four ways approved work disappears.
// Each case builds a tiny world (backlog, scope, prototype, "binary") that is wrong in exactly one way and asserts the matching rule fires;
// the control world, right in every way, must pass. No AI, no network, no real binary.
import assert from 'node:assert/strict';
import { writeFileSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { check } from './check.mjs';

const dir = mkdtempSync(join(tmpdir(), 'adv-'));
const W = (name, text) => { const p = join(dir, name); writeFileSync(p, text); return p; };
const CMSG = 'cmsg_0154i2a1DFEjyop1DCimMhQMabc123';
const item = (o = {}) => ({ id: 'BL-8001', title: 'SQL flow', approvedRef: CMSG, markers: ['Save this connection', 'Use my own login'], ...o });
const world = ({ backlog = '- [ ] **BL-8001** [Must, rc.5, owner ask] SQL flow.\n', scope, exe = 'xx Save this connection xx Use my own login xx', proto = null, minPct = 90, mustHave = [] } = {}) => {
  const screens = proto ? W('screens.json', JSON.stringify({ screens: [{ slug: 'sql', prototype: W('p.html', proto), minPct, mustHave }] })) : '/nonexistent';
  return check({
    rc: 5, exe: W('app.exe', exe), scopePath: W('scope.json', JSON.stringify(scope ?? { 'rc.5': { items: [item()], deferrals: [] } })),
    backlogPath: W('BACKLOG.md', backlog), screensPath: screens, shippedPath: '/nonexistent', commits: new Map([['BL-8001', [{ code: 4, inSubject: true }]]]),
  });
};
const rules = (p) => p.map((x) => `${x.rule}:${x.id}`);

// control
assert.deepEqual(world(), [], 'a fully delivered item passes');

// 1. a screen was never built: the approved prototype shows text the binary does not have (no code or test needed to know)
const PROTO = '<h1>Connect to SQL Server</h1><button>Use the recorder account</button><label>Grant script ready to copy</label><button>Save this connection</button><button>Use my own login</button>';
assert.deepEqual(world({ proto: PROTO, exe: 'Connect to SQL Server Use the recorder account Grant script ready to copy Save this connection Use my own login' }), [], 'screen present passes');
const missingScreen = world({ proto: PROTO, exe: 'Save this connection Use my own login', minPct: 90 });
assert.ok(rules(missingScreen).includes('S5:sql'), 'a screen whose approved text is not in the binary fails S5');
assert.ok(world({ proto: PROTO, exe: 'Connect to SQL Server Use the recorder account Grant script ready to copy Save this connection Use my own login', mustHave: ['Service identity'] }).some((x) => x.rule === 'S5' && /Service identity/.test(x.msg)), 'a mustHave string missing fails');

// 2. an omitted requirement: tagged for the rc in the backlog, absent from scope, no deferral
assert.ok(rules(world({ scope: { 'rc.5': { items: [], deferrals: [] } } })).includes('S1:BL-8001'), 'silently omitted item fails S1');
assert.ok(rules(check({ rc: 5, scopePath: join(dir, 'missing.json'), backlogPath: W('B0.md', ''), screensPath: '/nonexistent', shippedPath: '/nonexistent', commits: new Map() })).includes('S0:rc.5'), 'a missing scope file fails S0');
assert.ok(rules(world({ scope: {} })).includes('S0:rc.5'), 'no declared scope for the rc fails S0');
assert.ok(rules(world({ scope: { 'rc.5': { items: [], deferrals: [{ id: 'BL-8001', ref: 'agent-plan' }] } } })).includes('S4:BL-8001'), 'an owner ask cannot be deferred on the agent\'s say-so');
assert.deepEqual(world({ scope: { 'rc.5': { items: [], deferrals: [{ id: 'BL-8001', ref: CMSG, reason: 'owner moved it' }] } } }), [], 'a deferral that cites the owner is allowed');

// 3. a wrong default: the artifact still contains the string the owner said must not be the default
assert.ok(rules(world({ scope: { 'rc.5': { items: [item({ absent: ['SQL Server Authentication selected'] })], deferrals: [] } }, exe: 'Save this connection Use my own login SQL Server Authentication selected' })).includes('S7:BL-8001'), 'a forbidden default still present fails S7');
assert.deepEqual(world({ scope: { 'rc.5': { items: [item({ absent: ['SQL Server Authentication selected'] })], deferrals: [] } } }), [], 'forbidden string absent passes');

// 4. a false completion claim: ticked done, or merged, with nothing that proves it shipped
assert.ok(rules(world({ backlog: '- [x] **BL-8001** [Must, rc.5, owner ask] SQL flow.\n', scope: { 'rc.5': { items: [], deferrals: [] } } })).includes('S7:BL-8001'), 'a ticked item with no markers fails S7');
assert.ok(rules(world({ exe: 'nothing of it' })).includes('S3:BL-8001'), 'a done item whose markers are not in the binary fails S3');
assert.ok(rules(check({ rc: 5, exe: W('a2.exe', 'Save this connection Use my own login'), scopePath: W('s2.json', JSON.stringify({ 'rc.5': { items: [item()], deferrals: [] } })),
  backlogPath: W('B2.md', '- [x] **BL-8001** [Must, rc.5] SQL flow. Merged: PR 1\n'), screensPath: '/nonexistent', shippedPath: '/nonexistent', commits: new Map([['BL-8001', [{ code: 0, inSubject: true }]]]) })).includes('S2:BL-8001'),
  'a docs-only commit naming the id is not an implementation');

// 5. a regression: something delivered earlier (recorded in shipped-markers.json) is gone from the new binary
const shipped = W('shipped.json', JSON.stringify({ items: [{ id: 'BL-7001', markers: ['Auto update is on'] }] }));
const sw = (exe) => check({ rc: 5, exe: W('s.exe', exe), scopePath: W('ss.json', JSON.stringify({ 'rc.5': { items: [], deferrals: [] } })), backlogPath: W('Bs.md', ''), screensPath: '/nonexistent', commits: new Map(), shippedPath: shipped });
assert.deepEqual(sw('xx Auto update is on xx'), [], 'a delivered marker still present passes');
assert.ok(rules(sw('xx nothing xx')).includes('S8:BL-7001'), 'a delivered marker that vanished fails S8');

// 6. recorder text is read in the recorder program, and only for items that say so (rc.106)
const bb = ({ app = 'nothing', rec, items = [item({ artifact: 'blackbox' })], require = true, appSourceDirs = [] } = {}) => check({
  appSourceDirs,
  rc: 5, exe: W('b-app.exe', app), blackboxExe: rec === undefined ? undefined : W('b-rec.exe', rec), requireArtifact: require,
  scopePath: W('bs.json', JSON.stringify({ 'rc.5': { items, deferrals: [] } })), backlogPath: W('Bb.md', ''), screensPath: '/nonexistent', shippedPath: '/nonexistent',
  commits: new Map([['BL-8001', [{ code: 4, inSubject: true }]]]),
});
const BOTH = 'xx Save this connection xx Use my own login xx';
assert.deepEqual(bb({ rec: BOTH }), [], 'a recorder marker in the recorder program passes');
assert.ok(rules(bb({ app: BOTH, rec: 'nothing' })).includes('S3:BL-8001'), 'the app never vouches for a recorder item');
assert.ok(rules(bb({ app: BOTH })).includes('S3:BL-8001'), 'no recorder program given fails closed');
assert.ok(rules(bb({ rec: BOTH, items: [item()] })).includes('S3:BL-8001'), 'the recorder never vouches for an app item');
assert.ok(rules(bb({ app: BOTH, rec: BOTH, items: [item({ artifact: 'blackbx' })] })).includes('S3:BL-8001'), 'an unknown artifact fails');

const srcDir = mkdtempSync(join(tmpdir(), 'bbsrc-'));
writeFileSync(join(srcDir, 'tray.go'), 'x := "Use my own login"');
assert.ok(rules(bb({ rec: BOTH, appSourceDirs: [srcDir] })).includes('S3:BL-8001'), 'text the app source also holds cannot be marked as recorder');
assert.ok(rules(bb({ app: 'Old Option', rec: BOTH, items: [item({ artifact: 'blackbox', absent: ['Old Option'] })] })).includes('S7:BL-8001'), 'a forbidden string in the app is still found for a recorder item');
rmSync(srcDir, { recursive: true, force: true });

// the BL-1089 regression: the real rc.91 scope against a binary that has none of its markers (rc.90) fails, naming the item
import { readFileSync } from 'node:fs';
const real = JSON.parse(readFileSync('docs/requirements/rc-scope.json', 'utf8'));
const bl1089 = (real['rc.91']?.items ?? []).find((i) => i.id === 'BL-1089');
assert.ok(bl1089 && bl1089.markers.length >= 2, 'BL-1089 is in the rc.91 scope with markers');
const rc90 = check({ rc: 91, exe: W('rc90.exe', 'Server connection Use SQL Server Authentication'), scopePath: 'docs/requirements/rc-scope.json', backlogPath: 'docs/BACKLOG.md', screensPath: '/nonexistent', shippedPath: '/nonexistent', commits: new Map(), only: ['S2', 'S3'] });
assert.ok(rc90.some((x) => x.rule === 'S3' && x.id === 'BL-1089'), 'the rc.90 binary fails BL-1089 on its markers');
assert.ok(rc90.some((x) => x.rule === 'S2' && x.id === 'BL-1089'), 'and on having no implementing commit');
console.log('adversarial completeness check: ok');
