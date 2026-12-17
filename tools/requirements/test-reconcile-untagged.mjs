import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { reconcileUntagged, formatMandatoryUntagged } from './reconcile-untagged.mjs';

const scope = {
  'rc.91': {
    items: [
      { id: 'BL-1103', title: 'untagged in backlog' },
      { id: 'BL-1104', title: 'properly tagged' },
    ],
  },
};

const backlog = [
  '- [ ] **BL-1103** [Must, UI] Missing rc tag in backlog',
  '- [ ] **BL-1104** [Should, rc.91] Tagged properly',
  '- [ ] **BL-1105** [Should, rc.91] Tagged in backlog but not in scope (S1 covers this)',
  '- [ ] **BL-1106** [Must] Open mandatory untagged item',
  '- [ ] **BL-1107** [owner ask 2026-12-12] Open owner ask untagged item',
  '- [ ] **BL-1108** [Must] Already merged; Merged: PR 500',
  '- [ ] **BL-1109** [Must] Already moved; Moved: rc.90 -> rc.92; deferred',
  '- [~] **BL-1110** [Must] Dropped item; Dropped: obsolete',
  '- [x] **BL-1111** [Must] Ticked done item',
  '- [ ] **BL-1112** [Could] Optional untagged item (not mandatory)',
].join('\n');

const res = reconcileUntagged({ rc: 91, scopeData: scope, backlogText: backlog });
assert.equal(res.ok, false);
assert.deepEqual(res.untaggedInScope.map((u) => u.id), ['BL-1103']);
assert.deepEqual(res.mandatoryUntagged, ['BL-1103', 'BL-1106', 'BL-1107']);
assert.equal(res.mandatoryUntaggedCount, 3);
assert.match(res.infoText, /^mandatory, untagged \(3\): BL-1103, BL-1106, BL-1107$/);

// When BL-1103 carries rc.91, check (a) passes and BL-1103 leaves mandatoryUntagged.
const backlogOk = backlog.replace('[Must, UI]', '[Must, UI, rc.91]');
const resOk = reconcileUntagged({ rc: 91, scopeData: scope, backlogText: backlogOk });
assert.equal(resOk.ok, true);
assert.equal(resOk.untaggedInScope.length, 0);
assert.deepEqual(resOk.mandatoryUntagged, ['BL-1106', 'BL-1107']);

// Cap at 20 ids + total count.
const manyIds = Array.from({ length: 25 }, (_, i) => `BL-${2000 + i}`);
const formatted = formatMandatoryUntagged(manyIds);
assert.match(formatted, /^mandatory, untagged \(25\): BL-2000, .*, BL-2019 \(\+5 more, total 25\)$/);

// CLI smoke test: exit 1 when untagged in scope, exit 0 when clean.
const dir = mkdtempSync(join(tmpdir(), 'reconcile-untagged-'));
try {
  const sFile = join(dir, 'rc-scope.json');
  const bFile = join(dir, 'BACKLOG.md');
  writeFileSync(sFile, JSON.stringify(scope), 'utf8');
  writeFileSync(bFile, backlog, 'utf8');
  let exitCode = 0;
  let stdout = '';
  try {
    stdout = execFileSync('node', ['tools/requirements/reconcile-untagged.mjs', '--rc', '91', '--scope', sFile, '--backlog', bFile, '--json'], { encoding: 'utf8' });
  } catch (e) {
    exitCode = e.status;
    stdout = e.stdout;
  }
  assert.equal(exitCode, 1);
  const parsed = JSON.parse(stdout);
  assert.equal(parsed.ok, false);
  assert.equal(parsed.untaggedInScope[0].id, 'BL-1103');
} finally {
  rmSync(dir, { recursive: true, force: true });
}

console.log('reconcile-untagged test: ok');
