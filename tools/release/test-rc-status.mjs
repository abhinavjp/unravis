import test from 'node:test';
import assert from 'node:assert/strict';
import { rcStatus, markdown, summary, validateChecks } from './rc-status.mjs';
const backlogText = `- [ ] **BL-1** [Must, rc.90] first; Test: integration
- [ ] **BL-2** [rc.90] target
- [x] **BL-3** [owner ask, rc.90] done
- [ ] **BL-4** [rc.92] moved; Moved: rc.90 -> rc.91; earlier reason; Moved: rc.91 -> rc.92; another reason; Owner-ack: 2026-01-01
- [ ] **BL-5** [owner ask] approved work
- [ ] **BL-6** [rc.90] executable`;
const scope = { 'rc.90': { items: [{id:'BL-4', markers:['marker'], approvedRef:'cmsg_1'}, {id:'BL-5', approvedRef:'cmsg_2'}, {id:'BL-6', check:{kind:'cli', args:['ok']}}] } };
const base = { backlogText, scope, target: 91, ref:'HEAD', refSha:'abc', now:'2026-01-01T00:00:00Z', slotAt:'2026-01-02T00:00:00Z', commits: id => id === 'BL-2' ? [{sha:'123456789', subject:'BL-2 implement', code:1}] : [] };
test('classifies promises, commits, moves and untagged commitments', () => {
  const r = rcStatus(base);
  assert.deepEqual(r.counts, {Blocker:4, Target:1});
  assert.deepEqual(r.blockersWithoutCommit, ['BL-1','BL-6']);
  assert.equal(r.items.find(x=>x.id==='BL-2').commit.sha, '1234567');
  assert.equal(r.items.find(x=>x.id==='BL-3').state, 'merged');
  assert.equal(r.items.find(x=>x.id==='BL-4').state, 'moved');
  assert.equal(r.items.find(x=>x.id==='BL-4').ownerAck, '2026-01-01');
  assert.equal(r.items.find(x=>x.id==='BL-4').movedTwice, true);
  assert.match(r.items.find(x=>x.id==='BL-1').atRisk, /no commit on HEAD names BL-1/);
  assert.deepEqual(r.untagged.map(x=>x.id), ['BL-5']);
  assert.match(markdown(r), /Moved twice/); assert.match(summary(r), /Untagged commitments/);
});
test('does not accept doc-only or subjectless evidence and runs declared checks once', () => {
  let calls=0;
  const r=rcStatus({...base, commits:()=>[{sha:'a',subject:'other',code:1},{sha:'b',subject:'BL-1',code:0}], runChecks:true, exe:'demo', markerScan:()=>true, runner:(check,exe)=>{ calls++; assert.equal(exe,'demo'); return false; }});
  assert.equal(calls,1); assert.deepEqual(r.failedChecks,['BL-6']); assert.equal(r.items.find(x=>x.id==='BL-1').commit,null);
});
test('a run of ids in a title is a commit for each item in it, not for one the title leaves out', () => {
  const named=(subject)=>rcStatus({...base, commits:()=>[{sha:'a',subject,code:1}]}).blockersWithoutCommit;
  assert.ok(!named('BL-1 to BL-6: six items').includes('BL-6')); assert.ok(!named('BL-5..7: three items').includes('BL-6'));
  assert.ok(named('BL-2 to BL-5: four items').includes('BL-6'));
});
test('risk starts at 24 hours, and untagged approvals do not block', () => {
  const r=rcStatus({...base,slotAt:'2026-01-02T00:00:01Z'});
  assert.equal(r.items.find(x=>x.id==='BL-1').atRisk,null);
  assert.ok(!r.blockersWithoutCommit.includes('BL-5'));
});

test('marker failures are reported and an untagged approved scope item never blocks', () => {
  const r = rcStatus({...base, runChecks:true, exe:'demo', markerScan:()=>false, runner:()=>true});
  assert.deepEqual(r.failedChecks,['BL-4']);
  assert.ok(!r.items.some(x=>x.id==='BL-5'));
  assert.match(r.untagged[0].why, /approvedRef/);
});

test('preflight gathers approvals, groups and all unmerged blockers deterministically', () => {
  const backlogText = `- [ ] **BL-1** [Must, rc.92] moved; Moved: rc.90 -> rc.91; first reason; Moved: rc.91 -> rc.92; second reason; Group: demo
- [x] **BL-2** [rc.90] done; Group: demo
- [~] **BL-3** [Must] dropped; Dropped: no longer needed
- [ ] **BL-4** [owner ask] untagged
- [ ] **BL-5** [Must, rc.91] open`;
  const baseText = '- [ ] **BL-3** [Must, rc.90] dropped later';
  const scope = { 'rc.90': {items:[{id:'BL-1', approvedRef:'cmsg_1'}, {id:'BL-5'}]} };
  const r = rcStatus({...base, backlogText, baseText, scope, preflight:true});
  assert.deepEqual(r.preflight.approvals.map(x=>[x.id,x.kind]), [['BL-1','move'],['BL-1','moved twice'],['BL-3','drop'],['BL-4','untagged'],['BL-5','approval reference']]);
  assert.match(r.preflight.approvals[0].line, /rc\.91 -> rc\.92/);
  assert.deepEqual(r.preflight.memberships.find(x=>x.id==='BL-1').members, [{id:'BL-2',state:'merged'}]);
  assert.ok(r.preflight.featureGroups.some(x=>x.includes('demo')));
  assert.deepEqual(r.preflight.mandatory.map(x=>x.id), ['BL-1','BL-3','BL-5']);
  assert.ok(markdown(r).indexOf('Preflight approvals') < markdown(r).indexOf('Preflight constraints'));
  assert.match(summary(r), /Owner-ack: YYYY-MM-DD/);
  assert.deepEqual(JSON.parse(JSON.stringify(r)).preflight, r.preflight);
  assert.deepEqual(rcStatus({...base, backlogText, baseText, scope, preflight:true}).preflight, r.preflight);
});

