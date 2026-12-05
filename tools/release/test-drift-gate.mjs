import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { checkDrift } from './drift-gate.mjs';
const fm = (id, status, cause, check = '') => `---\nid: ${id}\ndate: 2026-12-04\nscreen: status\ncause: ${cause}\nstatus: ${status}\ncheck-added: ${check}\n---\n`;
test('drift checks open, closed, historical, and recurring causes', () => {
 const root = mkdtempSync(join(tmpdir(), 'drift-')); const dir = join(root, 'docs/prototypes/drift'); mkdirSync(dir, {recursive:true});
 try {
  writeFileSync(join(dir,'old.md'), '# old'); assert.equal(checkDrift(root), 0);
  writeFileSync(join(dir,'one.md'), fm('D-1','open','same')); assert.equal(checkDrift(root), 1);
  writeFileSync(join(dir,'one.md'), fm('D-1','closed','same','check.mjs')); assert.equal(checkDrift(root), 1);
  writeFileSync(join(root,'check.mjs'),''); assert.equal(checkDrift(root), 0);
  writeFileSync(join(dir,'two.md'), fm('D-2','closed','same','https://example.com/pr/1')); assert.equal(checkDrift(root), 0);
  writeFileSync(join(dir,'one.md'), fm('D-1','open','same')); writeFileSync(join(dir,'two.md'), fm('D-2','open','same')); assert.equal(checkDrift(root), 1);
 } finally { rmSync(root,{recursive:true,force:true}); }
});
test('promotion invokes drift gate', () => assert.match(readFileSync('tools/release/Promote-Develop.ps1','utf8'), /node tools\/release\/drift-gate\.mjs/));
test('rc slot release-only path invokes drift gate', () => assert.match(readFileSync('tools/release/Invoke-RcSlot.ps1','utf8'), /tools\/release\/drift-gate\.mjs/));
