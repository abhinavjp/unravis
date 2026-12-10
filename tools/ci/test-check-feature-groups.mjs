// Self-test of tools/release/check-feature-groups.mjs (the split-feature release gate) on fixture text, plus a smoke run on the real backlog. Run: node tools/ci/test-check-feature-groups.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkFeatureGroups, groupItems, flagName, parseAllowances, pendingNotesText, compareVersions, codeHasFlagFactory } from '../release/check-feature-groups.mjs';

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

// Prototype-first is the normal path: a ticked [prototype] or [Docs] part with an open UI part is NOT "partly merged" (nothing shipped yet).
const PROTO = '- [x] **P-1** [Must, prototype] clickable prototype. Group: pg\n- [ ] **P-2** [UI, deferred: needs approval of the prototype] real UI. Group: pg\n';
assert.equal(check({ backlogText: PROTO }).ok, true);
assert.equal(check({ backlogText: '- [x] **P-1** [Docs] guide. Group: pg\n- [x] **P-3** [guard] check. Group: pg\n- [ ] **P-2** [UI] real UI. Group: pg\n' }).ok, true);
// A shipped part (UI, backend, untagged) that is merged next to an open part still counts.
assert.equal(check({ backlogText: PROTO + '- [x] **P-4** [backend] api. Group: pg\n' }).ok, false);
assert.equal(check({ backlogText: '- [x] **P-1** x. Group: pg\n- [ ] **P-2** [UI] y. Group: pg\n' }).ok, false);
// A part tagged both prototype and UI is shipped; "deferred: ..." free text with commas does not turn a UI part into a docs part.
assert.equal(check({ backlogText: '- [x] **P-1** [UI, prototype] x. Group: pg\n- [ ] **P-2** [UI, deferred: docs, then more] y. Group: pg\n' }).ok, false);

// What's new mentions match whole ids: BBX-1 does not match BBX-10 or xbbx-1, and "bbx" does not match "bbxy".
const FLAGGED = BB('off-by-default checkFlag');
const withNote = (whatsNewText) => check({ backlogText: FLAGGED, codeHasFlag: () => true, whatsNewText }).ok;
assert.equal(withNote('see BBX-10 and BBX-11'), true);
assert.equal(withNote('the bbxy thing'), true);
assert.equal(withNote('see BBX-1.'), false);
assert.equal(withNote('see (BBX-3)'), false);
assert.equal(withNote('the bbx group'), false);
// Only the notes newer than the newest release count: history in notes.json is not an announcement.
const notes = JSON.stringify({ schema: 1, releases: [
  { version: '0.1.0-rc.78', date: '2026-12-01', headline: 'Blackbox bbx check', highlights: [{ label: 'x', text: 'BBX-1 shipped' }] },
  { version: '0.1.0-rc.79', date: '2026-12-02', headline: 'Other work', highlights: [] },
] });
assert.equal(withNote(pendingNotesText(notes, '0.1.0-rc.78')), true, 'rc.78 is already released: its notes are history');
assert.equal(withNote(pendingNotesText(notes, '0.1.0-rc.77')), false, 'rc.78 is newer than the newest release: it is still waiting');
assert.equal(withNote(pendingNotesText(notes)), false, 'with no released version every entry counts');
// Windows PowerShell 5.1 writes a BOM into the temp copy of notes.json: it must not make the whole history count again.
assert.equal(withNote(pendingNotesText('﻿' + notes, '0.1.0-rc.78')), true, 'a BOM-prefixed notes.json is still read as JSON');
assert.equal(compareVersions('0.1.0-rc.10', '0.1.0-rc.9'), 1);
assert.equal(compareVersions('0.1.0', '0.1.0-rc.99'), 1);
assert.equal(compareVersions('0.1.1-rc.1', '0.1.0'), 1);
assert.equal(pendingNotesText(JSON.stringify({ releases: [{ version: 'weird', headline: 'kept' }] }), '0.1.0-rc.78').includes('kept'), true, 'an unparseable version is kept (strict)');

