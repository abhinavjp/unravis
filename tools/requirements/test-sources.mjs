// blCommits credits a backlog id named in a pull request's title (merge commit body) with the files that PR changed.
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { execFileSync } from 'node:child_process';

const dir = mkdtempSync(join(tmpdir(), 'src-'));
const g = (...a) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'core.autocrlf=false', ...a], { cwd: dir, encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
g('init', '-q', '-b', 'develop');
writeFileSync(join(dir, 'a.txt'), 'a'); g('add', '.'); g('commit', '-q', '-m', 'first');
g('checkout', '-q', '-b', 'feature');
mkdirSync(join(dir, 'internal'), { recursive: true }); writeFileSync(join(dir, 'internal', 'x.go'), 'package x'); g('add', '.'); g('commit', '-q', '-m', 'work without an id');
g('checkout', '-q', 'develop');
g('merge', '--no-ff', '-q', 'feature', '-m', 'Merge pull request #5 from o/feature', '-m', 'BL-AUD-009: wizard connection strings');
process.chdir(dir);
// A run of ids in a title, straight on the branch and as the title of a merged pull request.
writeFileSync(join(dir, 'internal', 'y.go'), 'package x'); g('add', '.'); g('commit', '-q', '-m', 'BL-1642 to BL-1646: five collectors');
writeFileSync(join(dir, 'internal', 'z.go'), 'package x'); g('add', '.'); g('commit', '-q', '-m', 'Tidy, backlog items BL-1170 to BL-1176');
g('checkout', '-q', '-b', 'feature2'); writeFileSync(join(dir, 'internal', 'w.go'), 'package x'); g('add', '.'); g('commit', '-q', '-m', 'work');
g('checkout', '-q', 'develop'); g('merge', '--no-ff', '-q', 'feature2', '-m', 'Merge pull request #6 from o/feature2', '-m', 'BL-1592..1595: settings');
const { blCommits, expandIdRanges } = await import(new URL('./lib/sources.mjs', import.meta.url));
const m = blCommits('develop', new Map());
const c = (m.get('BL-AUD-009') ?? []).filter((x) => x.code > 0 && x.inSubject);
assert.equal(c.length, 1, 'the PR title credits BL-AUD-009 (a non-numeric id) with the code the PR changed');
assert.equal(c[0].fileList.includes('internal/x.go'), true);
const built = (id) => (m.get(id) ?? []).filter((x) => x.code > 0 && x.inSubject).length;
for (const id of ['BL-1642', 'BL-1643', 'BL-1645', 'BL-1646', 'BL-1593', 'BL-1595']) assert.equal(built(id), 1, `${id} is in the run its title names`);
for (const id of ['BL-1641', 'BL-1647', 'BL-1596']) assert.equal(built(id), 0, `${id} is outside the run`);
assert.equal(built('BL-1173'), 0, 'a run that is only listed later in a title builds nothing');
assert.equal(expandIdRanges('BL-1205 BL-1500..1502: x'), 'BL-1205 BL-1500 BL-1501 BL-1502: x', 'other ids may come first');
for (const t of ['BL-1009-07: a slice', 'BL-1100 to BL-1200: a sweep', 'BL-9 to BL-5: backwards', 'BL-7 to 3.5 s', 'BL-7 to 20ms', 'BL-045..048: padded', 'No id'])
  assert.equal(expandIdRanges(t), t, `not a run: ${t}`);
console.log('sources: ok');
