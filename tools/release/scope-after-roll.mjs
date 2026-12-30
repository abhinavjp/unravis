#!/usr/bin/env node
// Backlog: BL-1301. What release-scope.yml runs. Between a release and the next roll every open rc.N item reads as unkept, which made
// the check red after each release with nothing for anyone to do. This stays red only for what the automatic roll (rc-roll.mjs, run by
// the slot before a promotion) would NOT clear: the roll is applied to temporary copies and the same status is judged again.
// Read-only for the checkout. The promotion's own gates do not use this file.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL, fileURLToPath } from 'node:url';
import { defaultTargetFromTags, evaluateScopeStatus } from './scope-status.mjs';
import { main as roll } from './rc-roll.mjs';

export async function judge({ target, root = process.cwd(), now = new Date(), log = console.log, deps }) {
  const opts = { target, now, cwd: root, deps };
  const backlog = path.join(root, 'docs/BACKLOG.md');
  const scope = path.join(root, 'docs/requirements/rc-scope.json');
  const before = await evaluateScopeStatus({ ...opts, backlogPath: backlog, scopePath: scope });
  if (before.exitCode === 0) return 0;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scope-roll-'));
  try {
    const b = path.join(dir, 'BACKLOG.md');
    const s = path.join(dir, 'rc-scope.json');
    fs.copyFileSync(backlog, b);
    fs.copyFileSync(scope, s);
    if ((await roll(['apply', '--target', String(target), '--backlog', b, '--scope', s], null, log)) !== 0) return 1;
    const after = await evaluateScopeStatus({ ...opts, backlogPath: b, scopePath: s });
    for (const p of after.report.hardProblems ?? []) log(`still failing after the roll: ${p}`);
    return after.exitCode;
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const status = spawnSync(process.execPath, [fileURLToPath(new URL('./scope-status.mjs', import.meta.url))], { stdio: 'inherit', windowsHide: true }).status;
  if (status !== 1) process.exit(status ?? 2);
  try {
    const code = await judge({ target: defaultTargetFromTags() });
    console.log(code === 0 ? 'Not a failure: the automatic roll clears everything listed above.' : 'Failure: the automatic roll does not clear it.');
    process.exit(code);
  } catch (e) {
    console.error(`release scope after roll: ${e.message}`);
    process.exit(2);
  }
}
