// Backlog: BL-1301. The release-scope check is red only for what the automatic roll would not clear.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { judge } from './scope-after-roll.mjs';
import { loadDefaultDeps } from './scope-status.mjs';

// The requirements chain reads the whole real repository (a minute a call) and says nothing about these two cases.
const deps = { ...(await loadDefaultDeps()), checkRequirements: () => [] };

function repo(line) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'scope-after-'));
  fs.mkdirSync(path.join(root, 'docs/requirements'), { recursive: true });
  fs.writeFileSync(path.join(root, 'docs/BACKLOG.md'), `# Backlog\n\n${line}\n`);
  fs.writeFileSync(path.join(root, 'docs/requirements/rc-scope.json'), '{}\n');
  const git = (...a) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@t', ...a], { cwd: root, stdio: 'ignore', windowsHide: true });
  git('init', '-q');
  git('add', '.');
  git('commit', '-qm', 'start');
  return root;
}
const quiet = () => {};

test('BL-1301: an open item of the cycle just started is not a failure, and the checkout is left alone', async () => {
  const root = repo('- [ ] **BL-9001** [Should, rc.5] a thing not built yet');
  const before = fs.readFileSync(path.join(root, 'docs/BACKLOG.md'), 'utf8');
  assert.equal(await judge({ target: 5, root, log: quiet, deps }), 0);
  assert.equal(fs.readFileSync(path.join(root, 'docs/BACKLOG.md'), 'utf8'), before);
  fs.rmSync(root, { recursive: true, force: true });
});

test('BL-1301: what the roll cannot clear stays red', async () => {
  const root = repo('- [x] **BL-9002** [Should, rc.5] ticked but its pull request never landed. Merged: #999999');
  assert.equal(await judge({ target: 5, root, log: quiet, deps }), 1);
  fs.rmSync(root, { recursive: true, force: true });
});