// The flag lookup against a real git repository: working tree, a commit, and a commit that cannot be read.
{
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'unravis-fg-'));
  const git = (...a) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...a], { cwd: dir, stdio: ['ignore', 'pipe', 'pipe'], env: { ...process.env, GIT_TERMINAL_PROMPT: '0' } }).toString().trim();
  try {
    git('init', '-q');
    fs.mkdirSync(path.join(dir, 'internal'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'internal', 'a.go'), 'package a\nconst Flag = "checkFlag"\n');
    git('add', '-A'); git('commit', '-q', '-m', 'one');
    const sha = git('rev-parse', 'HEAD');
    fs.writeFileSync(path.join(dir, 'internal', 'a.go'), 'package a\n'); // working tree no longer has the flag, the commit does
    assert.equal(codeHasFlagFactory(dir, sha)('checkFlag'), true);
    assert.equal(codeHasFlagFactory(dir, sha)('otherFlag'), false);
    assert.equal(codeHasFlagFactory(dir, '')('checkFlag'), false);
    // A commit that is not in the clone (and cannot be fetched: no origin) is "cannot judge", never "flag not found".
    assert.throws(() => codeHasFlagFactory(dir, '0123456789abcdef0123456789abcdef01234567')('checkFlag'), /cannot read ref/);
    // ... and the pure check lets that error out instead of turning it into a missing flag.
    assert.throws(() => check({ backlogText: BB('off-by-default checkFlag'), codeHasFlag: codeHasFlagFactory(dir, '0123456789abcdef0123456789abcdef01234567') }), /cannot read ref/);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

// The real backlog and the real allowance file: they parse, every allowance carries a date, and the check runs without error.
// Not asserted: that a particular group is partly merged or allowed, or what happens in some future year (finishing the real group must not break CI).
// An expired allowance stops a release (Promote-Develop.ps1), not every pull request.
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..');
const backlogText = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8');
const allowances = parseAllowances(fs.readFileSync(path.join(root, 'tools', 'release', 'partial-groups.txt'), 'utf8'));
for (const a of allowances) assert.match(a.expires, /^(?:\d{4}-\d{2}-\d{2}|awaiting-owner-live-check)$/, `allowance for ${a.group} needs an expiry date or awaiting-owner-live-check`);
assert.ok(groupItems(backlogText).length > 0, 'docs/BACKLOG.md has Group: fields');
const realResult = checkFeatureGroups({ backlogText, allowances, today: '2000-01-01' });
// Far-past date: every dated allowance is still valid. So this fails a pull request that leaves a group partly merged with no allowance and no off-by-default flag (deliberate: the gate is enforced on every PR, not only at release time). It never fails because time passed.
assert.equal(realResult.ok, true, realResult.errors.join(' '));
const realFuture = checkFeatureGroups({ backlogText, allowances, today: '2999-01-01' });
assert.equal(typeof realFuture.ok, 'boolean');

// Wiring: Promote-Develop.ps1 (and so Invoke-RcSlot.ps1, which runs it) really calls the group check, as code, before it makes any branch or pull request.
const promote = fs.readFileSync(path.join(root, 'tools', 'release', 'Promote-Develop.ps1'), 'utf8').replace(/\r\n/g, '\n');
const lines = promote.split('\n');
const callAt = lines.findIndex((l) => !/^\s*#/.test(l) && /&\s*node\s+@groupArgs\b/.test(l));
assert.ok(callAt >= 0, 'Promote-Develop.ps1 must run the group check with "& node @groupArgs" (a comment does not count)');
assert.ok(lines.some((l) => !/^\s*#/.test(l) && /\$groupArgs\s*=.*check-feature-groups\.mjs/.test(l)), 'the group check script must be the one run');
const branchAt = lines.findIndex((l) => /^# --- 4\. branch/.test(l));
const dryRunAt = lines.findIndex((l, i) => i > callAt && /^\s*if \(\$DryRun\)/.test(l));
assert.ok(branchAt > callAt, 'the group check must run before the promote branch and pull request are made');
assert.ok(dryRunAt > callAt, 'the group check must also run in a dry run (before the first DryRun exit after it)');
// Its failure must stop the promote (exit 1 = partly merged, anything else = could not judge).
assert.ok(lines.slice(callAt, branchAt).some((l) => /\$groupExit\s+-eq\s+1/.test(l) && /Stop-Here/.test(l)), 'exit 1 of the group check must stop the promote');
assert.ok(lines.slice(callAt, branchAt).some((l) => /\$groupExit\s+-ne\s+0/.test(l) && /Stop-Here/.test(l)), 'any other failure of the group check must stop the promote too');
assert.ok(lines.some((l) => !/^\s*#/.test(l) && /'--notes'/.test(l)) && lines.some((l) => !/^\s*#/.test(l) && /'--released'/.test(l)), 'only the notes newer than the newest release are judged (--notes, --released)');
assert.match(fs.readFileSync(path.join(root, 'tools', 'release', 'Invoke-RcSlot.ps1'), 'utf8'), /Promote-Develop.ps1/);
console.log('test-check-feature-groups ok');
