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
const { blCommits } = await import(new URL('./lib/sources.mjs', import.meta.url));
const m = blCommits('develop', new Map());
const c = (m.get('BL-AUD-009') ?? []).filter((x) => x.code > 0 && x.inSubject);
assert.equal(c.length, 1, 'the PR title credits BL-AUD-009 (a non-numeric id) with the code the PR changed');
assert.equal(c[0].fileList.includes('internal/x.go'), true);
console.log('sources: ok');