test('untagged commitments require structured signals and only owner asks require a decision', () => {
  const backlogText = `- [ ] **BL-10** approved in free text
- [ ] **BL-11** [owner ask] decision needed
- [ ] **BL-12** approved reference only
- [ ] **BL-13** old acknowledgement; Owner-ack: 2020-01-01`;
  const scope = { 'rc.99': { items: [{ id: 'BL-12', approvedRef: 'cmsg_12' }] } };
  const r = rcStatus({ ...base, backlogText, scope, preflight: true });
  assert.deepEqual(r.untagged.map(x => x.id), ['BL-11', 'BL-12', 'BL-13']);
  assert.deepEqual(r.preflight.approvals.map(x => [x.id, x.kind]), [['BL-11', 'untagged']]);
  for (const report of [markdown(r), summary(r), JSON.stringify(r)]) {
    assert.doesNotMatch(report, /BL-10/);
    for (const id of ['BL-11', 'BL-12', 'BL-13']) assert.match(report, new RegExp(id));
  }
});

test('validates new and delivered checks using injected readers', () => {
  const check = {kind:'cli', args:['ok']};
  const old = {'rc.1':{items:[{id:'BL-2',check},{id:'BL-3'}]}};
  const head = {'rc.1':{items:[{id:'BL-1',check},{id:'BL-2',check},{id:'BL-3'}]}};
  const gitReader = (command, ...args) => {
    if (command === 'rev-parse') return 'sha';
    if (command === 'ls-tree') return 'docs/requirements/rc-scope.json';
    if (command === 'show') return JSON.stringify(args[0].startsWith('base:') ? old : head);
    throw Error('unexpected git command');
  };
  const commitReader = range => {
    assert.equal(range, 'base..HEAD');
    return new Map([['BL-3',[{subject:'BL-2..4: delivered',code:1}]]]);
  };
  let calls = 0;
  const options = {base:'base',exe:'fake',gitReader,commitReader,runner:(c,exe)=>{ calls++; assert.deepEqual(c,check); assert.equal(exe,'fake'); return true; }};
  const pass = validateChecks(options);
  assert.deepEqual(pass.results, [{id:'BL-1',status:'PASS',checkText:'cli ok'},{id:'BL-3',status:'NO-CHECK',checkText:''}]);
  assert.equal(pass.exitCode,0); assert.equal(calls,1);
  const fail = validateChecks({...options,runner:()=>false});
  assert.equal(fail.results[0].status,'FAIL'); assert.equal(fail.exitCode,1);
  const unreadable = validateChecks({...options,gitReader:()=>{throw Error('unreadable base');}});
  assert.equal(unreadable.exitCode,2);
});

test('a missing base scope makes head checks new', () => {
  const gitReader = (command) => command === 'ls-tree' ? '' : command === 'show' ? JSON.stringify({'rc.1':{items:[{id:'BL-1',check:{kind:'cli',args:[]}}]}}) : 'sha';
  const result = validateChecks({base:'base',exe:'fake',gitReader,commitReader:()=>new Map(),runner:()=>true});
  assert.equal(result.results[0].status,'PASS'); assert.equal(result.exitCode,0);
});
test('a move under the owner delegation asks no Owner-ack; a designated blocker still does (SCHEDULING-AUTHORITY.md)', async () => {
  const { OWNER_DELEGATION_ID } = await import('./check-release-scope.mjs');
  const { exitLines } = await import('./rc-status.mjs');
  const backlogText = `- [ ] **BL-21** [Must, rc.93] moved; Moved: rc.91 -> rc.92; first reason here; Moved: rc.92 -> rc.93; second reason here; Owner-Delegation: ${OWNER_DELEGATION_ID}
- [ ] **BL-22** [Must, rc.93] moved; Moved: rc.91 -> rc.92; first reason here; Moved: rc.92 -> rc.93; second reason here; Owner-Delegation: ${OWNER_DELEGATION_ID}; Blocker: true
- [ ] **BL-23** [Must, rc.93] moved; Moved: rc.91 -> rc.92; first reason here; Moved: rc.92 -> rc.93; second reason here
- [ ] **BL-24** [Must, rc.93] moved; Moved: rc.91 -> rc.92; first reason here; Moved: rc.92 -> rc.93; second reason here; Owner-Delegation: ${OWNER_DELEGATION_ID}`;
  const baseText = ['BL-21', 'BL-22', 'BL-23', 'BL-24'].map(id => `- [ ] **${id}** [Must, rc.91] open`).join('\n');
  const scope = { 'rc.91': { items: [], deferrals: [{ id: 'BL-24', blocker: true }] } };
  const r = rcStatus({ ...base, backlogText, baseText, scope, preflight: true });
  const kinds = r.preflight.approvals.map(x => [x.id, x.kind]);
  assert.ok(!kinds.some(([id]) => id === 'BL-21'), 'delegated, non-blocker: a flag, not an approval');
  for (const id of ['BL-22', 'BL-23', 'BL-24']) assert.ok(kinds.some(([x, k]) => x === id && k === 'moved twice'), `${id} still needs the owner`);
  assert.ok(r.items.find(x => x.id === 'BL-21').movedTwice, 'still listed under "Moved twice" for the morning report');
  assert.deepEqual(exitLines(r), [`Blockers without a commit: ${r.blockersWithoutCommit.join(', ') || 'none'}`, 'Failed checks: none']);
});
