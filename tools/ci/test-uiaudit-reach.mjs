// Runs the unit tests of the UI audit's three reach checks (tools/uiaudit/lib/reach-checks.js, BACKLOG REACH-6) with the other tools/ci tests.
// They use only node's own test runner and fixture HTML, no browser and no npm install. Run: node tools/ci/test-uiaudit-reach.mjs
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
const r = spawnSync(process.execPath, ['--test', path.join('tools', 'uiaudit', 'tests', 'reach-checks.test.mjs')], { cwd: root, stdio: 'inherit' });
if (r.status !== 0) process.exit(r.status || 1);
console.log('uiaudit reach checks ok');
