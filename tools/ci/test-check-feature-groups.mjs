// Self-test of tools/release/check-feature-groups.mjs (the split-feature release gate), and the real backlog. Run: node tools/ci/test-check-feature-groups.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkFeatureGroups, groupItems, flagName, parseAllowances } from '../release/check-feature-groups.mjs';

const BB = (flag = '') => [
  '- [ ] **BBX-1** [Must, backend only] endpoint. Group: bbx; Merged: PR #1' + (flag ? `; Flag: ${flag}` : ''),
  '- [x] **BBX-2** [prototype] prototype. Group: bbx',
  '- [ ] **BBX-3** [UI] real UI. Group: bbx',
].join('\n') + '\n';
const check = (o) => checkFeatureGroups({ today: '2026-12-02', ...o });

// Parsing.
assert.deepEqual(groupItems(BB()).map((i) => `${i.id}:${i.state}:${i.backend}`), ['BBX-1:merged:true', 'BBX-2:merged:false', 'BBX-3:open:false']);
assert.equal(flagName('off-by-default myFlag'), 'myFlag');
assert.equal(flagName('myFlag'), '');
assert.deepEqual(parseAllowances('# c\n\na | why | 2026-12-09\n'), [{ group: 'a', reason: 'why', expires: '2026-12-09' }]);

// Nothing merged yet, or everything merged: fine.
assert.equal(check({ backlogText: '- [ ] **A-1** [backend] x Group: g\n- [ ] **A-2** [UI] y Group: g\n' }).ok, true);
assert.equal(check({ backlogText: '- [x] **A-1** [backend] x Group: g\n- [x] **A-2** [UI] y Group: g\n' }).ok, true);
// A dropped part does not count as missing.
assert.equal(check({ backlogText: '- [x] **A-1** [backend] x Group: g\n- [~] **A-2** [UI] y Group: g\n' }).ok, true);
// Items without a Group are not looked at.
assert.equal(check({ backlogText: '- [x] **A-1** [backend] x\n- [ ] **A-2** [UI] y\n' }).ok, true);

// Partly merged and nothing else: fails, and the message names the group, the missing part and both ways out.
let r = check({ backlogText: BB() });
assert.equal(r.ok, false);
assert.match(r.errors[0], /"bbx"/);
assert.match(r.errors[0], /missing BBX-3/);
assert.match(r.errors[0], /finish the UI/);
assert.match(r.errors[0], /off-by-default flag/);

// Way out 2: an off-by-default flag that exists in the code, and no What's new mention.
r = check({ backlogText: BB('off-by-default checkFlag'), codeHasFlag: (n) => n === 'checkFlag' });
assert.equal(r.ok, true);
// ... a flag that is not in the code, or is not off by default, or no flag.
assert.equal(check({ backlogText: BB('off-by-default nope'), codeHasFlag: () => false }).ok, false);
assert.equal(check({ backlogText: BB('checkFlag'), codeHasFlag: () => true }).ok, false);
// ... and a What's new note that mentions the group (or a part id) breaks it again.
r = check({ backlogText: BB('off-by-default checkFlag'), codeHasFlag: () => true, whatsNewText: 'Blackbox bbx check is new' });
assert.equal(r.ok, false);
assert.match(r.errors[0], /What's new/);
assert.equal(check({ backlogText: BB('off-by-default checkFlag'), codeHasFlag: () => true, whatsNewText: 'see BBX-1' }).ok, false);

// A dated allowance covers a group until its expiry and no longer.
const al = [{ group: 'bbx', reason: 'half merged in rc.78', expires: '2026-12-09' }];
r = check({ backlogText: BB(), allowances: al });
assert.equal(r.ok, true);
assert.match(r.notes[0], /until 2026-12-09/);
assert.equal(check({ backlogText: BB(), allowances: al, today: '2026-12-09' }).ok, true);
r = check({ backlogText: BB(), allowances: al, today: '2026-12-10' });
assert.equal(r.ok, false);
assert.match(r.errors[0], /expired on 2026-12-09/);
// An allowance with no date, or for another group, covers nothing.
assert.equal(check({ backlogText: BB(), allowances: [{ group: 'bbx', reason: 'r', expires: '' }] }).ok, false);
assert.equal(check({ backlogText: BB(), allowances: [{ group: 'other', reason: 'r', expires: '2030-01-01' }] }).ok, false);

// The real backlog with the real allowance file: it passes on the day it was written and fails once the allowances are over. (Not asserted against today's date: an expired allowance must stop a release, not every pull request.)
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..');
const backlogText = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8');
const allowances = parseAllowances(fs.readFileSync(path.join(root, 'tools', 'release', 'partial-groups.txt'), 'utf8'));
assert.ok(allowances.some((a) => a.group === 'blackbox-check'), 'blackbox-check is partly merged and needs its allowance');
for (const a of allowances) assert.match(a.expires, /^\d{4}-\d{2}-\d{2}$/, `allowance for ${a.group} needs an expiry date`);
const partly = (day) => checkFeatureGroups({ backlogText, allowances, today: day });
// Expiry is real: the day after the last allowance the partly merged groups fail (the release gate then forces the group to be finished or put behind a flag).
assert.equal(partly('2026-12-02').ok, true, partly('2026-12-02').errors.join(' '));
assert.equal(partly('2099-01-01').ok, false, 'the allowances must expire');
// Wiring: Promote-Develop.ps1 (and so Invoke-RcSlot.ps1, which runs it) calls the group check before it makes any branch or pull request.
const promote = fs.readFileSync(path.join(root, 'tools', 'release', 'Promote-Develop.ps1'), 'utf8');
const at = promote.indexOf('check-feature-groups.mjs');
assert.ok(at > 0, 'Promote-Develop.ps1 must call tools/release/check-feature-groups.mjs');
assert.ok(at < promote.indexOf('# --- 4. branch'), 'the group check must run before the promote branch and pull request are made');
assert.ok(at < promote.indexOf("if ($DryRun)"), 'the group check must also run in a dry run');
assert.match(fs.readFileSync(path.join(root, 'tools', 'release', 'Invoke-RcSlot.ps1'), 'utf8'), /Promote-Develop.ps1/);
console.log('test-check-feature-groups ok');
