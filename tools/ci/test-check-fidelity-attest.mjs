import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { execFileSync, spawnSync } from 'node:child_process';
import { treeHash, sha256 } from '../prototypes/treehash.mjs';
const script = resolve('tools/ci/check-fidelity-attest.mjs');
test('committed hashes, dirty attestations, and waivers are checked at HEAD', () => {
 const dir = mkdtempSync(join(tmpdir(), 'fidelity-')); const old = process.cwd();
 try {
  process.chdir(dir); const git = (...a) => execFileSync('git', a, {stdio:'pipe'});
  git('init','-q'); git('config','user.email','test@example.com'); git('config','user.name','Test');
  mkdirSync('docs/prototypes/fidelity',{recursive:true}); mkdirSync('screen',{recursive:true});
  const s = {slug:'test',prototype:'screen/proto',builtGlobs:['screen/*.js'],attestation:'docs/prototypes/fidelity/test.json'};
  writeFileSync('docs/prototypes/registry.json',JSON.stringify({screens:[s]})); writeFileSync('screen/proto','prototype'); writeFileSync('screen/view.js','one');
  writeFileSync('docs/prototypes/waivers.json',JSON.stringify({waivers:[{slug:'test',backlog:'BL-1',decision:'cmsg_test123',due:'2099-01-01',pr:1,reason:'approved reason'}]}));
  writeFileSync('docs/BACKLOG.md','- [ ] **BL-1** follow up\n');
  git('add','.'); git('commit','-qm','base'); writeFileSync('screen/view.js','two'); mkdirSync('tools/e2e/specs',{recursive:true}); writeFileSync('tools/e2e/specs/a.spec.js','spec'); git('add','.'); git('commit','-qm','changed');
  const run = (...args) => spawnSync(process.execPath,[script,'--base','HEAD~1','--head','HEAD',...args],{encoding:'utf8'});
  assert.equal(run().status,1); assert.match(run().stderr,/missing/);
  writeFileSync('waiver','Fidelity-Waiver: test approved reason'); assert.equal(run('--pr-body-file','waiver').status,0);
  writeFileSync('waiver','Fidelity-Waiver: test'); assert.equal(run('--pr-body-file','waiver').status,1);
  const gate = {fail:0,missing:0,unreproducible:0,uncoveredControls:0,capsHit:0,verdictsMatches:1,verdictsTotal:1};
  writeFileSync(s.attestation,JSON.stringify({slug:'test',prototypeSha256:sha256('prototype'),builtTreeHash:treeHash(s.builtGlobs),gate})); git('add',s.attestation); git('commit','--amend','--no-edit','-q');
  writeFileSync('screen/view.js','uncommitted'); assert.equal(run().status,0);
  gate.fail=3; writeFileSync(s.attestation,JSON.stringify({slug:'test',prototypeSha256:sha256('prototype'),builtTreeHash:treeHash(s.builtGlobs,'HEAD'),gate})); git('add',s.attestation); git('commit','--amend','--no-edit','-q'); assert.match(run().stderr,/3 fail/);
  const put = (g) => { writeFileSync(s.attestation,JSON.stringify({slug:'test',prototypeSha256:sha256('prototype'),builtTreeHash:treeHash(s.builtGlobs,'HEAD'),gate:g})); git('add',s.attestation); git('commit','--amend','--no-edit','-q'); };
  const clean = {fail:0,missing:0,unreproducible:0,uncoveredControls:0,capsHit:0};
  put({...clean,verdictsMatches:1,verdictsStructural:1,verdictsTotal:2,reviewScopeApproved:true}); assert.equal(run().status,0);
  put({...clean,verdictsMatches:1,verdictsStructural:1,verdictsTotal:2}); assert.match(run().stderr,/structural verdicts without an approved review scope/);
  put({...clean,verdictsMatches:1,verdictsStructural:1,verdictsTotal:3,reviewScopeApproved:true}); assert.equal(run().status,1);
 } finally { process.chdir(old); rmSync(dir,{recursive:true,force:true}); }
});
test('built screen changes need e2e spec changes or a specs-unchanged reason', () => {
 const dir = mkdtempSync(join(tmpdir(), 'fidelity-specs-')); const old = process.cwd();
 try {
  process.chdir(dir); const git = (...a) => execFileSync('git', a, {stdio:'pipe'});
  git('init','-q'); git('config','user.email','test@example.com'); git('config','user.name','Test');
  mkdirSync('docs/prototypes',{recursive:true}); mkdirSync('screen',{recursive:true}); mkdirSync('tools/e2e/specs',{recursive:true});
  const s = {slug:'test',prototype:'screen/proto',builtGlobs:['screen/*.js'],attestation:'docs/prototypes/fidelity/test.json'};
  writeFileSync('docs/prototypes/registry.json',JSON.stringify({screens:[s]})); writeFileSync('screen/proto','prototype'); writeFileSync('screen/view.js','one'); writeFileSync('tools/e2e/specs/a.spec.js','one'); writeFileSync('other.txt','one');
  writeFileSync('docs/prototypes/waivers.json',JSON.stringify({waivers:[{slug:'test',backlog:'BL-1',decision:'cmsg_test123',due:'2099-01-01',pr:1,reason:'fine'}]}));
  writeFileSync('docs/BACKLOG.md','- [ ] **BL-1** follow up\n');
  git('add','.'); git('commit','-qm','base');
  const run = (body) => { writeFileSync('body',`Fidelity-Waiver: test fine\n${body}`); return spawnSync(process.execPath,[script,'--base','HEAD~1','--head','HEAD','--pr-body-file','body'],{encoding:'utf8'}); };
  const commit = (...files) => { for (const f of files) writeFileSync(f,`${Math.random()}`); git('add','.'); git('commit','-qm','change'); };
  commit('screen/view.js','tools/e2e/specs/a.spec.js'); assert.equal(run('').status,0);
  git('reset','-q','--hard','HEAD~1'); commit('screen/view.js');
  const r = run(''); assert.equal(r.status,1); assert.match(r.stderr,/test:.*tools\/e2e\/specs\/.*specs-unchanged:/);
  assert.equal(run('specs-unchanged: copy-only change').status,0);
  assert.equal(run('specs-unchanged:').status,1); assert.equal(run('specs-unchanged:   ').status,1);
  git('reset','-q','--hard','HEAD~1'); commit('other.txt'); assert.equal(run('').status,0);
 } finally { process.chdir(old); rmSync(dir,{recursive:true,force:true}); }
});
test('a waiver needs a recorded follow-up', () => {
 const dir = mkdtempSync(join(tmpdir(), 'fidelity-waiver-')); const old = process.cwd();
 try {
  process.chdir(dir); const git = (...a) => execFileSync('git', a, {stdio:'pipe'});
  git('init','-q'); git('config','user.email','test@example.com'); git('config','user.name','Test');
  mkdirSync('docs/prototypes',{recursive:true}); mkdirSync('screen',{recursive:true}); mkdirSync('tools/e2e/specs',{recursive:true});
  const s = {slug:'test',prototype:'screen/proto',builtGlobs:['screen/*.js'],attestation:'docs/prototypes/fidelity/test.json'};
  writeFileSync('docs/prototypes/registry.json',JSON.stringify({screens:[s]})); writeFileSync('screen/proto','prototype'); writeFileSync('screen/view.js','one'); writeFileSync('tools/e2e/specs/a.spec.js','one');
  git('add','.'); git('commit','-qm','base');
  writeFileSync('screen/view.js','two'); writeFileSync('tools/e2e/specs/a.spec.js','two');
  git('add','.'); git('commit','-qm','changed');
  const valid = {slug:'test',backlog:'BL-1',decision:'cmsg_abc123',due:'2099-01-01',pr:1,reason:'temp'};
  const commitFiles = (waivers, backlog) => {
   if (waivers === null) rmSync('docs/prototypes/waivers.json',{force:true});
   else writeFileSync('docs/prototypes/waivers.json',JSON.stringify({waivers}));
   if (backlog === null) rmSync('docs/BACKLOG.md',{force:true});
   else writeFileSync('docs/BACKLOG.md',backlog);
   git('add','-A','docs/prototypes/waivers.json','docs/BACKLOG.md'); git('commit','--amend','--no-edit','-q');
  };
  const run = (body = 'Fidelity-Waiver: test approved reason', env = {}) => {
   writeFileSync('body', body);
   return spawnSync(process.execPath,[script,'--base','HEAD~1','--head','HEAD','--pr-body-file','body'],{encoding:'utf8',env:{...process.env,...env}});
  };
  commitFiles([valid], '- [ ] **BL-1** follow up\n');
  assert.equal(run().status, 0);
  commitFiles(null, '- [ ] **BL-1** follow up\n');
  let r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: a fidelity waiver needs docs\/prototypes\/waivers\.json/);
  commitFiles([{...valid, slug:'other'}], '- [ ] **BL-1** follow up\n');
  r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: a fidelity waiver needs docs\/prototypes\/waivers\.json with an entry for test.*Before you ask the owner.*The next release still waits for a full screen check/);
  commitFiles([{...valid, backlog:'BL-99'}], '- [ ] **BL-1** follow up\n');
  r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: waiver follow-up BL-99 is not an open item in docs\/BACKLOG\.md/);
  commitFiles([valid], '- [x] **BL-1** follow up\n');
  r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: waiver follow-up BL-1 is not an open item in docs\/BACKLOG\.md/);
  commitFiles([{...valid, backlog:'1110'}], '- [ ] **1110** follow up\n');
  r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: waiver follow-up 1110 is not an open item in docs\/BACKLOG\.md/);
  commitFiles([{...valid, decision:'msg_abc123'}], '- [ ] **BL-1** follow up\n');
  r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: waiver has no owner decision cite.*The next release still waits/);
  commitFiles([valid], '- [ ] **BL-1** follow up\n');
  r = run('Fidelity-Waiver: test approved reason', {FIDELITY_TODAY:'2099-06-01'});
  assert.equal(r.status, 1); assert.match(r.stderr, /test: the waiver's re-baseline was due on 2099-01-01/);
  commitFiles([{...valid, due:'next week'}], '- [ ] **BL-1** follow up\n');
  r = run(); assert.equal(r.status, 1); assert.match(r.stderr, /test: waiver re-baseline due date next week is not a valid YYYY-MM-DD date/);
  commitFiles([valid], '- [ ] **BL-1** follow up\n');
  r = run('Fidelity-Waiver: test');
  assert.equal(r.status, 1); assert.match(r.stderr, /test: fidelity waiver has no reason/);
 } finally { process.chdir(old); rmSync(dir,{recursive:true,force:true}); }
});
test('a new screen gate needs its packets ledger; an old gate does not', () => {
 const dir = mkdtempSync(join(tmpdir(), 'fidelity-ledger-')); const old = process.cwd();
 try {
  process.chdir(dir); const git = (...a) => execFileSync('git', a, {stdio:'pipe'});
  git('init','-q'); git('config','user.email','test@example.com'); git('config','user.name','Test');
  mkdirSync('docs/prototypes/fidelity',{recursive:true}); mkdirSync('tools/prototypes/gates/old',{recursive:true});
  writeFileSync('docs/prototypes/registry.json',JSON.stringify({screens:[]})); writeFileSync('tools/prototypes/gates/old/index.mjs','1');
  git('add','.'); git('commit','-qm','base');
  const commit = () => { git('add','-A'); git('commit','-qm','change'); };
  const run = () => spawnSync(process.execPath,[script,'--base','HEAD~1','--head','HEAD'],{encoding:'utf8'});
  writeFileSync('tools/prototypes/gates/old/index.mjs','2'); commit(); assert.equal(run().status,0);
  mkdirSync('tools/prototypes/gates/new'); writeFileSync('tools/prototypes/gates/new/index.mjs','1'); commit();
  let r = run(); assert.equal(r.status,1); assert.match(r.stderr,/new: new screen gate, packets ledger missing/);
  git('reset','-q','--hard','HEAD~1'); mkdirSync('tools/prototypes/gates/new'); writeFileSync('tools/prototypes/gates/new/index.mjs','1');
  writeFileSync('docs/prototypes/fidelity/new.packets.json',JSON.stringify({packets:[{id:'a',hubJob:7}]})); commit();
  r = run(); assert.equal(r.status,0,r.stderr);
 } finally { process.chdir(old); rmSync(dir,{recursive:true,force:true}); }
});
