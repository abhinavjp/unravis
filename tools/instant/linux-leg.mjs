#!/usr/bin/env node
// Run a Node tool test on Linux, in a throw-away container, before pushing: the hosted CI is Linux and the developer PC is Windows.
//   node tools/instant/linux-leg.mjs <script.mjs> [more scripts ...]
// Uses the Node version pinned in .github/workflows/fast-gate.yml, a non-root user and CI=true, with the repository mounted read-only
// (a script may write only to the container's /tmp). Needs Docker Desktop running; says so and exits 2 when it is not, never starts anything else.
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { dockerOwner } from '../ci/docker-owner.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const scripts = process.argv.slice(2);
if (!scripts.length) { console.error('usage: linux-leg.mjs <script.mjs> ...'); process.exit(2); }
const node = (fs.readFileSync(path.join(root, '.github/workflows/fast-gate.yml'), 'utf8').match(/node-version:\s*'([\d.]+)'/) || [])[1];
if (!node) { console.error('cannot find the pinned Node version in fast-gate.yml'); process.exit(2); }
const docker = await dockerOwner();
if (docker.state !== 'mine') { console.error(`The Linux leg was NOT run: ${docker.reason}.`); process.exit(2); }
const up = spawnSync('docker', ['info', '--format', '{{.OSType}}'], { encoding: 'utf8', timeout: 20000, windowsHide: true });
if (up.status !== 0 || !/linux/.test(up.stdout)) { console.error('Docker is not running: the Linux leg was NOT run.'); process.exit(2); }
const inner = `git config --global --add safe.directory /repo; rc=0; for s in ${scripts.map((s) => `'${s}'`).join(' ')}; do node "$s" > /tmp/out.txt 2>&1 || { rc=1; echo "FAILED on Linux: $s"; tail -30 /tmp/out.txt; }; done; exit $rc`;
const r = spawnSync('docker', ['run', '--rm', '--user', '1001', '-e', 'HOME=/tmp', '-e', 'CI=true', '-e', 'GITHUB_ACTIONS=true', '-v', `${root}:/repo:ro`, '-w', '/repo', `node:${node}`, 'sh', '-c', inner], { stdio: 'inherit', windowsHide: true, env: { ...process.env, MSYS_NO_PATHCONV: '1' } });
console.log(r.status === 0 ? `Linux leg ok (node ${node}): ${scripts.join(', ')}` : 'Linux leg FAILED');
process.exit(r.status ?? 1);
