import test from 'node:test';
import assert from 'node:assert/strict';
import { rcStatus, markdown, summary } from './rc-status.mjs';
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
