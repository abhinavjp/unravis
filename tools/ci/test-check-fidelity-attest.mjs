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
