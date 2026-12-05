// Release stage fixture: a group with the backend merged and the UI unmerged must fail the release check (exit 1, R6);
// the same group with the merged backend flagged off by default must pass. Runs the real CLI in a throwaway git repo.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const check = fileURLToPath(new URL('./check.mjs', import.meta.url));
const dir = mkdtempSync(join(tmpdir(), 'unravis-release-stage-'));
const sh = (cmd, ...args) => spawnSync(cmd, args, { cwd: dir, encoding: 'utf8', windowsHide: true });
const put = (file, text) => { mkdirSync(dirname(join(dir, file)), { recursive: true }); writeFileSync(join(dir, file), text); };
const backlog = (backendFields) => '# Backlog\n## Release scope\n'
  + '- [ ] **BL-1** [Must, backend only] The engine behind the feature; Group: demo-group; Merged: PR #1, rc.1' + backendFields + '\n'
  + '- [ ] **BL-2** [Must] The screen for it; Group: demo-group\n';
const run = () => {
  sh('git', 'add', '-A'); sh('git', '-c', 'user.name=t', '-c', 'user.email=t@example.com', 'commit', '-q', '-m', 'fixture');
  const r = spawnSync(process.execPath, [check, '--mode', 'release', '--json', '--root', dir, '--today', '2026-12-02'], { encoding: 'utf8', windowsHide: true });
  return { code: r.status, json: JSON.parse(r.stdout || '{"findings":[]}'), err: r.stderr };
};
try {
  sh('git', 'init', '-q');
  put('docs/BACKLOG.md', backlog(''));
  const bad = run();
  assert.equal(bad.code, 1, 'backend merged, UI not merged: the release check must fail. ' + bad.err);
  assert.ok(bad.json.findings.some((f) => f.rule === 'R6' && /demo-group/.test(f.subject)), 'the failure is R6 for demo-group');

  put('docs/BACKLOG.md', backlog('; Flag: off-by-default hidden-demo'));
  const ok = run();
  assert.equal(ok.code, 0, 'backend merged but flagged off by default: the release check must pass. ' + JSON.stringify(ok.json.findings));
} finally { rmSync(dir, { recursive: true, force: true }); }
console.log('test-completeness-release-stage ok');
