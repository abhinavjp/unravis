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
  git('add','.'); git('commit','-qm','base'); writeFileSync('screen/view.js','two'); git('add','.'); git('commit','-qm','changed');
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
